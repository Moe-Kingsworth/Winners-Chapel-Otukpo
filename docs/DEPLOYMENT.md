# Deployment Notes

No deployment has been performed from this repository. These notes are for an approved future deployment.

## Environment

Set the variables from `.env.example` (prefer a secrets manager):

- `DATABASE_URL` — PostgreSQL connection string (required).
- `PORT` (default `8080`), `APP_ENV=production`.
- `WEB_DIR=web`, `ADMIN_DIR=admin`, `UPLOAD_DIR=/var/lib/lfc/uploads` (persistent disk).
- `SESSION_SECURE=true` when served over HTTPS.
- `SESSION_TTL_HOURS=12`.
- `MAX_UPLOAD_MB=10`.
- `AUTO_MIGRATE=false` (run migrations explicitly).

## Steps for an approved deployment

1. Provision PostgreSQL 14+ and create the database.
2. Build the server: `go build -o bin/lfc-server ./cmd/server`.
3. Run migrations: `go run ./cmd/migrate` (or `./bin/lfc-server` does not migrate unless `AUTO_MIGRATE=true`).
4. Create the first administrator with `cmd/create-admin` using a strong password supplied out-of-band.
5. Run `./bin/lfc-server` under a process supervisor behind a TLS-terminating reverse proxy.
6. Persist `UPLOAD_DIR` and back up PostgreSQL. Uploaded files are referenced by `media_assets.url_path = /media/<filename>`.
7. Verify `GET /api/v1/health` returns `{"status":"ok"}`.

## Operational checks

- Administrative login is at `/admin/`; the public site is at `/`.
- Health endpoint is `/api/v1/health`.
- Logs are structured JSON to stdout; request logs include request ID, method, path, status, duration and do not log passwords or session tokens.
- Before production, review all seeded content in Admin — especially the date-specific prayer bulletin, announcements, service times, leadership placeholders (e.g. “To be announced”), and unverified contact details.
- Rotate/delete admin accounts as needed; sessions live in `admin_sessions` and expire automatically.
- Database migrations are embedded and versioned in `migrations/`; never run untested migrations against production without explicit approval.
