package organization

import (
	"errors"
	"net/http"

	"github.com/danday-git/hris-platform/internal/infrastructure/database"
	"github.com/danday-git/hris-platform/internal/modules/iam"
	"github.com/danday-git/hris-platform/internal/modules/iam/security"
	httptransport "github.com/danday-git/hris-platform/internal/transport/http"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

const (
	PermOrgRead  = "org:read"
	PermOrgWrite = "org:write"
)

type Module struct {
	Service *Service
	iamMW   *iam.Middleware
}

func NewModule(pg *database.Postgres, audit *security.AuditLogger, iamMW *iam.Middleware) *Module {
	return &Module{
		Service: NewService(pg, audit),
		iamMW:   iamMW,
	}
}

func (m *Module) RegisterRoutes(v1 chi.Router) {
	v1.Group(func(r chi.Router) {
		r.Use(m.iamMW.Authenticate)

		r.With(m.iamMW.RequirePermission(PermOrgRead)).Get("/companies", m.listCompanies)
		r.With(m.iamMW.RequirePermission(PermOrgWrite)).Post("/companies", m.createCompany)

		r.With(m.iamMW.RequirePermission(PermOrgRead)).Get("/branches", m.listBranches)
		r.With(m.iamMW.RequirePermission(PermOrgWrite)).Post("/branches", m.createBranch)

		r.With(m.iamMW.RequirePermission(PermOrgRead)).Get("/work-locations", m.listWorkLocations)
		r.With(m.iamMW.RequirePermission(PermOrgWrite)).Post("/work-locations", m.createWorkLocation)

		r.With(m.iamMW.RequirePermission(PermOrgRead)).Get("/departments", m.listDepartments)
		r.With(m.iamMW.RequirePermission(PermOrgRead)).Get("/departments/hierarchy", m.departmentHierarchy)
		r.With(m.iamMW.RequirePermission(PermOrgWrite)).Post("/departments", m.createDepartment)

		r.With(m.iamMW.RequirePermission(PermOrgRead)).Get("/designations", m.listDesignations)
		r.With(m.iamMW.RequirePermission(PermOrgWrite)).Post("/designations", m.createDesignation)

		r.With(m.iamMW.RequirePermission(PermOrgRead)).Get("/employment-types", m.listEmploymentTypes)
		r.With(m.iamMW.RequirePermission(PermOrgWrite)).Post("/employment-types", m.createEmploymentType)

		r.With(m.iamMW.RequirePermission(PermOrgRead)).Get("/grades", m.listGrades)
		r.With(m.iamMW.RequirePermission(PermOrgWrite)).Post("/grades", m.createGrade)

		r.With(m.iamMW.RequirePermission(PermOrgRead)).Get("/positions", m.listPositions)
		r.With(m.iamMW.RequirePermission(PermOrgWrite)).Post("/positions", m.createPosition)

		r.With(m.iamMW.RequirePermission(PermOrgRead)).Get("/reporting-relationships", m.listReporting)
		r.With(m.iamMW.RequirePermission(PermOrgWrite)).Post("/reporting-relationships", m.createReporting)
	})
}

func requireCompanyScope(w http.ResponseWriter, r *http.Request) (*iam.Principal, uuid.UUID, bool) {
	p, ok := iam.PrincipalFromContext(r.Context())
	if !ok {
		httptransport.WriteError(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication required.", nil)
		return nil, uuid.Nil, false
	}
	cid, ok := iam.CompanyIDFromContext(r.Context())
	if !ok {
		httptransport.WriteError(w, r, http.StatusBadRequest, "COMPANY_REQUIRED", "X-Company-ID header is required.", nil)
		return nil, uuid.Nil, false
	}
	return p, *cid, true
}

func (m *Module) listCompanies(w http.ResponseWriter, r *http.Request) {
	p, _ := iam.PrincipalFromContext(r.Context())
	items, err := m.Service.ListCompanies(r.Context(), p.TenantID)
	if err != nil {
		writeOrgErr(w, r, err)
		return
	}
	httptransport.WriteJSON(w, r, http.StatusOK, items, nil)
}

func (m *Module) createCompany(w http.ResponseWriter, r *http.Request) {
	p, _ := iam.PrincipalFromContext(r.Context())
	var in CreateCompanyInput
	if !decodeReq(w, r, &in) {
		return
	}
	row, err := m.Service.CreateCompany(r.Context(), p.TenantID, p.UserID, in, r.RemoteAddr, r.UserAgent())
	if err != nil {
		writeOrgErr(w, r, err)
		return
	}
	httptransport.WriteJSON(w, r, http.StatusCreated, row, nil)
}

func (m *Module) listBranches(w http.ResponseWriter, r *http.Request) {
	p, cid, ok := requireCompanyScope(w, r)
	if !ok {
		return
	}
	items, err := m.Service.ListBranches(r.Context(), p.TenantID, cid)
	if err != nil {
		writeOrgErr(w, r, err)
		return
	}
	httptransport.WriteJSON(w, r, http.StatusOK, items, nil)
}

func (m *Module) createBranch(w http.ResponseWriter, r *http.Request) {
	p, cid, ok := requireCompanyScope(w, r)
	if !ok {
		return
	}
	var in CreateBranchInput
	if !decodeReq(w, r, &in) {
		return
	}
	row, err := m.Service.CreateBranch(r.Context(), p.TenantID, cid, p.UserID, in, r.RemoteAddr, r.UserAgent())
	if err != nil {
		writeOrgErr(w, r, err)
		return
	}
	httptransport.WriteJSON(w, r, http.StatusCreated, row, nil)
}

func (m *Module) listWorkLocations(w http.ResponseWriter, r *http.Request) {
	p, cid, ok := requireCompanyScope(w, r)
	if !ok {
		return
	}
	items, err := m.Service.ListWorkLocations(r.Context(), p.TenantID, cid)
	if err != nil {
		writeOrgErr(w, r, err)
		return
	}
	httptransport.WriteJSON(w, r, http.StatusOK, items, nil)
}

func (m *Module) createWorkLocation(w http.ResponseWriter, r *http.Request) {
	p, cid, ok := requireCompanyScope(w, r)
	if !ok {
		return
	}
	var in CreateWorkLocationInput
	if !decodeReq(w, r, &in) {
		return
	}
	row, err := m.Service.CreateWorkLocation(r.Context(), p.TenantID, cid, p.UserID, in, r.RemoteAddr, r.UserAgent())
	if err != nil {
		writeOrgErr(w, r, err)
		return
	}
	httptransport.WriteJSON(w, r, http.StatusCreated, row, nil)
}

func (m *Module) listDepartments(w http.ResponseWriter, r *http.Request) {
	p, cid, ok := requireCompanyScope(w, r)
	if !ok {
		return
	}
	items, err := m.Service.ListDepartments(r.Context(), p.TenantID, cid)
	if err != nil {
		writeOrgErr(w, r, err)
		return
	}
	httptransport.WriteJSON(w, r, http.StatusOK, items, nil)
}

func (m *Module) departmentHierarchy(w http.ResponseWriter, r *http.Request) {
	p, cid, ok := requireCompanyScope(w, r)
	if !ok {
		return
	}
	tree, err := m.Service.DepartmentHierarchy(r.Context(), p.TenantID, cid)
	if err != nil {
		writeOrgErr(w, r, err)
		return
	}
	httptransport.WriteJSON(w, r, http.StatusOK, tree, nil)
}

func (m *Module) createDepartment(w http.ResponseWriter, r *http.Request) {
	p, cid, ok := requireCompanyScope(w, r)
	if !ok {
		return
	}
	var in CreateDepartmentInput
	if !decodeReq(w, r, &in) {
		return
	}
	row, err := m.Service.CreateDepartment(r.Context(), p.TenantID, cid, p.UserID, in, r.RemoteAddr, r.UserAgent())
	if err != nil {
		writeOrgErr(w, r, err)
		return
	}
	httptransport.WriteJSON(w, r, http.StatusCreated, row, nil)
}

func (m *Module) listDesignations(w http.ResponseWriter, r *http.Request) {
	p, cid, ok := requireCompanyScope(w, r)
	if !ok {
		return
	}
	items, err := m.Service.ListDesignations(r.Context(), p.TenantID, cid)
	if err != nil {
		writeOrgErr(w, r, err)
		return
	}
	httptransport.WriteJSON(w, r, http.StatusOK, items, nil)
}

func (m *Module) createDesignation(w http.ResponseWriter, r *http.Request) {
	p, cid, ok := requireCompanyScope(w, r)
	if !ok {
		return
	}
	var in CreateDesignationInput
	if !decodeReq(w, r, &in) {
		return
	}
	row, err := m.Service.CreateDesignation(r.Context(), p.TenantID, cid, p.UserID, in, r.RemoteAddr, r.UserAgent())
	if err != nil {
		writeOrgErr(w, r, err)
		return
	}
	httptransport.WriteJSON(w, r, http.StatusCreated, row, nil)
}

func (m *Module) listEmploymentTypes(w http.ResponseWriter, r *http.Request) {
	p, cid, ok := requireCompanyScope(w, r)
	if !ok {
		return
	}
	items, err := m.Service.ListEmploymentTypes(r.Context(), p.TenantID, cid)
	if err != nil {
		writeOrgErr(w, r, err)
		return
	}
	httptransport.WriteJSON(w, r, http.StatusOK, items, nil)
}

func (m *Module) createEmploymentType(w http.ResponseWriter, r *http.Request) {
	p, cid, ok := requireCompanyScope(w, r)
	if !ok {
		return
	}
	var in CreateEmploymentTypeInput
	if !decodeReq(w, r, &in) {
		return
	}
	row, err := m.Service.CreateEmploymentType(r.Context(), p.TenantID, cid, p.UserID, in)
	if err != nil {
		writeOrgErr(w, r, err)
		return
	}
	httptransport.WriteJSON(w, r, http.StatusCreated, row, nil)
}

func (m *Module) listGrades(w http.ResponseWriter, r *http.Request) {
	p, cid, ok := requireCompanyScope(w, r)
	if !ok {
		return
	}
	items, err := m.Service.ListEmployeeGrades(r.Context(), p.TenantID, cid)
	if err != nil {
		writeOrgErr(w, r, err)
		return
	}
	httptransport.WriteJSON(w, r, http.StatusOK, items, nil)
}

func (m *Module) createGrade(w http.ResponseWriter, r *http.Request) {
	p, cid, ok := requireCompanyScope(w, r)
	if !ok {
		return
	}
	var in CreateGradeInput
	if !decodeReq(w, r, &in) {
		return
	}
	row, err := m.Service.CreateEmployeeGrade(r.Context(), p.TenantID, cid, p.UserID, in)
	if err != nil {
		writeOrgErr(w, r, err)
		return
	}
	httptransport.WriteJSON(w, r, http.StatusCreated, row, nil)
}

func (m *Module) listPositions(w http.ResponseWriter, r *http.Request) {
	p, cid, ok := requireCompanyScope(w, r)
	if !ok {
		return
	}
	items, err := m.Service.ListJobPositions(r.Context(), p.TenantID, cid)
	if err != nil {
		writeOrgErr(w, r, err)
		return
	}
	httptransport.WriteJSON(w, r, http.StatusOK, items, nil)
}

func (m *Module) createPosition(w http.ResponseWriter, r *http.Request) {
	p, cid, ok := requireCompanyScope(w, r)
	if !ok {
		return
	}
	var in CreateJobPositionInput
	if !decodeReq(w, r, &in) {
		return
	}
	row, err := m.Service.CreateJobPosition(r.Context(), p.TenantID, cid, p.UserID, in, r.RemoteAddr, r.UserAgent())
	if err != nil {
		writeOrgErr(w, r, err)
		return
	}
	httptransport.WriteJSON(w, r, http.StatusCreated, row, nil)
}

func (m *Module) listReporting(w http.ResponseWriter, r *http.Request) {
	p, cid, ok := requireCompanyScope(w, r)
	if !ok {
		return
	}
	items, err := m.Service.ListReportingRelationships(r.Context(), p.TenantID, cid)
	if err != nil {
		writeOrgErr(w, r, err)
		return
	}
	httptransport.WriteJSON(w, r, http.StatusOK, items, nil)
}

func (m *Module) createReporting(w http.ResponseWriter, r *http.Request) {
	p, cid, ok := requireCompanyScope(w, r)
	if !ok {
		return
	}
	var in CreateReportingInput
	if !decodeReq(w, r, &in) {
		return
	}
	row, err := m.Service.AssignReportingRelationship(r.Context(), p.TenantID, cid, p.UserID, in, r.RemoteAddr, r.UserAgent())
	if err != nil {
		writeOrgErr(w, r, err)
		return
	}
	httptransport.WriteJSON(w, r, http.StatusCreated, row, nil)
}

var orgValidator = httptransport.NewValidator()

func decodeReq(w http.ResponseWriter, r *http.Request, dst any) bool {
	if errs, err := orgValidator.DecodeAndValidate(w, r, 1<<20, dst); err != nil {
		httptransport.WriteError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", err.Error(), errs)
		return false
	}
	return true
}

func writeOrgErr(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, ErrNotFound):
		httptransport.WriteError(w, r, http.StatusNotFound, "NOT_FOUND", err.Error(), nil)
	case errors.Is(err, ErrConflict):
		httptransport.WriteError(w, r, http.StatusConflict, "CONFLICT", err.Error(), nil)
	case errors.Is(err, ErrReportingCycle):
		httptransport.WriteError(w, r, http.StatusUnprocessableEntity, "REPORTING_CYCLE", err.Error(), nil)
	case errors.Is(err, ErrCrossCompanyRef), errors.Is(err, ErrInvalidInput):
		httptransport.WriteError(w, r, http.StatusBadRequest, "INVALID_INPUT", err.Error(), nil)
	default:
		httptransport.WriteError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "An unexpected error occurred.", nil)
	}
}
