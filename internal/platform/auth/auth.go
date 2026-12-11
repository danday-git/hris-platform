package auth

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/danday-git/hris-platform/internal/platform/httpx"
	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgconn"
	"github.com/jackc/pgx/v5/pgxpool"
	"golang.org/x/crypto/bcrypt"
)

type ctxKey string

const claimsKey ctxKey = "auth_claims"

type Claims struct {
	UserID      uuid.UUID `json:"user_id"`
	TenantID    uuid.UUID `json:"tenant_id"`
	CompanyID   uuid.UUID `json:"company_id"`
	EmployeeID  uuid.UUID `json:"employee_id"`
	Email       string    `json:"email"`
	FullName    string    `json:"full_name"`
	Roles       []string  `json:"roles"`
	Permissions []string  `json:"permissions"`
	jwt.RegisteredClaims
}

func (c *Claims) IsAdmin() bool {
	for _, r := range c.Roles {
		if r == "super_admin" || r == "hr_admin" {
			return true
		}
	}
	return false
}

func FromContext(ctx context.Context) (*Claims, bool) {
	c, ok := ctx.Value(claimsKey).(*Claims)
	return c, ok
}

type dbQuerier interface {
	QueryRow(ctx context.Context, sql string, args ...any) pgx.Row
	Query(ctx context.Context, sql string, args ...any) (pgx.Rows, error)
	Exec(ctx context.Context, sql string, args ...any) (pgconn.CommandTag, error)
}

type loginLimiter struct {
	mu      sync.Mutex
	buckets map[string][]time.Time
	limit   int
	window  time.Duration
}

func newLoginLimiter(limit int, window time.Duration) *loginLimiter {
	return &loginLimiter{buckets: make(map[string][]time.Time), limit: limit, window: window}
}

func (l *loginLimiter) allow(key string) bool {
	now := time.Now()
	cutoff := now.Add(-l.window)

	l.mu.Lock()
	defer l.mu.Unlock()

	if len(l.buckets) > 1024 {
		for k, ts := range l.buckets {
			if len(ts) == 0 || !ts[len(ts)-1].After(cutoff) {
				delete(l.buckets, k)
			}
		}
	}

	times := l.buckets[key]
	kept := times[:0]
	for _, t := range times {
		if t.After(cutoff) {
			kept = append(kept, t)
		}
	}
	if len(kept) >= l.limit {
		l.buckets[key] = kept
		return false
	}
	l.buckets[key] = append(kept, now)
	return true
}

type Service struct {
	db         *pgxpool.Pool
	secret     []byte
	accessTTL  time.Duration
	refreshTTL time.Duration
	limiter    *loginLimiter
}

func NewService(db *pgxpool.Pool, secret string, accessTTL, refreshTTL time.Duration) *Service {
	return &Service{
		db:         db,
		secret:     []byte(secret),
		accessTTL:  accessTTL,
		refreshTTL: refreshTTL,
		limiter:    newLoginLimiter(10, time.Minute),
	}
}

func HashPassword(pw string) (string, error) {
	b, err := bcrypt.GenerateFromPassword([]byte(pw), bcrypt.DefaultCost)
	return string(b), err
}

func CheckPassword(hash, pw string) bool {
	return bcrypt.CompareHashAndPassword([]byte(hash), []byte(pw)) == nil
}

type TokenPair struct {
	AccessToken  string    `json:"access_token"`
	RefreshToken string    `json:"refresh_token"`
	ExpiresAt    time.Time `json:"expires_at"`
	User         UserInfo  `json:"user"`
}

type UserInfo struct {
	ID         uuid.UUID `json:"id"`
	TenantID   uuid.UUID `json:"tenant_id"`
	CompanyID  uuid.UUID `json:"company_id"`
	EmployeeID uuid.UUID `json:"employee_id"`
	Email      string    `json:"email"`
	FullName   string    `json:"full_name"`
	Roles      []string  `json:"roles"`
}

func (s *Service) Login(ctx context.Context, email, password, userAgent string) (*TokenPair, error) {
	var userID, tenantID uuid.UUID
	var fullName, pwHash string
	var isActive bool

	err := s.db.QueryRow(ctx, `
		SELECT id, tenant_id, full_name, password_hash, is_active
		FROM users WHERE LOWER(email) = LOWER($1) AND deleted_at IS NULL
	`, email).Scan(&userID, &tenantID, &fullName, &pwHash, &isActive)
	if err != nil || !isActive || !CheckPassword(pwHash, password) {
		return nil, errors.New("invalid email or password")
	}

	return s.issueTokens(ctx, s.db, userID, tenantID, email, fullName, uuid.New(), userAgent)
}

func (s *Service) Refresh(ctx context.Context, rawRefresh, userAgent string) (*TokenPair, error) {
	hash := sha256Hex(rawRefresh)
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return nil, err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	var tokenID, userID, familyID uuid.UUID
	var expiresAt time.Time
	var revokedAt *time.Time

	// Row-level lock prevents concurrent replay from issuing duplicate tokens.
	err = tx.QueryRow(ctx, `
		SELECT id, user_id, family_id, expires_at, revoked_at
		FROM refresh_tokens WHERE token_hash = $1 FOR UPDATE
	`, hash).Scan(&tokenID, &userID, &familyID, &expiresAt, &revokedAt)
	if err != nil {
		return nil, errors.New("invalid refresh token")
	}
	if revokedAt != nil {
		_, _ = tx.Exec(ctx, `UPDATE refresh_tokens SET revoked_at = NOW() WHERE family_id = $1 AND revoked_at IS NULL`, familyID)
		_ = tx.Commit(ctx)
		return nil, errors.New("refresh token reuse detected; session revoked")
	}
	if time.Now().After(expiresAt) {
		return nil, errors.New("refresh token expired")
	}

	var tenantID uuid.UUID
	var email, fullName string
	if err := tx.QueryRow(ctx, `SELECT tenant_id, email, full_name FROM users WHERE id = $1 AND deleted_at IS NULL AND is_active = TRUE`, userID).
		Scan(&tenantID, &email, &fullName); err != nil {
		return nil, errors.New("user not active")
	}

	if _, err := tx.Exec(ctx, `UPDATE refresh_tokens SET revoked_at = NOW() WHERE id = $1`, tokenID); err != nil {
		return nil, err
	}

	pair, err := s.issueTokens(ctx, tx, userID, tenantID, email, fullName, familyID, userAgent)
	if err != nil {
		return nil, err
	}
	if err := tx.Commit(ctx); err != nil {
		return nil, err
	}
	return pair, nil
}

func (s *Service) issueTokens(ctx context.Context, q dbQuerier, userID, tenantID uuid.UUID, email, fullName string, familyID uuid.UUID, userAgent string) (*TokenPair, error) {
	var companyID, employeeID uuid.UUID
	_ = q.QueryRow(ctx, `SELECT company_id, id FROM employees WHERE user_id = $1 AND deleted_at IS NULL LIMIT 1`, userID).Scan(&companyID, &employeeID)
	if companyID == uuid.Nil {
		_ = q.QueryRow(ctx, `SELECT id FROM companies WHERE tenant_id = $1 AND deleted_at IS NULL LIMIT 1`, tenantID).Scan(&companyID)
	}

	roles, perms := s.loadRBAC(ctx, q, userID)
	now := time.Now()
	exp := now.Add(s.accessTTL)

	claims := &Claims{
		UserID:      userID,
		TenantID:    tenantID,
		CompanyID:   companyID,
		EmployeeID:  employeeID,
		Email:       email,
		FullName:    fullName,
		Roles:       roles,
		Permissions: perms,
		RegisteredClaims: jwt.RegisteredClaims{
			Subject:   userID.String(),
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(exp),
		},
	}

	accessToken, err := jwt.NewWithClaims(jwt.SigningMethodHS256, claims).SignedString(s.secret)
	if err != nil {
		return nil, err
	}

	rawRefresh := randomToken(32)
	_, err = q.Exec(ctx, `
		INSERT INTO refresh_tokens (user_id, token_hash, family_id, expires_at, user_agent)
		VALUES ($1, $2, $3, $4, $5)
	`, userID, sha256Hex(rawRefresh), familyID, now.Add(s.refreshTTL), userAgent)
	if err != nil {
		return nil, err
	}

	_, _ = q.Exec(ctx, `UPDATE users SET last_login_at = NOW() WHERE id = $1`, userID)

	return &TokenPair{
		AccessToken:  accessToken,
		RefreshToken: rawRefresh,
		ExpiresAt:    exp,
		User: UserInfo{
			ID:         userID,
			TenantID:   tenantID,
			CompanyID:  companyID,
			EmployeeID: employeeID,
			Email:      email,
			FullName:   fullName,
			Roles:      roles,
		},
	}, nil
}

func (s *Service) loadRBAC(ctx context.Context, q dbQuerier, userID uuid.UUID) ([]string, []string) {
	roles := []string{}
	rows, err := q.Query(ctx, `
		SELECT r.code FROM roles r
		JOIN user_roles ur ON ur.role_id = r.id
		WHERE ur.user_id = $1
	`, userID)
	if err == nil {
		defer rows.Close()
		for rows.Next() {
			var code string
			if rows.Scan(&code) == nil {
				roles = append(roles, code)
			}
		}
	}

	perms := []string{}
	pRows, err := q.Query(ctx, `
		SELECT DISTINCT p.code FROM permissions p
		JOIN role_permissions rp ON rp.permission_id = p.id
		JOIN user_roles ur ON ur.role_id = rp.role_id
		WHERE ur.user_id = $1
	`, userID)
	if err == nil {
		defer pRows.Close()
		for pRows.Next() {
			var code string
			if pRows.Scan(&code) == nil {
				perms = append(perms, code)
			}
		}
	}
	return roles, perms
}

func (s *Service) ParseToken(tokenStr string) (*Claims, error) {
	tok, err := jwt.ParseWithClaims(tokenStr, &Claims{}, func(t *jwt.Token) (any, error) {
		return s.secret, nil
	})
	if err != nil || !tok.Valid {
		return nil, errors.New("invalid or expired token")
	}
	c, ok := tok.Claims.(*Claims)
	if !ok {
		return nil, errors.New("invalid claims")
	}
	return c, nil
}

func (s *Service) Middleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hdr := r.Header.Get("Authorization")
		if !strings.HasPrefix(hdr, "Bearer ") {
			httpx.Error(w, http.StatusUnauthorized, "unauthorized", "missing bearer token")
			return
		}
		claims, err := s.ParseToken(strings.TrimPrefix(hdr, "Bearer "))
		if err != nil {
			httpx.Error(w, http.StatusUnauthorized, "unauthorized", err.Error())
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), claimsKey, claims)))
	})
}

func RequireAdmin(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, ok := FromContext(r.Context())
		if !ok {
			httpx.Error(w, http.StatusUnauthorized, "unauthorized", "missing auth context")
			return
		}
		if !c.IsAdmin() {
			httpx.Error(w, http.StatusForbidden, "forbidden", "HR administrator role required")
			return
		}
		next.ServeHTTP(w, r)
	})
}

func RequirePermission(perm string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			c, ok := FromContext(r.Context())
			if !ok {
				httpx.Error(w, http.StatusUnauthorized, "unauthorized", "missing auth context")
				return
			}
			if c.IsAdmin() {
				next.ServeHTTP(w, r)
				return
			}
			for _, p := range c.Permissions {
				if p == perm {
					next.ServeHTTP(w, r)
					return
				}
			}
			httpx.Error(w, http.StatusForbidden, "forbidden", "insufficient permission: "+perm)
		})
	}
}

func (s *Service) HandleLogin(w http.ResponseWriter, r *http.Request) {
	var req struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := httpx.Decode(r, &req); err != nil || req.Email == "" || req.Password == "" {
		httpx.Error(w, http.StatusBadRequest, "invalid_request", "email and password are required")
		return
	}

	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		host = r.RemoteAddr
	}
	if !s.limiter.allow("ip:"+host) || !s.limiter.allow("pair:"+host+":"+strings.ToLower(req.Email)) {
		httpx.Error(w, http.StatusTooManyRequests, "rate_limited", "too many login attempts; please try again later")
		return
	}

	pair, err := s.Login(r.Context(), req.Email, req.Password, r.UserAgent())
	if err != nil {
		httpx.Error(w, http.StatusUnauthorized, "invalid_credentials", err.Error())
		return
	}
	httpx.JSON(w, http.StatusOK, pair)
}

func (s *Service) HandleRefresh(w http.ResponseWriter, r *http.Request) {
	var req struct {
		RefreshToken string `json:"refresh_token"`
	}
	if err := httpx.Decode(r, &req); err != nil || req.RefreshToken == "" {
		httpx.Error(w, http.StatusBadRequest, "invalid_request", "refresh_token is required")
		return
	}
	pair, err := s.Refresh(r.Context(), req.RefreshToken, r.UserAgent())
	if err != nil {
		httpx.Error(w, http.StatusUnauthorized, "invalid_refresh_token", err.Error())
		return
	}
	httpx.JSON(w, http.StatusOK, pair)
}

func (s *Service) HandleMe(w http.ResponseWriter, r *http.Request) {
	c, _ := FromContext(r.Context())
	httpx.JSON(w, http.StatusOK, c)
}

func sha256Hex(v string) string {
	sum := sha256.Sum256([]byte(v))
	return hex.EncodeToString(sum[:])
}

func randomToken(n int) string {
	b := make([]byte, n)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}
