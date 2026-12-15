-- IAM (Identity & Access Management) SQLC Queries

-- name: GetTenantBySlug :one
SELECT id, name, slug, is_active
FROM tenants
WHERE LOWER(slug) = LOWER($1) AND deleted_at IS NULL;

-- name: GetUserByID :one
SELECT id, tenant_id, email, password_hash, full_name, is_active, must_change_password, last_login_at, created_at, updated_at
FROM users
WHERE id = $1 AND tenant_id = $2 AND deleted_at IS NULL;

-- name: GetUserByEmailGlobal :one
SELECT id, tenant_id, email, password_hash, full_name, is_active, must_change_password, last_login_at, created_at, updated_at
FROM users
WHERE LOWER(email) = LOWER($1) AND deleted_at IS NULL
ORDER BY created_at ASC
LIMIT 1;

-- name: ListUsersByTenant :many
SELECT id, tenant_id, email, full_name, is_active, must_change_password, last_login_at, created_at, updated_at
FROM users
WHERE tenant_id = $1
  AND deleted_at IS NULL
  AND (sqlc.narg('is_active')::boolean IS NULL OR is_active = sqlc.narg('is_active'))
  AND (sqlc.narg('search')::text IS NULL OR LOWER(email) LIKE '%' || LOWER(sqlc.narg('search')) || '%' OR LOWER(full_name) LIKE '%' || LOWER(sqlc.narg('search')) || '%')
ORDER BY created_at DESC
LIMIT $2 OFFSET $3;

-- name: CountUsersByTenant :one
SELECT COUNT(*)::bigint
FROM users
WHERE tenant_id = $1
  AND deleted_at IS NULL
  AND (sqlc.narg('is_active')::boolean IS NULL OR is_active = sqlc.narg('is_active'))
  AND (sqlc.narg('search')::text IS NULL OR LOWER(email) LIKE '%' || LOWER(sqlc.narg('search')) || '%' OR LOWER(full_name) LIKE '%' || LOWER(sqlc.narg('search')) || '%');

-- name: CreateUser :one
INSERT INTO users (tenant_id, email, password_hash, full_name, is_active, must_change_password, created_by, updated_by)
VALUES ($1, LOWER($2), $3, $4, $5, $6, $7, $7)
RETURNING id, tenant_id, email, full_name, is_active, must_change_password, last_login_at, created_at, updated_at;

-- name: UpdateUser :one
UPDATE users
SET full_name = COALESCE(sqlc.narg('full_name'), full_name),
    is_active = COALESCE(sqlc.narg('is_active'), is_active),
    must_change_password = COALESCE(sqlc.narg('must_change_password'), must_change_password),
    updated_by = $3,
    updated_at = NOW()
WHERE id = $1 AND tenant_id = $2 AND deleted_at IS NULL
RETURNING id, tenant_id, email, full_name, is_active, must_change_password, last_login_at, created_at, updated_at;

-- name: UpdateUserPassword :exec
UPDATE users
SET password_hash = $3,
    must_change_password = FALSE,
    updated_at = NOW()
WHERE id = $1 AND tenant_id = $2 AND deleted_at IS NULL;

-- name: UpdateUserLastLogin :exec
UPDATE users
SET last_login_at = NOW(),
    updated_at = NOW()
WHERE id = $1 AND tenant_id = $2;

-- name: LinkUserToEmployee :one
UPDATE employees
SET user_id = $3,
    updated_by = $4,
    updated_at = NOW()
WHERE id = $1 AND tenant_id = $2 AND deleted_at IS NULL
RETURNING id, company_id, employee_number, user_id;

-- name: GetLinkedEmployeeByUserID :one
SELECT e.id, e.company_id, e.employee_number, e.first_name, e.last_name, c.name AS company_name
FROM employees e JOIN companies c ON c.id=e.company_id AND c.tenant_id=e.tenant_id
WHERE e.user_id = $1 AND e.tenant_id = $2 AND e.deleted_at IS NULL
  AND (sqlc.narg('company_id')::uuid IS NULL OR e.company_id=sqlc.narg('company_id'))
ORDER BY e.id
LIMIT 1;

-- name: CreateUserSession :one
INSERT INTO user_sessions (tenant_id, user_id, device_label, ip_address, user_agent, expires_at)
VALUES ($1, $2, $3, $4, $5, $6)
RETURNING id, tenant_id, user_id, device_label, ip_address, user_agent, last_seen_at, expires_at, revoked_at, created_at;

-- name: GetUserSessionByID :one
SELECT id, tenant_id, user_id, device_label, ip_address, user_agent, last_seen_at, expires_at, revoked_at, created_at
FROM user_sessions
WHERE id = $1 AND tenant_id = $2;

-- name: ListUserSessions :many
SELECT id, tenant_id, user_id, device_label, ip_address, user_agent, last_seen_at, expires_at, revoked_at, created_at
FROM user_sessions
WHERE user_id = $1 AND tenant_id = $2
ORDER BY created_at DESC;

-- name: TouchUserSession :exec
UPDATE user_sessions
SET last_seen_at = NOW()
WHERE id = $1 AND revoked_at IS NULL;

-- name: RevokeUserSession :exec
UPDATE user_sessions
SET revoked_at = NOW()
WHERE id = $1 AND user_id = $2 AND tenant_id = $3 AND revoked_at IS NULL;

-- name: RevokeAllUserSessions :exec
UPDATE user_sessions
SET revoked_at = NOW()
WHERE user_id = $1 AND tenant_id = $2 AND revoked_at IS NULL;

-- name: CreateRefreshToken :one
INSERT INTO refresh_tokens (tenant_id, user_id, session_id, token_hash, family_id, expires_at, user_agent, ip_address)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8)
RETURNING id, tenant_id, user_id, session_id, token_hash, family_id, replaced_by_id, expires_at, revoked_at, created_at;

-- name: GetRefreshTokenByHashForUpdate :one
SELECT id, tenant_id, user_id, session_id, token_hash, family_id, replaced_by_id, expires_at, revoked_at, created_at
FROM refresh_tokens
WHERE token_hash = $1
FOR UPDATE;

-- name: MarkRefreshTokenReplaced :exec
UPDATE refresh_tokens
SET replaced_by_id = $2,
    revoked_at = NOW()
WHERE id = $1;

-- name: RevokeRefreshTokenFamily :exec
UPDATE refresh_tokens
SET revoked_at = NOW()
WHERE family_id = $1 AND revoked_at IS NULL;

-- name: RevokeRefreshTokensBySession :exec
UPDATE refresh_tokens
SET revoked_at = NOW()
WHERE session_id = $1 AND revoked_at IS NULL;

-- name: RevokeAllUserRefreshTokens :exec
UPDATE refresh_tokens
SET revoked_at = NOW()
WHERE user_id = $1 AND tenant_id = $2 AND revoked_at IS NULL;

-- name: CreatePasswordResetToken :one
INSERT INTO password_reset_tokens (tenant_id, user_id, token_hash, expires_at)
VALUES ($1, $2, $3, $4)
RETURNING id, tenant_id, user_id, expires_at, created_at;

-- name: GetPasswordResetTokenByHashForUpdate :one
SELECT id, tenant_id, user_id, token_hash, expires_at, used_at, created_at
FROM password_reset_tokens
WHERE token_hash = $1
FOR UPDATE;

-- name: MarkPasswordResetTokenUsed :exec
UPDATE password_reset_tokens
SET used_at = NOW()
WHERE id = $1;

-- name: InvalidateUnusedPasswordResetTokens :exec
UPDATE password_reset_tokens
SET used_at = NOW()
WHERE user_id = $1 AND tenant_id = $2 AND used_at IS NULL;

-- name: ListRolesByTenant :many
SELECT id, tenant_id, code, name, description, data_scope, is_system, created_at, updated_at
FROM roles
WHERE tenant_id = $1 AND deleted_at IS NULL
ORDER BY is_system DESC, code ASC;

-- name: GetRoleByID :one
SELECT id, tenant_id, code, name, description, data_scope, is_system, created_at, updated_at
FROM roles
WHERE id = $1 AND tenant_id = $2 AND deleted_at IS NULL;

-- name: CreateRole :one
INSERT INTO roles (tenant_id, code, name, description, data_scope, is_system, created_by, updated_by)
VALUES ($1, LOWER($2), $3, $4, $5, FALSE, $6, $6)
RETURNING id, tenant_id, code, name, description, data_scope, is_system, created_at, updated_at;

-- name: ListPermissions :many
SELECT id, code, module, action, description, created_at
FROM permissions
WHERE (sqlc.narg('module')::text IS NULL OR module = sqlc.narg('module'))
ORDER BY module ASC, code ASC;

-- name: ListPermissionsByIDs :many
SELECT id, code, module, action
FROM permissions
WHERE id = ANY($1::uuid[]);

-- name: AssignPermissionToRole :exec
INSERT INTO role_permissions (role_id, permission_id, created_by)
VALUES ($1, $2, $3)
ON CONFLICT (role_id, permission_id) DO NOTHING;

-- name: ListRolePermissions :many
SELECT p.id, p.code, p.module, p.action, p.description
FROM role_permissions rp
JOIN permissions p ON p.id = rp.permission_id
WHERE rp.role_id = $1
ORDER BY p.code ASC;

-- name: AssignRoleToUser :one
INSERT INTO user_roles (tenant_id, user_id, role_id, company_id, created_by)
VALUES ($1, $2, $3, $4, $5)
RETURNING id, tenant_id, user_id, role_id, company_id, created_at;

-- name: DeleteUserRolesByCompany :exec
DELETE FROM user_roles
WHERE tenant_id = $1 AND user_id = $2
  AND (
    (sqlc.narg('company_id')::uuid IS NULL AND company_id IS NULL)
    OR company_id = sqlc.narg('company_id')
  );

-- name: ListUserRoleAssignments :many
SELECT ur.id, ur.company_id, r.id AS role_id, r.code AS role_code, r.name AS role_name, r.data_scope
FROM user_roles ur
JOIN roles r ON r.id = ur.role_id AND r.deleted_at IS NULL
WHERE ur.user_id = $1 AND ur.tenant_id = $2
ORDER BY r.code ASC;

-- name: ListUserPermissionsForScope :many
SELECT DISTINCT p.code
FROM user_roles ur
JOIN roles r ON r.id = ur.role_id AND r.deleted_at IS NULL
JOIN role_permissions rp ON rp.role_id = r.id
JOIN permissions p ON p.id = rp.permission_id
WHERE ur.user_id = $1
  AND ur.tenant_id = $2
  AND r.tenant_id = ur.tenant_id
  AND (NOT sqlc.arg(wide_only)::boolean OR r.data_scope IN ('company','tenant'))
  AND (
    ur.company_id IS NULL
    OR (sqlc.narg('company_id')::uuid IS NOT NULL AND ur.company_id = sqlc.narg('company_id'))
  )
ORDER BY p.code ASC;

-- name: ListAuthorizedCompanyIDsForUser :many
SELECT DISTINCT c.id
FROM companies c
WHERE c.tenant_id = $2
  AND c.deleted_at IS NULL
  AND (
    EXISTS (
      SELECT 1 FROM user_roles ur
      WHERE ur.user_id = $1 AND ur.tenant_id = $2 AND ur.company_id IS NULL
    )
    OR EXISTS (
      SELECT 1 FROM user_roles ur
      WHERE ur.user_id = $1 AND ur.tenant_id = $2 AND ur.company_id = c.id
    )
  );

-- name: CompanyExistsInTenant :one
SELECT EXISTS (
  SELECT 1 FROM companies
  WHERE id = $1 AND tenant_id = $2 AND deleted_at IS NULL
)::boolean;

-- name: InsertAuditLog :exec
INSERT INTO audit_logs (tenant_id, company_id, actor_user_id, action, entity_type, entity_id, changed_fields, request_id, ip_address, user_agent)
VALUES ($1, $2, $3, $4, $5, $6, $7, $8, $9, $10);
