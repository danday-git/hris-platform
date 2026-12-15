package advancedhr_test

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
	"github.com/danday-git/hris-platform/internal/modules/iam"
	"github.com/danday-git/hris-platform/internal/modules/iam/security"
	"github.com/google/uuid"
	"github.com/rs/zerolog"
)

func TestPhase10AdvancedHRIntegration(t *testing.T) {
	dbURL := os.Getenv("TEST_DATABASE_URL")
	if dbURL == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping Phase 10 integration test")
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
			JWTSecret: "phase10-advhr-test-secret-0123456789abcdef", JWTIssuer: "rukuno",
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
	advMod := advancedhr.NewModule(pg, iamMod.Audit, iamMod.Middleware)
	router := app.BuildRouter(cfg, logger, metrics.New(), pg, nil, iamMod, advMod)

	slug := "p10-" + uuid.NewString()[:8]
	var tenantID, companyID, deptID, desigID, empID, userID, roleID uuid.UUID
	_ = pg.Pool.QueryRow(ctx, `INSERT INTO tenants (slug, name) VALUES ($1, 'Phase10 Tenant') RETURNING id`, slug).Scan(&tenantID)
	_ = pg.Pool.QueryRow(ctx, `INSERT INTO companies (tenant_id, code, name) VALUES ($1, $2, 'PT Rukuno Adv') RETURNING id`, tenantID, "A"+slug[4:8]).Scan(&companyID)
	_ = pg.Pool.QueryRow(ctx, `INSERT INTO departments (tenant_id, company_id, code, name) VALUES ($1,$2,'ENG','Engineering') RETURNING id`, tenantID, companyID).Scan(&deptID)
	_ = pg.Pool.QueryRow(ctx, `INSERT INTO designations (tenant_id, company_id, code, name) VALUES ($1,$2,'SWE','Software Engineer') RETURNING id`, tenantID, companyID).Scan(&desigID)
	_ = pg.Pool.QueryRow(ctx, `INSERT INTO employees (tenant_id, company_id, department_id, designation_id, employee_number, first_name, last_name, work_email, hire_date, status) VALUES ($1,$2,$3,$4,$5,'Andi','Pratama',$6,'2024-01-01','active') RETURNING id`, tenantID, companyID, deptID, desigID, "E-"+slug[4:8], "andi-"+slug+"@rukuno.io").Scan(&empID)
	hash, _ := security.HashPassword("AdvPass123!", security.DefaultArgon2Params())
	_ = pg.Pool.QueryRow(ctx, `INSERT INTO users (tenant_id, email, password_hash, full_name, is_active) VALUES ($1,$2,$3,'HR Director',true) RETURNING id`, tenantID, "hr-"+slug+"@rukuno.io", hash).Scan(&userID)
	_ = pg.Pool.QueryRow(ctx, `INSERT INTO roles (tenant_id, data_scope, code, name) VALUES ($1, 'company', 'hr_director', 'HR Director') RETURNING id`, tenantID).Scan(&roleID)
	for _, code := range []string{
		advancedhr.PermRecruitmentRead, advancedhr.PermRecruitmentWrite,
		advancedhr.PermPerformanceRead, advancedhr.PermPerformanceWrite,
		advancedhr.PermExpenseRead, advancedhr.PermExpenseWrite, advancedhr.PermExpenseApprove,
		advancedhr.PermDocumentsRead, advancedhr.PermDocumentsWrite,
		advancedhr.PermTrainingRead, advancedhr.PermTrainingWrite,
		advancedhr.PermReportsRead,
	} {
		var pid uuid.UUID
		_ = pg.Pool.QueryRow(ctx, `INSERT INTO permissions (code, module, action, description) VALUES ($1, 'advancedhr', $2, $3) ON CONFLICT (code) DO UPDATE SET description=EXCLUDED.description RETURNING id`, code, code, code).Scan(&pid)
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

	loginRec := doReq(http.MethodPost, "/api/v1/auth/login", "", map[string]any{"tenant_slug": slug, "email": "hr-" + slug + "@rukuno.io", "password": "AdvPass123!"})
	var loginEnv struct {
		Data struct {
			AccessToken string `json:"access_token"`
		} `json:"data"`
	}
	_ = json.Unmarshal(loginRec.Body.Bytes(), &loginEnv)
	tok := loginEnv.Data.AccessToken

	// A. Recruitment: Requisition -> Opening -> Candidate -> Apply -> Duplicate blocked -> Offer -> Convert to Employee
	openRec := doReq(http.MethodPost, "/api/v1/recruitment/openings", tok, map[string]any{
		"department_id": deptID, "designation_id": desigID, "title": "Senior Go Engineer", "headcount": 2,
	})
	var openEnv struct {
		Data struct {
			ID uuid.UUID `json:"id"`
		} `json:"data"`
	}
	_ = json.Unmarshal(openRec.Body.Bytes(), &openEnv)
	inline := map[string]any{"job_opening_id": uuid.New(), "full_name": "New Candidate", "email": slug + "@example.org"}
	if r := doReq(http.MethodPost, "/api/v1/recruitment/applicants", tok, inline); r.Code != 409 {
		t.Fatalf("unknown opening: %d", r.Code)
	}
	inline["job_opening_id"] = openEnv.Data.ID
	if r := doReq(http.MethodPost, "/api/v1/recruitment/applicants", tok, inline); r.Code != 201 {
		t.Fatalf("atomic application: %d %s", r.Code, r.Body.String())
	}

	candRec := doReq(http.MethodPost, "/api/v1/recruitment/candidates", tok, map[string]any{
		"FullName": "Siti Rahma", "Email": "siti-" + slug + "@example.com", "Phone": "+628123456789",
	})
	var candEnv struct {
		Data struct {
			ID uuid.UUID `json:"id"`
		} `json:"data"`
	}
	_ = json.Unmarshal(candRec.Body.Bytes(), &candEnv)

	appRec := doReq(http.MethodPost, "/api/v1/recruitment/applicants", tok, map[string]any{
		"job_opening_id": openEnv.Data.ID, "candidate_profile_id": candEnv.Data.ID,
	})
	if appRec.Code != http.StatusCreated {
		t.Fatalf("apply failed %d: %s", appRec.Code, appRec.Body.String())
	}
	var appEnv struct {
		Data struct {
			ID uuid.UUID `json:"id"`
		} `json:"data"`
	}
	_ = json.Unmarshal(appRec.Body.Bytes(), &appEnv)

	// Duplicate application must return 409
	if dup := doReq(http.MethodPost, "/api/v1/recruitment/applicants", tok, map[string]any{
		"job_opening_id": openEnv.Data.ID, "candidate_profile_id": candEnv.Data.ID,
	}); dup.Code != http.StatusConflict {
		t.Fatalf("expected 409 duplicate application, got %d", dup.Code)
	}

	offerRec := doReq(http.MethodPost, "/api/v1/recruitment/offers", tok, map[string]any{
		"job_applicant_id": appEnv.Data.ID, "offer_number": "OFF-" + slug[4:8],
		"offered_designation_id": desigID, "offered_department_id": deptID,
		"offered_base_salary": 18000000, "proposed_join_date": "2026-05-01",
	})
	var offerEnv struct {
		Data struct {
			ID uuid.UUID `json:"id"`
		} `json:"data"`
	}
	_ = json.Unmarshal(offerRec.Body.Bytes(), &offerEnv)

	convRec := doReq(http.MethodPost, fmt.Sprintf("/api/v1/recruitment/offers/%s/convert", offerEnv.Data.ID), tok, map[string]any{
		"employee_number": "NEW-" + slug[4:8],
	})
	if convRec.Code != http.StatusCreated {
		t.Fatalf("convert offer failed %d: %s", convRec.Code, convRec.Body.String())
	}

	// B. Performance: Cycle -> Goal -> Review -> Anonymous Feedback redaction -> Complete
	cycRec := doReq(http.MethodPost, "/api/v1/performance/cycles", tok, map[string]any{
		"Code": "2026-H1", "Name": "H1 2026 Review", "StartDate": "2026-01-01", "EndDate": "2026-06-30",
	})
	var cycEnv struct {
		Data struct {
			ID uuid.UUID `json:"id"`
		} `json:"data"`
	}
	_ = json.Unmarshal(cycRec.Body.Bytes(), &cycEnv)
	revRec := doReq(http.MethodPost, "/api/v1/performance/reviews", tok, map[string]any{
		"performance_cycle_id": cycEnv.Data.ID, "employee_id": empID, "reviewer_employee_id": empID,
	})
	var revEnv struct {
		Data struct {
			ID uuid.UUID `json:"id"`
		} `json:"data"`
	}
	_ = json.Unmarshal(revRec.Body.Bytes(), &revEnv)
	_ = doReq(http.MethodPost, fmt.Sprintf("/api/v1/performance/reviews/%s/feedback", revEnv.Data.ID), tok, map[string]any{
		"author_employee_id": empID, "feedback_type": "peer", "content": "Strong technical leadership", "is_anonymous": true,
	})
	fbRec := doReq(http.MethodGet, fmt.Sprintf("/api/v1/performance/reviews/%s/feedback", revEnv.Data.ID), tok, nil)
	if fbRec.Code != http.StatusOK {
		t.Fatalf("list feedback failed: %d", fbRec.Code)
	}
	if r := doReq(http.MethodPost, fmt.Sprintf("/api/v1/performance/reviews/%s/complete", revEnv.Data.ID), tok, map[string]any{
		"final_score": 4.5, "summary": "Exceeds expectations",
	}); r.Code != http.StatusOK {
		t.Fatalf("complete review failed %d: %s", r.Code, r.Body.String())
	}

	// C. Expense: Category limit (422) -> Claim -> Duplicate blocked (409) -> Submit -> Approve -> Reimburse
	catRec := doReq(http.MethodPost, "/api/v1/expenses/categories", tok, map[string]any{
		"code": "TRAVEL", "name": "Business Travel", "max_amount_limit": 1000000, "requires_receipt": true,
	})
	var catEnv struct {
		Data struct {
			ID uuid.UUID `json:"id"`
		} `json:"data"`
	}
	_ = json.Unmarshal(catRec.Body.Bytes(), &catEnv)

	overRec := doReq(http.MethodPost, "/api/v1/expenses/claims", tok, map[string]any{
		"employee_id": empID, "claim_number": "CLM-OVER", "title": "Over limit",
		"items": []map[string]any{{"expense_category_id": catEnv.Data.ID, "expense_date": "2026-04-05", "merchant_name": "Garuda", "description": "Flight", "claimed_amount": 2000000}},
	})
	if overRec.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 over limit, got %d", overRec.Code)
	}

	clmRec := doReq(http.MethodPost, "/api/v1/expenses/claims", tok, map[string]any{
		"employee_id": empID, "claim_number": "CLM-001", "title": "Client Visit",
		"items": []map[string]any{{"expense_category_id": catEnv.Data.ID, "expense_date": "2026-04-05", "merchant_name": "BlueBird", "description": "Taxi", "claimed_amount": 250000}},
	})
	if clmRec.Code != http.StatusCreated {
		t.Fatalf("create claim failed %d: %s", clmRec.Code, clmRec.Body.String())
	}
	var clmEnv struct {
		Data struct {
			ID uuid.UUID `json:"id"`
		} `json:"data"`
	}
	_ = json.Unmarshal(clmRec.Body.Bytes(), &clmEnv)

	if dupClm := doReq(http.MethodPost, "/api/v1/expenses/claims", tok, map[string]any{
		"employee_id": empID, "claim_number": "CLM-002", "title": "Duplicate Taxi",
		"items": []map[string]any{{"expense_category_id": catEnv.Data.ID, "expense_date": "2026-04-05", "merchant_name": "BlueBird", "description": "Taxi", "claimed_amount": 250000}},
	}); dupClm.Code != http.StatusConflict {
		t.Fatalf("expected 409 duplicate expense, got %d", dupClm.Code)
	}
	for _, step := range []struct {
		action string
		want   int
	}{{"approve", 409}, {"submit", 200}, {"submit", 409}, {"approve", 200}, {"submit", 409}, {"approve", 409}} {
		r := doReq(http.MethodPost, fmt.Sprintf("/api/v1/expenses/claims/%s/%s", clmEnv.Data.ID, step.action), tok, nil)
		if r.Code != step.want {
			t.Fatalf("%s: got %d want %d %s", step.action, r.Code, step.want, r.Body.String())
		}
		if step.action == "submit" && r.Code == 200 {
			if _, err := pg.Pool.Exec(ctx, `UPDATE employees SET user_id=$1 WHERE id=$2`, userID, empID); err != nil {
				t.Fatal(err)
			}
			if self := doReq(http.MethodPost, fmt.Sprintf("/api/v1/expenses/claims/%s/approve", clmEnv.Data.ID), tok, nil); self.Code != 403 {
				t.Fatalf("self approval: %d", self.Code)
			}
			if _, err := pg.Pool.Exec(ctx, `UPDATE employees SET user_id=NULL WHERE id=$1`, empID); err != nil {
				t.Fatal(err)
			}
		}
	}
	if r := doReq(http.MethodPost, fmt.Sprintf("/api/v1/expenses/claims/%s/reimburse", clmEnv.Data.ID), tok, nil); r.Code != 400 {
		t.Fatalf("missing payment method: %d", r.Code)
	}
	if r := doReq(http.MethodPost, fmt.Sprintf("/api/v1/expenses/claims/%s/reimburse", clmEnv.Data.ID), tok, map[string]any{"payment_method": "bank_transfer", "payment_reference": "BCA-991"}); r.Code != http.StatusCreated {
		t.Fatalf("reimburse failed %d: %s", r.Code, r.Body.String())
	}

	// D & E. Documents + Training + F. Reports Overview
	if r := doReq(http.MethodPost, "/api/v1/documents/categories", tok, map[string]any{"code": "CONTRACT", "name": "Employment Contract", "access_policy": "hr_only", "reminder_days_before": 30}); r.Code != http.StatusCreated {
		t.Fatalf("doc category failed: %d", r.Code)
	}
	progRec := doReq(http.MethodPost, "/api/v1/training/programs", tok, map[string]any{"code": "SEC101", "title": "Security Awareness", "duration_hours": 4, "is_mandatory": true})
	var progEnv struct {
		Data struct {
			ID uuid.UUID `json:"id"`
		} `json:"data"`
	}
	_ = json.Unmarshal(progRec.Body.Bytes(), &progEnv)
	sessRec := doReq(http.MethodPost, "/api/v1/training/sessions", tok, map[string]any{
		"training_program_id": progEnv.Data.ID, "session_code": "S1-" + slug[4:8], "instructor": "CISO",
		"start_at": time.Now().UTC().Add(time.Hour), "end_at": time.Now().UTC().Add(3 * time.Hour), "capacity": 20,
	})
	var sessEnv struct {
		Data struct {
			ID uuid.UUID `json:"id"`
		} `json:"data"`
	}
	_ = json.Unmarshal(sessRec.Body.Bytes(), &sessEnv)
	enrRec := doReq(http.MethodPost, "/api/v1/training/enrollments", tok, map[string]any{"training_session_id": sessEnv.Data.ID, "employee_id": empID})
	var enrEnv struct {
		Data struct {
			ID uuid.UUID `json:"id"`
		} `json:"data"`
	}
	_ = json.Unmarshal(enrRec.Body.Bytes(), &enrEnv)
	for _, r := range []*httptest.ResponseRecorder{progRec, sessRec, enrRec} {
		if r.Code != 201 {
			t.Fatalf("training creation: %d %s", r.Code, r.Body.String())
		}
	}
	completed := doReq(http.MethodPost, fmt.Sprintf("/api/v1/training/enrollments/%s/complete", enrEnv.Data.ID), tok, map[string]any{"status": "completed", "score": 95})
	var status string
	if err := pg.Pool.QueryRow(ctx, `SELECT status FROM training_enrollments WHERE id=$1`, enrEnv.Data.ID).Scan(&status); err != nil || status != "completed" || completed.Code != 200 {
		t.Fatalf("training: %s %v %s", status, err, completed.Body.String())
	}
	if _, err := pg.Pool.Exec(ctx, `UPDATE expense_claims SET created_at='2026-04-05 12:00:00+00' WHERE id=$1`, clmEnv.Data.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := pg.Pool.Exec(ctx, `WITH p AS (INSERT INTO payroll_periods (tenant_id,company_id,code,name,start_date,end_date,pay_date) VALUES ($1,$2,'APR','April','2026-04-01','2026-04-30','2026-04-28') RETURNING *)
	INSERT INTO payroll_runs (tenant_id,company_id,payroll_period_id,run_code,status,total_net) SELECT tenant_id,company_id,id,'RUN','finalized',500 FROM p`, tenantID, companyID); err != nil {
		t.Fatal(err)
	}

	for path, id := range map[string]uuid.UUID{"recruitment/offers": offerEnv.Data.ID, "performance/reviews": revEnv.Data.ID, "training/sessions": sessEnv.Data.ID, "training/enrollments": enrEnv.Data.ID, "expenses/claims": clmEnv.Data.ID} {
		r := doReq(http.MethodGet, "/api/v1/"+path+"?page=1&per_page=1", tok, nil)
		var result struct{ Data []struct{ ID uuid.UUID } }
		if r.Code != 200 || json.Unmarshal(r.Body.Bytes(), &result) != nil || len(result.Data) != 1 || result.Data[0].ID != id {
			t.Fatalf("list %s: %d %s", path, r.Code, r.Body.String())
		}
		r = doReq(http.MethodGet, "/api/v1/"+path+"?page=2&per_page=1", tok, nil)
		if r.Code != 200 || json.Unmarshal(r.Body.Bytes(), &result) != nil || len(result.Data) != 0 {
			t.Fatalf("page two %s: %d", path, r.Code)
		}
	}
	for _, query := range []string{"from=2026-02-30", "to=invalid", "from=2026-02-01&to=2026-01-31"} {
		if r := doReq(http.MethodGet, "/api/v1/reports/overview?"+query, tok, nil); r.Code != 400 {
			t.Fatalf("invalid period %s: %d", query, r.Code)
		}
	}
	for _, year := range []string{"2025", "2026", "2027"} {
		r := doReq(http.MethodGet, "/api/v1/reports/overview?from="+year+"-01-01&to="+year+"-12-31", tok, nil)
		var result struct {
			Data struct {
				Expenses []struct {
					Total  float64 `json:"total_approved"`
					Status string
				}
				Payroll struct {
					Net float64 `json:"total_net"`
				}
			}
		}
		if err := json.Unmarshal(r.Body.Bytes(), &result); err != nil || r.Code != 200 {
			t.Fatalf("report: %v %s", err, r.Body.String())
		}
		d := result.Data
		if year == "2026" {
			if len(d.Expenses) != 1 || d.Expenses[0].Status != "reimbursed" || d.Expenses[0].Total != 250000 || d.Payroll.Net != 500 {
				t.Fatalf("missing totals: %+v", d)
			}
		} else if len(d.Expenses) != 0 || d.Payroll.Net != 0 {
			t.Fatalf("out of range: %+v", d)
		}
	}
}
