import React, { useState, useEffect, useCallback, useMemo, useRef } from 'react';
import {
  Briefcase,
  Save,
  RefreshCw,
  CheckCircle2,
  AlertCircle,
  FileText,
  Building2,
  UserCheck,
} from 'lucide-react';
import { pklService } from '../services/pkl.service';
import { isAbortError } from '../services/api';
import { useAuth } from '../context/AuthContext';
import { PklGroup, PklLearningObjective, PklStudentGradeRow } from '../types';
import { M3Button, M3Card } from '../components/m3';
import { Skeleton } from '../components/common/Skeleton';
import { ActiveSemesterBanner } from '../components/common/ActiveSemesterBanner';

interface PklStudentGradeCardProps {
  row: PklStudentGradeRow;
  index: number;
  tps: PklLearningObjective[];
  onUpdateField: (
    studentId: string,
    field: 'nilai_akhir' | 'deskripsi_capaian' | 'kokurikuler' | 'catatan_pembimbing',
    value: string | number
  ) => void;
  onToggleTp: (studentId: string, tpId: string) => void;
  onCheckAllTps: (studentId: string, achieved: boolean) => void;
}

const PklStudentGradeCard: React.FC<PklStudentGradeCardProps> = React.memo(
  ({ row, index, tps, onUpdateField, onToggleTp, onCheckAllTps }) => {
    const scoreByTpId = useMemo(() => {
      const map = new Map<string, number>();
      for (let i = 0; i < row.tp_scores.length; i += 1) {
        map.set(row.tp_scores[i].pkl_learning_objective_id, row.tp_scores[i].nilai);
      }
      return map;
    }, [row.tp_scores]);

    return (
      <M3Card variant="elevated" className="p-4 sm:p-5 space-y-4">
        <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-3 pb-3 border-b border-m3-outline-variant/30">
          <div>
            <h3 className="text-sm font-bold text-m3-on-surface">
              {index + 1}. {row.student_name}
            </h3>
            <p className="text-xs text-m3-on-surface-variant">
              Kelas {row.rombel_name || '-'} | NIS/NISN: {row.nis || '-'} / {row.nisn || '-'}
            </p>
          </div>

          <div className="flex items-center gap-3">
            <label className="flex items-center gap-2 text-xs font-bold text-m3-on-surface">
              Nilai Akhir:
              <input
                type="number"
                min={0}
                max={100}
                step="1"
                value={row.nilai_akhir || ''}
                onChange={(e) =>
                  onUpdateField(
                    row.student_id,
                    'nilai_akhir',
                    e.target.value === '' ? 0 : Math.min(100, Math.max(0, Number(e.target.value)))
                  )
                }
                placeholder="0-100"
                className="w-24 min-h-[44px] text-center font-bold text-sm rounded-xl bg-m3-surface border border-m3-outline-variant focus:border-m3-primary focus-visible:ring-2 focus-visible:ring-m3-primary/40 outline-none"
              />
            </label>
          </div>
        </div>

        {/* 4 Elemen TP PKL Checkboxes */}
        <div className="space-y-2">
          <div className="flex items-center justify-between gap-2">
            <p className="text-xs font-bold text-m3-on-surface">
              Ketercapaian Tujuan Pembelajaran PKL ({tps.length} Elemen)
            </p>
            <div className="flex items-center gap-2 text-[11px]">
              <button
                type="button"
                onClick={() => onCheckAllTps(row.student_id, true)}
                className="font-semibold text-m3-primary hover:underline cursor-pointer"
              >
                Centang Semua
              </button>
              <span className="text-m3-outline">|</span>
              <button
                type="button"
                onClick={() => onCheckAllTps(row.student_id, false)}
                className="font-semibold text-m3-on-surface-variant hover:underline cursor-pointer"
              >
                Kosongkan
              </button>
            </div>
          </div>

          <div className="grid grid-cols-1 md:grid-cols-2 gap-2">
            {tps.map((tp) => {
              const checked = (scoreByTpId.get(tp.id) || 0) >= 1;
              return (
                <label
                  key={tp.id}
                  className={`flex items-start gap-2.5 p-3 rounded-xl border text-xs cursor-pointer transition-colors ${
                    checked
                      ? 'bg-emerald-50/70 border-emerald-300'
                      : 'bg-m3-surface-container-low border-m3-outline-variant/30 hover:bg-m3-surface-container'
                  }`}
                >
                  <input
                    type="checkbox"
                    checked={checked}
                    onChange={() => onToggleTp(row.student_id, tp.id)}
                    className="mt-0.5 w-4 h-4 rounded accent-m3-primary shrink-0"
                  />
                  <div className="min-w-0">
                    <span className="font-bold text-m3-on-surface block">{tp.elemen}</span>
                    <span className="text-[11px] text-m3-on-surface-variant leading-snug block mt-0.5">
                      {tp.deskripsi}
                    </span>
                  </div>
                </label>
              );
            })}
          </div>
        </div>

        {/* Capaian Kompetensi & Kokurikuler */}
        <div className="grid grid-cols-1 lg:grid-cols-2 gap-3">
          <div className="flex flex-col gap-1">
            <label className="text-xs font-semibold text-m3-on-surface-variant">
              Capaian Kompetensi (Tampil di Rapor PKL)
            </label>
            <textarea
              rows={3}
              value={row.deskripsi_capaian}
              onChange={(e) => onUpdateField(row.student_id, 'deskripsi_capaian', e.target.value)}
              placeholder="Klik 'Susun Capaian Otomatis' di kanan atas atau tulis narasi capaian secara manual..."
              className="w-full rounded-xl bg-m3-surface text-m3-on-surface text-xs p-3 border border-m3-outline-variant focus:border-m3-primary focus-visible:ring-2 focus-visible:ring-m3-primary/40 outline-none"
            />
          </div>

          <div className="flex flex-col gap-1">
            <label className="text-xs font-semibold text-m3-on-surface-variant">
              Kokurikuler (Opsional, Tampil di Rapor PKL)
            </label>
            <textarea
              rows={3}
              value={row.kokurikuler}
              onChange={(e) => onUpdateField(row.student_id, 'kokurikuler', e.target.value)}
              placeholder="Opsional: catatan kegiatan kokurikuler siswa pada semester ini..."
              className="w-full rounded-xl bg-m3-surface text-m3-on-surface text-xs p-3 border border-m3-outline-variant focus:border-m3-primary focus-visible:ring-2 focus-visible:ring-m3-primary/40 outline-none"
            />
          </div>
        </div>
      </M3Card>
    );
  }
);
PklStudentGradeCard.displayName = 'PklStudentGradeCard';

export const PklGradeInput: React.FC = () => {
  const { activeSemester } = useAuth();
  const [groups, setGroups] = useState<PklGroup[]>([]);
  const [selectedGroupId, setSelectedGroupId] = useState<string>('');
  const [activeGroup, setActiveGroup] = useState<PklGroup | null>(null);
  const [tps, setTps] = useState<PklLearningObjective[]>([]);
  const [rows, setRows] = useState<PklStudentGradeRow[]>([]);

  const [isLoadingGroups, setIsLoadingGroups] = useState(true);
  const [isLoadingSheet, setIsLoadingSheet] = useState(false);
  const [isSaving, setIsSaving] = useState(false);
  const [isGenerating, setIsGenerating] = useState(false);
  const [hasUnsaved, setHasUnsaved] = useState(false);
  const [errorMsg, setErrorMsg] = useState<string | null>(null);
  const [successMsg, setSuccessMsg] = useState<string | null>(null);

  const activeGroupIdRef = useRef<string>('');
  const editVersionRef = useRef<number>(0);

  useEffect(() => {
    activeGroupIdRef.current = selectedGroupId;
  }, [selectedGroupId]);

  const loadMyGroups = useCallback(async (silent = false) => {
    if (!silent) {
      setIsLoadingGroups(true);
    }
    setErrorMsg(null);
    try {
      const res = await pklService.getMyGroups();
      const list = res.groups || [];
      setGroups(list);
      if (list.length > 0) {
        setSelectedGroupId((prev) => (prev && list.some((g) => g.id === prev) ? prev : list[0].id));
      } else {
        setSelectedGroupId('');
      }
    } catch (err: any) {
      if (!isAbortError(err)) {
        setErrorMsg(err.message || 'Gagal memuat daftar kelompok bimbingan PKL');
      }
    } finally {
      if (!silent) {
        setIsLoadingGroups(false);
      }
    }
  }, []);

  useEffect(() => {
    loadMyGroups();
  }, [loadMyGroups]);

  useEffect(() => {
    if (!selectedGroupId) return;
    const controller = new AbortController();
    const targetGroupId = selectedGroupId;

    const run = async () => {
      setIsLoadingSheet(true);
      setErrorMsg(null);
      try {
        const res = await pklService.getGroupGrades(targetGroupId, controller.signal);
        if (controller.signal.aborted || activeGroupIdRef.current !== targetGroupId) return;
        editVersionRef.current += 1;
        setActiveGroup(res.group);
        setTps(res.learning_objectives || []);
        setRows(res.students || []);
        setHasUnsaved(false);
      } catch (err: any) {
        if (!isAbortError(err) && !controller.signal.aborted) {
          setErrorMsg(err.message || 'Gagal memuat lembar penilaian PKL');
        }
      } finally {
        if (!controller.signal.aborted) {
          setIsLoadingSheet(false);
        }
      }
    };
    run();
    return () => {
      controller.abort();
    };
  }, [selectedGroupId]);

  const updateRowField = useCallback(
    (
      studentId: string,
      field: 'nilai_akhir' | 'deskripsi_capaian' | 'kokurikuler' | 'catatan_pembimbing',
      value: string | number
    ) => {
      editVersionRef.current += 1;
      setRows((prev) =>
        prev.map((r) => (r.student_id === studentId ? { ...r, [field]: value } : r))
      );
      setHasUnsaved(true);
    },
    []
  );

  const toggleTpCheck = useCallback((studentId: string, tpId: string) => {
    editVersionRef.current += 1;
    setRows((prev) =>
      prev.map((r) => {
        if (r.student_id !== studentId) return r;
        const updatedScores = r.tp_scores.map((ts) =>
          ts.pkl_learning_objective_id === tpId ? { ...ts, nilai: ts.nilai >= 1 ? 0 : 1 } : ts
        );
        return { ...r, tp_scores: updatedScores };
      })
    );
    setHasUnsaved(true);
  }, []);

  const checkAllTpsForStudent = useCallback((studentId: string, achieved: boolean) => {
    editVersionRef.current += 1;
    setRows((prev) =>
      prev.map((r) => {
        if (r.student_id !== studentId) return r;
        return {
          ...r,
          tp_scores: r.tp_scores.map((ts) => ({ ...ts, nilai: achieved ? 1 : 0 })),
        };
      })
    );
    setHasUnsaved(true);
  }, []);

  const handleGenerateDescriptions = async () => {
    if (!selectedGroupId || rows.length === 0) return;
    const targetGroupId = selectedGroupId;
    setIsGenerating(true);
    setErrorMsg(null);
    try {
      const res = await pklService.generateDescriptions(
        targetGroupId,
        rows.map((r) => ({
          student_id: r.student_id,
          nilai_akhir: Number(r.nilai_akhir) || 0,
          tp_scores: r.tp_scores.map((ts) => ({
            pkl_learning_objective_id: ts.pkl_learning_objective_id,
            nilai: ts.nilai,
          })),
        }))
      );
      if (activeGroupIdRef.current !== targetGroupId) return;
      editVersionRef.current += 1;
      setRows((prev) =>
        prev.map((r) => ({
          ...r,
          deskripsi_capaian: res.descriptions[r.student_id] || r.deskripsi_capaian,
        }))
      );
      setHasUnsaved(true);
      setSuccessMsg('Deskripsi Capaian Kompetensi PKL berhasil disusun otomatis. Periksa lalu klik Simpan.');
      setTimeout(() => setSuccessMsg(null), 5000);
    } catch (err: any) {
      if (activeGroupIdRef.current === targetGroupId) {
        setErrorMsg(err.message || 'Gagal menyusun deskripsi capaian kompetensi');
      }
    } finally {
      setIsGenerating(false);
    }
  };

  const handleSave = async () => {
    if (!selectedGroupId || rows.length === 0) return;
    const targetGroupId = selectedGroupId;
    const saveVersion = editVersionRef.current;
    setIsSaving(true);
    setErrorMsg(null);
    setSuccessMsg(null);
    try {
      const res = await pklService.saveGroupGrades(targetGroupId, {
        grades: rows.map((r) => ({
          student_id: r.student_id,
          nilai_akhir: Number(r.nilai_akhir) || 0,
          deskripsi_capaian: r.deskripsi_capaian,
          kokurikuler: r.kokurikuler,
          catatan_pembimbing: r.catatan_pembimbing,
          tp_scores: r.tp_scores.map((ts) => ({
            pkl_learning_objective_id: ts.pkl_learning_objective_id,
            nilai: ts.nilai,
          })),
        })),
      });
      if (activeGroupIdRef.current === targetGroupId && editVersionRef.current === saveVersion) {
        setHasUnsaved(false);
      }
      setSuccessMsg(res.message);
      setTimeout(() => setSuccessMsg(null), 5000);
      await loadMyGroups(true);
    } catch (err: any) {
      setErrorMsg(err.message || 'Gagal menyimpan nilai PKL');
    } finally {
      setIsSaving(false);
    }
  };

  if (isLoadingGroups) {
    return (
      <div className="space-y-6 max-w-6xl mx-auto pb-12">
        <Skeleton className="h-12 w-72 rounded-xl" />
        <Skeleton className="h-28 w-full rounded-2xl" />
        <Skeleton className="h-72 w-full rounded-2xl" />
      </div>
    );
  }

  return (
    <div className="space-y-6 max-w-6xl mx-auto pb-12">
      {/* Header */}
      <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-4">
        <div className="flex items-center gap-3">
          <div className="w-11 h-11 rounded-2xl bg-m3-primary/10 text-m3-primary flex items-center justify-center shrink-0">
            <Briefcase className="w-5 h-5" />
          </div>
          <div>
            <h1 className="text-xl sm:text-2xl font-black text-m3-on-surface tracking-tight">
              Input Nilai PKL
            </h1>
            <p className="text-xs text-m3-on-surface-variant">
              Hanya menampilkan kelompok dan peserta didik bimbingan PKL Anda sendiri pada semester aktif.
            </p>
          </div>
        </div>

        {selectedGroupId && rows.length > 0 && (
          <div className="flex flex-wrap items-center gap-2">
            <M3Button
              variant="tonal"
              size="sm"
              onClick={handleGenerateDescriptions}
              disabled={isGenerating || isSaving}
              icon={<FileText className="w-4 h-4" />}
            >
              {isGenerating ? 'Menyusun...' : 'Susun Capaian Otomatis'}
            </M3Button>
            <M3Button
              variant="filled"
              size="sm"
              onClick={handleSave}
              disabled={isSaving}
              icon={isSaving ? <RefreshCw className="w-4 h-4 animate-spin" /> : <Save className="w-4 h-4" />}
            >
              {isSaving ? 'Menyimpan...' : hasUnsaved ? 'Simpan Perubahan' : 'Simpan Nilai PKL'}
            </M3Button>
          </div>
        )}
      </div>

      {/* Active Period Banner */}
      <ActiveSemesterBanner semester={activeSemester} context="pkl" />

      {/* Feedback Alerts */}
      {errorMsg && (
        <div role="alert" className="p-3.5 rounded-2xl bg-rose-50 border border-rose-200 text-rose-900 text-xs font-semibold flex items-center gap-2.5">
          <AlertCircle className="w-4 h-4 text-rose-600 shrink-0" />
          <span>{errorMsg}</span>
        </div>
      )}
      {successMsg && (
        <div role="status" className="p-3.5 rounded-2xl bg-emerald-50 border border-emerald-200 text-emerald-900 text-xs font-semibold flex items-center gap-2.5">
          <CheckCircle2 className="w-4 h-4 text-emerald-600 shrink-0" />
          <span>{successMsg}</span>
        </div>
      )}

      {groups.length === 0 ? (
        <M3Card variant="elevated" className="p-10 text-center space-y-2">
          <Briefcase className="w-10 h-10 text-m3-outline mx-auto" />
          <p className="text-sm font-bold text-m3-on-surface">Belum ada kelompok bimbingan PKL</p>
          <p className="text-xs text-m3-on-surface-variant max-w-md mx-auto">
            Akun Anda belum ditugaskan sebagai guru pembimbing PKL pada semester aktif. Hubungi Admin atau K3 jurusan terkait.
          </p>
        </M3Card>
      ) : (
        <>
          {/* Group Switcher */}
          <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-3">
            {groups.map((grp) => {
              const active = grp.id === selectedGroupId;
              const complete = grp.member_count > 0 && grp.graded_count >= grp.member_count;
              return (
                <button
                  key={grp.id}
                  type="button"
                  onClick={() => setSelectedGroupId(grp.id)}
                  className={`text-left p-4 rounded-2xl border transition-all cursor-pointer focus-visible:ring-2 focus-visible:ring-m3-primary/40 outline-none ${
                    active
                      ? 'bg-m3-secondary-container/70 border-m3-primary shadow-xs'
                      : 'bg-m3-surface border-m3-outline-variant/40 hover:bg-m3-surface-container-low'
                  }`}
                >
                  <div className="flex items-start justify-between gap-2">
                    <span className="text-[10px] font-bold uppercase tracking-wider px-2 py-0.5 rounded bg-m3-surface text-m3-primary border border-m3-outline-variant/40">
                      {grp.jurusan_kode}
                    </span>
                    <span
                      className={`text-[11px] font-bold px-2 py-0.5 rounded ${
                        complete ? 'bg-emerald-100 text-emerald-900' : 'bg-amber-100 text-amber-900'
                      }`}
                    >
                      {grp.graded_count}/{grp.member_count} dinilai
                    </span>
                  </div>
                  <p className="text-sm font-bold text-m3-on-surface mt-2 truncate">
                    {grp.dudika?.nama || 'DUDIKA'}
                  </p>
                  <p className="text-[11px] text-m3-on-surface-variant mt-0.5 truncate">
                    Tutor DUDIKA: {grp.tutor_dudika_nama}
                  </p>
                </button>
              );
            })}
          </div>

          {/* Active Group Info */}
          {activeGroup && (
            <M3Card variant="filled" className="p-4 flex flex-col sm:flex-row sm:items-center justify-between gap-3">
              <div className="flex flex-wrap items-center gap-x-6 gap-y-2 text-xs">
                <div className="flex items-center gap-2">
                  <Building2 className="w-4 h-4 text-m3-primary shrink-0" />
                  <div>
                    <span className="text-[10px] text-m3-on-surface-variant block">Tempat DUDIKA</span>
                    <strong className="text-m3-on-surface">{activeGroup.dudika?.nama}</strong>
                  </div>
                </div>
                <div className="flex items-center gap-2">
                  <UserCheck className="w-4 h-4 text-m3-primary shrink-0" />
                  <div>
                    <span className="text-[10px] text-m3-on-surface-variant block">Tutor DUDIKA</span>
                    <strong className="text-m3-on-surface">{activeGroup.tutor_dudika_nama}</strong>
                  </div>
                </div>
              </div>
              {(activeGroup.tanggal_mulai || activeGroup.tanggal_selesai) && (
                <span className="text-xs font-medium text-m3-on-surface-variant">
                  Periode: {activeGroup.tanggal_mulai || '-'} s.d. {activeGroup.tanggal_selesai || '-'}
                </span>
              )}
            </M3Card>
          )}

          {/* Student Grading Cards */}
          {isLoadingSheet ? (
            <div className="space-y-3">
              <Skeleton className="h-44 w-full rounded-2xl" />
              <Skeleton className="h-44 w-full rounded-2xl" />
            </div>
          ) : rows.length === 0 ? (
            <M3Card variant="elevated" className="p-8 text-center text-xs text-m3-on-surface-variant">
              Kelompok ini belum memiliki anggota siswa.
            </M3Card>
          ) : (
            <div className="space-y-4">
              {rows.map((row, index) => (
                <PklStudentGradeCard
                  key={row.student_id}
                  row={row}
                  index={index}
                  tps={tps}
                  onUpdateField={updateRowField}
                  onToggleTp={toggleTpCheck}
                  onCheckAllTps={checkAllTpsForStudent}
                />
              ))}

              <div className="flex items-center justify-end gap-2 pt-2">
                <M3Button
                  variant="filled"
                  onClick={handleSave}
                  disabled={isSaving}
                  icon={isSaving ? <RefreshCw className="w-4 h-4 animate-spin" /> : <Save className="w-4 h-4" />}
                >
                  {isSaving ? 'Menyimpan...' : 'Simpan Semua Nilai PKL'}
                </M3Button>
              </div>
            </div>
          )}
        </>
      )}
    </div>
  );
};
