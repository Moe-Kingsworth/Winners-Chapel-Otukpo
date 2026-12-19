# API Documentation

Base URL: `/api/v1`. All responses are JSON unless noted. Errors use:

```json
{
  "error": {
    "code": "validation_error",
    "message": "Please correct the highlighted fields.",
    "fields": { "name": "This field is required." }
  }
}
```

Standard status codes: `200`, `201`, `204`, `400` validation, `401` unauthenticated, `403` forbidden/CSRF failure, `404` not found, `409` conflict, `413` payload too large, `415`/`400` invalid upload, `429` too many login attempts, `500` internal error.

## Public endpoints

| Method | Path | Description |
| --- | --- | --- |
| GET | `/health` | Database-backed health check. |
| GET | `/site` | Aggregate public payload: church settings, programmes, service units, announcements, current prayer bulletin, hymns and events. |
| GET | `/church` | Church contact and site settings. |
| GET | `/programmes` | Published weekly programme items. |
| GET | `/service-units` | Published service units (responsibilities, leadership, members, meeting info, requirements, how to join, contact info). |
| GET | `/announcements` | Published announcement slides in display order. |
| GET | `/prayer-bulletins` | Published prayer bulletins with nested days and prayer points. |
| GET | `/prayer-bulletins/current` | Most recent published prayer bulletin. |
| GET | `/hymns` | Published hymns (number, title, author, group label, verses, refrain). |
| GET | `/events` | Published church events. |
| GET | `/resources/weekly-prayer-card` | Downloadable text prayer card generated from the current bulletin. |
| GET | `/resources/announcement-bulletin` | Downloadable text announcement bulletin generated from published slides. |

### Public submissions

| Method | Path | Body | Notes |
| --- | --- | --- | --- |
| POST | `/prayer-requests` | `{"name":"...","message":"..."}` | Validates name (≤120) and message (≤5000). |
| POST | `/testimonies` | `{"name":"...","message":"..."}` | Same validation; reviewed by administrators. |
| POST | `/service-unit-interests` | `{"name":"...","phone":"...","unit_id":"uuid","unit_name":"...","message":"..."}` | Phone and unit required; unit UUID must exist. |
| POST | `/fellowship-interests` | `{"area":"..."}` | Used by the WSF finder; saves a fellowship interest for follow-up. |

Submission responses return `201` with `{"id":"uuid","message":"Confirmation text"}`.

## Administration authentication

### `POST /admin/login`

Body: `{"email":"admin@example.org","password":"..."}`. On success sets two cookies:

- `lfc_admin_session` — `HttpOnly`, `SameSite=Strict`, `Secure` when `SESSION_SECURE=true`.
- `lfc_admin_csrf` — readable by the admin JavaScript, `SameSite=Strict`.

Response includes `user`, `csrf_token` and `expires_at`. Login attempts are rate-limited per IP (5 failures / 15 minutes).

### Authenticated requests

Send the session cookie. Every mutating admin request (`POST`, `PUT`, `PATCH`, `DELETE`) must also send `X-CSRF-Token` matching the CSRF cookie. Bearer-token authentication is also supported for API clients (`Authorization: Bearer <session-token>`); Bearer requests are not subject to the cookie CSRF check.

- `GET /admin/me` — current user.
- `POST /admin/logout` — deletes the server-side session and clears cookies.

### Roles

- `admin` — full access, including church settings and administrator management.
- `editor` — manage programmes, service units, announcements, prayer bulletins, hymns, events, media upload and submission reviews. Cannot change church settings/users or delete submissions/media.

## Admin endpoints

All content endpoints return `{"items": [...]}` for list requests. Create returns `201` with the created object; update returns `200` with the saved object; delete returns `204`.

### Church settings (admin role for update)

- `GET /admin/church`
- `PUT /admin/church` — church name, alias, tagline, address, phone, email, giving info, map URL, social URLs, DOMI Radio URLs, office hours and programme note.

### Weekly programmes

- `GET /admin/programmes`, `POST /admin/programmes`
- `GET/PUT/DELETE /admin/programmes/{id}`

Fields: `day_of_week` (0 Sunday–6 Saturday), `start_time` (`HH:MM`), optional `end_time`, `title`, `note`, `highlight`, `display_order`, `is_published`.

### Service units

- `GET /admin/service-units`, `POST /admin/service-units`
- `GET/PUT/DELETE /admin/service-units/{id}`

Fields: `name`, optional `slug` (auto-generated), `category` (`welcome`, `order`, `teach`, `worship`, `tech`), `icon`, `tagline`, `description`, `responsibilities` (string array), `leadership` (`[{role,name}]`), `members` (string array), `meeting_info`, `membership_requirements` (string array), `how_to_join` (string array), `contact_info`, `display_order`, `is_published`.

### Announcements

- `GET /admin/announcements`, `POST /admin/announcements`
- `GET/PUT/DELETE /admin/announcements/{id}`

Fields: `label`, `title` (may contain template `em` markup), `body`, `slide_type` (`title`, `content`, `close`), `bg_variant` (1–5), `items` (`[["Label","Description"]]`), `subtitle`, `image_url`, `display_order`, `is_published`.

### Prayer bulletins

- `GET /admin/prayer-bulletins`, `POST /admin/prayer-bulletins`
- `GET/PUT/DELETE /admin/prayer-bulletins/{id}`

Nested shape:

```json
{
  "title": "Covenant Hour of Prayers",
  "week_start": "2026-12-14",
  "week_end": "2026-12-19",
  "guidelines": "...",
  "is_published": true,
  "days": [
    {
      "day_name": "Monday",
      "day_date": "2026-12-14",
      "theme": "Thanksgiving",
      "display_order": 0,
      "points": [
        {
          "prayer_text": "Father, thank You...",
          "scripture_ref": "Psa. 118:23",
          "scripture_text": "This is the Lord's doing...",
          "display_order": 0
        }
      ]
    }
  ]
}
```

Day dates must be unique and within the bulletin week.

### Hymns

- `GET /admin/hymns`, `POST /admin/hymns`
- `GET/PUT/DELETE /admin/hymns/{id}`

Fields: `number`, `title`, `author`, `group_label`, `verses` (string array), `refrain`, `display_order`, `is_published`.

### Events

- `GET /admin/events`, `POST /admin/events`
- `GET/PUT/DELETE /admin/events/{id}`

Fields: `title`, `description`, `starts_at` (RFC3339), optional `ends_at` (RFC3339), `location`, `image_url`, `is_published`.

### Submissions

- `GET /admin/submissions?kind=&status=` — filter `kind` (`prayer_request`, `testimony`, `service_unit_interest`, `fellowship_interest`) and `status` (`new`, `reviewed`, `archived`).
- `PUT /admin/submissions/{id}` — body `{"status":"reviewed","admin_notes":"..."}`.
- `DELETE /admin/submissions/{id}` — admin role only.

### Media

- `GET /admin/media`
- `POST /admin/media` — multipart form fields `file` and optional `alt_text`. JPEG, PNG and WebP only; size limit `MAX_UPLOAD_MB` (default 10 MB); random filename; stored in Supabase Storage when configured (local disk in development) and served through `/media/{filename}` so the bucket can remain private.
- `PATCH /admin/media/{id}` — body `{"alt_text":"..."}`.
- `DELETE /admin/media/{id}` — admin role only; removes the database record and stored file.

### Administrators (admin role)

- `GET /admin/users`, `POST /admin/users`
- `PUT /admin/users/{id}`
- `DELETE /admin/users/{id}`

Fields: `email`, `name`, `role` (`admin`/`editor`), `password` (required on create, min 10 chars; optional on update), `is_active`. The last active administrator cannot be demoted, deactivated or deleted, and an administrator cannot delete their own account.
