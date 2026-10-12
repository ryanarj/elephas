-- 000006_seed_tier_catalog.up.sql
-- Seeds the canonical tiers and tier limits catalog into elephas database.

-- 1. Insert Canonical Tiers
INSERT INTO tiers (tier_id, name, rank, description) VALUES
    ('free', 'Essentials', 0, 'Habit-building solo toolkit for daily tracking'),
    ('tier1', 'Calm', 10, 'Complete solo toolkit for proactive behavioral rehabilitation'),
    ('tier2', 'Thrive', 20, 'Multi-pet household management & advanced clinical analytics')
ON CONFLICT (tier_id) DO UPDATE SET
    name = EXCLUDED.name,
    rank = EXCLUDED.rank,
    description = EXCLUDED.description;

-- 2. Insert Tier Limits & Feature Catalog
-- Essentials (Free) Tier Limits
INSERT INTO tier_limits (tier_id, feature_key, limit_kind, limit_value, window_type, description) VALUES
    ('free', 'clinical_report_view', 'feature_access', 0, 'none', 'Standard clinical report viewing'),
    ('free', 'clinical_pdf_export', 'feature_access', 0, 'none', 'Standard clinical report PDF export'),
    ('free', 'specialist_dossier', 'feature_access', 0, 'none', 'Specialist intake dossier export'),
    ('free', 'medication_efficacy_report', 'feature_access', 0, 'none', 'Medication efficacy behavioral correlation'),
    ('free', 'cross_pet_report', 'feature_access', 0, 'none', 'Cross-pet multi-animal comparison'),
    ('free', 'csv_export', 'feature_access', 0, 'none', 'Raw metric CSV data export'),
    ('free', 'departure_trainer', 'feature_access', 0, 'none', 'Separation anxiety departure trainer'),
    ('free', 'audio_soundscape', 'feature_access', 0, 'none', 'Acoustic desensitization audio'),
    ('free', 'live_activities', 'product_capability', 0, 'none', 'iOS Live Activities dynamic island widget'),
    ('free', 'daily_check_ins', 'usage_quota', 1, 'daily', 'Authoritative daily check-in quota (1/day for Free)'),
    ('free', 'ai_messages', 'usage_quota', 3, 'daily', 'Daily AI conversational copilot messages'),
    ('free', 'max_pets', 'capacity', 1, 'none', 'Maximum registered active pet profiles'),
    ('free', 'max_triggers', 'capacity', 5, 'none', 'Maximum behavior triggers per pet'),
    ('free', 'max_medications', 'capacity', 2, 'none', 'Maximum active medication protocols'),
    ('free', 'max_caregivers', 'capacity', 1, 'none', 'Maximum household caregiver handlers'),
    ('free', 'history_days', 'retention', 30, 'none', 'Longitudinal history retention in days')
ON CONFLICT (tier_id, feature_key) DO UPDATE SET
    limit_kind = EXCLUDED.limit_kind,
    limit_value = EXCLUDED.limit_value,
    window_type = EXCLUDED.window_type,
    description = EXCLUDED.description,
    updated_at = NOW();

-- Calm (Tier 1) Limits
INSERT INTO tier_limits (tier_id, feature_key, limit_kind, limit_value, window_type, description) VALUES
    ('tier1', 'clinical_report_view', 'feature_access', 1, 'none', 'Standard clinical report viewing'),
    ('tier1', 'clinical_pdf_export', 'feature_access', 1, 'none', 'Standard clinical report PDF export (Clean, no watermark)'),
    ('tier1', 'specialist_dossier', 'feature_access', 0, 'none', 'Specialist intake dossier export'),
    ('tier1', 'medication_efficacy_report', 'feature_access', 0, 'none', 'Medication efficacy behavioral correlation'),
    ('tier1', 'cross_pet_report', 'feature_access', 0, 'none', 'Cross-pet multi-animal comparison'),
    ('tier1', 'csv_export', 'feature_access', 0, 'none', 'Raw metric CSV data export'),
    ('tier1', 'departure_trainer', 'feature_access', 1, 'none', 'Separation anxiety departure trainer'),
    ('tier1', 'audio_soundscape', 'feature_access', 1, 'none', 'Acoustic desensitization audio'),
    ('tier1', 'live_activities', 'product_capability', 1, 'none', 'iOS Live Activities dynamic island widget'),
    ('tier1', 'daily_check_ins', 'usage_quota', 2, 'daily', 'Primary daily check-in + evening follow-up per pet'),
    ('tier1', 'ai_messages', 'usage_quota', 20, 'daily', 'Daily AI conversational copilot messages'),
    ('tier1', 'max_pets', 'capacity', 1, 'none', 'Maximum registered active pet profiles'),
    ('tier1', 'max_triggers', 'capacity', 25, 'none', 'Maximum behavior triggers per pet'),
    ('tier1', 'max_medications', 'capacity', 10, 'none', 'Maximum active medication protocols'),
    ('tier1', 'max_caregivers', 'capacity', 3, 'none', 'Maximum household caregiver handlers'),
    ('tier1', 'history_days', 'retention', 365, 'none', 'Longitudinal history retention in days')
ON CONFLICT (tier_id, feature_key) DO UPDATE SET
    limit_kind = EXCLUDED.limit_kind,
    limit_value = EXCLUDED.limit_value,
    window_type = EXCLUDED.window_type,
    description = EXCLUDED.description,
    updated_at = NOW();

-- Thrive (Tier 2) Limits
INSERT INTO tier_limits (tier_id, feature_key, limit_kind, limit_value, window_type, description) VALUES
    ('tier2', 'clinical_report_view', 'feature_access', 1, 'none', 'Standard clinical report viewing'),
    ('tier2', 'clinical_pdf_export', 'feature_access', 1, 'none', 'Standard clinical report PDF export'),
    ('tier2', 'specialist_dossier', 'feature_access', 1, 'none', 'Specialist intake dossier export'),
    ('tier2', 'medication_efficacy_report', 'feature_access', 1, 'none', 'Medication efficacy behavioral correlation'),
    ('tier2', 'cross_pet_report', 'feature_access', 1, 'none', 'Cross-pet multi-animal comparison'),
    ('tier2', 'csv_export', 'feature_access', 1, 'none', 'Raw metric CSV data export'),
    ('tier2', 'departure_trainer', 'feature_access', 1, 'none', 'Separation anxiety departure trainer'),
    ('tier2', 'audio_soundscape', 'feature_access', 1, 'none', 'Acoustic desensitization audio'),
    ('tier2', 'live_activities', 'product_capability', 1, 'none', 'iOS Live Activities dynamic island widget'),
    ('tier2', 'daily_check_ins', 'usage_quota', -1, 'daily', 'Unlimited daily check-ins'),
    ('tier2', 'ai_messages', 'usage_quota', 100, 'daily', 'Daily AI conversational copilot messages (fair use)'),
    ('tier2', 'max_pets', 'capacity', 10, 'none', 'Multi-pet household capacity'),
    ('tier2', 'max_triggers', 'capacity', -1, 'none', 'Unlimited behavior triggers'),
    ('tier2', 'max_medications', 'capacity', -1, 'none', 'Unlimited active medications'),
    ('tier2', 'max_caregivers', 'capacity', 10, 'none', 'Full household care team'),
    ('tier2', 'history_days', 'retention', 0, 'none', 'Unlimited lifetime history retention')
ON CONFLICT (tier_id, feature_key) DO UPDATE SET
    limit_kind = EXCLUDED.limit_kind,
    limit_value = EXCLUDED.limit_value,
    window_type = EXCLUDED.window_type,
    description = EXCLUDED.description,
    updated_at = NOW();
