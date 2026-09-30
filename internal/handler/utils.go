package handler

import (
	"encoding/json"
	"net/http"

	"elephas/internal/logger"
)

func RespondJSON(w http.ResponseWriter, status int, data interface{}) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	if data != nil {
		_ = json.NewEncoder(w).Encode(data)
	}
}

func RespondError(w http.ResponseWriter, status int, message string) {
	RespondJSON(w, status, map[string]string{
		"error": message,
	})
}

// RespondErrorWithLog logs client/server errors with the contextual logger before sending the response.
func RespondErrorWithLog(r *http.Request, w http.ResponseWriter, status int, clientMessage string, err error) {
	if r != nil {
		l := logger.FromContext(r.Context())
		errStr := clientMessage
		if err != nil {
			errStr = err.Error()
		}

		if status >= 500 {
			l.Error("Handler internal error",
				"status", status,
				"error", errStr,
				"path", r.URL.Path,
				"method", r.Method,
			)
		} else if status >= 400 {
			l.Warn("Handler client error",
				"status", status,
				"error", errStr,
				"path", r.URL.Path,
				"method", r.Method,
			)
		}
	}
	RespondError(w, status, clientMessage)
}
