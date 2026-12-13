package iam_test

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/cookiejar"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/danday-git/hris-platform/internal/app"
	"github.com/danday-git/hris-platform/internal/config"
	"github.com/danday-git/hris-platform/internal/infrastructure/database"
	"github.com/danday-git/hris-platform/internal/infrastructure/email"
	"github.com/danday-git/hris-platform/internal/infrastructure/metrics"
	"github.com/danday-git/hris-platform/internal/modules/iam"
	"github.com/danday-git/hris-platform/internal/modules/iam/security"
	"github.com/google/uuid"
	"github.com/rs/zerolog"
)

type captureEmail struct {
	last email.Message
}

func (c *captureEmail) Send(_ context.Context, msg email.Message) error {
	c.last = msg
	return nil
}

type noopChecker struct{}

func (noopChecker) HealthCheck(context.Context) error { return nil }

func setupIAMTest(t *testing.T) (*database.Postgres, http.Handler, *captureEmail, *iamFixture) {
	t.Helper()
	dbURL := os.Getenv("TEST_DATABASE_URL")
	if dbURL == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping IAM PostgreSQL integration tests")
	}

	ctx := context.Background()
	migDir, _ := filepath.Abs(filepath.Join("..", "..", "..", "migrations"))
	mg, err := database.NewMigrator(dbURL, migDir)
	if err != nil {
		t.Fatalf("NewMigrator: %v", err)
	}
	if err := mg.Up(); err != nil {
		t.Fatalf("migrate up: %v", err)
	}
	_ = mg.Close()

	pg, err := database.NewPostgres(ctx, config.DatabaseConfig{
		URL:               dbURL,
		MaxConns:          5,
		MinConns:          1,
		MaxConnLifetime:   5 * time.Minute,
		MaxConnIdleTime:   time.Minute,
		HealthCheckPeriod: 30 * time.Second,
		ConnectTimeout:    5 * time.Second,
	})
	if err != nil {
		t.Fatalf("NewPostgres: %v", err)
	}
	t.Cleanup(pg.Close)

	cfg := &config.Config{
		App:  config.AppConfig{Name: "rukuno-test", Version: "0.4.0", Environment: config.EnvDevelopment},
		HTTP: config.HTTPConfig{MaxBodyBytes: 1 << 20},
		Auth: config.AuthConfig{
			JWTSecret:            "integration-test-jwt-secret-minimum-32-chars!!",
			JWTIssuer:            "rukuno-api",
			AccessTokenTTL:       15 * time.Minute,
			RefreshTokenTTL:      24 * time.Hour,
			SessionTTL:           24 * time.Hour,
			PasswordResetTTL:     15 * time.Minute,
			PasswordMinLength:    10,
			LockoutMaxAttempts:   3,
			LockoutWindow:        15 * time.Minute,
			LockoutDuration:      15 * time.Minute,
			LoginRateLimitMax:    50,
			LoginRateLimitWindow: 5 * time.Minute,
		},
		RateLimit: config.RateLimitConfig{Enabled: false},
	}

	mailer := &captureEmail{}
	mod, err := iam.NewModule(pg, nil, cfg, mailer, zerolog.Nop())
	if err != nil {
		t.Fatalf("NewModule: %v", err)
	}
	fastParams := security.Argon2Params{Memory: 8 * 1024, Iterations: 1, Parallelism: 1, SaltLength: 16, KeyLength: 32}
	mod.Auth.SetArgon2Params(fastParams)
	mod.Users.SetArgon2Params(fastParams)

	router := app.BuildRouter(cfg, zerolog.Nop(), metrics.New(), noopChecker{}, noopChecker{}, mod)
	fx := seedFixture(t, pg, fastParams)
	return pg, router, mailer, fx
}

type iamFixture struct {
	TenantSlug string
	TenantID   uuid.UUID
	CompanyA   uuid.UUID
	CompanyB   uuid.UUID
	AdminID    uuid.UUID
	AdminEmail string
	EmpID      uuid.UUID
	EmpEmail   string
	InactiveID uuid.UUID
	InactiveEm string
	AdminRole  uuid.UUID
	EmpRole    uuid.UUID
	PermIDs    []uuid.UUID
}

func seedFixture(t *testing.T, pg *database.Postgres, params security.Argon2Params) *iamFixture {
	t.Helper()
	ctx := context.Background()
	suffix := uuid.NewString()[:8]
	slug := "tenant-" + suffix

	var tenantID, compA, compB, adminID, empID, inactiveID, adminRoleID, empRoleID uuid.UUID
	if err := pg.Pool.QueryRow(ctx, `INSERT INTO tenants (slug, name) VALUES ($1, $2) RETURNING id`, slug, "Tenant "+suffix).Scan(&tenantID); err != nil {
		t.Fatalf("seed tenant: %v", err)
	}
	t.Cleanup(func() {
		_, _ = pg.Pool.Exec(context.Background(), `DELETE FROM audit_logs WHERE tenant_id = $1`, tenantID)
		_, _ = pg.Pool.Exec(context.Background(), `DELETE FROM password_reset_tokens WHERE tenant_id = $1`, tenantID)
		_, _ = pg.Pool.Exec(context.Background(), `DELETE FROM refresh_tokens WHERE tenant_id = $1`, tenantID)
		_, _ = pg.Pool.Exec(context.Background(), `DELETE FROM user_sessions WHERE tenant_id = $1`, tenantID)
		_, _ = pg.Pool.Exec(context.Background(), `DELETE FROM user_roles WHERE tenant_id = $1`, tenantID)
		_, _ = pg.Pool.Exec(context.Background(), `DELETE FROM roles WHERE tenant_id = $1`, tenantID)
		_, _ = pg.Pool.Exec(context.Background(), `DELETE FROM companies WHERE tenant_id = $1`, tenantID)
		_, _ = pg.Pool.Exec(context.Background(), `DELETE FROM users WHERE tenant_id = $1`, tenantID)
		_, _ = pg.Pool.Exec(context.Background(), `DELETE FROM tenants WHERE id = $1`, tenantID)
	})

	if err := pg.Pool.QueryRow(ctx, `INSERT INTO companies (tenant_id, code, name) VALUES ($1, 'COMPA', 'Company A') RETURNING id`, tenantID).Scan(&compA); err != nil {
		t.Fatalf("seed company A: %v", err)
	}
	if err := pg.Pool.QueryRow(ctx, `INSERT INTO companies (tenant_id, code, name) VALUES ($1, 'COMPB', 'Company B') RETURNING id`, tenantID).Scan(&compB); err != nil {
		t.Fatalf("seed company B: %v", err)
	}

	pwHash, _ := security.HashPassword("StrongPass#123", params)
	adminEmail := "admin-" + suffix + "@rukuno.io"
	empEmail := "emp-" + suffix + "@rukuno.io"
	inactiveEmail := "inactive-" + suffix + "@rukuno.io"

	if err := pg.Pool.QueryRow(ctx, `INSERT INTO users (tenant_id, email, password_hash, full_name, is_active) VALUES ($1, $2, $3, 'Admin User', true) RETURNING id`, tenantID, adminEmail, pwHash).Scan(&adminID); err != nil {
		t.Fatalf("seed admin: %v", err)
	}
	if err := pg.Pool.QueryRow(ctx, `INSERT INTO users (tenant_id, email, password_hash, full_name, is_active) VALUES ($1, $2, $3, 'Regular Employee', true) RETURNING id`, tenantID, empEmail, pwHash).Scan(&empID); err != nil {
		t.Fatalf("seed emp: %v", err)
	}
	if err := pg.Pool.QueryRow(ctx, `INSERT INTO users (tenant_id, email, password_hash, full_name, is_active) VALUES ($1, $2, $3, 'Inactive User', false) RETURNING id`, tenantID, inactiveEmail, pwHash).Scan(&inactiveID); err != nil {
		t.Fatalf("seed inactive: %v", err)
	}

	if err := pg.Pool.QueryRow(ctx, `INSERT INTO roles (tenant_id, code, name, data_scope, is_system) VALUES ($1, 'hr_admin', 'HR Admin', 'company', true) RETURNING id`, tenantID).Scan(&adminRoleID); err != nil {
		t.Fatalf("seed admin role: %v", err)
	}
	if err := pg.Pool.QueryRow(ctx, `INSERT INTO roles (tenant_id, code, name, data_scope, is_system) VALUES ($1, 'employee', 'Employee', 'self', true) RETURNING id`, tenantID).Scan(&empRoleID); err != nil {
		t.Fatalf("seed emp role: %v", err)
	}

	permCodes := []string{iam.PermUsersRead, iam.PermUsersWrite, iam.PermRolesRead, iam.PermRolesWrite, iam.PermPermsRead, iam.PermSessionsRead}
	var permIDs []uuid.UUID
	for _, code := range permCodes {
		var pid uuid.UUID
		err := pg.Pool.QueryRow(ctx, `
			INSERT INTO permissions (code, module, action, description)
			VALUES ($1, 'iam', $2, $3)
			ON CONFLICT (code) DO UPDATE SET code = EXCLUDED.code
			RETURNING id
		`, code, code, code).Scan(&pid)
		if err != nil {
			t.Fatalf("seed perm %s: %v", code, err)
		}
		permIDs = append(permIDs, pid)
		_, _ = pg.Pool.Exec(ctx, `INSERT INTO role_permissions (role_id, permission_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`, adminRoleID, pid)
	}

	// Admin has hr_admin scoped to Company A ONLY (not Company B).
	_, _ = pg.Pool.Exec(ctx, `INSERT INTO user_roles (tenant_id, user_id, role_id, company_id) VALUES ($1, $2, $3, $4)`, tenantID, adminID, adminRoleID, compA)
	// Employee has employee role scoped to Company A (no admin permissions).
	_, _ = pg.Pool.Exec(ctx, `INSERT INTO user_roles (tenant_id, user_id, role_id, company_id) VALUES ($1, $2, $3, $4)`, tenantID, empID, empRoleID, compA)

	return &iamFixture{
		TenantSlug: slug,
		TenantID:   tenantID,
		CompanyA:   compA,
		CompanyB:   compB,
		AdminID:    adminID,
		AdminEmail: adminEmail,
		EmpID:      empID,
		EmpEmail:   empEmail,
		InactiveID: inactiveID,
		InactiveEm: inactiveEmail,
		AdminRole:  adminRoleID,
		EmpRole:    empRoleID,
		PermIDs:    permIDs,
	}
}

func doJSON(t *testing.T, router http.Handler, method, path, bearer, companyID string, body any) *httptest.ResponseRecorder {
	t.Helper()
	var buf bytes.Buffer
	if body != nil {
		if err := json.NewEncoder(&buf).Encode(body); err != nil {
			t.Fatalf("encode body: %v", err)
		}
	}
	req := httptest.NewRequest(method, path, &buf)
	req.RemoteAddr = "192.0.2.10:4444"
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if bearer != "" {
		req.Header.Set("Authorization", "Bearer "+bearer)
	}
	if companyID != "" {
		req.Header.Set("X-Company-ID", companyID)
	}
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	return rec
}

func decodeData[T any](t *testing.T, rec *httptest.ResponseRecorder) T {
	t.Helper()
	var env struct {
		Success bool `json:"success"`
		Data    T    `json:"data"`
	}
	if err := json.NewDecoder(rec.Body).Decode(&env); err != nil {
		t.Fatalf("decode response (%d): %v", rec.Code, err)
	}
	return env.Data
}

func TestWebSessionLifecycle(t *testing.T) {
	_, router, _, fx := setupIAMTest(t)
	server := httptest.NewTLSServer(router)
	defer server.Close()
	client := server.Client()
	client.Jar, _ = cookiejar.New(nil)
	post := func(endpoint, access string, payload map[string]string) string {
		t.Helper()
		b, err := json.Marshal(payload)
		if err != nil {
			t.Fatal(err)
		}
		req, err := http.NewRequest("POST", server.URL+"/api/v1/auth/"+endpoint, bytes.NewReader(b))
		if err != nil {
			t.Fatal(err)
		}
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("X-Rukuno-Web", "1")
		req.Header.Set("Sec-Fetch-Site", "same-origin")
		if access != "" {
			req.Header.Set("Authorization", "Bearer "+access)
		}
		res, err := client.Do(req)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		if res.StatusCode != 200 {
			t.Fatalf("%s: %d", endpoint, res.StatusCode)
		}
		if endpoint == "logout" {
			if len(client.Jar.Cookies(req.URL)) != 0 {
				t.Fatal("logout did not clear cookie")
			}
			return ""
		}
		var result struct {
			Data iam.TokenPair `json:"data"`
		}
		if json.NewDecoder(res.Body).Decode(&result) != nil || result.Data.RefreshToken != "" || result.Data.AccessToken == "" || len(client.Jar.Cookies(req.URL)) != 1 {
			t.Fatalf("%s: expected access token and one refresh cookie", endpoint)
		}
		return result.Data.AccessToken
	}
	post("login", "", map[string]string{"tenant_slug": fx.TenantSlug, "email": fx.AdminEmail, "password": "StrongPass#123"})
	access := post("refresh", "", map[string]string{})
	post("logout", access, map[string]string{})
}

func TestIAMSecurityAndWorkflows(t *testing.T) {
	pg, router, mailer, fx := setupIAMTest(t)

	// 1. Inactive user cannot authenticate -> 403 ACCOUNT_INACTIVE
	rec := doJSON(t, router, http.MethodPost, "/api/v1/auth/login", "", "", map[string]string{
		"tenant_slug": fx.TenantSlug,
		"email":       fx.InactiveEm,
		"password":    "StrongPass#123",
	})
	if rec.Code != http.StatusForbidden {
		t.Fatalf("inactive user expected 403, got %d: %s", rec.Code, rec.Body.String())
	}

	// 2. Account lockout after 3 failed login attempts -> 423 ACCOUNT_LOCKED
	for i := 1; i <= 2; i++ {
		r := doJSON(t, router, http.MethodPost, "/api/v1/auth/login", "", "", map[string]string{
			"tenant_slug": fx.TenantSlug,
			"email":       fx.EmpEmail,
			"password":    "WrongPassword!",
		})
		if r.Code != http.StatusUnauthorized {
			t.Fatalf("attempt %d expected 401, got %d", i, r.Code)
		}
	}
	rLock := doJSON(t, router, http.MethodPost, "/api/v1/auth/login", "", "", map[string]string{
		"tenant_slug": fx.TenantSlug,
		"email":       fx.EmpEmail,
		"password":    "WrongPassword!",
	})
	if rLock.Code != http.StatusLocked {
		t.Fatalf("3rd failed attempt expected 423 Locked, got %d: %s", rLock.Code, rLock.Body.String())
	}

	// 3. Admin login succeeds -> returns access + refresh token pair
	rLogin := doJSON(t, router, http.MethodPost, "/api/v1/auth/login", "", "", map[string]string{
		"tenant_slug":  fx.TenantSlug,
		"email":        fx.AdminEmail,
		"password":     "StrongPass#123",
		"device_label": "macOS Safari",
	})
	if rLogin.Code != http.StatusOK {
		t.Fatalf("admin login expected 200, got %d: %s", rLogin.Code, rLogin.Body.String())
	}
	pair1 := decodeData[iam.TokenPair](t, rLogin)
	if pair1.AccessToken == "" || pair1.RefreshToken == "" {
		t.Fatal("expected non-empty access and refresh tokens")
	}

	// 4. Refresh token rotation works, and replaying old token triggers reuse detection + revokes entire family!
	rRot := doJSON(t, router, http.MethodPost, "/api/v1/auth/refresh", "", "", map[string]string{
		"refresh_token": pair1.RefreshToken,
	})
	if rRot.Code != http.StatusOK {
		t.Fatalf("refresh rotation expected 200, got %d: %s", rRot.Code, rRot.Body.String())
	}
	pair2 := decodeData[iam.TokenPair](t, rRot)
	if pair2.RefreshToken == pair1.RefreshToken {
		t.Fatal("rotated refresh token must differ from previous token")
	}

	// Replay old refresh token (pair1) -> 401 REFRESH_TOKEN_REUSED
	rReuse := doJSON(t, router, http.MethodPost, "/api/v1/auth/refresh", "", "", map[string]string{
		"refresh_token": pair1.RefreshToken,
	})
	if rReuse.Code != http.StatusUnauthorized || !strings.Contains(rReuse.Body.String(), "REFRESH_TOKEN_REUSED") {
		t.Fatalf("expected 401 REFRESH_TOKEN_REUSED, got %d: %s", rReuse.Code, rReuse.Body.String())
	}

	// Because the entire family and session were revoked on reuse, pair2's refresh AND access token must now fail!
	rAfterReuse := doJSON(t, router, http.MethodPost, "/api/v1/auth/refresh", "", "", map[string]string{
		"refresh_token": pair2.RefreshToken,
	})
	if rAfterReuse.Code != http.StatusUnauthorized {
		t.Fatalf("expected pair2 refresh token to be revoked after reuse attack, got %d", rAfterReuse.Code)
	}
	rMeRevoked := doJSON(t, router, http.MethodGet, "/api/v1/auth/me", pair2.AccessToken, "", nil)
	if rMeRevoked.Code != http.StatusUnauthorized {
		t.Fatalf("expected session access token to be rejected after reuse attack, got %d", rMeRevoked.Code)
	}

	// 5. Fresh admin login for RBAC, company-scope, and user management tests
	rLogin2 := doJSON(t, router, http.MethodPost, "/api/v1/auth/login", "", "", map[string]string{
		"tenant_slug": fx.TenantSlug,
		"email":       fx.AdminEmail,
		"password":    "StrongPass#123",
	})
	adminPair := decodeData[iam.TokenPair](t, rLogin2)

	// Company-level authorization: Company A -> 200, Company B -> 403 COMPANY_UNAUTHORIZED
	rCompA := doJSON(t, router, http.MethodGet, "/api/v1/users", adminPair.AccessToken, fx.CompanyA.String(), nil)
	if rCompA.Code != http.StatusOK {
		t.Fatalf("authorized company A expected 200, got %d: %s", rCompA.Code, rCompA.Body.String())
	}
	rCompB := doJSON(t, router, http.MethodGet, "/api/v1/users", adminPair.AccessToken, fx.CompanyB.String(), nil)
	if rCompB.Code != http.StatusForbidden || !strings.Contains(rCompB.Body.String(), "COMPANY_UNAUTHORIZED") {
		t.Fatalf("unauthorized company B expected 403 COMPANY_UNAUTHORIZED, got %d: %s", rCompB.Code, rCompB.Body.String())
	}

	// 6. Create user, assign roles, create custom role, list permissions
	rCreateUser := doJSON(t, router, http.MethodPost, "/api/v1/users", adminPair.AccessToken, fx.CompanyA.String(), map[string]any{
		"email":     "newuser-" + fx.TenantSlug + "@rukuno.io",
		"password":  "NewUserPass#123",
		"full_name": "New Employee",
	})
	if rCreateUser.Code != http.StatusCreated {
		t.Fatalf("create user expected 201, got %d: %s", rCreateUser.Code, rCreateUser.Body.String())
	}
	newUser := decodeData[iam.UserView](t, rCreateUser)

	// Assign employee role to new user in Company A
	rAssign := doJSON(t, router, http.MethodPost, "/api/v1/users/"+newUser.ID.String()+"/roles", adminPair.AccessToken, fx.CompanyA.String(), map[string]any{
		"company_id": fx.CompanyA,
		"role_ids":   []uuid.UUID{fx.EmpRole},
	})
	if rAssign.Code != http.StatusOK {
		t.Fatalf("assign roles expected 200, got %d: %s", rAssign.Code, rAssign.Body.String())
	}

	// Login as new non-admin employee -> verify RBAC & ownership checks
	rEmpLogin := doJSON(t, router, http.MethodPost, "/api/v1/auth/login", "", "", map[string]string{
		"tenant_slug": fx.TenantSlug,
		"email":       newUser.Email,
		"password":    "NewUserPass#123",
	})
	empPair := decodeData[iam.TokenPair](t, rEmpLogin)

	// Own profile -> 200 OK
	if rSelf := doJSON(t, router, http.MethodGet, "/api/v1/users/"+newUser.ID.String(), empPair.AccessToken, fx.CompanyA.String(), nil); rSelf.Code != http.StatusOK {
		t.Fatalf("employee viewing own profile expected 200, got %d", rSelf.Code)
	}
	// Another user's profile without iam:users:read -> 403 FORBIDDEN
	if rOther := doJSON(t, router, http.MethodGet, "/api/v1/users/"+fx.AdminID.String(), empPair.AccessToken, fx.CompanyA.String(), nil); rOther.Code != http.StatusForbidden {
		t.Fatalf("employee viewing other user expected 403, got %d", rOther.Code)
	}
	// Admin-only endpoint -> 403 FORBIDDEN
	if rList := doJSON(t, router, http.MethodGet, "/api/v1/users", empPair.AccessToken, fx.CompanyA.String(), nil); rList.Code != http.StatusForbidden {
		t.Fatalf("employee listing all users expected 403, got %d", rList.Code)
	}

	// 7. Forgot-password + single-use reset-password flow
	rForgot := doJSON(t, router, http.MethodPost, "/api/v1/auth/forgot-password", "", "", map[string]string{
		"tenant_slug": fx.TenantSlug,
		"email":       newUser.Email,
	})
	if rForgot.Code != http.StatusOK || mailer.last.TextBody == "" {
		t.Fatalf("forgot password failed: code=%d", rForgot.Code)
	}
	// Extract reset token from email body suffix ": <token>"
	parts := strings.Split(mailer.last.TextBody, ": ")
	resetToken := strings.TrimSpace(parts[len(parts)-1])

	rReset := doJSON(t, router, http.MethodPost, "/api/v1/auth/reset-password", "", "", map[string]string{
		"token":        resetToken,
		"new_password": "ResetPassword#456",
	})
	if rReset.Code != http.StatusOK {
		t.Fatalf("reset password expected 200, got %d: %s", rReset.Code, rReset.Body.String())
	}
	// Reusing reset token must fail with 401
	if rResetAgain := doJSON(t, router, http.MethodPost, "/api/v1/auth/reset-password", "", "", map[string]string{
		"token":        resetToken,
		"new_password": "AnotherPassword#789",
	}); rResetAgain.Code != http.StatusUnauthorized {
		t.Fatalf("reusing reset token expected 401, got %d", rResetAgain.Code)
	}
	// Old employee session was revoked on password reset
	if rOldSess := doJSON(t, router, http.MethodGet, "/api/v1/auth/me", empPair.AccessToken, "", nil); rOldSess.Code != http.StatusUnauthorized {
		t.Fatalf("old session after password reset expected 401, got %d", rOldSess.Code)
	}

	// 8. Roles & Permissions endpoints + Logout
	if rRoles := doJSON(t, router, http.MethodGet, "/api/v1/roles", adminPair.AccessToken, fx.CompanyA.String(), nil); rRoles.Code != http.StatusOK {
		t.Fatalf("GET /roles expected 200, got %d", rRoles.Code)
	}
	if rCreateRole := doJSON(t, router, http.MethodPost, "/api/v1/roles", adminPair.AccessToken, fx.CompanyA.String(), map[string]any{
		"code":           "payroll_auditor",
		"name":           "Payroll Auditor",
		"data_scope":     "company",
		"permission_ids": []uuid.UUID{fx.PermIDs[0]},
	}); rCreateRole.Code != http.StatusCreated {
		t.Fatalf("POST /roles expected 201, got %d: %s", rCreateRole.Code, rCreateRole.Body.String())
	}
	if rPerms := doJSON(t, router, http.MethodGet, "/api/v1/permissions", adminPair.AccessToken, fx.CompanyA.String(), nil); rPerms.Code != http.StatusOK {
		t.Fatalf("GET /permissions expected 200, got %d", rPerms.Code)
	}
	if rLogout := doJSON(t, router, http.MethodPost, "/api/v1/auth/logout", adminPair.AccessToken, "", map[string]any{
		"refresh_token": adminPair.RefreshToken,
	}); rLogout.Code != http.StatusOK {
		t.Fatalf("POST /logout expected 200, got %d", rLogout.Code)
	}
	if rPostLogout := doJSON(t, router, http.MethodGet, "/api/v1/auth/me", adminPair.AccessToken, "", nil); rPostLogout.Code != http.StatusUnauthorized {
		t.Fatalf("access token after logout expected 401, got %d", rPostLogout.Code)
	}

	// 9. Verify security audit logs were recorded in PostgreSQL
	var auditCount int
	if err := pg.Pool.QueryRow(context.Background(), `SELECT count(*) FROM audit_logs WHERE tenant_id = $1`, fx.TenantID).Scan(&auditCount); err != nil {
		t.Fatalf("query audit_logs: %v", err)
	}
	if auditCount < 6 {
		t.Fatalf("expected >= 6 security audit events recorded, got %d", auditCount)
	}
}
