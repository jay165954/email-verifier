package middleware

import (
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"
)

type clientLimiter struct {
	tokens     float64
	lastRefill time.Time
}

// RateLimiter enforces per-client request limits using the Token Bucket algorithm
type RateLimiter struct {
	rpm        int
	ratePerSec float64
	burst      float64
	clients    map[string]*clientLimiter
	mu         sync.Mutex
}

// NewRateLimiter creates an initialized rate limiter
func NewRateLimiter(rpm int) *RateLimiter {
	if rpm <= 0 {
		rpm = 120
	}
	rate := float64(rpm) / 60.0
	burst := float64(rpm) / 4.0 // Allow short burst
	if burst < 5 {
		burst = 5
	}

	rl := &RateLimiter{
		rpm:        rpm,
		ratePerSec: rate,
		burst:      burst,
		clients:    make(map[string]*clientLimiter),
	}

	// Background cleanup of stale clients
	go rl.cleanupRoutine()

	return rl
}

func (rl *RateLimiter) allow(clientKey string) (bool, int, int64) {
	rl.mu.Lock()
	defer rl.mu.Unlock()

	now := time.Now()
	limiter, exists := rl.clients[clientKey]
	if !exists {
		rl.clients[clientKey] = &clientLimiter{
			tokens:     rl.burst - 1,
			lastRefill: now,
		}
		remaining := int(rl.burst - 1)
		reset := now.Add(time.Minute).Unix()
		return true, remaining, reset
	}

	// Refill tokens based on elapsed duration
	elapsed := now.Sub(limiter.lastRefill).Seconds()
	limiter.tokens += elapsed * rl.ratePerSec
	if limiter.tokens > rl.burst {
		limiter.tokens = rl.burst
	}
	limiter.lastRefill = now

	reset := now.Add(time.Minute).Unix()

	if limiter.tokens >= 1.0 {
		limiter.tokens -= 1.0
		remaining := int(limiter.tokens)
		return true, remaining, reset
	}

	return false, 0, reset
}

func (rl *RateLimiter) cleanupRoutine() {
	ticker := time.NewTicker(5 * time.Minute)
	defer ticker.Stop()

	for range ticker.C {
		rl.mu.Lock()
		cutoff := time.Now().Add(-10 * time.Minute)
		for k, v := range rl.clients {
			if v.lastRefill.Before(cutoff) {
				delete(rl.clients, k)
			}
		}
		rl.mu.Unlock()
	}
}

// Handler returns rate-limiting middleware with standard HTTP headers
func (rl *RateLimiter) Handler(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		// Determine client identifier: API key prefix or remote IP
		clientKey := r.Header.Get("X-API-Key")
		if clientKey == "" {
			if auth := r.Header.Get("Authorization"); strings.HasPrefix(auth, "Bearer vfy_") {
				clientKey = strings.TrimPrefix(auth, "Bearer ")
			}
		}
		if clientKey != "" {
			// Key by prefix for privacy
			if len(clientKey) > 12 {
				clientKey = clientKey[:12]
			}
		} else {
			clientKey = strings.Split(r.RemoteAddr, ":")[0]
		}

		allowed, remaining, reset := rl.allow(clientKey)

		// Inject standard rate limit telemetry headers
		w.Header().Set("X-RateLimit-Limit", fmt.Sprintf("%d", rl.rpm))
		w.Header().Set("X-RateLimit-Remaining", fmt.Sprintf("%d", remaining))
		w.Header().Set("X-RateLimit-Reset", fmt.Sprintf("%d", reset))

		if !allowed {
			w.Header().Set("Retry-After", "60")
			RespondErrorCode(w, r, http.StatusTooManyRequests, "RATE_LIMIT_EXCEEDED", "Rate limit exceeded. Please throttle your requests.")
			return
		}

		next.ServeHTTP(w, r)
	})
}
