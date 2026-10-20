package domain

import (
	"encoding/json"
	"time"
)

// Canonical Tiers
const (
	TierFree   = "free"
	TierCalm   = "tier1"
	TierThrive = "tier2"
)

// Canonical Product Identifiers
const (
	ProductTier1Monthly = "com.therapet.tier1.monthly"
	ProductTier1Yearly  = "com.therapet.tier1.yearly"
	ProductTier2Monthly = "com.therapet.tier2.monthly"
	ProductTier2Yearly  = "com.therapet.tier2.yearly"
)

// Limit Kinds
const (
	LimitKindFeatureAccess     = "feature_access"
	LimitKindUsageQuota        = "usage_quota"
	LimitKindCapacity          = "capacity"
	LimitKindRetention         = "retention"
	LimitKindProductCapability = "product_capability"
)

// Subscription Sources
const (
	SubSourceAppStore    = "appstore"
	SubSourceComp        = "comp"
	SubSourceTestAccount = "test_account"
)

// Subscription Statuses
const (
	SubStatusActive         = "active"
	SubStatusInTrial        = "in_trial"
	SubStatusCancelled      = "cancelled"
	SubStatusInBillingRetry = "in_billing_retry"
	SubStatusInGracePeriod  = "in_grace_period"
	SubStatusExpired        = "expired"
	SubStatusRefunded       = "refunded"
	SubStatusRevoked        = "revoked"
)

// Notification Statuses
const (
	NotificationStatusReceived   = "received"
	NotificationStatusProcessing = "processing"
	NotificationStatusProcessed  = "processed"
	NotificationStatusFailed     = "failed"
)

// Error Codes
const (
	ErrCodeFeatureLocked       = "feature_locked"
	ErrCodeQuotaExceeded       = "quota_exceeded"
	ErrCodeCapacityExceeded    = "capacity_exceeded"
	ErrCodeSubRequired         = "subscription_required"
	ErrCodeEntitlementUnavail  = "entitlement_unavailable"
	ErrCodeEntitlementConfig   = "entitlement_configuration_error"
)

// Tier represents an available subscription plan tier.
type Tier struct {
	TierID      string    `json:"tier_id"`
	Name        string    `json:"name"`
	Rank        int       `json:"rank"`
	Description string    `json:"description"`
	CreatedAt   time.Time `json:"created_at"`
}

// TierLimit defines a canonical feature, quota, capacity, or retention rule.
type TierLimit struct {
	TierID      string    `json:"tier_id"`
	FeatureKey  string    `json:"feature_key"`
	LimitKind   string    `json:"limit_kind"`
	LimitValue  int       `json:"limit_value"`
	WindowType  string    `json:"window_type"`
	Description string    `json:"description"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// Subscription represents an active or historical user subscription state.
type Subscription struct {
	ID                   string     `json:"id"`
	UserID               string     `json:"user_id"`
	Source               string     `json:"source"`
	Tier                 string     `json:"tier"`
	ProductID            *string    `json:"product_id,omitempty"`
	OriginalTransactionID *string   `json:"original_transaction_id,omitempty"`
	Status               string     `json:"status"`
	StartsAt             time.Time  `json:"starts_at"`
	ExpiresAt            *time.Time `json:"expires_at,omitempty"`
	GracePeriodExpiresAt *time.Time `json:"grace_period_expires_at,omitempty"`
	CancelledAt          *time.Time `json:"cancelled_at,omitempty"`
	CompReason           *string    `json:"comp_reason,omitempty"`
	CampaignID           *string    `json:"campaign_id,omitempty"`
	Environment          string     `json:"environment"`
	CreatedAt            time.Time  `json:"created_at"`
	UpdatedAt            time.Time  `json:"updated_at"`
}

// AppStoreTransaction records cryptographically verified StoreKit 2 transactions.
type AppStoreTransaction struct {
	TransactionID         string     `json:"transaction_id"`
	OriginalTransactionID string     `json:"original_transaction_id"`
	UserID                string     `json:"user_id"`
	ProductID             string     `json:"product_id"`
	PurchaseDate          time.Time  `json:"purchase_date"`
	ExpiresDate           *time.Time `json:"expires_date,omitempty"`
	RevokedAt             *time.Time `json:"revoked_at,omitempty"`
	IsTrial               bool       `json:"is_trial,omitempty"`
	AppAccountToken       *string    `json:"app_account_token,omitempty"`
	Environment           string     `json:"environment"`
	RawJWS                string     `json:"raw_jws"`
	VerifiedAt            time.Time  `json:"verified_at"`
}

// AppStoreRenewalInfo models decoded Apple StoreKit 2 JWSRenewalInfoDecodedPayload.
type AppStoreRenewalInfo struct {
	OriginalTransactionID  string     `json:"original_transaction_id"`
	AutoRenewProductID     string     `json:"auto_renew_product_id"`
	ProductID              string     `json:"product_id"`
	AutoRenewStatus        int        `json:"auto_renew_status"` // 1 = auto-renew on, 0 = auto-renew off
	IsInBillingRetryPeriod bool       `json:"is_in_billing_retry_period,omitempty"`
	GracePeriodExpiresDate *time.Time `json:"grace_period_expires_date,omitempty"`
	Environment            string     `json:"environment"`
}

// AppStoreNotification durable webhook inbox record.
type AppStoreNotification struct {
	ID               string          `json:"id"`
	NotificationUUID string          `json:"notification_uuid"`
	NotificationType string          `json:"notification_type"`
	Subtype          *string         `json:"subtype,omitempty"`
	Status           string          `json:"status"`
	RetryCount       int             `json:"retry_count"`
	ErrorMessage     *string         `json:"error_message,omitempty"`
	Payload          json.RawMessage `json:"payload"`
	ReceivedAt       time.Time       `json:"received_at"`
	ProcessedAt      *time.Time      `json:"processed_at,omitempty"`
}

// UsageCounter records atomic quota consumption within a time window.
type UsageCounter struct {
	ID          string    `json:"id"`
	UserID      string    `json:"user_id"`
	FeatureKey  string    `json:"feature_key"`
	ResourceID  string    `json:"resource_id"`
	WindowStart time.Time `json:"window_start"`
	WindowEnd   time.Time `json:"window_end"`
	Count       int       `json:"count"`
	Reserved    int       `json:"reserved"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// QuotaStatus represents user balance for a given usage quota.
type QuotaStatus struct {
	Allowed  int       `json:"allowed"`
	Used     int       `json:"used"`
	ResetsAt time.Time `json:"resets_at"`
}

// EntitlementSnapshot models the computed active rights of a user.
type EntitlementSnapshot struct {
	Tier            string                 `json:"tier"`
	TierName        string                 `json:"tier_name"`
	Status          string                 `json:"status"`
	Features        map[string]bool        `json:"features"`
	Quotas          map[string]QuotaStatus `json:"quotas"`
	Capacities      map[string]int         `json:"capacities"`
	ExpiresAt       *time.Time             `json:"expires_at,omitempty"`
	IsFounding      bool                   `json:"is_founding"`
	AppAccountToken string                 `json:"app_account_token,omitempty"`
}

// PaymentRequiredError models the structured HTTP 402 error contract.
type PaymentRequiredError struct {
	Error PaymentRequiredDetail `json:"error"`
}

type PaymentRequiredDetail struct {
	Code         string            `json:"code"`
	Message      string            `json:"message"`
	Feature      string            `json:"feature,omitempty"`
	RequiredTier string            `json:"required_tier,omitempty"`
	CurrentTier  string            `json:"current_tier,omitempty"`
	Quota        *QuotaStatusError `json:"quota,omitempty"`
	Capacity     *CapacityStatus   `json:"capacity,omitempty"`
}

type QuotaStatusError struct {
	Allowed  int       `json:"allowed"`
	Used     int       `json:"used"`
	ResetsAt time.Time `json:"resets_at"`
}

type CapacityStatus struct {
	Max     int `json:"max"`
	Current int `json:"current"`
}

// TierRank returns the relative numerical weight of a tier.
func TierRank(tier string) int {
	switch tier {
	case TierThrive:
		return 20
	case TierCalm:
		return 10
	case TierFree:
		return 0
	default:
		return -1
	}
}

// TierForProduct maps a canonical App Store product identifier to its subscription tier.
func TierForProduct(productID string) (string, bool) {
	switch productID {
	case ProductTier1Monthly, ProductTier1Yearly:
		return TierCalm, true
	case ProductTier2Monthly, ProductTier2Yearly:
		return TierThrive, true
	default:
		return "", false
	}
}

// IsEntitled evaluates whether a subscription grants active entitlements at the given reference time.
func (s *Subscription) IsEntitled(now time.Time) bool {
	switch s.Status {
	case SubStatusActive, SubStatusInTrial:
		return s.ExpiresAt == nil || s.ExpiresAt.After(now)
	case SubStatusCancelled:
		// Cancelled auto-renew remains entitled until effective expiration
		return s.ExpiresAt == nil || s.ExpiresAt.After(now)
	case SubStatusInGracePeriod:
		// Apple 16-day grace period maintains entitlement
		return s.GracePeriodExpiresAt != nil && s.GracePeriodExpiresAt.After(now)
	case SubStatusInBillingRetry, SubStatusExpired, SubStatusRefunded, SubStatusRevoked:
		return false
	default:
		return false
	}
}
