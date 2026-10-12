-- 000008_add_carrier_to_training_tool_type.up.sql
ALTER TYPE training_tool_type ADD VALUE IF NOT EXISTS 'carrier';
