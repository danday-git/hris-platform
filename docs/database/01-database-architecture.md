# RUKUNO Phase 2: Database Architecture Document

**Harmony in Every Workplace.** Bringing people, processes, and workplaces together.

## 1. Database Architecture Overview

RUKUNO uses **PostgreSQL 17** in a **Modular Monolith** data architecture with **95 normalized tables** organized across **12 business domains** in the `public` schema, managed via ordered `golang-migrate` SQL migrations and strongly typed `sqlc` (`pgx/v5`) queries.

| Decision | Choice | Rationale |
|---|---|---|
| Engine | PostgreSQL 17 | Native `TIMESTAMPTZ`, `UUID`, partial unique indexes, `btree_gist` exclusion constraints, RLS, ACID transactions |
| Primary Keys | `UUID` (`gen_random_uuid()` default; UUIDv7 in Go app) | Globally unique, non-enumerable, time-ordered B-tree locality |
| Timestamps | `TIMESTAMPTZ` (UTC) | Unambiguous storage; local shift/attendance evaluation uses `branches.timezone` / `shifts.timezone` |
| Migrations | `golang-migrate` (12 ordered domain pairs) | Deterministic forward & rollback transitions with zero circular FKs |
| Query Layer | `sqlc` + `pgx/v5` + `shopspring/decimal` | Compile-time SQL verification and exact financial precision for payroll & leave |
| Multi-Company | Shared DB, Shared Schema (`tenant_id` + `company_id` + RLS) | Follows Phase 1 decision; supports multi-company holding groups with single migration pipeline |

## 2. Missing Requirements & Phase 1 Alignment Notes

Before designing the schema, Phase 1 (`docs/phase1-discovery-architecture.md`) was reconciled against Phase 2 requirements:

1. **Rukuno UI alignment tables retained:** `tenants`, `employee_devices`, and `onboarding_tasks` from Phase 1 are preserved alongside all 12 Phase 2 domains so no approved Phase 1 capability is dropped.
2. **Circular FK prevention:** `user_roles.company_id` is added as a foreign key in Migration `000002` after `companies` is created; `reporting_relationships` is placed in Migration `000003` right after `employees`; `workflows` (`000004`) and `shifts` (`000005`) precede `attendance`, `leave`, `payroll`, and `expense` so transactional tables can cleanly reference `workflow_instances(id)` and `shifts(id)`.
3. **Effective-date overlap enforcement:** `btree_gist` exclusion constraints (`EXCLUDE USING gist`) prevent overlapping date ranges at the database layer on `reporting_relationships` (direct manager), `employee_employment_histories`, `shift_assignments`, and `salary_assignments`.
4. **Indonesian statutory rates:** Zero tax or BPJS percentages are hardcoded. `tax_configurations` (PPh 21 TER & Pasal 17) and `bpjs_configurations` (BPJS Kes, JHT, JKK, JKM, JP + wage caps) are effective-dated tables.

## 3. Domain-to-Table Mapping (12 Domains, 95 Tables)

| # | Migration | Domain | Tables |
|---|---|---|---|
| 1 | `000001` | A. Identity & Access Management | `tenants`, `users`, `roles`, `permissions`, `role_permissions`, `user_roles`, `user_sessions`, `refresh_tokens`, `password_reset_tokens` (9) |
| 2 | `000002` | B. Company & Organization | `companies`, `branches`, `work_locations`, `departments`, `designations`, `employment_types`, `employee_grades`, `job_positions` (8; `reporting_relationships` in 000003) |
| 3 | `000003` | C. Employee Management | `employees`, `reporting_relationships`, `employee_addresses`, `employee_contacts`, `employee_dependents`, `employee_emergency_contacts`, `employee_documents`, `employee_educations`, `employee_experiences`, `employee_employment_histories`, `employee_status_histories`, `employee_transfers`, `employee_devices`, `onboarding_tasks` (14) |
| 4 | `000004` | G. Workflow & Approval | `workflows`, `workflow_versions`, `workflow_steps`, `workflow_conditions`, `workflow_delegations`, `workflow_instances`, `workflow_approvals`, `workflow_histories` (8) |
| 5 | `000005` | E. Shift Management | `shifts`, `shift_schedules`, `shift_schedule_details`, `shift_assignments`, `shift_swap_requests` (5) |
| 6 | `000006` | D. Attendance Management | `attendance_policies`, `attendance_policy_rules`, `attendance_records`, `attendance_checkins`, `attendance_corrections`, `attendance_exceptions` (6) |
| 7 | `000007` | F. Leave Management | `holiday_calendars`, `holidays`, `leave_types`, `leave_policies`, `leave_policy_rules`, `leave_allocations`, `leave_applications`, `leave_application_days`, `leave_ledger_entries`, `leave_balances` (10) |
| 8 | `000008` | H. Payroll & Compensation | `salary_components`, `salary_structures`, `salary_structure_components`, `salary_assignments`, `tax_configurations`, `bpjs_configurations`, `payroll_periods`, `payroll_runs`, `payroll_run_employees`, `salary_slips`, `salary_slip_components`, `payroll_adjustments` (12) |
| 9 | `000009` | I. Recruitment | `job_requisitions`, `job_openings`, `candidate_profiles`, `job_applicants`, `interviews`, `interview_feedback`, `job_offers` (7) |
| 10 | `000010` | J. Performance Management | `performance_cycles`, `performance_ratings`, `performance_goals`, `performance_reviews`, `performance_review_details`, `performance_feedback` (6) |
| 11 | `000011` | K. Expense Management | `expense_categories`, `expense_claims`, `expense_claim_items`, `expense_attachments`, `expense_reimbursements` (5) |
| 12 | `000012` | L. Notification & Audit | `notification_templates`, `notifications`, `notification_preferences`, `audit_logs`, `system_settings` (5) |

## 4. Multi-Company Strategy

- **Tenant & Company Hierarchy:** `tenants` represents the subscribing group/holding; `companies` represents legal entities under a tenant.
- **Tables requiring `company_id`:** Every operational and company-scoped master table (`branches`, `departments`, `employees`, `shifts`, `attendance_records`, `leave_*`, `salary_*`, `payroll_*`, `job_*`, `performance_*`, `expense_*`).
- **Tenant-global tables:** `users`, `roles`, `permissions`, `candidate_profiles`, `notification_templates`.
- **Multi-company user access:** `user_roles` pairs `(user_id, role_id, company_id)`. A single user can hold `hr_admin` in Company A and `employee` in Company B, or a tenant-wide role (`company_id IS NULL`).
- **Cross-company transfers:** `employee_transfers` records `from_company_id` and `to_company_id`. Upon completion inside a single DB transaction, the prior `employee_employment_histories` row is closed (`effective_to = effective_date - 1`), a new row is opened for `to_company_id`, and `employees.company_id` is updated while preserving all historical payroll/leave records linked to the original company.
- **Trade-off vs tenant-per-database:** Shared DB + RLS minimizes connection pool fragmentation and migration overhead across subsidiaries, while requiring strict session context (`app.tenant_id`, `app.company_id`) and automated cross-company isolation tests.

## 5. Data Ownership & Module Boundaries

1. Each Go module owns write access exclusively to its domain tables.
2. Cross-domain reads use narrow read interfaces or SQL views, never direct cross-module writes.
3. Sensitive compensation columns (`salary_assignments.base_salary`, `salary_slips.*`) are restricted by RBAC (`hr_admin`/`payroll_admin` or `self`).

## 6. Critical Transaction Boundaries

| Business Operation | Atomic DB Transaction Scope |
|---|---|
| Leave Approval | Lock `leave_applications` row `FOR UPDATE` -> validate available balance from `leave_ledger_entries` -> insert negative `leave_ledger_entries` row -> upsert `leave_balances` -> update `leave_applications.status = 'approved'` -> insert `workflow_histories` & `audit_logs` |
| Payroll Finalization | Lock `payroll_runs` -> verify all `payroll_run_employees` calculated -> freeze `salary_slips` (`status = 'finalized'`, snapshot JSONB) + `salary_slip_components` -> mark applied `payroll_adjustments` -> lock `payroll_runs.status = 'finalized'` -> write `audit_logs` |
| Employee Transfer | Close active `employee_employment_histories` -> insert new effective-dated history row -> update `employees` current pointers -> mark `employee_transfers.status = 'completed'` -> write `audit_logs` |
| Attendance Correction Approval | Lock `attendance_corrections` -> update `attendance_records` recalculated metrics -> mark `attendance_corrections.status = 'approved'` -> keep original `attendance_checkins` untouched -> write `workflow_histories` |
| Refresh Token Rotation | `SELECT ... FOR UPDATE` on `refresh_tokens` -> detect reuse & revoke family if already revoked -> revoke old token -> insert replacement token -> commit |

## 7. Business Scenario Validation (14/14 Verified)

| # | Scenario | Supported By |
|---|---|---|
| 1 | One company has multiple branches | `companies` 1:N `branches` (`company_id` FK, unique `(company_id, LOWER(code))`) |
| 2 | Employee transfers between departments | `employee_transfers` + non-overlapping `employee_employment_histories` |
| 3 | Employee changes designation | `employee_employment_histories` (`change_type = 'promotion'/'transfer'`) |
| 4 | Multiple historical salary assignments | `salary_assignments` with `effective_from`/`effective_to` + `excl_salary_assignment_no_overlap` |
| 5 | Overnight shifts | `shifts.is_overnight = TRUE` (relaxes `end_time > start_time`), `attendance_records.work_date` anchored in shift local timezone |
| 6 | Multiple check-ins per day | `attendance_checkins` (N rows per `attendance_record_id`) + `attendance_policies.allow_multiple_checkins` |
| 7 | Multi-day leave application | `leave_applications` 1:N `leave_application_days` (explicit per-date & half-day breakdown) |
| 8 | Leave balance via allocation/usage/adjustment/carry forward | Append-only `leave_ledger_entries` (`entry_type`) + transactional `leave_balances` projection |
| 9 | Manager approves leave via delegation | `workflow_delegations` + `workflow_approvals` (`assigned_approver_id`, `acted_by_user_id`, `delegation_id`) + `workflow_histories` |
| 10 | Payroll period with mixed salary structures | `payroll_run_employees` links each employee's active `salary_assignment_id` -> `salary_structure_id` |
| 11 | Finalized payroll historically reproducible | Immutable `salary_slips` + `salary_slip_components` + `calculation_snapshot` JSONB + effective-dated `tax_configurations`/`bpjs_configurations` |
| 12 | One user manages multiple companies with different permissions | `user_roles (user_id, role_id, company_id)` |
| 13 | Resigned employee retains historical records | `employees.status = 'resigned'` + `termination_date` + `employee_status_histories` (no cascade delete on historical tables) |
| 14 | Attendance corrections preserve originals & approval history | `attendance_checkins` immutable + `attendance_corrections` stores `original_*` & `requested_*` + `workflow_instance_id` |

## 8. Database Design QA Checklist

- [x] All 95 tables use `UUID` primary keys and `TIMESTAMPTZ` UTC timestamps.
- [x] Zero circular foreign key dependencies across all 12 migrations.
- [x] All 12 `up.sql` migrations apply cleanly on PostgreSQL 17.
- [x] All 12 `down.sql` migrations roll back cleanly to 0 tables on PostgreSQL 17.
- [x] Combined `docs/database/04-schema.sql` executes cleanly on PostgreSQL 17.
- [x] Non-overlapping effective-date `EXCLUDE USING gist` constraints active on reporting, employment history, shift assignments, and salary assignments.
- [x] Soft delete (`deleted_at`) applied only to master tables with partial unique indexes; omitted from immutable ledgers, finalized slips, and audit logs.
- [x] `sqlc.yaml` configured for `pgx/v5`, `google/uuid`, and `shopspring/decimal`.
