package iam

import (
	"context"
	"errors"
	"net/http"
	"slices"
	"strings"

	dbgen "github.com/danday-git/hris-platform/internal/db/gen"
	"github.com/danday-git/hris-platform/internal/infrastructure/database"
	"github.com/danday-git/hris-platform/internal/modules/iam/security"
	httptransport "github.com/danday-git/hris-platform/internal/transport/http"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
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
			ctx = database.WithCompany(ctx, principal.TenantID, cid)
			principal.EmployeeID = nil
			me, err := m.authz.queries.GetLinkedEmployeeByUserID(ctx, dbgen.GetLinkedEmployeeByUserIDParams{TenantID: principal.TenantID, UserID: uuid.NullUUID{UUID: principal.UserID, Valid: true}, CompanyID: uuid.NullUUID{UUID: cid, Valid: true}})
			if err == nil {
				principal.EmployeeID = &me.ID
			} else if !errors.Is(err, pgx.ErrNoRows) {
				httptransport.WriteError(w, r, 500, "INTERNAL_ERROR", "Unable to load employee.", nil)
				return
			}
		}

		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// RequirePermission enforces an explicit RBAC permission code for the authenticated caller.
func (m *Middleware) RequirePermission(permissionCode string) func(http.Handler) http.Handler {
	return m.permission(permissionCode, false, "")
}

type employeeScopeKey struct{}

// A nil filter is reserved for company-wide grants and trusted internal calls.
func VisibleIDs(ctx context.Context) []uuid.UUID {
	ids, _ := ctx.Value(employeeScopeKey{}).([]uuid.UUID)
	return ids
}

func (m *Middleware) AllowEmployee(w http.ResponseWriter, r *http.Request, id uuid.UUID) bool {
	ids := VisibleIDs(r.Context())
	valid := slices.Contains(ids, id)
	if ids == nil {
		p, ok := PrincipalFromContext(r.Context())
		if cid, hasCompany := CompanyIDFromContext(r.Context()); ok && hasCompany {
			_, err := m.authz.queries.GetEmployeeByID(r.Context(), dbgen.GetEmployeeByIDParams{ID: id, TenantID: p.TenantID, CompanyID: *cid})
			valid = err == nil
		}
	}
	if !valid {
		httptransport.WriteError(w, r, 403, "FORBIDDEN", "Employee outside permitted scope.", nil)
		return false
	}
	return true
}

// EmployeePermission opts a route into narrow grants. Lists must filter before pagination.
func (m *Middleware) EmployeePermission(code, ownerKind string) func(http.Handler) http.Handler {
	return m.permission(code, true, ownerKind)
}

func (m *Middleware) permission(permissionCode string, scoped bool, kind string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			p, ok := PrincipalFromContext(r.Context())
			if !ok {
				httptransport.WriteError(w, r, http.StatusUnauthorized, "UNAUTHORIZED", "Authentication required.", nil)
				return
			}
			cid, _ := CompanyIDFromContext(r.Context())
			deny := func() {
				httptransport.WriteError(w, r, http.StatusForbidden, "FORBIDDEN", "Insufficient permissions for this action.", nil)
			}
			args := dbgen.PermissionScopesParams{TenantID: p.TenantID, UserID: p.UserID, Code: permissionCode}
			if cid != nil {
				args.CompanyID = uuid.NullUUID{UUID: *cid, Valid: true}
			}
			scopes, err := m.authz.queries.PermissionScopes(r.Context(), args)
			if err != nil || len(scopes) == 0 {
				deny()
				return
			}
			if kind != "" && strings.HasSuffix(permissionCode, ":approve") {
				resource, parseErr := uuid.Parse(chi.URLParam(r, "id"))
				if cid == nil || parseErr != nil {
					deny()
					return
				}
				owner, err := m.authz.queries.ScopedOwner(r.Context(), dbgen.ScopedOwnerParams{TenantID: p.TenantID, CompanyID: *cid, ResourceID: resource, Kind: kind})
				if err != nil || (p.EmployeeID != nil && owner == *p.EmployeeID) {
					deny()
					return
				}
			}
			if slices.Contains(scopes, "company") || slices.Contains(scopes, "tenant") {
				next.ServeHTTP(w, r)
				return
			}
			if !scoped || cid == nil {
				deny()
				return
			}
			team := permissionCode != "payroll:read"
			ids, err := m.authz.queries.VisibleEmployees(r.Context(), dbgen.VisibleEmployeesParams{
				TenantID: p.TenantID, CompanyID: *cid, UserID: uuid.NullUUID{UUID: p.UserID, Valid: true},
				Department: team && slices.Contains(scopes, "department"), Branch: team && slices.Contains(scopes, "branch"),
			})
			if err != nil || len(ids) == 0 {
				deny()
				return
			}
			if raw := r.URL.Query().Get("employee_id"); raw != "" {
				id, e := uuid.Parse(raw)
				if e != nil || !slices.Contains(ids, id) {
					deny()
					return
				}
			}
			if kind != "" {
				id, e := uuid.Parse(chi.URLParam(r, "id"))
				if e != nil {
					deny()
					return
				}
				if kind != "employee" {
					id, e = m.authz.queries.ScopedOwner(r.Context(), dbgen.ScopedOwnerParams{TenantID: p.TenantID, CompanyID: *cid, ResourceID: id, Kind: kind})
				}
				if e != nil || !slices.Contains(ids, id) {
					deny()
					return
				}
			}
			next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), employeeScopeKey{}, ids)))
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
