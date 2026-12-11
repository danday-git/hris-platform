# Phase 4: Identity & Access Management (IAM)

## 1. Overview
This document describes the **Rukuno** Phase 4 Identity & Access Management (IAM) module, implemented strictly on top of the Phase 2 PostgreSQL 17 identity/audit schema (`migrations/000001` & `migrations/000012`) and Phase 3 core foundation. Employee business modules are intentionally excluded from this phase.

## 2. Package Architecture

| Path | Responsibility |
|---|---|
| `internal/db/queries/iam.sql` & `internal/db/gen/iam.sql.go` | Type-safe SQLC queries for users, roles, permissions, sessions, refresh/reset tokens, company access, employee linking, and audit logs |
| `internal/modules/iam/security/password.go` | Argon2id password hashing (OWASP defaults: 64 MiB, 3 iterations, 2 threads) + constant-time verification |
| `internal/modules/iam/security/token.go` | HS256 JWT access token minting/verification + 32-byte CSPRNG opaque token generation & SHA-256 hex hashing |
| `internal/modules/iam/security/lockout.go` | Redis-backed (with in-memory fallback) per-IP login rate limiter and per-account lockout policy |
| `internal/modules/iam/security/audit.go` | Immutable `audit_logs` writer with automatic redaction of passwords, tokens, and secrets |
| `internal/modules/iam/auth_service.go` | Login, refresh token rotation + reuse detection, logout, forgot/reset password, `/auth/me`, and session validation |
| `internal/modules/iam/authz_service.go` | Explicit RBAC permission evaluation, company-scoped authorization, and resource ownership checks |
| `internal/modules/iam/user_service.go` | User CRUD, account activation/deactivation (with instant session revocation), role assignment, employee linking, session management, roles, and permissions |
| `internal/modules/iam/middleware.go` | `Authenticate` (JWT + active session check + optional `X-Company-ID` validation) and `RequirePermission` |
| `internal/modules/iam/handler.go` & `module.go` | REST handlers and `/api/v1` route registration wired in `internal/app/app.go` |

## 3. Security Controls & Business Rules

1. **Password Storage (Argon2id)**: Plaintext passwords are never stored or logged. `HashPassword` outputs PHC-encoded `$argon2id$v=19$...` hashes verified with `subtle.ConstantTimeCompare`.
2. **Inactive Account Enforcement**: Users with `is_active = false` cannot log in (`403 ACCOUNT_INACTIVE`) or refresh tokens. Deactivating a user via `PUT /api/v1/users/{id}` immediately revokes all active `user_sessions` and `refresh_tokens`.
3. **Refresh Token Rotation & Reuse Detection**: `POST /api/v1/auth/refresh` locks the token row with `SELECT ... FOR UPDATE`. Presenting an already-rotated or revoked refresh token commits immediate revocation of the entire `family_id` and its `user_sessions` row, logs `auth.refresh.reuse_detected`, and returns `401 REFRESH_TOKEN_REUSED`.
4. **Login Rate Limiting & Account Lockout**: `LoginGuard` enforces per-IP login attempt ceilings (`429 LOGIN_RATE_LIMITED`) and locks accounts after `LOCKOUT_MAX_ATTEMPTS` consecutive failures (`423 ACCOUNT_LOCKED`), logging `auth.account.locked`.
5. **Secure Password Reset**: `POST /api/v1/auth/forgot-password` invalidates prior unused tokens, stores only a SHA-256 hash in `password_reset_tokens`, dispatches the token via `email.Service`, and returns a generic response to prevent account enumeration. `POST /api/v1/auth/reset-password` consumes the token once and revokes all active sessions.
6. **Explicit RBAC, Company Scope & Ownership**:
   - Administrative permissions (`iam:users:read`, `iam:users:write`, `iam:roles:read`, `iam:roles:write`, `iam:permissions:read`, `iam:sessions:read`) are evaluated explicitly from `user_roles` -> `role_permissions`.
   - Supplying `X-Company-ID` validates that the caller holds a tenant-wide role (`company_id IS NULL`) or a role scoped to that exact company (`403 COMPANY_UNAUTHORIZED` otherwise).
   - Non-admin users can access their own user profile and sessions, while accessing another user's profile/sessions requires explicit permission (`403 FORBIDDEN`).
7. **Auditability & Redaction**: All security-sensitive actions (`auth.login.*`, `auth.account.locked`, `auth.refresh.*`, `auth.logout`, `auth.password_reset.*`, `iam.user.*`, `iam.role.*`, `iam.session.revoked`) are persisted to `audit_logs` with sensitive keys automatically redacted.

## 4. REST API Endpoints (`/api/v1`)

| Method & Path | Access | Description |
|---|---|---|
| `POST /api/v1/auth/login` | Public | Authenticate with email/password; returns access + refresh tokens |
| `POST /api/v1/auth/refresh` | Public | Rotate refresh token (with reuse detection) |
| `POST /api/v1/auth/logout` | Bearer | Revoke current session (or all sessions) |
| `POST /api/v1/auth/forgot-password` | Public | Request single-use password reset token via email |
| `POST /api/v1/auth/reset-password` | Public | Consume reset token, update Argon2id hash, revoke sessions |
| `GET /api/v1/auth/me` | Bearer | Current user profile, linked employee, roles, companies, permissions |
| `GET /api/v1/users` | `iam:users:read` | Paginated tenant user directory |
| `POST /api/v1/users` | `iam:users:write` | Create user (optionally link `employee_id`) |
| `GET /api/v1/users/{id}` | Self or `iam:users:read` | User profile, roles, linked employee |
| `PUT /api/v1/users/{id}` | `iam:users:write` | Update user, activate/deactivate, link `employee_id` |
| `POST /api/v1/users/{id}/roles` | `iam:users:write` | Assign roles globally or per `company_id` |
| `GET /api/v1/users/{id}/sessions` | Self or `iam:sessions:read` | List user sessions |
| `DELETE /api/v1/users/{id}/sessions/{session_id}` | Self or `iam:users:write` | Revoke specific session |
| `GET /api/v1/roles` | `iam:roles:read` | List tenant roles with permissions |
| `POST /api/v1/roles` | `iam:roles:write` | Create custom role with permissions |
| `GET /api/v1/permissions` | `iam:permissions:read` | List permissions (filterable by `?module=`) |
