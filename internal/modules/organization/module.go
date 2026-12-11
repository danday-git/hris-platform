package organization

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
	r.Get("/organization/departments", m.listDepartments)
	r.With(auth.RequireAdmin).Post("/organization/departments", m.createDepartment)
	r.Get("/organization/branches", m.listBranches)
	r.Get("/organization/designations", m.listDesignations)
}

type Department struct {
	ID         uuid.UUID `json:"id"`
	Code       string    `json:"code"`
	Name       string    `json:"name"`
	CostCenter *string   `json:"cost_center,omitempty"`
	IsActive   bool      `json:"is_active"`
}

func (m *Module) listDepartments(w http.ResponseWriter, r *http.Request) {
	claims, _ := auth.FromContext(r.Context())
	rows, err := m.db.Query(r.Context(), `
		SELECT id, code, name, cost_center, is_active
		FROM departments
		WHERE company_id = $1 AND deleted_at IS NULL
		ORDER BY name ASC
	`, claims.CompanyID)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "db_error", err.Error())
		return
	}
	defer rows.Close()

	items := []Department{}
	for rows.Next() {
		var d Department
		if err := rows.Scan(&d.ID, &d.Code, &d.Name, &d.CostCenter, &d.IsActive); err == nil {
			items = append(items, d)
		}
	}
	httpx.JSON(w, http.StatusOK, items)
}

func (m *Module) createDepartment(w http.ResponseWriter, r *http.Request) {
	claims, _ := auth.FromContext(r.Context())
	var req struct {
		Code       string  `json:"code"`
		Name       string  `json:"name"`
		CostCenter *string `json:"cost_center"`
	}
	if err := httpx.Decode(r, &req); err != nil || req.Code == "" || req.Name == "" {
		httpx.Error(w, http.StatusBadRequest, "invalid_request", "code and name are required")
		return
	}

	var d Department
	err := m.db.QueryRow(r.Context(), `
		INSERT INTO departments (tenant_id, company_id, code, name, cost_center, created_by)
		VALUES ($1, $2, $3, $4, $5, $6)
		RETURNING id, code, name, cost_center, is_active
	`, claims.TenantID, claims.CompanyID, req.Code, req.Name, req.CostCenter, claims.UserID).
		Scan(&d.ID, &d.Code, &d.Name, &d.CostCenter, &d.IsActive)
	if err != nil {
		httpx.Error(w, http.StatusConflict, "create_failed", err.Error())
		return
	}
	httpx.JSON(w, http.StatusCreated, d)
}

func (m *Module) listBranches(w http.ResponseWriter, r *http.Request) {
	claims, _ := auth.FromContext(r.Context())
	rows, err := m.db.Query(r.Context(), `
		SELECT id, code, name, COALESCE(city, ''), timezone
		FROM branches WHERE company_id = $1 AND deleted_at IS NULL ORDER BY name ASC
	`, claims.CompanyID)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "db_error", err.Error())
		return
	}
	defer rows.Close()

	type branch struct {
		ID       uuid.UUID `json:"id"`
		Code     string    `json:"code"`
		Name     string    `json:"name"`
		City     string    `json:"city"`
		Timezone string    `json:"timezone"`
	}
	items := []branch{}
	for rows.Next() {
		var b branch
		if rows.Scan(&b.ID, &b.Code, &b.Name, &b.City, &b.Timezone) == nil {
			items = append(items, b)
		}
	}
	httpx.JSON(w, http.StatusOK, items)
}

func (m *Module) listDesignations(w http.ResponseWriter, r *http.Request) {
	claims, _ := auth.FromContext(r.Context())
	rows, err := m.db.Query(r.Context(), `
		SELECT id, code, name FROM designations
		WHERE company_id = $1 AND deleted_at IS NULL ORDER BY name ASC
	`, claims.CompanyID)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "db_error", err.Error())
		return
	}
	defer rows.Close()

	type designation struct {
		ID   uuid.UUID `json:"id"`
		Code string    `json:"code"`
		Name string    `json:"name"`
	}
	items := []designation{}
	for rows.Next() {
		var d designation
		if rows.Scan(&d.ID, &d.Code, &d.Name) == nil {
			items = append(items, d)
		}
	}
	httpx.JSON(w, http.StatusOK, items)
}
