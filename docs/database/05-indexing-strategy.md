# RUKUNO Phase 2: Database Indexing Strategy

Every index in `docs/database/04-schema.sql` maps to a concrete query pattern, uniqueness invariant, or temporal integrity rule. No speculative indexes are added.

## 1. Index Categories

| Category | Mechanism | Where Used |
|---|---|---|
| Partial Unique Indexes | `UNIQUE INDEX ... WHERE deleted_at IS NULL` | Soft-deletable master codes (`companies`, `branches`, `departments`, `employees.employee_number`, `employees.work_email`, `shifts`, `leave_types`, `salary_components`, `workflows`, `expense_categories`) |
| GiST Temporal Exclusion Indexes | `EXCLUDE USING gist (employee_id WITH =, daterange(...) WITH &&)` | Prevents overlapping active intervals on `reporting_relationships` (direct), `employee_employment_histories`, `shift_assignments`, and `salary_assignments` |
| Composite B-Tree Indexes | `(company_id, <filter>, <sort>)` | Multi-company scoped list endpoints and dashboard aggregations |
| Partial Operational Indexes | `WHERE status = ...` / `WHERE resolved_at IS NULL` / `WHERE read_at IS NULL` | Keeps hot queues small (`workflow_approvals` pending inbox, `notifications` unread, `attendance_exceptions` open, `refresh_tokens` active family) |

## 2. High-Volume Query Optimization

### Employee Search & Directory
- `idx_employees_company_status (company_id, status) WHERE deleted_at IS NULL`: powers headcount KPIs and active directory listing.
- `idx_employees_name_search (company_id, LOWER(first_name), LOWER(last_name)) WHERE deleted_at IS NULL`: supports case-insensitive prefix search without full table scans. (Add `pg_trgm` GIN index only when substring search exceeds ~50k employees.)
- `idx_employees_company_dept` & `idx_employees_company_branch`: accelerates department/branch RBAC data-scope filters.

### Attendance & Shift Queries
- `idx_att_records_company_date (company_id, work_date, status)`: daily HR attendance summary and late/absent counts.
- `idx_att_records_emp_date (employee_id, work_date DESC)`: employee timesheet and payroll attendance aggregation.
- `idx_att_checkins_emp_time (employee_id, punched_at DESC)`: fast resolution of the latest check-in/out event for overnight and multi-punch shifts.

### Leave Ledger & Balance Queries
- `idx_leave_ledger_emp_type (company_id, employee_id, leave_type_id, effective_date DESC)`: rapid ledger recomputation and audit history.
- `idx_leave_balances_company_emp (company_id, employee_id, period_year)`: O(1) lookup for UI balance cards.
- `idx_leave_app_days_emp_date (employee_id, leave_date)`: conflict detection for overlapping leave requests and payroll unpaid-leave lookup.

### Payroll & Statutory Reporting
- `idx_salary_slips_emp_period (company_id, employee_id, payroll_period_id)`: ESS payslip history and YTD PPh 21 December reconciliation.
- `idx_salary_slips_run (payroll_run_id, status)`: batch export and payroll run totals.
- `idx_tax_configs_lookup` & `idx_bpjs_configs_lookup`: effective-date lookup per pay period without scanning historical regulation rows.
- `idx_audit_logs_company_time (company_id, created_at DESC)` & `idx_audit_logs_entity (entity_type, entity_id, created_at DESC)`: compliance audit trail queries.
