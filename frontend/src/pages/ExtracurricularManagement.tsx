import React, { useState, useEffect, useMemo, useCallback } from 'react';
import {
  Award,
  Users,
  Search,
  Plus,
  Save,
  Trash2,
  CheckCircle2,
  RefreshCw,
  X,
  Settings,
  Edit2,
  Check,
  RotateCcw,
  Sparkles,
  ShieldCheck,
  ChevronRight,
  Filter,
} from 'lucide-react';
import { useAuth } from '../context/AuthContext';
import { useToast } from '../context/ToastContext';
import { ekskulService } from '../services/ekskul.service';
import { masterService } from '../services/master.service';
import {
  ExtracurricularMaster,
  ExtracurricularMemberItem,
  Rombel,
  Semester,
  Student,
  TeacherItem,
} from '../types';
import { M3Button, M3Card, M3Dialog, M3TextField, M3Chip } from '../components/m3';
import { TableSkeleton } from '../components/common/Skeleton';
import { SearchableTeacherSelect } from '../components/common/SearchableTeacherSelect';
import { GreetingCard } from '../components/common/GreetingCard';
import { ActiveSemesterBanner } from '../components/common/ActiveSemesterBanner';
import { getSemesterEventMeta } from '../utils/semester';

const NOTE_TEMPLATES = [
  'Aktif dan bersemangat mengikuti seluruh program latihan rutin.',
  'Disiplin, bertanggung jawab, dan menunjukkan kepemimpinan yang baik.',
  'Cukup aktif dalam kegiatan mingguan, perlu meningkatkan kehadiran.',
  'Berprestasi dan berdedikasi tinggi mewakili sekolah dalam kegiatan.',
];

export const ExtracurricularManagement: React.FC = () => {
  const { user, activeSemester, syncActiveSemester } = useAuth();
  const { showToast } = useToast();
  const isAdmin = user?.role === 'admin';

  // Navigation tab for Admin
  const [adminTab, setAdminTab] = useState<'grading' | 'masters'>('grading');

  // Core data states
  const [isLoading, setIsLoading] = useState(true);
  const [isSaving, setIsSaving] = useState(false);
  const [ekskulSemester, setEkskulSemester] = useState<Semester | null>(null);
  const [ekskuls, setEkskuls] = useState<ExtracurricularMaster[]>([]);
  const [selectedEkskulId, setSelectedEkskulId] = useState<string>('');
  const [members, setMembers] = useState<ExtracurricularMemberItem[]>([]);
  const [originalMembers, setOriginalMembers] = useState<ExtracurricularMemberItem[]>([]);
  const [rombels, setRombels] = useState<Rombel[]>([]);
  const [teachers, setTeachers] = useState<TeacherItem[]>([]);

  // Member table filtering & multi-selection
  const [searchMember, setSearchMember] = useState('');
  const [filterRombel, setFilterRombel] = useState('all');
  const [selectedMemberIds, setSelectedMemberIds] = useState<string[]>([]);

  // Modal: Tambah Siswa Lintas Kelas
  const [isAddMemberOpen, setIsAddMemberOpen] = useState(false);
  const [addMemberRombelFilter, setAddMemberRombelFilter] = useState('all');
  const [addMemberSearch, setAddMemberSearch] = useState('');
  const [allStudents, setAllStudents] = useState<Student[]>([]);
  const [isLoadingStudents, setIsLoadingStudents] = useState(false);
  const [selectedStudentIdsToAdd, setSelectedStudentIdsToAdd] = useState<string[]>([]);

  // Modal: Hapus Siswa (single / batch)
  const [memberToDelete, setMemberToDelete] = useState<ExtracurricularMemberItem | null>(null);
  const [isBatchDeleteOpen, setIsBatchDeleteOpen] = useState(false);

  // Modal Admin: Tambah / Edit Master Ekskul
  const [isMasterModalOpen, setIsMasterModalOpen] = useState(false);
  const [editingMaster, setEditingMaster] = useState<ExtracurricularMaster | null>(null);
  const [masterFormData, setMasterFormData] = useState({
    nama: '',
    kategori: 'Pilihan',
    pembina_id: '',
    deskripsi: '',
    is_active: true,
  });

  // Current selected ekskul object
  const currentEkskul = useMemo(() => {
    return ekskuls.find((e) => e.id === selectedEkskulId) || null;
  }, [ekskuls, selectedEkskulId]);

  // Track unsaved changes in members table
  const unsavedCount = useMemo(() => {
    if (members.length !== originalMembers.length) return 0;
    let count = 0;
    for (let i = 0; i < members.length; i++) {
      const current = members[i];
      const orig = originalMembers[i];
      if (orig && (current.predikat !== orig.predikat || current.keterangan !== orig.keterangan)) {
        count++;
      }
    }
    return count;
  }, [members, originalMembers]);

  // Load Ekskuls
  const loadEkskuls = useCallback(async () => {
    setIsLoading(true);
    try {
      let res;
      if (isAdmin) {
        res = await ekskulService.getMasters();
      } else {
        res = await ekskulService.getMyEkskuls();
      }

      if (res.semester) {
        setEkskulSemester(res.semester);
        syncActiveSemester(res.semester);
      }

      const list = res.ekskuls || [];
      setEkskuls(list);
      if (list.length > 0) {
        setSelectedEkskulId((prev) => (list.some((e) => e.id === prev) ? prev : list[0].id));
      } else {
        setSelectedEkskulId('');
        setMembers([]);
        setOriginalMembers([]);
      }
    } catch {
      showToast('Gagal memuat daftar kegiatan ekstrakurikuler', 'error');
    } finally {
      setIsLoading(false);
    }
  }, [isAdmin, showToast, syncActiveSemester]);

  // Load Members for selected Ekskul
  const loadMembers = useCallback(async (ekskulId: string) => {
    if (!ekskulId) {
      setMembers([]);
      setOriginalMembers([]);
      setSelectedMemberIds([]);
      return;
    }
    setIsLoading(true);
    try {
      const res = await ekskulService.getEkskulMembers(ekskulId);
      const data = res.members || [];
      setMembers(data);
      setOriginalMembers(JSON.parse(JSON.stringify(data)));
      setSelectedMemberIds([]);
    } catch {
      showToast('Gagal memuat daftar anggota ekstrakurikuler', 'error');
    } finally {
      setIsLoading(false);
    }
  }, [showToast]);

  // Initial load
  useEffect(() => {
    loadEkskuls();
    masterService.getRombels().then((res) => setRombels(res.rombels || [])).catch(() => {});
    if (isAdmin) {
      masterService.getTeachers().then((res) => setTeachers(res.teachers || [])).catch(() => {});
    }
  }, [loadEkskuls, isAdmin]);

  // Reload members when selected ekskul changes
  useEffect(() => {
    if (selectedEkskulId) {
      loadMembers(selectedEkskulId);
    }
  }, [selectedEkskulId, loadMembers]);

  // Filtered members in current view
  const filteredMembers = useMemo(() => {
    const q = searchMember.toLowerCase().trim();
    return members.filter((m) => {
      const matchesSearch =
        !q ||
        m.student_name.toLowerCase().includes(q) ||
        (m.nisn && m.nisn.includes(q)) ||
        (m.rombel_name && m.rombel_name.toLowerCase().includes(q));

      const matchesRombel = filterRombel === 'all' || m.rombel_id === filterRombel;
      return matchesSearch && matchesRombel;
    });
  }, [members, searchMember, filterRombel]);

  // Member statistics
  const stats = useMemo(() => {
    const total = members.length;
    let sangatBaik = 0;
    let baik = 0;
    let cukup = 0;
    let kurang = 0;
    let withKeterangan = 0;

    members.forEach((m) => {
      if (m.predikat === 'Sangat Baik') sangatBaik++;
      else if (m.predikat === 'Baik') baik++;
      else if (m.predikat === 'Cukup') cukup++;
      else if (m.predikat === 'Kurang') kurang++;

      if (m.keterangan && m.keterangan.trim().length > 0) {
        withKeterangan++;
      }
    });

    const completionPercent = total > 0 ? Math.round((withKeterangan / total) * 100) : 0;
    return { total, sangatBaik, baik, cukup, kurang, withKeterangan, completionPercent };
  }, [members]);

  // Handle single grade change
  const handleGradeChange = (studentId: string, field: 'predikat' | 'keterangan', value: string) => {
    setMembers((prev) =>
      prev.map((m) => (m.student_id === studentId ? { ...m, [field]: value } : m))
    );
  };

  // Revert all unsaved changes
  const handleRevertChanges = () => {
    setMembers(JSON.parse(JSON.stringify(originalMembers)));
    showToast('Perubahan nilai berhasil dibatalkan', 'info');
  };

  // Save all grades
  const handleSaveGrades = async () => {
    if (!selectedEkskulId || members.length === 0) return;
    setIsSaving(true);
    try {
      const payload = members.map((m) => ({
        student_id: m.student_id,
        predikat: m.predikat || 'Baik',
        keterangan: m.keterangan || '',
      }));
      await ekskulService.batchSaveGrades(selectedEkskulId, payload);
      showToast('Nilai ekstrakurikuler berhasil disimpan dan berstatus final di rapor siswa', 'success');
      loadMembers(selectedEkskulId);
    } catch {
      showToast('Gagal menyimpan nilai ekstrakurikuler', 'error');
    } finally {
      setIsSaving(false);
    }
  };

  // Quick-fill: Set predicate to target members (selected or all)
  const handleQuickSetPredicate = (targetPredicate: string) => {
    const targets = new Set(
      selectedMemberIds.length > 0 ? selectedMemberIds : filteredMembers.map((m) => m.student_id)
    );

    setMembers((prev) =>
      prev.map((m) => (targets.has(m.student_id) ? { ...m, predikat: targetPredicate } : m))
    );

    showToast(
      `Predikat "${targetPredicate}" diterapkan ke ${targets.size} siswa`,
      'info'
    );
  };

  // Quick-fill: Apply note template to empty notes
  const handleApplyNoteTemplate = (template: string) => {
    const targets = new Set(
      selectedMemberIds.length > 0 ? selectedMemberIds : filteredMembers.map((m) => m.student_id)
    );

    let updatedCount = 0;
    setMembers((prev) =>
      prev.map((m) => {
        if (targets.has(m.student_id) && (!m.keterangan || m.keterangan.trim().length === 0)) {
          updatedCount++;
          return { ...m, keterangan: template };
        }
        return m;
      })
    );

    if (updatedCount === 0) {
      showToast('Seluruh siswa target sudah memiliki catatan evaluasi', 'info');
    } else {
      showToast(`Catatan evaluasi diterapkan ke ${updatedCount} siswa`, 'info');
    }
  };

  // Toggle selection of a member
  const handleToggleSelectMember = (studentId: string) => {
    setSelectedMemberIds((prev) =>
      prev.includes(studentId) ? prev.filter((id) => id !== studentId) : [...prev, studentId]
    );
  };

  // Toggle select all filtered members
  const handleToggleSelectAllMembers = () => {
    const currentFilteredIds = filteredMembers.map((m) => m.student_id);
    const allSelected = currentFilteredIds.every((id) => selectedMemberIds.includes(id));
    if (allSelected) {
      setSelectedMemberIds((prev) => prev.filter((id) => !currentFilteredIds.includes(id)));
    } else {
      setSelectedMemberIds((prev) => Array.from(new Set([...prev, ...currentFilteredIds])));
    }
  };

  // Load students for the recruitment modal
  const loadStudentsForRombel = async (rombelId: string) => {
    setIsLoadingStudents(true);
    try {
      if (rombelId === 'all') {
        const activeList = rombels.filter((r) => (r.student_count || 0) > 0);
        const results = await Promise.all(
          activeList.map((r) => masterService.getRombelStudents(r.id).catch(() => ({ students: [] })))
        );
        const combined = results.flatMap((res) => res.students || []);
        setAllStudents(combined);
      } else {
        const res = await masterService.getRombelStudents(rombelId);
        setAllStudents(res.students || []);
      }
    } catch {
      showToast('Gagal memuat data siswa untuk pendaftaran', 'error');
    } finally {
      setIsLoadingStudents(false);
    }
  };

  // Open Add Member Modal
  const handleOpenAddMemberModal = () => {
    setIsAddMemberOpen(true);
    setSelectedStudentIdsToAdd([]);
    setAddMemberSearch('');
    const defaultRombel = rombels.length > 0 ? rombels[0].id : 'all';
    setAddMemberRombelFilter(defaultRombel);
    loadStudentsForRombel(defaultRombel);
  };

  const handleRombelFilterChangeInModal = (rombelId: string) => {
    setAddMemberRombelFilter(rombelId);
    setSelectedStudentIdsToAdd([]);
    loadStudentsForRombel(rombelId);
  };

  // Students available to add (not yet registered)
  const availableStudents = useMemo(() => {
    const existingStudentIds = new Set(members.map((m) => m.student_id));
    const q = addMemberSearch.toLowerCase().trim();

    return allStudents.filter((s) => {
      if (existingStudentIds.has(s.id)) return false;

      const matchesRombel = addMemberRombelFilter === 'all' || s.rombel_id === addMemberRombelFilter;
      const matchesSearch =
        !q ||
        s.name.toLowerCase().includes(q) ||
        (s.nisn && s.nisn.includes(q)) ||
        (s.rombel?.name && s.rombel.name.toLowerCase().includes(q));

      return matchesRombel && matchesSearch;
    });
  }, [allStudents, members, addMemberRombelFilter, addMemberSearch]);

  const handleToggleStudentSelection = (id: string) => {
    setSelectedStudentIdsToAdd((prev) =>
      prev.includes(id) ? prev.filter((item) => item !== id) : [...prev, id]
    );
  };

  const handleSelectAllAvailable = () => {
    if (selectedStudentIdsToAdd.length === availableStudents.length) {
      setSelectedStudentIdsToAdd([]);
    } else {
      setSelectedStudentIdsToAdd(availableStudents.map((s) => s.id));
    }
  };

  const handleSubmitAddMembers = async () => {
    if (!selectedEkskulId || selectedStudentIdsToAdd.length === 0) return;
    try {
      await ekskulService.addMembers(selectedEkskulId, selectedStudentIdsToAdd);
      showToast(`Berhasil menambahkan ${selectedStudentIdsToAdd.length} siswa ke ekskul`, 'success');
      setIsAddMemberOpen(false);
      loadMembers(selectedEkskulId);
      loadEkskuls();
    } catch {
      showToast('Gagal menambahkan anggota ekskul', 'error');
    }
  };

  // Delete single member
  const handleConfirmDeleteMember = async () => {
    if (!memberToDelete || !selectedEkskulId) return;
    try {
      await ekskulService.removeMember(selectedEkskulId, memberToDelete.student_id);
      showToast(`Siswa ${memberToDelete.student_name} berhasil dikeluarkan dari ekskul`, 'success');
      setMemberToDelete(null);
      loadMembers(selectedEkskulId);
      loadEkskuls();
    } catch {
      showToast('Gagal mengeluarkan anggota ekskul', 'error');
    }
  };

  // Batch delete members
  const handleConfirmBatchDelete = async () => {
    if (!selectedEkskulId || selectedMemberIds.length === 0) return;
    try {
      await Promise.all(
        selectedMemberIds.map((studentId) => ekskulService.removeMember(selectedEkskulId, studentId))
      );
      showToast(`Berhasil mengeluarkan ${selectedMemberIds.length} siswa dari ekskul`, 'success');
      setIsBatchDeleteOpen(false);
      setSelectedMemberIds([]);
      loadMembers(selectedEkskulId);
      loadEkskuls();
    } catch {
      showToast('Gagal mengeluarkan beberapa anggota ekskul', 'error');
    }
  };

  // Admin Master CRUD
  const handleSaveMaster = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!masterFormData.nama.trim()) return;

    try {
      if (editingMaster) {
        await ekskulService.updateMaster(editingMaster.id, {
          nama: masterFormData.nama,
          kategori: masterFormData.kategori,
          pembina_id: masterFormData.pembina_id || undefined,
          deskripsi: masterFormData.deskripsi,
          is_active: masterFormData.is_active,
        });
        showToast('Kegiatan ekstrakurikuler berhasil diperbarui', 'success');
      } else {
        await ekskulService.createMaster({
          nama: masterFormData.nama,
          kategori: masterFormData.kategori,
          pembina_id: masterFormData.pembina_id || undefined,
          deskripsi: masterFormData.deskripsi,
          is_active: masterFormData.is_active,
        });
        showToast('Kegiatan ekstrakurikuler berhasil ditambahkan', 'success');
      }
      setIsMasterModalOpen(false);
      setEditingMaster(null);
      loadEkskuls();
    } catch {
      showToast('Gagal menyimpan kegiatan ekstrakurikuler', 'error');
    }
  };

  const handleOpenEditMaster = (ek: ExtracurricularMaster) => {
    setEditingMaster(ek);
    setMasterFormData({
      nama: ek.nama,
      kategori: ek.kategori || 'Pilihan',
      pembina_id: ek.pembina_id || '',
      deskripsi: ek.deskripsi || '',
      is_active: ek.is_active,
    });
    setIsMasterModalOpen(true);
  };

  const handleOpenAddMaster = () => {
    setEditingMaster(null);
    setMasterFormData({
      nama: '',
      kategori: 'Pilihan',
      pembina_id: '',
      deskripsi: '',
      is_active: true,
    });
    setIsMasterModalOpen(true);
  };

  const handleDeleteMaster = async (id: string, name: string) => {
    if (!window.confirm(`Hapus kegiatan ekstrakurikuler "${name}" beserta seluruh data keanggotaannya?`)) return;
    try {
      await ekskulService.deleteMaster(id);
      showToast('Kegiatan ekstrakurikuler berhasil dihapus', 'success');
      loadEkskuls();
    } catch {
      showToast('Gagal menghapus kegiatan ekstrakurikuler', 'error');
    }
  };

  const isAllFilteredSelected =
    filteredMembers.length > 0 &&
    filteredMembers.every((m) => selectedMemberIds.includes(m.student_id));

  const currentSemester = ekskulSemester || activeSemester;
  const semMeta = getSemesterEventMeta(currentSemester);

  return (
    <div className="space-y-6 pb-24 max-w-7xl mx-auto">
      {/* Header Banner */}
      <GreetingCard
        badge={
          semMeta.hasSemester
            ? `${semMeta.eventName} • ${semMeta.semesterLabel} TA ${semMeta.tahunAjaran}`
            : 'Kurikulum Merdeka • Pembinaan Karakter & Bakat'
        }
        title="Ekstrakurikuler"
        description="Penilaian capaian ekstrakurikuler lintas rombel oleh Guru Pembina dan pengelolaan jenis kegiatan sekolah."
        actions={
          isAdmin ? (
            <div className="inline-flex p-1 bg-white/15 rounded-xl border border-white/20 backdrop-blur-xs shrink-0">
              <button
                type="button"
                onClick={() => setAdminTab('grading')}
                className={`flex items-center gap-2 px-3.5 py-1.5 rounded-lg text-xs font-bold transition-all cursor-pointer min-h-[36px] ${
                  adminTab === 'grading'
                    ? 'bg-white text-blue-800 shadow-sm'
                    : 'text-white/80 hover:text-white hover:bg-white/10'
                }`}
              >
                <Users className="w-4 h-4" />
                <span>Penilaian & Anggota</span>
              </button>
              <button
                type="button"
                onClick={() => setAdminTab('masters')}
                className={`flex items-center gap-2 px-3.5 py-1.5 rounded-lg text-xs font-bold transition-all cursor-pointer min-h-[36px] ${
                  adminTab === 'masters'
                    ? 'bg-white text-blue-800 shadow-sm'
                    : 'text-white/80 hover:text-white hover:bg-white/10'
                }`}
              >
                <Settings className="w-4 h-4" />
                <span>Master & Penugasan</span>
              </button>
            </div>
          ) : undefined
        }
      />

      <ActiveSemesterBanner semester={currentSemester} context="ekskul" />

      {/* ------------------------------------------------------------- */}
      {/* VIEW: ADMIN MASTERS TAB                                       */}
      {/* ------------------------------------------------------------- */}
      {isAdmin && adminTab === 'masters' ? (
        <div className="space-y-4">
          <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-3">
            <div>
              <h2 className="text-base font-bold text-m3-on-surface">Daftar Kegiatan Ekstrakurikuler</h2>
              <p className="text-xs text-m3-on-surface-variant">
                Atur kegiatan resmi sekolah dan tunjuk guru sebagai pembina penanggung jawab.
              </p>
            </div>
            <M3Button variant="filled" onClick={handleOpenAddMaster} className="text-xs flex items-center gap-1.5 self-start sm:self-auto">
              <Plus className="w-4 h-4" />
              Tambah Ekstrakurikuler
            </M3Button>
          </div>

          <M3Card className="p-0 border border-m3-outline-variant/40 overflow-hidden">
            <div className="overflow-x-auto">
              <table className="w-full text-left text-xs border-collapse">
                <thead>
                  <tr className="bg-m3-surface-container-high/60 text-m3-on-surface-variant font-bold border-b border-m3-outline-variant/40">
                    <th className="py-3 px-4 w-12 text-center">No</th>
                    <th className="py-3 px-4 min-w-[200px]">Nama Ekstrakurikuler</th>
                    <th className="py-3 px-3 min-w-[120px]">Kategori</th>
                    <th className="py-3 px-4 min-w-[220px]">Guru Pembina</th>
                    <th className="py-3 px-3 text-center min-w-[100px]">Jumlah Anggota</th>
                    <th className="py-3 px-3 text-center min-w-[90px]">Status</th>
                    <th className="py-3 px-4 text-center w-28">Aksi</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-m3-outline-variant/20 bg-m3-surface">
                  {ekskuls.length === 0 ? (
                    <tr>
                      <td colSpan={7} className="text-center py-12 text-m3-on-surface-variant">
                        Belum ada kegiatan ekstrakurikuler yang terdaftar.
                      </td>
                    </tr>
                  ) : (
                    ekskuls.map((ek, idx) => (
                      <tr key={ek.id} className="hover:bg-m3-surface-container/30 transition-colors">
                        <td className="py-3 px-4 text-center text-m3-outline font-medium">{idx + 1}</td>
                        <td className="py-3 px-4">
                          <p className="font-bold text-m3-on-surface">{ek.nama}</p>
                          {ek.deskripsi && (
                            <p className="text-[11px] text-m3-on-surface-variant line-clamp-1">{ek.deskripsi}</p>
                          )}
                        </td>
                        <td className="py-3 px-3">
                          <span className="inline-block px-2.5 py-0.5 rounded-md text-[11px] font-semibold bg-m3-secondary-container text-m3-on-secondary-container">
                            {ek.kategori}
                          </span>
                        </td>
                        <td className="py-3 px-4">
                          {ek.pembina?.name ? (
                            <div>
                              <p className="font-semibold text-m3-on-surface">{ek.pembina.name}</p>
                              {ek.pembina.nip_nik && (
                                <p className="text-[11px] text-m3-on-surface-variant">NIP/NIK: {ek.pembina.nip_nik}</p>
                              )}
                            </div>
                          ) : (
                            <span className="text-[11px] text-m3-error font-semibold flex items-center gap-1">
                              Belum ditunjuk
                            </span>
                          )}
                        </td>
                        <td className="py-3 px-3 text-center">
                          <span className="font-bold text-m3-on-surface">{ek.member_count ?? 0}</span>
                          <span className="text-m3-on-surface-variant text-[11px] ml-1">siswa</span>
                        </td>
                        <td className="py-3 px-3 text-center">
                          <span
                            className={`inline-block px-2 py-0.5 rounded-full text-[10px] font-bold ${
                              ek.is_active
                                ? 'bg-emerald-100 text-emerald-900 dark:bg-emerald-950/70 dark:text-emerald-300'
                                : 'bg-m3-surface-container-high text-m3-on-surface-variant'
                            }`}
                          >
                            {ek.is_active ? 'Aktif' : 'Non-aktif'}
                          </span>
                        </td>
                        <td className="py-3 px-4 text-center">
                          <div className="flex items-center justify-center gap-1">
                            <button
                              type="button"
                              onClick={() => handleOpenEditMaster(ek)}
                              className="p-1.5 rounded-lg border border-m3-outline-variant/60 hover:bg-m3-surface-container text-m3-on-surface cursor-pointer min-h-[32px] min-w-[32px] flex items-center justify-center"
                              title="Edit Ekstrakurikuler"
                              aria-label={`Edit ${ek.nama}`}
                            >
                              <Edit2 className="w-3.5 h-3.5 text-m3-primary" />
                            </button>
                            <button
                              type="button"
                              onClick={() => handleDeleteMaster(ek.id, ek.nama)}
                              className="p-1.5 rounded-lg border border-m3-error/30 hover:bg-m3-error-container/30 text-m3-error cursor-pointer min-h-[32px] min-w-[32px] flex items-center justify-center"
                              title="Hapus Ekstrakurikuler"
                              aria-label={`Hapus ${ek.nama}`}
                            >
                              <Trash2 className="w-3.5 h-3.5" />
                            </button>
                          </div>
                        </td>
                      </tr>
                    ))
                  )}
                </tbody>
              </table>
            </div>
          </M3Card>
        </div>
      ) : (
        /* ------------------------------------------------------------- */
        /* VIEW: PENILAIAN & ANGGOTA                                     */
        /* ------------------------------------------------------------- */
        <div className="space-y-5">
          {/* Ekskul Selector (Clean horizontal chips) */}
          {ekskuls.length > 0 ? (
            <div className="flex items-center gap-2 overflow-x-auto pb-1 scrollbar-none">
              <span className="text-xs font-semibold text-m3-on-surface-variant shrink-0 mr-1">
                Pilih Kegiatan:
              </span>
              {ekskuls.map((ek) => {
                const isSelected = ek.id === selectedEkskulId;
                return (
                  <button
                    key={ek.id}
                    type="button"
                    onClick={() => setSelectedEkskulId(ek.id)}
                    className={`inline-flex items-center gap-2 h-9 px-3.5 rounded-xl text-xs font-semibold transition-all shrink-0 border cursor-pointer min-h-[36px] ${
                      isSelected
                        ? 'bg-m3-primary text-m3-on-primary border-m3-primary shadow-xs'
                        : 'bg-m3-surface text-m3-on-surface border-m3-outline-variant/60 hover:bg-m3-surface-container'
                    }`}
                  >
                    <span>{ek.nama}</span>
                    <span
                      className={`px-1.5 py-0.5 rounded-full text-[10px] font-bold ${
                        isSelected
                          ? 'bg-m3-on-primary/20 text-m3-on-primary'
                          : 'bg-m3-surface-container-high text-m3-on-surface-variant'
                      }`}
                    >
                      {ek.member_count ?? 0}
                    </span>
                  </button>
                );
              })}
            </div>
          ) : !isLoading ? (
            <M3Card className="p-8 text-center text-m3-on-surface-variant">
              <Award className="w-12 h-12 mx-auto text-m3-outline mb-3 opacity-60" />
              <h3 className="font-bold text-base text-m3-on-surface">Belum Ada Kegiatan Ekstrakurikuler</h3>
              <p className="text-xs mt-1 max-w-md mx-auto">
                {isAdmin
                  ? 'Silakan gunakan tab "Master & Penugasan Pembina" untuk menambahkan ekstrakurikuler dan menunjuk guru pembina.'
                  : 'Anda belum ditugaskan sebagai pembina pada ekstrakurikuler mana pun. Hubungi bagian Kurikulum atau Kesiswaan.'}
              </p>
            </M3Card>
          ) : null}

          {currentEkskul && (
            <div className="space-y-4">
              {/* Ekskul Profile & Metrics Strip */}
              <M3Card className="p-4 sm:p-5 border border-m3-outline-variant/40">
                <div className="flex flex-col md:flex-row md:items-center justify-between gap-3 pb-4 border-b border-m3-outline-variant/30">
                  <div>
                    <div className="flex items-center gap-2.5 flex-wrap">
                      <h2 className="text-lg font-bold text-m3-on-surface">{currentEkskul.nama}</h2>
                      <span className="px-2.5 py-0.5 rounded-md text-xs font-semibold bg-m3-secondary-container text-m3-on-secondary-container">
                        Kategori: {currentEkskul.kategori}
                      </span>
                      <span className="px-2.5 py-0.5 rounded-md text-xs font-semibold bg-emerald-100 text-emerald-900 dark:bg-emerald-950/70 dark:text-emerald-300">
                        Status Rapor: Final
                      </span>
                    </div>
                    <p className="text-xs text-m3-on-surface-variant mt-1">
                      Pembina: <strong className="text-m3-on-surface">{currentEkskul.pembina?.name || 'Belum Ditunjuk'}</strong>
                      {currentEkskul.deskripsi && ` — ${currentEkskul.deskripsi}`}
                    </p>
                  </div>

                  <div className="flex items-center gap-2 shrink-0">
                    <M3Button
                      variant="tonal"
                      onClick={handleOpenAddMemberModal}
                      className="text-xs flex items-center gap-1.5"
                    >
                      <Plus className="w-4 h-4" />
                      Daftarkan Siswa Lintas Kelas
                    </M3Button>
                  </div>
                </div>

                {/* Metrics Breakdown */}
                <div className="grid grid-cols-2 sm:grid-cols-5 gap-3 pt-4 text-xs">
                  <div className="p-3 rounded-xl bg-m3-surface-container/60 border border-m3-outline-variant/30">
                    <span className="text-m3-on-surface-variant block text-[11px] font-medium">Total Anggota</span>
                    <span className="text-lg font-bold text-m3-on-surface mt-0.5 block">{stats.total} Siswa</span>
                  </div>

                  <div className="p-3 rounded-xl bg-m3-surface-container/60 border border-m3-outline-variant/30">
                    <span className="text-emerald-900 dark:text-emerald-300 block text-[11px] font-semibold">
                      Sangat Baik
                    </span>
                    <span className="text-lg font-bold text-m3-on-surface mt-0.5 block">{stats.sangatBaik} Siswa</span>
                  </div>

                  <div className="p-3 rounded-xl bg-m3-surface-container/60 border border-m3-outline-variant/30">
                    <span className="text-blue-900 dark:text-blue-300 block text-[11px] font-semibold">
                      Baik
                    </span>
                    <span className="text-lg font-bold text-m3-on-surface mt-0.5 block">{stats.baik} Siswa</span>
                  </div>

                  <div className="p-3 rounded-xl bg-m3-surface-container/60 border border-m3-outline-variant/30">
                    <span className="text-amber-900 dark:text-amber-300 block text-[11px] font-semibold">
                      Cukup / Kurang
                    </span>
                    <span className="text-lg font-bold text-m3-on-surface mt-0.5 block">{stats.cukup + stats.kurang} Siswa</span>
                  </div>

                  <div className="p-3 rounded-xl bg-m3-surface-container/60 border border-m3-outline-variant/30 col-span-2 sm:col-span-1">
                    <span className="text-m3-on-surface-variant block text-[11px] font-medium">Kelengkapan Catatan</span>
                    <div className="flex items-center gap-2 mt-1">
                      <div className="flex-1 bg-m3-surface-container-high h-2 rounded-full overflow-hidden">
                        <div
                          className="bg-m3-primary h-full transition-all duration-300"
                          style={{ width: `${stats.completionPercent}%` }}
                        />
                      </div>
                      <span className="text-xs font-bold text-m3-on-surface">{stats.completionPercent}%</span>
                    </div>
                  </div>
                </div>
              </M3Card>

              {/* Members Table Card */}
              <M3Card className="p-4 sm:p-5 border border-m3-outline-variant/40 space-y-4">
                {/* Search & Filter Toolbar */}
                <div className="flex flex-col md:flex-row md:items-center justify-between gap-3">
                  <div className="flex flex-wrap items-center gap-2 flex-1">
                    <div className="relative flex-1 min-w-[200px] max-w-sm">
                      <Search className="w-4 h-4 absolute left-3 top-1/2 -translate-y-1/2 text-m3-outline" />
                      <input
                        type="text"
                        placeholder="Cari nama siswa, NISN, atau kelas..."
                        value={searchMember}
                        onChange={(e) => setSearchMember(e.target.value)}
                        className="w-full pl-9 pr-8 py-2 rounded-xl bg-m3-surface border border-m3-outline text-xs font-medium text-m3-on-surface focus:outline-none focus:border-m3-primary min-h-[40px]"
                      />
                      {searchMember && (
                        <button
                          type="button"
                          onClick={() => setSearchMember('')}
                          className="absolute right-2.5 top-1/2 -translate-y-1/2 p-1 text-m3-outline hover:text-m3-on-surface cursor-pointer"
                        >
                          <X className="w-3.5 h-3.5" />
                        </button>
                      )}
                    </div>

                    <select
                      value={filterRombel}
                      onChange={(e) => setFilterRombel(e.target.value)}
                      className="px-3 py-2 rounded-xl bg-m3-surface border border-m3-outline text-xs font-medium text-m3-on-surface focus:outline-none focus:border-m3-primary min-h-[40px] max-w-[160px]"
                    >
                      <option value="all">Semua Rombel</option>
                      {rombels.map((r) => (
                        <option key={r.id} value={r.id}>
                          {r.name}
                        </option>
                      ))}
                    </select>
                  </div>

                  <div className="flex items-center gap-2 shrink-0">
                    <M3Button
                      variant="filled"
                      onClick={handleSaveGrades}
                      disabled={isSaving || members.length === 0}
                      className="text-xs flex items-center gap-1.5"
                    >
                      {isSaving ? <RefreshCw className="w-4 h-4 animate-spin" /> : <Save className="w-4 h-4" />}
                      <span>Simpan Nilai Ekskul</span>
                    </M3Button>
                  </div>
                </div>

                {/* Quick Fill / Batch Toolbar */}
                {members.length > 0 && (
                  <div className="p-3 rounded-xl bg-m3-surface-container/40 border border-m3-outline-variant/30 flex flex-col lg:flex-row lg:items-center justify-between gap-3 text-xs">
                    <div className="flex items-center gap-2 flex-wrap">
                      <span className="font-bold text-m3-on-surface flex items-center gap-1.5 shrink-0">
                        <Sparkles className="w-3.5 h-3.5 text-m3-primary" />
                        Isi Cepat:
                      </span>
                      <span className="text-m3-on-surface-variant text-[11px]">
                        {selectedMemberIds.length > 0
                          ? `(${selectedMemberIds.length} siswa terpilih)`
                          : '(Semua siswa)'}
                      </span>
                      <div className="inline-flex items-center gap-1">
                        <button
                          type="button"
                          onClick={() => handleQuickSetPredicate('Sangat Baik')}
                          className="px-2.5 py-1 rounded-lg border border-emerald-300 dark:border-emerald-800 bg-emerald-50 dark:bg-emerald-950/50 text-emerald-900 dark:text-emerald-200 font-semibold text-[11px] hover:brightness-95 cursor-pointer min-h-[30px]"
                        >
                          Predikat Sangat Baik
                        </button>
                        <button
                          type="button"
                          onClick={() => handleQuickSetPredicate('Baik')}
                          className="px-2.5 py-1 rounded-lg border border-blue-300 dark:border-blue-800 bg-blue-50 dark:bg-blue-950/50 text-blue-900 dark:text-blue-200 font-semibold text-[11px] hover:brightness-95 cursor-pointer min-h-[30px]"
                        >
                          Predikat Baik
                        </button>
                      </div>
                    </div>

                    <div className="flex items-center gap-2 flex-wrap">
                      <span className="text-m3-on-surface-variant text-[11px] font-medium shrink-0">Template Catatan:</span>
                      <select
                        onChange={(e) => {
                          if (e.target.value) {
                            handleApplyNoteTemplate(e.target.value);
                            e.target.value = '';
                          }
                        }}
                        defaultValue=""
                        className="px-2.5 py-1 rounded-lg bg-m3-surface border border-m3-outline text-xs text-m3-on-surface focus:outline-none focus:border-m3-primary min-h-[32px] max-w-[240px]"
                      >
                        <option value="" disabled>
                          -- Terapkan Catatan Otomatis --
                        </option>
                        {NOTE_TEMPLATES.map((tmpl, idx) => (
                          <option key={idx} value={tmpl}>
                            {tmpl}
                          </option>
                        ))}
                      </select>

                      {selectedMemberIds.length > 0 && (
                        <button
                          type="button"
                          onClick={() => setIsBatchDeleteOpen(true)}
                          className="px-2.5 py-1 rounded-lg border border-m3-error/40 text-m3-error hover:bg-m3-error-container/20 font-semibold text-[11px] cursor-pointer min-h-[30px] flex items-center gap-1"
                        >
                          <Trash2 className="w-3 h-3" />
                          Hapus Terpilih ({selectedMemberIds.length})
                        </button>
                      )}
                    </div>
                  </div>
                )}

                {/* Table View */}
                {isLoading ? (
                  <TableSkeleton rows={5} cols={6} />
                ) : filteredMembers.length === 0 ? (
                  <div className="text-center py-12 text-m3-on-surface-variant">
                    <Users className="w-10 h-10 mx-auto text-m3-outline mb-2 opacity-50" />
                    <p className="text-xs font-semibold">
                      {members.length === 0
                        ? 'Belum ada siswa yang terdaftar di kegiatan ini.'
                        : 'Tidak ada siswa yang cocok dengan filter pencarian.'}
                    </p>
                    {members.length === 0 && (
                      <M3Button
                        variant="filled"
                        onClick={handleOpenAddMemberModal}
                        className="mt-3 text-xs"
                      >
                        <Plus className="w-3.5 h-3.5 mr-1" />
                        Daftarkan Siswa Sekarang
                      </M3Button>
                    )}
                  </div>
                ) : (
                  <div className="overflow-x-auto border border-m3-outline-variant/30 rounded-2xl">
                    <table className="w-full text-left text-xs border-collapse">
                      <thead>
                        <tr className="bg-m3-surface-container-high/60 text-m3-on-surface-variant font-bold border-b border-m3-outline-variant/40">
                          <th className="py-3 px-3 w-10 text-center">
                            <input
                              type="checkbox"
                              checked={isAllFilteredSelected}
                              onChange={handleToggleSelectAllMembers}
                              className="w-4 h-4 rounded text-m3-primary focus:ring-m3-primary cursor-pointer"
                              title="Pilih Semua Siswa yang Ditampilkan"
                              aria-label="Pilih Semua Siswa"
                            />
                          </th>
                          <th className="py-3 px-2 text-center w-10">No</th>
                          <th className="py-3 px-4 min-w-[200px]">Nama Peserta Didik</th>
                          <th className="py-3 px-3 min-w-[110px] text-center">Rombel</th>
                          <th className="py-3 px-3 min-w-[150px]">Predikat Capaian</th>
                          <th className="py-3 px-4 min-w-[280px]">Catatan / Keterangan Evaluasi</th>
                          <th className="py-3 px-3 text-center w-14">Aksi</th>
                        </tr>
                      </thead>
                      <tbody className="divide-y divide-m3-outline-variant/20 bg-m3-surface">
                        {filteredMembers.map((m, idx) => {
                          const isSelected = selectedMemberIds.includes(m.student_id);
                          return (
                            <tr
                              key={m.student_id}
                              className={`transition-colors ${
                                isSelected ? 'bg-m3-primary/5' : 'hover:bg-m3-surface-container/30'
                              }`}
                            >
                              <td className="py-3 px-3 text-center">
                                <input
                                  type="checkbox"
                                  checked={isSelected}
                                  onChange={() => handleToggleSelectMember(m.student_id)}
                                  className="w-4 h-4 rounded text-m3-primary focus:ring-m3-primary cursor-pointer"
                                  aria-label={`Pilih ${m.student_name}`}
                                />
                              </td>
                              <td className="py-3 px-2 text-center text-m3-outline font-medium">{idx + 1}</td>
                              <td className="py-3 px-4">
                                <p className="font-bold text-m3-on-surface">{m.student_name}</p>
                                <p className="text-[11px] text-m3-on-surface-variant">
                                  NISN: {m.nisn || '-'} {m.jenis_kelamin && `• ${m.jenis_kelamin}`}
                                </p>
                              </td>
                              <td className="py-3 px-3 text-center">
                                <span className="inline-block px-2.5 py-1 rounded-lg text-[11px] font-bold bg-m3-surface-container-high text-m3-on-surface border border-m3-outline-variant/40">
                                  {m.rombel_name || '-'}
                                </span>
                              </td>
                              <td className="py-3 px-3">
                                <select
                                  value={m.predikat || 'Baik'}
                                  onChange={(e) => handleGradeChange(m.student_id, 'predikat', e.target.value)}
                                  className={`w-full px-2.5 py-1.5 rounded-xl border text-xs font-bold focus:outline-none focus:ring-2 focus:ring-m3-primary min-h-[38px] ${
                                    m.predikat === 'Sangat Baik'
                                      ? 'bg-emerald-50 text-emerald-950 border-emerald-300 dark:bg-emerald-950/60 dark:text-emerald-200'
                                      : m.predikat === 'Baik'
                                      ? 'bg-blue-50 text-blue-950 border-blue-300 dark:bg-blue-950/60 dark:text-blue-200'
                                      : m.predikat === 'Cukup'
                                      ? 'bg-amber-50 text-amber-950 border-amber-300 dark:bg-amber-950/60 dark:text-amber-200'
                                      : 'bg-rose-50 text-rose-950 border-rose-300 dark:bg-rose-950/60 dark:text-rose-200'
                                  }`}
                                >
                                  <option value="Sangat Baik">Sangat Baik</option>
                                  <option value="Baik">Baik</option>
                                  <option value="Cukup">Cukup</option>
                                  <option value="Kurang">Kurang</option>
                                </select>
                              </td>
                              <td className="py-3 px-4">
                                <input
                                  type="text"
                                  placeholder="Catatan keaktifan atau prestasi..."
                                  value={m.keterangan || ''}
                                  onChange={(e) => handleGradeChange(m.student_id, 'keterangan', e.target.value)}
                                  className="w-full px-3 py-1.5 rounded-xl bg-m3-surface border border-m3-outline text-xs text-m3-on-surface focus:outline-none focus:border-m3-primary min-h-[38px]"
                                />
                              </td>
                              <td className="py-3 px-3 text-center">
                                <button
                                  type="button"
                                  onClick={() => setMemberToDelete(m)}
                                  className="p-1.5 rounded-full hover:bg-m3-error-container/40 text-m3-error transition-colors cursor-pointer min-h-[36px] min-w-[36px] flex items-center justify-center mx-auto"
                                  title="Keluarkan dari Ekskul"
                                  aria-label={`Keluarkan ${m.student_name}`}
                                >
                                  <Trash2 className="w-4 h-4" />
                                </button>
                              </td>
                            </tr>
                          );
                        })}
                      </tbody>
                    </table>
                  </div>
                )}
              </M3Card>
            </div>
          )}
        </div>
      )}

      {/* ------------------------------------------------------------- */}
      {/* FLOATING ACTION BAR: UNSAVED CHANGES                          */}
      {/* ------------------------------------------------------------- */}
      {unsavedCount > 0 && (
        <div className="fixed bottom-6 left-1/2 -translate-x-1/2 z-40 w-full max-w-xl px-4 animate-slideUp">
          <div className="p-3.5 rounded-2xl bg-m3-surface border border-m3-primary/30 shadow-xl flex items-center justify-between gap-3 text-xs">
            <div className="flex items-center gap-2">
              <span className="w-2.5 h-2.5 rounded-full bg-amber-500 animate-pulse" />
              <p className="font-semibold text-m3-on-surface">
                Terdapat <strong>{unsavedCount}</strong> perubahan nilai yang belum disimpan.
              </p>
            </div>
            <div className="flex items-center gap-2 shrink-0">
              <M3Button variant="text" onClick={handleRevertChanges} className="text-xs">
                Batalkan
              </M3Button>
              <M3Button
                variant="filled"
                onClick={handleSaveGrades}
                disabled={isSaving}
                className="text-xs flex items-center gap-1.5"
              >
                {isSaving ? <RefreshCw className="w-3.5 h-3.5 animate-spin" /> : <Save className="w-3.5 h-3.5" />}
                Simpan Rapor
              </M3Button>
            </div>
          </div>
        </div>
      )}

      {/* ------------------------------------------------------------- */}
      {/* MODAL: DAFTARKAN SISWA LINTAS KELAS                           */}
      {/* ------------------------------------------------------------- */}
      <M3Dialog
        isOpen={isAddMemberOpen}
        onClose={() => setIsAddMemberOpen(false)}
        title="Daftarkan Siswa Lintas Kelas"
      >
        <div className="space-y-4">
          <p className="text-xs text-m3-on-surface-variant">
            Pilih siswa dari seluruh rombel untuk didaftarkan ke kegiatan <strong>{currentEkskul?.nama}</strong>.
          </p>

          <div className="flex flex-col sm:flex-row gap-2">
            <select
              value={addMemberRombelFilter}
              onChange={(e) => handleRombelFilterChangeInModal(e.target.value)}
              className="px-3 py-2 rounded-xl bg-m3-surface border border-m3-outline text-xs font-semibold text-m3-on-surface focus:outline-none focus:border-m3-primary min-h-[42px]"
            >
              <option value="all">-- Semua Rombel --</option>
              {rombels.map((r) => (
                <option key={r.id} value={r.id}>
                  {r.name} ({r.tingkat ? `Tingkat ${r.tingkat}` : ''})
                </option>
              ))}
            </select>

            <div className="relative flex-1">
              <Search className="w-4 h-4 absolute left-3 top-1/2 -translate-y-1/2 text-m3-outline" />
              <input
                type="text"
                placeholder="Cari nama siswa atau NISN..."
                value={addMemberSearch}
                onChange={(e) => setAddMemberSearch(e.target.value)}
                className="w-full pl-9 pr-3.5 py-2 rounded-xl bg-m3-surface border border-m3-outline text-xs text-m3-on-surface focus:outline-none focus:border-m3-primary min-h-[42px]"
              />
            </div>
          </div>

          <div className="flex items-center justify-between text-xs py-1.5 border-b border-m3-outline-variant/30 font-medium text-m3-on-surface-variant">
            <span>Tersedia: {availableStudents.length} siswa</span>
            <button
              type="button"
              onClick={handleSelectAllAvailable}
              className="text-m3-primary hover:underline font-bold cursor-pointer"
            >
              {selectedStudentIdsToAdd.length === availableStudents.length && availableStudents.length > 0
                ? 'Batal Pilih Semua'
                : 'Pilih Semua Siswa'}
            </button>
          </div>

          {/* List of Available Students */}
          <div className="max-h-64 overflow-y-auto divide-y divide-m3-outline-variant/20 border border-m3-outline-variant/30 rounded-xl">
            {isLoadingStudents ? (
              <div className="p-8 text-center text-xs text-m3-outline">Memuat daftar peserta didik...</div>
            ) : availableStudents.length === 0 ? (
              <div className="p-8 text-center text-xs text-m3-outline">
                Tidak ada siswa yang sesuai dengan filter atau seluruh siswa sudah terdaftar.
              </div>
            ) : (
              availableStudents.map((st) => {
                const isChecked = selectedStudentIdsToAdd.includes(st.id);
                return (
                  <label
                    key={st.id}
                    className={`flex items-center justify-between p-3 text-xs hover:bg-m3-surface-container/50 cursor-pointer transition-colors ${
                      isChecked ? 'bg-m3-primary/5 font-semibold text-m3-primary' : 'text-m3-on-surface'
                    }`}
                  >
                    <div className="flex items-center gap-3">
                      <input
                        type="checkbox"
                        checked={isChecked}
                        onChange={() => handleToggleStudentSelection(st.id)}
                        className="w-4 h-4 rounded text-m3-primary focus:ring-m3-primary cursor-pointer"
                      />
                      <div>
                        <p className="font-bold text-xs">{st.name}</p>
                        <p className="text-[11px] text-m3-on-surface-variant">
                          {st.rombel?.name || 'Rombel -'} • NISN: {st.nisn || '-'}
                        </p>
                      </div>
                    </div>
                    <span className="text-[10px] px-2 py-0.5 rounded bg-m3-surface-container-high text-m3-on-surface-variant font-medium">
                      {st.rombel?.name || '-'}
                    </span>
                  </label>
                );
              })
            )}
          </div>

          <div className="flex items-center justify-between pt-2">
            <span className="text-xs text-m3-on-surface-variant font-medium">
              {selectedStudentIdsToAdd.length} siswa dipilih
            </span>
            <div className="flex items-center gap-2">
              <M3Button variant="text" onClick={() => setIsAddMemberOpen(false)}>
                Batal
              </M3Button>
              <M3Button
                variant="filled"
                onClick={handleSubmitAddMembers}
                disabled={selectedStudentIdsToAdd.length === 0}
                className="text-xs"
              >
                Daftarkan ke Ekskul
              </M3Button>
            </div>
          </div>
        </div>
      </M3Dialog>

      {/* ------------------------------------------------------------- */}
      {/* MODAL: KONFIRMASI HAPUS SISWA (SINGLE)                        */}
      {/* ------------------------------------------------------------- */}
      <M3Dialog
        isOpen={Boolean(memberToDelete)}
        onClose={() => setMemberToDelete(null)}
        title="Keluarkan Anggota Ekskul"
      >
        <div className="space-y-4 text-xs">
          <p className="text-m3-on-surface">
            Keluarkan <strong>{memberToDelete?.student_name}</strong> ({memberToDelete?.rombel_name}) dari kegiatan <strong>{currentEkskul?.nama}</strong>?
          </p>
          <p className="text-m3-error font-medium">
            Catatan: Nilai predikat dan catatan evaluasi siswa ini akan dihapus dari rapor semester aktif.
          </p>

          <div className="flex items-center justify-end gap-2 pt-2">
            <M3Button variant="text" onClick={() => setMemberToDelete(null)}>
              Batal
            </M3Button>
            <M3Button variant="filled" onClick={handleConfirmDeleteMember} className="bg-m3-error text-white hover:bg-m3-error/90">
              Keluarkan Siswa
            </M3Button>
          </div>
        </div>
      </M3Dialog>

      {/* ------------------------------------------------------------- */}
      {/* MODAL: KONFIRMASI HAPUS SISWA (BATCH)                         */}
      {/* ------------------------------------------------------------- */}
      <M3Dialog
        isOpen={isBatchDeleteOpen}
        onClose={() => setIsBatchDeleteOpen(false)}
        title="Keluarkan Beberapa Anggota Sekaligus"
      >
        <div className="space-y-4 text-xs">
          <p className="text-m3-on-surface">
            Apakah Anda yakin ingin mengeluarkan <strong>{selectedMemberIds.length} siswa terpilih</strong> dari kegiatan <strong>{currentEkskul?.nama}</strong>?
          </p>
          <p className="text-m3-error font-medium">
            Catatan: Nilai predikat dan evaluasi seluruh siswa terpilih akan dihapus dari rapor semester aktif.
          </p>

          <div className="flex items-center justify-end gap-2 pt-2">
            <M3Button variant="text" onClick={() => setIsBatchDeleteOpen(false)}>
              Batal
            </M3Button>
            <M3Button variant="filled" onClick={handleConfirmBatchDelete} className="bg-m3-error text-white hover:bg-m3-error/90">
              Keluarkan {selectedMemberIds.length} Siswa
            </M3Button>
          </div>
        </div>
      </M3Dialog>

      {/* ------------------------------------------------------------- */}
      {/* MODAL ADMIN: KELOLA MASTER EKSKUL                             */}
      {/* ------------------------------------------------------------- */}
      <M3Dialog
        isOpen={isMasterModalOpen}
        onClose={() => setIsMasterModalOpen(false)}
        title={editingMaster ? 'Edit Kegiatan Ekstrakurikuler' : 'Tambah Kegiatan Ekstrakurikuler'}
      >
        <form onSubmit={handleSaveMaster} className="space-y-4 text-xs">
          <M3TextField
            label="Nama Ekstrakurikuler"
            required
            placeholder="Contoh: Pramuka, Futsal, Tari Tradisional, dsb."
            value={masterFormData.nama}
            onChange={(e) => setMasterFormData({ ...masterFormData, nama: e.target.value })}
          />

          <div>
            <label className="block text-xs font-bold text-m3-on-surface-variant mb-1.5">
              Kategori Kegiatan
            </label>
            <select
              value={masterFormData.kategori}
              onChange={(e) => setMasterFormData({ ...masterFormData, kategori: e.target.value })}
              className="w-full px-3.5 py-2.5 rounded-xl bg-m3-surface border border-m3-outline text-xs font-semibold text-m3-on-surface focus:outline-none focus:border-m3-primary min-h-[44px]"
            >
              <option value="Wajib">Wajib (Contoh: Pramuka)</option>
              <option value="Pilihan">Pilihan</option>
              <option value="Olahraga">Olahraga</option>
              <option value="Kesenian">Kesenian & Budaya</option>
              <option value="Keagamaan">Keagamaan / Rohis</option>
              <option value="Kepemimpinan">Kepemimpinan (PMR, Paskibra, OSIS)</option>
            </select>
          </div>

          <div>
            <label className="block text-xs font-bold text-m3-on-surface-variant mb-1.5">
              Guru Pembina Penanggung Jawab
            </label>
            <SearchableTeacherSelect
              teachers={teachers}
              selectedTeacherId={masterFormData.pembina_id}
              onSelect={(teacherId: string) => setMasterFormData({ ...masterFormData, pembina_id: teacherId })}
              placeholder="-- Pilih Guru Pembina --"
              allowClear
            />
          </div>

          <M3TextField
            label="Deskripsi Singkat"
            placeholder="Deskripsi kegiatan atau fokus pembinaan..."
            value={masterFormData.deskripsi}
            onChange={(e) => setMasterFormData({ ...masterFormData, deskripsi: e.target.value })}
          />

          <div className="flex items-center gap-2 pt-1">
            <input
              type="checkbox"
              id="isActiveEkskul"
              checked={masterFormData.is_active}
              onChange={(e) => setMasterFormData({ ...masterFormData, is_active: e.target.checked })}
              className="w-4 h-4 rounded text-m3-primary focus:ring-m3-primary cursor-pointer"
            />
            <label htmlFor="isActiveEkskul" className="font-semibold text-m3-on-surface cursor-pointer">
              Kegiatan Aktif pada Semester Ini
            </label>
          </div>

          <div className="flex items-center justify-end gap-2 pt-3 border-t border-m3-outline-variant/30">
            <M3Button variant="text" onClick={() => setIsMasterModalOpen(false)}>
              Batal
            </M3Button>
            <M3Button variant="filled" type="submit">
              {editingMaster ? 'Simpan Perubahan' : 'Tambah Kegiatan'}
            </M3Button>
          </div>
        </form>
      </M3Dialog>
    </div>
  );
};
