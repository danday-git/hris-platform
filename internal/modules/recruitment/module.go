package recruitment

import (
	"net/http"

	"github.com/danday-git/hris-platform/internal/platform/auth"
	"github.com/danday-git/hris-platform/internal/platform/httpx"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Module struct {
	db *pgxpool.Pool
}

func New(db *pgxpool.Pool) *Module { return &Module{db: db} }

func (m *Module) RegisterRoutes(r chi.Router) {
	r.Get("/recruitment/openings", m.listOpenings)
	r.With(auth.RequireAdmin).Post("/recruitment/openings", m.createOpening)
	r.With(auth.RequireAdmin).Get("/recruitment/applicants", m.listApplicants)
	r.With(auth.RequireAdmin).Patch("/recruitment/applicants/{id}/stage", m.updateStage)
}

func (m *Module) listOpenings(w http.ResponseWriter, r *http.Request) {
	claims, _ := auth.FromContext(r.Context())
	rows, err := m.db.Query(r.Context(), `
		SELECT o.id, o.title, COALESCE(d.name, ''), o.headcount, o.hired_count, o.status
		FROM job_openings o
		LEFT JOIN departments d ON d.id = o.department_id
		WHERE o.company_id = $1 AND o.deleted_at IS NULL
		ORDER BY o.created_at DESC
	`, claims.CompanyID)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "db_error", err.Error())
		return
	}
	defer rows.Close()

	type opening struct {
		ID             uuid.UUID `json:"id"`
		Title          string    `json:"title"`
		DepartmentName string    `json:"department_name"`
		Headcount      int       `json:"headcount"`
		HiredCount     int       `json:"hired_count"`
		Status         string    `json:"status"`
	}
	items := []opening{}
	for rows.Next() {
		var o opening
		if rows.Scan(&o.ID, &o.Title, &o.DepartmentName, &o.Headcount, &o.HiredCount, &o.Status) == nil {
			items = append(items, o)
		}
	}
	httpx.JSON(w, http.StatusOK, items)
}

func (m *Module) createOpening(w http.ResponseWriter, r *http.Request) {
	claims, _ := auth.FromContext(r.Context())
	var req struct {
		Title        string     `json:"title"`
		DepartmentID *uuid.UUID `json:"department_id"`
		Headcount    int        `json:"headcount"`
	}
	if err := httpx.Decode(r, &req); err != nil || req.Title == "" {
		httpx.Error(w, http.StatusBadRequest, "invalid_request", "title is required")
		return
	}
	if req.Headcount <= 0 {
		req.Headcount = 1
	}
	if req.DepartmentID != nil {
		var ok bool
		if err := m.db.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM departments WHERE id = $1 AND company_id = $2 AND deleted_at IS NULL)`, *req.DepartmentID, claims.CompanyID).Scan(&ok); err != nil || !ok {
			httpx.Error(w, http.StatusBadRequest, "invalid_department", "department not found in company")
			return
		}
	}
	var id uuid.UUID
	err := m.db.QueryRow(r.Context(), `
		INSERT INTO job_openings (tenant_id, company_id, department_id, title, headcount, status, published_at)
		VALUES ($1, $2, $3, $4, $5, 'open', NOW()) RETURNING id
	`, claims.TenantID, claims.CompanyID, req.DepartmentID, req.Title, req.Headcount).Scan(&id)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "create_failed", err.Error())
		return
	}
	httpx.JSON(w, http.StatusCreated, map[string]any{"id": id, "title": req.Title})
}

func (m *Module) listApplicants(w http.ResponseWriter, r *http.Request) {
	claims, _ := auth.FromContext(r.Context())
	rows, err := m.db.Query(r.Context(), `
		SELECT a.id, a.full_name, a.email, a.stage, COALESCE(a.rating, 0), o.title
		FROM job_applicants a
		JOIN job_openings o ON o.id = a.job_opening_id
		WHERE a.company_id = $1
		ORDER BY a.created_at DESC
	`, claims.CompanyID)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "db_error", err.Error())
		return
	}
	defer rows.Close()

	type applicant struct {
		ID           uuid.UUID `json:"id"`
		FullName     string    `json:"full_name"`
		Email        string    `json:"email"`
		Stage        string    `json:"stage"`
		Rating       int       `json:"rating"`
		OpeningTitle string    `json:"opening_title"`
	}
	items := []applicant{}
	for rows.Next() {
		var a applicant
		if rows.Scan(&a.ID, &a.FullName, &a.Email, &a.Stage, &a.Rating, &a.OpeningTitle) == nil {
			items = append(items, a)
		}
	}
	httpx.JSON(w, http.StatusOK, items)
}

func (m *Module) updateStage(w http.ResponseWriter, r *http.Request) {
	claims, _ := auth.FromContext(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "invalid_id", "invalid uuid")
		return
	}
	var req struct {
		Stage string `json:"stage"`
	}
	if err := httpx.Decode(r, &req); err != nil || req.Stage == "" {
		httpx.Error(w, http.StatusBadRequest, "invalid_request", "stage is required")
		return
	}
	tag, err := m.db.Exec(r.Context(), `
		UPDATE job_applicants SET stage = $1, updated_at = NOW()
		WHERE id = $2 AND company_id = $3
	`, req.Stage, id, claims.CompanyID)
	if err != nil || tag.RowsAffected() == 0 {
		httpx.Error(w, http.StatusBadRequest, "update_failed", "applicant not found or invalid stage")
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]string{"stage": req.Stage})
}
