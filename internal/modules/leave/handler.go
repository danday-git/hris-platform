package leave

import (
	"errors"
	"net/http"
	"strconv"
	"strings"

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

		r.With(m.iamMW.EmployeePermission(PermLeaveRead, "")).Get("/leave/types", m.listTypes)
		r.With(m.iamMW.RequirePermission(PermLeaveAdmin)).Post("/leave/types", m.createType)

		r.With(m.iamMW.EmployeePermission(PermLeaveRead, "")).Get("/leave/balances", m.listBalances)
		r.With(m.iamMW.RequirePermission(PermLeaveAdmin)).Post("/leave/allocations", m.allocate)
		r.With(m.iamMW.RequirePermission(PermLeaveAdmin)).Post("/leave/accruals", m.postAccrual)
		r.With(m.iamMW.RequirePermission(PermLeaveAdmin)).Post("/leave/carry-forward", m.carryForward)
		r.With(m.iamMW.EmployeePermission(PermLeaveRead, "")).Get("/leave/ledger", m.listLedger)

		r.With(m.iamMW.EmployeePermission(PermLeaveWrite, "")).Post("/leave/applications", m.createApplication)
		r.With(m.iamMW.EmployeePermission(PermLeaveRead, "")).Get("/leave/applications", m.listApplications)
		r.With(m.iamMW.EmployeePermission(PermLeaveWrite, "leave")).Post("/leave/applications/{id}/submit", m.submitApplication)
		r.With(m.iamMW.EmployeePermission(PermLeaveApprove, "leave")).Post("/leave/applications/{id}/approve", m.approveApplication)
		r.With(m.iamMW.EmployeePermission(PermLeaveWrite, "leave")).Post("/leave/applications/{id}/cancel", m.cancelApplication)

		r.With(m.iamMW.RequirePermission(PermLeaveAdmin)).Post("/holidays/calendars", m.createHolidayCalendar)
		r.With(m.iamMW.RequirePermission(PermLeaveAdmin)).Post("/holidays", m.createHoliday)
	})
}

var leaveValidator = httptransport.NewValidator()

func decodeLeaveReq(w http.ResponseWriter, r *http.Request, dst any) bool {
	if errs, err := leaveValidator.DecodeAndValidate(w, r, 1<<20, dst); err != nil {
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

func (m *Module) listTypes(w http.ResponseWriter, r *http.Request) {
	p, cid, ok := requireCompany(w, r)
	if !ok {
		return
	}
	items, err := m.Service.ListLeaveTypes(r.Context(), p.TenantID, cid)
	if err != nil {
		writeLeaveErr(w, r, err)
		return
	}
	httptransport.WriteJSON(w, r, http.StatusOK, items, nil)
}

func (m *Module) createType(w http.ResponseWriter, r *http.Request) {
	p, cid, ok := requireCompany(w, r)
	if !ok {
		return
	}
	var in CreateLeaveTypeInput
	if !decodeLeaveReq(w, r, &in) {
		return
	}
	row, err := m.Service.CreateLeaveType(r.Context(), p.TenantID, cid, p.UserID, in)
	if err != nil {
		writeLeaveErr(w, r, err)
		return
	}
	httptransport.WriteJSON(w, r, http.StatusCreated, row, nil)
}

func (m *Module) listBalances(w http.ResponseWriter, r *http.Request) {
	p, cid, ok := requireCompany(w, r)
	if !ok {
		return
	}
	var empID *uuid.UUID
	if s := strings.TrimSpace(r.URL.Query().Get("employee_id")); s != "" {
		if id, err := uuid.Parse(s); err == nil {
			empID = &id
		}
	}
	var year *int16
	if s := strings.TrimSpace(r.URL.Query().Get("year")); s != "" {
		if y, err := strconv.Atoi(s); err == nil {
			y16 := int16(y)
			year = &y16
		}
	}
	items, err := m.Service.ListBalances(r.Context(), p.TenantID, cid, empID, year)
	if err != nil {
		writeLeaveErr(w, r, err)
		return
	}
	httptransport.WriteJSON(w, r, http.StatusOK, items, nil)
}

func (m *Module) allocate(w http.ResponseWriter, r *http.Request) {
	p, cid, ok := requireCompany(w, r)
	if !ok {
		return
	}
	var in CreateAllocationInput
	if !decodeLeaveReq(w, r, &in) {
		return
	}
	row, err := m.Service.AllocateLeave(r.Context(), p.TenantID, cid, p.UserID, in, r.RemoteAddr, r.UserAgent())
	if err != nil {
		writeLeaveErr(w, r, err)
		return
	}
	httptransport.WriteJSON(w, r, http.StatusCreated, row, nil)
}

func (m *Module) postAccrual(w http.ResponseWriter, r *http.Request) {
	p, cid, ok := requireCompany(w, r)
	if !ok {
		return
	}
	var in AccrualInput
	if !decodeLeaveReq(w, r, &in) {
		return
	}
	bal, err := m.Service.PostAccrual(r.Context(), p.TenantID, cid, p.UserID, in)
	if err != nil {
		writeLeaveErr(w, r, err)
		return
	}
	httptransport.WriteJSON(w, r, http.StatusCreated, bal, nil)
}

func (m *Module) carryForward(w http.ResponseWriter, r *http.Request) {
	p, cid, ok := requireCompany(w, r)
	if !ok {
		return
	}
	var in CarryForwardInput
	if !decodeLeaveReq(w, r, &in) {
		return
	}
	bal, err := m.Service.RunCarryForward(r.Context(), p.TenantID, cid, p.UserID, in)
	if err != nil {
		writeLeaveErr(w, r, err)
		return
	}
	httptransport.WriteJSON(w, r, http.StatusCreated, bal, nil)
}

func (m *Module) listLedger(w http.ResponseWriter, r *http.Request) {
	p, cid, ok := requireCompany(w, r)
	if !ok {
		return
	}
	lq := httptransport.ParseListQuery(r, "effective_date", []string{"effective_date"}, []string{"employee_id", "leave_type_id"})
	var empID, ltID *uuid.UUID
	if s := strings.TrimSpace(r.URL.Query().Get("employee_id")); s != "" {
		if id, err := uuid.Parse(s); err == nil {
			empID = &id
		}
	}
	if s := strings.TrimSpace(r.URL.Query().Get("leave_type_id")); s != "" {
		if id, err := uuid.Parse(s); err == nil {
			ltID = &id
		}
	}
	items, err := m.Service.ListLedger(r.Context(), p.TenantID, cid, empID, ltID, int32(lq.PerPage), int32(lq.Offset))
	if err != nil {
		writeLeaveErr(w, r, err)
		return
	}
	httptransport.WriteJSON(w, r, http.StatusOK, items, nil)
}

func (m *Module) createApplication(w http.ResponseWriter, r *http.Request) {
	p, cid, ok := requireCompany(w, r)
	if !ok {
		return
	}
	var in CreateApplicationInput
	if !decodeLeaveReq(w, r, &in) {
		return
	}
	if !m.iamMW.AllowEmployee(w, r, in.EmployeeID) {
		return
	}
	app, err := m.Service.CreateApplication(r.Context(), p.TenantID, cid, p.UserID, in, r.RemoteAddr, r.UserAgent())
	if err != nil {
		writeLeaveErr(w, r, err)
		return
	}
	httptransport.WriteJSON(w, r, http.StatusCreated, app, nil)
}

func (m *Module) listApplications(w http.ResponseWriter, r *http.Request) {
	p, cid, ok := requireCompany(w, r)
	if !ok {
		return
	}
	lq := httptransport.ParseListQuery(r, "created_at", []string{"created_at"}, []string{"status", "employee_id"})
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
	items, err := m.Service.ListApplications(r.Context(), p.TenantID, cid, empID, status, int32(lq.PerPage), int32(lq.Offset))
	if err != nil {
		writeLeaveErr(w, r, err)
		return
	}
	httptransport.WriteJSON(w, r, http.StatusOK, items, nil)
}

func (m *Module) submitApplication(w http.ResponseWriter, r *http.Request) {
	p, cid, ok := requireCompany(w, r)
	if !ok {
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httptransport.WriteError(w, r, http.StatusBadRequest, "INVALID_ID", "Invalid UUID.", nil)
		return
	}
	app, err := m.Service.SubmitApplication(r.Context(), p.TenantID, cid, id, p.UserID)
	if err != nil {
		writeLeaveErr(w, r, err)
		return
	}
	httptransport.WriteJSON(w, r, http.StatusOK, app, nil)
}

func (m *Module) approveApplication(w http.ResponseWriter, r *http.Request) {
	p, cid, ok := requireCompany(w, r)
	if !ok {
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httptransport.WriteError(w, r, http.StatusBadRequest, "INVALID_ID", "Invalid UUID.", nil)
		return
	}
	app, err := m.Service.ApproveApplication(r.Context(), p.TenantID, cid, id, p.UserID, r.RemoteAddr, r.UserAgent())
	if err != nil {
		writeLeaveErr(w, r, err)
		return
	}
	httptransport.WriteJSON(w, r, http.StatusOK, app, nil)
}

func (m *Module) cancelApplication(w http.ResponseWriter, r *http.Request) {
	p, cid, ok := requireCompany(w, r)
	if !ok {
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httptransport.WriteError(w, r, http.StatusBadRequest, "INVALID_ID", "Invalid UUID.", nil)
		return
	}
	app, err := m.Service.CancelApplication(r.Context(), p.TenantID, cid, id, p.UserID, r.RemoteAddr, r.UserAgent())
	if err != nil {
		writeLeaveErr(w, r, err)
		return
	}
	httptransport.WriteJSON(w, r, http.StatusOK, app, nil)
}

func (m *Module) createHolidayCalendar(w http.ResponseWriter, r *http.Request) {
	p, cid, ok := requireCompany(w, r)
	if !ok {
		return
	}
	var in CreateHolidayCalendarInput
	if !decodeLeaveReq(w, r, &in) {
		return
	}
	row, err := m.Service.CreateHolidayCalendar(r.Context(), p.TenantID, cid, in)
	if err != nil {
		writeLeaveErr(w, r, err)
		return
	}
	httptransport.WriteJSON(w, r, http.StatusCreated, row, nil)
}

func (m *Module) createHoliday(w http.ResponseWriter, r *http.Request) {
	p, _, ok := requireCompany(w, r)
	if !ok {
		return
	}
	var in CreateHolidayInput
	if !decodeLeaveReq(w, r, &in) {
		return
	}
	row, err := m.Service.CreateHoliday(r.Context(), p.TenantID, in)
	if err != nil {
		writeLeaveErr(w, r, err)
		return
	}
	httptransport.WriteJSON(w, r, http.StatusCreated, row, nil)
}

func writeLeaveErr(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, ErrNotFound):
		httptransport.WriteError(w, r, http.StatusNotFound, "NOT_FOUND", err.Error(), nil)
	case errors.Is(err, ErrConflict):
		httptransport.WriteError(w, r, http.StatusConflict, "LEAVE_CONFLICT", err.Error(), nil)
	case errors.Is(err, ErrInsufficientBalance):
		httptransport.WriteError(w, r, http.StatusUnprocessableEntity, "INSUFFICIENT_BALANCE", err.Error(), nil)
	case errors.Is(err, ErrInvalidTransition):
		httptransport.WriteError(w, r, http.StatusUnprocessableEntity, "INVALID_TRANSITION", err.Error(), nil)
	case errors.Is(err, ErrInvalidInput):
		httptransport.WriteError(w, r, http.StatusBadRequest, "INVALID_INPUT", err.Error(), nil)
	default:
		httptransport.WriteError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "An unexpected error occurred.", nil)
	}
}
