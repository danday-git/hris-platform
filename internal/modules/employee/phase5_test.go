package employee_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/danday-git/hris-platform/internal/app"
	"github.com/danday-git/hris-platform/internal/config"
	"github.com/danday-git/hris-platform/internal/infrastructure/database"
	"github.com/danday-git/hris-platform/internal/infrastructure/email"
	"github.com/danday-git/hris-platform/internal/infrastructure/metrics"
	"github.com/danday-git/hris-platform/internal/infrastructure/storage"
	"github.com/danday-git/hris-platform/internal/modules/employee"
	"github.com/danday-git/hris-platform/internal/modules/iam"
	"github.com/danday-git/hris-platform/internal/modules/iam/security"
	"github.com/danday-git/hris-platform/internal/modules/organization"
	"github.com/google/uuid"
	"github.com/rs/zerolog"
	"github.com/xuri/excelize/v2"
)

type noopChecker struct{}

func (noopChecker) HealthCheck(context.Context) error { return nil }

func TestDetectCycleUnit(t *testing.T) {
	a, b, c := uuid.New(), uuid.New(), uuid.New()
	edges := map[uuid.UUID]uuid.UUID{
		a: b,
		b: c,
	}
	if !organization.DetectCycle(edges, a, a) {
		t.Fatal("expected self-loop to be detected")
	}
	if !organization.DetectCycle(edges, c, a) {
		t.Fatal("expected 3-node cycle C->A->B->C to be detected")
	}
	d := uuid.New()
	if organization.DetectCycle(edges, d, a) {
		t.Fatal("expected valid edge D->A->B->C to be allowed")
	}
}

func TestMaskSensitiveUnit(t *testing.T) {
	nik := "3174011234567890"
	npwp := "092542943407000"
	dob := "1995-04-12"
	pe := "private@example.com"
	v := employee.EmployeeView{NationalIDNIK: &nik, TaxIDNPWP: &npwp, DateOfBirth: &dob, PersonalEmail: &pe}
	masked := employee.MaskSensitive(v, false)
	if masked.NationalIDNIK == nil || *masked.NationalIDNIK != "************7890" {
		t.Fatalf("unexpected masked NIK: %v", masked.NationalIDNIK)
	}
	if masked.DateOfBirth != nil || masked.PersonalEmail != nil {
		t.Fatal("expected DOB and personal email redacted when includePII=false")
	}
	unmasked := employee.MaskSensitive(v, true)
	if *unmasked.NationalIDNIK != nik || *unmasked.DateOfBirth != dob {
		t.Fatal("expected unmasked PII when includePII=true")
	}
}

func TestPhase5OrganizationAndEmployeeIntegration(t *testing.T) {
	dbURL := os.Getenv("TEST_DATABASE_URL")
	if dbURL == "" {
		dbURL = "postgres://devin@localhost:5432/rukuno_test?sslmode=disable"
	}
	ctx := context.Background()
	pg, err := database.NewPostgres(ctx, config.DatabaseConfig{
		URL: dbURL, MaxConns: 5, MinConns: 1, MaxConnLifetime: 5 * time.Minute,
		MaxConnIdleTime: time.Minute, HealthCheckPeriod: 30 * time.Second, ConnectTimeout: 5 * time.Second,
	})
	if err != nil {
		t.Skipf("PostgreSQL not available: %v", err)
	}
	defer pg.Close()

	cfg := &config.Config{
		App:       config.AppConfig{Name: "rukuno-test", Environment: "development", Version: "test"},
		HTTP:      config.HTTPConfig{MaxBodyBytes: 1 << 20},
		CORS:      config.CORSConfig{AllowedOrigins: []string{"*"}, AllowedMethods: []string{"GET", "POST", "PUT", "DELETE"}, AllowedHeaders: []string{"Authorization", "Content-Type", "X-Company-ID"}},
		RateLimit: config.RateLimitConfig{Enabled: false},
		Auth: config.AuthConfig{
			JWTSecret: "phase5-super-secret-jwt-key-minimum-32-chars", JWTIssuer: "rukuno-test",
			AccessTokenTTL: 15 * time.Minute, RefreshTokenTTL: time.Hour, SessionTTL: time.Hour,
			PasswordResetTTL: 15 * time.Minute, PasswordMinLength: 8,
			LockoutMaxAttempts: 5, LockoutWindow: 15 * time.Minute, LockoutDuration: 15 * time.Minute,
			LoginRateLimitMax: 100, LoginRateLimitWindow: time.Minute,
		},
	}

	emailSvc, _ := email.New(config.EmailConfig{Driver: "log", FromAddress: "noreply@rukuno.io"}, zerolog.Nop())
	iamMod, err := iam.NewModule(pg, nil, cfg, emailSvc, zerolog.Nop())
	if err != nil {
		t.Fatalf("iam module: %v", err)
	}
	orgMod := organization.NewModule(pg, iamMod.Audit, iamMod.Middleware)
	objStore, _ := storage.New(config.StorageConfig{Driver: "local", LocalDir: t.TempDir()})
	empMod := employee.NewModule(pg, iamMod.Authz, iamMod.Audit, objStore, iamMod.Middleware)
	router := app.BuildRouter(cfg, zerolog.Nop(), metrics.New(), noopChecker{}, noopChecker{}, iamMod, orgMod, empMod)

	// Seed tenant, 2 companies, HR admin (authorized for Company A only) & non-PII viewer.
	slug := "p5-" + uuid.NewString()[:8]
	var tenantID, compA, compB, hrUserID, viewerUserID, hrRoleID, viewerRoleID uuid.UUID
	if err := pg.Pool.QueryRow(ctx, `INSERT INTO tenants (name, slug) VALUES ($1, $2) RETURNING id`, "Phase5 Corp", slug).Scan(&tenantID); err != nil {
		t.Fatalf("seed tenant: %v", err)
	}
	defer func() {
		_, _ = pg.Pool.Exec(ctx, `DELETE FROM audit_logs WHERE tenant_id = $1`, tenantID)
		_, _ = pg.Pool.Exec(ctx, `DELETE FROM employee_transfers WHERE tenant_id = $1`, tenantID)
		_, _ = pg.Pool.Exec(ctx, `DELETE FROM employee_status_histories WHERE tenant_id = $1`, tenantID)
		_, _ = pg.Pool.Exec(ctx, `DELETE FROM employee_employment_histories WHERE tenant_id = $1`, tenantID)
		_, _ = pg.Pool.Exec(ctx, `DELETE FROM reporting_relationships WHERE tenant_id = $1`, tenantID)
		_, _ = pg.Pool.Exec(ctx, `DELETE FROM employee_documents WHERE tenant_id = $1`, tenantID)
		_, _ = pg.Pool.Exec(ctx, `DELETE FROM document_categories WHERE tenant_id = $1`, tenantID)
		_, _ = pg.Pool.Exec(ctx, `DELETE FROM employees WHERE tenant_id = $1`, tenantID)
		_, _ = pg.Pool.Exec(ctx, `DELETE FROM job_positions WHERE tenant_id = $1`, tenantID)
		_, _ = pg.Pool.Exec(ctx, `DELETE FROM designations WHERE tenant_id = $1`, tenantID)
		_, _ = pg.Pool.Exec(ctx, `DELETE FROM departments WHERE tenant_id = $1`, tenantID)
		_, _ = pg.Pool.Exec(ctx, `DELETE FROM branches WHERE tenant_id = $1`, tenantID)
		_, _ = pg.Pool.Exec(ctx, `DELETE FROM user_roles WHERE user_id IN (SELECT id FROM users WHERE tenant_id = $1)`, tenantID)
		_, _ = pg.Pool.Exec(ctx, `DELETE FROM roles WHERE tenant_id = $1`, tenantID)
		_, _ = pg.Pool.Exec(ctx, `DELETE FROM companies WHERE tenant_id = $1`, tenantID)
		_, _ = pg.Pool.Exec(ctx, `DELETE FROM refresh_tokens WHERE tenant_id = $1`, tenantID)
		_, _ = pg.Pool.Exec(ctx, `DELETE FROM user_sessions WHERE tenant_id = $1`, tenantID)
		_, _ = pg.Pool.Exec(ctx, `DELETE FROM users WHERE tenant_id = $1`, tenantID)
		_, _ = pg.Pool.Exec(ctx, `DELETE FROM tenants WHERE id = $1`, tenantID)
	}()

	_ = pg.Pool.QueryRow(ctx, `INSERT INTO companies (tenant_id, code, name) VALUES ($1, 'COMPA', 'Company A') RETURNING id`, tenantID).Scan(&compA)
	_ = pg.Pool.QueryRow(ctx, `INSERT INTO companies (tenant_id, code, name) VALUES ($1, 'COMPB', 'Company B') RETURNING id`, tenantID).Scan(&compB)

	hash, _ := security.HashPassword("StrongPass123!", security.DefaultArgon2Params())
	hrEmail := fmt.Sprintf("hr-%s@rukuno.io", slug)
	viewerEmail := fmt.Sprintf("viewer-%s@rukuno.io", slug)
	_ = pg.Pool.QueryRow(ctx, `INSERT INTO users (tenant_id, email, password_hash, full_name, is_active) VALUES ($1, $2, $3, 'HR Admin', TRUE) RETURNING id`, tenantID, hrEmail, hash).Scan(&hrUserID)
	_ = pg.Pool.QueryRow(ctx, `INSERT INTO users (tenant_id, email, password_hash, full_name, is_active) VALUES ($1, $2, $3, 'Viewer', TRUE) RETURNING id`, tenantID, viewerEmail, hash).Scan(&viewerUserID)

	_ = pg.Pool.QueryRow(ctx, `INSERT INTO roles (tenant_id, data_scope, code, name, is_system) VALUES ($1, 'company', 'hr_admin', 'HR Admin', TRUE) RETURNING id`, tenantID).Scan(&hrRoleID)
	_ = pg.Pool.QueryRow(ctx, `INSERT INTO roles (tenant_id, data_scope, code, name, is_system) VALUES ($1, 'company', 'viewer', 'Viewer', FALSE) RETURNING id`, tenantID).Scan(&viewerRoleID)

	for _, code := range []string{"org:read", "org:write", "employees:read", "employees:write", "employees:pii:read"} {
		var pid uuid.UUID
		if err := pg.Pool.QueryRow(ctx, `INSERT INTO permissions (code, module, action, description) VALUES ($1, 'hr', $2, $3) ON CONFLICT (code) DO UPDATE SET code = EXCLUDED.code RETURNING id`, code, code, code).Scan(&pid); err != nil {
			t.Fatalf("seed perm %s: %v", code, err)
		}
		if _, err := pg.Pool.Exec(ctx, `INSERT INTO role_permissions (role_id, permission_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`, hrRoleID, pid); err != nil {
			t.Fatalf("seed hr role_perm: %v", err)
		}
		if code == "org:read" || code == "employees:read" {
			if _, err := pg.Pool.Exec(ctx, `INSERT INTO role_permissions (role_id, permission_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`, viewerRoleID, pid); err != nil {
				t.Fatalf("seed viewer role_perm: %v", err)
			}
		}
	}
	// Scope both users strictly to Company A!
	if _, err := pg.Pool.Exec(ctx, `INSERT INTO user_roles (tenant_id, user_id, role_id, company_id) VALUES ($1, $2, $3, $4)`, tenantID, hrUserID, hrRoleID, compA); err != nil {
		t.Fatalf("seed hr user_role: %v", err)
	}
	if _, err := pg.Pool.Exec(ctx, `INSERT INTO user_roles (tenant_id, user_id, role_id, company_id) VALUES ($1, $2, $3, $4)`, tenantID, viewerUserID, viewerRoleID, compA); err != nil {
		t.Fatalf("seed viewer user_role: %v", err)
	}

	doJSON := func(method, path, token, companyID string, body any) *httptest.ResponseRecorder {
		var buf bytes.Buffer
		if body != nil {
			_ = json.NewEncoder(&buf).Encode(body)
		}
		req := httptest.NewRequest(method, path, &buf)
		req.Header.Set("Content-Type", "application/json")
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
		}
		if companyID != "" {
			req.Header.Set("X-Company-ID", companyID)
		}
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}

	login := func(emailAddr string) string {
		rec := doJSON(http.MethodPost, "/api/v1/auth/login", "", "", map[string]string{
			"tenant_slug": slug, "email": emailAddr, "password": "StrongPass123!",
		})
		if rec.Code != http.StatusOK {
			t.Fatalf("login failed (%d): %s", rec.Code, rec.Body.String())
		}
		var env struct {
			Data struct {
				AccessToken string `json:"access_token"`
			} `json:"data"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &env)
		return env.Data.AccessToken
	}

	hrToken := login(hrEmail)
	viewerToken := login(viewerEmail)

	// 1. Multi-company boundary: HR Admin cannot access Company B.
	if rec := doJSON(http.MethodGet, "/api/v1/branches", hrToken, compB.String(), nil); rec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 for unauthorized Company B, got %d", rec.Code)
	}

	// 2. Organization setup: Branch, Parent+Child Department hierarchy, Designations, Position.
	rec := doJSON(http.MethodPost, "/api/v1/branches", hrToken, compA.String(), map[string]any{"code": "JKT", "name": "Jakarta HQ", "city": "Jakarta"})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create branch: %d %s", rec.Code, rec.Body.String())
	}
	var branchEnv struct {
		Data struct {
			ID uuid.UUID `json:"id"`
		} `json:"data"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &branchEnv)

	rec = doJSON(http.MethodPost, "/api/v1/departments", hrToken, compA.String(), map[string]any{"code": "ENG", "name": "Engineering"})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create root dept: %d %s", rec.Code, rec.Body.String())
	}
	var rootDeptEnv struct {
		Data struct {
			ID uuid.UUID `json:"id"`
		} `json:"data"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &rootDeptEnv)

	rec = doJSON(http.MethodPost, "/api/v1/departments", hrToken, compA.String(), map[string]any{
		"code": "PLAT", "name": "Platform", "parent_id": rootDeptEnv.Data.ID,
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create child dept: %d %s", rec.Code, rec.Body.String())
	}
	var childDeptEnv struct {
		Data struct {
			ID uuid.UUID `json:"id"`
		} `json:"data"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &childDeptEnv)

	rec = doJSON(http.MethodGet, "/api/v1/departments/hierarchy", hrToken, compA.String(), nil)
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "Platform") {
		t.Fatalf("expected nested department hierarchy, got %d %s", rec.Code, rec.Body.String())
	}

	rec = doJSON(http.MethodPost, "/api/v1/designations", hrToken, compA.String(), map[string]any{"code": "SWE", "name": "Software Engineer"})
	var desig1 struct {
		Data struct {
			ID uuid.UUID `json:"id"`
		} `json:"data"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &desig1)
	rec = doJSON(http.MethodPost, "/api/v1/designations", hrToken, compA.String(), map[string]any{"code": "SRSWE", "name": "Senior Software Engineer"})
	var desig2 struct {
		Data struct {
			ID uuid.UUID `json:"id"`
		} `json:"data"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &desig2)

	// 3. Employee Onboarding + Duplicate Employee Number Protection + Reporting Cycle Prevention.
	rec = doJSON(http.MethodPost, "/api/v1/employees", hrToken, compA.String(), map[string]any{
		"employee_number": "EMP-001", "first_name": "Budi", "last_name": "Santoso",
		"work_email": "budi@compa.id", "hire_date": "2026-01-01",
		"national_id_nik": "3174011234567890", "tax_id_npwp": "092542943407000",
		"branch_id": branchEnv.Data.ID, "department_id": rootDeptEnv.Data.ID, "designation_id": desig1.Data.ID,
	})
	if rec.Code != http.StatusCreated {
		t.Fatalf("create employee 1: %d %s", rec.Code, rec.Body.String())
	}
	var emp1 struct {
		Data employee.EmployeeView `json:"data"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &emp1)

	// Duplicate employee number within Company A -> 409 Conflict.
	if dup := doJSON(http.MethodPost, "/api/v1/employees", hrToken, compA.String(), map[string]any{
		"employee_number": "emp-001", "first_name": "Dup", "work_email": "dup@compa.id", "hire_date": "2026-01-02",
	}); dup.Code != http.StatusConflict {
		t.Fatalf("expected 409 for duplicate employee_number, got %d", dup.Code)
	}

	rec = doJSON(http.MethodPost, "/api/v1/employees", hrToken, compA.String(), map[string]any{
		"employee_number": "EMP-002", "first_name": "Sari", "last_name": "Dewi",
		"work_email": "sari@compa.id", "hire_date": "2026-01-01", "initial_status": "active",
	})
	var emp2 struct {
		Data employee.EmployeeView `json:"data"`
	}
	_ = json.Unmarshal(rec.Body.Bytes(), &emp2)

	t.Run("activation on hire date completes placement without overlapping history", func(t *testing.T) {
		r := doJSON("POST", "/api/v1/employees", hrToken, compA.String(), map[string]any{
			"employee_number": "DAY-1", "first_name": "Nara", "work_email": "day1@compa.id", "hire_date": "2026-01-01",
			"designation_id": desig1.Data.ID,
		})
		var emp struct {
			Data employee.EmployeeView `json:"data"`
		}
		if r.Code != 201 || json.Unmarshal(r.Body.Bytes(), &emp) != nil {
			t.Fatalf("create: %d %s", r.Code, r.Body)
		}
		path := "/api/v1/employees/" + emp.Data.ID.String()
		action := map[string]any{"action": "activate", "reason": "Start work", "effective_date": "2026-01-01", "department_id": rootDeptEnv.Data.ID, "designation_id": desig2.Data.ID}
		if r := doJSON("POST", path+"/lifecycle", hrToken, compA.String(), action); r.Code != 409 {
			t.Fatalf("cannot overwrite existing hire designation: %d", r.Code)
		}
		delete(action, "designation_id")
		if r := doJSON("POST", path+"/lifecycle", hrToken, compA.String(), action); r.Code != 200 {
			t.Fatalf("activate: %d %s", r.Code, r.Body)
		}
		var history struct {
			Data employee.EmployeeHistoryBundle `json:"data"`
		}
		r = doJSON("GET", path+"/history", hrToken, compA.String(), nil)
		if r.Code != 200 || json.Unmarshal(r.Body.Bytes(), &history) != nil || len(history.Data.EmploymentHistories) != 1 || len(history.Data.StatusHistories) != 2 {
			t.Fatalf("history: %d %s", r.Code, r.Body)
		}
		h := history.Data.EmploymentHistories[0]
		if h.ChangeType != "hire" || h.DepartmentID.UUID != rootDeptEnv.Data.ID || h.DesignationID.UUID != desig1.Data.ID || history.Data.StatusHistories[0].ToStatus != "active" {
			t.Fatalf("unexpected history: %s", r.Body)
		}
	})

	// Assign EMP-001 -> reports to EMP-002 (valid), then EMP-002 -> reports to EMP-001 (cycle -> 422!).
	if r := doJSON(http.MethodPost, "/api/v1/reporting-relationships", hrToken, compA.String(), map[string]any{
		"employee_id": emp1.Data.ID, "manager_id": emp2.Data.ID, "effective_from": "2026-01-01",
	}); r.Code != http.StatusCreated {
		t.Fatalf("expected 201 for valid reporting, got %d %s", r.Code, r.Body.String())
	}
	if r := doJSON(http.MethodPost, "/api/v1/reporting-relationships", hrToken, compA.String(), map[string]any{
		"employee_id": emp2.Data.ID, "manager_id": emp1.Data.ID, "effective_from": "2026-01-01",
	}); r.Code != http.StatusUnprocessableEntity {
		t.Fatalf("expected 422 for reporting cycle, got %d %s", r.Code, r.Body.String())
	}

	// 4. Sensitive PII protection: Viewer (without employees:pii:read) sees masked NIK; HR sees full NIK.
	vRec := doJSON(http.MethodGet, "/api/v1/employees/"+emp1.Data.ID.String(), viewerToken, compA.String(), nil)
	if vRec.Code != http.StatusOK || strings.Contains(vRec.Body.String(), "3174011234567890") || !strings.Contains(vRec.Body.String(), "************7890") {
		t.Fatalf("expected masked NIK for viewer, got %d %s", vRec.Code, vRec.Body.String())
	}
	hRec := doJSON(http.MethodGet, "/api/v1/employees/"+emp1.Data.ID.String(), hrToken, compA.String(), nil)
	if hRec.Code != http.StatusOK || !strings.Contains(hRec.Body.String(), "3174011234567890") {
		t.Fatalf("expected unmasked NIK for HR with employees:pii:read, got %d", hRec.Code)
	}

	// 5. Full Employee Lifecycle preserving history: activate -> promote -> transfer -> suspend -> activate -> terminate -> rehire.
	steps := []map[string]any{
		{"action": "activate", "effective_date": "2026-02-01", "reason": "Passed onboarding"},
		{"action": "promote", "effective_date": "2026-03-01", "reason": "Strong performance", "designation_id": desig2.Data.ID},
		{"action": "transfer", "effective_date": "2026-04-01", "reason": "Moved to Platform", "department_id": childDeptEnv.Data.ID},
		{"action": "suspend", "effective_date": "2026-05-01", "reason": "Policy review"},
		{"action": "activate", "effective_date": "2026-05-15", "reason": "Cleared review"},
		{"action": "terminate", "effective_date": "2026-06-01", "reason": "Contract ended"},
		{"action": "rehire", "effective_date": "2026-07-01", "reason": "Rehired for Q3 project"},
	}
	for _, st := range steps {
		r := doJSON(http.MethodPost, "/api/v1/employees/"+emp1.Data.ID.String()+"/lifecycle", hrToken, compA.String(), st)
		if r.Code != http.StatusOK {
			t.Fatalf("lifecycle %v failed (%d): %s", st["action"], r.Code, r.Body.String())
		}
	}

	// Verify immutable history preserved all transitions and transfers!
	histRec := doJSON(http.MethodGet, "/api/v1/employees/"+emp1.Data.ID.String()+"/history", hrToken, compA.String(), nil)
	if histRec.Code != http.StatusOK {
		t.Fatalf("get history: %d %s", histRec.Code, histRec.Body.String())
	}
	var histEnv struct {
		Data employee.EmployeeHistoryBundle `json:"data"`
	}
	_ = json.Unmarshal(histRec.Body.Bytes(), &histEnv)
	if len(histEnv.Data.EmploymentHistories) < 6 {
		t.Fatalf("expected >=6 preserved employment history entries, got %d", len(histEnv.Data.EmploymentHistories))
	}
	if len(histEnv.Data.Transfers) != 1 {
		t.Fatalf("expected 1 preserved transfer record, got %d", len(histEnv.Data.Transfers))
	}

	var data bytes.Buffer
	form := multipart.NewWriter(&data)
	_ = form.WriteField("document_type", "contract")
	_ = form.WriteField("title", "Employment contract")
	part, err := form.CreateFormFile("file", "contract.pdf")
	if err != nil {
		t.Fatal(err)
	}
	const document = "%PDF-1.4\ntest"
	_, _ = part.Write([]byte(document))
	if err = form.Close(); err != nil {
		t.Fatal(err)
	}
	path := "/api/v1/employees/" + emp2.Data.ID.String() + "/documents/"
	upload := httptest.NewRequest("POST", path+"upload", &data)
	upload.Header.Set("Authorization", "Bearer "+hrToken)
	upload.Header.Set("X-Company-ID", compA.String())
	upload.Header.Set("Content-Type", form.FormDataContentType())
	resp := httptest.NewRecorder()
	router.ServeHTTP(resp, upload)
	var doc struct {
		Data struct {
			ID string `json:"id"`
		} `json:"data"`
	}
	if resp.Code != 201 || json.Unmarshal(resp.Body.Bytes(), &doc) != nil {
		t.Fatalf("upload: %d %s", resp.Code, resp.Body.String())
	}
	if got := doJSON("GET", path+doc.Data.ID, hrToken, compA.String(), nil); got.Code != 200 || got.Body.String() != document {
		t.Fatalf("download: %d", got.Code)
	}
	if got := doJSON("GET", path+doc.Data.ID, viewerToken, compA.String(), nil); got.Code != 404 {
		t.Fatalf("private document: %d", got.Code)
	}

	batch := []map[string]string{
		{"employee_number": "EMP-111", "first_name": "Demo", "work_email": "demo@compa.id", "hire_date": "2026-01-02"},
		{"employee_number": "EMP-002", "first_name": "Duplicate", "work_email": "duplicate@compa.id", "hire_date": "2026-01-03"},
	}
	atomic := func() int {
		return doJSON("POST", "/api/v1/employees/import/atomic", hrToken, compA.String(), map[string]any{"rows": batch}).Code
	}
	if code := atomic(); code != 409 {
		t.Fatalf("expected conflict: %d", code)
	}
	batch[1]["employee_number"] = "EMP-112"
	if code := atomic(); code != 201 {
		t.Fatalf("failed to reimport rolled-back rows: %d", code)
	}

	// 6. Bulk CSV import (2 valid, 1 invalid) + CSV & Excel (.xlsx) export.
	csvBody := "employee_number,first_name,last_name,work_email,hire_date,ptkp_status,initial_status\n" +
		"EMP-101,Andi,Wijaya,andi@compa.id,2026-02-01,TK/0,active\n" +
		"EMP-102,BadEmail,User,not-an-email,2026-02-01,TK/0,active\n" +
		"EMP-103,Citra,Lestari,citra@compa.id,2026-02-01,K/1,active\n"
	impReq := httptest.NewRequest(http.MethodPost, "/api/v1/employees/import", strings.NewReader(csvBody))
	impReq.Header.Set("Authorization", "Bearer "+hrToken)
	impReq.Header.Set("X-Company-ID", compA.String())
	impRec := httptest.NewRecorder()
	router.ServeHTTP(impRec, impReq)
	if impRec.Code != http.StatusOK {
		t.Fatalf("bulk import: %d %s", impRec.Code, impRec.Body.String())
	}
	var impEnv struct {
		Data employee.BulkImportResult `json:"data"`
	}
	_ = json.Unmarshal(impRec.Body.Bytes(), &impEnv)
	if impEnv.Data.ImportedRows != 2 || impEnv.Data.FailedRows != 1 {
		t.Fatalf("expected 2 imported and 1 failed, got %+v", impEnv.Data)
	}

	// Verify CSV export masks NIK for viewer.
	csvExp := doJSON(http.MethodGet, "/api/v1/employees/export?format=csv", viewerToken, compA.String(), nil)
	if csvExp.Code != http.StatusOK || strings.Contains(csvExp.Body.String(), "3174011234567890") || !strings.Contains(csvExp.Body.String(), "EMP-101") {
		t.Fatalf("unexpected CSV export: %d %s", csvExp.Code, csvExp.Body.String())
	}

	// Verify Excel (.xlsx) export parses cleanly with excelize.
	xlsxExp := doJSON(http.MethodGet, "/api/v1/employees/export?format=xlsx", hrToken, compA.String(), nil)
	if xlsxExp.Code != http.StatusOK {
		t.Fatalf("xlsx export failed: %d", xlsxExp.Code)
	}
	xlFile, err := excelize.OpenReader(bytes.NewReader(xlsxExp.Body.Bytes()))
	if err != nil {
		t.Fatalf("open exported xlsx: %v", err)
	}
	rows, err := xlFile.GetRows("Employees")
	if err != nil || len(rows) < 5 {
		t.Fatalf("expected >=5 rows (header + 4 employees) in xlsx, got %d (err=%v)", len(rows), err)
	}
	if _, err = pg.Pool.Exec(ctx, `UPDATE roles SET data_scope='self' WHERE id=$1`, viewerRoleID); err != nil {
		t.Fatal(err)
	}
	if _, err = pg.Pool.Exec(ctx, `UPDATE employees SET user_id=$1 WHERE id=$2`, viewerUserID, emp2.Data.ID); err != nil {
		t.Fatal(err)
	}
	if got := doJSON("GET", path+doc.Data.ID, viewerToken, compA.String(), nil); got.Code != 404 {
		t.Fatalf("private category: %d", got.Code)
	}
	if _, err = pg.Pool.Exec(ctx, `INSERT INTO document_categories(tenant_id,company_id,code,name,access_policy) VALUES ($1,$2,'CONTRACT','Contract','employee_self')`, tenantID, compA); err != nil {
		t.Fatal(err)
	}
	if got := doJSON("GET", path+doc.Data.ID, viewerToken, compA.String(), nil); got.Code != 200 || got.Body.String() != document {
		t.Fatalf("own contract: %d", got.Code)
	}
	if got := doJSON("GET", "/api/v1/employees/"+emp1.Data.ID.String()+"/documents", viewerToken, compA.String(), nil); got.Code != 403 {
		t.Fatalf("foreign documents: %d", got.Code)
	}
	if _, err = pg.Pool.Exec(ctx, `INSERT INTO role_permissions(role_id,permission_id) SELECT $1,id FROM permissions WHERE code='employees:write'`, viewerRoleID); err != nil {
		t.Fatal(err)
	}
	if got := doJSON("POST", path+"upload", viewerToken, compA.String(), nil); got.Code != 403 {
		t.Fatalf("self upload: %d", got.Code)
	}
	if got := doJSON("PUT", "/api/v1/employees/"+emp2.Data.ID.String(), viewerToken, compA.String(), nil); got.Code != 403 {
		t.Fatalf("self profile mutation: %d", got.Code)
	}
}
