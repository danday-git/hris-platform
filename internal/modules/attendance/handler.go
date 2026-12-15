package attendance

import (
	"errors"
	"net/http"
	"strings"
	"time"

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

func NewModule(pg *database.Postgres, authz *iam.AuthzService, audit *security.AuditLogger, iamMW *iam.Middleware) *Module {
	return &Module{
		Service: NewService(pg, authz, audit),
		iamMW:   iamMW,
	}
}

func (m *Module) RegisterRoutes(v1 chi.Router) {
	v1.Group(func(r chi.Router) {
		r.Use(m.iamMW.Authenticate)

		r.With(m.iamMW.EmployeePermission(PermAttendanceWrite, "")).Post("/attendance/check-in", m.checkIn)
		r.With(m.iamMW.EmployeePermission(PermAttendanceWrite, "")).Post("/attendance/check-out", m.checkOut)
		r.With(m.iamMW.EmployeePermission(PermAttendanceRead, "")).Get("/attendance", m.listAttendance)
		r.With(m.iamMW.EmployeePermission(PermAttendanceRead, "attendance")).Get("/attendance/{id}", m.getAttendance)
		r.With(m.iamMW.EmployeePermission(PermAttendanceWrite, "")).Post("/attendance/corrections", m.submitCorrection)
		r.With(m.iamMW.EmployeePermission(PermAttendanceApprove, "correction")).Post("/attendance/{id}/approve", m.approveCorrection)
		r.With(m.iamMW.EmployeePermission(PermAttendanceApprove, "correction")).Post("/attendance/{id}/reject", m.rejectCorrection)
		r.With(m.iamMW.RequirePermission(PermAttendanceWrite)).Post("/attendance/policies", m.createPolicy)

		r.With(m.iamMW.EmployeePermission(PermShiftRead, "")).Get("/shifts", m.listShifts)
		r.With(m.iamMW.RequirePermission(PermShiftWrite)).Post("/shifts", m.createShift)
		r.With(m.iamMW.RequirePermission(PermShiftWrite)).Post("/shift-assignments", m.createShiftAssignment)
		r.With(m.iamMW.RequirePermission(PermShiftWrite)).Post("/shift-swaps", m.createShiftSwap)
	})
}

var attValidator = httptransport.NewValidator()

func decodeAttReq(w http.ResponseWriter, r *http.Request, dst any) bool {
	if errs, err := attValidator.DecodeAndValidate(w, r, 1<<20, dst); err != nil {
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

func (m *Module) checkIn(w http.ResponseWriter, r *http.Request) {
	m.handlePunch(w, r, "in")
}

func (m *Module) checkOut(w http.ResponseWriter, r *http.Request) {
	m.handlePunch(w, r, "out")
}

func (m *Module) handlePunch(w http.ResponseWriter, r *http.Request, logType string) {
	p, cid, ok := requireCompany(w, r)
	if !ok {
		return
	}
	var in PunchInput
	if !decodeAttReq(w, r, &in) {
		return
	}
	if !m.iamMW.AllowEmployee(w, r, in.EmployeeID) {
		return
	}
	resp, err := m.Service.RecordPunch(r.Context(), p.TenantID, cid, p.UserID, logType, in, r.RemoteAddr, r.UserAgent())
	if err != nil {
		writeAttErr(w, r, err)
		return
	}
	status := http.StatusCreated
	if resp.Deduplicated {
		status = http.StatusOK
	}
	httptransport.WriteJSON(w, r, status, resp, nil)
}

func (m *Module) listAttendance(w http.ResponseWriter, r *http.Request) {
	p, cid, ok := requireCompany(w, r)
	if !ok {
		return
	}
	lq := httptransport.ParseListQuery(r, "work_date", []string{"work_date"}, []string{"status", "employee_id"})
	var empID *uuid.UUID
	if s := strings.TrimSpace(r.URL.Query().Get("employee_id")); s != "" {
		if id, err := uuid.Parse(s); err == nil {
			empID = &id
		}
	}
	var status *string
	if s := strings.TrimSpace(r.URL.Query().Get("status")); s != "" {
		status = &s
	}
	var fromD, toD *time.Time
	if s := strings.TrimSpace(r.URL.Query().Get("from_date")); s != "" {
		if t, err := time.Parse("2006-01-02", s); err == nil {
			fromD = &t
		}
	}
	if s := strings.TrimSpace(r.URL.Query().Get("to_date")); s != "" {
		if t, err := time.Parse("2006-01-02", s); err == nil {
			toD = &t
		}
	}
	items, err := m.Service.ListAttendance(r.Context(), p.TenantID, cid, empID, status, fromD, toD, int32(lq.PerPage), int32(lq.Offset))
	if err != nil {
		writeAttErr(w, r, err)
		return
	}
	httptransport.WriteJSON(w, r, http.StatusOK, items, nil)
}

func (m *Module) getAttendance(w http.ResponseWriter, r *http.Request) {
	p, cid, ok := requireCompany(w, r)
	if !ok {
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httptransport.WriteError(w, r, http.StatusBadRequest, "INVALID_ID", "Invalid UUID.", nil)
		return
	}
	det, err := m.Service.GetAttendanceDetail(r.Context(), p, cid, id)
	if err != nil {
		writeAttErr(w, r, err)
		return
	}
	httptransport.WriteJSON(w, r, http.StatusOK, det, nil)
}

func (m *Module) submitCorrection(w http.ResponseWriter, r *http.Request) {
	p, cid, ok := requireCompany(w, r)
	if !ok {
		return
	}
	var in CreateCorrectionInput
	if !decodeAttReq(w, r, &in) {
		return
	}
	if !m.iamMW.AllowEmployee(w, r, in.EmployeeID) {
		return
	}
	cor, err := m.Service.SubmitCorrection(r.Context(), p.TenantID, cid, p.UserID, in, r.RemoteAddr, r.UserAgent())
	if err != nil {
		writeAttErr(w, r, err)
		return
	}
	httptransport.WriteJSON(w, r, http.StatusCreated, cor, nil)
}

func (m *Module) approveCorrection(w http.ResponseWriter, r *http.Request) {
	m.decideCorrection(w, r, true)
}

func (m *Module) rejectCorrection(w http.ResponseWriter, r *http.Request) {
	m.decideCorrection(w, r, false)
}

func (m *Module) decideCorrection(w http.ResponseWriter, r *http.Request, approve bool) {
	p, cid, ok := requireCompany(w, r)
	if !ok {
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httptransport.WriteError(w, r, http.StatusBadRequest, "INVALID_ID", "Invalid UUID.", nil)
		return
	}
	cor, err := m.Service.DecideCorrection(r.Context(), p.TenantID, cid, id, p.UserID, approve, r.RemoteAddr, r.UserAgent())
	if err != nil {
		writeAttErr(w, r, err)
		return
	}
	httptransport.WriteJSON(w, r, http.StatusOK, cor, nil)
}

func (m *Module) createPolicy(w http.ResponseWriter, r *http.Request) {
	p, cid, ok := requireCompany(w, r)
	if !ok {
		return
	}
	var in CreatePolicyInput
	if !decodeAttReq(w, r, &in) {
		return
	}
	pol, err := m.Service.CreatePolicy(r.Context(), p.TenantID, cid, p.UserID, in)
	if err != nil {
		writeAttErr(w, r, err)
		return
	}
	httptransport.WriteJSON(w, r, http.StatusCreated, pol, nil)
}

func (m *Module) listShifts(w http.ResponseWriter, r *http.Request) {
	p, cid, ok := requireCompany(w, r)
	if !ok {
		return
	}
	items, err := m.Service.ListShifts(r.Context(), p.TenantID, cid)
	if err != nil {
		writeAttErr(w, r, err)
		return
	}
	httptransport.WriteJSON(w, r, http.StatusOK, items, nil)
}

func (m *Module) createShift(w http.ResponseWriter, r *http.Request) {
	p, cid, ok := requireCompany(w, r)
	if !ok {
		return
	}
	var in CreateShiftInput
	if !decodeAttReq(w, r, &in) {
		return
	}
	row, err := m.Service.CreateShift(r.Context(), p.TenantID, cid, p.UserID, in, r.RemoteAddr, r.UserAgent())
	if err != nil {
		writeAttErr(w, r, err)
		return
	}
	httptransport.WriteJSON(w, r, http.StatusCreated, row, nil)
}

func (m *Module) createShiftAssignment(w http.ResponseWriter, r *http.Request) {
	p, cid, ok := requireCompany(w, r)
	if !ok {
		return
	}
	var in CreateShiftAssignmentInput
	if !decodeAttReq(w, r, &in) {
		return
	}
	row, err := m.Service.CreateShiftAssignment(r.Context(), p.TenantID, cid, p.UserID, in, r.RemoteAddr, r.UserAgent())
	if err != nil {
		writeAttErr(w, r, err)
		return
	}
	httptransport.WriteJSON(w, r, http.StatusCreated, row, nil)
}

func (m *Module) createShiftSwap(w http.ResponseWriter, r *http.Request) {
	p, cid, ok := requireCompany(w, r)
	if !ok {
		return
	}
	var in CreateShiftSwapInput
	if !decodeAttReq(w, r, &in) {
		return
	}
	row, err := m.Service.CreateShiftSwap(r.Context(), p.TenantID, cid, in)
	if err != nil {
		writeAttErr(w, r, err)
		return
	}
	httptransport.WriteJSON(w, r, http.StatusCreated, row, nil)
}

func writeAttErr(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, ErrNotFound):
		httptransport.WriteError(w, r, http.StatusNotFound, "NOT_FOUND", err.Error(), nil)
	case errors.Is(err, ErrConflict):
		httptransport.WriteError(w, r, http.StatusConflict, "CONFLICT", err.Error(), nil)
	case errors.Is(err, ErrPunchOrder), errors.Is(err, ErrPunchLocked), errors.Is(err, ErrPunchClosed):
		httptransport.WriteError(w, r, http.StatusConflict, "PUNCH_CONFLICT", err.Error(), nil)
	case errors.Is(err, ErrOutsideGeofence):
		httptransport.WriteError(w, r, http.StatusUnprocessableEntity, "OUTSIDE_GEOFENCE", err.Error(), nil)
	case errors.Is(err, ErrInvalidInput):
		httptransport.WriteError(w, r, http.StatusBadRequest, "INVALID_INPUT", err.Error(), nil)
	default:
		httptransport.WriteError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "An unexpected error occurred.", nil)
	}
}
