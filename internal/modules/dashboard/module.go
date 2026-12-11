package dashboard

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
	r.Get("/dashboard/summary", m.summary)
}

func (m *Module) summary(w http.ResponseWriter, r *http.Request) {
	claims, _ := auth.FromContext(r.Context())
	ctx := r.Context()

	var empCount, openingCount, deptCount int
	_ = m.db.QueryRow(ctx, `SELECT COUNT(*) FROM employees WHERE company_id = $1 AND deleted_at IS NULL`, claims.CompanyID).Scan(&empCount)
	_ = m.db.QueryRow(ctx, `SELECT COUNT(*) FROM job_openings WHERE company_id = $1 AND status = 'open' AND deleted_at IS NULL`, claims.CompanyID).Scan(&openingCount)
	_ = m.db.QueryRow(ctx, `SELECT COUNT(*) FROM departments WHERE company_id = $1 AND deleted_at IS NULL`, claims.CompanyID).Scan(&deptCount)

	// Current user's employee profile
	var profile struct {
		ID            uuid.UUID `json:"id"`
		FullName      string    `json:"full_name"`
		Designation   string    `json:"designation"`
		MonthlySalary float64   `json:"monthly_salary"`
		Currency      string    `json:"currency"`
	}
	profile.Currency = "IDR"
	_ = m.db.QueryRow(ctx, `
		SELECT e.id, e.first_name || ' ' || e.last_name, COALESCE(g.name, 'HR Manager'), e.monthly_base_salary::float8
		FROM employees e
		LEFT JOIN designations g ON g.id = e.designation_id
		WHERE e.id = $1
	`, claims.EmployeeID).Scan(&profile.ID, &profile.FullName, &profile.Designation, &profile.MonthlySalary)

	// Onboarding tasks
	type taskItem struct {
		ID          uuid.UUID  `json:"id"`
		Title       string     `json:"title"`
		Category    string     `json:"category"`
		DueAt       *time.Time `json:"due_at"`
		IsCompleted bool       `json:"is_completed"`
	}
	tasks := []taskItem{}
	completedCount := 0
	tRows, err := m.db.Query(ctx, `
		SELECT id, title, category, due_at, is_completed
		FROM onboarding_tasks WHERE company_id = $1 ORDER BY sort_order ASC
	`, claims.CompanyID)
	if err == nil {
		defer tRows.Close()
		for tRows.Next() {
			var t taskItem
			if tRows.Scan(&t.ID, &t.Title, &t.Category, &t.DueAt, &t.IsCompleted) == nil {
				if t.IsCompleted {
					completedCount++
				}
				tasks = append(tasks, t)
			}
		}
	}
	onboardingPct := 0
	if len(tasks) > 0 {
		onboardingPct = (completedCount * 100) / len(tasks)
	}

	// Assigned devices
	type devItem struct {
		ID           uuid.UUID `json:"id"`
		DeviceName   string    `json:"device_name"`
		ModelVersion string    `json:"model_version"`
	}
	devices := []devItem{}
	dRows, err := m.db.Query(ctx, `
		SELECT id, device_name, COALESCE(model_version, '')
		FROM employee_devices WHERE employee_id = $1 AND status = 'assigned'
	`, claims.EmployeeID)
	if err == nil {
		defer dRows.Close()
		for dRows.Next() {
			var d devItem
			if dRows.Scan(&d.ID, &d.DeviceName, &d.ModelVersion) == nil {
				devices = append(devices, d)
			}
		}
	}

	// Weekly calendar events
	type calEvent struct {
		ID         uuid.UUID `json:"id"`
		Title      string    `json:"title"`
		Subtitle   string    `json:"subtitle"`
		EventType  string    `json:"event_type"`
		StartAt    time.Time `json:"start_at"`
		EndAt      time.Time `json:"end_at"`
		AccentTone string    `json:"accent_tone"`
	}
	events := []calEvent{}
	cRows, err := m.db.Query(ctx, `
		SELECT id, title, COALESCE(subtitle, ''), event_type, start_at, end_at, accent_tone
		FROM calendar_events WHERE company_id = $1 ORDER BY start_at ASC LIMIT 10
	`, claims.CompanyID)
	if err == nil {
		defer cRows.Close()
		for cRows.Next() {
			var ev calEvent
			if cRows.Scan(&ev.ID, &ev.Title, &ev.Subtitle, &ev.EventType, &ev.StartAt, &ev.EndAt, &ev.AccentTone) == nil {
				events = append(events, ev)
			}
		}
	}

	httpx.JSON(w, http.StatusOK, map[string]any{
		"counters": map[string]int{
			"employees":   empCount,
			"openings":    openingCount,
			"departments": deptCount,
		},
		"kpis": map[string]int{
			"interviews_pct":   18,
			"hired_pct":        24,
			"project_time_pct": 65,
			"output_pct":       12,
		},
		"profile": profile,
		"hiring_progress": map[string]any{
			"hires_this_month": 24,
			"growth_pct":       20,
			"daily":            []int{14, 21, 27, 21, 29, 24, 33},
		},
		"onboarding": map[string]any{
			"percent":   onboardingPct,
			"completed": completedCount,
			"total":     len(tasks),
			"tasks":     tasks,
		},
		"devices":         devices,
		"calendar_events": events,
	})
}
