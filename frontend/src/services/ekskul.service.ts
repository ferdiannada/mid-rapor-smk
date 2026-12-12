import { api } from './api';
import {
  ExtracurricularMaster,
  ExtracurricularMemberItem,
  RombelExtracurricularViewItem,
  Semester,
} from '../types';

export const ekskulService = {
  // -------------------------------------------------------------
  // Guru Pembina: Ekskul & Anggota Lintas Rombel
  // -------------------------------------------------------------
  async getMyEkskuls(semesterId?: string): Promise<{
    status: string;
    semester: Semester;
    ekskuls: ExtracurricularMaster[];
  }> {
    const params = semesterId ? `?semester_id=${semesterId}` : '';
    return api.get<{
      status: string;
      semester: Semester;
      ekskuls: ExtracurricularMaster[];
    }>(`/ekskul/my${params}`);
  },

  async getEkskulMembers(
    ekskulId: string,
    semesterId?: string
  ): Promise<{
    status: string;
    ekskul: ExtracurricularMaster;
    semester: Semester;
    members: ExtracurricularMemberItem[];
  }> {
    const params = semesterId ? `?semester_id=${semesterId}` : '';
    return api.get<{
      status: string;
      ekskul: ExtracurricularMaster;
      semester: Semester;
      members: ExtracurricularMemberItem[];
    }>(`/ekskul/${ekskulId}/members${params}`);
  },

  async addMembers(
    ekskulId: string,
    studentIds: string[],
    semesterId?: string
  ): Promise<{ status: string; message: string }> {
    return api.post(`/ekskul/${ekskulId}/members`, {
      student_ids: studentIds,
      semester_id: semesterId,
    });
  },

  async removeMember(
    ekskulId: string,
    studentId: string,
    semesterId?: string
  ): Promise<{ status: string; message: string }> {
    const params = semesterId ? `?semester_id=${semesterId}` : '';
    return api.delete(`/ekskul/${ekskulId}/members/${studentId}${params}`);
  },

  async batchSaveGrades(
    ekskulId: string,
    grades: {
      student_id: string;
      predikat: string;
      keterangan: string;
    }[],
    semesterId?: string
  ): Promise<{ status: string; message: string; saved_count: number }> {
    return api.post(`/ekskul/${ekskulId}/grades/batch`, {
      semester_id: semesterId,
      grades,
    });
  },

  // -------------------------------------------------------------
  // Wali Kelas: Pantauan Ekstrakurikuler Rombel (Read-Only)
  // -------------------------------------------------------------
  async getRombelExtracurriculars(
    rombelId: string,
    semesterId?: string,
    signal?: AbortSignal
  ): Promise<{
    status: string;
    semester: Semester;
    extracurriculars: RombelExtracurricularViewItem[];
  }> {
    const params = semesterId ? `?semester_id=${semesterId}` : '';
    return api.get<{
      status: string;
      semester: Semester;
      extracurriculars: RombelExtracurricularViewItem[];
    }>(`/extracurriculars/rombel/${rombelId}${params}`, { signal });
  },

  // -------------------------------------------------------------
  // Admin: Kelola Master Ekstrakurikuler & Penunjukan Pembina
  // -------------------------------------------------------------
  async getMasters(semesterId?: string): Promise<{
    status: string;
    semester: Semester;
    ekskuls: ExtracurricularMaster[];
  }> {
    const params = semesterId ? `?semester_id=${semesterId}` : '';
    return api.get<{
      status: string;
      semester: Semester;
      ekskuls: ExtracurricularMaster[];
    }>(`/admin/ekskul/masters${params}`);
  },

  async createMaster(data: {
    nama: string;
    kategori?: string;
    pembina_id?: string;
    deskripsi?: string;
    is_active?: boolean;
  }): Promise<{
    status: string;
    message: string;
    ekskul: ExtracurricularMaster;
  }> {
    return api.post('/admin/ekskul/masters', data);
  },

  async updateMaster(
    id: string,
    data: {
      nama?: string;
      kategori?: string;
      pembina_id?: string;
      deskripsi?: string;
      is_active?: boolean;
    }
  ): Promise<{
    status: string;
    message: string;
    ekskul: ExtracurricularMaster;
  }> {
    return api.put(`/admin/ekskul/masters/${id}`, data);
  },

  async deleteMaster(id: string): Promise<{ status: string; message: string }> {
    return api.delete(`/admin/ekskul/masters/${id}`);
  },

  // -------------------------------------------------------------
  // Admin: Konsolidasi Paksa / Force Unlock Team Teaching
  // -------------------------------------------------------------
  async forceConsolidateGrades(data: {
    rombel_id: string;
    subject_id: string;
    semester_id?: string;
  }): Promise<{ status: string; message: string }> {
    return api.post('/admin/grades/force-consolidate', data);
  },
};
