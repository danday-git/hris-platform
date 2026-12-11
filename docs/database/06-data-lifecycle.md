# RUKUNO Phase 2: Data Lifecycle & Audit Strategy

## 1. Employee Data Lifecycle

1. **Onboarding (`status = 'onboarding'`):** Created manually by HR or converted from an accepted `job_offers` record (`converted_employee_id`). Initial `employee_employment_histories` (`change_type = 'hire'`) and `employee_status_histories` rows are inserted atomically.
2. **Active / Probation (`probation` -> `active`):** Confirmation appends a new `employee_status_histories` row and closes/opens `employee_employment_histories` if grade or employment type changes.
3. **Movement (Transfer / Promotion):** Handled via `employee_transfers` and effective-dated `employee_employment_histories`. Previous rows are never overwritten; `effective_to` is closed cleanly.
4. **Separation (`resigned`, `terminated`, `retired`):** Sets `employees.termination_date` and `status`, closes active `employee_employment_histories`, `reporting_relationships`, `shift_assignments`, and `salary_assignments`, and deactivates `users.is_active = FALSE` + revokes `user_sessions`/`refresh_tokens`. All historical payroll, attendance, leave, and review records remain intact and queryable.

## 2. Soft Delete vs Immutable Records

| Classification | Policy | Tables |
|---|---|---|
| Soft-deletable Master Data | `deleted_at TIMESTAMPTZ` + partial unique index `WHERE deleted_at IS NULL` | `tenants`, `users`, `roles`, `companies`, `branches`, `work_locations`, `departments`, `designations`, `job_positions`, `employment_types`, `employee_grades`, `employees`, `employee_addresses/contacts/dependents/emergency_contacts/documents/educations/experiences/devices`, `workflows`, `shifts`, `shift_schedules`, `attendance_policies`, `holiday_calendars`, `leave_types`, `leave_policies`, `salary_components`, `salary_structures`, `job_requisitions`, `job_openings`, `candidate_profiles`, `expense_categories` |
| Immutable / Append-Only Records | **No `deleted_at`, no `DELETE` in app**; corrections use reversal or adjustment entries | `employee_status_histories`, `workflow_histories`, `attendance_checkins`, `leave_ledger_entries`, `salary_slips`, `salary_slip_components`, `audit_logs` |

## 3. Payroll Finalization & Corrections

- Once `payroll_runs.status = 'finalized'`, its `salary_slips` and `salary_slip_components` are strictly read-only.
- Each finalized slip stores `ptkp_status_snapshot`, `tax_method_snapshot`, and `calculation_snapshot` (JSONB containing the exact `tax_configurations` and `bpjs_configurations` IDs/rates applied) so any historical payslip can be reproduced years later even after PPh 21 or BPJS regulations change.
- Post-finalization errors are never patched in place: HR records a `payroll_adjustments` row (`adjustment_type = 'retro_pay'` or `'correction'`) referencing `reference_slip_id` to be settled in the next or off-cycle payroll run.

## 4. Approval History & Workflow Evolution

- Editing a workflow creates a new `workflow_versions` row (`version_number + 1`) rather than mutating published steps.
- Every `workflow_instances` record pins `workflow_version_id`, and every approval action writes both `workflow_approvals` (capturing `assigned_approver_id`, `acted_by_user_id`, and `delegation_id`) and an immutable `workflow_histories` row.

## 5. Data Correction Policies

- **Attendance:** Raw punches in `attendance_checkins` are never edited. Approved `attendance_corrections` preserve `original_check_in_at`/`original_check_out_at` alongside `requested_*` and update the evaluated `attendance_records` row with `source = 'correction'`.
- **Leave:** Cancelled approved leave inserts a positive `entry_type = 'reversal'` row in `leave_ledger_entries` referencing the original application rather than deleting the usage entry.

## 6. Audit Log Retention & Sensitive Data Handling

- `audit_logs` is append-only (recommended retention: minimum 5 years for Indonesian tax/labor compliance, partitioned yearly by `created_at` once volume exceeds ~10M rows).
- **Sensitive Data Rule:** `audit_logs.changed_fields` records only field names and non-sensitive deltas. Passwords, refresh tokens, `national_id_nik`, `tax_id_npwp`, and raw document binaries are **never** written into `audit_logs` or application logs.
- Uploaded files (`employee_documents`, `expense_attachments`, candidate resumes) are stored in encrypted object storage; PostgreSQL stores only `storage_key`, checksum/size, and metadata.
