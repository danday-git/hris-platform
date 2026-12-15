package employee

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	dbgen "github.com/danday-git/hris-platform/internal/db/gen"
	"github.com/danday-git/hris-platform/internal/infrastructure/database"
	"github.com/danday-git/hris-platform/internal/infrastructure/storage"
	"github.com/danday-git/hris-platform/internal/modules/iam"
	"github.com/danday-git/hris-platform/internal/modules/iam/security"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
)

const (
	PermEmpRead    = "employees:read"
	PermEmpWrite   = "employees:write"
	PermEmpPIIRead = "employees:pii:read"
)

var (
	ErrNotFound          = errors.New("employee not found")
	ErrConflict          = errors.New("duplicate employee number, work email, or overlapping effective date")
	ErrInvalidInput      = errors.New("invalid employee input")
	ErrInvalidTransition = errors.New("invalid employee lifecycle status transition")
)

type Service struct {
	pg      *database.Postgres
	queries *dbgen.Queries
	tx      *database.TxManager
	authz   *iam.AuthzService
	audit   *security.AuditLogger
	storage storage.ObjectStorage
}

func NewService(pg *database.Postgres, authz *iam.AuthzService, audit *security.AuditLogger, objStorage storage.ObjectStorage) *Service {
	return &Service{
		pg:      pg,
		queries: dbgen.New(pg.Pool),
		tx:      database.NewTxManager(pg.Pool),
		authz:   authz,
		audit:   audit,
		storage: objStorage,
	}
}

// EmployeeView is the API representation of an employee with optional PII masking.
type EmployeeView struct {
	ID               uuid.UUID  `json:"id"`
	TenantID         uuid.UUID  `json:"tenant_id"`
	CompanyID        uuid.UUID  `json:"company_id"`
	UserID           *uuid.UUID `json:"user_id,omitempty"`
	EmployeeNumber   string     `json:"employee_number"`
	FirstName        string     `json:"first_name"`
	LastName         string     `json:"last_name"`
	PreferredName    *string    `json:"preferred_name,omitempty"`
	DateOfBirth      *string    `json:"date_of_birth,omitempty"`
	Gender           *string    `json:"gender,omitempty"`
	MaritalStatus    *string    `json:"marital_status,omitempty"`
	Nationality      *string    `json:"nationality,omitempty"`
	NationalIDNIK    *string    `json:"national_id_nik,omitempty"`
	TaxIDNPWP        *string    `json:"tax_id_npwp,omitempty"`
	PTKPStatus       string     `json:"ptkp_status"`
	WorkEmail        string     `json:"work_email"`
	PersonalEmail    *string    `json:"personal_email,omitempty"`
	BranchID         *uuid.UUID `json:"branch_id,omitempty"`
	WorkLocationID   *uuid.UUID `json:"work_location_id,omitempty"`
	DepartmentID     *uuid.UUID `json:"department_id,omitempty"`
	DesignationID    *uuid.UUID `json:"designation_id,omitempty"`
	JobPositionID    *uuid.UUID `json:"job_position_id,omitempty"`
	GradeID          *uuid.UUID `json:"grade_id,omitempty"`
	EmploymentTypeID *uuid.UUID `json:"employment_type_id,omitempty"`
	HireDate         string     `json:"hire_date"`
	ProbationEndDate *string    `json:"probation_end_date,omitempty"`
	TerminationDate  *string    `json:"termination_date,omitempty"`
	Status           string     `json:"status"`
	CreatedAt        time.Time  `json:"created_at"`
	UpdatedAt        time.Time  `json:"updated_at"`
}

func (s *Service) canReadPII(ctx context.Context, p *iam.Principal, companyID uuid.UUID, targetEmpID uuid.UUID) bool {
	if p == nil {
		return false
	}
	if p.EmployeeID != nil && *p.EmployeeID == targetEmpID {
		return true
	}
	return s.authz.HasCompanyPermission(ctx, p.TenantID, p.UserID, companyID, PermEmpPIIRead)
}

// MaskSensitive masks NIK, NPWP, DOB, and personal email when includePII is false.
func MaskSensitive(v EmployeeView, includePII bool) EmployeeView {
	if includePII {
		return v
	}
	v.NationalIDNIK = maskStr(v.NationalIDNIK)
	v.TaxIDNPWP = maskStr(v.TaxIDNPWP)
	v.PersonalEmail = nil
	v.DateOfBirth = nil
	return v
}

func maskStr(p *string) *string {
	if p == nil || *p == "" {
		return nil
	}
	s := *p
	if len(s) <= 4 {
		m := "****"
		return &m
	}
	m := strings.Repeat("*", len(s)-4) + s[len(s)-4:]
	return &m
}

// --- List & Get ---

type ListFilter struct {
	Status       *string
	DepartmentID *uuid.UUID
	BranchID     *uuid.UUID
	Search       *string
	Limit        int32
	Offset       int32
}

func (s *Service) ListEmployees(ctx context.Context, p *iam.Principal, companyID uuid.UUID, f ListFilter) ([]EmployeeView, int64, error) {
	if f.Limit <= 0 || f.Limit > 200 {
		f.Limit = 25
	}
	if f.Offset < 0 {
		f.Offset = 0
	}
	rows, err := s.queries.ListEmployees(ctx, dbgen.ListEmployeesParams{
		VisibleIds:   iam.VisibleIDs(ctx),
		TenantID:     p.TenantID,
		CompanyID:    companyID,
		Limit:        f.Limit,
		Offset:       f.Offset,
		Status:       optText(f.Status),
		DepartmentID: optUUID(f.DepartmentID),
		BranchID:     optUUID(f.BranchID),
		Search:       optText(f.Search),
	})
	if err != nil {
		return nil, 0, err
	}
	total, err := s.queries.CountEmployees(ctx, dbgen.CountEmployeesParams{
		VisibleIds:   iam.VisibleIDs(ctx),
		TenantID:     p.TenantID,
		CompanyID:    companyID,
		Status:       optText(f.Status),
		DepartmentID: optUUID(f.DepartmentID),
		BranchID:     optUUID(f.BranchID),
		Search:       optText(f.Search),
	})
	if err != nil {
		return nil, 0, err
	}
	hasPII := s.authz.HasCompanyPermission(ctx, p.TenantID, p.UserID, companyID, PermEmpPIIRead)
	out := make([]EmployeeView, 0, len(rows))
	for _, r := range rows {
		allow := hasPII || (p.EmployeeID != nil && *p.EmployeeID == r.ID)
		out = append(out, MaskSensitive(toView(r), allow))
	}
	return out, total, nil
}

func (s *Service) GetEmployee(ctx context.Context, p *iam.Principal, companyID, empID uuid.UUID) (EmployeeView, error) {
	row, err := s.queries.GetEmployeeByID(ctx, dbgen.GetEmployeeByIDParams{
		ID: empID, TenantID: p.TenantID, CompanyID: companyID,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return EmployeeView{}, ErrNotFound
		}
		return EmployeeView{}, err
	}
	return MaskSensitive(toView(dbgen.ListEmployeesRow(row)), s.canReadPII(ctx, p, companyID, empID)), nil
}

// --- Onboarding / Create Employee ---

type CreateEmployeeInput struct {
	UserID           *uuid.UUID `json:"user_id"`
	EmployeeNumber   string     `json:"employee_number" validate:"required,min=2,max=40"`
	FirstName        string     `json:"first_name" validate:"required,min=1,max=100"`
	LastName         string     `json:"last_name" validate:"omitempty,max=100"`
	PreferredName    *string    `json:"preferred_name"`
	DateOfBirth      *string    `json:"date_of_birth"`
	Gender           *string    `json:"gender" validate:"omitempty,oneof=male female other prefer_not_to_say"`
	MaritalStatus    *string    `json:"marital_status" validate:"omitempty,oneof=single married divorced widowed"`
	Nationality      *string    `json:"nationality" validate:"omitempty,len=2"`
	NationalIDNIK    *string    `json:"national_id_nik"`
	TaxIDNPWP        *string    `json:"tax_id_npwp"`
	PTKPStatus       string     `json:"ptkp_status" validate:"omitempty,oneof=TK/0 TK/1 TK/2 TK/3 K/0 K/1 K/2 K/3 K/I/0 K/I/1 K/I/2 K/I/3"`
	WorkEmail        string     `json:"work_email" validate:"required,email,max=255"`
	PersonalEmail    *string    `json:"personal_email" validate:"omitempty,email,max=255"`
	BranchID         *uuid.UUID `json:"branch_id"`
	WorkLocationID   *uuid.UUID `json:"work_location_id"`
	DepartmentID     *uuid.UUID `json:"department_id"`
	DesignationID    *uuid.UUID `json:"designation_id"`
	JobPositionID    *uuid.UUID `json:"job_position_id"`
	GradeID          *uuid.UUID `json:"grade_id"`
	EmploymentTypeID *uuid.UUID `json:"employment_type_id"`
	HireDate         string     `json:"hire_date" validate:"required"`
	ProbationEndDate *string    `json:"probation_end_date"`
	InitialStatus    string     `json:"initial_status" validate:"omitempty,oneof=onboarding active probation"`
}

func (s *Service) CreateEmployee(ctx context.Context, tenantID, companyID, actorID uuid.UUID, in CreateEmployeeInput, ip, ua string) (EmployeeView, error) {
	hireDate, err := time.Parse("2006-01-02", in.HireDate)
	if err != nil {
		return EmployeeView{}, fmt.Errorf("%w: hire_date must be YYYY-MM-DD", ErrInvalidInput)
	}
	dob, err := optDate(in.DateOfBirth)
	if err != nil {
		return EmployeeView{}, fmt.Errorf("%w: invalid date_of_birth", ErrInvalidInput)
	}
	probEnd, err := optDate(in.ProbationEndDate)
	if err != nil {
		return EmployeeView{}, fmt.Errorf("%w: invalid probation_end_date", ErrInvalidInput)
	}
	ptkp := in.PTKPStatus
	if ptkp == "" {
		ptkp = "TK/0"
	}
	status := in.InitialStatus
	if status == "" {
		status = "onboarding"
	}
	nat := "ID"
	if in.Nationality != nil && strings.TrimSpace(*in.Nationality) != "" {
		nat = strings.ToUpper(strings.TrimSpace(*in.Nationality))
	}

	var created dbgen.CreateEmployeeRow
	err = s.tx.WithinTransaction(ctx, func(txCtx context.Context, q *dbgen.Queries) error {
		// Verify company belongs to tenant.
		if _, err := q.GetCompanyByID(txCtx, dbgen.GetCompanyByIDParams{ID: companyID, TenantID: tenantID}); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return fmt.Errorf("%w: invalid company", ErrInvalidInput)
			}
			return err
		}
		var err error
		created, err = q.CreateEmployee(txCtx, dbgen.CreateEmployeeParams{
			TenantID: tenantID, CompanyID: companyID, UserID: optUUID(in.UserID),
			Upper: strings.TrimSpace(in.EmployeeNumber), FirstName: strings.TrimSpace(in.FirstName),
			LastName: strings.TrimSpace(in.LastName), PreferredName: optText(in.PreferredName),
			DateOfBirth: dob, Gender: optText(in.Gender), MaritalStatus: optText(in.MaritalStatus),
			Nationality: pgtype.Text{String: nat, Valid: true}, NationalIDNik: optText(in.NationalIDNIK),
			TaxIDNpwp: optText(in.TaxIDNPWP), PtkpStatus: ptkp, Lower: strings.TrimSpace(in.WorkEmail),
			PersonalEmail: optText(in.PersonalEmail), BranchID: optUUID(in.BranchID),
			WorkLocationID: optUUID(in.WorkLocationID), DepartmentID: optUUID(in.DepartmentID),
			DesignationID: optUUID(in.DesignationID), JobPositionID: optUUID(in.JobPositionID),
			GradeID: optUUID(in.GradeID), EmploymentTypeID: optUUID(in.EmploymentTypeID),
			HireDate: pgtype.Date{Time: hireDate, Valid: true}, ProbationEndDate: probEnd,
			Status: status, CreatedBy: optUUID(&actorID),
		})
		if err != nil {
			return mapPGErr(err)
		}
		// Seed initial immutable employment history & status history records.
		if _, err := q.InsertEmploymentHistory(txCtx, dbgen.InsertEmploymentHistoryParams{
			TenantID: tenantID, CompanyID: companyID, EmployeeID: created.ID,
			BranchID: created.BranchID, WorkLocationID: created.WorkLocationID,
			DepartmentID: created.DepartmentID, DesignationID: created.DesignationID,
			JobPositionID: created.JobPositionID, GradeID: created.GradeID,
			EmploymentTypeID: created.EmploymentTypeID, ChangeType: "hire",
			EffectiveFrom: pgtype.Date{Time: hireDate, Valid: true},
			Remarks:       pgtype.Text{String: "Initial employee onboarding", Valid: true},
			CreatedBy:     optUUID(&actorID),
		}); err != nil {
			return mapPGErr(err)
		}
		_, err = q.InsertEmployeeStatusHistory(txCtx, dbgen.InsertEmployeeStatusHistoryParams{
			TenantID: tenantID, CompanyID: companyID, EmployeeID: created.ID,
			FromStatus: pgtype.Text{}, ToStatus: status,
			EffectiveDate: pgtype.Date{Time: hireDate, Valid: true},
			Reason:        pgtype.Text{String: "Employee onboarded", Valid: true},
			ChangedBy:     optUUID(&actorID),
		})
		return mapPGErr(err)
	})
	if err != nil {
		return EmployeeView{}, err
	}
	s.audit.Record(ctx, nil, security.AuditEvent{
		TenantID: tenantID, CompanyID: &companyID, ActorUserID: &actorID,
		Action: "employee.create", EntityType: "employee", EntityID: &created.ID,
		ChangedFields: map[string]any{"employee_number": created.EmployeeNumber, "status": created.Status},
		IPAddress:     ip, UserAgent: ua,
	})
	return toViewFromCreate(created), nil
}

type UpdateEmployeeProfileInput struct {
	FirstName     *string `json:"first_name" validate:"omitempty,min=1,max=100"`
	LastName      *string `json:"last_name" validate:"omitempty,max=100"`
	PreferredName *string `json:"preferred_name"`
	MaritalStatus *string `json:"marital_status" validate:"omitempty,oneof=single married divorced widowed"`
	NationalIDNIK *string `json:"national_id_nik"`
	TaxIDNPWP     *string `json:"tax_id_npwp"`
	PTKPStatus    *string `json:"ptkp_status" validate:"omitempty,oneof=TK/0 TK/1 TK/2 TK/3 K/0 K/1 K/2 K/3 K/I/0 K/I/1 K/I/2 K/I/3"`
	PersonalEmail *string `json:"personal_email" validate:"omitempty,email"`
}

func (s *Service) UpdateProfile(ctx context.Context, tenantID, companyID, empID, actorID uuid.UUID, in UpdateEmployeeProfileInput, ip, ua string) (EmployeeView, error) {
	row, err := s.queries.UpdateEmployeeProfile(ctx, dbgen.UpdateEmployeeProfileParams{
		ID: empID, TenantID: tenantID, CompanyID: companyID, UpdatedBy: optUUID(&actorID),
		FirstName: optText(in.FirstName), LastName: optText(in.LastName),
		PreferredName: optText(in.PreferredName), MaritalStatus: optText(in.MaritalStatus),
		NationalIDNik: optText(in.NationalIDNIK), TaxIDNpwp: optText(in.TaxIDNPWP),
		PtkpStatus: optText(in.PTKPStatus), PersonalEmail: optText(in.PersonalEmail),
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return EmployeeView{}, ErrNotFound
		}
		return EmployeeView{}, mapPGErr(err)
	}
	s.audit.Record(ctx, nil, security.AuditEvent{
		TenantID: tenantID, CompanyID: &companyID, ActorUserID: &actorID,
		Action: "employee.profile.update", EntityType: "employee", EntityID: &empID,
		IPAddress: ip, UserAgent: ua,
	})
	return toViewFromUpdate(row), nil
}

// --- Employee Lifecycle Operations (Preserve History, Never Delete Terminated Employees) ---

type LifecycleActionInput struct {
	Action           string     `json:"action" validate:"required,oneof=activate transfer promote demote suspend resign terminate rehire"`
	EffectiveDate    string     `json:"effective_date" validate:"required"`
	Reason           string     `json:"reason" validate:"required,min=3,max=500"`
	ToCompanyID      *uuid.UUID `json:"to_company_id"`
	BranchID         *uuid.UUID `json:"branch_id"`
	WorkLocationID   *uuid.UUID `json:"work_location_id"`
	DepartmentID     *uuid.UUID `json:"department_id"`
	DesignationID    *uuid.UUID `json:"designation_id"`
	JobPositionID    *uuid.UUID `json:"job_position_id"`
	GradeID          *uuid.UUID `json:"grade_id"`
	EmploymentTypeID *uuid.UUID `json:"employment_type_id"`
}

func (s *Service) ExecuteLifecycle(ctx context.Context, tenantID, companyID, empID, actorID uuid.UUID, in LifecycleActionInput, ip, ua string) (EmployeeView, error) {
	effDate, err := time.Parse("2006-01-02", in.EffectiveDate)
	if err != nil {
		return EmployeeView{}, fmt.Errorf("%w: effective_date must be YYYY-MM-DD", ErrInvalidInput)
	}

	var updated dbgen.UpdateEmployeePlacementAndStatusRow
	err = s.tx.WithinTransaction(ctx, func(txCtx context.Context, q *dbgen.Queries) error {
		cur, err := q.GetEmployeeForLifecycle(txCtx, dbgen.GetEmployeeForLifecycleParams{
			ID: empID, TenantID: tenantID, CompanyID: companyID,
		})
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}

		nextCompany := cur.CompanyID
		nextBranch := pickUUID(in.BranchID, cur.BranchID)
		nextLoc := pickUUID(in.WorkLocationID, cur.WorkLocationID)
		nextDept := pickUUID(in.DepartmentID, cur.DepartmentID)
		nextDesig := pickUUID(in.DesignationID, cur.DesignationID)
		nextPos := pickUUID(in.JobPositionID, cur.JobPositionID)
		nextGrade := pickUUID(in.GradeID, cur.GradeID)
		nextEmpType := pickUUID(in.EmploymentTypeID, cur.EmploymentTypeID)
		nextStatus := cur.Status
		nextTermDate := cur.TerminationDate
		changeType := ""

		switch in.Action {
		case "activate":
			if cur.Status != "onboarding" && cur.Status != "probation" && cur.Status != "suspended" {
				return fmt.Errorf("%w: cannot activate from %s", ErrInvalidTransition, cur.Status)
			}
			nextStatus = "active"
			changeType = "confirmation"
		case "transfer":
			if cur.Status == "terminated" || cur.Status == "resigned" {
				return fmt.Errorf("%w: cannot transfer separated employee", ErrInvalidTransition)
			}
			if in.ToCompanyID != nil {
				if _, err := q.GetCompanyByID(txCtx, dbgen.GetCompanyByIDParams{ID: *in.ToCompanyID, TenantID: tenantID}); err != nil {
					return fmt.Errorf("%w: target company invalid", ErrInvalidInput)
				}
				nextCompany = *in.ToCompanyID
			}
			changeType = "transfer"
			if _, err := q.InsertEmployeeTransfer(txCtx, dbgen.InsertEmployeeTransferParams{
				TenantID: tenantID, EmployeeID: empID,
				FromCompanyID: cur.CompanyID, ToCompanyID: nextCompany,
				FromBranchID: cur.BranchID, ToBranchID: nextBranch,
				FromDepartmentID: cur.DepartmentID, ToDepartmentID: nextDept,
				FromDesignationID: cur.DesignationID, ToDesignationID: nextDesig,
				EffectiveDate: pgtype.Date{Time: effDate, Valid: true},
				Status:        "completed",
				Reason:        pgtype.Text{String: in.Reason, Valid: true},
				CreatedBy:     optUUID(&actorID),
			}); err != nil {
				return mapPGErr(err)
			}
		case "promote":
			if cur.Status != "active" && cur.Status != "probation" {
				return fmt.Errorf("%w: cannot promote from %s", ErrInvalidTransition, cur.Status)
			}
			changeType = "promotion"
		case "demote":
			if cur.Status != "active" && cur.Status != "probation" {
				return fmt.Errorf("%w: cannot demote from %s", ErrInvalidTransition, cur.Status)
			}
			changeType = "demotion"
		case "suspend":
			if cur.Status != "active" && cur.Status != "probation" {
				return fmt.Errorf("%w: cannot suspend from %s", ErrInvalidTransition, cur.Status)
			}
			nextStatus = "suspended"
		case "resign":
			if cur.Status == "terminated" || cur.Status == "resigned" {
				return fmt.Errorf("%w: employee already separated", ErrInvalidTransition)
			}
			nextStatus = "resigned"
			nextTermDate = pgtype.Date{Time: effDate, Valid: true}
			changeType = "separation"
		case "terminate":
			if cur.Status == "terminated" || cur.Status == "resigned" {
				return fmt.Errorf("%w: employee already separated", ErrInvalidTransition)
			}
			nextStatus = "terminated"
			nextTermDate = pgtype.Date{Time: effDate, Valid: true}
			changeType = "separation"
		case "rehire":
			if cur.Status != "resigned" && cur.Status != "terminated" && cur.Status != "retired" {
				return fmt.Errorf("%w: only separated employees can be rehired", ErrInvalidTransition)
			}
			nextStatus = "active"
			nextTermDate = pgtype.Date{}
			changeType = "hire"
		default:
			return ErrInvalidInput
		}

		// Preserve historical employment records with effective dates.
		if changeType == "confirmation" && (cur.Status == "onboarding" || cur.Status == "probation") && effDate.Equal(cur.HireDate.Time) {
			// A hire and confirmation share one placement on day one, but have distinct status events.
			n, err := q.CompleteHirePlacement(txCtx, dbgen.CompleteHirePlacementParams{
				TenantID: tenantID, CompanyID: companyID, EmployeeID: empID, EffectiveFrom: cur.HireDate,
				BranchID: nextBranch, WorkLocationID: nextLoc, DepartmentID: nextDept, DesignationID: nextDesig,
				JobPositionID: nextPos, GradeID: nextGrade, EmploymentTypeID: nextEmpType,
			})
			if err != nil {
				return mapPGErr(err)
			}
			if n != 1 {
				return ErrConflict
			}
		} else if changeType != "" {
			if err := q.CloseActiveEmploymentHistory(txCtx, dbgen.CloseActiveEmploymentHistoryParams{
				EmployeeID: empID,
				Column2:    pgtype.Date{Time: effDate, Valid: true},
			}); err != nil {
				return mapPGErr(err)
			}
			var effTo pgtype.Date
			if changeType == "separation" {
				effTo = pgtype.Date{Time: effDate, Valid: true}
			}
			if _, err := q.InsertEmploymentHistory(txCtx, dbgen.InsertEmploymentHistoryParams{
				TenantID: tenantID, CompanyID: nextCompany, EmployeeID: empID,
				BranchID: nextBranch, WorkLocationID: nextLoc, DepartmentID: nextDept,
				DesignationID: nextDesig, JobPositionID: nextPos, GradeID: nextGrade,
				EmploymentTypeID: nextEmpType, ChangeType: changeType,
				EffectiveFrom: pgtype.Date{Time: effDate, Valid: true},
				EffectiveTo:   effTo,
				Remarks:       pgtype.Text{String: in.Reason, Valid: true},
				CreatedBy:     optUUID(&actorID),
			}); err != nil {
				return mapPGErr(err)
			}
		}

		if nextStatus != cur.Status {
			if _, err := q.InsertEmployeeStatusHistory(txCtx, dbgen.InsertEmployeeStatusHistoryParams{
				TenantID: tenantID, CompanyID: nextCompany, EmployeeID: empID,
				FromStatus: pgtype.Text{String: cur.Status, Valid: true}, ToStatus: nextStatus,
				EffectiveDate: pgtype.Date{Time: effDate, Valid: true},
				Reason:        pgtype.Text{String: in.Reason, Valid: true},
				ChangedBy:     optUUID(&actorID),
			}); err != nil {
				return mapPGErr(err)
			}
		}

		updated, err = q.UpdateEmployeePlacementAndStatus(txCtx, dbgen.UpdateEmployeePlacementAndStatusParams{
			ID: empID, TenantID: tenantID, CompanyID: companyID,
			CompanyID_2: nextCompany, BranchID: nextBranch, WorkLocationID: nextLoc,
			DepartmentID: nextDept, DesignationID: nextDesig, JobPositionID: nextPos,
			GradeID: nextGrade, EmploymentTypeID: nextEmpType, Status: nextStatus,
			TerminationDate: nextTermDate, UpdatedBy: optUUID(&actorID),
		})
		return mapPGErr(err)
	})
	if err != nil {
		return EmployeeView{}, err
	}

	s.audit.Record(ctx, nil, security.AuditEvent{
		TenantID: tenantID, CompanyID: &updated.CompanyID, ActorUserID: &actorID,
		Action: "employee.lifecycle." + in.Action, EntityType: "employee", EntityID: &empID,
		ChangedFields: map[string]any{"action": in.Action, "effective_date": in.EffectiveDate, "status": updated.Status, "reason": in.Reason},
		IPAddress:     ip, UserAgent: ua,
	})
	return toViewFromPlacement(updated), nil
}

// --- Histories & Sub-entities ---

type EmployeeHistoryBundle struct {
	EmploymentHistories []dbgen.ListEmploymentHistoriesRow     `json:"employment_histories"`
	StatusHistories     []dbgen.ListEmployeeStatusHistoriesRow `json:"status_histories"`
	Transfers           []dbgen.ListEmployeeTransfersRow       `json:"transfers"`
}

func (s *Service) GetEmployeeHistory(ctx context.Context, tenantID, companyID, empID uuid.UUID) (EmployeeHistoryBundle, error) {
	if _, err := s.queries.GetEmployeeByID(ctx, dbgen.GetEmployeeByIDParams{ID: empID, TenantID: tenantID, CompanyID: companyID}); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return EmployeeHistoryBundle{}, ErrNotFound
		}
		return EmployeeHistoryBundle{}, err
	}
	empHist, err := s.queries.ListEmploymentHistories(ctx, dbgen.ListEmploymentHistoriesParams{EmployeeID: empID, TenantID: tenantID, CompanyID: companyID})
	if err != nil {
		return EmployeeHistoryBundle{}, err
	}
	statusHist, err := s.queries.ListEmployeeStatusHistories(ctx, dbgen.ListEmployeeStatusHistoriesParams{EmployeeID: empID, TenantID: tenantID, CompanyID: companyID})
	if err != nil {
		return EmployeeHistoryBundle{}, err
	}
	transfers, err := s.queries.ListEmployeeTransfers(ctx, dbgen.ListEmployeeTransfersParams{EmployeeID: empID, TenantID: tenantID, FromCompanyID: companyID})
	if err != nil {
		return EmployeeHistoryBundle{}, err
	}
	return EmployeeHistoryBundle{EmploymentHistories: empHist, StatusHistories: statusHist, Transfers: transfers}, nil
}

type CreateDocumentInput struct {
	DocumentType   string  `json:"document_type" validate:"required,oneof=ktp npwp bpjs_kes bpjs_tk contract diploma certificate other"`
	DocumentNumber *string `json:"document_number"`
	Title          string  `json:"title" validate:"required,min=2,max=200"`
	StorageKey     string  `json:"storage_key" validate:"required"`
	MimeType       *string `json:"mime_type"`
	FileSizeBytes  *int64  `json:"file_size_bytes"`
	IssuedAt       *string `json:"issued_at"`
	ExpiresAt      *string `json:"expires_at"`
}

func (s *Service) CreateDocument(ctx context.Context, tenantID, companyID, empID, actorID uuid.UUID, in CreateDocumentInput, ip, ua string) (dbgen.EmployeeDocument, error) {
	if _, err := s.queries.GetEmployeeByID(ctx, dbgen.GetEmployeeByIDParams{ID: empID, TenantID: tenantID, CompanyID: companyID}); err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return dbgen.EmployeeDocument{}, ErrNotFound
		}
		return dbgen.EmployeeDocument{}, err
	}
	issued, err := optDate(in.IssuedAt)
	if err != nil {
		return dbgen.EmployeeDocument{}, ErrInvalidInput
	}
	expires, err := optDate(in.ExpiresAt)
	if err != nil {
		return dbgen.EmployeeDocument{}, ErrInvalidInput
	}
	var sz pgtype.Int8
	if in.FileSizeBytes != nil {
		sz = pgtype.Int8{Int64: *in.FileSizeBytes, Valid: true}
	}
	doc, err := s.queries.CreateEmployeeDocument(ctx, dbgen.CreateEmployeeDocumentParams{
		TenantID: tenantID, CompanyID: companyID, EmployeeID: empID,
		DocumentType: in.DocumentType, DocumentNumber: optText(in.DocumentNumber),
		Title: in.Title, StorageKey: in.StorageKey, MimeType: optText(in.MimeType),
		FileSizeBytes: sz, IssuedAt: issued, ExpiresAt: expires, CreatedBy: optUUID(&actorID),
	})
	if err != nil {
		return dbgen.EmployeeDocument{}, mapPGErr(err)
	}
	s.audit.Record(ctx, nil, security.AuditEvent{
		TenantID: tenantID, CompanyID: &companyID, ActorUserID: &actorID,
		Action: "employee.document.create", EntityType: "employee_document", EntityID: &doc.ID,
		ChangedFields: map[string]any{"employee_id": empID, "document_type": doc.DocumentType, "title": doc.Title},
		IPAddress:     ip, UserAgent: ua,
	})
	return doc, nil
}

func (s *Service) ListDocuments(ctx context.Context, tenantID, companyID, empID uuid.UUID) ([]dbgen.EmployeeDocument, error) {
	p, ok := iam.PrincipalFromContext(ctx)
	if !ok {
		return nil, iam.ErrForbidden
	}
	return s.queries.ListEmployeeDocuments(ctx, dbgen.ListEmployeeDocumentsParams{
		EmployeeID: empID, TenantID: tenantID, CompanyID: companyID,
		Viewer: p.UserID, HrAccess: s.authz.HasCompanyPermission(ctx, tenantID, p.UserID, companyID, PermEmpPIIRead),
	})
}

type CreateAddressInput struct {
	AddressType string  `json:"address_type" validate:"required,oneof=residential permanent correspondence"`
	StreetLine1 string  `json:"street_line1" validate:"required,max=255"`
	StreetLine2 *string `json:"street_line2"`
	City        string  `json:"city" validate:"required,max=100"`
	Province    *string `json:"province"`
	PostalCode  *string `json:"postal_code"`
	CountryCode string  `json:"country_code" validate:"omitempty,len=2"`
	IsPrimary   bool    `json:"is_primary"`
}

func (s *Service) CreateAddress(ctx context.Context, tenantID, companyID, empID uuid.UUID, in CreateAddressInput) (dbgen.EmployeeAddress, error) {
	if _, err := s.queries.GetEmployeeByID(ctx, dbgen.GetEmployeeByIDParams{ID: empID, TenantID: tenantID, CompanyID: companyID}); err != nil {
		return dbgen.EmployeeAddress{}, ErrNotFound
	}
	cc := in.CountryCode
	if cc == "" {
		cc = "ID"
	}
	return s.queries.CreateEmployeeAddress(ctx, dbgen.CreateEmployeeAddressParams{
		TenantID: tenantID, EmployeeID: empID, AddressType: in.AddressType,
		StreetLine1: in.StreetLine1, StreetLine2: optText(in.StreetLine2),
		City: in.City, Province: optText(in.Province), PostalCode: optText(in.PostalCode),
		CountryCode: cc, IsPrimary: in.IsPrimary,
	})
}

type CreateEmergencyContactInput struct {
	FullName     string  `json:"full_name" validate:"required,max=150"`
	Relationship string  `json:"relationship" validate:"required,max=64"`
	Phone        string  `json:"phone" validate:"required,max=40"`
	AltPhone     *string `json:"alt_phone"`
	Address      *string `json:"address"`
	Priority     int16   `json:"priority" validate:"omitempty,gt=0"`
}

func (s *Service) CreateEmergencyContact(ctx context.Context, tenantID, companyID, empID uuid.UUID, in CreateEmergencyContactInput) (dbgen.EmployeeEmergencyContact, error) {
	if _, err := s.queries.GetEmployeeByID(ctx, dbgen.GetEmployeeByIDParams{ID: empID, TenantID: tenantID, CompanyID: companyID}); err != nil {
		return dbgen.EmployeeEmergencyContact{}, ErrNotFound
	}
	prio := in.Priority
	if prio <= 0 {
		prio = 1
	}
	return s.queries.CreateEmployeeEmergencyContact(ctx, dbgen.CreateEmployeeEmergencyContactParams{
		TenantID: tenantID, EmployeeID: empID, FullName: in.FullName, Relationship: in.Relationship,
		Phone: in.Phone, AltPhone: optText(in.AltPhone), Address: optText(in.Address), Priority: prio,
	})
}

type CreateDependentInput struct {
	FullName       string  `json:"full_name" validate:"required,max=150"`
	Relationship   string  `json:"relationship" validate:"required,oneof=spouse child parent sibling other"`
	DateOfBirth    *string `json:"date_of_birth"`
	NationalIDNIK  *string `json:"national_id_nik"`
	IsTaxDependent bool    `json:"is_tax_dependent"`
	IsBPJSCovered  bool    `json:"is_bpjs_covered"`
}

func (s *Service) CreateDependent(ctx context.Context, tenantID, companyID, empID uuid.UUID, in CreateDependentInput) (dbgen.EmployeeDependent, error) {
	if _, err := s.queries.GetEmployeeByID(ctx, dbgen.GetEmployeeByIDParams{ID: empID, TenantID: tenantID, CompanyID: companyID}); err != nil {
		return dbgen.EmployeeDependent{}, ErrNotFound
	}
	dob, err := optDate(in.DateOfBirth)
	if err != nil {
		return dbgen.EmployeeDependent{}, ErrInvalidInput
	}
	return s.queries.CreateEmployeeDependent(ctx, dbgen.CreateEmployeeDependentParams{
		TenantID: tenantID, EmployeeID: empID, FullName: in.FullName, Relationship: in.Relationship,
		DateOfBirth: dob, NationalIDNik: optText(in.NationalIDNIK),
		IsTaxDependent: in.IsTaxDependent, IsBpjsCovered: in.IsBPJSCovered,
	})
}

type CreateEducationInput struct {
	InstitutionName string  `json:"institution_name" validate:"required,max=200"`
	DegreeLevel     string  `json:"degree_level" validate:"required,max=48"`
	FieldOfStudy    *string `json:"field_of_study"`
	StartYear       *int16  `json:"start_year"`
	EndYear         *int16  `json:"end_year"`
}

func (s *Service) CreateEducation(ctx context.Context, tenantID, companyID, empID uuid.UUID, in CreateEducationInput) (dbgen.EmployeeEducation, error) {
	if _, err := s.queries.GetEmployeeByID(ctx, dbgen.GetEmployeeByIDParams{ID: empID, TenantID: tenantID, CompanyID: companyID}); err != nil {
		return dbgen.EmployeeEducation{}, ErrNotFound
	}
	return s.queries.CreateEmployeeEducation(ctx, dbgen.CreateEmployeeEducationParams{
		TenantID: tenantID, EmployeeID: empID, InstitutionName: in.InstitutionName,
		DegreeLevel: in.DegreeLevel, FieldOfStudy: optText(in.FieldOfStudy),
		StartYear: optInt2(in.StartYear), EndYear: optInt2(in.EndYear),
	})
}

type CreateExperienceInput struct {
	CompanyName      string  `json:"company_name" validate:"required,max=200"`
	JobTitle         string  `json:"job_title" validate:"required,max=150"`
	StartDate        string  `json:"start_date" validate:"required"`
	EndDate          *string `json:"end_date"`
	Responsibilities *string `json:"responsibilities"`
}

func (s *Service) CreateExperience(ctx context.Context, tenantID, companyID, empID uuid.UUID, in CreateExperienceInput) (dbgen.EmployeeExperience, error) {
	if _, err := s.queries.GetEmployeeByID(ctx, dbgen.GetEmployeeByIDParams{ID: empID, TenantID: tenantID, CompanyID: companyID}); err != nil {
		return dbgen.EmployeeExperience{}, ErrNotFound
	}
	sd, err := time.Parse("2006-01-02", in.StartDate)
	if err != nil {
		return dbgen.EmployeeExperience{}, ErrInvalidInput
	}
	ed, err := optDate(in.EndDate)
	if err != nil {
		return dbgen.EmployeeExperience{}, ErrInvalidInput
	}
	return s.queries.CreateEmployeeExperience(ctx, dbgen.CreateEmployeeExperienceParams{
		TenantID: tenantID, EmployeeID: empID, CompanyName: in.CompanyName, JobTitle: in.JobTitle,
		StartDate: pgtype.Date{Time: sd, Valid: true}, EndDate: ed, Responsibilities: optText(in.Responsibilities),
	})
}

// --- Conversion Helpers ---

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

func pickUUID(v *uuid.UUID, fallback uuid.NullUUID) uuid.NullUUID {
	if v != nil {
		return uuid.NullUUID{UUID: *v, Valid: true}
	}
	return fallback
}

func optInt2(v *int16) pgtype.Int2 {
	if v == nil {
		return pgtype.Int2{}
	}
	return pgtype.Int2{Int16: *v, Valid: true}
}

func optDate(v *string) (pgtype.Date, error) {
	if v == nil || strings.TrimSpace(*v) == "" {
		return pgtype.Date{}, nil
	}
	t, err := time.Parse("2006-01-02", strings.TrimSpace(*v))
	if err != nil {
		return pgtype.Date{}, err
	}
	return pgtype.Date{Time: t, Valid: true}, nil
}

func pgTextPtr(t pgtype.Text) *string {
	if !t.Valid {
		return nil
	}
	s := t.String
	return &s
}

func pgUUIDPtr(u uuid.NullUUID) *uuid.UUID {
	if !u.Valid {
		return nil
	}
	id := u.UUID
	return &id
}

func pgDatePtr(d pgtype.Date) *string {
	if !d.Valid {
		return nil
	}
	s := d.Time.Format("2006-01-02")
	return &s
}

func toView(r dbgen.ListEmployeesRow) EmployeeView {
	return buildView(r.ID, r.TenantID, r.CompanyID, r.UserID, r.EmployeeNumber, r.FirstName, r.LastName, r.PreferredName,
		r.DateOfBirth, r.Gender, r.MaritalStatus, r.Nationality, r.NationalIDNik, r.TaxIDNpwp, r.PtkpStatus,
		r.WorkEmail, r.PersonalEmail, r.BranchID, r.WorkLocationID, r.DepartmentID, r.DesignationID, r.JobPositionID,
		r.GradeID, r.EmploymentTypeID, r.HireDate, r.ProbationEndDate, r.TerminationDate, r.Status, r.CreatedAt, r.UpdatedAt)
}

func toViewFromCreate(r dbgen.CreateEmployeeRow) EmployeeView {
	return buildView(r.ID, r.TenantID, r.CompanyID, r.UserID, r.EmployeeNumber, r.FirstName, r.LastName, r.PreferredName,
		r.DateOfBirth, r.Gender, r.MaritalStatus, r.Nationality, r.NationalIDNik, r.TaxIDNpwp, r.PtkpStatus,
		r.WorkEmail, r.PersonalEmail, r.BranchID, r.WorkLocationID, r.DepartmentID, r.DesignationID, r.JobPositionID,
		r.GradeID, r.EmploymentTypeID, r.HireDate, r.ProbationEndDate, r.TerminationDate, r.Status, r.CreatedAt, r.UpdatedAt)
}

func toViewFromUpdate(r dbgen.UpdateEmployeeProfileRow) EmployeeView {
	return buildView(r.ID, r.TenantID, r.CompanyID, r.UserID, r.EmployeeNumber, r.FirstName, r.LastName, r.PreferredName,
		r.DateOfBirth, r.Gender, r.MaritalStatus, r.Nationality, r.NationalIDNik, r.TaxIDNpwp, r.PtkpStatus,
		r.WorkEmail, r.PersonalEmail, r.BranchID, r.WorkLocationID, r.DepartmentID, r.DesignationID, r.JobPositionID,
		r.GradeID, r.EmploymentTypeID, r.HireDate, r.ProbationEndDate, r.TerminationDate, r.Status, r.CreatedAt, r.UpdatedAt)
}

func toViewFromPlacement(r dbgen.UpdateEmployeePlacementAndStatusRow) EmployeeView {
	return buildView(r.ID, r.TenantID, r.CompanyID, r.UserID, r.EmployeeNumber, r.FirstName, r.LastName, r.PreferredName,
		r.DateOfBirth, r.Gender, r.MaritalStatus, r.Nationality, r.NationalIDNik, r.TaxIDNpwp, r.PtkpStatus,
		r.WorkEmail, r.PersonalEmail, r.BranchID, r.WorkLocationID, r.DepartmentID, r.DesignationID, r.JobPositionID,
		r.GradeID, r.EmploymentTypeID, r.HireDate, r.ProbationEndDate, r.TerminationDate, r.Status, r.CreatedAt, r.UpdatedAt)
}

func buildView(
	id, tenantID, companyID uuid.UUID, userID uuid.NullUUID, empNo, first, last string, pref pgtype.Text,
	dob pgtype.Date, gender, marital, nat, nik, npwp pgtype.Text, ptkp, workEmail string, personalEmail pgtype.Text,
	branchID, locID, deptID, desigID, posID, gradeID, empTypeID uuid.NullUUID,
	hireDate, probEnd, termDate pgtype.Date, status string, createdAt, updatedAt time.Time,
) EmployeeView {
	return EmployeeView{
		ID: id, TenantID: tenantID, CompanyID: companyID, UserID: pgUUIDPtr(userID),
		EmployeeNumber: empNo, FirstName: first, LastName: last, PreferredName: pgTextPtr(pref),
		DateOfBirth: pgDatePtr(dob), Gender: pgTextPtr(gender), MaritalStatus: pgTextPtr(marital),
		Nationality: pgTextPtr(nat), NationalIDNIK: pgTextPtr(nik), TaxIDNPWP: pgTextPtr(npwp),
		PTKPStatus: ptkp, WorkEmail: workEmail, PersonalEmail: pgTextPtr(personalEmail),
		BranchID: pgUUIDPtr(branchID), WorkLocationID: pgUUIDPtr(locID), DepartmentID: pgUUIDPtr(deptID),
		DesignationID: pgUUIDPtr(desigID), JobPositionID: pgUUIDPtr(posID), GradeID: pgUUIDPtr(gradeID),
		EmploymentTypeID: pgUUIDPtr(empTypeID), HireDate: hireDate.Time.Format("2006-01-02"),
		ProbationEndDate: pgDatePtr(probEnd), TerminationDate: pgDatePtr(termDate),
		Status: status, CreatedAt: createdAt, UpdatedAt: updatedAt,
	}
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
