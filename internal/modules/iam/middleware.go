package iam

import (
	"context"
	"net/http"
	"strings"

	"github.com/danday-git/hris-platform/internal/modules/iam/security"
	httptransport "github.com/danday-git/hris-platform/internal/transport/http"
	"github.com/google/uuid"
)

const HeaderCompanyID = "X-Company-ID"

type principalContextKey struct{}
type companyContextKey struct{}

// Principal represents the authenticated caller extracted from a verified JWT and active session.
type Principal struct {
	UserID     uuid.UUID
	TenantID   uuid.UUID
	SessionID  uuid.UUID
	EmployeeID *uuid.UUID
	Email      string
	Roles      []string
	CompanyIDs []uuid.UUID
}

// PrincipalFromContext retrieves the authenticated Principal from ctx.
func PrincipalFromContext(ctx context.Context) (*Principal, bool) {
	p, ok := ctx.Value(principalContextKey{}).(*Principal)
	return p, ok && p != nil
}

// CompanyIDFromContext retrieves the validated active company UUID from ctx, if supplied.
func CompanyIDFromContext(ctx context.Context) (*uuid.UUID, bool) {
	id, ok := ctx.Value(companyContextKey{}).(*uuid.UUID)
	return id, ok && id != nil
}

// Middleware bundles authentication, RBAC permission, and company-scope HTTP middleware.
type Middleware struct {
	tokens *security.TokenManager
	auth   *AuthService
	authz  *AuthzService
}

func NewMiddleware(tokens *security.TokenManager, auth *AuthService, authz *AuthzService) *Middleware {
	return &Middleware{
		tokens: tokens,
		auth:   auth,
		authz:  authz,
	}
}

// Authenticate validates the Bearer JWT and verifies the backing session is still active.
func (m *Middleware) Authenticate(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		raw := extractBearerToken(r.Header.Get("Authorization"))
		if raw == "" {
			httptransport.WriteError(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "Missing or invalid Authorization header.", nil)
			return
		}

		claims, err := m.tokens.VerifyAccessToken(raw)
		if err != nil {
			httptransport.WriteError(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "Access token is invalid or expired.", nil)
			return
		}

		if err := m.auth.ValidateSessionActive(r.Context(), claims.TenantID, claims.SessionID); err != nil {
			httptransport.WriteError(w, r, http.StatusUnauthorized, "SESSION_REVOKED", "Session is revoked or expired.", nil)
			return
		}

		principal := &Principal{
			UserID:     claims.UserID,
			TenantID:   claims.TenantID,
			SessionID:  claims.SessionID,
			EmployeeID: claims.EmployeeID,
			Email:      claims.Email,
			Roles:      claims.Roles,
			CompanyIDs: claims.CompanyIDs,
		}
		ctx := context.WithValue(r.Context(), principalContextKey{}, principal)

		// If caller sends X-Company-ID, parse and verify company-level authorization immediately.
		if rawCID := strings.TrimSpace(r.Header.Get(HeaderCompanyID)); rawCID != "" {
			cid, err := uuid.Parse(rawCID)
			if err != nil {
				httptransport.WriteError(w, r, http.StatusBadRequest, "INVALID_COMPANY_ID", "X-Company-ID must be a valid UUID.", nil)
				return
			}
			if err := m.authz.RequireCompanyAccess(ctx, principal.TenantID, principal.UserID, cid); err != nil {
				httptransport.WriteError(w, r, http.StatusForbidden, "COMPANY_UNAUTHORIZED", "You are not authorized to access this company.", nil)
				return
			}
			ctx = context.WithValue(ctx, companyContextKey{}, &cid)
		}

		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// RequirePermission enforces an explicit RBAC permission code for the authenticated caller.
func (m *Middleware) RequirePermission(permissionCode string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			p, ok := PrincipalFromContext(r.Context())
			if !ok {
				httptransport.WriteError(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication required.", nil)
				return
			}
			cid, _ := CompanyIDFromContext(r.Context())
			if err := m.authz.RequirePermission(r.Context(), p.TenantID, p.UserID, cid, permissionCode); err != nil {
				httptransport.WriteError(w, r, http.StatusForbidden, "FORBIDDEN", "Insufficient permissions for this action.", nil)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func extractBearerToken(header string) string {
	parts := strings.SplitN(strings.TrimSpace(header), " ", 2)
	if len(parts) != 2 || !strings.EqualFold(parts[0], "Bearer") {
		return ""
	}
	return strings.TrimSpace(parts[1])
}
