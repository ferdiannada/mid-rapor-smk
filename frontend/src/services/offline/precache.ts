import { masterService } from '../master.service';
import { gradeService } from '../grade.service';
import { saveMasterCache, getMasterCache } from './db';
import { connectionManager } from './connection';
import type { User, Rombel, Subject, TeachingAssignment } from '../../types';

let isPrecaching = false;

/**
 * Lightweight master-data precache on login (max 3 parallel requests).
 * Grade sheets, attendance, and notes are cached on-demand when opened
 * (or explicitly via downloadOfflineWorkspaceData).
 */
export async function precacheMasterData(user: User | null): Promise<void> {
  if (!user || isPrecaching || !connectionManager.isOnline) return;

  // Set guard synchronously before first await to eliminate TOCTOU race on double setUser
  isPrecaching = true;

  try {
    const lastTime = await getMasterCache<number>('last_precache_time');
    if (lastTime && Date.now() - lastTime < 10 * 60 * 1000) {
      return;
    }

    const [rombelRes, subjectRes, assignRes] = await Promise.all([
      masterService.getRombels().catch(() => ({ rombels: [] as Rombel[] })),
      masterService.getSubjects().catch(() => ({ subjects: [] as Subject[] })),
      user.role === 'guru'
        ? masterService.getMyTeachingAssignments().catch(() => ({ assignments: [] as TeachingAssignment[] }))
        : Promise.resolve({ assignments: [] as TeachingAssignment[] }),
    ]);

    const activeRombels = (rombelRes.rombels || []).filter((r) => (r.student_count || 0) > 0);
    const subjects = subjectRes.subjects || [];
    const assignments = assignRes.assignments || [];

    const writes: Promise<void>[] = [];
    if (activeRombels.length > 0) {
      writes.push(saveMasterCache('rombels', activeRombels));
    }
    if (subjects.length > 0) {
      writes.push(saveMasterCache('subjects', subjects));
    }
    if (user.role === 'guru') {
      writes.push(saveMasterCache('assignments', assignments));
    }

    await Promise.all(writes);
    await saveMasterCache('last_precache_time', Date.now());
  } catch (err) {
    console.warn('[OfflinePrecache] Gagal menjalankan pre-cache master data:', err);
  } finally {
    isPrecaching = false;
  }
}

/**
 * Explicit on-demand offline download with bounded concurrency (default 3)
 * for teachers preparing to grade completely offline.
 */
export async function downloadOfflineWorkspaceData(
  user: User | null,
  options?: { concurrency?: number; onProgress?: (completed: number, total: number) => void }
): Promise<{ completed: number; total: number }> {
  if (!user || !connectionManager.isOnline) {
    return { completed: 0, total: 0 };
  }

  const concurrency = Math.max(1, Math.min(options?.concurrency ?? 3, 5));
  const tasks: Array<() => Promise<void>> = [];

  if (user.role === 'guru') {
    const assignRes = await masterService.getMyTeachingAssignments().catch(() => ({ assignments: [] as TeachingAssignment[] }));
    const assignments = assignRes.assignments || [];
    await saveMasterCache('assignments', assignments);

    const uniqueRombelIds = Array.from(new Set(assignments.map((a) => a.rombel_id)));
    for (const rombelId of uniqueRombelIds) {
      tasks.push(async () => {
        const studentRes = await masterService.getRombelStudents(rombelId);
        if (studentRes?.students) {
          await saveMasterCache(`students:${rombelId}`, studentRes.students);
        }
      });
    }

    for (const assign of assignments) {
      tasks.push(async () => {
        const sheet = await gradeService.getGradeSheet(assign.rombel_id, assign.subject_id);
        if (sheet) {
          const semScope = sheet.semester?.id || 'active';
          await saveMasterCache(`grade_sheet:${semScope}:${assign.rombel_id}:${assign.subject_id}`, sheet);
        }
      });
    }

    const targetWaliRombels =
      user.wali_kelas_rombels && user.wali_kelas_rombels.length > 0
        ? user.wali_kelas_rombels
        : user.wali_kelas_rombel
        ? [user.wali_kelas_rombel]
        : [];

    for (const rb of targetWaliRombels) {
      if (!rb?.id) continue;
      const waliRombelId = rb.id;
      tasks.push(async () => {
        const attRes = await gradeService.getAttendance(waliRombelId);
        if (attRes?.attendances) {
          const semScope = attRes.semester?.id || 'active';
          await saveMasterCache(`attendance:${semScope}:${waliRombelId}`, attRes.attendances);
        }
      });
      tasks.push(async () => {
        const notesRes = await gradeService.getWaliNotes(waliRombelId);
        if (notesRes?.notes) {
          const semScope = notesRes.semester?.id || 'active';
          await saveMasterCache(`notes:${semScope}:${waliRombelId}`, notesRes.notes);
        }
      });
    }
  }

  const total = tasks.length;
  let completed = 0;
  let nextIdx = 0;

  const workers = Array.from({ length: Math.min(concurrency, total) }, async () => {
    while (nextIdx < total) {
      const idx = nextIdx++;
      try {
        await tasks[idx]();
      } catch {
        // Continue remaining tasks even if one sheet fails
      } finally {
        completed++;
        options?.onProgress?.(completed, total);
      }
    }
  });

  await Promise.all(workers);
  return { completed, total };
}
