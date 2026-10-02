package main

import (
	"context"
	"errors"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"elephas/internal/config"
	"elephas/internal/database"
	"elephas/internal/logger"
	"elephas/internal/repository"
	"elephas/internal/server"
)

func main() {
	cfg := config.LoadConfig()
	l := logger.Init(cfg.LogLevel, cfg.LogFormat)

	l.Info("Starting TheraPet Backend API",
		"port", cfg.Port,
		"log_level", cfg.LogLevel,
		"log_format", cfg.LogFormat,
	)

	l.Info("Connecting to database...")
	db, err := database.Connect(cfg.DatabaseURL)
	if err != nil {
		l.Warn("Database connection failed. Running in mock/standalone mode if DB unavailable", "error", err)
	} else {
		defer db.Close()
		l.Info("Database connection established successfully")

		if err := database.RunMigrations(db, "migrations"); err != nil {
			l.Warn("Automatic database migration warning", "error", err)
		} else {
			l.Info("Database migrations verified and up to date")
		}
	}

	handlerStack := server.NewRouterWithOptions(db, server.RouterOptions{
		PetRepo:         repository.NewPetRepository(db),
		CheckInRepo:     repository.NewCheckInRepository(db),
		IncidentRepo:    repository.NewIncidentRepository(db),
		TrainingRepo:    repository.NewTrainingRepository(db),
		ConvRepo:        repository.NewConversationRepository(db),
		MemoryRepo:      repository.NewMemoryRepository(db),
		LifetimeRepo:    repository.NewLifetimeRepository(db),
		MetricsUser:     cfg.MetricsUser,
		MetricsPassword: cfg.MetricsPassword,
		MetricsPath:     cfg.MetricsPath,
	})

	srv := &http.Server{
		Addr:         ":" + cfg.Port,
		Handler:      handlerStack,
		ReadTimeout:  15 * time.Second,
		WriteTimeout: 60 * time.Second, // Long timeout for SSE stream
	}

	// Server startup in background goroutine
	go func() {
		l.Info("TheraPet Backend API listening", "addr", srv.Addr)
		if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			l.Error("Server failed to listen and serve", "error", err)
			os.Exit(1)
		}
	}()

	// Graceful shutdown on SIGINT/SIGTERM
	stop := make(chan os.Signal, 1)
	signal.Notify(stop, os.Interrupt, syscall.SIGTERM)
	<-stop

	l.Info("Shutting down server gracefully...")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := srv.Shutdown(ctx); err != nil {
		l.Error("Server forced shutdown", "error", err)
		os.Exit(1)
	}

	l.Info("Server stopped clean")
}
