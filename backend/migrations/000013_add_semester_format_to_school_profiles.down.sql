-- 000013_add_semester_format_to_school_profiles.down.sql

ALTER TABLE school_profiles
DROP COLUMN IF EXISTS semester_format;
