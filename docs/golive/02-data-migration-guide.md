# Rukuno Data Migration Guide & Reconciliation

## 1. Supported Migration Scope
- Companies, branches, departments, designations, and positions.
- Employees (`employee_number`, `first_name`, `last_name`, `work_email`, `hire_date`, `ptkp_status`, `status`).
- Historical employment records, opening leave balances (via ledger allocation), attendance history, and effective-dated salary assignments.

## 2. Validation & Dry-Run Tool (`cmd/import`)
Never import unvalidated payroll or employee records directly into production. Run dry-run validation first on CSV or Excel (`.xlsx`) files:
```bash
go run ./cmd/import -file=employees.xlsx -dry-run=true
```
The tool outputs a JSON `ImportReport` listing `total_rows`, `valid_rows`, `error_count`, and per-row `ValidationError` entries (missing required fields, duplicate `employee_number`, duplicate `work_email`, malformed dates). Exit code `2` blocks automated import pipelines whenever `error_count > 0`.

## 3. Reconciliation & Rollback
1. Take a pre-migration encrypted backup (`scripts/backup-db.sh`).
2. Compare source row count and headcount totals against `GET /api/v1/reports/overview`.
3. If reconciliation fails, roll back via `scripts/restore-db.sh` before opening access to users.
