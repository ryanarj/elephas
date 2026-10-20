package handler

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"time"

	"elephas/internal/domain"
	"elephas/internal/logger"
	"elephas/internal/middleware"
	"elephas/internal/repository"
	"elephas/internal/subscription"
)

type SubscriptionHandler struct {
	resolver  *subscription.EntitlementResolver
	subRepo   *repository.SubscriptionRepository
	verifier  subscription.StoreKitVerifier
	userRepo  *repository.UserRepository
	processor *subscription.NotificationProcessor
	appEnv    string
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
		appEnv:   "development",
	}
}

func (h *SubscriptionHandler) WithNotificationProcessor(processor *subscription.NotificationProcessor, appEnv string) *SubscriptionHandler {
	h.processor = processor
	if appEnv != "" {
		h.appEnv = appEnv
	}
	return h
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

	if snap.AppAccountToken == "" && h.userRepo != nil {
		if token, err := h.userRepo.GetUserAppAccountToken(r.Context(), userID); err == nil && token != "" {
			snapCopy := *snap
			snapCopy.AppAccountToken = token
			snap = &snapCopy
		}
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

	// Map product ID to canonical tier
	tier, ok := domain.TierForProduct(tx.ProductID)
	if !ok {
		RespondErrorWithLog(r, w, http.StatusBadRequest, "Unsupported or unknown product_id", nil)
		return
	}

	// Reject revoked/refunded transactions replayed from client history
	if tx.RevokedAt != nil {
		RespondErrorWithLog(r, w, http.StatusBadRequest, "Transaction has been revoked or refunded", nil)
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

	// Check if this subscription lineage already exists before recording/mutating
	sub, _ := h.subRepo.GetSubscriptionByOriginalTransactionID(r.Context(), tx.OriginalTransactionID)
	if sub != nil && sub.UserID != "" && sub.UserID != userID {
		RespondErrorWithLog(r, w, http.StatusConflict, "Subscription original_transaction_id is already bound to another account", nil)
		return
	}

	tx.UserID = userID
	if err := h.subRepo.RecordTransaction(r.Context(), tx); err != nil {
		RespondErrorWithLog(r, w, http.StatusInternalServerError, "Failed to record transaction", err)
		return
	}

	now := time.Now()
	status := domain.SubStatusActive
	if tx.ExpiresDate != nil && !tx.ExpiresDate.After(now) {
		status = domain.SubStatusExpired
	} else if tx.IsTrial {
		status = domain.SubStatusInTrial
	}

	if sub == nil {
		sub = &domain.Subscription{
			UserID:                userID,
			Source:                domain.SubSourceAppStore,
			Tier:                  tier,
			ProductID:             &tx.ProductID,
			OriginalTransactionID: &tx.OriginalTransactionID,
			Status:                status,
			StartsAt:              tx.PurchaseDate,
			ExpiresAt:             tx.ExpiresDate,
			Environment:           tx.Environment,
		}
	} else {
		sub.Tier = tier
		sub.ProductID = &tx.ProductID
		sub.Status = status
		sub.ExpiresAt = tx.ExpiresDate
		sub.Environment = tx.Environment
		if status == domain.SubStatusActive || status == domain.SubStatusInTrial {
			sub.GracePeriodExpiresAt = nil
			sub.CancelledAt = nil
		}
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
		"status", status,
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

// SimulateAppleEventRequest models a pre-live Apple StoreKit 2 / ASSN V2 simulation request.
type SimulateAppleEventRequest struct {
	Event                 string `json:"event"`                   // INITIAL_BUY, FREE_TRIAL, DID_RENEW, UPGRADE, DOWNGRADE, GRACE_PERIOD, BILLING_RETRY, AUTO_RENEW_DISABLED, AUTO_RENEW_ENABLED, EXPIRED, REFUND, REVOKE
	ProductID             string `json:"product_id"`              // default: com.therapet.tier1.monthly
	OriginalTransactionID string `json:"original_transaction_id"` // optional
	GraceDurationMinutes  int    `json:"grace_duration_minutes"`  // optional override for grace period testing
}

// SimulateAppleEvent synthesizes an Apple Server Notification V2 event in non-production environments
// so iOS and QA can test all Apple subscription states before App Store Connect is live.
func (h *SubscriptionHandler) SimulateAppleEvent(w http.ResponseWriter, r *http.Request) {
	if h.appEnv == "production" {
		RespondErrorWithLog(r, w, http.StatusForbidden, "Apple subscription simulator is disabled in production", nil)
		return
	}
	if h.processor == nil {
		RespondErrorWithLog(r, w, http.StatusServiceUnavailable, "Notification processor not configured", nil)
		return
	}

	userID := middleware.GetUserID(r)
	if userID == "" {
		RespondErrorWithLog(r, w, http.StatusUnauthorized, "Unauthorized", nil)
		return
	}

	var req SimulateAppleEventRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil || req.Event == "" {
		RespondErrorWithLog(r, w, http.StatusBadRequest, "Missing or invalid simulation event payload", err)
		return
	}

	if req.ProductID == "" {
		req.ProductID = domain.ProductTier1Monthly
	}
	if _, ok := domain.TierForProduct(req.ProductID); !ok {
		RespondErrorWithLog(r, w, http.StatusBadRequest, "Unsupported product_id", nil)
		return
	}

	origTxID := req.OriginalTransactionID
	if origTxID == "" {
		origTxID = "sim_orig_" + userID
	}

	var appToken string
	if h.userRepo != nil {
		appToken, _ = h.userRepo.GetUserAppAccountToken(r.Context(), userID)
	}

	now := time.Now()
	expiresMillis := now.Add(30 * 24 * time.Hour).UnixMilli()
	var notifType, subtype, offerDiscountType string
	var graceMillis int64

	switch req.Event {
	case "INITIAL_BUY":
		notifType = "SUBSCRIBED"
		subtype = "INITIAL_BUY"
	case "FREE_TRIAL":
		notifType = "SUBSCRIBED"
		subtype = "INITIAL_BUY"
		offerDiscountType = "FREE_TRIAL"
		expiresMillis = now.Add(7 * 24 * time.Hour).UnixMilli()
	case "DID_RENEW":
		notifType = "DID_RENEW"
	case "UPGRADE":
		notifType = "SUBSCRIBED"
		subtype = "UPGRADE"
	case "DOWNGRADE":
		notifType = "DID_CHANGE_RENEWAL_PREF"
		subtype = "DOWNGRADE"
	case "GRACE_PERIOD":
		notifType = "DID_FAIL_TO_RENEW"
		subtype = "GRACE_PERIOD"
		graceDur := 16 * 24 * time.Hour
		if req.GraceDurationMinutes > 0 {
			graceDur = time.Duration(req.GraceDurationMinutes) * time.Minute
		}
		graceMillis = now.Add(graceDur).UnixMilli()
	case "BILLING_RETRY":
		notifType = "DID_FAIL_TO_RENEW"
	case "AUTO_RENEW_DISABLED":
		notifType = "DID_CHANGE_RENEWAL_STATUS"
		subtype = "AUTO_RENEW_DISABLED"
	case "AUTO_RENEW_ENABLED":
		notifType = "DID_CHANGE_RENEWAL_STATUS"
		subtype = "AUTO_RENEW_ENABLED"
	case "EXPIRED":
		notifType = "EXPIRED"
		subtype = "VOLUNTARY"
	case "REFUND":
		notifType = "REFUND"
	case "REVOKE":
		notifType = "REVOKE"
	default:
		RespondErrorWithLog(r, w, http.StatusBadRequest, "Unsupported simulation event: "+req.Event, nil)
		return
	}

	txClaims := subscription.AppStoreTransactionClaims{
		TransactionID:         fmt.Sprintf("sim_tx_%d", now.UnixNano()),
		OriginalTransactionID: origTxID,
		BundleID:              "com.therapet.app",
		ProductID:             req.ProductID,
		PurchaseDate:          now.UnixMilli(),
		ExpiresDate:           expiresMillis,
		OfferDiscountType:     offerDiscountType,
		AppAccountToken:       appToken,
		Environment:           "Sandbox",
	}

	nd := subscription.NotificationData{
		SignedTransactionInfo: encodeUnsignedJWS(txClaims),
	}
	if graceMillis > 0 {
		renewalClaims := subscription.AppStoreRenewalInfoClaims{
			OriginalTransactionID:  origTxID,
			AutoRenewProductID:     req.ProductID,
			ProductID:              req.ProductID,
			AutoRenewStatus:        1,
			IsInBillingRetryPeriod: true,
			GracePeriodExpiresDate: graceMillis,
			Environment:            "Sandbox",
		}
		nd.SignedRenewalInfo = encodeUnsignedJWS(renewalClaims)
	}

	dataBytes, _ := json.Marshal(nd)
	notifClaims := subscription.AppStoreNotificationClaims{
		NotificationType: notifType,
		Subtype:          subtype,
		NotificationUUID: fmt.Sprintf("sim_notif_%d", now.UnixNano()),
		Data:             dataBytes,
	}

	signedPayload := encodeUnsignedJWS(notifClaims)
	if err := h.processor.ProcessNotification(r.Context(), signedPayload); err != nil {
		RespondErrorWithLog(r, w, http.StatusInternalServerError, "Simulation processing failed: "+err.Error(), err)
		return
	}

	snap, _ := h.resolver.ResolveEntitlements(r.Context(), userID)
	RespondJSON(w, http.StatusOK, map[string]interface{}{
		"simulated_event": req.Event,
		"entitlements":    snap,
	})
}

func encodeUnsignedJWS(payload interface{}) string {
	hdr := base64.RawURLEncoding.EncodeToString([]byte(`{"alg":"ES256","typ":"JWT"}`))
	b, _ := json.Marshal(payload)
	body := base64.RawURLEncoding.EncodeToString(b)
	sig := base64.RawURLEncoding.EncodeToString([]byte("sim_sig"))
	return fmt.Sprintf("%s.%s.%s", hdr, body, sig)
}
