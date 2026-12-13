# Rukuno Production Security & Indonesian Data Protection (UU PDP)

## 1. OWASP ASVS Defensive Controls Verified
- **Authentication & Passwords**: Argon2id password hashing, JWT access tokens (short TTL) with refresh-token rotation and revocation, account lockout after failed attempts, login rate limiting.
- **Authorization & Multi-Tenancy**: Every business query enforces `tenant_id` and `company_id` from authenticated context + `X-Company-ID` membership validation + granular RBAC permissions (`employees:*`, `payroll:*`, `workflow:*`, etc.).
- **SQL Injection**: All database queries are parameterized via SQLC (`pgx/v5`). Zero string-concatenated SQL in handlers or services.
- **Transport & Headers**: Reverse proxy (`deploy/Caddyfile`) enforces HTTPS/TLS, HSTS, `X-Content-Type-Options: nosniff`, `X-Frame-Options: DENY`, and `Referrer-Policy`.
- **Request Limits**: Max request body enforced (`HTTP_MAX_BODY_BYTES`), CORS restricted to configured origins.
- **Audit Integrity**: Security-sensitive actions (auth, employee lifecycle, approvals, payroll finalization, expense approvals) are persisted to `audit_logs`.

## 2. Indonesian Personal Data Protection (UU PDP No. 27/2022)
- **Data Classification**:
  - *Restricted PII*: NIK/KTP, NPWP, BPJS numbers, bank accounts, salary slips, GPS coordinates, confidential peer feedback.
  - *Internal*: Organizational structure, attendance summaries, training records.
- **Protection Controls**:
  - PII masking on employee & candidate listing endpoints for non-privileged callers.
  - GPS coordinates restricted from unauthorized roles.
  - Anonymous performance feedback redacts `author_employee_id`.
  - Finalized payroll runs are immutable; corrections require auditable `payroll_adjustments`.
- **Retention & Backups**:
  - Follow `docs/database/06-data-lifecycle.md` retention windows (tax & payroll records minimum 10 years per Indonesian tax law).
  - Encrypt all database backups with AES-256 (`BACKUP_ENCRYPTION_PASSPHRASE`) before off-site storage.

## 3. Hardening Actions Before Public Launch
- Verify the runtime role is subject to RLS on all ten tables in migration 14. Other tables still rely on application scoping. Never use the migration owner to serve requests.
- Restrict `/metrics` endpoint to internal monitoring CIDR at the reverse proxy.
- Run external penetration test and `govulncheck` on release builds.
