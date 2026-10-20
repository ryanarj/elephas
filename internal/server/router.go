package server

import (
	"database/sql"
	"net/http"

	"elephas/internal/auth"
	"elephas/internal/handler"
	"elephas/internal/llm"
	"elephas/internal/metrics"
	"elephas/internal/middleware"
	"elephas/internal/repository"
	"elephas/internal/subscription"
)

type RouterOptions struct {
	PetRepo           *repository.PetRepository
	CheckInRepo       *repository.CheckInRepository
	IncidentRepo      *repository.IncidentRepository
	TrainingRepo      *repository.TrainingRepository
	ConvRepo          *repository.ConversationRepository
	MemoryRepo        *repository.MemoryRepository
	LifetimeRepo      *repository.LifetimeRepository
	UserRepo          *repository.UserRepository
	HouseholdRepo     *repository.HouseholdRepository
	SubRepo           *repository.SubscriptionRepository
	CatalogRepo       *repository.TierCatalogRepository
	UsageRepo         *repository.UsageCounterRepository
	NotificationRepo  *repository.NotificationRepository
	StoreKitVerifier  subscription.StoreKitVerifier
	AppEnv            string
	AppleBundleID     string
	TokenVerifier     auth.TokenVerifier
	IdentityCache     *auth.IdentityCache
	RateLimiter       *middleware.RateLimiter
	LLMClient         llm.Client
	AuthDevMode       bool
	AuthWebhookSecret string
	Metrics           *metrics.Metrics
	MetricsUser       string
	MetricsPassword   string
	MetricsPath       string
}

func NewRouter(db *sql.DB) http.Handler {
	return NewRouterWithOptions(db, RouterOptions{
		PetRepo:          repository.NewPetRepository(db),
		CheckInRepo:      repository.NewCheckInRepository(db),
		IncidentRepo:     repository.NewIncidentRepository(db),
		TrainingRepo:     repository.NewTrainingRepository(db),
		ConvRepo:         repository.NewConversationRepository(db),
		MemoryRepo:       repository.NewMemoryRepository(db),
		LifetimeRepo:     repository.NewLifetimeRepository(db),
		UserRepo:         repository.NewUserRepository(db),
		HouseholdRepo:    repository.NewHouseholdRepository(db),
		SubRepo:          repository.NewSubscriptionRepository(db),
		CatalogRepo:      repository.NewTierCatalogRepository(db),
		UsageRepo:        repository.NewUsageCounterRepository(db),
		NotificationRepo: repository.NewNotificationRepository(db),
		AppEnv:           "development",
		AuthDevMode:      true,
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

	userRepo := opts.UserRepo
	if userRepo == nil && db != nil {
		userRepo = repository.NewUserRepository(db)
	}

	subRepo := opts.SubRepo
	if subRepo == nil && db != nil {
		subRepo = repository.NewSubscriptionRepository(db)
	}

	catalogRepo := opts.CatalogRepo
	if catalogRepo == nil && db != nil {
		catalogRepo = repository.NewTierCatalogRepository(db)
	}

	usageRepo := opts.UsageRepo
	if usageRepo == nil && db != nil {
		usageRepo = repository.NewUsageCounterRepository(db)
	}

	notifRepo := opts.NotificationRepo
	if notifRepo == nil && db != nil {
		notifRepo = repository.NewNotificationRepository(db)
	}

	resolver := subscription.NewEntitlementResolver(subRepo, catalogRepo, usageRepo, userRepo)
	quotaSvc := subscription.NewQuotaService(usageRepo, userRepo, resolver)

	verifier := opts.StoreKitVerifier
	if verifier == nil {
		if opts.AppEnv != "production" {
			verifier, _ = subscription.NewDevMockStoreKitVerifier(opts.AppEnv)
		} else {
			verifier = subscription.NewAppleStoreKitVerifier(opts.AppEnv).WithBundleID(opts.AppleBundleID)
		}
	}

	processor := subscription.NewNotificationProcessor(notifRepo, subRepo, userRepo, verifier, resolver)

	petHandler := handler.NewPetHandler(opts.PetRepo).WithEntitlementResolver(resolver)
	checkInHandler := handler.NewCheckInHandler(opts.CheckInRepo).WithQuotaService(quotaSvc)
	incidentHandler := handler.NewIncidentHandler(opts.IncidentRepo)
	trainingHandler := handler.NewTrainingHandler(opts.TrainingRepo)
	analyticsHandler := handler.NewAnalyticsHandler(opts.PetRepo, opts.CheckInRepo, opts.IncidentRepo, opts.TrainingRepo).
		WithEntitlementResolver(resolver)

	lifetimeRepo := opts.LifetimeRepo
	if lifetimeRepo == nil && db != nil {
		lifetimeRepo = repository.NewLifetimeRepository(db)
	}
	lifetimeHandler := handler.NewLifetimeHandler(opts.PetRepo, lifetimeRepo, opts.CheckInRepo)

	convHandler := handler.NewConversationHandler(opts.ConvRepo, opts.MemoryRepo).
		WithLifetime(opts.PetRepo, lifetimeRepo).
		WithQuotaService(quotaSvc).
		WithLLM(opts.LLMClient)
	memoryHandler := handler.NewMemoryHandler(opts.MemoryRepo)

	householdRepo := opts.HouseholdRepo
	if householdRepo == nil && db != nil {
		householdRepo = repository.NewHouseholdRepository(db)
	}
	ownerHandler := handler.NewOwnerHandler(userRepo, householdRepo)

	subHandler := handler.NewSubscriptionHandler(resolver, subRepo, verifier, userRepo).
		WithNotificationProcessor(processor, opts.AppEnv)
	asnHandler := handler.NewAppStoreWebhookHandler(processor)

	identCache := opts.IdentityCache
	if identCache == nil {
		identCache = auth.NewIdentityCache(0)
	}

	webhookHandler := handler.NewAuthWebhookHandler(userRepo, identCache, opts.AuthWebhookSecret)

	mux := http.NewServeMux()

	// Metrics endpoint
	metricsPath := opts.MetricsPath
	if metricsPath == "" {
		metricsPath = "/metrics"
	}
	mux.Handle("GET "+metricsPath, m.MetricsHandler(opts.MetricsUser, opts.MetricsPassword))

	// Health check
	mux.HandleFunc("GET /health", handler.HealthCheckHandler(db))

	// Feature flags remote configuration endpoint
	mux.HandleFunc("GET /v1/config/features", func(w http.ResponseWriter, r *http.Request) {
		handler.RespondJSON(w, http.StatusOK, map[string]interface{}{
			"enableBreedScanner":  true,
			"enableHouseholdTeam": true,
		})
	})

	// Auth Webhook (for external IdPs)
	mux.HandleFunc("POST /v1/webhooks/auth", webhookHandler.HandleWebhook)

	// Owner Profile & Household Dynamics Endpoints
	mux.HandleFunc("GET /v1/users/me/profile", ownerHandler.GetProfile)
	mux.HandleFunc("PATCH /v1/users/me/profile", ownerHandler.PatchProfile)
	mux.HandleFunc("GET /v1/users/me/household", ownerHandler.GetHousehold)
	mux.HandleFunc("PUT /v1/users/me/household", ownerHandler.PutHousehold)
	mux.HandleFunc("GET /v1/users/me/emergency-contacts", ownerHandler.GetEmergencyContacts)
	mux.HandleFunc("PUT /v1/users/me/emergency-contacts", ownerHandler.PutEmergencyContacts)
	mux.HandleFunc("GET /v1/users/me/caregivers", ownerHandler.ListCaregivers)
	mux.HandleFunc("POST /v1/users/me/caregivers", ownerHandler.AddCaregiver)
	mux.HandleFunc("DELETE /v1/users/me/caregivers/{caregiver_id}", ownerHandler.DeleteCaregiver)
	mux.HandleFunc("GET /v1/users/me/aggregate-stats", ownerHandler.GetAggregateStats)

	// Pet Endpoints
	mux.HandleFunc("POST /v1/pets", petHandler.CreatePet)
	mux.HandleFunc("GET /v1/pets", petHandler.ListPets)
	mux.HandleFunc("GET /v1/pets/{pet_id}", petHandler.GetPet)
	mux.HandleFunc("PUT /v1/pets/{pet_id}", petHandler.UpdatePet)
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
	mux.HandleFunc("GET /api/v1/pets/{pet_id}/clinical-report/pdf", analyticsHandler.GetClinicalReportPDF)

	// Subscription & Entitlement Endpoints
	mux.HandleFunc("GET /v1/users/me/entitlements", subHandler.GetEntitlements)
	mux.HandleFunc("POST /v1/subscriptions/verify", subHandler.VerifyTransaction)
	mux.HandleFunc("GET /v1/subscriptions/history", subHandler.GetHistory)
	mux.HandleFunc("POST /admin/users/{user_id}/comp", subHandler.AdminCompGrant)
	mux.HandleFunc("POST /v1/webhooks/appstore", asnHandler.HandleWebhook)
	if opts.AppEnv != "production" {
		mux.HandleFunc("POST /v1/dev/apple-simulator/event", subHandler.SimulateAppleEvent)
	}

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
	// Incoming -> RequestID -> Metrics -> Logging -> RateLimit -> Recovery -> Auth -> Handlers
	var h http.Handler = mux

	authCfg := middleware.AuthConfig{
		Verifier:    opts.TokenVerifier,
		UserRepo:    userRepo,
		Cache:       identCache,
		DevMode:     opts.AuthDevMode,
		PublicPaths: []string{"/health", metricsPath, "/v1/webhooks", "/v1/config"},
	}
	h = middleware.NewAuthMiddleware(authCfg)(h)
	h = middleware.RecoveryMiddlewareWithMetrics(m)(h)

	if opts.RateLimiter != nil {
		h = middleware.RateLimitMiddleware(opts.RateLimiter, "/health", metricsPath)(h)
	}

	h = middleware.LoggingMiddleware(nil)(h)
	h = middleware.MetricsMiddleware(m, metricsPath)(h)
	h = middleware.RequestIDMiddleware(h)

	return h
}
