package handler

import (
	"encoding/json"
	"net/http"

	"elephas/internal/logger"
	"elephas/internal/subscription"
)

type AppStoreWebhookHandler struct {
	processor *subscription.NotificationProcessor
}

func NewAppStoreWebhookHandler(processor *subscription.NotificationProcessor) *AppStoreWebhookHandler {
	return &AppStoreWebhookHandler{processor: processor}
}

type AppStoreNotificationRequest struct {
	SignedPayload string `json:"signedPayload"`
}

// HandleWebhook receives Apple App Store Server Notifications V2 signed payloads.
func (h *AppStoreWebhookHandler) HandleWebhook(w http.ResponseWriter, r *http.Request) {
	l := logger.FromContext(r.Context())

	var req AppStoreNotificationRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.SignedPayload == "" {
		RespondErrorWithLog(r, w, http.StatusBadRequest, "Invalid notification payload", err)
		return
	}

	if err := h.processor.ProcessNotification(r.Context(), req.SignedPayload); err != nil {
		l.Error("Failed to process App Store notification", "error", err)
		RespondErrorWithLog(r, w, http.StatusInternalServerError, "Notification processing failed", err)
		return
	}

	RespondJSON(w, http.StatusOK, map[string]string{
		"status": "received",
	})
}
