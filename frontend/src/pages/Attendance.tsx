import React, { useState, useEffect, useMemo, useRef, useCallback } from 'react';
import {
  CalendarCheck,
  MessageSquare,
  Trophy,
  Award,
  Save,
  Search,
  CheckCircle2,
  AlertCircle,
  RefreshCw,
  FileText,
  Wifi,
  WifiOff,
  Database,
} from 'lucide-react';
import { useAuth } from '../context/AuthContext';
import { masterService } from '../services/master.service';
import { gradeService } from '../services/grade.service';
import { ekskulService } from '../services/ekskul.service';
import { isAbortError, isRetryableOfflineError } from '../services/api';
import { useOfflineSync } from '../hooks/useOfflineSync';
import {
  saveDraft,
  getDraft,
  deleteDraft,
  deleteDraftIfOlderOrEqual,
  enqueueOutbox,
  outboxWorker,
  saveMasterCache,
  getMasterCache,
} from '../services/offline';
import {
  Rombel,
  Semester,
  Student,
  AttendanceItem,
  RombelExtracurricularViewItem,
  WaliNoteItem,
} from '../types';
import { SearchableRombelSelect } from '../components/common/SearchableRombelSelect';
import { M3Card, M3TextField } from '../components/m3';
import { GreetingCard, GreetingCardButton } from '../components/common/GreetingCard';
import { ActiveSemesterBanner } from '../components/common/ActiveSemesterBanner';
import { getSemesterEventMeta } from '../utils/semester';
import { useDebouncedValue } from '../hooks/useDebouncedValue';

const buildAttendanceDraftKey = (semesterId: string | undefined, rombelId: string) =>
  `attendance:${semesterId || 'active'}:${rombelId}:all`;

const buildNotesDraftKey = (semesterId: string | undefined, rombelId: string) =>
  `notes:${semesterId || 'active'}:${rombelId}:all`;

const buildAttendanceCacheKey = (semesterId: string | undefined, rombelId: string) =>
  `attendance:${semesterId || 'active'}:${rombelId}`;

const buildNotesCacheKey = (semesterId: string | undefined, rombelId: string) =>
  `notes:${semesterId || 'active'}:${rombelId}`;

interface AttendanceStudentRowProps {
  student: AttendanceItem;
  index: number;
  onChange: (studentId: string, field: 'sakit' | 'izin' | 'tanpa_keterangan', valStr: string) => void;
  onIncrement: (studentId: string, field: 'sakit' | 'izin' | 'tanpa_keterangan') => void;
}

const AttendanceStudentRow: React.FC<AttendanceStudentRowProps> = React.memo(
  ({ student: st, index: idx, onChange, onIncrement }) => (
    <tr className="hover:bg-m3-surface-container/30 transition-colors">
      <td className="py-3.5 px-3 text-center text-m3-outline font-medium">{idx + 1}</td>
      <td className="py-3.5 px-4 font-bold text-m3-on-surface truncate">{st.student_name}</td>
      <td className="py-3.5 px-3 text-m3-on-surface-variant font-mono text-[11px]">
        {st.nisn || '-'}
      </td>

      {/* Sakit */}
      <td className="py-2.5 px-3 text-center border-l border-m3-outline-variant/20">
        <div className="flex items-center justify-center gap-1.5">
          <input
            type="number"
            min="0"
            value={st.sakit}
            onChange={(e) => onChange(st.student_id, 'sakit', e.target.value)}
            className="w-14 px-2 py-1.5 text-center font-bold text-xs rounded-xl border border-m3-outline bg-m3-surface text-m3-on-surface focus:outline-none focus:border-m3-primary min-h-[36px]"
          />
          <button
            type="button"
            onClick={() => onIncrement(st.student_id, 'sakit')}
            className="w-8 h-8 rounded-full bg-blue-100 hover:bg-blue-200 text-blue-900 font-bold text-xs flex items-center justify-center cursor-pointer"
            title="Tambah 1"
            aria-label={`Tambah sakit ${st.student_name}`}
          >
            +
          </button>
        </div>
      </td>

      {/* Izin */}
      <td className="py-2.5 px-3 text-center border-l border-m3-outline-variant/20">
        <div className="flex items-center justify-center gap-1.5">
          <input
            type="number"
            min="0"
            value={st.izin}
            onChange={(e) => onChange(st.student_id, 'izin', e.target.value)}
            className="w-14 px-2 py-1.5 text-center font-bold text-xs rounded-xl border border-m3-outline bg-m3-surface text-m3-on-surface focus:outline-none focus:border-m3-primary min-h-[36px]"
          />
          <button
            type="button"
            onClick={() => onIncrement(st.student_id, 'izin')}
            className="w-8 h-8 rounded-full bg-amber-100 hover:bg-amber-200 text-amber-900 font-bold text-xs flex items-center justify-center cursor-pointer"
            title="Tambah 1"
            aria-label={`Tambah izin ${st.student_name}`}
          >
            +
          </button>
        </div>
      </td>

      {/* Tanpa Keterangan */}
      <td className="py-2.5 px-3 text-center border-l border-m3-outline-variant/20">
        <div className="flex items-center justify-center gap-1.5">
          <input
            type="number"
            min="0"
            value={st.tanpa_keterangan}
            onChange={(e) => onChange(st.student_id, 'tanpa_keterangan', e.target.value)}
            className="w-14 px-2 py-1.5 text-center font-bold text-xs rounded-xl border border-m3-outline bg-m3-surface text-m3-on-surface focus:outline-none focus:border-m3-primary min-h-[36px]"
          />
          <button
            type="button"
            onClick={() => onIncrement(st.student_id, 'tanpa_keterangan')}
            className="w-8 h-8 rounded-full bg-rose-100 hover:bg-rose-200 text-rose-900 font-bold text-xs flex items-center justify-center cursor-pointer"
            title="Tambah 1"
            aria-label={`Tambah alpa ${st.student_name}`}
          >
            +
          </button>
        </div>
      </td>

      {/* Total */}
      <td className="py-3.5 px-3 text-center border-l border-m3-outline-variant/20 bg-m3-surface-container/20 font-bold">
        <span
          className={`inline-block px-2.5 py-0.5 rounded-full text-xs ${
            st.total > 5
              ? 'bg-rose-100 text-rose-950 font-black border border-rose-300'
              : st.total > 0
              ? 'bg-m3-surface-variant text-m3-on-surface-variant'
              : 'text-m3-outline'
          }`}
        >
          {st.total} hari
        </span>
      </td>
    </tr>
  )
);
AttendanceStudentRow.displayName = 'AttendanceStudentRow';

interface WaliNoteStudentRowProps {
  student: WaliNoteItem;
  index: number;
  onNoteChange: (studentId: string, text: string) => void;
  onApplyTemplate: (studentId: string, template: string) => void;
}

const WaliNoteStudentRow: React.FC<WaliNoteStudentRowProps> = React.memo(
  ({ student: st, index: idx, onNoteChange, onApplyTemplate }) => (
    <tr className="hover:bg-m3-surface-container/30 transition-colors">
      <td className="py-3.5 px-3 text-center text-m3-outline font-medium">{idx + 1}</td>
      <td className="py-3.5 px-4">
        <p className="font-bold text-m3-on-surface truncate">{st.student_name}</p>
        <p className="text-[10px] text-m3-outline font-mono">NISN: {st.nisn || '-'}</p>
      </td>

      <td className="py-3.5 px-4 border-l border-m3-outline-variant/20 space-y-2">
        <textarea
          rows={2}
          value={st.catatan}
          onChange={(e) => onNoteChange(st.student_id, e.target.value)}
          placeholder="Tuliskan catatan perkembangan belajar siswa pada periode ini..."
          className="w-full px-3.5 py-2 text-xs leading-relaxed rounded-xl border border-m3-outline bg-m3-surface focus:outline-none focus:border-m3-primary focus:ring-1 focus:ring-m3-primary text-m3-on-surface"
        />

        {/* Quick Templates */}
        <div className="flex flex-wrap items-center gap-1.5">
          <span className="text-[10px] text-m3-outline font-semibold flex items-center gap-1">
            <FileText className="w-3 h-3 text-amber-600" /> Template:
          </span>
          <button
            type="button"
            onClick={() =>
              onApplyTemplate(
                st.student_id,
                'Pertahankan prestasi belajarmu, tetap rajin dan terus tingkatkan keaktifan serta rasa ingin tahu di kelas.'
              )
            }
            className="px-2.5 py-1 rounded-full bg-emerald-50 hover:bg-emerald-100 text-emerald-950 text-[10px] font-semibold border border-emerald-300 transition-colors cursor-pointer"
          >
            Prestasi Baik
          </button>
          <button
            type="button"
            onClick={() =>
              onApplyTemplate(
                st.student_id,
                'Tingkatkan kedisiplinan, ketertiban dalam kehadiran, serta keaktifan menyelesaikan tugas praktikum kejuruan.'
              )
            }
            className="px-2.5 py-1 rounded-full bg-blue-50 hover:bg-blue-100 text-blue-950 text-[10px] font-semibold border border-blue-300 transition-colors cursor-pointer"
          >
            Tingkatkan Disiplin
          </button>
          <button
            type="button"
            onClick={() =>
              onApplyTemplate(
                st.student_id,
                'Perlu pendampingan lebih lanjut dalam memahami materi kejuruan dan lebih proaktif berdiskusi dengan guru maupun teman.'
              )
            }
            className="px-2.5 py-1 rounded-full bg-amber-50 hover:bg-amber-100 text-amber-950 text-[10px] font-semibold border border-amber-300 transition-colors cursor-pointer"
          >
            Perlu Bimbingan
          </button>
        </div>
      </td>
    </tr>
  )
);
WaliNoteStudentRow.displayName = 'WaliNoteStudentRow';

export const Attendance: React.FC = () => {
  const { user, activeSemester, syncActiveSemester } = useAuth();
  const [tabSemester, setTabSemester] = useState<Semester | null>(null);
  const currentSemester = tabSemester || activeSemester;
  const semesterScope = currentSemester?.id || 'active';
  const isWaliKelas = Boolean(
    user?.wali_kelas_rombel ||
    (user?.wali_kelas_rombels && user.wali_kelas_rombels.length > 0)
  );

  const myWaliRombelIds = useMemo(() => {
    if (user?.wali_kelas_rombels && user.wali_kelas_rombels.length > 0) {
      return user.wali_kelas_rombels.map((r) => r.id);
    }
    return user?.wali_kelas_rombel?.id ? [user.wali_kelas_rombel.id] : [];
  }, [user]);

  // Offline sync hook
  const { isOnline, unsyncedCount, isSyncing, triggerSync } = useOfflineSync();

  // Active Tab: 'attendance' | 'notes' | 'extracurricular'
  const [activeTab, setActiveTab] = useState<'attendance' | 'notes' | 'extracurricular'>('attendance');

  // Rombel selection
  const [rombels, setRombels] = useState<Rombel[]>([]);
  const [selectedRombelId, setSelectedRombelId] = useState<string>('');

  const availableRombels = useMemo(() => {
    if (user?.role === 'admin') return rombels;
    if (myWaliRombelIds.length > 0) {
      return rombels.filter((r) => myWaliRombelIds.includes(r.id));
    }
    return rombels;
  }, [rombels, myWaliRombelIds, user?.role]);

  // Status & Alerts
  const [loading, setLoading] = useState<boolean>(false);
  const [saving, setSaving] = useState<boolean>(false);
  const [error, setError] = useState<string | null>(null);
  const [successMessage, setSuccessMessage] = useState<string | null>(null);
  const [searchQuery, setSearchQuery] = useState<string>('');
  const debouncedSearchQuery = useDebouncedValue(searchQuery, 200);

  // Tab 1: Attendance state & offline drafts
  const [attendances, setAttendances] = useState<AttendanceItem[]>([]);
  const [hasUnsavedAttendanceDraft, setHasUnsavedAttendanceDraft] = useState<boolean>(false);
  const [lastAttendanceDraftSavedAt, setLastAttendanceDraftSavedAt] = useState<Date | null>(null);
  const [attendanceDraftFound, setAttendanceDraftFound] = useState<{
    attendances: AttendanceItem[];
    savedAt: number;
  } | null>(null);
  const isEditingAttendanceRef = useRef<boolean>(false);
  const attendanceEditVersionRef = useRef<number>(0);
  const attendanceAutosaveTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);

  // Tab 2: Wali notes state & offline drafts
  const [notes, setNotes] = useState<WaliNoteItem[]>([]);
  const [hasUnsavedNotesDraft, setHasUnsavedNotesDraft] = useState<boolean>(false);
  const [lastNotesDraftSavedAt, setLastNotesDraftSavedAt] = useState<Date | null>(null);
  const [notesDraftFound, setNotesDraftFound] = useState<{
    notes: WaliNoteItem[];
    savedAt: number;
  } | null>(null);
  const isEditingNotesRef = useRef<boolean>(false);
  const notesEditVersionRef = useRef<number>(0);
  const notesAutosaveTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);

  // Active selection & request cancellation refs
  const activeRombelRef = useRef<string>('');
  const activeTabFetchIdRef = useRef<number>(0);
  const tabAbortRef = useRef<AbortController | null>(null);

  useEffect(() => {
    activeRombelRef.current = selectedRombelId;
  }, [selectedRombelId]);

  const cancelPendingAttendanceAutosave = useCallback(() => {
    if (attendanceAutosaveTimerRef.current !== null) {
      clearTimeout(attendanceAutosaveTimerRef.current);
      attendanceAutosaveTimerRef.current = null;
    }
  }, []);

  const cancelPendingNotesAutosave = useCallback(() => {
    if (notesAutosaveTimerRef.current !== null) {
      clearTimeout(notesAutosaveTimerRef.current);
      notesAutosaveTimerRef.current = null;
    }
  }, []);

  useEffect(() => {
    return () => {
      tabAbortRef.current?.abort();
      cancelPendingAttendanceAutosave();
      cancelPendingNotesAutosave();
    };
  }, [cancelPendingAttendanceAutosave, cancelPendingNotesAutosave]);

  // Tab 3: Extracurricular state (read-only view for wali kelas)
  const [rombelEkskuls, setRombelEkskuls] = useState<RombelExtracurricularViewItem[]>([]);

  // Debounced auto-save presensi ke IndexedDB (500ms)
  useEffect(() => {
    if (!isEditingAttendanceRef.current || !selectedRombelId || attendances.length === 0) {
      return;
    }

    const rombelId = selectedRombelId;
    const versionAtSchedule = attendanceEditVersionRef.current;

    cancelPendingAttendanceAutosave();
    attendanceAutosaveTimerRef.current = setTimeout(async () => {
      attendanceAutosaveTimerRef.current = null;
      if (
        !isEditingAttendanceRef.current ||
        activeRombelRef.current !== rombelId ||
        attendanceEditVersionRef.current !== versionAtSchedule
      ) {
        return;
      }

      const draftKey = buildAttendanceDraftKey(semesterScope, rombelId);
      const savedAt = Date.now();
      await saveDraft(
        draftKey,
        'attendance',
        {
          attendances,
          savedAt,
        },
        {
          rombelId,
          teacherId: user?.id,
        }
      );

      if (
        activeRombelRef.current === rombelId &&
        attendanceEditVersionRef.current === versionAtSchedule &&
        isEditingAttendanceRef.current
      ) {
        setLastAttendanceDraftSavedAt(new Date(savedAt));
        setHasUnsavedAttendanceDraft(true);
      }
    }, 500);

    return cancelPendingAttendanceAutosave;
  }, [attendances, semesterScope, selectedRombelId, user?.id, cancelPendingAttendanceAutosave]);

  // Debounced auto-save catatan wali ke IndexedDB (500ms)
  useEffect(() => {
    if (!isEditingNotesRef.current || !selectedRombelId || notes.length === 0) {
      return;
    }

    const rombelId = selectedRombelId;
    const versionAtSchedule = notesEditVersionRef.current;

    cancelPendingNotesAutosave();
    notesAutosaveTimerRef.current = setTimeout(async () => {
      notesAutosaveTimerRef.current = null;
      if (
        !isEditingNotesRef.current ||
        activeRombelRef.current !== rombelId ||
        notesEditVersionRef.current !== versionAtSchedule
      ) {
        return;
      }

      const draftKey = buildNotesDraftKey(semesterScope, rombelId);
      const savedAt = Date.now();
      await saveDraft(
        draftKey,
        'notes',
        {
          notes,
          savedAt,
        },
        {
          rombelId,
          teacherId: user?.id,
        }
      );

      if (
        activeRombelRef.current === rombelId &&
        notesEditVersionRef.current === versionAtSchedule &&
        isEditingNotesRef.current
      ) {
        setLastNotesDraftSavedAt(new Date(savedAt));
        setHasUnsavedNotesDraft(true);
      }
    }, 500);

    return cancelPendingNotesAutosave;
  }, [notes, semesterScope, selectedRombelId, user?.id, cancelPendingNotesAutosave]);

  // Fetch rombels on mount with offline cache fallback
  useEffect(() => {
    const controller = new AbortController();
    const fetchRombels = async () => {
      try {
        setLoading(true);
        let list: Rombel[] = [];
        try {
          const res = await masterService.getRombels(controller.signal);
          if (controller.signal.aborted) return;
          list = (res.rombels || []).filter((r: Rombel) => (r.student_count || 0) > 0);
          saveDraft('cache:rombels', 'attendance', list);
        } catch (fetchErr) {
          if (isAbortError(fetchErr) || controller.signal.aborted) return;
          const cached = (await getMasterCache<Rombel[]>('rombels')) || (await getDraft<Rombel[]>('cache:rombels'));
          if (controller.signal.aborted) return;
          if (cached && cached.length > 0) {
            list = cached;
          } else {
            throw fetchErr;
          }
        }

        if (controller.signal.aborted) return;
        setRombels(list);

        if (myWaliRombelIds.length > 0) {
          setSelectedRombelId((prev) => (prev && myWaliRombelIds.includes(prev) ? prev : myWaliRombelIds[0]));
        } else if (list.length > 0) {
          setSelectedRombelId((prev) => (prev && list.some((r) => r.id === prev) ? prev : list[0].id));
        }
      } catch (err: any) {
        if (!isAbortError(err) && !controller.signal.aborted) {
          setError(err.message || 'Gagal memuat rombongan belajar');
        }
      } finally {
        if (!controller.signal.aborted) {
          setLoading(false);
        }
      }
    };

    fetchRombels();
    return () => controller.abort();
  }, [myWaliRombelIds]);

  // Fetch data depending on active tab & selected rombel with offline draft detection
  const fetchTabData = useCallback(async () => {
    if (!selectedRombelId) return;

    tabAbortRef.current?.abort();
    const controller = new AbortController();
    tabAbortRef.current = controller;
    const fetchId = ++activeTabFetchIdRef.current;

    const isStale = () => controller.signal.aborted || activeTabFetchIdRef.current !== fetchId;
    const fallbackSemScope = activeSemester?.id || 'active';

    try {
      setLoading(true);
      setError(null);

      if (activeTab === 'attendance') {
        cancelPendingAttendanceAutosave();
        isEditingAttendanceRef.current = false;

        try {
          const res = await gradeService.getAttendance(selectedRombelId, undefined, controller.signal);
          if (isStale()) return;
          const resolvedSemScope = res.semester?.id || fallbackSemScope;
          if (res.semester?.id) {
            setTabSemester(res.semester);
            syncActiveSemester(res.semester);
          }
          const attList = res.attendances || [];
          setAttendances(attList);
          void saveMasterCache(buildAttendanceCacheKey(resolvedSemScope, selectedRombelId), attList);

          const localDraft = await getDraft<{
            attendances: AttendanceItem[];
            savedAt: number;
          }>(buildAttendanceDraftKey(resolvedSemScope, selectedRombelId));
          if (isStale()) return;

          if (localDraft && localDraft.attendances && localDraft.attendances.length > 0) {
            setAttendanceDraftFound(localDraft);
          } else {
            setAttendanceDraftFound(null);
          }
          setHasUnsavedAttendanceDraft(false);
        } catch (fetchErr: any) {
          if (isAbortError(fetchErr) || isStale()) return;

          const offlineDraft = await getDraft<{
            attendances: AttendanceItem[];
            savedAt: number;
          }>(buildAttendanceDraftKey(fallbackSemScope, selectedRombelId));
          if (isStale()) return;

          if (offlineDraft && offlineDraft.attendances && offlineDraft.attendances.length > 0) {
            setAttendances(offlineDraft.attendances);
            setHasUnsavedAttendanceDraft(true);
            setLastAttendanceDraftSavedAt(new Date(offlineDraft.savedAt));
            setAttendanceDraftFound(null);
            setSuccessMessage(
              `Mode Offline: Menampilkan draf presensi lokal komputer Anda (tersimpan ${new Date(offlineDraft.savedAt).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' })}).`
            );
            return;
          }

          const cachedAtt = await getMasterCache<AttendanceItem[]>(
            buildAttendanceCacheKey(fallbackSemScope, selectedRombelId)
          );
          if (isStale()) return;
          if (cachedAtt && cachedAtt.length > 0) {
            setAttendances(cachedAtt);
            setSuccessMessage('Mode Offline: Memuat data presensi dari cache lokal komputer Anda.');
            return;
          }

          const cachedStudents = await getMasterCache<Student[]>(`students:${selectedRombelId}`);
          if (isStale()) return;
          if (cachedStudents && cachedStudents.length > 0) {
            setAttendances(
              cachedStudents.map((st) => ({
                student_id: st.id,
                student_name: st.name,
                nisn: st.nisn || '',
                nis: st.nis || '',
                sakit: 0,
                izin: 0,
                tanpa_keterangan: 0,
                total: 0,
              }))
            );
            setSuccessMessage('Mode Offline: Menggunakan daftar siswa tersimpan di perangkat.');
            return;
          }

          throw fetchErr;
        }
      } else if (activeTab === 'notes') {
        cancelPendingNotesAutosave();
        isEditingNotesRef.current = false;

        try {
          const res = await gradeService.getWaliNotes(selectedRombelId, undefined, controller.signal);
          if (isStale()) return;
          const resolvedSemScope = res.semester?.id || fallbackSemScope;
          if (res.semester?.id) {
            setTabSemester(res.semester);
            syncActiveSemester(res.semester);
          }
          const notesList = res.notes || [];
          setNotes(notesList);
          void saveMasterCache(buildNotesCacheKey(resolvedSemScope, selectedRombelId), notesList);

          const localDraft = await getDraft<{
            notes: WaliNoteItem[];
            savedAt: number;
          }>(buildNotesDraftKey(resolvedSemScope, selectedRombelId));
          if (isStale()) return;

          if (localDraft && localDraft.notes && localDraft.notes.length > 0) {
            setNotesDraftFound(localDraft);
          } else {
            setNotesDraftFound(null);
          }
          setHasUnsavedNotesDraft(false);
        } catch (fetchErr: any) {
          if (isAbortError(fetchErr) || isStale()) return;

          const offlineDraft = await getDraft<{
            notes: WaliNoteItem[];
            savedAt: number;
          }>(buildNotesDraftKey(fallbackSemScope, selectedRombelId));
          if (isStale()) return;

          if (offlineDraft && offlineDraft.notes && offlineDraft.notes.length > 0) {
            setNotes(offlineDraft.notes);
            setHasUnsavedNotesDraft(true);
            setLastNotesDraftSavedAt(new Date(offlineDraft.savedAt));
            setNotesDraftFound(null);
            setSuccessMessage(
              `Mode Offline: Menampilkan draf catatan wali kelas lokal komputer Anda (tersimpan ${new Date(offlineDraft.savedAt).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' })}).`
            );
            return;
          }

          const cachedNotes = await getMasterCache<WaliNoteItem[]>(
            buildNotesCacheKey(fallbackSemScope, selectedRombelId)
          );
          if (isStale()) return;
          if (cachedNotes && cachedNotes.length > 0) {
            setNotes(cachedNotes);
            setSuccessMessage('Mode Offline: Memuat catatan wali kelas dari cache lokal komputer Anda.');
            return;
          }

          const cachedStudents = await getMasterCache<Student[]>(`students:${selectedRombelId}`);
          if (isStale()) return;
          if (cachedStudents && cachedStudents.length > 0) {
            setNotes(
              cachedStudents.map((st) => ({
                student_id: st.id,
                student_name: st.name,
                nisn: st.nisn || '',
                nis: st.nis || '',
                catatan: '',
              }))
            );
            setSuccessMessage('Mode Offline: Menggunakan daftar siswa tersimpan di perangkat.');
            return;
          }

          throw fetchErr;
        }
      } else if (activeTab === 'extracurricular') {
        const res = await ekskulService.getRombelExtracurriculars(selectedRombelId, undefined, controller.signal);
        if (isStale()) return;
        if (res.semester?.id) {
          setTabSemester(res.semester);
          syncActiveSemester(res.semester);
        }
        setRombelEkskuls(res.extracurriculars || []);
      }
    } catch (err: any) {
      if (!isAbortError(err) && !isStale()) {
        setError(err.message || 'Gagal memuat data');
      }
    } finally {
      if (activeTabFetchIdRef.current === fetchId) {
        setLoading(false);
      }
    }
  }, [selectedRombelId, activeTab, activeSemester?.id, syncActiveSemester, cancelPendingAttendanceAutosave, cancelPendingNotesAutosave]);

  useEffect(() => {
    fetchTabData();
  }, [fetchTabData]);

  const prevActiveSemIdRef = useRef<string | null>(activeSemester?.id ?? null);
  useEffect(() => {
    const nextId = activeSemester?.id ?? null;
    if (prevActiveSemIdRef.current && nextId && prevActiveSemIdRef.current !== nextId) {
      cancelPendingAttendanceAutosave();
      cancelPendingNotesAutosave();
      isEditingAttendanceRef.current = false;
      isEditingNotesRef.current = false;
      setTabSemester(activeSemester);
      setAttendanceDraftFound(null);
      setNotesDraftFound(null);
      setHasUnsavedAttendanceDraft(false);
      setHasUnsavedNotesDraft(false);
    }
    prevActiveSemIdRef.current = nextId;
  }, [activeSemester, cancelPendingAttendanceAutosave, cancelPendingNotesAutosave]);

  // Attendance handlers (memoized so React.memo rows skip unchanged students)
  const handleAttendanceChange = useCallback(
    (studentId: string, field: 'sakit' | 'izin' | 'tanpa_keterangan', valStr: string) => {
      isEditingAttendanceRef.current = true;
      attendanceEditVersionRef.current += 1;
      let val = parseInt(valStr, 10);
      if (isNaN(val) || val < 0) val = 0;

      setAttendances((prev) =>
        prev.map((item) => {
          if (item.student_id !== studentId) return item;
          const updated = { ...item, [field]: val };
          updated.total = updated.sakit + updated.izin + updated.tanpa_keterangan;
          return updated;
        })
      );
    },
    []
  );

  const handleIncrementAttendance = useCallback(
    (studentId: string, field: 'sakit' | 'izin' | 'tanpa_keterangan') => {
      isEditingAttendanceRef.current = true;
      attendanceEditVersionRef.current += 1;
      setAttendances((prev) =>
        prev.map((item) => {
          if (item.student_id !== studentId) return item;
          const updated = { ...item, [field]: item[field] + 1 };
          updated.total = updated.sakit + updated.izin + updated.tanpa_keterangan;
          return updated;
        })
      );
    },
    []
  );

  const handleSaveAttendance = async () => {
    if (!selectedRombelId || attendances.length === 0) return;

    const targetRombelId = selectedRombelId;
    const draftKey = buildAttendanceDraftKey(semesterScope, targetRombelId);
    const saveVersion = attendanceEditVersionRef.current;
    const saveStartedAt = Date.now();
    cancelPendingAttendanceAutosave();

    const payload = {
      rombel_id: targetRombelId,
      semester_id: currentSemester?.id || undefined,
      attendances: attendances.map((a) => ({
        student_id: a.student_id,
        sakit: a.sakit,
        izin: a.izin,
        tanpa_keterangan: a.tanpa_keterangan,
      })),
    };

    try {
      setSaving(true);
      setError(null);
      setSuccessMessage(null);

      if (!isOnline) {
        await enqueueOutbox({
          action: 'SAVE_ATTENDANCE',
          endpoint: '/attendance/batch',
          method: 'POST',
          payload,
          draftKey,
        });

        await saveDraft(
          draftKey,
          'attendance',
          {
            attendances,
            savedAt: Date.now(),
          },
          {
            rombelId: targetRombelId,
            teacherId: user?.id,
          }
        );

        if (activeRombelRef.current === targetRombelId && attendanceEditVersionRef.current === saveVersion) {
          setHasUnsavedAttendanceDraft(false);
          setAttendanceDraftFound(null);
          isEditingAttendanceRef.current = false;
        }
        setSuccessMessage(`Data presensi ${attendances.length} siswa berhasil disimpan ke komputer lokal (Offline). Nilai akan otomatis dikirim saat terhubung kembali.`);
        void outboxWorker.notifyQueueChanged();
        return;
      }

      try {
        await gradeService.batchSaveAttendance(
          targetRombelId,
          payload.attendances,
          payload.semester_id
        );
        setSuccessMessage('Presensi kehadiran siswa berhasil disimpan!');
        setTimeout(() => setSuccessMessage(null), 4000);

        await deleteDraftIfOlderOrEqual(draftKey, saveStartedAt);
        if (activeRombelRef.current === targetRombelId && attendanceEditVersionRef.current === saveVersion) {
          setHasUnsavedAttendanceDraft(false);
          setAttendanceDraftFound(null);
          isEditingAttendanceRef.current = false;
          fetchTabData();
        }
      } catch (serverErr: any) {
        if (!isRetryableOfflineError(serverErr)) {
          throw serverErr;
        }

        console.warn('Gagal simpan presensi ke server, beralih ke antrean offline:', serverErr);

        await enqueueOutbox({
          action: 'SAVE_ATTENDANCE',
          endpoint: '/attendance/batch',
          method: 'POST',
          payload,
          draftKey,
        });

        if (attendanceEditVersionRef.current === saveVersion) {
          await saveDraft(
            draftKey,
            'attendance',
            {
              attendances,
              savedAt: Date.now(),
            },
            {
              rombelId: targetRombelId,
              teacherId: user?.id,
            }
          );
        }

        if (activeRombelRef.current === targetRombelId && attendanceEditVersionRef.current === saveVersion) {
          setHasUnsavedAttendanceDraft(false);
          setAttendanceDraftFound(null);
          isEditingAttendanceRef.current = false;
        }
        setSuccessMessage('Koneksi server terganggu saat mengirim. Data presensi telah diamankan ke antrean offline komputer Anda dan akan otomatis disinkronkan.');
        void outboxWorker.notifyQueueChanged();
      }
    } catch (err: any) {
      setError(err.message || 'Gagal menyimpan presensi');
    } finally {
      setSaving(false);
    }
  };

  // Notes handlers (memoized so React.memo rows skip unchanged students)
  const handleNoteChange = useCallback((studentId: string, text: string) => {
    isEditingNotesRef.current = true;
    notesEditVersionRef.current += 1;
    setNotes((prev) =>
      prev.map((n) => (n.student_id === studentId ? { ...n, catatan: text } : n))
    );
  }, []);

  const handleApplyNoteTemplate = useCallback((studentId: string, template: string) => {
    isEditingNotesRef.current = true;
    notesEditVersionRef.current += 1;
    setNotes((prev) =>
      prev.map((n) => (n.student_id === studentId ? { ...n, catatan: template } : n))
    );
  }, []);

  const handleSaveNotes = async () => {
    if (!selectedRombelId || notes.length === 0) return;

    const targetRombelId = selectedRombelId;
    const draftKey = buildNotesDraftKey(semesterScope, targetRombelId);
    const saveVersion = notesEditVersionRef.current;
    const saveStartedAt = Date.now();
    cancelPendingNotesAutosave();

    const payload = {
      rombel_id: targetRombelId,
      semester_id: currentSemester?.id || undefined,
      notes: notes.map((n) => ({
        student_id: n.student_id,
        catatan: n.catatan,
      })),
    };

    try {
      setSaving(true);
      setError(null);
      setSuccessMessage(null);

      if (!isOnline) {
        await enqueueOutbox({
          action: 'SAVE_WALI_NOTES',
          endpoint: '/wali-notes/batch',
          method: 'POST',
          payload,
          draftKey,
        });

        await saveDraft(
          draftKey,
          'notes',
          {
            notes,
            savedAt: Date.now(),
          },
          {
            rombelId: targetRombelId,
            teacherId: user?.id,
          }
        );

        if (activeRombelRef.current === targetRombelId && notesEditVersionRef.current === saveVersion) {
          setHasUnsavedNotesDraft(false);
          setNotesDraftFound(null);
          isEditingNotesRef.current = false;
        }
        setSuccessMessage(`Catatan wali kelas ${notes.length} siswa berhasil disimpan ke komputer lokal (Offline). Nilai akan otomatis dikirim saat terhubung kembali.`);
        void outboxWorker.notifyQueueChanged();
        return;
      }

      try {
        await gradeService.batchSaveWaliNotes(
          targetRombelId,
          payload.notes,
          payload.semester_id
        );
        setSuccessMessage('Catatan perkembangan siswa berhasil disimpan!');
        setTimeout(() => setSuccessMessage(null), 4000);

        await deleteDraftIfOlderOrEqual(draftKey, saveStartedAt);
        if (activeRombelRef.current === targetRombelId && notesEditVersionRef.current === saveVersion) {
          setHasUnsavedNotesDraft(false);
          setNotesDraftFound(null);
          isEditingNotesRef.current = false;
          fetchTabData();
        }
      } catch (serverErr: any) {
        if (!isRetryableOfflineError(serverErr)) {
          throw serverErr;
        }

        console.warn('Gagal simpan catatan ke server, beralih ke antrean offline:', serverErr);

        await enqueueOutbox({
          action: 'SAVE_WALI_NOTES',
          endpoint: '/wali-notes/batch',
          method: 'POST',
          payload,
          draftKey,
        });

        if (notesEditVersionRef.current === saveVersion) {
          await saveDraft(
            draftKey,
            'notes',
            {
              notes,
              savedAt: Date.now(),
            },
            {
              rombelId: targetRombelId,
              teacherId: user?.id,
            }
          );
        }

        if (activeRombelRef.current === targetRombelId && notesEditVersionRef.current === saveVersion) {
          setHasUnsavedNotesDraft(false);
          setNotesDraftFound(null);
          isEditingNotesRef.current = false;
        }
        setSuccessMessage('Koneksi server terganggu saat mengirim. Catatan wali telah diamankan ke antrean offline komputer Anda dan akan otomatis disinkronkan.');
        void outboxWorker.notifyQueueChanged();
      }
    } catch (err: any) {
      setError(err.message || 'Gagal menyimpan catatan');
    } finally {
      setSaving(false);
    }
  };

  // Filtered students for debounced quick search
  const filteredAttendances = useMemo(() => {
    if (!debouncedSearchQuery.trim()) return attendances;
    const q = debouncedSearchQuery.toLowerCase();
    return attendances.filter(
      (a) => a.student_name.toLowerCase().includes(q) || a.nisn?.includes(q)
    );
  }, [attendances, debouncedSearchQuery]);

  const filteredNotes = useMemo(() => {
    if (!debouncedSearchQuery.trim()) return notes;
    const q = debouncedSearchQuery.toLowerCase();
    return notes.filter(
      (n) => n.student_name.toLowerCase().includes(q) || n.nisn?.includes(q)
    );
  }, [notes, debouncedSearchQuery]);

  if (!isWaliKelas) {
    return (
      <div className="p-8 max-w-xl mx-auto text-center space-y-4 bg-m3-surface rounded-3xl border border-m3-outline-variant/30 mt-8">
        <div className="w-12 h-12 rounded-2xl bg-amber-50 text-amber-800 flex items-center justify-center mx-auto">
          <CalendarCheck className="w-6 h-6" />
        </div>
        <h2 className="text-lg font-bold text-m3-on-surface">Fitur Khusus Wali Kelas</h2>
        <p className="text-xs text-m3-on-surface-variant leading-relaxed">
          Pengelolaan presensi ketidakhadiran, catatan motivasi, dan kegiatan ekstrakurikuler siswa khusus diperuntukkan bagi Guru yang bertugas sebagai Wali Kelas.
        </p>
      </div>
    );
  }

  const selectedRombel = rombels.find((r) => r.id === selectedRombelId) || null;
  const semMeta = getSemesterEventMeta(currentSemester, selectedRombel);

  return (
    <div className="space-y-6 max-w-full pb-16">
      {/* Header Banner */}
      <GreetingCard
        badge={
          semMeta.hasSemester
            ? `${semMeta.eventName} • ${semMeta.semesterLabel} TA ${semMeta.tahunAjaran}`
            : 'Pengelolaan Wali Kelas • Kurikulum Merdeka'
        }
        title="Kehadiran & Catatan Siswa"
        description="Rekap presensi kehadiran, catatan perkembangan siswa, dan penilaian kegiatan ekstrakurikuler."
        actions={
          <div className="flex items-center gap-2.5 flex-wrap">
            {activeTab === 'attendance' && (
              <GreetingCardButton
                variant="primary"
                onClick={handleSaveAttendance}
                disabled={saving || loading || attendances.length === 0}
                icon={saving ? <RefreshCw className="w-4 h-4 animate-spin" /> : <Save className="w-4 h-4" />}
              >
                {saving ? 'Menyimpan...' : 'Simpan Presensi'}
              </GreetingCardButton>
            )}

            {activeTab === 'notes' && (
              <GreetingCardButton
                variant="primary"
                onClick={handleSaveNotes}
                disabled={saving || loading || notes.length === 0}
                icon={saving ? <RefreshCw className="w-4 h-4 animate-spin" /> : <Save className="w-4 h-4" />}
              >
                {saving ? 'Menyimpan...' : 'Simpan Semua Catatan'}
              </GreetingCardButton>
            )}

            {activeTab === 'extracurricular' && (
              <GreetingCardButton
                variant="secondary"
                onClick={fetchTabData}
                disabled={loading}
                icon={<RefreshCw className={`w-4 h-4 ${loading ? 'animate-spin' : ''}`} />}
              >
                Segarkan Data
              </GreetingCardButton>
            )}
          </div>
        }
      />

      {/* Offline & Connection Status Bar */}
      <ActiveSemesterBanner semester={currentSemester} rombel={selectedRombel} context="attendance" />

      <div className="flex items-center gap-2 flex-wrap text-xs">
        {!isOnline ? (
          <span className="inline-flex items-center gap-1.5 px-3 py-1 rounded-full font-medium bg-amber-500/15 text-amber-800 dark:text-amber-300 border border-amber-500/30">
            <WifiOff className="w-3.5 h-3.5" />
            <span>Mode Offline (Penyimpanan Lokal Aktif)</span>
          </span>
        ) : unsyncedCount > 0 ? (
          <span className="inline-flex items-center gap-2 px-3 py-1 rounded-full font-medium bg-blue-500/15 text-blue-800 dark:text-blue-300 border border-blue-500/30">
            <RefreshCw className={`w-3.5 h-3.5 ${isSyncing ? 'animate-spin' : ''}`} />
            <span>{unsyncedCount} data antrean offline</span>
            <button
              type="button"
              onClick={() => triggerSync()}
              disabled={isSyncing}
              className="underline hover:text-blue-950 dark:hover:text-blue-200 font-bold cursor-pointer"
            >
              {isSyncing ? 'Menyinkronkan...' : 'Sinkronkan Sekarang'}
            </button>
          </span>
        ) : (
          <span className="inline-flex items-center gap-1.5 px-3 py-1 rounded-full font-medium bg-emerald-500/15 text-emerald-800 dark:text-emerald-300 border border-emerald-500/30">
            <Wifi className="w-3.5 h-3.5 text-emerald-600 dark:text-emerald-400" />
            <span>Server Terhubung</span>
          </span>
        )}

        {activeTab === 'attendance' && hasUnsavedAttendanceDraft && lastAttendanceDraftSavedAt && (
          <span className="inline-flex items-center gap-1.5 px-3 py-1 rounded-full text-slate-700 bg-white border border-slate-200 shadow-xs">
            <Database className="w-3.5 h-3.5 text-blue-600" />
            <span>Draf presensi tersimpan ({lastAttendanceDraftSavedAt.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit', second: '2-digit' })})</span>
          </span>
        )}

        {activeTab === 'notes' && hasUnsavedNotesDraft && lastNotesDraftSavedAt && (
          <span className="inline-flex items-center gap-1.5 px-3 py-1 rounded-full text-slate-700 bg-white border border-slate-200 shadow-xs">
            <Database className="w-3.5 h-3.5 text-blue-600" />
            <span>Draf catatan tersimpan ({lastNotesDraftSavedAt.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit', second: '2-digit' })})</span>
          </span>
        )}
      </div>

      {/* Draft Recovery Banner for Attendance */}
      {activeTab === 'attendance' && attendanceDraftFound && (
        <div className="p-4 rounded-2xl bg-amber-500/15 border border-amber-500/30 text-xs flex flex-col sm:flex-row sm:items-center justify-between gap-3 animate-fadeIn">
          <div className="flex items-start sm:items-center gap-2.5">
            <Database className="w-5 h-5 text-amber-700 dark:text-amber-400 shrink-0 mt-0.5 sm:mt-0" />
            <div>
              <p className="font-bold text-amber-950 dark:text-amber-200">
                Ditemukan draf presensi lokal yang belum disimpan ke server
              </p>
              <p className="text-amber-900/90 dark:text-amber-300/90 mt-0.5">
                Tersimpan di komputer ini pada {new Date(attendanceDraftFound.savedAt).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit', second: '2-digit' })}. Pulihkan draf untuk melanjutkan perubahan presensi yang belum sempat terkirim.
              </p>
            </div>
          </div>
          <div className="flex items-center gap-2 shrink-0">
            <button
              type="button"
              onClick={() => {
                isEditingAttendanceRef.current = true;
                attendanceEditVersionRef.current += 1;
                setAttendances(attendanceDraftFound.attendances);
                setHasUnsavedAttendanceDraft(true);
                setLastAttendanceDraftSavedAt(new Date(attendanceDraftFound.savedAt));
                setAttendanceDraftFound(null);
                setSuccessMessage('Draf presensi lokal berhasil dipulihkan!');
                setTimeout(() => setSuccessMessage(null), 4000);
              }}
              className="px-3.5 py-1.5 rounded-xl bg-amber-600 hover:bg-amber-700 text-white font-bold text-xs transition cursor-pointer shadow-sm"
            >
              Pulihkan Draf
            </button>
            <button
              type="button"
              onClick={async () => {
                const draftKey = buildAttendanceDraftKey(semesterScope, selectedRombelId);
                await deleteDraft(draftKey);
                setAttendanceDraftFound(null);
                setHasUnsavedAttendanceDraft(false);
              }}
              className="px-3 py-1.5 rounded-xl bg-transparent hover:bg-amber-500/20 text-amber-900 dark:text-amber-200 font-semibold text-xs transition cursor-pointer"
            >
              Abaikan & Hapus
            </button>
          </div>
        </div>
      )}

      {/* Draft Recovery Banner for Notes */}
      {activeTab === 'notes' && notesDraftFound && (
        <div className="p-4 rounded-2xl bg-amber-500/15 border border-amber-500/30 text-xs flex flex-col sm:flex-row sm:items-center justify-between gap-3 animate-fadeIn">
          <div className="flex items-start sm:items-center gap-2.5">
            <Database className="w-5 h-5 text-amber-700 dark:text-amber-400 shrink-0 mt-0.5 sm:mt-0" />
            <div>
              <p className="font-bold text-amber-950 dark:text-amber-200">
                Ditemukan draf catatan wali kelas yang belum disimpan ke server
              </p>
              <p className="text-amber-900/90 dark:text-amber-300/90 mt-0.5">
                Tersimpan di komputer ini pada {new Date(notesDraftFound.savedAt).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit', second: '2-digit' })}. Pulihkan draf untuk melanjutkan perubahan catatan yang belum sempat terkirim.
              </p>
            </div>
          </div>
          <div className="flex items-center gap-2 shrink-0">
            <button
              type="button"
              onClick={() => {
                isEditingNotesRef.current = true;
                notesEditVersionRef.current += 1;
                setNotes(notesDraftFound.notes);
                setHasUnsavedNotesDraft(true);
                setLastNotesDraftSavedAt(new Date(notesDraftFound.savedAt));
                setNotesDraftFound(null);
                setSuccessMessage('Draf catatan wali kelas berhasil dipulihkan!');
                setTimeout(() => setSuccessMessage(null), 4000);
              }}
              className="px-3.5 py-1.5 rounded-xl bg-amber-600 hover:bg-amber-700 text-white font-bold text-xs transition cursor-pointer shadow-sm"
            >
              Pulihkan Draf
            </button>
            <button
              type="button"
              onClick={async () => {
                const draftKey = buildNotesDraftKey(semesterScope, selectedRombelId);
                await deleteDraft(draftKey);
                setNotesDraftFound(null);
                setHasUnsavedNotesDraft(false);
              }}
              className="px-3 py-1.5 rounded-xl bg-transparent hover:bg-amber-500/20 text-amber-900 dark:text-amber-200 font-semibold text-xs transition cursor-pointer"
            >
              Abaikan & Hapus
            </button>
          </div>
        </div>
      )}

      {/* Alerts */}
      {error && (
        <div
          role="alert"
          className="p-4 rounded-2xl bg-m3-error-container text-m3-on-error-container border border-m3-error/20 text-xs flex items-center justify-between animate-fadeIn"
        >
          <div className="flex items-center gap-2.5">
            <AlertCircle className="w-4 h-4 text-m3-error shrink-0" />
            <span>{error}</span>
          </div>
          <button onClick={() => setError(null)} className="font-bold hover:underline cursor-pointer">
            Tutup
          </button>
        </div>
      )}

      {successMessage && (
        <div
          role="status"
          className="p-4 rounded-2xl bg-emerald-50 text-emerald-950 border border-emerald-200 text-xs flex items-center justify-between animate-fadeIn"
        >
          <div className="flex items-center gap-2.5">
            <CheckCircle2 className="w-4 h-4 text-emerald-600 shrink-0" />
            <span>{successMessage}</span>
          </div>
          <button onClick={() => setSuccessMessage(null)} className="font-bold hover:underline cursor-pointer">
            Tutup
          </button>
        </div>
      )}

      {/* Control Filter Bar */}
      <M3Card variant="filled" className="p-5">
        <div className="grid grid-cols-1 md:grid-cols-3 gap-4 items-center">
          {/* Searchable Rombel Selector */}
          <div>
            <SearchableRombelSelect
              label="Rombongan Belajar (Kelas)"
              rombels={availableRombels}
              selectedRombelId={selectedRombelId}
              onSelect={(id) => {
                cancelPendingAttendanceAutosave();
                cancelPendingNotesAutosave();
                attendanceEditVersionRef.current += 1;
                notesEditVersionRef.current += 1;
                isEditingAttendanceRef.current = false;
                isEditingNotesRef.current = false;
                setAttendanceDraftFound(null);
                setNotesDraftFound(null);
                setHasUnsavedAttendanceDraft(false);
                setHasUnsavedNotesDraft(false);
                setSelectedRombelId(id);
              }}
              filterEmpty={true}
            />
          </div>

          {/* Search */}
          <div className="md:col-span-2">
            <M3TextField
              label="Cari Nama Siswa"
              value={searchQuery}
              onChange={(e) => setSearchQuery(e.target.value)}
              placeholder="Ketik nama siswa..."
              leadingIcon={<Search className="w-4 h-4" />}
            />
          </div>
        </div>
      </M3Card>

      {/* M3 Primary Tabs */}
      <div className="bg-m3-surface-container rounded-full p-1.5 border border-m3-outline-variant/30 flex items-center gap-1 overflow-x-auto [scrollbar-width:none]">
        <button
          type="button"
          onClick={() => setActiveTab('attendance')}
          className={`flex items-center gap-2.5 px-5 py-2.5 rounded-full text-xs sm:text-sm font-bold transition-all cursor-pointer whitespace-nowrap min-h-[44px] ${
            activeTab === 'attendance'
              ? 'bg-m3-secondary-container text-m3-on-secondary-container shadow-xs'
              : 'text-m3-on-surface-variant hover:text-m3-on-surface hover:bg-m3-surface/60'
          }`}
        >
          <CalendarCheck className="w-4 h-4" />
          <span>Presensi Kehadiran</span>
          <span
            className={`px-2 py-0.5 rounded-full text-[11px] font-bold ${
              activeTab === 'attendance' ? 'bg-m3-surface text-m3-on-surface' : 'bg-m3-surface-variant text-m3-on-surface-variant'
            }`}
          >
            {attendances.length}
          </span>
        </button>

        <button
          type="button"
          onClick={() => setActiveTab('notes')}
          className={`flex items-center gap-2.5 px-5 py-2.5 rounded-full text-xs sm:text-sm font-bold transition-all cursor-pointer whitespace-nowrap min-h-[44px] ${
            activeTab === 'notes'
              ? 'bg-m3-secondary-container text-m3-on-secondary-container shadow-xs'
              : 'text-m3-on-surface-variant hover:text-m3-on-surface hover:bg-m3-surface/60'
          }`}
        >
          <MessageSquare className="w-4 h-4" />
          <span>Catatan Wali Kelas</span>
          <span
            className={`px-2 py-0.5 rounded-full text-[11px] font-bold ${
              activeTab === 'notes' ? 'bg-m3-surface text-m3-on-surface' : 'bg-m3-surface-variant text-m3-on-surface-variant'
            }`}
          >
            {notes.length}
          </span>
        </button>

        <button
          type="button"
          onClick={() => setActiveTab('extracurricular')}
          className={`flex items-center gap-2.5 px-5 py-2.5 rounded-full text-xs sm:text-sm font-bold transition-all cursor-pointer whitespace-nowrap min-h-[44px] ${
            activeTab === 'extracurricular'
              ? 'bg-m3-secondary-container text-m3-on-secondary-container shadow-xs'
              : 'text-m3-on-surface-variant hover:text-m3-on-surface hover:bg-m3-surface/60'
          }`}
        >
          <Trophy className="w-4 h-4" />
          <span>Ekstrakurikuler</span>
          <span
            className={`px-2 py-0.5 rounded-full text-[11px] font-bold ${
              activeTab === 'extracurricular' ? 'bg-m3-surface text-m3-on-surface' : 'bg-m3-surface-variant text-m3-on-surface-variant'
            }`}
          >
            {rombelEkskuls.length}
          </span>
        </button>
      </div>

      {/* Tab 1: Presensi Kehadiran */}
      {activeTab === 'attendance' && (
        <M3Card variant="elevated" className="overflow-hidden p-0">
          <div className="overflow-x-auto">
            <table className="w-full min-w-[760px] text-left text-xs border-collapse">
              <thead>
                <tr className="bg-m3-surface-container/60 border-b border-m3-outline-variant/30 text-m3-on-surface font-bold">
                  <th className="py-3.5 px-3 w-12 text-center">No</th>
                  <th className="py-3.5 px-4 min-w-[220px]">Nama Peserta Didik</th>
                  <th className="py-3.5 px-3 min-w-[100px]">NISN</th>
                  <th className="py-3.5 px-3 w-36 text-center border-l border-m3-outline-variant/30">Sakit (S)</th>
                  <th className="py-3.5 px-3 w-36 text-center border-l border-m3-outline-variant/30">Izin (I)</th>
                  <th className="py-3.5 px-3 w-36 text-center border-l border-m3-outline-variant/30">Tanpa Ket. (A)</th>
                  <th className="py-3.5 px-3 w-28 text-center border-l border-m3-outline-variant/30 bg-m3-surface-container/30">Total</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-m3-outline-variant/20 bg-m3-surface">
                {loading ? (
                  <tr>
                    <td colSpan={7} className="py-12 text-center text-m3-on-surface-variant">
                      <div className="flex items-center justify-center gap-2">
                        <RefreshCw className="w-4 h-4 animate-spin text-m3-primary" />
                        <span>Memuat data presensi...</span>
                      </div>
                    </td>
                  </tr>
                ) : filteredAttendances.length === 0 ? (
                  <tr>
                    <td colSpan={7} className="py-10 text-center text-m3-on-surface-variant">
                      Tidak ada siswa ditemukan.
                    </td>
                  </tr>
                ) : (
                  filteredAttendances.map((st, idx) => (
                    <AttendanceStudentRow
                      key={st.student_id}
                      student={st}
                      index={idx}
                      onChange={handleAttendanceChange}
                      onIncrement={handleIncrementAttendance}
                    />
                  ))
                )}
              </tbody>
            </table>
          </div>
        </M3Card>
      )}

      {/* Tab 2: Catatan Wali Kelas */}
      {activeTab === 'notes' && (
        <M3Card variant="elevated" className="overflow-hidden p-0">
          <div className="p-4 border-b border-m3-outline-variant/30 bg-m3-surface-container/40 flex items-center justify-between">
            <span className="text-xs text-m3-on-surface-variant font-medium">
              Gunakan tombol template cepat di samping textarea untuk mengisi catatan rekomendasi secara terarah.
            </span>
          </div>

          <div className="overflow-x-auto">
            <table className="w-full min-w-[640px] text-left text-xs border-collapse">
              <thead>
                <tr className="bg-m3-surface-container/60 border-b border-m3-outline-variant/30 text-m3-on-surface font-bold">
                  <th className="py-3.5 px-3 w-12 text-center">No</th>
                  <th className="py-3.5 px-4 w-64">Nama Peserta Didik</th>
                  <th className="py-3.5 px-4 border-l border-m3-outline-variant/30">
                    Catatan Perkembangan & Motivasi Wali Kelas
                  </th>
                </tr>
              </thead>
              <tbody className="divide-y divide-m3-outline-variant/20 bg-m3-surface">
                {loading ? (
                  <tr>
                    <td colSpan={3} className="py-12 text-center text-m3-on-surface-variant">
                      <div className="flex items-center justify-center gap-2">
                        <RefreshCw className="w-4 h-4 animate-spin text-m3-primary" />
                        <span>Memuat data catatan...</span>
                      </div>
                    </td>
                  </tr>
                ) : filteredNotes.length === 0 ? (
                  <tr>
                    <td colSpan={3} className="py-10 text-center text-m3-on-surface-variant">
                      Tidak ada siswa ditemukan.
                    </td>
                  </tr>
                ) : (
                  filteredNotes.map((st, idx) => (
                    <WaliNoteStudentRow
                      key={st.student_id}
                      student={st}
                      index={idx}
                      onNoteChange={handleNoteChange}
                      onApplyTemplate={handleApplyNoteTemplate}
                    />
                  ))
                )}
              </tbody>
            </table>
          </div>
        </M3Card>
      )}

      {/* Tab 3: Ekstrakurikuler (Read-Only untuk Wali Kelas) */}
      {activeTab === 'extracurricular' && (
        <div className="space-y-4 animate-fadeIn">
          <div className="p-4 rounded-2xl bg-m3-surface-container border border-m3-outline-variant/40 flex items-start sm:items-center gap-3 text-xs">
            <Award className="w-5 h-5 text-m3-primary shrink-0 mt-0.5 sm:mt-0" />
            <div className="space-y-0.5">
              <p className="font-bold text-m3-on-surface">
                Penilaian Ekstrakurikuler Terintegrasi
              </p>
              <p className="text-m3-on-surface-variant leading-relaxed">
                Nilai dan predikat kegiatan ekstrakurikuler diinput langsung oleh masing-masing <strong>Guru Pembina Ekskul</strong> lintas kelas dan langsung berstatus <strong>Final</strong> pada rapor siswa. Wali kelas memantau data keikutsertaan siswa secara terpusat (read-only).
              </p>
            </div>
          </div>

          <M3Card variant="elevated" className="overflow-hidden p-0 border border-m3-outline-variant/50">
            <div className="overflow-x-auto">
              <table className="w-full min-w-[760px] text-left text-xs border-collapse">
                <thead>
                  <tr className="bg-m3-surface-container/60 border-b border-m3-outline-variant/30 text-m3-on-surface font-bold">
                    <th className="py-3.5 px-3 w-12 text-center">No</th>
                    <th className="py-3.5 px-4 min-w-[180px]">Nama Peserta Didik</th>
                    <th className="py-3.5 px-4 min-w-[150px] border-l border-m3-outline-variant/30">Kegiatan Ekstrakurikuler</th>
                    <th className="py-3.5 px-3 min-w-[130px] border-l border-m3-outline-variant/30">Guru Pembina</th>
                    <th className="py-3.5 px-3 w-32 text-center border-l border-m3-outline-variant/30">Predikat</th>
                    <th className="py-3.5 px-4 border-l border-m3-outline-variant/30">Keterangan Evaluasi</th>
                    <th className="py-3.5 px-3 w-28 text-center border-l border-m3-outline-variant/30">Status Rapor</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-m3-outline-variant/20 bg-m3-surface">
                  {loading ? (
                    <tr>
                      <td colSpan={7} className="py-12 text-center text-m3-on-surface-variant">
                        <div className="flex items-center justify-center gap-2">
                          <RefreshCw className="w-4 h-4 animate-spin text-m3-primary" />
                          <span>Memuat data ekstrakurikuler siswa...</span>
                        </div>
                      </td>
                    </tr>
                  ) : rombelEkskuls.length === 0 ? (
                    <tr>
                      <td colSpan={7} className="py-12 text-center text-m3-on-surface-variant">
                        <Trophy className="w-8 h-8 text-m3-outline mx-auto mb-2 opacity-50" />
                        <p className="font-semibold text-m3-on-surface">Belum ada siswa rombel ini yang terdaftar di kegiatan ekstrakurikuler.</p>
                        <p className="text-[11px] text-m3-outline mt-0.5">
                          Siswa didaftarkan dan dinilai secara mandiri oleh masing-masing Guru Pembina Ekskul.
                        </p>
                      </td>
                    </tr>
                  ) : (
                    rombelEkskuls.map((ek, idx) => (
                      <tr key={`${ek.student_id}-${ek.ekskul_id}`} className="hover:bg-m3-surface-container/30 transition-colors">
                        <td className="py-3.5 px-3 text-center text-m3-outline font-medium">{idx + 1}</td>
                        <td className="py-3.5 px-4">
                          <p className="font-bold text-m3-on-surface">{ek.student_name}</p>
                          <p className="text-[11px] text-m3-on-surface-variant">NISN: {ek.nisn || '-'}</p>
                        </td>
                        <td className="py-3.5 px-4 border-l border-m3-outline-variant/20">
                          <p className="font-semibold text-m3-on-surface">{ek.nama_ekskul}</p>
                          <span className="text-[10px] text-m3-on-surface-variant">{ek.kategori}</span>
                        </td>
                        <td className="py-3.5 px-3 border-l border-m3-outline-variant/20 text-m3-on-surface font-medium">
                          {ek.pembina_name || '-'}
                        </td>
                        <td className="py-3.5 px-3 text-center border-l border-m3-outline-variant/20">
                          <span
                            className={`inline-block px-2.5 py-0.5 rounded-full text-xs font-bold ${
                              ek.predikat === 'Sangat Baik'
                                ? 'bg-emerald-100 text-emerald-950 border border-emerald-300 dark:bg-emerald-950/40 dark:text-emerald-200'
                                : ek.predikat === 'Baik'
                                ? 'bg-blue-100 text-blue-950 border border-blue-300 dark:bg-blue-950/40 dark:text-blue-200'
                                : 'bg-amber-100 text-amber-950 border border-amber-300 dark:bg-amber-950/40 dark:text-amber-200'
                            }`}
                          >
                            {ek.predikat}
                          </span>
                        </td>
                        <td className="py-3.5 px-4 border-l border-m3-outline-variant/20 text-m3-on-surface-variant">
                          {ek.keterangan || '-'}
                        </td>
                        <td className="py-3.5 px-3 text-center border-l border-m3-outline-variant/20">
                          <span className="inline-flex items-center gap-1 px-2.5 py-0.5 rounded-full text-[11px] font-bold bg-emerald-500/15 text-emerald-800 dark:text-emerald-300 border border-emerald-500/30">
                            <CheckCircle2 className="w-3.5 h-3.5" />
                            Final
                          </span>
                        </td>
                      </tr>
                    ))
                  )}
                </tbody>
              </table>
            </div>
          </M3Card>
        </div>
      )}
    </div>
  );
};
