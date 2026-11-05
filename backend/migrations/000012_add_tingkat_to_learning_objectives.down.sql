-- 000012_add_tingkat_to_learning_objectives.down.sql

DROP INDEX IF EXISTS idx_learning_objectives_guru_sub_tingkat;
DROP INDEX IF EXISTS uq_guru_subject_tingkat_kode_tp;

ALTER TABLE learning_objectives 
DROP COLUMN IF EXISTS fase,
DROP COLUMN IF EXISTS tingkat;

CREATE UNIQUE INDEX IF NOT EXISTS uq_guru_subject_kode_tp 
ON learning_objectives (COALESCE(NULLIF(guru_id, ''), 'GLOBAL'), subject_id, kode_tp);
