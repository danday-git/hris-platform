package expense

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
	r.Get("/expenses", m.listClaims)
	r.Post("/expenses", m.createClaim)
	r.With(auth.RequireAdmin).Post("/expenses/{id}/approve", m.approveClaim)
}

func (m *Module) listClaims(w http.ResponseWriter, r *http.Request) {
	claims, _ := auth.FromContext(r.Context())
	rows, err := m.db.Query(r.Context(), `
		SELECT ec.id, e.first_name || ' ' || e.last_name, ec.category, ec.title,
		       ec.amount::float8, ec.currency, ec.expense_date::text, ec.status
		FROM expense_claims ec
		JOIN employees e ON e.id = ec.employee_id
		WHERE ec.company_id = $1 AND ($2 OR ec.employee_id = $3)
		ORDER BY ec.created_at DESC
	`, claims.CompanyID, claims.IsAdmin(), claims.EmployeeID)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "db_error", err.Error())
		return
	}
	defer rows.Close()

	type item struct {
		ID           uuid.UUID `json:"id"`
		EmployeeName string    `json:"employee_name"`
		Category     string    `json:"category"`
		Title        string    `json:"title"`
		Amount       float64   `json:"amount"`
		Currency     string    `json:"currency"`
		ExpenseDate  string    `json:"expense_date"`
		Status       string    `json:"status"`
	}
	res := []item{}
	for rows.Next() {
		var x item
		if rows.Scan(&x.ID, &x.EmployeeName, &x.Category, &x.Title, &x.Amount, &x.Currency, &x.ExpenseDate, &x.Status) == nil {
			res = append(res, x)
		}
	}
	httpx.JSON(w, http.StatusOK, res)
}

func (m *Module) createClaim(w http.ResponseWriter, r *http.Request) {
	claims, _ := auth.FromContext(r.Context())
	var req struct {
		Category    string  `json:"category"`
		Title       string  `json:"title"`
		Amount      float64 `json:"amount"`
		ExpenseDate string  `json:"expense_date"`
	}
	if err := httpx.Decode(r, &req); err != nil || req.Title == "" || req.Amount <= 0 {
		httpx.Error(w, http.StatusBadRequest, "invalid_request", "title and positive amount are required")
		return
	}
	if req.Category == "" {
		req.Category = "general"
	}
	var id uuid.UUID
	err := m.db.QueryRow(r.Context(), `
		INSERT INTO expense_claims (tenant_id, company_id, employee_id, category, title, amount, expense_date, status)
		VALUES ($1, $2, $3, $4, $5, $6, COALESCE(NULLIF($7, '')::date, CURRENT_DATE), 'submitted')
		RETURNING id
	`, claims.TenantID, claims.CompanyID, claims.EmployeeID, req.Category, req.Title, req.Amount, req.ExpenseDate).Scan(&id)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "create_failed", err.Error())
		return
	}
	httpx.JSON(w, http.StatusCreated, map[string]any{"id": id, "status": "submitted"})
}

func (m *Module) approveClaim(w http.ResponseWriter, r *http.Request) {
	claims, _ := auth.FromContext(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "invalid_id", "invalid uuid")
		return
	}
	tag, err := m.db.Exec(r.Context(), `
		UPDATE expense_claims SET status = 'approved', decided_by = $1, decided_at = NOW(), updated_at = NOW()
		WHERE id = $2 AND company_id = $3 AND status = 'submitted'
	`, claims.UserID, id, claims.CompanyID)
	if err != nil || tag.RowsAffected() == 0 {
		httpx.Error(w, http.StatusUnprocessableEntity, "approve_failed", "claim not found or not submitted")
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]string{"status": "approved"})
}
