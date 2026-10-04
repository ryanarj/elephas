package handler

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"net/http"

	"elephas/internal/auth"
	"elephas/internal/domain"
	"elephas/internal/logger"
	"elephas/internal/repository"
)

// WebhookEvent represents an incoming user lifecycle event from an external IdP (Supabase, Clerk, Auth0).
type WebhookEvent struct {
	Type string       `json:"type"`
	Data domain.User `json:"data"`
}

// AuthWebhookHandler handles asynchronous identity lifecycle events from external auth providers.
type AuthWebhookHandler struct {
	userRepo *repository.UserRepository
	cache    *auth.IdentityCache
	secret   string
}

// NewAuthWebhookHandler creates a new webhook handler.
func NewAuthWebhookHandler(userRepo *repository.UserRepository, cache *auth.IdentityCache, secret string) *AuthWebhookHandler {
	return &AuthWebhookHandler{
		userRepo: userRepo,
		cache:    cache,
		secret:   secret,
	}
}

// HandleWebhook processes incoming lifecycle events (user.created, user.updated, user.deleted).
func (h *AuthWebhookHandler) HandleWebhook(w http.ResponseWriter, r *http.Request) {
	l := logger.FromContext(r.Context())

	bodyBytes, err := io.ReadAll(r.Body)
	if err != nil {
		RespondError(w, http.StatusBadRequest, "failed to read webhook body")
		return
	}

	// Verify HMAC signature if webhook secret is configured
	if h.secret != "" {
		sig := r.Header.Get("X-Webhook-Signature")
		if sig == "" {
			sig = r.Header.Get("Svix-Signature")
		}
		if !verifyWebhookSignature(bodyBytes, h.secret, sig) {
			l.Warn("Auth webhook signature mismatch")
			RespondError(w, http.StatusUnauthorized, "invalid webhook signature")
			return
		}
	}

	var event WebhookEvent
	if err := json.Unmarshal(bodyBytes, &event); err != nil {
		RespondError(w, http.StatusBadRequest, "invalid webhook JSON payload")
		return
	}

	if event.Data.UserID == "" {
		RespondError(w, http.StatusBadRequest, "missing user_id in webhook payload")
		return
	}

	switch event.Type {
	case "user.created", "user.updated":
		if h.userRepo != nil {
			event.Data.IsActive = true
			if err := h.userRepo.UpsertUser(r.Context(), &event.Data); err != nil {
				l.Error("Failed to upsert user from webhook", "error", err, "user_id", event.Data.UserID)
				RespondError(w, http.StatusInternalServerError, "database sync error")
				return
			}
			if h.cache != nil {
				h.cache.MarkSynced(event.Data.UserID)
			}
		}

	case "user.deleted":
		if h.userRepo != nil {
			if err := h.userRepo.DeleteUser(r.Context(), event.Data.UserID); err != nil {
				l.Error("Failed to delete user from webhook", "error", err, "user_id", event.Data.UserID)
				RespondError(w, http.StatusInternalServerError, "database delete error")
				return
			}
			if h.cache != nil {
				h.cache.Invalidate(event.Data.UserID)
			}
		}

	default:
		l.Info("Unhandled auth webhook event type", "type", event.Type)
	}

	RespondJSON(w, http.StatusOK, map[string]string{
		"status": "processed",
		"type":   event.Type,
	})
}

func verifyWebhookSignature(payload []byte, secret, signature string) bool {
	if signature == "" {
		return false
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(payload)
	expectedSig := hex.EncodeToString(mac.Sum(nil))
	return hmac.Equal([]byte(expectedSig), []byte(signature))
}
