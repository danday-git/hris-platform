# Rukuno System Administrator Guide

## 1. Tenant & Company Provisioning
- Provision tenants and companies via `POST /api/v1/companies`.
- Assign least-privilege roles and permissions (`employees:*`, `attendance:*`, `leave:*`, `payroll:*`, `workflow:*`, `reports:read`) scoped to each company.

## 2. Statutory Payroll Configuration (Indonesia)
- Statutory tax and BPJS rates are **never hardcoded**.
- Configure effective-dated PPh 21 TER brackets via `POST /api/v1/payroll/tax-configs` and BPJS rates/wage caps via `POST /api/v1/payroll/bpjs-configs` whenever Indonesian regulations (PP 58/2023, PMK 168/2023, BPJS wage caps) change.

## 3. Routine Maintenance
- Monitor daily encrypted backups (`scripts/backup-db.sh`) and run monthly restore drills (`scripts/restore-db.sh`).
- Review `audit_logs` periodically for privilege changes and payroll finalizations.
- Keep Go and Flutter dependencies patched via `.github/workflows/ci-cd.yml`.
