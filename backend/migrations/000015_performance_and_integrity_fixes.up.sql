-- 000015_performance_and_integrity_fixes.up.sql
-- Fase 0: Perbaikan index kritis, penghapusan index redundan, dan penguatan integritas skema.

-- ============================================================================
-- 1. INDEX KRITIS YANG HILANG / SALAH URUTAN KOLOM
-- ============================================================================

-- 1a. grades: susun ulang (rombel_id, semester_id, subject_id) agar WHERE rombel_id=? AND semester_id=? tidak scan lintas semester
DROP INDEX IF EXISTS idx_grades_rombel_subject_sem;
CREATE INDEX IF NOT EXISTS idx_grades_rombel_sem_sub
    ON grades (rombel_id, semester_id, subject_id);

-- 1b. grades: partial composite index untuk GetGradeProgress (WHERE semester_id = ? AND nilai_akhir > 0 GROUP BY rombel_id, subject_id)
CREATE INDEX IF NOT EXISTS idx_grades_sem_rombel_sub_graded
    ON grades (semester_id, rombel_id, subject_id)
    WHERE nilai_akhir > 0;

-- 1c. grades: index subject_id untuk DeleteSubject & cek ketergantungan
CREATE INDEX IF NOT EXISTS idx_grades_subject_id
    ON grades (subject_id);

-- 1d. rombels: index wali_kelas_id untuk Login, GetMe, dan verifikasi Wali Kelas
CREATE INDEX IF NOT EXISTS idx_rombels_wali_kelas
    ON rombels (wali_kelas_id)
    WHERE wali_kelas_id IS NOT NULL AND wali_kelas_id <> '';

-- 1e. students: composite index untuk query daftar siswa aktif terurut per rombel + lookup dapodik/nisn
CREATE INDEX IF NOT EXISTS idx_students_rombel_active_name
    ON students (rombel_id, is_active, name);
CREATE INDEX IF NOT EXISTS idx_students_dapodik_id
    ON students (dapodik_id)
    WHERE dapodik_id IS NOT NULL AND dapodik_id <> '';
CREATE INDEX IF NOT EXISTS idx_students_nisn
    ON students (nisn)
    WHERE nisn IS NOT NULL AND nisn <> '';

-- 1f. teaching_assignments: index untuk verifikasi akses rapor, hapus mapel, dan filter semester
CREATE INDEX IF NOT EXISTS idx_ta_rombel_guru
    ON teaching_assignments (rombel_id, guru_id);
CREATE INDEX IF NOT EXISTS idx_ta_subject_id
    ON teaching_assignments (subject_id);
CREATE INDEX IF NOT EXISTS idx_ta_semester_id
    ON teaching_assignments (semester_id);
CREATE INDEX IF NOT EXISTS idx_ta_dapodik_pembelajaran_id
    ON teaching_assignments (dapodik_pembelajaran_id)
    WHERE dapodik_pembelajaran_id IS NOT NULL AND dapodik_pembelajaran_id <> '';

-- 1g. subjects: index dapodik_mapel_id untuk sinkronisasi Dapodik
CREATE INDEX IF NOT EXISTS idx_subjects_dapodik_mapel_id
    ON subjects (dapodik_mapel_id)
    WHERE dapodik_mapel_id IS NOT NULL AND dapodik_mapel_id > 0;

-- 1h. users: index role+is_active dan dapodik_id
CREATE INDEX IF NOT EXISTS idx_users_role_active
    ON users (role, is_active);
CREATE INDEX IF NOT EXISTS idx_users_dapodik_id
    ON users (dapodik_id)
    WHERE dapodik_id IS NOT NULL AND dapodik_id <> '';

-- 1i. PKL tables: index yang hilang pada pkl_grades, pkl_groups, dan pkl_grade_details
CREATE INDEX IF NOT EXISTS idx_pkl_grades_group_sem
    ON pkl_grades (pkl_group_id, semester_id);
CREATE INDEX IF NOT EXISTS idx_pkl_grades_sem
    ON pkl_grades (semester_id);
CREATE INDEX IF NOT EXISTS idx_pkl_groups_dudika
    ON pkl_groups (dudika_id);
CREATE INDEX IF NOT EXISTS idx_pkl_groups_pembimbing
    ON pkl_groups (pembimbing_id);
CREATE INDEX IF NOT EXISTS idx_pkl_grade_details_tp
    ON pkl_grade_details (pkl_learning_objective_id);

-- ============================================================================
-- 2. HAPUS 5 REDUNDANT INDEX (MENGURANGI WRITE AMPLIFICATION SAAT BULK SAVE)
-- ============================================================================

DROP INDEX IF EXISTS idx_grade_details_grade;             -- prefix dari uq_grade_learning_objective(grade_id, learning_objective_id)
DROP INDEX IF EXISTS idx_pkl_grade_details_grade;         -- prefix dari uq_pkl_grade_tp(pkl_grade_id, pkl_learning_objective_id)
DROP INDEX IF EXISTS idx_k3_assignments_guru;             -- prefix dari uq_k3_guru_jurusan(guru_id, jurusan_kode)
DROP INDEX IF EXISTS idx_learning_objectives_guru_subject;-- prefix dari idx_learning_objectives_guru_sub_tingkat(guru_id, subject_id, tingkat)
DROP INDEX IF EXISTS idx_teaching_assignments_guru;       -- prefix dari uq_teaching_assignment_coalesce(guru_id, subject_id, rombel_id, ...)

-- ============================================================================
-- 3. INTEGRITAS DATA & UNIQUE CONSTRAINTS
-- ============================================================================

-- 3a. users.nip_nik: izinkan banyak akun tanpa NIP/NIK (NULL/kosong) tanpa tabrakan constraint,
--     tetap wajib unik untuk NIP/NIK yang terisi.
UPDATE users SET nip_nik = NULL WHERE nip_nik = '';
ALTER TABLE users DROP CONSTRAINT IF EXISTS users_nip_nik_key;
CREATE UNIQUE INDEX IF NOT EXISTS uq_users_nip_nik_nonempty
    ON users (nip_nik)
    WHERE nip_nik IS NOT NULL AND nip_nik <> '';

-- 3b. users.email: jamin keunikan case-insensitive di level database
WITH ranked_emails AS (
    SELECT id, email,
           ROW_NUMBER() OVER (PARTITION BY LOWER(email) ORDER BY (role = 'admin') DESC, created_at ASC, id ASC) AS rn
    FROM users
)
UPDATE users u
SET email = CONCAT(SPLIT_PART(u.email, '@', 1), '+', LEFT(u.id, 6), '@', SPLIT_PART(u.email, '@', 2))
FROM ranked_emails r
WHERE u.id = r.id AND r.rn > 1 AND POSITION('@' IN u.email) > 0;

DROP INDEX IF EXISTS idx_users_lower_email;
CREATE UNIQUE INDEX IF NOT EXISTS uq_users_lower_email
    ON users (LOWER(email));

-- 3c. subject_groups.kode: jamin keunikan case-insensitive
WITH ranked_groups AS (
    SELECT kode,
           ROW_NUMBER() OVER (PARTITION BY LOWER(kode) ORDER BY urutan ASC, created_at ASC, kode ASC) AS rn
    FROM subject_groups
)
DELETE FROM subject_groups sg
USING ranked_groups r
WHERE sg.kode = r.kode AND r.rn > 1;

CREATE UNIQUE INDEX IF NOT EXISTS uq_subject_groups_lower_kode
    ON subject_groups (LOWER(kode));

-- 3d. pkl_learning_objectives: cegah duplikasi (jurusan_kode, kode_tp) tanpa menghapus grade_details
WITH ranked_pkl_tp AS (
    SELECT id, kode_tp,
           ROW_NUMBER() OVER (PARTITION BY jurusan_kode, kode_tp ORDER BY urutan ASC, created_at ASC, id ASC) AS rn
    FROM pkl_learning_objectives
)
UPDATE pkl_learning_objectives t
SET kode_tp = LEFT(CONCAT(t.kode_tp, '-', r.rn), 32)
FROM ranked_pkl_tp r
WHERE t.id = r.id AND r.rn > 1;

CREATE UNIQUE INDEX IF NOT EXISTS uq_pkl_tp_jurusan_kode
    ON pkl_learning_objectives (jurusan_kode, kode_tp);

-- 3e. semesters: cegah duplikasi (tahun_ajaran, semester, jenis_rapor)
CREATE UNIQUE INDEX IF NOT EXISTS uq_semesters_identity
    ON semesters (tahun_ajaran, semester, jenis_rapor);

-- 3f. students.rombel_id: ubah ON DELETE CASCADE menjadi ON DELETE RESTRICT
--     agar penghapusan rombel tidak menghancurkan siswa & seluruh riwayat nilai lintas semester.
ALTER TABLE students DROP CONSTRAINT IF EXISTS students_rombel_id_fkey;
ALTER TABLE students
    ADD CONSTRAINT students_rombel_id_fkey
    FOREIGN KEY (rombel_id) REFERENCES rombels(id) ON DELETE RESTRICT;
