-- Phase 7: Leave Management, Holiday Calendars, Immutable Ledger & Balances SQLC Queries

-- Holiday Calendars & Holidays
-- name: CreateHolidayCalendar :one
INSERT INTO holiday_calendars (tenant_id, company_id, branch_id, name, year, country_code, is_default)
VALUES ($1, $2, $3, $4, $5, $6, $7)
RETURNING *;

-- name: CreateHoliday :one
INSERT INTO holidays (tenant_id, holiday_calendar_id, holiday_date, name, is_national, is_optional)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING *;

-- name: ListCompanyHolidayDates :many
SELECT h.holiday_date
FROM holidays h
JOIN holiday_calendars hc ON hc.id = h.holiday_calendar_id
WHERE hc.tenant_id = $1
  AND hc.company_id = $2
  AND hc.deleted_at IS NULL
  AND h.is_optional = FALSE
  AND h.holiday_date >= $3
  AND h.holiday_date <= $4
ORDER BY h.holiday_date ASC;

-- Leave Types & Policies
-- name: ListLeaveTypesByCompany :many
SELECT * FROM leave_types
WHERE tenant_id = $1 AND company_id = $2 AND deleted_at IS NULL
ORDER BY code ASC;

-- name: GetLeaveTypeByID :one
SELECT * FROM leave_types
WHERE id = $1 AND tenant_id = $2 AND company_id = $3 AND deleted_at IS NULL;

-- name: CreateLeaveType :one
INSERT INTO leave_types (
    tenant_id, company_id, code, name, is_paid, allow_negative_balance, allow_half_day,
    allow_carry_forward, max_carry_forward_days, allow_encashment, requires_attachment, created_by
) VALUES ($1, $2, UPPER($3), $4, $5, $6, $7, $8, $9, $10, $11, $12)
RETURNING *;

-- name: CreateLeavePolicy :one
INSERT INTO leave_policies (tenant_id, company_id, code, name, description)
VALUES ($1, $2, UPPER($3), $4, $5)
RETURNING *;

-- name: CreateLeavePolicyRule :one
INSERT INTO leave_policy_rules (tenant_id, leave_policy_id, leave_type_id, annual_allocation, accrual_frequency, min_tenure_months, carry_forward_expiry_months)
VALUES ($1, $2, $3, $4, $5, $6, $7)
RETURNING *;

-- Leave Allocations
-- name: CreateLeaveAllocation :one
INSERT INTO leave_allocations (tenant_id, company_id, employee_id, leave_type_id, leave_policy_id, period_start, period_end, allocated_days, carry_forward_days, status, created_by, auto_accrue_monthly)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, 'active', $10, $11)
RETURNING *;

-- Immutable Leave Ledger (source of truth)
-- name: InsertLeaveLedgerEntry :one
INSERT INTO leave_ledger_entries (
    tenant_id, company_id, employee_id, leave_type_id, entry_type,
    days_delta, effective_date, expires_on, reference_type, reference_id, notes, created_by
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
RETURNING *;

-- name: ListLeaveLedgerEntries :many
SELECT * FROM leave_ledger_entries
WHERE tenant_id = $1
  AND (sqlc.narg('visible_ids')::uuid[] IS NULL OR employee_id = ANY(sqlc.narg('visible_ids')::uuid[]))
  AND company_id = $2
  AND (sqlc.narg('employee_id')::uuid IS NULL OR employee_id = sqlc.narg('employee_id'))
  AND (sqlc.narg('leave_type_id')::uuid IS NULL OR leave_type_id = sqlc.narg('leave_type_id'))
ORDER BY effective_date DESC, created_at DESC
LIMIT $3 OFFSET $4;

-- name: SumLeaveLedgerByEmployeeTypeYear :one
SELECT
    COALESCE(SUM(CASE WHEN entry_type = 'carry_forward' THEN days_delta ELSE 0 END), 0)::numeric(6,2) AS opening_days,
    COALESCE(SUM(CASE WHEN entry_type IN ('allocation', 'accrual', 'adjustment') THEN days_delta ELSE 0 END), 0)::numeric(6,2) AS allocated_days,
    COALESCE(SUM(CASE WHEN entry_type IN ('usage', 'reversal') THEN -days_delta ELSE 0 END), 0)::numeric(6,2) AS used_days,
    COALESCE(SUM(CASE WHEN entry_type = 'encashment' THEN -days_delta ELSE 0 END), 0)::numeric(6,2) AS encashed_days,
    COALESCE(SUM(days_delta), 0)::numeric(6,2) AS ledger_net_days
FROM leave_ledger_entries
WHERE tenant_id = $1
  AND company_id = $2
  AND employee_id = $3
  AND leave_type_id = $4
  AND EXTRACT(YEAR FROM effective_date)::int = $5::int;

-- Materialized Leave Balances (updated in same tx as ledger)
-- name: UpsertLeaveBalance :one
INSERT INTO leave_balances (
    tenant_id, company_id, employee_id, leave_type_id, period_year,
    opening_days, allocated_days, used_days, pending_days, encashed_days, available_days, last_ledger_entry_id
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
ON CONFLICT (employee_id, leave_type_id, period_year) DO UPDATE SET
    opening_days = EXCLUDED.opening_days,
    allocated_days = EXCLUDED.allocated_days,
    used_days = EXCLUDED.used_days,
    pending_days = EXCLUDED.pending_days,
    encashed_days = EXCLUDED.encashed_days,
    available_days = EXCLUDED.available_days,
    last_ledger_entry_id = COALESCE(EXCLUDED.last_ledger_entry_id, leave_balances.last_ledger_entry_id),
    updated_at = NOW()
RETURNING *;

-- name: ListLeaveBalances :many
SELECT * FROM leave_balances
WHERE tenant_id = $1
  AND (sqlc.narg('visible_ids')::uuid[] IS NULL OR employee_id = ANY(sqlc.narg('visible_ids')::uuid[]))
  AND company_id = $2
  AND (sqlc.narg('employee_id')::uuid IS NULL OR employee_id = sqlc.narg('employee_id'))
  AND (sqlc.narg('period_year')::smallint IS NULL OR period_year = sqlc.narg('period_year'))
ORDER BY period_year DESC, leave_type_id ASC;

-- name: SumPendingLeaveDays :one
SELECT COALESCE(SUM(total_days), 0)::numeric(6,2)
FROM leave_applications
WHERE tenant_id = $1
  AND company_id = $2
  AND employee_id = $3
  AND leave_type_id = $4
  AND status = 'submitted'
  AND EXTRACT(YEAR FROM start_date)::int = $5::int;

-- Leave Applications & Per-Day Breakdown
-- name: CreateLeaveApplication :one
INSERT INTO leave_applications (
    tenant_id, company_id, employee_id, leave_type_id, start_date, end_date,
    total_days, reason, attachment_key, status, created_by
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11)
RETURNING *;

-- name: InsertLeaveApplicationDay :one
INSERT INTO leave_application_days (tenant_id, leave_application_id, employee_id, leave_date, day_portion, half_day_period)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING *;

-- name: ListLeaveApplicationDays :many
SELECT * FROM leave_application_days
WHERE leave_application_id = $1 AND tenant_id = $2
ORDER BY leave_date ASC;

-- name: HasOverlappingLeave :one
SELECT EXISTS (
    SELECT 1
    FROM leave_application_days lad
    JOIN leave_applications la ON la.id = lad.leave_application_id
    WHERE la.tenant_id = $1
      AND la.company_id = $2
      AND lad.employee_id = $3
      AND la.status IN ('submitted', 'approved')
      AND lad.leave_date = ANY($4::date[])
      AND (sqlc.narg('exclude_id')::uuid IS NULL OR la.id <> sqlc.narg('exclude_id'))
)::boolean;

-- name: GetLeaveApplicationByID :one
SELECT * FROM leave_applications
WHERE id = $1 AND tenant_id = $2 AND company_id = $3 FOR UPDATE;

-- name: ListLeaveApplications :many
SELECT * FROM leave_applications
WHERE tenant_id = $1
  AND (sqlc.narg('visible_ids')::uuid[] IS NULL OR employee_id = ANY(sqlc.narg('visible_ids')::uuid[]))
  AND company_id = $2
  AND (sqlc.narg('employee_id')::uuid IS NULL OR employee_id = sqlc.narg('employee_id'))
  AND (sqlc.narg('status')::text IS NULL OR status = sqlc.narg('status'))
ORDER BY created_at DESC, id
LIMIT $3 OFFSET $4;

-- name: UpdateLeaveApplicationStatus :one
UPDATE leave_applications
SET status = sqlc.arg('status')::varchar(24),
    approved_by = COALESCE($4, approved_by),
    approved_at = CASE WHEN sqlc.arg('status')::varchar(24) IN ('approved', 'rejected') THEN NOW() ELSE approved_at END,
    updated_at = NOW()
WHERE id = $1 AND tenant_id = $2 AND company_id = $3
RETURNING *;

-- Attendance integration: mark attendance_records as on_leave for approved leave dates.
-- name: UpsertAttendanceOnLeave :exec
INSERT INTO attendance_records (tenant_id, company_id, employee_id, work_date, status, source, remarks, created_by, updated_by)
VALUES ($1, $2, $3, $4, 'on_leave', 'manual', $5, $6, $6)
ON CONFLICT (employee_id, work_date) DO UPDATE SET
    status = 'on_leave',
    remarks = EXCLUDED.remarks,
    updated_by = EXCLUDED.updated_by,
    updated_at = NOW()
WHERE attendance_records.is_locked = FALSE;
