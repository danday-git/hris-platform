package handlers

import (
	"context"
	"net/http"
	"strings"
	"time"

	"github.com/danday-git/hris-platform/api/openapi"
	"github.com/danday-git/hris-platform/internal/config"
	"github.com/danday-git/hris-platform/internal/infrastructure/metrics"
	httptransport "github.com/danday-git/hris-platform/internal/transport/http"
)

// DependencyChecker checks connectivity to an external dependency (PostgreSQL, Redis).
type DependencyChecker interface {
	HealthCheck(ctx context.Context) error
}

// SystemHandler exposes liveness, readiness, health, metrics, metadata, and OpenAPI documentation.
type SystemHandler struct {
	appCfg    config.AppConfig
	dbCheck   DependencyChecker
	redisChk  DependencyChecker
	collector *metrics.Collector
}

func NewSystemHandler(appCfg config.AppConfig, dbCheck, redisChk DependencyChecker, collector *metrics.Collector) *SystemHandler {
	return &SystemHandler{
		appCfg:    appCfg,
		dbCheck:   dbCheck,
		redisChk:  redisChk,
		collector: collector,
	}
}

// Livez reports whether the process is alive (never blocks on external dependencies).
func (h *SystemHandler) Livez(w http.ResponseWriter, r *http.Request) {
	httptransport.WriteJSON(w, r, http.StatusOK, map[string]any{
		"status": "alive",
	}, nil)
}

// Readyz verifies PostgreSQL and Redis connectivity. Returns 503 if any critical dependency is unavailable.
func (h *SystemHandler) Readyz(w http.ResponseWriter, r *http.Request) {
	checks := map[string]string{}
	healthy := true

	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()

	if h.dbCheck == nil {
		checks["postgres"] = "unconfigured"
		healthy = false
	} else if err := h.dbCheck.HealthCheck(ctx); err != nil {
		checks["postgres"] = "unhealthy"
		healthy = false
	} else {
		checks["postgres"] = "ok"
	}

	if h.redisChk == nil {
		checks["redis"] = "unconfigured"
		healthy = false
	} else if err := h.redisChk.HealthCheck(ctx); err != nil {
		checks["redis"] = "unhealthy"
		healthy = false
	} else {
		checks["redis"] = "ok"
	}

	if !healthy {
		httptransport.WriteError(w, r, http.StatusServiceUnavailable, "SERVICE_UNAVAILABLE", "One or more dependencies are not ready.", checks)
		return
	}

	httptransport.WriteJSON(w, r, http.StatusOK, map[string]any{
		"status": "ready",
		"checks": checks,
	}, nil)
}

// Healthz combines service identity with dependency readiness status.
func (h *SystemHandler) Healthz(w http.ResponseWriter, r *http.Request) {
	h.Readyz(w, r)
}

// Metrics returns basic application metrics in Prometheus text format (default) or JSON envelope.
func (h *SystemHandler) Metrics(w http.ResponseWriter, r *http.Request) {
	if h.collector == nil {
		httptransport.WriteError(w, r, http.StatusServiceUnavailable, "METRICS_UNAVAILABLE", "Metrics collector is not initialized.", nil)
		return
	}
	if strings.Contains(r.Header.Get("Accept"), "application/json") || r.URL.Query().Get("format") == "json" {
		httptransport.WriteJSON(w, r, http.StatusOK, h.collector.Snapshot(), nil)
		return
	}
	w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(h.collector.PrometheusText()))
}

// Meta returns API metadata under /api/v1/meta.
func (h *SystemHandler) Meta(w http.ResponseWriter, r *http.Request) {
	httptransport.WriteJSON(w, r, http.StatusOK, map[string]any{
		"name":        h.appCfg.Name,
		"product":     "Rukuno",
		"tagline":     "Harmony in Every Workplace.",
		"version":     h.appCfg.Version,
		"environment": h.appCfg.Environment,
		"api_prefix":  "/api/v1",
	}, nil)
}

// OpenAPISpec serves the embedded OpenAPI 3.1 YAML specification.
func (h *SystemHandler) OpenAPISpec(w http.ResponseWriter, _ *http.Request) {
	w.Header().Set("Content-Type", "application/yaml; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(openapi.SpecYAML)
}

// SwaggerUI serves a lightweight Swagger UI page bound to /api/v1/openapi.yaml.
func (h *SystemHandler) SwaggerUI(w http.ResponseWriter, _ *http.Request) {
	const html = `<!DOCTYPE html>
<html lang="en">
<head>
  <meta charset="UTF-8">
  <title>Rukuno API Documentation</title>
  <link rel="stylesheet" href="https://unpkg.com/swagger-ui-dist@5/swagger-ui.css">
</head>
<body>
  <div id="swagger-ui"></div>
  <script src="https://unpkg.com/swagger-ui-dist@5/swagger-ui-bundle.js"></script>
  <script>
    window.onload = function() {
      SwaggerUIBundle({ url: "/api/v1/openapi.yaml", dom_id: "#swagger-ui" });
    };
  </script>
</body>
</html>`
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(html))
}
