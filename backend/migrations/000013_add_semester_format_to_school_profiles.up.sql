-- 000013_add_semester_format_to_school_profiles.up.sql

ALTER TABLE school_profiles
ADD COLUMN IF NOT EXISTS semester_format VARCHAR(32) NOT NULL DEFAULT 'tiered_label';
