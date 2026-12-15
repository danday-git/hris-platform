package payroll

import (
	"errors"
	"net/http"
	"strings"

	dbgen "github.com/danday-git/hris-platform/internal/db/gen"
	"github.com/danday-git/hris-platform/internal/infrastructure/database"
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

func NewModule(pg *database.Postgres, audit *security.AuditLogger, iamMW *iam.Middleware) *Module {
	return &Module{
		Service: NewService(pg, audit),
		iamMW:   iamMW,
	}
}

func (m *Module) RegisterRoutes(v1 chi.Router) {
	v1.Group(func(r chi.Router) {
		r.Use(m.iamMW.Authenticate)

		r.With(m.iamMW.RequirePermission(PermPayrollWrite)).Post("/payroll/components", m.createComponent)
		r.With(m.iamMW.RequirePermission(PermPayrollWrite)).Post("/payroll/structures", m.createStructure)
		for _, name := range []string{"components", "structures", "assignments", "adjustments", "tax-configs", "bpjs-configs"} {
			r.With(m.iamMW.RequirePermission(PermPayrollRead)).Get("/payroll/"+name, m.listSetup(name))
		}
		r.With(m.iamMW.RequirePermission(PermPayrollWrite)).Post("/payroll/assignments", m.createAssignment)
		r.With(m.iamMW.RequirePermission(PermPayrollWrite)).Post("/payroll/tax-configs", m.createTaxConfig)
		r.With(m.iamMW.RequirePermission(PermPayrollWrite)).Post("/payroll/bpjs-configs", m.createBPJSConfig)
		r.With(m.iamMW.RequirePermission(PermPayrollWrite)).Post("/payroll/adjustments", m.createAdjustment)

		r.With(m.iamMW.RequirePermission(PermPayrollRead)).Get("/payroll/periods", m.listPeriods)
		r.With(m.iamMW.RequirePermission(PermPayrollWrite)).Post("/payroll/periods", m.createPeriod)

		r.With(m.iamMW.RequirePermission(PermPayrollWrite)).Post("/payroll/runs", m.createRun)
		r.With(m.iamMW.RequirePermission(PermPayrollRead)).Get("/payroll/runs", m.listRuns)
		r.With(m.iamMW.RequirePermission(PermPayrollRead)).Get("/payroll/runs/{id}", m.getRun)
		r.With(m.iamMW.RequirePermission(PermPayrollWrite)).Post("/payroll/runs/{id}/calculate", m.calculateRun)
		r.With(m.iamMW.RequirePermission(PermPayrollWrite)).Post("/payroll/runs/{id}/submit", m.submitRun)
		r.With(m.iamMW.RequirePermission(PermPayrollApprove)).Post("/payroll/runs/{id}/approve", m.approveRun)
		r.With(m.iamMW.RequirePermission(PermPayrollFinalize)).Post("/payroll/runs/{id}/finalize", m.finalizeRun)

		r.With(m.iamMW.EmployeePermission(PermPayrollRead, "")).Get("/payroll/slips", m.listSlips)
		r.With(m.iamMW.EmployeePermission(PermPayrollRead, "slip")).Get("/payroll/slips/{id}", m.getSlip)
	})
}

var payValidator = httptransport.NewValidator()

func (m *Module) listSetup(name string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		p, cid, ok := requireCompany(w, r)
		if !ok {
			return
		}
		lq := httptransport.ParseListQuery(r, "", nil, nil)
		limit, offset := int32(lq.PerPage), int32(lq.Offset)
		q, ctx := m.Service.queries, r.Context()
		var items any
		var err error
		switch name {
		case "components":
			items, err = q.ListSalaryComponents(ctx, dbgen.ListSalaryComponentsParams{TenantID: p.TenantID, CompanyID: cid})
		case "structures":
			items, err = q.ListSalaryStructures(ctx, dbgen.ListSalaryStructuresParams{TenantID: p.TenantID, CompanyID: cid})
		case "assignments":
			items, err = q.ListPayrollAssignments(ctx, dbgen.ListPayrollAssignmentsParams{TenantID: p.TenantID, CompanyID: cid, Limit: limit, Offset: offset})
		case "adjustments":
			items, err = q.ListPayrollAdjustments(ctx, dbgen.ListPayrollAdjustmentsParams{TenantID: p.TenantID, CompanyID: cid, Limit: limit, Offset: offset})
		case "tax-configs":
			items, err = q.ListTaxRules(ctx, dbgen.ListTaxRulesParams{TenantID: p.TenantID, CompanyID: uuid.NullUUID{UUID: cid, Valid: true}, Limit: limit, Offset: offset})
		case "bpjs-configs":
			items, err = q.ListBPJSRules(ctx, dbgen.ListBPJSRulesParams{TenantID: p.TenantID, CompanyID: uuid.NullUUID{UUID: cid, Valid: true}, Limit: limit, Offset: offset})
		}
		if err != nil {
			writePayErr(w, r, err)
			return
		}
		httptransport.WriteJSON(w, r, http.StatusOK, items, nil)
	}
}

func decodePayReq(w http.ResponseWriter, r *http.Request, dst any) bool {
	if errs, err := payValidator.DecodeAndValidate(w, r, 1<<20, dst); err != nil {
		httptransport.WriteError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", err.Error(), errs)
		return false
	}
	return true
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

func (m *Module) createComponent(w http.ResponseWriter, r *http.Request) {
	p, cid, ok := requireCompany(w, r)
	if !ok {
		return
	}
	var in CreateComponentInput
	if !decodePayReq(w, r, &in) {
		return
	}
	row, err := m.Service.CreateComponent(r.Context(), p.TenantID, cid, in)
	if err != nil {
		writePayErr(w, r, err)
		return
	}
	httptransport.WriteJSON(w, r, http.StatusCreated, row, nil)
}

func (m *Module) createStructure(w http.ResponseWriter, r *http.Request) {
	p, cid, ok := requireCompany(w, r)
	if !ok {
		return
	}
	var in CreateStructureInput
	if !decodePayReq(w, r, &in) {
		return
	}
	row, err := m.Service.CreateStructure(r.Context(), p.TenantID, cid, p.UserID, in)
	if err != nil {
		writePayErr(w, r, err)
		return
	}
	httptransport.WriteJSON(w, r, http.StatusCreated, row, nil)
}

func (m *Module) createAssignment(w http.ResponseWriter, r *http.Request) {
	p, cid, ok := requireCompany(w, r)
	if !ok {
		return
	}
	var in CreateAssignmentInput
	if !decodePayReq(w, r, &in) {
		return
	}
	row, err := m.Service.CreateAssignment(r.Context(), p.TenantID, cid, p.UserID, in)
	if err != nil {
		writePayErr(w, r, err)
		return
	}
	httptransport.WriteJSON(w, r, http.StatusCreated, row, nil)
}

func (m *Module) createTaxConfig(w http.ResponseWriter, r *http.Request) {
	p, cid, ok := requireCompany(w, r)
	if !ok {
		return
	}
	var in CreateTaxConfigInput
	if !decodePayReq(w, r, &in) {
		return
	}
	row, err := m.Service.CreateTaxConfig(r.Context(), p.TenantID, cid, in)
	if err != nil {
		writePayErr(w, r, err)
		return
	}
	httptransport.WriteJSON(w, r, http.StatusCreated, row, nil)
}

func (m *Module) createBPJSConfig(w http.ResponseWriter, r *http.Request) {
	p, cid, ok := requireCompany(w, r)
	if !ok {
		return
	}
	var in CreateBPJSConfigInput
	if !decodePayReq(w, r, &in) {
		return
	}
	row, err := m.Service.CreateBPJSConfig(r.Context(), p.TenantID, cid, in)
	if err != nil {
		writePayErr(w, r, err)
		return
	}
	httptransport.WriteJSON(w, r, http.StatusCreated, row, nil)
}

func (m *Module) createAdjustment(w http.ResponseWriter, r *http.Request) {
	p, cid, ok := requireCompany(w, r)
	if !ok {
		return
	}
	var in CreateAdjustmentInput
	if !decodePayReq(w, r, &in) {
		return
	}
	row, err := m.Service.CreateAdjustment(r.Context(), p.TenantID, cid, p.UserID, in)
	if err != nil {
		writePayErr(w, r, err)
		return
	}
	httptransport.WriteJSON(w, r, http.StatusCreated, row, nil)
}

func (m *Module) listPeriods(w http.ResponseWriter, r *http.Request) {
	p, cid, ok := requireCompany(w, r)
	if !ok {
		return
	}
	items, err := m.Service.ListPeriods(r.Context(), p.TenantID, cid)
	if err != nil {
		writePayErr(w, r, err)
		return
	}
	httptransport.WriteJSON(w, r, http.StatusOK, items, nil)
}

func (m *Module) createPeriod(w http.ResponseWriter, r *http.Request) {
	p, cid, ok := requireCompany(w, r)
	if !ok {
		return
	}
	var in CreatePeriodInput
	if !decodePayReq(w, r, &in) {
		return
	}
	row, err := m.Service.CreatePeriod(r.Context(), p.TenantID, cid, in)
	if err != nil {
		writePayErr(w, r, err)
		return
	}
	httptransport.WriteJSON(w, r, http.StatusCreated, row, nil)
}

func (m *Module) createRun(w http.ResponseWriter, r *http.Request) {
	p, cid, ok := requireCompany(w, r)
	if !ok {
		return
	}
	var in CreateRunInput
	if !decodePayReq(w, r, &in) {
		return
	}
	row, err := m.Service.CreateRun(r.Context(), p.TenantID, cid, p.UserID, in)
	if err != nil {
		writePayErr(w, r, err)
		return
	}
	httptransport.WriteJSON(w, r, http.StatusCreated, row, nil)
}

func (m *Module) listRuns(w http.ResponseWriter, r *http.Request) {
	p, cid, ok := requireCompany(w, r)
	if !ok {
		return
	}
	items, err := m.Service.ListRuns(r.Context(), p.TenantID, cid)
	if err != nil {
		writePayErr(w, r, err)
		return
	}
	httptransport.WriteJSON(w, r, http.StatusOK, items, nil)
}

func (m *Module) getRun(w http.ResponseWriter, r *http.Request) {
	p, cid, ok := requireCompany(w, r)
	if !ok {
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httptransport.WriteError(w, r, http.StatusBadRequest, "INVALID_ID", "Invalid UUID.", nil)
		return
	}
	row, err := m.Service.GetRun(r.Context(), p.TenantID, cid, id)
	if err != nil {
		writePayErr(w, r, err)
		return
	}
	httptransport.WriteJSON(w, r, http.StatusOK, row, nil)
}

func (m *Module) calculateRun(w http.ResponseWriter, r *http.Request) {
	p, cid, ok := requireCompany(w, r)
	if !ok {
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httptransport.WriteError(w, r, http.StatusBadRequest, "INVALID_ID", "Invalid UUID.", nil)
		return
	}
	row, err := m.Service.CalculateRun(r.Context(), p.TenantID, cid, id, p.UserID)
	if err != nil {
		writePayErr(w, r, err)
		return
	}
	httptransport.WriteJSON(w, r, http.StatusOK, row, nil)
}

func (m *Module) submitRun(w http.ResponseWriter, r *http.Request) {
	m.transition(w, r, "pending_approval")
}
func (m *Module) approveRun(w http.ResponseWriter, r *http.Request)  { m.transition(w, r, "approved") }
func (m *Module) finalizeRun(w http.ResponseWriter, r *http.Request) { m.transition(w, r, "finalized") }

func (m *Module) transition(w http.ResponseWriter, r *http.Request, status string) {
	p, cid, ok := requireCompany(w, r)
	if !ok {
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httptransport.WriteError(w, r, http.StatusBadRequest, "INVALID_ID", "Invalid UUID.", nil)
		return
	}
	row, err := m.Service.TransitionRun(r.Context(), p.TenantID, cid, id, p.UserID, status)
	if err != nil {
		writePayErr(w, r, err)
		return
	}
	httptransport.WriteJSON(w, r, http.StatusOK, row, nil)
}

func (m *Module) listSlips(w http.ResponseWriter, r *http.Request) {
	p, cid, ok := requireCompany(w, r)
	if !ok {
		return
	}
	lq := httptransport.ParseListQuery(r, "created_at", []string{"created_at"}, []string{"payroll_run_id", "employee_id"})
	var runID, empID *uuid.UUID
	if s := strings.TrimSpace(r.URL.Query().Get("payroll_run_id")); s != "" {
		if id, err := uuid.Parse(s); err == nil {
			runID = &id
		}
	}
	if s := strings.TrimSpace(r.URL.Query().Get("employee_id")); s != "" {
		if id, err := uuid.Parse(s); err == nil {
			empID = &id
		}
	}
	items, err := m.Service.ListSlips(r.Context(), p.TenantID, cid, runID, empID, int32(lq.PerPage), int32(lq.Offset))
	if err != nil {
		writePayErr(w, r, err)
		return
	}
	httptransport.WriteJSON(w, r, http.StatusOK, items, nil)
}

func (m *Module) getSlip(w http.ResponseWriter, r *http.Request) {
	p, cid, ok := requireCompany(w, r)
	if !ok {
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httptransport.WriteError(w, r, http.StatusBadRequest, "INVALID_ID", "Invalid UUID.", nil)
		return
	}
	detail, err := m.Service.GetSlipDetail(r.Context(), p.TenantID, cid, id)
	if err != nil {
		writePayErr(w, r, err)
		return
	}
	httptransport.WriteJSON(w, r, http.StatusOK, detail, nil)
}

func writePayErr(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, ErrNotFound):
		httptransport.WriteError(w, r, http.StatusNotFound, "NOT_FOUND", err.Error(), nil)
	case errors.Is(err, ErrFinalizedImmutable):
		httptransport.WriteError(w, r, http.StatusConflict, "PAYROLL_FINALIZED", err.Error(), nil)
	case errors.Is(err, ErrConflict):
		httptransport.WriteError(w, r, http.StatusConflict, "PAYROLL_CONFLICT", err.Error(), nil)
	case errors.Is(err, ErrInvalidTransition):
		httptransport.WriteError(w, r, http.StatusUnprocessableEntity, "INVALID_TRANSITION", err.Error(), nil)
	case errors.Is(err, ErrInvalidInput):
		httptransport.WriteError(w, r, http.StatusBadRequest, "INVALID_INPUT", err.Error(), nil)
	default:
		httptransport.WriteError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "An unexpected error occurred.", nil)
	}
}
