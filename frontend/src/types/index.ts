export type UserRole = 'admin' | 'guru';

export interface RombelInfo {
  id: string;
  name: string;
  tingkat: number;
  wali_kelas_id?: string;
  student_count?: number;
}

export interface User {
  id: string;
  name: string;
  email: string;
  role: UserRole;
  nip_nik?: string;
  phone?: string;
  dapodik_id?: string;
  is_initial_password: boolean;
  avatar_url?: string;
  wali_kelas_rombel?: RombelInfo | null;
  wali_kelas_rombels?: RombelInfo[];
  k3_assignments?: K3Assignment[];
  is_k3?: boolean;
  is_pkl_pembimbing?: boolean;
  is_manual_override?: boolean;
  is_active?: boolean;
}

export interface TeacherItem extends User {
  assignment_count: number;
  wali_rombel?: Rombel | null;
  wali_rombels?: Rombel[];
}

export interface Rombel {
  id: string;
  name: string;
  tingkat: number;
  wali_kelas_id?: string;
  wali_kelas?: User;
  student_count?: number;
  is_manual_override?: boolean;
  created_at?: string;
  updated_at?: string;
}

export interface Student {
  id: string;
  name: string;
  nisn: string;
  nis?: string;
  rombel_id: string;
  rombel?: Rombel;
  jenis_kelamin: string;
  tempat_lahir?: string;
  tanggal_lahir?: string;
  dapodik_id?: string;
  is_manual_override?: boolean;
  is_active?: boolean;
  created_at?: string;
}

export interface Subject {
  id: string;
  dapodik_mapel_id?: number;
  nama: string;
  kelompok: string;
  urutan?: number;
  learning_objective_count?: number;
  is_manual_override?: boolean;
  created_at?: string;
}

export interface TeachingAssignment {
  id: string;
  guru_id: string;
  guru?: User;
  subject_id: string;
  subject?: Subject;
  rombel_id: string;
  rombel?: Rombel;
  semester_id?: string;
  jam_per_minggu: number;
  is_manual_override?: boolean;
  created_at?: string;
}

export interface LearningObjective {
  id: string;
  subject_id: string;
  subject?: Subject;
  guru_id?: string;
  guru?: User;
  tingkat?: number;
  fase?: string;
  kode_tp: string;
  deskripsi: string;
  urutan: number;
  created_at?: string;
  updated_at?: string;
}

export interface Semester {
  id: string;
  tahun_ajaran: string;
  semester: number; // 1 = Ganjil, 2 = Genap
  jenis_rapor: string; // 'mid' | 'final' | 'akhir'
  is_active: boolean;
  created_at?: string;
  updated_at?: string;
}

export interface DashboardStats {
  total_teachers: number;
  total_students: number;
  total_rombels: number;
  total_subjects: number;
  active_semester?: Semester | null;
  my_assignments: number;
  my_student_reach: number;
}

export interface DapodikConfig {
  id: string;
  name: string;
  dapodik_host: string;
  dapodik_port: number;
  masked_token?: string;
  has_token?: boolean;
  npsn: string;
  timeout_seconds: number;
  is_active: boolean;
  updated_at?: string;
  updated_by?: string;
}

export interface TestConnectionResult {
  status: 'success' | 'failed';
  server: string;
  latency_ms: number;
  message: string;
  error?: string;
}

export interface SyncCategoryStat {
  created: number;
  updated: number;
  skipped: number;
  failed: number;
}

export interface SyncSummary {
  status: 'success' | 'partial' | 'error';
  duration_ms: number;
  mock_data_detected: boolean;
  summary: {
    gtk: SyncCategoryStat;
    rombel: SyncCategoryStat;
    siswa: SyncCategoryStat;
    mapel: SyncCategoryStat;
    penugasan: SyncCategoryStat;
  };
  details: string[];
  message?: string;
}

export interface DapodikSyncJobStatus {
  job_id: string;
  status: 'idle' | 'running' | 'completed' | 'failed';
  stage?: string;
  message?: string;
  started_at?: string;
  finished_at?: string;
  updated_at?: string;
  triggered_by?: string;
  dry_run?: boolean;
  summary?: SyncSummary | null;
  error?: string;
}

export interface DapodikSyncAcceptedResponse {
  status: 'accepted';
  message: string;
  job_id: string;
  job: DapodikSyncJobStatus;
}

export interface SyncOptions {
  sync_gtk: boolean;
  sync_rombel: boolean;
  sync_siswa: boolean;
  sync_pembelajaran: boolean;
  dry_run: boolean;
  preserve_manual_overrides?: boolean;
  purge_mock?: boolean;
}

// ==================== Phase 3 Types ====================

export interface TPScore {
  learning_objective_id: string;
  kode_tp: string;
  nilai: number;
}

export interface StudentGrade {
  student_id: string;
  student_name: string;
  nisn: string;
  nis?: string;
  grade_id?: string;
  nilai_akhir: number;
  deskripsi_capaian: string;
  tp_scores: TPScore[];
}

export interface TeamTeachingTeacher {
  guru_id: string;
  guru_name: string;
  has_submitted: boolean;
  is_current_user: boolean;
  jam_per_minggu: number;
}

export interface TeamTeachingStatus {
  is_team_teaching: boolean;
  total_teachers: number;
  submitted_teachers: number;
  is_complete: boolean;
  teachers: TeamTeachingTeacher[];
}

export interface GradeSheetResponse {
  status: string;
  semester: Semester;
  rombel: Rombel;
  subject: Subject;
  learning_objectives: LearningObjective[];
  students: StudentGrade[];
  team_teaching?: TeamTeachingStatus;
}

export interface BatchSaveGradesPayload {
  rombel_id: string;
  subject_id: string;
  semester_id?: string;
  guru_id?: string;
  grades: {
    student_id: string;
    tp_scores: { learning_objective_id: string; nilai: number }[];
    nilai_akhir?: number;
    deskripsi_capaian?: string;
  }[];
}

export interface SubjectRecapItem {
  id: string;
  nama: string;
  kelompok: string;
  guru_name: string;
  rata_kelas: number;
}

export interface StudentSubjectGrade {
  nilai_akhir: number;
  deskripsi_capaian: string;
  is_locked?: boolean;
}

export interface StudentRecapRow {
  student_id: string;
  student_name: string;
  nisn: string;
  nis?: string;
  grades: Record<string, StudentSubjectGrade>;
  rata_rata: number;
  peringkat: number;
}

export interface RecapMatrixResponse {
  status: string;
  semester: Semester;
  rombel: Rombel;
  subjects: SubjectRecapItem[];
  students: StudentRecapRow[];
}

export interface AttendanceItem {
  student_id: string;
  student_name: string;
  nisn: string;
  nis?: string;
  attendance_id?: string;
  sakit: number;
  izin: number;
  tanpa_keterangan: number;
  total: number;
}

export interface ExtracurricularItem {
  id: string;
  student_id: string;
  student?: Student;
  rombel_id: string;
  semester_id: string;
  nama_ekskul: string;
  predikat: string; // 'Sangat Baik' | 'Baik' | 'Cukup'
  keterangan: string;
  created_at?: string;
}

export interface ExtracurricularMaster {
  id: string;
  nama: string;
  kategori: string;
  pembina_id?: string;
  pembina?: User;
  deskripsi?: string;
  is_active: boolean;
  member_count?: number;
  created_at?: string;
  updated_at?: string;
}

export interface ExtracurricularMemberItem {
  id: string;
  extracurricular_id: string;
  student_id: string;
  student_name: string;
  nisn: string;
  nis?: string;
  jenis_kelamin?: string;
  rombel_id: string;
  rombel_name: string;
  tingkat: number;
  predikat: string;
  keterangan: string;
  updated_at?: string;
}

export interface RombelExtracurricularViewItem {
  student_id: string;
  student_name: string;
  nisn: string;
  ekskul_id: string;
  nama_ekskul: string;
  kategori: string;
  pembina_name: string;
  predikat: string;
  keterangan: string;
  is_final: boolean;
}

export interface WaliNoteItem {
  student_id: string;
  student_name: string;
  nisn: string;
  nis?: string;
  note_id?: string;
  catatan: string;
}

// ==================== Phase 4 Types ====================

export interface ReportSubjectGrade {
  no: number;
  subject_id: string;
  subject_nama: string;
  kelompok: string;
  guru_nama: string;
  nilai_akhir: number;
  deskripsi_capaian: string;
}

export interface ReportGradeGroup {
  kode_kelompok: string;
  nama_kelompok: string;
  grades: ReportSubjectGrade[];
}

export interface SubjectGroupSummary {
  kode: string;
  nama: string;
  deskripsi: string;
  urutan?: number;
  count: number;
  subjects: Subject[];
}

export interface CreateSubjectGroupInput {
  kode: string;
  nama: string;
  deskripsi?: string;
  urutan?: number;
  subject_ids?: string[];
}

export interface UpdateSubjectGroupInput {
  kode?: string;
  nama: string;
  deskripsi?: string;
  urutan?: number;
}

export interface ReorderSubjectItem {
  id: string;
  urutan: number;
  kelompok?: string;
}

export interface ReorderSubjectGroupItem {
  kode: string;
  urutan: number;
}

export type SemesterFormat =
  | 'tiered_label'
  | 'tiered_number'
  | 'standard_label'
  | 'standard_number';

export interface SchoolProfile {
  id: string;
  nama_sekolah: string;
  npsn: string;
  nss?: string;
  bentuk_pendidikan?: string;
  status_sekolah?: string;
  alamat?: string;
  desa_kelurahan?: string;
  kecamatan?: string;
  kabupaten_kota?: string;
  provinsi?: string;
  kode_pos?: string;
  telepon?: string;
  email?: string;
  website?: string;
  kop_baris_1?: string;
  kop_baris_2?: string;
  kop_baris_3?: string;
  logo_kiri?: string;
  logo_kanan?: string;
  kepala_sekolah_nama?: string;
  kepala_sekolah_nip?: string;
  titimangsa_tempat?: string;
  tanggal_rapor_pts?: string;
  tanggal_rapor_pas?: string;
  semester_format?: SemesterFormat;
  created_at?: string;
  updated_at?: string;
  updated_by?: string;
}

export interface StudentReportData {
  sekolah_nama: string;
  sekolah_npsn: string;
  sekolah_nss?: string;
  sekolah_alamat: string;
  sekolah_kelurahan?: string;
  sekolah_kecamatan?: string;
  sekolah_kabupaten?: string;
  sekolah_provinsi?: string;
  sekolah_kode_pos?: string;
  sekolah_telepon?: string;
  sekolah_email?: string;
  sekolah_website?: string;
  kop_baris_1?: string;
  kop_baris_2?: string;
  kop_baris_3?: string;
  logo_kiri?: string;
  logo_kanan?: string;
  tahun_ajaran: string;
  semester: string;
  jenis_rapor: string;
  jenis_rapor_code?: string;
  fase: string;
  kelas: string;
  student: Student;
  wali_kelas_nama: string;
  wali_kelas_nip: string;
  kepsek_nama: string;
  kepsek_nip: string;
  tanggal_cetak: string;
  kota_sekolah: string;
  grades?: ReportSubjectGrade[] | null;
  grouped_grades?: ReportGradeGroup[] | null;
  attendance: AttendanceItem | null;
  extracurricular?: ExtracurricularItem[] | null;
  wali_note: WaliNoteItem | null;
}

export interface GradeProgressItem {
  rombel_id: string;
  rombel_name: string;
  subject_id: string;
  subject_name: string;
  guru_ids?: string[];
  guru_name: string;
  total_students: number;
  graded_students: number;
  percentage: number;
  is_complete: boolean;
  is_team_teaching?: boolean;
  my_graded_students?: number;
  my_percentage?: number;
  my_is_complete?: boolean;
}

export type GradeProgressScope = 'admin' | 'guru' | 'wali_kelas';

export interface GradeProgressResponse {
  scope?: GradeProgressScope;
  progress: GradeProgressItem[];
  my_progress?: GradeProgressItem[];
  wali_progress?: GradeProgressItem[];
}

export interface StudentTranscriptGrade {
  subject_id: string;
  subject_nama: string;
  kelompok: string;
  kelompok_nama: string;
  urutan: number;
  nilai_akhir: number;
  deskripsi_capaian: string;
  is_locked: boolean;
}

export interface StudentTranscriptAttendance {
  sakit: number;
  izin: number;
  tanpa_keterangan: number;
  total: number;
}

export interface StudentTranscriptEkskul {
  nama_ekskul: string;
  predikat: string;
  keterangan: string;
}

export interface StudentTranscriptPkl {
  dudika_nama: string;
  nilai_akhir: number;
  deskripsi_capaian: string;
}

export interface StudentTranscriptPeriod {
  semester_id: string;
  tahun_ajaran: string;
  semester: number;
  jenis_rapor: string; // 'mid' | 'final'
  jenis_rapor_label: string;
  is_active: boolean;
  rombel_id: string;
  rombel_name: string;
  tingkat: number;
  fase: string;
  semester_ke: number; // 1..6
  semester_display: string;
  average_score: number;
  graded_subject_count: number;
  grades: StudentTranscriptGrade[];
  attendance: StudentTranscriptAttendance | null;
  wali_note: string;
  extracurriculars: StudentTranscriptEkskul[];
  pkl?: StudentTranscriptPkl | null;
}

export interface StudentTranscriptData {
  student: Student;
  current_rombel: Rombel | null;
  school_name: string;
  semester_format: string;
  total_periods: number;
  overall_average: number;
  completed_semesters: number[];
  periods: StudentTranscriptPeriod[];
}

// ==================== Modul PKL & K3 Types ====================

export interface K3Assignment {
  id: string;
  guru_id: string;
  guru?: User;
  jurusan_kode: string;
  jurusan_nama: string;
  created_at?: string;
}

export interface PklDudika {
  id: string;
  nama: string;
  alamat: string;
  bidang_usaha: string;
  nama_pimpinan: string;
  telepon: string;
  created_at?: string;
}

export interface PklGroupMember {
  id: string;
  pkl_group_id: string;
  student_id: string;
  student?: Student;
  semester_id: string;
}

export interface PklGroup {
  id: string;
  semester_id: string;
  jurusan_kode: string;
  dudika_id: string;
  dudika?: PklDudika;
  tutor_dudika_nama: string;
  tutor_dudika_jabatan: string;
  pembimbing_id: string;
  pembimbing?: User;
  tanggal_mulai: string;
  tanggal_selesai: string;
  catatan: string;
  members?: PklGroupMember[];
  member_count: number;
  graded_count: number;
  created_at?: string;
}

export interface AvailablePklStudent {
  id: string;
  name: string;
  nis: string;
  nisn: string;
  rombel_id: string;
  rombel_name: string;
  tingkat: number;
  jurusan_kode: string;
  is_placed: boolean;
  placed_group_id?: string;
  placed_dudika_nama?: string;
  placed_pembimbing_nama?: string;
}

export interface PklLearningObjective {
  id: string;
  jurusan_kode: string;
  elemen: string;
  kode_tp: string;
  deskripsi: string;
  urutan: number;
}

export interface PklTPScore {
  pkl_learning_objective_id: string;
  kode_tp: string;
  nilai: number;
}

export interface PklStudentGradeRow {
  student_id: string;
  student_name: string;
  nis: string;
  nisn: string;
  rombel_id: string;
  rombel_name: string;
  pkl_grade_id?: string;
  nilai_akhir: number;
  deskripsi_capaian: string;
  kokurikuler: string;
  catatan_pembimbing: string;
  tp_scores: PklTPScore[];
}

export interface PembimbingProgressItem {
  pembimbing_id: string;
  pembimbing_name: string;
  group_count: number;
  total_students: number;
  graded_students: number;
}

export interface PklMonitoringResponse {
  status: string;
  semester: Semester;
  summary: {
    total_students_xii: number;
    placed_students: number;
    unplaced_students: number;
    total_groups: number;
    graded_students: number;
  };
  pembimbing_progress: PembimbingProgressItem[];
}

export interface PklStudentReportData {
  sekolah_nama: string;
  sekolah_npsn: string;
  sekolah_alamat: string;
  sekolah_kecamatan?: string;
  sekolah_kabupaten?: string;
  sekolah_provinsi?: string;
  sekolah_kode_pos?: string;
  tahun_ajaran: string;
  semester: string;
  fase: string;
  kelas: string;
  student: Student;
  dudika_nama: string;
  dudika_alamat: string;
  tutor_dudika_nama: string;
  pembimbing_nama: string;
  tanggal_mulai: string;
  tanggal_selesai: string;
  nilai_akhir: number;
  deskripsi_capaian: string;
  kokurikuler: string;
  extracurricular?: ExtracurricularItem[] | null;
  attendance: AttendanceItem | null;
  wali_note: WaliNoteItem | null;
  wali_kelas_nama: string;
  wali_kelas_nip: string;
  kepsek_nama: string;
  kepsek_nip: string;
  tanggal_cetak: string;
  kota_sekolah: string;
  has_pkl_placement: boolean;
  has_pkl_grade: boolean;
}
