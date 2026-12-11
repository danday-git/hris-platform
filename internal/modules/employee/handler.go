package employee

import (
	"errors"
	"net/http"
	"strings"

	"github.com/danday-git/hris-platform/internal/infrastructure/database"
	"github.com/danday-git/hris-platform/internal/infrastructure/storage"
	"github.com/danday-git/hris-platform/internal/modules/iam"
	"github.com/danday-git/hris-platform/internal/modules/iam/security"
	httptransport "github.com/danday-git/hris-platform/internal/transport/http"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

type Module struct {
	Service *Service
	iamMW   *iam.Middleware
}

func NewModule(pg *database.Postgres, authz *iam.AuthzService, audit *security.AuditLogger, objStorage storage.ObjectStorage, iamMW *iam.Middleware) *Module {
	return &Module{
		Service: NewService(pg, authz, audit, objStorage),
		iamMW:   iamMW,
	}
}

func (m *Module) RegisterRoutes(v1 chi.Router) {
	v1.Group(func(r chi.Router) {
		r.Use(m.iamMW.Authenticate)

		r.With(m.iamMW.RequirePermission(PermEmpRead)).Get("/employees", m.listEmployees)
		r.With(m.iamMW.RequirePermission(PermEmpWrite)).Post("/employees", m.createEmployee)
		r.With(m.iamMW.RequirePermission(PermEmpWrite)).Post("/employees/import", m.importCSV)
		r.With(m.iamMW.RequirePermission(PermEmpRead)).Get("/employees/export", m.exportEmployees)

		r.With(m.iamMW.RequirePermission(PermEmpRead)).Get("/employees/{id}", m.getEmployee)
		r.With(m.iamMW.RequirePermission(PermEmpWrite)).Put("/employees/{id}", m.updateProfile)
		r.With(m.iamMW.RequirePermission(PermEmpWrite)).Post("/employees/{id}/lifecycle", m.executeLifecycle)
		r.With(m.iamMW.RequirePermission(PermEmpRead)).Get("/employees/{id}/history", m.getHistory)

		r.With(m.iamMW.RequirePermission(PermEmpRead)).Get("/employees/{id}/documents", m.listDocuments)
		r.With(m.iamMW.RequirePermission(PermEmpWrite)).Post("/employees/{id}/documents", m.createDocument)

		r.With(m.iamMW.RequirePermission(PermEmpWrite)).Post("/employees/{id}/addresses", m.createAddress)
		r.With(m.iamMW.RequirePermission(PermEmpWrite)).Post("/employees/{id}/emergency-contacts", m.createEmergencyContact)
		r.With(m.iamMW.RequirePermission(PermEmpWrite)).Post("/employees/{id}/dependents", m.createDependent)
		r.With(m.iamMW.RequirePermission(PermEmpWrite)).Post("/employees/{id}/educations", m.createEducation)
		r.With(m.iamMW.RequirePermission(PermEmpWrite)).Post("/employees/{id}/experiences", m.createExperience)
	})
}

func requireCompany(w http.ResponseWriter, r *http.Request) (*iam.Principal, uuid.UUID, bool) {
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

func parseUUIDParam(w http.ResponseWriter, r *http.Request, name string) (uuid.UUID, bool) {
	id, err := uuid.Parse(chi.URLParam(r, name))
	if err != nil {
		httptransport.WriteError(w, r, http.StatusBadRequest, "INVALID_ID", "Invalid UUID path parameter.", nil)
		return uuid.Nil, false
	}
	return id, true
}

var empValidator = httptransport.NewValidator()

func decodeEmpReq(w http.ResponseWriter, r *http.Request, dst any) bool {
	if errs, err := empValidator.DecodeAndValidate(w, r, 1<<20, dst); err != nil {
		httptransport.WriteError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", err.Error(), errs)
		return false
	}
	return true
}

func (m *Module) listEmployees(w http.ResponseWriter, r *http.Request) {
	p, cid, ok := requireCompany(w, r)
	if !ok {
		return
	}
	lq := httptransport.ParseListQuery(r, "employee_number", []string{"employee_number", "first_name", "hire_date"}, []string{"status", "department_id", "branch_id"})
	f := ListFilter{Limit: int32(lq.PerPage), Offset: int32(lq.Offset)}
	if s := strings.TrimSpace(r.URL.Query().Get("status")); s != "" {
		f.Status = &s
	}
	if s := strings.TrimSpace(r.URL.Query().Get("search")); s != "" {
		f.Search = &s
	}
	if s := strings.TrimSpace(r.URL.Query().Get("department_id")); s != "" {
		if id, err := uuid.Parse(s); err == nil {
			f.DepartmentID = &id
		}
	}
	if s := strings.TrimSpace(r.URL.Query().Get("branch_id")); s != "" {
		if id, err := uuid.Parse(s); err == nil {
			f.BranchID = &id
		}
	}
	items, total, err := m.Service.ListEmployees(r.Context(), p, cid, f)
	if err != nil {
		writeEmpErr(w, r, err)
		return
	}
	totalPages := (total + int64(lq.PerPage) - 1) / int64(lq.PerPage)
	httptransport.WriteJSON(w, r, http.StatusOK, items, &httptransport.Meta{
		Page: lq.Page, PerPage: lq.PerPage, Total: total, TotalPages: totalPages, Sort: lq.Sort, Order: lq.Order,
	})
}

func (m *Module) createEmployee(w http.ResponseWriter, r *http.Request) {
	p, cid, ok := requireCompany(w, r)
	if !ok {
		return
	}
	var in CreateEmployeeInput
	if !decodeEmpReq(w, r, &in) {
		return
	}
	emp, err := m.Service.CreateEmployee(r.Context(), p.TenantID, cid, p.UserID, in, r.RemoteAddr, r.UserAgent())
	if err != nil {
		writeEmpErr(w, r, err)
		return
	}
	httptransport.WriteJSON(w, r, http.StatusCreated, emp, nil)
}

func (m *Module) getEmployee(w http.ResponseWriter, r *http.Request) {
	p, cid, ok := requireCompany(w, r)
	if !ok {
		return
	}
	empID, ok := parseUUIDParam(w, r, "id")
	if !ok {
		return
	}
	emp, err := m.Service.GetEmployee(r.Context(), p, cid, empID)
	if err != nil {
		writeEmpErr(w, r, err)
		return
	}
	httptransport.WriteJSON(w, r, http.StatusOK, emp, nil)
}

func (m *Module) updateProfile(w http.ResponseWriter, r *http.Request) {
	p, cid, ok := requireCompany(w, r)
	if !ok {
		return
	}
	empID, ok := parseUUIDParam(w, r, "id")
	if !ok {
		return
	}
	var in UpdateEmployeeProfileInput
	if !decodeEmpReq(w, r, &in) {
		return
	}
	emp, err := m.Service.UpdateProfile(r.Context(), p.TenantID, cid, empID, p.UserID, in, r.RemoteAddr, r.UserAgent())
	if err != nil {
		writeEmpErr(w, r, err)
		return
	}
	httptransport.WriteJSON(w, r, http.StatusOK, emp, nil)
}

func (m *Module) executeLifecycle(w http.ResponseWriter, r *http.Request) {
	p, cid, ok := requireCompany(w, r)
	if !ok {
		return
	}
	empID, ok := parseUUIDParam(w, r, "id")
	if !ok {
		return
	}
	var in LifecycleActionInput
	if !decodeEmpReq(w, r, &in) {
		return
	}
	emp, err := m.Service.ExecuteLifecycle(r.Context(), p.TenantID, cid, empID, p.UserID, in, r.RemoteAddr, r.UserAgent())
	if err != nil {
		writeEmpErr(w, r, err)
		return
	}
	httptransport.WriteJSON(w, r, http.StatusOK, emp, nil)
}

func (m *Module) getHistory(w http.ResponseWriter, r *http.Request) {
	p, cid, ok := requireCompany(w, r)
	if !ok {
		return
	}
	empID, ok := parseUUIDParam(w, r, "id")
	if !ok {
		return
	}
	hist, err := m.Service.GetEmployeeHistory(r.Context(), p.TenantID, cid, empID)
	if err != nil {
		writeEmpErr(w, r, err)
		return
	}
	httptransport.WriteJSON(w, r, http.StatusOK, hist, nil)
}

func (m *Module) listDocuments(w http.ResponseWriter, r *http.Request) {
	p, cid, ok := requireCompany(w, r)
	if !ok {
		return
	}
	empID, ok := parseUUIDParam(w, r, "id")
	if !ok {
		return
	}
	docs, err := m.Service.ListDocuments(r.Context(), p.TenantID, cid, empID)
	if err != nil {
		writeEmpErr(w, r, err)
		return
	}
	httptransport.WriteJSON(w, r, http.StatusOK, docs, nil)
}

func (m *Module) createDocument(w http.ResponseWriter, r *http.Request) {
	p, cid, ok := requireCompany(w, r)
	if !ok {
		return
	}
	empID, ok := parseUUIDParam(w, r, "id")
	if !ok {
		return
	}
	var in CreateDocumentInput
	if !decodeEmpReq(w, r, &in) {
		return
	}
	doc, err := m.Service.CreateDocument(r.Context(), p.TenantID, cid, empID, p.UserID, in, r.RemoteAddr, r.UserAgent())
	if err != nil {
		writeEmpErr(w, r, err)
		return
	}
	httptransport.WriteJSON(w, r, http.StatusCreated, doc, nil)
}

func (m *Module) createAddress(w http.ResponseWriter, r *http.Request) {
	p, cid, ok := requireCompany(w, r)
	if !ok {
		return
	}
	empID, ok := parseUUIDParam(w, r, "id")
	if !ok {
		return
	}
	var in CreateAddressInput
	if !decodeEmpReq(w, r, &in) {
		return
	}
	row, err := m.Service.CreateAddress(r.Context(), p.TenantID, cid, empID, in)
	if err != nil {
		writeEmpErr(w, r, err)
		return
	}
	httptransport.WriteJSON(w, r, http.StatusCreated, row, nil)
}

func (m *Module) createEmergencyContact(w http.ResponseWriter, r *http.Request) {
	p, cid, ok := requireCompany(w, r)
	if !ok {
		return
	}
	empID, ok := parseUUIDParam(w, r, "id")
	if !ok {
		return
	}
	var in CreateEmergencyContactInput
	if !decodeEmpReq(w, r, &in) {
		return
	}
	row, err := m.Service.CreateEmergencyContact(r.Context(), p.TenantID, cid, empID, in)
	if err != nil {
		writeEmpErr(w, r, err)
		return
	}
	httptransport.WriteJSON(w, r, http.StatusCreated, row, nil)
}

func (m *Module) createDependent(w http.ResponseWriter, r *http.Request) {
	p, cid, ok := requireCompany(w, r)
	if !ok {
		return
	}
	empID, ok := parseUUIDParam(w, r, "id")
	if !ok {
		return
	}
	var in CreateDependentInput
	if !decodeEmpReq(w, r, &in) {
		return
	}
	row, err := m.Service.CreateDependent(r.Context(), p.TenantID, cid, empID, in)
	if err != nil {
		writeEmpErr(w, r, err)
		return
	}
	httptransport.WriteJSON(w, r, http.StatusCreated, row, nil)
}

func (m *Module) createEducation(w http.ResponseWriter, r *http.Request) {
	p, cid, ok := requireCompany(w, r)
	if !ok {
		return
	}
	empID, ok := parseUUIDParam(w, r, "id")
	if !ok {
		return
	}
	var in CreateEducationInput
	if !decodeEmpReq(w, r, &in) {
		return
	}
	row, err := m.Service.CreateEducation(r.Context(), p.TenantID, cid, empID, in)
	if err != nil {
		writeEmpErr(w, r, err)
		return
	}
	httptransport.WriteJSON(w, r, http.StatusCreated, row, nil)
}

func (m *Module) createExperience(w http.ResponseWriter, r *http.Request) {
	p, cid, ok := requireCompany(w, r)
	if !ok {
		return
	}
	empID, ok := parseUUIDParam(w, r, "id")
	if !ok {
		return
	}
	var in CreateExperienceInput
	if !decodeEmpReq(w, r, &in) {
		return
	}
	row, err := m.Service.CreateExperience(r.Context(), p.TenantID, cid, empID, in)
	if err != nil {
		writeEmpErr(w, r, err)
		return
	}
	httptransport.WriteJSON(w, r, http.StatusCreated, row, nil)
}

func (m *Module) importCSV(w http.ResponseWriter, r *http.Request) {
	p, cid, ok := requireCompany(w, r)
	if !ok {
		return
	}
	res, err := m.Service.BulkImportCSV(r.Context(), p.TenantID, cid, p.UserID, r.Body, r.RemoteAddr, r.UserAgent())
	if err != nil {
		writeEmpErr(w, r, err)
		return
	}
	httptransport.WriteJSON(w, r, http.StatusOK, res, nil)
}

func (m *Module) exportEmployees(w http.ResponseWriter, r *http.Request) {
	p, cid, ok := requireCompany(w, r)
	if !ok {
		return
	}
	format := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("format")))
	if format == "xlsx" || format == "excel" {
		data, err := m.Service.ExportExcel(r.Context(), p, cid)
		if err != nil {
			writeEmpErr(w, r, err)
			return
		}
		w.Header().Set("Content-Type", "application/vnd.openxmlformats-officedocument.spreadsheetml.sheet")
		w.Header().Set("Content-Disposition", `attachment; filename="employees.xlsx"`)
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write(data)
		return
	}
	data, err := m.Service.ExportCSV(r.Context(), p, cid)
	if err != nil {
		writeEmpErr(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "text/csv; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="employees.csv"`)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func writeEmpErr(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, ErrNotFound):
		httptransport.WriteError(w, r, http.StatusNotFound, "NOT_FOUND", err.Error(), nil)
	case errors.Is(err, ErrConflict):
		httptransport.WriteError(w, r, http.StatusConflict, "CONFLICT", err.Error(), nil)
	case errors.Is(err, ErrInvalidTransition):
		httptransport.WriteError(w, r, http.StatusUnprocessableEntity, "INVALID_TRANSITION", err.Error(), nil)
	case errors.Is(err, ErrInvalidInput):
		httptransport.WriteError(w, r, http.StatusBadRequest, "INVALID_INPUT", err.Error(), nil)
	default:
		httptransport.WriteError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "An unexpected error occurred.", nil)
	}
}
