package config

import (
	"crypto/rand"
	"encoding/hex"
	"errors"
	"os"
	"strconv"
	"time"
)

type Config struct {
	Port            string
	DatabaseURL     string
	JWTSecret       string
	AccessTokenTTL  time.Duration
	RefreshTokenTTL time.Duration
	Env             string
	SeedDemo        bool
	TLSCertFile     string
	TLSKeyFile      string
}

func Load() (Config, error) {
	env := envOr("APP_ENV", "development")
	secret := os.Getenv("JWT_SECRET")
	if secret == "" {
		if env != "development" {
			return Config{}, errors.New("JWT_SECRET environment variable is required outside development")
		}
		b := make([]byte, 32)
		if _, err := rand.Read(b); err != nil {
			return Config{}, err
		}
		secret = hex.EncodeToString(b)
	}

	tlsCert := os.Getenv("TLS_CERT_FILE")
	tlsKey := os.Getenv("TLS_KEY_FILE")
	if (tlsCert == "") != (tlsKey == "") {
		return Config{}, errors.New("TLS_CERT_FILE and TLS_KEY_FILE must both be set together")
	}

	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" && os.Getenv("PGHOST") == "" {
		dbURL = "postgres://devin@localhost:5432/hris_dev?sslmode=disable"
	}

	// Never seed demo accounts by default or in production.
	seedDemo := env != "production" && os.Getenv("SEED_DEMO") == "true"

	return Config{
		Port:            envOr("PORT", "8080"),
		DatabaseURL:     dbURL,
		JWTSecret:       secret,
		AccessTokenTTL:  time.Duration(envInt("ACCESS_TOKEN_TTL_MIN", 60)) * time.Minute,
		RefreshTokenTTL: time.Duration(envInt("REFRESH_TOKEN_TTL_HOURS", 168)) * time.Hour,
		Env:             env,
		SeedDemo:        seedDemo,
		TLSCertFile:     tlsCert,
		TLSKeyFile:      tlsKey,
	}, nil
}

func envOr(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func envInt(key string, fallback int) int {
	if v := os.Getenv(key); v != "" {
		if n, err := strconv.Atoi(v); err == nil {
			return n
		}
	}
	return fallback
}
