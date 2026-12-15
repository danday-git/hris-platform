-- Phase 6: Shift Management & Attendance SQLC Queries

-- Shifts
-- name: ListShiftsByCompany :many
SELECT id, tenant_id, company_id, code, name, start_time, end_time, is_overnight,
       to_char(start_time, 'HH24:MI')::text AS start_hm, to_char(end_time, 'HH24:MI')::text AS end_hm,
       break_duration_minutes, grace_late_minutes, grace_early_out_minutes, timezone, is_active, created_at
FROM shifts
WHERE tenant_id = $1 AND company_id = $2 AND deleted_at IS NULL
ORDER BY code ASC;

-- name: GetShiftByID :one
SELECT id, tenant_id, company_id, code, name, start_time, end_time, is_overnight,
       break_duration_minutes, grace_late_minutes, grace_early_out_minutes, timezone, is_active, created_at
FROM shifts
WHERE id = $1 AND tenant_id = $2 AND company_id = $3 AND deleted_at IS NULL;

-- name: CreateShift :one
INSERT INTO shifts (
    tenant_id, company_id, code, name, start_time, end_time, is_overnight,
    break_duration_minutes, grace_late_minutes, grace_early_out_minutes, timezone, created_by, updated_by
) VALUES ($1, $2, UPPER($3), $4, $5, $6, $7, $8, $9, $10, $11, $12, $12)
RETURNING id, tenant_id, company_id, code, name, start_time, end_time, is_overnight,
          break_duration_minutes, grace_late_minutes, grace_early_out_minutes, timezone, is_active, created_at;

-- Shift Schedules & Details (fixed & rotating weekly schedules)
-- name: CreateShiftSchedule :one
INSERT INTO shift_schedules (tenant_id, company_id, code, name, schedule_type, cycle_days, created_by)
VALUES ($1, $2, UPPER($3), $4, $5, $6, $7)
RETURNING *;

-- name: CreateShiftScheduleDetail :one
INSERT INTO shift_schedule_details (tenant_id, shift_schedule_id, day_index, shift_id, is_rest_day)
VALUES ($1, $2, $3, $4, $5)
RETURNING *;

-- name: GetShiftScheduleDetail :one
SELECT id, tenant_id, shift_schedule_id, day_index, shift_id, is_rest_day
FROM shift_schedule_details
WHERE shift_schedule_id = $1 AND day_index = $2;

-- Shift Assignments
-- name: CreateShiftAssignment :one
INSERT INTO shift_assignments (tenant_id, company_id, employee_id, shift_id, shift_schedule_id, effective_from, effective_to, status, created_by)
VALUES ($1, $2, $3, $4, $5, $6, $7, 'active', $8)
RETURNING *;

-- name: GetActiveShiftAssignment :one
SELECT id, tenant_id, company_id, employee_id, shift_id, shift_schedule_id, effective_from, effective_to, status
FROM shift_assignments
WHERE tenant_id = $1
  AND company_id = $2
  AND employee_id = $3
  AND status = 'active'
  AND effective_from <= $4
  AND (effective_to IS NULL OR effective_to >= $4)
ORDER BY effective_from DESC
LIMIT 1;

-- name: GetShiftScheduleByID :one
SELECT id, tenant_id, company_id, code, name, schedule_type, cycle_days, is_active
FROM shift_schedules
WHERE id = $1 AND tenant_id = $2 AND company_id = $3 AND deleted_at IS NULL;

-- Shift Swaps
-- name: CreateShiftSwapRequest :one
INSERT INTO shift_swap_requests (tenant_id, company_id, requester_employee_id, target_employee_id, swap_date, requester_shift_id, target_shift_id, reason, status)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, 'pending')
RETURNING *;

-- name: UpdateShiftSwapStatus :one
UPDATE shift_swap_requests
SET status = $4, updated_at = NOW()
WHERE id = $1 AND tenant_id = $2 AND company_id = $3
RETURNING *;

-- Attendance Policies & Rules
-- name: CreateAttendancePolicy :one
INSERT INTO attendance_policies (
    tenant_id, company_id, code, name, min_work_minutes_full_day, min_work_minutes_half_day,
    allow_multiple_checkins, require_geofence, is_default, created_by
) VALUES ($1, $2, UPPER($3), $4, $5, $6, $7, $8, $9, $10)
RETURNING *;

-- name: GetDefaultAttendancePolicy :one
SELECT * FROM attendance_policies
WHERE tenant_id = $1 AND company_id = $2 AND is_active = TRUE AND deleted_at IS NULL
ORDER BY is_default DESC, created_at ASC
LIMIT 1;

-- name: ListAttendancePolicyRules :many
SELECT * FROM attendance_policy_rules
WHERE tenant_id = $1 AND attendance_policy_id = $2;

-- name: CreateAttendancePolicyRule :one
INSERT INTO attendance_policy_rules (tenant_id, attendance_policy_id, rule_type, threshold_minutes, action, rule_params)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING *;

-- Holiday check for attendance evaluation
-- name: IsCompanyHoliday :one
SELECT EXISTS (
    SELECT 1
    FROM holidays h
    JOIN holiday_calendars hc ON hc.id = h.holiday_calendar_id
    WHERE hc.tenant_id = $1
      AND hc.company_id = $2
      AND hc.deleted_at IS NULL
      AND h.holiday_date = $3
      AND h.is_optional = FALSE
)::boolean;

-- Approved leave check for attendance evaluation (Phase 7 integration hook)
-- name: HasApprovedLeaveOnDate :one
SELECT EXISTS (
    SELECT 1
    FROM leave_application_days lad
    JOIN leave_applications la ON la.id = lad.leave_application_id
    WHERE la.tenant_id = $1
      AND la.company_id = $2
      AND lad.employee_id = $3
      AND lad.leave_date = $4
      AND lad.day_portion = 1
      AND la.status = 'approved'
)::boolean;

-- Work location geofence lookup
-- name: GetWorkLocationByID :one
SELECT id, tenant_id, company_id, branch_id, code, name, latitude, longitude, geofence_radius_m, timezone, is_remote, is_active
FROM work_locations
WHERE id = $1 AND tenant_id = $2 AND company_id = $3 AND deleted_at IS NULL;

-- Raw Attendance Checkins (Immutable + Deduplication)
-- name: FindDuplicateCheckin :one
SELECT id FROM attendance_checkins
WHERE tenant_id = $1
  AND company_id = $2
  AND employee_id = $3
  AND log_type = $4
  AND punched_at = $5
  AND COALESCE(device_identifier, '') = COALESCE($6, '')
LIMIT 1;

-- name: InsertAttendanceCheckin :one
INSERT INTO attendance_checkins (
    tenant_id, company_id, employee_id, attendance_record_id, log_type,
    punched_at, source, device_identifier, work_location_id, latitude, longitude, raw_metadata
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12)
RETURNING *;

-- Attendance Records
-- name: UpsertAttendanceRecord :one
INSERT INTO attendance_records (
    tenant_id, company_id, employee_id, shift_id, attendance_policy_id, work_date,
    first_check_in_at, last_check_out_at, worked_minutes, late_minutes, early_leave_minutes,
    overtime_minutes, status, source, remarks, created_by, updated_by
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, $16, $16)
ON CONFLICT (employee_id, work_date) DO UPDATE SET
    shift_id = EXCLUDED.shift_id,
    attendance_policy_id = EXCLUDED.attendance_policy_id,
    first_check_in_at = EXCLUDED.first_check_in_at,
    last_check_out_at = EXCLUDED.last_check_out_at,
    worked_minutes = EXCLUDED.worked_minutes,
    late_minutes = EXCLUDED.late_minutes,
    early_leave_minutes = EXCLUDED.early_leave_minutes,
    overtime_minutes = EXCLUDED.overtime_minutes,
    status = EXCLUDED.status,
    source = EXCLUDED.source,
    remarks = EXCLUDED.remarks,
    updated_by = EXCLUDED.updated_by,
    updated_at = NOW()
WHERE NOT attendance_records.is_locked
  AND (attendance_records.source <> 'correction' OR EXCLUDED.source = 'correction')
RETURNING *;

-- name: GetAttendanceRecordByID :one
SELECT * FROM attendance_records
WHERE id = $1 AND tenant_id = $2 AND company_id = $3;

-- name: GetAttendanceRecordByEmpDate :one
SELECT * FROM attendance_records
WHERE tenant_id = $1 AND company_id = $2 AND employee_id = $3 AND work_date = $4;

-- name: ListAttendanceRecords :many
SELECT a.*, coalesce(s.timezone,'Asia/Jakarta')::text AS shift_timezone,
       coalesce(to_char(a.first_check_in_at AT TIME ZONE coalesce(s.timezone,'Asia/Jakarta'), 'YYYY-MM-DD HH24:MI'),'')::text AS check_in_local,
       coalesce(to_char(a.last_check_out_at AT TIME ZONE coalesce(s.timezone,'Asia/Jakarta'), 'YYYY-MM-DD HH24:MI'),'')::text AS check_out_local
FROM attendance_records a
LEFT JOIN shifts s ON s.id=a.shift_id AND s.tenant_id=a.tenant_id AND s.company_id=a.company_id
WHERE a.tenant_id = $1
  AND (sqlc.narg('visible_ids')::uuid[] IS NULL OR a.employee_id = ANY(sqlc.narg('visible_ids')::uuid[]))
  AND a.company_id = $2
  AND (sqlc.narg('employee_id')::uuid IS NULL OR a.employee_id = sqlc.narg('employee_id'))
  AND (sqlc.narg('status')::text IS NULL OR a.status = sqlc.narg('status'))
  AND (sqlc.narg('from_date')::date IS NULL OR a.work_date >= sqlc.narg('from_date'))
  AND (sqlc.narg('to_date')::date IS NULL OR a.work_date <= sqlc.narg('to_date'))
ORDER BY a.work_date DESC, a.created_at DESC, a.id
LIMIT $3 OFFSET $4;

-- name: ListCheckinsByRecordID :many
SELECT * FROM attendance_checkins
WHERE attendance_record_id = $1 AND tenant_id = $2 AND company_id = $3
ORDER BY punched_at ASC;

-- Attendance Exceptions
-- name: InsertAttendanceException :one
INSERT INTO attendance_exceptions (tenant_id, company_id, attendance_record_id, employee_id, exception_type, severity)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING *;

-- name: ListAttendanceExceptionsByRecord :many
SELECT * FROM attendance_exceptions
WHERE attendance_record_id = $1 AND tenant_id = $2 AND company_id = $3
ORDER BY created_at DESC;

-- Attendance Corrections (retaining original timestamps and approval history)
-- name: CreateAttendanceCorrection :one
INSERT INTO attendance_corrections (
    tenant_id, company_id, employee_id, attendance_record_id, work_date,
    original_check_in_at, original_check_out_at, requested_check_in_at, requested_check_out_at,
    reason, status, created_by, shift_timezone
) VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, 'pending', $11, $12)
RETURNING *;

-- name: GetAttendanceCorrectionByID :one
SELECT * FROM attendance_corrections
WHERE id = $1 AND tenant_id = $2 AND company_id = $3;

-- name: DecideAttendanceCorrection :one
UPDATE attendance_corrections
SET status = $4,
    approved_by = $5,
    approved_at = NOW(),
    updated_at = NOW()
WHERE id = $1 AND tenant_id = $2 AND company_id = $3 AND status = 'pending'
RETURNING *;
