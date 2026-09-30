package handler

import (
	"database/sql"
	"net/http"
	"time"

	"elephas/internal/logger"
)

func HealthCheckHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		l := logger.FromContext(r.Context())
		status := "ok"
		if db != nil {
			if err := db.Ping(); err != nil {
				status = "db_unreachable"
				l.Warn("Health check: database ping failed", "error", err.Error())
			} else {
				l.Debug("Health check: database ping succeeded")
			}
		} else {
			status = "no_db"
			l.Debug("Health check: running in standalone mode (no database)")
		}

		RespondJSON(w, http.StatusOK, map[string]string{
			"status": status,
			"time":   time.Now().Format(time.RFC3339),
		})
	}
}
