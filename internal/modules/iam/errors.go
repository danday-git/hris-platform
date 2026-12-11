package iam

import "errors"

var (
	ErrInvalidCredentials  = errors.New("invalid email or password")
	ErrAccountInactive     = errors.New("account is inactive")
	ErrAccountLocked       = errors.New("account is temporarily locked due to repeated failed login attempts")
	ErrLoginRateLimited    = errors.New("too many login attempts from this IP address")
	ErrTokenInvalid        = errors.New("token is invalid or expired")
	ErrTokenReused         = errors.New("refresh token reuse detected; session family revoked")
	ErrForbidden           = errors.New("insufficient permissions")
	ErrCompanyUnauthorized = errors.New("access to the requested company is not authorized")
	ErrNotFound            = errors.New("resource not found")
	ErrConflict            = errors.New("resource already exists")
	ErrValidation          = errors.New("validation failed")
)

// Standard permission codes used by the IAM module.
const (
	PermUsersRead    = "iam:users:read"
	PermUsersWrite   = "iam:users:write"
	PermRolesRead    = "iam:roles:read"
	PermRolesWrite   = "iam:roles:write"
	PermPermsRead    = "iam:permissions:read"
	PermSessionsRead = "iam:sessions:read"
)
