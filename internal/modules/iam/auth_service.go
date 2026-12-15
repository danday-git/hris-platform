package iam

import (
	"context"
	"errors"
	"fmt"
	"net/netip"
	"strings"
	"time"

	"github.com/danday-git/hris-platform/internal/config"
	dbgen "github.com/danday-git/hris-platform/internal/db/gen"
	"github.com/danday-git/hris-platform/internal/infrastructure/database"
	"github.com/danday-git/hris-platform/internal/infrastructure/email"
	"github.com/danday-git/hris-platform/internal/modules/iam/security"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

// AuthService handles authentication, JWT issuance, refresh token rotation + reuse detection,
// password reset, and session management.
type AuthService struct {
	pg           *database.Postgres
	cfg          config.AuthConfig
	tokens       *security.TokenManager
	guard        *security.LoginGuard
	audit        *security.AuditLogger
	authz        *AuthzService
	emailSvc     email.Service
	argon2Params security.Argon2Params
}

func NewAuthService(
	pg *database.Postgres,
	cfg config.AuthConfig,
	tokens *security.TokenManager,
	guard *security.LoginGuard,
	audit *security.AuditLogger,
	authz *AuthzService,
	emailSvc email.Service,
) *AuthService {
	return &AuthService{
		pg:           pg,
		cfg:          cfg,
		tokens:       tokens,
		guard:        guard,
		audit:        audit,
		authz:        authz,
		emailSvc:     emailSvc,
		argon2Params: security.DefaultArgon2Params(),
	}
}

// SetArgon2Params overrides Argon2id cost parameters (used in fast unit/integration tests).
func (s *AuthService) SetArgon2Params(p security.Argon2Params) {
	s.argon2Params = p
}

type LoginInput struct {
	TenantSlug  string
	Email       string
	Password    string
	DeviceLabel string
	IPAddress   string
	UserAgent   string
}

type TokenPair struct {
	AccessToken      string    `json:"access_token"`
	RefreshToken     string    `json:"refresh_token"`
	TokenType        string    `json:"token_type"`
	ExpiresAt        time.Time `json:"expires_at"`
	RefreshExpiresAt time.Time `json:"refresh_expires_at"`
	SessionID        uuid.UUID `json:"session_id"`
}

type MeResponse struct {
	ID                 uuid.UUID        `json:"id"`
	TenantID           uuid.UUID        `json:"tenant_id"`
	Email              string           `json:"email"`
	FullName           string           `json:"full_name"`
	IsActive           bool             `json:"is_active"`
	MustChangePassword bool             `json:"must_change_password"`
	Employee           *LinkedEmployee  `json:"employee,omitempty"`
	Roles              []RoleAssignment `json:"roles"`
	CompanyIDs         []uuid.UUID      `json:"company_ids"`
	Permissions        []string         `json:"permissions"`
	CompanyPermissions []string         `json:"company_permissions"`
}

type LinkedEmployee struct {
	CompanyName    string    `json:"company_name"`
	ID             uuid.UUID `json:"id"`
	CompanyID      uuid.UUID `json:"company_id"`
	EmployeeNumber string    `json:"employee_number"`
	FirstName      string    `json:"first_name"`
	LastName       string    `json:"last_name"`
}

type RoleAssignment struct {
	ID        uuid.UUID  `json:"id"`
	RoleID    uuid.UUID  `json:"role_id"`
	RoleCode  string     `json:"role_code"`
	RoleName  string     `json:"role_name"`
	DataScope string     `json:"data_scope"`
	CompanyID *uuid.UUID `json:"company_id,omitempty"`
}

// Login authenticates a user with Argon2id, enforces IP rate limiting and account lockout,
// creates a tracked session, and issues an access + refresh token pair.
func (s *AuthService) Login(ctx context.Context, in LoginInput) (*TokenPair, error) {
	if !s.guard.CheckLoginRateLimit(ctx, in.IPAddress) {
		return nil, ErrLoginRateLimited
	}

	accountKey := security.AccountKey(in.TenantSlug, in.Email)
	if locked, _ := s.guard.IsAccountLocked(ctx, accountKey); locked {
		return nil, ErrAccountLocked
	}

	user, err := s.lookupUserForLogin(ctx, in.TenantSlug, in.Email)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			s.guard.RecordLoginFailure(ctx, accountKey)
			return nil, ErrInvalidCredentials
		}
		return nil, fmt.Errorf("lookup user: %w", err)
	}

	if !user.IsActive {
		s.audit.Record(ctx, nil, security.AuditEvent{
			TenantID:      user.TenantID,
			ActorUserID:   &user.ID,
			Action:        "auth.login.inactive_blocked",
			EntityType:    "user",
			EntityID:      &user.ID,
			ChangedFields: map[string]any{"email": user.Email},
			IPAddress:     in.IPAddress,
			UserAgent:     in.UserAgent,
		})
		return nil, ErrAccountInactive
	}

	ok, err := security.VerifyPassword(in.Password, user.PasswordHash)
	if err != nil || !ok {
		lockedNow := s.guard.RecordLoginFailure(ctx, accountKey)
		action := "auth.login.failed"
		if lockedNow {
			action = "auth.account.locked"
		}
		s.audit.Record(ctx, nil, security.AuditEvent{
			TenantID:      user.TenantID,
			ActorUserID:   &user.ID,
			Action:        action,
			EntityType:    "user",
			EntityID:      &user.ID,
			ChangedFields: map[string]any{"email": user.Email, "locked": lockedNow},
			IPAddress:     in.IPAddress,
			UserAgent:     in.UserAgent,
		})
		if lockedNow {
			return nil, ErrAccountLocked
		}
		return nil, ErrInvalidCredentials
	}

	s.guard.ClearLoginFailures(ctx, accountKey)

	var pair *TokenPair
	err = s.pg.Tx.WithinTransaction(ctx, func(txCtx context.Context, q *dbgen.Queries) error {
		sessionExp := time.Now().UTC().Add(s.cfg.SessionTTL)
		refreshExp := time.Now().UTC().Add(s.cfg.RefreshTokenTTL)

		sess, err := q.CreateUserSession(txCtx, dbgen.CreateUserSessionParams{
			TenantID:    user.TenantID,
			UserID:      user.ID,
			DeviceLabel: pgtype.Text{String: in.DeviceLabel, Valid: in.DeviceLabel != ""},
			IpAddress:   parseIPPtr(in.IPAddress),
			UserAgent:   pgtype.Text{String: in.UserAgent, Valid: in.UserAgent != ""},
			ExpiresAt:   sessionExp,
		})
		if err != nil {
			return fmt.Errorf("create user session: %w", err)
		}

		plainRefresh, refreshHash, err := security.GenerateOpaqueToken()
		if err != nil {
			return err
		}
		familyID := uuid.New()
		if _, err := q.CreateRefreshToken(txCtx, dbgen.CreateRefreshTokenParams{
			TenantID:  user.TenantID,
			UserID:    user.ID,
			SessionID: uuid.NullUUID{UUID: sess.ID, Valid: true},
			TokenHash: refreshHash,
			FamilyID:  familyID,
			ExpiresAt: refreshExp,
			UserAgent: pgtype.Text{String: in.UserAgent, Valid: in.UserAgent != ""},
			IpAddress: parseIPPtr(in.IPAddress),
		}); err != nil {
			return fmt.Errorf("create refresh token: %w", err)
		}

		if err := q.UpdateUserLastLogin(txCtx, dbgen.UpdateUserLastLoginParams{
			ID:       user.ID,
			TenantID: user.TenantID,
		}); err != nil {
			return fmt.Errorf("update last login: %w", err)
		}

		accessToken, accessExp, err := s.mintAccessToken(txCtx, q, user.TenantID, user.ID, sess.ID, user.Email)
		if err != nil {
			return err
		}

		s.audit.Record(txCtx, q, security.AuditEvent{
			TenantID:      user.TenantID,
			ActorUserID:   &user.ID,
			Action:        "auth.login.success",
			EntityType:    "user_session",
			EntityID:      &sess.ID,
			ChangedFields: map[string]any{"session_id": sess.ID.String()},
			IPAddress:     in.IPAddress,
			UserAgent:     in.UserAgent,
		})

		pair = &TokenPair{
			AccessToken:      accessToken,
			RefreshToken:     plainRefresh,
			TokenType:        "Bearer",
			ExpiresAt:        accessExp,
			RefreshExpiresAt: refreshExp,
			SessionID:        sess.ID,
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return pair, nil
}

type RefreshInput struct {
	RefreshToken string
	IPAddress    string
	UserAgent    string
}

// Refresh rotates a refresh token using SELECT ... FOR UPDATE.
// If a revoked or already-rotated refresh token is presented (reuse attack), the entire token
// family and session are immediately revoked and committed before returning ErrTokenReused.
func (s *AuthService) Refresh(ctx context.Context, in RefreshInput) (*TokenPair, error) {
	if strings.TrimSpace(in.RefreshToken) == "" {
		return nil, ErrTokenInvalid
	}
	hash := security.HashToken(in.RefreshToken)

	var (
		pair    *TokenPair
		authErr error
	)

	txErr := s.pg.Tx.WithinTransaction(ctx, func(txCtx context.Context, q *dbgen.Queries) error {
		tok, err := q.GetRefreshTokenByHashForUpdate(txCtx, hash)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				authErr = ErrTokenInvalid
				return nil
			}
			return fmt.Errorf("get refresh token: %w", err)
		}

		// Reuse detection: token was already revoked or rotated.
		if tok.RevokedAt.Valid || tok.ReplacedByID.Valid {
			_ = q.RevokeRefreshTokenFamily(txCtx, tok.FamilyID)
			if tok.SessionID.Valid {
				_ = q.RevokeUserSession(txCtx, dbgen.RevokeUserSessionParams{
					ID:       tok.SessionID.UUID,
					UserID:   tok.UserID,
					TenantID: tok.TenantID,
				})
			}
			s.audit.Record(txCtx, q, security.AuditEvent{
				TenantID:      tok.TenantID,
				ActorUserID:   &tok.UserID,
				Action:        "auth.refresh.reuse_detected",
				EntityType:    "refresh_token",
				EntityID:      &tok.ID,
				ChangedFields: map[string]any{"family_id": tok.FamilyID.String()},
				IPAddress:     in.IPAddress,
				UserAgent:     in.UserAgent,
			})
			authErr = ErrTokenReused
			return nil // commit family revocation!
		}

		if time.Now().UTC().After(tok.ExpiresAt) {
			authErr = ErrTokenInvalid
			return nil
		}

		// Validate session is active and not expired.
		var sessionID uuid.UUID
		if tok.SessionID.Valid {
			sess, err := q.GetUserSessionByID(txCtx, dbgen.GetUserSessionByIDParams{
				ID:       tok.SessionID.UUID,
				TenantID: tok.TenantID,
			})
			if err != nil || sess.RevokedAt.Valid || time.Now().UTC().After(sess.ExpiresAt) {
				authErr = ErrTokenInvalid
				return nil
			}
			sessionID = sess.ID
		}

		user, err := q.GetUserByID(txCtx, dbgen.GetUserByIDParams{
			ID:       tok.UserID,
			TenantID: tok.TenantID,
		})
		if err != nil {
			authErr = ErrTokenInvalid
			return nil
		}
		if !user.IsActive {
			_ = q.RevokeRefreshTokenFamily(txCtx, tok.FamilyID)
			authErr = ErrAccountInactive
			return nil
		}

		plainNext, hashNext, err := security.GenerateOpaqueToken()
		if err != nil {
			return err
		}
		refreshExp := time.Now().UTC().Add(s.cfg.RefreshTokenTTL)
		nextRow, err := q.CreateRefreshToken(txCtx, dbgen.CreateRefreshTokenParams{
			TenantID:  tok.TenantID,
			UserID:    tok.UserID,
			SessionID: tok.SessionID,
			TokenHash: hashNext,
			FamilyID:  tok.FamilyID,
			ExpiresAt: refreshExp,
			UserAgent: pgtype.Text{String: in.UserAgent, Valid: in.UserAgent != ""},
			IpAddress: parseIPPtr(in.IPAddress),
		})
		if err != nil {
			return fmt.Errorf("create rotated refresh token: %w", err)
		}

		if err := q.MarkRefreshTokenReplaced(txCtx, dbgen.MarkRefreshTokenReplacedParams{
			ID:           tok.ID,
			ReplacedByID: uuid.NullUUID{UUID: nextRow.ID, Valid: true},
		}); err != nil {
			return fmt.Errorf("mark refresh token replaced: %w", err)
		}

		if sessionID != uuid.Nil {
			_ = q.TouchUserSession(txCtx, sessionID)
		}

		accessToken, accessExp, err := s.mintAccessToken(txCtx, q, user.TenantID, user.ID, sessionID, user.Email)
		if err != nil {
			return err
		}

		s.audit.Record(txCtx, q, security.AuditEvent{
			TenantID:      user.TenantID,
			ActorUserID:   &user.ID,
			Action:        "auth.refresh.rotated",
			EntityType:    "refresh_token",
			EntityID:      &nextRow.ID,
			ChangedFields: map[string]any{"family_id": tok.FamilyID.String()},
			IPAddress:     in.IPAddress,
			UserAgent:     in.UserAgent,
		})

		pair = &TokenPair{
			AccessToken:      accessToken,
			RefreshToken:     plainNext,
			TokenType:        "Bearer",
			ExpiresAt:        accessExp,
			RefreshExpiresAt: refreshExp,
			SessionID:        sessionID,
		}
		return nil
	})
	if txErr != nil {
		return nil, txErr
	}
	if authErr != nil {
		return nil, authErr
	}
	return pair, nil
}

type LogoutInput struct {
	TenantID     uuid.UUID
	UserID       uuid.UUID
	SessionID    uuid.UUID
	RefreshToken string
	AllSessions  bool
	IPAddress    string
	UserAgent    string
}

// Logout revokes the current session and its refresh tokens (or all sessions if AllSessions=true).
func (s *AuthService) Logout(ctx context.Context, in LogoutInput) error {
	return s.pg.Tx.WithinTransaction(ctx, func(txCtx context.Context, q *dbgen.Queries) error {
		if in.AllSessions {
			if err := q.RevokeAllUserRefreshTokens(txCtx, dbgen.RevokeAllUserRefreshTokensParams{
				UserID:   in.UserID,
				TenantID: in.TenantID,
			}); err != nil {
				return err
			}
			if err := q.RevokeAllUserSessions(txCtx, dbgen.RevokeAllUserSessionsParams{
				UserID:   in.UserID,
				TenantID: in.TenantID,
			}); err != nil {
				return err
			}
		} else {
			if in.SessionID != uuid.Nil {
				_ = q.RevokeRefreshTokensBySession(txCtx, uuid.NullUUID{UUID: in.SessionID, Valid: true})
				_ = q.RevokeUserSession(txCtx, dbgen.RevokeUserSessionParams{
					ID:       in.SessionID,
					UserID:   in.UserID,
					TenantID: in.TenantID,
				})
			}
			if strings.TrimSpace(in.RefreshToken) != "" {
				if tok, err := q.GetRefreshTokenByHashForUpdate(txCtx, security.HashToken(in.RefreshToken)); err == nil && tok.UserID == in.UserID {
					_ = q.RevokeRefreshTokenFamily(txCtx, tok.FamilyID)
				}
			}
		}

		s.audit.Record(txCtx, q, security.AuditEvent{
			TenantID:      in.TenantID,
			ActorUserID:   &in.UserID,
			Action:        "auth.logout",
			EntityType:    "user_session",
			EntityID:      &in.SessionID,
			ChangedFields: map[string]any{"all_sessions": in.AllSessions},
			IPAddress:     in.IPAddress,
			UserAgent:     in.UserAgent,
		})
		return nil
	})
}

type ForgotPasswordInput struct {
	TenantSlug string
	Email      string
	IPAddress  string
	UserAgent  string
}

// ForgotPassword creates a single-use password reset token and dispatches it via email.Service.
// Never reveals whether an email exists to callers.
func (s *AuthService) ForgotPassword(ctx context.Context, in ForgotPasswordInput) error {
	user, err := s.lookupUserForLogin(ctx, in.TenantSlug, in.Email)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil // silent success prevents account enumeration
		}
		return err
	}
	if !user.IsActive {
		return nil
	}

	plainToken, tokenHash, err := security.GenerateOpaqueToken()
	if err != nil {
		return err
	}
	expiresAt := time.Now().UTC().Add(s.cfg.PasswordResetTTL)

	err = s.pg.Tx.WithinTransaction(ctx, func(txCtx context.Context, q *dbgen.Queries) error {
		if err := q.InvalidateUnusedPasswordResetTokens(txCtx, dbgen.InvalidateUnusedPasswordResetTokensParams{
			UserID:   user.ID,
			TenantID: user.TenantID,
		}); err != nil {
			return err
		}
		row, err := q.CreatePasswordResetToken(txCtx, dbgen.CreatePasswordResetTokenParams{
			TenantID:  user.TenantID,
			UserID:    user.ID,
			TokenHash: tokenHash,
			ExpiresAt: expiresAt,
		})
		if err != nil {
			return err
		}
		s.audit.Record(txCtx, q, security.AuditEvent{
			TenantID:      user.TenantID,
			ActorUserID:   &user.ID,
			Action:        "auth.password_reset.requested",
			EntityType:    "password_reset_token",
			EntityID:      &row.ID,
			ChangedFields: map[string]any{"expires_at": expiresAt.Format(time.RFC3339)},
			IPAddress:     in.IPAddress,
			UserAgent:     in.UserAgent,
		})
		return nil
	})
	if err != nil {
		return err
	}

	if s.emailSvc != nil {
		_ = s.emailSvc.Send(ctx, email.Message{
			To:       []string{user.Email},
			Subject:  "Rukuno Password Reset",
			TextBody: fmt.Sprintf("Use this single-use token to reset your Rukuno password (valid until %s): %s", expiresAt.Format(time.RFC3339), plainToken),
		})
	}
	return nil
}

type ResetPasswordInput struct {
	Token       string
	NewPassword string
	IPAddress   string
	UserAgent   string
}

// ResetPassword validates a single-use reset token, updates the Argon2id hash, and revokes all active sessions.
func (s *AuthService) ResetPassword(ctx context.Context, in ResetPasswordInput) error {
	if len(in.NewPassword) < s.cfg.PasswordMinLength {
		return fmt.Errorf("%w: password must be at least %d characters", ErrValidation, s.cfg.PasswordMinLength)
	}
	if strings.TrimSpace(in.Token) == "" {
		return ErrTokenInvalid
	}

	newHash, err := security.HashPassword(in.NewPassword, s.argon2Params)
	if err != nil {
		return fmt.Errorf("hash password: %w", err)
	}

	var resetErr error
	var resetUserEmail string
	txErr := s.pg.Tx.WithinTransaction(ctx, func(txCtx context.Context, q *dbgen.Queries) error {
		row, err := q.GetPasswordResetTokenByHashForUpdate(txCtx, security.HashToken(in.Token))
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				resetErr = ErrTokenInvalid
				return nil
			}
			return err
		}
		if row.UsedAt.Valid || time.Now().UTC().After(row.ExpiresAt) {
			resetErr = ErrTokenInvalid
			return nil
		}

		user, err := q.GetUserByID(txCtx, dbgen.GetUserByIDParams{
			ID:       row.UserID,
			TenantID: row.TenantID,
		})
		if err != nil || !user.IsActive {
			resetErr = ErrAccountInactive
			return nil
		}
		resetUserEmail = user.Email

		if err := q.UpdateUserPassword(txCtx, dbgen.UpdateUserPasswordParams{
			ID:           user.ID,
			TenantID:     user.TenantID,
			PasswordHash: newHash,
		}); err != nil {
			return err
		}
		if err := q.MarkPasswordResetTokenUsed(txCtx, row.ID); err != nil {
			return err
		}
		if err := q.RevokeAllUserRefreshTokens(txCtx, dbgen.RevokeAllUserRefreshTokensParams{
			UserID:   user.ID,
			TenantID: user.TenantID,
		}); err != nil {
			return err
		}
		if err := q.RevokeAllUserSessions(txCtx, dbgen.RevokeAllUserSessionsParams{
			UserID:   user.ID,
			TenantID: user.TenantID,
		}); err != nil {
			return err
		}

		s.audit.Record(txCtx, q, security.AuditEvent{
			TenantID:      user.TenantID,
			ActorUserID:   &user.ID,
			Action:        "auth.password_reset.completed",
			EntityType:    "user",
			EntityID:      &user.ID,
			ChangedFields: map[string]any{"sessions_revoked": true},
			IPAddress:     in.IPAddress,
			UserAgent:     in.UserAgent,
		})
		return nil
	})
	if txErr != nil {
		return txErr
	}
	if resetErr != nil {
		return resetErr
	}
	if resetUserEmail != "" {
		s.guard.ClearLoginFailures(ctx, security.AccountKey("", resetUserEmail))
	}
	return nil
}

// Me returns the authenticated user's profile, roles, authorized companies, and effective permissions.
func (s *AuthService) Me(ctx context.Context, tenantID, userID uuid.UUID, companyID *uuid.UUID) (*MeResponse, error) {
	user, err := s.pg.Queries.GetUserByID(ctx, dbgen.GetUserByIDParams{
		ID:       userID,
		TenantID: tenantID,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}

	roleRows, err := s.pg.Queries.ListUserRoleAssignments(ctx, dbgen.ListUserRoleAssignmentsParams{
		UserID:   userID,
		TenantID: tenantID,
	})
	if err != nil {
		return nil, err
	}
	roles := make([]RoleAssignment, 0, len(roleRows))
	for _, r := range roleRows {
		ra := RoleAssignment{
			ID:        r.ID,
			RoleID:    r.RoleID,
			RoleCode:  r.RoleCode,
			RoleName:  r.RoleName,
			DataScope: r.DataScope,
		}
		if r.CompanyID.Valid {
			cid := r.CompanyID.UUID
			ra.CompanyID = &cid
		}
		roles = append(roles, ra)
	}

	companyIDs, err := s.authz.AuthorizedCompanies(ctx, tenantID, userID)
	if err != nil {
		return nil, err
	}
	perms, err := s.authz.EffectivePermissions(ctx, tenantID, userID, companyID)
	if err != nil {
		return nil, err
	}

	wide := dbgen.ListUserPermissionsForScopeParams{TenantID: tenantID, UserID: userID, WideOnly: true}
	if companyID != nil {
		wide.CompanyID = uuid.NullUUID{UUID: *companyID, Valid: true}
	}
	companyPerms, err := s.pg.Queries.ListUserPermissionsForScope(ctx, wide)
	if err != nil {
		return nil, err
	}
	var linkedEmp *LinkedEmployee
	if emp, err := s.pg.Queries.GetLinkedEmployeeByUserID(ctx, dbgen.GetLinkedEmployeeByUserIDParams{
		CompanyID: wide.CompanyID,
		UserID:    uuid.NullUUID{UUID: userID, Valid: true},
		TenantID:  tenantID,
	}); err == nil {
		linkedEmp = &LinkedEmployee{
			CompanyName:    emp.CompanyName,
			ID:             emp.ID,
			CompanyID:      emp.CompanyID,
			EmployeeNumber: emp.EmployeeNumber,
			FirstName:      emp.FirstName,
			LastName:       emp.LastName,
		}
	}

	return &MeResponse{
		ID:                 user.ID,
		TenantID:           user.TenantID,
		Email:              user.Email,
		FullName:           user.FullName,
		IsActive:           user.IsActive,
		MustChangePassword: user.MustChangePassword,
		Employee:           linkedEmp,
		Roles:              roles,
		CompanyIDs:         companyIDs,
		Permissions:        perms,
		CompanyPermissions: append([]string{}, companyPerms...),
	}, nil
}

// ValidateSessionActive verifies a session from a JWT is still active and not revoked/expired.
func (s *AuthService) ValidateSessionActive(ctx context.Context, tenantID, sessionID uuid.UUID) error {
	if sessionID == uuid.Nil {
		return ErrTokenInvalid
	}
	sess, err := s.pg.Queries.GetUserSessionByID(ctx, dbgen.GetUserSessionByIDParams{
		ID:       sessionID,
		TenantID: tenantID,
	})
	if err != nil || sess.RevokedAt.Valid || time.Now().UTC().After(sess.ExpiresAt) {
		return ErrTokenInvalid
	}
	return nil
}

func (s *AuthService) lookupUserForLogin(ctx context.Context, tenantSlug, emailAddr string) (dbgen.GetUserByEmailGlobalRow, error) {
	if strings.TrimSpace(tenantSlug) != "" {
		tenant, err := s.pg.Queries.GetTenantBySlug(ctx, tenantSlug)
		if err != nil {
			return dbgen.GetUserByEmailGlobalRow{}, err
		}
		if !tenant.IsActive {
			return dbgen.GetUserByEmailGlobalRow{}, ErrAccountInactive
		}
		u, err := s.pg.Queries.GetUserByEmail(ctx, dbgen.GetUserByEmailParams{
			TenantID: tenant.ID,
			Lower:    emailAddr,
		})
		if err != nil {
			return dbgen.GetUserByEmailGlobalRow{}, err
		}
		return dbgen.GetUserByEmailGlobalRow{
			ID:                 u.ID,
			TenantID:           u.TenantID,
			Email:              u.Email,
			PasswordHash:       u.PasswordHash,
			FullName:           u.FullName,
			IsActive:           u.IsActive,
			MustChangePassword: u.MustChangePassword,
		}, nil
	}
	return s.pg.Queries.GetUserByEmailGlobal(ctx, emailAddr)
}

func (s *AuthService) mintAccessToken(ctx context.Context, q *dbgen.Queries, tenantID, userID, sessionID uuid.UUID, emailAddr string) (string, time.Time, error) {
	roleRows, err := q.ListUserRoleAssignments(ctx, dbgen.ListUserRoleAssignmentsParams{
		UserID:   userID,
		TenantID: tenantID,
	})
	if err != nil {
		return "", time.Time{}, err
	}
	roleCodes := make([]string, 0, len(roleRows))
	seen := make(map[string]struct{}, len(roleRows))
	for _, r := range roleRows {
		if _, ok := seen[r.RoleCode]; !ok {
			seen[r.RoleCode] = struct{}{}
			roleCodes = append(roleCodes, r.RoleCode)
		}
	}

	companyIDs, err := q.ListAuthorizedCompanyIDsForUser(ctx, dbgen.ListAuthorizedCompanyIDsForUserParams{
		UserID:   userID,
		TenantID: tenantID,
	})
	if err != nil {
		return "", time.Time{}, err
	}

	var empID *uuid.UUID
	if emp, err := q.GetLinkedEmployeeByUserID(ctx, dbgen.GetLinkedEmployeeByUserIDParams{
		UserID:   uuid.NullUUID{UUID: userID, Valid: true},
		TenantID: tenantID,
	}); err == nil {
		id := emp.ID
		empID = &id
	}

	return s.tokens.IssueAccessToken(security.AccessClaims{
		UserID:     userID,
		TenantID:   tenantID,
		SessionID:  sessionID,
		EmployeeID: empID,
		Email:      emailAddr,
		Roles:      roleCodes,
		CompanyIDs: companyIDs,
	})
}

func parseIPPtr(raw string) *netip.Addr {
	if raw == "" {
		return nil
	}
	if addr, err := netip.ParseAddr(raw); err == nil {
		return &addr
	}
	return nil
}
