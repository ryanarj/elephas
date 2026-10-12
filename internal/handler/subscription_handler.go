package handler

import (
	"encoding/json"
	"net/http"
	"time"

	"elephas/internal/domain"
	"elephas/internal/logger"
	"elephas/internal/middleware"
	"elephas/internal/repository"
	"elephas/internal/subscription"
)

type SubscriptionHandler struct {
	resolver *subscription.EntitlementResolver
	subRepo  *repository.SubscriptionRepository
	verifier subscription.StoreKitVerifier
	userRepo *repository.UserRepository
}

func NewSubscriptionHandler(
	resolver *subscription.EntitlementResolver,
	subRepo *repository.SubscriptionRepository,
	verifier subscription.StoreKitVerifier,
	userRepo *repository.UserRepository,
) *SubscriptionHandler {
	return &SubscriptionHandler{
		resolver: resolver,
		subRepo:  subRepo,
		verifier: verifier,
		userRepo: userRepo,
	}
}

// GetEntitlements returns the active calculated subscription tier and feature quotas for the authenticated user.
func (h *SubscriptionHandler) GetEntitlements(w http.ResponseWriter, r *http.Request) {
	userID := middleware.GetUserID(r)
	if userID == "" {
		RespondErrorWithLog(r, w, http.StatusUnauthorized, "Unauthorized", nil)
		return
	}

	snap, err := h.resolver.ResolveEntitlements(r.Context(), userID)
	if err != nil {
		RespondErrorWithLog(r, w, http.StatusServiceUnavailable, "Failed to resolve entitlements", err)
		return
	}

	RespondJSON(w, http.StatusOK, snap)
}

type VerifyTransactionRequest struct {
	SignedTransaction string `json:"signed_transaction"`
}

// VerifyTransaction verifies a client-provided StoreKit 2 JWS transaction, binds it to the account, and activates the tier.
func (h *SubscriptionHandler) VerifyTransaction(w http.ResponseWriter, r *http.Request) {
	l := logger.FromContext(r.Context())
	userID := middleware.GetUserID(r)
	if userID == "" {
		RespondErrorWithLog(r, w, http.StatusUnauthorized, "Unauthorized", nil)
		return
	}

	var req VerifyTransactionRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.SignedTransaction == "" {
		RespondErrorWithLog(r, w, http.StatusBadRequest, "Missing or invalid signed_transaction payload", err)
		return
	}

	tx, err := h.verifier.VerifyTransaction(r.Context(), req.SignedTransaction)
	if err != nil {
		RespondErrorWithLog(r, w, http.StatusBadRequest, "Transaction verification failed: "+err.Error(), err)
		return
	}

	// Server-side App Account Token ownership validation
	if tx.AppAccountToken != nil && *tx.AppAccountToken != "" && h.userRepo != nil {
		userToken, err := h.userRepo.GetUserAppAccountToken(r.Context(), userID)
		if err == nil && userToken != "" && userToken != *tx.AppAccountToken {
			RespondErrorWithLog(r, w, http.StatusForbidden, "Transaction app_account_token does not match authenticated account", nil)
			return
		}
	}

	tx.UserID = userID
	if err := h.subRepo.RecordTransaction(r.Context(), tx); err != nil {
		RespondErrorWithLog(r, w, http.StatusInternalServerError, "Failed to record transaction", err)
		return
	}

	// Map product ID to canonical tier
	tier := domain.TierCalm
	if tx.ProductID == domain.ProductTier2Monthly || tx.ProductID == domain.ProductTier2Yearly {
		tier = domain.TierThrive
	}

	// Check if this subscription lineage already exists
	sub, _ := h.subRepo.GetSubscriptionByOriginalTransactionID(r.Context(), tx.OriginalTransactionID)
	if sub == nil {
		sub = &domain.Subscription{
			UserID:                userID,
			Source:                domain.SubSourceAppStore,
			Tier:                  tier,
			ProductID:             &tx.ProductID,
			OriginalTransactionID: &tx.OriginalTransactionID,
			Status:                domain.SubStatusActive,
			StartsAt:              tx.PurchaseDate,
			ExpiresAt:             tx.ExpiresDate,
			Environment:           tx.Environment,
		}
	} else {
		sub.Tier = tier
		sub.ProductID = &tx.ProductID
		sub.Status = domain.SubStatusActive
		sub.ExpiresAt = tx.ExpiresDate
		sub.Environment = tx.Environment
	}

	if err := h.subRepo.UpsertSubscription(r.Context(), sub); err != nil {
		RespondErrorWithLog(r, w, http.StatusInternalServerError, "Failed to update subscription", err)
		return
	}

	// Invalidate cache immediately so new entitlements reflect
	h.resolver.InvalidateUserCache(userID)

	snap, err := h.resolver.ResolveEntitlements(r.Context(), userID)
	if err != nil {
		RespondErrorWithLog(r, w, http.StatusInternalServerError, "Failed to reload entitlements", err)
		return
	}

	l.Info("StoreKit 2 transaction verified successfully",
		"user_id", userID,
		"product_id", tx.ProductID,
		"tier", tier,
		"environment", tx.Environment,
	)

	RespondJSON(w, http.StatusOK, map[string]interface{}{
		"status":       "verified",
		"entitlements": snap,
		"transaction":  tx,
	})
}

// GetHistory returns user's historical and current subscriptions.
func (h *SubscriptionHandler) GetHistory(w http.ResponseWriter, r *http.Request) {
	userID := middleware.GetUserID(r)
	if userID == "" {
		RespondErrorWithLog(r, w, http.StatusUnauthorized, "Unauthorized", nil)
		return
	}

	subs, err := h.subRepo.GetSubscriptionHistoryByUserID(r.Context(), userID)
	if err != nil {
		RespondErrorWithLog(r, w, http.StatusInternalServerError, "Failed to retrieve subscription history", err)
		return
	}

	if subs == nil {
		subs = []domain.Subscription{}
	}

	RespondJSON(w, http.StatusOK, map[string]interface{}{
		"subscriptions": subs,
	})
}

// AdminCompGrant allows admin/support grant of comp subscriptions.
func (h *SubscriptionHandler) AdminCompGrant(w http.ResponseWriter, r *http.Request) {
	userID := r.PathValue("user_id")
	if userID == "" {
		RespondErrorWithLog(r, w, http.StatusBadRequest, "Missing user_id", nil)
		return
	}

	var body struct {
		Tier         string `json:"tier"`
		DurationDays int    `json:"duration_days"`
		Reason       string `json:"reason"`
		CampaignID   string `json:"campaign_id"`
	}
	if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
		RespondErrorWithLog(r, w, http.StatusBadRequest, "Invalid request body", err)
		return
	}

	if body.Tier == "" {
		body.Tier = domain.TierThrive
	}
	if body.DurationDays <= 0 {
		body.DurationDays = 30
	}
	if body.Reason == "" {
		body.Reason = "admin_comp"
	}

	duration := time.Duration(body.DurationDays) * 24 * time.Hour
	sub, err := h.subRepo.CreateCompGrant(r.Context(), userID, body.Tier, body.Reason, body.CampaignID, duration)
	if err != nil {
		RespondErrorWithLog(r, w, http.StatusInternalServerError, "Failed to create compensation grant", err)
		return
	}

	h.resolver.InvalidateUserCache(userID)
	snap, _ := h.resolver.ResolveEntitlements(r.Context(), userID)

	RespondJSON(w, http.StatusOK, map[string]interface{}{
		"subscription": sub,
		"entitlements": snap,
	})
}
