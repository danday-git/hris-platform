package payroll

import (
	"encoding/json"
	"math"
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

const (
	bpjsKesCap = 12_000_000.0
	bpjsJPCap  = 10_042_300.0
)

type SlipCalculation struct {
	BaseSalary      float64 `json:"base_salary"`
	OvertimePay     float64 `json:"overtime_pay"`
	THRAmount       float64 `json:"thr_amount"`
	GrossPay        float64 `json:"gross_pay"`
	BPJSKesEmployee float64 `json:"bpjs_kes_employee"`
	BPJSTKEmployee  float64 `json:"bpjs_tk_employee"`
	PPh21Tax        float64 `json:"pph21_tax"`
	TotalDeductions float64 `json:"total_deductions"`
	NetPay          float64 `json:"net_pay"`
	TERRatePercent  float64 `json:"ter_rate_percent"`
}

// CalculateIndonesiaPayroll computes deterministic Indonesia payroll:
// - BPJS Kesehatan employee: 1% capped at Rp 12,000,000
// - BPJS Ketenagakerjaan employee: JHT 2% + JP 1% (JP capped at Rp 10,042,300)
// - PPh 21 using PP 58/2023 TER (Tarif Efektif Rata-Rata) brackets by PTKP category
// - Optional prorated THR based on months of service (capped at 12/12)
func CalculateIndonesiaPayroll(baseSalary, overtimePay float64, ptkp string, includeTHR bool, tenureMonths int) SlipCalculation {
	thr := 0.0
	if includeTHR && tenureMonths > 0 {
		m := tenureMonths
		if m > 12 {
			m = 12
		}
		thr = math.Round(baseSalary * float64(m) / 12.0)
	}

	gross := baseSalary + overtimePay + thr

	bpjsKes := math.Round(math.Min(baseSalary, bpjsKesCap) * 0.01)
	bpjsJHT := math.Round(baseSalary * 0.02)
	bpjsJP := math.Round(math.Min(baseSalary, bpjsJPCap) * 0.01)
	bpjsTK := bpjsJHT + bpjsJP

	terRate := pph21TERRate(gross, ptkp)
	pph21 := math.Round(gross * terRate / 100.0)

	totalDed := bpjsKes + bpjsTK + pph21
	net := gross - totalDed

	return SlipCalculation{
		BaseSalary:      baseSalary,
		OvertimePay:     overtimePay,
		THRAmount:       thr,
		GrossPay:        gross,
		BPJSKesEmployee: bpjsKes,
		BPJSTKEmployee:  bpjsTK,
		PPh21Tax:        pph21,
		TotalDeductions: totalDed,
		NetPay:          net,
		TERRatePercent:  terRate,
	}
}

// shortcut: simplified PP 58/2023 TER brackets; replace with DB-backed tariff table when tax rules update.
func pph21TERRate(gross float64, ptkp string) float64 {
	// Category A: TK/0, TK/1, K/0 | Category B: TK/2, TK/3, K/1, K/2 | Category C: K/3
	cat := "A"
	switch ptkp {
	case "TK/2", "TK/3", "K/1", "K/2":
		cat = "B"
	case "K/3":
		cat = "C"
	}

	switch cat {
	case "A":
		switch {
		case gross <= 5_400_000:
			return 0
		case gross <= 7_500_000:
			return 1.25
		case gross <= 10_050_000:
			return 2.0
		case gross <= 15_100_000:
			return 6.0
		case gross <= 25_000_000:
			return 10.0
		case gross <= 35_000_000:
			return 14.0
		default:
			return 18.0
		}
	case "B":
		switch {
		case gross <= 6_200_000:
			return 0
		case gross <= 9_200_000:
			return 1.5
		case gross <= 14_600_000:
			return 5.0
		case gross <= 25_000_000:
			return 9.0
		case gross <= 35_000_000:
			return 13.0
		default:
			return 17.0
		}
	default: // C
		switch {
		case gross <= 6_600_000:
			return 0
		case gross <= 10_950_000:
			return 2.0
		case gross <= 25_000_000:
			return 8.0
		case gross <= 35_000_000:
			return 12.0
		default:
			return 16.0
		}
	}
}

type Module struct {
	db *pgxpool.Pool
}

func New(db *pgxpool.Pool) *Module { return &Module{db: db} }

func (m *Module) RegisterRoutes(r chi.Router) {
	r.With(auth.RequireAdmin).Get("/payroll", m.listPayrollEntries)
	r.With(auth.RequireAdmin).Post("/payroll/process", m.processPayroll)
	r.Get("/payroll/slips", m.listSalarySlips)
}

func (m *Module) listPayrollEntries(w http.ResponseWriter, r *http.Request) {
	claims, _ := auth.FromContext(r.Context())
	rows, err := m.db.Query(r.Context(), `
		SELECT id, period_year, period_month, payroll_type, status,
		       total_gross::float8, total_deductions::float8, total_net::float8
		FROM payroll_entries WHERE company_id = $1
		ORDER BY period_year DESC, period_month DESC
	`, claims.CompanyID)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "db_error", err.Error())
		return
	}
	defer rows.Close()

	type entry struct {
		ID              uuid.UUID `json:"id"`
		PeriodYear      int       `json:"period_year"`
		PeriodMonth     int       `json:"period_month"`
		PayrollType     string    `json:"payroll_type"`
		Status          string    `json:"status"`
		TotalGross      float64   `json:"total_gross"`
		TotalDeductions float64   `json:"total_deductions"`
		TotalNet        float64   `json:"total_net"`
	}
	items := []entry{}
	for rows.Next() {
		var e entry
		if rows.Scan(&e.ID, &e.PeriodYear, &e.PeriodMonth, &e.PayrollType, &e.Status, &e.TotalGross, &e.TotalDeductions, &e.TotalNet) == nil {
			items = append(items, e)
		}
	}
	httpx.JSON(w, http.StatusOK, items)
}

func (m *Module) processPayroll(w http.ResponseWriter, r *http.Request) {
	claims, _ := auth.FromContext(r.Context())
	now := time.Now()
	var req struct {
		PeriodYear  int  `json:"period_year"`
		PeriodMonth int  `json:"period_month"`
		IncludeTHR  bool `json:"include_thr"`
	}
	_ = httpx.Decode(r, &req)
	if req.PeriodYear == 0 {
		req.PeriodYear = now.Year()
	}
	if req.PeriodMonth == 0 {
		req.PeriodMonth = int(now.Month())
	}

	var entryID uuid.UUID
	var totalGross, totalDed, totalNet float64
	slipCount := 0

	err := database.WithTx(r.Context(), m.db, func(tx pgx.Tx) error {
		payrollType := "monthly"
		if req.IncludeTHR {
			payrollType = "thr"
		}
		err := tx.QueryRow(r.Context(), `
			INSERT INTO payroll_entries (tenant_id, company_id, period_year, period_month, payroll_type, status, created_by)
			VALUES ($1, $2, $3, $4, $5, 'processing', $6)
			ON CONFLICT (company_id, period_year, period_month, payroll_type)
			DO UPDATE SET status = 'processing', updated_at = NOW()
			RETURNING id
		`, claims.TenantID, claims.CompanyID, req.PeriodYear, req.PeriodMonth, payrollType, claims.UserID).Scan(&entryID)
		if err != nil {
			return err
		}

		rows, err := tx.Query(r.Context(), `
			SELECT id, monthly_base_salary::float8, ptkp_status, hire_date
			FROM employees
			WHERE company_id = $1 AND deleted_at IS NULL AND status IN ('active', 'probation', 'onboarding')
		`, claims.CompanyID)
		if err != nil {
			return err
		}
		type empRow struct {
			id       uuid.UUID
			base     float64
			ptkp     string
			hireDate time.Time
		}
		var emps []empRow
		for rows.Next() {
			var e empRow
			if err := rows.Scan(&e.id, &e.base, &e.ptkp, &e.hireDate); err == nil {
				emps = append(emps, e)
			}
		}
		rows.Close()

		for _, e := range emps {
			tenureMonths := int(now.Sub(e.hireDate).Hours() / (24 * 30))
			if tenureMonths < 1 {
				tenureMonths = 1
			}
			calc := CalculateIndonesiaPayroll(e.base, 0, e.ptkp, req.IncludeTHR, tenureMonths)
			breakdown, _ := json.Marshal(calc)

			_, err := tx.Exec(r.Context(), `
				INSERT INTO salary_slips (tenant_id, company_id, payroll_entry_id, employee_id, period_year, period_month,
				                          base_salary, overtime_pay, thr_amount, gross_pay, bpjs_kes_employee, bpjs_tk_employee,
				                          pph21_tax, net_pay, breakdown_json, status)
				VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10, $11, $12, $13, $14, $15, 'submitted')
				ON CONFLICT (payroll_entry_id, employee_id)
				DO UPDATE SET gross_pay = EXCLUDED.gross_pay, bpjs_kes_employee = EXCLUDED.bpjs_kes_employee,
				              bpjs_tk_employee = EXCLUDED.bpjs_tk_employee, pph21_tax = EXCLUDED.pph21_tax,
				              net_pay = EXCLUDED.net_pay, breakdown_json = EXCLUDED.breakdown_json, status = 'submitted'
			`, claims.TenantID, claims.CompanyID, entryID, e.id, req.PeriodYear, req.PeriodMonth,
				calc.BaseSalary, calc.OvertimePay, calc.THRAmount, calc.GrossPay, calc.BPJSKesEmployee, calc.BPJSTKEmployee,
				calc.PPh21Tax, calc.NetPay, breakdown)
			if err != nil {
				return err
			}
			totalGross += calc.GrossPay
			totalDed += calc.TotalDeductions
			totalNet += calc.NetPay
			slipCount++
		}

		_, err = tx.Exec(r.Context(), `
			UPDATE payroll_entries
			SET status = 'submitted', total_gross = $1, total_deductions = $2, total_net = $3, submitted_at = NOW(), updated_at = NOW()
			WHERE id = $4
		`, totalGross, totalDed, totalNet, entryID)
		return err
	})
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "payroll_failed", err.Error())
		return
	}

	httpx.JSON(w, http.StatusOK, map[string]any{
		"payroll_entry_id": entryID,
		"slips_generated":  slipCount,
		"total_gross":      totalGross,
		"total_deductions": totalDed,
		"total_net":        totalNet,
	})
}

func (m *Module) listSalarySlips(w http.ResponseWriter, r *http.Request) {
	claims, _ := auth.FromContext(r.Context())
	query := `
		SELECT s.id, e.first_name || ' ' || e.last_name, s.period_year, s.period_month,
		       s.base_salary::float8, s.thr_amount::float8, s.gross_pay::float8,
		       s.bpjs_kes_employee::float8, s.bpjs_tk_employee::float8, s.pph21_tax::float8, s.net_pay::float8, s.status
		FROM salary_slips s
		JOIN employees e ON e.id = s.employee_id
		WHERE s.company_id = $1 AND ($2 OR s.employee_id = $3)
		ORDER BY s.period_year DESC, s.period_month DESC, e.first_name ASC
	`
	rows, err := m.db.Query(r.Context(), query, claims.CompanyID, claims.IsAdmin(), claims.EmployeeID)
	if err != nil {
		httpx.Error(w, http.StatusInternalServerError, "db_error", err.Error())
		return
	}
	defer rows.Close()

	type slip struct {
		ID              uuid.UUID `json:"id"`
		EmployeeName    string    `json:"employee_name"`
		PeriodYear      int       `json:"period_year"`
		PeriodMonth     int       `json:"period_month"`
		BaseSalary      float64   `json:"base_salary"`
		THRAmount       float64   `json:"thr_amount"`
		GrossPay        float64   `json:"gross_pay"`
		BPJSKesEmployee float64   `json:"bpjs_kes_employee"`
		BPJSTKEmployee  float64   `json:"bpjs_tk_employee"`
		PPh21Tax        float64   `json:"pph21_tax"`
		NetPay          float64   `json:"net_pay"`
		Status          string    `json:"status"`
	}
	items := []slip{}
	for rows.Next() {
		var s slip
		if rows.Scan(&s.ID, &s.EmployeeName, &s.PeriodYear, &s.PeriodMonth, &s.BaseSalary, &s.THRAmount,
			&s.GrossPay, &s.BPJSKesEmployee, &s.BPJSTKEmployee, &s.PPh21Tax, &s.NetPay, &s.Status) == nil {
			items = append(items, s)
		}
	}
	httpx.JSON(w, http.StatusOK, items)
}
