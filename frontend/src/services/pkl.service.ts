import { api } from './api';
import {
  K3Assignment,
  PklDudika,
  PklGroup,
  AvailablePklStudent,
  PklLearningObjective,
  PklStudentGradeRow,
  PklMonitoringResponse,
  PklStudentReportData,
  Rombel,
  Student,
  User,
} from '../types';

export interface SavePklGroupPayload {
  semester_id?: string;
  jurusan_kode: string;
  dudika_id: string;
  tutor_dudika_nama: string;
  tutor_dudika_jabatan?: string;
  pembimbing_id: string;
  tanggal_mulai?: string;
  tanggal_selesai?: string;
  catatan?: string;
  student_ids: string[];
}

export interface SavePklGradesPayload {
  grades: {
    student_id: string;
    nilai_akhir: number;
    deskripsi_capaian: string;
    kokurikuler: string;
    catatan_pembimbing: string;
    tp_scores: { pkl_learning_objective_id: string; nilai: number }[];
  }[];
}

export const pklService = {
  // K3 Assignments (Admin)
  async getK3Assignments(): Promise<{ k3_assignments: K3Assignment[]; available_jurusans: string[] }> {
    return api.get('/admin/k3-assignments');
  },

  async createK3Assignment(payload: { guru_id: string; jurusan_kode: string; jurusan_nama?: string }): Promise<{ message: string; k3_assignment: K3Assignment }> {
    return api.post('/admin/k3-assignments', payload);
  },

  async deleteK3Assignment(id: string): Promise<{ message: string }> {
    return api.delete(`/admin/k3-assignments/${id}`);
  },

  // Jurusans & Teachers for PKL Admin/K3
  async getAvailableJurusans(): Promise<{ jurusans: string[] }> {
    return api.get('/pkl/jurusans');
  },

  async getPklTeachers(): Promise<{ teachers: User[] }> {
    return api.get('/pkl/teachers');
  },

  // Master DUDIKA
  async listDudikas(q?: string): Promise<{ dudikas: PklDudika[] }> {
    const query = q ? `?q=${encodeURIComponent(q)}` : '';
    return api.get(`/pkl/dudikas${query}`);
  },

  async createDudika(payload: Omit<PklDudika, 'id' | 'created_at'>): Promise<{ message: string; dudika: PklDudika }> {
    return api.post('/pkl/dudikas', payload);
  },

  async updateDudika(id: string, payload: Omit<PklDudika, 'id' | 'created_at'>): Promise<{ message: string; dudika: PklDudika }> {
    return api.put(`/pkl/dudikas/${id}`, payload);
  },

  async deleteDudika(id: string): Promise<{ message: string }> {
    return api.delete(`/pkl/dudikas/${id}`);
  },

  // PKL Groups
  async listGroups(
    params?: { jurusan_kode?: string; pembimbing_id?: string; semester_id?: string },
    signal?: AbortSignal
  ): Promise<{ groups: PklGroup[] }> {
    const qs = new URLSearchParams();
    if (params?.jurusan_kode) qs.set('jurusan_kode', params.jurusan_kode);
    if (params?.pembimbing_id) qs.set('pembimbing_id', params.pembimbing_id);
    if (params?.semester_id) qs.set('semester_id', params.semester_id);
    const suffix = qs.toString() ? `?${qs.toString()}` : '';
    return api.get(`/pkl/groups${suffix}`, { signal });
  },

  async getMyGroups(semesterId?: string, signal?: AbortSignal): Promise<{ groups: PklGroup[] }> {
    const query = semesterId ? `?semester_id=${encodeURIComponent(semesterId)}` : '';
    return api.get(`/pkl/groups/my${query}`, { signal });
  },

  async getAvailableStudents(
    params?: {
      jurusan_kode?: string;
      exclude_group_id?: string;
      all_tingkat?: boolean;
    },
    signal?: AbortSignal
  ): Promise<{ students: AvailablePklStudent[] }> {
    const qs = new URLSearchParams();
    if (params?.jurusan_kode) qs.set('jurusan_kode', params.jurusan_kode);
    if (params?.exclude_group_id) qs.set('exclude_group_id', params.exclude_group_id);
    if (params?.all_tingkat) qs.set('all_tingkat', 'true');
    const suffix = qs.toString() ? `?${qs.toString()}` : '';
    return api.get(`/pkl/available-students${suffix}`, { signal });
  },

  async createGroup(payload: SavePklGroupPayload): Promise<{ message: string; group: PklGroup }> {
    return api.post('/pkl/groups', payload);
  },

  async updateGroup(id: string, payload: SavePklGroupPayload): Promise<{ message: string; group: PklGroup }> {
    return api.put(`/pkl/groups/${id}`, payload);
  },

  async deleteGroup(id: string): Promise<{ message: string }> {
    return api.delete(`/pkl/groups/${id}`);
  },

  // TP PKL
  async listLearningObjectives(
    jurusanKode: string,
    signal?: AbortSignal
  ): Promise<{ learning_objectives: PklLearningObjective[] }> {
    return api.get(`/pkl/learning-objectives?jurusan_kode=${encodeURIComponent(jurusanKode)}`, { signal });
  },

  async createLearningObjective(payload: Omit<PklLearningObjective, 'id'>): Promise<{ message: string; learning_objective: PklLearningObjective }> {
    return api.post('/pkl/learning-objectives', payload);
  },

  async updateLearningObjective(
    id: string,
    payload: { elemen: string; kode_tp: string; deskripsi: string; urutan: number }
  ): Promise<{ message: string; learning_objective: PklLearningObjective }> {
    return api.put(`/pkl/learning-objectives/${id}`, payload);
  },

  async deleteLearningObjective(id: string): Promise<{ message: string }> {
    return api.delete(`/pkl/learning-objectives/${id}`);
  },

  // PKL Grades
  async getGroupGrades(groupId: string, signal?: AbortSignal): Promise<{
    group: PklGroup;
    learning_objectives: PklLearningObjective[];
    students: PklStudentGradeRow[];
  }> {
    return api.get(`/pkl/groups/${groupId}/grades`, { signal });
  },

  async saveGroupGrades(groupId: string, payload: SavePklGradesPayload): Promise<{ message: string; saved_count: number }> {
    return api.post(`/pkl/groups/${groupId}/grades`, payload);
  },

  async generateDescriptions(
    groupId: string,
    items: {
      student_id: string;
      nilai_akhir: number;
      tp_scores: { pkl_learning_objective_id: string; nilai: number }[];
    }[]
  ): Promise<{ descriptions: Record<string, string> }> {
    return api.post(`/pkl/groups/${groupId}/generate-descriptions`, { items });
  },

  // Monitoring & Certificate Export
  async getMonitoring(jurusanKode?: string, signal?: AbortSignal): Promise<PklMonitoringResponse> {
    const query = jurusanKode ? `?jurusan_kode=${encodeURIComponent(jurusanKode)}` : '';
    return api.get(`/pkl/monitoring${query}`, { signal });
  },

  async downloadCertificateCSV(jurusanKode?: string): Promise<void> {
    const query = jurusanKode ? `?jurusan_kode=${encodeURIComponent(jurusanKode)}` : '';
    await api.downloadBlob(
      `/pkl/export-certificate-data${query}`,
      `Data_Sertifikat_PKL_${jurusanKode || 'Semua_Jurusan'}.csv`,
      'Gagal mengunduh file CSV data sertifikat PKL'
    );
  },

  // Separate PKL Reports
  async getReportRombels(semesterId?: string, signal?: AbortSignal): Promise<{ rombels: Rombel[] }> {
    const query = semesterId ? `?semester_id=${encodeURIComponent(semesterId)}` : '';
    return api.get(`/pkl/reports/rombels${query}`, { signal });
  },

  async getReportRombelStudents(
    rombelId: string,
    semesterId?: string,
    signal?: AbortSignal
  ): Promise<{ students: Student[] }> {
    const query = semesterId ? `?semester_id=${encodeURIComponent(semesterId)}` : '';
    return api.get(`/pkl/reports/rombel/${rombelId}/students${query}`, { signal });
  },

  async getStudentReportPreview(
    studentId: string,
    semesterId?: string,
    signal?: AbortSignal
  ): Promise<{ report: PklStudentReportData }> {
    const query = semesterId ? `?semester_id=${encodeURIComponent(semesterId)}` : '';
    return api.get(`/pkl/reports/${studentId}/preview${query}`, { signal });
  },

  async downloadStudentPDF(studentId: string, studentName: string, nisn: string, semesterId?: string): Promise<void> {
    const query = semesterId ? `?semester_id=${encodeURIComponent(semesterId)}` : '';
    await api.downloadBlob(
      `/pkl/reports/${studentId}/pdf${query}`,
      `Rapor_PKL_${nisn || 'Siswa'}_${studentName.replace(/\s+/g, '_')}.pdf`,
      'Gagal mengunduh file PDF Rapor PKL'
    );
  },

  async downloadRombelZip(rombelId: string, rombelName: string, semesterId?: string): Promise<void> {
    const query = semesterId ? `?semester_id=${encodeURIComponent(semesterId)}` : '';
    await api.downloadBlob(
      `/pkl/reports/rombel/${rombelId}/zip${query}`,
      `Rapor_PKL_${rombelName.replace(/\s+/g, '_')}.zip`,
      'Gagal mengunduh arsip ZIP Rapor PKL'
    );
  },
};
