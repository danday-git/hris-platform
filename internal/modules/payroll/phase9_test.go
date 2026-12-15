package payroll_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/danday-git/hris-platform/internal/app"
	"github.com/danday-git/hris-platform/internal/config"
	"github.com/danday-git/hris-platform/internal/infrastructure/database"
	"github.com/danday-git/hris-platform/internal/infrastructure/email"
	"github.com/danday-git/hris-platform/internal/infrastructure/metrics"
	"github.com/danday-git/hris-platform/internal/modules/iam"
	"github.com/danday-git/hris-platform/internal/modules/iam/security"
	"github.com/danday-git/hris-platform/internal/modules/payroll"
	"github.com/google/uuid"
	"github.com/rs/zerolog"
)

func fptr(v float64) *float64 { return &v }

// TestPayrollEngineAll13ScenariosUnit validates deterministic Indonesian payroll math with zero hardcoded rates.
func TestPayrollEngineAll13ScenariosUnit(t *testing.T) {
	brackets := []payroll.TaxBracket{
		{ID: "t1", Scheme: "pph21_ter", TERCategory: "A", MinIncome: 0, MaxIncome: fptr(5400000), RatePercent: 0},
		{ID: "t2", Scheme: "pph21_ter", TERCategory: "A", MinIncome: 5400001, MaxIncome: fptr(15000000), RatePercent: 5},
		{ID: "t3", Scheme: "pph21_ter", TERCategory: "A", MinIncome: 15000001, MaxIncome: nil, RatePercent: 10},
		{ID: "t4", Scheme: "pph21_ter", TERCategory: "B", MinIncome: 0, MaxIncome: fptr(15000000), RatePercent: 3},
	}
	bpjs := []payroll.BPJSRate{
		{ID: "b1", ProgramCode: "bpjs_kes", EmployerRatePercent: 4, EmployeeRatePercent: 1, WageCapAmount: fptr(12000000)},
		{ID: "b2", ProgramCode: "jht", EmployerRatePercent: 3.7, EmployeeRatePercent: 2},
		{ID: "b3", ProgramCode: "jp", EmployerRatePercent: 2, EmployeeRatePercent: 1, WageCapAmount: fptr(10042300)},
		{ID: "b4", ProgramCode: "jkk_low", EmployerRatePercent: 0.24, EmployeeRatePercent: 0},
		{ID: "b5", ProgramCode: "jkm", EmployerRatePercent: 0.30, EmployeeRatePercent: 0},
	}
	pStart := time.Date(2026, 3, 1, 0, 0, 0, 0, time.UTC)
	pEnd := time.Date(2026, 3, 31, 0, 0, 0, 0, time.UTC)

	// 1. Monthly salary + BPJS wage cap + PPh 21 TER Gross
	r1 := payroll.Calculate(payroll.CalculationInput{
		BaseSalary: 15000000, PTKPStatus: "TK/0", TaxMethod: "gross",
		PeriodStart: pStart, PeriodEnd: pEnd, HireDate: time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC),
		TaxBrackets: brackets, BPJSRates: bpjs,
	})
	// BPJS Kes capped at 12M -> emp=120k, er=480k; JHT emp=300k; JP capped at 10,042,300 -> emp=100,423 => total emp=520,423
	if r1.BPJSEmployeeTotal != 520423 {
		t.Fatalf("BPJS cap mismatch: got %.2f want 520423", r1.BPJSEmployeeTotal)
	}
	if r1.PPh21Tax <= 0 || r1.NetPay >= r1.GrossPay {
		t.Fatalf("expected PPh21 > 0 and net < gross: %+v", r1)
	}

	// 2. Net tax method vs Gross-Up tax method
	rNet := payroll.Calculate(payroll.CalculationInput{
		BaseSalary: 10000000, PTKPStatus: "K/1", TaxMethod: "net",
		PeriodStart: pStart, PeriodEnd: pEnd, HireDate: time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC),
		TaxBrackets: brackets, BPJSRates: bpjs,
	})
	if rNet.TERCategory != "B" || rNet.NetPay != rNet.GrossPay-rNet.BPJSEmployeeTotal {
		t.Fatalf("net tax method should not deduct PPh21 from net: %+v", rNet)
	}
	rGrossUp := payroll.Calculate(payroll.CalculationInput{
		BaseSalary: 10000000, PTKPStatus: "K/1", TaxMethod: "gross_up",
		PeriodStart: pStart, PeriodEnd: pEnd, HireDate: time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC),
		TaxBrackets: brackets, BPJSRates: bpjs,
	})
	if rGrossUp.GrossPay <= 10000000 {
		t.Fatalf("gross_up must add PPh21 tax allowance to gross: %+v", rGrossUp)
	}

	// 3. Prorated salary (mid-month hire on Mar 16) & Termination (terminated Mar 13)
	rProrated := payroll.Calculate(payroll.CalculationInput{
		BaseSalary: 11000000, PTKPStatus: "TK/0", TaxMethod: "gross",
		PeriodStart: pStart, PeriodEnd: pEnd, HireDate: time.Date(2026, 3, 16, 0, 0, 0, 0, time.UTC),
		TaxBrackets: brackets, BPJSRates: bpjs,
	})
	if rProrated.ProrationFactor >= 1.0 || rProrated.ProratedBase >= 11000000 {
		t.Fatalf("expected prorated base < 11M for mid-month hire, got %.2f (factor %.4f)", rProrated.ProratedBase, rProrated.ProrationFactor)
	}
	term := time.Date(2026, 3, 13, 0, 0, 0, 0, time.UTC)
	rTerm := payroll.Calculate(payroll.CalculationInput{
		BaseSalary: 11000000, PTKPStatus: "TK/0", TaxMethod: "gross",
		PeriodStart: pStart, PeriodEnd: pEnd, HireDate: time.Date(2024, 1, 1, 0, 0, 0, 0, time.UTC), TerminationDate: &term,
		TaxBrackets: brackets, BPJSRates: bpjs,
	})
	if rTerm.ProrationFactor >= 1.0 || rTerm.ProratedBase >= 11000000 {
		t.Fatalf("expected terminated employee proration < 1.0, got %.4f", rTerm.ProrationFactor)
	}

	// 4. Overtime (120 mins = 2 hrs => 1.5 + 2.0 = 3.5x hourly) + Unpaid Leave (2 days) + THR (6 months -> 6/12) + Adjustment
	rFull := payroll.Calculate(payroll.CalculationInput{
		BaseSalary: 10000000, PTKPStatus: "TK/0", TaxMethod: "gross",
		PeriodStart: pStart, PeriodEnd: pEnd, HireDate: time.Date(2025, 9, 15, 0, 0, 0, 0, time.UTC),
		OvertimeMinutes: 120, UnpaidLeaveDays: 2, IncludeTHR: true,
		StructureItems: []payroll.ComponentInput{
			{Code: "MEAL", Name: "Meal Allowance", ComponentType: "earning", Amount: 2000000, IsTaxable: true, IsFixedForTHR: true, IsBPJSBase: true},
		},
		Adjustments: []payroll.ComponentInput{
			{Code: "BONUS", Name: "Spot Bonus", ComponentType: "earning", Amount: 1000000, IsTaxable: true},
		},
		TaxBrackets: brackets, BPJSRates: bpjs,
	})
	if rFull.OvertimePay <= 0 || rFull.UnpaidDeduction <= 0 || rFull.THRAmount != 6000000 {
		t.Fatalf("expected overtime>0, unpaid>0, prorated THR=6,000,000 (6/12 of 12M), got ot=%.2f unpaid=%.2f thr=%.2f", rFull.OvertimePay, rFull.UnpaidDeduction, rFull.THRAmount)
	}

	// 5. Historical reproducibility: running Calculate twice with identical inputs yields identical NetPay & JSON
	rReplay := payroll.Calculate(rFull.Inputs)
	if rReplay.NetPay != rFull.NetPay || rReplay.PPh21Tax != rFull.PPh21Tax {
		t.Fatalf("payroll calculation must be 100%% deterministic")
	}
}

// TestPhase9PayrollIntegration validates end-to-end DB config, multi-structure runs, recalculation, finalization immutability & slips.
func TestPhase9PayrollIntegration(t *testing.T) {
	dbURL := os.Getenv("TEST_DATABASE_URL")
	if dbURL == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping Phase 9 PostgreSQL integration test")
	}
	ctx := context.Background()
	mg, err := database.NewMigrator(dbURL, "../../../migrations")
	if err != nil {
		t.Fatalf("migrator: %v", err)
	}
	if err := mg.Up(); err != nil {
		t.Fatalf("migrate up: %v", err)
	}
	_ = mg.Close()

	pg, err := database.NewPostgres(ctx, config.DatabaseConfig{
		URL: dbURL, MaxConns: 4, MinConns: 1, ConnectTimeout: 5 * time.Second,
		MaxConnLifetime: 5 * time.Minute, MaxConnIdleTime: time.Minute, HealthCheckPeriod: 30 * time.Second,
	})
	if err != nil {
		t.Fatalf("postgres: %v", err)
	}
	defer pg.Close()

	cfg := &config.Config{
		App:       config.AppConfig{Name: "rukuno-test", Environment: "development"},
		HTTP:      config.HTTPConfig{MaxBodyBytes: 1 << 20},
		RateLimit: config.RateLimitConfig{Enabled: false},
		Auth: config.AuthConfig{
			JWTSecret: "phase9-payroll-test-secret-0123456789abcdef", JWTIssuer: "rukuno",
			AccessTokenTTL: 15 * time.Minute, RefreshTokenTTL: 24 * time.Hour, SessionTTL: 24 * time.Hour,
			PasswordResetTTL: 15 * time.Minute, PasswordMinLength: 8,
			LockoutMaxAttempts: 5, LockoutWindow: 15 * time.Minute, LockoutDuration: 15 * time.Minute,
			LoginRateLimitMax: 100, LoginRateLimitWindow: time.Minute,
		},
	}
	logger := zerolog.Nop()
	emailSvc, _ := email.New(config.EmailConfig{Driver: "log", FromAddress: "noreply@rukuno.local", FromName: "Rukuno"}, logger)
	iamMod, err := iam.NewModule(pg, nil, cfg, emailSvc, logger)
	if err != nil {
		t.Fatalf("iam: %v", err)
	}
	payMod := payroll.NewModule(pg, iamMod.Audit, iamMod.Middleware)
	router := app.BuildRouter(cfg, logger, metrics.New(), pg, nil, iamMod, payMod)

	slug := "p9-" + uuid.NewString()[:8]
	var tenantID, companyID, emp1ID, emp2ID, userID, roleID uuid.UUID
	_ = pg.Pool.QueryRow(ctx, `INSERT INTO tenants (slug, name) VALUES ($1, 'Phase9 Tenant') RETURNING id`, slug).Scan(&tenantID)
	_ = pg.Pool.QueryRow(ctx, `INSERT INTO companies (tenant_id, code, name) VALUES ($1, $2, 'PT Rukuno Pay') RETURNING id`, tenantID, "P"+slug[3:7]).Scan(&companyID)
	_ = pg.Pool.QueryRow(ctx, `INSERT INTO employees (tenant_id, company_id, employee_number, first_name, last_name, work_email, hire_date, ptkp_status, status) VALUES ($1,$2,$3,'Budi','Santoso',$4,'2024-01-01','TK/0','active') RETURNING id`, tenantID, companyID, "E1-"+slug[3:7], "budi-"+slug+"@rukuno.io").Scan(&emp1ID)
	_ = pg.Pool.QueryRow(ctx, `INSERT INTO employees (tenant_id, company_id, employee_number, first_name, last_name, work_email, hire_date, termination_date, ptkp_status, status) VALUES ($1,$2,$3,'Rina','Wijaya',$4,'2024-01-01','2026-04-15','K/1','terminated') RETURNING id`, tenantID, companyID, "E2-"+slug[3:7], "rina-"+slug+"@rukuno.io").Scan(&emp2ID)
	hash, _ := security.HashPassword("PayPass123!", security.DefaultArgon2Params())
	_ = pg.Pool.QueryRow(ctx, `INSERT INTO users (tenant_id, email, password_hash, full_name, is_active) VALUES ($1,$2,$3,'Payroll Admin',true) RETURNING id`, tenantID, "pay-"+slug+"@rukuno.io", hash).Scan(&userID)
	_ = pg.Pool.QueryRow(ctx, `INSERT INTO roles (tenant_id, data_scope, code, name) VALUES ($1, 'company', 'pay_admin', 'Payroll Admin') RETURNING id`, tenantID).Scan(&roleID)
	for _, code := range []string{payroll.PermPayrollRead, payroll.PermPayrollWrite, payroll.PermPayrollApprove, payroll.PermPayrollFinalize} {
		var pid uuid.UUID
		_ = pg.Pool.QueryRow(ctx, `INSERT INTO permissions (code, module, action, description) VALUES ($1, 'payroll', $2, $3) ON CONFLICT (code) DO UPDATE SET description=EXCLUDED.description RETURNING id`, code, code, code).Scan(&pid)
		_, _ = pg.Pool.Exec(ctx, `INSERT INTO role_permissions (role_id, permission_id) VALUES ($1,$2) ON CONFLICT DO NOTHING`, roleID, pid)
	}
	_, _ = pg.Pool.Exec(ctx, `INSERT INTO user_roles (tenant_id, user_id, role_id, company_id) VALUES ($1,$2,$3,$4)`, tenantID, userID, roleID, companyID)

	doReq := func(method, path, token string, body any) *httptest.ResponseRecorder {
		var buf bytes.Buffer
		if body != nil {
			_ = json.NewEncoder(&buf).Encode(body)
		}
		req := httptest.NewRequest(method, path, &buf)
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Company-ID", companyID.String())
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}

	loginRec := doReq(http.MethodPost, "/api/v1/auth/login", "", map[string]any{"tenant_slug": slug, "email": "pay-" + slug + "@rukuno.io", "password": "PayPass123!"})
	var loginEnv struct {
		Data struct {
			AccessToken string `json:"access_token"`
		} `json:"data"`
	}
	_ = json.Unmarshal(loginRec.Body.Bytes(), &loginEnv)
	tok := loginEnv.Data.AccessToken

	// 1. Configure effective-dated PPh 21 TER & BPJS rates in DB
	_ = doReq(http.MethodPost, "/api/v1/payroll/tax-configs", tok, map[string]any{"scheme": "pph21_ter", "ter_category": "A", "min_income": 0, "max_income": 25000000, "rate_percent": 5, "effective_from": "2024-01-01", "regulation_ref": "PP 58/2023"})
	_ = doReq(http.MethodPost, "/api/v1/payroll/tax-configs", tok, map[string]any{"scheme": "pph21_ter", "ter_category": "B", "min_income": 0, "max_income": 50000000, "rate_percent": 3, "effective_from": "2024-01-01", "regulation_ref": "Test rate including THR"})
	_ = doReq(http.MethodPost, "/api/v1/payroll/bpjs-configs", tok, map[string]any{"program_code": "bpjs_kes", "employer_rate_percent": 4, "employee_rate_percent": 1, "wage_cap_amount": 12000000, "effective_from": "2024-01-01"})
	_ = doReq(http.MethodPost, "/api/v1/payroll/bpjs-configs", tok, map[string]any{"program_code": "jht", "employer_rate_percent": 3.7, "employee_rate_percent": 2, "effective_from": "2024-01-01"})

	// 2. Create Components & 2 Different Salary Structures + Assignments
	compRec := doReq(http.MethodPost, "/api/v1/payroll/components", tok, map[string]any{
		"code": "TRANSPORT", "name": "Transport Allowance", "component_type": "earning", "is_taxable": true, "is_fixed_for_thr": true, "is_bpjs_base": true,
	})
	var compEnv struct {
		Data struct {
			ID uuid.UUID `json:"id"`
		} `json:"data"`
	}
	_ = json.Unmarshal(compRec.Body.Bytes(), &compEnv)

	st1Rec := doReq(http.MethodPost, "/api/v1/payroll/structures", tok, map[string]any{
		"code": "STAFF_ID", "name": "Staff Structure", "components": []map[string]any{{"salary_component_id": compEnv.Data.ID, "calculation_type": "fixed", "amount": 1000000}},
	})
	var st1Env struct {
		Data struct {
			ID uuid.UUID `json:"id"`
		} `json:"data"`
	}
	_ = json.Unmarshal(st1Rec.Body.Bytes(), &st1Env)

	st2Rec := doReq(http.MethodPost, "/api/v1/payroll/structures", tok, map[string]any{
		"code": "EXEC_ID", "name": "Executive Structure", "components": []map[string]any{{"salary_component_id": compEnv.Data.ID, "calculation_type": "percent_of_base", "percentage": 10}},
	})
	var st2Env struct {
		Data struct {
			ID uuid.UUID `json:"id"`
		} `json:"data"`
	}
	_ = json.Unmarshal(st2Rec.Body.Bytes(), &st2Env)

	_ = doReq(http.MethodPost, "/api/v1/payroll/assignments", tok, map[string]any{"employee_id": emp1ID, "salary_structure_id": st1Env.Data.ID, "base_salary": 10000000, "tax_method": "gross", "effective_from": "2026-01-01"})
	_ = doReq(http.MethodPost, "/api/v1/payroll/assignments", tok, map[string]any{"employee_id": emp2ID, "salary_structure_id": st2Env.Data.ID, "base_salary": 20000000, "tax_method": "gross", "effective_from": "2026-01-01"})

	// 3. Period + Adjustment + Run (with THR) -> Calculate -> Recalculate -> Submit -> Approve -> Finalize
	perRec := doReq(http.MethodPost, "/api/v1/payroll/periods", tok, map[string]any{
		"code": "2026-04", "name": "April 2026", "start_date": "2026-04-01", "end_date": "2026-04-30", "pay_date": "2026-04-28",
	})
	var perEnv struct {
		Data struct {
			ID uuid.UUID `json:"id"`
		} `json:"data"`
	}
	_ = json.Unmarshal(perRec.Body.Bytes(), &perEnv)

	_ = doReq(http.MethodPost, "/api/v1/payroll/adjustments", tok, map[string]any{
		"employee_id": emp1ID, "payroll_period_id": perEnv.Data.ID, "salary_component_id": compEnv.Data.ID,
		"adjustment_type": "bonus", "amount": 500000, "reason": "Quarterly bonus",
	})

	runRec := doReq(http.MethodPost, "/api/v1/payroll/runs", tok, map[string]any{
		"payroll_period_id": perEnv.Data.ID, "run_code": "RUN-2026-04", "run_type": "regular", "include_thr": true,
	})
	if runRec.Code != http.StatusCreated {
		t.Fatalf("create run failed %d: %s", runRec.Code, runRec.Body.String())
	}
	var runEnv struct {
		Data struct {
			ID uuid.UUID `json:"id"`
		} `json:"data"`
	}
	_ = json.Unmarshal(runRec.Body.Bytes(), &runEnv)
	runID := runEnv.Data.ID

	action := func(id uuid.UUID, name string, want int) {
		t.Helper()
		r := doReq(http.MethodPost, "/api/v1/payroll/runs/"+id.String()+"/"+name, tok, nil)
		if r.Code != want {
			t.Fatalf("%s: got %d, want %d: %s", name, r.Code, want, r.Body.String())
		}
	}
	exec := func(sql string, args ...any) {
		t.Helper()
		if _, err := pg.Pool.Exec(ctx, sql, args...); err != nil {
			t.Fatal(err)
		}
	}
	action(runID, "submit", 422)
	exec(`UPDATE payroll_runs SET status='processing' WHERE id=$1`, runID)
	action(runID, "submit", 409)
	exec(`UPDATE payroll_runs SET status='draft' WHERE id=$1`, runID)
	exec(`UPDATE bpjs_configurations SET effective_from='2027-01-01' WHERE company_id=$1`, companyID)
	action(runID, "calculate", 400)
	exec(`UPDATE bpjs_configurations SET effective_from='2024-01-01' WHERE company_id=$1`, companyID)
	exec(`UPDATE tax_configurations SET max_income=1 WHERE company_id=$1 AND ter_category='A'`, companyID)
	action(runID, "calculate", 400)
	exec(`UPDATE tax_configurations SET max_income=25000000 WHERE company_id=$1 AND ter_category='A'`, companyID)
	exec(`UPDATE salary_assignments SET effective_from='2026-05-01' WHERE company_id=$1`, companyID)
	action(runID, "calculate", 400)
	exec(`UPDATE salary_assignments SET effective_from='2026-04-15' WHERE company_id=$1`, companyID)
	action(runID, "calculate", 400)
	exec(`UPDATE salary_assignments SET effective_from='2026-01-01' WHERE company_id=$1`, companyID)

	// Calculate & Recalculate idempotently while draft/processing!
	for i := 0; i < 2; i++ {
		calcRec := doReq(http.MethodPost, fmt.Sprintf("/api/v1/payroll/runs/%s/calculate", runID), tok, nil)
		if calcRec.Code != http.StatusOK {
			t.Fatalf("calculate run attempt %d failed %d: %s", i+1, calcRec.Code, calcRec.Body.String())
		}
	}

	// Submit -> Approve -> Finalize
	if r := doReq(http.MethodPost, fmt.Sprintf("/api/v1/payroll/runs/%s/submit", runID), tok, nil); r.Code != http.StatusOK {
		t.Fatalf("submit run failed %d: %s", r.Code, r.Body.String())
	}
	if r := doReq(http.MethodPost, fmt.Sprintf("/api/v1/payroll/runs/%s/approve", runID), tok, nil); r.Code != http.StatusOK {
		t.Fatalf("approve run failed %d: %s", r.Code, r.Body.String())
	}
	if r := doReq(http.MethodPost, fmt.Sprintf("/api/v1/payroll/runs/%s/finalize", runID), tok, nil); r.Code != http.StatusOK {
		t.Fatalf("finalize run failed %d: %s", r.Code, r.Body.String())
	}

	// Recalculating a finalized run MUST fail with 409 Conflict (immutability!)
	recalcFin := doReq(http.MethodPost, fmt.Sprintf("/api/v1/payroll/runs/%s/calculate", runID), tok, nil)
	if recalcFin.Code != http.StatusConflict {
		t.Fatalf("expected 409 on recalculating finalized run, got %d", recalcFin.Code)
	}

	// Verify 2 finalized slips with calculation snapshots
	slipsRec := doReq(http.MethodGet, fmt.Sprintf("/api/v1/payroll/slips?payroll_run_id=%s", runID), tok, nil)
	var slipsEnv struct {
		Data []struct {
			ID     uuid.UUID `json:"id"`
			Status string    `json:"status"`
		} `json:"data"`
	}
	_ = json.Unmarshal(slipsRec.Body.Bytes(), &slipsEnv)
	if len(slipsEnv.Data) != 2 || slipsEnv.Data[0].Status != "finalized" {
		t.Fatalf("expected 2 finalized slips, got %+v", slipsEnv.Data)
	}
	detailRec := doReq(http.MethodGet, fmt.Sprintf("/api/v1/payroll/slips/%s", slipsEnv.Data[0].ID), tok, nil)
	if detailRec.Code != http.StatusOK {
		t.Fatalf("get slip detail failed %d: %s", detailRec.Code, detailRec.Body.String())
	}

	exec(`WITH staff AS (
		INSERT INTO employees (tenant_id,company_id,employee_number,first_name,last_name,work_email,hire_date,ptkp_status,status)
		SELECT $1,$2,'S'||i,'Test','Staff','staff'||i||$3||'@example.org','2024-01-01','TK/0','active'
		FROM generate_series(1,499) i RETURNING id,tenant_id,company_id)
		INSERT INTO salary_assignments (tenant_id,company_id,employee_id,salary_structure_id,base_salary,effective_from)
		SELECT tenant_id,company_id,id,$4,5000000,'2026-01-01' FROM staff`, tenantID, companyID, slug, st1Env.Data.ID)
	scaleID := uuid.New()
	exec(`INSERT INTO payroll_runs (id,tenant_id,company_id,payroll_period_id,run_code) VALUES ($1,$2,$3,$4,'SCALE')`, scaleID, tenantID, companyID, perEnv.Data.ID)
	const bonus = `INSERT INTO payroll_adjustments (tenant_id,company_id,employee_id,payroll_period_id,salary_component_id,adjustment_type,amount,reason)
		SELECT tenant_id,company_id,id,$2,$3,'bonus',1000,$4 FROM employees WHERE company_id=$1`
	exec(bonus, companyID, perEnv.Data.ID, compEnv.Data.ID, "before")
	action(scaleID, "calculate", 200)
	exec(bonus, companyID, perEnv.Data.ID, compEnv.Data.ID, "after")
	action(scaleID, "submit", 200)
	action(scaleID, "approve", 200)
	exec(`UPDATE payroll_adjustments SET status='cancelled' WHERE employee_id=$1 AND reason='before'`, emp1ID)
	action(scaleID, "finalize", 409)
	exec(`UPDATE payroll_adjustments SET status='pending' WHERE employee_id=$1 AND reason='before'`, emp1ID)
	action(scaleID, "finalize", 200)
	for _, path := range []string{"components", "structures", "assignments", "adjustments", "tax-configs", "bpjs-configs"} {
		r := doReq(http.MethodGet, "/api/v1/payroll/"+path, tok, nil)
		var result struct{ Data []struct{ ID uuid.UUID } }
		if r.Code != 200 || json.Unmarshal(r.Body.Bytes(), &result) != nil || len(result.Data) == 0 || result.Data[0].ID == uuid.Nil {
			t.Fatalf("list %s: %d", path, r.Code)
		}
	}
	seen := map[uuid.UUID]bool{}
	for page := 1; page <= 26; page++ {
		r := doReq(http.MethodGet, fmt.Sprintf("/api/v1/payroll/slips?payroll_run_id=%s&page=%d&per_page=20", scaleID, page), tok, nil)
		if r.Code != 200 || json.Unmarshal(r.Body.Bytes(), &slipsEnv) != nil {
			t.Fatalf("slips page %d: %d", page, r.Code)
		}
		for _, slip := range slipsEnv.Data {
			if seen[slip.ID] || slip.Status != "finalized" {
				t.Fatalf("duplicate or draft on page %d", page)
			}
			seen[slip.ID] = true
		}
	}
	if len(seen) != 501 {
		t.Fatalf("got %d unique slips", len(seen))
	}
	var applied, pending int
	err = pg.Pool.QueryRow(ctx, `SELECT count(*) FILTER (WHERE reason='before' AND applied_in_run_id=$2 AND status='applied'),
		count(*) FILTER (WHERE reason='after' AND status='pending') FROM payroll_adjustments WHERE company_id=$1`, companyID, scaleID).Scan(&applied, &pending)
	if err != nil || applied != 501 || pending != 501 {
		t.Fatalf("adjustments applied=%d pending=%d err=%v", applied, pending, err)
	}
}
