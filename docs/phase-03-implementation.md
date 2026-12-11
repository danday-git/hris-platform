# Phase 3: Core Foundation Implementation

## 1. Overview
This document summarizes the Phase 3 backend core foundation for **Rukuno** ("Harmony in Every Workplace."), built directly on the approved Phase 1 architecture (`docs/phase1-discovery-architecture.md`) and Phase 2 PostgreSQL 17 schema (`docs/database/` and `migrations/000001`..`000012`).

No HR business modules are implemented in this phase; all packages are structured to host domain modules cleanly under `internal/modules/` starting in Phase 4.

## 2. Package Structure (Clean Architecture + Modular Monolith)

| Path | Responsibility |
|---|---|
| `cmd/api/main.go` | API entrypoint with OS signal handling (`SIGINT`, `SIGTERM`) and graceful shutdown |
| `cmd/migrate/main.go` | Standalone `golang-migrate` CLI (`up`, `down`, `steps`, `version`, `force`) |
| `internal/app/app.go` | Dependency wiring, router assembly, and ordered lifecycle shutdown |
| `internal/config/` | Environment-based configuration with `development`, `staging`, and `production` validation |
| `internal/db/queries/` & `internal/db/gen/` | SQLC query definitions and generated `pgx/v5` repository code (`dbgen`) |
| `internal/infrastructure/database/` | `pgxpool.Pool` lifecycle, transaction manager (`WithinTransaction`), `golang-migrate` runner, health checks |
| `internal/infrastructure/cache/` | `go-redis/v9` client with ping health check and lifecycle shutdown |
| `internal/infrastructure/jobs/` | Background job `Queue` and `Worker` interfaces backed by Redis (`hibiken/asynq`) |
| `internal/infrastructure/storage/` | `ObjectStorage` abstraction with `local` filesystem driver and S3-compatible config adapter |
| `internal/infrastructure/email/` | `email.Service` abstraction with `log` (dev) and `smtp` (STARTTLS + PLAIN auth) senders |
| `internal/infrastructure/logging/` | `zerolog` structured logger (`console` in dev, JSON in staging/production) |
| `internal/infrastructure/metrics/` | Atomic HTTP + runtime metrics collector with Prometheus text 0.0.4 and JSON output |
| `internal/transport/http/` | `chi` HTTP server, standard `/api/v1` response envelope, pagination/filtering/sorting, request validation |
| `internal/transport/http/middleware/` | Request ID, structured access logging + metrics, panic recovery, CORS, IP token-bucket rate limiter |
| `internal/transport/http/handlers/` | `/livez`, `/readyz`, `/healthz`, `/metrics`, `/api/v1/meta`, `/api/v1/openapi.yaml`, `/docs` |
| `api/openapi/` | Embedded OpenAPI 3.1 specification |

## 3. Configuration and Environment Profiles
Configuration is loaded exclusively from environment variables via `config.Load()` (see `.env.example`). Secrets are never hardcoded.

- **Development (`APP_ENV=development`)**: console logging (`debug`), localhost CORS defaults.
- **Staging (`APP_ENV=staging`)**: JSON logging (`info`), explicit CORS origins recommended.
- **Production (`APP_ENV=production`)**: strict startup validation enforces `LOG_FORMAT=json`, explicit `CORS_ALLOWED_ORIGINS` (disallowing `*` with credentials), and `MIGRATIONS_AUTO_RUN=false` (migrations run via dedicated CI/CD or `migrate` container).

## 4. Database, SQLC, and Migrations
- **Connection Pool**: `pgxpool.Pool` configured with `MaxConns`, `MinConns`, `MaxConnLifetime`, `MaxConnIdleTime`, `HealthCheckPeriod`, and `ConnectTimeout`.
- **SQLC Integration**: `sqlc generate` compiles all Phase 2 SQL migrations and `internal/db/queries/*.sql` into type-safe `internal/db/gen` (`dbgen`) using `pgx/v5`, `google/uuid`, and `shopspring/decimal`.
- **Transactions**: `database.TxManager.WithinTransaction` starts a transaction, binds `pgx.Tx` to `context.Context`, passes a tx-scoped `*dbgen.Queries`, rolls back on error or panic, and reuses an existing transaction if nested.
- **Migrations**: `database.Migrator` wraps `golang-migrate/migrate/v4` with the `pgx/v5` driver and is exposed via `cmd/migrate`.

## 5. API Standards and Observability
All `/api/v1` responses share a uniform JSON envelope (`success`, `data`, `meta`, `error`, `request_id`, `timestamp`):
- **Pagination, Filtering, Sorting**: `httptransport.ParseListQuery` parses `?page=&per_page=&sort=&order=&filter[k]=v` against explicit column allowlists.
- **Validation**: `httptransport.Validator.DecodeAndValidate` bounds request body size, rejects unknown JSON fields, and returns field-level errors via `go-playground/validator/v10`.
- **Probes & Metrics**:
  - `GET /livez`: process liveness (200 OK).
  - `GET /readyz` & `GET /healthz`: PostgreSQL + Redis checks (200 OK or 503 Service Unavailable with per-dependency status).
  - `GET /metrics`: Prometheus text format (or `?format=json`).
  - `GET /api/v1/openapi.yaml` & `GET /docs`: embedded OpenAPI 3.1 spec and Swagger UI.

## 6. Running Locally and with Docker Compose

### Docker Compose
```bash
cp .env.example .env
docker compose up --build
```
The `migrate` service runs `rukuno-migrate up` after PostgreSQL passes its health check; `api` starts once PostgreSQL, Redis, and `migrate` succeed.

### Local Go Toolchain
```bash
export DATABASE_URL="postgres://rukuno:change_me_local_only@localhost:5432/rukuno_dev?sslmode=disable"
export REDIS_ADDR="127.0.0.1:6379"
go run ./cmd/migrate up
go run ./cmd/api
```

### Automated Tests
```bash
go test -race ./...
# With PostgreSQL integration & migration tests:
TEST_DATABASE_URL="postgres://..." go test -race -v ./...
```
