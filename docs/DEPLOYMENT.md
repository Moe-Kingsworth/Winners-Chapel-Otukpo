# Deployment Notes

No production deployment or production migration is performed from this repository. These notes document the Vercel + Supabase deployment architecture; the existing PR preview is created by Vercel's GitHub integration and must be reviewed before any production promotion.

## Vercel + Supabase

- **Hosting:** Vercel builds the Vite frontend (`npm ci && npm run build` → `dist/`) and deploys the Go function entrypoint `api/index.go` (adapter `vercelapi/`). `vercel.json` rewrites `/api/*` and `/media/:filename` to that function.
- **Database:** Supabase PostgreSQL (`DATABASE_URL`, server-side only). Run migrations as an explicitly approved release step; do not run migrations automatically in the preview/production server (`AUTO_MIGRATE=false`).
- **Media storage:** Supabase Storage bucket `SUPABASE_STORAGE_BUCKET` (default `church-media`) with `SUPABASE_URL` and `SUPABASE_SERVICE_ROLE_KEY` set only in the Vercel function environment. The bucket may remain private because `/media/{filename}` is proxied through the Go function. Local `UPLOAD_DIR` is used only when Supabase variables are absent (development/tests). The private bucket must be created in the Supabase project before uploads are used; no migration creates Storage buckets automatically.
- **Vercel function request size:** Vercel serverless functions have a platform request-body limit (approximately 4.5 MB). Keep `MAX_UPLOAD_MB` and `MAX_IMPORT_MB` within that limit for hosted uploads, or upload larger files through a future signed-URL flow (not implemented here).
- **Frontend:** no database credentials or Supabase service-role keys are included in Vite source or `dist/`; only same-origin `/api`/`/media` URLs are used.
- **Vercel project settings:** do not change production project settings from this repository; verify build/output (`dist`) and function routing in the preview first.

## Environment

Set the variables from `.env.example` (prefer a secrets manager):

- `DATABASE_URL` — PostgreSQL connection string (required).
- `PORT` (default `8080`), `APP_ENV=production`.
- `WEB_DIR=web`, `ADMIN_DIR=admin`, `UPLOAD_DIR=/var/lib/lfc/uploads` (persistent disk).
- `SESSION_SECURE=true` when served over HTTPS.
- `SESSION_TTL_HOURS=12`.
- `MAX_UPLOAD_MB=10`.
- `SUPABASE_URL`, `SUPABASE_SERVICE_ROLE_KEY`, `SUPABASE_STORAGE_BUCKET=church-media` — server-only Supabase Storage settings. Never prefix the service-role key with `VITE_`.
- `MAX_IMPORT_MB=5` — maximum DOCX/TXT import document size.
- Supabase project for this site: ref `kcjhgreecnchuzgusdye` (region `eu-central-1`), database connection via `DATABASE_URL`. No credentials are stored in the repository or frontend.

### Prepared database migrations (require approval)

Do not apply these to the live Supabase project without explicit approval. When approved:

```bash
DATABASE_URL='postgresql://postgres:<password>@db.kcjhgreecnchuzgusdye.supabase.co:5432/postgres?sslmode=require' go run ./cmd/migrate
```

This applies `0001_init.sql`, `0002_seed.sql`, `0003_security_and_imports.sql` and `0004_service_units_reconcile.sql` in order, records them in `schema_migrations`, and seeds the 13 authoritative service units plus existing template content. Create the first administrator afterward with `cmd/create-admin` (no default password exists).
- `AUTO_MIGRATE=false` (run migrations explicitly).

## Local/non-Vercel server

1. Provision PostgreSQL 14+ and create the database.
2. Build the server: `go build -o bin/lfc-server ./cmd/server`.
3. Run migrations: `go run ./cmd/migrate` (or `./bin/lfc-server` does not migrate unless `AUTO_MIGRATE=true`).
4. Create the first administrator with `cmd/create-admin` using a strong password supplied out-of-band.
5. Run `./bin/lfc-server` under a process supervisor behind a TLS-terminating reverse proxy.
6. Persist `UPLOAD_DIR` and back up PostgreSQL. Uploaded files are referenced by `media_assets.url_path = /media/<filename>`.
7. Verify `GET /api/v1/health` returns `{"status":"ok"}`.

## Preview verification

After pushing to a PR branch, Vercel builds `dist/` and deploys `api/index.go`. Verify the preview URL with a browser (not just the local build): hero slides/controls/rotation/pause, Programme populated (or fallback when API is unavailable), navigation/back-forward/mobile menu, no missing JS/CSS/image assets, and no critical console/network errors. If the preview has Vercel Deployment Protection enabled, use an authorised Vercel session or a project bypass token rather than changing production project settings.

## Operational checks

- Administrative login is at `/admin/`; the public site is at `/`.
- Health endpoint is `/api/v1/health`.
- Logs are structured JSON to stdout; request logs include request ID, method, path, status, duration and do not log passwords or session tokens.
- Before production, review all seeded content in Admin — especially the date-specific prayer bulletin, announcements, service times, leadership placeholders (e.g. “To be announced”), and unverified contact details.
- Rotate/delete admin accounts as needed; sessions live in `admin_sessions` and expire automatically.
- Database migrations are embedded and versioned in `migrations/`; never run untested migrations against production without explicit approval.
