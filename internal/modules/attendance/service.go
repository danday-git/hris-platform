package attendance

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"

	dbgen "github.com/danday-git/hris-platform/internal/db/gen"
	"github.com/danday-git/hris-platform/internal/infrastructure/database"
	"github.com/danday-git/hris-platform/internal/modules/iam"
	"github.com/danday-git/hris-platform/internal/modules/iam/security"
	"github.com/danday-git/hris-platform/internal/modules/workflow"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
)

const (
	PermAttendanceRead     = "attendance:read"
	PermAttendanceWrite    = "attendance:write"
	PermAttendanceApprove  = "attendance:approve"
	PermAttendanceLocation = "attendance:location:read"
	PermShiftRead          = "shifts:read"
	PermShiftWrite         = "shifts:write"
)

var (
	ErrNotFound        = errors.New("attendance or shift record not found")
	ErrConflict        = errors.New("duplicate or overlapping shift/attendance record")
	ErrInvalidInput    = errors.New("invalid shift or attendance input")
	ErrOutsideGeofence = errors.New("punch location is outside configured work location geofence")
	ErrPunchOrder      = errors.New("Check in before checking out. If already checked in, check out first.")
	ErrPunchLocked     = errors.New("Attendance is locked or corrected. Contact HR to request a change.")
	ErrPunchClosed     = errors.New("Another check-in is not allowed for this work date.")
)

type Service struct {
	Workflow *workflow.Service
	pg       *database.Postgres
	queries  *dbgen.Queries
	tx       *database.TxManager
	authz    *iam.AuthzService
	audit    *security.AuditLogger
}

func NewService(pg *database.Postgres, authz *iam.AuthzService, audit *security.AuditLogger) *Service {
	return &Service{
		pg:      pg,
		queries: dbgen.New(pg.Pool),
		tx:      database.NewTxManager(pg.Pool),
		authz:   authz,
		audit:   audit,
	}
}

// --- Shifts & Schedules ---

type CreateShiftInput struct {
	Code                 string `json:"code" validate:"required,min=2,max=32"`
	Name                 string `json:"name" validate:"required,min=2,max=120"`
	StartTime            string `json:"start_time" validate:"required"` // HH:MM
	EndTime              string `json:"end_time" validate:"required"`   // HH:MM
	IsOvernight          bool   `json:"is_overnight"`
	BreakDurationMinutes int16  `json:"break_duration_minutes" validate:"gte=0"`
	GraceLateMinutes     int16  `json:"grace_late_minutes" validate:"gte=0"`
	GraceEarlyOutMinutes int16  `json:"grace_early_out_minutes" validate:"gte=0"`
	Timezone             string `json:"timezone" validate:"omitempty,max=64"`
}

func (s *Service) ListShifts(ctx context.Context, tenantID, companyID uuid.UUID) ([]dbgen.ListShiftsByCompanyRow, error) {
	return s.queries.ListShiftsByCompany(ctx, dbgen.ListShiftsByCompanyParams{TenantID: tenantID, CompanyID: companyID})
}

func (s *Service) CreateShift(ctx context.Context, tenantID, companyID, actorID uuid.UUID, in CreateShiftInput, ip, ua string) (dbgen.CreateShiftRow, error) {
	st, err := parsePGTime(in.StartTime)
	if err != nil {
		return dbgen.CreateShiftRow{}, fmt.Errorf("%w: start_time must be HH:MM", ErrInvalidInput)
	}
	et, err := parsePGTime(in.EndTime)
	if err != nil {
		return dbgen.CreateShiftRow{}, fmt.Errorf("%w: end_time must be HH:MM", ErrInvalidInput)
	}
	tz := strings.TrimSpace(in.Timezone)
	if tz == "" {
		tz = "Asia/Jakarta"
	}
	if _, err := time.LoadLocation(tz); err != nil {
		return dbgen.CreateShiftRow{}, fmt.Errorf("%w: invalid timezone %q", ErrInvalidInput, tz)
	}
	row, err := s.queries.CreateShift(ctx, dbgen.CreateShiftParams{
		TenantID: tenantID, CompanyID: companyID, Upper: strings.TrimSpace(in.Code),
		Name: strings.TrimSpace(in.Name), StartTime: st, EndTime: et, IsOvernight: in.IsOvernight,
		BreakDurationMinutes: in.BreakDurationMinutes, GraceLateMinutes: in.GraceLateMinutes,
		GraceEarlyOutMinutes: in.GraceEarlyOutMinutes, Timezone: tz,
		CreatedBy: uuid.NullUUID{UUID: actorID, Valid: true},
	})
	if err != nil {
		return dbgen.CreateShiftRow{}, mapPGErr(err)
	}
	s.audit.Record(ctx, nil, security.AuditEvent{
		TenantID: tenantID, CompanyID: &companyID, ActorUserID: &actorID,
		Action: "shift.create", EntityType: "shift", EntityID: &row.ID,
		ChangedFields: map[string]any{"code": row.Code, "is_overnight": row.IsOvernight, "timezone": row.Timezone},
		IPAddress:     ip, UserAgent: ua,
	})
	return row, nil
}

type CreateShiftAssignmentInput struct {
	EmployeeID      uuid.UUID  `json:"employee_id" validate:"required"`
	ShiftID         *uuid.UUID `json:"shift_id"`
	ShiftScheduleID *uuid.UUID `json:"shift_schedule_id"`
	EffectiveFrom   string     `json:"effective_from" validate:"required"`
	EffectiveTo     *string    `json:"effective_to"`
}

func (s *Service) CreateShiftAssignment(ctx context.Context, tenantID, companyID, actorID uuid.UUID, in CreateShiftAssignmentInput, ip, ua string) (dbgen.ShiftAssignment, error) {
	if in.ShiftID == nil && in.ShiftScheduleID == nil {
		return dbgen.ShiftAssignment{}, fmt.Errorf("%w: shift_id or shift_schedule_id required", ErrInvalidInput)
	}
	ef, err := time.Parse("2006-01-02", in.EffectiveFrom)
	if err != nil {
		return dbgen.ShiftAssignment{}, fmt.Errorf("%w: effective_from must be YYYY-MM-DD", ErrInvalidInput)
	}
	var et pgtype.Date
	if in.EffectiveTo != nil && strings.TrimSpace(*in.EffectiveTo) != "" {
		t, err := time.Parse("2006-01-02", strings.TrimSpace(*in.EffectiveTo))
		if err != nil {
			return dbgen.ShiftAssignment{}, ErrInvalidInput
		}
		et = pgtype.Date{Time: t, Valid: true}
	}
	row, err := s.queries.CreateShiftAssignment(ctx, dbgen.CreateShiftAssignmentParams{
		TenantID: tenantID, CompanyID: companyID, EmployeeID: in.EmployeeID,
		ShiftID: optUUID(in.ShiftID), ShiftScheduleID: optUUID(in.ShiftScheduleID),
		EffectiveFrom: pgtype.Date{Time: ef, Valid: true}, EffectiveTo: et,
		CreatedBy: uuid.NullUUID{UUID: actorID, Valid: true},
	})
	if err != nil {
		return dbgen.ShiftAssignment{}, mapPGErr(err)
	}
	s.audit.Record(ctx, nil, security.AuditEvent{
		TenantID: tenantID, CompanyID: &companyID, ActorUserID: &actorID,
		Action: "shift.assign", EntityType: "shift_assignment", EntityID: &row.ID,
		ChangedFields: map[string]any{"employee_id": in.EmployeeID, "effective_from": in.EffectiveFrom},
		IPAddress:     ip, UserAgent: ua,
	})
	return row, nil
}

type CreateShiftSwapInput struct {
	RequesterEmployeeID uuid.UUID `json:"requester_employee_id" validate:"required"`
	TargetEmployeeID    uuid.UUID `json:"target_employee_id" validate:"required"`
	SwapDate            string    `json:"swap_date" validate:"required"`
	RequesterShiftID    uuid.UUID `json:"requester_shift_id" validate:"required"`
	TargetShiftID       uuid.UUID `json:"target_shift_id" validate:"required"`
	Reason              *string   `json:"reason"`
}

func (s *Service) CreateShiftSwap(ctx context.Context, tenantID, companyID uuid.UUID, in CreateShiftSwapInput) (dbgen.ShiftSwapRequest, error) {
	sd, err := time.Parse("2006-01-02", in.SwapDate)
	if err != nil {
		return dbgen.ShiftSwapRequest{}, ErrInvalidInput
	}
	var reason pgtype.Text
	if in.Reason != nil {
		reason = pgtype.Text{String: *in.Reason, Valid: true}
	}
	row, err := s.queries.CreateShiftSwapRequest(ctx, dbgen.CreateShiftSwapRequestParams{
		TenantID: tenantID, CompanyID: companyID, RequesterEmployeeID: in.RequesterEmployeeID,
		TargetEmployeeID: in.TargetEmployeeID, SwapDate: pgtype.Date{Time: sd, Valid: true},
		RequesterShiftID: in.RequesterShiftID, TargetShiftID: in.TargetShiftID, Reason: reason,
	})
	if err != nil {
		return dbgen.ShiftSwapRequest{}, mapPGErr(err)
	}
	return row, nil
}

type CreatePolicyInput struct {
	Code                  string `json:"code" validate:"required,min=2,max=32"`
	Name                  string `json:"name" validate:"required,min=2,max=150"`
	MinWorkMinutesFullDay int16  `json:"min_work_minutes_full_day" validate:"gt=0"`
	MinWorkMinutesHalfDay int16  `json:"min_work_minutes_half_day" validate:"gt=0"`
	AllowMultipleCheckins bool   `json:"allow_multiple_checkins"`
	RequireGeofence       bool   `json:"require_geofence"`
	IsDefault             bool   `json:"is_default"`
}

func (s *Service) CreatePolicy(ctx context.Context, tenantID, companyID, actorID uuid.UUID, in CreatePolicyInput) (dbgen.AttendancePolicy, error) {
	row, err := s.queries.CreateAttendancePolicy(ctx, dbgen.CreateAttendancePolicyParams{
		TenantID: tenantID, CompanyID: companyID, Upper: strings.TrimSpace(in.Code),
		Name: strings.TrimSpace(in.Name), MinWorkMinutesFullDay: in.MinWorkMinutesFullDay,
		MinWorkMinutesHalfDay: in.MinWorkMinutesHalfDay, AllowMultipleCheckins: in.AllowMultipleCheckins,
		RequireGeofence: in.RequireGeofence, IsDefault: in.IsDefault,
		CreatedBy: uuid.NullUUID{UUID: actorID, Valid: true},
	})
	if err != nil {
		return dbgen.AttendancePolicy{}, mapPGErr(err)
	}
	return row, nil
}

// --- Raw Attendance Capture & Daily Recalculation ---

type PunchInput struct {
	EmployeeID       uuid.UUID      `json:"employee_id" validate:"required"`
	PunchedAt        *time.Time     `json:"punched_at"` // defaults to time.Now().UTC()
	Source           string         `json:"source" validate:"omitempty,oneof=web mobile device manual"`
	DeviceIdentifier *string        `json:"device_identifier"`
	WorkLocationID   *uuid.UUID     `json:"work_location_id"`
	Latitude         *float64       `json:"latitude"`
	Longitude        *float64       `json:"longitude"`
	RawMetadata      map[string]any `json:"raw_metadata"`
}

type PunchResponse struct {
	Deduplicated bool                   `json:"deduplicated"`
	CheckinID    uuid.UUID              `json:"checkin_id"`
	Record       dbgen.AttendanceRecord `json:"record"`
	Exceptions   []string               `json:"exceptions"`
}

func (s *Service) RecordPunch(ctx context.Context, tenantID, companyID, actorID uuid.UUID, logType string, in PunchInput, ip, ua string) (PunchResponse, error) {
	punchedAt := time.Now().UTC()
	if in.PunchedAt != nil && !in.PunchedAt.IsZero() {
		punchedAt = in.PunchedAt.UTC()
	}
	source := in.Source
	if source == "" {
		source = "web"
	}
	// Resolve policy and enforce geofence before saving a punch.
	policySpec, policyID, err := s.resolvePolicy(ctx, tenantID, companyID)
	if err != nil {
		return PunchResponse{}, err
	}
	outsideGeofence := false
	if policySpec.RequireGeofence {
		if in.Latitude == nil || in.Longitude == nil {
			return PunchResponse{}, ErrOutsideGeofence
		}
		if *in.Latitude < -90 || *in.Latitude > 90 || *in.Longitude < -180 || *in.Longitude > 180 {
			return PunchResponse{}, ErrInvalidInput
		}
		emp, err := s.queries.GetEmployeeByID(ctx, dbgen.GetEmployeeByIDParams{TenantID: tenantID, CompanyID: companyID, ID: in.EmployeeID})
		if err != nil {
			return PunchResponse{}, err
		}
		if emp.WorkLocationID.Valid {
			if in.WorkLocationID != nil && *in.WorkLocationID != emp.WorkLocationID.UUID {
				return PunchResponse{}, ErrOutsideGeofence
			}
			in.WorkLocationID = &emp.WorkLocationID.UUID
		}
		if in.WorkLocationID == nil {
			sites, err := s.queries.ListWorkLocationsByCompany(ctx, dbgen.ListWorkLocationsByCompanyParams{TenantID: tenantID, CompanyID: companyID})
			if err != nil {
				return PunchResponse{}, err
			}
			for _, site := range sites {
				if !site.IsActive || site.IsRemote || !site.GeofenceRadiusM.Valid {
					continue
				}
				lat, _ := site.Latitude.Float64Value()
				lon, _ := site.Longitude.Float64Value()
				if lat.Valid && lon.Valid && DistanceMeters(*in.Latitude, *in.Longitude, lat.Float64, lon.Float64) <= float64(site.GeofenceRadiusM.Int32) {
					in.WorkLocationID = &site.ID
					break
				}
			}
		}
	}
	if in.WorkLocationID != nil && in.Latitude != nil && in.Longitude != nil {
		loc, err := s.queries.GetWorkLocationByID(ctx, dbgen.GetWorkLocationByIDParams{
			ID: *in.WorkLocationID, TenantID: tenantID, CompanyID: companyID,
		})
		if err == nil && loc.IsActive && !loc.IsRemote && loc.Latitude.Valid && loc.Longitude.Valid && loc.GeofenceRadiusM.Valid {
			locLat, _ := loc.Latitude.Float64Value()
			locLon, _ := loc.Longitude.Float64Value()
			dist := DistanceMeters(*in.Latitude, *in.Longitude, locLat.Float64, locLon.Float64)
			if dist > float64(loc.GeofenceRadiusM.Int32) {
				if policySpec.RequireGeofence {
					return PunchResponse{}, ErrOutsideGeofence
				}
				outsideGeofence = true
			}
		} else if policySpec.RequireGeofence {
			return PunchResponse{}, ErrOutsideGeofence
		}
	} else if policySpec.RequireGeofence {
		return PunchResponse{}, ErrOutsideGeofence
	}

	// The work date owns the raw events, even outside scheduled hours.
	shiftSpec, shiftID, isRestDay := s.resolveShift(ctx, tenantID, companyID, in.EmployeeID, punchedAt)
	workDate := AnchorWorkDate(punchedAt, logType, shiftSpec)

	rawMetaBytes, _ := json.Marshal(in.RawMetadata)
	if len(rawMetaBytes) == 0 || string(rawMetaBytes) == "null" {
		rawMetaBytes = []byte("{}")
	}

	var resp PunchResponse
	err = s.tx.WithinTransaction(ctx, func(txCtx context.Context, q *dbgen.Queries) error {
		// Serialize even the first pair, when there is no attendance record to lock.
		if _, err := q.GetEmployeeForLifecycle(txCtx, dbgen.GetEmployeeForLifecycleParams{
			TenantID: tenantID, CompanyID: companyID, ID: in.EmployeeID,
		}); err != nil {
			return err
		}
		prev, err := q.GetAttendanceRecordByEmpDate(txCtx, dbgen.GetAttendanceRecordByEmpDateParams{
			TenantID: tenantID, CompanyID: companyID, EmployeeID: in.EmployeeID,
			WorkDate: pgtype.Date{Time: workDate, Valid: true},
		})
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		var punches []RawPunch
		if prev.ID != uuid.Nil {
			if existingID, err := q.FindDuplicateCheckin(txCtx, dbgen.FindDuplicateCheckinParams{
				TenantID: tenantID, CompanyID: companyID, EmployeeID: in.EmployeeID,
				LogType: logType, PunchedAt: punchedAt, DeviceIdentifier: optText(in.DeviceIdentifier),
			}); err == nil {
				resp = PunchResponse{Deduplicated: true, CheckinID: existingID, Record: prev, Exceptions: []string{}}
				return nil
			} else if !errors.Is(err, pgx.ErrNoRows) {
				return err
			}
			if prev.Source == "correction" || prev.IsLocked {
				return ErrPunchLocked
			}
			rows, err := q.ListCheckinsByRecordID(txCtx, dbgen.ListCheckinsByRecordIDParams{
				TenantID: tenantID, CompanyID: companyID, AttendanceRecordID: optUUID(&prev.ID),
			})
			if err != nil {
				return err
			}
			for _, r := range rows {
				punches = append(punches, RawPunch{LogType: r.LogType, PunchedAt: r.PunchedAt})
			}
		}
		if n := len(punches); n > 0 {
			last := punches[n-1]
			if last.LogType == logType || !punchedAt.After(last.PunchedAt) {
				return ErrPunchOrder
			}
			if logType == "in" && !policySpec.AllowMultipleCheckins {
				return ErrPunchClosed
			}
		} else if logType != "in" {
			return ErrPunchOrder
		}
		punches = append(punches, RawPunch{LogType: logType, PunchedAt: punchedAt})

		isHoliday, err := q.IsCompanyHoliday(txCtx, dbgen.IsCompanyHolidayParams{
			TenantID: tenantID, CompanyID: companyID, HolidayDate: pgtype.Date{Time: workDate, Valid: true},
		})
		if err != nil {
			return err
		}
		hasLeave, err := q.HasApprovedLeaveOnDate(txCtx, dbgen.HasApprovedLeaveOnDateParams{
			TenantID: tenantID, CompanyID: companyID, EmployeeID: in.EmployeeID, LeaveDate: pgtype.Date{Time: workDate, Valid: true},
		})

		if err != nil {
			return err
		}
		if hasLeave {
			return ErrPunchClosed
		}
		eval := Evaluate(EvaluationInput{
			WorkDate: workDate, Shift: shiftSpec, Policy: policySpec,
			Punches: punches, IsHoliday: isHoliday, IsRestDay: isRestDay,
		})
		if outsideGeofence {
			eval.Exceptions = append(eval.Exceptions, "outside_geofence")
		}

		rec, err := q.UpsertAttendanceRecord(txCtx, dbgen.UpsertAttendanceRecordParams{
			TenantID: tenantID, CompanyID: companyID, EmployeeID: in.EmployeeID,
			ShiftID: shiftID, AttendancePolicyID: policyID,
			WorkDate:       pgtype.Date{Time: workDate, Valid: true},
			FirstCheckInAt: optTimestamptz(eval.FirstCheckInAt), LastCheckOutAt: optTimestamptz(eval.LastCheckOutAt),
			WorkedMinutes: int32(eval.WorkedMinutes), LateMinutes: int32(eval.LateMinutes),
			EarlyLeaveMinutes: int32(eval.EarlyLeaveMinutes), OvertimeMinutes: int32(eval.OvertimeMinutes),
			Status: eval.Status, Source: source, CreatedBy: uuid.NullUUID{UUID: actorID, Valid: true},
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrPunchLocked
		}
		if err != nil {
			return mapPGErr(err)
		}
		chk, err := q.InsertAttendanceCheckin(txCtx, dbgen.InsertAttendanceCheckinParams{
			TenantID: tenantID, CompanyID: companyID, EmployeeID: in.EmployeeID,
			AttendanceRecordID: optUUID(&rec.ID),
			LogType:            logType, PunchedAt: punchedAt, Source: source,
			DeviceIdentifier: optText(in.DeviceIdentifier), WorkLocationID: optUUID(in.WorkLocationID),
			Latitude: optNumeric(in.Latitude), Longitude: optNumeric(in.Longitude),
			RawMetadata: rawMetaBytes,
		})
		if err != nil {
			return mapPGErr(err)
		}
		for _, ex := range eval.Exceptions {
			_, _ = q.InsertAttendanceException(txCtx, dbgen.InsertAttendanceExceptionParams{
				TenantID: tenantID, CompanyID: companyID, AttendanceRecordID: rec.ID,
				EmployeeID: in.EmployeeID, ExceptionType: ex, Severity: "warning",
			})
		}
		resp = PunchResponse{Deduplicated: false, CheckinID: chk.ID, Record: rec, Exceptions: eval.Exceptions}
		return nil
	})
	if err != nil {
		return PunchResponse{}, err
	}

	if resp.Deduplicated {
		return resp, nil
	}
	s.audit.Record(ctx, nil, security.AuditEvent{
		TenantID: tenantID, CompanyID: &companyID, ActorUserID: &actorID,
		Action: "attendance.punch." + logType, EntityType: "attendance_record", EntityID: &resp.Record.ID,
		ChangedFields: map[string]any{"employee_id": in.EmployeeID, "source": source, "status": resp.Record.Status},
		IPAddress:     ip, UserAgent: ua,
	})
	return resp, nil
}

// --- List & Detail with Location Privacy ---

type AttendanceDetail struct {
	Record     dbgen.AttendanceRecord      `json:"record"`
	Checkins   []SanitizedCheckin          `json:"checkins"`
	Exceptions []dbgen.AttendanceException `json:"exceptions"`
}

type SanitizedCheckin struct {
	ID               uuid.UUID `json:"id"`
	LogType          string    `json:"log_type"`
	PunchedAt        time.Time `json:"punched_at"`
	Source           string    `json:"source"`
	DeviceIdentifier *string   `json:"device_identifier,omitempty"`
	Latitude         *float64  `json:"latitude,omitempty"`
	Longitude        *float64  `json:"longitude,omitempty"`
}

func (s *Service) ListAttendance(ctx context.Context, tenantID, companyID uuid.UUID, empID *uuid.UUID, status *string, fromDate, toDate *time.Time, limit, offset int32) ([]dbgen.ListAttendanceRecordsRow, error) {
	if limit <= 0 || limit > 200 {
		limit = 25
	}
	var fd, td pgtype.Date
	if fromDate != nil {
		fd = pgtype.Date{Time: *fromDate, Valid: true}
	}
	if toDate != nil {
		td = pgtype.Date{Time: *toDate, Valid: true}
	}
	return s.queries.ListAttendanceRecords(ctx, dbgen.ListAttendanceRecordsParams{
		VisibleIds: iam.VisibleIDs(ctx),
		TenantID:   tenantID, CompanyID: companyID, Limit: limit, Offset: offset,
		EmployeeID: optUUID(empID), Status: optText(status), FromDate: fd, ToDate: td,
	})
}

func (s *Service) GetAttendanceDetail(ctx context.Context, p *iam.Principal, companyID, recordID uuid.UUID) (AttendanceDetail, error) {
	rec, err := s.queries.GetAttendanceRecordByID(ctx, dbgen.GetAttendanceRecordByIDParams{
		ID: recordID, TenantID: p.TenantID, CompanyID: companyID,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return AttendanceDetail{}, ErrNotFound
		}
		return AttendanceDetail{}, err
	}
	raws, err := s.queries.ListCheckinsByRecordID(ctx, dbgen.ListCheckinsByRecordIDParams{
		AttendanceRecordID: uuid.NullUUID{UUID: rec.ID, Valid: true}, TenantID: p.TenantID, CompanyID: companyID,
	})
	if err != nil {
		return AttendanceDetail{}, err
	}
	excs, _ := s.queries.ListAttendanceExceptionsByRecord(ctx, dbgen.ListAttendanceExceptionsByRecordParams{
		AttendanceRecordID: rec.ID, TenantID: p.TenantID, CompanyID: companyID,
	})

	// Do not expose employee location coordinates to unauthorized users.
	allowLoc := (p.EmployeeID != nil && *p.EmployeeID == rec.EmployeeID) ||
		s.authz.RequirePermission(ctx, p.TenantID, p.UserID, &companyID, PermAttendanceLocation) == nil

	sanitized := make([]SanitizedCheckin, 0, len(raws))
	for _, r := range raws {
		sc := SanitizedCheckin{ID: r.ID, LogType: r.LogType, PunchedAt: r.PunchedAt, Source: r.Source}
		if r.DeviceIdentifier.Valid {
			d := r.DeviceIdentifier.String
			sc.DeviceIdentifier = &d
		}
		if allowLoc {
			if r.Latitude.Valid {
				if f, err := r.Latitude.Float64Value(); err == nil {
					v := f.Float64
					sc.Latitude = &v
				}
			}
			if r.Longitude.Valid {
				if f, err := r.Longitude.Float64Value(); err == nil {
					v := f.Float64
					sc.Longitude = &v
				}
			}
		}
		sanitized = append(sanitized, sc)
	}
	return AttendanceDetail{Record: rec, Checkins: sanitized, Exceptions: excs}, nil
}

// --- Attendance Corrections & Approval ---

type CreateCorrectionInput struct {
	EmployeeID          uuid.UUID  `json:"employee_id" validate:"required"`
	WorkDate            string     `json:"work_date" validate:"required"`
	RequestedCheckInAt  *time.Time `json:"requested_check_in_at"`
	RequestedCheckOutAt *time.Time `json:"requested_check_out_at"`
	CheckInLocal        string     `json:"check_in_local"`
	CheckOutLocal       string     `json:"check_out_local"`
	Reason              string     `json:"reason" validate:"required,min=3,max=500"`
}

func (s *Service) SubmitCorrection(ctx context.Context, tenantID, companyID, actorID uuid.UUID, in CreateCorrectionInput, ip, ua string) (dbgen.AttendanceCorrection, error) {
	wd, err := time.Parse("2006-01-02", in.WorkDate)
	if err != nil {
		return dbgen.AttendanceCorrection{}, ErrInvalidInput
	}
	shift, _, _ := s.resolveShift(ctx, tenantID, companyID, in.EmployeeID, wd)
	loc, err := time.LoadLocation(shift.Timezone)
	if err != nil {
		return dbgen.AttendanceCorrection{}, ErrInvalidInput
	}
	resolve := func(kind, local string, instant *time.Time) (*time.Time, error) {
		if local != "" {
			const layout = "2006-01-02 15:04"
			t, err := time.ParseInLocation(layout, local, loc)
			if err != nil || t.Format(layout) != local || instant != nil {
				return nil, ErrInvalidInput
			}
			instant = &t
		}
		if instant != nil && !AnchorWorkDate(*instant, kind, shift).Equal(wd) {
			return nil, fmt.Errorf("%w: time must belong to the work date in %s", ErrInvalidInput, shift.Timezone)
		}
		return instant, nil
	}
	in.RequestedCheckInAt, err = resolve("in", in.CheckInLocal, in.RequestedCheckInAt)
	if err != nil {
		return dbgen.AttendanceCorrection{}, err
	}
	in.RequestedCheckOutAt, err = resolve("out", in.CheckOutLocal, in.RequestedCheckOutAt)
	if err != nil {
		return dbgen.AttendanceCorrection{}, err
	}
	if in.RequestedCheckInAt == nil && in.RequestedCheckOutAt == nil {
		return dbgen.AttendanceCorrection{}, ErrInvalidInput
	}
	var recID uuid.NullUUID
	var origIn, origOut pgtype.Timestamptz
	if rec, err := s.queries.GetAttendanceRecordByEmpDate(ctx, dbgen.GetAttendanceRecordByEmpDateParams{
		TenantID: tenantID, CompanyID: companyID, EmployeeID: in.EmployeeID, WorkDate: pgtype.Date{Time: wd, Valid: true},
	}); err == nil {
		recID = uuid.NullUUID{UUID: rec.ID, Valid: true}
		origIn = rec.FirstCheckInAt
		origOut = rec.LastCheckOutAt
		if rec.IsLocked {
			return dbgen.AttendanceCorrection{}, ErrPunchLocked
		}
	} else if !errors.Is(err, pgx.ErrNoRows) {
		return dbgen.AttendanceCorrection{}, err
	}
	start, end := origIn, origOut
	if in.RequestedCheckInAt != nil {
		start = optTimestamptz(in.RequestedCheckInAt)
	}
	if in.RequestedCheckOutAt != nil {
		end = optTimestamptz(in.RequestedCheckOutAt)
	}
	if !start.Valid || (end.Valid && !end.Time.After(start.Time)) {
		return dbgen.AttendanceCorrection{}, ErrInvalidInput
	}
	var cor dbgen.AttendanceCorrection
	err = s.tx.WithinTransaction(ctx, func(ctx context.Context, q *dbgen.Queries) error {
		var err error
		cor, err = q.CreateAttendanceCorrection(ctx, dbgen.CreateAttendanceCorrectionParams{
			TenantID: tenantID, CompanyID: companyID, EmployeeID: in.EmployeeID, AttendanceRecordID: recID,
			WorkDate: pgtype.Date{Time: wd, Valid: true}, OriginalCheckInAt: origIn, OriginalCheckOutAt: origOut,
			RequestedCheckInAt: optTimestamptz(in.RequestedCheckInAt), RequestedCheckOutAt: optTimestamptz(in.RequestedCheckOutAt),
			ShiftTimezone: pgtype.Text{String: shift.Timezone, Valid: true},
			Reason:        in.Reason, CreatedBy: uuid.NullUUID{UUID: actorID, Valid: true},
		})
		if err != nil {
			return err
		}
		cor.WorkflowInstanceID, err = s.Workflow.Link(ctx, tenantID, companyID, workflow.StartInstanceInput{EntityType: "attendance_correction", EntityID: cor.ID, RequesterUserID: actorID})
		return err
	})
	if err != nil {
		return dbgen.AttendanceCorrection{}, mapPGErr(err)
	}
	s.audit.Record(ctx, nil, security.AuditEvent{
		TenantID: tenantID, CompanyID: &companyID, ActorUserID: &actorID,
		Action: "attendance.correction.submit", EntityType: "attendance_correction", EntityID: &cor.ID,
		ChangedFields: map[string]any{"employee_id": in.EmployeeID, "work_date": in.WorkDate},
		IPAddress:     ip, UserAgent: ua,
	})
	return cor, nil
}

func (s *Service) DecideCorrection(ctx context.Context, tenantID, companyID, correctionID, actorID uuid.UUID, approve bool, ip, ua string) (dbgen.AttendanceCorrection, error) {
	return s.decideCorrection(ctx, tenantID, companyID, correctionID, actorID, approve, ip, ua, uuid.NullUUID{})
}

func (s *Service) WorkflowDecision(ctx context.Context, inst dbgen.WorkflowInstance, actor uuid.UUID) error {
	_, err := s.decideCorrection(ctx, inst.TenantID, inst.CompanyID, inst.EntityID, actor, inst.Status == "approved", "", "workflow", uuid.NullUUID{UUID: inst.ID, Valid: true})
	return err
}

func (s *Service) decideCorrection(ctx context.Context, tenantID, companyID, correctionID, actorID uuid.UUID, approve bool, ip, ua string, link uuid.NullUUID) (dbgen.AttendanceCorrection, error) {
	decision := "rejected"
	if approve {
		decision = "approved"
	}
	var decided dbgen.AttendanceCorrection
	err := s.tx.WithinTransaction(ctx, func(txCtx context.Context, q *dbgen.Queries) error {
		var err error
		decided, err = q.DecideAttendanceCorrection(txCtx, dbgen.DecideAttendanceCorrectionParams{
			ID: correctionID, TenantID: tenantID, CompanyID: companyID,
			Status: decision, ApprovedBy: uuid.NullUUID{UUID: actorID, Valid: true},
		})
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}
		if decided.WorkflowInstanceID != link {
			return ErrNotFound
		}
		if link.Valid {
			emp, err := q.GetEmployeeByID(txCtx, dbgen.GetEmployeeByIDParams{ID: decided.EmployeeID, TenantID: tenantID, CompanyID: companyID})
			if err != nil || emp.UserID.UUID == actorID {
				return workflow.ErrUnauthorized
			}
		}
		if !approve {
			return nil
		}
		if _, err := q.GetEmployeeForLifecycle(txCtx, dbgen.GetEmployeeForLifecycleParams{
			TenantID: tenantID, CompanyID: companyID, ID: decided.EmployeeID,
		}); err != nil {
			return err
		}
		current, err := q.GetAttendanceRecordByEmpDate(txCtx, dbgen.GetAttendanceRecordByEmpDateParams{
			TenantID: tenantID, CompanyID: companyID, EmployeeID: decided.EmployeeID, WorkDate: decided.WorkDate,
		})
		if err != nil && !errors.Is(err, pgx.ErrNoRows) {
			return err
		}
		if current.IsLocked || current.ID != decided.AttendanceRecordID.UUID ||
			!current.FirstCheckInAt.Time.Equal(decided.OriginalCheckInAt.Time) ||
			!current.LastCheckOutAt.Time.Equal(decided.OriginalCheckOutAt.Time) {
			return ErrConflict
		}
		// Recalculate daily attendance record using the approved correction timestamps while preserving original raw punches.
		var punches []RawPunch
		if decided.RequestedCheckInAt.Valid {
			punches = append(punches, RawPunch{LogType: "in", PunchedAt: decided.RequestedCheckInAt.Time})
		} else if decided.OriginalCheckInAt.Valid {
			punches = append(punches, RawPunch{LogType: "in", PunchedAt: decided.OriginalCheckInAt.Time})
		}
		if decided.RequestedCheckOutAt.Valid {
			punches = append(punches, RawPunch{LogType: "out", PunchedAt: decided.RequestedCheckOutAt.Time})
		} else if decided.OriginalCheckOutAt.Valid {
			punches = append(punches, RawPunch{LogType: "out", PunchedAt: decided.OriginalCheckOutAt.Time})
		}
		local := *s
		local.queries = q
		shiftSpec, shiftID, isRestDay := local.resolveShift(txCtx, tenantID, companyID, decided.EmployeeID, decided.WorkDate.Time)
		if decided.ShiftTimezone.Valid && shiftSpec.Timezone != decided.ShiftTimezone.String {
			return ErrConflict
		}
		policySpec, policyID, err := local.resolvePolicy(txCtx, tenantID, companyID)
		if err != nil {
			return err
		}
		eval := Evaluate(EvaluationInput{
			WorkDate: decided.WorkDate.Time, Shift: shiftSpec, Policy: policySpec,
			Punches: punches, IsRestDay: isRestDay,
		})
		_, err = q.UpsertAttendanceRecord(txCtx, dbgen.UpsertAttendanceRecordParams{
			TenantID: tenantID, CompanyID: companyID, EmployeeID: decided.EmployeeID,
			ShiftID: shiftID, AttendancePolicyID: policyID, WorkDate: decided.WorkDate,
			FirstCheckInAt: optTimestamptz(eval.FirstCheckInAt), LastCheckOutAt: optTimestamptz(eval.LastCheckOutAt),
			WorkedMinutes: int32(eval.WorkedMinutes), LateMinutes: int32(eval.LateMinutes),
			EarlyLeaveMinutes: int32(eval.EarlyLeaveMinutes), OvertimeMinutes: int32(eval.OvertimeMinutes),
			Status: eval.Status, Source: "correction",
			Remarks:   pgtype.Text{String: "Approved correction: " + decided.Reason, Valid: true},
			CreatedBy: uuid.NullUUID{UUID: actorID, Valid: true},
		})
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrPunchLocked
		}
		return mapPGErr(err)
	})
	if err != nil {
		return dbgen.AttendanceCorrection{}, err
	}
	s.audit.Record(ctx, nil, security.AuditEvent{
		TenantID: tenantID, CompanyID: &companyID, ActorUserID: &actorID,
		Action: "attendance.correction." + decision, EntityType: "attendance_correction", EntityID: &decided.ID,
		ChangedFields: map[string]any{"status": decision}, IPAddress: ip, UserAgent: ua,
	})
	return decided, nil
}

// --- Shift & Policy Resolution ---

func (s *Service) resolveShift(ctx context.Context, tenantID, companyID, empID uuid.UUID, ref time.Time) (ShiftSpec, uuid.NullUUID, bool) {
	defaultShift := ShiftSpec{
		StartHour: 9, StartMinute: 0, EndHour: 17, EndMinute: 0,
		BreakDurationMinutes: 60, GraceLateMinutes: 15, Timezone: "Asia/Jakarta",
	}
	asgn, err := s.queries.GetActiveShiftAssignment(ctx, dbgen.GetActiveShiftAssignmentParams{
		TenantID: tenantID, CompanyID: companyID, EmployeeID: empID,
		EffectiveFrom: pgtype.Date{Time: ref.UTC(), Valid: true},
	})
	if err != nil {
		return defaultShift, uuid.NullUUID{}, false
	}
	var targetShiftID uuid.NullUUID
	if asgn.ShiftID.Valid {
		targetShiftID = asgn.ShiftID
	} else if asgn.ShiftScheduleID.Valid {
		sched, err := s.queries.GetShiftScheduleByID(ctx, dbgen.GetShiftScheduleByIDParams{
			ID: asgn.ShiftScheduleID.UUID, TenantID: tenantID, CompanyID: companyID,
		})
		if err == nil && sched.CycleDays > 0 {
			daysSince := int(ref.UTC().Truncate(24*time.Hour).Sub(asgn.EffectiveFrom.Time.UTC().Truncate(24*time.Hour)).Hours() / 24)
			if daysSince < 0 {
				daysSince = 0
			}
			dayIdx := int16((daysSince % int(sched.CycleDays)) + 1)
			if det, err := s.queries.GetShiftScheduleDetail(ctx, dbgen.GetShiftScheduleDetailParams{
				ShiftScheduleID: sched.ID, DayIndex: dayIdx,
			}); err == nil {
				if det.IsRestDay {
					return defaultShift, uuid.NullUUID{}, true
				}
				targetShiftID = det.ShiftID
			}
		}
	}
	if !targetShiftID.Valid {
		return defaultShift, uuid.NullUUID{}, false
	}
	sh, err := s.queries.GetShiftByID(ctx, dbgen.GetShiftByIDParams{
		ID: targetShiftID.UUID, TenantID: tenantID, CompanyID: companyID,
	})
	if err != nil {
		return defaultShift, uuid.NullUUID{}, false
	}
	shH, shM := pgTimeHM(sh.StartTime)
	ehH, ehM := pgTimeHM(sh.EndTime)
	return ShiftSpec{
		StartHour: shH, StartMinute: shM, EndHour: ehH, EndMinute: ehM,
		IsOvernight: sh.IsOvernight, BreakDurationMinutes: int(sh.BreakDurationMinutes),
		GraceLateMinutes: int(sh.GraceLateMinutes), GraceEarlyOutMinutes: int(sh.GraceEarlyOutMinutes),
		Timezone: sh.Timezone,
	}, targetShiftID, false
}

func (s *Service) resolvePolicy(ctx context.Context, tenantID, companyID uuid.UUID) (PolicySpec, uuid.NullUUID, error) {
	def := PolicySpec{MinWorkMinutesFullDay: 420, MinWorkMinutesHalfDay: 240, AllowMultipleCheckins: true, MissingCheckoutAction: "flag_exception"}
	pol, err := s.queries.GetDefaultAttendancePolicy(ctx, dbgen.GetDefaultAttendancePolicyParams{
		TenantID: tenantID, CompanyID: companyID,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return def, uuid.NullUUID{}, nil
		}
		return def, uuid.NullUUID{}, err
	}
	spec := PolicySpec{
		MinWorkMinutesFullDay: int(pol.MinWorkMinutesFullDay),
		MinWorkMinutesHalfDay: int(pol.MinWorkMinutesHalfDay),
		AllowMultipleCheckins: pol.AllowMultipleCheckins,
		RequireGeofence:       pol.RequireGeofence,
		MissingCheckoutAction: "flag_exception",
	}
	rules, err := s.queries.ListAttendancePolicyRules(ctx, dbgen.ListAttendancePolicyRulesParams{
		TenantID: tenantID, AttendancePolicyID: pol.ID,
	})
	for _, r := range rules {
		switch r.RuleType {
		case "overtime_threshold":
			spec.OvertimeThresholdMins = int(r.ThresholdMinutes)
		case "auto_absent":
			if r.Action == "half_day" || r.Action == "absent" {
				spec.MissingCheckoutAction = r.Action
			}
		}
	}
	return spec, uuid.NullUUID{UUID: pol.ID, Valid: true}, err
}

// --- Helpers ---

func parsePGTime(hhmm string) (pgtype.Time, error) {
	parts := strings.Split(strings.TrimSpace(hhmm), ":")
	if len(parts) < 2 {
		return pgtype.Time{}, errors.New("invalid time")
	}
	h, err1 := strconv.Atoi(parts[0])
	m, err2 := strconv.Atoi(parts[1])
	if err1 != nil || err2 != nil || h < 0 || h > 23 || m < 0 || m > 59 {
		return pgtype.Time{}, errors.New("invalid time range")
	}
	micro := int64(h*3600+m*60) * 1_000_000
	return pgtype.Time{Microseconds: micro, Valid: true}, nil
}

func pgTimeHM(t pgtype.Time) (int, int) {
	secs := t.Microseconds / 1_000_000
	return int(secs / 3600), int((secs % 3600) / 60)
}

func optText(v *string) pgtype.Text {
	if v == nil || strings.TrimSpace(*v) == "" {
		return pgtype.Text{}
	}
	return pgtype.Text{String: strings.TrimSpace(*v), Valid: true}
}

func optUUID(v *uuid.UUID) uuid.NullUUID {
	if v == nil {
		return uuid.NullUUID{}
	}
	return uuid.NullUUID{UUID: *v, Valid: true}
}

func optNumeric(v *float64) pgtype.Numeric {
	if v == nil {
		return pgtype.Numeric{}
	}
	var n pgtype.Numeric
	_ = n.Scan(fmt.Sprintf("%.6f", *v))
	return n
}

func optTimestamptz(t *time.Time) pgtype.Timestamptz {
	if t == nil {
		return pgtype.Timestamptz{}
	}
	return pgtype.Timestamptz{Time: t.UTC(), Valid: true}
}

func mapPGErr(err error) error {
	if err == nil {
		return nil
	}
	var pgErr *pgconn.PgError
	if errors.As(err, &pgErr) {
		switch pgErr.Code {
		case "23505", "23P01":
			return fmt.Errorf("%w: %s", ErrConflict, pgErr.ConstraintName)
		case "23503", "23514":
			return fmt.Errorf("%w: %s", ErrInvalidInput, pgErr.ConstraintName)
		}
	}
	return err
}
