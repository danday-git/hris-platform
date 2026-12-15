package leave

import (
	"context"
	"errors"
	"fmt"
	"github.com/danday-git/hris-platform/internal/modules/iam"
	"strings"
	"time"

	dbgen "github.com/danday-git/hris-platform/internal/db/gen"
	"github.com/danday-git/hris-platform/internal/infrastructure/database"
	"github.com/danday-git/hris-platform/internal/modules/iam/security"
	"github.com/danday-git/hris-platform/internal/modules/workflow"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
)

const (
	PermLeaveRead    = "leave:read"
	PermLeaveWrite   = "leave:write"
	PermLeaveApprove = "leave:approve"
	PermLeaveAdmin   = "leave:admin"
)

var (
	ErrNotFound            = errors.New("leave record not found")
	ErrConflict            = errors.New("overlapping or conflicting leave record")
	ErrInvalidInput        = errors.New("invalid leave input")
	ErrInsufficientBalance = errors.New("insufficient leave balance")
	ErrInvalidTransition   = errors.New("invalid leave application status transition")
)

type Service struct {
	Workflow *workflow.Service
	pg       *database.Postgres
	queries  *dbgen.Queries
	tx       *database.TxManager
	audit    *security.AuditLogger
}

func NewService(pg *database.Postgres, audit *security.AuditLogger) *Service {
	return &Service{
		pg:      pg,
		queries: dbgen.New(pg.Pool),
		tx:      database.NewTxManager(pg.Pool),
		audit:   audit,
	}
}

// --- Holiday Calendars & Leave Types ---

type CreateHolidayCalendarInput struct {
	Name        string     `json:"name" validate:"required,min=2,max=150"`
	Year        int16      `json:"year" validate:"required,gte=2000,lte=2100"`
	CountryCode string     `json:"country_code" validate:"omitempty,len=2"`
	BranchID    *uuid.UUID `json:"branch_id"`
	IsDefault   bool       `json:"is_default"`
}

func (s *Service) CreateHolidayCalendar(ctx context.Context, tenantID, companyID uuid.UUID, in CreateHolidayCalendarInput) (dbgen.HolidayCalendar, error) {
	cc := in.CountryCode
	if cc == "" {
		cc = "ID"
	}
	return s.queries.CreateHolidayCalendar(ctx, dbgen.CreateHolidayCalendarParams{
		TenantID: tenantID, CompanyID: companyID, BranchID: optUUID(in.BranchID),
		Name: in.Name, Year: in.Year, CountryCode: strings.ToUpper(cc), IsDefault: in.IsDefault,
	})
}

type CreateHolidayInput struct {
	HolidayCalendarID uuid.UUID `json:"holiday_calendar_id" validate:"required"`
	HolidayDate       string    `json:"holiday_date" validate:"required"`
	Name              string    `json:"name" validate:"required,min=2,max=150"`
	IsNational        bool      `json:"is_national"`
	IsOptional        bool      `json:"is_optional"`
}

func (s *Service) CreateHoliday(ctx context.Context, tenantID uuid.UUID, in CreateHolidayInput) (dbgen.Holiday, error) {
	hd, err := time.Parse("2006-01-02", in.HolidayDate)
	if err != nil {
		return dbgen.Holiday{}, ErrInvalidInput
	}
	row, err := s.queries.CreateHoliday(ctx, dbgen.CreateHolidayParams{
		TenantID: tenantID, HolidayCalendarID: in.HolidayCalendarID,
		HolidayDate: pgtype.Date{Time: hd, Valid: true}, Name: in.Name,
		IsNational: in.IsNational, IsOptional: in.IsOptional,
	})
	return row, mapPGErr(err)
}

type CreateLeaveTypeInput struct {
	Code                 string  `json:"code" validate:"required,min=2,max=32"`
	Name                 string  `json:"name" validate:"required,min=2,max=120"`
	IsPaid               bool    `json:"is_paid"`
	AllowNegativeBalance bool    `json:"allow_negative_balance"`
	AllowHalfDay         bool    `json:"allow_half_day"`
	AllowCarryForward    bool    `json:"allow_carry_forward"`
	MaxCarryForwardDays  float64 `json:"max_carry_forward_days" validate:"gte=0"`
	AllowEncashment      bool    `json:"allow_encashment"`
	RequiresAttachment   bool    `json:"requires_attachment"`
}

func (s *Service) ListLeaveTypes(ctx context.Context, tenantID, companyID uuid.UUID) ([]dbgen.LeaveType, error) {
	return s.queries.ListLeaveTypesByCompany(ctx, dbgen.ListLeaveTypesByCompanyParams{TenantID: tenantID, CompanyID: companyID})
}

func (s *Service) CreateLeaveType(ctx context.Context, tenantID, companyID, actorID uuid.UUID, in CreateLeaveTypeInput) (dbgen.LeaveType, error) {
	row, err := s.queries.CreateLeaveType(ctx, dbgen.CreateLeaveTypeParams{
		TenantID: tenantID, CompanyID: companyID, Upper: strings.TrimSpace(in.Code), Name: strings.TrimSpace(in.Name),
		IsPaid: in.IsPaid, AllowNegativeBalance: in.AllowNegativeBalance, AllowHalfDay: in.AllowHalfDay,
		AllowCarryForward: in.AllowCarryForward, MaxCarryForwardDays: toNum(in.MaxCarryForwardDays),
		AllowEncashment: in.AllowEncashment, RequiresAttachment: in.RequiresAttachment,
		CreatedBy: uuid.NullUUID{UUID: actorID, Valid: true},
	})
	return row, mapPGErr(err)
}

// --- Allocations, Accruals, Carry-Forward & Immutable Ledger ---

type CreateAllocationInput struct {
	AutoAccrueMonthly bool       `json:"auto_accrue_monthly"`
	EmployeeID        uuid.UUID  `json:"employee_id" validate:"required"`
	LeaveTypeID       uuid.UUID  `json:"leave_type_id" validate:"required"`
	LeavePolicyID     *uuid.UUID `json:"leave_policy_id"`
	PeriodStart       string     `json:"period_start" validate:"required"`
	PeriodEnd         string     `json:"period_end" validate:"required"`
	AllocatedDays     float64    `json:"allocated_days" validate:"gte=0"`
	CarryForwardDays  float64    `json:"carry_forward_days" validate:"gte=0"`
}

func (s *Service) AllocateLeave(ctx context.Context, tenantID, companyID, actorID uuid.UUID, in CreateAllocationInput, ip, ua string) (dbgen.LeaveAllocation, error) {
	ps, err := time.Parse("2006-01-02", in.PeriodStart)
	if err != nil {
		return dbgen.LeaveAllocation{}, ErrInvalidInput
	}
	pe, err := time.Parse("2006-01-02", in.PeriodEnd)
	if err != nil || pe.Before(ps) {
		return dbgen.LeaveAllocation{}, ErrInvalidInput
	}
	var alloc dbgen.LeaveAllocation
	err = s.tx.WithinTransaction(ctx, func(txCtx context.Context, q *dbgen.Queries) error {
		if _, err := q.GetEmployeeByID(txCtx, dbgen.GetEmployeeByIDParams{TenantID: tenantID, CompanyID: companyID, ID: in.EmployeeID}); err != nil {
			return ErrInvalidInput
		}
		if _, err := q.GetLeaveTypeByID(txCtx, dbgen.GetLeaveTypeByIDParams{TenantID: tenantID, CompanyID: companyID, ID: in.LeaveTypeID}); err != nil {
			return ErrInvalidInput
		}
		if in.AutoAccrueMonthly && (in.LeavePolicyID == nil || in.AllocatedDays != 0) {
			return ErrInvalidInput
		}
		if in.LeavePolicyID != nil {
			tx, _ := database.TxFromContext(txCtx)
			var valid bool
			if err := tx.QueryRow(txCtx, `SELECT EXISTS (SELECT 1 FROM leave_policies p JOIN leave_policy_rules r ON r.leave_policy_id=p.id AND r.tenant_id=p.tenant_id
			WHERE p.id=$1 AND p.tenant_id=$2 AND p.company_id=$3 AND p.is_active AND p.deleted_at IS NULL AND r.leave_type_id=$4 AND (NOT $5::bool OR (r.accrual_frequency='monthly' AND r.annual_allocation>0)))`, *in.LeavePolicyID, tenantID, companyID, in.LeaveTypeID, in.AutoAccrueMonthly).Scan(&valid); err != nil {
				return err
			}
			if !valid {
				return ErrInvalidInput
			}
		}
		var err error
		alloc, err = q.CreateLeaveAllocation(txCtx, dbgen.CreateLeaveAllocationParams{
			AutoAccrueMonthly: in.AutoAccrueMonthly,
			TenantID:          tenantID, CompanyID: companyID, EmployeeID: in.EmployeeID, LeaveTypeID: in.LeaveTypeID,
			LeavePolicyID: optUUID(in.LeavePolicyID), PeriodStart: pgtype.Date{Time: ps, Valid: true},
			PeriodEnd: pgtype.Date{Time: pe, Valid: true}, AllocatedDays: toNum(in.AllocatedDays),
			CarryForwardDays: toNum(in.CarryForwardDays), CreatedBy: uuid.NullUUID{UUID: actorID, Valid: true},
		})
		if err != nil {
			return mapPGErr(err)
		}
		var lastEntryID uuid.NullUUID
		if in.CarryForwardDays > 0 {
			entry, err := q.InsertLeaveLedgerEntry(txCtx, dbgen.InsertLeaveLedgerEntryParams{
				TenantID: tenantID, CompanyID: companyID, EmployeeID: in.EmployeeID, LeaveTypeID: in.LeaveTypeID,
				EntryType: "carry_forward", DaysDelta: toNum(in.CarryForwardDays),
				EffectiveDate: pgtype.Date{Time: ps, Valid: true}, ReferenceType: pgtype.Text{String: "leave_allocation", Valid: true},
				ReferenceID: uuid.NullUUID{UUID: alloc.ID, Valid: true}, Notes: pgtype.Text{String: "Carry forward allocation", Valid: true},
				CreatedBy: uuid.NullUUID{UUID: actorID, Valid: true},
			})
			if err != nil {
				return err
			}
			lastEntryID = uuid.NullUUID{UUID: entry.ID, Valid: true}
		}
		if in.AllocatedDays > 0 {
			entry, err := q.InsertLeaveLedgerEntry(txCtx, dbgen.InsertLeaveLedgerEntryParams{
				TenantID: tenantID, CompanyID: companyID, EmployeeID: in.EmployeeID, LeaveTypeID: in.LeaveTypeID,
				EntryType: "allocation", DaysDelta: toNum(in.AllocatedDays),
				EffectiveDate: pgtype.Date{Time: ps, Valid: true}, ReferenceType: pgtype.Text{String: "leave_allocation", Valid: true},
				ReferenceID: uuid.NullUUID{UUID: alloc.ID, Valid: true}, Notes: pgtype.Text{String: "Leave allocation", Valid: true},
				CreatedBy: uuid.NullUUID{UUID: actorID, Valid: true},
			})
			if err != nil {
				return err
			}
			lastEntryID = uuid.NullUUID{UUID: entry.ID, Valid: true}
		}
		_, err = reconcileTx(txCtx, q, tenantID, companyID, in.EmployeeID, in.LeaveTypeID, int16(ps.Year()), lastEntryID)
		return err
	})
	if err != nil {
		return dbgen.LeaveAllocation{}, err
	}
	s.audit.Record(ctx, nil, security.AuditEvent{
		TenantID: tenantID, CompanyID: &companyID, ActorUserID: &actorID,
		Action: "leave.allocate", EntityType: "leave_allocation", EntityID: &alloc.ID,
		ChangedFields: map[string]any{"employee_id": in.EmployeeID, "allocated_days": in.AllocatedDays, "carry_forward_days": in.CarryForwardDays},
		IPAddress:     ip, UserAgent: ua,
	})
	return alloc, nil
}

type AccrualInput struct {
	EmployeeID       uuid.UUID `json:"employee_id" validate:"required"`
	LeaveTypeID      uuid.UUID `json:"leave_type_id" validate:"required"`
	AnnualAllocation float64   `json:"annual_allocation" validate:"gt=0"`
	Frequency        string    `json:"frequency" validate:"required,oneof=monthly biweekly annual"`
	EffectiveDate    string    `json:"effective_date" validate:"required"`
}

// AccrueMonthly runs under the company's maintenance lock. Only explicitly
// enabled, zero-upfront allocations can earn a monthly credit.
func (s *Service) AccrueMonthly(ctx context.Context, tid, cid uuid.UUID, today time.Time) error {
	tx, ok := database.TxFromContext(ctx)
	if !ok {
		return ErrInvalidInput
	}
	rows, err := tx.Query(ctx, `SELECT a.employee_id,a.leave_type_id,a.created_by,r.annual_allocation::float8
 FROM leave_allocations a
 JOIN leave_policies p ON p.id=a.leave_policy_id AND p.tenant_id=$1 AND p.company_id=$2 AND p.is_active AND p.deleted_at IS NULL
 JOIN leave_policy_rules r ON r.leave_policy_id=p.id AND r.tenant_id=$1 AND r.leave_type_id=a.leave_type_id
 JOIN employees e ON e.id=a.employee_id AND e.company_id=$2 AND e.tenant_id=$1 AND e.deleted_at IS NULL AND e.status='active'
 WHERE a.tenant_id=$1 AND a.company_id=$2 AND a.auto_accrue_monthly AND a.status='active'
 AND r.accrual_frequency='monthly' AND r.annual_allocation>0
 AND $3::date BETWEEN a.period_start AND a.period_end AND e.hire_date+r.min_tenure_months*interval '1 month'<=$3::date
 AND NOT EXISTS(SELECT 1 FROM leave_ledger_entries l WHERE l.employee_id=a.employee_id AND l.leave_type_id=a.leave_type_id
 AND l.company_id=$2 AND l.tenant_id=$1 AND l.entry_type='accrual' AND date_trunc('month',l.effective_date::timestamp)=date_trunc('month',$3::date::timestamp))`, tid, cid, today)
	if err != nil {
		return err
	}
	type grant struct {
		Emp, Type, Actor uuid.UUID
		Days             float64
	}
	grants, err := pgx.CollectRows(rows, pgx.RowToStructByPos[grant])
	if err != nil {
		return err
	}
	seen := map[[2]uuid.UUID]bool{}
	for _, g := range grants {
		key := [2]uuid.UUID{g.Emp, g.Type}
		if seen[key] {
			return ErrConflict
		}
		seen[key] = true
		_, err = s.PostAccrual(ctx, tid, cid, g.Actor, AccrualInput{EmployeeID: g.Emp, LeaveTypeID: g.Type, AnnualAllocation: g.Days, Frequency: "monthly", EffectiveDate: today.Format(time.DateOnly)})
		if err != nil {
			return err
		}
	}
	return nil
}

func (s *Service) PostAccrual(ctx context.Context, tenantID, companyID, actorID uuid.UUID, in AccrualInput) (dbgen.LeaveBalance, error) {
	eff, err := time.Parse("2006-01-02", in.EffectiveDate)
	if err != nil {
		return dbgen.LeaveBalance{}, ErrInvalidInput
	}
	days := ComputeAccrual(in.AnnualAllocation, in.Frequency)
	if days <= 0 {
		return dbgen.LeaveBalance{}, ErrInvalidInput
	}
	var bal dbgen.LeaveBalance
	err = s.tx.WithinTransaction(ctx, func(txCtx context.Context, q *dbgen.Queries) error {
		entry, err := q.InsertLeaveLedgerEntry(txCtx, dbgen.InsertLeaveLedgerEntryParams{
			TenantID: tenantID, CompanyID: companyID, EmployeeID: in.EmployeeID, LeaveTypeID: in.LeaveTypeID,
			EntryType: "accrual", DaysDelta: toNum(days), EffectiveDate: pgtype.Date{Time: eff, Valid: true},
			Notes:     pgtype.Text{String: fmt.Sprintf("Scheduled %s accrual", in.Frequency), Valid: true},
			CreatedBy: uuid.NullUUID{UUID: actorID, Valid: true},
		})
		if err != nil {
			return err
		}
		bal, err = reconcileTx(txCtx, q, tenantID, companyID, in.EmployeeID, in.LeaveTypeID, int16(eff.Year()), uuid.NullUUID{UUID: entry.ID, Valid: true})
		return err
	})
	return bal, err
}

type CarryForwardInput struct {
	EmployeeID  uuid.UUID `json:"employee_id" validate:"required"`
	LeaveTypeID uuid.UUID `json:"leave_type_id" validate:"required"`
	FromYear    int16     `json:"from_year" validate:"required,gte=2000"`
	ToYear      int16     `json:"to_year" validate:"required,gte=2000"`
}

func (s *Service) RunCarryForward(ctx context.Context, tenantID, companyID, actorID uuid.UUID, in CarryForwardInput) (dbgen.LeaveBalance, error) {
	lt, err := s.queries.GetLeaveTypeByID(ctx, dbgen.GetLeaveTypeByIDParams{ID: in.LeaveTypeID, TenantID: tenantID, CompanyID: companyID})
	if err != nil {
		return dbgen.LeaveBalance{}, ErrNotFound
	}
	sum, err := s.queries.SumLeaveLedgerByEmployeeTypeYear(ctx, dbgen.SumLeaveLedgerByEmployeeTypeYearParams{
		TenantID: tenantID, CompanyID: companyID, EmployeeID: in.EmployeeID, LeaveTypeID: in.LeaveTypeID, Column5: int32(in.FromYear),
	})
	if err != nil {
		return dbgen.LeaveBalance{}, err
	}
	cf := ComputeCarryForward(numFloat(sum.LedgerNetDays), numFloat(lt.MaxCarryForwardDays), lt.AllowCarryForward)
	if cf <= 0 {
		return dbgen.LeaveBalance{}, fmt.Errorf("%w: no carry-forward eligible balance", ErrInvalidInput)
	}
	eff := time.Date(int(in.ToYear), 1, 1, 0, 0, 0, 0, time.UTC)
	var bal dbgen.LeaveBalance
	err = s.tx.WithinTransaction(ctx, func(txCtx context.Context, q *dbgen.Queries) error {
		entry, err := q.InsertLeaveLedgerEntry(txCtx, dbgen.InsertLeaveLedgerEntryParams{
			TenantID: tenantID, CompanyID: companyID, EmployeeID: in.EmployeeID, LeaveTypeID: in.LeaveTypeID,
			EntryType: "carry_forward", DaysDelta: toNum(cf), EffectiveDate: pgtype.Date{Time: eff, Valid: true},
			Notes:     pgtype.Text{String: fmt.Sprintf("Carry forward from %d", in.FromYear), Valid: true},
			CreatedBy: uuid.NullUUID{UUID: actorID, Valid: true},
		})
		if err != nil {
			return err
		}
		bal, err = reconcileTx(txCtx, q, tenantID, companyID, in.EmployeeID, in.LeaveTypeID, in.ToYear, uuid.NullUUID{UUID: entry.ID, Valid: true})
		return err
	})
	return bal, err
}

// --- Leave Applications: Create, Submit, Approve, Reject, Cancel ---

type CreateApplicationInput struct {
	EmployeeID    uuid.UUID `json:"employee_id" validate:"required"`
	LeaveTypeID   uuid.UUID `json:"leave_type_id" validate:"required"`
	StartDate     string    `json:"start_date" validate:"required"`
	EndDate       string    `json:"end_date" validate:"required"`
	IsHalfDay     bool      `json:"is_half_day"`
	HalfDayPeriod string    `json:"half_day_period" validate:"omitempty,oneof=morning afternoon"`
	Reason        string    `json:"reason" validate:"required,min=3,max=500"`
	AttachmentKey *string   `json:"attachment_key"`
	SaveAsDraft   bool      `json:"save_as_draft"`
}

var errSplitYears = fmt.Errorf("%w: submit separate leave requests for each calendar year", ErrInvalidInput)

func (s *Service) CreateApplication(ctx context.Context, tenantID, companyID, actorID uuid.UUID, in CreateApplicationInput, ip, ua string) (dbgen.LeaveApplication, error) {
	sd, err := time.Parse("2006-01-02", in.StartDate)
	if err != nil {
		return dbgen.LeaveApplication{}, ErrInvalidInput
	}
	ed, err := time.Parse("2006-01-02", in.EndDate)
	if err != nil || ed.Before(sd) {
		return dbgen.LeaveApplication{}, ErrInvalidInput
	}
	if sd.Year() != ed.Year() {
		return dbgen.LeaveApplication{}, errSplitYears
	}
	lt, err := s.queries.GetLeaveTypeByID(ctx, dbgen.GetLeaveTypeByIDParams{ID: in.LeaveTypeID, TenantID: tenantID, CompanyID: companyID})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return dbgen.LeaveApplication{}, ErrNotFound
		}
		return dbgen.LeaveApplication{}, err
	}
	if in.IsHalfDay && !lt.AllowHalfDay {
		return dbgen.LeaveApplication{}, fmt.Errorf("%w: half-day not allowed for %s", ErrInvalidInput, lt.Code)
	}
	if lt.RequiresAttachment && (in.AttachmentKey == nil || strings.TrimSpace(*in.AttachmentKey) == "") {
		return dbgen.LeaveApplication{}, fmt.Errorf("%w: supporting document attachment required for %s", ErrInvalidInput, lt.Code)
	}

	holDates, err := s.queries.ListCompanyHolidayDates(ctx, dbgen.ListCompanyHolidayDatesParams{
		TenantID: tenantID, CompanyID: companyID,
		HolidayDate: pgtype.Date{Time: sd, Valid: true}, HolidayDate_2: pgtype.Date{Time: ed, Valid: true},
	})
	if err != nil {
		return dbgen.LeaveApplication{}, err
	}
	holMap := make(map[string]bool, len(holDates))
	for _, h := range holDates {
		if h.Valid {
			holMap[h.Time.Format("2006-01-02")] = true
		}
	}
	days, totalDays, err := CalculateDays(sd, ed, holMap, in.IsHalfDay, in.HalfDayPeriod, false, false)
	if err != nil {
		return dbgen.LeaveApplication{}, fmt.Errorf("%w: %v", ErrInvalidInput, err)
	}
	pgDates := make([]pgtype.Date, 0, len(days))
	for _, d := range days {
		pgDates = append(pgDates, pgtype.Date{Time: d.Date, Valid: true})
	}

	status := "submitted"
	if in.SaveAsDraft {
		status = "draft"
	}

	var app dbgen.LeaveApplication
	err = s.tx.WithinTransaction(ctx, func(txCtx context.Context, q *dbgen.Queries) error {
		if !in.SaveAsDraft {
			overlap, err := q.HasOverlappingLeave(txCtx, dbgen.HasOverlappingLeaveParams{
				TenantID: tenantID, CompanyID: companyID, EmployeeID: in.EmployeeID, Column4: pgDates, ExcludeID: uuid.NullUUID{},
			})
			if err != nil {
				return err
			}
			if overlap {
				return ErrConflict
			}
			if !lt.AllowNegativeBalance {
				bal, err := reconcileTx(txCtx, q, tenantID, companyID, in.EmployeeID, in.LeaveTypeID, int16(sd.Year()), uuid.NullUUID{})
				if err != nil {
					return err
				}
				if numFloat(bal.AvailableDays) < totalDays {
					return ErrInsufficientBalance
				}
			}
		}

		var err error
		app, err = q.CreateLeaveApplication(txCtx, dbgen.CreateLeaveApplicationParams{
			TenantID: tenantID, CompanyID: companyID, EmployeeID: in.EmployeeID, LeaveTypeID: in.LeaveTypeID,
			StartDate: pgtype.Date{Time: sd, Valid: true}, EndDate: pgtype.Date{Time: ed, Valid: true},
			TotalDays: toNum(totalDays), Reason: in.Reason, AttachmentKey: optText(in.AttachmentKey),
			Status: status, CreatedBy: uuid.NullUUID{UUID: actorID, Valid: true},
		})
		if err != nil {
			return mapPGErr(err)
		}
		for _, d := range days {
			var hdp pgtype.Text
			if d.HalfDayPeriod != "" {
				hdp = pgtype.Text{String: d.HalfDayPeriod, Valid: true}
			}
			if _, err := q.InsertLeaveApplicationDay(txCtx, dbgen.InsertLeaveApplicationDayParams{
				TenantID: tenantID, LeaveApplicationID: app.ID, EmployeeID: in.EmployeeID,
				LeaveDate: pgtype.Date{Time: d.Date, Valid: true}, DayPortion: toNum(d.Portion), HalfDayPeriod: hdp,
			}); err != nil {
				return err
			}
		}
		if app.Status == "submitted" {
			app.WorkflowInstanceID, err = s.Workflow.Link(txCtx, tenantID, companyID, workflow.StartInstanceInput{EntityType: "leave_application", EntityID: app.ID, RequesterUserID: actorID, Payload: map[string]any{"days": totalDays}})
			if err != nil {
				return err
			}
		}
		_, err = reconcileTx(txCtx, q, tenantID, companyID, in.EmployeeID, in.LeaveTypeID, int16(sd.Year()), uuid.NullUUID{})
		return err
	})
	if err != nil {
		return dbgen.LeaveApplication{}, err
	}
	s.audit.Record(ctx, nil, security.AuditEvent{
		TenantID: tenantID, CompanyID: &companyID, ActorUserID: &actorID,
		Action: "leave.application.create", EntityType: "leave_application", EntityID: &app.ID,
		ChangedFields: map[string]any{"employee_id": in.EmployeeID, "total_days": totalDays, "status": status},
		IPAddress:     ip, UserAgent: ua,
	})
	return app, nil
}

func (s *Service) SubmitApplication(ctx context.Context, tenantID, companyID, appID, actorID uuid.UUID) (dbgen.LeaveApplication, error) {
	var updated dbgen.LeaveApplication
	err := s.tx.WithinTransaction(ctx, func(txCtx context.Context, q *dbgen.Queries) error {
		app, err := q.GetLeaveApplicationByID(txCtx, dbgen.GetLeaveApplicationByIDParams{ID: appID, TenantID: tenantID, CompanyID: companyID})
		if err != nil {
			return ErrNotFound
		}
		if app.Status != "draft" {
			return ErrInvalidTransition
		}
		if app.StartDate.Time.Year() != app.EndDate.Time.Year() {
			return errSplitYears
		}
		lt, err := q.GetLeaveTypeByID(txCtx, dbgen.GetLeaveTypeByIDParams{ID: app.LeaveTypeID, TenantID: tenantID, CompanyID: companyID})
		if err != nil {
			return err
		}
		days, err := q.ListLeaveApplicationDays(txCtx, dbgen.ListLeaveApplicationDaysParams{LeaveApplicationID: appID, TenantID: tenantID})
		if err != nil {
			return err
		}
		pgDates := make([]pgtype.Date, 0, len(days))
		for _, d := range days {
			pgDates = append(pgDates, d.LeaveDate)
		}
		overlap, err := q.HasOverlappingLeave(txCtx, dbgen.HasOverlappingLeaveParams{
			TenantID: tenantID, CompanyID: companyID, EmployeeID: app.EmployeeID, Column4: pgDates, ExcludeID: uuid.NullUUID{UUID: appID, Valid: true},
		})
		if err != nil {
			return err
		}
		if overlap {
			return ErrConflict
		}
		if !lt.AllowNegativeBalance {
			bal, err := reconcileTx(txCtx, q, tenantID, companyID, app.EmployeeID, app.LeaveTypeID, int16(app.StartDate.Time.Year()), uuid.NullUUID{})
			if err != nil {
				return err
			}
			if numFloat(bal.AvailableDays) < numFloat(app.TotalDays) {
				return ErrInsufficientBalance
			}
		}
		updated, err = q.UpdateLeaveApplicationStatus(txCtx, dbgen.UpdateLeaveApplicationStatusParams{
			ID: appID, TenantID: tenantID, CompanyID: companyID, Status: "submitted",
		})
		if err != nil {
			return err
		}
		updated.WorkflowInstanceID, err = s.Workflow.Link(txCtx, tenantID, companyID, workflow.StartInstanceInput{EntityType: "leave_application", EntityID: app.ID, RequesterUserID: actorID, Payload: map[string]any{"days": numFloat(app.TotalDays)}})
		if err != nil {
			return err
		}
		_, err = reconcileTx(txCtx, q, tenantID, companyID, app.EmployeeID, app.LeaveTypeID, int16(app.StartDate.Time.Year()), uuid.NullUUID{})
		return err
	})
	return updated, err
}

func (s *Service) ApproveApplication(ctx context.Context, tenantID, companyID, appID, approverID uuid.UUID, ip, ua string) (dbgen.LeaveApplication, error) {
	return s.decide(ctx, tenantID, companyID, appID, approverID, ip, ua, uuid.NullUUID{}, "approved")
}

func (s *Service) WorkflowDecision(ctx context.Context, inst dbgen.WorkflowInstance, actor uuid.UUID) error {
	_, err := s.decide(ctx, inst.TenantID, inst.CompanyID, inst.EntityID, actor, "", "workflow", optUUID(&inst.ID), inst.Status)
	return err
}

func (s *Service) decide(ctx context.Context, tenantID, companyID, appID, approverID uuid.UUID, ip, ua string, link uuid.NullUUID, status string) (dbgen.LeaveApplication, error) {
	var updated dbgen.LeaveApplication
	err := s.tx.WithinTransaction(ctx, func(txCtx context.Context, q *dbgen.Queries) error {
		app, err := q.GetLeaveApplicationByID(txCtx, dbgen.GetLeaveApplicationByIDParams{ID: appID, TenantID: tenantID, CompanyID: companyID})
		if err != nil {
			return ErrNotFound
		}
		if app.Status != "submitted" || app.WorkflowInstanceID != link {
			return ErrInvalidTransition
		}
		if status == "approved" && app.StartDate.Time.Year() != app.EndDate.Time.Year() {
			return errSplitYears
		}
		if link.Valid {
			emp, err := q.GetEmployeeByID(txCtx, dbgen.GetEmployeeByIDParams{ID: app.EmployeeID, TenantID: tenantID, CompanyID: companyID})
			if err != nil || emp.UserID.UUID == approverID {
				return workflow.ErrUnauthorized
			}
		}
		updated, err = q.UpdateLeaveApplicationStatus(txCtx, dbgen.UpdateLeaveApplicationStatusParams{
			ID: appID, TenantID: tenantID, CompanyID: companyID, Status: status,
			ApprovedBy: uuid.NullUUID{UUID: approverID, Valid: true},
		})
		if err != nil {
			return err
		}
		if status == "rejected" {
			_, err = reconcileTx(txCtx, q, tenantID, companyID, app.EmployeeID, app.LeaveTypeID, int16(app.StartDate.Time.Year()), uuid.NullUUID{})
			return err
		}
		// Append immutable negative usage ledger entry.
		usageDays := -numFloat(app.TotalDays)
		entry, err := q.InsertLeaveLedgerEntry(txCtx, dbgen.InsertLeaveLedgerEntryParams{
			TenantID: tenantID, CompanyID: companyID, EmployeeID: app.EmployeeID, LeaveTypeID: app.LeaveTypeID,
			EntryType: "usage", DaysDelta: toNum(usageDays), EffectiveDate: app.StartDate,
			ReferenceType: pgtype.Text{String: "leave_application", Valid: true},
			ReferenceID:   uuid.NullUUID{UUID: app.ID, Valid: true},
			Notes:         pgtype.Text{String: "Approved leave usage", Valid: true},
			CreatedBy:     uuid.NullUUID{UUID: approverID, Valid: true},
		})
		if err != nil {
			return err
		}
		if _, err := reconcileTx(txCtx, q, tenantID, companyID, app.EmployeeID, app.LeaveTypeID, int16(app.StartDate.Time.Year()), uuid.NullUUID{UUID: entry.ID, Valid: true}); err != nil {
			return err
		}
		// Attendance integration: reflect approved leave days into attendance_records as on_leave.
		days, err := q.ListLeaveApplicationDays(txCtx, dbgen.ListLeaveApplicationDaysParams{LeaveApplicationID: app.ID, TenantID: tenantID})
		if err != nil {
			return err
		}
		for _, d := range days {
			if err := q.UpsertAttendanceOnLeave(txCtx, dbgen.UpsertAttendanceOnLeaveParams{
				TenantID: tenantID, CompanyID: companyID, EmployeeID: app.EmployeeID, WorkDate: d.LeaveDate,
				Remarks:   pgtype.Text{String: "Approved leave: " + app.Reason, Valid: true},
				CreatedBy: uuid.NullUUID{UUID: approverID, Valid: true},
			}); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		return dbgen.LeaveApplication{}, err
	}
	s.audit.Record(ctx, nil, security.AuditEvent{
		TenantID: tenantID, CompanyID: &companyID, ActorUserID: &approverID,
		Action: "leave.application." + map[string]string{"approved": "approve", "rejected": "reject"}[status], EntityType: "leave_application", EntityID: &appID,
		ChangedFields: map[string]any{"status": status}, IPAddress: ip, UserAgent: ua,
	})
	return updated, nil
}

func (s *Service) CancelApplication(ctx context.Context, tenantID, companyID, appID, actorID uuid.UUID, ip, ua string) (dbgen.LeaveApplication, error) {
	var updated dbgen.LeaveApplication
	err := s.tx.WithinTransaction(ctx, func(txCtx context.Context, q *dbgen.Queries) error {
		app, err := q.GetLeaveApplicationByID(txCtx, dbgen.GetLeaveApplicationByIDParams{ID: appID, TenantID: tenantID, CompanyID: companyID})
		if err != nil {
			return ErrNotFound
		}
		if (app.WorkflowInstanceID.Valid && app.Status == "submitted") || (app.Status != "draft" && app.Status != "submitted" && app.Status != "approved") {
			return ErrInvalidTransition
		}
		wasApproved := app.Status == "approved"
		updated, err = q.UpdateLeaveApplicationStatus(txCtx, dbgen.UpdateLeaveApplicationStatusParams{
			ID: appID, TenantID: tenantID, CompanyID: companyID, Status: "cancelled",
		})
		if err != nil {
			return err
		}
		var lastEntry uuid.NullUUID
		if wasApproved {
			// Immutable reversal ledger entry restores balance without mutating historical ledger rows!
			entry, err := q.InsertLeaveLedgerEntry(txCtx, dbgen.InsertLeaveLedgerEntryParams{
				TenantID: tenantID, CompanyID: companyID, EmployeeID: app.EmployeeID, LeaveTypeID: app.LeaveTypeID,
				EntryType: "reversal", DaysDelta: app.TotalDays, EffectiveDate: app.StartDate,
				ReferenceType: pgtype.Text{String: "leave_application_cancel", Valid: true},
				ReferenceID:   uuid.NullUUID{UUID: app.ID, Valid: true},
				Notes:         pgtype.Text{String: "Leave cancellation reversal", Valid: true},
				CreatedBy:     uuid.NullUUID{UUID: actorID, Valid: true},
			})
			if err != nil {
				return err
			}
			lastEntry = uuid.NullUUID{UUID: entry.ID, Valid: true}
		}
		_, err = reconcileTx(txCtx, q, tenantID, companyID, app.EmployeeID, app.LeaveTypeID, int16(app.StartDate.Time.Year()), lastEntry)
		return err
	})
	if err != nil {
		return dbgen.LeaveApplication{}, err
	}
	s.audit.Record(ctx, nil, security.AuditEvent{
		TenantID: tenantID, CompanyID: &companyID, ActorUserID: &actorID,
		Action: "leave.application.cancel", EntityType: "leave_application", EntityID: &appID,
		ChangedFields: map[string]any{"status": "cancelled"}, IPAddress: ip, UserAgent: ua,
	})
	return updated, nil
}

// --- Queries & Reconciliation ---

func (s *Service) ListApplications(ctx context.Context, tenantID, companyID uuid.UUID, empID *uuid.UUID, status *string, limit, offset int32) ([]dbgen.LeaveApplication, error) {
	if limit <= 0 || limit > 200 {
		limit = 25
	}
	return s.queries.ListLeaveApplications(ctx, dbgen.ListLeaveApplicationsParams{
		VisibleIds: iam.VisibleIDs(ctx),
		TenantID:   tenantID, CompanyID: companyID, Limit: limit, Offset: offset,
		EmployeeID: optUUID(empID), Status: optText(status),
	})
}

func (s *Service) ListBalances(ctx context.Context, tenantID, companyID uuid.UUID, empID *uuid.UUID, year *int16) ([]dbgen.LeaveBalance, error) {
	var py pgtype.Int2
	if year != nil {
		py = pgtype.Int2{Int16: *year, Valid: true}
	}
	return s.queries.ListLeaveBalances(ctx, dbgen.ListLeaveBalancesParams{
		VisibleIds: iam.VisibleIDs(ctx),
		TenantID:   tenantID, CompanyID: companyID, EmployeeID: optUUID(empID), PeriodYear: py,
	})
}

func (s *Service) ListLedger(ctx context.Context, tenantID, companyID uuid.UUID, empID, leaveTypeID *uuid.UUID, limit, offset int32) ([]dbgen.LeaveLedgerEntry, error) {
	if limit <= 0 || limit > 200 {
		limit = 50
	}
	return s.queries.ListLeaveLedgerEntries(ctx, dbgen.ListLeaveLedgerEntriesParams{
		VisibleIds: iam.VisibleIDs(ctx),
		TenantID:   tenantID, CompanyID: companyID, Limit: limit, Offset: offset,
		EmployeeID: optUUID(empID), LeaveTypeID: optUUID(leaveTypeID),
	})
}

func (s *Service) ReconcileBalance(ctx context.Context, tenantID, companyID, empID, leaveTypeID uuid.UUID, year int16) (dbgen.LeaveBalance, error) {
	var bal dbgen.LeaveBalance
	err := s.tx.WithinTransaction(ctx, func(txCtx context.Context, q *dbgen.Queries) error {
		var err error
		bal, err = reconcileTx(txCtx, q, tenantID, companyID, empID, leaveTypeID, year, uuid.NullUUID{})
		return err
	})
	return bal, err
}

func reconcileTx(ctx context.Context, q *dbgen.Queries, tenantID, companyID, empID, leaveTypeID uuid.UUID, year int16, lastLedgerID uuid.NullUUID) (dbgen.LeaveBalance, error) {
	sum, err := q.SumLeaveLedgerByEmployeeTypeYear(ctx, dbgen.SumLeaveLedgerByEmployeeTypeYearParams{
		TenantID: tenantID, CompanyID: companyID, EmployeeID: empID, LeaveTypeID: leaveTypeID, Column5: int32(year),
	})
	if err != nil {
		return dbgen.LeaveBalance{}, err
	}
	pending, err := q.SumPendingLeaveDays(ctx, dbgen.SumPendingLeaveDaysParams{
		TenantID: tenantID, CompanyID: companyID, EmployeeID: empID, LeaveTypeID: leaveTypeID, Column5: int32(year),
	})
	if err != nil {
		return dbgen.LeaveBalance{}, err
	}
	avail := round2(numFloat(sum.LedgerNetDays) - numFloat(pending))
	return q.UpsertLeaveBalance(ctx, dbgen.UpsertLeaveBalanceParams{
		TenantID: tenantID, CompanyID: companyID, EmployeeID: empID, LeaveTypeID: leaveTypeID, PeriodYear: year,
		OpeningDays: sum.OpeningDays, AllocatedDays: sum.AllocatedDays, UsedDays: sum.UsedDays,
		PendingDays: pending, EncashedDays: sum.EncashedDays, AvailableDays: toNum(avail),
		LastLedgerEntryID: lastLedgerID,
	})
}

// --- Helpers ---

func optUUID(v *uuid.UUID) uuid.NullUUID {
	if v == nil {
		return uuid.NullUUID{}
	}
	return uuid.NullUUID{UUID: *v, Valid: true}
}

func optText(v *string) pgtype.Text {
	if v == nil || strings.TrimSpace(*v) == "" {
		return pgtype.Text{}
	}
	return pgtype.Text{String: strings.TrimSpace(*v), Valid: true}
}

func toNum(f float64) pgtype.Numeric {
	var n pgtype.Numeric
	_ = n.Scan(fmt.Sprintf("%.2f", f))
	return n
}

func numFloat(n pgtype.Numeric) float64 {
	if !n.Valid {
		return 0
	}
	v, _ := n.Float64Value()
	return v.Float64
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
