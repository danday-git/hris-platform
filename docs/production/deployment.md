# Rukuno Production Deployment Guide

## 1. Prerequisites
- Dedicated private Linux hosts with Docker Engine 26+ and Docker Compose v2 supporting `run --env-from-file`.
- Domain DNS A/AAAA record pointing to the reverse proxy (`RUKUNO_DOMAIN`).
- Dedicated PostgreSQL 17, Redis 7, and S3-compatible object storage (or managed equivalents).
- Provision mode 600 files outside the checkout in `/etc/rukuno`: `compose.env` (plain unquoted RUKUNO_DOMAIN, POSTGRES_DB, POSTGRES_USER, POSTGRES_PASSWORD, REDIS_PASSWORD), `runtime.env` (DATABASE_URL, REDIS_PASSWORD, JWT_SECRET, STORAGE_S3_BUCKET, STORAGE_S3_REGION, STORAGE_S3_ACCESS_KEY, STORAGE_S3_SECRET_KEY, SMTP settings and allowed HTTPS origin), `migrate.env` (owner DATABASE_URL). Use host `postgres` on the Compose network. Never use the owner in runtime.env.
- Before first deployment, provision a non-owner runtime login without superuser, BYPASSRLS or membership in the owner role. Grant schema USAGE and SELECT, INSERT, UPDATE, DELETE on application tables plus sequence USAGE; configure the same default privileges for new owner-created objects. Do not grant DDL. The API refuses production startup without active RLS on the ten tables in migration 14. Pool connections must use session pooling, not transaction pooling.
- Use isolated protected runners labelled `rukuno-staging` and `rukuno-production` restricted to trusted release workflows only. Limit environments to main, require independent production reviewers and prevent self-review. Never attach privileged runners to untrusted PR jobs. A push only verifies code. Manually dispatch CI/CD on main after backup, staging preparation and UAT. Approve production only after staging verification and formal sign-off.

## 2. Build & Migrate
For manual CI/CD dispatch, choose `staging` (default) to stop after staging. Only `production` continues from successful staging to the protected production environment. Configure required reviewers in GitHub before enabling the production runner.

1. Build Flutter Web bundle:
   ```bash
   (cd app && flutter build web --release --dart-define=RUKUNO_API_URL=)
   ```
2. Run database migrations explicitly before starting new API containers (`MIGRATIONS_AUTO_RUN=false` in production):
   ```bash
   # From repository root, the release script runs owner migrations before API startup.
   bash scripts/release.sh
   ```
3. The script starts the stack with automatic HTTPS and checks readiness. It does not roll back database changes automatically.

## 3. Post-Deploy Verification
- `curl -fsS https://${RUKUNO_DOMAIN}/livez` returns `200 OK`.
- `curl -fsS https://${RUKUNO_DOMAIN}/readyz` confirms PostgreSQL + Redis connectivity.
- Verify TLS certificate and security headers (`HSTS`, `X-Frame-Options: DENY`, `X-Content-Type-Options: nosniff`).
- Keep the app and API on the same HTTPS origin for HttpOnly refresh cookies. Verify login, reload, company switch, logout and reload again before pilot access.
- Keep `JOBS_ENABLED=true`. Confirm SMTP delivery and monitor `queued` and `failed` notifications. The outbox polls every 15 seconds; delivery is at least once. Check hourly reminders and monthly allocations (`auto_accrue_monthly=true`, zero initial days, active monthly policy). Overdue approvals never auto-approve.
- Verify upload, download and cleanup against a private S3 bucket. Configure `STORAGE_S3_ENDPOINT` for an HTTPS path-style provider. Employee self-service requires a matching `employee_self` category, for example `CONTRACT` for `contract`. Test with synthetic records before authorizing real employee data.
