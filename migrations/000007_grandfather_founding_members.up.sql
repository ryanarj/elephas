-- 000007_grandfather_founding_members.up.sql
-- Grants a 3-month comp Thrive (Tier 2) subscription to pre-existing active users at launch.
-- Idempotent: Can be run multiple times safely without duplicate grants.

INSERT INTO subscriptions (
    user_id,
    source,
    tier,
    status,
    starts_at,
    expires_at,
    comp_reason,
    campaign_id,
    environment
)
SELECT 
    u.user_id,
    'comp'::subscription_source_type,
    'tier2',
    'active'::subscription_status_type,
    NOW(),
    NOW() + INTERVAL '90 days',
    'grandfather',
    'founding_member_3m',
    'production'
FROM users u
WHERE u.is_active = TRUE
  AND u.user_id NOT LIKE 'usr_test_%'
  AND u.user_id NOT IN ('system', 'service')
  AND NOT EXISTS (
      SELECT 1 FROM subscriptions s
      WHERE s.user_id = u.user_id
        AND s.campaign_id = 'founding_member_3m'
  );
