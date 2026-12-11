package middleware

import (
	"net"
	"net/http"
	"strconv"
	"sync"
	"time"

	"github.com/danday-git/hris-platform/internal/config"
	httptransport "github.com/danday-git/hris-platform/internal/transport/http"
	"golang.org/x/time/rate"
)

type visitor struct {
	limiter  *rate.Limiter
	lastSeen time.Time
}

// RateLimit enforces a per-peer-IP token bucket limiter with bounded memory eviction.
func RateLimit(cfg config.RateLimitConfig) func(http.Handler) http.Handler {
	if !cfg.Enabled {
		return func(next http.Handler) http.Handler { return next }
	}

	var (
		mu       sync.Mutex
		visitors = make(map[string]*visitor)
	)

	getLimiter := func(ip string) *rate.Limiter {
		now := time.Now()
		mu.Lock()
		defer mu.Unlock()

		// Evict stale entries when the map grows past 1024 keys.
		if len(visitors) > 1024 {
			cutoff := now.Add(-cfg.Window)
			for k, v := range visitors {
				if v.lastSeen.Before(cutoff) {
					delete(visitors, k)
				}
			}
		}

		v, ok := visitors[ip]
		if !ok {
			v = &visitor{
				limiter: rate.NewLimiter(rate.Limit(cfg.RequestsPerSecond), cfg.Burst),
			}
			visitors[ip] = v
		}
		v.lastSeen = now
		return v.limiter
	}

	limitStr := strconv.Itoa(cfg.Burst)

	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			ip := peerIP(r.RemoteAddr)
			lim := getLimiter(ip)
			w.Header().Set("X-RateLimit-Limit", limitStr)
			if !lim.Allow() {
				w.Header().Set("X-RateLimit-Remaining", "0")
				w.Header().Set("Retry-After", "1")
				httptransport.WriteError(
					w,
					r,
					http.StatusTooManyRequests,
					"RATE_LIMITED",
					"Too many requests. Please retry shortly.",
					nil,
				)
				return
			}
			next.ServeHTTP(w, r)
		})
	}
}

func peerIP(remoteAddr string) string {
	host, _, err := net.SplitHostPort(remoteAddr)
	if err != nil {
		return remoteAddr
	}
	return host
}
