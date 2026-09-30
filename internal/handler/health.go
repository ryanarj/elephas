package handler

import (
	"database/sql"
	"net/http"
	"time"
)

func HealthCheckHandler(db *sql.DB) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		status := "ok"
		if db != nil {
			if err := db.Ping(); err != nil {
				status = "db_unreachable"
			}
		} else {
			status = "no_db"
		}
		RespondJSON(w, http.StatusOK, map[string]string{
			"status": status,
			"time":   time.Now().Format(time.RFC3339),
		})
	}
}
