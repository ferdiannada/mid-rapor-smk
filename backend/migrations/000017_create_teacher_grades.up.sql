ALTER TABLE grades
ADD COLUMN IF NOT EXISTS is_locked BOOLEAN DEFAULT false,
ADD COLUMN IF NOT EXISTS is_complete BOOLEAN DEFAULT true;

CREATE TABLE IF NOT EXISTS teacher_grades (
    id VARCHAR(64) PRIMARY KEY,
    guru_id VARCHAR(64) NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    student_id VARCHAR(64) NOT NULL REFERENCES students(id) ON DELETE CASCADE,
    subject_id VARCHAR(64) NOT NULL REFERENCES subjects(id) ON DELETE CASCADE,
    rombel_id VARCHAR(64) NOT NULL REFERENCES rombels(id) ON DELETE CASCADE,
    semester_id VARCHAR(64) NOT NULL REFERENCES semesters(id) ON DELETE CASCADE,
    nilai_akhir NUMERIC(5,2) DEFAULT 0,
    deskripsi_capaian TEXT,
    is_submitted BOOLEAN DEFAULT true,
    created_at TIMESTAMPTZ DEFAULT NOW(),
    updated_at TIMESTAMPTZ DEFAULT NOW(),
    CONSTRAINT uq_teacher_student_subject_rombel_sem
        UNIQUE (guru_id, student_id, subject_id, rombel_id, semester_id)
);

CREATE INDEX IF NOT EXISTS idx_teacher_grades_lookup
    ON teacher_grades (rombel_id, subject_id, semester_id, guru_id);

CREATE INDEX IF NOT EXISTS idx_teacher_grades_student
    ON teacher_grades (student_id, semester_id);

CREATE TABLE IF NOT EXISTS teacher_grade_details (
    id VARCHAR(64) PRIMARY KEY,
    teacher_grade_id VARCHAR(64) NOT NULL REFERENCES teacher_grades(id) ON DELETE CASCADE,
    learning_objective_id VARCHAR(64) NOT NULL REFERENCES learning_objectives(id) ON DELETE CASCADE,
    nilai NUMERIC(5,2) NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ DEFAULT NOW(),
    updated_at TIMESTAMPTZ DEFAULT NOW(),
    CONSTRAINT uq_teacher_grade_tp UNIQUE (teacher_grade_id, learning_objective_id)
);

CREATE INDEX IF NOT EXISTS idx_teacher_grade_details_tg
    ON teacher_grade_details (teacher_grade_id);

CREATE INDEX IF NOT EXISTS idx_teacher_grade_details_tp
    ON teacher_grade_details (learning_objective_id);

-- Backfill baseline from grades only when teacher_grades is empty so re-running
-- on databases that already hold teacher_grades data never mutates or collides on PK.
DO $$
BEGIN
    IF NOT EXISTS (SELECT 1 FROM teacher_grades LIMIT 1) THEN
        INSERT INTO teacher_grades (
            id, guru_id, student_id, subject_id, rombel_id, semester_id,
            nilai_akhir, deskripsi_capaian, is_submitted, created_at, updated_at
        )
        SELECT
            id, input_by, student_id, subject_id, rombel_id, semester_id,
            nilai_akhir, deskripsi_capaian, true, created_at, updated_at
        FROM grades
        WHERE input_by IS NOT NULL
        ON CONFLICT DO NOTHING;

        INSERT INTO teacher_grade_details (
            id, teacher_grade_id, learning_objective_id, nilai, created_at, updated_at
        )
        SELECT
            gd.id, gd.grade_id, gd.learning_objective_id, gd.nilai, gd.created_at, gd.updated_at
        FROM grade_details gd
        INNER JOIN teacher_grades tg ON tg.id = gd.grade_id
        ON CONFLICT DO NOTHING;
    END IF;
END $$;
