package server

import (
	"database/sql"
	"net/http"

	"elephas/internal/handler"
	"elephas/internal/metrics"
	"elephas/internal/middleware"
	"elephas/internal/repository"
)

type RouterOptions struct {
	PetRepo         *repository.PetRepository
	CheckInRepo     *repository.CheckInRepository
	IncidentRepo    *repository.IncidentRepository
	TrainingRepo    *repository.TrainingRepository
	ConvRepo        *repository.ConversationRepository
	MemoryRepo      *repository.MemoryRepository
	LifetimeRepo    *repository.LifetimeRepository
	Metrics         *metrics.Metrics
	MetricsUser     string
	MetricsPassword string
	MetricsPath     string
}

func NewRouter(db *sql.DB) http.Handler {
	return NewRouterWithOptions(db, RouterOptions{
		PetRepo:      repository.NewPetRepository(db),
		CheckInRepo:  repository.NewCheckInRepository(db),
		IncidentRepo: repository.NewIncidentRepository(db),
		TrainingRepo: repository.NewTrainingRepository(db),
		ConvRepo:     repository.NewConversationRepository(db),
		MemoryRepo:   repository.NewMemoryRepository(db),
		LifetimeRepo: repository.NewLifetimeRepository(db),
	})
}

func NewRouterWithOptions(db *sql.DB, opts RouterOptions) http.Handler {
	m := opts.Metrics
	if m == nil {
		m = metrics.NewMetrics()
	}
	if db != nil {
		m.RegisterDBStats(db)
	}

	petHandler := handler.NewPetHandler(opts.PetRepo)
	checkInHandler := handler.NewCheckInHandler(opts.CheckInRepo)
	incidentHandler := handler.NewIncidentHandler(opts.IncidentRepo)
	trainingHandler := handler.NewTrainingHandler(opts.TrainingRepo)
	analyticsHandler := handler.NewAnalyticsHandler(opts.PetRepo, opts.CheckInRepo, opts.IncidentRepo, opts.TrainingRepo)
	lifetimeRepo := opts.LifetimeRepo
	if lifetimeRepo == nil && db != nil {
		lifetimeRepo = repository.NewLifetimeRepository(db)
	}
	lifetimeHandler := handler.NewLifetimeHandler(opts.PetRepo, lifetimeRepo, opts.CheckInRepo)
	convHandler := handler.NewConversationHandler(opts.ConvRepo, opts.MemoryRepo).
		WithLifetime(opts.PetRepo, lifetimeRepo)
	memoryHandler := handler.NewMemoryHandler(opts.MemoryRepo)

	mux := http.NewServeMux()

	// Metrics endpoint
	metricsPath := opts.MetricsPath
	if metricsPath == "" {
		metricsPath = "/metrics"
	}
	mux.Handle("GET "+metricsPath, m.MetricsHandler(opts.MetricsUser, opts.MetricsPassword))

	// Health check
	mux.HandleFunc("GET /health", handler.HealthCheckHandler(db))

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

	// Lifetime Experience Endpoints
	mux.HandleFunc("GET /api/v1/pets/{pet_id}/lifetime/summary", lifetimeHandler.GetLifetimeSummary)
	mux.HandleFunc("GET /api/v1/pets/{pet_id}/lifetime/badges", lifetimeHandler.GetLifetimeBadges)
	mux.HandleFunc("POST /api/v1/pets/{pet_id}/lifetime/badges/{badge_id}/unlock", lifetimeHandler.UnlockBadge)
	mux.HandleFunc("GET /api/v1/pets/{pet_id}/lifetime/timeline", lifetimeHandler.GetLifetimeTimeline)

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

	// Middleware pipeline:
	// Incoming -> RequestID -> Metrics -> Logging -> Recovery -> Auth -> Handlers
	var handler http.Handler = mux
	handler = middleware.AuthMiddleware(handler)
	handler = middleware.RecoveryMiddlewareWithMetrics(m)(handler)
	handler = middleware.LoggingMiddleware(nil)(handler)
	handler = middleware.MetricsMiddleware(m, metricsPath)(handler)
	handler = middleware.RequestIDMiddleware(handler)

	return handler
}
