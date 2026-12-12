DROP INDEX IF EXISTS idx_rombels_is_ekskul;

ALTER TABLE rombels
    DROP COLUMN IF EXISTS is_ekskul,
    DROP COLUMN IF EXISTS jenis_rombel;
