# Repository Guidelines

## Project Structure & Module Organization
- Root is a Go module (`go.mod`).
- Suggested layout:
  - `cmd/trader/`: main entrypoint binaries (e.g., `go run ./cmd/trader`).
  - `internal/`: non-exported packages (e.g., `internal/exchange`, `internal/strategy`).
  - `pkg/`: reusable packages (e.g., `pkg/market`, `pkg/orders`).
  - `configs/`: sample app configs (e.g., `configs/example.yaml`).
  - `scripts/`: dev helpers (format, lint, CI hooks).
  - Tests live next to code as `*_test.go`.

## Build, Test, and Development Commands
- Init/Deps: `go mod tidy` — resolve and prune module deps.
- Build: `go build ./...` — compile all packages.
- Run: `go run ./cmd/trader` — run a CLI binary.
- Test (quick): `go test ./...` — run unit tests.
- Test (race+cover): `go test -race -cover ./...` — stricter checks.
- Vet: `go vet ./...` — static checks for common issues.
- Format: `gofmt -s -w .` or `go fmt ./...` — canonical formatting.
- Optional lint: `golangci-lint run` — if installed/configured.

## Coding Style & Naming Conventions
- Formatting: Always `gofmt`; no manual style deviations.
- Imports: Group stdlib | third-party | local; use `goimports` if available.
- Packages: lower-case, no underscores (e.g., `exchange`, not `ex_change`).
- Identifiers: exported `CamelCase`, unexported `camelCase`; receiver names short and meaningful.
- Errors: wrap with context (`fmt.Errorf("context: %w", err)`); avoid panics in library code.

## Testing Guidelines
- Framework: Go `testing` with table-driven tests.
- Names: `TestXxx` per package; helpers end with `helper`.
- Coverage: aim ≥70% for core packages; measure with `go test -coverprofile=coverage.out ./...` then `go tool cover -html=coverage.out`.

## Commit & Pull Request Guidelines
- Commits: follow Conventional Commits, e.g., `feat: add Binance futures adapter`.
- PRs: concise description, linked issue, test coverage for changes, notes on config/env impacts, and any CLI examples.
- CI: PRs should pass build, vet, format, and tests.

## Security & Configuration Tips
- Configuration via env vars (prefix `FUTURES_`) or `configs/*.yaml`; never commit secrets.
- Avoid logging credentials/keys; redact sensitive fields.
- Pin dependency versions; update via PR with changelog/impact summary.
