package attendance

import (
	"net/http"
	"time"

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
	r.Get("/attendance", m.listAttendance)
	r.Get("/attendance/today", m.getTodayStatus)
	r.Post("/attendance/check-in", m.checkIn)
	r.Post("/attendance/check-out", m.checkOut)
}

type RecordDTO struct {
	ID              uuid.UUID  `json:"id"`
	EmployeeID      uuid.UUID  `json:"employee_id"`
	EmployeeName    string     `json:"employee_name"`
	AttendanceDate  string     `json:"attendance_date"`
	CheckInAt       *time.Time `json:"check_in_at"`
	CheckOutAt      *time.Time `json:"check_out_at"`
	WorkedMinutes   int        `json:"worked_minutes"`
	LateMinutes     int        `json:"late_minutes"`
	OvertimeMinutes int        `json:"overtime_minutes"`
	Status          string     `json:"status"`
}

func (m *Module) listAttendance(w http.ResponseWriter, r *http.Request) {
	claims, _ := auth.FromContext(r.Context())
	rows, err := m.db.Query(r.Context(), `
		SELECT a.id, a.employee_id, e.first_name || ' ' || e.last_name,
		       a.attendance_date::text, a.check_in_at, a.check_out_at,
		       a.worked_minutes, a.late_minutes, a.overtime_minutes, a.status
		FROM attendance_records a
		JOIN employees e ON e.id = a.employee_id
		WHERE a.company_id = $1
		ORDER BY a.attendance_date DESC, a.check_in_at DESC
		LIMIT 50
	`, claims.CompanyID)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "db_error", err.Error())
		return
	}
	defer rows.Close()

	items := []RecordDTO{}
	for rows.Next() {
		var rec RecordDTO
		if rows.Scan(&rec.ID, &rec.EmployeeID, &rec.EmployeeName, &rec.AttendanceDate,
			&rec.CheckInAt, &rec.CheckOutAt, &rec.WorkedMinutes, &rec.LateMinutes, &rec.OvertimeMinutes, &rec.Status) == nil {
			items = append(items, rec)
		}
	}
	httpx.JSON(w, http.StatusOK, items)
}

func (m *Module) getTodayStatus(w http.ResponseWriter, r *http.Request) {
	claims, _ := auth.FromContext(r.Context())
	var rec RecordDTO
	err := m.db.QueryRow(r.Context(), `
		SELECT a.id, a.employee_id, e.first_name || ' ' || e.last_name,
		       a.attendance_date::text, a.check_in_at, a.check_out_at,
		       a.worked_minutes, a.late_minutes, a.overtime_minutes, a.status
		FROM attendance_records a
		JOIN employees e ON e.id = a.employee_id
		WHERE a.employee_id = $1 AND a.attendance_date = CURRENT_DATE
	`, claims.EmployeeID).Scan(&rec.ID, &rec.EmployeeID, &rec.EmployeeName, &rec.AttendanceDate,
		&rec.CheckInAt, &rec.CheckOutAt, &rec.WorkedMinutes, &rec.LateMinutes, &rec.OvertimeMinutes, &rec.Status)
	if err != nil {
		httpx.JSON(w, http.StatusOK, map[string]any{
			"checked_in":     false,
			"worked_minutes": 0,
			"status":         "not_checked_in",
		})
		return
	}
	worked := rec.WorkedMinutes
	if rec.CheckInAt != nil && rec.CheckOutAt == nil {
		worked = int(time.Since(*rec.CheckInAt).Minutes())
	}
	httpx.JSON(w, http.StatusOK, map[string]any{
		"checked_in":     rec.CheckInAt != nil && rec.CheckOutAt == nil,
		"check_in_at":    rec.CheckInAt,
		"check_out_at":   rec.CheckOutAt,
		"worked_minutes": worked,
		"late_minutes":   rec.LateMinutes,
		"status":         rec.Status,
	})
}

func (m *Module) checkIn(w http.ResponseWriter, r *http.Request) {
	claims, _ := auth.FromContext(r.Context())
	if claims.EmployeeID == uuid.Nil {
		httpx.Error(w, http.StatusBadRequest, "no_employee", "current user has no linked employee record")
		return
	}

	now := time.Now()
	lateMinutes := 0
	status := "working"

	// Evaluate against assigned shift if present.
	var shiftID *uuid.UUID
	var startTime time.Time
	var grace int
	if err := m.db.QueryRow(r.Context(), `
		SELECT s.id, s.start_time, s.late_grace_minutes
		FROM shift_assignments sa
		JOIN shifts s ON s.id = sa.shift_id
		WHERE sa.employee_id = $1 AND sa.start_date <= CURRENT_DATE
		  AND (sa.end_date IS NULL OR sa.end_date >= CURRENT_DATE)
		ORDER BY sa.start_date DESC LIMIT 1
	`, claims.EmployeeID).Scan(&shiftID, &startTime, &grace); err == nil {
		shiftStart := time.Date(now.Year(), now.Month(), now.Day(), startTime.Hour(), startTime.Minute(), 0, 0, now.Location())
		if diff := int(now.Sub(shiftStart).Minutes()); diff > grace {
			lateMinutes = diff
		}
	}

	var id uuid.UUID
	err := m.db.QueryRow(r.Context(), `
		INSERT INTO attendance_records (tenant_id, company_id, employee_id, shift_id, attendance_date, check_in_at, late_minutes, status, source)
		VALUES ($1, $2, $3, $4, CURRENT_DATE, $5, $6, $7, 'app')
		ON CONFLICT (employee_id, attendance_date)
		DO UPDATE SET check_in_at = COALESCE(attendance_records.check_in_at, EXCLUDED.check_in_at),
		              check_out_at = NULL, status = 'working', updated_at = NOW()
		RETURNING id
	`, claims.TenantID, claims.CompanyID, claims.EmployeeID, shiftID, now, lateMinutes, status).Scan(&id)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "checkin_failed", err.Error())
		return
	}

	httpx.JSON(w, http.StatusOK, map[string]any{
		"id":           id,
		"check_in_at":  now,
		"late_minutes": lateMinutes,
		"status":       status,
	})
}

func (m *Module) checkOut(w http.ResponseWriter, r *http.Request) {
	claims, _ := auth.FromContext(r.Context())
	now := time.Now()
	var id uuid.UUID
	var checkIn time.Time
	var lateMin int
	err := m.db.QueryRow(r.Context(), `
		SELECT id, check_in_at, late_minutes FROM attendance_records
		WHERE employee_id = $1 AND attendance_date = CURRENT_DATE AND check_in_at IS NOT NULL
	`, claims.EmployeeID).Scan(&id, &checkIn, &lateMin)
	if err != nil {
		httpx.Error(w, http.StatusBadRequest, "not_checked_in", "no active check-in found for today")
		return
	}

	worked := int(now.Sub(checkIn).Minutes())
	if worked < 0 {
		worked = 0
	}
	overtime := 0
	if worked > 480 {
		overtime = worked - 480
	}
	finalStatus := "present"
	if lateMin > 0 {
		finalStatus = "late"
	}

	_, err = m.db.Exec(r.Context(), `
		UPDATE attendance_records
		SET check_out_at = $1, worked_minutes = $2, overtime_minutes = $3, status = $4, updated_at = NOW()
		WHERE id = $5
	`, now, worked, overtime, finalStatus, id)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "checkout_failed", err.Error())
		return
	}

	httpx.JSON(w, http.StatusOK, map[string]any{
		"id":               id,
		"check_out_at":     now,
		"worked_minutes":   worked,
		"overtime_minutes": overtime,
		"status":           finalStatus,
	})
}
