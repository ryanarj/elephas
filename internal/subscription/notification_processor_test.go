package subscription

import (
	"context"
	"encoding/json"
	"errors"
	"testing"
	"time"

	"elephas/internal/domain"
	"elephas/internal/repository"

	"github.com/DATA-DOG/go-sqlmock"
)

func newTestProcessor(t *testing.T) (*NotificationProcessor, *EntitlementResolver, sqlmock.Sqlmock, func()) {
	t.Helper()
	db, mock, err := sqlmock.New()
	if err != nil {
		t.Fatalf("failed to open sqlmock: %v", err)
	}
	notifRepo := repository.NewNotificationRepository(db)
	subRepo := repository.NewSubscriptionRepository(db)
	catalogRepo := repository.NewTierCatalogRepository(db)
	usageRepo := repository.NewUsageCounterRepository(db)
	userRepo := repository.NewUserRepository(db)

	verifier, err := NewDevMockStoreKitVerifier("development")
	if err != nil {
		t.Fatalf("failed to create dev verifier: %v", err)
	}
	resolver := NewEntitlementResolver(subRepo, catalogRepo, usageRepo, userRepo)
	processor := NewNotificationProcessor(notifRepo, subRepo, userRepo, verifier, resolver)
	return processor, resolver, mock, func() { _ = db.Close() }
}

func makeNotificationJWS(t *testing.T, notifUUID, notifType, subtype string, txClaims *AppStoreTransactionClaims) string {
	t.Helper()
	var dataRaw json.RawMessage
	if txClaims != nil {
		txJWS := makeJWS(t, txClaims)
		b, _ := json.Marshal(NotificationData{SignedTransactionInfo: txJWS})
		dataRaw = b
	}
	claims := AppStoreNotificationClaims{
		NotificationType: notifType,
		Subtype:          subtype,
		NotificationUUID: notifUUID,
		Data:             dataRaw,
	}
	return makeJWS(t, claims)
}

// TestNotificationProcessor_LifecycleStateTransitions tests all App Store Server Notification V2 transitions across tiers.
func TestNotificationProcessor_LifecycleStateTransitions(t *testing.T) {
	now := time.Now()
	futureMillis := now.Add(30 * 24 * time.Hour).UnixMilli()
	purchaseMillis := now.Add(-1 * time.Hour).UnixMilli()

	cases := []struct {
		name           string
		notifType      string
		subtype        string
		existingSub    domain.Subscription
		txProductID    string
		wantTier       string
		wantStatus     string
		wantEntitled   bool
		wantGraceNonNil bool
		wantCancelled  bool
	}{
		{
			name:         "DID_RENEW on Calm extends expiry, clears grace period, and keeps Calm active",
			notifType:    "DID_RENEW",
			existingSub:  makeSub(domain.TierCalm, domain.SubStatusInGracePeriod, withID("sub_1"), withUser("usr_1"), withGraceIn(5*24*time.Hour)),
			txProductID:  domain.ProductTier1Monthly,
			wantTier:     domain.TierCalm,
			wantStatus:   domain.SubStatusActive,
			wantEntitled: true,
		},
		{
			name:         "SUBSCRIBED UPGRADE from Calm to Thrive updates tier to tier2 immediately",
			notifType:    "SUBSCRIBED",
			subtype:      "UPGRADE",
			existingSub:  makeSub(domain.TierCalm, domain.SubStatusActive, withID("sub_up"), withUser("usr_up"), withProduct(domain.ProductTier1Monthly)),
			txProductID:  domain.ProductTier2Yearly,
			wantTier:     domain.TierThrive,
			wantStatus:   domain.SubStatusActive,
			wantEntitled: true,
		},
		{
			name:         "DID_RENEW after DOWNGRADE from Thrive to Calm transitions tier to tier1",
			notifType:    "DID_RENEW",
			existingSub:  makeSub(domain.TierThrive, domain.SubStatusActive, withID("sub_down"), withUser("usr_down"), withProduct(domain.ProductTier2Monthly)),
			txProductID:  domain.ProductTier1Monthly,
			wantTier:     domain.TierCalm,
			wantStatus:   domain.SubStatusActive,
			wantEntitled: true,
		},
		{
			name:            "DID_FAIL_TO_RENEW with GRACE_PERIOD enters 16-day grace period and remains entitled",
			notifType:       "DID_FAIL_TO_RENEW",
			subtype:         "GRACE_PERIOD",
			existingSub:     makeSub(domain.TierThrive, domain.SubStatusActive, withID("sub_grace"), withUser("usr_grace")),
			txProductID:     domain.ProductTier2Monthly,
			wantTier:        domain.TierThrive,
			wantStatus:      domain.SubStatusInGracePeriod,
			wantEntitled:    true,
			wantGraceNonNil: true,
		},
		{
			name:         "DID_FAIL_TO_RENEW without grace period enters billing retry and loses entitlement",
			notifType:    "DID_FAIL_TO_RENEW",
			subtype:      "",
			existingSub:  makeSub(domain.TierCalm, domain.SubStatusActive, withID("sub_retry"), withUser("usr_retry")),
			txProductID:  domain.ProductTier1Monthly,
			wantTier:     domain.TierCalm,
			wantStatus:   domain.SubStatusInBillingRetry,
			wantEntitled: false,
		},
		{
			name:          "DID_CHANGE_RENEWAL_STATUS with AUTO_RENEW_DISABLED marks cancelled but retains entitlement until expiry",
			notifType:     "DID_CHANGE_RENEWAL_STATUS",
			subtype:       "AUTO_RENEW_DISABLED",
			existingSub:   makeSub(domain.TierCalm, domain.SubStatusActive, withID("sub_cancel"), withUser("usr_cancel"), withExpiresIn(15*24*time.Hour)),
			txProductID:   domain.ProductTier1Monthly,
			wantTier:      domain.TierCalm,
			wantStatus:    domain.SubStatusCancelled,
			wantEntitled:  true,
			wantCancelled: true,
		},
		{
			name:         "EXPIRED marks subscription expired and revokes entitlement",
			notifType:    "EXPIRED",
			subtype:      "VOLUNTARY",
			existingSub:  makeSub(domain.TierCalm, domain.SubStatusCancelled, withID("sub_exp"), withUser("usr_exp")),
			txProductID:  domain.ProductTier1Monthly,
			wantTier:     domain.TierCalm,
			wantStatus:   domain.SubStatusExpired,
			wantEntitled: false,
		},
		{
			name:         "REFUND marks subscription refunded and immediately revokes entitlement",
			notifType:    "REFUND",
			existingSub:  makeSub(domain.TierThrive, domain.SubStatusActive, withID("sub_ref"), withUser("usr_ref")),
			txProductID:  domain.ProductTier2Monthly,
			wantTier:     domain.TierThrive,
			wantStatus:   domain.SubStatusRefunded,
			wantEntitled: false,
		},
		{
			name:         "REVOKE marks subscription revoked and immediately revokes entitlement",
			notifType:    "REVOKE",
			existingSub:  makeSub(domain.TierThrive, domain.SubStatusActive, withID("sub_rev"), withUser("usr_rev")),
			txProductID:  domain.ProductTier2Yearly,
			wantTier:     domain.TierThrive,
			wantStatus:   domain.SubStatusRevoked,
			wantEntitled: false,
		},
	}

	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			processor, resolver, mock, cleanup := newTestProcessor(t)
			defer cleanup()

			// Pre-populate resolver cache for the user to verify cache invalidation
			resolver.mu.Lock()
			resolver.cache[tc.existingSub.UserID] = cachedSnapshot{
				snapshot:  &domain.EntitlementSnapshot{Tier: tc.existingSub.Tier},
				expiresAt: time.Now().Add(5 * time.Minute),
			}
			resolver.mu.Unlock()

			notifUUID := "notif_" + tc.existingSub.ID
			origTxID := "orig_" + tc.existingSub.ID
			tc.existingSub.OriginalTransactionID = &origTxID

			txClaims := &AppStoreTransactionClaims{
				TransactionID:         "tx_" + tc.existingSub.ID,
				OriginalTransactionID: origTxID,
				BundleID:              "com.therapet.app",
				ProductID:             tc.txProductID,
				PurchaseDate:          purchaseMillis,
				ExpiresDate:           futureMillis,
				Environment:           "Sandbox",
			}
			signedPayload := makeNotificationJWS(t, notifUUID, tc.notifType, tc.subtype, txClaims)

			var expectedSubtype any
			if tc.subtype != "" {
				expectedSubtype = tc.subtype
			}

			// 1. SaveNotification
			mock.ExpectQuery("INSERT INTO appstore_notifications").
				WithArgs(notifUUID, tc.notifType, expectedSubtype, domain.NotificationStatusReceived, sqlmock.AnyArg()).
				WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("notif_row_1"))

			// 2. UpdateNotificationStatus -> processing
			mock.ExpectExec("UPDATE appstore_notifications").
				WithArgs(domain.NotificationStatusProcessing, nil, notifUUID).
				WillReturnResult(sqlmock.NewResult(0, 1))

			// 3. RecordTransaction
			mock.ExpectExec("INSERT INTO appstore_transactions").
				WithArgs(txClaims.TransactionID, origTxID, "", tc.txProductID, sqlmock.AnyArg(), sqlmock.AnyArg(), "", "Sandbox", sqlmock.AnyArg()).
				WillReturnResult(sqlmock.NewResult(1, 1))

			// 4. GetSubscriptionByOriginalTransactionID
			mock.ExpectQuery("SELECT id::text, user_id, source, tier").
				WithArgs(origTxID).
				WillReturnRows(subRows(tc.existingSub))

			// 5. UpsertSubscription with updated tier & status
			var graceArg any
			if tc.wantGraceNonNil {
				graceArg = sqlmock.AnyArg()
			}
			var cancelArg any
			if tc.wantCancelled {
				cancelArg = sqlmock.AnyArg()
			}
			mock.ExpectQuery("INSERT INTO subscriptions").
				WithArgs(
					tc.existingSub.ID, tc.existingSub.UserID, tc.existingSub.Source,
					tc.wantTier, sqlmock.AnyArg(), origTxID,
					tc.wantStatus, sqlmock.AnyArg(), sqlmock.AnyArg(),
					graceArg, cancelArg, nil, nil, tc.existingSub.Environment,
				).
				WillReturnRows(sqlmock.NewRows([]string{"id", "created_at", "updated_at"}).
					AddRow(tc.existingSub.ID, now, now))

			// 6. UpdateNotificationStatus -> processed
			mock.ExpectExec("UPDATE appstore_notifications").
				WithArgs(domain.NotificationStatusProcessed, nil, notifUUID).
				WillReturnResult(sqlmock.NewResult(0, 1))

			if err := processor.ProcessNotification(context.Background(), signedPayload); err != nil {
				t.Fatalf("ProcessNotification failed: %v", err)
			}

			// Verify user's entitlement cache was invalidated
			resolver.mu.RLock()
			_, stillCached := resolver.cache[tc.existingSub.UserID]
			resolver.mu.RUnlock()
			if stillCached {
				t.Errorf("expected user cache to be invalidated after webhook transition")
			}

			if err := mock.ExpectationsWereMet(); err != nil {
				t.Errorf("unfulfilled expectations: %v", err)
			}
		})
	}
}

// TestNotificationProcessor_NewSubscriptionViaAppAccountToken tests SUBSCRIBED when no subscription row exists yet.
func TestNotificationProcessor_NewSubscriptionViaAppAccountToken(t *testing.T) {
	for _, tc := range []struct {
		name      string
		productID string
		wantTier  string
	}{
		{name: "Calm monthly via AppAccountToken", productID: domain.ProductTier1Monthly, wantTier: domain.TierCalm},
		{name: "Calm yearly via AppAccountToken", productID: domain.ProductTier1Yearly, wantTier: domain.TierCalm},
		{name: "Thrive monthly via AppAccountToken", productID: domain.ProductTier2Monthly, wantTier: domain.TierThrive},
		{name: "Thrive yearly via AppAccountToken", productID: domain.ProductTier2Yearly, wantTier: domain.TierThrive},
	} {
		t.Run(tc.name, func(t *testing.T) {
			processor, _, mock, cleanup := newTestProcessor(t)
			defer cleanup()

			now := time.Now()
			appToken := "11111111-2222-3333-4444-555555555555"
			userID := "usr_token_" + tc.wantTier
			notifUUID := "notif_new_" + tc.productID

			txClaims := &AppStoreTransactionClaims{
				TransactionID:         "tx_new_1",
				OriginalTransactionID: "orig_new_1",
				BundleID:              "com.therapet.app",
				ProductID:             tc.productID,
				PurchaseDate:          now.UnixMilli(),
				ExpiresDate:           now.Add(30 * 24 * time.Hour).UnixMilli(),
				AppAccountToken:       appToken,
				Environment:           "Production",
			}
			signedPayload := makeNotificationJWS(t, notifUUID, "SUBSCRIBED", "INITIAL_BUY", txClaims)

			mock.ExpectQuery("INSERT INTO appstore_notifications").
				WithArgs(notifUUID, "SUBSCRIBED", "INITIAL_BUY", domain.NotificationStatusReceived, sqlmock.AnyArg()).
				WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("notif_id"))
			mock.ExpectExec("UPDATE appstore_notifications").
				WithArgs(domain.NotificationStatusProcessing, nil, notifUUID).
				WillReturnResult(sqlmock.NewResult(0, 1))
			mock.ExpectExec("INSERT INTO appstore_transactions").
				WillReturnResult(sqlmock.NewResult(1, 1))

			// No existing subscription by original_transaction_id
			mock.ExpectQuery("SELECT id::text, user_id, source, tier").
				WithArgs("orig_new_1").
				WillReturnRows(subRows())

			// Lookup user by app_account_token
			mock.ExpectQuery("SELECT user_id, email, display_name").
				WithArgs(appToken).
				WillReturnRows(sqlmock.NewRows([]string{
					"user_id", "email", "display_name", "auth_provider", "email_verified",
					"is_active", "handler_experience", "app_account_token", "timezone", "created_at", "updated_at",
				}).AddRow(userID, "u@elephas.app", "User", "apple", true, true, nil, appToken, "UTC", now, now))

			// Upsert new subscription with mapped tier
			mock.ExpectQuery("INSERT INTO subscriptions").
				WithArgs(
					"", userID, domain.SubSourceAppStore, tc.wantTier, tc.productID, "orig_new_1",
					domain.SubStatusActive, sqlmock.AnyArg(), sqlmock.AnyArg(), nil, nil, nil, nil, "Production",
				).
				WillReturnRows(sqlmock.NewRows([]string{"id", "created_at", "updated_at"}).
					AddRow("sub_created_1", now, now))

			mock.ExpectExec("UPDATE appstore_notifications").
				WithArgs(domain.NotificationStatusProcessed, nil, notifUUID).
				WillReturnResult(sqlmock.NewResult(0, 1))

			if err := processor.ProcessNotification(context.Background(), signedPayload); err != nil {
				t.Fatalf("ProcessNotification failed: %v", err)
			}
			if err := mock.ExpectationsWereMet(); err != nil {
				t.Errorf("unfulfilled expectations: %v", err)
			}
		})
	}
}

// TestNotificationProcessor_IdempotencyAndEdgeCases tests duplicate webhooks, orphan transactions, unknown products, and DB errors.
func TestNotificationProcessor_IdempotencyAndEdgeCases(t *testing.T) {
	t.Run("duplicate notification UUID is ignored idempotently", func(t *testing.T) {
		processor, _, mock, cleanup := newTestProcessor(t)
		defer cleanup()

		signedPayload := makeNotificationJWS(t, "notif_dup_1", "DID_RENEW", "", nil)

		// SaveNotification returns sql.ErrNoRows (ON CONFLICT DO NOTHING) -> isNew = false
		mock.ExpectQuery("INSERT INTO appstore_notifications").
			WillReturnRows(sqlmock.NewRows([]string{"id"}))

		if err := processor.ProcessNotification(context.Background(), signedPayload); err != nil {
			t.Fatalf("expected duplicate notification to return nil, got %v", err)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Errorf("unfulfilled expectations: %v", err)
		}
	})

	t.Run("orphan transaction with no matching user marks notification processed", func(t *testing.T) {
		processor, _, mock, cleanup := newTestProcessor(t)
		defer cleanup()

		txClaims := &AppStoreTransactionClaims{
			TransactionID:         "tx_orphan",
			OriginalTransactionID: "orig_orphan",
			ProductID:             domain.ProductTier1Monthly,
			PurchaseDate:          time.Now().UnixMilli(),
			Environment:           "Sandbox",
		}
		signedPayload := makeNotificationJWS(t, "notif_orphan", "SUBSCRIBED", "", txClaims)

		mock.ExpectQuery("INSERT INTO appstore_notifications").
			WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("n1"))
		mock.ExpectExec("UPDATE appstore_notifications").
			WithArgs(domain.NotificationStatusProcessing, nil, "notif_orphan").
			WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectExec("INSERT INTO appstore_transactions").
			WillReturnResult(sqlmock.NewResult(1, 1))
		mock.ExpectQuery("SELECT id::text, user_id, source, tier").
			WithArgs("orig_orphan").
			WillReturnRows(subRows())
		mock.ExpectExec("UPDATE appstore_notifications").
			WithArgs(domain.NotificationStatusProcessed, nil, "notif_orphan").
			WillReturnResult(sqlmock.NewResult(0, 1))

		if err := processor.ProcessNotification(context.Background(), signedPayload); err != nil {
			t.Fatalf("expected orphan notification to succeed, got %v", err)
		}
	})

	t.Run("unknown product_id on new AppAccountToken subscription marks notification failed", func(t *testing.T) {
		processor, _, mock, cleanup := newTestProcessor(t)
		defer cleanup()

		now := time.Now()
		appToken := "11111111-2222-3333-4444-555555555555"
		txClaims := &AppStoreTransactionClaims{
			TransactionID:         "tx_bad_prod",
			OriginalTransactionID: "orig_bad_prod",
			ProductID:             "com.therapet.invalid.tier99",
			PurchaseDate:          now.UnixMilli(),
			AppAccountToken:       appToken,
			Environment:           "Sandbox",
		}
		signedPayload := makeNotificationJWS(t, "notif_bad_prod", "SUBSCRIBED", "", txClaims)

		mock.ExpectQuery("INSERT INTO appstore_notifications").
			WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("n_bad"))
		mock.ExpectExec("UPDATE appstore_notifications").
			WithArgs(domain.NotificationStatusProcessing, nil, "notif_bad_prod").
			WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectExec("INSERT INTO appstore_transactions").
			WillReturnResult(sqlmock.NewResult(1, 1))
		mock.ExpectQuery("SELECT id::text, user_id, source, tier").
			WithArgs("orig_bad_prod").
			WillReturnRows(subRows())
		mock.ExpectQuery("SELECT user_id, email, display_name").
			WithArgs(appToken).
			WillReturnRows(sqlmock.NewRows([]string{
				"user_id", "email", "display_name", "auth_provider", "email_verified",
				"is_active", "handler_experience", "app_account_token", "timezone", "created_at", "updated_at",
			}).AddRow("usr_1", "u@elephas.app", "User", "apple", true, true, nil, appToken, "UTC", now, now))
		mock.ExpectExec("UPDATE appstore_notifications").
			WithArgs(domain.NotificationStatusFailed, sqlmock.AnyArg(), "notif_bad_prod").
			WillReturnResult(sqlmock.NewResult(0, 1))

		if err := processor.ProcessNotification(context.Background(), signedPayload); err == nil {
			t.Fatalf("expected error for unknown product_id")
		}
	})

	t.Run("UpsertSubscription failure marks notification failed and returns error", func(t *testing.T) {
		processor, _, mock, cleanup := newTestProcessor(t)
		defer cleanup()

		existingSub := makeSub(domain.TierCalm, domain.SubStatusActive, withID("sub_err"), withOrigTx("orig_err"))
		txClaims := &AppStoreTransactionClaims{
			TransactionID:         "tx_err",
			OriginalTransactionID: "orig_err",
			ProductID:             domain.ProductTier1Monthly,
			PurchaseDate:          time.Now().UnixMilli(),
			Environment:           "Sandbox",
		}
		signedPayload := makeNotificationJWS(t, "notif_upsert_err", "DID_RENEW", "", txClaims)

		mock.ExpectQuery("INSERT INTO appstore_notifications").
			WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("n_err"))
		mock.ExpectExec("UPDATE appstore_notifications").
			WithArgs(domain.NotificationStatusProcessing, nil, "notif_upsert_err").
			WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectExec("INSERT INTO appstore_transactions").
			WillReturnResult(sqlmock.NewResult(1, 1))
		mock.ExpectQuery("SELECT id::text, user_id, source, tier").
			WithArgs("orig_err").
			WillReturnRows(subRows(existingSub))
		mock.ExpectQuery("INSERT INTO subscriptions").
			WillReturnError(errors.New("db write error"))
		mock.ExpectExec("UPDATE appstore_notifications").
			WithArgs(domain.NotificationStatusFailed, sqlmock.AnyArg(), "notif_upsert_err").
			WillReturnResult(sqlmock.NewResult(0, 1))

		if err := processor.ProcessNotification(context.Background(), signedPayload); err == nil {
			t.Fatalf("expected error when UpsertSubscription fails")
		}
	})
}

// TestNotificationProcessor_AppleTrialRenewalInfoAndPreferences tests Apple-specific StoreKit 2 claims:
// FREE_TRIAL -> in_trial -> DID_RENEW -> active, signedRenewalInfo.gracePeriodExpiresDate,
// DID_CHANGE_RENEWAL_STATUS AUTO_RENEW_ENABLED, and DID_CHANGE_RENEWAL_PREF DOWNGRADE vs UPGRADE.
func TestNotificationProcessor_AppleTrialRenewalInfoAndPreferences(t *testing.T) {
	now := time.Now()

	t.Run("SUBSCRIBED with OfferDiscountType=FREE_TRIAL creates in_trial subscription", func(t *testing.T) {
		processor, _, mock, cleanup := newTestProcessor(t)
		defer cleanup()

		appToken := "11111111-2222-3333-4444-555555555555"
		userID := "usr_trial_starter"
		notifUUID := "notif_free_trial_1"

		txClaims := &AppStoreTransactionClaims{
			TransactionID:         "tx_trial_1",
			OriginalTransactionID: "orig_trial_1",
			BundleID:              "com.therapet.app",
			ProductID:             domain.ProductTier2Monthly,
			PurchaseDate:          now.UnixMilli(),
			ExpiresDate:           now.Add(7 * 24 * time.Hour).UnixMilli(),
			OfferType:             1,
			OfferDiscountType:     "FREE_TRIAL",
			AppAccountToken:       appToken,
			Environment:           "Sandbox",
		}
		signedPayload := makeNotificationJWS(t, notifUUID, "SUBSCRIBED", "INITIAL_BUY", txClaims)

		mock.ExpectQuery("INSERT INTO appstore_notifications").
			WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("n_trial"))
		mock.ExpectExec("UPDATE appstore_notifications").
			WithArgs(domain.NotificationStatusProcessing, nil, notifUUID).
			WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectExec("INSERT INTO appstore_transactions").
			WillReturnResult(sqlmock.NewResult(1, 1))
		mock.ExpectQuery("SELECT id::text, user_id, source, tier").
			WithArgs("orig_trial_1").
			WillReturnRows(subRows())
		mock.ExpectQuery("SELECT user_id, email, display_name").
			WithArgs(appToken).
			WillReturnRows(sqlmock.NewRows([]string{
				"user_id", "email", "display_name", "auth_provider", "email_verified",
				"is_active", "handler_experience", "app_account_token", "timezone", "created_at", "updated_at",
			}).AddRow(userID, "u@elephas.app", "User", "apple", true, true, nil, appToken, "UTC", now, now))

		// Verify Status is domain.SubStatusInTrial ("in_trial")
		mock.ExpectQuery("INSERT INTO subscriptions").
			WithArgs(
				"", userID, domain.SubSourceAppStore, domain.TierThrive, domain.ProductTier2Monthly, "orig_trial_1",
				domain.SubStatusInTrial, sqlmock.AnyArg(), sqlmock.AnyArg(), nil, nil, nil, nil, "Sandbox",
			).
			WillReturnRows(sqlmock.NewRows([]string{"id", "created_at", "updated_at"}).
				AddRow("sub_trial_1", now, now))

		mock.ExpectExec("UPDATE appstore_notifications").
			WithArgs(domain.NotificationStatusProcessed, nil, notifUUID).
			WillReturnResult(sqlmock.NewResult(0, 1))

		if err := processor.ProcessNotification(context.Background(), signedPayload); err != nil {
			t.Fatalf("ProcessNotification failed: %v", err)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Errorf("unfulfilled expectations: %v", err)
		}
	})

	t.Run("DID_FAIL_TO_RENEW GRACE_PERIOD uses authoritative gracePeriodExpiresDate from signedRenewalInfo", func(t *testing.T) {
		processor, _, mock, cleanup := newTestProcessor(t)
		defer cleanup()

		existingSub := makeSub(domain.TierCalm, domain.SubStatusActive, withID("sub_grace_ren"), withUser("usr_grace_ren"), withOrigTx("orig_grace_ren"))
		// Apple Sandbox 3-day grace period in signedRenewalInfo
		appleGraceTime := time.UnixMilli(now.Add(3 * 24 * time.Hour).UnixMilli())

		txClaims := &AppStoreTransactionClaims{
			TransactionID:         "tx_grace_ren",
			OriginalTransactionID: "orig_grace_ren",
			BundleID:              "com.therapet.app",
			ProductID:             domain.ProductTier1Monthly,
			PurchaseDate:          now.Add(-30 * 24 * time.Hour).UnixMilli(),
			ExpiresDate:           now.UnixMilli(),
			Environment:           "Sandbox",
		}
		renewalClaims := &AppStoreRenewalInfoClaims{
			OriginalTransactionID:  "orig_grace_ren",
			AutoRenewProductID:     domain.ProductTier1Monthly,
			ProductID:              domain.ProductTier1Monthly,
			AutoRenewStatus:        1,
			IsInBillingRetryPeriod: true,
			GracePeriodExpiresDate: appleGraceTime.UnixMilli(),
			Environment:            "Sandbox",
		}

		dataBytes, _ := json.Marshal(NotificationData{
			SignedTransactionInfo: makeJWS(t, txClaims),
			SignedRenewalInfo:     makeJWS(t, renewalClaims),
		})
		signedPayload := makeJWS(t, AppStoreNotificationClaims{
			NotificationType: "DID_FAIL_TO_RENEW",
			Subtype:          "GRACE_PERIOD",
			NotificationUUID: "notif_grace_ren",
			Data:             dataBytes,
		})

		mock.ExpectQuery("INSERT INTO appstore_notifications").
			WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("n_gr"))
		mock.ExpectExec("UPDATE appstore_notifications").
			WithArgs(domain.NotificationStatusProcessing, nil, "notif_grace_ren").
			WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectExec("INSERT INTO appstore_transactions").
			WillReturnResult(sqlmock.NewResult(1, 1))
		mock.ExpectQuery("SELECT id::text, user_id, source, tier").
			WithArgs("orig_grace_ren").
			WillReturnRows(subRows(existingSub))

		// Expect exact appleGraceTime from signedRenewalInfo, not 16-day fallback
		mock.ExpectQuery("INSERT INTO subscriptions").
			WithArgs(
				existingSub.ID, existingSub.UserID, existingSub.Source,
				domain.TierCalm, sqlmock.AnyArg(), "orig_grace_ren",
				domain.SubStatusInGracePeriod, sqlmock.AnyArg(), sqlmock.AnyArg(),
				&appleGraceTime, nil, nil, nil, existingSub.Environment,
			).
			WillReturnRows(sqlmock.NewRows([]string{"id", "created_at", "updated_at"}).
				AddRow(existingSub.ID, now, now))

		mock.ExpectExec("UPDATE appstore_notifications").
			WithArgs(domain.NotificationStatusProcessed, nil, "notif_grace_ren").
			WillReturnResult(sqlmock.NewResult(0, 1))

		if err := processor.ProcessNotification(context.Background(), signedPayload); err != nil {
			t.Fatalf("ProcessNotification failed: %v", err)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Errorf("unfulfilled expectations: %v", err)
		}
	})

	t.Run("DID_CHANGE_RENEWAL_STATUS AUTO_RENEW_ENABLED restores cancelled subscription to active", func(t *testing.T) {
		processor, _, mock, cleanup := newTestProcessor(t)
		defer cleanup()

		existingSub := makeSub(
			domain.TierThrive, domain.SubStatusCancelled,
			withID("sub_reenable"), withUser("usr_reenable"), withOrigTx("orig_reenable"),
			withExpiresIn(10*24*time.Hour), withCancelledIn(-2*time.Hour),
		)
		txClaims := &AppStoreTransactionClaims{
			TransactionID:         "tx_reenable",
			OriginalTransactionID: "orig_reenable",
			ProductID:             domain.ProductTier2Monthly,
			PurchaseDate:          now.Add(-20 * 24 * time.Hour).UnixMilli(),
			ExpiresDate:           now.Add(10 * 24 * time.Hour).UnixMilli(),
			Environment:           "Production",
		}
		signedPayload := makeNotificationJWS(t, "notif_reenable", "DID_CHANGE_RENEWAL_STATUS", "AUTO_RENEW_ENABLED", txClaims)

		mock.ExpectQuery("INSERT INTO appstore_notifications").
			WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("n_re"))
		mock.ExpectExec("UPDATE appstore_notifications").
			WithArgs(domain.NotificationStatusProcessing, nil, "notif_reenable").
			WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectExec("INSERT INTO appstore_transactions").
			WillReturnResult(sqlmock.NewResult(1, 1))
		mock.ExpectQuery("SELECT id::text, user_id, source, tier").
			WithArgs("orig_reenable").
			WillReturnRows(subRows(existingSub))

		// Expect Status restored to active and CancelledAt cleared to nil
		mock.ExpectQuery("INSERT INTO subscriptions").
			WithArgs(
				existingSub.ID, existingSub.UserID, existingSub.Source,
				domain.TierThrive, sqlmock.AnyArg(), "orig_reenable",
				domain.SubStatusActive, sqlmock.AnyArg(), sqlmock.AnyArg(),
				nil, nil, nil, nil, existingSub.Environment,
			).
			WillReturnRows(sqlmock.NewRows([]string{"id", "created_at", "updated_at"}).
				AddRow(existingSub.ID, now, now))

		mock.ExpectExec("UPDATE appstore_notifications").
			WithArgs(domain.NotificationStatusProcessed, nil, "notif_reenable").
			WillReturnResult(sqlmock.NewResult(0, 1))

		if err := processor.ProcessNotification(context.Background(), signedPayload); err != nil {
			t.Fatalf("ProcessNotification failed: %v", err)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Errorf("unfulfilled expectations: %v", err)
		}
	})

	t.Run("DID_CHANGE_RENEWAL_PREF DOWNGRADE keeps Thrive until next renewal while UPGRADE applies immediately", func(t *testing.T) {
		processor, _, mock, cleanup := newTestProcessor(t)
		defer cleanup()

		// 1. DOWNGRADE preference change: Thrive user selects Calm for next cycle, but keeps Thrive until current cycle ends
		thriveSub := makeSub(
			domain.TierThrive, domain.SubStatusActive,
			withID("sub_pref_down"), withUser("usr_pref_down"), withOrigTx("orig_pref_down"),
			withProduct(domain.ProductTier2Monthly), withExpiresIn(14*24*time.Hour),
		)
		txDown := &AppStoreTransactionClaims{
			TransactionID:         "tx_pref_down",
			OriginalTransactionID: "orig_pref_down",
			ProductID:             domain.ProductTier1Monthly,
			PurchaseDate:          now.Add(-16 * 24 * time.Hour).UnixMilli(),
			ExpiresDate:           now.Add(14 * 24 * time.Hour).UnixMilli(),
			Environment:           "Production",
		}
		payloadDown := makeNotificationJWS(t, "notif_pref_down", "DID_CHANGE_RENEWAL_PREF", "DOWNGRADE", txDown)

		mock.ExpectQuery("INSERT INTO appstore_notifications").
			WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("n_pd"))
		mock.ExpectExec("UPDATE appstore_notifications").
			WithArgs(domain.NotificationStatusProcessing, nil, "notif_pref_down").
			WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectExec("INSERT INTO appstore_transactions").
			WillReturnResult(sqlmock.NewResult(1, 1))
		mock.ExpectQuery("SELECT id::text, user_id, source, tier").
			WithArgs("orig_pref_down").
			WillReturnRows(subRows(thriveSub))

		// Tier MUST remain TierThrive until DID_RENEW
		mock.ExpectQuery("INSERT INTO subscriptions").
			WithArgs(
				thriveSub.ID, thriveSub.UserID, thriveSub.Source,
				domain.TierThrive, domain.ProductTier2Monthly, "orig_pref_down",
				domain.SubStatusActive, sqlmock.AnyArg(), sqlmock.AnyArg(),
				nil, nil, nil, nil, thriveSub.Environment,
			).
			WillReturnRows(sqlmock.NewRows([]string{"id", "created_at", "updated_at"}).
				AddRow(thriveSub.ID, now, now))

		mock.ExpectExec("UPDATE appstore_notifications").
			WithArgs(domain.NotificationStatusProcessed, nil, "notif_pref_down").
			WillReturnResult(sqlmock.NewResult(0, 1))

		if err := processor.ProcessNotification(context.Background(), payloadDown); err != nil {
			t.Fatalf("ProcessNotification (DOWNGRADE) failed: %v", err)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Errorf("unfulfilled expectations: %v", err)
		}
	})

	t.Run("DID_CHANGE_RENEWAL_PREF UPGRADE upgrades Calm to Thrive immediately", func(t *testing.T) {
		processor, _, mock, cleanup := newTestProcessor(t)
		defer cleanup()

		calmSub := makeSub(
			domain.TierCalm, domain.SubStatusActive,
			withID("sub_pref_up"), withUser("usr_pref_up"), withOrigTx("orig_pref_up"),
			withProduct(domain.ProductTier1Monthly), withExpiresIn(14*24*time.Hour),
		)
		txUp := &AppStoreTransactionClaims{
			TransactionID:         "tx_pref_up",
			OriginalTransactionID: "orig_pref_up",
			ProductID:             domain.ProductTier2Monthly,
			PurchaseDate:          now.UnixMilli(),
			ExpiresDate:           now.Add(30 * 24 * time.Hour).UnixMilli(),
			Environment:           "Production",
		}
		payloadUp := makeNotificationJWS(t, "notif_pref_up", "DID_CHANGE_RENEWAL_PREF", "UPGRADE", txUp)

		mock.ExpectQuery("INSERT INTO appstore_notifications").
			WillReturnRows(sqlmock.NewRows([]string{"id"}).AddRow("n_pu"))
		mock.ExpectExec("UPDATE appstore_notifications").
			WithArgs(domain.NotificationStatusProcessing, nil, "notif_pref_up").
			WillReturnResult(sqlmock.NewResult(0, 1))
		mock.ExpectExec("INSERT INTO appstore_transactions").
			WillReturnResult(sqlmock.NewResult(1, 1))
		mock.ExpectQuery("SELECT id::text, user_id, source, tier").
			WithArgs("orig_pref_up").
			WillReturnRows(subRows(calmSub))

		mock.ExpectQuery("INSERT INTO subscriptions").
			WithArgs(
				calmSub.ID, calmSub.UserID, calmSub.Source,
				domain.TierThrive, domain.ProductTier2Monthly, "orig_pref_up",
				domain.SubStatusActive, sqlmock.AnyArg(), sqlmock.AnyArg(),
				nil, nil, nil, nil, calmSub.Environment,
			).
			WillReturnRows(sqlmock.NewRows([]string{"id", "created_at", "updated_at"}).
				AddRow(calmSub.ID, now, now))

		mock.ExpectExec("UPDATE appstore_notifications").
			WithArgs(domain.NotificationStatusProcessed, nil, "notif_pref_up").
			WillReturnResult(sqlmock.NewResult(0, 1))

		if err := processor.ProcessNotification(context.Background(), payloadUp); err != nil {
			t.Fatalf("ProcessNotification (UPGRADE) failed: %v", err)
		}
		if err := mock.ExpectationsWereMet(); err != nil {
			t.Errorf("unfulfilled expectations: %v", err)
		}
	})
}
