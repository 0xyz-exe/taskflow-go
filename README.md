# TaskFlow

Lightweight task management REST API built with native Go, SQLite, middleware, validation and automated tests. Beginner-friendly; no web framework.

## Project Preview

![TaskFlow Dashboard](docs/screenshots/dashboard-desktop.png)

## Screenshots

### Dark mode
![TaskFlow dark dashboard](docs/screenshots/dashboard-dark.png)

### Mobile dashboard
![TaskFlow mobile dashboard](docs/screenshots/dashboard-mobile.png)

### API documentation entry
![TaskFlow API docs](docs/screenshots/api-documentation.png)

### Live API response
![TaskFlow API response](docs/screenshots/api-response.png)

### Create and edit forms
![Create task](docs/screenshots/create-task.png)
![Edit task](docs/screenshots/edit-task.png)

### Filtered tasks
![Filtered task list](docs/screenshots/task-filtering.png)

> Authentication is out of scope. Bind to loopback for local use. Do not expose this writable API publicly without authentication, abuse controls and persistent storage.

## Features

CRUD tasks; search/filter/sort/paginate; status and priority validation; SQLite persistence; bounded rate limiter; request limits; security headers; health/readiness; browser demo; OpenAPI specification.

## Stack and design

Go `net/http` + `ServeMux`; `database/sql`; pure-Go SQLite driver `modernc.org/sqlite` (CGO-free build); vanilla HTML/CSS/JS. Transport, validation and SQL are kept in a compact beginner-oriented API package. No external HTTP framework.

## Quick start

Install a supported stable Go version (CI currently targets Go 1.27).

```sh
git clone https://github.com/0xyz-exe/taskflow-go.git
cd taskflow-go
go mod download
go run ./cmd/api
```

Default bind: `127.0.0.1:8080`; database: `./data/taskflow.db`. Open <http://127.0.0.1:8080/>. API docs entry: <http://127.0.0.1:8080/docs>; specification: `/openapi.yaml`.

## Configuration

Environment variables are read directly; `.env` files are not loaded. Copy `.env.example` and export values in your shell. Defaults: `APP_ENV=development`, `APP_HOST=127.0.0.1`, `APP_PORT=8080`, `DATABASE_PATH=./data/taskflow.db`, `RATE_LIMIT_ENABLED=true`, `RATE_LIMIT_RPS=10`, `RATE_LIMIT_BURST=20`. Some sample values are reserved for future configuration and not yet consumed (`LOG_LEVEL`, `MAX_REQUEST_BODY_BYTES`, `CORS_ALLOWED_ORIGINS`).

## API

| Method | Path | Purpose |
|---|---|---|
| GET | `/health` | Process health |
| GET | `/ready` | SQLite readiness |
| GET/POST | `/api/v1/tasks` | List/create |
| GET/PUT/PATCH/DELETE | `/api/v1/tasks/{id}` | Read/replace/partial update/delete |
| GET | `/docs` | API docs entry page |
| GET | `/openapi.yaml` | OpenAPI 3.1 spec |
| GET | `/` | Demo UI |

List parameters: `page`, `limit` (max 100), `status`, `priority`, `search`, `sort_by`, `order`. Fields: `title` (150 chars), `description` (2000 chars), status `pending|in_progress|completed`, priority `low|medium|high`, optional RFC3339 `due_date`. JSON responses follow `{success,data,meta}` / `{success:false,error}`. Delete returns empty 204. Example:

```sh
curl -s 'http://127.0.0.1:8080/api/v1/tasks?status=pending&page=1&limit=10'
curl -s -X POST http://127.0.0.1:8080/api/v1/tasks -H 'Content-Type: application/json' -d '{"title":"Learn Go","priority":"high"}'
```

## Tests and build

```sh
go fmt ./...
go vet ./...
go test ./...
go test -race ./... # cgo-capable toolchain required
go test -coverprofile=coverage.out ./...
go build ./cmd/api
npm ci
npx playwright install chromium
npm run test:e2e
```

Local Windows CGO-disabled run: Go tests pass. Package coverage remains below the requested 80% target. GitHub Actions CI passed, including race detection on Linux. The Playwright suite exercises create, complete, search, filtering, empty state, edit, delete, themes, docs and responsive layout against the local API.

## Docker

```sh
docker build -t taskflow-go .
docker run --rm -p 127.0.0.1:8080:8080 -v taskflow-data:/data -e DATABASE_PATH=/data/taskflow.db taskflow-go
```

Local image build and container smoke tests passed. Use persistent storage; don't expose an unauthenticated writable deployment.

## Security and limitations

Parameterized SQL, strict JSON fields, bounded body, same-origin UI, no forwarded-IP trust, safe DOM text rendering, limited in-memory token-bucket clients. No authentication/authorization, configurable CORS, structured request IDs or full Swagger UI. SQLite is a single-writer local database. Do not expose a shared writable public instance. `go.sum` records driver transitive modules.

## Repository details

| Field | Value |
|---|---|
| Repository | [0xyz-exe/taskflow-go](https://github.com/0xyz-exe/taskflow-go) |
| Visibility | Public |
| Default branch | `main` |
| Maintainer | [0xyz-exe](https://github.com/0xyz-exe) |
| License | [MIT](LICENSE) |
| CI | [GitHub Actions](https://github.com/0xyz-exe/taskflow-go/actions/workflows/ci.yml) |
| Demo | None; run locally |

## License

MIT; see [LICENSE](LICENSE).
