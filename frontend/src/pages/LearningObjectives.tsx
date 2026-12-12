import React, { useState, useEffect, useMemo, useCallback, useRef } from 'react';
import { useSearchParams, Link, useNavigate } from 'react-router-dom';
import {
  Target,
  Plus,
  Edit2,
  Trash2,
  BookOpen,
  ArrowRight,
  AlertCircle,
  CheckCircle2,
  Search,
  Sparkles,
  HelpCircle,
  Loader2,
  RefreshCw,
  X,
  Layers,
} from 'lucide-react';
import { useAuth } from '../context/AuthContext';
import { masterService } from '../services/master.service';
import { isAbortError } from '../services/api';
import { LearningObjective, TeachingAssignment, Rombel } from '../types';
import { M3Button, M3Card, M3TextField, M3Dialog } from '../components/m3';

export const resolveTingkat = (tingkat?: number, rombelName?: string): number => {
  if (tingkat && tingkat >= 10 && tingkat <= 13) return tingkat;
  if (rombelName) {
    const trimmed = rombelName.trim().toUpperCase();
    if (trimmed.startsWith('XII') || trimmed.startsWith('12')) return 12;
    if (trimmed.startsWith('XI') || trimmed.startsWith('11')) return 11;
    if (trimmed.startsWith('X') || trimmed.startsWith('10')) return 10;
  }
  return 10;
};

export const getFaseFromTingkat = (tingkat: number): string => {
  if (tingkat === 10) return 'Fase E';
  if (tingkat >= 11) return 'Fase F';
  return 'Fase E';
};

export interface SubjectLevelItem {
  key: string; // `${subjectId}_${tingkat}`
  subjectId: string;
  subjectNama: string;
  kelompok: string;
  tingkat: number;
  fase: string;
  rombelNames: string[];
  rombelIds: string[];
}

export const LearningObjectives: React.FC = () => {
  const { user } = useAuth();
  const isAdmin = user?.role === 'admin';
  const navigate = useNavigate();
  const [searchParams, setSearchParams] = useSearchParams();

  // State
  const [items, setItems] = useState<SubjectLevelItem[]>([]);
  const [selectedKey, setSelectedKey] = useState<string>('');
  const [selectedSubjectId, setSelectedSubjectId] = useState<string>('');
  const [selectedTingkat, setSelectedTingkat] = useState<number>(10);
  const [tps, setTps] = useState<LearningObjective[]>([]);
  const [loadingSubjects, setLoadingSubjects] = useState<boolean>(true);
  const [loadingTps, setLoadingTps] = useState<boolean>(false);
  const [searchSubject, setSearchSubject] = useState<string>('');

  // Status banners
  const [statusBanner, setStatusBanner] = useState<{
    type: 'success' | 'error';
    message: string;
  } | null>(null);

  // Form state for Add / Edit TP
  const [isDialogOpen, setIsDialogOpen] = useState<boolean>(false);
  const [editingTp, setEditingTp] = useState<LearningObjective | null>(null);
  const [kodeTp, setKodeTp] = useState<string>('');
  const [deskripsi, setDeskripsi] = useState<string>('');
  const [urutan, setUrutan] = useState<number>(1);
  const [submitting, setSubmitting] = useState<boolean>(false);

  // Delete Dialog state
  const [deletingTp, setDeletingTp] = useState<LearningObjective | null>(null);
  const [isDeleting, setIsDeleting] = useState<boolean>(false);

  const showBanner = (type: 'success' | 'error', message: string) => {
    setStatusBanner({ type, message });
    setTimeout(() => {
      setStatusBanner(null);
    }, 5000);
  };

  // Capture initial URL selection once so clicking subjects does not trigger master-data refetch
  const initialQueryRef = useRef({
    subjectId: searchParams.get('subjectId'),
    tingkat: searchParams.get('tingkat') ? Number(searchParams.get('tingkat')) : undefined,
  });

  const applyInitialSelection = useCallback(
    (list: SubjectLevelItem[]) => {
      if (list.length === 0) {
        setSelectedKey('');
        setSelectedSubjectId('');
        setSelectedTingkat(10);
        return;
      }

      const { subjectId: querySubId, tingkat: queryTingkat } = initialQueryRef.current;

      let target: SubjectLevelItem | undefined;
      if (querySubId && queryTingkat) {
        target = list.find((it) => it.subjectId === querySubId && it.tingkat === queryTingkat);
      }
      if (!target && querySubId) {
        target = list.find((it) => it.subjectId === querySubId);
      }
      if (!target) {
        target = list[0];
      }

      setSelectedKey(target.key);
      setSelectedSubjectId(target.subjectId);
      setSelectedTingkat(target.tingkat);
      setSearchParams({ subjectId: target.subjectId, tingkat: String(target.tingkat) }, { replace: true });
    },
    [setSearchParams]
  );

  // 1. Fetch available subjects partitioned by class level (Tingkat) once per role
  useEffect(() => {
    const controller = new AbortController();
    const fetchSubjects = async () => {
      try {
        setLoadingSubjects(true);
        if (isAdmin) {
          const [subRes, assignRes, rombelRes] = await Promise.all([
            masterService.getSubjects(controller.signal),
            masterService.getTeachingAssignments(controller.signal).catch(() => ({ assignments: [] as TeachingAssignment[] })),
            masterService.getRombels(controller.signal).catch(() => ({ rombels: [] as Rombel[] })),
          ]);
          if (controller.signal.aborted) return;

          const subjectsList = subRes.subjects || [];
          const assignments: TeachingAssignment[] = assignRes.assignments || [];
          const rombels: Rombel[] = rombelRes.rombels || [];

          const schoolTingkats = Array.from(
            new Set(rombels.map((r) => resolveTingkat(r.tingkat, r.name)))
          ).sort((a, b) => a - b);
          if (schoolTingkats.length === 0) schoolTingkats.push(10, 11, 12);

          const itemMap = new Map<string, SubjectLevelItem>();

          assignments.forEach((a) => {
            if (!a.subject) return;
            const tingkat = resolveTingkat(a.rombel?.tingkat, a.rombel?.name);
            const key = `${a.subject.id}_${tingkat}`;
            const rombelName = a.rombel?.name || '';
            const rombelId = a.rombel?.id || '';

            if (!itemMap.has(key)) {
              itemMap.set(key, {
                key,
                subjectId: a.subject.id,
                subjectNama: a.subject.nama,
                kelompok: a.subject.kelompok || 'B',
                tingkat,
                fase: getFaseFromTingkat(tingkat),
                rombelNames: rombelName ? [rombelName] : [],
                rombelIds: rombelId ? [rombelId] : [],
              });
            } else {
              const cur = itemMap.get(key)!;
              if (rombelName && !cur.rombelNames.includes(rombelName)) {
                cur.rombelNames.push(rombelName);
              }
              if (rombelId && !cur.rombelIds.includes(rombelId)) {
                cur.rombelIds.push(rombelId);
              }
            }
          });

          subjectsList.forEach((sub) => {
            const hasAny = schoolTingkats.some((t) => itemMap.has(`${sub.id}_${t}`));
            if (!hasAny) {
              schoolTingkats.forEach((t) => {
                const key = `${sub.id}_${t}`;
                if (!itemMap.has(key)) {
                  itemMap.set(key, {
                    key,
                    subjectId: sub.id,
                    subjectNama: sub.nama,
                    kelompok: sub.kelompok || 'B',
                    tingkat: t,
                    fase: getFaseFromTingkat(t),
                    rombelNames: [],
                    rombelIds: [],
                  });
                }
              });
            }
          });

          const list = Array.from(itemMap.values()).sort((a, b) => {
            const cmp = a.subjectNama.localeCompare(b.subjectNama);
            return cmp !== 0 ? cmp : a.tingkat - b.tingkat;
          });
          list.forEach((it) => it.rombelNames.sort());

          setItems(list);
          applyInitialSelection(list);
        } else {
          const assignRes = await masterService.getMyTeachingAssignments(controller.signal);
          if (controller.signal.aborted) return;
          const assignments: TeachingAssignment[] = assignRes.assignments || [];

          const itemMap = new Map<string, SubjectLevelItem>();
          assignments.forEach((a) => {
            if (!a.subject) return;
            const tingkat = resolveTingkat(a.rombel?.tingkat, a.rombel?.name);
            const key = `${a.subject.id}_${tingkat}`;
            const rombelName = a.rombel?.name || '';
            const rombelId = a.rombel?.id || '';

            if (!itemMap.has(key)) {
              itemMap.set(key, {
                key,
                subjectId: a.subject.id,
                subjectNama: a.subject.nama,
                kelompok: a.subject.kelompok || 'B',
                tingkat,
                fase: getFaseFromTingkat(tingkat),
                rombelNames: rombelName ? [rombelName] : [],
                rombelIds: rombelId ? [rombelId] : [],
              });
            } else {
              const cur = itemMap.get(key)!;
              if (rombelName && !cur.rombelNames.includes(rombelName)) {
                cur.rombelNames.push(rombelName);
              }
              if (rombelId && !cur.rombelIds.includes(rombelId)) {
                cur.rombelIds.push(rombelId);
              }
            }
          });

          const list = Array.from(itemMap.values()).sort((a, b) => {
            const cmp = a.subjectNama.localeCompare(b.subjectNama);
            return cmp !== 0 ? cmp : a.tingkat - b.tingkat;
          });
          list.forEach((it) => it.rombelNames.sort());

          setItems(list);
          applyInitialSelection(list);
        }
      } catch (err: any) {
        if (!isAbortError(err) && !controller.signal.aborted) {
          showBanner('error', err.message || 'Gagal memuat mata pelajaran');
        }
      } finally {
        if (!controller.signal.aborted) {
          setLoadingSubjects(false);
        }
      }
    };

    fetchSubjects();
    return () => controller.abort();
  }, [isAdmin, applyInitialSelection]);

  // 2. Load TPs when selected subject & tingkat change
  const tpFetchIdRef = useRef<number>(0);
  const tpAbortRef = useRef<AbortController | null>(null);

  useEffect(() => {
    return () => {
      tpAbortRef.current?.abort();
    };
  }, []);

  const loadTps = useCallback(async (subjectId: string, tingkat: number) => {
    if (!subjectId) {
      tpAbortRef.current?.abort();
      setTps([]);
      return;
    }

    tpAbortRef.current?.abort();
    const controller = new AbortController();
    tpAbortRef.current = controller;
    const fetchId = ++tpFetchIdRef.current;

    try {
      setLoadingTps(true);
      const res = await masterService.getLearningObjectives(subjectId, undefined, tingkat, controller.signal);
      if (controller.signal.aborted || tpFetchIdRef.current !== fetchId) return;
      setTps(res.learning_objectives || []);
    } catch (err: any) {
      if (!isAbortError(err) && tpFetchIdRef.current === fetchId) {
        showBanner('error', err.message || 'Gagal memuat Tujuan Pembelajaran');
        setTps([]);
      }
    } finally {
      if (tpFetchIdRef.current === fetchId) {
        setLoadingTps(false);
      }
    }
  }, []);

  useEffect(() => {
    if (selectedSubjectId && selectedTingkat) {
      loadTps(selectedSubjectId, selectedTingkat);
    } else {
      setTps([]);
    }
  }, [selectedSubjectId, selectedTingkat, loadTps]);

  const handleSelectItem = (item: SubjectLevelItem) => {
    setSelectedKey(item.key);
    setSelectedSubjectId(item.subjectId);
    setSelectedTingkat(item.tingkat);
    setSearchParams({ subjectId: item.subjectId, tingkat: String(item.tingkat) }, { replace: true });
  };

  const selectedItem = useMemo(() => {
    return items.find((i) => i.key === selectedKey) || null;
  }, [items, selectedKey]);

  const filteredItems = useMemo(() => {
    if (!searchSubject.trim()) return items;
    const q = searchSubject.toLowerCase();
    return items.filter((item) => {
      const nameMatch = item.subjectNama.toLowerCase().includes(q);
      const rombelMatch = item.rombelNames.some((r) => r.toLowerCase().includes(q));
      const tingkatMatch = `kelas ${item.tingkat}`.includes(q) || `${item.tingkat}`.includes(q);
      const faseMatch = item.fase.toLowerCase().includes(q);
      const kelompokMatch = `kelompok ${item.kelompok}`.toLowerCase().includes(q);
      return nameMatch || rombelMatch || tingkatMatch || faseMatch || kelompokMatch;
    });
  }, [items, searchSubject]);

  // Form Handlers
  const handleOpenAddDialog = () => {
    setEditingTp(null);
    const nextIndex = tps.length + 1;
    setKodeTp(`TP-${selectedTingkat}.${nextIndex}`);
    setDeskripsi('');
    setUrutan(nextIndex);
    setIsDialogOpen(true);
  };

  const handleOpenEditDialog = (tp: LearningObjective) => {
    setEditingTp(tp);
    setKodeTp(tp.kode_tp);
    setDeskripsi(tp.deskripsi);
    setUrutan(tp.urutan);
    setIsDialogOpen(true);
  };

  const handleSaveTp = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!selectedSubjectId || !kodeTp.trim() || !deskripsi.trim()) return;

    try {
      setSubmitting(true);
      if (editingTp) {
        await masterService.updateLearningObjective(editingTp.id, {
          kode_tp: kodeTp.trim(),
          deskripsi: deskripsi.trim(),
          urutan: Number(urutan),
          tingkat: selectedTingkat,
          fase: selectedItem?.fase || getFaseFromTingkat(selectedTingkat),
        });
        showBanner('success', 'Tujuan Pembelajaran berhasil diperbarui');
      } else {
        await masterService.createLearningObjective(selectedSubjectId, {
          kode_tp: kodeTp.trim(),
          deskripsi: deskripsi.trim(),
          urutan: Number(urutan),
          tingkat: selectedTingkat,
          fase: selectedItem?.fase || getFaseFromTingkat(selectedTingkat),
        });
        showBanner('success', 'Tujuan Pembelajaran baru berhasil ditambahkan');
      }
      setIsDialogOpen(false);
      await loadTps(selectedSubjectId, selectedTingkat);
    } catch (err: any) {
      showBanner('error', err.response?.data?.message || err.message || 'Gagal menyimpan Tujuan Pembelajaran');
    } finally {
      setSubmitting(false);
    }
  };

  const handleDeleteTp = async () => {
    if (!deletingTp || !selectedSubjectId) return;
    try {
      setIsDeleting(true);
      await masterService.deleteLearningObjective(deletingTp.id);
      showBanner('success', 'Tujuan Pembelajaran berhasil dihapus');
      setDeletingTp(null);
      await loadTps(selectedSubjectId, selectedTingkat);
    } catch (err: any) {
      showBanner('error', err.response?.data?.message || err.message || 'Gagal menghapus Tujuan Pembelajaran');
    } finally {
      setIsDeleting(false);
    }
  };

  return (
    <div className="space-y-6 max-w-full pb-16">
      {/* Header Banner */}
      <div className="rounded-[28px] bg-m3-primary-container text-m3-on-primary-container p-6 sm:p-8 border border-m3-primary/10 shadow-xs">
        <div className="flex flex-col lg:flex-row lg:items-center justify-between gap-6">
          <div className="space-y-2 max-w-2xl">
            <div className="inline-flex items-center gap-1.5 px-3 py-1 rounded-full bg-m3-surface text-m3-primary text-xs font-bold shadow-xs">
              <Target className="w-3.5 h-3.5" />
              <span>Kurikulum Merdeka SMK</span>
            </div>
            <h1 className="text-xl sm:text-2xl md:text-3xl font-black tracking-tight">
              Tujuan Pembelajaran (CP & TP)
            </h1>
            <p className="text-xs sm:text-sm text-m3-on-primary-container/85 leading-relaxed">
              Daftar mata pelajaran dipisahkan per tingkat kelas (Kelas 10 Fase E, Kelas 11 Fase F, Kelas 12 Fase F). Tujuan Pembelajaran berlaku terpadu untuk semua rombel di tingkat kelas yang sama, tanpa perlu duplikasi input.
            </p>
          </div>

          <div className="flex items-center gap-2.5 flex-wrap shrink-0">
            <M3Button
              variant="tonal"
              onClick={() => navigate('/grades/input')}
              icon={<ArrowRight className="w-4 h-4" />}
            >
              Lanjut ke Input Nilai
            </M3Button>
          </div>
        </div>
      </div>

      {/* Status Banner */}
      {statusBanner && (
        <div
          role="status"
          className={`p-4 rounded-2xl flex items-center justify-between text-xs sm:text-sm font-semibold transition-all ${
            statusBanner.type === 'success'
              ? 'bg-emerald-50 text-emerald-900 border border-emerald-200'
              : 'bg-m3-error-container text-m3-on-error-container border border-m3-error/20'
          }`}
        >
          <div className="flex items-center gap-2.5 min-w-0">
            {statusBanner.type === 'success' ? (
              <CheckCircle2 className="w-5 h-5 text-emerald-600 shrink-0" />
            ) : (
              <AlertCircle className="w-5 h-5 text-m3-error shrink-0" />
            )}
            <span className="truncate">{statusBanner.message}</span>
          </div>
          <button
            onClick={() => setStatusBanner(null)}
            className="p-1 rounded-full hover:bg-black/5 text-m3-on-surface-variant cursor-pointer min-h-[36px] min-w-[36px] flex items-center justify-center shrink-0 ml-2"
            aria-label="Tutup notifikasi"
          >
            <X className="w-4 h-4" />
          </button>
        </div>
      )}

      {/* No Assignment Warning for Teacher */}
      {!loadingSubjects && items.length === 0 && (
        <div className="p-6 rounded-3xl bg-amber-50/90 border border-amber-200/90 flex flex-col md:flex-row items-start md:items-center justify-between gap-4">
          <div className="flex items-center gap-3">
            <div className="w-10 h-10 rounded-2xl bg-amber-100 flex items-center justify-center text-amber-800 shrink-0">
              <AlertCircle className="w-5 h-5" />
            </div>
            <div>
              <h3 className="text-sm font-bold text-amber-950">
                Belum Ada Mata Pelajaran yang Diampu
              </h3>
              <p className="text-xs text-amber-800 mt-0.5">
                Akun Anda belum terdaftar mengampu mata pelajaran di semester aktif. Silakan hubungi Administrator Kurikulum untuk melakukan penugasan mengajar.
              </p>
            </div>
          </div>
        </div>
      )}

      {/* Main Grid: Subject-Level Picker & TP Management */}
      <div className="grid grid-cols-1 lg:grid-cols-12 gap-6 items-start">
        {/* Left Column: Subject & Grade Level Selection Card */}
        <div className="lg:col-span-4 space-y-4">
          <M3Card variant="elevated" className="p-5 space-y-4">
            <div className="flex items-center justify-between">
              <div className="flex items-center gap-2">
                <BookOpen className="w-4 h-4 text-m3-primary" />
                <h2 className="text-sm font-bold text-m3-on-surface">Pilih Mapel & Tingkat</h2>
              </div>
              <span className="text-[11px] font-bold px-2 py-0.5 rounded-full bg-m3-surface-container text-m3-on-surface-variant">
                {items.length} Mapel
              </span>
            </div>

            {items.length > 4 && (
              <M3TextField
                placeholder="Cari mapel, kelas, atau rombel..."
                value={searchSubject}
                onChange={(e) => setSearchSubject(e.target.value)}
                leadingIcon={<Search className="w-4 h-4" />}
              />
            )}

            {loadingSubjects ? (
              <div className="py-8 flex flex-col items-center justify-center text-m3-on-surface-variant gap-2">
                <Loader2 className="w-5 h-5 animate-spin text-m3-primary" />
                <span className="text-xs">Memuat mapel per tingkat...</span>
              </div>
            ) : filteredItems.length === 0 ? (
              <p className="text-xs text-m3-on-surface-variant text-center py-6">
                Tidak ada mata pelajaran ditemukan.
              </p>
            ) : (
              <div className="space-y-2 max-h-[500px] overflow-y-auto pr-1">
                {filteredItems.map((item) => {
                  const isSelected = item.key === selectedKey;
                  return (
                    <button
                      key={item.key}
                      type="button"
                      onClick={() => handleSelectItem(item)}
                      className={`w-full text-left p-3.5 rounded-2xl border transition-all cursor-pointer flex flex-col gap-2 ${
                        isSelected
                          ? 'bg-m3-secondary-container text-m3-on-secondary-container border-m3-secondary/40 shadow-xs'
                          : 'bg-m3-surface text-m3-on-surface border-m3-outline-variant/30 hover:bg-m3-surface-container hover:border-m3-outline-variant'
                      }`}
                    >
                      <div className="flex items-start justify-between gap-2">
                        <div className="min-w-0 flex-1">
                          <span className="text-xs font-bold leading-snug line-clamp-2">
                            {item.subjectNama}
                          </span>
                          <div className="flex items-center gap-1.5 mt-1.5 flex-wrap">
                            <span
                              className={`text-[10px] font-bold px-2 py-0.5 rounded-full border ${
                                isSelected
                                  ? 'bg-m3-surface text-m3-secondary border-m3-secondary/30'
                                  : 'bg-m3-primary-container text-m3-primary border-m3-primary/20'
                              }`}
                            >
                              Kelas {item.tingkat} • {item.fase}
                            </span>
                            <span
                              className={`text-[10px] font-medium px-2 py-0.5 rounded-md ${
                                isSelected
                                  ? 'bg-m3-surface/60 text-m3-on-secondary-container'
                                  : 'bg-m3-surface-container text-m3-on-surface-variant'
                              }`}
                            >
                              Kelompok {item.kelompok}
                            </span>
                          </div>
                        </div>
                      </div>

                      {item.rombelNames.length > 0 && (
                        <div className="flex items-center gap-1 text-[11px] opacity-85 overflow-hidden">
                          <span className="font-medium shrink-0 text-m3-on-surface-variant">Rombel:</span>
                          <span className="truncate font-semibold text-m3-on-surface">
                            {item.rombelNames.join(', ')}
                          </span>
                        </div>
                      )}
                    </button>
                  );
                })}
              </div>
            )}
          </M3Card>

          {/* Kurikulum Merdeka Writing Guidance Box */}
          <M3Card variant="filled" className="p-4 space-y-2.5">
            <div className="flex items-center gap-2 text-m3-primary">
              <Sparkles className="w-4 h-4 shrink-0" />
              <h3 className="text-xs font-bold uppercase tracking-wider">Tips Penulisan TP</h3>
            </div>
            <p className="text-xs text-m3-on-surface-variant leading-relaxed">
              Tulis deskripsi diawali huruf kecil dengan kata kerja operasional (misal: <em>memahami konsep OOP dan modularitas</em>).
            </p>
            <p className="text-xs text-m3-on-surface-variant leading-relaxed">
              Sistem akan merangkainya ke dalam narasi rapor secara otomatis:
              <br />
              <span className="font-semibold text-m3-on-surface">
                &ldquo;Menunjukkan penguasaan yang sangat baik dalam [Deskripsi TP]...&rdquo;
              </span>
            </p>
          </M3Card>
        </div>

        {/* Right Column: Learning Objectives List & Action */}
        <div className="lg:col-span-8 space-y-4">
          {selectedItem ? (
            <>
              {/* Active Subject Bar */}
              <M3Card variant="elevated" className="p-5 flex flex-col sm:flex-row sm:items-center justify-between gap-4">
                <div className="space-y-1.5 min-w-0">
                  <div className="flex items-center gap-2 flex-wrap">
                    <span className="text-[10px] font-bold px-2.5 py-0.5 rounded-full bg-m3-primary-container text-m3-primary border border-m3-primary/20">
                      Kelas {selectedItem.tingkat} • {selectedItem.fase}
                    </span>
                    <span className="text-[10px] font-medium px-2 py-0.5 rounded-full bg-m3-surface-container text-m3-on-surface-variant">
                      Kelompok {selectedItem.kelompok || 'B'}
                    </span>
                    <span className="text-[10px] text-m3-on-surface-variant font-mono">
                      {tps.length} TP Terdaftar
                    </span>
                  </div>
                  <h2 className="text-lg font-bold text-m3-on-surface">
                    {selectedItem.subjectNama} — Kelas {selectedItem.tingkat}
                  </h2>
                  {selectedItem.rombelNames.length > 0 && (
                    <p className="text-xs text-m3-on-surface-variant">
                      Berlaku untuk rombel:{' '}
                      <span className="font-semibold text-m3-on-surface">
                        {selectedItem.rombelNames.join(', ')}
                      </span>
                    </p>
                  )}
                </div>

                <div className="flex items-center gap-2 flex-wrap shrink-0">
                  <M3Button
                    variant="filled"
                    size="sm"
                    onClick={handleOpenAddDialog}
                    icon={<Plus className="w-4 h-4" />}
                  >
                    Tambah TP Baru
                  </M3Button>

                  <Link
                    to={
                      selectedItem.rombelIds?.[0]
                        ? `/grades/input?subjectId=${selectedItem.subjectId}&rombelId=${selectedItem.rombelIds[0]}`
                        : `/grades/input?subjectId=${selectedItem.subjectId}`
                    }
                  >
                    <M3Button
                      variant="tonal"
                      size="sm"
                      icon={<ArrowRight className="w-3.5 h-3.5" />}
                    >
                      Buka Input Nilai
                    </M3Button>
                  </Link>
                </div>
              </M3Card>

              {/* TP Table / List */}
              <M3Card variant="elevated" className="overflow-hidden p-0">
                <div className="p-4 bg-m3-surface-container/60 border-b border-m3-outline-variant/30 flex items-center justify-between">
                  <div className="flex items-center gap-2">
                    <Target className="w-4 h-4 text-m3-primary" />
                    <h3 className="text-xs font-bold uppercase tracking-wider text-m3-on-surface">
                      Daftar TP Kelas {selectedItem.tingkat} ({selectedItem.fase})
                    </h3>
                  </div>
                  <M3Button
                    variant="text"
                    size="sm"
                    onClick={() => loadTps(selectedItem.subjectId, selectedItem.tingkat)}
                    disabled={loadingTps}
                    icon={<RefreshCw className={`w-3.5 h-3.5 ${loadingTps ? 'animate-spin' : ''}`} />}
                  >
                    Segarkan
                  </M3Button>
                </div>

                {loadingTps ? (
                  <div className="py-16 flex flex-col items-center justify-center text-m3-on-surface-variant gap-3">
                    <Loader2 className="w-7 h-7 animate-spin text-m3-primary" />
                    <p className="text-xs font-semibold">Memuat data Tujuan Pembelajaran...</p>
                  </div>
                ) : tps.length === 0 ? (
                  <div className="p-12 text-center space-y-3">
                    <div className="w-12 h-12 rounded-2xl bg-amber-50 text-amber-700 flex items-center justify-center mx-auto border border-amber-200">
                      <Target className="w-6 h-6" />
                    </div>
                    <div>
                      <h4 className="text-sm font-bold text-m3-on-surface">
                        Belum Ada Tujuan Pembelajaran untuk Kelas {selectedItem.tingkat}
                      </h4>
                      <p className="text-xs text-m3-on-surface-variant mt-1 max-w-md mx-auto">
                        Mata pelajaran ini belum memiliki TP untuk tingkat Kelas {selectedItem.tingkat}. Tambahkan TP sekarang agar kolom asesmen formatif & sumatif aktif untuk semua rombel di tingkat ini ({selectedItem.rombelNames.join(', ') || 'Semua Rombel'}).
                      </p>
                    </div>
                    <div className="pt-2">
                      <M3Button
                        variant="filled"
                        size="sm"
                        onClick={handleOpenAddDialog}
                        icon={<Plus className="w-4 h-4" />}
                      >
                        Tambah TP Kelas {selectedItem.tingkat}
                      </M3Button>
                    </div>
                  </div>
                ) : (
                  <div className="divide-y divide-m3-outline-variant/20">
                    {tps.map((tp, idx) => (
                      <div
                        key={tp.id}
                        className="p-4 sm:p-5 flex flex-col sm:flex-row sm:items-start justify-between gap-4 hover:bg-m3-surface-container/30 transition-colors group"
                      >
                        <div className="space-y-1.5 flex-1 min-w-0">
                          <div className="flex items-center gap-2 flex-wrap">
                            <span className="font-mono font-bold text-xs px-2.5 py-0.5 rounded-full bg-m3-primary-container text-m3-primary border border-m3-primary/20">
                              {tp.kode_tp}
                            </span>
                            <span className="text-[10px] font-bold px-2 py-0.5 rounded-full bg-m3-surface-container-high text-m3-on-surface-variant">
                              Kelas {tp.tingkat || selectedTingkat} • {tp.fase || selectedItem.fase}
                            </span>
                            <span className="text-[11px] text-m3-on-surface-variant font-medium">
                              Urutan #{tp.urutan || idx + 1}
                            </span>
                            {isAdmin && (
                              <span className="text-[11px] px-2 py-0.5 rounded-full bg-m3-surface-container-high text-m3-on-surface-variant font-medium">
                                {tp.guru?.name ? `Pengampu: ${tp.guru.name}` : 'Bawaan Kurikulum / Global'}
                              </span>
                            )}
                          </div>
                          <p className="text-xs sm:text-sm text-m3-on-surface leading-relaxed">
                            {tp.deskripsi}
                          </p>
                        </div>

                        <div className="flex items-center gap-1.5 self-end sm:self-center shrink-0">
                          <button
                            type="button"
                            onClick={() => handleOpenEditDialog(tp)}
                            className="p-2 rounded-full text-m3-on-surface-variant hover:text-m3-primary hover:bg-m3-primary/8 transition-colors cursor-pointer min-h-[40px] min-w-[40px] flex items-center justify-center"
                            title="Edit Tujuan Pembelajaran"
                            aria-label={`Edit ${tp.kode_tp}`}
                          >
                            <Edit2 className="w-4 h-4" />
                          </button>
                          <button
                            type="button"
                            onClick={() => setDeletingTp(tp)}
                            className="p-2 rounded-full text-m3-on-surface-variant hover:text-m3-error hover:bg-m3-error-container/30 transition-colors cursor-pointer min-h-[40px] min-w-[40px] flex items-center justify-center"
                            title="Hapus Tujuan Pembelajaran"
                            aria-label={`Hapus ${tp.kode_tp}`}
                          >
                            <Trash2 className="w-4 h-4" />
                          </button>
                        </div>
                      </div>
                    ))}
                  </div>
                )}
              </M3Card>
            </>
          ) : (
            <M3Card variant="outlined" className="p-12 text-center text-m3-on-surface-variant">
              <BookOpen className="w-10 h-10 mx-auto text-m3-outline mb-2" />
              <p className="text-sm font-semibold text-m3-on-surface">Pilih Mata Pelajaran & Tingkat</p>
              <p className="text-xs text-m3-on-surface-variant mt-1">
                Silakan pilih mata pelajaran dan tingkat kelas di sebelah kiri untuk melihat dan mengelola Tujuan Pembelajarannya.
              </p>
            </M3Card>
          )}
        </div>
      </div>

      {/* Add / Edit TP Dialog */}
      <M3Dialog
        isOpen={isDialogOpen}
        onClose={() => setIsDialogOpen(false)}
        title={editingTp ? 'Edit Tujuan Pembelajaran' : `Tambah TP Baru (Kelas ${selectedTingkat})`}
        maxWidth="max-w-lg"
      >
        <form onSubmit={handleSaveTp} className="space-y-4">
          <div className="p-3.5 rounded-2xl bg-m3-secondary-container/40 border border-m3-secondary/20 text-xs text-m3-on-secondary-container flex items-start gap-2.5">
            <HelpCircle className="w-4 h-4 text-m3-secondary shrink-0 mt-0.5" />
            <div className="space-y-0.5">
              <p>
                Mata Pelajaran: <strong>{selectedItem?.subjectNama}</strong>
              </p>
              <p>
                Tingkat & Fase: <strong>Kelas {selectedTingkat} ({selectedItem?.fase})</strong>
                {selectedItem && selectedItem.rombelNames.length > 0 && (
                  <span className="opacity-80"> — Rombel: {selectedItem.rombelNames.join(', ')}</span>
                )}
              </p>
              <p className="text-[11px] opacity-80 mt-1">
                TP ini berlaku otomatis untuk seluruh rombel kelas {selectedTingkat} yang Anda ampu pada mata pelajaran ini.
              </p>
            </div>
          </div>

          <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
            <M3TextField
              label="Kode TP"
              required
              value={kodeTp}
              onChange={(e) => setKodeTp(e.target.value)}
              placeholder={`Contoh: TP-${selectedTingkat}.1`}
            />

            <M3TextField
              label="Urutan Tampil"
              type="number"
              required
              value={String(urutan)}
              onChange={(e) => setUrutan(Number(e.target.value))}
              placeholder="1"
            />
          </div>

          <div>
            <label className="block text-xs font-bold text-m3-on-surface-variant mb-1.5">
              Deskripsi Capaian / Materi TP
            </label>
            <textarea
              required
              rows={3}
              value={deskripsi}
              onChange={(e) => setDeskripsi(e.target.value)}
              placeholder="Contoh: memahami konsep dasar pemrograman berorientasi objek (OOP) dan penerapannya dalam aplikasi web..."
              className="w-full px-3.5 py-2.5 rounded-xl bg-m3-surface border border-m3-outline text-m3-on-surface text-xs sm:text-sm focus:outline-none focus:border-m3-primary min-h-[96px]"
            />
            <p className="text-[11px] text-m3-on-surface-variant mt-1">
              Gunakan kata kerja aktif huruf kecil agar selaras saat digenerate ke dalam deskripsi narasi rapor.
            </p>
          </div>

          <div className="pt-4 border-t border-m3-outline-variant/30 flex items-center justify-end gap-2">
            <M3Button variant="text" type="button" onClick={() => setIsDialogOpen(false)}>
              Batal
            </M3Button>
            <M3Button variant="filled" type="submit" disabled={submitting}>
              {submitting ? 'Menyimpan...' : editingTp ? 'Perbarui TP' : 'Tambahkan TP'}
            </M3Button>
          </div>
        </form>
      </M3Dialog>

      {/* Delete Confirmation Dialog */}
      <M3Dialog
        isOpen={!!deletingTp}
        onClose={() => setDeletingTp(null)}
        title="Hapus Tujuan Pembelajaran"
      >
        <div className="space-y-4">
          <p className="text-xs sm:text-sm text-m3-on-surface leading-relaxed">
            Apakah Anda yakin ingin menghapus Tujuan Pembelajaran <strong>{deletingTp?.kode_tp}</strong> (Kelas {deletingTp?.tingkat || selectedTingkat})?
          </p>
          <div className="p-3.5 rounded-2xl bg-amber-50 border border-amber-200 text-xs text-amber-900 flex items-start gap-2">
            <AlertCircle className="w-4 h-4 text-amber-700 shrink-0 mt-0.5" />
            <p>
              Penghapusan TP akan menghapus rincian nilai siswa yang terhubung dengan TP ini. Tindakan ini tidak dapat dibatalkan.
            </p>
          </div>
          <div className="pt-4 border-t border-m3-outline-variant/30 flex items-center justify-end gap-2">
            <M3Button variant="text" type="button" onClick={() => setDeletingTp(null)}>
              Batal
            </M3Button>
            <M3Button
              variant="danger"
              type="button"
              onClick={handleDeleteTp}
              disabled={isDeleting}
            >
              {isDeleting ? 'Menghapus...' : 'Ya, Hapus TP'}
            </M3Button>
          </div>
        </div>
      </M3Dialog>
    </div>
  );
};
