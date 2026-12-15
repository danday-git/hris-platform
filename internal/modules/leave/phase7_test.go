package leave_test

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
	"github.com/danday-git/hris-platform/internal/modules/advancedhr"
	"github.com/danday-git/hris-platform/internal/modules/attendance"
	"github.com/danday-git/hris-platform/internal/modules/iam"
	"github.com/danday-git/hris-platform/internal/modules/iam/security"
	"github.com/danday-git/hris-platform/internal/modules/leave"
	"github.com/danday-git/hris-platform/internal/modules/payroll"
	"github.com/google/uuid"
	"github.com/rs/zerolog"
)

// TestLeaveCalculatorUnit covers half-day, multi-day, holiday/weekend skipping, accrual, and carry-forward math.
func TestLeaveCalculatorUnit(t *testing.T) {
	holidays := map[string]bool{"2026-06-03": true} // Wednesday holiday

	// Multi-day Mon Jun 1 to Mon Jun 8: skips Wed Jun 3 holiday + Sat Jun 6 + Sun Jun 7 -> 5 working days.
	sd := time.Date(2026, 6, 1, 0, 0, 0, 0, time.UTC)
	ed := time.Date(2026, 6, 8, 0, 0, 0, 0, time.UTC)
	days, total, err := leave.CalculateDays(sd, ed, holidays, false, "", false, false)
	if err != nil || total != 5.0 || len(days) != 5 {
		t.Fatalf("multi-day + holiday calculation failed: total=%.2f len=%d err=%v", total, len(days), err)
	}

	// Half-day leave on Tue Jun 2 -> 0.50 day.
	tue := time.Date(2026, 6, 2, 0, 0, 0, 0, time.UTC)
	hdays, htotal, err := leave.CalculateDays(tue, tue, holidays, true, "afternoon", false, false)
	if err != nil || htotal != 0.5 || len(hdays) != 1 || hdays[0].HalfDayPeriod != "afternoon" {
		t.Fatalf("half-day calculation failed: total=%.2f days=%+v err=%v", htotal, hdays, err)
	}

	// Accrual math
	if got := leave.ComputeAccrual(12, "monthly"); got != 1.0 {
		t.Fatalf("expected 1.0 monthly accrual, got %.2f", got)
	}
	if got := leave.ComputeAccrual(13, "biweekly"); got != 0.5 {
		t.Fatalf("expected 0.5 biweekly accrual, got %.2f", got)
	}

	// Carry-forward cap math
	if got := leave.ComputeCarryForward(8, 5, true); got != 5.0 {
		t.Fatalf("expected carry-forward capped at 5.0, got %.2f", got)
	}
	if got := leave.ComputeCarryForward(8, 5, false); got != 0 {
		t.Fatalf("expected 0 when carry-forward disabled, got %.2f", got)
	}
}

// TestPhase7LeaveIntegration validates all 10 Phase 7 acceptance scenarios end-to-end against PostgreSQL 17.
func TestPhase7LeaveIntegration(t *testing.T) {
	dbURL := os.Getenv("TEST_DATABASE_URL")
	if dbURL == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping Phase 7 PostgreSQL integration test")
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
		App:  config.AppConfig{Name: "rukuno-test", Environment: "development"},
		HTTP: config.HTTPConfig{MaxBodyBytes: 1 << 20},
		Auth: config.AuthConfig{
			JWTSecret: "phase7-leave-test-secret-0123456789abcdef", JWTIssuer: "rukuno",
			AccessTokenTTL: 15 * time.Minute, RefreshTokenTTL: 24 * time.Hour, SessionTTL: 24 * time.Hour,
			PasswordResetTTL: 15 * time.Minute, PasswordMinLength: 8,
			LockoutMaxAttempts: 5, LockoutWindow: 15 * time.Minute, LockoutDuration: 15 * time.Minute,
			LoginRateLimitMax: 100, LoginRateLimitWindow: time.Minute,
		},
		RateLimit: config.RateLimitConfig{Enabled: false},
	}
	logger := zerolog.Nop()
	emailSvc, _ := email.New(config.EmailConfig{Driver: "log", FromAddress: "noreply@rukuno.local", FromName: "Rukuno"}, logger)
	iamMod, err := iam.NewModule(pg, nil, cfg, emailSvc, logger)
	if err != nil {
		t.Fatalf("iam module: %v", err)
	}
	leaveMod := leave.NewModule(pg, iamMod.Audit, iamMod.Middleware)
	router := app.BuildRouter(cfg, logger, metrics.New(), pg, nil, iamMod, leaveMod,
		attendance.NewModule(pg, iamMod.Authz, iamMod.Audit, iamMod.Middleware),
		advancedhr.NewModule(pg, iamMod.Audit, iamMod.Middleware),
		payroll.NewModule(pg, iamMod.Audit, iamMod.Middleware))

	// Seed tenant, company, employee, HR user + permissions
	slug := "p7-" + uuid.NewString()[:8]
	var tenantID, companyID, empID, userID, roleID uuid.UUID
	if err := pg.Pool.QueryRow(ctx, `INSERT INTO tenants (slug, name) VALUES ($1, 'Phase7 Tenant') RETURNING id`, slug).Scan(&tenantID); err != nil {
		t.Fatalf("seed tenant: %v", err)
	}
	if err := pg.Pool.QueryRow(ctx, `INSERT INTO companies (tenant_id, code, name) VALUES ($1, $2, 'PT Rukuno Leave') RETURNING id`, tenantID, "L"+slug[3:7]).Scan(&companyID); err != nil {
		t.Fatalf("seed company: %v", err)
	}
	if err := pg.Pool.QueryRow(ctx, `INSERT INTO employees (tenant_id, company_id, employee_number, first_name, last_name, work_email, hire_date, status) VALUES ($1,$2,$3,'Siti','Rahma',$4,'2025-01-10','active') RETURNING id`, tenantID, companyID, "EMP-"+slug[3:7], "siti-"+slug+"@rukuno.io").Scan(&empID); err != nil {
		t.Fatalf("seed emp: %v", err)
	}
	hash, _ := security.HashPassword("LeavePass123!", security.DefaultArgon2Params())
	if err := pg.Pool.QueryRow(ctx, `INSERT INTO users (tenant_id, email, password_hash, full_name, is_active) VALUES ($1,$2,$3,'HR Leave',true) RETURNING id`, tenantID, "hr-"+slug+"@rukuno.io", hash).Scan(&userID); err != nil {
		t.Fatalf("seed user: %v", err)
	}
	if err := pg.Pool.QueryRow(ctx, `INSERT INTO roles (tenant_id, data_scope, code, name) VALUES ($1, 'company', 'hr_leave', 'HR Leave') RETURNING id`, tenantID).Scan(&roleID); err != nil {
		t.Fatalf("seed role: %v", err)
	}
	for _, code := range []string{leave.PermLeaveRead, leave.PermLeaveWrite, leave.PermLeaveApprove, leave.PermLeaveAdmin} {
		var pid uuid.UUID
		_ = pg.Pool.QueryRow(ctx, `INSERT INTO permissions (code, module, action, description) VALUES ($1, 'leave', $2, $3) ON CONFLICT (code) DO UPDATE SET description=EXCLUDED.description RETURNING id`, code, code, code).Scan(&pid)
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

	loginRec := doReq(http.MethodPost, "/api/v1/auth/login", "", map[string]any{"tenant_slug": slug, "email": "hr-" + slug + "@rukuno.io", "password": "LeavePass123!"})
	if loginRec.Code != http.StatusOK {
		t.Fatalf("login failed %d: %s", loginRec.Code, loginRec.Body.String())
	}
	var loginEnv struct {
		Data struct {
			AccessToken string `json:"access_token"`
		} `json:"data"`
	}
	_ = json.Unmarshal(loginRec.Body.Bytes(), &loginEnv)
	tok := loginEnv.Data.AccessToken

	// 1. Holiday Calendar & Holiday (2026-07-08 Wednesday)
	calRec := doReq(http.MethodPost, "/api/v1/holidays/calendars", tok, map[string]any{"name": "ID 2026", "year": 2026, "country_code": "ID", "is_default": true})
	if calRec.Code != http.StatusCreated {
		t.Fatalf("create calendar failed %d: %s", calRec.Code, calRec.Body.String())
	}
	var calEnv struct {
		Data struct {
			ID uuid.UUID `json:"id"`
		} `json:"data"`
	}
	_ = json.Unmarshal(calRec.Body.Bytes(), &calEnv)
	holRec := doReq(http.MethodPost, "/api/v1/holidays", tok, map[string]any{"holiday_calendar_id": calEnv.Data.ID, "holiday_date": "2026-07-08", "name": "Company Day", "is_national": true})
	if holRec.Code != http.StatusCreated {
		t.Fatalf("create holiday failed %d: %s", holRec.Code, holRec.Body.String())
	}

	// 2. Create Leave Types: Annual (paid, half-day, carry-forward max 5), Sick (attachment required), Unpaid (negative allowed)
	createLT := func(payload map[string]any) uuid.UUID {
		r := doReq(http.MethodPost, "/api/v1/leave/types", tok, payload)
		if r.Code != http.StatusCreated {
			t.Fatalf("create leave type failed %d: %s", r.Code, r.Body.String())
		}
		var env struct {
			Data struct {
				ID uuid.UUID `json:"id"`
			} `json:"data"`
		}
		_ = json.Unmarshal(r.Body.Bytes(), &env)
		return env.Data.ID
	}
	annualID := createLT(map[string]any{"code": "ANNUAL", "name": "Annual Leave", "is_paid": true, "allow_half_day": true, "allow_carry_forward": true, "max_carry_forward_days": 5})
	sickID := createLT(map[string]any{"code": "SICK", "name": "Sick Leave", "is_paid": true, "allow_half_day": false, "requires_attachment": true})
	unpaidID := createLT(map[string]any{"code": "UNPAID", "name": "Unpaid Leave", "is_paid": false, "allow_negative_balance": true, "allow_half_day": true})

	// 3. Allocate 12 annual days + 6 sick days for 2026
	allocRec := doReq(http.MethodPost, "/api/v1/leave/allocations", tok, map[string]any{
		"employee_id": empID, "leave_type_id": annualID, "period_start": "2026-01-01", "period_end": "2026-12-31", "allocated_days": 12,
	})
	if allocRec.Code != http.StatusCreated {
		t.Fatalf("allocate annual failed %d: %s", allocRec.Code, allocRec.Body.String())
	}
	_ = doReq(http.MethodPost, "/api/v1/leave/allocations", tok, map[string]any{
		"employee_id": empID, "leave_type_id": sickID, "period_start": "2026-01-01", "period_end": "2026-12-31", "allocated_days": 6,
	})

	// 4. Accrual: +1.0 monthly accrual -> available = 13.0
	accRec := doReq(http.MethodPost, "/api/v1/leave/accruals", tok, map[string]any{
		"employee_id": empID, "leave_type_id": annualID, "annual_allocation": 12, "frequency": "monthly", "effective_date": "2026-02-01",
	})
	if accRec.Code != http.StatusCreated {
		t.Fatalf("accrual failed %d: %s", accRec.Code, accRec.Body.String())
	}

	// 5. Multi-day annual leave spanning holiday (Mon Jul 6 to Fri Jul 10, skipping Wed Jul 8 holiday = 4.0 days)
	for _, draft := range []bool{false, true} {
		r := doReq(http.MethodPost, "/api/v1/leave/applications", tok, map[string]any{
			"employee_id": empID, "leave_type_id": annualID, "start_date": "2026-12-31", "end_date": "2027-01-01", "reason": "New year", "save_as_draft": draft,
		})
		if r.Code != http.StatusBadRequest {
			t.Fatalf("cross-year leave: %d", r.Code)
		}
	}
	appRec := doReq(http.MethodPost, "/api/v1/leave/applications", tok, map[string]any{
		"employee_id": empID, "leave_type_id": annualID, "start_date": "2026-07-06", "end_date": "2026-07-10", "reason": "Family vacation",
	})
	if appRec.Code != http.StatusCreated {
		t.Fatalf("annual application failed %d: %s", appRec.Code, appRec.Body.String())
	}
	var appEnv struct {
		Data struct {
			ID uuid.UUID `json:"id"`
		} `json:"data"`
	}
	_ = json.Unmarshal(appRec.Body.Bytes(), &appEnv)

	// Overlapping request must be rejected with 409 Conflict!
	overlapRec := doReq(http.MethodPost, "/api/v1/leave/applications", tok, map[string]any{
		"employee_id": empID, "leave_type_id": annualID, "start_date": "2026-07-09", "end_date": "2026-07-09", "reason": "Overlap check",
	})
	if overlapRec.Code != http.StatusConflict {
		t.Fatalf("expected 409 on overlapping leave, got %d: %s", overlapRec.Code, overlapRec.Body.String())
	}

	// Approve annual leave -> posts -4.0 usage ledger entry & marks attendance_records as on_leave!
	if r := doReq(http.MethodPost, fmt.Sprintf("/api/v1/leave/applications/%s/approve", appEnv.Data.ID), tok, nil); r.Code != http.StatusOK {
		t.Fatalf("approve annual failed %d: %s", r.Code, r.Body.String())
	}
	var onLeaveCount int
	_ = pg.Pool.QueryRow(ctx, `SELECT COUNT(*) FROM attendance_records WHERE employee_id = $1 AND status = 'on_leave'`, empID).Scan(&onLeaveCount)
	if onLeaveCount != 4 {
		t.Fatalf("expected 4 attendance_records marked on_leave, got %d", onLeaveCount)
	}

	// 6. Half-day annual leave (0.50 day) -> draft then submit then approve -> total used = 4.5, available = 8.5
	hdRec := doReq(http.MethodPost, "/api/v1/leave/applications", tok, map[string]any{
		"employee_id": empID, "leave_type_id": annualID, "start_date": "2026-07-20", "end_date": "2026-07-20",
		"is_half_day": true, "half_day_period": "morning", "reason": "Dental checkup", "save_as_draft": true,
	})
	if hdRec.Code != http.StatusCreated {
		t.Fatalf("half-day draft failed %d: %s", hdRec.Code, hdRec.Body.String())
	}
	var hdEnv struct {
		Data struct {
			ID uuid.UUID `json:"id"`
		} `json:"data"`
	}
	_ = json.Unmarshal(hdRec.Body.Bytes(), &hdEnv)
	if r := doReq(http.MethodPost, fmt.Sprintf("/api/v1/leave/applications/%s/submit", hdEnv.Data.ID), tok, nil); r.Code != http.StatusOK {
		t.Fatalf("submit half-day failed %d: %s", r.Code, r.Body.String())
	}
	if r := doReq(http.MethodPost, fmt.Sprintf("/api/v1/leave/applications/%s/approve", hdEnv.Data.ID), tok, nil); r.Code != http.StatusOK {
		t.Fatalf("approve half-day failed %d: %s", r.Code, r.Body.String())
	}

	// 7. Cancel approved half-day -> appends immutable +0.50 reversal ledger entry -> available returns to 9.0!
	if r := doReq(http.MethodPost, fmt.Sprintf("/api/v1/leave/applications/%s/cancel", hdEnv.Data.ID), tok, nil); r.Code != http.StatusOK {
		t.Fatalf("cancel approved leave failed %d: %s", r.Code, r.Body.String())
	}

	// 8. Sick leave: rejected without attachment (400), succeeds with attachment (201)
	sickNoAtt := doReq(http.MethodPost, "/api/v1/leave/applications", tok, map[string]any{
		"employee_id": empID, "leave_type_id": sickID, "start_date": "2026-08-03", "end_date": "2026-08-03", "reason": "Fever",
	})
	if sickNoAtt.Code != http.StatusBadRequest {
		t.Fatalf("expected 400 for sick leave missing attachment, got %d", sickNoAtt.Code)
	}
	sickOK := doReq(http.MethodPost, "/api/v1/leave/applications", tok, map[string]any{
		"employee_id": empID, "leave_type_id": sickID, "start_date": "2026-08-03", "end_date": "2026-08-03", "reason": "Fever", "attachment_key": "docs/med-cert-01.pdf",
	})
	if sickOK.Code != http.StatusCreated {
		t.Fatalf("expected 201 for sick leave with attachment, got %d: %s", sickOK.Code, sickOK.Body.String())
	}

	// 9. Unpaid leave: succeeds with 0 allocation because allow_negative_balance = true!
	unpaidRec := doReq(http.MethodPost, "/api/v1/leave/applications", tok, map[string]any{
		"employee_id": empID, "leave_type_id": unpaidID, "start_date": "2026-08-10", "end_date": "2026-08-11", "reason": "Personal unpaid",
	})
	if unpaidRec.Code != http.StatusCreated {
		t.Fatalf("expected 201 for unpaid negative-balance leave, got %d: %s", unpaidRec.Code, unpaidRec.Body.String())
	}

	// 10. Carry-forward 2026 -> 2027 (9.0 remaining capped at max_carry_forward_days = 5.0) & Ledger Reconciliation!
	cfRec := doReq(http.MethodPost, "/api/v1/leave/carry-forward", tok, map[string]any{
		"employee_id": empID, "leave_type_id": annualID, "from_year": 2026, "to_year": 2027,
	})
	if cfRec.Code != http.StatusCreated {
		t.Fatalf("carry-forward failed %d: %s", cfRec.Code, cfRec.Body.String())
	}
	bal2026, err := leaveMod.Service.ReconcileBalance(ctx, tenantID, companyID, empID, annualID, 2026)
	if err != nil {
		t.Fatalf("reconcile 2026: %v", err)
	}
	avail26, _ := bal2026.AvailableDays.Float64Value()
	if avail26.Float64 != 9.0 {
		t.Fatalf("expected reconciled 2026 annual available = 9.0, got %.2f", avail26.Float64)
	}
	bal2027, err := leaveMod.Service.ReconcileBalance(ctx, tenantID, companyID, empID, annualID, 2027)
	if err != nil {
		t.Fatalf("reconcile 2027: %v", err)
	}
	avail27, _ := bal2027.AvailableDays.Float64Value()
	if avail27.Float64 != 5.0 {
		t.Fatalf("expected reconciled 2027 carry-forward available = 5.0, got %.2f", avail27.Float64)
	}

	// Verify immutable ledger endpoint returns all entries (allocation + accrual + usage + usage + reversal + carry_forward = 6)
	ledRec := doReq(http.MethodGet, fmt.Sprintf("/api/v1/leave/ledger?employee_id=%s&leave_type_id=%s", empID, annualID), tok, nil)
	if ledRec.Code != http.StatusOK {
		t.Fatalf("ledger list failed %d: %s", ledRec.Code, ledRec.Body.String())
	}
	var ledEnv struct {
		Data []map[string]any `json:"data"`
	}
	_ = json.Unmarshal(ledRec.Body.Bytes(), &ledEnv)
	if len(ledEnv.Data) != 6 {
		t.Fatalf("expected 6 immutable ledger entries for annual leave, got %d", len(ledEnv.Data))
	}
	t.Run("employee grants are resolved per request", func(t *testing.T) {
		exec := func(sql string, args ...any) {
			t.Helper()
			if _, err := pg.Pool.Exec(ctx, sql, args...); err != nil {
				t.Fatal(err)
			}
		}
		exec(`UPDATE roles SET data_scope='self' WHERE id=$1`, roleID)
		for _, code := range []string{"attendance:read", "attendance:write", "expense:read", "expense:write", "payroll:read"} {
			exec(`INSERT INTO permissions(code,module,action,description) VALUES ($1::text,'test',$1::text,$1::text) ON CONFLICT DO NOTHING`, code)
			exec(`INSERT INTO role_permissions(role_id,permission_id) SELECT $1,id FROM permissions WHERE code=$2`, roleID, code)
		}
		if doReq("GET", "/api/v1/leave/balances", tok, nil).Code != 403 {
			t.Fatal("unlinked account")
		}
		other := uuid.New()
		exec(`INSERT INTO employees(id,tenant_id,company_id,employee_number,first_name,last_name,work_email,hire_date,status,user_id)
			VALUES ($1,$2,$3,'ESS','Demo','Employee',$4,'2026-01-01','active',$5)`, other, tenantID, companyID, slug+"@example.org", userID)
		for _, path := range []string{"leave/applications", "leave/balances", "leave/ledger", "attendance", "expenses/claims", "payroll/slips"} {
			r := doReq("GET", "/api/v1/"+path, tok, nil)
			if r.Code != 200 || !bytes.Contains(r.Body.Bytes(), []byte(`"data":[]`)) {
				t.Errorf("%s: expected empty scoped result, got %d", path, r.Code)
			}
			if doReq("GET", "/api/v1/"+path+"?employee_id="+empID.String(), tok, nil).Code != 403 {
				t.Error(path)
			}
		}
		for _, path := range []string{"attendance/check-in", "attendance/check-out", "expenses/claims", "leave/applications"} {
			body := map[string]any{"employee_id": empID, "source": "web"}
			if path == "leave/applications" {
				body = map[string]any{"employee_id": empID, "leave_type_id": annualID, "start_date": "2026-10-01", "end_date": "2026-10-01", "reason": "test"}
			}
			if r := doReq("POST", "/api/v1/"+path, tok, body); r.Code != 403 {
				t.Errorf("%s: expected 403 got %d", path, r.Code)
			}
		}
		if doReq("POST", "/api/v1/leave/applications/"+hdEnv.Data.ID.String()+"/cancel", tok, nil).Code != 403 {
			t.Fatal("foreign ownership")
		}
		if doReq("GET", "/api/v1/payroll/runs", tok, nil).Code != 403 {
			t.Fatal("company payroll")
		}
		exec(`UPDATE roles SET data_scope='department' WHERE id=$1`, roleID)
		exec(`INSERT INTO departments(tenant_id,company_id,code,name) VALUES($1,$2,'OPS','Ops')`, tenantID, companyID)
		exec(`UPDATE employees SET department_id=(SELECT id FROM departments WHERE company_id=$1) WHERE company_id=$1`, companyID)
		if r := doReq("GET", "/api/v1/leave/balances", tok, nil); r.Code != 200 || !bytes.Contains(r.Body.Bytes(), []byte(empID.String())) {
			t.Fatal("team balances")
		}
		exec(`UPDATE employees SET department_id=NULL WHERE id=$1`, empID)
		if doReq("GET", "/api/v1/leave/balances?employee_id="+empID.String(), tok, nil).Code != 403 {
			t.Fatal("department changed")
		}
	})
}
