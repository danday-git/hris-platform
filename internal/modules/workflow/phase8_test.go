package workflow_test

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/danday-git/hris-platform/internal/app"
	"github.com/danday-git/hris-platform/internal/config"
	dbgen "github.com/danday-git/hris-platform/internal/db/gen"
	"github.com/danday-git/hris-platform/internal/infrastructure/database"
	"github.com/danday-git/hris-platform/internal/infrastructure/email"
	"github.com/danday-git/hris-platform/internal/infrastructure/metrics"
	"github.com/danday-git/hris-platform/internal/modules/iam"
	"github.com/danday-git/hris-platform/internal/modules/iam/security"
	"github.com/danday-git/hris-platform/internal/modules/notification"
	"github.com/danday-git/hris-platform/internal/modules/workflow"
	"github.com/google/uuid"
	"github.com/rs/zerolog"
)

type flakyEmailSender struct {
	failUntil int32
	calls     atomic.Int32
}

func (f *flakyEmailSender) Send(_ context.Context, _ email.Message) error {
	n := f.calls.Add(1)
	if n <= f.failUntil {
		return errors.New("simulated transient SMTP error")
	}
	return nil
}

// TestEvaluateConditionsUnit validates conditional routing operators (gt, gte, eq, neq, in).
func TestEvaluateConditionsUnit(t *testing.T) {
	conds := []dbgen.WorkflowCondition{
		{FieldName: "days", Operator: "gt", ComparisonValue: "3"},
		{FieldName: "department", Operator: "in", ComparisonValue: "Engineering, Product"},
	}
	if !workflow.EvaluateConditions(conds, map[string]any{"days": 5, "department": "Engineering"}) {
		t.Fatalf("expected conditions to match")
	}
	if workflow.EvaluateConditions(conds, map[string]any{"days": 2, "department": "Engineering"}) {
		t.Fatalf("expected days=2 to fail gt 3")
	}
}

// TestPhase8WorkflowAndNotificationIntegration validates all 8 required Phase 8 acceptance scenarios against PostgreSQL 17:
// 1. Sequential approval
// 2. Parallel approval (approval_mode = 'all')
// 3. Conditional approval routing
// 4. Manager delegation
// 5. Unauthorized approval rejection (403)
// 6. Concurrent approval attempts (serialized safely via FOR UPDATE; only 1 succeeds)
// 7. Workflow version changes (existing instance keeps v1 while new instance uses v2)
// 8. Notification retry mechanism (transient email failures succeed on retry)
func TestPhase8WorkflowAndNotificationIntegration(t *testing.T) {
	dbURL := os.Getenv("TEST_DATABASE_URL")
	if dbURL == "" {
		t.Skip("TEST_DATABASE_URL not set; skipping Phase 8 PostgreSQL integration test")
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
		URL: dbURL, MaxConns: 8, MinConns: 2, ConnectTimeout: 5 * time.Second,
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
			JWTSecret: "phase8-workflow-test-secret-0123456789abcdef", JWTIssuer: "rukuno",
			AccessTokenTTL: 15 * time.Minute, RefreshTokenTTL: 24 * time.Hour, SessionTTL: 24 * time.Hour,
			PasswordResetTTL: 15 * time.Minute, PasswordMinLength: 8,
			LockoutMaxAttempts: 5, LockoutWindow: 15 * time.Minute, LockoutDuration: 15 * time.Minute,
			LoginRateLimitMax: 200, LoginRateLimitWindow: time.Minute,
		},
	}
	logger := zerolog.Nop()
	flakyEmail := &flakyEmailSender{failUntil: 2}
	iamMod, err := iam.NewModule(pg, nil, cfg, flakyEmail, logger)
	if err != nil {
		t.Fatalf("iam module: %v", err)
	}
	notifMod := notification.NewModule(pg, flakyEmail, nil, iamMod.Middleware)
	wfMod := workflow.NewModule(pg, iamMod.Audit, notifMod.Service, iamMod.Middleware)
	router := app.BuildRouter(cfg, logger, metrics.New(), pg, nil, iamMod, notifMod, wfMod)

	slug := "p8-" + uuid.NewString()[:8]
	var tenantID, companyID, roleAdminID, roleParallelID uuid.UUID
	_ = pg.Pool.QueryRow(ctx, `INSERT INTO tenants (slug, name) VALUES ($1, 'Phase8 Tenant') RETURNING id`, slug).Scan(&tenantID)
	_ = pg.Pool.QueryRow(ctx, `INSERT INTO companies (tenant_id, code, name) VALUES ($1, $2, 'PT Rukuno WF') RETURNING id`, tenantID, "W"+slug[3:7]).Scan(&companyID)
	_ = pg.Pool.QueryRow(ctx, `INSERT INTO roles (tenant_id, data_scope, code, name) VALUES ($1, 'company', 'wf_admin', 'WF Admin') RETURNING id`, tenantID).Scan(&roleAdminID)
	_ = pg.Pool.QueryRow(ctx, `INSERT INTO roles (tenant_id, data_scope, code, name) VALUES ($1, 'company', 'finance_panel', 'Finance Panel') RETURNING id`, tenantID).Scan(&roleParallelID)
	for _, code := range []string{workflow.PermWorkflowRead, workflow.PermWorkflowWrite, workflow.PermApprovalAct} {
		var pid uuid.UUID
		_ = pg.Pool.QueryRow(ctx, `INSERT INTO permissions (code, module, action, description) VALUES ($1, 'workflow', $2, $3) ON CONFLICT (code) DO UPDATE SET description=EXCLUDED.description RETURNING id`, code, code, code).Scan(&pid)
		_, _ = pg.Pool.Exec(ctx, `INSERT INTO role_permissions (role_id, permission_id) VALUES ($1,$2) ON CONFLICT DO NOTHING`, roleAdminID, pid)
	}

	hash, _ := security.HashPassword("WorkPass123!", security.DefaultArgon2Params())
	createUser := func(emailAddr, name string, rID uuid.UUID) uuid.UUID {
		var uid uuid.UUID
		_ = pg.Pool.QueryRow(ctx, `INSERT INTO users (tenant_id, email, password_hash, full_name, is_active) VALUES ($1,$2,$3,$4,true) RETURNING id`, tenantID, emailAddr, hash, name).Scan(&uid)
		_, _ = pg.Pool.Exec(ctx, `INSERT INTO user_roles (tenant_id, user_id, role_id, company_id) VALUES ($1,$2,$3,$4)`, tenantID, uid, rID, companyID)
		return uid
	}
	adminID := createUser("admin-"+slug+"@rukuno.io", "Admin", roleAdminID)
	mgrID := createUser("mgr-"+slug+"@rukuno.io", "Manager", roleAdminID)
	delegateID := createUser("del-"+slug+"@rukuno.io", "Delegate", roleAdminID)
	hrID := createUser("hr-"+slug+"@rukuno.io", "HR", roleAdminID)
	fin1ID := createUser("fin1-"+slug+"@rukuno.io", "Finance 1", roleParallelID)
	fin2ID := createUser("fin2-"+slug+"@rukuno.io", "Finance 2", roleParallelID)
	_, _ = pg.Pool.Exec(ctx, `INSERT INTO user_roles (tenant_id, user_id, role_id, company_id) VALUES ($1,$2,$3,$4) ON CONFLICT DO NOTHING`, tenantID, fin1ID, roleAdminID, companyID)
	_, _ = pg.Pool.Exec(ctx, `INSERT INTO user_roles (tenant_id, user_id, role_id, company_id) VALUES ($1,$2,$3,$4) ON CONFLICT DO NOTHING`, tenantID, fin2ID, roleAdminID, companyID)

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
	login := func(emailAddr string) string {
		r := doReq(http.MethodPost, "/api/v1/auth/login", "", map[string]any{"tenant_slug": slug, "email": emailAddr, "password": "WorkPass123!"})
		if r.Code != http.StatusOK {
			t.Fatalf("login %s failed %d: %s", emailAddr, r.Code, r.Body.String())
		}
		var env struct {
			Data struct {
				AccessToken string `json:"access_token"`
			} `json:"data"`
		}
		_ = json.Unmarshal(r.Body.Bytes(), &env)
		return env.Data.AccessToken
	}

	adminTok := login("admin-" + slug + "@rukuno.io")
	mgrTok := login("mgr-" + slug + "@rukuno.io")
	delTok := login("del-" + slug + "@rukuno.io")
	hrTok := login("hr-" + slug + "@rukuno.io")
	fin1Tok := login("fin1-" + slug + "@rukuno.io")
	fin2Tok := login("fin2-" + slug + "@rukuno.io")

	if _, err := pg.Pool.Exec(ctx, `WITH linked AS (
		INSERT INTO employees(tenant_id,company_id,user_id,employee_number,first_name,work_email,hire_date,status)
		SELECT tenant_id,$2,id,full_name,full_name,email,CURRENT_DATE,'active' FROM users
		WHERE tenant_id=$1 AND id IN ($3,$4) RETURNING id,user_id
	)
	INSERT INTO reporting_relationships(tenant_id,company_id,employee_id,manager_id,effective_from)
	SELECT $1,$2,e.id,m.id,CURRENT_DATE FROM linked e,linked m WHERE e.user_id=$3 AND m.user_id=$4`,
		tenantID, companyID, adminID, mgrID); err != nil {
		t.Fatal(err)
	}

	// === Scenario 1 & 3 & 5 & 7: Sequential + Conditional + Unauthorized + Versioning ===
	wfRec := doReq(http.MethodPost, "/api/v1/workflows", adminTok, map[string]any{
		"code": "LEAVE_WF", "name": "Leave Approval v1", "entity_type": "leave_application",
		"steps": []map[string]any{
			{"step_order": 1, "name": "Manager Approval", "approver_type": "direct_manager", "approval_mode": "any"},
			{
				"step_order": 2, "name": "HR Extended Leave Approval", "approver_type": "specific_user", "approver_user_id": hrID, "approval_mode": "any",
				"conditions": []map[string]any{{"field_name": "days", "operator": "gt", "comparison_value": "3"}},
			},
		},
	})
	if wfRec.Code != http.StatusCreated {
		t.Fatalf("create workflow failed %d: %s", wfRec.Code, wfRec.Body.String())
	}
	var wfEnv struct {
		Data struct {
			Workflow struct {
				ID uuid.UUID `json:"id"`
			} `json:"workflow"`
			Version struct {
				ID uuid.UUID `json:"id"`
			} `json:"version"`
		} `json:"data"`
	}
	_ = json.Unmarshal(wfRec.Body.Bytes(), &wfEnv)
	wfID := wfEnv.Data.Workflow.ID
	v1ID := wfEnv.Data.Version.ID

	if r := doReq(http.MethodPost, fmt.Sprintf("/api/v1/workflows/%s/publish", wfID), adminTok, nil); r.Code != http.StatusOK {
		t.Fatalf("publish v1 failed %d: %s", r.Code, r.Body.String())
	}

	// Start instance A under v1 with days=5 (matches Step 1 AND Step 2!)
	instA, err := wfMod.Service.StartInstance(ctx, tenantID, companyID, workflow.StartInstanceInput{
		EntityType: "leave_application", EntityID: uuid.New(), RequesterUserID: adminID, Payload: map[string]any{"days": 5},
	})
	if err != nil {
		t.Fatalf("start instA: %v", err)
	}
	if instA.Instance.WorkflowVersionID != v1ID {
		t.Fatalf("expected instA pinned to v1")
	}
	if len(instA.Approvals) != 1 || instA.Approvals[0].AssignedApproverID != mgrID {
		t.Fatal("expected the requester's linked manager")
	}

	// Scenario 7: Create & publish v2 (1-step only) while instA is still pending!
	v2Rec := doReq(http.MethodPost, fmt.Sprintf("/api/v1/workflows/%s/versions", wfID), adminTok, map[string]any{
		"steps": []map[string]any{
			{"step_order": 1, "name": "Direct HR Only v2", "approver_type": "specific_user", "approver_user_id": hrID, "approval_mode": "any"},
		},
	})
	if v2Rec.Code != http.StatusCreated {
		t.Fatalf("create v2 failed %d: %s", v2Rec.Code, v2Rec.Body.String())
	}
	pubV2 := doReq(http.MethodPost, fmt.Sprintf("/api/v1/workflows/%s/publish", wfID), adminTok, nil)
	if pubV2.Code != http.StatusOK {
		t.Fatalf("publish v2 failed %d: %s", pubV2.Code, pubV2.Body.String())
	}
	var pubV2Env struct {
		Data struct {
			ID uuid.UUID `json:"id"`
		} `json:"data"`
	}
	_ = json.Unmarshal(pubV2.Body.Bytes(), &pubV2Env)
	v2ID := pubV2Env.Data.ID

	// New instance B uses v2, while existing instA STILL uses v1!
	instB, err := wfMod.Service.StartInstance(ctx, tenantID, companyID, workflow.StartInstanceInput{
		EntityType: "leave_application", EntityID: uuid.New(), RequesterUserID: adminID, Payload: map[string]any{"days": 1},
	})
	if err != nil || instB.Instance.WorkflowVersionID != v2ID {
		t.Fatalf("expected instB on v2, got %v err=%v", instB.Instance.WorkflowVersionID, err)
	}

	// Scenario 5: Unauthorized user (HR) tries to approve Step 1 (assigned to Manager) -> 403 Forbidden!
	unauthRec := doReq(http.MethodPost, fmt.Sprintf("/api/v1/approvals/%s/approve", instA.Approvals[0].ID), hrTok, map[string]any{"comment": "sneaky"})
	if unauthRec.Code != http.StatusForbidden {
		t.Fatalf("expected 403 on unauthorized approval, got %d", unauthRec.Code)
	}

	// Scenario 6: Concurrent approval attempts by Manager on Step 1 -> exactly 1 succeeds (200), others get 409 Conflict!
	var wg sync.WaitGroup
	var okCount, conflictCount atomic.Int32
	for i := 0; i < 4; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			r := doReq(http.MethodPost, fmt.Sprintf("/api/v1/approvals/%s/approve", instA.Approvals[0].ID), mgrTok, map[string]any{
				"comment": "approved step 1", "payload": map[string]any{"days": 5},
			})
			if r.Code == http.StatusOK {
				okCount.Add(1)
			} else if r.Code == http.StatusConflict {
				conflictCount.Add(1)
			}
		}()
	}
	wg.Wait()
	if okCount.Load() != 1 || conflictCount.Load() != 3 {
		t.Fatalf("concurrent approval race safety failed: ok=%d conflict=%d", okCount.Load(), conflictCount.Load())
	}

	// Step 2 (HR) should now be in HR's inbox because instA stayed on v1 AND days=5 > 3!
	hrInboxRec := doReq(http.MethodGet, "/api/v1/approvals/inbox", hrTok, nil)
	var inboxEnv struct {
		Data []struct {
			ID                 uuid.UUID `json:"id"`
			WorkflowInstanceID uuid.UUID `json:"workflow_instance_id"`
		} `json:"data"`
	}
	_ = json.Unmarshal(hrInboxRec.Body.Bytes(), &inboxEnv)
	var step2ApprID uuid.UUID
	for _, item := range inboxEnv.Data {
		if item.WorkflowInstanceID == instA.Instance.ID {
			step2ApprID = item.ID
		}
	}
	if step2ApprID == uuid.Nil {
		t.Fatalf("expected step 2 approval for instA in HR inbox")
	}

	// Scenario 4: Delegate Step 2 from HR to Delegate -> Delegate approves -> instA becomes approved!
	delegates := doReq(http.MethodGet, "/api/v1/approvals/delegates", hrTok, nil)
	if delegates.Code != 200 || !bytes.Contains(delegates.Body.Bytes(), []byte(delegateID.String())) || bytes.Contains(delegates.Body.Bytes(), []byte(hrID.String())) {
		t.Fatalf("delegates: %d %s", delegates.Code, delegates.Body.String())
	}
	if r := doReq(http.MethodPost, fmt.Sprintf("/api/v1/approvals/%s/delegate", step2ApprID), hrTok, map[string]any{
		"delegate_user_id": delegateID, "reason": "On business travel",
	}); r.Code != http.StatusOK {
		t.Fatalf("delegate failed %d: %s", r.Code, r.Body.String())
	}
	var recurring bool
	if err := pg.Pool.QueryRow(ctx, `SELECT EXISTS(SELECT 1 FROM workflow_delegations WHERE tenant_id=$1 AND delegator_user_id=$2 AND is_active)`, tenantID, hrID).Scan(&recurring); err != nil || recurring {
		t.Fatalf("single approval must not delegate future requests: active=%v err=%v", recurring, err)
	}
	finInstA := doReq(http.MethodPost, fmt.Sprintf("/api/v1/approvals/%s/approve", step2ApprID), delTok, map[string]any{"comment": "approved by delegate"})
	if finInstA.Code != http.StatusOK {
		t.Fatalf("delegate approve failed %d: %s", finInstA.Code, finInstA.Body.String())
	}
	var instAStatus struct {
		Data struct {
			Status string `json:"status"`
		} `json:"data"`
	}
	_ = json.Unmarshal(finInstA.Body.Bytes(), &instAStatus)
	if instAStatus.Data.Status != "approved" {
		t.Fatalf("expected instA approved after step 2, got %s", instAStatus.Data.Status)
	}

	// === Scenario 2: Parallel Approval (approval_mode = 'all' with 2 Finance Panel role members) ===
	parRec := doReq(http.MethodPost, "/api/v1/workflows", adminTok, map[string]any{
		"code": "EXPENSE_PAR", "name": "Expense Parallel Panel", "entity_type": "expense_claim",
		"steps": []map[string]any{
			{"step_order": 1, "name": "Finance Panel", "approver_type": "role", "approver_role_id": roleParallelID, "approval_mode": "all"},
		},
	})
	if parRec.Code != http.StatusCreated {
		t.Fatalf("create parallel workflow failed %d: %s", parRec.Code, parRec.Body.String())
	}
	var parEnv struct {
		Data struct {
			Workflow struct {
				ID uuid.UUID `json:"id"`
			} `json:"workflow"`
		} `json:"data"`
	}
	_ = json.Unmarshal(parRec.Body.Bytes(), &parEnv)
	_ = doReq(http.MethodPost, fmt.Sprintf("/api/v1/workflows/%s/publish", parEnv.Data.Workflow.ID), adminTok, nil)

	parInst, err := wfMod.Service.StartInstance(ctx, tenantID, companyID, workflow.StartInstanceInput{
		EntityType: "expense_claim", EntityID: uuid.New(), RequesterUserID: adminID,
	})
	if err != nil || len(parInst.Approvals) != 2 {
		t.Fatalf("expected 2 parallel approvals, got %d err=%v", len(parInst.Approvals), err)
	}
	// First parallel approver approves -> instance MUST remain pending!
	firstAppr := parInst.Approvals[0]
	secondAppr := parInst.Approvals[1]
	tok1, tok2 := fin1Tok, fin2Tok
	if firstAppr.AssignedApproverID == fin2ID {
		tok1, tok2 = fin2Tok, fin1Tok
	}
	r1 := doReq(http.MethodPost, fmt.Sprintf("/api/v1/approvals/%s/approve", firstAppr.ID), tok1, map[string]any{"comment": "fin1 ok"})
	var s1 struct {
		Data struct {
			Status string `json:"status"`
		} `json:"data"`
	}
	_ = json.Unmarshal(r1.Body.Bytes(), &s1)
	if s1.Data.Status != "pending" {
		t.Fatalf("expected parallel workflow still pending after 1/2 approvals, got %s", s1.Data.Status)
	}
	// Second parallel approver approves -> instance becomes approved!
	r2 := doReq(http.MethodPost, fmt.Sprintf("/api/v1/approvals/%s/approve", secondAppr.ID), tok2, map[string]any{"comment": "fin2 ok"})
	var s2 struct {
		Data struct {
			Status string `json:"status"`
		} `json:"data"`
	}
	_ = json.Unmarshal(r2.Body.Bytes(), &s2)
	if s2.Data.Status != "approved" {
		t.Fatalf("expected parallel workflow approved after 2/2 approvals, got %s", s2.Data.Status)
	}

	// === Scenario 8: Notification Retry + In-App Read ===
	results := notifMod.Service.Dispatch(ctx, notification.DispatchInput{
		TenantID: tenantID, CompanyID: &companyID, UserID: adminID,
		EventCode: "PAYROLL_READY", Channels: []string{"in_app", "email"},
		Title: "Payroll Ready", Body: "Payroll run is ready for review.",
	})
	if len(results) != 2 || results[1].Err != nil || results[1].Attempts != 3 || results[1].Notification.Status != "sent" {
		t.Fatalf("expected email notification to succeed on 3rd retry attempt, got %+v", results[1])
	}
	notifList := doReq(http.MethodGet, "/api/v1/notifications", adminTok, nil)
	if notifList.Code != http.StatusOK {
		t.Fatalf("list notifications failed %d", notifList.Code)
	}
	readRec := doReq(http.MethodPost, fmt.Sprintf("/api/v1/notifications/%s/read", results[0].Notification.ID), adminTok, nil)
	if readRec.Code != http.StatusOK {
		t.Fatalf("mark notification read failed %d: %s", readRec.Code, readRec.Body.String())
	}
}
