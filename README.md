<div align="center">

# Rukuno

**Harmony in Every Workplace.**

Bringing people, processes, and workplaces together.

A multi-tenant, multi-company HRIS for Indonesian organizations, built as a Go modular monolith with a single Flutter client for Web, iOS, Android, macOS, Windows, and Linux.

English · Bahasa Indonesia · 简体中文 · 日本語 · Español

[![CI/CD](https://github.com/danday-git/hris-platform/actions/workflows/ci-cd.yml/badge.svg?branch=main)](https://github.com/danday-git/hris-platform/actions/workflows/ci-cd.yml)
![Go](https://img.shields.io/badge/Go-1.27-00ADD8?logo=go&logoColor=white)
![Flutter](https://img.shields.io/badge/Flutter-stable-02569B?logo=flutter&logoColor=white)
![PostgreSQL](https://img.shields.io/badge/PostgreSQL-17-4169E1?logo=postgresql&logoColor=white)
![OpenAPI](https://img.shields.io/badge/OpenAPI-3.1-6BA539?logo=openapiinitiative&logoColor=white)
![Status](https://img.shields.io/badge/status-conditional%20go-orange)

[Features](#features) · [Architecture](#architecture) · [Getting started](#getting-started) · [Testing](#testing) · [Deployment](#deployment) · [Documentation](#documentation)

</div>

### HR administrator

Review workforce totals, hiring progress and onboarding, then open the approval inbox.

<p align="center">
  <img src="docs/assets/rukuno-1200.png" alt="HR dashboard on desktop with hiring, attendance and onboarding" width="72%">
  &nbsp;
  <img src="docs/assets/rukuno-390.png" alt="HR dashboard on mobile with company totals" width="21%">
</p>

### Employee self-service

Check today's hours, browse the week's attendance and open leave or notifications without loading company reports.

<p align="center">
  <img src="docs/assets/rukuno-employee-1200.png" alt="Employee home on desktop with personal time tracker and weekly calendar" width="72%">
  &nbsp;
  <img src="docs/assets/rukuno-employee-390.png" alt="Employee home on mobile with check-in and check-out times" width="21%">
</p>
<p align="center"><sub>Both views use Flutter test data. Available panels and actions depend on company permissions.</sub></p>

---

## Project status

> [!IMPORTANT]
> Rukuno is **ready for staging and pilot use**. Production go-live is **conditional** and must not happen until the items below are signed off. See the [GO / NO-GO report](docs/production/go-no-go-report.md).

| Area | Status |
|---|---|
| Backend modules, database schema, REST API | Implemented with unit and PostgreSQL integration tests |
| Flutter client (all six platforms) | Implemented, widget tested, Web build verified in CI |
| CI (format, vet, race tests, build, vulnerability scan, Flutter test and build) | Passing on `main` |
| Statutory payroll tables (PPh 21 TER, BPJS caps) | Must be loaded and verified by a qualified payroll and tax officer |
| UAT, payroll parallel run, stakeholder acceptance | Pending |
| Production infrastructure and secrets | Pending |

## Features

Use the globe on the login screen or in the app header to change the interface language. Rukuno remembers your choice on this device.

| Domain | Highlights |
|---|---|
| **Identity and access** | Argon2id passwords, JWT access tokens, rotating refresh tokens, RBAC with company-scoped permissions, audit logging |
| **Organization** | Tenants, companies, branches, departments, designations |
| **Employees** | Directory, profiles, lifecycle actions, effective-dated employment history |
| **Attendance and shifts** | Check-in and check-out, shift schedules, corrections, late and overtime tracking |
| **Leave** | Leave types, policies, allocations, ledger-based balances, applications |
| **Workflow and approvals** | Versioned workflows, sequential, parallel, and conditional steps, delegation, approval inbox |
| **Notifications** | In-app and email channels, templates, user preferences, bounded retries |
| **Payroll and compensation** | Salary structures and assignments, PPh 21 TER (gross, net, gross-up), BPJS with wage caps, THR, overtime, proration, immutable finalized runs, payslips |
| **Recruitment** | Requisitions, openings, candidates, pipelines, interviews, offers, offer-to-employee conversion |
| **Performance** | Cycles, goals, KPIs, self, manager, and peer reviews with anonymous feedback that hides the author |
| **Expenses** | Categories, claims and items, configurable limits, duplicate detection, reimbursement tracking |
| **Documents** | Categories, object storage uploads, versions, expiry tracking |
| **Training** | Programs, sessions, enrollment, attendance, certifications |
| **Reports and analytics** | Headcount, attendance, leave, payroll, recruitment, performance, expense, and training summaries |
| **Employee self-service** | Personal attendance, leave requests, payslips, expense claims, notifications, approval status |

Statutory rates are **never hardcoded**. Tax and BPJS rules are stored as effective-dated configuration so regulation changes do not require a release.

## Architecture

```mermaid
flowchart LR
    subgraph Clients["Flutter client"]
        W[Web] --- M[iOS / Android] --- D[macOS / Windows / Linux]
    end
    Clients -->|HTTPS, JWT, X-Company-ID| P[Caddy reverse proxy]
    P --> A["Go API (chi)<br/>modular monolith"]
    A --> PG[(PostgreSQL 17)]
    A --> R[(Redis 7)]
    R --> J[Asynq jobs]
    A --> S[(Local or S3 storage)]
    A --> E[SMTP]
```

- **Modular monolith.** Each domain lives in `internal/modules/<domain>` with its own service and HTTP handler. Domain logic stays independent from transport.
- **Data access.** Type-safe queries generated by [sqlc](https://sqlc.dev) on top of `pgx/v5`, with versioned SQL migrations managed by `golang-migrate`.
- **Multi-tenancy.** Shared schema isolated by `tenant_id` and `company_id`, enforced in the application layer on every query.
- **API contract.** OpenAPI 3.1 specification embedded in the binary and served at runtime.
- **Client.** One Flutter codebase with a centralized API client, automatic token refresh, persisted sessions, and permission-aware navigation. Frontend checks never replace backend authorization.

Design decisions and trade-offs are documented in [Phase 1: Discovery and Architecture](docs/phase1-discovery-architecture.md) and [Database Architecture](docs/database/01-database-architecture.md).

### Tech stack

| Layer | Technology |
|---|---|
| Backend | Go 1.27, chi v5, pgx v5, sqlc, golang-migrate, Asynq, zerolog |
| Data | PostgreSQL 17, Redis 7, local disk or S3-compatible object storage |
| Client | Flutter (Web, iOS, Android, macOS, Windows, Linux), Plus Jakarta Sans |
| Delivery | Docker, Docker Compose, Caddy (automatic HTTPS), GitHub Actions |

## Repository structure

```text
.
├── api/openapi/        OpenAPI 3.1 specification (embedded in the API binary)
├── app/                Flutter client for all platforms
├── cmd/
│   ├── api/            HTTP API server
│   ├── migrate/        Database migration CLI
│   ├── import/         CSV and Excel migration validator with preview
│   └── reconcile/      Payroll parallel-run reconciliation CLI
├── deploy/             Production Docker Compose and Caddyfile
├── docs/               Architecture, phase, database, production, and go-live docs
├── internal/
│   ├── app/            Application wiring and routing
│   ├── config/         Environment-based configuration
│   ├── db/             sqlc queries and generated code
│   ├── modules/        Domain modules (iam, employee, attendance, leave, payroll, ...)
│   └── transport/      HTTP middleware and response helpers
├── migrations/         Versioned SQL migrations
└── scripts/            Database backup and restore scripts
```

## Getting started

### Prerequisites

- [Go](https://go.dev/dl/) 1.27.5 or newer
- [Flutter](https://docs.flutter.dev/get-started/install) stable (Dart SDK 3.14 or newer)
- [Docker](https://docs.docker.com/get-docker/) with Compose v2, or local PostgreSQL 17 and Redis 7
- [sqlc](https://docs.sqlc.dev/en/latest/overview/install.html), only when changing SQL queries

### 1. Configure the environment

```bash
git clone https://github.com/danday-git/hris-platform.git
cd hris-platform
cp .env.example .env
```

Edit `.env` and set at least `JWT_SECRET` to a random value of 32 or more characters. Never commit `.env`.

### 2. Start PostgreSQL and Redis

```bash
docker compose up -d postgres redis
```

Docker Compose reads `POSTGRES_USER`, `POSTGRES_PASSWORD`, and `POSTGRES_DB` from `.env`, so the database matches `DATABASE_URL`.

### 3. Run migrations and the API

```bash
set -a; source .env; set +a
make migrate-up
make run
```

The API listens on `http://localhost:8080`. Verify it with:

```bash
curl http://localhost:8080/readyz
```

### 4. Run the Flutter client

```bash
cd app
flutter pub get
flutter run -d chrome --web-port 5173 --dart-define=RUKUNO_API_URL=http://localhost:8080
```

Replace `chrome` with `macos`, `windows`, `linux`, or a connected iOS or Android device. For Web, the origin must be listed in `CORS_ALLOWED_ORIGINS` (port `5173` is included in `.env.example`). On the Android emulator, use `http://10.0.2.2:8080` as the API URL.

> [!NOTE]
> There is no public sign-up. The first tenant, company, and administrator account are provisioned by a system administrator. See the [administrator guide](docs/production/administrator-guide.md).

For a local fixture only, `APP_ENV=development go run ./scripts/demo.go` adds employee and manager accounts once to the existing local `rukuno_demo` database. It requires workspace `rukuno-demo`, company `RTN`, department `ENG`, leave type `ANNUAL`, the demo administrator, and two distinct passwords of at least 16 characters supplied via `DEMO_EMPLOYEE_PASSWORD` and `DEMO_MANAGER_PASSWORD`. Use a disposable database and remove it after testing. Never run this helper in a pilot or production environment.

Cross-origin web development keeps the session in memory. Use the same HTTPS origin for the Web client and API to test persistent sign-in. Web storage retains only the selected company for authentication, not tokens.

### Full stack with Docker Compose

```bash
make docker-up     # postgres, redis, migrations, and the API
make docker-down
```

## Development

| Command | Description |
|---|---|
| `make run` | Run the API locally |
| `make build` | Build `bin/rukuno-api` and `bin/rukuno-migrate` |
| `make test` | Run all Go tests with the race detector |
| `make sqlc` | Regenerate type-safe query code after editing `internal/db/queries` |
| `make migrate-up` / `make migrate-down` | Apply all pending migrations or roll back one migration |
| `make migrate-version` | Show the current schema version |

When changing the schema or endpoints, add a new migration in `migrations/`, regenerate sqlc code, and update [`api/openapi/openapi.yaml`](api/openapi/openapi.yaml) in the same change.

## API

| Endpoint | Purpose |
|---|---|
| `/api/v1/*` | Versioned REST API |
| `/docs` | Swagger UI |
| `/api/v1/openapi.yaml` | OpenAPI 3.1 specification |
| `/livez`, `/readyz` | Liveness and readiness probes (readiness checks PostgreSQL and Redis) |
| `/metrics` | Runtime metrics |

Authenticated requests send `Authorization: Bearer <access_token>`. Company-scoped endpoints also require `X-Company-ID`, which is checked against the caller's company permissions.

## Testing

```bash
# Backend: unit tests, plus PostgreSQL integration tests when TEST_DATABASE_URL is set
export TEST_DATABASE_URL="postgres://rukuno:change_me_local_only@localhost:5432/rukuno_test?sslmode=disable"
go vet ./...
go test -p 1 -count=1 -race ./...

# Payroll benchmark
go test -bench=BenchmarkPayrollCalculate1000Employees -benchmem ./internal/modules/payroll/

# Frontend
cd app
flutter analyze
flutter test
flutter build web --release
```

Create the `rukuno_test` database before running integration tests. CI runs the same checks on every push to `main`. See [`.github/workflows/ci-cd.yml`](.github/workflows/ci-cd.yml).

## Deployment

After provisioning the protected host as described in the [deployment guide](docs/production/deployment.md), build the same-origin Web client and run the release script from the repository root:

```bash
(cd app && flutter build web --release --dart-define=RUKUNO_API_URL=)
bash scripts/release.sh
```

Migrations run explicitly before each release (`MIGRATIONS_AUTO_RUN=false`). Follow the full [deployment guide](docs/production/deployment.md) for secrets, migrations, and post-deploy checks.

| Runbook | |
|---|---|
| [Deployment](docs/production/deployment.md) | Build, migrate, and release |
| [Security](docs/production/security.md) | Hardening and secret handling |
| [Monitoring](docs/production/monitoring.md) | Metrics, logs, and alerts |
| [Backup and recovery](docs/production/backup-recovery.md) | Encrypted backups with `scripts/backup-db.sh` and restore drills |
| [Rollback](docs/production/rollback.md) | Release and migration rollback |
| [Incident response](docs/production/incident-response.md) | Severity levels and escalation |

## Security

- Passwords are hashed with Argon2id. Access tokens are short-lived and refresh tokens rotate on every use.
- Every company-scoped request is authorized against the caller's tenant, company, and permission set.
- Payroll, salary, and personal data endpoints require explicit permissions. Anonymous performance feedback does not reveal its author.
- Changes to employees, leave, workflows, and payroll, including payroll finalization, are written to `audit_logs`.
- Rate limiting, CORS allowlists, and security headers (HSTS, `X-Frame-Options`, `X-Content-Type-Options`) are enabled.

Please report vulnerabilities privately to the maintainers instead of opening a public issue.

## Documentation

| Topic | Documents |
|---|---|
| Architecture | [Discovery and architecture](docs/phase1-discovery-architecture.md), [Implementation foundation](docs/phase-03-implementation.md) |
| Database | [Architecture](docs/database/01-database-architecture.md), [ERD](docs/database/02-erd.md), [Data dictionary](docs/database/03-data-dictionary.md), [Indexing](docs/database/05-indexing-strategy.md), [Data lifecycle](docs/database/06-data-lifecycle.md) |
| Modules | [IAM](docs/phase-04-iam.md), [Employees](docs/phase-05-employee-management.md), [Attendance](docs/phase-06-attendance.md), [Leave](docs/phase-07-leave.md), [Workflow](docs/phase-08-workflow.md), [Payroll](docs/phase-09-payroll.md), [Advanced HR](docs/phase-10-advanced-hr.md), [Frontend](docs/phase-11-frontend.md) |
| Go-live | [UAT](docs/golive/01-uat-plan-and-report.md), [Data migration](docs/golive/02-data-migration-guide.md), [Pilot and parallel run](docs/golive/03-pilot-and-parallel-run.md), [Training](docs/golive/04-training-and-onboarding.md), [Go-live and hypercare](docs/golive/05-golive-checklist-and-hypercare.md), [Handover](docs/golive/06-final-handover-report.md) |
| Users | [User guide](docs/production/user-guide.md), [Administrator guide](docs/production/administrator-guide.md) |

## Roadmap and known limitations

- [x] Company isolation with PostgreSQL RLS on ten attendance, leave, expense and payroll tables
- [x] [Transactional employee batches](docs/golive/02-data-migration-guide.md) for CSV and XLSX
- [x] Hourly SLA and document reminders, opt-in monthly leave accrual
- [x] Asynq delivery retries with a PostgreSQL notification outbox
- [ ] Employee photo endpoint and full profile editing in the client
- [ ] Verify manual releases on protected staging and production runners
- [ ] End-to-end and physical device testing on iOS and Android

## Contributing

1. Read the relevant phase document before changing a module.
2. Keep domain logic in services, not HTTP handlers, and respect module boundaries.
3. Add tests for new business logic and keep `go test` and `flutter test` green.
4. Update migrations and the OpenAPI specification together with schema or endpoint changes.
5. Never commit secrets or real employee data.

## License

No license has been published yet. All rights reserved by the repository owner until a license is added.
