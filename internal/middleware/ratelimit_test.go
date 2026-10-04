package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestRateLimitMiddleware_AllowsWithinCapacity(t *testing.T) {
	limiter := NewRateLimiter(60, 5) // 5 burst
	middleware := RateLimitMiddleware(limiter)

	handler := middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	for i := 0; i < 5; i++ {
		req := httptest.NewRequest("GET", "/test", nil)
		req.RemoteAddr = "192.0.2.1:1234"
		rec := httptest.NewRecorder()

		handler.ServeHTTP(rec, req)

		if rec.Code != http.StatusOK {
			t.Fatalf("Request %d expected 200, got %d", i+1, rec.Code)
		}
	}
}

func TestRateLimitMiddleware_RejectsWhenExceeded(t *testing.T) {
	limiter := NewRateLimiter(60, 2) // 2 burst
	middleware := RateLimitMiddleware(limiter)

	handler := middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	for i := 0; i < 2; i++ {
		req := httptest.NewRequest("GET", "/test", nil)
		req.RemoteAddr = "192.0.2.2:1234"
		rec := httptest.NewRecorder()
		handler.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("Request %d expected 200, got %d", i+1, rec.Code)
		}
	}

	// 3rd request should be rejected with 429
	req := httptest.NewRequest("GET", "/test", nil)
	req.RemoteAddr = "192.0.2.2:1234"
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	if rec.Code != http.StatusTooManyRequests {
		t.Fatalf("Expected 429 Too Many Requests, got %d", rec.Code)
	}

	if rec.Header().Get("Retry-After") == "" {
		t.Errorf("Expected Retry-After header to be present")
	}
}

func TestRateLimitMiddleware_ExemptPaths(t *testing.T) {
	limiter := NewRateLimiter(60, 1)
	middleware := RateLimitMiddleware(limiter, "/health")

	handler := middleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))

	// Exhaust tokens on /test
	req := httptest.NewRequest("GET", "/test", nil)
	req.RemoteAddr = "192.0.2.3:1234"
	rec := httptest.NewRecorder()
	handler.ServeHTTP(rec, req)

	// Second request to /health should bypass rate limiting
	reqHealth := httptest.NewRequest("GET", "/health", nil)
	reqHealth.RemoteAddr = "192.0.2.3:1234"
	recHealth := httptest.NewRecorder()
	handler.ServeHTTP(recHealth, reqHealth)

	if recHealth.Code != http.StatusOK {
		t.Fatalf("Expected /health to bypass rate limit with 200, got %d", recHealth.Code)
	}
}
