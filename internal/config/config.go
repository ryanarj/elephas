package config

import (
	"os"
	"strconv"
)

type Config struct {
	Port              string
	DatabaseURL       string
	JWTSecret         string
	LogLevel          string
	LogFormat         string
	MetricsUser       string
	MetricsPassword   string
	MetricsPath       string
	AuthMode          string // "local", "oidc", or "dev"
	AuthIssuer        string
	AuthAudience      string
	AuthJWKSURL       string
	AuthWebhookSecret string
	AuthDevMode       bool
	RateLimitPerMin   int
	RateLimitCapacity int
	DBMaxOpenConns    int
	DBMaxIdleConns    int
	LLMProvider       string // "mock", "openai", "gemini", or "auto"
	OpenAIAPIKey      string
	OpenAIBaseURL     string
	OpenAIFastModel   string
	OpenAIClinModel   string
	GeminiAPIKey      string
	GeminiBaseURL     string
	GeminiFastModel   string
	GeminiClinModel   string
	AppEnv            string
	AppleBundleID     string
}

func LoadConfig() *Config {
	port := os.Getenv("PORT")
	if port == "" {
		port = "8080"
	}

	dbURL := os.Getenv("DATABASE_URL")
	if dbURL == "" {
		dbURL = "postgres://postgres:postgres@localhost:5432/elephas_db?sslmode=disable"
	}

	jwtSecret := os.Getenv("JWT_SECRET")
	if jwtSecret == "" {
		jwtSecret = "super-secret-dev-key"
	}

	logLevel := os.Getenv("LOG_LEVEL")
	if logLevel == "" {
		logLevel = "info"
	}

	logFormat := os.Getenv("LOG_FORMAT")
	if logFormat == "" {
		logFormat = "text"
	}

	metricsUser := os.Getenv("METRICS_USER")
	metricsPassword := os.Getenv("METRICS_PASSWORD")
	metricsPath := os.Getenv("METRICS_PATH")
	if metricsPath == "" {
		metricsPath = "/metrics"
	}

	authMode := os.Getenv("AUTH_MODE")
	if authMode == "" {
		authMode = "local"
	}

	authIssuer := os.Getenv("AUTH_ISSUER")
	authAudience := os.Getenv("AUTH_AUDIENCE")
	authJWKSURL := os.Getenv("AUTH_JWKS_URL")
	authWebhookSecret := os.Getenv("AUTH_WEBHOOK_SECRET")

	authDevMode := true
	if devStr := os.Getenv("AUTH_DEV_MODE"); devStr != "" {
		authDevMode = devStr == "true" || devStr == "1"
	}

	rateLimitPerMin := 120
	if rStr := os.Getenv("RATE_LIMIT_PER_MIN"); rStr != "" {
		if val, err := strconv.Atoi(rStr); err == nil && val > 0 {
			rateLimitPerMin = val
		}
	}

	rateLimitCapacity := 60
	if cStr := os.Getenv("RATE_LIMIT_CAPACITY"); cStr != "" {
		if val, err := strconv.Atoi(cStr); err == nil && val > 0 {
			rateLimitCapacity = val
		}
	}

	dbMaxOpenConns := 10
	if oStr := os.Getenv("DB_MAX_OPEN_CONNS"); oStr != "" {
		if val, err := strconv.Atoi(oStr); err == nil && val > 0 {
			dbMaxOpenConns = val
		}
	}

	dbMaxIdleConns := 5
	if iStr := os.Getenv("DB_MAX_IDLE_CONNS"); iStr != "" {
		if val, err := strconv.Atoi(iStr); err == nil && val > 0 {
			dbMaxIdleConns = val
		}
	}

	llmProvider := os.Getenv("LLM_PROVIDER")
	if llmProvider == "" {
		llmProvider = "auto"
	}
	openAIKey := os.Getenv("OPENAI_API_KEY")
	openAIBaseURL := os.Getenv("OPENAI_BASE_URL")
	openAIFastModel := os.Getenv("OPENAI_FAST_MODEL")
	if openAIFastModel == "" {
		openAIFastModel = "gpt-4o-mini"
	}
	openAIClinModel := os.Getenv("OPENAI_CLINICAL_MODEL")
	if openAIClinModel == "" {
		openAIClinModel = "gpt-4o"
	}

	geminiKey := os.Getenv("GEMINI_API_KEY")
	geminiBaseURL := os.Getenv("GEMINI_BASE_URL")
	geminiFastModel := os.Getenv("GEMINI_FAST_MODEL")
	if geminiFastModel == "" {
		geminiFastModel = "gemini-1.5-flash"
	}
	geminiClinModel := os.Getenv("GEMINI_CLINICAL_MODEL")
	if geminiClinModel == "" {
		geminiClinModel = "gemini-1.5-pro"
	}

	appEnv := os.Getenv("APP_ENV")
	if appEnv == "" {
		appEnv = "development"
	}

	appleBundleID := os.Getenv("APPLE_BUNDLE_ID")
	if appleBundleID == "" {
		appleBundleID = "com.therapet.app"
	}

	return &Config{
		Port:              port,
		DatabaseURL:       dbURL,
		JWTSecret:         jwtSecret,
		LogLevel:          logLevel,
		LogFormat:         logFormat,
		MetricsUser:       metricsUser,
		MetricsPassword:   metricsPassword,
		MetricsPath:       metricsPath,
		AuthMode:          authMode,
		AuthIssuer:        authIssuer,
		AuthAudience:      authAudience,
		AuthJWKSURL:       authJWKSURL,
		AuthWebhookSecret: authWebhookSecret,
		AuthDevMode:       authDevMode,
		RateLimitPerMin:   rateLimitPerMin,
		RateLimitCapacity: rateLimitCapacity,
		DBMaxOpenConns:    dbMaxOpenConns,
		DBMaxIdleConns:    dbMaxIdleConns,
		LLMProvider:       llmProvider,
		OpenAIAPIKey:      openAIKey,
		OpenAIBaseURL:     openAIBaseURL,
		OpenAIFastModel:   openAIFastModel,
		OpenAIClinModel:   openAIClinModel,
		GeminiAPIKey:      geminiKey,
		GeminiBaseURL:     geminiBaseURL,
		GeminiFastModel:   geminiFastModel,
		GeminiClinModel:   geminiClinModel,
		AppEnv:            appEnv,
		AppleBundleID:     appleBundleID,
	}
}
