package iam

import (
	"errors"
	"net"
	"net/http"
	"strconv"

	httptransport "github.com/danday-git/hris-platform/internal/transport/http"
	"github.com/go-chi/chi/v5"
	"github.com/google/uuid"
)

// Handler exposes all /api/v1 IAM REST endpoints.
type Handler struct {
	auth         *AuthService
	authz        *AuthzService
	users        *UserService
	validator    *httptransport.Validator
	maxBodyBytes int64
}

func NewHandler(auth *AuthService, authz *AuthzService, users *UserService, maxBodyBytes int64) *Handler {
	return &Handler{
		auth:         auth,
		authz:        authz,
		users:        users,
		validator:    httptransport.NewValidator(),
		maxBodyBytes: maxBodyBytes,
	}
}

type loginRequest struct {
	TenantSlug  string `json:"tenant_slug"`
	Email       string `json:"email" validate:"required,email"`
	Password    string `json:"password" validate:"required,min=1"`
	DeviceLabel string `json:"device_label" validate:"max=150"`
}

const browserCookie = "__Secure-rukuno-refresh"

func browserRequest(r *http.Request) bool {
	return r.Header.Get("X-Rukuno-Web") == "1" && r.Header.Get("Sec-Fetch-Site") == "same-origin"
}

func writePair(w http.ResponseWriter, r *http.Request, pair *TokenPair) {
	w.Header().Set("Cache-Control", "no-store")
	if browserRequest(r) {
		http.SetCookie(w, &http.Cookie{Name: browserCookie, Path: "/api/v1/auth", Secure: true, HttpOnly: true, SameSite: http.SameSiteStrictMode, Value: pair.RefreshToken, Expires: pair.RefreshExpiresAt})
		pair.RefreshToken = ""
	}
	httptransport.WriteJSON(w, r, http.StatusOK, pair, nil)
}

func (h *Handler) Login(w http.ResponseWriter, r *http.Request) {
	var req loginRequest
	if details, err := h.validator.DecodeAndValidate(w, r, h.maxBodyBytes, &req); err != nil {
		httptransport.WriteError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", err.Error(), details)
		return
	}

	pair, err := h.auth.Login(r.Context(), LoginInput{
		TenantSlug:  req.TenantSlug,
		Email:       req.Email,
		Password:    req.Password,
		DeviceLabel: req.DeviceLabel,
		IPAddress:   clientIP(r.RemoteAddr),
		UserAgent:   r.UserAgent(),
	})
	if err != nil {
		writeIAMError(w, r, err)
		return
	}
	writePair(w, r, pair)
}

type refreshRequest struct {
	RefreshToken string `json:"refresh_token" validate:"required"`
}

func (h *Handler) Refresh(w http.ResponseWriter, r *http.Request) {
	var req refreshRequest
	if browserRequest(r) {
		cookie, err := r.Cookie(browserCookie)
		if err != nil || cookie.Value == "" {
			httptransport.WriteError(w, r, 401, "UNAUTHORIZED", "Sign in again.", nil)
			return
		}
		req.RefreshToken = cookie.Value
	} else if details, err := h.validator.DecodeAndValidate(w, r, h.maxBodyBytes, &req); err != nil {
		httptransport.WriteError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", err.Error(), details)
		return
	}

	pair, err := h.auth.Refresh(r.Context(), RefreshInput{
		RefreshToken: req.RefreshToken,
		IPAddress:    clientIP(r.RemoteAddr),
		UserAgent:    r.UserAgent(),
	})
	if err != nil {
		writeIAMError(w, r, err)
		return
	}
	writePair(w, r, pair)
}

type logoutRequest struct {
	RefreshToken string `json:"refresh_token"`
	AllSessions  bool   `json:"all_sessions"`
}

func (h *Handler) Logout(w http.ResponseWriter, r *http.Request) {
	p, _ := PrincipalFromContext(r.Context())
	var req logoutRequest
	if r.ContentLength > 0 {
		if details, err := h.validator.DecodeAndValidate(w, r, h.maxBodyBytes, &req); err != nil {
			httptransport.WriteError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", err.Error(), details)
			return
		}
	}

	if err := h.auth.Logout(r.Context(), LogoutInput{
		TenantID:     p.TenantID,
		UserID:       p.UserID,
		SessionID:    p.SessionID,
		RefreshToken: req.RefreshToken,
		AllSessions:  req.AllSessions,
		IPAddress:    clientIP(r.RemoteAddr),
		UserAgent:    r.UserAgent(),
	}); err != nil {
		writeIAMError(w, r, err)
		return
	}
	if browserRequest(r) {
		http.SetCookie(w, &http.Cookie{Name: browserCookie, Path: "/api/v1/auth", Secure: true, HttpOnly: true, SameSite: http.SameSiteStrictMode, MaxAge: -1})
	}
	httptransport.WriteJSON(w, r, http.StatusOK, map[string]string{"status": "logged_out"}, nil)
}

type forgotPasswordRequest struct {
	TenantSlug string `json:"tenant_slug"`
	Email      string `json:"email" validate:"required,email"`
}

func (h *Handler) ForgotPassword(w http.ResponseWriter, r *http.Request) {
	var req forgotPasswordRequest
	if details, err := h.validator.DecodeAndValidate(w, r, h.maxBodyBytes, &req); err != nil {
		httptransport.WriteError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", err.Error(), details)
		return
	}

	_ = h.auth.ForgotPassword(r.Context(), ForgotPasswordInput{
		TenantSlug: req.TenantSlug,
		Email:      req.Email,
		IPAddress:  clientIP(r.RemoteAddr),
		UserAgent:  r.UserAgent(),
	})
	httptransport.WriteJSON(w, r, http.StatusOK, map[string]string{
		"message": "If an active account matches that email, a password reset link has been sent.",
	}, nil)
}

type resetPasswordRequest struct {
	Token       string `json:"token" validate:"required"`
	NewPassword string `json:"new_password" validate:"required,min=8"`
}

func (h *Handler) ResetPassword(w http.ResponseWriter, r *http.Request) {
	var req resetPasswordRequest
	if details, err := h.validator.DecodeAndValidate(w, r, h.maxBodyBytes, &req); err != nil {
		httptransport.WriteError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", err.Error(), details)
		return
	}

	if err := h.auth.ResetPassword(r.Context(), ResetPasswordInput{
		Token:       req.Token,
		NewPassword: req.NewPassword,
		IPAddress:   clientIP(r.RemoteAddr),
		UserAgent:   r.UserAgent(),
	}); err != nil {
		writeIAMError(w, r, err)
		return
	}
	httptransport.WriteJSON(w, r, http.StatusOK, map[string]string{"status": "password_reset"}, nil)
}

func (h *Handler) Me(w http.ResponseWriter, r *http.Request) {
	p, _ := PrincipalFromContext(r.Context())
	cid, _ := CompanyIDFromContext(r.Context())

	me, err := h.auth.Me(r.Context(), p.TenantID, p.UserID, cid)
	if err != nil {
		writeIAMError(w, r, err)
		return
	}
	httptransport.WriteJSON(w, r, http.StatusOK, me, nil)
}

func (h *Handler) ListUsers(w http.ResponseWriter, r *http.Request) {
	p, _ := PrincipalFromContext(r.Context())
	lq := httptransport.ParseListQuery(r, "created_at", []string{"created_at"}, []string{"is_active", "search"})

	var isActive *bool
	if raw, ok := lq.Filters["is_active"]; ok {
		if b, err := strconv.ParseBool(raw); err == nil {
			isActive = &b
		}
	}

	users, total, err := h.users.ListUsers(r.Context(), p.TenantID, isActive, lq.Filters["search"], int32(lq.PerPage), int32(lq.Offset))
	if err != nil {
		writeIAMError(w, r, err)
		return
	}
	httptransport.WriteJSON(w, r, http.StatusOK, users, lq.BuildMeta(total))
}

type createUserRequest struct {
	Email              string     `json:"email" validate:"required,email"`
	Password           string     `json:"password" validate:"required,min=8"`
	FullName           string     `json:"full_name" validate:"required,min=2,max=150"`
	IsActive           *bool      `json:"is_active"`
	MustChangePassword bool       `json:"must_change_password"`
	EmployeeID         *uuid.UUID `json:"employee_id"`
}

func (h *Handler) CreateUser(w http.ResponseWriter, r *http.Request) {
	p, _ := PrincipalFromContext(r.Context())
	var req createUserRequest
	if details, err := h.validator.DecodeAndValidate(w, r, h.maxBodyBytes, &req); err != nil {
		httptransport.WriteError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", err.Error(), details)
		return
	}
	active := true
	if req.IsActive != nil {
		active = *req.IsActive
	}

	u, err := h.users.CreateUser(r.Context(), CreateUserInput{
		TenantID:           p.TenantID,
		ActorUserID:        p.UserID,
		Email:              req.Email,
		Password:           req.Password,
		FullName:           req.FullName,
		IsActive:           active,
		MustChangePassword: req.MustChangePassword,
		EmployeeID:         req.EmployeeID,
		IPAddress:          clientIP(r.RemoteAddr),
		UserAgent:          r.UserAgent(),
	})
	if err != nil {
		writeIAMError(w, r, err)
		return
	}
	httptransport.WriteJSON(w, r, http.StatusCreated, u, nil)
}

func (h *Handler) GetUser(w http.ResponseWriter, r *http.Request) {
	p, _ := PrincipalFromContext(r.Context())
	cid, _ := CompanyIDFromContext(r.Context())

	targetID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httptransport.WriteError(w, r, http.StatusBadRequest, "INVALID_ID", "User ID must be a valid UUID.", nil)
		return
	}

	// Ownership check: users may view their own profile; viewing others requires iam:users:read.
	if err := h.authz.RequireResourceOwnershipOrPermission(r.Context(), p.TenantID, p.UserID, cid, targetID, PermUsersRead); err != nil {
		writeIAMError(w, r, err)
		return
	}

	u, err := h.users.GetUser(r.Context(), p.TenantID, targetID)
	if err != nil {
		writeIAMError(w, r, err)
		return
	}
	httptransport.WriteJSON(w, r, http.StatusOK, u, nil)
}

type updateUserRequest struct {
	FullName           *string    `json:"full_name" validate:"omitempty,min=2,max=150"`
	IsActive           *bool      `json:"is_active"`
	MustChangePassword *bool      `json:"must_change_password"`
	EmployeeID         *uuid.UUID `json:"employee_id"`
}

func (h *Handler) UpdateUser(w http.ResponseWriter, r *http.Request) {
	p, _ := PrincipalFromContext(r.Context())
	targetID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httptransport.WriteError(w, r, http.StatusBadRequest, "INVALID_ID", "User ID must be a valid UUID.", nil)
		return
	}

	var req updateUserRequest
	if details, err := h.validator.DecodeAndValidate(w, r, h.maxBodyBytes, &req); err != nil {
		httptransport.WriteError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", err.Error(), details)
		return
	}

	u, err := h.users.UpdateUser(r.Context(), UpdateUserInput{
		TenantID:           p.TenantID,
		ActorUserID:        p.UserID,
		TargetUserID:       targetID,
		FullName:           req.FullName,
		IsActive:           req.IsActive,
		MustChangePassword: req.MustChangePassword,
		EmployeeID:         req.EmployeeID,
		IPAddress:          clientIP(r.RemoteAddr),
		UserAgent:          r.UserAgent(),
	})
	if err != nil {
		writeIAMError(w, r, err)
		return
	}
	httptransport.WriteJSON(w, r, http.StatusOK, u, nil)
}

type assignRolesRequest struct {
	CompanyID *uuid.UUID  `json:"company_id"`
	RoleIDs   []uuid.UUID `json:"role_ids" validate:"required,min=1"`
	Replace   bool        `json:"replace"`
}

func (h *Handler) AssignUserRoles(w http.ResponseWriter, r *http.Request) {
	p, _ := PrincipalFromContext(r.Context())
	targetID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httptransport.WriteError(w, r, http.StatusBadRequest, "INVALID_ID", "User ID must be a valid UUID.", nil)
		return
	}

	var req assignRolesRequest
	if details, err := h.validator.DecodeAndValidate(w, r, h.maxBodyBytes, &req); err != nil {
		httptransport.WriteError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", err.Error(), details)
		return
	}

	// Company-level authorization: actor must be authorized for the target company.
	if req.CompanyID != nil && *req.CompanyID != uuid.Nil {
		if err := h.authz.RequireCompanyAccess(r.Context(), p.TenantID, p.UserID, *req.CompanyID); err != nil {
			writeIAMError(w, r, err)
			return
		}
	}

	assignments, err := h.users.AssignUserRoles(r.Context(), AssignUserRolesInput{
		TenantID:     p.TenantID,
		ActorUserID:  p.UserID,
		TargetUserID: targetID,
		CompanyID:    req.CompanyID,
		RoleIDs:      req.RoleIDs,
		Replace:      req.Replace,
		IPAddress:    clientIP(r.RemoteAddr),
		UserAgent:    r.UserAgent(),
	})
	if err != nil {
		writeIAMError(w, r, err)
		return
	}
	httptransport.WriteJSON(w, r, http.StatusOK, assignments, nil)
}

func (h *Handler) ListUserSessions(w http.ResponseWriter, r *http.Request) {
	p, _ := PrincipalFromContext(r.Context())
	cid, _ := CompanyIDFromContext(r.Context())
	targetID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httptransport.WriteError(w, r, http.StatusBadRequest, "INVALID_ID", "User ID must be a valid UUID.", nil)
		return
	}

	if err := h.authz.RequireResourceOwnershipOrPermission(r.Context(), p.TenantID, p.UserID, cid, targetID, PermSessionsRead); err != nil {
		writeIAMError(w, r, err)
		return
	}

	sessions, err := h.users.ListUserSessions(r.Context(), p.TenantID, targetID)
	if err != nil {
		writeIAMError(w, r, err)
		return
	}
	httptransport.WriteJSON(w, r, http.StatusOK, sessions, nil)
}

func (h *Handler) RevokeUserSession(w http.ResponseWriter, r *http.Request) {
	p, _ := PrincipalFromContext(r.Context())
	cid, _ := CompanyIDFromContext(r.Context())
	targetID, err := uuid.Parse(chi.URLParam(r, "id"))
	if err != nil {
		httptransport.WriteError(w, r, http.StatusBadRequest, "INVALID_ID", "User ID must be a valid UUID.", nil)
		return
	}
	sessionID, err := uuid.Parse(chi.URLParam(r, "session_id"))
	if err != nil {
		httptransport.WriteError(w, r, http.StatusBadRequest, "INVALID_ID", "Session ID must be a valid UUID.", nil)
		return
	}

	if err := h.authz.RequireResourceOwnershipOrPermission(r.Context(), p.TenantID, p.UserID, cid, targetID, PermUsersWrite); err != nil {
		writeIAMError(w, r, err)
		return
	}

	if err := h.users.RevokeSession(r.Context(), p.TenantID, p.UserID, targetID, sessionID, clientIP(r.RemoteAddr), r.UserAgent()); err != nil {
		writeIAMError(w, r, err)
		return
	}
	httptransport.WriteJSON(w, r, http.StatusOK, map[string]string{"status": "session_revoked"}, nil)
}

func (h *Handler) ListRoles(w http.ResponseWriter, r *http.Request) {
	p, _ := PrincipalFromContext(r.Context())
	roles, err := h.users.ListRoles(r.Context(), p.TenantID)
	if err != nil {
		writeIAMError(w, r, err)
		return
	}
	httptransport.WriteJSON(w, r, http.StatusOK, roles, nil)
}

type createRoleRequest struct {
	Code          string      `json:"code" validate:"required,min=2,max=64"`
	Name          string      `json:"name" validate:"required,min=2,max=120"`
	Description   string      `json:"description"`
	DataScope     string      `json:"data_scope" validate:"omitempty,oneof=self department branch company tenant"`
	PermissionIDs []uuid.UUID `json:"permission_ids"`
}

func (h *Handler) CreateRole(w http.ResponseWriter, r *http.Request) {
	p, _ := PrincipalFromContext(r.Context())
	var req createRoleRequest
	if details, err := h.validator.DecodeAndValidate(w, r, h.maxBodyBytes, &req); err != nil {
		httptransport.WriteError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", err.Error(), details)
		return
	}

	role, err := h.users.CreateRole(r.Context(), CreateRoleInput{
		TenantID:      p.TenantID,
		ActorUserID:   p.UserID,
		Code:          req.Code,
		Name:          req.Name,
		Description:   req.Description,
		DataScope:     req.DataScope,
		PermissionIDs: req.PermissionIDs,
		IPAddress:     clientIP(r.RemoteAddr),
		UserAgent:     r.UserAgent(),
	})
	if err != nil {
		writeIAMError(w, r, err)
		return
	}
	httptransport.WriteJSON(w, r, http.StatusCreated, role, nil)
}

func (h *Handler) ListPermissions(w http.ResponseWriter, r *http.Request) {
	module := r.URL.Query().Get("module")
	perms, err := h.users.ListPermissions(r.Context(), module)
	if err != nil {
		writeIAMError(w, r, err)
		return
	}
	httptransport.WriteJSON(w, r, http.StatusOK, perms, nil)
}

func writeIAMError(w http.ResponseWriter, r *http.Request, err error) {
	switch {
	case errors.Is(err, ErrInvalidCredentials):
		httptransport.WriteError(w, r, http.StatusUnauthorized, "INVALID_CREDENTIALS", err.Error(), nil)
	case errors.Is(err, ErrAccountInactive):
		httptransport.WriteError(w, r, http.StatusForbidden, "ACCOUNT_INACTIVE", err.Error(), nil)
	case errors.Is(err, ErrAccountLocked):
		httptransport.WriteError(w, r, http.StatusLocked, "ACCOUNT_LOCKED", err.Error(), nil)
	case errors.Is(err, ErrLoginRateLimited):
		httptransport.WriteError(w, r, http.StatusTooManyRequests, "LOGIN_RATE_LIMITED", err.Error(), nil)
	case errors.Is(err, ErrTokenReused):
		httptransport.WriteError(w, r, http.StatusUnauthorized, "REFRESH_TOKEN_REUSED", err.Error(), nil)
	case errors.Is(err, ErrTokenInvalid):
		httptransport.WriteError(w, r, http.StatusUnauthorized, "INVALID_TOKEN", err.Error(), nil)
	case errors.Is(err, ErrCompanyUnauthorized):
		httptransport.WriteError(w, r, http.StatusForbidden, "COMPANY_UNAUTHORIZED", err.Error(), nil)
	case errors.Is(err, ErrForbidden):
		httptransport.WriteError(w, r, http.StatusForbidden, "FORBIDDEN", err.Error(), nil)
	case errors.Is(err, ErrNotFound):
		httptransport.WriteError(w, r, http.StatusNotFound, "NOT_FOUND", err.Error(), nil)
	case errors.Is(err, ErrConflict):
		httptransport.WriteError(w, r, http.StatusConflict, "CONFLICT", err.Error(), nil)
	case errors.Is(err, ErrValidation):
		httptransport.WriteError(w, r, http.StatusBadRequest, "VALIDATION_ERROR", err.Error(), nil)
	default:
		httptransport.WriteError(w, r, http.StatusInternalServerError, "INTERNAL_ERROR", "An internal error occurred.", nil)
	}
}

func clientIP(remoteAddr string) string {
	host, _, err := net.SplitHostPort(remoteAddr)
	if err != nil {
		return remoteAddr
	}
	return host
}
