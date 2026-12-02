# HTTP API

Base URL: server root (default `http://localhost:8080`). JSON bodies use `Content-Type: application/json`.

Public reads generally omit cookies. **Admin** routes require a valid session cookie (name from `SESSION_COOKIE_NAME`, default `parbin_session`). The frontend sends cookies by using `fetch` with `credentials: "include"` (see `frontend/src/lib/api.ts`).

## Health

| Method | Path | Auth | Description |
| ------ | ---- | ---- | ----------- |
| GET | `/healthz` | No | Liveness: `{ "status": "ok" }` |

## Tags

| Method | Path | Auth | Description |
| ------ | ---- | ---- | ----------- |
| GET | `/api/tags` | No | All catalog tags, ordered by `name`. **200** `{ "tags": [ { "id", "name" } ] }` |

Tags are a first-class table. Event and suggestion create/update bodies still send `tags` as string names; the API finds or creates a row for each exact name (after trim). Existing case or spelling variants are kept as separate rows. At most **6** tags are accepted per event or suggestion.

## Events (public read; admin write)

| Method | Path | Auth | Description |
| ------ | ---- | ---- | ----------- |
| GET | `/api/events` | No | Published events with `starts_at` on or after **today** in `APP_TIMEZONE`, soonest first. |
| GET | `/api/events/past` | No | Up to **10** most recent past events (before today in `APP_TIMEZONE`), most recent first. |
| GET | `/api/events/:id` | No | Single published event by UUID (for deep links). |
| POST | `/api/events` | Admin | Create event. **201** `{ "event": { ... } }` |
| PUT | `/api/events/:id` | Admin | Update event. **200** `{ "event": { ... } }` |

### Event JSON shape

Responses use the following fields (Go struct tags in `internal/httpapi/router.go`):

| Field | Type | Notes |
| ----- | ---- | ----- |
| `id` | string | UUID |
| `title` | string | |
| `description` | string | |
| `date` | string | Start in app timezone, format `2006-01-02T15:04:05` (no `Z` suffix) |
| `endDate` | string | End, same format |
| `location` | string | |
| `image` | string | Image URL |
| `tags` | string[] | Tag names resolved from the `tags` table; max 6 |
| `sourceEventPage` | string \| null | Canonical URL of the external event page (optional) |

**Create / update / suggestion body** (same keys for POST/PUT bodies):

```json
{
  "title": "string",
  "description": "string",
  "date": "string",
  "endDate": "string",
  "location": "string",
  "image": "string",
  "tags": ["string"],
  "sourceEventPage": "string"
}
```

`sourceEventPage` is optional on create/update bodies. Deduplication by URL is left to callers (e.g. the scraper uses `GET /api/event-suggestions/source-urls`); the API does not enforce uniqueness on this field.

List endpoints return `{ "events": [ ... ] }`. Single event returns `{ "event": { ... } }`.

## Admin dashboard

| Method | Path | Auth | Description |
| ------ | ---- | ---- | ----------- |
| GET | `/api/admin/dashboard` | Admin | Timezone-aware aggregations over `events` and `event_suggestions`. |

### Dashboard JSON shape

Top-level object (not wrapped):

| Field | Type | Notes |
| ----- | ---- | ----- |
| `timezone` | string | `APP_TIMEZONE` used for month/weekday buckets |
| `summary` | object | Totals, queue size, approval rate, average review hours |
| `eventsByMonth` | `{ month, count }[]` | Last 12 months of published events by `starts_at` (`YYYY-MM`, zero-filled) |
| `suggestionsByMonth` | `{ month, pending, approved, rejected }[]` | Last 12 months of suggestions by `created_at` |
| `topTags` | `{ label, count }[]` | Up to 10 tags on published events |
| `topLocations` | `{ label, count }[]` | Up to 8 event locations (`Unspecified` when empty) |
| `eventsByWeekday` | `{ label, count }[]` | Sun–Sat start-day counts |
| `eventSourceMix` | `{ label, count }[]` | `Sourced` (has `sourceEventPage`) vs `Manual` |
| `suggestionSourceMix` | `{ label, count }[]` | `Sourced` vs `Community` |
| `suggestionStatusMix` | `{ label, count }[]` | `Pending` / `Approved` / `Rejected` |

`summary` fields:

| Field | Type | Notes |
| ----- | ---- | ----- |
| `totalEvents` | number | All published events |
| `upcomingEvents` | number | `starts_at` on or after today in `APP_TIMEZONE` |
| `pastEvents` | number | Before today |
| `eventsWithSourcePage` / `eventsWithoutSourcePage` | number | Catalog origin |
| `totalSuggestions` | number | All suggestion rows |
| `pendingSuggestions` / `approvedSuggestions` / `rejectedSuggestions` | number | Pipeline counts |
| `sourcedSuggestions` / `communitySuggestions` | number | Suggestion origin |
| `approvalRate` | number \| null | Approved / (approved + rejected); `null` if none reviewed |
| `avgReviewHours` | number \| null | Mean hours from `created_at` to `reviewed_at`; `null` if none reviewed |

## Event suggestions (public create; admin review)

| Method | Path | Auth | Description |
| ------ | ---- | ---- | ----------- |
| GET | `/api/event-suggestions/source-urls` | No | Distinct non-null `source_event_page` values from events and suggestions. **200** `{ "urls": [ "https://..." ] }` |
| POST | `/api/event-suggestions` | No | Submit a suggestion. **201** `{ "suggestion": { ... } }` |
| GET | `/api/admin/event-suggestions` | Admin | List suggestions. **200** `{ "suggestions": [ ... ] }` |
| POST | `/api/admin/event-suggestions/:id/approve` | Admin | Approve: creates/links event. **200** `{ "suggestion": { ... }, "event": { ... } }` |
| POST | `/api/admin/event-suggestions/:id/reject` | Admin | **200** `{ "suggestion": { ... } }` |

### Suggestion JSON shape

Extends event-like fields with:

| Field | Type | Notes |
| ----- | ---- | ----- |
| `status` | string | `pending`, `approved`, or `rejected` |
| `sourceEventId` | string \| null | Present when tied to an existing event |
| `sourceEventPage` | string \| null | External event URL when set |
| `createdAt` | string | Datetime in app timezone format |
| `reviewedAt` | string \| null | |
| `reviewedBy` | string \| null | Admin id |

## Auth (admin)

Admins must use an authenticator app (TOTP, 6 digits, 30-second period). The
password step never issues a session by itself. It returns a short-lived
`mfaToken` (5 minutes by default) that must be exchanged either for an MFA
verification or, when the admin has no authenticator yet, for a setup flow.

| Method | Path | Auth | Description |
| ------ | ---- | ---- | ----------- |
| POST | `/api/auth/login` | No | Body: `{ "email": "...", "password": "..." }`. **200** `{ "mfaToken", "mfaSetupRequired", "expiresAt" }`. Does not set a cookie. |
| POST | `/api/auth/mfa/setup` | No* | Body: `{ "mfaToken" }` from a login where `mfaSetupRequired` is `true`. Generates a secret and returns **200** `{ "secret", "otpauthUrl" }`. |
| POST | `/api/auth/mfa/setup/confirm` | No* | Body: `{ "mfaToken", "code" }`. Enables MFA, sets the session cookie, returns **200** `{ "admin": { ... } }`. |
| POST | `/api/auth/mfa/verify` | No* | Body: `{ "mfaToken", "code" }`. Sets the session cookie, returns **200** `{ "admin": { ... } }`. |
| POST | `/api/auth/mfa/disable` | Admin | Body: `{ "code" }` from the current authenticator. Clears MFA, invalidates all sessions, clears the cookie. **204** |
| POST | `/api/auth/mfa/reset` | Admin | Body: `{ "code" }`. Clears MFA, invalidates all sessions, clears the cookie, and returns a fresh setup challenge: **200** `{ "mfaToken", "mfaSetupRequired": true, "expiresAt" }`. |
| POST | `/api/auth/logout` | No* | Invalidates session; clears cookie. **204** empty body |
| GET | `/api/auth/me` | Admin | **200** `{ "admin": { ... } }` |

\*The MFA endpoints use the challenge token instead of a session cookie. Logout
uses the session cookie if present.

Admin JSON: `{ "id", "email", "mfaEnabled", "createdAt" }`. `createdAt` is
RFC3339. `otpauthUrl` can be rendered as a QR code; `secret` is the base32 key
for manual entry.

To reset an admin manually (for example when the authenticator device is lost):

```sql
UPDATE admins
SET mfa_secret = NULL, mfa_enabled = FALSE, mfa_enrolled_at = NULL
WHERE email = 'admin@parbin.local';

DELETE FROM sessions WHERE admin_id = (
  SELECT id FROM admins WHERE email = 'admin@parbin.local'
);
```

The next login is forced through the setup flow again.

## Error responses

Non-2xx responses are typically JSON:

```json
{ "error": "message" }
```

Common status codes:

| Status | Meaning |
| ------ | ------- |
| 400 | Validation / bad body (`ErrValidation`) |
| 401 | Missing or invalid session, bad login credentials, invalid MFA code or expired challenge |
| 404 | Event or suggestion not found |
| 409 | Conflict (e.g. suggestion already processed) |
| 429 | Too many MFA attempts (reserved; no limit is enforced yet) |
| 500 | Server error |

## CORS

Configured in `internal/httpapi/router.go`:

- **AllowOrigins**: `FRONTEND_ORIGIN`
- **Browser extensions**: when `CORS_ALLOW_BROWSER_EXTENSIONS` is `true` (the default), origins starting with `chrome-extension://`, `moz-extension://`, `safari-extension://` or `ms-browser-extension://` are also allowed, but only on `/healthz`, `/api/tags`, `/api/event-suggestions` and `/api/event-suggestions/source-urls`. Other routes return **403** for those origins. This is what the extension in `extension/` uses.
- **Methods**: GET, POST, PUT, OPTIONS
- **Headers**: `Content-Type`
- **AllowCredentials**: true

Suggestion `date` / `endDate` also accept RFC 3339 with an offset (e.g. `2026-07-16T23:00:00.000Z`). The extension sends that form; values without an offset are read in `APP_TIMEZONE`.

## Environment (backend)

See [README.md](../README.md) for the full table. Required for the API process: `DATABASE_URL`, `SESSION_SECRET`.

---

If you add or change routes, payloads, or env vars, update this file and the root **README.md** (see [Agents](./agents.md)).
