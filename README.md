# go-url-shortener

A small URL shortener written in Go, backed by [Neon](https://neon.tech) Postgres. Built as a learning project — practicing idiomatic Go (stdlib `net/http` patterns via `chi`, `pgx` for Postgres, table-driven tests) with a real serverless Postgres backend.

## Architecture

```
cmd/server/main.go     entrypoint: config -> DB pool -> router -> HTTP server, graceful shutdown
internal/config        env var loading
internal/store         pgx-backed data access (links, clicks)
internal/shortener     short code generation + validation (pure, no DB)
internal/linksvc       shared "create a link" orchestration, used by both the JSON API and the web UI
internal/httpapi       chi router + JSON API handlers
internal/web           htmx-driven web UI: templates, static assets, form/redirect handlers
migrations             golang-migrate SQL migrations
```

**Data model**: a `links` table (short code -> URL) and a `clicks` table (one row per redirect, with referrer/user agent). Click counts and last-seen are computed with an aggregate query rather than a denormalized counter column.

**Short codes**: a random 7-character base62 string by default, generated with `crypto/rand` and retried on the rare collision (unique DB constraint). Callers can also supply a `custom_code` alias, which is validated and inserted directly, returning `409` on collision.

## Setup

1. **Go**: requires Go 1.26+ (`go version`).
2. **Neon CLI** (optional, only needed to manage the database): `brew install neonctl`.
3. **golang-migrate**: `brew install golang-migrate`.
4. **Database**: this project connects to a Neon project (see `.env.example`). Copy it to `.env` and fill in your own connection strings:
   ```
   cp .env.example .env
   ```
   Use `DATABASE_URL` (pooled, `-pooler` host) for the app, and `DATABASE_URL_UNPOOLED` (direct host) for migrations — Neon's pooled connections don't support the session semantics migrations rely on.
5. **Run migrations**:
   ```
   make migrate-up
   ```
6. **Run the server**:
   ```
   make run
   ```
   Listens on `PORT` (default `8080`).

## API

- `POST /api/links` — create a short link.
  ```
  curl -X POST localhost:8080/api/links -d '{"url":"https://example.com"}'
  curl -X POST localhost:8080/api/links -d '{"url":"https://example.com","custom_code":"my-link"}'
  ```
  Returns `201` with `{short_code, short_url, long_url, created_at}`. `400` on an invalid URL/alias, `409` if `custom_code` is taken.

- `GET /{code}` — `302` redirect to the target URL, records a click.
  ```
  curl -i localhost:8080/<code>
  ```

- `GET /api/links/{code}` — link details and click stats.
  ```
  curl localhost:8080/api/links/<code>
  ```
  Returns `{short_code, long_url, created_at, click_count, last_clicked_at}`.

- `GET /healthz` — `200` if the DB is reachable, `503` otherwise.

## Web UI

`GET /` serves a browser UI: a form to create a short link, a table of every link created so far (short code, target URL, click count, last click), and a per-row "Refresh" button. It's built with [htmx](https://htmx.org) — the form and refresh button swap in server-rendered HTML fragments (`internal/web/templates`) without a page reload or any client-side JS framework.

`htmx.min.js` is vendored into `internal/web/static/` (downloaded once from the official htmx distribution) and embedded into the Go binary via `go:embed`, rather than loaded from a CDN — no external asset dependency at runtime, and it works the same in the container build.

## Testing

```
make test
```

Unit tests (`internal/shortener`) need no database. Integration tests (`internal/store`, `internal/linksvc`, `internal/httpapi`, `internal/web`) run against the `DATABASE_URL` in `.env` / the environment and skip automatically if it isn't set. They clean up the rows they create.

## Docker

```
make docker-build
docker run --env-file .env -p 8080:8080 go-url-shortener
```

Migrations are **not** run automatically on container start — run `make migrate-up` against the target database before deploying a new image.

## Possible next steps

- Async click recording (goroutine + buffered channel) instead of writing synchronously in the redirect handler.
- Rate limiting on `POST /api/links`.
- Link expiration and user accounts, if this grows beyond a learning project.
