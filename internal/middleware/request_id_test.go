package middleware

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"elephas/internal/logger"
)

func TestRequestIDMiddleware_Generated(t *testing.T) {
	var capturedID string
	handler := RequestIDMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		capturedID = logger.GetRequestID(r.Context())
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest("GET", "/test", nil)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if capturedID == "" {
		t.Fatalf("Expected non-empty generated request ID")
	}

	headerID := rec.Header().Get(HeaderXRequestID)
	if headerID != capturedID {
		t.Errorf("Expected response header '%s', got '%s'", capturedID, headerID)
	}
}

func TestRequestIDMiddleware_Preserved(t *testing.T) {
	existingID := "custom-req-id-12345"
	var capturedID string
	handler := RequestIDMiddleware(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		capturedID = logger.GetRequestID(r.Context())
		w.WriteHeader(http.StatusOK)
	}))

	req := httptest.NewRequest("GET", "/test", nil)
	req.Header.Set(HeaderXRequestID, existingID)
	rec := httptest.NewRecorder()

	handler.ServeHTTP(rec, req)

	if capturedID != existingID {
		t.Errorf("Expected request ID to be preserved as '%s', got '%s'", existingID, capturedID)
	}

	headerID := rec.Header().Get(HeaderXRequestID)
	if headerID != existingID {
		t.Errorf("Expected response header to be preserved as '%s', got '%s'", existingID, headerID)
	}
}
