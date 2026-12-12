import React, { useState, useEffect, useMemo, useCallback, useRef } from 'react';
import {
  FileSpreadsheet,
  Award,
  Users,
  TrendingUp,
  Search,
  Printer,
  RefreshCw,
  BookOpen,
  Info,
  AlertCircle,
  History,
} from 'lucide-react';
import { Link, useNavigate } from 'react-router-dom';
import { useAuth } from '../context/AuthContext';
import { masterService } from '../services/master.service';
import { gradeService } from '../services/grade.service';
import { isAbortError } from '../services/api';
import {
  Rombel,
  Semester,
  SubjectRecapItem,
  StudentRecapRow,
  RecapMatrixResponse,
} from '../types';
import { SearchableRombelSelect } from '../components/common/SearchableRombelSelect';
import { M3Button, M3Card, M3TextField, M3Dialog } from '../components/m3';
import { GreetingCard, GreetingCardButton } from '../components/common/GreetingCard';
import { ActiveSemesterBanner } from '../components/common/ActiveSemesterBanner';
import { getSemesterEventMeta } from '../utils/semester';
import { useDebouncedValue } from '../hooks/useDebouncedValue';

interface GradeRecapTableRowProps {
  student: StudentRecapRow;
  index: number;
  subjects: SubjectRecapItem[];
  onSelectStudent: (student: StudentRecapRow) => void;
}

const GradeRecapTableRow: React.FC<GradeRecapTableRowProps> = React.memo(
  ({ student: st, index: idx, subjects, onSelectStudent }) => (
    <tr className="hover:bg-m3-surface-container/30 transition-colors group">
      {/* Rank Badge */}
      <td className="py-3.5 px-3 text-center">
        {st.peringkat === 1 ? (
          <span className="inline-flex items-center justify-center w-6 h-6 rounded-full bg-amber-100 text-amber-900 font-black text-xs shadow-xs">
            1
          </span>
        ) : st.peringkat === 2 ? (
          <span className="inline-flex items-center justify-center w-6 h-6 rounded-full bg-slate-200 text-slate-800 font-black text-xs">
            2
          </span>
        ) : st.peringkat === 3 ? (
          <span className="inline-flex items-center justify-center w-6 h-6 rounded-full bg-amber-700/20 text-amber-950 font-black text-xs">
            3
          </span>
        ) : st.peringkat > 0 ? (
          <span className="text-m3-on-surface-variant font-semibold text-xs">{st.peringkat}</span>
        ) : (
          <span className="text-m3-outline">-</span>
        )}
      </td>

      <td className="py-3.5 px-3 text-center text-m3-outline font-medium">{idx + 1}</td>
      <td className="py-3.5 px-4 font-bold text-m3-on-surface truncate">{st.student_name}</td>
      <td className="py-3.5 px-3 text-m3-on-surface-variant font-mono text-[11px]">
        {st.nisn || '-'}
      </td>

      {/* Subject Grades */}
      {subjects.map((sub) => {
        const g = st.grades[sub.id];
        const score = g?.nilai_akhir || 0;
        return (
          <td
            key={sub.id}
            className="py-2 px-2 text-center border-l border-m3-outline-variant/20 font-semibold"
          >
            <span
              className={`inline-block px-2 py-0.5 rounded-full text-xs font-bold ${
                g?.is_locked
                  ? 'text-amber-900 bg-amber-100 border border-amber-300'
                  : score >= 85
                  ? 'text-emerald-900 bg-emerald-50 border border-emerald-200'
                  : score >= 75
                  ? 'text-blue-900 bg-blue-50 border border-blue-200'
                  : score > 0
                  ? 'text-amber-900 bg-amber-50 border border-amber-200'
                  : 'text-m3-outline'
              }`}
              title={g?.is_locked ? 'Menunggu kelengkapan penginputan seluruh guru team teaching' : g?.deskripsi_capaian || ''}
            >
              {g?.is_locked ? 'Proses' : score > 0 ? score : '-'}
            </span>
          </td>
        );
      })}

      {/* Rata-Rata Siswa */}
      <td className="py-3.5 px-3 text-center border-l border-m3-outline-variant/30 bg-emerald-50/40">
        <span
          className={`inline-block px-2.5 py-1 rounded-full text-xs font-black ${
            st.rata_rata >= 85
              ? 'bg-emerald-100 text-emerald-950 border border-emerald-300'
              : st.rata_rata >= 75
              ? 'bg-m3-primary-container text-m3-on-primary-container border border-m3-primary/20'
              : st.rata_rata > 0
              ? 'bg-amber-100 text-amber-950 border border-amber-300'
              : 'bg-m3-surface-container text-m3-outline'
          }`}
        >
          {st.rata_rata > 0 ? st.rata_rata : '-'}
        </span>
      </td>

      {/* Action button */}
      <td className="py-3.5 px-3 text-center border-l border-m3-outline-variant/20">
        <div className="flex items-center justify-center gap-1">
          <button
            type="button"
            onClick={() => onSelectStudent(st)}
            className="p-2 rounded-full hover:bg-m3-primary/10 text-m3-primary transition-colors cursor-pointer min-h-[36px] min-w-[36px] flex items-center justify-center"
            title="Lihat Rincian & Deskripsi Capaian"
            aria-label={`Rincian capaian ${st.student_name}`}
          >
            <Info className="w-4 h-4" />
          </button>
          <Link
            to={`/students/${st.student_id}/history`}
            className="p-2 rounded-full hover:bg-m3-primary/10 text-m3-primary transition-colors min-h-[36px] min-w-[36px] flex items-center justify-center"
            title="Riwayat Nilai Semester 1-6"
            aria-label={`Riwayat nilai semester 1 sampai 6 ${st.student_name}`}
          >
            <History className="w-4 h-4" />
          </Link>
        </div>
      </td>
    </tr>
  )
);
GradeRecapTableRow.displayName = 'GradeRecapTableRow';

export const GradeRecap: React.FC = () => {
  const { user, activeSemester, syncActiveSemester } = useAuth();
  const navigate = useNavigate();
  const isAdmin = user?.role === 'admin';

  const myWaliRombelIds = useMemo(() => {
    if (user?.wali_kelas_rombels && user.wali_kelas_rombels.length > 0) {
      return user.wali_kelas_rombels.map((r) => r.id);
    }
    return user?.wali_kelas_rombel?.id ? [user.wali_kelas_rombel.id] : [];
  }, [user]);

  const [rombels, setRombels] = useState<Rombel[]>([]);
  const [selectedRombelId, setSelectedRombelId] = useState<string>('');
  const [loading, setLoading] = useState<boolean>(false);
  const [error, setError] = useState<string | null>(null);

  const availableRombels = useMemo(() => {
    if (isAdmin) return rombels;
    if (myWaliRombelIds.length > 0) {
      return rombels.filter((r) => myWaliRombelIds.includes(r.id));
    }
    return rombels;
  }, [rombels, myWaliRombelIds, isAdmin]);

  const [subjects, setSubjects] = useState<SubjectRecapItem[]>([]);
  const [students, setStudents] = useState<StudentRecapRow[]>([]);
  const [rombelDetail, setRombelDetail] = useState<Rombel | null>(null);
  const [recapSemester, setRecapSemester] = useState<Semester | null>(null);
  const [searchQuery, setSearchQuery] = useState<string>('');
  const debouncedSearchQuery = useDebouncedValue(searchQuery, 200);

  // Selected student for detail dialog
  const [selectedStudent, setSelectedStudent] = useState<StudentRecapRow | null>(null);
  const handleSelectStudent = useCallback((student: StudentRecapRow) => {
    setSelectedStudent(student);
  }, []);
  const recapFetchIdRef = useRef<number>(0);
  const recapAbortRef = useRef<AbortController | null>(null);

  useEffect(() => {
    return () => {
      recapAbortRef.current?.abort();
    };
  }, []);

  // Load rombels on mount
  useEffect(() => {
    const controller = new AbortController();
    const fetchRombels = async () => {
      try {
        setLoading(true);
        const res = await masterService.getRombels(controller.signal);
        if (controller.signal.aborted) return;
        const list = (res.rombels || []).filter((r: Rombel) => (r.student_count || 0) > 0);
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

  // Load recap matrix when rombel changes
  const fetchRecap = useCallback(async () => {
    if (!selectedRombelId) return;

    recapAbortRef.current?.abort();
    const controller = new AbortController();
    recapAbortRef.current = controller;
    const fetchId = ++recapFetchIdRef.current;

    try {
      setLoading(true);
      setError(null);
      const res: RecapMatrixResponse = await gradeService.getRecapMatrix(selectedRombelId, undefined, controller.signal);
      if (controller.signal.aborted || recapFetchIdRef.current !== fetchId) return;
      setSubjects(res.subjects || []);
      setStudents(res.students || []);
      setRombelDetail(res.rombel || null);
      if (res.semester) {
        setRecapSemester(res.semester);
        syncActiveSemester(res.semester);
      }
    } catch (err: any) {
      if (!isAbortError(err) && recapFetchIdRef.current === fetchId) {
        setError(err.message || 'Gagal memuat rekap nilai siswa');
      }
    } finally {
      if (recapFetchIdRef.current === fetchId) {
        setLoading(false);
      }
    }
  }, [selectedRombelId, syncActiveSemester]);

  const prevSemesterIdRef = useRef<string | null>(activeSemester?.id ?? null);
  useEffect(() => {
    const nextId = activeSemester?.id ?? null;
    if (prevSemesterIdRef.current && nextId && prevSemesterIdRef.current !== nextId) {
      fetchRecap();
    }
    prevSemesterIdRef.current = nextId;
  }, [activeSemester?.id, fetchRecap]);

  useEffect(() => {
    fetchRecap();
  }, [fetchRecap]);

  // Overall class statistics
  const classStats = useMemo(() => {
    const validAvgs = students.map((s) => s.rata_rata).filter((v) => v > 0);
    if (validAvgs.length === 0) {
      return { overallAvg: 0, topStudent: null, completedCount: 0 };
    }

    const sum = validAvgs.reduce((a, b) => a + b, 0);
    const overallAvg = Math.round((sum / validAvgs.length) * 100) / 100;
    const top = students.find((s) => s.peringkat === 1) || null;

    return {
      overallAvg,
      topStudent: top,
      completedCount: validAvgs.length,
    };
  }, [students]);

  // Filter students by debounced search
  const filteredStudents = useMemo(() => {
    if (!debouncedSearchQuery.trim()) return students;
    const q = debouncedSearchQuery.toLowerCase();
    return students.filter(
      (s) => s.student_name.toLowerCase().includes(q) || s.nisn?.includes(q)
    );
  }, [students, debouncedSearchQuery]);

  const currentSemester = recapSemester || activeSemester;
  const currentRombel = rombelDetail || rombels.find((r) => r.id === selectedRombelId) || null;
  const semMeta = getSemesterEventMeta(currentSemester, currentRombel);

  return (
    <div className="space-y-6 max-w-full pb-16">
      {/* Header Banner */}
      <GreetingCard
        badge={
          semMeta.hasSemester
            ? `${semMeta.eventName} • ${semMeta.semesterLabel} TA ${semMeta.tahunAjaran}`
            : 'Matriks Rapor Asesmen • Kurikulum Merdeka'
        }
        title="Rekapitulasi Nilai Siswa"
        description="Matriks nilai seluruh mata pelajaran, rata-rata nilai, dan pemeringkatan kelas rombongan belajar."
        actions={
          <div className="flex items-center gap-2.5 flex-wrap">
            <GreetingCardButton
              variant="secondary"
              onClick={fetchRecap}
              disabled={loading}
              icon={<RefreshCw className={`w-4 h-4 ${loading ? 'animate-spin' : ''}`} />}
            >
              Segarkan
            </GreetingCardButton>

            <Link to="/reports">
              <GreetingCardButton variant="primary" icon={<Printer className="w-4 h-4" />}>
                Cetak Rapor Siswa
              </GreetingCardButton>
            </Link>
          </div>
        }
      />

      <ActiveSemesterBanner semester={currentSemester} rombel={currentRombel} context="recap" />

      {error && (
        <div className="p-4 rounded-2xl bg-rose-50 border border-rose-200 text-rose-900 text-xs sm:text-sm font-semibold flex items-center gap-2">
          <AlertCircle className="w-5 h-5 text-rose-600 shrink-0" />
          <span>{error}</span>
        </div>
      )}

      {/* Control Filter Bar */}
      <M3Card variant="filled" className="p-5">
        <div className="grid grid-cols-1 md:grid-cols-3 gap-4 items-center">
          {/* Searchable Rombel Selector */}
          <div>
            <SearchableRombelSelect
              label="Pilih Rombongan Belajar (Kelas)"
              rombels={availableRombels}
              selectedRombelId={selectedRombelId}
              onSelect={(id) => setSelectedRombelId(id)}
              filterEmpty={true}
            />
          </div>

          {/* Quick Search */}
          <div className="md:col-span-2">
            <M3TextField
              label="Cari Nama / NISN Siswa"
              value={searchQuery}
              onChange={(e) => setSearchQuery(e.target.value)}
              placeholder="Ketik nama atau NISN siswa..."
              leadingIcon={<Search className="w-4 h-4" />}
            />
          </div>
        </div>
      </M3Card>

      {/* Summary KPI Cards */}
      <div className="grid grid-cols-2 sm:grid-cols-4 gap-3">
        <M3Card variant="elevated" className="p-4 flex items-center gap-3">
          <div className="w-9 h-9 rounded-xl bg-blue-100 flex items-center justify-center text-blue-800 shrink-0">
            <Users className="w-4 h-4" />
          </div>
          <div>
            <p className="text-[10px] text-m3-on-surface-variant font-medium">Total Siswa</p>
            <p className="text-sm font-black text-m3-on-surface">{students.length} Siswa</p>
          </div>
        </M3Card>

        <M3Card variant="elevated" className="p-4 flex items-center gap-3">
          <div className="w-9 h-9 rounded-xl bg-purple-100 flex items-center justify-center text-purple-800 shrink-0">
            <BookOpen className="w-4 h-4" />
          </div>
          <div>
            <p className="text-[10px] text-m3-on-surface-variant font-medium">Mata Pelajaran</p>
            <p className="text-sm font-black text-m3-on-surface">{subjects.length} Mapel</p>
          </div>
        </M3Card>

        <M3Card variant="elevated" className="p-4 flex items-center gap-3">
          <div className="w-9 h-9 rounded-xl bg-emerald-100 flex items-center justify-center text-emerald-800 shrink-0">
            <TrendingUp className="w-4 h-4" />
          </div>
          <div>
            <p className="text-[10px] text-m3-on-surface-variant font-medium">Rata-rata Kelas</p>
            <p className="text-sm font-black text-emerald-700">
              {classStats.overallAvg > 0 ? classStats.overallAvg : '-'}
            </p>
          </div>
        </M3Card>

        <M3Card variant="elevated" className="p-4 flex items-center gap-3">
          <div className="w-9 h-9 rounded-xl bg-amber-100 flex items-center justify-center text-amber-800 shrink-0">
            <Award className="w-4 h-4" />
          </div>
          <div className="min-w-0">
            <p className="text-[10px] text-m3-on-surface-variant font-medium">Peringkat 1</p>
            <p className="text-xs font-bold text-amber-900 truncate">
              {classStats.topStudent ? classStats.topStudent.student_name : '-'}
            </p>
          </div>
        </M3Card>
      </div>

      {/* Matrix Table Card */}
      <M3Card variant="elevated" className="overflow-hidden p-0">
        <div className="p-4 border-b border-m3-outline-variant/30 flex items-center justify-between bg-m3-surface-container/40">
          <div className="flex items-center gap-2">
            <FileSpreadsheet className="w-4 h-4 text-m3-primary" />
            <h3 className="text-xs font-bold text-m3-on-surface uppercase tracking-wider">
              Tabel Matriks Nilai Akhir Siswa
            </h3>
          </div>
          <span className="text-xs text-m3-on-surface-variant font-medium">
            Wali Kelas: <span className="font-bold text-m3-on-surface">{rombelDetail?.wali_kelas?.name || '-'}</span>
          </span>
        </div>

        <div className="overflow-x-auto">
          <table className="w-full text-left text-xs border-collapse min-w-[720px]">
            <thead>
              <tr className="bg-m3-surface-container/60 border-b border-m3-outline-variant/30 text-m3-on-surface font-bold">
                <th className="py-3.5 px-3 w-12 text-center">Rank</th>
                <th className="py-3.5 px-3 w-10 text-center">No</th>
                <th className="py-3.5 px-4 min-w-[200px]">Nama Peserta Didik</th>
                <th className="py-3.5 px-3 min-w-[100px]">NISN</th>
                {subjects.map((sub) => (
                  <th
                    key={sub.id}
                    className="py-3.5 px-2 min-w-[100px] text-center border-l border-m3-outline-variant/30"
                    title={`${sub.nama} (${sub.kelompok}) - Guru: ${sub.guru_name}`}
                  >
                    <div className="font-bold truncate max-w-[120px] mx-auto">{sub.nama}</div>
                    <div className="text-[10px] text-m3-on-surface-variant font-normal">
                      Avg: {sub.rata_kelas > 0 ? sub.rata_kelas : '-'}
                    </div>
                  </th>
                ))}
                <th className="py-3.5 px-3 w-24 text-center border-l border-m3-outline-variant/30 bg-emerald-50/60 text-emerald-950 font-black">
                  Rata-rata
                </th>
                <th className="py-3.5 px-3 w-16 text-center border-l border-m3-outline-variant/30">Aksi</th>
              </tr>
            </thead>
            <tbody className="divide-y divide-m3-outline-variant/20 bg-m3-surface">
              {loading ? (
                <tr>
                  <td colSpan={6 + subjects.length} className="py-12 text-center text-m3-on-surface-variant font-semibold">
                    <div className="flex items-center justify-center gap-2">
                      <RefreshCw className="w-4 h-4 animate-spin text-m3-primary" />
                      <span>Memuat matriks rekap nilai rombel...</span>
                    </div>
                  </td>
                </tr>
              ) : filteredStudents.length === 0 ? (
                <tr>
                  <td colSpan={6 + subjects.length} className="py-10 text-center text-m3-on-surface-variant">
                    Tidak ada siswa ditemukan dalam rombel ini.
                  </td>
                </tr>
              ) : (
                filteredStudents.map((st, idx) => (
                  <GradeRecapTableRow
                    key={st.student_id}
                    student={st}
                    index={idx}
                    subjects={subjects}
                    onSelectStudent={handleSelectStudent}
                  />
                ))
              )}
            </tbody>
          </table>
        </div>
      </M3Card>

      {/* Student Detail Dialog */}
      <M3Dialog
        isOpen={!!selectedStudent}
        onClose={() => setSelectedStudent(null)}
        title={`Rincian Capaian: ${selectedStudent?.student_name || ''}`}
        maxWidth="max-w-2xl"
      >
        <div className="space-y-4">
          <div className="p-3.5 rounded-2xl bg-m3-surface-container text-xs text-m3-on-surface-variant flex items-center justify-between">
            <span>NISN: <strong className="text-m3-on-surface font-mono">{selectedStudent?.nisn || '-'}</strong></span>
            <span>Peringkat: <strong className="text-m3-on-surface">{selectedStudent?.peringkat || '-'}</strong></span>
            <span>Rata-rata: <strong className="text-emerald-700 font-bold">{selectedStudent?.rata_rata}</strong></span>
          </div>

          <div className="space-y-3 max-h-[60vh] overflow-y-auto pr-1">
            {selectedStudent &&
              subjects.map((sub) => {
                const g = selectedStudent.grades[sub.id];
                return (
                  <div
                    key={sub.id}
                    className="p-3.5 rounded-2xl bg-m3-surface border border-m3-outline-variant/30"
                  >
                    <div className="flex items-center justify-between mb-1.5">
                      <span className="font-bold text-xs text-m3-on-surface">{sub.nama}</span>
                      <span className="px-2.5 py-0.5 rounded-full font-bold text-xs bg-m3-primary-container text-m3-on-primary-container">
                        Nilai: {g?.nilai_akhir || '-'}
                      </span>
                    </div>
                    <p className="text-xs text-m3-on-surface-variant leading-relaxed italic">
                      "{g?.deskripsi_capaian || 'Belum ada deskripsi capaian kompetensi.'}"
                    </p>
                  </div>
                );
              })}
          </div>

          <div className="pt-3 border-t border-m3-outline-variant/30 flex items-center justify-between gap-2 flex-wrap">
            {selectedStudent ? (
              <M3Button
                variant="tonal"
                size="sm"
                icon={<History className="w-4 h-4" />}
                onClick={() => {
                  const id = selectedStudent.student_id;
                  setSelectedStudent(null);
                  navigate(`/students/${id}/history`);
                }}
              >
                Riwayat Sem. 1-6
              </M3Button>
            ) : (
              <span />
            )}
            <M3Button variant="text" onClick={() => setSelectedStudent(null)}>
              Tutup
            </M3Button>
          </div>
        </div>
      </M3Dialog>
    </div>
  );
};
