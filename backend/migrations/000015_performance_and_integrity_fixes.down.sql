-- 000015_performance_and_integrity_fixes.down.sql

-- Kembalikan FK students.rombel_id
ALTER TABLE students DROP CONSTRAINT IF EXISTS students_rombel_id_fkey;
ALTER TABLE students
    ADD CONSTRAINT students_rombel_id_fkey
    FOREIGN KEY (rombel_id) REFERENCES rombels(id) ON DELETE CASCADE;

-- Hapus unique indexes baru
DROP INDEX IF EXISTS uq_semesters_identity;
DROP INDEX IF EXISTS uq_pkl_tp_jurusan_kode;
DROP INDEX IF EXISTS uq_subject_groups_lower_kode;
DROP INDEX IF EXISTS uq_users_lower_email;
CREATE INDEX IF NOT EXISTS idx_users_lower_email ON users (LOWER(email));

DROP INDEX IF EXISTS uq_users_nip_nik_nonempty;
ALTER TABLE users ADD CONSTRAINT users_nip_nik_key UNIQUE (nip_nik);

-- Kembalikan 5 redundant indexes
CREATE INDEX IF NOT EXISTS idx_teaching_assignments_guru ON teaching_assignments (guru_id);
CREATE INDEX IF NOT EXISTS idx_learning_objectives_guru_subject ON learning_objectives (guru_id, subject_id);
CREATE INDEX IF NOT EXISTS idx_k3_assignments_guru ON k3_assignments (guru_id);
CREATE INDEX IF NOT EXISTS idx_pkl_grade_details_grade ON pkl_grade_details (pkl_grade_id);
CREATE INDEX IF NOT EXISTS idx_grade_details_grade ON grade_details (grade_id);

-- Hapus index baru
DROP INDEX IF EXISTS idx_pkl_grade_details_tp;
DROP INDEX IF EXISTS idx_pkl_groups_pembimbing;
DROP INDEX IF EXISTS idx_pkl_groups_dudika;
DROP INDEX IF EXISTS idx_pkl_grades_sem;
DROP INDEX IF EXISTS idx_pkl_grades_group_sem;
DROP INDEX IF EXISTS idx_users_dapodik_id;
DROP INDEX IF EXISTS idx_users_role_active;
DROP INDEX IF EXISTS idx_subjects_dapodik_mapel_id;
DROP INDEX IF EXISTS idx_ta_dapodik_pembelajaran_id;
DROP INDEX IF EXISTS idx_ta_semester_id;
DROP INDEX IF EXISTS idx_ta_subject_id;
DROP INDEX IF EXISTS idx_ta_rombel_guru;
DROP INDEX IF EXISTS idx_students_nisn;
DROP INDEX IF EXISTS idx_students_dapodik_id;
DROP INDEX IF EXISTS idx_students_rombel_active_name;
DROP INDEX IF EXISTS idx_rombels_wali_kelas;
DROP INDEX IF EXISTS idx_grades_subject_id;
DROP INDEX IF EXISTS idx_grades_sem_rombel_sub_graded;
DROP INDEX IF EXISTS idx_grades_rombel_sem_sub;

CREATE INDEX IF NOT EXISTS idx_grades_rombel_subject_sem ON grades (rombel_id, subject_id, semester_id);
