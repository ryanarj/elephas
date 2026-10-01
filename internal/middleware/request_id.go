package middleware

import (
	"crypto/rand"
	"fmt"
	"net/http"
	"time"

	"elephas/internal/logger"
)

const HeaderXRequestID = "X-Request-ID"

// generateRequestID produces a pseudo-unique request ID with timestamp and random bytes.
func generateRequestID() string {
	b := make([]byte, 8)
	if _, err := rand.Read(b); err != nil {
		return fmt.Sprintf("req_%d", time.Now().UnixNano())
	}
	return fmt.Sprintf("req_%x", b)
}

// RequestIDMiddleware ensures each request has an X-Request-ID header and context value.
func RequestIDMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reqID := r.Header.Get(HeaderXRequestID)
		if reqID == "" {
			reqID = generateRequestID()
		}

		// Set header in response
		w.Header().Set(HeaderXRequestID, reqID)

		// Store in context
		ctx := logger.WithRequestID(r.Context(), reqID)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}
