package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

// Environment represents the deployment stage.
type Environment string

const (
	EnvDevelopment Environment = "development"
	EnvStaging     Environment = "staging"
	EnvProduction  Environment = "production"
)

// Config holds all validated runtime configuration for the Rukuno backend.
// Secrets are never hardcoded; required credentials must be provided via environment variables.
type Config struct {
	App        AppConfig
	HTTP       HTTPConfig
	Database   DatabaseConfig
	Redis      RedisConfig
	Jobs       JobsConfig
	Storage    StorageConfig
	Email      EmailConfig
	Logging    LoggingConfig
	CORS       CORSConfig
	RateLimit  RateLimitConfig
	Migrations MigrationsConfig
	Auth       AuthConfig
}

type AppConfig struct {
	Name        string
	Version     string
	Environment Environment
	Timezone    string
}

type HTTPConfig struct {
	Host            string
	Port            int
	ReadTimeout     time.Duration
	WriteTimeout    time.Duration
	IdleTimeout     time.Duration
	ShutdownTimeout time.Duration
	MaxBodyBytes    int64
}

func (h HTTPConfig) Addr() string {
	return fmt.Sprintf("%s:%d", h.Host, h.Port)
}

type DatabaseConfig struct {
	URL               string
	MaxConns          int32
	MinConns          int32
	MaxConnLifetime   time.Duration
	MaxConnIdleTime   time.Duration
	HealthCheckPeriod time.Duration
	ConnectTimeout    time.Duration
}

type RedisConfig struct {
	Addr         string
	Password     string
	DB           int
	DialTimeout  time.Duration
	ReadTimeout  time.Duration
	WriteTimeout time.Duration
	PoolSize     int
}

type JobsConfig struct {
	Enabled     bool
	Concurrency int
	Queues      map[string]int
}

type StorageConfig struct {
	Driver    string // local | s3
	LocalDir  string
	Bucket    string
	Region    string
	Endpoint  string
	AccessKey string
	SecretKey string
	BaseURL   string
}

type EmailConfig struct {
	Driver      string // log | smtp
	FromAddress string
	FromName    string
	SMTPHost    string
	SMTPPort    int
	SMTPUser    string
	SMTPPass    string
	SMTPUseTLS  bool
}

type LoggingConfig struct {
	Level  string
	Format string // console | json
}

type CORSConfig struct {
	AllowedOrigins   []string
	AllowedMethods   []string
	AllowedHeaders   []string
	ExposedHeaders   []string
	AllowCredentials bool
	MaxAgeSeconds    int
}

type RateLimitConfig struct {
	Enabled           bool
	RequestsPerSecond float64
	Burst             int
	Window            time.Duration
}

type MigrationsConfig struct {
	Dir     string
	AutoRun bool
}

type AuthConfig struct {
	JWTSecret            string
	JWTIssuer            string
	AccessTokenTTL       time.Duration
	RefreshTokenTTL      time.Duration
	SessionTTL           time.Duration
	PasswordResetTTL     time.Duration
	PasswordMinLength    int
	LockoutMaxAttempts   int
	LockoutWindow        time.Duration
	LockoutDuration      time.Duration
	LoginRateLimitMax    int
	LoginRateLimitWindow time.Duration
}

// Load reads configuration from process environment variables and validates it.
func Load() (*Config, error) {
	return LoadFromLookup(os.LookupEnv)
}

// LoadFromLookup parses and validates configuration using a custom lookup function (ideal for tests).
func LoadFromLookup(lookup func(string) (string, bool)) (*Config, error) {
	getStr := func(key, fallback string) string {
		if v, ok := lookup(key); ok && strings.TrimSpace(v) != "" {
			return strings.TrimSpace(v)
		}
		return fallback
	}

	var errs []error
	getInt := func(key string, fallback int) int {
		v, ok := lookup(key)
		if !ok || strings.TrimSpace(v) == "" {
			return fallback
		}
		n, err := strconv.Atoi(strings.TrimSpace(v))
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: invalid integer %q", key, v))
			return fallback
		}
		return n
	}
	getFloat := func(key string, fallback float64) float64 {
		v, ok := lookup(key)
		if !ok || strings.TrimSpace(v) == "" {
			return fallback
		}
		f, err := strconv.ParseFloat(strings.TrimSpace(v), 64)
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: invalid float %q", key, v))
			return fallback
		}
		return f
	}
	getBool := func(key string, fallback bool) bool {
		v, ok := lookup(key)
		if !ok || strings.TrimSpace(v) == "" {
			return fallback
		}
		b, err := strconv.ParseBool(strings.TrimSpace(v))
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: invalid boolean %q", key, v))
			return fallback
		}
		return b
	}
	getDur := func(key string, fallback time.Duration) time.Duration {
		v, ok := lookup(key)
		if !ok || strings.TrimSpace(v) == "" {
			return fallback
		}
		d, err := time.ParseDuration(strings.TrimSpace(v))
		if err != nil {
			errs = append(errs, fmt.Errorf("%s: invalid duration %q", key, v))
			return fallback
		}
		return d
	}
	getCSV := func(key string, fallback []string) []string {
		v, ok := lookup(key)
		if !ok || strings.TrimSpace(v) == "" {
			return fallback
		}
		parts := strings.Split(v, ",")
		out := make([]string, 0, len(parts))
		for _, p := range parts {
			if s := strings.TrimSpace(p); s != "" {
				out = append(out, s)
			}
		}
		return out
	}

	env := Environment(strings.ToLower(getStr("APP_ENV", string(EnvDevelopment))))

	// Environment-specific defaults (non-secret settings only).
	defaultLogFormat := "json"
	defaultLogLevel := "info"
	defaultOrigins := []string{}
	if env == EnvDevelopment {
		defaultLogFormat = "console"
		defaultLogLevel = "debug"
		defaultOrigins = []string{"http://localhost:3000", "http://localhost:5173", "http://localhost:8080"}
	}

	cfg := &Config{
		App: AppConfig{
			Name:        getStr("APP_NAME", "rukuno-api"),
			Version:     getStr("APP_VERSION", "0.3.0"),
			Environment: env,
			Timezone:    getStr("APP_TIMEZONE", "UTC"),
		},
		HTTP: HTTPConfig{
			Host:            getStr("HTTP_HOST", "0.0.0.0"),
			Port:            getInt("HTTP_PORT", 8080),
			ReadTimeout:     getDur("HTTP_READ_TIMEOUT", 15*time.Second),
			WriteTimeout:    getDur("HTTP_WRITE_TIMEOUT", 30*time.Second),
			IdleTimeout:     getDur("HTTP_IDLE_TIMEOUT", 60*time.Second),
			ShutdownTimeout: getDur("HTTP_SHUTDOWN_TIMEOUT", 15*time.Second),
			MaxBodyBytes:    int64(getInt("HTTP_MAX_BODY_BYTES", 2<<20)), // 2 MiB
		},
		Database: DatabaseConfig{
			URL:               getStr("DATABASE_URL", ""),
			MaxConns:          int32(getInt("DB_MAX_CONNS", 25)),
			MinConns:          int32(getInt("DB_MIN_CONNS", 5)),
			MaxConnLifetime:   getDur("DB_MAX_CONN_LIFETIME", 30*time.Minute),
			MaxConnIdleTime:   getDur("DB_MAX_CONN_IDLE_TIME", 5*time.Minute),
			HealthCheckPeriod: getDur("DB_HEALTH_CHECK_PERIOD", 30*time.Second),
			ConnectTimeout:    getDur("DB_CONNECT_TIMEOUT", 5*time.Second),
		},
		Redis: RedisConfig{
			Addr:         getStr("REDIS_ADDR", "127.0.0.1:6379"),
			Password:     getStr("REDIS_PASSWORD", ""),
			DB:           getInt("REDIS_DB", 0),
			DialTimeout:  getDur("REDIS_DIAL_TIMEOUT", 5*time.Second),
			ReadTimeout:  getDur("REDIS_READ_TIMEOUT", 3*time.Second),
			WriteTimeout: getDur("REDIS_WRITE_TIMEOUT", 3*time.Second),
			PoolSize:     getInt("REDIS_POOL_SIZE", 20),
		},
		Jobs: JobsConfig{
			Enabled:     getBool("JOBS_ENABLED", true),
			Concurrency: getInt("JOBS_CONCURRENCY", 10),
			Queues: map[string]int{
				"critical": 6,
				"default":  3,
				"low":      1,
			},
		},
		Storage: StorageConfig{
			Driver:    strings.ToLower(getStr("STORAGE_DRIVER", "local")),
			LocalDir:  getStr("STORAGE_LOCAL_DIR", "./storage"),
			Bucket:    getStr("STORAGE_S3_BUCKET", ""),
			Region:    getStr("STORAGE_S3_REGION", "ap-southeast-3"),
			Endpoint:  getStr("STORAGE_S3_ENDPOINT", ""),
			AccessKey: getStr("STORAGE_S3_ACCESS_KEY", ""),
			SecretKey: getStr("STORAGE_S3_SECRET_KEY", ""),
			BaseURL:   getStr("STORAGE_BASE_URL", ""),
		},
		Email: EmailConfig{
			Driver:      strings.ToLower(getStr("EMAIL_DRIVER", "log")),
			FromAddress: getStr("EMAIL_FROM_ADDRESS", "no-reply@rukuno.io"),
			FromName:    getStr("EMAIL_FROM_NAME", "Rukuno"),
			SMTPHost:    getStr("SMTP_HOST", ""),
			SMTPPort:    getInt("SMTP_PORT", 587),
			SMTPUser:    getStr("SMTP_USER", ""),
			SMTPPass:    getStr("SMTP_PASS", ""),
			SMTPUseTLS:  getBool("SMTP_USE_TLS", true),
		},
		Logging: LoggingConfig{
			Level:  strings.ToLower(getStr("LOG_LEVEL", defaultLogLevel)),
			Format: strings.ToLower(getStr("LOG_FORMAT", defaultLogFormat)),
		},
		CORS: CORSConfig{
			AllowedOrigins:   getCSV("CORS_ALLOWED_ORIGINS", defaultOrigins),
			AllowedMethods:   getCSV("CORS_ALLOWED_METHODS", []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"}),
			AllowedHeaders:   getCSV("CORS_ALLOWED_HEADERS", []string{"Accept", "Authorization", "Content-Type", "X-Company-ID", "X-Request-ID"}),
			ExposedHeaders:   getCSV("CORS_EXPOSED_HEADERS", []string{"X-Request-ID", "X-RateLimit-Limit", "X-RateLimit-Remaining"}),
			AllowCredentials: getBool("CORS_ALLOW_CREDENTIALS", false),
			MaxAgeSeconds:    getInt("CORS_MAX_AGE_SECONDS", 600),
		},
		RateLimit: RateLimitConfig{
			Enabled:           getBool("RATE_LIMIT_ENABLED", true),
			RequestsPerSecond: getFloat("RATE_LIMIT_RPS", 20),
			Burst:             getInt("RATE_LIMIT_BURST", 40),
			Window:            getDur("RATE_LIMIT_WINDOW", time.Minute),
		},
		Migrations: MigrationsConfig{
			Dir:     getStr("MIGRATIONS_DIR", "migrations"),
			AutoRun: getBool("MIGRATIONS_AUTO_RUN", false),
		},
		Auth: AuthConfig{
			JWTSecret:            getStr("JWT_SECRET", ""),
			JWTIssuer:            getStr("JWT_ISSUER", "rukuno-api"),
			AccessTokenTTL:       getDur("JWT_ACCESS_TTL", 15*time.Minute),
			RefreshTokenTTL:      getDur("JWT_REFRESH_TTL", 7*24*time.Hour),
			SessionTTL:           getDur("SESSION_TTL", 7*24*time.Hour),
			PasswordResetTTL:     getDur("PASSWORD_RESET_TTL", 30*time.Minute),
			PasswordMinLength:    getInt("PASSWORD_MIN_LENGTH", 10),
			LockoutMaxAttempts:   getInt("LOCKOUT_MAX_ATTEMPTS", 5),
			LockoutWindow:        getDur("LOCKOUT_WINDOW", 15*time.Minute),
			LockoutDuration:      getDur("LOCKOUT_DURATION", 15*time.Minute),
			LoginRateLimitMax:    getInt("LOGIN_RATE_LIMIT_MAX", 10),
			LoginRateLimitWindow: getDur("LOGIN_RATE_LIMIT_WINDOW", 5*time.Minute),
		},
	}

	if err := cfg.Validate(); err != nil {
		errs = append(errs, err)
	}
	if len(errs) > 0 {
		return nil, errors.Join(errs...)
	}
	return cfg, nil
}

// Validate enforces invariants across development, staging, and production profiles.
func (c *Config) Validate() error {
	var errs []error

	switch c.App.Environment {
	case EnvDevelopment, EnvStaging, EnvProduction:
	default:
		errs = append(errs, fmt.Errorf("APP_ENV must be one of development, staging, production (got %q)", c.App.Environment))
	}

	if c.HTTP.Port < 1 || c.HTTP.Port > 65535 {
		errs = append(errs, fmt.Errorf("HTTP_PORT must be between 1 and 65535 (got %d)", c.HTTP.Port))
	}
	if c.HTTP.ShutdownTimeout <= 0 {
		errs = append(errs, errors.New("HTTP_SHUTDOWN_TIMEOUT must be positive"))
	}
	if c.HTTP.MaxBodyBytes <= 0 {
		errs = append(errs, errors.New("HTTP_MAX_BODY_BYTES must be positive"))
	}

	if c.Database.URL == "" {
		errs = append(errs, errors.New("DATABASE_URL is required"))
	}
	if c.Database.MaxConns < 1 {
		errs = append(errs, errors.New("DB_MAX_CONNS must be >= 1"))
	}
	if c.Database.MinConns < 0 || c.Database.MinConns > c.Database.MaxConns {
		errs = append(errs, errors.New("DB_MIN_CONNS must be between 0 and DB_MAX_CONNS"))
	}

	if c.Redis.Addr == "" {
		errs = append(errs, errors.New("REDIS_ADDR is required"))
	}
	if c.Redis.DB < 0 {
		errs = append(errs, errors.New("REDIS_DB must be >= 0"))
	}

	if c.Jobs.Enabled && c.Jobs.Concurrency < 1 {
		errs = append(errs, errors.New("JOBS_CONCURRENCY must be >= 1 when JOBS_ENABLED=true"))
	}

	switch c.Storage.Driver {
	case "local":
		if c.Storage.LocalDir == "" {
			errs = append(errs, errors.New("STORAGE_LOCAL_DIR is required for local storage"))
		}
	case "s3":
		if c.Storage.Bucket == "" || c.Storage.Region == "" {
			errs = append(errs, errors.New("STORAGE_S3_BUCKET and STORAGE_S3_REGION are required for s3 storage"))
		}
	default:
		errs = append(errs, fmt.Errorf("STORAGE_DRIVER must be local or s3 (got %q)", c.Storage.Driver))
	}

	switch c.Email.Driver {
	case "log":
	case "smtp":
		if c.Email.SMTPHost == "" || c.Email.SMTPPort < 1 {
			errs = append(errs, errors.New("SMTP_HOST and valid SMTP_PORT are required for smtp email driver"))
		}
	default:
		errs = append(errs, fmt.Errorf("EMAIL_DRIVER must be log or smtp (got %q)", c.Email.Driver))
	}

	switch c.Logging.Format {
	case "console", "json":
	default:
		errs = append(errs, fmt.Errorf("LOG_FORMAT must be console or json (got %q)", c.Logging.Format))
	}

	if c.RateLimit.Enabled {
		if c.RateLimit.RequestsPerSecond <= 0 || c.RateLimit.Burst < 1 {
			errs = append(errs, errors.New("RATE_LIMIT_RPS must be > 0 and RATE_LIMIT_BURST >= 1"))
		}
	}

	if len(c.Auth.JWTSecret) < 32 {
		errs = append(errs, errors.New("JWT_SECRET is required and must be at least 32 characters"))
	}
	if c.Auth.AccessTokenTTL <= 0 || c.Auth.RefreshTokenTTL <= 0 || c.Auth.SessionTTL <= 0 || c.Auth.PasswordResetTTL <= 0 {
		errs = append(errs, errors.New("auth token and session TTLs must be positive"))
	}
	if c.Auth.PasswordMinLength < 8 {
		errs = append(errs, errors.New("PASSWORD_MIN_LENGTH must be >= 8"))
	}
	if c.Auth.LockoutMaxAttempts < 1 {
		errs = append(errs, errors.New("LOCKOUT_MAX_ATTEMPTS must be >= 1"))
	}

	// Production and staging hardening rules.
	if c.App.Environment == EnvProduction {
		if len(c.CORS.AllowedOrigins) == 0 {
			errs = append(errs, errors.New("CORS_ALLOWED_ORIGINS must be explicitly configured in production"))
		}
		for _, o := range c.CORS.AllowedOrigins {
			if o == "*" && c.CORS.AllowCredentials {
				errs = append(errs, errors.New("CORS_ALLOWED_ORIGINS cannot contain '*' when CORS_ALLOW_CREDENTIALS=true"))
			}
		}
		if c.Logging.Format != "json" {
			errs = append(errs, errors.New("LOG_FORMAT must be json in production"))
		}
		if c.Migrations.AutoRun {
			errs = append(errs, errors.New("MIGRATIONS_AUTO_RUN must be false in production (run migrations via CI/CD job)"))
		}
	}

	return errors.Join(errs...)
}
