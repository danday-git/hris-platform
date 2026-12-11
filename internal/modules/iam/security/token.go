package security

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"fmt"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
)

// AccessClaims carries authenticated identity and authorization context inside a signed JWT.
type AccessClaims struct {
	UserID     uuid.UUID   `json:"uid"`
	TenantID   uuid.UUID   `json:"tid"`
	SessionID  uuid.UUID   `json:"sid"`
	EmployeeID *uuid.UUID  `json:"eid,omitempty"`
	Email      string      `json:"email"`
	Roles      []string    `json:"roles"`
	CompanyIDs []uuid.UUID `json:"cids,omitempty"`
	jwt.RegisteredClaims
}

// TokenManager signs and verifies HS256 access JWTs and generates opaque high-entropy tokens.
type TokenManager struct {
	secret     []byte
	issuer     string
	accessTTL  time.Duration
}

func NewTokenManager(secret, issuer string, accessTTL time.Duration) (*TokenManager, error) {
	if len(secret) < 32 {
		return nil, errors.New("jwt secret must be at least 32 bytes")
	}
	return &TokenManager{
		secret:    []byte(secret),
		issuer:    issuer,
		accessTTL: accessTTL,
	}, nil
}

// IssueAccessToken signs a short-lived JWT access token.
func (tm *TokenManager) IssueAccessToken(claims AccessClaims) (string, time.Time, error) {
	now := time.Now().UTC()
	exp := now.Add(tm.accessTTL)
	claims.RegisteredClaims = jwt.RegisteredClaims{
		ID:        uuid.NewString(),
		Issuer:    tm.issuer,
		Subject:   claims.UserID.String(),
		IssuedAt:  jwt.NewNumericDate(now),
		NotBefore: jwt.NewNumericDate(now),
		ExpiresAt: jwt.NewNumericDate(exp),
	}
	tok := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	signed, err := tok.SignedString(tm.secret)
	if err != nil {
		return "", time.Time{}, fmt.Errorf("sign access token: %w", err)
	}
	return signed, exp, nil
}

// VerifyAccessToken validates signature, issuer, and expiry of an access JWT.
func (tm *TokenManager) VerifyAccessToken(raw string) (*AccessClaims, error) {
	parsed, err := jwt.ParseWithClaims(raw, &AccessClaims{}, func(t *jwt.Token) (any, error) {
		if _, ok := t.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, fmt.Errorf("unexpected signing method: %v", t.Header["alg"])
		}
		return tm.secret, nil
	}, jwt.WithIssuer(tm.issuer), jwt.WithExpirationRequired())
	if err != nil {
		return nil, err
	}
	claims, ok := parsed.Claims.(*AccessClaims)
	if !ok || !parsed.Valid {
		return nil, errors.New("invalid access token claims")
	}
	return claims, nil
}

// GenerateOpaqueToken generates a cryptographically random 32-byte URL-safe token and its SHA-256 hex digest.
func GenerateOpaqueToken() (plain string, hash string, err error) {
	b := make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return "", "", fmt.Errorf("generate random token: %w", err)
	}
	plain = base64.RawURLEncoding.EncodeToString(b)
	return plain, HashToken(plain), nil
}

// HashToken computes the 64-char hex SHA-256 hash of a raw token for safe database storage.
func HashToken(plain string) string {
	sum := sha256.Sum256([]byte(plain))
	return hex.EncodeToString(sum[:])
}
