package workflow

import (
	"errors"
	"net/http"

	dbgen "github.com/danday-git/hris-platform/internal/db/gen"
	"github.com/danday-git/hris-platform/internal/infrastructure/database"
	"github.com/danday-git/hris-platform/internal/modules/iam"
	"github.com/danday-git/hris-platform/internal/modules/iam/security"
	"github.com/danday-git/hris-platform/internal/modules/notification"
	httptransport "github.com/danday-git/hris-platform/internal/transport/http"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

type Module struct {
	Service *Service
	iamMW   *iam.Middleware
}

func NewModule(pg *database.Postgres, audit *security.AuditLogger, notify *notification.Service, iamMW *iam.Middleware) *Module {
	return &Module{
		Service: NewService(pg, audit, notify),
		iamMW:   iamMW,
	}
}

func (m *Module) RegisterRoutes(v1 chi.Router) {
	v1.Group(func(r chi.Router) {
		r.Use(m.iamMW.Authenticate)

		r.With(m.iamMW.RequirePermission(PermWorkflowRead)).Get("/workflows", m.listWorkflows)
		r.With(m.iamMW.RequirePermission(PermWorkflowWrite)).Post("/workflows", m.createWorkflow)
		r.With(m.iamMW.RequirePermission(PermWorkflowWrite)).Post("/workflows/{id}/versions", m.createVersion)
		r.With(m.iamMW.RequirePermission(PermWorkflowWrite)).Post("/workflows/{id}/publish", m.publishWorkflow)

		approvals := r.With(m.iamMW.EmployeePermission(PermApprovalAct, ""))
		approvals.Get("/approvals/inbox", m.inbox)
		approvals.Get("/approvals/delegates", m.delegates)
		approvals.Post("/approvals/{id}/approve", m.approve)
		approvals.Post("/approvals/{id}/reject", m.reject)
		approvals.Post("/approvals/{id}/delegate", m.delegate)
	})
}

var wfValidator = httptransport.NewValidator()

func decodeWFReq(w http.ResponseWriter, r *http.Request, dst any) bool {
	if errs, err := wfValidator.DecodeAndValidate(w, r, 1<<20, dst); err != nil {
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

func (m *Module) listWorkflows(w http.ResponseWriter, r *http.Request) {
	p, cid, ok := requireCompany(w, r)
	if !ok {
		return
	}
	items, err := m.Service.ListWorkflows(r.Context(), p.TenantID, cid)
	if err != nil {
		writeWFErr(w, r, err)
		return
	}
	httptransport.WriteJSON(w, r, http.StatusOK, items, nil)
}

func (m *Module) createWorkflow(w http.ResponseWriter, r *http.Request) {
	p, cid, ok := requireCompany(w, r)
	if !ok {
		return
	}
	var in CreateWorkflowInput
	if !decodeWFReq(w, r, &in) {
		return
	}
	out, err := m.Service.CreateWorkflow(r.Context(), p.TenantID, cid, p.UserID, in)
	if err != nil {
		writeWFErr(w, r, err)
		return
	}
	httptransport.WriteJSON(w, r, http.StatusCreated, out, nil)
}

func (m *Module) createVersion(w http.ResponseWriter, r *http.Request) {
	p, cid, ok := requireCompany(w, r)
	if !ok {
		return
	}
	wfID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httptransport.WriteError(w, r, http.StatusBadRequest, "INVALID_ID", "Invalid UUID.", nil)
		return
	}
	var body struct {
		Steps []StepInput `json:"steps" validate:"required,min=1,dive"`
	}
	if !decodeWFReq(w, r, &body) {
		return
	}
	out, err := m.Service.CreateWorkflowVersion(r.Context(), p.TenantID, cid, wfID, p.UserID, body.Steps)
	if err != nil {
		writeWFErr(w, r, err)
		return
	}
	httptransport.WriteJSON(w, r, http.StatusCreated, out, nil)
}

func (m *Module) publishWorkflow(w http.ResponseWriter, r *http.Request) {
	p, cid, ok := requireCompany(w, r)
	if !ok {
		return
	}
	wfID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httptransport.WriteError(w, r, http.StatusBadRequest, "INVALID_ID", "Invalid UUID.", nil)
		return
	}
	ver, err := m.Service.PublishWorkflow(r.Context(), p.TenantID, cid, wfID, p.UserID)
	if err != nil {
		writeWFErr(w, r, err)
		return
	}
	httptransport.WriteJSON(w, r, http.StatusOK, ver, nil)
}

func (m *Module) delegates(w http.ResponseWriter, r *http.Request) {
	p, cid, ok := requireCompany(w, r)
	if !ok {
		return
	}
	rows, err := m.Service.queries.ListDelegates(r.Context(), dbgen.ListDelegatesParams{TenantID: p.TenantID, CompanyID: cid, ActorID: p.UserID})
	if err != nil {
		writeWFErr(w, r, err)
		return
	}
	httptransport.WriteJSON(w, r, http.StatusOK, rows, nil)
}

func (m *Module) inbox(w http.ResponseWriter, r *http.Request) {
	p, cid, ok := requireCompany(w, r)
	if !ok {
		return
	}
	items, err := m.Service.ListInbox(r.Context(), p.TenantID, cid, p.UserID)
	if err != nil {
		writeWFErr(w, r, err)
		return
	}
	httptransport.WriteJSON(w, r, http.StatusOK, items, nil)
}

func (m *Module) approve(w http.ResponseWriter, r *http.Request) {
	m.handleDecision(w, r, "approved")
}

func (m *Module) reject(w http.ResponseWriter, r *http.Request) {
	m.handleDecision(w, r, "rejected")
}

func (m *Module) handleDecision(w http.ResponseWriter, r *http.Request, decision string) {
	p, cid, ok := requireCompany(w, r)
	if !ok {
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httptransport.WriteError(w, r, http.StatusBadRequest, "INVALID_ID", "Invalid UUID.", nil)
		return
	}
	var body struct {
		Comment string         `json:"comment"`
		Payload map[string]any `json:"payload"`
	}
	_ = decodeOptionalJSON(w, r, &body)
	inst, err := m.Service.DecideApproval(r.Context(), p.TenantID, cid, id, p.UserID, decision, body.Comment, body.Payload)
	if err != nil {
		writeWFErr(w, r, err)
		return
	}
	httptransport.WriteJSON(w, r, http.StatusOK, inst, nil)
}

func (m *Module) delegate(w http.ResponseWriter, r *http.Request) {
	p, cid, ok := requireCompany(w, r)
	if !ok {
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httptransport.WriteError(w, r, http.StatusBadRequest, "INVALID_ID", "Invalid UUID.", nil)
		return
	}
	var body struct {
		DelegateUserID uuid.UUID `json:"delegate_user_id" validate:"required"`
		Reason         string    `json:"reason"`
	}
	if !decodeWFReq(w, r, &body) {
		return
	}
	row, err := m.Service.DelegateApproval(r.Context(), p.TenantID, cid, id, p.UserID, body.DelegateUserID, body.Reason)
	if err != nil {
		writeWFErr(w, r, err)
		return
	}
	httptransport.WriteJSON(w, r, http.StatusOK, row, nil)
}

func decodeOptionalJSON(w http.ResponseWriter, r *http.Request, dst any) error {
	if r.Body == nil || r.ContentLength == 0 {
		return nil
	}
	_, err := wfValidator.DecodeAndValidate(w, r, 1<<20, dst)
	return err
}

func writeWFErr(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, ErrNotFound):
		httptransport.WriteError(w, r, http.StatusNotFound, "NOT_FOUND", err.Error(), nil)
	case errors.Is(err, ErrUnauthorized):
		httptransport.WriteError(w, r, http.StatusForbidden, "FORBIDDEN", err.Error(), nil)
	case errors.Is(err, ErrAlreadyDecided), errors.Is(err, ErrConflict):
		httptransport.WriteError(w, r, http.StatusConflict, "WORKFLOW_CONFLICT", err.Error(), nil)
	case errors.Is(err, ErrInvalidInput):
		httptransport.WriteError(w, r, http.StatusBadRequest, "INVALID_INPUT", err.Error(), nil)
	default:
		httptransport.WriteError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "An unexpected error occurred.", nil)
	}
}
