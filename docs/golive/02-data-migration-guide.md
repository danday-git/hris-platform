# Rukuno Data Migration Guide & Reconciliation

## 1. Migration plan
Only employee creation is automated here. Provision organization records first. Use separate reviewed module procedures for historical records and payroll, not extra spreadsheet columns.
- Companies, branches, departments, designations, and positions.
- Employees (`employee_number`, `first_name`, `last_name`, `work_email`, `hire_date`, `ptkp_status`, `status`).
- Historical employment records, opening leave balances (via ledger allocation), attendance history, and effective-dated salary assignments.

## 2. Validation & Dry-Run Tool (`cmd/import`)
Never import unvalidated payroll or employee records directly into production. Run dry-run validation first on CSV or Excel (`.xlsx`) files:
```bash
go run ./cmd/import -file=employees.xlsx -dry-run=true
```
The tool outputs a JSON `ImportReport` listing `total_rows`, `valid_rows`, `error_count`, and per-row `ValidationError` entries (missing required fields, duplicate `employee_number`, duplicate `work_email`, malformed dates). Exit code `2` blocks automated import pipelines whenever `error_count > 0`.

## 3. Controlled pilot write
Use the first worksheet with the following header in order. The last two columns are optional, from right to left. Format identifiers as text and dates as `YYYY-MM-DD`.

```csv
employee_number,first_name,last_name,work_email,hire_date,ptkp_status,initial_status
EMP-001,Danday,Demo,staff@example.org,2026-01-01,TK/0,active
```

After reviewing the dry run, back up the target and confirm the workspace and company. Supply `RUKUNO_API_URL` (HTTPS origin without `/api/v1`, HTTP only for localhost development), `RUKUNO_COMPANY_ID` (UUID) and a short-lived `RUKUNO_ACCESS_TOKEN` with company-wide `employees:write` through the environment. Do not log credentials or put them in shell history.

```bash
go run ./cmd/import -file=employees.xlsx -dry-run=false
```

Validation runs again before the CLI sends up to 500 records and 1 MiB of JSON to `POST /api/v1/employees/import/atomic`. A rejected row rolls back that batch, including initial histories. Separate batches commit independently. The legacy CSV endpoint allows partial success and is not used here. A timeout or unexpected response leaves the outcome unknown: reconcile employee numbers and emails before retrying. Do not assume an unsuccessful response means zero committed rows.

## 4. Reconciliation & Rollback
1. Take a pre-migration encrypted backup (`scripts/backup-db.sh`).
2. Compare source row count and headcount totals against `GET /api/v1/reports/overview`.
3. If reconciliation fails, roll back via `scripts/restore-db.sh` before opening access to users.
