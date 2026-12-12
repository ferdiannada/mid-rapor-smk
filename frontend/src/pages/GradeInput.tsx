import React, { useState, useEffect, useMemo, useCallback, useRef } from 'react';
import {
  Award,
  Save,
  Wand2,
  BookOpen,
  Users,
  Search,
  CheckCircle2,
  AlertCircle,
  HelpCircle,
  TrendingUp,
  RefreshCw,
  Target,
  SlidersHorizontal,
  Wifi,
  WifiOff,
  Database,
} from 'lucide-react';
import { Link } from 'react-router-dom';
import { useAuth } from '../context/AuthContext';
import { masterService } from '../services/master.service';
import { gradeService } from '../services/grade.service';
import { isAbortError, isRetryableOfflineError } from '../services/api';
import { useOfflineSync } from '../hooks/useOfflineSync';
import { cleanTpDescription } from '../utils/curriculum';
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
  Student,
  Subject,
  TeachingAssignment,
  LearningObjective,
  GradeSheetResponse,
} from '../types';
import { SearchableRombelSelect } from '../components/common/SearchableRombelSelect';
import { M3Button, M3Card, M3TextField, M3Dialog } from '../components/m3';
import { GradeStudentRow, LocalStudentGrade } from '../components/grade/GradeStudentRow';
import { useDebouncedValue } from '../hooks/useDebouncedValue';

interface TpHeaderCellProps {
  tp: LearningObjective;
  allChecked: boolean;
  onToggleAll: (tpId: string) => void;
}

const TpHeaderCell: React.FC<TpHeaderCellProps> = React.memo(({ tp, allChecked, onToggleAll }) => {
  const [showTooltip, setShowTooltip] = useState(false);

  return (
    <th className="py-3 px-2 min-w-[105px] text-center border-l border-m3-outline-variant/30 relative group select-none">
      <div className="flex flex-col items-center justify-center gap-1.5">
        <div
          className="flex items-center gap-1 cursor-pointer"
          onMouseEnter={() => setShowTooltip(true)}
          onMouseLeave={() => setShowTooltip(false)}
        >
          <span className="font-bold text-xs">{tp.kode_tp}</span>
          <HelpCircle className="w-3.5 h-3.5 text-m3-outline group-hover:text-m3-primary" />
        </div>

        <button
          type="button"
          onClick={() => onToggleAll(tp.id)}
          className={`text-[10px] px-2 py-0.5 rounded-full font-bold transition-all cursor-pointer border ${
            allChecked
              ? 'bg-emerald-100 text-emerald-900 border-emerald-300 hover:bg-emerald-200'
              : 'bg-m3-surface text-m3-on-surface-variant border-m3-outline-variant/50 hover:bg-m3-surface-container hover:text-m3-primary'
          }`}
          title={allChecked ? 'Batalkan semua centang untuk TP ini' : 'Centang semua siswa untuk TP ini'}
        >
          {allChecked ? 'Semua ✓' : 'Centang Semua'}
        </button>
      </div>

      {showTooltip && (
        <div
          className="absolute z-50 top-full left-1/2 -translate-x-1/2 mt-2 w-72 p-3.5 rounded-xl text-left pointer-events-none shadow-2xl border"
          style={{
            backgroundColor: '#0f172a',
            borderColor: '#334155',
            color: '#f8fafc',
            opacity: 1,
          }}
        >
          <div className="flex items-center gap-1.5 font-bold text-amber-400 mb-1.5 text-xs">
            <span className="w-2 h-2 rounded-full bg-amber-400 shrink-0"></span>
            <span>{tp.kode_tp}</span>
          </div>
          <p className="text-slate-200 text-[11px] leading-relaxed font-normal">{tp.deskripsi}</p>
        </div>
      )}
    </th>
  );
});
TpHeaderCell.displayName = 'TpHeaderCell';

// Client-side Kurikulum Merdeka description generator
function generateLocalDeskripsiCapaian(
  student: LocalStudentGrade,
  tps: LearningObjective[]
): string {
  if (tps.length === 0) {
    return 'Belum ada tujuan pembelajaran yang ditentukan untuk mata pelajaran ini.';
  }

  const achieved: { kode: string; deskripsi: string }[] = [];
  const unachieved: { kode: string; deskripsi: string }[] = [];

  tps.forEach((tp) => {
    const isChecked = (student.tp_scores[tp.id] || 0) >= 1;
    const cleanDesc = cleanTpDescription(tp.deskripsi);
    const item = { kode: tp.kode_tp, deskripsi: cleanDesc };
    if (isChecked) {
      achieved.push(item);
    } else {
      unachieved.push(item);
    }
  });

  // All achieved
  if (unachieved.length === 0) {
    if (achieved.length === 1) {
      return `Menunjukkan penguasaan yang sangat baik dalam ${achieved[0].deskripsi}.`;
    } else if (achieved.length === 2) {
      return `Menunjukkan penguasaan yang sangat baik dalam ${achieved[0].deskripsi} dan ${achieved[1].deskripsi}.`;
    } else if (achieved.length === 3) {
      return `Menunjukkan penguasaan yang sangat baik dalam ${achieved[0].deskripsi}, ${achieved[1].deskripsi}, dan ${achieved[2].deskripsi}.`;
    }
    return `Menunjukkan penguasaan yang sangat baik dalam seluruh tujuan pembelajaran, terutama dalam ${achieved[0].deskripsi} dan ${achieved[1].deskripsi}.`;
  }

  // None achieved (all unchecked)
  if (achieved.length === 0) {
    if (unachieved.length === 1) {
      return `Perlu bimbingan dan peningkatan dalam ${unachieved[0].deskripsi}.`;
    } else if (unachieved.length === 2) {
      return `Perlu bimbingan dan peningkatan dalam ${unachieved[0].deskripsi} serta ${unachieved[1].deskripsi}.`;
    } else if (unachieved.length === 3) {
      return `Perlu bimbingan dan peningkatan dalam ${unachieved[0].deskripsi}, ${unachieved[1].deskripsi}, serta ${unachieved[2].deskripsi}.`;
    }
    return `Perlu bimbingan dan peningkatan dalam ${unachieved[0].deskripsi}, ${unachieved[1].deskripsi}, serta tujuan pembelajaran lainnya.`;
  }

  // Mixed: Some achieved, some need guidance
  let highPart = '';
  if (achieved.length === 1) {
    highPart = `Menunjukkan penguasaan yang baik dalam ${achieved[0].deskripsi}`;
  } else if (achieved.length === 2) {
    highPart = `Menunjukkan penguasaan yang baik dalam ${achieved[0].deskripsi} dan ${achieved[1].deskripsi}`;
  } else {
    highPart = `Menunjukkan penguasaan yang baik dalam ${achieved[0].deskripsi} serta ${achieved[1].deskripsi}`;
  }

  let lowPart = '';
  if (unachieved.length === 1) {
    lowPart = `perlu peningkatan dan bimbingan dalam ${unachieved[0].deskripsi}`;
  } else if (unachieved.length === 2) {
    lowPart = `perlu bimbingan dan peningkatan dalam ${unachieved[0].deskripsi} serta ${unachieved[1].deskripsi}`;
  } else {
    lowPart = `perlu bimbingan dan peningkatan dalam ${unachieved[0].deskripsi}, ${unachieved[1].deskripsi}, serta kompetensi lainnya`;
  }

  return `${highPart}, serta ${lowPart}.`;
}

export const GradeInput: React.FC = () => {
  const { user } = useAuth();
  const isAdmin = user?.role === 'admin';

  // Selection state
  const [rombels, setRombels] = useState<Rombel[]>([]);
  const [subjects, setSubjects] = useState<Subject[]>([]);
  const [assignments, setAssignments] = useState<TeachingAssignment[]>([]);

  const [selectedRombelId, setSelectedRombelId] = useState<string>('');
  const [selectedSubjectId, setSelectedSubjectId] = useState<string>('');

  // Offline sync & draft states
  const { isOnline, unsyncedCount, isSyncing, triggerSync } = useOfflineSync();
  const [hasUnsavedDraft, setHasUnsavedDraft] = useState<boolean>(false);
  const [lastDraftSavedAt, setLastDraftSavedAt] = useState<Date | null>(null);
  const [draftFound, setDraftFound] = useState<{
    studentsGrades: LocalStudentGrade[];
    tps: LearningObjective[];
    savedAt: number;
  } | null>(null);
  const isUserEditingRef = useRef<boolean>(false);
  const editVersionRef = useRef<number>(0);
  const autosaveTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);
  const activeFormKeyRef = useRef<string>('');
  useEffect(() => {
    activeFormKeyRef.current =
      selectedRombelId && selectedSubjectId ? `grades:${selectedRombelId}:${selectedSubjectId}` : '';
  }, [selectedRombelId, selectedSubjectId]);

  const cancelPendingAutosave = useCallback(() => {
    if (autosaveTimerRef.current !== null) {
      clearTimeout(autosaveTimerRef.current);
      autosaveTimerRef.current = null;
    }
  }, []);

  // Data state
  const [loading, setLoading] = useState<boolean>(false);
  const [saving, setSaving] = useState<boolean>(false);
  const [generating, setGenerating] = useState<boolean>(false);
  const [error, setError] = useState<string | null>(null);
  const [successMessage, setSuccessMessage] = useState<string | null>(null);

  const [tps, setTps] = useState<LearningObjective[]>([]);
  const [studentsGrades, setStudentsGrades] = useState<LocalStudentGrade[]>([]);
  const [searchQuery, setSearchQuery] = useState<string>('');
  const debouncedSearchQuery = useDebouncedValue(searchQuery, 200);

  // Bulk Nilai Akhir Dialog State
  const [isBulkOpen, setIsBulkOpen] = useState<boolean>(false);
  const [bulkScore, setBulkScore] = useState<string>('80');
  const [bulkTarget, setBulkTarget] = useState<'all' | 'empty'>('all');

  // Debounced auto-save draft to IndexedDB (500ms) guarded against stale writes & cross-rombel leaks
  useEffect(() => {
    if (
      !isUserEditingRef.current ||
      !selectedRombelId ||
      !selectedSubjectId ||
      studentsGrades.length === 0
    ) {
      return;
    }

    const targetDraftKey = `grades:${selectedRombelId}:${selectedSubjectId}`;
    const targetEditVersion = editVersionRef.current;

    cancelPendingAutosave();
    autosaveTimerRef.current = setTimeout(async () => {
      autosaveTimerRef.current = null;
      if (!isUserEditingRef.current || activeFormKeyRef.current !== targetDraftKey) {
        return;
      }
      await saveDraft(
        targetDraftKey,
        'grades',
        {
          studentsGrades,
          tps,
          savedAt: Date.now(),
        },
        {
          rombelId: selectedRombelId,
          subjectId: selectedSubjectId,
          teacherId: user?.id,
        }
      );
      if (
        activeFormKeyRef.current === targetDraftKey &&
        isUserEditingRef.current &&
        editVersionRef.current >= targetEditVersion
      ) {
        setLastDraftSavedAt(new Date());
        setHasUnsavedDraft(true);
      }
    }, 500);

    return cancelPendingAutosave;
  }, [studentsGrades, selectedRombelId, selectedSubjectId, tps, user?.id, cancelPendingAutosave]);

  // Load initial selections (Rombels, Subjects, Assignments) with offline cache support
  useEffect(() => {
    const fetchPrerequisites = async () => {
      try {
        setLoading(true);
        let activeRombels: Rombel[] = [];
        let subs: Subject[] = [];
        let myAssignments: TeachingAssignment[] = [];

        try {
          const [rombelRes, subRes, assignRes] = await Promise.all([
            masterService.getRombels(),
            masterService.getSubjects(),
            !isAdmin ? masterService.getMyTeachingAssignments() : Promise.resolve(null),
          ]);
          activeRombels = (rombelRes.rombels || []).filter((r: Rombel) => (r.student_count || 0) > 0);
          subs = subRes.subjects || [];

          saveDraft('cache:rombels', 'grades', activeRombels);
          saveDraft('cache:subjects', 'grades', subs);

          if (!isAdmin && assignRes) {
            const activeRombelIds = new Set(activeRombels.map((r: Rombel) => r.id));
            myAssignments = (assignRes.assignments || []).filter((a: TeachingAssignment) =>
              activeRombelIds.has(a.rombel_id)
            );
            saveDraft('cache:assignments', 'grades', myAssignments);
          }
        } catch (fetchErr) {
          // Fallback ke cache lokal jika server tidak dapat dijangkau
          const cachedRombels = (await getMasterCache<Rombel[]>('rombels')) || (await getDraft<Rombel[]>('cache:rombels'));
          const cachedSubjects = (await getMasterCache<Subject[]>('subjects')) || (await getDraft<Subject[]>('cache:subjects'));
          const cachedAssignments = (await getMasterCache<TeachingAssignment[]>('assignments')) || (await getDraft<TeachingAssignment[]>('cache:assignments'));

          if (cachedRombels && cachedRombels.length > 0) {
            activeRombels = cachedRombels;
            subs = cachedSubjects || [];
            myAssignments = cachedAssignments || [];
          } else {
            throw fetchErr;
          }
        }

        setRombels(activeRombels);
        setSubjects(subs);

        if (!isAdmin) {
          setAssignments(myAssignments);

          if (myAssignments.length > 0) {
            setSelectedRombelId(myAssignments[0].rombel_id);
            setSelectedSubjectId(myAssignments[0].subject_id);
          } else {
            setSelectedRombelId('');
            setSelectedSubjectId('');
          }
        } else {
          if (activeRombels.length > 0) {
            setSelectedRombelId(activeRombels[0].id);
          }
          if (subs.length > 0) {
            setSelectedSubjectId(subs[0].id);
          }
        }
      } catch (err: any) {
        setError(err.message || 'Gagal memuat data rombel dan mata pelajaran');
      } finally {
        setLoading(false);
      }
    };

    fetchPrerequisites();
  }, [isAdmin]);

  // Available rombels: filtered to only classes taught by the teacher (or all for admin)
  const availableRombels = useMemo(() => {
    if (isAdmin) return rombels;
    const myRombelIds = new Set(assignments.map((a) => a.rombel_id));
    return rombels.filter((r) => myRombelIds.has(r.id));
  }, [isAdmin, rombels, assignments]);

  // Available subjects filtered by rombel if teacher
  const availableSubjects = useMemo(() => {
    if (isAdmin) return subjects;
    if (!selectedRombelId) return [];
    const validSubjectIds = new Set(
      assignments.filter((a) => a.rombel_id === selectedRombelId).map((a) => a.subject_id)
    );
    return subjects.filter((s) => validSubjectIds.has(s.id));
  }, [isAdmin, assignments, subjects, selectedRombelId]);

  const currentRombel = useMemo(() => {
    return rombels.find((r) => r.id === selectedRombelId);
  }, [rombels, selectedRombelId]);

  // Handler when user selects a different rombel (class)
  const handleRombelChange = (newRombelId: string) => {
    cancelPendingAutosave();
    isUserEditingRef.current = false;
    setDraftFound(null);
    setHasUnsavedDraft(false);
    setError(null);
    setSelectedRombelId(newRombelId);

    if (!isAdmin) {
      const rombelAssignments = assignments.filter((a) => a.rombel_id === newRombelId);
      if (rombelAssignments.length > 0) {
        // If current subject is also taught in the new rombel, keep it; otherwise switch to the new rombel's first subject
        const hasCurrentSubject = rombelAssignments.some((a) => a.subject_id === selectedSubjectId);
        if (!hasCurrentSubject) {
          setSelectedSubjectId(rombelAssignments[0].subject_id);
        }
      } else {
        setSelectedSubjectId('');
      }
    } else {
      if (subjects.length > 0 && !subjects.some((s) => s.id === selectedSubjectId)) {
        setSelectedSubjectId(subjects[0].id);
      }
    }
  };

  const handleSubjectChange = (newSubjectId: string) => {
    cancelPendingAutosave();
    isUserEditingRef.current = false;
    setDraftFound(null);
    setHasUnsavedDraft(false);
    setError(null);
    setSelectedSubjectId(newSubjectId);
  };

  // Synchronize selectedSubjectId whenever availableSubjects changes (safety fallback)
  useEffect(() => {
    if (availableSubjects.length > 0) {
      const isValid = availableSubjects.some((s) => s.id === selectedSubjectId);
      if (!isValid) {
        setSelectedSubjectId(availableSubjects[0].id);
      }
    } else {
      setSelectedSubjectId('');
    }
  }, [availableSubjects, selectedSubjectId]);

  // Track active request & AbortController to prevent race conditions when switching classes quickly
  const activeFetchIdRef = useRef<number>(0);
  const sheetAbortRef = useRef<AbortController | null>(null);

  // Load Grade Sheet when rombel and subject change
  const fetchGradeSheet = useCallback(async () => {
    if (!selectedRombelId || !selectedSubjectId) {
      sheetAbortRef.current?.abort();
      setStudentsGrades([]);
      setTps([]);
      setDraftFound(null);
      setHasUnsavedDraft(false);
      return;
    }

    if (!isAdmin) {
      const isAssigned = assignments.some(
        (a) => a.rombel_id === selectedRombelId && a.subject_id === selectedSubjectId
      );
      if (!isAssigned) {
        return;
      }
    }

    sheetAbortRef.current?.abort();
    const controller = new AbortController();
    sheetAbortRef.current = controller;

    const currentFetchId = ++activeFetchIdRef.current;
    const draftKey = `grades:${selectedRombelId}:${selectedSubjectId}`;
    cancelPendingAutosave();
    isUserEditingRef.current = false;

    try {
      setLoading(true);
      setError(null);

      const localDraft = await getDraft<{
        studentsGrades: LocalStudentGrade[];
        tps: LearningObjective[];
        savedAt: number;
      }>(draftKey);

      let res: GradeSheetResponse | null = null;
      try {
        res = await gradeService.getGradeSheet(
          selectedRombelId,
          selectedSubjectId,
          undefined,
          controller.signal
        );
        saveMasterCache(`grade_sheet:${selectedRombelId}:${selectedSubjectId}`, res);
      } catch (fetchErr: any) {
        if (isAbortError(fetchErr) || controller.signal.aborted) {
          return;
        }
        if (localDraft && localDraft.studentsGrades && localDraft.studentsGrades.length > 0) {
          if (currentFetchId !== activeFetchIdRef.current) return;
          setTps(localDraft.tps || []);
          setStudentsGrades(localDraft.studentsGrades);
          setHasUnsavedDraft(true);
          setLastDraftSavedAt(new Date(localDraft.savedAt));
          setDraftFound(null);
          setSuccessMessage(
            `Mode Offline: Menampilkan draf nilai lokal komputer Anda (tersimpan ${new Date(localDraft.savedAt).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit' })}).`
          );
          setLoading(false);
          return;
        }

        const cachedSheet = await getMasterCache<GradeSheetResponse>(`grade_sheet:${selectedRombelId}:${selectedSubjectId}`);
        if (cachedSheet && cachedSheet.students && cachedSheet.students.length > 0) {
          if (currentFetchId !== activeFetchIdRef.current) return;
          res = cachedSheet;
          setSuccessMessage('Mode Offline: Memuat lembar penilaian dari cache lokal komputer Anda.');
        } else {
          const cachedStudents = await getMasterCache<Student[]>(`students:${selectedRombelId}`);
          if (cachedStudents && cachedStudents.length > 0) {
            if (currentFetchId !== activeFetchIdRef.current) return;
            const currentRombel = rombels.find((r) => r.id === selectedRombelId) || ({ id: selectedRombelId, name: 'Rombel' } as any);
            const currentSub = subjects.find((s) => s.id === selectedSubjectId) || ({ id: selectedSubjectId, nama: 'Mata Pelajaran' } as any);
            res = {
              status: 'ok',
              semester: { id: '', tahun_ajaran: '', semester: 1, is_active: true } as any,
              rombel: currentRombel,
              subject: currentSub,
              learning_objectives: [],
              students: cachedStudents.map((st) => ({
                student_id: st.id,
                student_name: st.name,
                nisn: st.nisn || '',
                nis: st.nis || '',
                grade_id: '',
                nilai_akhir: 0,
                deskripsi_capaian: '',
                tp_scores: [],
              })),
            };
            setSuccessMessage('Mode Offline: Menggunakan daftar siswa tersimpan di perangkat.');
          } else {
            throw fetchErr;
          }
        }
      }

      if (!res || currentFetchId !== activeFetchIdRef.current || controller.signal.aborted) {
        return;
      }

      setTps(res.learning_objectives || []);

      const mapped: LocalStudentGrade[] = (res.students || []).map((st) => {
        const tpMap: Record<string, number> = {};
        (res.learning_objectives || []).forEach((tp) => {
          tpMap[tp.id] = 0;
        });
        st.tp_scores.forEach((item) => {
          tpMap[item.learning_objective_id] = item.nilai;
        });

        return {
          student_id: st.student_id,
          student_name: st.student_name,
          nisn: st.nisn,
          nis: st.nis,
          grade_id: st.grade_id,
          tp_scores: tpMap,
          nilai_akhir: st.nilai_akhir || 0,
          deskripsi_capaian: st.deskripsi_capaian || '',
        };
      });

      if (localDraft && localDraft.studentsGrades && localDraft.studentsGrades.length > 0) {
        setDraftFound(localDraft);
      } else {
        setDraftFound(null);
      }

      setStudentsGrades(mapped);
      setHasUnsavedDraft(false);
    } catch (err: any) {
      if (isAbortError(err) || currentFetchId !== activeFetchIdRef.current) {
        return;
      }
      setError(err.message || 'Gagal mengambil data penilaian');
    } finally {
      if (currentFetchId === activeFetchIdRef.current) {
        setLoading(false);
      }
    }
  }, [selectedRombelId, selectedSubjectId, isAdmin, assignments, rombels, subjects, cancelPendingAutosave]);

  useEffect(() => {
    fetchGradeSheet();
    return () => {
      sheetAbortRef.current?.abort();
    };
  }, [fetchGradeSheet]);

  // Handle toggling TP achievement (1 = Tercapai, 0 = Belum)
  const handleToggleTp = useCallback((studentId: string, tpId: string) => {
    isUserEditingRef.current = true;
    editVersionRef.current += 1;
    setStudentsGrades((prev) =>
      prev.map((student) => {
        if (student.student_id !== studentId) return student;
        const currentVal = student.tp_scores[tpId] || 0;
        const newVal = currentVal >= 1 ? 0 : 1;
        return {
          ...student,
          tp_scores: {
            ...student.tp_scores,
            [tpId]: newVal,
          },
        };
      })
    );
  }, []);

  // Toggle all students for a specific TP column
  const handleToggleAllForTp = (tpId: string) => {
    isUserEditingRef.current = true;
    editVersionRef.current += 1;
    setStudentsGrades((prev) => {
      const allChecked = prev.length > 0 && prev.every((s) => (s.tp_scores[tpId] || 0) >= 1);
      const targetVal = allChecked ? 0 : 1;
      return prev.map((s) => ({
        ...s,
        tp_scores: {
          ...s.tp_scores,
          [tpId]: targetVal,
        },
      }));
    });
  };

  // Toggle all TPs for a specific student row
  const handleToggleAllForStudent = useCallback((studentId: string) => {
    isUserEditingRef.current = true;
    editVersionRef.current += 1;
    setStudentsGrades((prev) =>
      prev.map((s) => {
        if (s.student_id !== studentId) return s;
        const allChecked = tps.length > 0 && tps.every((tp) => (s.tp_scores[tp.id] || 0) >= 1);
        const targetVal = allChecked ? 0 : 1;
        const newScores: Record<string, number> = { ...s.tp_scores };
        tps.forEach((tp) => {
          newScores[tp.id] = targetVal;
        });
        return {
          ...s,
          tp_scores: newScores,
        };
      })
    );
  }, [tps]);

  // Handle Nilai Akhir input change (0-100)
  const handleNilaiAkhirChange = useCallback((studentId: string, valueStr: string) => {
    isUserEditingRef.current = true;
    editVersionRef.current += 1;
    let val = parseFloat(valueStr);
    if (isNaN(val)) val = 0;
    if (val < 0) val = 0;
    if (val > 100) val = 100;

    setStudentsGrades((prev) =>
      prev.map((student) => (student.student_id === studentId ? { ...student, nilai_akhir: val } : student))
    );
  }, []);

  // Handle manual edit of description
  const handleDescriptionChange = useCallback((studentId: string, desc: string) => {
    isUserEditingRef.current = true;
    editVersionRef.current += 1;
    setStudentsGrades((prev) =>
      prev.map((s) => (s.student_id === studentId ? { ...s, deskripsi_capaian: desc } : s))
    );
  }, []);

  // Generate automated Kurikulum Merdeka descriptions (Offline & Online capable)
  const handleGenerateDescriptions = async () => {
    if (!selectedSubjectId || studentsGrades.length === 0 || tps.length === 0) return;

    const targetFormKey = `grades:${selectedRombelId}:${selectedSubjectId}`;
    const tpsSnapshot = tps;

    try {
      setGenerating(true);
      setError(null);
      isUserEditingRef.current = true;
      editVersionRef.current += 1;

      if (!isOnline) {
        setStudentsGrades((prev) =>
          prev.map((student) => ({
            ...student,
            deskripsi_capaian: generateLocalDeskripsiCapaian(student, tpsSnapshot),
          }))
        );
        setSuccessMessage('Deskripsi capaian kompetensi dibuat otomatis (Engine Lokal Offline).');
        setTimeout(() => setSuccessMessage(null), 4000);
        return;
      }

      try {
        const payload = studentsGrades.map((s) => ({
          student_id: s.student_id,
          nilai_akhir: s.nilai_akhir,
          tp_scores: tpsSnapshot.map((tp) => ({
            learning_objective_id: tp.id,
            nilai: s.tp_scores[tp.id] ?? 0,
          })),
        }));

        const res = await gradeService.generateAutoDescriptions(selectedSubjectId, payload, {
          rombel_id: selectedRombelId,
          tingkat: currentRombel?.tingkat,
        });

        // Discard response if user switched class/subject while generation was in flight
        if (activeFormKeyRef.current !== targetFormKey) {
          return;
        }

        const resultMap = new Map<string, { nilai_akhir: number; deskripsi_capaian: string }>();
        res.results.forEach((r) => resultMap.set(r.student_id, r));

        editVersionRef.current += 1;
        setStudentsGrades((prev) =>
          prev.map((student) => {
            const item = resultMap.get(student.student_id);
            let desc = item?.deskripsi_capaian;
            if (!desc || desc.includes('Belum ada penilaian tujuan pembelajaran')) {
              desc = generateLocalDeskripsiCapaian(student, tpsSnapshot);
            }
            return {
              ...student,
              deskripsi_capaian: desc,
            };
          })
        );

        setSuccessMessage('Deskripsi capaian kompetensi berhasil dibuat secara otomatis!');
        setTimeout(() => setSuccessMessage(null), 4000);
      } catch {
        if (activeFormKeyRef.current !== targetFormKey) {
          return;
        }
        editVersionRef.current += 1;
        setStudentsGrades((prev) =>
          prev.map((student) => ({
            ...student,
            deskripsi_capaian: generateLocalDeskripsiCapaian(student, tpsSnapshot),
          }))
        );
        setSuccessMessage('Deskripsi capaian dibuat otomatis menggunakan format lokal.');
        setTimeout(() => setSuccessMessage(null), 4000);
      }
    } catch (err: any) {
      if (activeFormKeyRef.current === targetFormKey) {
        setError(err.message || 'Gagal membuat deskripsi capaian otomatis');
      }
    } finally {
      setGenerating(false);
    }
  };

  // Apply Bulk Nilai Akhir to all or empty students
  const handleApplyBulkScore = (e: React.FormEvent) => {
    e.preventDefault();
    isUserEditingRef.current = true;
    editVersionRef.current += 1;
    let val = parseFloat(bulkScore);
    if (isNaN(val)) val = 0;
    if (val < 0) val = 0;
    if (val > 100) val = 100;

    let updatedCount = 0;
    setStudentsGrades((prev) =>
      prev.map((student) => {
        if (bulkTarget === 'empty' && student.nilai_akhir > 0) {
          return student;
        }
        updatedCount++;
        return {
          ...student,
          nilai_akhir: val,
        };
      })
    );

    setIsBulkOpen(false);
    setSuccessMessage(`Berhasil mengisi Nilai Akhir (${val}) untuk ${updatedCount} siswa!`);
    setTimeout(() => setSuccessMessage(null), 4000);
  };

  // Save all grades (with edit-version guard & strict network-only offline fallback)
  const handleSaveGrades = async () => {
    if (!selectedRombelId || !selectedSubjectId || studentsGrades.length === 0) return;

    const draftKey = `grades:${selectedRombelId}:${selectedSubjectId}`;
    const saveVersion = editVersionRef.current;
    const saveStartedAt = Date.now();
    // Cancel pending debounced autosave immediately so it cannot resurrect a stale draft after save
    cancelPendingAutosave();

    const payload = {
      rombel_id: selectedRombelId,
      subject_id: selectedSubjectId,
      grades: studentsGrades.map((s) => ({
        student_id: s.student_id,
        nilai_akhir: s.nilai_akhir,
        deskripsi_capaian: s.deskripsi_capaian,
        tp_scores: tps.map((tp) => ({
          learning_objective_id: tp.id,
          nilai: s.tp_scores[tp.id] ?? 0,
        })),
      })),
    };

    try {
      setSaving(true);
      setError(null);
      setSuccessMessage(null);

      if (!isOnline) {
        await enqueueOutbox({
          action: 'SAVE_GRADES',
          endpoint: '/grades/batch',
          method: 'POST',
          payload,
          draftKey,
        });

        await saveDraft(
          draftKey,
          'grades',
          {
            studentsGrades,
            tps,
            savedAt: Date.now(),
          },
          {
            rombelId: selectedRombelId,
            subjectId: selectedSubjectId,
            teacherId: user?.id,
          }
        );

        if (activeFormKeyRef.current === draftKey && editVersionRef.current === saveVersion) {
          setHasUnsavedDraft(false);
          setDraftFound(null);
          isUserEditingRef.current = false;
        }
        setSuccessMessage(
          `Data nilai ${studentsGrades.length} siswa berhasil disimpan ke komputer lokal (Offline). Nilai akan otomatis dikirim saat terhubung kembali.`
        );
        void outboxWorker.notifyQueueChanged();
        return;
      }

      try {
        const res = await gradeService.batchSaveGrades(payload);
        setSuccessMessage(`Berhasil menyimpan nilai ${res.saved_count} siswa!`);
        setTimeout(() => setSuccessMessage(null), 5000);

        // Only delete draft and refresh sheet if no new edits were typed while the save was in flight
        await deleteDraftIfOlderOrEqual(draftKey, saveStartedAt);
        if (activeFormKeyRef.current === draftKey && editVersionRef.current === saveVersion) {
          setHasUnsavedDraft(false);
          setDraftFound(null);
          isUserEditingRef.current = false;
          fetchGradeSheet();
        }
      } catch (serverErr: any) {
        // Only fall back to offline outbox on genuine network/gateway failures (never 400/401/403/500)
        if (!isRetryableOfflineError(serverErr)) {
          setError(serverErr?.message || 'Gagal menyimpan nilai ke server.');
          return;
        }

        console.warn('Koneksi terputus saat menyimpan nilai, beralih ke antrean offline:', serverErr);

        await enqueueOutbox({
          action: 'SAVE_GRADES',
          endpoint: '/grades/batch',
          method: 'POST',
          payload,
          draftKey,
        });

        await saveDraft(
          draftKey,
          'grades',
          {
            studentsGrades,
            tps,
            savedAt: Date.now(),
          },
          {
            rombelId: selectedRombelId,
            subjectId: selectedSubjectId,
            teacherId: user?.id,
          }
        );

        if (activeFormKeyRef.current === draftKey && editVersionRef.current === saveVersion) {
          setHasUnsavedDraft(false);
          setDraftFound(null);
          isUserEditingRef.current = false;
        }
        setSuccessMessage(
          'Koneksi server terganggu saat mengirim. Data nilai telah diamankan ke antrean offline komputer Anda dan akan otomatis disinkronkan.'
        );
        void outboxWorker.notifyQueueChanged();
      }
    } catch (err: any) {
      setError(err.message || 'Gagal menyimpan nilai');
    } finally {
      setSaving(false);
    }
  };

  // Class KPI calculations
  const classStats = useMemo(() => {
    const validAverages = studentsGrades
      .map((s) => s.nilai_akhir)
      .filter((v) => v > 0);

    if (validAverages.length === 0) {
      return { avg: 0, max: 0, min: 0, completedCount: 0 };
    }

    const sum = validAverages.reduce((a, b) => a + b, 0);
    return {
      avg: Math.round((sum / validAverages.length) * 100) / 100,
      max: Math.max(...validAverages),
      min: Math.min(...validAverages),
      completedCount: validAverages.length,
    };
  }, [studentsGrades]);

  // Filter students by debounced search
  const filteredStudents = useMemo(() => {
    if (!debouncedSearchQuery.trim()) return studentsGrades;
    const q = debouncedSearchQuery.toLowerCase();
    return studentsGrades.filter(
      (s) => s.student_name.toLowerCase().includes(q) || s.nisn?.includes(q)
    );
  }, [studentsGrades, debouncedSearchQuery]);

  // Compute empty-grade count only while bulk fill dialog is open
  const emptyGradeCount = useMemo(() => {
    if (!isBulkOpen) return 0;
    let count = 0;
    for (let i = 0; i < studentsGrades.length; i += 1) {
      if (studentsGrades[i].nilai_akhir === 0) count += 1;
    }
    return count;
  }, [isBulkOpen, studentsGrades]);

  if (isAdmin) {
    return (
      <div className="p-8 max-w-xl mx-auto text-center space-y-4 bg-m3-surface rounded-3xl border border-m3-outline-variant/30 mt-8">
        <div className="w-12 h-12 rounded-2xl bg-m3-primary-container text-m3-primary flex items-center justify-center mx-auto">
          <Award className="w-6 h-6" />
        </div>
        <h2 className="text-lg font-bold text-m3-on-surface">Fitur Khusus Guru Pengampu</h2>
        <p className="text-xs text-m3-on-surface-variant leading-relaxed">
          Input nilai formatif dan sumatif per Tujuan Pembelajaran dilakukan langsung oleh Guru mata pelajaran terkait. Administrator dapat memantau hasil pengisian nilai melalui menu Rekap Nilai Siswa atau Cetak Rapor.
        </p>
        <div className="pt-2">
          <Link to="/grades/recap">
            <M3Button variant="filled">Buka Rekap Nilai Siswa</M3Button>
          </Link>
        </div>
      </div>
    );
  }

  return (
    <div className="space-y-6 max-w-full pb-16">
      {/* Header */}
      <div className="flex flex-col md:flex-row md:items-center justify-between gap-4">
        <div>
          <div className="flex items-center gap-2 flex-wrap">
            <h1 className="text-2xl font-bold tracking-tight text-m3-on-surface">
              Input Nilai Mata Pelajaran
            </h1>
            <span className="px-2.5 py-0.5 rounded-full text-xs font-semibold bg-m3-secondary-container text-m3-on-secondary-container border border-m3-secondary/20">
              Kurikulum Merdeka • Centang TP & Nilai Akhir
            </span>

            {/* Offline & Connection Status Indicator */}
            {!isOnline ? (
              <span className="inline-flex items-center gap-1.5 px-2.5 py-0.5 rounded-full text-xs font-medium bg-amber-500/15 text-amber-800 dark:text-amber-300 border border-amber-500/30">
                <WifiOff className="w-3.5 h-3.5" />
                <span>Mode Offline (Penyimpanan Lokal Aktif)</span>
              </span>
            ) : unsyncedCount > 0 ? (
              <span className="inline-flex items-center gap-2 px-2.5 py-0.5 rounded-full text-xs font-medium bg-blue-500/15 text-blue-800 dark:text-blue-300 border border-blue-500/30">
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
              <span className="inline-flex items-center gap-1.5 px-2.5 py-0.5 rounded-full text-xs font-medium bg-emerald-500/15 text-emerald-800 dark:text-emerald-300 border border-emerald-500/30">
                <Wifi className="w-3.5 h-3.5 text-emerald-600 dark:text-emerald-400" />
                <span>Server Terhubung</span>
              </span>
            )}

            {hasUnsavedDraft && lastDraftSavedAt && (
              <span className="inline-flex items-center gap-1.5 px-2.5 py-0.5 rounded-full text-xs text-m3-on-surface-variant bg-m3-surface-container border border-m3-outline-variant/40">
                <Database className="w-3.5 h-3.5 text-m3-primary" />
                <span>Draf tersimpan ({lastDraftSavedAt.toLocaleTimeString([], { hour: '2-digit', minute: '2-digit', second: '2-digit' })})</span>
              </span>
            )}
          </div>
          <p className="text-sm text-m3-on-surface-variant mt-1">
            Tandai ketercapaian Tujuan Pembelajaran (TP: Tercapai / Belum) per peserta didik dan input Nilai Akhir untuk menyusun deskripsi capaian rapor.
          </p>
        </div>

        <div className="flex items-center gap-2.5 flex-wrap">
          <Link to={selectedSubjectId ? `/learning-objectives?subjectId=${selectedSubjectId}${currentRombel?.tingkat ? `&tingkat=${currentRombel.tingkat}` : ''}` : '/learning-objectives'}>
            <M3Button
              variant="outlined"
              icon={<Target className="w-4 h-4" />}
              title="Atur Capaian & Tujuan Pembelajaran (TP) mata pelajaran ini"
            >
              Kelola TP ({tps.length})
            </M3Button>
          </Link>

          <M3Button
            variant="tonal"
            onClick={() => setIsBulkOpen(true)}
            disabled={loading || studentsGrades.length === 0}
            icon={<SlidersHorizontal className="w-4 h-4" />}
            title="Isi Nilai Akhir serentak untuk siswa di kelas ini"
          >
            Isi Nilai Massal
          </M3Button>

          <M3Button
            variant="tonal"
            onClick={handleGenerateDescriptions}
            disabled={generating || loading || tps.length === 0}
            icon={<Wand2 className={`w-4 h-4 ${generating ? 'animate-spin' : ''}`} />}
            title="Generate deskripsi otomatis berdasarkan ketercapaian TP"
          >
            {generating ? 'Menghasilkan...' : 'Auto Deskripsi Capaian'}
          </M3Button>

          <M3Button
            variant="filled"
            onClick={handleSaveGrades}
            disabled={saving || loading || studentsGrades.length === 0}
            icon={saving ? <RefreshCw className="w-4 h-4 animate-spin" /> : <Save className="w-4 h-4" />}
          >
            {saving ? 'Menyimpan...' : 'Simpan Semua Nilai'}
          </M3Button>
        </div>
      </div>

      {/* Draft Recovery Banner */}
      {draftFound && (
        <div className="p-4 rounded-2xl bg-amber-500/15 border border-amber-500/30 text-xs flex flex-col sm:flex-row sm:items-center justify-between gap-3 animate-fadeIn">
          <div className="flex items-start sm:items-center gap-2.5">
            <Database className="w-5 h-5 text-amber-700 dark:text-amber-400 shrink-0 mt-0.5 sm:mt-0" />
            <div>
              <p className="font-bold text-amber-950 dark:text-amber-200">
                Ditemukan draf nilai lokal yang belum disimpan ke server
              </p>
              <p className="text-amber-900/90 dark:text-amber-300/90 mt-0.5">
                Tersimpan di komputer ini pada {new Date(draftFound.savedAt).toLocaleTimeString([], { hour: '2-digit', minute: '2-digit', second: '2-digit' })}. Pulihkan draf untuk melanjutkan perubahan yang belum sempat terkirim.
              </p>
            </div>
          </div>
          <div className="flex items-center gap-2 shrink-0">
            <button
              type="button"
              onClick={() => {
                isUserEditingRef.current = true;
                setStudentsGrades(draftFound.studentsGrades);
                if (draftFound.tps && draftFound.tps.length > 0) {
                  setTps(draftFound.tps);
                }
                setHasUnsavedDraft(true);
                setLastDraftSavedAt(new Date(draftFound.savedAt));
                setDraftFound(null);
                setSuccessMessage('Draf nilai lokal berhasil dipulihkan!');
                setTimeout(() => setSuccessMessage(null), 4000);
              }}
              className="px-3.5 py-1.5 rounded-xl bg-amber-600 hover:bg-amber-700 text-white font-bold text-xs transition cursor-pointer shadow-sm"
            >
              Pulihkan Draf
            </button>
            <button
              type="button"
              onClick={async () => {
                const draftKey = `grades:${selectedRombelId}:${selectedSubjectId}`;
                await deleteDraft(draftKey);
                setDraftFound(null);
                setHasUnsavedDraft(false);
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

      {/* Alert if teacher has no assigned classes */}
      {!loading && availableRombels.length === 0 && (
        <div className="p-5 rounded-3xl bg-amber-50/90 border border-amber-200/90 flex flex-col md:flex-row items-start md:items-center justify-between gap-4">
          <div className="flex items-center gap-3">
            <div className="w-10 h-10 rounded-2xl bg-amber-100 flex items-center justify-center text-amber-800 shrink-0">
              <AlertCircle className="w-5 h-5" />
            </div>
            <div>
              <h3 className="text-sm font-bold text-amber-950">
                Belum Ada Penugasan Mengajar
              </h3>
              <p className="text-xs text-amber-800 mt-0.5">
                Akun Anda belum memiliki rombongan belajar (kelas) yang diampu. Silakan hubungi Administrator Kurikulum untuk menambahkan penugasan mengajar Anda.
              </p>
            </div>
          </div>
        </div>
      )}

      {/* Control Selection Card */}
      <M3Card variant="filled" className="p-5">
        <div className="grid grid-cols-1 md:grid-cols-2 lg:grid-cols-4 gap-4 items-center">
          {/* Searchable Rombel Selector */}
          <div>
            <SearchableRombelSelect
              label="Rombongan Belajar (Kelas)"
              rombels={availableRombels}
              selectedRombelId={selectedRombelId}
              onSelect={handleRombelChange}
              filterEmpty={true}
              disabled={availableRombels.length === 0}
              placeholder={availableRombels.length === 0 ? 'Belum ada kelas diampu' : 'Pilih Rombongan Belajar'}
            />
          </div>

          {/* Subject Selector */}
          <div>
            <label className="block text-xs font-bold text-m3-on-surface-variant mb-1.5">
              Mata Pelajaran
            </label>
            <select
              value={selectedSubjectId}
              onChange={(e) => handleSubjectChange(e.target.value)}
              disabled={availableSubjects.length === 0}
              className="w-full px-3.5 py-2.5 rounded-xl bg-m3-surface border border-m3-outline text-xs sm:text-sm font-semibold text-m3-on-surface focus:outline-none focus:border-m3-primary min-h-[44px] disabled:opacity-60 disabled:cursor-not-allowed"
            >
              {availableSubjects.length === 0 ? (
                <option value="">Tidak ada mata pelajaran</option>
              ) : (
                availableSubjects.map((s) => (
                  <option key={s.id} value={s.id}>
                    {s.nama} ({s.kelompok})
                  </option>
                ))
              )}
            </select>
          </div>

          {/* Quick Search */}
          <div className="lg:col-span-2">
            <M3TextField
              label="Cari Nama / NISN Siswa"
              value={searchQuery}
              onChange={(e) => setSearchQuery(e.target.value)}
              placeholder="Ketik nama siswa untuk menyaring..."
              leadingIcon={<Search className="w-4 h-4" />}
            />
          </div>
        </div>
      </M3Card>

      {/* Warning if no TPs exist */}
      {!loading && availableRombels.length > 0 && selectedRombelId && selectedSubjectId && tps.length === 0 && (
        <div className="p-6 rounded-3xl bg-amber-50/80 border border-amber-200 flex flex-col md:flex-row items-start md:items-center justify-between gap-4">
          <div className="flex items-center gap-3">
            <div className="w-10 h-10 rounded-2xl bg-amber-100 flex items-center justify-center text-amber-800 shrink-0">
              <BookOpen className="w-5 h-5" />
            </div>
            <div>
              <h3 className="text-sm font-bold text-amber-950">
                Tujuan Pembelajaran (TP) Belum Dikonfigurasi
              </h3>
              <p className="text-xs text-amber-800 mt-0.5">
                Mata pelajaran ini belum memiliki Tujuan Pembelajaran. Input TP terlebih dahulu agar kolom asesmen nilai formatif & sumatif aktif.
              </p>
            </div>
          </div>
          <Link to={`/learning-objectives?subjectId=${selectedSubjectId}${currentRombel?.tingkat ? `&tingkat=${currentRombel.tingkat}` : ''}`}>
            <M3Button variant="filled" size="sm" icon={<Target className="w-3.5 h-3.5" />}>
              Input CP & TP Sekarang
            </M3Button>
          </Link>
        </div>
      )}

      {/* KPI Stats Bar */}
      {tps.length > 0 && (
        <div className="grid grid-cols-2 sm:grid-cols-4 gap-3">
          <M3Card variant="elevated" className="p-4 flex items-center gap-3">
            <div className="w-9 h-9 rounded-xl bg-blue-100 flex items-center justify-center text-blue-800 shrink-0">
              <Users className="w-4 h-4" />
            </div>
            <div>
              <p className="text-[10px] text-m3-on-surface-variant font-medium">Siswa Dinilai</p>
              <p className="text-sm font-black text-m3-on-surface">
                {classStats.completedCount} / {studentsGrades.length}
              </p>
            </div>
          </M3Card>

          <M3Card variant="elevated" className="p-4 flex items-center gap-3">
            <div className="w-9 h-9 rounded-xl bg-emerald-100 flex items-center justify-center text-emerald-800 shrink-0">
              <TrendingUp className="w-4 h-4" />
            </div>
            <div>
              <p className="text-[10px] text-m3-on-surface-variant font-medium">Rata-rata Kelas</p>
              <p className="text-sm font-black text-emerald-700">
                {classStats.avg > 0 ? classStats.avg : '-'}
              </p>
            </div>
          </M3Card>

          <M3Card variant="elevated" className="p-4 flex items-center gap-3">
            <div className="w-9 h-9 rounded-xl bg-m3-primary-container flex items-center justify-center text-m3-primary shrink-0">
              <Award className="w-4 h-4" />
            </div>
            <div>
              <p className="text-[10px] text-m3-on-surface-variant font-medium">Nilai Tertinggi</p>
              <p className="text-sm font-black text-m3-primary">
                {classStats.max > 0 ? classStats.max : '-'}
              </p>
            </div>
          </M3Card>

          <M3Card variant="elevated" className="p-4 flex items-center gap-3">
            <div className="w-9 h-9 rounded-xl bg-amber-100 flex items-center justify-center text-amber-800 shrink-0">
              <BookOpen className="w-4 h-4" />
            </div>
            <div>
              <p className="text-[10px] text-m3-on-surface-variant font-medium">Jumlah TP</p>
              <p className="text-sm font-black text-m3-on-surface">{tps.length} TP</p>
            </div>
          </M3Card>
        </div>
      )}

      {/* Main Grade Input Table */}
      <M3Card variant="elevated" className="overflow-hidden p-0">
        <div className="overflow-x-auto">
          <table className="w-full text-left text-xs border-collapse min-w-[720px]">
            <thead>
              <tr className="bg-m3-surface-container/60 border-b border-m3-outline-variant/30 text-m3-on-surface font-bold">
                <th className="py-3.5 px-3 w-12 text-center">No</th>
                <th className="py-3.5 px-4 min-w-[200px]">Nama Peserta Didik</th>
                {tps.map((tp) => {
                  const allChecked =
                    filteredStudents.length > 0 &&
                    filteredStudents.every((s) => (s.tp_scores[tp.id] || 0) >= 1);
                  return (
                    <TpHeaderCell
                      key={tp.id}
                      tp={tp}
                      allChecked={allChecked}
                      onToggleAll={handleToggleAllForTp}
                    />
                  );
                })}
                <th className="py-3 px-2 w-32 text-center border-l border-m3-outline-variant/30 select-none">
                  <div className="flex flex-col items-center justify-center gap-1.5">
                    <span className="font-bold text-xs">Nilai Akhir (NA)</span>
                    <button
                      type="button"
                      onClick={() => setIsBulkOpen(true)}
                      disabled={filteredStudents.length === 0}
                      className="text-[10px] px-2 py-0.5 rounded-full font-bold bg-m3-surface text-m3-primary border border-m3-outline-variant/50 hover:bg-m3-surface-container transition-all cursor-pointer"
                      title="Isi nilai akhir serentak untuk siswa"
                    >
                      Isi Massal
                    </button>
                  </div>
                </th>
                <th className="py-3.5 px-4 min-w-[320px] border-l border-m3-outline-variant/30">
                  Deskripsi Capaian Kompetensi (Kurikulum Merdeka)
                </th>
              </tr>
            </thead>
            <tbody className="divide-y divide-m3-outline-variant/20 bg-m3-surface">
              {loading ? (
                <tr>
                  <td colSpan={4 + tps.length} className="py-12 text-center text-m3-on-surface-variant font-semibold">
                    <div className="flex items-center justify-center gap-2">
                      <RefreshCw className="w-4 h-4 animate-spin text-m3-primary" />
                      <span>Memuat data penilaian rombel...</span>
                    </div>
                  </td>
                </tr>
              ) : filteredStudents.length === 0 ? (
                <tr>
                  <td colSpan={4 + tps.length} className="py-10 text-center text-m3-on-surface-variant font-medium">
                    {availableRombels.length === 0
                      ? 'Belum ada kelas yang diampu. Silakan hubungi admin kurikulum.'
                      : 'Tidak ada siswa ditemukan di rombel ini.'}
                  </td>
                </tr>
              ) : (
                filteredStudents.map((st, idx) => (
                  <GradeStudentRow
                    key={st.student_id}
                    index={idx}
                    student={st}
                    tps={tps}
                    onToggleTp={handleToggleTp}
                    onToggleAllForStudent={handleToggleAllForStudent}
                    onNilaiAkhirChange={handleNilaiAkhirChange}
                    onDescriptionChange={handleDescriptionChange}
                  />
                ))
              )}
            </tbody>
          </table>
        </div>
      </M3Card>

      {/* Dialog Isi Nilai Akhir Massal */}
      <M3Dialog
        isOpen={isBulkOpen}
        onClose={() => setIsBulkOpen(false)}
        title="Isi Nilai Akhir Massal"
        icon={<SlidersHorizontal className="w-5 h-5 text-m3-primary" />}
        maxWidth="max-w-md"
      >
        <form onSubmit={handleApplyBulkScore} className="space-y-4">
          <div className="p-3.5 rounded-2xl bg-m3-surface-container border border-m3-outline-variant/30 text-xs text-m3-on-surface-variant leading-relaxed">
            Isi angka Nilai Akhir (0–100) serentak untuk rombel ini. Anda tetap dapat mengedit nilai siswa secara individual setelahnya.
          </div>

          <div>
            <label className="block text-xs font-bold text-m3-on-surface mb-1.5">
              Nilai Akhir (0–100)
            </label>
            <input
              type="number"
              min="0"
              max="100"
              required
              autoFocus
              value={bulkScore}
              onChange={(e) => setBulkScore(e.target.value)}
              placeholder="Contoh: 85"
              className="w-full px-3.5 py-2.5 rounded-xl border border-m3-outline bg-m3-surface text-m3-on-surface text-sm font-bold focus:outline-none focus:border-m3-primary min-h-[44px]"
            />
            {/* Quick Presets */}
            <div className="flex items-center gap-1.5 mt-2 flex-wrap">
              <span className="text-[11px] text-m3-on-surface-variant mr-1">Nilai Cepat:</span>
              {['75', '80', '85', '90'].map((preset) => (
                <button
                  key={preset}
                  type="button"
                  onClick={() => setBulkScore(preset)}
                  className={`text-xs px-2.5 py-1 rounded-full font-bold transition-all border cursor-pointer ${
                    bulkScore === preset
                      ? 'bg-m3-primary text-m3-on-primary border-m3-primary shadow-xs'
                      : 'bg-m3-surface text-m3-on-surface-variant border-m3-outline-variant hover:bg-m3-surface-container'
                  }`}
                >
                  {preset}
                </button>
              ))}
            </div>
          </div>

          <div className="space-y-2 pt-2 border-t border-m3-outline-variant/30">
            <label className="block text-xs font-bold text-m3-on-surface">
              Target Pengisian
            </label>
            <div className="space-y-2">
              <label className="flex items-center gap-2.5 p-2.5 rounded-xl border border-m3-outline-variant/40 hover:bg-m3-surface-container/50 cursor-pointer text-xs">
                <input
                  type="radio"
                  name="bulkTarget"
                  value="all"
                  checked={bulkTarget === 'all'}
                  onChange={() => setBulkTarget('all')}
                  className="accent-m3-primary"
                />
                <div>
                  <span className="font-bold text-m3-on-surface block">
                    Semua Siswa ({studentsGrades.length} siswa)
                  </span>
                  <span className="text-[10px] text-m3-on-surface-variant">
                    Mengisi dan menimpa nilai seluruh siswa di kelas ini
                  </span>
                </div>
              </label>

              <label className="flex items-center gap-2.5 p-2.5 rounded-xl border border-m3-outline-variant/40 hover:bg-m3-surface-container/50 cursor-pointer text-xs">
                <input
                  type="radio"
                  name="bulkTarget"
                  value="empty"
                  checked={bulkTarget === 'empty'}
                  onChange={() => setBulkTarget('empty')}
                  className="accent-m3-primary"
                />
                <div>
                  <span className="font-bold text-m3-on-surface block">
                    Hanya Siswa yang Masih Kosong ({emptyGradeCount} siswa)
                  </span>
                  <span className="text-[10px] text-m3-on-surface-variant">
                    Hanya mengisi siswa yang nilai akhirnya masih 0
                  </span>
                </div>
              </label>
            </div>
          </div>

          <div className="pt-4 border-t border-m3-outline-variant/30 flex items-center justify-end gap-2">
            <M3Button variant="text" type="button" onClick={() => setIsBulkOpen(false)}>
              Batal
            </M3Button>
            <M3Button variant="filled" type="submit">
              Terapkan Nilai
            </M3Button>
          </div>
        </form>
      </M3Dialog>
    </div>
  );
};
