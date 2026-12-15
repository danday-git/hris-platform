package iam

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/danday-git/hris-platform/internal/config"
	dbgen "github.com/danday-git/hris-platform/internal/db/gen"
	"github.com/danday-git/hris-platform/internal/infrastructure/database"
	"github.com/danday-git/hris-platform/internal/modules/iam/security"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgtype"
)

// UserService handles user lifecycle, role assignment, employee linking, sessions, roles, and permissions.
type UserService struct {
	pg           *database.Postgres
	cfg          config.AuthConfig
	audit        *security.AuditLogger
	argon2Params security.Argon2Params
}

func NewUserService(pg *database.Postgres, cfg config.AuthConfig, audit *security.AuditLogger) *UserService {
	return &UserService{
		pg:           pg,
		cfg:          cfg,
		audit:        audit,
		argon2Params: security.DefaultArgon2Params(),
	}
}

func (s *UserService) SetArgon2Params(p security.Argon2Params) {
	s.argon2Params = p
}

type UserView struct {
	ID                 uuid.UUID        `json:"id"`
	TenantID           uuid.UUID        `json:"tenant_id"`
	Email              string           `json:"email"`
	FullName           string           `json:"full_name"`
	IsActive           bool             `json:"is_active"`
	MustChangePassword bool             `json:"must_change_password"`
	LastLoginAt        *time.Time       `json:"last_login_at,omitempty"`
	CreatedAt          time.Time        `json:"created_at"`
	UpdatedAt          time.Time        `json:"updated_at"`
	Employee           *LinkedEmployee  `json:"employee,omitempty"`
	Roles              []RoleAssignment `json:"roles,omitempty"`
}

type SessionView struct {
	ID          uuid.UUID  `json:"id"`
	DeviceLabel string     `json:"device_label,omitempty"`
	IPAddress   string     `json:"ip_address,omitempty"`
	UserAgent   string     `json:"user_agent,omitempty"`
	LastSeenAt  time.Time  `json:"last_seen_at"`
	ExpiresAt   time.Time  `json:"expires_at"`
	RevokedAt   *time.Time `json:"revoked_at,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`
}

type CreateUserInput struct {
	TenantID           uuid.UUID
	ActorUserID        uuid.UUID
	Email              string
	Password           string
	FullName           string
	IsActive           bool
	MustChangePassword bool
	EmployeeID         *uuid.UUID
	IPAddress          string
	UserAgent          string
}

func (s *UserService) ListUsers(ctx context.Context, tenantID uuid.UUID, isActive *bool, search string, limit, offset int32) ([]UserView, int64, error) {
	var activeParam pgtype.Bool
	if isActive != nil {
		activeParam = pgtype.Bool{Bool: *isActive, Valid: true}
	}
	var searchParam pgtype.Text
	if strings.TrimSpace(search) != "" {
		searchParam = pgtype.Text{String: strings.TrimSpace(search), Valid: true}
	}

	rows, err := s.pg.Queries.ListUsersByTenant(ctx, dbgen.ListUsersByTenantParams{
		TenantID: tenantID,
		Limit:    limit,
		Offset:   offset,
		IsActive: activeParam,
		Search:   searchParam,
	})
	if err != nil {
		return nil, 0, err
	}
	total, err := s.pg.Queries.CountUsersByTenant(ctx, dbgen.CountUsersByTenantParams{
		TenantID: tenantID,
		IsActive: activeParam,
		Search:   searchParam,
	})
	if err != nil {
		return nil, 0, err
	}

	out := make([]UserView, 0, len(rows))
	for _, r := range rows {
		out = append(out, toUserView(r.ID, r.TenantID, r.Email, r.FullName, r.IsActive, r.MustChangePassword, r.LastLoginAt, r.CreatedAt, r.UpdatedAt))
	}
	return out, total, nil
}

func (s *UserService) CreateUser(ctx context.Context, in CreateUserInput) (*UserView, error) {
	if len(in.Password) < s.cfg.PasswordMinLength {
		return nil, fmt.Errorf("%w: password must be at least %d characters", ErrValidation, s.cfg.PasswordMinLength)
	}
	hash, err := security.HashPassword(in.Password, s.argon2Params)
	if err != nil {
		return nil, fmt.Errorf("hash password: %w", err)
	}

	var out *UserView
	err = s.pg.Tx.WithinTransaction(ctx, func(txCtx context.Context, q *dbgen.Queries) error {
		row, err := q.CreateUser(txCtx, dbgen.CreateUserParams{
			TenantID:           in.TenantID,
			Lower:              in.Email,
			PasswordHash:       hash,
			FullName:           in.FullName,
			IsActive:           in.IsActive,
			MustChangePassword: in.MustChangePassword,
			CreatedBy:          uuid.NullUUID{UUID: in.ActorUserID, Valid: in.ActorUserID != uuid.Nil},
		})
		if err != nil {
			if isUniqueViolation(err) {
				return ErrConflict
			}
			return err
		}

		if in.EmployeeID != nil && *in.EmployeeID != uuid.Nil {
			if _, err := q.LinkUserToEmployee(txCtx, dbgen.LinkUserToEmployeeParams{
				ID:        *in.EmployeeID,
				TenantID:  in.TenantID,
				UserID:    uuid.NullUUID{UUID: row.ID, Valid: true},
				UpdatedBy: uuid.NullUUID{UUID: in.ActorUserID, Valid: in.ActorUserID != uuid.Nil},
			}); err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					return ErrNotFound
				}
				return err
			}
		}

		s.audit.Record(txCtx, q, security.AuditEvent{
			TenantID:      in.TenantID,
			ActorUserID:   &in.ActorUserID,
			Action:        "iam.user.created",
			EntityType:    "user",
			EntityID:      &row.ID,
			ChangedFields: map[string]any{"email": row.Email, "is_active": row.IsActive},
			IPAddress:     in.IPAddress,
			UserAgent:     in.UserAgent,
		})

		v := toUserView(row.ID, row.TenantID, row.Email, row.FullName, row.IsActive, row.MustChangePassword, row.LastLoginAt, row.CreatedAt, row.UpdatedAt)
		out = &v
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (s *UserService) GetUser(ctx context.Context, tenantID, userID uuid.UUID) (*UserView, error) {
	u, err := s.pg.Queries.GetUserByID(ctx, dbgen.GetUserByIDParams{
		ID:       userID,
		TenantID: tenantID,
	})
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, ErrNotFound
		}
		return nil, err
	}

	v := toUserView(u.ID, u.TenantID, u.Email, u.FullName, u.IsActive, u.MustChangePassword, u.LastLoginAt, u.CreatedAt, u.UpdatedAt)

	roleRows, err := s.pg.Queries.ListUserRoleAssignments(ctx, dbgen.ListUserRoleAssignmentsParams{
		UserID:   userID,
		TenantID: tenantID,
	})
	if err == nil {
		v.Roles = make([]RoleAssignment, 0, len(roleRows))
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
			v.Roles = append(v.Roles, ra)
		}
	}

	if emp, err := s.pg.Queries.GetLinkedEmployeeByUserID(ctx, dbgen.GetLinkedEmployeeByUserIDParams{
		UserID:   uuid.NullUUID{UUID: userID, Valid: true},
		TenantID: tenantID,
	}); err == nil {
		v.Employee = &LinkedEmployee{
			CompanyName:    emp.CompanyName,
			ID:             emp.ID,
			CompanyID:      emp.CompanyID,
			EmployeeNumber: emp.EmployeeNumber,
			FirstName:      emp.FirstName,
			LastName:       emp.LastName,
		}
	}

	return &v, nil
}

type UpdateUserInput struct {
	TenantID           uuid.UUID
	ActorUserID        uuid.UUID
	TargetUserID       uuid.UUID
	FullName           *string
	IsActive           *bool
	MustChangePassword *bool
	EmployeeID         *uuid.UUID
	IPAddress          string
	UserAgent          string
}

// UpdateUser updates user profile, activates/deactivates the account, or links an employee.
// Deactivating a user immediately revokes all active sessions and refresh tokens.
func (s *UserService) UpdateUser(ctx context.Context, in UpdateUserInput) (*UserView, error) {
	var out *UserView
	err := s.pg.Tx.WithinTransaction(ctx, func(txCtx context.Context, q *dbgen.Queries) error {
		params := dbgen.UpdateUserParams{
			ID:        in.TargetUserID,
			TenantID:  in.TenantID,
			UpdatedBy: uuid.NullUUID{UUID: in.ActorUserID, Valid: in.ActorUserID != uuid.Nil},
		}
		changes := map[string]any{}
		if in.FullName != nil {
			params.FullName = pgtype.Text{String: *in.FullName, Valid: true}
			changes["full_name"] = *in.FullName
		}
		if in.IsActive != nil {
			params.IsActive = pgtype.Bool{Bool: *in.IsActive, Valid: true}
			changes["is_active"] = *in.IsActive
		}
		if in.MustChangePassword != nil {
			params.MustChangePassword = pgtype.Bool{Bool: *in.MustChangePassword, Valid: true}
			changes["must_change_password"] = *in.MustChangePassword
		}

		row, err := q.UpdateUser(txCtx, params)
		if err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}

		if in.EmployeeID != nil && *in.EmployeeID != uuid.Nil {
			if _, err := q.LinkUserToEmployee(txCtx, dbgen.LinkUserToEmployeeParams{
				ID:        *in.EmployeeID,
				TenantID:  in.TenantID,
				UserID:    uuid.NullUUID{UUID: row.ID, Valid: true},
				UpdatedBy: uuid.NullUUID{UUID: in.ActorUserID, Valid: in.ActorUserID != uuid.Nil},
			}); err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					return ErrNotFound
				}
				return err
			}
			changes["employee_id"] = in.EmployeeID.String()
		}

		action := "iam.user.updated"
		if in.IsActive != nil {
			if !*in.IsActive {
				action = "iam.user.deactivated"
				_ = q.RevokeAllUserRefreshTokens(txCtx, dbgen.RevokeAllUserRefreshTokensParams{
					UserID:   row.ID,
					TenantID: in.TenantID,
				})
				_ = q.RevokeAllUserSessions(txCtx, dbgen.RevokeAllUserSessionsParams{
					UserID:   row.ID,
					TenantID: in.TenantID,
				})
			} else {
				action = "iam.user.activated"
			}
		}

		s.audit.Record(txCtx, q, security.AuditEvent{
			TenantID:      in.TenantID,
			ActorUserID:   &in.ActorUserID,
			Action:        action,
			EntityType:    "user",
			EntityID:      &row.ID,
			ChangedFields: changes,
			IPAddress:     in.IPAddress,
			UserAgent:     in.UserAgent,
		})

		v := toUserView(row.ID, row.TenantID, row.Email, row.FullName, row.IsActive, row.MustChangePassword, row.LastLoginAt, row.CreatedAt, row.UpdatedAt)
		out = &v
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

type AssignUserRolesInput struct {
	TenantID     uuid.UUID
	ActorUserID  uuid.UUID
	TargetUserID uuid.UUID
	CompanyID    *uuid.UUID
	RoleIDs      []uuid.UUID
	Replace      bool
	IPAddress    string
	UserAgent    string
}

func (s *UserService) AssignUserRoles(ctx context.Context, in AssignUserRolesInput) ([]RoleAssignment, error) {
	if len(in.RoleIDs) == 0 {
		return nil, fmt.Errorf("%w: at least one role_id is required", ErrValidation)
	}

	var assignments []RoleAssignment
	err := s.pg.Tx.WithinTransaction(ctx, func(txCtx context.Context, q *dbgen.Queries) error {
		if _, err := q.GetUserByID(txCtx, dbgen.GetUserByIDParams{
			ID:       in.TargetUserID,
			TenantID: in.TenantID,
		}); err != nil {
			if errors.Is(err, pgx.ErrNoRows) {
				return ErrNotFound
			}
			return err
		}

		var cid uuid.NullUUID
		if in.CompanyID != nil && *in.CompanyID != uuid.Nil {
			exists, err := q.CompanyExistsInTenant(txCtx, dbgen.CompanyExistsInTenantParams{
				ID:       *in.CompanyID,
				TenantID: in.TenantID,
			})
			if err != nil {
				return err
			}
			if !exists {
				return ErrCompanyUnauthorized
			}
			cid = uuid.NullUUID{UUID: *in.CompanyID, Valid: true}
		}

		if in.Replace {
			if err := q.DeleteUserRolesByCompany(txCtx, dbgen.DeleteUserRolesByCompanyParams{
				TenantID:  in.TenantID,
				UserID:    in.TargetUserID,
				CompanyID: cid,
			}); err != nil {
				return err
			}
		}

		for _, rid := range in.RoleIDs {
			if _, err := q.GetRoleByID(txCtx, dbgen.GetRoleByIDParams{
				ID:       rid,
				TenantID: in.TenantID,
			}); err != nil {
				if errors.Is(err, pgx.ErrNoRows) {
					return ErrNotFound
				}
				return err
			}
			if _, err := q.AssignRoleToUser(txCtx, dbgen.AssignRoleToUserParams{
				TenantID:  in.TenantID,
				UserID:    in.TargetUserID,
				RoleID:    rid,
				CompanyID: cid,
				CreatedBy: uuid.NullUUID{UUID: in.ActorUserID, Valid: in.ActorUserID != uuid.Nil},
			}); err != nil && !isUniqueViolation(err) {
				return err
			}
		}

		rows, err := q.ListUserRoleAssignments(txCtx, dbgen.ListUserRoleAssignmentsParams{
			UserID:   in.TargetUserID,
			TenantID: in.TenantID,
		})
		if err != nil {
			return err
		}
		assignments = make([]RoleAssignment, 0, len(rows))
		for _, r := range rows {
			ra := RoleAssignment{
				ID:        r.ID,
				RoleID:    r.RoleID,
				RoleCode:  r.RoleCode,
				RoleName:  r.RoleName,
				DataScope: r.DataScope,
			}
			if r.CompanyID.Valid {
				c := r.CompanyID.UUID
				ra.CompanyID = &c
			}
			assignments = append(assignments, ra)
		}

		s.audit.Record(txCtx, q, security.AuditEvent{
			TenantID:      in.TenantID,
			CompanyID:     in.CompanyID,
			ActorUserID:   &in.ActorUserID,
			Action:        "iam.user.roles_assigned",
			EntityType:    "user",
			EntityID:      &in.TargetUserID,
			ChangedFields: map[string]any{"role_count": len(in.RoleIDs), "replace": in.Replace},
			IPAddress:     in.IPAddress,
			UserAgent:     in.UserAgent,
		})
		return nil
	})
	if err != nil {
		return nil, err
	}
	return assignments, nil
}

func (s *UserService) ListUserSessions(ctx context.Context, tenantID, userID uuid.UUID) ([]SessionView, error) {
	rows, err := s.pg.Queries.ListUserSessions(ctx, dbgen.ListUserSessionsParams{
		UserID:   userID,
		TenantID: tenantID,
	})
	if err != nil {
		return nil, err
	}
	out := make([]SessionView, 0, len(rows))
	for _, r := range rows {
		sv := SessionView{
			ID:         r.ID,
			LastSeenAt: r.LastSeenAt,
			ExpiresAt:  r.ExpiresAt,
			CreatedAt:  r.CreatedAt,
		}
		if r.DeviceLabel.Valid {
			sv.DeviceLabel = r.DeviceLabel.String
		}
		if r.IpAddress != nil {
			sv.IPAddress = r.IpAddress.String()
		}
		if r.UserAgent.Valid {
			sv.UserAgent = r.UserAgent.String
		}
		if r.RevokedAt.Valid {
			t := r.RevokedAt.Time
			sv.RevokedAt = &t
		}
		out = append(out, sv)
	}
	return out, nil
}

func (s *UserService) RevokeSession(ctx context.Context, tenantID, actorUserID, targetUserID, sessionID uuid.UUID, ip, ua string) error {
	return s.pg.Tx.WithinTransaction(ctx, func(txCtx context.Context, q *dbgen.Queries) error {
		_ = q.RevokeRefreshTokensBySession(txCtx, uuid.NullUUID{UUID: sessionID, Valid: true})
		if err := q.RevokeUserSession(txCtx, dbgen.RevokeUserSessionParams{
			ID:       sessionID,
			UserID:   targetUserID,
			TenantID: tenantID,
		}); err != nil {
			return err
		}
		s.audit.Record(txCtx, q, security.AuditEvent{
			TenantID:      tenantID,
			ActorUserID:   &actorUserID,
			Action:        "iam.session.revoked",
			EntityType:    "user_session",
			EntityID:      &sessionID,
			ChangedFields: map[string]any{"target_user_id": targetUserID.String()},
			IPAddress:     ip,
			UserAgent:     ua,
		})
		return nil
	})
}

type RoleView struct {
	ID          uuid.UUID        `json:"id"`
	Code        string           `json:"code"`
	Name        string           `json:"name"`
	Description string           `json:"description,omitempty"`
	DataScope   string           `json:"data_scope"`
	IsSystem    bool             `json:"is_system"`
	Permissions []PermissionView `json:"permissions,omitempty"`
	CreatedAt   time.Time        `json:"created_at"`
}

type PermissionView struct {
	ID          uuid.UUID `json:"id"`
	Code        string    `json:"code"`
	Module      string    `json:"module"`
	Action      string    `json:"action"`
	Description string    `json:"description,omitempty"`
}

type CreateRoleInput struct {
	TenantID      uuid.UUID
	ActorUserID   uuid.UUID
	Code          string
	Name          string
	Description   string
	DataScope     string
	PermissionIDs []uuid.UUID
	IPAddress     string
	UserAgent     string
}

func (s *UserService) ListRoles(ctx context.Context, tenantID uuid.UUID) ([]RoleView, error) {
	rows, err := s.pg.Queries.ListRolesByTenant(ctx, tenantID)
	if err != nil {
		return nil, err
	}
	out := make([]RoleView, 0, len(rows))
	for _, r := range rows {
		rv := RoleView{
			ID:        r.ID,
			Code:      r.Code,
			Name:      r.Name,
			DataScope: r.DataScope,
			IsSystem:  r.IsSystem,
			CreatedAt: r.CreatedAt,
		}
		if r.Description.Valid {
			rv.Description = r.Description.String
		}
		if perms, err := s.pg.Queries.ListRolePermissions(ctx, r.ID); err == nil {
			rv.Permissions = make([]PermissionView, 0, len(perms))
			for _, p := range perms {
				pv := PermissionView{ID: p.ID, Code: p.Code, Module: p.Module, Action: p.Action}
				if p.Description.Valid {
					pv.Description = p.Description.String
				}
				rv.Permissions = append(rv.Permissions, pv)
			}
		}
		out = append(out, rv)
	}
	return out, nil
}

func (s *UserService) CreateRole(ctx context.Context, in CreateRoleInput) (*RoleView, error) {
	if in.DataScope == "" {
		in.DataScope = "self"
	}
	var out *RoleView
	err := s.pg.Tx.WithinTransaction(ctx, func(txCtx context.Context, q *dbgen.Queries) error {
		row, err := q.CreateRole(txCtx, dbgen.CreateRoleParams{
			TenantID:    in.TenantID,
			Lower:       in.Code,
			Name:        in.Name,
			Description: pgtype.Text{String: in.Description, Valid: in.Description != ""},
			DataScope:   in.DataScope,
			CreatedBy:   uuid.NullUUID{UUID: in.ActorUserID, Valid: in.ActorUserID != uuid.Nil},
		})
		if err != nil {
			if isUniqueViolation(err) {
				return ErrConflict
			}
			return err
		}

		for _, pid := range in.PermissionIDs {
			if err := q.AssignPermissionToRole(txCtx, dbgen.AssignPermissionToRoleParams{
				RoleID:       row.ID,
				PermissionID: pid,
				CreatedBy:    uuid.NullUUID{UUID: in.ActorUserID, Valid: in.ActorUserID != uuid.Nil},
			}); err != nil {
				return err
			}
		}

		perms, _ := q.ListRolePermissions(txCtx, row.ID)
		pViews := make([]PermissionView, 0, len(perms))
		for _, p := range perms {
			pv := PermissionView{ID: p.ID, Code: p.Code, Module: p.Module, Action: p.Action}
			if p.Description.Valid {
				pv.Description = p.Description.String
			}
			pViews = append(pViews, pv)
		}

		s.audit.Record(txCtx, q, security.AuditEvent{
			TenantID:      in.TenantID,
			ActorUserID:   &in.ActorUserID,
			Action:        "iam.role.created",
			EntityType:    "role",
			EntityID:      &row.ID,
			ChangedFields: map[string]any{"code": row.Code, "data_scope": row.DataScope, "permission_count": len(pViews)},
			IPAddress:     in.IPAddress,
			UserAgent:     in.UserAgent,
		})

		rv := RoleView{
			ID:          row.ID,
			Code:        row.Code,
			Name:        row.Name,
			Description: row.Description.String,
			DataScope:   row.DataScope,
			IsSystem:    row.IsSystem,
			Permissions: pViews,
			CreatedAt:   row.CreatedAt,
		}
		out = &rv
		return nil
	})
	if err != nil {
		return nil, err
	}
	return out, nil
}

func (s *UserService) ListPermissions(ctx context.Context, module string) ([]PermissionView, error) {
	var mod pgtype.Text
	if strings.TrimSpace(module) != "" {
		mod = pgtype.Text{String: strings.TrimSpace(module), Valid: true}
	}
	rows, err := s.pg.Queries.ListPermissions(ctx, mod)
	if err != nil {
		return nil, err
	}
	out := make([]PermissionView, 0, len(rows))
	for _, p := range rows {
		pv := PermissionView{ID: p.ID, Code: p.Code, Module: p.Module, Action: p.Action}
		if p.Description.Valid {
			pv.Description = p.Description.String
		}
		out = append(out, pv)
	}
	return out, nil
}

func toUserView(
	id, tenantID uuid.UUID,
	emailAddr, fullName string,
	isActive, mustChange bool,
	lastLogin pgtype.Timestamptz,
	createdAt, updatedAt time.Time,
) UserView {
	uv := UserView{
		ID:                 id,
		TenantID:           tenantID,
		Email:              emailAddr,
		FullName:           fullName,
		IsActive:           isActive,
		MustChangePassword: mustChange,
		CreatedAt:          createdAt,
		UpdatedAt:          updatedAt,
	}
	if lastLogin.Valid {
		t := lastLogin.Time
		uv.LastLoginAt = &t
	}
	return uv
}

func isUniqueViolation(err error) bool {
	var pgErr *pgconn.PgError
	return errors.As(err, &pgErr) && pgErr.Code == "23505"
}
