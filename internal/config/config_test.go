package config_test

import (
	"strings"
	"testing"

	"github.com/danday-git/hris-platform/internal/config"
)

func mapLookup(m map[string]string) func(string) (string, bool) {
	return func(k string) (string, bool) {
		v, ok := m[k]
		return v, ok
	}
}

func TestLoadDevelopmentDefaults(t *testing.T) {
	cfg, err := config.LoadFromLookup(mapLookup(map[string]string{
		"APP_ENV":      "development",
		"DATABASE_URL": "postgres://user:pass@localhost:5432/rukuno_dev?sslmode=disable",
		"JWT_SECRET":   "dev-only-test-secret-minimum-32-bytes-long",
	}))
	if err != nil {
		t.Fatalf("expected valid development config, got error: %v", err)
	}
	if cfg.App.Environment != config.EnvDevelopment {
		t.Errorf("expected development env, got %s", cfg.App.Environment)
	}
	if cfg.Logging.Format != "console" {
		t.Errorf("expected console log format in dev, got %s", cfg.Logging.Format)
	}
	if cfg.HTTP.Addr() != "0.0.0.0:8080" {
		t.Errorf("unexpected HTTP addr: %s", cfg.HTTP.Addr())
	}
}

func TestLoadRejectsMissingDatabaseURL(t *testing.T) {
	_, err := config.LoadFromLookup(mapLookup(map[string]string{
		"APP_ENV": "development",
	}))
	if err == nil || !strings.Contains(err.Error(), "DATABASE_URL") {
		t.Fatalf("expected DATABASE_URL validation error, got: %v", err)
	}
}

func TestLoadProductionHardening(t *testing.T) {
	_, err := config.LoadFromLookup(mapLookup(map[string]string{
		"APP_ENV":             "production",
		"DATABASE_URL":        "postgres://user:pass@db:5432/rukuno?sslmode=require",
		"MIGRATIONS_AUTO_RUN": "true",
		"LOG_FORMAT":          "console",
	}))
	if err == nil {
		t.Fatal("expected production hardening errors, got nil")
	}
	msg := err.Error()
	for _, want := range []string{"CORS_ALLOWED_ORIGINS", "LOG_FORMAT", "MIGRATIONS_AUTO_RUN"} {
		if !strings.Contains(msg, want) {
			t.Errorf("expected error mentioning %s, got: %s", want, msg)
		}
	}

	cfg, err := config.LoadFromLookup(mapLookup(map[string]string{
		"APP_ENV":              "production",
		"DATABASE_URL":         "postgres://user:pass@db:5432/rukuno?sslmode=require",
		"JWT_SECRET":           "prod-test-secret-with-at-least-32-characters",
		"CORS_ALLOWED_ORIGINS": "https://app.rukuno.io",
		"LOG_FORMAT":           "json",
		"MIGRATIONS_AUTO_RUN":  "false",
	}))
	if err != nil {
		t.Fatalf("expected valid production config, got: %v", err)
	}
	if cfg.App.Environment != config.EnvProduction {
		t.Errorf("expected production env, got %s", cfg.App.Environment)
	}
}

func TestLoadRejectsInvalidEnvAndDrivers(t *testing.T) {
	_, err := config.LoadFromLookup(mapLookup(map[string]string{
		"APP_ENV":        "qa",
		"DATABASE_URL":   "postgres://u:p@localhost:5432/db",
		"STORAGE_DRIVER": "gcs",
		"EMAIL_DRIVER":   "sendgrid",
		"HTTP_PORT":      "99999",
	}))
	if err == nil {
		t.Fatal("expected validation errors, got nil")
	}
	for _, want := range []string{"APP_ENV", "STORAGE_DRIVER", "EMAIL_DRIVER", "HTTP_PORT"} {
		if !strings.Contains(err.Error(), want) {
			t.Errorf("expected error mentioning %s, got: %s", want, err.Error())
		}
	}
}
