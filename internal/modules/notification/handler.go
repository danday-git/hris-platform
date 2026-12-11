package notification

import (
	"net/http"

	"github.com/danday-git/hris-platform/internal/infrastructure/database"
	"github.com/danday-git/hris-platform/internal/infrastructure/email"
	"github.com/danday-git/hris-platform/internal/modules/iam"
	httptransport "github.com/danday-git/hris-platform/internal/transport/http"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

type Module struct {
	Service *Service
	iamMW   *iam.Middleware
}

func NewModule(pg *database.Postgres, emailSvc email.Service, pushSender PushSender, iamMW *iam.Middleware) *Module {
	return &Module{
		Service: NewService(pg, emailSvc, pushSender),
		iamMW:   iamMW,
	}
}

func (m *Module) RegisterRoutes(v1 chi.Router) {
	v1.Group(func(r chi.Router) {
		r.Use(m.iamMW.Authenticate)

		r.Get("/notifications", m.list)
		r.Post("/notifications/{id}/read", m.markRead)
	})
}

func (m *Module) list(w http.ResponseWriter, r *http.Request) {
	p, ok := iam.PrincipalFromContext(r.Context())
	if !ok {
		httptransport.WriteError(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication required.", nil)
		return
	}
	lq := httptransport.ParseListQuery(r, "created_at", []string{"created_at"}, nil)
	items, err := m.Service.ListNotifications(r.Context(), p.TenantID, p.UserID, int32(lq.PerPage), int32(lq.Offset))
	if err != nil {
		httptransport.WriteError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "Failed to list notifications.", nil)
		return
	}
	httptransport.WriteJSON(w, r, http.StatusOK, items, nil)
}

func (m *Module) markRead(w http.ResponseWriter, r *http.Request) {
	p, ok := iam.PrincipalFromContext(r.Context())
	if !ok {
		httptransport.WriteError(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication required.", nil)
		return
	}
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httptransport.WriteError(w, r, http.StatusBadRequest, "INVALID_ID", "Invalid UUID.", nil)
		return
	}
	row, err := m.Service.MarkRead(r.Context(), p.TenantID, p.UserID, id)
	if err != nil {
		httptransport.WriteError(w, r, http.StatusNotFound, "NOT_FOUND", err.Error(), nil)
		return
	}
	httptransport.WriteJSON(w, r, http.StatusOK, row, nil)
}
