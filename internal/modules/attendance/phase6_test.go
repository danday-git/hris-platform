package attendance_test

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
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
	"github.com/danday-git/hris-platform/internal/modules/attendance"
	"github.com/danday-git/hris-platform/internal/modules/iam"
	"github.com/danday-git/hris-platform/internal/modules/iam/security"
	"github.com/google/uuid"
	"github.com/rs/zerolog"
)

type noopChecker struct{}

func (noopChecker) HealthCheck(context.Context) error { return nil }

func TestAttendanceEngineAllScenarios(t *testing.T) {
	jkt, _ := time.LoadLocation("Asia/Jakarta")
	makassar, _ := time.LoadLocation("Asia/Makassar") // UTC+8 timezone test!
	dayShift := attendance.ShiftSpec{
		StartHour: 9, StartMinute: 0, EndHour: 17, EndMinute: 0,
		BreakDurationMinutes: 60, GraceLateMinutes: 15, GraceEarlyOutMinutes: 5, Timezone: "Asia/Jakarta",
	}
	nightShift := attendance.ShiftSpec{
		StartHour: 22, StartMinute: 0, EndHour: 6, EndMinute: 0, IsOvernight: true,
		BreakDurationMinutes: 60, GraceLateMinutes: 10, GraceEarlyOutMinutes: 0, Timezone: "Asia/Jakarta",
	}
	policy := attendance.PolicySpec{
		MinWorkMinutesFullDay: 420, MinWorkMinutesHalfDay: 240, AllowMultipleCheckins: true,
		OvertimeThresholdMins: 15, RoundingMinutes: 5, MissingCheckoutAction: "half_day",
	}
	workDate := time.Date(2026, 3, 10, 0, 0, 0, 0, time.UTC)

	// 1. Normal working day (08:55 -> 17:05, 60m break = 430m net -> present, 0 late, 0 OT)
	r1 := attendance.Evaluate(attendance.EvaluationInput{
		WorkDate: workDate, Shift: dayShift, Policy: policy,
		Punches: []attendance.RawPunch{
			{LogType: "in", PunchedAt: time.Date(2026, 3, 10, 8, 55, 0, 0, jkt)},
			{LogType: "out", PunchedAt: time.Date(2026, 3, 10, 17, 5, 0, 0, jkt)},
		},
	})
	if r1.Status != "present" || r1.LateMinutes != 0 || r1.EarlyLeaveMinutes != 0 || r1.WorkedMinutes != 430 {
		t.Fatalf("normal day failed: %+v", r1)
	}

	// 2. Overnight shift (22:00 Mar 10 -> 07:00 Mar 11 = 540m gross - 60m break = 480m net, 60m OT!)
	anchor := attendance.AnchorWorkDate(time.Date(2026, 3, 11, 7, 0, 0, 0, jkt), "out", nightShift)
	if anchor.Format("2006-01-02") != "2026-03-10" {
		t.Fatalf("expected overnight checkout anchored to 2026-03-10, got %s", anchor.Format("2006-01-02"))
	}
	r2 := attendance.Evaluate(attendance.EvaluationInput{
		WorkDate: workDate, Shift: nightShift, Policy: policy,
		Punches: []attendance.RawPunch{
			{LogType: "in", PunchedAt: time.Date(2026, 3, 10, 22, 0, 0, 0, jkt)},
			{LogType: "out", PunchedAt: time.Date(2026, 3, 11, 7, 0, 0, 0, jkt)},
		},
	})
	if r2.Status != "present" || r2.WorkedMinutes != 480 || r2.OvertimeMinutes != 60 {
		t.Fatalf("overnight shift failed: %+v", r2)
	}

	// 3. Multiple check-ins (09:00-12:00 + 13:00-17:30 = 450m net, no extra break deducted)
	r3 := attendance.Evaluate(attendance.EvaluationInput{
		WorkDate: workDate, Shift: dayShift, Policy: policy,
		Punches: []attendance.RawPunch{
			{LogType: "in", PunchedAt: time.Date(2026, 3, 10, 9, 0, 0, 0, jkt)},
			{LogType: "out", PunchedAt: time.Date(2026, 3, 10, 12, 0, 0, 0, jkt)},
			{LogType: "in", PunchedAt: time.Date(2026, 3, 10, 13, 0, 0, 0, jkt)},
			{LogType: "out", PunchedAt: time.Date(2026, 3, 10, 17, 30, 0, 0, jkt)},
		},
	})
	if r3.Status != "present" || r3.WorkedMinutes != 450 || r3.OvertimeMinutes != 30 {
		t.Fatalf("multiple check-ins failed: %+v", r3)
	}

	// 4. Missing check-out (policy = half_day + missing_checkout exception)
	r4 := attendance.Evaluate(attendance.EvaluationInput{
		WorkDate: workDate, Shift: dayShift, Policy: policy,
		Punches: []attendance.RawPunch{{LogType: "in", PunchedAt: time.Date(2026, 3, 10, 9, 0, 0, 0, jkt)}},
	})
	if r4.Status != "half_day" || len(r4.Exceptions) == 0 || r4.Exceptions[0] != "missing_checkout" {
		t.Fatalf("missing checkout failed: %+v", r4)
	}

	// 5. Late arrival + Early departure (09:30 -> 16:00 -> 30m late, 60m early)
	r5 := attendance.Evaluate(attendance.EvaluationInput{
		WorkDate: workDate, Shift: dayShift, Policy: policy,
		Punches: []attendance.RawPunch{
			{LogType: "in", PunchedAt: time.Date(2026, 3, 10, 9, 30, 0, 0, jkt)},
			{LogType: "out", PunchedAt: time.Date(2026, 3, 10, 16, 0, 0, 0, jkt)},
		},
	})
	if r5.LateMinutes != 30 || r5.EarlyLeaveMinutes != 60 || r5.Status != "half_day" {
		t.Fatalf("late + early failed: %+v", r5)
	}

	// 6. Timezone difference (Asia/Makassar UTC+8: 09:00 WITA = 01:00 UTC -> 0 late!)
	witaShift := dayShift
	witaShift.Timezone = "Asia/Makassar"
	r6 := attendance.Evaluate(attendance.EvaluationInput{
		WorkDate: workDate, Shift: witaShift, Policy: policy,
		Punches: []attendance.RawPunch{
			{LogType: "in", PunchedAt: time.Date(2026, 3, 10, 9, 0, 0, 0, makassar).UTC()},
			{LogType: "out", PunchedAt: time.Date(2026, 3, 10, 17, 0, 0, 0, makassar).UTC()},
		},
	})
	if r6.LateMinutes != 0 || r6.Status != "present" {
		t.Fatalf("timezone evaluation failed: %+v", r6)
	}

	// 7. Holiday schedule (no punches -> holiday; worked on holiday -> holiday + all minutes OT)
	r7 := attendance.Evaluate(attendance.EvaluationInput{WorkDate: workDate, Shift: dayShift, Policy: policy, IsHoliday: true})
	if r7.Status != "holiday" {
		t.Fatalf("expected holiday status, got %+v", r7)
	}

	// 8. Geofence Haversine distance check
	if d := attendance.DistanceMeters(-6.2088, 106.8456, -6.2088, 106.8456); d > 1 {
		t.Fatalf("expected 0m distance for same point, got %f", d)
	}
	if d := attendance.DistanceMeters(-6.2088, 106.8456, -6.2200, 106.8456); d < 1000 {
		t.Fatalf("expected >1000m distance, got %f", d)
	}
}

func TestPhase6AttendanceIntegration(t *testing.T) {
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
		CORS:      config.CORSConfig{AllowedOrigins: []string{"*"}, AllowedMethods: []string{"GET", "POST"}, AllowedHeaders: []string{"Authorization", "Content-Type", "X-Company-ID"}},
		RateLimit: config.RateLimitConfig{Enabled: false},
		Auth: config.AuthConfig{
			JWTSecret: "phase6-super-secret-jwt-key-minimum-32-chars", JWTIssuer: "rukuno-test",
			AccessTokenTTL: 15 * time.Minute, RefreshTokenTTL: time.Hour, SessionTTL: time.Hour,
			PasswordResetTTL: 15 * time.Minute, PasswordMinLength: 8,
			LockoutMaxAttempts: 5, LockoutWindow: 15 * time.Minute, LockoutDuration: 15 * time.Minute,
			LoginRateLimitMax: 100, LoginRateLimitWindow: time.Minute,
		},
	}

	emailSvc, _ := email.New(config.EmailConfig{Driver: "log", FromAddress: "noreply@rukuno.io"}, zerolog.Nop())
	iamMod, _ := iam.NewModule(pg, nil, cfg, emailSvc, zerolog.Nop())
	attMod := attendance.NewModule(pg, iamMod.Authz, iamMod.Audit, iamMod.Middleware)
	router := app.BuildRouter(cfg, zerolog.Nop(), metrics.New(), noopChecker{}, noopChecker{}, iamMod, attMod)

	slug := "p6-" + uuid.NewString()[:8]
	var tenantID, compID, empID, userID, viewerID, roleID, viewerRoleID uuid.UUID
	_ = pg.Pool.QueryRow(ctx, `INSERT INTO tenants (name, slug) VALUES ('Phase6 Corp', $1) RETURNING id`, slug).Scan(&tenantID)
	defer func() {
		_, _ = pg.Pool.Exec(ctx, `DELETE FROM audit_logs WHERE tenant_id = $1`, tenantID)
		_, _ = pg.Pool.Exec(ctx, `DELETE FROM attendance_exceptions WHERE tenant_id = $1`, tenantID)
		_, _ = pg.Pool.Exec(ctx, `DELETE FROM attendance_corrections WHERE tenant_id = $1`, tenantID)
		_, _ = pg.Pool.Exec(ctx, `DELETE FROM attendance_checkins WHERE tenant_id = $1`, tenantID)
		_, _ = pg.Pool.Exec(ctx, `DELETE FROM attendance_records WHERE tenant_id = $1`, tenantID)
		_, _ = pg.Pool.Exec(ctx, `DELETE FROM attendance_policies WHERE tenant_id = $1`, tenantID)
		_, _ = pg.Pool.Exec(ctx, `DELETE FROM shift_assignments WHERE tenant_id = $1`, tenantID)
		_, _ = pg.Pool.Exec(ctx, `DELETE FROM shifts WHERE tenant_id = $1`, tenantID)
		_, _ = pg.Pool.Exec(ctx, `DELETE FROM holidays WHERE tenant_id = $1`, tenantID)
		_, _ = pg.Pool.Exec(ctx, `DELETE FROM holiday_calendars WHERE tenant_id = $1`, tenantID)
		_, _ = pg.Pool.Exec(ctx, `DELETE FROM employees WHERE tenant_id = $1`, tenantID)
		_, _ = pg.Pool.Exec(ctx, `DELETE FROM work_locations WHERE tenant_id = $1`, tenantID)
		_, _ = pg.Pool.Exec(ctx, `DELETE FROM user_roles WHERE tenant_id = $1`, tenantID)
		_, _ = pg.Pool.Exec(ctx, `DELETE FROM roles WHERE tenant_id = $1`, tenantID)
		_, _ = pg.Pool.Exec(ctx, `DELETE FROM companies WHERE tenant_id = $1`, tenantID)
		_, _ = pg.Pool.Exec(ctx, `DELETE FROM refresh_tokens WHERE tenant_id = $1`, tenantID)
		_, _ = pg.Pool.Exec(ctx, `DELETE FROM user_sessions WHERE tenant_id = $1`, tenantID)
		_, _ = pg.Pool.Exec(ctx, `DELETE FROM users WHERE tenant_id = $1`, tenantID)
		_, _ = pg.Pool.Exec(ctx, `DELETE FROM tenants WHERE id = $1`, tenantID)
	}()

	_ = pg.Pool.QueryRow(ctx, `INSERT INTO companies (tenant_id, code, name) VALUES ($1, 'ATTCO', 'Attendance Co') RETURNING id`, tenantID).Scan(&compID)
	_ = pg.Pool.QueryRow(ctx, `INSERT INTO employees (tenant_id, company_id, employee_number, first_name, work_email, hire_date, status) VALUES ($1, $2, 'EMP-601', 'Rina', 'rina@attco.id', '2026-01-01', 'active') RETURNING id`, tenantID, compID).Scan(&empID)

	hash, _ := security.HashPassword("StrongPass123!", security.DefaultArgon2Params())
	adminEmail := fmt.Sprintf("admin-%s@rukuno.io", slug)
	viewerEmail := fmt.Sprintf("viewer-%s@rukuno.io", slug)
	_ = pg.Pool.QueryRow(ctx, `INSERT INTO users (tenant_id, email, password_hash, full_name, is_active) VALUES ($1, $2, $3, 'Att Admin', TRUE) RETURNING id`, tenantID, adminEmail, hash).Scan(&userID)
	_ = pg.Pool.QueryRow(ctx, `INSERT INTO users (tenant_id, email, password_hash, full_name, is_active) VALUES ($1, $2, $3, 'Att Viewer', TRUE) RETURNING id`, tenantID, viewerEmail, hash).Scan(&viewerID)
	_ = pg.Pool.QueryRow(ctx, `INSERT INTO roles (tenant_id, data_scope, code, name, is_system) VALUES ($1, 'company', 'att_admin', 'Att Admin', TRUE) RETURNING id`, tenantID).Scan(&roleID)
	_ = pg.Pool.QueryRow(ctx, `INSERT INTO roles (tenant_id, data_scope, code, name, is_system) VALUES ($1, 'company', 'att_viewer', 'Att Viewer', FALSE) RETURNING id`, tenantID).Scan(&viewerRoleID)

	for _, code := range []string{"attendance:read", "attendance:write", "attendance:approve", "attendance:location:read", "shifts:read", "shifts:write"} {
		var pid uuid.UUID
		_ = pg.Pool.QueryRow(ctx, `INSERT INTO permissions (code, module, action, description) VALUES ($1, 'attendance', $2, $3) ON CONFLICT (code) DO UPDATE SET code = EXCLUDED.code RETURNING id`, code, code, code).Scan(&pid)
		_, _ = pg.Pool.Exec(ctx, `INSERT INTO role_permissions (role_id, permission_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`, roleID, pid)
		if code == "attendance:read" {
			_, _ = pg.Pool.Exec(ctx, `INSERT INTO role_permissions (role_id, permission_id) VALUES ($1, $2) ON CONFLICT DO NOTHING`, viewerRoleID, pid)
		}
	}
	_, _ = pg.Pool.Exec(ctx, `INSERT INTO user_roles (tenant_id, user_id, role_id, company_id) VALUES ($1, $2, $3, $4)`, tenantID, userID, roleID, compID)
	_, _ = pg.Pool.Exec(ctx, `INSERT INTO user_roles (tenant_id, user_id, role_id, company_id) VALUES ($1, $2, $3, $4)`, tenantID, viewerID, viewerRoleID, compID)

	doJSON := func(method, path, token string, body any) *httptest.ResponseRecorder {
		var buf bytes.Buffer
		if body != nil {
			_ = json.NewEncoder(&buf).Encode(body)
		}
		req := httptest.NewRequest(method, path, &buf)
		req.Header.Set("Content-Type", "application/json")
		if token != "" {
			req.Header.Set("Authorization", "Bearer "+token)
			req.Header.Set("X-Company-ID", compID.String())
		}
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, req)
		return rec
	}

	login := func(e string) string {
		rec := doJSON(http.MethodPost, "/api/v1/auth/login", "", map[string]string{"tenant_slug": slug, "email": e, "password": "StrongPass123!"})
		var env struct {
			Data struct {
				AccessToken string `json:"access_token"`
			} `json:"data"`
		}
		_ = json.Unmarshal(rec.Body.Bytes(), &env)
		return env.Data.AccessToken
	}
	adminTok := login(adminEmail)
	viewerTok := login(viewerEmail)

	// 1. Create overnight shift & assign to employee.
	sRec := doJSON(http.MethodPost, "/api/v1/shifts", adminTok, map[string]any{
		"code": "NIGHT", "name": "Night Shift", "start_time": "22:00", "end_time": "06:00",
		"is_overnight": true, "break_duration_minutes": 60, "grace_late_minutes": 10, "timezone": "Asia/Jakarta",
	})
	if sRec.Code != http.StatusCreated {
		t.Fatalf("create shift: %d %s", sRec.Code, sRec.Body.String())
	}
	var shEnv struct {
		Data struct {
			ID uuid.UUID `json:"id"`
		} `json:"data"`
	}
	_ = json.Unmarshal(sRec.Body.Bytes(), &shEnv)

	aRec := doJSON(http.MethodPost, "/api/v1/shift-assignments", adminTok, map[string]any{
		"employee_id": empID, "shift_id": shEnv.Data.ID, "effective_from": "2026-01-01",
	})
	if aRec.Code != http.StatusCreated {
		t.Fatalf("assign shift: %d %s", aRec.Code, aRec.Body.String())
	}

	// 2. Biometric device check-in + duplicate device event deduplication!
	jkt, _ := time.LoadLocation("Asia/Jakarta")
	tIn := time.Date(2026, 3, 15, 22, 20, 0, 0, jkt) // 20m late
	tOut := time.Date(2026, 3, 16, 6, 30, 0, 0, jkt) // next morning
	lat, lon := -6.2088, 106.8456
	rejectPunch := func(kind string, at time.Time) {
		t.Helper()
		resp := doJSON("POST", "/api/v1/attendance/check-"+kind, adminTok, map[string]any{
			"employee_id": empID, "punched_at": at, "source": "web",
		})
		if resp.Code != 409 || !strings.Contains(resp.Body.String(), "PUNCH_CONFLICT") {
			t.Fatalf("unexpected %s response %d %s", kind, resp.Code, resp.Body)
		}
	}
	rejectPunch("out", tIn.Add(-time.Minute))
	p1 := doJSON(http.MethodPost, "/api/v1/attendance/check-in", adminTok, map[string]any{
		"employee_id": empID, "punched_at": tIn, "source": "device", "device_identifier": "BIO-01",
		"latitude": lat, "longitude": lon,
	})
	if p1.Code != http.StatusCreated {
		t.Fatalf("check-in: %d %s", p1.Code, p1.Body.String())
	}
	rejectPunch("in", tIn.Add(time.Minute))
	// Duplicate biometric retry -> 200 OK with deduplicated=true!
	pDup := doJSON(http.MethodPost, "/api/v1/attendance/check-in", adminTok, map[string]any{
		"employee_id": empID, "punched_at": tIn, "source": "device", "device_identifier": "BIO-01",
	})
	if pDup.Code != http.StatusOK || !strings.Contains(pDup.Body.String(), `"deduplicated":true`) {
		t.Fatalf("expected deduplicated=true, got %d %s", pDup.Code, pDup.Body.String())
	}

	p2 := doJSON(http.MethodPost, "/api/v1/attendance/check-out", adminTok, map[string]any{
		"employee_id": empID, "punched_at": tOut, "source": "device", "device_identifier": "BIO-01",
	})
	if p2.Code != http.StatusCreated {
		t.Fatalf("check-out: %d %s", p2.Code, p2.Body.String())
	}
	rejectPunch("out", tOut.Add(time.Minute))
	var outEnv struct {
		Data attendance.PunchResponse `json:"data"`
	}
	_ = json.Unmarshal(p2.Body.Bytes(), &outEnv)
	if outEnv.Data.Record.Status != "present" || outEnv.Data.Record.LateMinutes != 20 {
		t.Fatalf("expected present with 20m late on overnight shift, got %+v", outEnv.Data.Record)
	}

	// 3. Location privacy: viewer without attendance:location:read must NOT receive GPS coordinates!
	detViewer := doJSON(http.MethodGet, "/api/v1/attendance/"+outEnv.Data.Record.ID.String(), viewerTok, nil)
	if detViewer.Code != http.StatusOK || strings.Contains(detViewer.Body.String(), "-6.2088") {
		t.Fatalf("expected coordinates redacted for viewer, got %d %s", detViewer.Code, detViewer.Body.String())
	}
	detAdmin := doJSON(http.MethodGet, "/api/v1/attendance/"+outEnv.Data.Record.ID.String(), adminTok, nil)
	if detAdmin.Code != http.StatusOK || !strings.Contains(detAdmin.Body.String(), "-6.2088") {
		t.Fatalf("expected coordinates visible for admin with attendance:location:read, got %d %s", detAdmin.Code, detAdmin.Body.String())
	}

	// 4. Attendance correction + approval retains original timestamps & recalculates record.
	reqIn := time.Date(2026, 3, 15, 22, 0, 0, 0, jkt)
	corRec := doJSON(http.MethodPost, "/api/v1/attendance/corrections", adminTok, map[string]any{
		"employee_id": empID, "work_date": "2026-03-15",
		"requested_check_in_at": reqIn, "requested_check_out_at": tOut,
		"reason": "Biometric terminal clock drift",
	})
	if corRec.Code != http.StatusCreated {
		t.Fatalf("submit correction: %d %s", corRec.Code, corRec.Body.String())
	}
	var corEnv struct {
		Data struct {
			ID uuid.UUID `json:"id"`
		} `json:"data"`
	}
	_ = json.Unmarshal(corRec.Body.Bytes(), &corEnv)

	appRec := doJSON(http.MethodPost, "/api/v1/attendance/"+corEnv.Data.ID.String()+"/approve", adminTok, nil)
	if appRec.Code != http.StatusOK || !strings.Contains(appRec.Body.String(), `"status":"approved"`) {
		t.Fatalf("approve correction: %d %s", appRec.Code, appRec.Body.String())
	}
	// Verify attendance record updated to source=correction and late_minutes=0!
	rejectPunch("out", tOut.Add(2*time.Minute))
	rejectPunch("in", tOut.Add(3*time.Minute))
	afterRec := doJSON(http.MethodGet, "/api/v1/attendance/"+outEnv.Data.Record.ID.String(), adminTok, nil)
	if !strings.Contains(afterRec.Body.String(), `"source":"correction"`) || !strings.Contains(afterRec.Body.String(), `"late_minutes":0`) {
		t.Fatalf("expected recalculated correction record with 0 late, got %s", afterRec.Body.String())
	}
	var rawCount int
	if err := pg.Pool.QueryRow(ctx, "SELECT count(*) FROM attendance_checkins WHERE employee_id=$1", empID).Scan(&rawCount); err != nil || rawCount != 2 {
		t.Fatalf("expected only the original pair, got %d, %v", rawCount, err)
	}
	shifts := doJSON("GET", "/api/v1/shifts", adminTok, nil)
	if !strings.Contains(shifts.Body.String(), `"start_hm":"22:00"`) {
		t.Fatal(shifts.Body)
	}
	list := doJSON("GET", "/api/v1/attendance", adminTok, nil)
	if !strings.Contains(list.Body.String(), `"check_in_local":"2026-03-15 22:00"`) || !strings.Contains(list.Body.String(), `"check_out_local":"2026-03-16 06:30"`) {
		t.Fatal(list.Body)
	}
	localCorrection := map[string]any{"employee_id": empID, "work_date": "2026-03-17", "check_in_local": "2026-03-17 22:00", "check_out_local": "2026-03-18 06:00", "reason": "Local shift"}
	localRes := doJSON("POST", "/api/v1/attendance/corrections", adminTok, localCorrection)
	var localEnv struct {
		Data struct {
			In time.Time `json:"requested_check_in_at"`
		} `json:"data"`
	}
	if localRes.Code != 201 || json.Unmarshal(localRes.Body.Bytes(), &localEnv) != nil || !localEnv.Data.In.Equal(time.Date(2026, 3, 17, 15, 0, 0, 0, time.UTC)) {
		t.Fatal(localRes.Body)
	}
	localCorrection["check_in_local"] = "2026-03-18 22:00"
	if r := doJSON("POST", "/api/v1/attendance/corrections", adminTok, localCorrection); r.Code != 400 {
		t.Fatal(r.Body)
	}
	if _, err := pg.Pool.Exec(ctx, `INSERT INTO attendance_policies(tenant_id,company_id,code,name,require_geofence,is_default) VALUES($1,$2,'GEO','Office',true,true)`, tenantID, compID); err != nil {
		t.Fatal(err)
	}
	if _, err := pg.Pool.Exec(ctx, `INSERT INTO work_locations(tenant_id,company_id,code,name,latitude,longitude,geofence_radius_m) VALUES($1,$2,'HQ','Office',$3,$4,100)`, tenantID, compID, lat, lon); err != nil {
		t.Fatal(err)
	}
	for _, tc := range []struct {
		latitude any
		want     int
	}{{nil, 422}, {-7.0, 422}, {lat, 201}} {
		r := doJSON(http.MethodPost, "/api/v1/attendance/check-in", adminTok, map[string]any{"employee_id": empID, "source": "web", "latitude": tc.latitude, "longitude": lon})
		if r.Code != tc.want {
			t.Fatalf("location check: %d %s", r.Code, r.Body.String())
		}
	}
}
