import { masterService } from '../master.service';
import { gradeService } from '../grade.service';
import { saveMasterCache, getMasterCache } from './db';
import { connectionManager } from './connection';
import type { User, Rombel, Subject, TeachingAssignment } from '../../types';

let isPrecaching = false;

/**
 * Mengunduh dan menyimpan data master (rombel, mapel, penugasan, siswa, dan TP)
 * ke IndexedDB saat pengguna online agar dapat diakses seketika saat offline.
 */
export async function precacheMasterData(user: User | null): Promise<void> {
  if (!user || isPrecaching || !connectionManager.isOnline) return;

  // Cek apakah baru saja di-precache dalam 10 menit terakhir untuk efisiensi jaringan
  const lastTime = await getMasterCache<number>('last_precache_time');
  if (lastTime && Date.now() - lastTime < 10 * 60 * 1000) {
    return;
  }

  isPrecaching = true;

  try {
    // 1. Pre-cache Rombongan Belajar & Mata Pelajaran Umum
    const [rombelRes, subjectRes] = await Promise.all([
      masterService.getRombels().catch(() => ({ rombels: [] as Rombel[] })),
      masterService.getSubjects().catch(() => ({ subjects: [] as Subject[] })),
    ]);

    const activeRombels = (rombelRes.rombels || []).filter((r) => (r.student_count || 0) > 0);
    const subjects = subjectRes.subjects || [];

    if (activeRombels.length > 0) {
      await saveMasterCache('rombels', activeRombels);
    }
    if (subjects.length > 0) {
      await saveMasterCache('subjects', subjects);
    }

    // 2. Pre-cache Khusus Peran Guru
    if (user.role === 'guru') {
      const assignRes = await masterService.getMyTeachingAssignments().catch(() => ({ assignments: [] as TeachingAssignment[] }));
      const assignments = assignRes.assignments || [];
      await saveMasterCache('assignments', assignments);

      // Kumpulkan rombel unik yang diajar oleh guru ini
      const uniqueRombelIds = Array.from(new Set(assignments.map((a) => a.rombel_id)));

      // Pre-cache daftar siswa per rombel yang diajar
      for (const rombelId of uniqueRombelIds) {
        try {
          const studentRes = await masterService.getRombelStudents(rombelId);
          if (studentRes?.students) {
            await saveMasterCache(`students:${rombelId}`, studentRes.students);
          }
        } catch {
          // Lanjutkan jika ada satu rombel yang gagal
        }
      }

      // Pre-cache lembar nilai awal (grade sheet) untuk setiap kombinasi rombel & mapel guru
      for (const assign of assignments) {
        try {
          const sheet = await gradeService.getGradeSheet(assign.rombel_id, assign.subject_id);
          if (sheet) {
            await saveMasterCache(`grade_sheet:${assign.rombel_id}:${assign.subject_id}`, sheet);
          }
        } catch {
          // Lanjutkan
        }
      }

      // Pre-cache Data Wali Kelas jika guru merupakan wali kelas
      if (user.wali_kelas_rombel?.id) {
        const waliRombelId = user.wali_kelas_rombel.id;
        try {
          const [attRes, notesRes, waliStudentRes] = await Promise.all([
            gradeService.getAttendance(waliRombelId).catch(() => ({ attendances: [] })),
            gradeService.getWaliNotes(waliRombelId).catch(() => ({ notes: [] })),
            masterService.getRombelStudents(waliRombelId).catch(() => ({ students: [] })),
          ]);

          if (attRes?.attendances) {
            await saveMasterCache(`attendance:${waliRombelId}`, attRes.attendances);
          }
          if (notesRes?.notes) {
            await saveMasterCache(`notes:${waliRombelId}`, notesRes.notes);
          }
          if (waliStudentRes?.students) {
            await saveMasterCache(`students:${waliRombelId}`, waliStudentRes.students);
          }
        } catch {
          // Abaikan
        }
      }
    } else if (user.role === 'admin') {
      // Untuk Admin: Pre-cache siswa pada 5 rombel pertama agar siap uji
      for (const r of activeRombels.slice(0, 10)) {
        try {
          const studentRes = await masterService.getRombelStudents(r.id);
          if (studentRes?.students) {
            await saveMasterCache(`students:${r.id}`, studentRes.students);
          }
        } catch {
          // Lanjutkan
        }
      }
    }

    await saveMasterCache('last_precache_time', Date.now());
  } catch (err) {
    console.warn('[OfflinePrecache] Gagal menjalankan pre-cache master data:', err);
  } finally {
    isPrecaching = false;
  }
}
