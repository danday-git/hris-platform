package handlers_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/danday-git/hris-platform/internal/app"
	"github.com/danday-git/hris-platform/internal/config"
	"github.com/danday-git/hris-platform/internal/infrastructure/metrics"
	httptransport "github.com/danday-git/hris-platform/internal/transport/http"
	"github.com/rs/zerolog"
)

type fakeChecker struct {
	err error
}

func (f fakeChecker) HealthCheck(context.Context) error { return f.err }

func testConfig() *config.Config {
	return &config.Config{
		App: config.AppConfig{
			Name:        "rukuno-api",
			Version:     "0.3.0",
			Environment: config.EnvDevelopment,
		},
		RateLimit: config.RateLimitConfig{Enabled: false},
	}
}

func TestHealthAndObservabilityEndpoints(t *testing.T) {
	collector := metrics.New()
	router := app.BuildRouter(testConfig(), zerolog.Nop(), collector, fakeChecker{}, fakeChecker{}, nil)

	// 1. /livez
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/livez", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("/livez expected 200, got %d", rec.Code)
	}

	// 2. /readyz (healthy)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("/readyz expected 200, got %d", rec.Code)
	}

	// 3. /healthz (healthy)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/healthz", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("/healthz expected 200, got %d", rec.Code)
	}

	// 4. /api/v1/meta
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/meta", nil))
	if rec.Code != http.StatusOK {
		t.Fatalf("/api/v1/meta expected 200, got %d", rec.Code)
	}
	var env httptransport.Envelope
	if err := json.NewDecoder(rec.Body).Decode(&env); err != nil {
		t.Fatalf("decode meta envelope: %v", err)
	}
	if !env.Success || env.RequestID == "" {
		t.Fatalf("expected success envelope with request_id, got %+v", env)
	}

	// 5. /api/v1/openapi.yaml
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/api/v1/openapi.yaml", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "openapi: 3.1.0") {
		t.Fatalf("/api/v1/openapi.yaml unexpected response: code=%d", rec.Code)
	}

	// 6. /metrics (Prometheus text + JSON)
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "rukuno_http_requests_total") {
		t.Fatalf("/metrics prometheus text unexpected: code=%d", rec.Code)
	}
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/metrics?format=json", nil))
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "http_requests_total") {
		t.Fatalf("/metrics json unexpected: code=%d", rec.Code)
	}
}

func TestReadyzDegradedReturns503(t *testing.T) {
	router := app.BuildRouter(
		testConfig(),
		zerolog.Nop(),
		metrics.New(),
		fakeChecker{err: errors.New("db down")},
		fakeChecker{},
		nil,
	)

	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, "/readyz", nil))
	if rec.Code != http.StatusServiceUnavailable {
		t.Fatalf("expected 503 when db unhealthy, got %d", rec.Code)
	}

	var env httptransport.Envelope
	if err := json.NewDecoder(rec.Body).Decode(&env); err != nil {
		t.Fatalf("decode error envelope: %v", err)
	}
	if env.Success || env.Error == nil || env.Error.Details["postgres"] != "unhealthy" || env.Error.Details["redis"] != "ok" {
		t.Fatalf("unexpected degraded readiness payload: %+v", env)
	}
}
