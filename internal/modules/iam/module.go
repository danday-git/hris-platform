package iam

import (
	"fmt"

	"github.com/danday-git/hris-platform/internal/config"
	"github.com/danday-git/hris-platform/internal/infrastructure/database"
	"github.com/danday-git/hris-platform/internal/infrastructure/email"
	"github.com/danday-git/hris-platform/internal/modules/iam/security"
	"github.com/go-chi/chi/v5"
	"github.com/redis/go-redis/v9"
	"github.com/rs/zerolog"
)

// Module bundles all IAM services, middleware, and HTTP handlers for modular monolith wiring.
type Module struct {
	Tokens     *security.TokenManager
	Guard      *security.LoginGuard
	Audit      *security.AuditLogger
	Auth       *AuthService
	Authz      *AuthzService
	Users      *UserService
	Middleware *Middleware
	Handler    *Handler
}

func NewModule(
	pg *database.Postgres,
	redisClient *redis.Client,
	cfg *config.Config,
	emailSvc email.Service,
	logger zerolog.Logger,
) (*Module, error) {
	tokens, err := security.NewTokenManager(cfg.Auth.JWTSecret, cfg.Auth.JWTIssuer, cfg.Auth.AccessTokenTTL)
	if err != nil {
		return nil, fmt.Errorf("init token manager: %w", err)
	}
	guard := security.NewLoginGuard(
		redisClient,
		cfg.Auth.LockoutMaxAttempts,
		cfg.Auth.LockoutWindow,
		cfg.Auth.LockoutDuration,
		cfg.Auth.LoginRateLimitMax,
		cfg.Auth.LoginRateLimitWindow,
	)
	audit := security.NewAuditLogger(pg.Queries, logger)
	authz := NewAuthzService(pg.Queries)
	auth := NewAuthService(pg, cfg.Auth, tokens, guard, audit, authz, emailSvc)
	users := NewUserService(pg, cfg.Auth, audit)
	mw := NewMiddleware(tokens, auth, authz)
	handler := NewHandler(auth, authz, users, cfg.HTTP.MaxBodyBytes)

	return &Module{
		Tokens:     tokens,
		Guard:      guard,
		Audit:      audit,
		Auth:       auth,
		Authz:      authz,
		Users:      users,
		Middleware: mw,
		Handler:    handler,
	}, nil
}

// RegisterRoutes mounts all Phase 4 IAM endpoints under /api/v1.
func (m *Module) RegisterRoutes(v1 chi.Router) {
	// Public authentication endpoints
	v1.Route("/auth", func(r chi.Router) {
		r.Post("/login", m.Handler.Login)
		r.Post("/refresh", m.Handler.Refresh)
		r.Post("/forgot-password", m.Handler.ForgotPassword)
		r.Post("/reset-password", m.Handler.ResetPassword)

		// Authenticated self endpoints
		r.Group(func(pr chi.Router) {
			pr.Use(m.Middleware.Authenticate)
			pr.Post("/logout", m.Handler.Logout)
			pr.Get("/me", m.Handler.Me)
		})
	})

	// Protected IAM management endpoints
	v1.Group(func(r chi.Router) {
		r.Use(m.Middleware.Authenticate)

		r.Route("/users", func(ur chi.Router) {
			ur.With(m.Middleware.RequirePermission(PermUsersRead)).Get("/", m.Handler.ListUsers)
			ur.With(m.Middleware.RequirePermission(PermUsersWrite)).Post("/", m.Handler.CreateUser)
			ur.Get("/{id}", m.Handler.GetUser) // Ownership or iam:users:read
			ur.With(m.Middleware.RequirePermission(PermUsersWrite)).Put("/{id}", m.Handler.UpdateUser)
			ur.With(m.Middleware.RequirePermission(PermUsersWrite)).Post("/{id}/roles", m.Handler.AssignUserRoles)
			ur.Get("/{id}/sessions", m.Handler.ListUserSessions)                   // Ownership or iam:sessions:read
			ur.Delete("/{id}/sessions/{session_id}", m.Handler.RevokeUserSession)  // Ownership or iam:users:write
		})

		r.Route("/roles", func(rr chi.Router) {
			rr.With(m.Middleware.RequirePermission(PermRolesRead)).Get("/", m.Handler.ListRoles)
			rr.With(m.Middleware.RequirePermission(PermRolesWrite)).Post("/", m.Handler.CreateRole)
		})

		r.With(m.Middleware.RequirePermission(PermPermsRead)).Get("/permissions", m.Handler.ListPermissions)
	})
}
