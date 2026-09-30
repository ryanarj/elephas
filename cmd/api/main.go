package main

import (
	"context"
	"errors"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"elephas/internal/config"
	"elephas/internal/database"
	"elephas/internal/server"
)

func main() {
	cfg := config.LoadConfig()

	log.Println("Connecting to database...")
	db, err := database.Connect(cfg.DatabaseURL)
	if err != nil {
		log.Printf("Warning: Database connection failed: %v. Running in mock/standalone mode if DB unavailable.\n", err)
	} else {
		defer db.Close()
		log.Println("Database connection established.")
	}

	handlerStack := server.NewRouter(db)

	server := &http.Server{
		Addr:         ":" + cfg.Port,
		Handler:      handlerStack,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 60 * time.Second, // Long timeout for SSE stream
	}

	// Server startup in background goroutine
	go func() {
		log.Printf("TheraPet Backend API listening on port %s...\n", cfg.Port)
		if err := server.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			log.Fatalf("Server failed: %v", err)
		}
	}()

	// Graceful shutdown on SIGINT/SIGTERM
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	<-stop

	log.Println("Shutting down server gracefully...")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := server.Shutdown(ctx); err != nil {
		log.Fatalf("Server forced shutdown: %v", err)
	}

	log.Println("Server stopped clean.")
}
