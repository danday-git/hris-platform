package security

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"
)

// LoginGuard enforces per-IP login rate limiting and per-account lockout after repeated failures.
// Uses Redis when available for multi-instance consistency, with an in-memory fallback for tests.
type LoginGuard struct {
	redis                *redis.Client
	maxAttempts          int
	lockoutWindow        time.Duration
	lockoutDuration      time.Duration
	rateLimitMax         int
	rateLimitWindow      time.Duration

	mu          sync.Mutex
	attempts    map[string][]time.Time
	lockedUntil map[string]time.Time
	ipHits      map[string][]time.Time
}

func NewLoginGuard(
	redisClient *redis.Client,
	maxAttempts int,
	lockoutWindow, lockoutDuration time.Duration,
	rateLimitMax int,
	rateLimitWindow time.Duration,
) *LoginGuard {
	return &LoginGuard{
		redis:           redisClient,
		maxAttempts:     maxAttempts,
		lockoutWindow:   lockoutWindow,
		lockoutDuration: lockoutDuration,
		rateLimitMax:    rateLimitMax,
		rateLimitWindow: rateLimitWindow,
		attempts:        make(map[string][]time.Time),
		lockedUntil:     make(map[string]time.Time),
		ipHits:          make(map[string][]time.Time),
	}
}

// CheckLoginRateLimit enforces per-IP login attempt limits. Returns false if rate limited.
func (g *LoginGuard) CheckLoginRateLimit(ctx context.Context, ip string) bool {
	if ip == "" {
		ip = "unknown"
	}
	if g.redis != nil {
		key := "iam:login_rl:" + ip
		n, err := g.redis.Incr(ctx, key).Result()
		if err == nil {
			if n == 1 {
				_ = g.redis.Expire(ctx, key, g.rateLimitWindow).Err()
			}
			return int(n) <= g.rateLimitMax
		}
	}

	now := time.Now()
	cutoff := now.Add(-g.rateLimitWindow)
	g.mu.Lock()
	defer g.mu.Unlock()
	hits := pruneTimes(g.ipHits[ip], cutoff)
	if len(hits) >= g.rateLimitMax {
		g.ipHits[ip] = hits
		return false
	}
	g.ipHits[ip] = append(hits, now)
	return true
}

// IsAccountLocked returns true and the remaining lockout duration if the account is currently locked.
func (g *LoginGuard) IsAccountLocked(ctx context.Context, accountKey string) (bool, time.Duration) {
	k := strings.ToLower(strings.TrimSpace(accountKey))
	if g.redis != nil {
		ttl, err := g.redis.TTL(ctx, "iam:lockout:"+k).Result()
		if err == nil && ttl > 0 {
			return true, ttl
		}
	}

	g.mu.Lock()
	defer g.mu.Unlock()
	if until, ok := g.lockedUntil[k]; ok {
		if rem := time.Until(until); rem > 0 {
			return true, rem
		}
		delete(g.lockedUntil, k)
	}
	return false, 0
}

// RecordLoginFailure increments failed login attempts and locks the account when threshold is reached.
// Returns true if this failure triggered a lockout.
func (g *LoginGuard) RecordLoginFailure(ctx context.Context, accountKey string) bool {
	k := strings.ToLower(strings.TrimSpace(accountKey))
	if g.redis != nil {
		failKey := "iam:login_fail:" + k
		n, err := g.redis.Incr(ctx, failKey).Result()
		if err == nil {
			if n == 1 {
				_ = g.redis.Expire(ctx, failKey, g.lockoutWindow).Err()
			}
			if int(n) >= g.maxAttempts {
				_ = g.redis.Set(ctx, "iam:lockout:"+k, "1", g.lockoutDuration).Err()
				_ = g.redis.Del(ctx, failKey).Err()
				return true
			}
			return false
		}
	}

	now := time.Now()
	cutoff := now.Add(-g.lockoutWindow)
	g.mu.Lock()
	defer g.mu.Unlock()
	list := append(pruneTimes(g.attempts[k], cutoff), now)
	if len(list) >= g.maxAttempts {
		delete(g.attempts, k)
		g.lockedUntil[k] = now.Add(g.lockoutDuration)
		return true
	}
	g.attempts[k] = list
	return false
}

// ClearLoginFailures resets failure counters after a successful authentication.
func (g *LoginGuard) ClearLoginFailures(ctx context.Context, accountKey string) {
	k := strings.ToLower(strings.TrimSpace(accountKey))
	if g.redis != nil {
		_ = g.redis.Del(ctx, "iam:login_fail:"+k, "iam:lockout:"+k).Err()
	}
	g.mu.Lock()
	defer g.mu.Unlock()
	delete(g.attempts, k)
	delete(g.lockedUntil, k)
}

func AccountKey(tenantSlug, email string) string {
	return fmt.Sprintf("%s:%s", strings.ToLower(strings.TrimSpace(tenantSlug)), strings.ToLower(strings.TrimSpace(email)))
}

func pruneTimes(ts []time.Time, cutoff time.Time) []time.Time {
	out := ts[:0]
	for _, t := range ts {
		if t.After(cutoff) {
			out = append(out, t)
		}
	}
	return out
}
