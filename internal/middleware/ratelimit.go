package middleware

import (
	"fmt"
	"net"
	"net/http"
	"strings"
	"sync"
	"time"
)

type rateBucket struct {
	tokens     float64
	lastRefill time.Time
}

// RateLimiter implements an in-memory token-bucket rate limiter.
type RateLimiter struct {
	mu           sync.Mutex
	buckets      map[string]*rateBucket
	ratePerSec   float64
	capacity     float64
	cleanupEvery time.Duration
	lastCleanup  time.Time
}

// NewRateLimiter creates a RateLimiter that allows 'capacity' burst and refills at 'ratePerMin' tokens/min.
func NewRateLimiter(ratePerMin int, capacity int) *RateLimiter {
	if ratePerMin <= 0 {
		ratePerMin = 120
	}
	if capacity <= 0 {
		capacity = 60
	}
	return &RateLimiter{
		buckets:      make(map[string]*rateBucket),
		ratePerSec:   float64(ratePerMin) / 60.0,
		capacity:     float64(capacity),
		cleanupEvery: 5 * time.Minute,
		lastCleanup:  time.Now(),
	}
}

// Allow checks if the given key has sufficient tokens and consumes one.
func (rl *RateLimiter) Allow(key string) (bool, int, time.Duration) {
	rl.mu.Lock()
	defer rl.mu.Unlock()

	now := time.Now()

	// Periodic cleanup of idle buckets to prevent memory leak
	if now.Sub(rl.lastCleanup) > rl.cleanupEvery {
		for k, b := range rl.buckets {
			if now.Sub(b.lastRefill) > 10*time.Minute {
				delete(rl.buckets, k)
			}
		}
		rl.lastCleanup = now
	}

	b, exists := rl.buckets[key]
	if !exists {
		b = &rateBucket{
			tokens:     rl.capacity,
			lastRefill: now,
		}
		rl.buckets[key] = b
	} else {
		// Refill tokens based on elapsed time
		elapsed := now.Sub(b.lastRefill).Seconds()
		b.tokens += elapsed * rl.ratePerSec
		if b.tokens > rl.capacity {
			b.tokens = rl.capacity
		}
		b.lastRefill = now
	}

	if b.tokens >= 1.0 {
		b.tokens -= 1.0
		remaining := int(b.tokens)
		return true, remaining, 0
	}

	// Calculate wait time until 1 token is available
	missing := 1.0 - b.tokens
	retryAfter := time.Duration(missing/rl.ratePerSec*float64(time.Second)) + time.Second
	return false, 0, retryAfter
}

// RateLimitMiddleware enforces rate limiting per user ID or remote IP.
func RateLimitMiddleware(limiter *RateLimiter, exemptPaths ...string) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			path := r.URL.Path
			for _, exempt := range exemptPaths {
				if strings.HasPrefix(path, exempt) {
					next.ServeHTTP(w, r)
					return
				}
			}

			// Key by UserID if authenticated, otherwise fallback to remote IP
			key := GetUserID(r)
			if key == "" || key == "usr_99XBYZ000000000000000000" {
				host, _, err := net.SplitHostPort(r.RemoteAddr)
				if err != nil {
					key = r.RemoteAddr
				} else {
					key = host
				}
			}

			allowed, remaining, retryAfter := limiter.Allow(key)

			w.Header().Set("X-RateLimit-Limit", fmt.Sprintf("%.0f", limiter.capacity))
			w.Header().Set("X-RateLimit-Remaining", fmt.Sprintf("%d", remaining))

			if !allowed {
				retrySeconds := int(retryAfter.Seconds())
				if retrySeconds <= 0 {
					retrySeconds = 1
				}
				w.Header().Set("Retry-After", fmt.Sprintf("%d", retrySeconds))
				w.Header().Set("Content-Type", "application/problem+json")
				w.WriteHeader(http.StatusTooManyRequests)
				_, _ = w.Write([]byte(fmt.Sprintf(
					`{"type":"about:blank","title":"Too Many Requests","status":429,"detail":"Rate limit exceeded. Try again in %d seconds."}`,
					retrySeconds,
				)))
				return
			}

			next.ServeHTTP(w, r)
		})
	}
}
