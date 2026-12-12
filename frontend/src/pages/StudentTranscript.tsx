import React, { useState, useEffect, useMemo } from 'react';
import { useParams, useNavigate } from 'react-router-dom';
import {
  ArrowLeft,
  Printer,
  Download,
  TrendingUp,
  BookOpen,
  Calendar,
  Award,
  AlertCircle,
  RefreshCw,
  FileSpreadsheet,
  ListChecks,
  Trophy,
  Briefcase,
  MessageSquare,
  CheckCircle2,
} from 'lucide-react';
import { reportService } from '../services/report.service';
import { isAbortError } from '../services/api';
import { StudentTranscriptData, StudentTranscriptPeriod, StudentTranscriptGrade } from '../types';
import { M3Card, M3Button } from '../components/m3';
import { Skeleton } from '../components/common/Skeleton';
import { GreetingCard, GreetingCardButton } from '../components/common/GreetingCard';

const SEMESTER_SLOTS = [
  { ke: 1, label: 'Sem. 1', sub: 'Kelas X Ganjil' },
  { ke: 2, label: 'Sem. 2', sub: 'Kelas X Genap' },
  { ke: 3, label: 'Sem. 3', sub: 'Kelas XI Ganjil' },
  { ke: 4, label: 'Sem. 4', sub: 'Kelas XI Genap' },
  { ke: 5, label: 'Sem. 5', sub: 'Kelas XII Ganjil' },
  { ke: 6, label: 'Sem. 6', sub: 'Kelas XII Genap' },
] as const;

type EventFilter = 'all' | 'final' | 'mid';
type ViewTab = 'matrix' | 'detail';

interface MatrixSubjectRow {
  subjectId: string;
  subjectNama: string;
  kelompok: string;
  kelompokNama: string;
  urutan: number;
  byPeriod: Record<string, StudentTranscriptGrade>;
  average: number;
}

export const StudentTranscript: React.FC = () => {
  const { studentId } = useParams<{ studentId: string }>();
  const navigate = useNavigate();

  const [data, setData] = useState<StudentTranscriptData | null>(null);
  const [loading, setLoading] = useState<boolean>(Boolean(studentId));
  const [error, setError] = useState<string | null>(null);
  const [eventFilter, setEventFilter] = useState<EventFilter>('all');
  const [viewTab, setViewTab] = useState<ViewTab>('matrix');
  const [downloadingSemId, setDownloadingSemId] = useState<string | null>(null);

  useEffect(() => {
    if (!studentId) return;

    const controller = new AbortController();
    const loadTranscript = async () => {
      try {
        setLoading(true);
        setError(null);
        const res = await reportService.getStudentTranscript(studentId, controller.signal);
        if (!controller.signal.aborted) {
          setData(res.transcript);
        }
      } catch (err: any) {
        if (!isAbortError(err) && !controller.signal.aborted) {
          setError(err.message || 'Gagal memuat riwayat nilai lintas semester');
        }
      } finally {
        if (!controller.signal.aborted) {
          setLoading(false);
        }
      }
    };

    loadTranscript();
    return () => controller.abort();
  }, [studentId]);

  const effectiveError = !studentId ? 'ID peserta didik tidak valid.' : error;
  const isLoading = Boolean(studentId) && loading;

  const filteredPeriods = useMemo<StudentTranscriptPeriod[]>(() => {
    if (!data?.periods) return [];
    if (eventFilter === 'all') return data.periods;
    return data.periods.filter((p) => p.jenis_rapor === eventFilter);
  }, [data, eventFilter]);

  // Group periods by semester_ke (1..6) for the 6-step timeline track
  const periodsBySlot = useMemo(() => {
    const map = new Map<number, StudentTranscriptPeriod[]>();
    for (const p of data?.periods || []) {
      const list = map.get(p.semester_ke) || [];
      list.push(p);
      map.set(p.semester_ke, list);
    }
    return map;
  }, [data]);

  // Build subject-by-period comparison matrix grouped by kelompok
  const matrixGroups = useMemo(() => {
    const subjectMap = new Map<string, MatrixSubjectRow>();
    const groupOrder: string[] = [];

    for (const period of filteredPeriods) {
      for (const g of period.grades) {
        let row = subjectMap.get(g.subject_id);
        if (!row) {
          row = {
            subjectId: g.subject_id,
            subjectNama: g.subject_nama,
            kelompok: g.kelompok || 'A',
            kelompokNama: g.kelompok_nama || `Kelompok ${g.kelompok || 'A'}`,
            urutan: g.urutan,
            byPeriod: {},
            average: 0,
          };
          subjectMap.set(g.subject_id, row);
          if (!groupOrder.includes(row.kelompokNama)) {
            groupOrder.push(row.kelompokNama);
          }
        }
        row.byPeriod[period.semester_id] = g;
      }
    }

    // Calculate per-subject average across visible periods
    for (const row of subjectMap.values()) {
      let sum = 0;
      let cnt = 0;
      for (const p of filteredPeriods) {
        const g = row.byPeriod[p.semester_id];
        if (g && !g.is_locked && g.nilai_akhir > 0) {
          sum += g.nilai_akhir;
          cnt += 1;
        }
      }
      row.average = cnt > 0 ? Math.round((sum / cnt) * 100) / 100 : 0;
    }

    const grouped = new Map<string, MatrixSubjectRow[]>();
    for (const row of subjectMap.values()) {
      const list = grouped.get(row.kelompokNama) || [];
      list.push(row);
      grouped.set(row.kelompokNama, list);
    }

    return groupOrder.map((kelompokNama) => {
      const rows = grouped.get(kelompokNama) || [];
      rows.sort((a, b) => (a.urutan !== b.urutan ? a.urutan - b.urutan : a.subjectNama.localeCompare(b.subjectNama)));
      return { kelompokNama, rows };
    });
  }, [filteredPeriods]);

  const handleDownloadPeriodPdf = async (period: StudentTranscriptPeriod) => {
    if (!data?.student) return;
    setDownloadingSemId(period.semester_id);
    try {
      await reportService.downloadStudentPDF(
        data.student.id,
        data.student.name,
        data.student.nisn || '',
        period.semester_id
      );
    } catch (err: any) {
      setError(err.message || 'Gagal mengunduh PDF rapor periode ini');
    } finally {
      setDownloadingSemId(null);
    }
  };

  if (isLoading) {
    return (
      <div className="space-y-6 max-w-7xl mx-auto pb-16">
        <Skeleton className="h-40 w-full rounded-[28px]" />
        <div className="grid grid-cols-2 sm:grid-cols-3 lg:grid-cols-6 gap-3">
          {SEMESTER_SLOTS.map((slot) => (
            <Skeleton key={slot.ke} className="h-24 rounded-2xl" />
          ))}
        </div>
        <Skeleton className="h-80 w-full rounded-2xl" />
      </div>
    );
  }

  if (effectiveError && !data) {
    return (
      <div className="max-w-xl mx-auto mt-10 space-y-4">
        <M3Card variant="outlined" className="p-8 text-center space-y-4">
          <div className="w-12 h-12 rounded-2xl bg-m3-error-container text-m3-error flex items-center justify-center mx-auto">
            <AlertCircle className="w-6 h-6" />
          </div>
          <div>
            <h2 className="text-base font-bold text-m3-on-surface">Tidak Dapat Memuat Riwayat Siswa</h2>
            <p className="text-xs text-m3-on-surface-variant mt-1">{effectiveError}</p>
          </div>
          <M3Button variant="tonal" onClick={() => navigate(-1)} icon={<ArrowLeft className="w-4 h-4" />}>
            Kembali
          </M3Button>
        </M3Card>
      </div>
    );
  }

  const student = data?.student;
  const currentRombel = data?.current_rombel;

  return (
    <div className="space-y-6 max-w-7xl mx-auto pb-16 print:p-0">
      <style>{`
        @media print {
          nav, aside, header, .no-print { display: none !important; }
          body { background: white !important; color: black !important; }
          main { padding: 0 !important; margin: 0 !important; overflow: visible !important; }
        }
      `}</style>

      {/* Header Banner */}
      <GreetingCard
        className="no-print"
        badge={`Transkrip Lintas Semester (Sem. 1 s.d. 6) • ${data?.school_name || 'SMK'}`}
        title={student?.name || 'Riwayat Akademik Siswa'}
        description={`NIS / NISN: ${student?.nis || '-'} / ${student?.nisn || '-'} • Kelas Saat Ini: ${currentRombel?.name || '-'}`}
        actions={
          <div className="flex items-center gap-2.5 flex-wrap">
            <GreetingCardButton
              variant="secondary"
              onClick={() => navigate(-1)}
              icon={<ArrowLeft className="w-4 h-4" />}
            >
              Kembali
            </GreetingCardButton>
            <GreetingCardButton
              variant="primary"
              onClick={() => window.print()}
              icon={<Printer className="w-4 h-4" />}
            >
              Cetak Ringkasan
            </GreetingCardButton>
          </div>
        }
      />

      {/* Print-only Heading */}
      <div className="hidden print:block border-b-2 border-black pb-3 mb-4">
        <h1 className="text-lg font-bold uppercase">{data?.school_name}</h1>
        <h2 className="text-sm font-bold">RIWAYAT HASIL BELAJAR LINTAS SEMESTER (SEMESTER 1 s.d. 6)</h2>
        <p className="text-xs mt-1">
          Nama: <strong>{student?.name}</strong> | NIS/NISN: {student?.nis || '-'} / {student?.nisn || '-'} | Kelas Saat Ini: {currentRombel?.name || '-'}
        </p>
      </div>

      {error && (
        <div role="alert" className="no-print p-4 rounded-2xl bg-m3-error-container text-m3-on-error-container text-xs font-semibold flex items-center justify-between gap-2">
          <div className="flex items-center gap-2">
            <AlertCircle className="w-4 h-4 text-m3-error shrink-0" />
            <span>{error}</span>
          </div>
          <button type="button" onClick={() => setError(null)} className="font-bold hover:underline cursor-pointer">
            Tutup
          </button>
        </div>
      )}

      {/* Summary KPI Row */}
      <div className="grid grid-cols-2 lg:grid-cols-4 gap-3">
        <M3Card variant="elevated" className="p-4 flex items-center gap-3">
          <div className="w-9 h-9 rounded-xl bg-blue-100 text-blue-800 flex items-center justify-center shrink-0">
            <Calendar className="w-4 h-4" />
          </div>
          <div>
            <p className="text-[10px] text-m3-on-surface-variant font-medium">Periode Tercatat</p>
            <p className="text-sm font-black text-m3-on-surface">{data?.total_periods || 0} Periode</p>
          </div>
        </M3Card>

        <M3Card variant="elevated" className="p-4 flex items-center gap-3">
          <div className="w-9 h-9 rounded-xl bg-violet-100 text-violet-800 flex items-center justify-center shrink-0">
            <CheckCircle2 className="w-4 h-4" />
          </div>
          <div>
            <p className="text-[10px] text-m3-on-surface-variant font-medium">Semester Terisi</p>
            <p className="text-sm font-black text-m3-on-surface">
              {data?.completed_semesters?.length || 0} / 6 Semester
            </p>
          </div>
        </M3Card>

        <M3Card variant="elevated" className="p-4 flex items-center gap-3">
          <div className="w-9 h-9 rounded-xl bg-emerald-100 text-emerald-800 flex items-center justify-center shrink-0">
            <TrendingUp className="w-4 h-4" />
          </div>
          <div>
            <p className="text-[10px] text-m3-on-surface-variant font-medium">Rata-rata Kumulatif</p>
            <p className="text-sm font-black text-emerald-700">
              {data && data.overall_average > 0 ? data.overall_average : '-'}
            </p>
          </div>
        </M3Card>

        <M3Card variant="elevated" className="p-4 flex items-center gap-3">
          <div className="w-9 h-9 rounded-xl bg-amber-100 text-amber-800 flex items-center justify-center shrink-0">
            <Award className="w-4 h-4" />
          </div>
          <div className="min-w-0">
            <p className="text-[10px] text-m3-on-surface-variant font-medium">Kelas Saat Ini</p>
            <p className="text-sm font-black text-m3-on-surface truncate">{currentRombel?.name || '-'}</p>
          </div>
        </M3Card>
      </div>

      {/* 6-Step Semester Progression Track (Sem. 1 -> Sem. 6) */}
      <M3Card variant="outlined" className="p-4 sm:p-5 space-y-3">
        <div className="flex items-center justify-between gap-2 flex-wrap">
          <div className="flex items-center gap-2">
            <BookOpen className="w-4 h-4 text-m3-primary" />
            <h2 className="text-xs font-bold uppercase tracking-wider text-m3-on-surface">
              Perkembangan Berjenjang (Semester 1 s.d. 6)
            </h2>
          </div>
          <span className="text-[11px] text-m3-on-surface-variant">
            Kelas X (Sem. 1-2) • Kelas XI (Sem. 3-4) • Kelas XII (Sem. 5-6)
          </span>
        </div>

        <div className="grid grid-cols-2 sm:grid-cols-3 lg:grid-cols-6 gap-2.5">
          {SEMESTER_SLOTS.map((slot) => {
            const slotPeriods = periodsBySlot.get(slot.ke) || [];
            const hasGraded = slotPeriods.some((p) => p.graded_subject_count > 0);
            const hasActive = slotPeriods.some((p) => p.is_active);
            const latestWithScore = [...slotPeriods].reverse().find((p) => p.average_score > 0);
            return (
              <div
                key={slot.ke}
                className={`p-3 rounded-2xl border transition-all space-y-1.5 ${
                  hasActive
                    ? 'bg-m3-primary-container/35 border-m3-primary/50'
                    : hasGraded
                    ? 'bg-emerald-50/60 border-emerald-300/80'
                    : 'bg-m3-surface-container-low border-m3-outline-variant/30 opacity-75'
                }`}
              >
                <div className="flex items-center justify-between gap-1">
                  <span className="text-xs font-black text-m3-on-surface">{slot.label}</span>
                  {hasActive ? (
                    <span className="text-[9px] font-bold px-1.5 py-0.5 rounded-full bg-m3-primary text-m3-on-primary">
                      Aktif
                    </span>
                  ) : hasGraded ? (
                    <CheckCircle2 className="w-3.5 h-3.5 text-emerald-600 shrink-0" />
                  ) : null}
                </div>
                <p className="text-[10px] text-m3-on-surface-variant font-medium">{slot.sub}</p>

                {slotPeriods.length > 0 ? (
                  <div className="pt-1 space-y-1">
                    <div className="flex flex-wrap gap-1">
                      {slotPeriods.map((p) => (
                        <span
                          key={p.semester_id}
                          className={`text-[9px] font-bold px-1.5 py-0.5 rounded border ${
                            p.jenis_rapor === 'final'
                              ? 'bg-violet-50 text-violet-900 border-violet-300'
                              : 'bg-sky-50 text-sky-900 border-sky-300'
                          }`}
                        >
                          {p.jenis_rapor === 'final' ? 'SAS' : 'STS'}
                          {p.average_score > 0 ? `: ${p.average_score}` : ''}
                        </span>
                      ))}
                    </div>
                    {latestWithScore && (
                      <p className="text-[10px] text-m3-on-surface-variant truncate" title={latestWithScore.rombel_name}>
                        {latestWithScore.rombel_name} ({latestWithScore.tahun_ajaran})
                      </p>
                    )}
                  </div>
                ) : (
                  <p className="text-[10px] text-m3-outline italic pt-1">Belum ada nilai</p>
                )}
              </div>
            );
          })}
        </div>
      </M3Card>

      {/* Filter & View Switcher */}
      <div className="no-print flex flex-col sm:flex-row sm:items-center justify-between gap-3 flex-wrap">
        {/* View Tabs */}
        <div className="inline-flex p-1 rounded-full bg-m3-surface-container border border-m3-outline-variant/30 gap-1">
          <button
            type="button"
            onClick={() => setViewTab('matrix')}
            className={`inline-flex items-center gap-2 px-4 py-2 rounded-full text-xs font-bold transition cursor-pointer min-h-[38px] ${
              viewTab === 'matrix'
                ? 'bg-m3-secondary-container text-m3-on-secondary-container shadow-xs'
                : 'text-m3-on-surface-variant hover:text-m3-on-surface'
            }`}
          >
            <FileSpreadsheet className="w-3.5 h-3.5" />
            <span>Matriks Transkrip</span>
          </button>
          <button
            type="button"
            onClick={() => setViewTab('detail')}
            className={`inline-flex items-center gap-2 px-4 py-2 rounded-full text-xs font-bold transition cursor-pointer min-h-[38px] ${
              viewTab === 'detail'
                ? 'bg-m3-secondary-container text-m3-on-secondary-container shadow-xs'
                : 'text-m3-on-surface-variant hover:text-m3-on-surface'
            }`}
          >
            <ListChecks className="w-3.5 h-3.5" />
            <span>Rincian per Periode ({filteredPeriods.length})</span>
          </button>
        </div>

        {/* Event Filter */}
        <div className="inline-flex p-1 rounded-full bg-m3-surface-container border border-m3-outline-variant/30 gap-1">
          {(
            [
              { id: 'all', label: 'Semua (STS & SAS)' },
              { id: 'final', label: 'Akhir Semester (SAS)' },
              { id: 'mid', label: 'Tengah Semester (STS)' },
            ] as const
          ).map((opt) => (
            <button
              key={opt.id}
              type="button"
              onClick={() => setEventFilter(opt.id)}
              className={`px-3 py-1.5 rounded-full text-[11px] font-bold transition cursor-pointer ${
                eventFilter === opt.id
                  ? 'bg-m3-primary text-m3-on-primary shadow-xs'
                  : 'text-m3-on-surface-variant hover:text-m3-on-surface'
              }`}
            >
              {opt.label}
            </button>
          ))}
        </div>
      </div>

      {/* Empty State */}
      {filteredPeriods.length === 0 ? (
        <M3Card variant="outlined" className="p-12 text-center space-y-2">
          <BookOpen className="w-10 h-10 mx-auto text-m3-outline" />
          <p className="text-sm font-bold text-m3-on-surface">Belum ada data pada filter periode ini</p>
          <p className="text-xs text-m3-on-surface-variant">
            Coba pilih filter &ldquo;Semua (STS &amp; SAS)&rdquo; atau pastikan nilai sudah diinput oleh guru pengampu.
          </p>
        </M3Card>
      ) : viewTab === 'matrix' ? (
        /* TAB 1: Cross-Semester Subject Comparison Matrix */
        <M3Card variant="elevated" className="overflow-hidden p-0">
          <div className="p-4 border-b border-m3-outline-variant/30 bg-m3-surface-container/40 flex items-center justify-between gap-2 flex-wrap">
            <div className="flex items-center gap-2">
              <FileSpreadsheet className="w-4 h-4 text-m3-primary" />
              <h3 className="text-xs font-bold uppercase tracking-wider text-m3-on-surface">
                Matriks Nilai Lintas Semester
              </h3>
            </div>
            <span className="text-[11px] text-m3-on-surface-variant">
              Menampilkan {filteredPeriods.length} periode secara kronologis
            </span>
          </div>

          <div className="overflow-x-auto">
            <table className="w-full text-left text-xs border-collapse min-w-[680px]">
              <thead>
                <tr className="bg-m3-surface-container/60 border-b border-m3-outline-variant/30 text-m3-on-surface font-bold">
                  <th className="py-3 px-4 min-w-[220px]">Mata Pelajaran</th>
                  {filteredPeriods.map((p) => (
                    <th
                      key={p.semester_id}
                      className="py-2.5 px-3 min-w-[115px] text-center border-l border-m3-outline-variant/30"
                    >
                      <div className="font-black text-m3-on-surface">Sem. {p.semester_ke}</div>
                      <div className="mt-0.5">
                        <span
                          className={`inline-block px-1.5 py-0.2 rounded text-[10px] font-bold border ${
                            p.jenis_rapor === 'final'
                              ? 'bg-violet-50 text-violet-900 border-violet-300'
                              : 'bg-sky-50 text-sky-900 border-sky-300'
                          }`}
                        >
                          {p.jenis_rapor === 'final' ? 'SAS' : 'STS'}
                        </span>
                      </div>
                      <div className="text-[10px] text-m3-on-surface-variant font-normal mt-0.5">
                        {p.tahun_ajaran} • {p.rombel_name || `Kls ${p.tingkat}`}
                      </div>
                    </th>
                  ))}
                  <th className="py-3 px-3 w-24 text-center border-l border-m3-outline-variant/30 bg-emerald-50/60 text-emerald-950 font-black">
                    Rata-rata
                  </th>
                </tr>
              </thead>
              <tbody className="divide-y divide-m3-outline-variant/20 bg-m3-surface">
                {matrixGroups.length === 0 ? (
                  <tr>
                    <td colSpan={filteredPeriods.length + 2} className="py-10 text-center text-m3-on-surface-variant">
                      Belum ada nilai mata pelajaran tercatat pada periode terpilih.
                    </td>
                  </tr>
                ) : (
                  matrixGroups.map((grp) => (
                    <React.Fragment key={grp.kelompokNama}>
                      <tr className="bg-m3-surface-container/40">
                        <td
                          colSpan={filteredPeriods.length + 2}
                          className="py-2 px-4 text-[11px] font-extrabold uppercase tracking-wider text-m3-on-surface-variant"
                        >
                          {grp.kelompokNama}
                        </td>
                      </tr>
                      {grp.rows.map((row) => (
                        <tr key={row.subjectId} className="hover:bg-m3-surface-container/25 transition-colors">
                          <td className="py-3 px-4 font-semibold text-m3-on-surface">{row.subjectNama}</td>
                          {filteredPeriods.map((p) => {
                            const g = row.byPeriod[p.semester_id];
                            const score = g?.nilai_akhir || 0;
                            return (
                              <td
                                key={p.semester_id}
                                className="py-2.5 px-3 text-center border-l border-m3-outline-variant/20"
                              >
                                {g?.is_locked ? (
                                  <span
                                    className="inline-block px-2 py-0.5 rounded-full text-[10px] font-bold bg-amber-100 text-amber-900 border border-amber-300"
                                    title="Menunggu kelengkapan input seluruh guru team teaching"
                                  >
                                    Proses
                                  </span>
                                ) : score > 0 ? (
                                  <span
                                    className={`inline-block px-2 py-0.5 rounded-full text-xs font-bold ${
                                      score >= 85
                                        ? 'bg-emerald-50 text-emerald-900 border border-emerald-200'
                                        : score >= 75
                                        ? 'bg-blue-50 text-blue-900 border border-blue-200'
                                        : 'bg-amber-50 text-amber-900 border border-amber-200'
                                    }`}
                                    title={g?.deskripsi_capaian || ''}
                                  >
                                    {score}
                                  </span>
                                ) : (
                                  <span className="text-m3-outline">-</span>
                                )}
                              </td>
                            );
                          })}
                          <td className="py-2.5 px-3 text-center border-l border-m3-outline-variant/30 bg-emerald-50/40 font-black text-emerald-900">
                            {row.average > 0 ? row.average : '-'}
                          </td>
                        </tr>
                      ))}
                    </React.Fragment>
                  ))
                )}

                {/* Summary Rows: Period Average & Attendance */}
                <tr className="bg-m3-surface-container/70 font-black border-t-2 border-m3-outline-variant/40">
                  <td className="py-3 px-4 text-m3-on-surface">Rata-rata Nilai Periode</td>
                  {filteredPeriods.map((p) => (
                    <td
                      key={p.semester_id}
                      className="py-3 px-3 text-center border-l border-m3-outline-variant/30 text-emerald-800"
                    >
                      {p.average_score > 0 ? p.average_score : '-'}
                    </td>
                  ))}
                  <td className="py-3 px-3 text-center border-l border-m3-outline-variant/30 bg-emerald-100/70 text-emerald-950">
                    {data && data.overall_average > 0 ? data.overall_average : '-'}
                  </td>
                </tr>
                <tr className="bg-m3-surface-container/30 text-[11px] text-m3-on-surface-variant">
                  <td className="py-2.5 px-4 font-semibold">Ketidakhadiran (S / I / A)</td>
                  {filteredPeriods.map((p) => (
                    <td
                      key={p.semester_id}
                      className="py-2.5 px-3 text-center border-l border-m3-outline-variant/20 font-mono"
                    >
                      {p.attendance
                        ? `${p.attendance.sakit} / ${p.attendance.izin} / ${p.attendance.tanpa_keterangan}`
                        : '-'}
                    </td>
                  ))}
                  <td className="py-2.5 px-3 text-center border-l border-m3-outline-variant/20">-</td>
                </tr>
              </tbody>
            </table>
          </div>
        </M3Card>
      ) : (
        /* TAB 2: Detailed Cards per Period */
        <div className="space-y-5">
          {filteredPeriods.map((period) => (
            <M3Card key={period.semester_id} variant="elevated" className="overflow-hidden p-0">
              <div className="p-4 sm:p-5 border-b border-m3-outline-variant/30 bg-m3-surface-container/50 flex flex-col sm:flex-row sm:items-center justify-between gap-3">
                <div className="space-y-1">
                  <div className="flex items-center gap-2 flex-wrap">
                    <span className="text-sm font-black text-m3-on-surface">
                      Semester {period.semester_display}
                    </span>
                    <span
                      className={`px-2.5 py-0.5 rounded-full text-[11px] font-bold border ${
                        period.jenis_rapor === 'final'
                          ? 'bg-violet-50 text-violet-950 border-violet-300'
                          : 'bg-sky-50 text-sky-950 border-sky-300'
                      }`}
                    >
                      {period.jenis_rapor_label}
                    </span>
                    {period.is_active && (
                      <span className="px-2 py-0.5 rounded-full text-[10px] font-bold bg-emerald-100 text-emerald-900 border border-emerald-300">
                        Periode Aktif
                      </span>
                    )}
                  </div>
                  <p className="text-xs text-m3-on-surface-variant">
                    TA {period.tahun_ajaran} • Kelas {period.rombel_name || `Tingkat ${period.tingkat}`} ({period.fase}) • Rata-rata:{' '}
                    <strong className="text-emerald-700">{period.average_score > 0 ? period.average_score : '-'}</strong>
                  </p>
                </div>

                <div className="no-print flex items-center gap-2 shrink-0">
                  <M3Button
                    variant="outlined"
                    size="sm"
                    onClick={() => handleDownloadPeriodPdf(period)}
                    disabled={downloadingSemId !== null}
                    icon={
                      downloadingSemId === period.semester_id ? (
                        <RefreshCw className="w-3.5 h-3.5 animate-spin" />
                      ) : (
                        <Download className="w-3.5 h-3.5" />
                      )
                    }
                  >
                    {downloadingSemId === period.semester_id ? 'Merender PDF...' : 'Unduh PDF Rapor'}
                  </M3Button>
                </div>
              </div>

              <div className="p-4 sm:p-5 space-y-4">
                {/* Grades List */}
                {period.grades.length > 0 ? (
                  <div className="grid grid-cols-1 md:grid-cols-2 gap-3">
                    {period.grades.map((g) => (
                      <div
                        key={g.subject_id}
                        className="p-3.5 rounded-2xl bg-m3-surface border border-m3-outline-variant/30 space-y-1.5"
                      >
                        <div className="flex items-start justify-between gap-2">
                          <div className="min-w-0">
                            <p className="font-bold text-xs text-m3-on-surface">{g.subject_nama}</p>
                            <p className="text-[10px] text-m3-on-surface-variant">{g.kelompok_nama}</p>
                          </div>
                          <span
                            className={`px-2.5 py-0.5 rounded-full font-bold text-xs shrink-0 ${
                              g.is_locked
                                ? 'bg-amber-100 text-amber-900 border border-amber-300'
                                : 'bg-m3-primary-container text-m3-on-primary-container'
                            }`}
                          >
                            {g.is_locked ? 'Proses' : g.nilai_akhir > 0 ? g.nilai_akhir : '-'}
                          </span>
                        </div>
                        <p className="text-[11px] text-m3-on-surface-variant leading-relaxed italic">
                          &ldquo;{g.deskripsi_capaian || 'Belum ada deskripsi capaian kompetensi.'}&rdquo;
                        </p>
                      </div>
                    ))}
                  </div>
                ) : (
                  <p className="text-xs text-m3-on-surface-variant italic">
                    Belum ada nilai mata pelajaran pada periode ini.
                  </p>
                )}

                {/* Attendance, Extracurricular, Wali Note & PKL */}
                <div className="grid grid-cols-1 md:grid-cols-3 gap-3 pt-2 border-t border-m3-outline-variant/20 text-xs">
                  <div className="p-3 rounded-2xl bg-m3-surface-container-low border border-m3-outline-variant/20 space-y-1">
                    <p className="font-bold text-m3-on-surface flex items-center gap-1.5">
                      <Calendar className="w-3.5 h-3.5 text-m3-primary" /> Ketidakhadiran
                    </p>
                    {period.attendance ? (
                      <p className="text-[11px] text-m3-on-surface-variant">
                        Sakit: <strong>{period.attendance.sakit}</strong> • Izin: <strong>{period.attendance.izin}</strong> • Alpa:{' '}
                        <strong>{period.attendance.tanpa_keterangan}</strong>
                      </p>
                    ) : (
                      <p className="text-[11px] text-m3-outline italic">Belum tercatat</p>
                    )}
                  </div>

                  <div className="p-3 rounded-2xl bg-m3-surface-container-low border border-m3-outline-variant/20 space-y-1">
                    <p className="font-bold text-m3-on-surface flex items-center gap-1.5">
                      <Trophy className="w-3.5 h-3.5 text-m3-primary" /> Ekstrakurikuler
                    </p>
                    {period.extracurriculars.length > 0 ? (
                      <ul className="space-y-0.5 text-[11px] text-m3-on-surface-variant">
                        {period.extracurriculars.map((ek, i) => (
                          <li key={i}>
                            <strong>{ek.nama_ekskul}</strong> ({ek.predikat})
                          </li>
                        ))}
                      </ul>
                    ) : (
                      <p className="text-[11px] text-m3-outline italic">Tidak ada data ekskul</p>
                    )}
                  </div>

                  <div className="p-3 rounded-2xl bg-m3-surface-container-low border border-m3-outline-variant/20 space-y-1">
                    <p className="font-bold text-m3-on-surface flex items-center gap-1.5">
                      <MessageSquare className="w-3.5 h-3.5 text-m3-primary" /> Catatan Wali Kelas
                    </p>
                    <p className="text-[11px] text-m3-on-surface-variant leading-relaxed">
                      {period.wali_note ? `"${period.wali_note}"` : <span className="text-m3-outline italic">Belum ada catatan</span>}
                    </p>
                  </div>
                </div>

                {period.pkl && (
                  <div className="p-3.5 rounded-2xl bg-indigo-50/70 border border-indigo-200 text-xs flex flex-col sm:flex-row sm:items-center justify-between gap-2">
                    <div className="space-y-0.5">
                      <p className="font-bold text-indigo-950 flex items-center gap-1.5">
                        <Briefcase className="w-3.5 h-3.5 text-indigo-700" />
                        Praktik Kerja Lapangan (PKL): {period.pkl.dudika_nama}
                      </p>
                      {period.pkl.deskripsi_capaian && (
                        <p className="text-[11px] text-indigo-900/90 leading-relaxed">
                          {period.pkl.deskripsi_capaian}
                        </p>
                      )}
                    </div>
                    <span className="px-3 py-1 rounded-full font-black text-xs bg-indigo-700 text-white shrink-0 self-start sm:self-center">
                      Nilai PKL: {period.pkl.nilai_akhir}
                    </span>
                  </div>
                )}
              </div>
            </M3Card>
          ))}
        </div>
      )}
    </div>
  );
};
