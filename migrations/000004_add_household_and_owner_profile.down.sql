-- 000004_add_household_and_owner_profile.down.sql

DROP TABLE IF EXISTS household_caregivers;
DROP TABLE IF EXISTS emergency_contacts;
DROP TABLE IF EXISTS user_households;
ALTER TABLE users DROP COLUMN IF EXISTS handler_experience;
DROP TYPE IF EXISTS household_environment_type;
DROP TYPE IF EXISTS handler_experience_type;
