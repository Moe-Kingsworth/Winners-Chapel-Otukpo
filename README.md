# Living Faith Church Otukpo — Website

Official church website for **Living Faith Church Otukpo** (Winners’ Chapel Otukpo), Home of Signs and Wonders, 8 St. Anne’s Road, GRA, Otukpo, Benue State, Nigeria.

The public website faithfully implements the supplied authoritative HTML template: the original typography (Anton, Plus Jakarta Sans, Space Mono, Kaushan Script), colour tokens, gradients, responsive breakpoints, hero slider, countdown, weekly programme timeline, service units, prayer bulletin, announcement bulletin, hymns presenter, forms and mobile dock are preserved. Content is delivered dynamically by a Go API backed by PostgreSQL, with a separate administration interface for authorised church staff.

## Stack

- **Frontend:** HTML5, CSS3 and vanilla JavaScript, built with Vite (classic UI code loaded as a deferred ES module and bundled into `dist/assets`). The original template CSS is retained verbatim in `web/styles.css`, with a small additive asset-integration block for the official photographs.
- **Backend:** Go 1.26 (`net/http`, `database/sql` and `pgx/v5`), REST API, structured JSON logging, secure admin sessions. Exposed to Vercel through `api/index.go` / `vercelapi`.
- **Database:** PostgreSQL 14+ (Supabase PostgreSQL in hosted deployments) with embedded SQL migrations and seed content.
- **Storage:** Supabase Storage (private bucket) for uploaded media and DOCX/TXT import source documents when `SUPABASE_URL`/`SUPABASE_SERVICE_ROLE_KEY` are configured, with local disk fallback for development/tests.
- **Hosting:** Vercel (Vite static output + Go function); no other hosting, database or storage service is used.
- **Python utilities:** content/asset checks, Vite output verification and DOCX hymn conversion in `scripts/`; CI uses `npm ci` and `npm run build`.
- **Administration:** separate `/admin/` single-page interface using the same Go API.

## Project layout

```
cmd/server/             Go HTTP server
cmd/migrate/            Database migration command
cmd/create-admin/       Creates an administrator account securely
internal/api/           Public and admin HTTP handlers, validation, auth, CSRF
internal/auth/          bcrypt password hashing, tokens, slugify
internal/config/        Environment configuration
internal/database/      PostgreSQL connection and migration runner
internal/media/         Validated image and document storage (local disk or Supabase Storage)
internal/importer/      Deterministic DOCX/TXT extraction and Prayer/Hymn/Announcement parsing
internal/models/        API/database models
internal/store/         Persistence interface and PostgreSQL implementation
migrations/             Embedded ordered SQL migrations + seed content
web/                    Public website source (index.html, styles.css, app.js, assets)
admin/                  Administration interface (copied into Vite dist/admin)
api/                    Vercel Go function entrypoint
vercelapi/              Vercel request rewrite adapter around the Go handler
vite.config.js          Vite root/output/asset-copy configuration
vercel.json             Vercel build, output and API/media rewrite configuration
scripts/                Python utilities (validation, Vite dist verification, hymn DOCX conversion)
tests/python/           Python utility tests
docs/                   API, architecture and deployment documentation
data/uploads/           Runtime uploaded images (git-ignored)
```

## Quick start

Prerequisites: Go 1.26+, PostgreSQL 14+ (and Python 3.10+ for the utility checks).

```bash
cp .env.example .env
# Export variables (the server reads the environment; it does not load .env automatically)
set -a && . ./.env && set +a

# Create the database if needed, then apply migrations + seed content
createdb church
go run ./cmd/migrate

# Create the first administrator (choose a strong password; min 10 characters)
go run ./cmd/create-admin -email admin@example.org -name "Church Admin" -role admin -password 'a-long-strong-password'

# Start the server
go run ./cmd/server
```

Open `http://localhost:8080/` for the public website and `http://localhost:8080/admin/` for administration.

For convenience in local development, `AUTO_MIGRATE=true` makes the server apply migrations at startup. In production, run `cmd/migrate` as a separate deployment step.

## Content & assets

- Official photographs and the church logo supplied by the church are stored under `web/assets/images/` in logical folders (`branding`, `hero`, `leadership`, `services`, `events`, `fellowship`, `gallery`). They are layered beneath the template’s original gradients/overlays and use `object-fit: cover` to avoid distortion.
- Seed content (service units, weekly programme, announcements, prayer bulletin and hymn) is derived from the supplied template. The prayer bulletin is date-specific (14–19 December 2026) and is seeded for review in the administration interface before production use.
- Unverified contact details (phone, email, social accounts) are intentionally left blank/configurable rather than invented. The public footer updates automatically when they are filled in under **Church settings**. External institutional links in the footer are rendered as plain text until official URLs are provided, so there are no dead links.
- Prayer bulletins, announcements, service units, hymns, programmes, events and church settings are all managed through `/admin/`. Content supports draft, published and archived states; destructive actions require confirmation.
- Prayer Bulletins, Hymns and Announcements forms include DOCX/TXT import: uploaded documents are parsed deterministically, populate the editable form fields, and are always saved as drafts for review. Duplicate imports are rejected by SHA-256. Uploaded source documents are stored via Supabase Storage when configured and listed under Media library → Uploaded documents.
- Service Units: the seed migration contains all 13 authoritative units (names, descriptions, responsibilities; no invented leaders/contacts/meetings). Public API and frontend load published, non-archived units; administrators can create, edit, publish/unpublish, archive/restore and delete them.

## Testing

```bash
# Go formatting, static checks and tests
gofmt -l .
go vet ./...
go test ./...

# PostgreSQL integration test (requires a disposable database)
TEST_DATABASE_URL='postgres://postgres:postgres@localhost:5432/church_test?sslmode=disable' go test -p 1 ./...

# Frontend build and static checks
npm ci
npm run build
python3 scripts/validate_site.py
python3 scripts/verify_dist.py
node --check web/app.js
node --check admin/admin.js

# Python utility tests
python3 -m pytest -q tests/python
```

The GitHub Actions workflow in `.github/workflows/ci.yml` runs the Go unit/integration tests (including the Vercel adapter) against a disposable PostgreSQL service, `npm ci`, `npm run build`, production output verification, Python tests and frontend checks. Vercel preview deployment behaviour is documented in `docs/DEPLOYMENT.md`.

## Screenshots

Visual verification screenshots captured with Playwright against a local PostgreSQL-backed server are stored in `docs/screenshots/`:

- [`template-reference-home.jpg`](docs/screenshots/template-reference-home.jpg) — supplied template reference.
- [`public-home-desktop.jpg`](docs/screenshots/public-home-desktop.jpg) — implemented public home with official photography.
- [`public-home-mobile.jpg`](docs/screenshots/public-home-mobile.jpg) — implemented mobile home.
- [`public-service-units.jpg`](docs/screenshots/public-service-units.jpg) — service units page.
- [`public-announcements.jpg`](docs/screenshots/public-announcements.jpg) — announcement bulletin presenter.
- [`admin-dashboard.jpg`](docs/screenshots/admin-dashboard.jpg) — separate administration dashboard.

## Documentation

- [`docs/API.md`](docs/API.md) — REST endpoints, authentication, CSRF and request/response examples.
- [`docs/ARCHITECTURE.md`](docs/ARCHITECTURE.md) — design decisions and template-preservation strategy.
- [`docs/DEPLOYMENT.md`](docs/DEPLOYMENT.md) — environment configuration, migration and operational notes.

## Fallback behaviour

If the public content API is unavailable, static interactions (hero slider, theme, countdown, navigation, mobile menu, forms) still initialise. The Programme section falls back to the original weekly schedule rather than rendering empty, and the other dynamic sections show an explicit temporary-unavailable message instead of blank panels. API data is still the source of truth whenever the request succeeds.

## Database migrations (prepared, not applied to Supabase)

Migrations in `migrations/` are embedded and ordered:

1. `0001_init.sql` — schema, constraints, indexes, triggers.
2. `0002_seed.sql` — idempotent seed content (13 service units, programme, announcements, prayer bulletin, hymn).
3. `0003_security_and_imports.sql` — RLS policies, public/private grants, archive columns, `import_documents` table, hardened `set_updated_at` search_path.
4. `0004_service_units_reconcile.sql` — idempotent insert-if-missing of the 13 authoritative service units.

Apply to Supabase only after explicit approval, for example:

```bash
DATABASE_URL='postgresql://postgres:<password>@db.kcjhgreecnchuzgusdye.supabase.co:5432/postgres?sslmode=require' go run ./cmd/migrate
```

No migrations have been applied to the Supabase project from this work.

## Scope / safety

No production database migration, deployment, secret change or production configuration is performed by the repository or its tests. The website is ready for review and deployment only after explicit approval.
