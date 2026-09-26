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
	"elephas/internal/handler"
	"elephas/internal/middleware"
	"elephas/internal/repository"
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

	// Initialize Repositories (support nil db gracefully or live db)
	petRepo := repository.NewPetRepository(db)
	checkInRepo := repository.NewCheckInRepository(db)
	incidentRepo := repository.NewIncidentRepository(db)
	trainingRepo := repository.NewTrainingRepository(db)
	convRepo := repository.NewConversationRepository(db)
	memoryRepo := repository.NewMemoryRepository(db)

	// Initialize Handlers
	petHandler := handler.NewPetHandler(petRepo)
	checkInHandler := handler.NewCheckInHandler(checkInRepo)
	incidentHandler := handler.NewIncidentHandler(incidentRepo)
	trainingHandler := handler.NewTrainingHandler(trainingRepo)
	analyticsHandler := handler.NewAnalyticsHandler(petRepo, checkInRepo, incidentRepo, trainingRepo)
	convHandler := handler.NewConversationHandler(convRepo, memoryRepo)
	memoryHandler := handler.NewMemoryHandler(memoryRepo)

	// Setup Router with Go 1.22+ Mux
	mux := http.NewServeMux()

	// Health check
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, r *http.Request) {
		status := "ok"
		if db != nil {
			if err := db.Ping(); err != nil {
				status = "db_unreachable"
			}
		} else {
			status = "no_db"
		}
		handler.RespondJSON(w, http.StatusOK, map[string]string{
			"status": status,
			"time":   time.Now().Format(time.RFC3339),
		})
	})

	// Pet Endpoints
	mux.HandleFunc("POST /v1/pets", petHandler.CreatePet)
	mux.HandleFunc("GET /v1/pets", petHandler.ListPets)
	mux.HandleFunc("GET /v1/pets/{pet_id}", petHandler.GetPet)
	mux.HandleFunc("DELETE /v1/pets/{pet_id}", petHandler.DeletePet)

	// Metrics & Events Endpoints
	mux.HandleFunc("POST /api/v1/check-ins", checkInHandler.PostCheckIn)
	mux.HandleFunc("POST /api/v1/incidents", incidentHandler.PostIncident)
	mux.HandleFunc("POST /api/v1/training-sessions", trainingHandler.PostTrainingSession)

	// Analytics & Clinical Endpoints
	mux.HandleFunc("GET /api/v1/pets/{pet_id}/metrics/summary", analyticsHandler.GetMetricsSummary)
	mux.HandleFunc("GET /api/v1/pets/{pet_id}/analytics/fas-trend", analyticsHandler.GetFASTrend)
	mux.HandleFunc("GET /api/v1/pets/{pet_id}/analytics/trigger-frequency", analyticsHandler.GetTriggerFrequency)
	mux.HandleFunc("GET /api/v1/pets/{pet_id}/clinical-report", analyticsHandler.GetClinicalReport)

	// Conversations & SSE Messages Endpoints
	mux.HandleFunc("POST /v1/conversations", convHandler.CreateConversation)
	mux.HandleFunc("GET /v1/conversations", convHandler.ListConversations)
	mux.HandleFunc("DELETE /v1/conversations/{conversation_id}", convHandler.DeleteConversation)
	mux.HandleFunc("GET /v1/conversations/{conversation_id}/messages", convHandler.GetMessages)
	mux.HandleFunc("POST /v1/conversations/{conversation_id}/messages", convHandler.PostMessageStream)
	mux.HandleFunc("POST /v1/conversations/{conversation_id}/attachments", convHandler.GenerateAttachmentURL)

	// Memory Endpoints
	mux.HandleFunc("GET /v1/pets/{pet_id}/memories", memoryHandler.GetMemories)
	mux.HandleFunc("PUT /v1/memories/{memory_id}", memoryHandler.PutMemory)
	mux.HandleFunc("DELETE /v1/memories/{memory_id}", memoryHandler.DeleteMemory)

	// Wrap in middleware
	handlerStack := middleware.AuthMiddleware(mux)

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
