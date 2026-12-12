import { api } from './api';
import {
  GradeSheetResponse,
  BatchSaveGradesPayload,
  RecapMatrixResponse,
  AttendanceItem,
  ExtracurricularItem,
  WaliNoteItem,
  Semester,
} from '../types';

export const gradeService = {
  // 1. Penilaian Mata Pelajaran per TP
  async getGradeSheet(
    rombelId: string,
    subjectId: string,
    semesterId?: string,
    guruIdOrSignal?: string | AbortSignal,
    signal?: AbortSignal
  ): Promise<GradeSheetResponse> {
    const guruId = typeof guruIdOrSignal === 'string' ? guruIdOrSignal : undefined;
    const effectiveSignal = typeof guruIdOrSignal === 'string' ? signal : guruIdOrSignal;
    const params = new URLSearchParams();
    if (semesterId) params.append('semester_id', semesterId);
    if (guruId) params.append('guru_id', guruId);
    const query = params.toString() ? `?${params.toString()}` : '';
    return api.get<GradeSheetResponse>(`/grades/${rombelId}/${subjectId}${query}`, { signal: effectiveSignal });
  },

  async batchSaveGrades(payload: BatchSaveGradesPayload): Promise<{ message: string; saved_count: number }> {
    return api.post('/grades/batch', payload);
  },

  async generateAutoDescriptions(
    subjectId: string,
    students: {
      student_id: string;
      nilai_akhir?: number;
      tp_scores: { learning_objective_id: string; nilai: number }[];
    }[],
    options?: { rombel_id?: string; tingkat?: number; guru_id?: string }
  ): Promise<{
    results: {
      student_id: string;
      nilai_akhir: number;
      deskripsi_capaian: string;
    }[];
  }> {
    return api.post('/grades/generate-descriptions', {
      subject_id: subjectId,
      rombel_id: options?.rombel_id,
      tingkat: options?.tingkat,
      guru_id: options?.guru_id,
      students,
    });
  },

  // 2. Rekap Matriks Nilai (Wali Kelas)
  async getRecapMatrix(rombelId: string, semesterId?: string, signal?: AbortSignal): Promise<RecapMatrixResponse> {
    const query = semesterId ? `?semester_id=${semesterId}` : '';
    return api.get<RecapMatrixResponse>(`/wali-kelas/${rombelId}/recap${query}`, { signal });
  },

  // 3. Presensi & Kehadiran
  async getAttendance(
    rombelId: string,
    semesterId?: string,
    signal?: AbortSignal
  ): Promise<{ attendances: AttendanceItem[]; semester: Semester }> {
    const query = semesterId ? `?semester_id=${semesterId}` : '';
    return api.get(`/attendance/${rombelId}${query}`, { signal });
  },

  async batchSaveAttendance(
    rombelId: string,
    attendances: { student_id: string; sakit: number; izin: number; tanpa_keterangan: number }[],
    semesterId?: string
  ): Promise<{ message: string }> {
    return api.post('/attendance/batch', {
      rombel_id: rombelId,
      semester_id: semesterId,
      attendances,
    });
  },

  // 4. Ekstrakurikuler
  async getExtracurriculars(
    rombelId: string,
    semesterId?: string,
    signal?: AbortSignal
  ): Promise<{ extracurriculars: ExtracurricularItem[]; semester: Semester }> {
    const query = semesterId ? `?semester_id=${semesterId}` : '';
    return api.get(`/extracurriculars/${rombelId}${query}`, { signal });
  },

  async saveExtracurricular(payload: {
    id?: string;
    student_id: string;
    rombel_id: string;
    semester_id?: string;
    nama_ekskul: string;
    predikat: string;
    keterangan: string;
  }): Promise<{ message: string; extracurricular: ExtracurricularItem }> {
    return api.post('/extracurriculars', payload);
  },

  async deleteExtracurricular(id: string): Promise<{ message: string }> {
    return api.delete(`/extracurriculars/${id}`);
  },

  // 5. Catatan Wali Kelas
  async getWaliNotes(
    rombelId: string,
    semesterId?: string,
    signal?: AbortSignal
  ): Promise<{ notes: WaliNoteItem[]; semester: Semester }> {
    const query = semesterId ? `?semester_id=${semesterId}` : '';
    return api.get(`/wali-notes/${rombelId}${query}`, { signal });
  },

  async batchSaveWaliNotes(
    rombelId: string,
    notes: { student_id: string; catatan: string }[],
    semesterId?: string
  ): Promise<{ message: string }> {
    return api.post('/wali-notes/batch', {
      rombel_id: rombelId,
      semester_id: semesterId,
      notes,
    });
  },
};
