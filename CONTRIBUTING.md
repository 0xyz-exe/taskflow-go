# Contributing

1. Fork and branch from `main`.
2. Make focused changes; add standard-library tests.
3. Run `go fmt ./...`, `go vet ./...`, `go test ./...`, `go build ./cmd/api`.
4. Describe behavior and verification in your pull request.
5. Never include `.env`, database files, build outputs or credentials.

Keep the beginner-friendly native Go design. No web framework or paid service dependencies.