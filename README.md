# Shortlink Mini

A compact URL shortener you can read end-to-end in one sitting. It is built with **Go**, **SQLite**, plain **HTML/CSS**, and **Alpine.js** — no frontend build step, no ORM, and no C compiler.

Built as a college mini-project. The goal is to show how a real shortener works: random Base62 codes, a unique index, custom aliases, `302` redirects, and an atomic click counter.

## Features

- Create short links with a random 7-character Base62 code or your own alias
- `GET /{code}` redirects with `302 Found` and increments the click counter in one SQL statement
- Admin login with a signed, `HttpOnly` session cookie
- Alpine.js dashboard: stats, search, create, copy, delete
- One SQLite file, created and migrated automatically on startup
- Small test suite for the store, auth, and HTTP flow

## Stack

| Layer | Choice |
| --- | --- |
| Language | Go 1.26+ |
| Database | SQLite via `modernc.org/sqlite` (pure Go) |
| HTTP | `net/http` standard library |
| UI | Plain HTML + Alpine.js 3.17 |
| Styling | One handwritten `app.css` |

## Run it

```bash
cd url-shortner-mini
go run .
```

Open <http://localhost:8080> and sign in with the default password `admin`.

The database is created at `./data/links.db` on first run. Delete that file to reset the app.

## Configuration

Set environment variables before `go run .`:

| Variable | Default | Purpose |
| --- | --- | --- |
| `PORT` | `8080` | HTTP port |
| `DB_PATH` | `./data/links.db` | SQLite file location |
| `ADMIN_PASSWORD` | `admin` | Dashboard password |
| `SESSION_SECRET` | derived from the password | HMAC key for session cookies |
| `BASE_URL` | `http://localhost:$PORT` | Used to build the `short_url` in API responses |

Example:

```bash
ADMIN_PASSWORD=letmein SESSION_SECRET=change-me PORT=9000 go run .
```

## API

All management endpoints require the session cookie from `POST /api/login`.

| Method | Path | Auth | Description |
| --- | --- | --- | --- |
| `POST` | `/api/login` | no | `{ "password": "..." }` → sets session cookie |
| `POST` | `/api/logout` | no | Clears the session cookie |
| `GET` | `/api/links` | yes | List links, newest first |
| `POST` | `/api/links` | yes | `{ "url": "...", "alias": "...", "title": "..." }` |
| `DELETE` | `/api/links/{code}` | yes | Delete a link |
| `GET` | `/{code}` | no | Redirect to the target URL |

Example session:

```bash
curl -c cookies.txt -H 'Content-Type: application/json' \
  -d '{"password":"admin"}' http://localhost:8080/api/login

curl -b cookies.txt -H 'Content-Type: application/json' \
  -d '{"url":"https://go.dev","alias":"golang","title":"Go"}' \
  http://localhost:8080/api/links

curl -i http://localhost:8080/golang
```

A link is returned as JSON:

```json
{
  "id": 1,
  "code": "golang",
  "short_url": "http://localhost:8080/golang",
  "target_url": "https://go.dev",
  "title": "Go",
  "click_count": 0,
  "last_clicked_at": null,
  "created_at": "2026-12-11T10:00:00Z"
}
```

Errors use `{ "error": "..." }` and include a `field` for validation failures:

```json
{ "error": "must start with http:// or https://", "field": "url" }
```

## Project layout

```
url-shortner-mini/
├── main.go                     # config, database startup, HTTP server
├── internal/
│   ├── config/config.go        # environment variables
│   ├── model/link.go           # Link type, validation, reserved aliases
│   ├── shortcode/shortcode.go  # crypto/rand Base62 generator
│   ├── store/store.go          # SQLite queries and atomic click counter
│   ├── auth/auth.go            # login, signed cookie, middleware
│   └── handler/handler.go      # JSON API, redirect, static pages
└── web/
    ├── app.html                # Alpine dashboard
    ├── login.html              # login form
    └── static/
        ├── css/app.css
        ├── js/app.js
        └── vendor/alpine.min.js
```

## How it works

### Short codes

When you do not provide an alias, the server generates seven random characters from the Base62 alphabet using `crypto/rand`. The `code` column is `UNIQUE`, so a collision is rejected by SQLite. The handler retries with a new code up to five times.

Custom aliases are validated (`^[a-z0-9][a-z0-9_-]{2,31}$`) and a small reserved list keeps names like `api`, `login`, and `static` free for routes.

### Atomic click counting

Redirecting and counting happen in one statement:

```sql
UPDATE links
SET click_count = click_count + 1, last_clicked_at = ?
WHERE code = ? AND is_active = 1
RETURNING target_url
```

`click_count + 1` is evaluated by the database, not the application, so concurrent visitors cannot overwrite each other's counts. `RETURNING` gives us the target URL in the same round trip. This is why the redirect uses `302 Found` instead of `301 Moved Permanently`: browsers cache permanent redirects and would skip the server (and the count) on later visits.

### Sessions

`POST /api/login` compares the password in constant time and sets a cookie shaped like:

```
<expiry-unix>.<random>.<HMAC-SHA256(secret, expiry.random)>
```

The server only needs to recompute the HMAC and check the expiry. There is no session table. Leave `SESSION_SECRET` empty for local development and the app derives one from the password.

## Tests

```bash
go test ./...
go vet ./...
```

The store test fires 50 concurrent clicks at one link and asserts the counter lands exactly on 50.

## Before deploying

This is a learning project, so a few production concerns are intentionally left out:

- Set a strong `ADMIN_PASSWORD` and an explicit `SESSION_SECRET`
- Serve over HTTPS (the session cookie is not marked `Secure` locally)
- Add rate limiting on login and link creation
- Add CSRF tokens if you grow the forms beyond same-origin `fetch`
- Put backups around `data/links.db` (or move to Postgres for multiple writers)

Ideas to extend it: link expiry, maximum clicks, enable/disable, per-day click charts, and referrer tracking.
