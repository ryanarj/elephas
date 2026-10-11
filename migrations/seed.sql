-- ==============================================================================
-- Elephas Local Development Seed Data
-- ==============================================================================

-- 1. Insert Demo User
INSERT INTO users (user_id, email, display_name, auth_provider, email_verified, is_active, created_at, updated_at)
VALUES (
    'usr_therapet_ios_client',
    'demo.guardian@therapet.app',
    'Alex Taylor',
    'local',
    true,
    true,
    NOW() - INTERVAL '60 days',
    NOW()
) ON CONFLICT (user_id) DO NOTHING;

-- 2. Insert Demo Pet 1: Luna (Golden Retriever Dog, 3.5 years old, Rescue)
INSERT INTO pet_profiles (
    id,
    user_id,
    name,
    species,
    breed,
    birth_date,
    adoption_date,
    age,
    weight_lbs,
    is_rescue,
    baseline_fas,
    dunbar_bite_level,
    known_behaviors,
    notes,
    created_at,
    updated_at
) VALUES (
    'a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a11',
    'usr_therapet_ios_client',
    'Luna',
    'Dog',
    'Golden Retriever',
    CURRENT_DATE - INTERVAL '3 years 6 months',
    CURRENT_DATE - INTERVAL '1 year',
    42,
    64.50,
    true,
    3,
    0,
    '["Sound Sensitivity", "Separation Anxiety"]'::jsonb,
    'Decompressed rescue dog. Sensitive to delivery trucks and thunderstorms.',
    NOW() - INTERVAL '60 days',
    NOW()
) ON CONFLICT (id) DO NOTHING;

-- 3. Insert Demo Pet 2: Mochi (Domestic Shorthair Cat, 1.5 years old)
INSERT INTO pet_profiles (
    id,
    user_id,
    name,
    species,
    breed,
    birth_date,
    adoption_date,
    age,
    weight_lbs,
    is_rescue,
    baseline_fas,
    dunbar_bite_level,
    known_behaviors,
    notes,
    created_at,
    updated_at
) VALUES (
    'b1eebc99-9c0b-4ef8-bb6d-6bb9bd380b22',
    'usr_therapet_ios_client',
    'Mochi',
    'Cat',
    'Domestic Shorthair',
    CURRENT_DATE - INTERVAL '1 year 6 months',
    CURRENT_DATE - INTERVAL '6 months',
    18,
    9.20,
    true,
    2,
    0,
    '["Stranger Wariness"]'::jsonb,
    'Calm indoor companion. Highly motivated by Churu treats.',
    NOW() - INTERVAL '30 days',
    NOW()
) ON CONFLICT (id) DO NOTHING;

-- 4. Behavior Triggers for Luna
INSERT INTO behavior_triggers (id, pet_id, name, category, severity_score, threshold_distance_meters, notes)
VALUES 
    ('c1eebc99-9c0b-4ef8-bb6d-6bb9bd380c33', 'a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a11', 'Thunderstorm', 'Auditory', 4, 0.0, 'Pacing and panting upon barometric pressure drop'),
    ('c2eebc99-9c0b-4ef8-bb6d-6bb9bd380c44', 'a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a11', 'Delivery Truck', 'Auditory', 3, 15.0, 'Barks when diesel engine idles outside'),
    ('c3eebc99-9c0b-4ef8-bb6d-6bb9bd380c55', 'a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a11', 'Leaving Keys on Table', 'Environmental', 2, 0.0, 'Pre-departure anxiety indicator')
ON CONFLICT (id) DO NOTHING;

-- 5. Daily Check-Ins for Luna (showing progressive FAS reduction from 4 -> 2)
INSERT INTO daily_check_ins (pet_id, check_in_date, fas_score, exercise_minutes, mental_enrichment_minutes, sleep_quality, raw_tags, notes)
VALUES
    ('a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a11', CURRENT_DATE - INTERVAL '5 days', 3, 45, 25, 'Normal', 'sniffari, puzzle-feeder', 'Good focus during evening walk'),
    ('a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a11', CURRENT_DATE - INTERVAL '4 days', 2, 50, 30, 'Great', 'lick-mat, calm', 'Slept through neighborhood lawnmower'),
    ('a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a11', CURRENT_DATE - INTERVAL '3 days', 3, 40, 20, 'Normal', 'flirt-pole', 'Brief startle at UPS truck'),
    ('a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a11', CURRENT_DATE - INTERVAL '2 days', 2, 55, 30, 'Great', 'decompression-walk', 'Relaxed body language all day'),
    ('a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a11', CURRENT_DATE - INTERVAL '1 day', 1, 60, 35, 'Great', 'training-win, calm-settle', 'Zero alert barking recorded today!')
ON CONFLICT (pet_id, check_in_date) DO NOTHING;

-- 6. Training Sessions
INSERT INTO training_sessions (
    id,
    pet_id,
    session_timestamp,
    tool_type,
    title,
    target_duration_seconds,
    actual_duration_seconds,
    outcome_rating,
    sound_trigger_name,
    starting_volume,
    ending_volume,
    click_count,
    treats_count,
    notes
) VALUES
    ('d1eebc99-9c0b-4ef8-bb6d-6bb9bd380d11', 'a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a11', NOW() - INTERVAL '3 days', 'departure', 'Front Door Touch & Wait', 180, 180, 'calm', NULL, NULL, NULL, 12, 12, 'Stayed settled on mat while touching doorknob'),
    ('d2eebc99-9c0b-4ef8-bb6d-6bb9bd380d22', 'a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a11', NOW() - INTERVAL '2 days', 'soundDesensitization', 'Low Rumble Thunder Audio', 300, 300, 'calm', 'Thunder', 0.15, 0.35, 18, 18, 'Maintained chewing bully stick at 35% volume'),
    ('d3eebc99-9c0b-4ef8-bb6d-6bb9bd380d33', 'a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a11', NOW() - INTERVAL '1 day', 'clicker', 'Chin Rest Duration', 240, 240, 'calm', NULL, NULL, NULL, 25, 25, 'Solid 8-second chin rest in open palm')
ON CONFLICT (id) DO NOTHING;

-- 7. Lifetime Achievement Badges
INSERT INTO pet_lifetime_badges (pet_id, badge_id, unlocked_at)
VALUES
    ('a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a11', 'decompression_hero', NOW() - INTERVAL '50 days'),
    ('a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a11', 'routine_master', NOW() - INTERVAL '35 days'),
    ('a0eebc99-9c0b-4ef8-bb6d-6bb9bd380a11', 'forever_home', NOW() - INTERVAL '10 days')
ON CONFLICT (pet_id, badge_id) DO NOTHING;

-- 8. Household Dynamics, Emergency Contacts & Caregiver Team
INSERT INTO user_households (user_id, environment, has_children, yard_access, noise_level_rating, handling_rules)
VALUES (
    'usr_therapet_ios_client',
    'quiet_suburban',
    false,
    true,
    2,
    'Always reward 4-paws-on-the-floor before greeting guests.'
) ON CONFLICT (user_id) DO NOTHING;

INSERT INTO emergency_contacts (
    user_id,
    primary_clinic_name,
    primary_clinic_phone,
    primary_clinic_address,
    emergency_hospital_name,
    emergency_hospital_phone,
    emergency_hospital_address,
    assigned_specialist_name,
    assigned_specialist_phone,
    poison_control_phone
) VALUES (
    'usr_therapet_ios_client',
    'Oakwood Animal Hospital',
    '555-0144',
    '1042 Valley Blvd, San Francisco, CA',
    'Bay Area Veterinary Specialists 24/7 ER',
    '555-0911',
    '500 4th Street, San Francisco, CA',
    'Dr. Clara Adams, DVM, DACVB',
    '555-0188',
    '888-426-4435'
) ON CONFLICT (user_id) DO NOTHING;

INSERT INTO household_caregivers (
    id,
    user_id,
    name,
    role,
    phone,
    email,
    can_log_incidents
) VALUES
    ('c1eebc99-9c0b-4ef8-bb6d-6bb9bd380c11', 'usr_therapet_ios_client', 'Sam Taylor', 'Partner / Co-Handler', '555-0199', 'sam@example.com', true),
    ('c2eebc99-9c0b-4ef8-bb6d-6bb9bd380c22', 'usr_therapet_ios_client', 'Morgan Reed', 'Dog Walker (Fear Free Certified)', '555-0155', 'morgan@sfpackwalks.com', true)
ON CONFLICT (id) DO NOTHING;

-- ==============================================================================
-- Subscription & Entitlement Test Accounts (Non-Production Testing)
-- ==============================================================================

INSERT INTO users (user_id, email, display_name, auth_provider, email_verified, is_active, timezone, created_at, updated_at)
VALUES 
    ('usr_test_free', 'free@test.therapet.app', 'Test Free User', 'local', true, true, 'UTC', NOW() - INTERVAL '30 days', NOW()),
    ('usr_test_free_maxed', 'free.maxed@test.therapet.app', 'Test Free Maxed', 'local', true, true, 'UTC', NOW() - INTERVAL '30 days', NOW()),
    ('usr_test_tier1', 'calm@test.therapet.app', 'Test Calm Monthly', 'local', true, true, 'America/New_York', NOW() - INTERVAL '30 days', NOW()),
    ('usr_test_tier1_trial', 'calm.trial@test.therapet.app', 'Test Calm Trial', 'local', true, true, 'America/Los_Angeles', NOW() - INTERVAL '3 days', NOW()),
    ('usr_test_tier2', 'thrive@test.therapet.app', 'Test Thrive Yearly', 'local', true, true, 'UTC', NOW() - INTERVAL '60 days', NOW()),
    ('usr_test_tier2_grace', 'thrive.grace@test.therapet.app', 'Test Thrive Grace', 'local', true, true, 'UTC', NOW() - INTERVAL '60 days', NOW()),
    ('usr_test_expired', 'expired@test.therapet.app', 'Test Expired Thrive', 'local', true, true, 'UTC', NOW() - INTERVAL '90 days', NOW()),
    ('usr_test_grandfather', 'founder@test.therapet.app', 'Test Founding Member', 'local', true, true, 'UTC', NOW() - INTERVAL '120 days', NOW())
ON CONFLICT (user_id) DO NOTHING;

-- Seed Subscriptions for Test Accounts
INSERT INTO subscriptions (
    user_id, source, tier, product_id, original_transaction_id, status, starts_at, expires_at, grace_period_expires_at, comp_reason, campaign_id, environment
) VALUES
    ('usr_test_tier1', 'appstore', 'tier1', 'com.therapet.tier1.monthly', 'tx_test_t1_orig', 'active', NOW() - INTERVAL '15 days', NOW() + INTERVAL '15 days', NULL, NULL, NULL, 'sandbox'),
    ('usr_test_tier1_trial', 'appstore', 'tier1', 'com.therapet.tier1.monthly', 'tx_test_t1_trial_orig', 'in_trial', NOW() - INTERVAL '3 days', NOW() + INTERVAL '4 days', NULL, NULL, NULL, 'sandbox'),
    ('usr_test_tier2', 'appstore', 'tier2', 'com.therapet.tier2.yearly', 'tx_test_t2_orig', 'active', NOW() - INTERVAL '30 days', NOW() + INTERVAL '335 days', NULL, NULL, NULL, 'sandbox'),
    ('usr_test_tier2_grace', 'appstore', 'tier2', 'com.therapet.tier2.monthly', 'tx_test_t2_grace_orig', 'in_grace_period', NOW() - INTERVAL '32 days', NOW() - INTERVAL '2 days', NOW() + INTERVAL '14 days', NULL, NULL, 'sandbox'),
    ('usr_test_expired', 'appstore', 'tier2', 'com.therapet.tier2.monthly', 'tx_test_expired_orig', 'expired', NOW() - INTERVAL '60 days', NOW() - INTERVAL '30 days', NULL, NULL, NULL, 'sandbox'),
    ('usr_test_grandfather', 'comp', 'tier2', NULL, NULL, 'active', NOW() - INTERVAL '10 days', NOW() + INTERVAL '80 days', NULL, 'grandfather', 'founding_member_3m', 'production')
ON CONFLICT DO NOTHING;

-- Seed Quota Counters for usr_test_free_maxed (exhausted: 1/1 check-in, 3/3 AI messages)
INSERT INTO usage_counters (
    user_id, feature_key, resource_id, window_start, window_end, count, reserved
) VALUES
    ('usr_test_free_maxed', 'daily_check_ins', '', DATE_TRUNC('day', NOW()), DATE_TRUNC('day', NOW()) + INTERVAL '1 day', 1, 0),
    ('usr_test_free_maxed', 'ai_messages', '', DATE_TRUNC('day', NOW()), DATE_TRUNC('day', NOW()) + INTERVAL '1 day', 3, 0)
ON CONFLICT (user_id, feature_key, resource_id, window_start) DO UPDATE SET count = EXCLUDED.count;

