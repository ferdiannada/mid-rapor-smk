-- 000012_add_tingkat_to_learning_objectives.up.sql

-- 1. Tambahkan kolom tingkat dan fase pada learning_objectives
ALTER TABLE learning_objectives 
ADD COLUMN IF NOT EXISTS tingkat INT DEFAULT 0,
ADD COLUMN IF NOT EXISTS fase VARCHAR(16) DEFAULT '';

-- 2. Drop unique index lama
DROP INDEX IF EXISTS uq_guru_subject_kode_tp;

-- 3. Buat unique index baru yang mencakup tingkat kelas (sehingga TP-1.1 bisa ada di kelas 10 dan juga di kelas 11)
CREATE UNIQUE INDEX IF NOT EXISTS uq_guru_subject_tingkat_kode_tp 
ON learning_objectives (COALESCE(NULLIF(guru_id, ''), 'GLOBAL'), subject_id, COALESCE(tingkat, 0), kode_tp);

-- 4. Index pencarian berdasarkan guru, mapel, dan tingkat
CREATE INDEX IF NOT EXISTS idx_learning_objectives_guru_sub_tingkat 
ON learning_objectives (guru_id, subject_id, tingkat);

-- 5. Backfill tingkat untuk data TP yang sudah terpakai di nilai siswa
UPDATE learning_objectives lo
SET tingkat = sub.tingkat,
    fase = CASE WHEN sub.tingkat = 10 THEN 'Fase E' ELSE 'Fase F' END
FROM (
    SELECT gd.learning_objective_id, MIN(r.tingkat) as tingkat
    FROM grade_details gd
    JOIN grades g ON g.id = gd.grade_id
    JOIN rombels r ON r.id = g.rombel_id
    GROUP BY gd.learning_objective_id
) sub
WHERE lo.id = sub.learning_objective_id AND (lo.tingkat = 0 OR lo.tingkat IS NULL);

-- 6. Backfill tingkat untuk TP yang belum dinilai berdasarkan penugasan mengajar / kode
UPDATE learning_objectives
SET tingkat = 10, fase = 'Fase E'
WHERE (tingkat = 0 OR tingkat IS NULL) AND (kode_tp LIKE 'TP-10%' OR kode_tp LIKE '10%');

UPDATE learning_objectives
SET tingkat = 11, fase = 'Fase F'
WHERE (tingkat = 0 OR tingkat IS NULL) AND deskripsi ILIKE '%kelas xi%';

UPDATE learning_objectives lo
SET tingkat = sub.tingkat,
    fase = CASE WHEN sub.tingkat = 10 THEN 'Fase E' ELSE 'Fase F' END
FROM (
    SELECT ta.guru_id, ta.subject_id, MIN(r.tingkat) as tingkat
    FROM teaching_assignments ta
    JOIN rombels r ON r.id = ta.rombel_id
    GROUP BY ta.guru_id, ta.subject_id
) sub
WHERE lo.guru_id = sub.guru_id AND lo.subject_id = sub.subject_id AND (lo.tingkat = 0 OR lo.tingkat IS NULL);
