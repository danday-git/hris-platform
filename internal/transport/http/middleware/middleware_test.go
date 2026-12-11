package middleware_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/danday-git/hris-platform/internal/config"
	"github.com/danday-git/hris-platform/internal/infrastructure/metrics"
	httptransport "github.com/danday-git/hris-platform/internal/transport/http"
	"github.com/danday-git/hris-platform/internal/transport/http/middleware"
	"github.com/rs/zerolog"
)

func TestRequestIDMiddleware(t *testing.T) {
	handler := middleware.RequestID(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		id := httptransport.RequestIDFromContext(r.Context())
		if id == "" {
			t.Error("expected non-empty request ID in context")
		}
		w.WriteHeader(http.StatusOK)
	}))

	// Auto-generated ID
	req := httptest.NewRequest(http.MethodGet, "/test", nil)
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)
	if rec.Header().Get(middleware.HeaderRequestID) == "" {
		t.Error("expected X-Request-ID header to be generated")
	}

	// Propagated caller ID
	req2 := httptest.NewRequest(http.MethodGet, "/test", nil)
	req2.Header.Set(middleware.HeaderRequestID, "req-custom-123")
	rec2 := httptest.NewRecorder()
	handler.ServeHTTP(rec2, req2)
	if got := rec2.Header().Get(middleware.HeaderRequestID); got != "req-custom-123" {
		t.Errorf("expected propagated X-Request-ID, got %q", got)
	}
}

func TestRecoveryMiddleware(t *testing.T) {
	var logBuf bytes.Buffer
	logger := zerolog.New(&logBuf)

	h := middleware.RequestID(
		middleware.StructuredLogger(logger, metrics.New())(
			middleware.Recovery(http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
				panic("simulated panic")
			})),
		),
	)

	req := httptest.NewRequest(http.MethodGet, "/boom", nil)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)

	if rec.Code != http.StatusInternalServerError {
		t.Fatalf("expected 500 on panic, got %d", rec.Code)
	}
	var env httptransport.Envelope
	if err := json.NewDecoder(rec.Body).Decode(&env); err != nil {
		t.Fatalf("decode envelope: %v", err)
	}
	if env.Success || env.Error == nil || env.Error.Code != "INTERNAL_ERROR" {
		t.Fatalf("expected INTERNAL_ERROR envelope, got %+v", env)
	}
}

func TestCORSMiddleware(t *testing.T) {
	cors := middleware.CORS(config.CORSConfig{
		AllowedOrigins:   []string{"https://app.rukuno.io"},
		AllowedMethods:   []string{"GET", "POST", "OPTIONS"},
		AllowedHeaders:   []string{"Authorization", "Content-Type"},
		ExposedHeaders:   []string{"X-Request-ID"},
		AllowCredentials: true,
		MaxAgeSeconds:    600,
	})
	h := cors(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	// Allowed preflight
	req := httptest.NewRequest(http.MethodOptions, "/api/v1/meta", nil)
	req.Header.Set("Origin", "https://app.rukuno.io")
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusNoContent {
		t.Fatalf("expected 204 preflight, got %d", rec.Code)
	}
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "https://app.rukuno.io" {
		t.Errorf("unexpected allow-origin: %q", got)
	}

	// Disallowed origin
	req2 := httptest.NewRequest(http.MethodGet, "/api/v1/meta", nil)
	req2.Header.Set("Origin", "https://evil.example")
	rec2 := httptest.NewRecorder()
	h.ServeHTTP(rec2, req2)
	if got := rec2.Header().Get("Access-Control-Allow-Origin"); got != "" {
		t.Errorf("expected empty allow-origin for disallowed origin, got %q", got)
	}
}

func TestRateLimitMiddleware(t *testing.T) {
	rl := middleware.RateLimit(config.RateLimitConfig{
		Enabled:           true,
		RequestsPerSecond: 1,
		Burst:             2,
		Window:            time.Minute,
	})
	h := rl(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	for i := 0; i < 2; i++ {
		req := httptest.NewRequest(http.MethodGet, "/ping", nil)
		req.RemoteAddr = "10.0.0.5:12345"
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("request %d expected 200, got %d", i+1, rec.Code)
		}
	}

	// 3rd immediate request exceeds burst=2 -> 429
	req := httptest.NewRequest(http.MethodGet, "/ping", nil)
	req.RemoteAddr = "10.0.0.5:12345"
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("expected 429 on rate limit exceeded, got %d", rec.Code)
	}
}

func TestListQueryAndValidator(t *testing.T) {
	req := httptest.NewRequest(http.MethodGet, "/api/v1/items?page=2&per_page=25&sort=name&order=asc&filter[status]=active&filter[ignored]=x", nil)
	lq := httptransport.ParseListQuery(req, "created_at", []string{"created_at", "name"}, []string{"status"})
	if lq.Page != 2 || lq.PerPage != 25 || lq.Offset != 25 || lq.Sort != "name" || lq.Order != "asc" {
		t.Fatalf("unexpected ListQuery: %+v", lq)
	}
	if lq.Filters["status"] != "active" || lq.Filters["ignored"] != "" {
		t.Fatalf("unexpected Filters: %+v", lq.Filters)
	}
	meta := lq.BuildMeta(52)
	if meta.TotalPages != 3 {
		t.Errorf("expected 3 total pages, got %d", meta.TotalPages)
	}

	type samplePayload struct {
		Email string `json:"email" validate:"required,email"`
	}
	v := httptransport.NewValidator()
	rec := httptest.NewRecorder()
	badReq := httptest.NewRequest(http.MethodPost, "/", strings.NewReader(`{"email":"not-an-email"}`))
	var dst samplePayload
	details, err := v.DecodeAndValidate(rec, badReq, 1024, &dst)
	if err == nil || details["email"] == "" {
		t.Fatalf("expected email validation error, got err=%v details=%v", err, details)
	}
}
