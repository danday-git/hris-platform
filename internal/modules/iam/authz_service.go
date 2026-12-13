package iam

import (
	"context"
	"fmt"
	"slices"

	dbgen "github.com/danday-git/hris-platform/internal/db/gen"
	"github.com/google/uuid"
)

// AuthzService evaluates RBAC permissions, company-scoped access, and resource ownership.
// Administrative privileges are never implicit; every check evaluates explicit role_permissions rows.
type AuthzService struct {
	queries *dbgen.Queries
}

func NewAuthzService(queries *dbgen.Queries) *AuthzService {
	return &AuthzService{queries: queries}
}

func (s *AuthzService) HasCompanyPermission(ctx context.Context, tenant, user, company uuid.UUID, code string) bool {
	scopes, err := s.queries.PermissionScopes(ctx, dbgen.PermissionScopesParams{TenantID: tenant, UserID: user, CompanyID: uuid.NullUUID{UUID: company, Valid: true}, Code: code})
	return err == nil && (slices.Contains(scopes, "company") || slices.Contains(scopes, "tenant"))
}

// EffectivePermissions returns all distinct permission codes granted to userID within companyID (plus tenant-wide roles).
func (s *AuthzService) EffectivePermissions(ctx context.Context, tenantID, userID uuid.UUID, companyID *uuid.UUID) ([]string, error) {
	var cid uuid.NullUUID
	if companyID != nil && *companyID != uuid.Nil {
		cid = uuid.NullUUID{UUID: *companyID, Valid: true}
	}
	perms, err := s.queries.ListUserPermissionsForScope(ctx, dbgen.ListUserPermissionsForScopeParams{
		UserID:    userID,
		TenantID:  tenantID,
		CompanyID: cid,
	})
	if err != nil {
		return nil, fmt.Errorf("list user permissions: %w", err)
	}
	return perms, nil
}

// HasPermission returns true when userID explicitly holds permissionCode in the requested company scope.
func (s *AuthzService) HasPermission(ctx context.Context, tenantID, userID uuid.UUID, companyID *uuid.UUID, permissionCode string) (bool, error) {
	perms, err := s.EffectivePermissions(ctx, tenantID, userID, companyID)
	if err != nil {
		return false, err
	}
	for _, p := range perms {
		if p == permissionCode {
			return true, nil
		}
	}
	return false, nil
}

// RequirePermission enforces an explicit permission check, returning ErrForbidden if missing.
func (s *AuthzService) RequirePermission(ctx context.Context, tenantID, userID uuid.UUID, companyID *uuid.UUID, permissionCode string) error {
	ok, err := s.HasPermission(ctx, tenantID, userID, companyID, permissionCode)
	if err != nil {
		return err
	}
	if !ok {
		return ErrForbidden
	}
	return nil
}

// AuthorizedCompanies returns all company IDs userID is authorized to access in tenantID.
func (s *AuthzService) AuthorizedCompanies(ctx context.Context, tenantID, userID uuid.UUID) ([]uuid.UUID, error) {
	ids, err := s.queries.ListAuthorizedCompanyIDsForUser(ctx, dbgen.ListAuthorizedCompanyIDsForUserParams{
		UserID:   userID,
		TenantID: tenantID,
	})
	if err != nil {
		return nil, fmt.Errorf("list authorized companies: %w", err)
	}
	return ids, nil
}

// RequireCompanyAccess verifies that userID has a tenant-wide role or an assignment for companyID.
func (s *AuthzService) RequireCompanyAccess(ctx context.Context, tenantID, userID, companyID uuid.UUID) error {
	ids, err := s.AuthorizedCompanies(ctx, tenantID, userID)
	if err != nil {
		return err
	}
	for _, id := range ids {
		if id == companyID {
			return nil
		}
	}
	return ErrCompanyUnauthorized
}

// RequireResourceOwnershipOrPermission enforces that non-owners must hold overridePermission
// to view or modify another user's confidential resource.
func (s *AuthzService) RequireResourceOwnershipOrPermission(
	ctx context.Context,
	tenantID, actorUserID uuid.UUID,
	companyID *uuid.UUID,
	ownerUserID uuid.UUID,
	overridePermission string,
) error {
	if actorUserID == ownerUserID {
		return nil
	}
	return s.RequirePermission(ctx, tenantID, actorUserID, companyID, overridePermission)
}
