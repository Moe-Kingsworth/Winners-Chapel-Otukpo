# Architecture & Implementation Notes

## Template preservation

The supplied HTML template is the authoritative visual specification. The implementation preserves it as follows:

1. **CSS:** The template's complete `<style>` block was copied into `web/styles.css` without redesign. All colour variables (`--bg:#f4f1ea`, `--card:#faf6f0`, `--ink:#2a0c0a`, `--muted:#7a5a55`, `--line:#e6dccf`, `--o:#ff7a2f`, `--r:#d41f2b`), dark-theme variables, gradients, typography, spacing, breakpoints, animations and reduced-motion rules remain intact. A small additive block at the end only layers official photographs under the original gradients/overlays.
2. **HTML:** `web/index.html` retains the template's section order, IDs, classes, copy and component hierarchy. The only markup changes are: external CSS/JS links, the supplied church logo replacing the inline SVG crest, `<img>` layers inside existing image containers, dynamic IDs for API-populated content, real resource download URLs, form status regions, and replacing dead placeholder links with configurable/plain-text equivalents.
3. **JavaScript:** `web/app.js` keeps the original interactions (theme toggle, countdown, weekly staircase timeline and curve drawing, WAT/local time toggle, hero slider and progress, marquee strip, service unit filter and drawer, prayer bulletin drawer and copy action, announcement presenter, hymn presenter with font size/fullscreen/swipe, routing, mobile dock, language menu). Hardcoded content arrays (`U`, `B`, `S`, `H`, `DAYS`) were removed and replaced by data from `GET /api/v1/site`.
4. **Assets:** Official church images supplied by the church are stored under `web/assets/images/` and placed in the hero slides, The Mandate panel, join/gallery strip and other suitable slots. `object-fit: cover` preserves dimensions without stretching, and original overlays remain above/below as designed.

## Vite, Vercel and Supabase integration

- `web/index.html` loads `/app.js` as `type="module"` (deferred ES module, preserving the original startup timing) so Vite bundles it to a hashed `dist/assets/index-*.js`; Vite also hashes/emits the template CSS. `vite.config.js` copies the admin interface and raw `web/assets` (needed by admin URLs) into `dist/`.
- `vercel.json` builds with `npm run build` from `dist`, exposes `/api/*` through the Go function `api/index.go`, and rewrites `/media/:filename` through the same function. `vercelapi/handler.go` maps Vercel's `__path` rewrite query back to the existing Go router without replacing the backend with Edge Functions.
- `scripts/verify_dist.py` validates the generated build: all local script/stylesheet/image references resolve, the module JS and CSS bundles exist, required public images/admin files are present, hero/Programme markup is present and fallback/controls markers are in the bundle.
- **Supabase Storage:** `internal/media.Storage` uses local disk for development/tests and Supabase Storage (server-side service-role REST calls) when `SUPABASE_URL` and `SUPABASE_SERVICE_ROLE_KEY` are configured. `/media/{filename}` proxies object reads through the Go server so the bucket can remain private; no secret reaches frontend code. No Vercel Blob or other storage provider is used.
- **Frontend failure resilience:** static UI initialisers run before the content fetch; if `/api/v1/site` fails, the hero/navigation/theme/countdown/forms still work, Programmes uses the original template schedule fallback, and other dynamic sections show a clear temporary-unavailable message. Successful API responses remain authoritative.

## Database security & RLS

`migrations/0003_security_and_imports.sql` enables Row Level Security on every public table. `anon` and `authenticated` Supabase roles receive only `SELECT` on published, non-archived church settings, programmes, service units, announcements, prayer bulletins/days/points, hymns and events. Administrative tables (`admin_users`, `admin_sessions`, `submissions`, `media_assets`, `import_documents`) have RLS enabled with no public policies and no public grants. `service_role` retains full access for the Go backend (which also connects as the migration owner). Broad default privileges for browser roles are revoked. All administrative authorization is enforced server-side in Go with session + CSRF + role checks; RLS is defense in depth for direct Supabase clients.

## Content lifecycle

All editorial content supports `draft` (not published), `published`, and `archived` (`archived_at` set, forced unpublished). Public API/store queries filter `is_published AND archived_at IS NULL`. Archiving is reversible to draft via the admin UI; publish/unpublish and archive/restore use dedicated PATCH endpoints. Deleting is permanent and confirmation-protected in the UI. New content and imported content default to draft/unpublished.

## DOCX/TXT import

`internal/importer` performs deterministic extraction and parsing with no external AI service:

- `.txt`: UTF-8 (with/without BOM) or UTF-16 (BOM); rejects invalid/binary data.
- `.docx`: validates ZIP magic, reads `word/document.xml` (size-limited), extracts paragraph text and line breaks.
- **Prayer Bulletin:** title, date/date range, guidelines, daily sections (weekday headings with optional date/theme), numbered or paragraph prayer points, inline/parenthetical/trailing Scripture references and passage lines; preserves wording and line breaks.
- **Hymn:** title, hymn number, author/composer, group label, Verse/Stanza headings or blank-line stanzas, Refrain/Chorus.
- **Announcement:** title, date (stored in Subtitle), category (Label), body paragraphs, optional item lines (`Label | Description` or `Label — Description`), slide type, background variant, image URL.

Imported drafts are always `is_published=false`. The original file is stored under `documents/` in Supabase Storage (or local disk) with a SHA-256 hash; duplicate imports for the same kind are rejected with `409`. Documents are listed/downloadable/deletable from the Admin Media library. Upload size is controlled by `MAX_IMPORT_MB` (default 5 MB).

## Service Units data flow

The seed migration inserts 13 service units with `is_published=true` and empty/unverified leadership/contact/meeting fields. `0004_service_units_reconcile.sql` ensures they exist idempotently if an earlier seed was partial. `GET /api/v1/site` and `GET /api/v1/service-units` return published, non-archived units; `web/app.js` initializes the Service Units grid from those records, and falls back to per-endpoint fetching if `/site` fails. Admin can manage all fields and publish/unpublish/archive/delete. The empty page issue was caused by production JavaScript not loading (classic script not bundled by Vite) plus aggregate-only API loading; both are fixed and verified.

## Backend design

- **Go standard library HTTP router** (`net/http.ServeMux` method + path patterns) avoids unnecessary framework dependencies.
- **PostgreSQL via `pgx/v5/stdlib`** with `database/sql`, parameterised queries and transactions for nested prayer bulletin writes.
- **Embedded migrations** in `migrations/` are applied in lexical order by `cmd/migrate` or `AUTO_MIGRATE=true`; each runs in a transaction and is recorded in `public.schema_migrations`.
- **Single backend:** Go owns all APIs and admin authentication. Python is used only for supporting content/asset utility scripts, as requested.
- **Content model:** church settings, weekly programmes, service units, announcement slides, prayer bulletins/days/points, hymns, events, submissions and media assets. Public queries filter `is_published = true`; administration queries include drafts.
- **Authentication:** bcrypt password hashes (cost 12); random 256-bit session tokens stored only as SHA-256 hashes; server-side expiry (12h default); `HttpOnly`/`SameSite=Strict` cookies; CSRF double-submit token bound to the session hash; login rate limiting; role checks (`admin`/`editor`).
- **Uploads:** MIME signature validation for JPEG, PNG and WebP; random hex filenames; size limit; files stored outside `web/` and served through a safe `/media/{filename}` handler with `nosniff` and public caching.
- **Security headers:** CSP restricting scripts to self and fonts/styles to Google Fonts plus the template's required inline style attributes; `X-Frame-Options: DENY`; `Referrer-Policy`; `Permissions-Policy`; request IDs and structured JSON logs.
- **Validation/errors:** central validation helpers and structured JSON errors with per-field messages; unknown JSON fields are rejected.

## Database

PostgreSQL stores all content and administrative data. Key tables:

- `church_settings` (singleton)
- `weekly_programmes`, `service_units`, `announcements`
- `prayer_bulletins` → `prayer_days` → `prayer_points` (cascade deletes)
- `hymns`, `events`
- `submissions` (prayer requests, testimonies, service unit interests, fellowship interests)
- `media_assets`
- `admin_users`, `admin_sessions`

The seed migration populates the supplied template content: 13 service units, weekly programme, 9 announcement slides, the 14–19 December 2026 prayer bulletin, and hymn #1. Seed content is manageable through Admin. The date-specific prayer bulletin should be reviewed/updated before production use.

## Known limitations / choices

- Contact details not supplied by the church (phone, email, social accounts) are blank/configurable in Admin rather than fabricated.
- Footer links to external organisations without supplied official URLs are rendered as styled plain text, avoiding dead links.
- The public template does not contain a dedicated events section; events are fully managed via Admin and exposed through the public API (`/api/v1/events`), and can be referenced in announcement slides.
- The supplied template's FAQ text is retained verbatim as static template content; weekly programme/contact content is dynamic. Future work could move FAQ entries into the database if required.
- The supplied template's header controls overflowed horizontally on 390px phones, hiding the menu button. A minimal `@media(max-width:560px)` adjustment hides the English-only language selector and reduces tool gap/logo size so Give, theme toggle and the mobile menu remain accessible without changing desktop layout.
- No production migration, deployment, secrets or environment changes are performed by the repository.
