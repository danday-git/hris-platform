# Phase 2: Database Design & PostgreSQL Migrations

## 1. Migration Inventory (`migrations/`)

| Migration | Domain | Key Tables |
|---|---|---|
| `000001_init_platform_auth` | Platform, Auth, RBAC, Audit | `tenants`, `users`, `roles`, `permissions`, `role_permissions`, `user_roles`, `refresh_tokens`, `audit_logs` |
| `000002_organization` | Organization Management | `companies`, `branches`, `departments`, `designations`, `employee_grades`, `employment_types` |
| `000003_employee_onboarding_devices` | Employee Lifecycle, Onboarding, Devices | `employees`, `employee_status_history`, `employee_dependents`, `employee_documents`, `employee_devices`, `onboarding_tasks` |
| `000004_attendance_leave` | Attendance & Leave Management | `shifts`, `shift_assignments`, `attendance_records`, `attendance_corrections`, `holiday_calendars`, `leave_types`, `leave_applications`, `leave_ledger` |
| `000005_recruitment_payroll_perf_expense_workflow` | Recruitment, Payroll ID, Performance, Expense, Workflow, Calendar | `job_openings`, `job_applicants`, `salary_components`, `payroll_entries`, `salary_slips`, `performance_reviews`, `expense_claims`, `workflow_definitions`, `approval_requests`, `approval_history`, `calendar_events` |

## 2. Core Data Integrity & Business Rules

1. **UUID Primary Keys**: All tables use `UUID` (`gen_random_uuid()` default; Go service supplies UUIDv7 where time-ordering benefits B-tree locality).
2. **Multi-Tenant & Multi-Company Scoping**: Every business table carries `tenant_id` and `company_id`. Partial unique indexes (`WHERE deleted_at IS NULL`) enforce uniqueness without blocking re-creation after soft delete.
3. **Immutable Ledgers & Audit History**:
   - `leave_ledger` records every allocation, accrual, carry-forward, usage, and reversal (`SUM(days_delta)` = exact balance).
   - `employee_status_history` preserves transfers, promotions, resignations, and terminations without overwriting prior records.
   - `salary_slips.breakdown_json` stores an immutable snapshot of every earning, BPJS deduction, PPh 21 TER calculation, and THR component.
   - `audit_logs` captures `old_values`, `new_values`, `actor_id`, `ip_address`, and `request_id`.
4. **Transaction Boundaries**:
   - Leave approval: lock employee's `leave_ledger` rows (`FOR UPDATE`), verify balance (unless `allow_negative_balance = true`), insert negative usage entry, update `leave_applications.status`, and write `audit_logs` atomically.
   - Payroll submission: compute slips inside a single transaction per batch, lock `payroll_entries`, persist `salary_slips`, and mark `submitted`.
   - Employee termination: update `employees.status` + `termination_date`, insert `employee_status_history`, revoke active `refresh_tokens`, and mark `employee_devices` pending return.
