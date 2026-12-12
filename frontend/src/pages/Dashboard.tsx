import React, { useState, useEffect, useCallback, useMemo } from 'react';
import { useAuth } from '../context/AuthContext';
import { Link, useNavigate } from 'react-router-dom';
import {
  Users,
  Award,
  Layers,
  Database,
  Calendar,
  BookOpen,
  GraduationCap,
  BarChart3,
  AlertCircle,
  CheckCircle2,
  Clock,
  ClipboardList,
  FileSpreadsheet,
  Printer,
  Target,
  Trophy,
} from 'lucide-react';
import { masterService } from '../services/master.service';
import { reportService } from '../services/report.service';
import { DashboardStats, TeachingAssignment, GradeProgressItem } from '../types';
import { M3Card, M3Button } from '../components/m3';
import { Skeleton } from '../components/common/Skeleton';
import { PaginationBar } from '../components/common/PaginationBar';
import { GreetingCard, GreetingCardButton } from '../components/common/GreetingCard';
import { getSemesterEventMeta } from '../utils/semester';

type ProgressFilter = 'all' | 'incomplete' | 'complete';

interface ProgressSummary {
  completeCount: number;
  incompleteCount: number;
  filtered: GradeProgressItem[];
}

function summarizeProgress(items: GradeProgressItem[], filter: ProgressFilter): ProgressSummary {
  let completeCount = 0;
  let incompleteCount = 0;
  const filtered: GradeProgressItem[] = [];

  for (const item of items) {
    if (item.is_complete) {
      completeCount += 1;
    } else {
      incompleteCount += 1;
    }

    if (
      filter === 'all' ||
      (filter === 'complete' && item.is_complete) ||
      (filter === 'incomplete' && !item.is_complete)
    ) {
      filtered.push(item);
    }
  }

  return { completeCount, incompleteCount, filtered };
}

interface ProgressFilterPillsProps {
  value: ProgressFilter;
  totalCount: number;
  incompleteCount: number;
  completeCount: number;
  onChange: (next: ProgressFilter) => void;
  ariaLabel: string;
}

const ProgressFilterPills: React.FC<ProgressFilterPillsProps> = ({
  value,
  totalCount,
  incompleteCount,
  completeCount,
  onChange,
  ariaLabel,
}) => {
  const options: { key: ProgressFilter; label: string }[] = [
    { key: 'all', label: `Semua (${totalCount})` },
    { key: 'incomplete', label: `Belum Selesai (${incompleteCount})` },
    { key: 'complete', label: `Lengkap (${completeCount})` },
  ];

  return (
    <div
      role="group"
      aria-label={ariaLabel}
      className="inline-flex flex-wrap items-center gap-1 p-1 rounded-2xl sm:rounded-full bg-m3-surface-container border border-m3-outline-variant/40"
    >
      {options.map((opt) => {
        const active = value === opt.key;
        return (
          <button
            key={opt.key}
            type="button"
            aria-pressed={active}
            onClick={() => onChange(opt.key)}
            className={`px-3.5 py-2 sm:py-1.5 min-h-[44px] sm:min-h-[34px] rounded-xl sm:rounded-full text-xs sm:text-[11px] font-semibold transition-colors cursor-pointer focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-m3-primary focus-visible:ring-offset-1 ${
              active
                ? 'bg-m3-primary text-m3-on-primary'
                : 'text-m3-on-surface-variant hover:text-m3-on-surface hover:bg-m3-surface'
            }`}
          >
            {opt.label}
          </button>
        );
      })}
    </div>
  );
};

export const Dashboard: React.FC = () => {
  const { user, activeSemester, syncActiveSemester } = useAuth();
  const navigate = useNavigate();
  const currentUserId = user?.id || '';
  const isAdmin = user?.role === 'admin';
  const isGuru = user?.role === 'guru';
  const isWaliKelas = Boolean(
    !isAdmin &&
      (user?.wali_kelas_rombel ||
        (user?.wali_kelas_rombels && user.wali_kelas_rombels.length > 0))
  );

  const waliRombels = useMemo(() => {
    if (user?.wali_kelas_rombels && user.wali_kelas_rombels.length > 0) {
      return user.wali_kelas_rombels;
    }
    return user?.wali_kelas_rombel ? [user.wali_kelas_rombel] : [];
  }, [user]);

  const waliRombelIdSet = useMemo(
    () => new Set(waliRombels.map((r) => r.id)),
    [waliRombels]
  );

  const [stats, setStats] = useState<DashboardStats | null>(null);
  const [myAssignments, setMyAssignments] = useState<TeachingAssignment[]>([]);
  const [adminProgressList, setAdminProgressList] = useState<GradeProgressItem[]>([]);
  const [myProgressList, setMyProgressList] = useState<GradeProgressItem[]>([]);
  const [waliProgressList, setWaliProgressList] = useState<GradeProgressItem[]>([]);
  const [progressError, setProgressError] = useState<string | null>(null);

  // Admin filter & pagination state
  const [adminFilter, setAdminFilter] = useState<ProgressFilter>('all');
  const [adminPage, setAdminPage] = useState(1);
  const [adminPageSize, setAdminPageSize] = useState(12);

  // Teacher personal subject filter & pagination state
  const [myFilter, setMyFilter] = useState<ProgressFilter>('all');
  const [myPage, setMyPage] = useState(1);
  const [myPageSize, setMyPageSize] = useState(12);

  // Wali kelas homeroom filter, rombel selector & pagination state
  const [waliFilter, setWaliFilter] = useState<ProgressFilter>('all');
  const [selectedWaliRombelId, setSelectedWaliRombelId] = useState<string>('all');
  const [waliPage, setWaliPage] = useState(1);
  const [waliPageSize, setWaliPageSize] = useState(15);

  const [isLoading, setIsLoading] = useState(true);
  const [error, setError] = useState<string | null>(null);
  const [reloadNonce, setReloadNonce] = useState(0);

  const handleReload = useCallback(() => {
    setIsLoading(true);
    setError(null);
    setProgressError(null);
    setReloadNonce((n) => n + 1);
  }, []);

  const jamByAssignmentKey = useMemo(() => {
    const map = new Map<string, number>();
    for (const a of myAssignments) {
      map.set(`${a.rombel_id}_${a.subject_id}`, a.jam_per_minggu);
    }
    return map;
  }, [myAssignments]);

  const myAssignmentKeySet = useMemo(() => {
    const set = new Set<string>();
    for (const item of myProgressList) {
      set.add(`${item.rombel_id}_${item.subject_id}`);
    }
    for (const a of myAssignments) {
      set.add(`${a.rombel_id}_${a.subject_id}`);
    }
    return set;
  }, [myProgressList, myAssignments]);

  useEffect(() => {
    let cancelled = false;

    const load = async () => {
      try {
        const [statsRes, assignRes] = await Promise.all([
          masterService.getDashboardStats(),
          isGuru ? masterService.getMyTeachingAssignments() : Promise.resolve(null),
        ]);
        if (cancelled) return;

        setStats(statsRes.stats);
        if (statsRes.stats?.active_semester) {
          syncActiveSemester(statsRes.stats.active_semester);
        }

        const assignments = assignRes?.assignments || [];
        if (assignRes) {
          setMyAssignments(assignments);
        }

        try {
          const progRes = await reportService.getGradeProgress();
          if (cancelled) return;
          const allItems = progRes.progress || [];

          if (isAdmin) {
            setAdminProgressList(allItems);
            setMyProgressList([]);
            setWaliProgressList([]);
          } else {
            // Prefer server-scoped slices and fall back to client-side identity matching.
            const assignedKeys = new Set(
              assignments.map((a) => `${a.rombel_id}_${a.subject_id}`)
            );
            const resolvedMy = Array.isArray(progRes.my_progress)
              ? progRes.my_progress
              : allItems.filter(
                  (item) =>
                    (currentUserId !== '' && item.guru_ids?.includes(currentUserId)) ||
                    assignedKeys.has(`${item.rombel_id}_${item.subject_id}`)
                );
            const resolvedWali = isWaliKelas
              ? Array.isArray(progRes.wali_progress)
                ? progRes.wali_progress
                : allItems.filter((item) => waliRombelIdSet.has(item.rombel_id))
              : [];

            setMyProgressList(resolvedMy);
            setWaliProgressList(resolvedWali);
            setAdminProgressList([]);
          }
          setProgressError(null);
        } catch (progErr: unknown) {
          if (cancelled) return;
          console.error(progErr);
          setProgressError(
            'Gagal memuat progres pengisian nilai mapel. Silakan muat ulang untuk melihat status terbaru.'
          );
          setAdminProgressList([]);
          setMyProgressList([]);
          setWaliProgressList([]);
        }
      } catch (err: unknown) {
        if (cancelled) return;
        console.error(err);
        setError('Gagal memuat data dashboard. Silakan periksa koneksi atau coba lagi.');
      } finally {
        if (!cancelled) {
          setIsLoading(false);
        }
      }
    };

    load();
    return () => {
      cancelled = true;
    };
  }, [isAdmin, isGuru, isWaliKelas, syncActiveSemester, currentUserId, waliRombelIdSet, reloadNonce]);

  const effectiveWaliRombelId =
    selectedWaliRombelId === 'all' || waliRombelIdSet.has(selectedWaliRombelId)
      ? selectedWaliRombelId
      : 'all';

  // Admin summaries & pagination
  const adminSummary = useMemo(
    () => summarizeProgress(adminProgressList, adminFilter),
    [adminProgressList, adminFilter]
  );
  const adminTotalPages =
    adminPageSize > 0
      ? Math.max(1, Math.ceil(adminSummary.filtered.length / adminPageSize))
      : 1;
  const safeAdminPage = Math.min(Math.max(adminPage, 1), adminTotalPages);
  const paginatedAdminProgress = useMemo(() => {
    if (adminPageSize <= 0) return adminSummary.filtered;
    const start = (safeAdminPage - 1) * adminPageSize;
    return adminSummary.filtered.slice(start, start + adminPageSize);
  }, [adminSummary.filtered, safeAdminPage, adminPageSize]);

  // Teacher personal subject summaries & pagination
  const mySummary = useMemo(
    () => summarizeProgress(myProgressList, myFilter),
    [myProgressList, myFilter]
  );
  const myTotalPages =
    myPageSize > 0 ? Math.max(1, Math.ceil(mySummary.filtered.length / myPageSize)) : 1;
  const safeMyPage = Math.min(Math.max(myPage, 1), myTotalPages);
  const paginatedMyProgress = useMemo(() => {
    if (myPageSize <= 0) return mySummary.filtered;
    const start = (safeMyPage - 1) * myPageSize;
    return mySummary.filtered.slice(start, start + myPageSize);
  }, [mySummary.filtered, safeMyPage, myPageSize]);

  // Wali kelas homeroom summaries & pagination
  const waliRombelScopedList = useMemo(() => {
    if (effectiveWaliRombelId === 'all') return waliProgressList;
    return waliProgressList.filter((item) => item.rombel_id === effectiveWaliRombelId);
  }, [waliProgressList, effectiveWaliRombelId]);

  const waliOverallSummary = useMemo(
    () => summarizeProgress(waliProgressList, 'all'),
    [waliProgressList]
  );

  const waliScopedSummary = useMemo(
    () => summarizeProgress(waliRombelScopedList, waliFilter),
    [waliRombelScopedList, waliFilter]
  );

  const waliReadinessPercent =
    waliRombelScopedList.length > 0
      ? Math.round((waliScopedSummary.completeCount / waliRombelScopedList.length) * 100)
      : 0;

  const waliTotalPages =
    waliPageSize > 0
      ? Math.max(1, Math.ceil(waliScopedSummary.filtered.length / waliPageSize))
      : 1;
  const safeWaliPage = Math.min(Math.max(waliPage, 1), waliTotalPages);
  const paginatedWaliProgress = useMemo(() => {
    if (waliPageSize <= 0) return waliScopedSummary.filtered;
    const start = (safeWaliPage - 1) * waliPageSize;
    return waliScopedSummary.filtered.slice(start, start + waliPageSize);
  }, [waliScopedSummary.filtered, safeWaliPage, waliPageSize]);

  const waliRombelNames = useMemo(
    () => waliRombels.map((r) => r.name).filter(Boolean).join(' & '),
    [waliRombels]
  );

  const waliTotalStudents = useMemo(
    () => waliRombels.reduce((sum, r) => sum + (r.student_count || 0), 0),
    [waliRombels]
  );

  const myOverallPercent =
    myProgressList.length > 0
      ? Math.round((mySummary.completeCount / myProgressList.length) * 100)
      : 0;

  const myAssignmentDisplayCount =
    myProgressList.length > 0
      ? myProgressList.length
      : myAssignments.length || stats?.my_assignments || 0;

  const buildGradeInputLink = (rombelId: string, subjectId: string) =>
    `/grades/input?rombel_id=${encodeURIComponent(rombelId)}&subject_id=${encodeURIComponent(subjectId)}`;

  if (isLoading) {
    return (
      <div className="space-y-6" role="status" aria-live="polite">
        <p className="text-xs font-semibold text-m3-on-surface-variant">
          Memuat data dashboard...
        </p>
        <div className="space-y-6 animate-pulse">
          <Skeleton className="h-44 w-full rounded-[28px]" />
          <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-4">
            <Skeleton className="h-28 rounded-2xl" />
            <Skeleton className="h-28 rounded-2xl" />
            <Skeleton className="h-28 rounded-2xl" />
            <Skeleton className="h-28 rounded-2xl" />
          </div>
          <Skeleton className="h-64 rounded-2xl" />
        </div>
      </div>
    );
  }

  if (error) {
    return (
      <M3Card variant="outlined" className="p-6 sm:p-8 text-center space-y-4">
        <div className="w-12 h-12 rounded-full bg-m3-error-container text-m3-on-error-container flex items-center justify-center mx-auto">
          <AlertCircle className="w-6 h-6" aria-hidden="true" />
        </div>
        <div>
          <h2 className="text-base font-bold text-m3-on-surface">Gagal Memuat Dashboard</h2>
          <p className="text-xs text-m3-on-surface-variant mt-1">{error}</p>
        </div>
        <M3Button variant="tonal" onClick={handleReload}>
          Muat Ulang Dashboard
        </M3Button>
      </M3Card>
    );
  }

  const currentSemester = stats?.active_semester || activeSemester;
  const semMeta = getSemesterEventMeta(currentSemester);

  return (
    <div className="space-y-6">
      <GreetingCard
        badge={
          semMeta.hasSemester
            ? `Event Aktif: ${semMeta.eventName} • ${semMeta.semesterLabel} TA ${semMeta.tahunAjaran}`
            : 'Periode Semester Belum Diaktifkan'
        }
        title={`Selamat Datang, ${user?.name || 'Bapak/Ibu Guru'}!`}
        description={
          isAdmin
            ? `Kelola data akademik, sinkronisasi Dapodik, dan pantau pengisian nilai ${semMeta.eventName} Kurikulum Merdeka.`
            : isWaliKelas
            ? `Periode aktif saat ini: ${semMeta.eventTitle}. Pantau progres mapel yang Anda ampu sekaligus kelengkapan nilai semua mapel kelas perwalian${waliRombelNames ? ` ${waliRombelNames}` : ' Anda'}.`
            : `Periode aktif saat ini: ${semMeta.eventTitle}. Dashboard ini hanya menampilkan progres pengisian nilai untuk mata pelajaran yang Anda ampu.`
        }
        actions={
          isAdmin ? (
            <GreetingCardButton
              type="button"
              variant="primary"
              icon={<Database className="w-4 h-4" />}
              onClick={() => navigate('/settings/dapodik')}
              className="focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-white focus-visible:ring-offset-2 focus-visible:ring-offset-m3-primary"
            >
              Sinkronisasi Dapodik
            </GreetingCardButton>
          ) : isWaliKelas ? (
            <>
              <GreetingCardButton
                type="button"
                variant="primary"
                icon={<Award className="w-4 h-4" />}
                onClick={() => navigate('/grades/input')}
                className="focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-white focus-visible:ring-offset-2 focus-visible:ring-offset-m3-primary"
              >
                Mulai Input Nilai
              </GreetingCardButton>
              <GreetingCardButton
                type="button"
                variant="secondary"
                icon={<Printer className="w-4 h-4" />}
                onClick={() => navigate('/reports')}
                className="focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-white focus-visible:ring-offset-2 focus-visible:ring-offset-m3-primary"
              >
                Cetak Rapor Kelas
              </GreetingCardButton>
            </>
          ) : (
            <GreetingCardButton
              type="button"
              variant="primary"
              icon={<Award className="w-4 h-4" />}
              onClick={() => navigate('/grades/input')}
              className="focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-white focus-visible:ring-offset-2 focus-visible:ring-offset-m3-primary"
            >
              Mulai Input Nilai
            </GreetingCardButton>
          )
        }
      />

      {/* Role-specific KPI Summary Strip */}
      <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-3.5 sm:gap-4">
        {isAdmin ? (
          <>
            <M3Card variant="elevated" className="p-4 sm:p-5">
              <div className="flex items-center justify-between">
                <span className="text-xs font-semibold text-m3-on-surface-variant">
                  Total Guru (GTK)
                </span>
                <div className="w-9 h-9 rounded-xl bg-m3-primary-container text-m3-on-primary-container flex items-center justify-center">
                  <GraduationCap className="w-4 h-4" aria-hidden="true" />
                </div>
              </div>
              <div className="mt-3">
                <p className="text-2xl font-black text-m3-on-surface">
                  {stats?.total_teachers || 0}
                </p>
                <p className="text-[11px] text-m3-on-surface-variant mt-0.5">
                  Akun Guru Terdaftar
                </p>
              </div>
            </M3Card>

            <M3Card variant="elevated" className="p-4 sm:p-5">
              <div className="flex items-center justify-between">
                <span className="text-xs font-semibold text-m3-on-surface-variant">
                  Total Peserta Didik
                </span>
                <div className="w-9 h-9 rounded-xl bg-m3-secondary-container text-m3-on-secondary-container flex items-center justify-center">
                  <Users className="w-4 h-4" aria-hidden="true" />
                </div>
              </div>
              <div className="mt-3">
                <p className="text-2xl font-black text-m3-on-surface">
                  {stats?.total_students || 0}
                </p>
                <p className="text-[11px] text-m3-on-surface-variant mt-0.5">
                  Siswa Aktif Sekolah
                </p>
              </div>
            </M3Card>

            <M3Card variant="elevated" className="p-4 sm:p-5">
              <div className="flex items-center justify-between">
                <span className="text-xs font-semibold text-m3-on-surface-variant">
                  Rombongan Belajar
                </span>
                <div className="w-9 h-9 rounded-xl bg-m3-tertiary-container text-m3-on-tertiary-container flex items-center justify-center">
                  <Layers className="w-4 h-4" aria-hidden="true" />
                </div>
              </div>
              <div className="mt-3">
                <p className="text-2xl font-black text-m3-on-surface">
                  {stats?.total_rombels || 0}
                </p>
                <p className="text-[11px] text-m3-on-surface-variant mt-0.5">
                  Rombel Terdaftar
                </p>
              </div>
            </M3Card>

            <M3Card variant="elevated" className="p-4 sm:p-5">
              <div className="flex items-center justify-between">
                <span className="text-xs font-semibold text-m3-on-surface-variant">
                  Mata Pelajaran
                </span>
                <div className="w-9 h-9 rounded-xl bg-m3-primary-container text-m3-on-primary-container flex items-center justify-center">
                  <BookOpen className="w-4 h-4" aria-hidden="true" />
                </div>
              </div>
              <div className="mt-3">
                <p className="text-2xl font-black text-m3-on-surface">
                  {stats?.total_subjects || 0}
                </p>
                <p className="text-[11px] text-m3-on-surface-variant mt-0.5">
                  Muatan Kurikulum
                </p>
              </div>
            </M3Card>
          </>
        ) : isWaliKelas ? (
          <>
            <M3Card variant="elevated" className="p-4 sm:p-5">
              <div className="flex items-center justify-between">
                <span className="text-xs font-semibold text-m3-on-surface-variant">
                  Mapel Diampu
                </span>
                <div className="w-9 h-9 rounded-xl bg-m3-primary-container text-m3-on-primary-container flex items-center justify-center">
                  <BookOpen className="w-4 h-4" aria-hidden="true" />
                </div>
              </div>
              <div className="mt-3">
                <p className="text-2xl font-black text-m3-on-surface">
                  {myAssignmentDisplayCount}
                </p>
                <p className="text-[11px] text-m3-on-surface-variant mt-0.5">
                  {myProgressList.length > 0
                    ? `${mySummary.completeCount} dari ${myProgressList.length} mapel lengkap`
                    : 'Penugasan mengajar aktif'}
                </p>
              </div>
            </M3Card>

            <M3Card variant="elevated" className="p-4 sm:p-5">
              <div className="flex items-center justify-between">
                <span className="text-xs font-semibold text-m3-on-surface-variant">
                  Jumlah Siswa Diajar
                </span>
                <div className="w-9 h-9 rounded-xl bg-m3-secondary-container text-m3-on-secondary-container flex items-center justify-center">
                  <Users className="w-4 h-4" aria-hidden="true" />
                </div>
              </div>
              <div className="mt-3">
                <p className="text-2xl font-black text-m3-on-surface">
                  {stats?.my_student_reach || 0}
                </p>
                <p className="text-[11px] text-m3-on-surface-variant mt-0.5">
                  Siswa dalam penugasan Anda
                </p>
              </div>
            </M3Card>

            <M3Card variant="elevated" className="p-4 sm:p-5">
              <div className="flex items-center justify-between">
                <span className="text-xs font-semibold text-m3-on-surface-variant">
                  {waliRombels.length > 1 ? 'Rombel Perwalian' : 'Kelas Perwalian'}
                </span>
                <div className="w-9 h-9 rounded-xl bg-m3-tertiary-container text-m3-on-tertiary-container flex items-center justify-center">
                  <Layers className="w-4 h-4" aria-hidden="true" />
                </div>
              </div>
              <div className="mt-3">
                <p className="text-2xl font-black text-m3-on-surface truncate" title={waliRombelNames}>
                  {waliRombels.length > 1
                    ? `${waliRombels.length} Kelas`
                    : waliRombels[0]?.name || '-'}
                </p>
                <p
                  className="text-[11px] text-m3-on-surface-variant mt-0.5 truncate"
                  title={waliRombelNames}
                >
                  {waliRombels.length > 1
                    ? waliRombelNames
                    : waliTotalStudents > 0
                    ? `${waliTotalStudents} peserta didik`
                    : 'Kelas perwalian Anda'}
                </p>
              </div>
            </M3Card>

            <M3Card variant="elevated" className="p-4 sm:p-5">
              <div className="flex items-center justify-between">
                <span className="text-xs font-semibold text-m3-on-surface-variant">
                  Progres Mapel Perwalian
                </span>
                <div className="w-9 h-9 rounded-xl bg-m3-primary-container text-m3-on-primary-container flex items-center justify-center">
                  <ClipboardList className="w-4 h-4" aria-hidden="true" />
                </div>
              </div>
              <div className="mt-3">
                <p className="text-2xl font-black text-m3-on-surface">
                  {waliOverallSummary.completeCount} / {waliProgressList.length}
                </p>
                <p className="text-[11px] text-m3-on-surface-variant mt-0.5">
                  {waliProgressList.length === 0
                    ? 'Belum ada mapel kelas aktif'
                    : waliOverallSummary.incompleteCount === 0
                    ? 'Semua mapel kelas sudah lengkap'
                    : `${waliOverallSummary.incompleteCount} mapel kelas belum selesai`}
                </p>
              </div>
            </M3Card>
          </>
        ) : (
          <>
            <M3Card variant="elevated" className="p-4 sm:p-5">
              <div className="flex items-center justify-between">
                <span className="text-xs font-semibold text-m3-on-surface-variant">
                  Mapel Diampu
                </span>
                <div className="w-9 h-9 rounded-xl bg-m3-primary-container text-m3-on-primary-container flex items-center justify-center">
                  <GraduationCap className="w-4 h-4" aria-hidden="true" />
                </div>
              </div>
              <div className="mt-3">
                <p className="text-2xl font-black text-m3-on-surface">
                  {myAssignmentDisplayCount}
                </p>
                <p className="text-[11px] text-m3-on-surface-variant mt-0.5">
                  Penugasan mengajar aktif
                </p>
              </div>
            </M3Card>

            <M3Card variant="elevated" className="p-4 sm:p-5">
              <div className="flex items-center justify-between">
                <span className="text-xs font-semibold text-m3-on-surface-variant">
                  Jumlah Siswa Diajar
                </span>
                <div className="w-9 h-9 rounded-xl bg-m3-secondary-container text-m3-on-secondary-container flex items-center justify-center">
                  <Users className="w-4 h-4" aria-hidden="true" />
                </div>
              </div>
              <div className="mt-3">
                <p className="text-2xl font-black text-m3-on-surface">
                  {stats?.my_student_reach || 0}
                </p>
                <p className="text-[11px] text-m3-on-surface-variant mt-0.5">
                  Siswa dalam penugasan Anda
                </p>
              </div>
            </M3Card>

            <M3Card variant="elevated" className="p-4 sm:p-5">
              <div className="flex items-center justify-between">
                <span className="text-xs font-semibold text-m3-on-surface-variant">
                  Nilai Lengkap
                </span>
                <div className="w-9 h-9 rounded-xl bg-emerald-100 text-emerald-800 flex items-center justify-center">
                  <CheckCircle2 className="w-4 h-4" aria-hidden="true" />
                </div>
              </div>
              <div className="mt-3">
                <p className="text-2xl font-black text-m3-on-surface">
                  {mySummary.completeCount} / {myProgressList.length}
                </p>
                <p className="text-[11px] text-m3-on-surface-variant mt-0.5">
                  {myProgressList.length > 0
                    ? `${myOverallPercent}% dari mapel Anda selesai`
                    : 'Belum ada penugasan aktif'}
                </p>
              </div>
            </M3Card>

            <M3Card variant="elevated" className="p-4 sm:p-5">
              <div className="flex items-center justify-between">
                <span className="text-xs font-semibold text-m3-on-surface-variant">
                  Perlu Dilengkapi
                </span>
                <div className="w-9 h-9 rounded-xl bg-amber-100 text-amber-800 flex items-center justify-center">
                  <Clock className="w-4 h-4" aria-hidden="true" />
                </div>
              </div>
              <div className="mt-3">
                <p className="text-2xl font-black text-m3-on-surface">
                  {mySummary.incompleteCount}
                </p>
                <p className="text-[11px] text-m3-on-surface-variant mt-0.5">
                  {myProgressList.length > 0 && mySummary.incompleteCount === 0
                    ? 'Semua nilai mapel Anda tuntas'
                    : 'Mapel menunggu kelengkapan nilai'}
                </p>
              </div>
            </M3Card>
          </>
        )}
      </div>

      {/* Inline progress fetch error state so failures are never masked as empty */}
      {progressError && (
        <M3Card
          variant="outlined"
          className="p-4 sm:p-5 border-m3-error/40 bg-m3-error-container/30 flex flex-col sm:flex-row sm:items-center justify-between gap-3"
        >
          <div className="flex items-start gap-3">
            <AlertCircle
              className="w-5 h-5 text-m3-error shrink-0 mt-0.5"
              aria-hidden="true"
            />
            <div>
              <p className="text-xs font-bold text-m3-on-surface">
                Data Monitoring Progres Belum Termuat
              </p>
              <p className="text-xs text-m3-on-surface-variant mt-0.5">{progressError}</p>
            </div>
          </div>
          <M3Button variant="tonal" size="sm" onClick={handleReload}>
            Coba Muat Ulang
          </M3Button>
        </M3Card>
      )}

      {/* Teacher & Wali Kelas Section 1: Personal Teaching Progress (Actionable Cards) */}
      {!isAdmin && !progressError && (
        <M3Card variant="outlined" className="p-4 sm:p-6 space-y-4">
          <div className="flex flex-col lg:flex-row lg:items-center justify-between gap-3 pb-4 border-b border-m3-outline-variant/25">
            <div className="space-y-1">
              <div className="flex items-center gap-2">
                <Award className="w-5 h-5 text-m3-primary shrink-0" aria-hidden="true" />
                <h2 className="text-sm sm:text-base font-bold text-m3-on-surface">
                  Monitoring Pengisian Nilai Mapel Anda ({myProgressList.length})
                </h2>
              </div>
              <p className="text-xs text-m3-on-surface-variant">
                Hanya menampilkan mata pelajaran yang Anda ampu pada semester aktif agar fokus pengisian nilai terjaga.
              </p>
            </div>

            {myProgressList.length > 0 && (
              <ProgressFilterPills
                value={myFilter}
                totalCount={myProgressList.length}
                incompleteCount={mySummary.incompleteCount}
                completeCount={mySummary.completeCount}
                onChange={(next) => {
                  setMyFilter(next);
                  setMyPage(1);
                }}
                ariaLabel="Filter status pengisian nilai mapel Anda"
              />
            )}
          </div>

          {myProgressList.length === 0 ? (
            <div className="p-6 sm:p-8 rounded-2xl bg-m3-surface-container/60 text-center space-y-2">
              <p className="text-sm font-bold text-m3-on-surface">
                {myAssignments.length > 0
                  ? 'Rombel pada penugasan Anda belum memiliki peserta didik aktif'
                  : 'Belum ada penugasan mengajar terdaftar pada semester ini'}
              </p>
              <p className="text-xs text-m3-on-surface-variant max-w-lg mx-auto leading-relaxed">
                {myAssignments.length > 0
                  ? 'Penugasan mengajar Anda sudah tercatat, tetapi daftar siswa aktif pada rombel terkait masih kosong. Hubungi operator sekolah untuk verifikasi data rombel.'
                  : 'Pastikan operator sekolah sudah menetapkan pembelajaran Anda di Dapodik atau menu Manajemen Penugasan.'}
              </p>
            </div>
          ) : paginatedMyProgress.length === 0 ? (
            <div className="p-6 rounded-2xl bg-m3-surface-container/60 text-center space-y-2">
              <p className="text-xs font-bold text-m3-on-surface">
                {myFilter === 'incomplete'
                  ? 'Semua mata pelajaran yang Anda ampu sudah terisi lengkap.'
                  : 'Belum ada mata pelajaran yang terisi lengkap.'}
              </p>
              <p className="text-xs text-m3-on-surface-variant">
                {myFilter === 'incomplete'
                  ? 'Anda dapat memilih tab Semua untuk meninjau ulang nilai yang sudah tersimpan.'
                  : 'Pilih tab Belum Selesai lalu klik Input Nilai pada salah satu mapel untuk mulai mengisi.'}
              </p>
            </div>
          ) : (
            <div className="grid grid-cols-1 md:grid-cols-2 xl:grid-cols-3 gap-3.5">
              {paginatedMyProgress.map((item) => {
                const jam = jamByAssignmentKey.get(`${item.rombel_id}_${item.subject_id}`);
                const hasPersonalTeamProgress =
                  Boolean(item.is_team_teaching) &&
                  !item.is_complete &&
                  typeof item.my_graded_students === 'number' &&
                  item.my_graded_students > 0;

                return (
                  <div
                    key={`${item.rombel_id}-${item.subject_id}`}
                    className="p-4 rounded-2xl bg-m3-surface-container-lowest border border-m3-outline-variant/40 hover:border-m3-primary transition-colors flex flex-col justify-between gap-3.5"
                  >
                    <div className="space-y-2">
                      <div className="flex items-start justify-between gap-2">
                        <div className="flex flex-wrap items-center gap-1.5 min-w-0">
                          <span className="font-mono text-[11px] font-bold bg-m3-surface-container text-m3-primary px-2 py-0.5 rounded-md border border-m3-outline-variant/30">
                            {item.rombel_name}
                          </span>
                          {typeof jam === 'number' && jam > 0 && (
                            <span className="text-[11px] font-medium text-m3-on-surface-variant">
                              {jam} JP/minggu
                            </span>
                          )}
                        </div>

                        <span
                          className={`shrink-0 inline-flex items-center gap-1 px-2.5 py-0.5 rounded-full text-[11px] font-bold ${
                            item.is_complete
                              ? 'bg-emerald-100 text-emerald-800'
                              : 'bg-amber-100 text-amber-800'
                          }`}
                        >
                          {item.is_complete ? (
                            <CheckCircle2 className="w-3 h-3" aria-hidden="true" />
                          ) : (
                            <Clock className="w-3 h-3" aria-hidden="true" />
                          )}
                          <span>{item.percentage}%</span>
                        </span>
                      </div>

                      <div className="min-w-0">
                        <h3
                          className="text-sm font-bold text-m3-on-surface leading-snug line-clamp-2"
                          title={item.subject_name}
                        >
                          {item.subject_name}
                        </h3>
                        {item.is_team_teaching && (
                          <p className="text-[11px] text-m3-on-surface-variant mt-0.5 truncate" title={item.guru_name}>
                            Tim Pengajar: {item.guru_name}
                          </p>
                        )}
                      </div>
                    </div>

                    <div className="space-y-3">
                      <div>
                        <div className="flex items-center justify-between text-[11px] text-m3-on-surface-variant mb-1.5 font-medium">
                          <span>
                            Terisi: {item.graded_students} / {item.total_students} Siswa
                          </span>
                          <span className="font-semibold text-m3-on-surface">
                            {item.is_complete ? 'Lengkap' : 'Belum Selesai'}
                          </span>
                        </div>
                        <div
                          role="progressbar"
                          aria-valuenow={Math.round(item.percentage)}
                          aria-valuemin={0}
                          aria-valuemax={100}
                          aria-label={`Progres pengisian nilai ${item.subject_name} kelas ${item.rombel_name}`}
                          className="w-full bg-m3-surface-container-highest h-2 rounded-full overflow-hidden"
                        >
                          <div
                            className={`h-full rounded-full transition-all duration-300 ${
                              item.is_complete ? 'bg-emerald-600' : 'bg-m3-primary'
                            }`}
                            style={{ width: `${Math.min(100, Math.max(0, item.percentage))}%` }}
                          />
                        </div>
                        {hasPersonalTeamProgress && (
                          <p className="text-[11px] text-m3-primary font-medium mt-1.5">
                            Input Anda: {item.my_graded_students} / {item.total_students} siswa tersimpan (menunggu rekan tim pengajar).
                          </p>
                        )}
                      </div>

                      <div className="pt-1 flex items-center justify-end">
                        <Link
                          to={buildGradeInputLink(item.rombel_id, item.subject_id)}
                          className={`inline-flex items-center justify-center rounded-full text-xs font-semibold px-4 min-h-[44px] sm:min-h-[36px] transition-all focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-m3-primary focus-visible:ring-offset-2 ${
                            item.is_complete
                              ? 'border border-m3-outline text-m3-primary hover:bg-m3-primary/8'
                              : 'bg-m3-primary text-m3-on-primary shadow-xs hover:brightness-105'
                          }`}
                        >
                          {item.is_complete ? 'Lihat / Ubah Nilai' : 'Input Nilai'}
                        </Link>
                      </div>
                    </div>
                  </div>
                );
              })}
            </div>
          )}

          {mySummary.filtered.length > 12 && (
            <PaginationBar
              currentPage={safeMyPage}
              totalPages={myTotalPages}
              totalItems={mySummary.filtered.length}
              pageSize={myPageSize}
              pageSizeOptions={[12, 24, 48, 0]}
              itemLabel="mapel"
              onPageChange={setMyPage}
              onPageSizeChange={(size) => {
                setMyPageSize(size);
                setMyPage(1);
              }}
              className="rounded-2xl border border-m3-outline-variant/30"
            />
          )}
        </M3Card>
      )}

      {/* Wali Kelas Section 2: All Subjects Progress in Homeroom Class(es) */}
      {isWaliKelas && !progressError && (
        <M3Card variant="elevated" className="overflow-hidden">
          {/* Class Readiness Header Strip */}
          <div className="p-4 sm:p-6 bg-m3-surface-container/60 border-b border-m3-outline-variant/30 space-y-4">
            <div className="flex flex-col lg:flex-row lg:items-start justify-between gap-4">
              <div className="space-y-1 min-w-0">
                <div className="flex items-center gap-2">
                  <BarChart3 className="w-5 h-5 text-m3-primary shrink-0" aria-hidden="true" />
                  <h2 className="text-sm sm:text-base font-bold text-m3-on-surface">
                    Progres Semua Mapel Kelas Perwalian
                    {waliRombels.length === 1 && waliRombels[0]?.name
                      ? `: ${waliRombels[0].name}`
                      : ''}
                  </h2>
                </div>
                <p className="text-xs text-m3-on-surface-variant">
                  Pantau kelengkapan nilai seluruh mata pelajaran dari semua guru pengampu di kelas perwalian Anda sebelum pencetakan rapor.
                </p>
              </div>

              <div className="flex flex-wrap items-center gap-2 shrink-0">
                <Link
                  to="/grades/recap"
                  className="inline-flex items-center gap-1.5 px-3.5 py-2 min-h-[44px] sm:min-h-[36px] rounded-full border border-m3-outline-variant bg-m3-surface-container-lowest text-xs font-semibold text-m3-on-surface hover:border-m3-primary hover:text-m3-primary transition-colors focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-m3-primary focus-visible:ring-offset-2"
                >
                  <FileSpreadsheet className="w-3.5 h-3.5" aria-hidden="true" />
                  <span>Rekap Nilai</span>
                </Link>
                <Link
                  to="/reports"
                  className="inline-flex items-center gap-1.5 px-3.5 py-2 min-h-[44px] sm:min-h-[36px] rounded-full bg-m3-primary-container text-m3-on-primary-container text-xs font-semibold hover:brightness-95 transition-all focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-m3-primary focus-visible:ring-offset-2"
                >
                  <Printer className="w-3.5 h-3.5" aria-hidden="true" />
                  <span>Halaman Rapor</span>
                </Link>
              </div>
            </div>

            {/* Aggregate Readiness Bar */}
            {waliRombelScopedList.length > 0 && (
              <div className="p-3.5 sm:p-4 rounded-2xl bg-m3-surface-container-lowest border border-m3-outline-variant/30 space-y-2">
                <div className="flex flex-wrap items-center justify-between gap-2 text-xs">
                  <span className="font-semibold text-m3-on-surface">
                    Kelengkapan Kelas:{' '}
                    <span className="font-bold text-m3-primary">
                      {waliScopedSummary.completeCount} dari {waliRombelScopedList.length} mapel lengkap
                    </span>
                  </span>
                  <span
                    className={`inline-flex items-center gap-1 px-2.5 py-0.5 rounded-full text-[11px] font-bold ${
                      waliReadinessPercent === 100
                        ? 'bg-emerald-100 text-emerald-800'
                        : 'bg-amber-100 text-amber-800'
                    }`}
                  >
                    {waliReadinessPercent === 100 ? (
                      <CheckCircle2 className="w-3 h-3" aria-hidden="true" />
                    ) : (
                      <Clock className="w-3 h-3" aria-hidden="true" />
                    )}
                    <span>{waliReadinessPercent}% Siap Rapor</span>
                  </span>
                </div>
                <div
                  role="progressbar"
                  aria-valuenow={waliReadinessPercent}
                  aria-valuemin={0}
                  aria-valuemax={100}
                  aria-label="Persentase kelengkapan seluruh mata pelajaran di kelas perwalian"
                  className="w-full bg-m3-surface-container-highest h-2 rounded-full overflow-hidden"
                >
                  <div
                    className={`h-full rounded-full transition-all duration-300 ${
                      waliReadinessPercent === 100 ? 'bg-emerald-600' : 'bg-m3-primary'
                    }`}
                    style={{ width: `${waliReadinessPercent}%` }}
                  />
                </div>
              </div>
            )}

            {/* Rombel Switcher (Multi-homeroom Wali Kelas) + Status Filter */}
            <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-3">
              {waliRombels.length > 1 ? (
                <div
                  role="group"
                  aria-label="Pilih kelas perwalian"
                  className="flex flex-wrap items-center gap-1.5"
                >
                  <button
                    type="button"
                    aria-pressed={effectiveWaliRombelId === 'all'}
                    onClick={() => {
                      setSelectedWaliRombelId('all');
                      setWaliPage(1);
                    }}
                    className={`px-3.5 py-2 sm:py-1.5 min-h-[44px] sm:min-h-[34px] rounded-full text-xs sm:text-[11px] font-semibold border transition-colors cursor-pointer focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-m3-primary focus-visible:ring-offset-1 ${
                      effectiveWaliRombelId === 'all'
                        ? 'bg-m3-primary text-m3-on-primary border-m3-primary'
                        : 'bg-m3-surface-container-lowest text-m3-on-surface-variant border-m3-outline-variant/50 hover:border-m3-primary hover:text-m3-on-surface'
                    }`}
                  >
                    Semua Kelas ({waliProgressList.length})
                  </button>
                  {waliRombels.map((rombel) => {
                    const count = waliProgressList.filter((p) => p.rombel_id === rombel.id).length;
                    const active = effectiveWaliRombelId === rombel.id;
                    return (
                      <button
                        key={rombel.id}
                        type="button"
                        aria-pressed={active}
                        onClick={() => {
                          setSelectedWaliRombelId(rombel.id);
                          setWaliPage(1);
                        }}
                        className={`px-3.5 py-2 sm:py-1.5 min-h-[44px] sm:min-h-[34px] rounded-full text-xs sm:text-[11px] font-semibold border transition-colors cursor-pointer focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-m3-primary focus-visible:ring-offset-1 ${
                          active
                            ? 'bg-m3-primary text-m3-on-primary border-m3-primary'
                            : 'bg-m3-surface-container-lowest text-m3-on-surface-variant border-m3-outline-variant/50 hover:border-m3-primary hover:text-m3-on-surface'
                        }`}
                      >
                        {rombel.name} ({count})
                      </button>
                    );
                  })}
                </div>
              ) : (
                <div className="text-xs font-semibold text-m3-on-surface-variant">
                  Total {waliRombelScopedList.length} mata pelajaran di kelas ini
                </div>
              )}

              {waliRombelScopedList.length > 0 && (
                <ProgressFilterPills
                  value={waliFilter}
                  totalCount={waliRombelScopedList.length}
                  incompleteCount={waliScopedSummary.incompleteCount}
                  completeCount={waliScopedSummary.completeCount}
                  onChange={(next) => {
                    setWaliFilter(next);
                    setWaliPage(1);
                  }}
                  ariaLabel="Filter status pengisian nilai kelas perwalian"
                />
              )}
            </div>
          </div>

          {/* Structured Monitoring List */}
          <div className="p-4 sm:p-6">
            {waliProgressList.length === 0 ? (
              <div className="p-6 sm:p-8 rounded-2xl bg-m3-surface-container/60 text-center space-y-2">
                <p className="text-sm font-bold text-m3-on-surface">
                  Belum ada data progres mata pelajaran di kelas perwalian
                </p>
                <p className="text-xs text-m3-on-surface-variant max-w-lg mx-auto">
                  Pastikan peserta didik aktif dan pembelajaran pada kelas{' '}
                  {waliRombelNames || 'perwalian Anda'} sudah tersinkronisasi untuk semester aktif.
                </p>
              </div>
            ) : paginatedWaliProgress.length === 0 ? (
              <div className="p-6 rounded-2xl bg-m3-surface-container/60 text-center space-y-2">
                <p className="text-xs font-bold text-m3-on-surface">
                  {waliFilter === 'incomplete'
                    ? 'Semua mata pelajaran pada kelas perwalian ini sudah lengkap.'
                    : 'Belum ada mata pelajaran yang berstatus lengkap pada pilihan ini.'}
                </p>
                <p className="text-xs text-m3-on-surface-variant">
                  {waliFilter === 'incomplete'
                    ? 'Anda dapat langsung menuju halaman Rekap Nilai atau Cetak Rapor.'
                    : 'Pilih filter Semua atau Belum Selesai untuk memantau progres guru pengampu.'}
                </p>
              </div>
            ) : (
              <div className="divide-y divide-m3-outline-variant/25 border border-m3-outline-variant/30 rounded-2xl overflow-hidden bg-m3-surface-container-lowest">
                {/* Desktop Column Header */}
                <div className="hidden lg:grid lg:grid-cols-12 gap-4 px-4 py-2.5 bg-m3-surface-container/70 text-[11px] font-bold text-m3-on-surface-variant">
                  <div className="col-span-4">Mata Pelajaran</div>
                  <div className="col-span-3">Guru Pengampu</div>
                  <div className="col-span-3">Progres Siswa</div>
                  <div className="col-span-2 text-right">Status</div>
                </div>

                {paginatedWaliProgress.map((item) => {
                  const isOwnSubject =
                    (currentUserId !== '' ? item.guru_ids?.includes(currentUserId) : false) ||
                    myAssignmentKeySet.has(`${item.rombel_id}_${item.subject_id}`);

                  return (
                    <div
                      key={`${item.rombel_id}-${item.subject_id}`}
                      className="p-4 lg:grid lg:grid-cols-12 lg:items-center gap-3 lg:gap-4 hover:bg-m3-surface-container/40 transition-colors space-y-3 lg:space-y-0"
                    >
                      {/* Subject & Rombel */}
                      <div className="lg:col-span-4 min-w-0 space-y-1">
                        <div className="flex flex-wrap items-center gap-1.5">
                          {waliRombels.length > 1 && (
                            <span className="font-mono text-[10px] font-bold bg-m3-surface-container text-m3-primary px-2 py-0.5 rounded border border-m3-outline-variant/30">
                              {item.rombel_name}
                            </span>
                          )}
                          {isOwnSubject && (
                            <span className="text-[10px] font-bold bg-m3-primary-container text-m3-on-primary-container px-2 py-0.5 rounded">
                              Mapel Anda
                            </span>
                          )}
                        </div>
                        <p className="text-xs sm:text-sm font-bold text-m3-on-surface leading-snug">
                          {item.subject_name}
                        </p>
                      </div>

                      {/* Teacher */}
                      <div className="lg:col-span-3 min-w-0">
                        <span className="lg:hidden text-[11px] font-medium text-m3-on-surface-variant mr-1">
                          Guru:
                        </span>
                        <span className="text-xs text-m3-on-surface-variant font-medium break-words">
                          {item.guru_name === '-' ? 'Belum ditetapkan' : item.guru_name}
                        </span>
                      </div>

                      {/* Progress Bar */}
                      <div className="lg:col-span-3 space-y-1.5">
                        <div className="flex items-center justify-between text-[11px] font-medium text-m3-on-surface-variant">
                          <span>
                            {item.graded_students} / {item.total_students} Siswa
                          </span>
                          <span className="font-bold text-m3-on-surface">{item.percentage}%</span>
                        </div>
                        <div
                          role="progressbar"
                          aria-valuenow={Math.round(item.percentage)}
                          aria-valuemin={0}
                          aria-valuemax={100}
                          aria-label={`Progres ${item.subject_name} di kelas ${item.rombel_name}`}
                          className="w-full bg-m3-surface-container-highest h-2 rounded-full overflow-hidden"
                        >
                          <div
                            className={`h-full rounded-full transition-all duration-300 ${
                              item.is_complete ? 'bg-emerald-600' : 'bg-m3-primary'
                            }`}
                            style={{ width: `${Math.min(100, Math.max(0, item.percentage))}%` }}
                          />
                        </div>
                      </div>

                      {/* Status & Optional Action for Own Subject */}
                      <div className="lg:col-span-2 flex flex-wrap items-center justify-between lg:justify-end gap-2">
                        <span
                          className={`inline-flex items-center gap-1 px-2.5 py-1 rounded-full text-[11px] font-bold ${
                            item.is_complete
                              ? 'bg-emerald-100 text-emerald-800'
                              : 'bg-amber-100 text-amber-800'
                          }`}
                        >
                          {item.is_complete ? (
                            <CheckCircle2 className="w-3 h-3" aria-hidden="true" />
                          ) : (
                            <Clock className="w-3 h-3" aria-hidden="true" />
                          )}
                          <span>{item.is_complete ? 'Lengkap' : 'Belum Selesai'}</span>
                        </span>

                        {isOwnSubject && (
                          <Link
                            to={buildGradeInputLink(item.rombel_id, item.subject_id)}
                            className="inline-flex items-center justify-center px-3 py-1.5 min-h-[44px] sm:min-h-[34px] rounded-full text-[11px] font-bold text-m3-on-primary-container bg-m3-primary-container hover:brightness-95 transition-all focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-m3-primary focus-visible:ring-offset-1"
                          >
                            Input Nilai
                          </Link>
                        )}
                      </div>
                    </div>
                  );
                })}
              </div>
            )}

            {waliScopedSummary.filtered.length > 15 && (
              <PaginationBar
                currentPage={safeWaliPage}
                totalPages={waliTotalPages}
                totalItems={waliScopedSummary.filtered.length}
                pageSize={waliPageSize}
                pageSizeOptions={[15, 30, 50, 0]}
                itemLabel="mapel"
                onPageChange={setWaliPage}
                onPageSizeChange={(size) => {
                  setWaliPageSize(size);
                  setWaliPage(1);
                }}
                className="mt-4 rounded-2xl border border-m3-outline-variant/30"
              />
            )}
          </div>
        </M3Card>
      )}

      {/* Role-Specific Quick Action Navigation */}
      <div className="space-y-3">
        <h2 className="text-xs font-bold text-m3-on-surface-variant uppercase tracking-wider px-1">
          Aksi Cepat & Navigasi
        </h2>

        {isAdmin ? (
          <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-3.5 sm:gap-4">
            <Link
              to="/students"
              className="p-4 sm:p-5 rounded-2xl bg-m3-surface-container-lowest border border-m3-outline-variant/40 hover:border-m3-primary hover:shadow-m3-elevation-1 transition-all flex items-start gap-4 group focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-m3-primary focus-visible:ring-offset-2"
            >
              <div className="w-11 h-11 rounded-2xl bg-m3-primary-container text-m3-on-primary-container flex items-center justify-center shrink-0">
                <Users className="w-5 h-5" aria-hidden="true" />
              </div>
              <div className="min-w-0">
                <h3 className="text-sm font-bold text-m3-on-surface group-hover:text-m3-primary transition-colors">
                  Data Peserta Didik
                </h3>
                <p className="text-xs text-m3-on-surface-variant mt-1 leading-relaxed">
                  Lihat daftar nama siswa, NISN, dan rombongan belajar hasil sinkronisasi Dapodik.
                </p>
              </div>
            </Link>

            <Link
              to="/settings/subjects"
              className="p-4 sm:p-5 rounded-2xl bg-m3-surface-container-lowest border border-m3-outline-variant/40 hover:border-m3-primary hover:shadow-m3-elevation-1 transition-all flex items-start gap-4 group focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-m3-primary focus-visible:ring-offset-2"
            >
              <div className="w-11 h-11 rounded-2xl bg-m3-secondary-container text-m3-on-secondary-container flex items-center justify-center shrink-0">
                <BookOpen className="w-5 h-5" aria-hidden="true" />
              </div>
              <div className="min-w-0">
                <h3 className="text-sm font-bold text-m3-on-surface group-hover:text-m3-primary transition-colors">
                  Tujuan Pembelajaran (TP)
                </h3>
                <p className="text-xs text-m3-on-surface-variant mt-1 leading-relaxed">
                  Kelola kode dan narasi capaian Tujuan Pembelajaran per mata pelajaran.
                </p>
              </div>
            </Link>

            <Link
              to="/settings/semester"
              className="p-4 sm:p-5 rounded-2xl bg-m3-surface-container-lowest border border-m3-outline-variant/40 hover:border-m3-primary hover:shadow-m3-elevation-1 transition-all flex items-start gap-4 group focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-m3-primary focus-visible:ring-offset-2"
            >
              <div className="w-11 h-11 rounded-2xl bg-m3-tertiary-container text-m3-on-tertiary-container flex items-center justify-center shrink-0">
                <Calendar className="w-5 h-5" aria-hidden="true" />
              </div>
              <div className="min-w-0">
                <h3 className="text-sm font-bold text-m3-on-surface group-hover:text-m3-primary transition-colors">
                  Manajemen Semester
                </h3>
                <p className="text-xs text-m3-on-surface-variant mt-1 leading-relaxed">
                  Atur tahun ajaran aktif dan rujukan periode nilai rapor tengah semester.
                </p>
              </div>
            </Link>
          </div>
        ) : isWaliKelas ? (
          <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-3.5 sm:gap-4">
            <Link
              to="/attendance"
              className="p-4 sm:p-5 rounded-2xl bg-m3-surface-container-lowest border border-m3-outline-variant/40 hover:border-m3-primary hover:shadow-m3-elevation-1 transition-all flex items-start gap-3.5 group focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-m3-primary focus-visible:ring-offset-2"
            >
              <div className="w-10 h-10 rounded-xl bg-m3-primary-container text-m3-on-primary-container flex items-center justify-center shrink-0">
                <Calendar className="w-5 h-5" aria-hidden="true" />
              </div>
              <div className="min-w-0">
                <h3 className="text-sm font-bold text-m3-on-surface group-hover:text-m3-primary transition-colors">
                  Kehadiran & Catatan
                </h3>
                <p className="text-xs text-m3-on-surface-variant mt-1 leading-relaxed">
                  Input rekap absensi dan catatan wali kelas.
                </p>
              </div>
            </Link>

            <Link
              to="/grades/recap"
              className="p-4 sm:p-5 rounded-2xl bg-m3-surface-container-lowest border border-m3-outline-variant/40 hover:border-m3-primary hover:shadow-m3-elevation-1 transition-all flex items-start gap-3.5 group focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-m3-primary focus-visible:ring-offset-2"
            >
              <div className="w-10 h-10 rounded-xl bg-m3-secondary-container text-m3-on-secondary-container flex items-center justify-center shrink-0">
                <FileSpreadsheet className="w-5 h-5" aria-hidden="true" />
              </div>
              <div className="min-w-0">
                <h3 className="text-sm font-bold text-m3-on-surface group-hover:text-m3-primary transition-colors">
                  Rekap Nilai Kelas
                </h3>
                <p className="text-xs text-m3-on-surface-variant mt-1 leading-relaxed">
                  Periksa leger nilai dan peringkat kelas perwalian.
                </p>
              </div>
            </Link>

            <Link
              to="/reports"
              className="p-4 sm:p-5 rounded-2xl bg-m3-surface-container-lowest border border-m3-outline-variant/40 hover:border-m3-primary hover:shadow-m3-elevation-1 transition-all flex items-start gap-3.5 group focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-m3-primary focus-visible:ring-offset-2"
            >
              <div className="w-10 h-10 rounded-xl bg-m3-tertiary-container text-m3-on-tertiary-container flex items-center justify-center shrink-0">
                <Printer className="w-5 h-5" aria-hidden="true" />
              </div>
              <div className="min-w-0">
                <h3 className="text-sm font-bold text-m3-on-surface group-hover:text-m3-primary transition-colors">
                  Cetak Rapor
                </h3>
                <p className="text-xs text-m3-on-surface-variant mt-1 leading-relaxed">
                  Pratinjau dan unduh rapor PDF siswa perwalian.
                </p>
              </div>
            </Link>

            <Link
              to="/students"
              className="p-4 sm:p-5 rounded-2xl bg-m3-surface-container-lowest border border-m3-outline-variant/40 hover:border-m3-primary hover:shadow-m3-elevation-1 transition-all flex items-start gap-3.5 group focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-m3-primary focus-visible:ring-offset-2"
            >
              <div className="w-10 h-10 rounded-xl bg-m3-surface-container text-m3-on-surface flex items-center justify-center shrink-0">
                <Users className="w-5 h-5" aria-hidden="true" />
              </div>
              <div className="min-w-0">
                <h3 className="text-sm font-bold text-m3-on-surface group-hover:text-m3-primary transition-colors">
                  Data Peserta Didik
                </h3>
                <p className="text-xs text-m3-on-surface-variant mt-1 leading-relaxed">
                  Lihat biodata siswa, NISN, dan riwayat kelas.
                </p>
              </div>
            </Link>
          </div>
        ) : (
          <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-3.5 sm:gap-4">
            <Link
              to="/learning-objectives"
              className="p-4 sm:p-5 rounded-2xl bg-m3-surface-container-lowest border border-m3-outline-variant/40 hover:border-m3-primary hover:shadow-m3-elevation-1 transition-all flex items-start gap-4 group focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-m3-primary focus-visible:ring-offset-2"
            >
              <div className="w-11 h-11 rounded-2xl bg-m3-primary-container text-m3-on-primary-container flex items-center justify-center shrink-0">
                <Target className="w-5 h-5" aria-hidden="true" />
              </div>
              <div className="min-w-0">
                <h3 className="text-sm font-bold text-m3-on-surface group-hover:text-m3-primary transition-colors">
                  Tujuan Pembelajaran (TP)
                </h3>
                <p className="text-xs text-m3-on-surface-variant mt-1 leading-relaxed">
                  Susun dan perbarui daftar TP untuk mata pelajaran yang Anda ampu.
                </p>
              </div>
            </Link>

            <Link
              to="/students"
              className="p-4 sm:p-5 rounded-2xl bg-m3-surface-container-lowest border border-m3-outline-variant/40 hover:border-m3-primary hover:shadow-m3-elevation-1 transition-all flex items-start gap-4 group focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-m3-primary focus-visible:ring-offset-2"
            >
              <div className="w-11 h-11 rounded-2xl bg-m3-secondary-container text-m3-on-secondary-container flex items-center justify-center shrink-0">
                <Users className="w-5 h-5" aria-hidden="true" />
              </div>
              <div className="min-w-0">
                <h3 className="text-sm font-bold text-m3-on-surface group-hover:text-m3-primary transition-colors">
                  Data Peserta Didik
                </h3>
                <p className="text-xs text-m3-on-surface-variant mt-1 leading-relaxed">
                  Lihat daftar nama siswa, NISN, dan rombongan belajar hasil sinkronisasi Dapodik.
                </p>
              </div>
            </Link>

            <Link
              to="/extracurriculars"
              className="p-4 sm:p-5 rounded-2xl bg-m3-surface-container-lowest border border-m3-outline-variant/40 hover:border-m3-primary hover:shadow-m3-elevation-1 transition-all flex items-start gap-4 group focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-m3-primary focus-visible:ring-offset-2"
            >
              <div className="w-11 h-11 rounded-2xl bg-m3-tertiary-container text-m3-on-tertiary-container flex items-center justify-center shrink-0">
                <Trophy className="w-5 h-5" aria-hidden="true" />
              </div>
              <div className="min-w-0">
                <h3 className="text-sm font-bold text-m3-on-surface group-hover:text-m3-primary transition-colors">
                  Ekstrakurikuler
                </h3>
                <p className="text-xs text-m3-on-surface-variant mt-1 leading-relaxed">
                  Kelola penilaian dan keanggotaan ekstrakurikuler yang Anda bina.
                </p>
              </div>
            </Link>
          </div>
        )}
      </div>

      {/* Admin Section: School-Wide Grade Progress Monitoring */}
      {isAdmin && !progressError && (
        <div className="space-y-3">
          <div className="flex flex-col lg:flex-row lg:items-center justify-between gap-3 px-1">
            <h2 className="text-xs font-bold text-m3-on-surface-variant uppercase tracking-wider flex items-center gap-2">
              <BarChart3 className="w-4 h-4 text-m3-primary" aria-hidden="true" />
              <span>Monitoring Pengisian Nilai Mapel ({adminProgressList.length})</span>
            </h2>
            <div className="flex flex-wrap items-center gap-2.5">
              {adminProgressList.length > 0 && (
                <ProgressFilterPills
                  value={adminFilter}
                  totalCount={adminProgressList.length}
                  incompleteCount={adminSummary.incompleteCount}
                  completeCount={adminSummary.completeCount}
                  onChange={(next) => {
                    setAdminFilter(next);
                    setAdminPage(1);
                  }}
                  ariaLabel="Filter status pengisian nilai seluruh sekolah"
                />
              )}
              <Link
                to="/reports"
                className="text-xs font-bold text-m3-primary hover:underline px-1 py-2 rounded focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-m3-primary"
              >
                Lihat Halaman Rapor
              </Link>
            </div>
          </div>

          {adminProgressList.length === 0 ? (
            <M3Card variant="outlined" className="p-6 text-center text-xs text-m3-on-surface-variant space-y-1">
              <p className="font-bold text-m3-on-surface">Belum ada data progres penilaian pada semester aktif.</p>
              <p>Pastikan rombel aktif, peserta didik, dan penugasan mengajar sudah tersinkronisasi.</p>
            </M3Card>
          ) : paginatedAdminProgress.length === 0 ? (
            <M3Card variant="outlined" className="p-6 text-center text-xs text-m3-on-surface-variant">
              Tidak ada mata pelajaran pada kategori filter ini.
            </M3Card>
          ) : (
            <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-3.5">
              {paginatedAdminProgress.map((item, idx) => (
                <div
                  key={`${item.rombel_id}-${item.subject_id}-${idx}`}
                  className="p-4 rounded-2xl bg-m3-surface-container-lowest border border-m3-outline-variant/40 flex flex-col justify-between space-y-3"
                >
                  <div className="flex items-start justify-between gap-2">
                    <div className="min-w-0">
                      <span className="font-mono text-[10px] font-bold bg-m3-surface-container text-m3-primary px-2 py-0.5 rounded border border-m3-outline-variant/25">
                        {item.rombel_name}
                      </span>
                      <h3 className="text-xs font-bold text-m3-on-surface mt-1 truncate" title={item.subject_name}>
                        {item.subject_name}
                      </h3>
                      <p className="text-[11px] text-m3-on-surface-variant truncate" title={item.guru_name}>
                        Guru: {item.guru_name}
                      </p>
                    </div>

                    <span
                      className={`shrink-0 inline-flex items-center gap-1 px-2.5 py-0.5 rounded-full text-[10px] font-bold ${
                        item.is_complete
                          ? 'bg-emerald-100 text-emerald-800'
                          : 'bg-amber-100 text-amber-800'
                      }`}
                    >
                      {item.is_complete ? (
                        <CheckCircle2 className="w-3 h-3" aria-hidden="true" />
                      ) : (
                        <Clock className="w-3 h-3" aria-hidden="true" />
                      )}
                      <span>{item.percentage}%</span>
                    </span>
                  </div>

                  <div>
                    <div className="flex items-center justify-between text-[11px] text-m3-on-surface-variant mb-1.5 font-medium">
                      <span>
                        Progres: {item.graded_students} / {item.total_students} Siswa
                      </span>
                      <span className="font-semibold text-m3-on-surface">
                        {item.is_complete ? 'Lengkap' : 'Belum Selesai'}
                      </span>
                    </div>
                    <div
                      role="progressbar"
                      aria-valuenow={Math.round(item.percentage)}
                      aria-valuemin={0}
                      aria-valuemax={100}
                      aria-label={`Progres ${item.subject_name} kelas ${item.rombel_name}`}
                      className="w-full bg-m3-surface-container-highest h-1.5 rounded-full overflow-hidden"
                    >
                      <div
                        className={`h-full rounded-full transition-all duration-300 ${
                          item.is_complete ? 'bg-emerald-600' : 'bg-m3-primary'
                        }`}
                        style={{ width: `${Math.min(100, Math.max(0, item.percentage))}%` }}
                      />
                    </div>
                  </div>
                </div>
              ))}
            </div>
          )}

          {adminSummary.filtered.length > 12 && (
            <PaginationBar
              currentPage={safeAdminPage}
              totalPages={adminTotalPages}
              totalItems={adminSummary.filtered.length}
              pageSize={adminPageSize}
              pageSizeOptions={[12, 24, 48, 0]}
              itemLabel="mapel"
              onPageChange={setAdminPage}
              onPageSizeChange={(size) => {
                setAdminPageSize(size);
                setAdminPage(1);
              }}
              className="rounded-2xl border border-m3-outline-variant/30"
            />
          )}
        </div>
      )}
    </div>
  );
};
