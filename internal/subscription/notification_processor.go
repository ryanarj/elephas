package subscription

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"elephas/internal/domain"
	"elephas/internal/repository"
)

type NotificationProcessor struct {
	notifRepo *repository.NotificationRepository
	subRepo   *repository.SubscriptionRepository
	userRepo  *repository.UserRepository
	verifier  StoreKitVerifier
	resolver  *EntitlementResolver
}

func NewNotificationProcessor(
	notifRepo *repository.NotificationRepository,
	subRepo *repository.SubscriptionRepository,
	userRepo *repository.UserRepository,
	verifier StoreKitVerifier,
	resolver *EntitlementResolver,
) *NotificationProcessor {
	return &NotificationProcessor{
		notifRepo: notifRepo,
		subRepo:   subRepo,
		userRepo:  userRepo,
		verifier:  verifier,
		resolver:  resolver,
	}
}

type NotificationData struct {
	SignedTransactionInfo string `json:"signedTransactionInfo"`
	SignedRenewalInfo     string `json:"signedRenewalInfo,omitempty"`
}

// ProcessNotification parses, persists, and executes lifecycle updates idempotently.
func (p *NotificationProcessor) ProcessNotification(ctx context.Context, signedPayload string) error {
	notif, err := p.verifier.VerifyNotification(ctx, signedPayload)
	if err != nil {
		return fmt.Errorf("failed to verify notification payload: %w", err)
	}

	// 1. Save to durable inbox
	isNew, err := p.notifRepo.SaveNotification(ctx, notif)
	if err != nil {
		return fmt.Errorf("failed to save notification: %w", err)
	}
	if !isNew {
		// Already received and processed, acknowledge idempotently
		return nil
	}

	// 2. Mark processing
	_ = p.notifRepo.UpdateNotificationStatus(ctx, notif.NotificationUUID, domain.NotificationStatusProcessing, nil)

	// 3. Extract transaction and renewal information from notification data
	var claims AppStoreNotificationClaims
	if err := json.Unmarshal(notif.Payload, &claims); err != nil {
		errMsg := err.Error()
		_ = p.notifRepo.UpdateNotificationStatus(ctx, notif.NotificationUUID, domain.NotificationStatusFailed, &errMsg)
		return err
	}

	var data NotificationData
	if len(claims.Data) > 0 {
		_ = json.Unmarshal(claims.Data, &data)
	}

	var tx *domain.AppStoreTransaction
	if data.SignedTransactionInfo != "" {
		if parsedTx, err := p.verifier.VerifyTransaction(ctx, data.SignedTransactionInfo); err == nil {
			tx = parsedTx
		}
	}

	var renewalInfo *domain.AppStoreRenewalInfo
	if data.SignedRenewalInfo != "" {
		if parsedRenewal, err := p.verifier.VerifyRenewalInfo(ctx, data.SignedRenewalInfo); err == nil {
			renewalInfo = parsedRenewal
		}
	}

	if tx == nil {
		// Event without transaction payload, mark processed
		_ = p.notifRepo.UpdateNotificationStatus(ctx, notif.NotificationUUID, domain.NotificationStatusProcessed, nil)
		return nil
	}

	// Record transaction
	_ = p.subRepo.RecordTransaction(ctx, tx)

	// 4. Find subscription by OriginalTransactionID or AppAccountToken
	sub, err := p.subRepo.GetSubscriptionByOriginalTransactionID(ctx, tx.OriginalTransactionID)
	if err != nil {
		errMsg := err.Error()
		_ = p.notifRepo.UpdateNotificationStatus(ctx, notif.NotificationUUID, domain.NotificationStatusFailed, &errMsg)
		return err
	}

	if sub == nil && tx.AppAccountToken != nil && p.userRepo != nil {
		// Look up user by app_account_token
		if user, err := p.userRepo.GetUserByAppAccountToken(ctx, *tx.AppAccountToken); err == nil && user != nil {
			tier, ok := domain.TierForProduct(tx.ProductID)
			if !ok {
				errMsg := fmt.Sprintf("unknown product_id: %s", tx.ProductID)
				_ = p.notifRepo.UpdateNotificationStatus(ctx, notif.NotificationUUID, domain.NotificationStatusFailed, &errMsg)
				return fmt.Errorf("%s", errMsg)
			}
			initialStatus := domain.SubStatusActive
			if tx.IsTrial {
				initialStatus = domain.SubStatusInTrial
			}
			sub = &domain.Subscription{
				UserID:                user.UserID,
				Source:                domain.SubSourceAppStore,
				Tier:                  tier,
				ProductID:             &tx.ProductID,
				OriginalTransactionID: &tx.OriginalTransactionID,
				Status:                initialStatus,
				StartsAt:              tx.PurchaseDate,
				ExpiresAt:             tx.ExpiresDate,
				Environment:           tx.Environment,
			}
		}
	}

	if sub == nil {
		// No matching user account yet; transaction is recorded, mark processed
		_ = p.notifRepo.UpdateNotificationStatus(ctx, notif.NotificationUUID, domain.NotificationStatusProcessed, nil)
		return nil
	}

	// 5. Apply Apple StoreKit 2 / ASSN V2 state machine transitions
	now := time.Now()
	switch notif.NotificationType {
	case "SUBSCRIBED", "OFFER_REDEEMED":
		if tx.IsTrial {
			sub.Status = domain.SubStatusInTrial
		} else {
			sub.Status = domain.SubStatusActive
		}
		if tx.ExpiresDate != nil {
			sub.ExpiresAt = tx.ExpiresDate
		}
		if newTier, ok := domain.TierForProduct(tx.ProductID); ok {
			sub.Tier = newTier
			sub.ProductID = &tx.ProductID
		}
		sub.GracePeriodExpiresAt = nil
		sub.CancelledAt = nil

	case "DID_RENEW":
		sub.Status = domain.SubStatusActive
		if tx.ExpiresDate != nil {
			sub.ExpiresAt = tx.ExpiresDate
		}
		if newTier, ok := domain.TierForProduct(tx.ProductID); ok {
			sub.Tier = newTier
			sub.ProductID = &tx.ProductID
		}
		sub.GracePeriodExpiresAt = nil

	case "DID_FAIL_TO_RENEW":
		if notif.Subtype != nil && *notif.Subtype == "GRACE_PERIOD" {
			sub.Status = domain.SubStatusInGracePeriod
			if renewalInfo != nil && renewalInfo.GracePeriodExpiresDate != nil {
				sub.GracePeriodExpiresAt = renewalInfo.GracePeriodExpiresDate
			} else {
				graceEnd := now.Add(16 * 24 * time.Hour)
				sub.GracePeriodExpiresAt = &graceEnd
			}
		} else {
			sub.Status = domain.SubStatusInBillingRetry
			sub.GracePeriodExpiresAt = nil
		}

	case "DID_CHANGE_RENEWAL_STATUS":
		if notif.Subtype != nil && *notif.Subtype == "AUTO_RENEW_DISABLED" {
			sub.Status = domain.SubStatusCancelled
			sub.CancelledAt = &now
		} else if notif.Subtype != nil && *notif.Subtype == "AUTO_RENEW_ENABLED" {
			if sub.Status == domain.SubStatusCancelled && (sub.ExpiresAt == nil || sub.ExpiresAt.After(now)) {
				if tx.IsTrial {
					sub.Status = domain.SubStatusInTrial
				} else {
					sub.Status = domain.SubStatusActive
				}
				sub.CancelledAt = nil
			}
		}

	case "DID_CHANGE_RENEWAL_PREF":
		// UPGRADE takes effect immediately; DOWNGRADE takes effect at next DID_RENEW
		if notif.Subtype != nil && *notif.Subtype == "UPGRADE" {
			if newTier, ok := domain.TierForProduct(tx.ProductID); ok && domain.TierRank(newTier) > domain.TierRank(sub.Tier) {
				sub.Tier = newTier
				sub.ProductID = &tx.ProductID
				sub.Status = domain.SubStatusActive
				if tx.ExpiresDate != nil {
					sub.ExpiresAt = tx.ExpiresDate
				}
			}
		}

	case "EXPIRED":
		sub.Status = domain.SubStatusExpired
		sub.ExpiresAt = &now
		sub.GracePeriodExpiresAt = nil

	case "REFUND":
		sub.Status = domain.SubStatusRefunded
		sub.ExpiresAt = &now
		sub.GracePeriodExpiresAt = nil

	case "REVOKE":
		sub.Status = domain.SubStatusRevoked
		sub.ExpiresAt = &now
		sub.GracePeriodExpiresAt = nil
	}

	// 6. Persist subscription changes
	if err := p.subRepo.UpsertSubscription(ctx, sub); err != nil {
		errMsg := err.Error()
		_ = p.notifRepo.UpdateNotificationStatus(ctx, notif.NotificationUUID, domain.NotificationStatusFailed, &errMsg)
		return err
	}

	// 7. Invalidate cached user entitlement
	if p.resolver != nil {
		p.resolver.InvalidateUserCache(sub.UserID)
	}

	// 8. Mark notification processed
	_ = p.notifRepo.UpdateNotificationStatus(ctx, notif.NotificationUUID, domain.NotificationStatusProcessed, nil)
	return nil
}
