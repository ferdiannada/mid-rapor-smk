import { api } from './api';
import { StudentReportData, StudentTranscriptData, GradeProgressResponse } from '../types';

export const reportService = {
  async getGradeProgress(semesterId?: string, signal?: AbortSignal): Promise<GradeProgressResponse> {
    const query = semesterId ? `?semester_id=${semesterId}` : '';
    return api.get<GradeProgressResponse>(`/dashboard/grade-progress${query}`, { signal });
  },

  async getStudentTranscript(
    studentId: string,
    signal?: AbortSignal
  ): Promise<{ transcript: StudentTranscriptData }> {
    return api.get<{ transcript: StudentTranscriptData }>(`/reports/${studentId}/transcript`, { signal });
  },

  async getStudentReportPreview(
    studentId: string,
    semesterId?: string,
    signal?: AbortSignal
  ): Promise<{ report: StudentReportData }> {
    const query = semesterId ? `?semester_id=${semesterId}` : '';
    return api.get<{ report: StudentReportData }>(`/reports/${studentId}/preview${query}`, { signal });
  },

  async getStudentReportHTML(
    studentId: string,
    semesterId?: string,
    density?: string,
    signal?: AbortSignal
  ): Promise<string> {
    const params = new URLSearchParams();
    if (semesterId) params.append('semester_id', semesterId);
    if (density) params.append('density', density);
    const query = params.toString() ? `?${params.toString()}` : '';
    return api.get<string>(`/reports/${studentId}/html${query}`, { signal });
  },

  async downloadStudentPDF(
    studentId: string,
    studentName: string,
    nisn: string,
    semesterId?: string,
    density?: string
  ): Promise<void> {
    const params = new URLSearchParams();
    if (semesterId) params.append('semester_id', semesterId);
    if (density) params.append('density', density);
    const query = params.toString() ? `?${params.toString()}` : '';
    await api.downloadBlob(
      `/reports/${studentId}/pdf${query}`,
      `Rapor_${nisn || 'Siswa'}_${studentName.replace(/\s+/g, '_')}.pdf`,
      'Gagal mengunduh file PDF rapor'
    );
  },

  async downloadRombelZip(
    rombelId: string,
    rombelName: string,
    semesterId?: string,
    density?: string
  ): Promise<void> {
    const params = new URLSearchParams();
    if (semesterId) params.append('semester_id', semesterId);
    if (density) params.append('density', density);
    const query = params.toString() ? `?${params.toString()}` : '';
    await api.downloadBlob(
      `/reports/rombel/${rombelId}/zip${query}`,
      `Rapor_${rombelName.replace(/\s+/g, '_')}.zip`,
      'Gagal mengunduh file ZIP rapor rombel'
    );
  },
};
