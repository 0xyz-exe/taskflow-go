# Technology Stack

- Go 1.27 stable (verified against official release feed), `net/http`, `ServeMux`, `encoding/json`, `context`, `database/sql`, `log/slog`.
- SQLite via `modernc.org/sqlite`: maintained pure-Go driver, CGO-free binary.
- Native HTML/CSS/JavaScript and Fetch API.
- OpenAPI 3.1 YAML.
- Go standard library test/httptest; GitHub Actions.

External dependency justification: SQLite driver supplies embedded SQLite without requiring CGO or external database service.