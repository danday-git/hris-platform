package leave

import (
	"fmt"
	"net/http"
	"time"

	"github.com/danday-git/hris-platform/internal/platform/auth"
	"github.com/danday-git/hris-platform/internal/platform/database"
	"github.com/danday-git/hris-platform/internal/platform/httpx"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"
)

type Module struct {
	db *pgxpool.Pool
}

func New(db *pgxpool.Pool) *Module { return &Module{db: db} }

func (m *Module) RegisterRoutes(r chi.Router) {
	r.Get("/leave-types", m.listLeaveTypes)
	r.Get("/leave-balances", m.getBalances)
	r.Get("/leave-applications", m.listApplications)
	r.Post("/leave-applications", m.createApplication)
	r.With(auth.RequireAdmin).Post("/leave-applications/{id}/approve", m.approveApplication)
	r.With(auth.RequireAdmin).Post("/leave-applications/{id}/reject", m.rejectApplication)
}

func (m *Module) listLeaveTypes(w http.ResponseWriter, r *http.Request) {
	claims, _ := auth.FromContext(r.Context())
	rows, err := m.db.Query(r.Context(), `
		SELECT id, code, name, is_paid, default_annual_days::float8, allow_negative_balance
		FROM leave_types WHERE company_id = $1 AND deleted_at IS NULL ORDER BY name ASC
	`, claims.CompanyID)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "db_error", err.Error())
		return
	}
	defer rows.Close()

	type lt struct {
		ID                   uuid.UUID `json:"id"`
		Code                 string    `json:"code"`
		Name                 string    `json:"name"`
		IsPaid               bool      `json:"is_paid"`
		DefaultAnnualDays    float64   `json:"default_annual_days"`
		AllowNegativeBalance bool      `json:"allow_negative_balance"`
	}
	items := []lt{}
	for rows.Next() {
		var x lt
		if rows.Scan(&x.ID, &x.Code, &x.Name, &x.IsPaid, &x.DefaultAnnualDays, &x.AllowNegativeBalance) == nil {
			items = append(items, x)
		}
	}
	httpx.JSON(w, http.StatusOK, items)
}

func (m *Module) getBalances(w http.ResponseWriter, r *http.Request) {
	claims, _ := auth.FromContext(r.Context())
	rows, err := m.db.Query(r.Context(), `
		SELECT lt.id, lt.code, lt.name, COALESCE(SUM(ll.days_delta), 0)::float8 AS balance
		FROM leave_types lt
		LEFT JOIN leave_ledger ll
		  ON ll.leave_type_id = lt.id AND ll.employee_id = $1 AND ll.period_year = EXTRACT(YEAR FROM NOW())::INT
		WHERE lt.company_id = $2 AND lt.deleted_at IS NULL
		GROUP BY lt.id, lt.code, lt.name
		ORDER BY lt.name ASC
	`, claims.EmployeeID, claims.CompanyID)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "db_error", err.Error())
		return
	}
	defer rows.Close()

	type bal struct {
		LeaveTypeID uuid.UUID `json:"leave_type_id"`
		Code        string    `json:"code"`
		Name        string    `json:"name"`
		BalanceDays float64   `json:"balance_days"`
	}
	items := []bal{}
	for rows.Next() {
		var b bal
		if rows.Scan(&b.LeaveTypeID, &b.Code, &b.Name, &b.BalanceDays) == nil {
			items = append(items, b)
		}
	}
	httpx.JSON(w, http.StatusOK, items)
}

func (m *Module) listApplications(w http.ResponseWriter, r *http.Request) {
	claims, _ := auth.FromContext(r.Context())
	rows, err := m.db.Query(r.Context(), `
		SELECT la.id, e.first_name || ' ' || e.last_name, lt.name,
		       la.start_date::text, la.end_date::text, la.total_days::float8, la.reason, la.status
		FROM leave_applications la
		JOIN employees e ON e.id = la.employee_id
		JOIN leave_types lt ON lt.id = la.leave_type_id
		WHERE la.company_id = $1 AND ($2 OR la.employee_id = $3)
		ORDER BY la.created_at DESC
	`, claims.CompanyID, claims.IsAdmin(), claims.EmployeeID)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "db_error", err.Error())
		return
	}
	defer rows.Close()

	type appDTO struct {
		ID            uuid.UUID `json:"id"`
		EmployeeName  string    `json:"employee_name"`
		LeaveTypeName string    `json:"leave_type_name"`
		StartDate     string    `json:"start_date"`
		EndDate       string    `json:"end_date"`
		TotalDays     float64   `json:"total_days"`
		Reason        string    `json:"reason"`
		Status        string    `json:"status"`
	}
	items := []appDTO{}
	for rows.Next() {
		var a appDTO
		if rows.Scan(&a.ID, &a.EmployeeName, &a.LeaveTypeName, &a.StartDate, &a.EndDate, &a.TotalDays, &a.Reason, &a.Status) == nil {
			items = append(items, a)
		}
	}
	httpx.JSON(w, http.StatusOK, items)
}

func (m *Module) createApplication(w http.ResponseWriter, r *http.Request) {
	claims, _ := auth.FromContext(r.Context())
	var req struct {
		LeaveTypeID uuid.UUID `json:"leave_type_id"`
		StartDate   string    `json:"start_date"`
		EndDate     string    `json:"end_date"`
		Reason      string    `json:"reason"`
	}
	if err := httpx.Decode(r, &req); err != nil || req.LeaveTypeID == uuid.Nil || req.Reason == "" {
		httpx.Error(w, http.StatusBadRequest, "invalid_request", "leave_type_id, start_date, end_date, and reason are required")
		return
	}
	start, err1 := time.Parse("2006-01-02", req.StartDate)
	end, err2 := time.Parse("2006-01-02", req.EndDate)
	if err1 != nil || err2 != nil || end.Before(start) {
		httpx.Error(w, http.StatusBadRequest, "invalid_dates", "dates must be YYYY-MM-DD with end_date >= start_date")
		return
	}
	totalDays := end.Sub(start).Hours()/24 + 1

	var allowNegative bool
	var balance float64
	if err := m.db.QueryRow(r.Context(), `
		SELECT lt.allow_negative_balance, COALESCE(SUM(ll.days_delta), 0)::float8
		FROM leave_types lt
		LEFT JOIN leave_ledger ll ON ll.leave_type_id = lt.id AND ll.employee_id = $1 AND ll.period_year = $2
		WHERE lt.id = $3 AND lt.company_id = $4
		GROUP BY lt.allow_negative_balance
	`, claims.EmployeeID, start.Year(), req.LeaveTypeID, claims.CompanyID).Scan(&allowNegative, &balance); err != nil {
		httpx.Error(w, http.StatusNotFound, "leave_type_not_found", "invalid leave type")
		return
	}
	if !allowNegative && balance < totalDays {
		httpx.Error(w, http.StatusUnprocessableEntity, "insufficient_balance",
			fmt.Sprintf("available balance %.1f days is less than requested %.1f days", balance, totalDays))
		return
	}

	var id uuid.UUID
	err := m.db.QueryRow(r.Context(), `
		INSERT INTO leave_applications (tenant_id, company_id, employee_id, leave_type_id, start_date, end_date, total_days, reason, status, submitted_at)
		VALUES ($1, $2, $3, $4, $5, $6, $7, $8, 'submitted', NOW())
		RETURNING id
	`, claims.TenantID, claims.CompanyID, claims.EmployeeID, req.LeaveTypeID, start, end, totalDays, req.Reason).Scan(&id)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "create_failed", err.Error())
		return
	}
	httpx.JSON(w, http.StatusCreated, map[string]any{"id": id, "total_days": totalDays, "status": "submitted"})
}

func (m *Module) approveApplication(w http.ResponseWriter, r *http.Request) {
	claims, _ := auth.FromContext(r.Context())
	appID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "invalid_id", "invalid leave application uuid")
		return
	}

	err = database.WithTx(r.Context(), m.db, func(tx pgx.Tx) error {
		var empID, leaveTypeID uuid.UUID
		var totalDays float64
		var startDate time.Time
		var status string
		if err := tx.QueryRow(r.Context(), `
			SELECT employee_id, leave_type_id, total_days::float8, start_date, status
			FROM leave_applications WHERE id = $1 AND company_id = $2 FOR UPDATE
		`, appID, claims.CompanyID).Scan(&empID, &leaveTypeID, &totalDays, &startDate, &status); err != nil {
			return err
		}
		if status != "submitted" {
			return fmt.Errorf("cannot approve application in status %s", status)
		}

		var allowNegative bool
		var balance float64
		if err := tx.QueryRow(r.Context(), `
			SELECT lt.allow_negative_balance, COALESCE(SUM(ll.days_delta), 0)::float8
			FROM leave_types lt
			LEFT JOIN leave_ledger ll ON ll.leave_type_id = lt.id AND ll.employee_id = $1 AND ll.period_year = $2
			WHERE lt.id = $3 GROUP BY lt.allow_negative_balance
		`, empID, startDate.Year(), leaveTypeID).Scan(&allowNegative, &balance); err != nil {
			return err
		}
		if !allowNegative && balance < totalDays {
			return fmt.Errorf("insufficient leave balance (%.1f < %.1f)", balance, totalDays)
		}

		if _, err := tx.Exec(r.Context(), `
			INSERT INTO leave_ledger (tenant_id, company_id, employee_id, leave_type_id, leave_application_id, entry_type, days_delta, period_year, effective_date, notes, created_by)
			VALUES ($1, $2, $3, $4, $5, 'usage', $6, $7, $8, 'Approved leave application', $9)
		`, claims.TenantID, claims.CompanyID, empID, leaveTypeID, appID, -totalDays, startDate.Year(), startDate, claims.UserID); err != nil {
			return err
		}

		_, err := tx.Exec(r.Context(), `
			UPDATE leave_applications SET status = 'approved', decided_by = $1, decided_at = NOW(), updated_at = NOW()
			WHERE id = $2
		`, claims.UserID, appID)
		return err
	})
	if err != nil {
		httpx.Error(w, http.StatusUnprocessableEntity, "approve_failed", err.Error())
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]string{"status": "approved"})
}

func (m *Module) rejectApplication(w http.ResponseWriter, r *http.Request) {
	claims, _ := auth.FromContext(r.Context())
	appID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "invalid_id", "invalid uuid")
		return
	}
	tag, err := m.db.Exec(r.Context(), `
		UPDATE leave_applications SET status = 'rejected', decided_by = $1, decided_at = NOW(), updated_at = NOW()
		WHERE id = $2 AND company_id = $3 AND status = 'submitted'
	`, claims.UserID, appID, claims.CompanyID)
	if err != nil || tag.RowsAffected() == 0 {
		httpx.Error(w, http.StatusUnprocessableEntity, "reject_failed", "application not found or not submitted")
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]string{"status": "rejected"})
}
