# RUKUNO - Phase 6: Attendance & Shift Management

## 1. Overview
Phase 6 delivers **Shift Management** and a production-oriented **Attendance Engine** (`internal/modules/attendance`) aligned with ERPNext HRMS concepts and the Phase 2 PostgreSQL 17 schema.

## 2. Shift Management
- **Shift Definitions**: Fixed and overnight (cross-midnight) shifts with per-shift IANA timezone, break duration, late grace period, and early-departure grace period.
- **Schedules & Assignments**: Supports both direct shift assignments and rotating/weekly `shift_schedules` with non-overlapping effective-date exclusion constraints (`excl_shift_assignment_no_overlap`).
- **Shift Swaps**: Tracks employee-to-employee swap requests (`shift_swap_requests`).

## 3. Raw Capture, Deduplication & Calculation Engine
- **Extensible Sources**: Captures immutable raw events in `attendance_checkins` with `source` (`web`, `mobile`, `device`, `manual`), `device_identifier`, and `raw_metadata` JSONB separately from calculated daily `attendance_records`.
- **Biometric Deduplication**: Duplicate `(employee_id, log_type, punched_at, device_identifier)` events return `200 OK` with `deduplicated: true` without creating duplicate punches.
- **Order**: Each work date starts with a check-in. New events must alternate in chronological order. Another pair requires `allow_multiple_checkins`. Invalid events return `409` without creating raw events. A short test pair can be marked absent if worked minutes are below the half-day threshold.
- **Overnight Shift Anchoring**: `AnchorWorkDate` anchors morning check-outs on overnight shifts (e.g., 22:00-06:00) back to the shift start `work_date` in the shift's IANA timezone.
- **Configurable Attendance Policies**: Companies can define distinct policies (`min_work_minutes_full_day`, `min_work_minutes_half_day`, `allow_multiple_checkins`, `require_geofence`, overtime thresholds, rounding steps, and missing-checkout action: `flag_exception`, `half_day`, or `absent`).
- **Holiday & Leave Integration**: Evaluates company holiday calendars (`holidays`) and approved leave (`leave_application_days`) before marking absences.

## 4. Geolocation & Privacy Policy
- **Geofence Validation**: Uses Haversine distance (`DistanceMeters`) against `work_locations(latitude, longitude, geofence_radius_m)`. Rejects out-of-range punches with `422 OUTSIDE_GEOFENCE` when `require_geofence = true`, or records an `outside_geofence` exception when advisory.
- **Location Access Control**: Raw coordinates (`latitude`, `longitude`) are omitted from `GET /api/v1/attendance/{id}` unless the caller owns the attendance record or holds `attendance:location:read`.
- **Retention**: Raw GPS coordinates should be purged or nullified after 180 days (or company policy window) while retaining daily `attendance_records` for statutory payroll retention (minimum 5 years).

## 5. Corrections & Approval
- `POST /api/v1/attendance/corrections` snapshots `original_check_in_at` and `original_check_out_at` alongside requested timestamps.
- Flutter submits `check_in_local` and `check_out_local` as `YYYY-MM-DD HH:mm` in the shift's time zone. The API also accepts RFC3339 instants. Migration 16 records the zone at submission for manager review. Older corrections without a recorded zone are explicitly shown in UTC.
- A stale correction cannot overwrite punches made since submission. Approved corrections block new punches for that work date; request another correction instead.
- `POST /api/v1/attendance/{id}/approve` marks the correction approved, preserves all original raw punches in `attendance_checkins`, and recalculates `attendance_records` with `source = 'correction'`.

## 6. Verification
Verified with `go test -count=1 -race ./...` covering all 10 required scenarios: normal working days, overnight shifts, multiple check-ins, missing check-out, late arrival, early departure, approved corrections, duplicate device events, timezone differences (`Asia/Jakarta` vs `Asia/Makassar`), holiday schedules, and coordinate privacy.
