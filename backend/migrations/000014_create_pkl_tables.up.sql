-- 000014_create_pkl_tables.up.sql

CREATE TABLE IF NOT EXISTS k3_assignments (
    id VARCHAR(64) PRIMARY KEY,
    guru_id VARCHAR(64) NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    jurusan_kode VARCHAR(64) NOT NULL,
    jurusan_nama VARCHAR(150) NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ DEFAULT NOW(),
    updated_at TIMESTAMPTZ DEFAULT NOW(),
    CONSTRAINT uq_k3_guru_jurusan UNIQUE (guru_id, jurusan_kode)
);

CREATE INDEX IF NOT EXISTS idx_k3_assignments_guru ON k3_assignments (guru_id);
CREATE INDEX IF NOT EXISTS idx_k3_assignments_jurusan ON k3_assignments (jurusan_kode);

CREATE TABLE IF NOT EXISTS pkl_dudikas (
    id VARCHAR(64) PRIMARY KEY,
    nama VARCHAR(255) NOT NULL,
    alamat TEXT NOT NULL DEFAULT '',
    bidang_usaha VARCHAR(150) NOT NULL DEFAULT '',
    nama_pimpinan VARCHAR(150) NOT NULL DEFAULT '',
    telepon VARCHAR(32) NOT NULL DEFAULT '',
    created_at TIMESTAMPTZ DEFAULT NOW(),
    updated_at TIMESTAMPTZ DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_pkl_dudikas_nama ON pkl_dudikas (nama);

CREATE TABLE IF NOT EXISTS pkl_groups (
    id VARCHAR(64) PRIMARY KEY,
    semester_id VARCHAR(64) NOT NULL REFERENCES semesters(id) ON DELETE CASCADE,
    jurusan_kode VARCHAR(64) NOT NULL,
    dudika_id VARCHAR(64) NOT NULL REFERENCES pkl_dudikas(id) ON DELETE RESTRICT,
    tutor_dudika_nama VARCHAR(255) NOT NULL,
    tutor_dudika_jabatan VARCHAR(150) NOT NULL DEFAULT '',
    pembimbing_id VARCHAR(64) NOT NULL REFERENCES users(id) ON DELETE RESTRICT,
    tanggal_mulai VARCHAR(32) NOT NULL DEFAULT '',
    tanggal_selesai VARCHAR(32) NOT NULL DEFAULT '',
    catatan TEXT NOT NULL DEFAULT '',
    created_by VARCHAR(64) REFERENCES users(id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ DEFAULT NOW(),
    updated_at TIMESTAMPTZ DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_pkl_groups_sem_pembimbing ON pkl_groups (semester_id, pembimbing_id);
CREATE INDEX IF NOT EXISTS idx_pkl_groups_sem_jurusan ON pkl_groups (semester_id, jurusan_kode);

CREATE TABLE IF NOT EXISTS pkl_group_members (
    id VARCHAR(64) PRIMARY KEY,
    pkl_group_id VARCHAR(64) NOT NULL REFERENCES pkl_groups(id) ON DELETE CASCADE,
    student_id VARCHAR(64) NOT NULL REFERENCES students(id) ON DELETE CASCADE,
    semester_id VARCHAR(64) NOT NULL REFERENCES semesters(id) ON DELETE CASCADE,
    created_at TIMESTAMPTZ DEFAULT NOW(),
    CONSTRAINT uq_pkl_member_student_semester UNIQUE (student_id, semester_id)
);

CREATE INDEX IF NOT EXISTS idx_pkl_group_members_group ON pkl_group_members (pkl_group_id);
CREATE INDEX IF NOT EXISTS idx_pkl_group_members_sem ON pkl_group_members (semester_id);

CREATE TABLE IF NOT EXISTS pkl_learning_objectives (
    id VARCHAR(64) PRIMARY KEY,
    jurusan_kode VARCHAR(64) NOT NULL,
    elemen VARCHAR(255) NOT NULL,
    kode_tp VARCHAR(32) NOT NULL,
    deskripsi TEXT NOT NULL,
    urutan INTEGER NOT NULL DEFAULT 1,
    created_at TIMESTAMPTZ DEFAULT NOW(),
    updated_at TIMESTAMPTZ DEFAULT NOW()
);

CREATE INDEX IF NOT EXISTS idx_pkl_tp_jurusan ON pkl_learning_objectives (jurusan_kode, urutan);

CREATE TABLE IF NOT EXISTS pkl_grades (
    id VARCHAR(64) PRIMARY KEY,
    pkl_group_id VARCHAR(64) NOT NULL REFERENCES pkl_groups(id) ON DELETE CASCADE,
    student_id VARCHAR(64) NOT NULL REFERENCES students(id) ON DELETE CASCADE,
    rombel_id VARCHAR(64) NOT NULL REFERENCES rombels(id) ON DELETE CASCADE,
    semester_id VARCHAR(64) NOT NULL REFERENCES semesters(id) ON DELETE CASCADE,
    nilai_akhir NUMERIC(5,2) NOT NULL DEFAULT 0,
    deskripsi_capaian TEXT NOT NULL DEFAULT '',
    kokurikuler TEXT NOT NULL DEFAULT '',
    catatan_pembimbing TEXT NOT NULL DEFAULT '',
    input_by VARCHAR(64) REFERENCES users(id) ON DELETE SET NULL,
    created_at TIMESTAMPTZ DEFAULT NOW(),
    updated_at TIMESTAMPTZ DEFAULT NOW(),
    CONSTRAINT uq_pkl_grade_student_semester UNIQUE (student_id, semester_id)
);

CREATE INDEX IF NOT EXISTS idx_pkl_grades_group ON pkl_grades (pkl_group_id);
CREATE INDEX IF NOT EXISTS idx_pkl_grades_rombel_sem ON pkl_grades (rombel_id, semester_id);

CREATE TABLE IF NOT EXISTS pkl_grade_details (
    id VARCHAR(64) PRIMARY KEY,
    pkl_grade_id VARCHAR(64) NOT NULL REFERENCES pkl_grades(id) ON DELETE CASCADE,
    pkl_learning_objective_id VARCHAR(64) NOT NULL REFERENCES pkl_learning_objectives(id) ON DELETE CASCADE,
    nilai NUMERIC(5,2) NOT NULL DEFAULT 0,
    created_at TIMESTAMPTZ DEFAULT NOW(),
    updated_at TIMESTAMPTZ DEFAULT NOW(),
    CONSTRAINT uq_pkl_grade_tp UNIQUE (pkl_grade_id, pkl_learning_objective_id)
);

CREATE INDEX IF NOT EXISTS idx_pkl_grade_details_grade ON pkl_grade_details (pkl_grade_id);
