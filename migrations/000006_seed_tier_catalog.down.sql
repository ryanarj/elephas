-- 000006_seed_tier_catalog.down.sql

DELETE FROM tier_limits WHERE tier_id IN ('free', 'tier1', 'tier2');
DELETE FROM tiers WHERE tier_id IN ('free', 'tier1', 'tier2');
