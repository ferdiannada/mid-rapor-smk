-- Migration 000016: Add explicit jenis_rombel & is_ekskul flags to rombels
-- Replaces fragile 7x NOT LIKE '%...%' substring filters (which erroneously excluded "Multimedia" classes)
-- with an indexed boolean column.

ALTER TABLE rombels
    ADD COLUMN IF NOT EXISTS jenis_rombel VARCHAR(32) NOT NULL DEFAULT 'reguler',
    ADD COLUMN IF NOT EXISTS is_ekskul BOOLEAN NOT NULL DEFAULT FALSE;

-- Safely backfill existing extracurricular rombels without excluding SMK vocational majors (e.g. Multimedia)
UPDATE rombels
SET
    jenis_rombel = 'ekskul',
    is_ekskul = TRUE
WHERE is_ekskul = FALSE
  AND (
      tingkat = 0
      OR name ILIKE '%ekskul%'
      OR name ILIKE '%ekstrakurikuler%'
      OR name ILIKE '%pramuka%'
      OR name ILIKE '%futsal%'
      OR name ILIKE '%voli%'
      OR name ILIKE '%hadrah%'
      OR name ILIKE '%badminton%'
      OR name ILIKE '%club%'
  );

CREATE INDEX IF NOT EXISTS idx_rombels_is_ekskul ON rombels (is_ekskul);
