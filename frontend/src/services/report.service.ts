import { api } from './api';
import { StudentReportData, GradeProgressItem } from '../types';

export const reportService = {
  async getGradeProgress(semesterId?: string, signal?: AbortSignal): Promise<{ progress: GradeProgressItem[] }> {
    const query = semesterId ? `?semester_id=${semesterId}` : '';
    return api.get<{ progress: GradeProgressItem[] }>(`/dashboard/grade-progress${query}`, { signal });
  },

  async getStudentReportPreview(
    studentId: string,
    semesterId?: string,
    signal?: AbortSignal
  ): Promise<{ report: StudentReportData }> {
    const query = semesterId ? `?semester_id=${semesterId}` : '';
    return api.get<{ report: StudentReportData }>(`/reports/${studentId}/preview${query}`, { signal });
  },

  async downloadStudentPDF(
    studentId: string,
    studentName: string,
    nisn: string,
    semesterId?: string
  ): Promise<void> {
    const query = semesterId ? `?semester_id=${semesterId}` : '';
    await api.downloadBlob(
      `/reports/${studentId}/pdf${query}`,
      `Rapor_Mid_${nisn || 'Siswa'}_${studentName.replace(/\s+/g, '_')}.pdf`,
      'Gagal mengunduh file PDF rapor'
    );
  },

  async downloadRombelZip(
    rombelId: string,
    rombelName: string,
    semesterId?: string
  ): Promise<void> {
    const query = semesterId ? `?semester_id=${semesterId}` : '';
    await api.downloadBlob(
      `/reports/rombel/${rombelId}/zip${query}`,
      `Rapor_Mid_${rombelName.replace(/\s+/g, '_')}.zip`,
      'Gagal mengunduh file ZIP rapor rombel'
    );
  },
};
