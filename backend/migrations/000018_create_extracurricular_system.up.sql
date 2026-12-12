CREATE TABLE IF NOT EXISTS extracurricular_masters (
    id VARCHAR(64) PRIMARY KEY,
    nama VARCHAR(128) NOT NULL,
    kategori VARCHAR(64) DEFAULT 'Pilihan',
    pembina_id VARCHAR(64) REFERENCES users(id) ON DELETE SET NULL,
    deskripsi TEXT,
    is_active BOOLEAN DEFAULT true,
    created_at TIMESTAMPTZ DEFAULT NOW(),
    updated_at TIMESTAMPTZ DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_ekskul_masters_pembina ON extracurricular_masters (pembina_id);
CREATE INDEX IF NOT EXISTS idx_ekskul_masters_active ON extracurricular_masters (is_active);

CREATE TABLE IF NOT EXISTS extracurricular_members (
    id VARCHAR(64) PRIMARY KEY,
    extracurricular_id VARCHAR(64) NOT NULL REFERENCES extracurricular_masters(id) ON DELETE CASCADE,
    student_id VARCHAR(64) NOT NULL REFERENCES students(id) ON DELETE CASCADE,
    semester_id VARCHAR(64) NOT NULL REFERENCES semesters(id) ON DELETE CASCADE,
    predikat VARCHAR(32) NOT NULL DEFAULT 'Baik',
    keterangan TEXT,
    input_by VARCHAR(64) REFERENCES users(id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ DEFAULT NOW(),
    updated_at TIMESTAMPTZ DEFAULT NOW(),
    CONSTRAINT uq_ekskul_member_sem UNIQUE (extracurricular_id, student_id, semester_id)
);

CREATE INDEX IF NOT EXISTS idx_ekskul_members_ekskul_sem ON extracurricular_members (extracurricular_id, semester_id);
CREATE INDEX IF NOT EXISTS idx_ekskul_members_student_sem ON extracurricular_members (student_id, semester_id);

-- Migrate legacy extracurriculars rows only when both new tables are empty
-- so existing extracurricular_masters and extracurricular_members data is never overwritten.
DO $$
DECLARE
    rec RECORD;
    v_master_id VARCHAR(64);
BEGIN
    IF NOT EXISTS (SELECT 1 FROM extracurricular_masters LIMIT 1)
       AND NOT EXISTS (SELECT 1 FROM extracurricular_members LIMIT 1) THEN
        FOR rec IN SELECT DISTINCT TRIM(nama_ekskul) AS nama FROM extracurriculars WHERE TRIM(nama_ekskul) != '' LOOP
            v_master_id := 'ekskul-' || md5(lower(rec.nama));

            INSERT INTO extracurricular_masters (id, nama, kategori, created_at, updated_at)
            VALUES (v_master_id, rec.nama, 'Pilihan', NOW(), NOW())
            ON CONFLICT DO NOTHING;
        END LOOP;

        INSERT INTO extracurricular_members (
            id, extracurricular_id, student_id, semester_id, predikat, keterangan, input_by, created_at, updated_at
        )
        SELECT
            e.id,
            'ekskul-' || md5(lower(TRIM(e.nama_ekskul))),
            e.student_id,
            e.semester_id,
            COALESCE(NULLIF(e.predikat, ''), 'Baik'),
            e.keterangan,
            e.input_by,
            e.created_at,
            e.updated_at
        FROM extracurriculars e
        WHERE TRIM(e.nama_ekskul) != ''
        ON CONFLICT DO NOTHING;
    END IF;
END $$;
