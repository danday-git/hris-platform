package organization

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	dbgen "github.com/danday-git/hris-platform/internal/db/gen"
	"github.com/danday-git/hris-platform/internal/infrastructure/database"
	"github.com/danday-git/hris-platform/internal/modules/iam/security"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
)

var (
	ErrNotFound        = errors.New("organization entity not found")
	ErrConflict        = errors.New("duplicate code or conflicting organization record")
	ErrInvalidInput    = errors.New("invalid organization input")
	ErrReportingCycle  = errors.New("reporting relationship would create an organizational cycle")
	ErrCrossCompanyRef = errors.New("referenced entity does not belong to target company")
)

type Service struct {
	pg      *database.Postgres
	queries *dbgen.Queries
	tx      *database.TxManager
	audit   *security.AuditLogger
}

func NewService(pg *database.Postgres, audit *security.AuditLogger) *Service {
	return &Service{
		pg:      pg,
		queries: dbgen.New(pg.Pool),
		tx:      database.NewTxManager(pg.Pool),
		audit:   audit,
	}
}

// --- Companies ---

type CreateCompanyInput struct {
	Code            string  `json:"code" validate:"required,min=2,max=32"`
	Name            string  `json:"name" validate:"required,min=2,max=150"`
	LegalName       *string `json:"legal_name" validate:"omitempty,max=200"`
	TaxIDNPWP       *string `json:"tax_id_npwp" validate:"omitempty,max=32"`
	Currency        string  `json:"currency" validate:"omitempty,len=3"`
	CountryCode     string  `json:"country_code" validate:"omitempty,len=2"`
	DefaultTimezone string  `json:"default_timezone" validate:"omitempty,max=64"`
}

func (s *Service) ListCompanies(ctx context.Context, tenantID uuid.UUID) ([]dbgen.ListCompaniesByTenantRow, error) {
	return s.queries.ListCompaniesByTenant(ctx, tenantID)
}

func (s *Service) CreateCompany(ctx context.Context, tenantID, actorID uuid.UUID, in CreateCompanyInput, ip, ua string) (dbgen.CreateCompanyRow, error) {
	curr := strings.ToUpper(strings.TrimSpace(in.Currency))
	if curr == "" {
		curr = "IDR"
	}
	cc := strings.ToUpper(strings.TrimSpace(in.CountryCode))
	if cc == "" {
		cc = "ID"
	}
	tz := strings.TrimSpace(in.DefaultTimezone)
	if tz == "" {
		tz = "Asia/Jakarta"
	}
	row, err := s.queries.CreateCompany(ctx, dbgen.CreateCompanyParams{
		TenantID:        tenantID,
		Upper:           strings.TrimSpace(in.Code),
		Name:            strings.TrimSpace(in.Name),
		LegalName:       optText(in.LegalName),
		TaxIDNpwp:       optText(in.TaxIDNPWP),
		Currency:        curr,
		CountryCode:     cc,
		DefaultTimezone: tz,
		IsActive:        true,
		CreatedBy:       optUUID(&actorID),
	})
	if err != nil {
		return dbgen.CreateCompanyRow{}, mapPGErr(err)
	}
	s.audit.Record(ctx, nil, security.AuditEvent{
		TenantID: tenantID, CompanyID: &row.ID, ActorUserID: &actorID,
		Action: "org.company.create", EntityType: "company", EntityID: &row.ID,
		ChangedFields: map[string]any{"code": row.Code, "name": row.Name},
		IPAddress:     ip, UserAgent: ua,
	})
	return row, nil
}

// --- Branches ---

type CreateBranchInput struct {
	Code        string  `json:"code" validate:"required,min=2,max=32"`
	Name        string  `json:"name" validate:"required,min=2,max=150"`
	City        *string `json:"city" validate:"omitempty,max=100"`
	Province    *string `json:"province" validate:"omitempty,max=100"`
	CountryCode string  `json:"country_code" validate:"omitempty,len=2"`
	Timezone    string  `json:"timezone" validate:"omitempty,max=64"`
}

func (s *Service) ListBranches(ctx context.Context, tenantID, companyID uuid.UUID) ([]dbgen.ListBranchesByCompanyRow, error) {
	return s.queries.ListBranchesByCompany(ctx, dbgen.ListBranchesByCompanyParams{TenantID: tenantID, CompanyID: companyID})
}

func (s *Service) CreateBranch(ctx context.Context, tenantID, companyID, actorID uuid.UUID, in CreateBranchInput, ip, ua string) (dbgen.CreateBranchRow, error) {
	cc := strings.ToUpper(strings.TrimSpace(in.CountryCode))
	if cc == "" {
		cc = "ID"
	}
	tz := strings.TrimSpace(in.Timezone)
	if tz == "" {
		tz = "Asia/Jakarta"
	}
	row, err := s.queries.CreateBranch(ctx, dbgen.CreateBranchParams{
		TenantID:    tenantID,
		CompanyID:   companyID,
		Upper:       strings.TrimSpace(in.Code),
		Name:        strings.TrimSpace(in.Name),
		City:        optText(in.City),
		Province:    optText(in.Province),
		CountryCode: cc,
		Timezone:    tz,
		CreatedBy:   optUUID(&actorID),
	})
	if err != nil {
		return dbgen.CreateBranchRow{}, mapPGErr(err)
	}
	s.audit.Record(ctx, nil, security.AuditEvent{
		TenantID: tenantID, CompanyID: &companyID, ActorUserID: &actorID,
		Action: "org.branch.create", EntityType: "branch", EntityID: &row.ID,
		ChangedFields: map[string]any{"code": row.Code, "name": row.Name},
		IPAddress:     ip, UserAgent: ua,
	})
	return row, nil
}

// --- Work Locations ---

type CreateWorkLocationInput struct {
	BranchID        *uuid.UUID `json:"branch_id"`
	Code            string     `json:"code" validate:"required,min=2,max=32"`
	Name            string     `json:"name" validate:"required,min=2,max=150"`
	AddressLine     *string    `json:"address_line"`
	Latitude        *float64   `json:"latitude"`
	Longitude       *float64   `json:"longitude"`
	GeofenceRadiusM *int32     `json:"geofence_radius_m"`
	Timezone        string     `json:"timezone" validate:"omitempty,max=64"`
	IsRemote        bool       `json:"is_remote"`
}

func (s *Service) ListWorkLocations(ctx context.Context, tenantID, companyID uuid.UUID) ([]dbgen.ListWorkLocationsByCompanyRow, error) {
	return s.queries.ListWorkLocationsByCompany(ctx, dbgen.ListWorkLocationsByCompanyParams{TenantID: tenantID, CompanyID: companyID})
}

func (s *Service) CreateWorkLocation(ctx context.Context, tenantID, companyID, actorID uuid.UUID, in CreateWorkLocationInput, ip, ua string) (dbgen.CreateWorkLocationRow, error) {
	tz := strings.TrimSpace(in.Timezone)
	if tz == "" {
		tz = "Asia/Jakarta"
	}
	row, err := s.queries.CreateWorkLocation(ctx, dbgen.CreateWorkLocationParams{
		TenantID:        tenantID,
		CompanyID:       companyID,
		BranchID:        optUUID(in.BranchID),
		Upper:           strings.TrimSpace(in.Code),
		Name:            strings.TrimSpace(in.Name),
		AddressLine:     optText(in.AddressLine),
		Latitude:        optNumeric(in.Latitude),
		Longitude:       optNumeric(in.Longitude),
		GeofenceRadiusM: optInt4(in.GeofenceRadiusM),
		Timezone:        tz,
		IsRemote:        in.IsRemote,
		CreatedBy:       optUUID(&actorID),
	})
	if err != nil {
		return dbgen.CreateWorkLocationRow{}, mapPGErr(err)
	}
	s.audit.Record(ctx, nil, security.AuditEvent{
		TenantID: tenantID, CompanyID: &companyID, ActorUserID: &actorID,
		Action: "org.work_location.create", EntityType: "work_location", EntityID: &row.ID,
		ChangedFields: map[string]any{"code": row.Code, "name": row.Name, "is_remote": row.IsRemote},
		IPAddress:     ip, UserAgent: ua,
	})
	return row, nil
}

// --- Departments & Hierarchy ---

type CreateDepartmentInput struct {
	ParentID   *uuid.UUID `json:"parent_id"`
	Code       string     `json:"code" validate:"required,min=2,max=32"`
	Name       string     `json:"name" validate:"required,min=2,max=150"`
	CostCenter *string    `json:"cost_center" validate:"omitempty,max=64"`
}

type DepartmentNode struct {
	ID         uuid.UUID         `json:"id"`
	ParentID   *uuid.UUID        `json:"parent_id,omitempty"`
	Code       string            `json:"code"`
	Name       string            `json:"name"`
	CostCenter *string           `json:"cost_center,omitempty"`
	Children   []*DepartmentNode `json:"children"`
}

func (s *Service) ListDepartments(ctx context.Context, tenantID, companyID uuid.UUID) ([]dbgen.ListDepartmentsByCompanyRow, error) {
	return s.queries.ListDepartmentsByCompany(ctx, dbgen.ListDepartmentsByCompanyParams{TenantID: tenantID, CompanyID: companyID})
}

func (s *Service) DepartmentHierarchy(ctx context.Context, tenantID, companyID uuid.UUID) ([]*DepartmentNode, error) {
	rows, err := s.ListDepartments(ctx, tenantID, companyID)
	if err != nil {
		return nil, err
	}
	nodes := make(map[uuid.UUID]*DepartmentNode, len(rows))
	for _, r := range rows {
		var pid *uuid.UUID
		if r.ParentID.Valid {
			u := r.ParentID.UUID
			pid = &u
		}
		var cc *string
		if r.CostCenter.Valid {
			v := r.CostCenter.String
			cc = &v
		}
		nodes[r.ID] = &DepartmentNode{
			ID: r.ID, ParentID: pid, Code: r.Code, Name: r.Name, CostCenter: cc, Children: []*DepartmentNode{},
		}
	}
	var roots []*DepartmentNode
	for _, r := range rows {
		n := nodes[r.ID]
		if n.ParentID != nil {
			if parent, ok := nodes[*n.ParentID]; ok {
				parent.Children = append(parent.Children, n)
				continue
			}
		}
		roots = append(roots, n)
	}
	return roots, nil
}

func (s *Service) CreateDepartment(ctx context.Context, tenantID, companyID, actorID uuid.UUID, in CreateDepartmentInput, ip, ua string) (dbgen.CreateDepartmentRow, error) {
	if in.ParentID != nil {
		if _, err := s.queries.GetDepartmentByID(ctx, dbgen.GetDepartmentByIDParams{
			ID: *in.ParentID, TenantID: tenantID, CompanyID: companyID,
		}); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return dbgen.CreateDepartmentRow{}, ErrCrossCompanyRef
			}
			return dbgen.CreateDepartmentRow{}, err
		}
	}
	row, err := s.queries.CreateDepartment(ctx, dbgen.CreateDepartmentParams{
		TenantID:   tenantID,
		CompanyID:  companyID,
		ParentID:   optUUID(in.ParentID),
		Upper:      strings.TrimSpace(in.Code),
		Name:       strings.TrimSpace(in.Name),
		CostCenter: optText(in.CostCenter),
		CreatedBy:  optUUID(&actorID),
	})
	if err != nil {
		return dbgen.CreateDepartmentRow{}, mapPGErr(err)
	}
	s.audit.Record(ctx, nil, security.AuditEvent{
		TenantID: tenantID, CompanyID: &companyID, ActorUserID: &actorID,
		Action: "org.department.create", EntityType: "department", EntityID: &row.ID,
		ChangedFields: map[string]any{"code": row.Code, "name": row.Name},
		IPAddress:     ip, UserAgent: ua,
	})
	return row, nil
}

// --- Designations, Employment Types, Grades, Job Positions ---

type CreateDesignationInput struct {
	Code        string  `json:"code" validate:"required,min=2,max=32"`
	Name        string  `json:"name" validate:"required,min=2,max=150"`
	Description *string `json:"description"`
}

func (s *Service) ListDesignations(ctx context.Context, tenantID, companyID uuid.UUID) ([]dbgen.ListDesignationsByCompanyRow, error) {
	return s.queries.ListDesignationsByCompany(ctx, dbgen.ListDesignationsByCompanyParams{TenantID: tenantID, CompanyID: companyID})
}

func (s *Service) CreateDesignation(ctx context.Context, tenantID, companyID, actorID uuid.UUID, in CreateDesignationInput, ip, ua string) (dbgen.CreateDesignationRow, error) {
	row, err := s.queries.CreateDesignation(ctx, dbgen.CreateDesignationParams{
		TenantID: tenantID, CompanyID: companyID, Upper: strings.TrimSpace(in.Code),
		Name: strings.TrimSpace(in.Name), Description: optText(in.Description), CreatedBy: optUUID(&actorID),
	})
	if err != nil {
		return dbgen.CreateDesignationRow{}, mapPGErr(err)
	}
	s.audit.Record(ctx, nil, security.AuditEvent{
		TenantID: tenantID, CompanyID: &companyID, ActorUserID: &actorID,
		Action: "org.designation.create", EntityType: "designation", EntityID: &row.ID,
		ChangedFields: map[string]any{"code": row.Code, "name": row.Name}, IPAddress: ip, UserAgent: ua,
	})
	return row, nil
}

type CreateEmploymentTypeInput struct {
	Code        string `json:"code" validate:"required,min=2,max=32"`
	Name        string `json:"name" validate:"required,min=2,max=120"`
	IsFixedTerm bool   `json:"is_fixed_term"`
}

func (s *Service) ListEmploymentTypes(ctx context.Context, tenantID, companyID uuid.UUID) ([]dbgen.ListEmploymentTypesByCompanyRow, error) {
	return s.queries.ListEmploymentTypesByCompany(ctx, dbgen.ListEmploymentTypesByCompanyParams{TenantID: tenantID, CompanyID: companyID})
}

func (s *Service) CreateEmploymentType(ctx context.Context, tenantID, companyID, actorID uuid.UUID, in CreateEmploymentTypeInput) (dbgen.CreateEmploymentTypeRow, error) {
	row, err := s.queries.CreateEmploymentType(ctx, dbgen.CreateEmploymentTypeParams{
		TenantID: tenantID, CompanyID: companyID, Upper: strings.TrimSpace(in.Code),
		Name: strings.TrimSpace(in.Name), IsFixedTerm: in.IsFixedTerm, CreatedBy: optUUID(&actorID),
	})
	if err != nil {
		return dbgen.CreateEmploymentTypeRow{}, mapPGErr(err)
	}
	return row, nil
}

type CreateGradeInput struct {
	Code      string   `json:"code" validate:"required,min=2,max=32"`
	Name      string   `json:"name" validate:"required,min=2,max=120"`
	LevelRank int16    `json:"level_rank" validate:"required,gt=0"`
	MinSalary *float64 `json:"min_salary"`
	MaxSalary *float64 `json:"max_salary"`
}

func (s *Service) ListEmployeeGrades(ctx context.Context, tenantID, companyID uuid.UUID) ([]dbgen.ListEmployeeGradesByCompanyRow, error) {
	return s.queries.ListEmployeeGradesByCompany(ctx, dbgen.ListEmployeeGradesByCompanyParams{TenantID: tenantID, CompanyID: companyID})
}

func (s *Service) CreateEmployeeGrade(ctx context.Context, tenantID, companyID, actorID uuid.UUID, in CreateGradeInput) (dbgen.CreateEmployeeGradeRow, error) {
	row, err := s.queries.CreateEmployeeGrade(ctx, dbgen.CreateEmployeeGradeParams{
		TenantID: tenantID, CompanyID: companyID, Upper: strings.TrimSpace(in.Code),
		Name: strings.TrimSpace(in.Name), LevelRank: in.LevelRank,
		MinSalary: optNumeric(in.MinSalary), MaxSalary: optNumeric(in.MaxSalary), CreatedBy: optUUID(&actorID),
	})
	if err != nil {
		return dbgen.CreateEmployeeGradeRow{}, mapPGErr(err)
	}
	return row, nil
}

type CreateJobPositionInput struct {
	DepartmentID    uuid.UUID  `json:"department_id" validate:"required"`
	DesignationID   uuid.UUID  `json:"designation_id" validate:"required"`
	BranchID        *uuid.UUID `json:"branch_id"`
	GradeID         *uuid.UUID `json:"grade_id"`
	ReportsToPosID  *uuid.UUID `json:"reports_to_pos_id"`
	Code            string     `json:"code" validate:"required,min=2,max=40"`
	Title           string     `json:"title" validate:"required,min=2,max=150"`
	HeadcountBudget int32      `json:"headcount_budget" validate:"omitempty,gt=0"`
}

func (s *Service) ListJobPositions(ctx context.Context, tenantID, companyID uuid.UUID) ([]dbgen.ListJobPositionsByCompanyRow, error) {
	return s.queries.ListJobPositionsByCompany(ctx, dbgen.ListJobPositionsByCompanyParams{TenantID: tenantID, CompanyID: companyID})
}

func (s *Service) CreateJobPosition(ctx context.Context, tenantID, companyID, actorID uuid.UUID, in CreateJobPositionInput, ip, ua string) (dbgen.CreateJobPositionRow, error) {
	hc := in.HeadcountBudget
	if hc <= 0 {
		hc = 1
	}
	row, err := s.queries.CreateJobPosition(ctx, dbgen.CreateJobPositionParams{
		TenantID: tenantID, CompanyID: companyID, DepartmentID: in.DepartmentID,
		DesignationID: in.DesignationID, BranchID: optUUID(in.BranchID),
		GradeID: optUUID(in.GradeID), ReportsToPosID: optUUID(in.ReportsToPosID),
		Upper: strings.TrimSpace(in.Code), Title: strings.TrimSpace(in.Title),
		HeadcountBudget: hc, CreatedBy: optUUID(&actorID),
	})
	if err != nil {
		return dbgen.CreateJobPositionRow{}, mapPGErr(err)
	}
	s.audit.Record(ctx, nil, security.AuditEvent{
		TenantID: tenantID, CompanyID: &companyID, ActorUserID: &actorID,
		Action: "org.job_position.create", EntityType: "job_position", EntityID: &row.ID,
		ChangedFields: map[string]any{"code": row.Code, "title": row.Title}, IPAddress: ip, UserAgent: ua,
	})
	return row, nil
}

// --- Reporting Relationships with Cycle Prevention ---

type CreateReportingInput struct {
	EmployeeID       uuid.UUID `json:"employee_id" validate:"required"`
	ManagerID        uuid.UUID `json:"manager_id" validate:"required"`
	RelationshipType string    `json:"relationship_type" validate:"omitempty,oneof=direct dotted functional"`
	EffectiveFrom    string    `json:"effective_from" validate:"required"`
	EffectiveTo      *string   `json:"effective_to"`
}

// DetectCycle returns true if adding employeeID -> managerID creates a cycle in the active direct-reporting graph.
func DetectCycle(edges map[uuid.UUID]uuid.UUID, employeeID, managerID uuid.UUID) bool {
	if employeeID == managerID {
		return true
	}
	curr := managerID
	visited := map[uuid.UUID]bool{employeeID: true}
	for {
		if visited[curr] {
			return true
		}
		visited[curr] = true
		next, ok := edges[curr]
		if !ok {
			return false
		}
		curr = next
	}
}

func (s *Service) ListReportingRelationships(ctx context.Context, tenantID, companyID uuid.UUID) ([]dbgen.ListReportingRelationshipsByCompanyRow, error) {
	return s.queries.ListReportingRelationshipsByCompany(ctx, dbgen.ListReportingRelationshipsByCompanyParams{TenantID: tenantID, CompanyID: companyID})
}

func (s *Service) AssignReportingRelationship(ctx context.Context, tenantID, companyID, actorID uuid.UUID, in CreateReportingInput, ip, ua string) (dbgen.CreateReportingRelationshipRow, error) {
	if in.EmployeeID == in.ManagerID {
		return dbgen.CreateReportingRelationshipRow{}, ErrReportingCycle
	}
	relType := in.RelationshipType
	if relType == "" {
		relType = "direct"
	}
	effFrom, err := time.Parse("2006-01-02", in.EffectiveFrom)
	if err != nil {
		return dbgen.CreateReportingRelationshipRow{}, fmt.Errorf("%w: effective_from must be YYYY-MM-DD", ErrInvalidInput)
	}
	var effTo pgtype.Date
	if in.EffectiveTo != nil && strings.TrimSpace(*in.EffectiveTo) != "" {
		t, err := time.Parse("2006-01-02", *in.EffectiveTo)
		if err != nil || t.Before(effFrom) {
			return dbgen.CreateReportingRelationshipRow{}, fmt.Errorf("%w: invalid effective_to", ErrInvalidInput)
		}
		effTo = pgtype.Date{Time: t, Valid: true}
	}

	var created dbgen.CreateReportingRelationshipRow
	err = s.tx.WithinTransaction(ctx, func(txCtx context.Context, q *dbgen.Queries) error {
		if relType == "direct" {
			rows, err := q.ListActiveDirectReportingEdges(txCtx, dbgen.ListActiveDirectReportingEdgesParams{
				CompanyID: companyID, EffectiveFrom: pgtype.Date{Time: effFrom, Valid: true},
			})
			if err != nil {
				return err
			}
			edges := make(map[uuid.UUID]uuid.UUID, len(rows))
			for _, e := range rows {
				if e.EmployeeID != in.EmployeeID {
					edges[e.EmployeeID] = e.ManagerID
				}
			}
			if DetectCycle(edges, in.EmployeeID, in.ManagerID) {
				return ErrReportingCycle
			}
			if err := q.CloseActiveDirectReporting(txCtx, dbgen.CloseActiveDirectReportingParams{
				CompanyID: companyID, EmployeeID: in.EmployeeID,
				Column3: pgtype.Date{Time: effFrom, Valid: true}, UpdatedBy: optUUID(&actorID),
			}); err != nil {
				return err
			}
		}
		created, err = q.CreateReportingRelationship(txCtx, dbgen.CreateReportingRelationshipParams{
			TenantID: tenantID, CompanyID: companyID, EmployeeID: in.EmployeeID, ManagerID: in.ManagerID,
			RelationshipType: relType, EffectiveFrom: pgtype.Date{Time: effFrom, Valid: true},
			EffectiveTo: effTo, CreatedBy: optUUID(&actorID),
		})
		return mapPGErr(err)
	})
	if err != nil {
		return dbgen.CreateReportingRelationshipRow{}, err
	}
	s.audit.Record(ctx, nil, security.AuditEvent{
		TenantID: tenantID, CompanyID: &companyID, ActorUserID: &actorID,
		Action: "org.reporting.assign", EntityType: "reporting_relationship", EntityID: &created.ID,
		ChangedFields: map[string]any{"employee_id": in.EmployeeID, "manager_id": in.ManagerID, "type": relType},
		IPAddress:     ip, UserAgent: ua,
	})
	return created, nil
}

// --- Helpers ---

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

func optInt4(v *int32) pgtype.Int4 {
	if v == nil {
		return pgtype.Int4{}
	}
	return pgtype.Int4{Int32: *v, Valid: true}
}

func optNumeric(v *float64) pgtype.Numeric {
	if v == nil {
		return pgtype.Numeric{}
	}
	var n pgtype.Numeric
	_ = n.Scan(fmt.Sprintf("%.6f", *v))
	return n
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
		case "23503":
			return fmt.Errorf("%w: %s", ErrCrossCompanyRef, pgErr.ConstraintName)
		case "23514":
			return fmt.Errorf("%w: %s", ErrInvalidInput, pgErr.ConstraintName)
		}
	}
	return err
}
