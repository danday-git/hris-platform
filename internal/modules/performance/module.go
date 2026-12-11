package performance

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
	r.Get("/performance/reviews", m.listReviews)
	r.With(auth.RequireAdmin).Post("/performance/reviews", m.createReview)
}

func (m *Module) listReviews(w http.ResponseWriter, r *http.Request) {
	claims, _ := auth.FromContext(r.Context())
	rows, err := m.db.Query(r.Context(), `
		SELECT pr.id, e.first_name || ' ' || e.last_name, pr.cycle_name,
		       COALESCE(pr.overall_score::float8, 0), COALESCE(pr.feedback, ''), pr.status
		FROM performance_reviews pr
		JOIN employees e ON e.id = pr.employee_id
		WHERE pr.company_id = $1 AND ($2 OR pr.employee_id = $3)
		ORDER BY pr.created_at DESC
	`, claims.CompanyID, claims.IsAdmin(), claims.EmployeeID)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "db_error", err.Error())
		return
	}
	defer rows.Close()

	type rev struct {
		ID           uuid.UUID `json:"id"`
		EmployeeName string    `json:"employee_name"`
		CycleName    string    `json:"cycle_name"`
		OverallScore float64   `json:"overall_score"`
		Feedback     string    `json:"feedback"`
		Status       string    `json:"status"`
	}
	items := []rev{}
	for rows.Next() {
		var x rev
		if rows.Scan(&x.ID, &x.EmployeeName, &x.CycleName, &x.OverallScore, &x.Feedback, &x.Status) == nil {
			items = append(items, x)
		}
	}
	httpx.JSON(w, http.StatusOK, items)
}

func (m *Module) createReview(w http.ResponseWriter, r *http.Request) {
	claims, _ := auth.FromContext(r.Context())
	var req struct {
		EmployeeID   uuid.UUID `json:"employee_id"`
		CycleName    string    `json:"cycle_name"`
		OverallScore float64   `json:"overall_score"`
		Feedback     string    `json:"feedback"`
	}
	if err := httpx.Decode(r, &req); err != nil || req.EmployeeID == uuid.Nil || req.CycleName == "" {
		httpx.Error(w, http.StatusBadRequest, "invalid_request", "employee_id and cycle_name are required")
		return
	}
	var exists bool
	if err := m.db.QueryRow(r.Context(), `
		SELECT EXISTS(SELECT 1 FROM employees WHERE id = $1 AND company_id = $2 AND deleted_at IS NULL)
	`, req.EmployeeID, claims.CompanyID).Scan(&exists); err != nil || !exists {
		httpx.Error(w, http.StatusNotFound, "employee_not_found", "employee not found in company")
		return
	}

	var id uuid.UUID
	err := m.db.QueryRow(r.Context(), `
		INSERT INTO performance_reviews (tenant_id, company_id, employee_id, reviewer_id, cycle_name, overall_score, feedback, status)
		VALUES ($1, $2, $3, $4, $5, $6, $7, 'completed') RETURNING id
	`, claims.TenantID, claims.CompanyID, req.EmployeeID, claims.EmployeeID, req.CycleName, req.OverallScore, req.Feedback).Scan(&id)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "create_failed", err.Error())
		return
	}
	httpx.JSON(w, http.StatusCreated, map[string]any{"id": id})
}
