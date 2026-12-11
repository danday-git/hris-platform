package employee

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
	r.Get("/employees", m.listEmployees)
	r.With(auth.RequireAdmin).Post("/employees", m.createEmployee)
	r.Get("/employees/{id}", m.getEmployee)
	r.With(auth.RequireAdmin).Post("/employees/{id}/transfer", m.transferEmployee)
	r.Get("/devices", m.listDevices)
	r.Get("/onboarding/tasks", m.listOnboardingTasks)
	r.Patch("/onboarding/tasks/{id}/toggle", m.toggleOnboardingTask)
}

type EmployeeDTO struct {
	ID                uuid.UUID `json:"id"`
	EmployeeNumber    string    `json:"employee_number"`
	FirstName         string    `json:"first_name"`
	LastName          string    `json:"last_name"`
	FullName          string    `json:"full_name"`
	WorkEmail         string    `json:"work_email"`
	Phone             string    `json:"phone"`
	DepartmentName    string    `json:"department_name"`
	DesignationName   string    `json:"designation_name"`
	BranchName        string    `json:"branch_name"`
	Status            string    `json:"status"`
	PTKPStatus        string    `json:"ptkp_status"`
	HireDate          string    `json:"hire_date"`
	MonthlyBaseSalary float64   `json:"monthly_base_salary,omitempty"`
}

func (m *Module) listEmployees(w http.ResponseWriter, r *http.Request) {
	claims, _ := auth.FromContext(r.Context())
	rows, err := m.db.Query(r.Context(), `
		SELECT e.id, e.employee_number, e.first_name, e.last_name, e.work_email, COALESCE(e.phone, ''),
		       COALESCE(d.name, ''), COALESCE(g.name, ''), COALESCE(b.name, ''),
		       e.status, e.ptkp_status, e.hire_date::text, e.monthly_base_salary::float8
		FROM employees e
		LEFT JOIN departments d ON d.id = e.department_id
		LEFT JOIN designations g ON g.id = e.designation_id
		LEFT JOIN branches b ON b.id = e.branch_id
		WHERE e.company_id = $1 AND e.deleted_at IS NULL
		ORDER BY e.employee_number ASC
	`, claims.CompanyID)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "db_error", err.Error())
		return
	}
	defer rows.Close()

	items := []EmployeeDTO{}
	for rows.Next() {
		var e EmployeeDTO
		if err := rows.Scan(&e.ID, &e.EmployeeNumber, &e.FirstName, &e.LastName, &e.WorkEmail, &e.Phone,
			&e.DepartmentName, &e.DesignationName, &e.BranchName, &e.Status, &e.PTKPStatus, &e.HireDate, &e.MonthlyBaseSalary); err == nil {
			e.FullName = e.FirstName + " " + e.LastName
			if !claims.IsAdmin() && e.ID != claims.EmployeeID {
				e.MonthlyBaseSalary = 0
			}
			items = append(items, e)
		}
	}
	httpx.JSON(w, http.StatusOK, items)
}

func (m *Module) getEmployee(w http.ResponseWriter, r *http.Request) {
	claims, _ := auth.FromContext(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "invalid_id", "invalid employee uuid")
		return
	}
	var e EmployeeDTO
	err = m.db.QueryRow(r.Context(), `
		SELECT e.id, e.employee_number, e.first_name, e.last_name, e.work_email, COALESCE(e.phone, ''),
		       COALESCE(d.name, ''), COALESCE(g.name, ''), COALESCE(b.name, ''),
		       e.status, e.ptkp_status, e.hire_date::text, e.monthly_base_salary::float8
		FROM employees e
		LEFT JOIN departments d ON d.id = e.department_id
		LEFT JOIN designations g ON g.id = e.designation_id
		LEFT JOIN branches b ON b.id = e.branch_id
		WHERE e.id = $1 AND e.company_id = $2 AND e.deleted_at IS NULL
	`, id, claims.CompanyID).Scan(&e.ID, &e.EmployeeNumber, &e.FirstName, &e.LastName, &e.WorkEmail, &e.Phone,
		&e.DepartmentName, &e.DesignationName, &e.BranchName, &e.Status, &e.PTKPStatus, &e.HireDate, &e.MonthlyBaseSalary)
	if err != nil {
		httpx.Error(w, http.StatusNotFound, "not_found", "employee not found")
		return
	}
	e.FullName = e.FirstName + " " + e.LastName
	if !claims.IsAdmin() && e.ID != claims.EmployeeID {
		e.MonthlyBaseSalary = 0
	}
	httpx.JSON(w, http.StatusOK, e)
}

func (m *Module) createEmployee(w http.ResponseWriter, r *http.Request) {
	claims, _ := auth.FromContext(r.Context())
	var req struct {
		FirstName         string     `json:"first_name"`
		LastName          string     `json:"last_name"`
		WorkEmail         string     `json:"work_email"`
		Phone             string     `json:"phone"`
		DepartmentID      *uuid.UUID `json:"department_id"`
		DesignationID     *uuid.UUID `json:"designation_id"`
		PTKPStatus        string     `json:"ptkp_status"`
		MonthlyBaseSalary float64    `json:"monthly_base_salary"`
	}
	if err := httpx.Decode(r, &req); err != nil || req.FirstName == "" || req.WorkEmail == "" {
		httpx.Error(w, http.StatusBadRequest, "invalid_request", "first_name and work_email are required")
		return
	}
	if req.PTKPStatus == "" {
		req.PTKPStatus = "TK/0"
	}

	if req.DepartmentID != nil {
		var ok bool
		if err := m.db.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM departments WHERE id = $1 AND company_id = $2 AND deleted_at IS NULL)`, *req.DepartmentID, claims.CompanyID).Scan(&ok); err != nil || !ok {
			httpx.Error(w, http.StatusBadRequest, "invalid_department", "department not found in company")
			return
		}
	}
	if req.DesignationID != nil {
		var ok bool
		if err := m.db.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM designations WHERE id = $1 AND company_id = $2 AND deleted_at IS NULL)`, *req.DesignationID, claims.CompanyID).Scan(&ok); err != nil || !ok {
			httpx.Error(w, http.StatusBadRequest, "invalid_designation", "designation not found in company")
			return
		}
	}

	var empID uuid.UUID
	empNum := fmt.Sprintf("RK-%04d", time.Now().Unix()%10000)

	err := database.WithTx(r.Context(), m.db, func(tx pgx.Tx) error {
		err := tx.QueryRow(r.Context(), `
			INSERT INTO employees (tenant_id, company_id, employee_number, first_name, last_name, work_email, phone, department_id, designation_id, ptkp_status, hire_date, status, monthly_base_salary, created_by)
			VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, CURRENT_DATE, 'onboarding', $11, $12)
			RETURNING id
		`, claims.TenantID, claims.CompanyID, empNum, req.FirstName, req.LastName, req.WorkEmail, req.Phone,
			req.DepartmentID, req.DesignationID, req.PTKPStatus, req.MonthlyBaseSalary, claims.UserID).Scan(&empID)
		if err != nil {
			return err
		}
		_, err = tx.Exec(r.Context(), `
			INSERT INTO employee_status_history (tenant_id, company_id, employee_id, event_type, effective_date, to_department_id, to_designation_id, to_status, notes, created_by)
			VALUES ($1, $2, $3, 'hired', CURRENT_DATE, $4, $5, 'onboarding', 'Initial hire', $6)
		`, claims.TenantID, claims.CompanyID, empID, req.DepartmentID, req.DesignationID, claims.UserID)
		return err
	})
	if err != nil {
		httpx.Error(w, http.StatusConflict, "create_failed", err.Error())
		return
	}
	httpx.JSON(w, http.StatusCreated, map[string]any{"id": empID, "employee_number": empNum})
}

// transferEmployee updates department/designation while preserving historical employment data.
func (m *Module) transferEmployee(w http.ResponseWriter, r *http.Request) {
	claims, _ := auth.FromContext(r.Context())
	empID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "invalid_id", "invalid employee uuid")
		return
	}
	var req struct {
		ToDepartmentID  *uuid.UUID `json:"to_department_id"`
		ToDesignationID *uuid.UUID `json:"to_designation_id"`
		EventType       string     `json:"event_type"` // transfer or promotion
		Notes           string     `json:"notes"`
	}
	if err := httpx.Decode(r, &req); err != nil {
		httpx.Error(w, http.StatusBadRequest, "invalid_request", "invalid payload")
		return
	}
	if req.EventType == "" {
		req.EventType = "transfer"
	}

	err = database.WithTx(r.Context(), m.db, func(tx pgx.Tx) error {
		var fromDept, fromDesig *uuid.UUID
		var status string
		if err := tx.QueryRow(r.Context(), `
			SELECT department_id, designation_id, status FROM employees
			WHERE id = $1 AND company_id = $2 AND deleted_at IS NULL FOR UPDATE
		`, empID, claims.CompanyID).Scan(&fromDept, &fromDesig, &status); err != nil {
			return err
		}
		if _, err := tx.Exec(r.Context(), `
			UPDATE employees SET department_id = COALESCE($1, department_id),
			       designation_id = COALESCE($2, designation_id), updated_at = NOW(), updated_by = $3
			WHERE id = $4
		`, req.ToDepartmentID, req.ToDesignationID, claims.UserID, empID); err != nil {
			return err
		}
		_, err := tx.Exec(r.Context(), `
			INSERT INTO employee_status_history (tenant_id, company_id, employee_id, event_type, effective_date, from_department_id, to_department_id, from_designation_id, to_designation_id, from_status, to_status, notes, created_by)
			VALUES ($1, $2, $3, $4, CURRENT_DATE, $5, COALESCE($6, $5), $7, COALESCE($8, $7), $9, $9, $10, $11)
		`, claims.TenantID, claims.CompanyID, empID, req.EventType, fromDept, req.ToDepartmentID, fromDesig, req.ToDesignationID, status, req.Notes, claims.UserID)
		return err
	})
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "transfer_failed", err.Error())
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]string{"status": "updated"})
}

func (m *Module) listDevices(w http.ResponseWriter, r *http.Request) {
	claims, _ := auth.FromContext(r.Context())
	rows, err := m.db.Query(r.Context(), `
		SELECT d.id, d.device_name, COALESCE(d.model_version, ''), COALESCE(d.serial_number, ''),
		       d.category, d.status, COALESCE(e.first_name || ' ' || e.last_name, 'Unassigned')
		FROM employee_devices d
		LEFT JOIN employees e ON e.id = d.employee_id
		WHERE d.company_id = $1
		ORDER BY d.created_at DESC
	`, claims.CompanyID)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "db_error", err.Error())
		return
	}
	defer rows.Close()

	type deviceDTO struct {
		ID           uuid.UUID `json:"id"`
		DeviceName   string    `json:"device_name"`
		ModelVersion string    `json:"model_version"`
		SerialNumber string    `json:"serial_number"`
		Category     string    `json:"category"`
		Status       string    `json:"status"`
		AssignedTo   string    `json:"assigned_to"`
	}
	items := []deviceDTO{}
	for rows.Next() {
		var d deviceDTO
		if rows.Scan(&d.ID, &d.DeviceName, &d.ModelVersion, &d.SerialNumber, &d.Category, &d.Status, &d.AssignedTo) == nil {
			items = append(items, d)
		}
	}
	httpx.JSON(w, http.StatusOK, items)
}

func (m *Module) listOnboardingTasks(w http.ResponseWriter, r *http.Request) {
	claims, _ := auth.FromContext(r.Context())
	rows, err := m.db.Query(r.Context(), `
		SELECT id, title, category, due_at, is_completed, sort_order
		FROM onboarding_tasks
		WHERE company_id = $1
		ORDER BY sort_order ASC, created_at ASC
	`, claims.CompanyID)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "db_error", err.Error())
		return
	}
	defer rows.Close()

	type taskDTO struct {
		ID          uuid.UUID  `json:"id"`
		Title       string     `json:"title"`
		Category    string     `json:"category"`
		DueAt       *time.Time `json:"due_at"`
		IsCompleted bool       `json:"is_completed"`
		SortOrder   int        `json:"sort_order"`
	}
	items := []taskDTO{}
	for rows.Next() {
		var t taskDTO
		if rows.Scan(&t.ID, &t.Title, &t.Category, &t.DueAt, &t.IsCompleted, &t.SortOrder) == nil {
			items = append(items, t)
		}
	}
	httpx.JSON(w, http.StatusOK, items)
}

func (m *Module) toggleOnboardingTask(w http.ResponseWriter, r *http.Request) {
	claims, _ := auth.FromContext(r.Context())
	id, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "invalid_id", "invalid task uuid")
		return
	}
	var isCompleted bool
	err = m.db.QueryRow(r.Context(), `
		UPDATE onboarding_tasks
		SET is_completed = NOT is_completed,
		    completed_at = CASE WHEN NOT is_completed THEN NOW() ELSE NULL END,
		    updated_at = NOW()
		WHERE id = $1 AND company_id = $2
		RETURNING is_completed
	`, id, claims.CompanyID).Scan(&isCompleted)
	if err != nil {
		httpx.Error(w, http.StatusNotFound, "not_found", "onboarding task not found")
		return
	}
	httpx.JSON(w, http.StatusOK, map[string]any{"id": id, "is_completed": isCompleted})
}
