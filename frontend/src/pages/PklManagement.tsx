import React, { useState, useEffect, useMemo, useCallback, useId, useRef } from 'react';
import {
  Briefcase,
  Building2,
  Plus,
  Edit2,
  Trash2,
  Users,
  CheckCircle2,
  AlertCircle,
  Search,
  RefreshCw,
  Download,
  Target,
  ShieldCheck,
  Lock,
} from 'lucide-react';
import { useAuth } from '../context/AuthContext';
import { pklService } from '../services/pkl.service';
import { isAbortError } from '../services/api';
import {
  K3Assignment,
  PklDudika,
  PklGroup,
  AvailablePklStudent,
  PklLearningObjective,
  PklMonitoringResponse,
  User,
} from '../types';
import { M3Button, M3Card, M3TextField, M3Dialog } from '../components/m3';
import { Skeleton } from '../components/common/Skeleton';
import { useDebouncedValue } from '../hooks/useDebouncedValue';

type ActiveTab = 'groups' | 'dudikas' | 'tps' | 'monitoring' | 'k3';

export const PklManagement: React.FC = () => {
  const { user } = useAuth();
  const isAdmin = user?.role === 'admin';

  const [activeTab, setActiveTab] = useState<ActiveTab>('groups');
  const [jurusans, setJurusans] = useState<string[]>([]);
  const [selectedJurusan, setSelectedJurusan] = useState<string>('');
  const [teachers, setTeachers] = useState<User[]>([]);
  const [dudikas, setDudikas] = useState<PklDudika[]>([]);
  const [groups, setGroups] = useState<PklGroup[]>([]);
  const [tps, setTps] = useState<PklLearningObjective[]>([]);
  const [monitoring, setMonitoring] = useState<PklMonitoringResponse | null>(null);
  const [k3Assignments, setK3Assignments] = useState<K3Assignment[]>([]);

  const [isLoading, setIsLoading] = useState(true);
  const [isSubmitting, setIsSubmitting] = useState(false);
  const [deletingKey, setDeletingKey] = useState<string | null>(null);
  const deletingKeyRef = useRef<string | null>(null);
  const groupsAbortRef = useRef<AbortController | null>(null);
  const groupsFetchIdRef = useRef<number>(0);
  const tpsAbortRef = useRef<AbortController | null>(null);
  const tpsFetchIdRef = useRef<number>(0);
  const studentsAbortRef = useRef<AbortController | null>(null);
  const studentsFetchIdRef = useRef<number>(0);
  const [errorMsg, setErrorMsg] = useState<string | null>(null);
  const [successMsg, setSuccessMsg] = useState<string | null>(null);
  const [groupSearch, setGroupSearch] = useState('');
  const [dudikaSearch, setDudikaSearch] = useState('');

  // Group Modal state
  const [isGroupModalOpen, setIsGroupModalOpen] = useState(false);
  const [editingGroup, setEditingGroup] = useState<PklGroup | null>(null);
  const [formJurusan, setFormJurusan] = useState('');
  const [formDudikaId, setFormDudikaId] = useState('');
  const [formTutorNama, setFormTutorNama] = useState('');
  const [formTutorJabatan, setFormTutorJabatan] = useState('');
  const [formPembimbingId, setFormPembimbingId] = useState('');
  const [formTanggalMulai, setFormTanggalMulai] = useState('');
  const [formTanggalSelesai, setFormTanggalSelesai] = useState('');
  const [formCatatan, setFormCatatan] = useState('');
  const [selectedStudentIds, setSelectedStudentIds] = useState<string[]>([]);
  const [availableStudents, setAvailableStudents] = useState<AvailablePklStudent[]>([]);
  const [loadingStudents, setLoadingStudents] = useState(false);
  const [studentModalSearch, setStudentModalSearch] = useState('');
  const [includeAllTingkat, setIncludeAllTingkat] = useState(false);

  // Quick-add DUDIKA inside group modal
  const [showQuickDudika, setShowQuickDudika] = useState(false);
  const [quickDudikaNama, setQuickDudikaNama] = useState('');
  const [quickDudikaAlamat, setQuickDudikaAlamat] = useState('');

  // DUDIKA Modal state
  const [isDudikaModalOpen, setIsDudikaModalOpen] = useState(false);
  const [editingDudika, setEditingDudika] = useState<PklDudika | null>(null);
  const [dudikaNama, setDudikaNama] = useState('');
  const [dudikaAlamat, setDudikaAlamat] = useState('');
  const [dudikaBidang, setDudikaBidang] = useState('');
  const [dudikaPimpinan, setDudikaPimpinan] = useState('');
  const [dudikaTelepon, setDudikaTelepon] = useState('');

  // TP Modal state
  const [isTpModalOpen, setIsTpModalOpen] = useState(false);
  const [editingTp, setEditingTp] = useState<PklLearningObjective | null>(null);
  const [tpElemen, setTpElemen] = useState('');
  const [tpKode, setTpKode] = useState('');
  const [tpDeskripsi, setTpDeskripsi] = useState('');
  const [tpUrutan, setTpUrutan] = useState('1');

  // K3 Modal state (Admin only)
  const [isK3ModalOpen, setIsK3ModalOpen] = useState(false);
  const [k3GuruId, setK3GuruId] = useState('');
  const [k3JurusanKode, setK3JurusanKode] = useState('');
  const [k3JurusanNama, setK3JurusanNama] = useState('');

  const jurusanFilterId = useId();
  const groupJurusanId = useId();
  const groupDudikaId = useId();
  const groupPembimbingId = useId();
  const k3GuruSelectId = useId();
  const k3JurusanSelectId = useId();

  const flashSuccess = (msg: string) => {
    setSuccessMsg(msg);
    setErrorMsg(null);
    setTimeout(() => setSuccessMsg(null), 5000);
  };

  useEffect(() => {
    return () => {
      groupsAbortRef.current?.abort();
      tpsAbortRef.current?.abort();
      studentsAbortRef.current?.abort();
    };
  }, []);

  const loadBaseData = useCallback(async () => {
    setIsLoading(true);
    setErrorMsg(null);
    try {
      const [jRes, tRes, dRes, k3Res] = await Promise.all([
        pklService.getAvailableJurusans(),
        pklService.getPklTeachers(),
        pklService.listDudikas(),
        isAdmin ? pklService.getK3Assignments() : Promise.resolve(null),
      ]);
      const jList = jRes.jurusans || [];
      setJurusans(jList);
      setTeachers(tRes.teachers || []);
      setDudikas(dRes.dudikas || []);

      if (!isAdmin && jList.length > 0) {
        setSelectedJurusan((prev) => prev || jList[0]);
      }

      if (k3Res) {
        setK3Assignments(k3Res.k3_assignments || []);
      }
    } catch (err: any) {
      if (!isAbortError(err)) {
        setErrorMsg(err.message || 'Gagal memuat data awal modul PKL');
      }
    } finally {
      setIsLoading(false);
    }
  }, [isAdmin]);

  useEffect(() => {
    loadBaseData();
  }, [loadBaseData]);

  const loadGroupsAndMonitoring = useCallback(async () => {
    groupsAbortRef.current?.abort();
    const controller = new AbortController();
    groupsAbortRef.current = controller;
    const fetchId = ++groupsFetchIdRef.current;

    try {
      const [gRes, mRes] = await Promise.all([
        pklService.listGroups(selectedJurusan ? { jurusan_kode: selectedJurusan } : undefined, controller.signal),
        pklService.getMonitoring(selectedJurusan || undefined, controller.signal),
      ]);
      if (controller.signal.aborted || groupsFetchIdRef.current !== fetchId) return;
      setGroups(gRes.groups || []);
      setMonitoring(mRes);
    } catch (err: any) {
      if (!isAbortError(err) && groupsFetchIdRef.current === fetchId) {
        setErrorMsg(err.message || 'Gagal memuat kelompok PKL');
      }
    }
  }, [selectedJurusan]);

  useEffect(() => {
    if (!isLoading) {
      loadGroupsAndMonitoring();
    }
  }, [isLoading, loadGroupsAndMonitoring]);

  const activeTpJurusan = selectedJurusan || jurusans[0] || '';

  const loadTps = useCallback(async () => {
    if (!activeTpJurusan) {
      tpsAbortRef.current?.abort();
      setTps([]);
      return;
    }

    tpsAbortRef.current?.abort();
    const controller = new AbortController();
    tpsAbortRef.current = controller;
    const fetchId = ++tpsFetchIdRef.current;

    try {
      const res = await pklService.listLearningObjectives(activeTpJurusan, controller.signal);
      if (controller.signal.aborted || tpsFetchIdRef.current !== fetchId) return;
      setTps(res.learning_objectives || []);
    } catch (err: any) {
      if (!isAbortError(err) && tpsFetchIdRef.current === fetchId) {
        setErrorMsg(err.message || 'Gagal memuat Tujuan Pembelajaran PKL');
      }
    }
  }, [activeTpJurusan]);

  useEffect(() => {
    if (activeTab === 'tps' && activeTpJurusan) {
      loadTps();
    }
  }, [activeTab, activeTpJurusan, loadTps]);

  const loadAvailableStudentsForModal = useCallback(
    async (jurusan: string, excludeGroupId?: string, allTingkat?: boolean) => {
      if (!jurusan) {
        studentsAbortRef.current?.abort();
        setAvailableStudents([]);
        return;
      }

      studentsAbortRef.current?.abort();
      const controller = new AbortController();
      studentsAbortRef.current = controller;
      const fetchId = ++studentsFetchIdRef.current;

      setLoadingStudents(true);
      try {
        const res = await pklService.getAvailableStudents(
          {
            jurusan_kode: jurusan,
            exclude_group_id: excludeGroupId,
            all_tingkat: allTingkat,
          },
          controller.signal
        );
        if (controller.signal.aborted || studentsFetchIdRef.current !== fetchId) return;
        setAvailableStudents(res.students || []);
      } catch (err: any) {
        if (!isAbortError(err) && studentsFetchIdRef.current === fetchId) {
          setErrorMsg(err.message || 'Gagal memuat daftar siswa jurusan');
        }
      } finally {
        if (studentsFetchIdRef.current === fetchId) {
          setLoadingStudents(false);
        }
      }
    },
    []
  );

  useEffect(() => {
    if (isGroupModalOpen && formJurusan) {
      loadAvailableStudentsForModal(formJurusan, editingGroup?.id, includeAllTingkat);
    } else if (!isGroupModalOpen) {
      studentsAbortRef.current?.abort();
    }
  }, [isGroupModalOpen, formJurusan, editingGroup, includeAllTingkat, loadAvailableStudentsForModal]);

  const openCreateGroupModal = () => {
    const defaultJur = selectedJurusan || jurusans[0] || '';
    setEditingGroup(null);
    setFormJurusan(defaultJur);
    setFormDudikaId(dudikas[0]?.id || '');
    setFormTutorNama('');
    setFormTutorJabatan('');
    setFormPembimbingId('');
    setFormTanggalMulai('');
    setFormTanggalSelesai('');
    setFormCatatan('');
    setSelectedStudentIds([]);
    setStudentModalSearch('');
    setIncludeAllTingkat(false);
    setShowQuickDudika(false);
    setIsGroupModalOpen(true);
  };

  const openEditGroupModal = (grp: PklGroup) => {
    setEditingGroup(grp);
    setFormJurusan(grp.jurusan_kode);
    setFormDudikaId(grp.dudika_id);
    setFormTutorNama(grp.tutor_dudika_nama);
    setFormTutorJabatan(grp.tutor_dudika_jabatan || '');
    setFormPembimbingId(grp.pembimbing_id);
    setFormTanggalMulai(grp.tanggal_mulai || '');
    setFormTanggalSelesai(grp.tanggal_selesai || '');
    setFormCatatan(grp.catatan || '');
    setSelectedStudentIds((grp.members || []).map((m) => m.student_id));
    setStudentModalSearch('');
    setIncludeAllTingkat(false);
    setShowQuickDudika(false);
    setIsGroupModalOpen(true);
  };

  const handleQuickAddDudika = async () => {
    if (!quickDudikaNama.trim()) return;
    setIsSubmitting(true);
    try {
      const res = await pklService.createDudika({
        nama: quickDudikaNama.trim(),
        alamat: quickDudikaAlamat.trim(),
        bidang_usaha: '',
        nama_pimpinan: '',
        telepon: '',
      });
      setDudikas((prev) => [...prev, res.dudika].sort((a, b) => a.nama.localeCompare(b.nama)));
      setFormDudikaId(res.dudika.id);
      setQuickDudikaNama('');
      setQuickDudikaAlamat('');
      setShowQuickDudika(false);
    } catch (err: any) {
      setErrorMsg(err.message || 'Gagal menambah DUDIKA baru');
    } finally {
      setIsSubmitting(false);
    }
  };

  const handleSaveGroup = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!formJurusan || !formDudikaId || !formTutorNama.trim() || !formPembimbingId) {
      setErrorMsg('Jurusan, DUDIKA, Nama Tutor DUDIKA, dan Guru Pembimbing wajib diisi.');
      return;
    }
    if (selectedStudentIds.length === 0) {
      setErrorMsg('Pilih minimal 1 siswa anggota kelompok PKL.');
      return;
    }

    setIsSubmitting(true);
    setErrorMsg(null);
    try {
      const payload = {
        jurusan_kode: formJurusan,
        dudika_id: formDudikaId,
        tutor_dudika_nama: formTutorNama.trim(),
        tutor_dudika_jabatan: formTutorJabatan.trim(),
        pembimbing_id: formPembimbingId,
        tanggal_mulai: formTanggalMulai,
        tanggal_selesai: formTanggalSelesai,
        catatan: formCatatan.trim(),
        student_ids: selectedStudentIds,
      };
      if (editingGroup) {
        const res = await pklService.updateGroup(editingGroup.id, payload);
        flashSuccess(res.message);
      } else {
        const res = await pklService.createGroup(payload);
        flashSuccess(res.message);
      }
      setIsGroupModalOpen(false);
      await loadGroupsAndMonitoring();
    } catch (err: any) {
      setErrorMsg(err.message || 'Gagal menyimpan kelompok PKL');
    } finally {
      setIsSubmitting(false);
    }
  };

  const handleDeleteGroup = async (grp: PklGroup) => {
    if (deletingKeyRef.current !== null) return;
    if (!window.confirm(`Hapus kelompok PKL di ${grp.dudika?.nama || 'DUDIKA ini'}?`)) return;
    const key = `group:${grp.id}`;
    deletingKeyRef.current = key;
    setDeletingKey(key);
    try {
      const res = await pklService.deleteGroup(grp.id);
      flashSuccess(res.message);
      await loadGroupsAndMonitoring();
    } catch (err: any) {
      setErrorMsg(err.message || 'Gagal menghapus kelompok PKL');
    } finally {
      deletingKeyRef.current = null;
      setDeletingKey(null);
    }
  };

  const toggleStudentSelection = (studentId: string) => {
    setSelectedStudentIds((prev) =>
      prev.includes(studentId) ? prev.filter((id) => id !== studentId) : [...prev, studentId]
    );
  };

  // DUDIKA handlers
  const openDudikaModal = (d?: PklDudika) => {
    setEditingDudika(d || null);
    setDudikaNama(d?.nama || '');
    setDudikaAlamat(d?.alamat || '');
    setDudikaBidang(d?.bidang_usaha || '');
    setDudikaPimpinan(d?.nama_pimpinan || '');
    setDudikaTelepon(d?.telepon || '');
    setIsDudikaModalOpen(true);
  };

  const handleSaveDudika = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!dudikaNama.trim()) {
      setErrorMsg('Nama DUDIKA wajib diisi.');
      return;
    }
    setIsSubmitting(true);
    try {
      const payload = {
        nama: dudikaNama.trim(),
        alamat: dudikaAlamat.trim(),
        bidang_usaha: dudikaBidang.trim(),
        nama_pimpinan: dudikaPimpinan.trim(),
        telepon: dudikaTelepon.trim(),
      };
      if (editingDudika) {
        const res = await pklService.updateDudika(editingDudika.id, payload);
        flashSuccess(res.message);
      } else {
        const res = await pklService.createDudika(payload);
        flashSuccess(res.message);
      }
      setIsDudikaModalOpen(false);
      const dRes = await pklService.listDudikas();
      setDudikas(dRes.dudikas || []);
    } catch (err: any) {
      setErrorMsg(err.message || 'Gagal menyimpan data DUDIKA');
    } finally {
      setIsSubmitting(false);
    }
  };

  const handleDeleteDudika = async (d: PklDudika) => {
    if (deletingKeyRef.current !== null) return;
    if (!window.confirm(`Hapus master DUDIKA "${d.nama}"?`)) return;
    const key = `dudika:${d.id}`;
    deletingKeyRef.current = key;
    setDeletingKey(key);
    try {
      const res = await pklService.deleteDudika(d.id);
      flashSuccess(res.message);
      const dRes = await pklService.listDudikas();
      setDudikas(dRes.dudikas || []);
    } catch (err: any) {
      setErrorMsg(err.message || 'Gagal menghapus DUDIKA');
    } finally {
      deletingKeyRef.current = null;
      setDeletingKey(null);
    }
  };

  // TP handlers
  const openTpModal = (tp?: PklLearningObjective) => {
    setEditingTp(tp || null);
    setTpElemen(tp?.elemen || '');
    setTpKode(tp?.kode_tp || `TP-PKL-${tps.length + 1}`);
    setTpDeskripsi(tp?.deskripsi || '');
    setTpUrutan(String(tp?.urutan || tps.length + 1));
    setIsTpModalOpen(true);
  };

  const handleSaveTp = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!activeTpJurusan || !tpElemen.trim() || !tpKode.trim() || !tpDeskripsi.trim()) {
      setErrorMsg('Elemen, Kode TP, dan Deskripsi wajib diisi.');
      return;
    }
    setIsSubmitting(true);
    try {
      if (editingTp) {
        const res = await pklService.updateLearningObjective(editingTp.id, {
          elemen: tpElemen.trim(),
          kode_tp: tpKode.trim(),
          deskripsi: tpDeskripsi.trim(),
          urutan: parseInt(tpUrutan, 10) || 1,
        });
        flashSuccess(res.message);
      } else {
        const res = await pklService.createLearningObjective({
          jurusan_kode: activeTpJurusan,
          elemen: tpElemen.trim(),
          kode_tp: tpKode.trim(),
          deskripsi: tpDeskripsi.trim(),
          urutan: parseInt(tpUrutan, 10) || tps.length + 1,
        });
        flashSuccess(res.message);
      }
      setIsTpModalOpen(false);
      await loadTps();
    } catch (err: any) {
      setErrorMsg(err.message || 'Gagal menyimpan TP PKL');
    } finally {
      setIsSubmitting(false);
    }
  };

  const handleDeleteTp = async (tp: PklLearningObjective) => {
    if (deletingKeyRef.current !== null) return;
    if (!window.confirm(`Hapus TP "${tp.kode_tp}: ${tp.elemen}"?`)) return;
    const key = `tp:${tp.id}`;
    deletingKeyRef.current = key;
    setDeletingKey(key);
    try {
      const res = await pklService.deleteLearningObjective(tp.id);
      flashSuccess(res.message);
      await loadTps();
    } catch (err: any) {
      setErrorMsg(err.message || 'Gagal menghapus TP PKL');
    } finally {
      deletingKeyRef.current = null;
      setDeletingKey(null);
    }
  };

  // K3 Assignment handlers (Admin only)
  const handleAddK3 = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!k3GuruId || !k3JurusanKode.trim()) {
      setErrorMsg('Pilih guru dan kode jurusan K3.');
      return;
    }
    setIsSubmitting(true);
    try {
      const res = await pklService.createK3Assignment({
        guru_id: k3GuruId,
        jurusan_kode: k3JurusanKode.trim(),
        jurusan_nama: k3JurusanNama.trim(),
      });
      flashSuccess(res.message);
      setIsK3ModalOpen(false);
      setK3GuruId('');
      setK3JurusanKode('');
      setK3JurusanNama('');
      const k3Res = await pklService.getK3Assignments();
      setK3Assignments(k3Res.k3_assignments || []);
    } catch (err: any) {
      setErrorMsg(err.message || 'Gagal menyimpan penugasan K3');
    } finally {
      setIsSubmitting(false);
    }
  };

  const handleDeleteK3 = async (item: K3Assignment) => {
    if (deletingKeyRef.current !== null) return;
    if (!window.confirm(`Hapus jabatan K3 ${item.jurusan_kode} dari ${item.guru?.name || 'guru ini'}?`)) return;
    const key = `k3:${item.id}`;
    deletingKeyRef.current = key;
    setDeletingKey(key);
    try {
      const res = await pklService.deleteK3Assignment(item.id);
      flashSuccess(res.message);
      const k3Res = await pklService.getK3Assignments();
      setK3Assignments(k3Res.k3_assignments || []);
    } catch (err: any) {
      setErrorMsg(err.message || 'Gagal menghapus penugasan K3');
    } finally {
      deletingKeyRef.current = null;
      setDeletingKey(null);
    }
  };

  const handleDownloadCSV = async () => {
    try {
      await pklService.downloadCertificateCSV(selectedJurusan || undefined);
      flashSuccess('File CSV data dasar sertifikat PKL berhasil diunduh.');
    } catch (err: any) {
      setErrorMsg(err.message || 'Gagal mengunduh CSV');
    }
  };

  const debouncedGroupSearch = useDebouncedValue(groupSearch, 200);
  const debouncedDudikaSearch = useDebouncedValue(dudikaSearch, 200);
  const debouncedStudentModalSearch = useDebouncedValue(studentModalSearch, 200);

  const selectedStudentIdSet = useMemo(() => new Set(selectedStudentIds), [selectedStudentIds]);

  const filteredGroups = useMemo(() => {
    const q = debouncedGroupSearch.trim().toLowerCase();
    if (!q) return groups;
    return groups.filter(
      (g) =>
        g.dudika?.nama.toLowerCase().includes(q) ||
        g.tutor_dudika_nama.toLowerCase().includes(q) ||
        g.pembimbing?.name.toLowerCase().includes(q) ||
        g.jurusan_kode.toLowerCase().includes(q) ||
        g.members?.some((m) => m.student?.name.toLowerCase().includes(q))
    );
  }, [groups, debouncedGroupSearch]);

  const filteredDudikas = useMemo(() => {
    const q = debouncedDudikaSearch.trim().toLowerCase();
    if (!q) return dudikas;
    return dudikas.filter(
      (d) =>
        d.nama.toLowerCase().includes(q) ||
        d.alamat.toLowerCase().includes(q) ||
        d.bidang_usaha.toLowerCase().includes(q)
    );
  }, [dudikas, debouncedDudikaSearch]);

  const filteredModalStudents = useMemo(() => {
    const q = debouncedStudentModalSearch.trim().toLowerCase();
    if (!q) return availableStudents;
    return availableStudents.filter(
      (s) =>
        s.name.toLowerCase().includes(q) ||
        s.rombel_name.toLowerCase().includes(q) ||
        s.nisn?.includes(q) ||
        s.nis?.includes(q)
    );
  }, [availableStudents, debouncedStudentModalSearch]);

  if (isLoading) {
    return (
      <div className="space-y-6 max-w-6xl mx-auto pb-12">
        <Skeleton className="h-12 w-72 rounded-xl" />
        <div className="grid grid-cols-1 sm:grid-cols-4 gap-4">
          <Skeleton className="h-24 rounded-2xl" />
          <Skeleton className="h-24 rounded-2xl" />
          <Skeleton className="h-24 rounded-2xl" />
          <Skeleton className="h-24 rounded-2xl" />
        </div>
        <Skeleton className="h-72 rounded-2xl" />
      </div>
    );
  }

  const tabs: { key: ActiveTab; label: string; show: boolean }[] = [
    { key: 'groups', label: 'Kelompok & Penempatan', show: true },
    { key: 'dudikas', label: 'Master DUDIKA', show: true },
    { key: 'tps', label: 'TP PKL (4 Elemen)', show: true },
    { key: 'monitoring', label: 'Monitoring & Sertifikat', show: true },
    { key: 'k3', label: 'Penugasan K3', show: isAdmin },
  ];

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
              Manajemen PKL
            </h1>
            <p className="text-xs text-m3-on-surface-variant">
              {isAdmin
                ? 'Kelola DUDIKA, kelompok bimbingan, penugasan K3, TP PKL, dan data dasar sertifikat.'
                : `Pengelolaan PKL untuk jurusan ${jurusans.join(', ') || '-'}.`}
            </p>
          </div>
        </div>

        <div className="flex flex-wrap items-center gap-2">
          <div className="flex items-center gap-2">
            <label htmlFor={jurusanFilterId} className="text-xs font-semibold text-m3-on-surface-variant">
              Jurusan:
            </label>
            <select
              id={jurusanFilterId}
              value={selectedJurusan}
              onChange={(e) => setSelectedJurusan(e.target.value)}
              className="min-h-[40px] bg-m3-surface text-m3-on-surface text-xs font-semibold rounded-xl px-3 border border-m3-outline-variant focus:border-m3-primary focus-visible:ring-2 focus-visible:ring-m3-primary/40 outline-none"
            >
              {isAdmin && <option value="">Semua Jurusan</option>}
              {jurusans.map((j) => (
                <option key={j} value={j}>
                  {j}
                </option>
              ))}
            </select>
          </div>

          <M3Button
            variant="outlined"
            size="sm"
            onClick={() => loadGroupsAndMonitoring()}
            icon={<RefreshCw className="w-4 h-4" />}
          >
            Segarkan
          </M3Button>
        </div>
      </div>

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

      {/* Real Data Summary Row */}
      {monitoring && (
        <div className="grid grid-cols-2 lg:grid-cols-4 gap-3">
          <M3Card variant="filled" className="p-4">
            <p className="text-[11px] font-bold uppercase tracking-wider text-m3-on-surface-variant">Siswa Kelas XII</p>
            <p className="text-2xl font-black text-m3-on-surface mt-1">{monitoring.summary.total_students_xii}</p>
            <p className="text-[11px] text-m3-on-surface-variant mt-0.5">
              {monitoring.summary.placed_students} sudah ditempatkan
            </p>
          </M3Card>

          <M3Card variant="filled" className="p-4">
            <p className="text-[11px] font-bold uppercase tracking-wider text-m3-on-surface-variant">Belum Ditempatkan</p>
            <p className={`text-2xl font-black mt-1 ${monitoring.summary.unplaced_students > 0 ? 'text-amber-700' : 'text-emerald-700'}`}>
              {monitoring.summary.unplaced_students}
            </p>
            <p className="text-[11px] text-m3-on-surface-variant mt-0.5">
              {monitoring.summary.unplaced_students > 0 ? 'Perlu dimasukkan kelompok' : 'Semua sudah terjadwal'}
            </p>
          </M3Card>

          <M3Card variant="filled" className="p-4">
            <p className="text-[11px] font-bold uppercase tracking-wider text-m3-on-surface-variant">Kelompok DUDIKA</p>
            <p className="text-2xl font-black text-m3-on-surface mt-1">{monitoring.summary.total_groups}</p>
            <p className="text-[11px] text-m3-on-surface-variant mt-0.5">
              {monitoring.pembimbing_progress.length} guru pembimbing aktif
            </p>
          </M3Card>

          <M3Card variant="filled" className="p-4">
            <p className="text-[11px] font-bold uppercase tracking-wider text-m3-on-surface-variant">Nilai PKL Masuk</p>
            <p className="text-2xl font-black text-m3-primary mt-1">
              {monitoring.summary.graded_students} / {monitoring.summary.placed_students}
            </p>
            <p className="text-[11px] text-m3-on-surface-variant mt-0.5">Siswa sudah dinilai</p>
          </M3Card>
        </div>
      )}

      {/* Navigation Tabs */}
      <div className="flex items-center gap-1.5 overflow-x-auto pb-1 border-b border-m3-outline-variant/40">
        {tabs
          .filter((t) => t.show)
          .map((tab) => (
            <button
              key={tab.key}
              type="button"
              onClick={() => setActiveTab(tab.key)}
              className={`px-4 py-2.5 rounded-t-xl text-xs font-bold whitespace-nowrap min-h-[44px] cursor-pointer transition-colors focus-visible:ring-2 focus-visible:ring-m3-primary/40 outline-none ${
                activeTab === tab.key
                  ? 'bg-m3-secondary-container text-m3-on-secondary-container border-b-2 border-m3-primary'
                  : 'text-m3-on-surface-variant hover:bg-m3-surface-container'
              }`}
            >
              {tab.label}
            </button>
          ))}
      </div>

      {/* TAB 1: KELOMPOK & PENEMPATAN */}
      {activeTab === 'groups' && (
        <div className="space-y-4">
          <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-3">
            <div className="w-full sm:max-w-sm">
              <M3TextField
                placeholder="Cari DUDIKA, tutor, pembimbing, atau siswa..."
                value={groupSearch}
                onChange={(e) => setGroupSearch(e.target.value)}
                leadingIcon={<Search className="w-4 h-4" />}
              />
            </div>

            <M3Button
              variant="filled"
              onClick={openCreateGroupModal}
              icon={<Plus className="w-4 h-4" />}
            >
              Buat Kelompok PKL
            </M3Button>
          </div>

          {filteredGroups.length === 0 ? (
            <M3Card variant="elevated" className="p-10 text-center space-y-2">
              <Briefcase className="w-10 h-10 text-m3-outline mx-auto" />
              <p className="text-sm font-bold text-m3-on-surface">Belum ada kelompok PKL</p>
              <p className="text-xs text-m3-on-surface-variant max-w-md mx-auto">
                Klik tombol &quot;Buat Kelompok PKL&quot; untuk memasangkan DUDIKA, nama tutor DUDIKA, guru pembimbing sekolah, dan anggota siswa.
              </p>
            </M3Card>
          ) : (
            <div className="grid grid-cols-1 md:grid-cols-2 gap-4">
              {filteredGroups.map((grp) => {
                const isDone = grp.member_count > 0 && grp.graded_count >= grp.member_count;
                return (
                  <M3Card key={grp.id} variant="elevated" className="p-4 flex flex-col justify-between gap-3">
                    <div className="space-y-2">
                      <div className="flex items-start justify-between gap-2">
                        <div className="min-w-0">
                          <span className="inline-block text-[10px] font-bold uppercase tracking-wider px-2 py-0.5 rounded bg-m3-secondary-container text-m3-on-secondary-container mb-1">
                            {grp.jurusan_kode}
                          </span>
                          <h3 className="text-sm font-bold text-m3-on-surface truncate">
                            {grp.dudika?.nama || 'DUDIKA'}
                          </h3>
                          {grp.dudika?.alamat && (
                            <p className="text-[11px] text-m3-on-surface-variant truncate">{grp.dudika.alamat}</p>
                          )}
                        </div>
                        <span
                          className={`text-[11px] font-bold px-2.5 py-1 rounded-lg shrink-0 ${
                            isDone
                              ? 'bg-emerald-100 text-emerald-900'
                              : 'bg-amber-100 text-amber-900'
                          }`}
                        >
                          {grp.graded_count}/{grp.member_count} dinilai
                        </span>
                      </div>

                      <div className="grid grid-cols-1 sm:grid-cols-2 gap-2 text-xs bg-m3-surface-container-low rounded-xl p-2.5 border border-m3-outline-variant/30">
                        <div>
                          <span className="text-[10px] text-m3-on-surface-variant block">Tutor DUDIKA</span>
                          <span className="font-semibold text-m3-on-surface">{grp.tutor_dudika_nama}</span>
                        </div>
                        <div>
                          <span className="text-[10px] text-m3-on-surface-variant block">Guru Pembimbing</span>
                          <span className="font-semibold text-m3-on-surface">{grp.pembimbing?.name || '-'}</span>
                        </div>
                        {(grp.tanggal_mulai || grp.tanggal_selesai) && (
                          <div className="sm:col-span-2">
                            <span className="text-[10px] text-m3-on-surface-variant block">Periode PKL</span>
                            <span className="font-medium text-m3-on-surface">
                              {grp.tanggal_mulai || '-'} s.d. {grp.tanggal_selesai || '-'}
                            </span>
                          </div>
                        )}
                      </div>

                      <div className="space-y-1">
                        <p className="text-[11px] font-semibold text-m3-on-surface-variant">
                          Anggota ({grp.member_count} siswa):
                        </p>
                        <div className="flex flex-wrap gap-1.5">
                          {(grp.members || []).map((m) => (
                            <span
                              key={m.id}
                              className="text-[11px] px-2 py-0.5 rounded-md bg-m3-surface border border-m3-outline-variant/50 text-m3-on-surface"
                            >
                              {m.student?.name} {m.student?.rombel?.name ? `(${m.student.rombel.name})` : ''}
                            </span>
                          ))}
                        </div>
                      </div>
                    </div>

                    <div className="flex items-center justify-end gap-2 pt-2 border-t border-m3-outline-variant/30">
                      <M3Button
                        variant="outlined"
                        size="sm"
                        onClick={() => openEditGroupModal(grp)}
                        icon={<Edit2 className="w-3.5 h-3.5" />}
                      >
                        Ubah
                      </M3Button>
                      <M3Button
                        variant="text"
                        size="sm"
                        disabled={deletingKey !== null}
                        onClick={() => handleDeleteGroup(grp)}
                        className="text-rose-700 hover:bg-rose-50"
                        icon={<Trash2 className="w-3.5 h-3.5" />}
                      >
                        {deletingKey === `group:${grp.id}` ? 'Menghapus...' : 'Hapus'}
                      </M3Button>
                    </div>
                  </M3Card>
                );
              })}
            </div>
          )}
        </div>
      )}

      {/* TAB 2: MASTER DUDIKA */}
      {activeTab === 'dudikas' && (
        <div className="space-y-4">
          <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-3">
            <div className="w-full sm:max-w-sm">
              <M3TextField
                placeholder="Cari nama DUDIKA, bidang usaha, atau alamat..."
                value={dudikaSearch}
                onChange={(e) => setDudikaSearch(e.target.value)}
                leadingIcon={<Search className="w-4 h-4" />}
              />
            </div>

            <M3Button
              variant="filled"
              onClick={() => openDudikaModal()}
              icon={<Plus className="w-4 h-4" />}
            >
              Tambah DUDIKA
            </M3Button>
          </div>

          {filteredDudikas.length === 0 ? (
            <M3Card variant="elevated" className="p-10 text-center space-y-2">
              <Building2 className="w-10 h-10 text-m3-outline mx-auto" />
              <p className="text-sm font-bold text-m3-on-surface">Belum ada data DUDIKA</p>
              <p className="text-xs text-m3-on-surface-variant">
                Tambahkan mitra industri / tempat PKL terlebih dahulu sebelum membuat kelompok PKL.
              </p>
            </M3Card>
          ) : (
            <M3Card variant="elevated" className="overflow-x-auto">
              <table className="w-full text-left border-collapse text-xs">
                <thead>
                  <tr className="border-b border-m3-outline-variant/40 bg-m3-surface-container-low text-m3-on-surface-variant">
                    <th className="py-3 px-4 font-bold">Nama DUDIKA</th>
                    <th className="py-3 px-4 font-bold">Bidang Usaha</th>
                    <th className="py-3 px-4 font-bold">Pimpinan</th>
                    <th className="py-3 px-4 font-bold">Alamat & Kontak</th>
                    <th className="py-3 px-4 font-bold text-right">Aksi</th>
                  </tr>
                </thead>
                <tbody>
                  {filteredDudikas.map((d) => (
                    <tr key={d.id} className="border-b border-m3-outline-variant/20 hover:bg-m3-surface-container-low/50">
                      <td className="py-3 px-4 font-bold text-m3-on-surface">{d.nama}</td>
                      <td className="py-3 px-4 text-m3-on-surface-variant">{d.bidang_usaha || '-'}</td>
                      <td className="py-3 px-4 text-m3-on-surface-variant">{d.nama_pimpinan || '-'}</td>
                      <td className="py-3 px-4 text-m3-on-surface-variant">
                        <div>{d.alamat || '-'}</div>
                        {d.telepon && <div className="text-[11px]">Telp: {d.telepon}</div>}
                      </td>
                      <td className="py-3 px-4 text-right whitespace-nowrap">
                        <button
                          type="button"
                          onClick={() => openDudikaModal(d)}
                          className="p-2 rounded-lg text-m3-primary hover:bg-m3-primary/10 min-h-[36px] min-w-[36px] inline-flex items-center justify-center cursor-pointer"
                          aria-label={`Ubah ${d.nama}`}
                        >
                          <Edit2 className="w-4 h-4" />
                        </button>
                        <button
                          type="button"
                          disabled={deletingKey !== null}
                          onClick={() => handleDeleteDudika(d)}
                          className="p-2 rounded-lg text-rose-700 hover:bg-rose-50 disabled:opacity-40 disabled:cursor-not-allowed min-h-[36px] min-w-[36px] inline-flex items-center justify-center cursor-pointer ml-1"
                          aria-label={`Hapus ${d.nama}`}
                        >
                          <Trash2 className="w-4 h-4" />
                        </button>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </M3Card>
          )}
        </div>
      )}

      {/* TAB 3: TP PKL (4 ELEMEN) */}
      {activeTab === 'tps' && (
        <div className="space-y-4">
          <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-3">
            <div>
              <h2 className="text-sm font-bold text-m3-on-surface">
                Tujuan Pembelajaran PKL Jurusan {activeTpJurusan || '-'}
              </h2>
              <p className="text-xs text-m3-on-surface-variant">
                4 elemen standar Kurikulum Merdeka otomatis dimuat dan digunakan sebagai dasar narasi Capaian Kompetensi di Rapor PKL.
              </p>
            </div>
            <M3Button
              variant="filled"
              size="sm"
              onClick={() => openTpModal()}
              disabled={!activeTpJurusan}
              icon={<Plus className="w-4 h-4" />}
            >
              Tambah TP PKL
            </M3Button>
          </div>

          {!activeTpJurusan ? (
            <M3Card variant="elevated" className="p-8 text-center text-xs text-m3-on-surface-variant">
              Pilih jurusan di pojok kanan atas untuk mengelola Tujuan Pembelajaran PKL.
            </M3Card>
          ) : tps.length === 0 ? (
            <M3Card variant="elevated" className="p-8 text-center space-y-2">
              <Target className="w-8 h-8 text-m3-outline mx-auto" />
              <p className="text-xs text-m3-on-surface-variant">Belum ada TP PKL untuk jurusan ini.</p>
            </M3Card>
          ) : (
            <M3Card variant="elevated" className="overflow-x-auto">
              <table className="w-full text-left border-collapse text-xs">
                <thead>
                  <tr className="border-b border-m3-outline-variant/40 bg-m3-surface-container-low text-m3-on-surface-variant">
                    <th className="py-3 px-4 font-bold w-14">No</th>
                    <th className="py-3 px-4 font-bold w-28">Kode</th>
                    <th className="py-3 px-4 font-bold w-56">Elemen</th>
                    <th className="py-3 px-4 font-bold">Tujuan Pembelajaran</th>
                    <th className="py-3 px-4 font-bold text-right w-24">Aksi</th>
                  </tr>
                </thead>
                <tbody>
                  {tps.map((tp, idx) => (
                    <tr key={tp.id} className="border-b border-m3-outline-variant/20 align-top">
                      <td className="py-3 px-4 font-bold">{idx + 1}</td>
                      <td className="py-3 px-4 font-mono text-[11px]">{tp.kode_tp}</td>
                      <td className="py-3 px-4 font-semibold text-m3-on-surface">{tp.elemen}</td>
                      <td className="py-3 px-4 text-m3-on-surface-variant leading-relaxed">{tp.deskripsi}</td>
                      <td className="py-3 px-4 text-right whitespace-nowrap">
                        <button
                          type="button"
                          onClick={() => openTpModal(tp)}
                          className="p-2 rounded-lg text-m3-primary hover:bg-m3-primary/10 min-h-[36px] min-w-[36px] inline-flex items-center justify-center cursor-pointer"
                          aria-label={`Ubah ${tp.kode_tp}`}
                        >
                          <Edit2 className="w-4 h-4" />
                        </button>
                        <button
                          type="button"
                          disabled={deletingKey !== null}
                          onClick={() => handleDeleteTp(tp)}
                          className="p-2 rounded-lg text-rose-700 hover:bg-rose-50 disabled:opacity-40 disabled:cursor-not-allowed min-h-[36px] min-w-[36px] inline-flex items-center justify-center cursor-pointer ml-1"
                          aria-label={`Hapus ${tp.kode_tp}`}
                        >
                          <Trash2 className="w-4 h-4" />
                        </button>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </M3Card>
          )}
        </div>
      )}

      {/* TAB 4: MONITORING & SERTIFIKAT */}
      {activeTab === 'monitoring' && (
        <div className="space-y-4">
          <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-3">
            <div>
              <h2 className="text-sm font-bold text-m3-on-surface">Progres Input Nilai per Guru Pembimbing</h2>
              <p className="text-xs text-m3-on-surface-variant">
                Unduh file CSV untuk menyerahkan rekap Nama DUDIKA, Nama Tutor, Periode, dan Nilai PKL ke Panitia Sertifikat.
              </p>
            </div>
            <M3Button
              variant="filled"
              onClick={handleDownloadCSV}
              icon={<Download className="w-4 h-4" />}
            >
              Unduh Data Sertifikat (.csv)
            </M3Button>
          </div>

          {!monitoring || monitoring.pembimbing_progress.length === 0 ? (
            <M3Card variant="elevated" className="p-8 text-center text-xs text-m3-on-surface-variant">
              Belum ada guru pembimbing PKL yang ditugaskan pada semester aktif.
            </M3Card>
          ) : (
            <M3Card variant="elevated" className="overflow-x-auto">
              <table className="w-full text-left border-collapse text-xs">
                <thead>
                  <tr className="border-b border-m3-outline-variant/40 bg-m3-surface-container-low text-m3-on-surface-variant">
                    <th className="py-3 px-4 font-bold">Guru Pembimbing</th>
                    <th className="py-3 px-4 font-bold text-center">Jumlah DUDIKA</th>
                    <th className="py-3 px-4 font-bold text-center">Siswa Bimbingan</th>
                    <th className="py-3 px-4 font-bold text-center">Sudah Dinilai</th>
                    <th className="py-3 px-4 font-bold text-right">Status</th>
                  </tr>
                </thead>
                <tbody>
                  {monitoring.pembimbing_progress.map((row) => {
                    const complete = row.total_students > 0 && row.graded_students >= row.total_students;
                    return (
                      <tr key={row.pembimbing_id} className="border-b border-m3-outline-variant/20">
                        <td className="py-3 px-4 font-bold text-m3-on-surface">{row.pembimbing_name}</td>
                        <td className="py-3 px-4 text-center">{row.group_count}</td>
                        <td className="py-3 px-4 text-center">{row.total_students}</td>
                        <td className="py-3 px-4 text-center font-bold">{row.graded_students}</td>
                        <td className="py-3 px-4 text-right">
                          <span
                            className={`px-2.5 py-1 rounded-lg text-[11px] font-bold ${
                              complete ? 'bg-emerald-100 text-emerald-900' : 'bg-amber-100 text-amber-900'
                            }`}
                          >
                            {complete ? 'Lengkap' : 'Belum Selesai'}
                          </span>
                        </td>
                      </tr>
                    );
                  })}
                </tbody>
              </table>
            </M3Card>
          )}
        </div>
      )}

      {/* TAB 5: PENUGASAN K3 (ADMIN ONLY) */}
      {activeTab === 'k3' && isAdmin && (
        <div className="space-y-4">
          <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-3">
            <div>
              <h2 className="text-sm font-bold text-m3-on-surface">Penugasan K3 (Ketua Kompetensi Keahlian)</h2>
              <p className="text-xs text-m3-on-surface-variant">
                Guru yang ditetapkan sebagai K3 akan mendapat akses mengelola kelompok PKL khusus untuk rombel jurusannya sendiri.
              </p>
            </div>
            <M3Button
              variant="filled"
              onClick={() => {
                setK3GuruId('');
                setK3JurusanKode(jurusans[0] || '');
                setK3JurusanNama('');
                setIsK3ModalOpen(true);
              }}
              icon={<Plus className="w-4 h-4" />}
            >
              Tetapkan K3 Baru
            </M3Button>
          </div>

          {k3Assignments.length === 0 ? (
            <M3Card variant="elevated" className="p-8 text-center space-y-2">
              <ShieldCheck className="w-9 h-9 text-m3-outline mx-auto" />
              <p className="text-sm font-bold text-m3-on-surface">Belum ada penugasan K3</p>
              <p className="text-xs text-m3-on-surface-variant">
                Tetapkan guru K3 per jurusan agar masing-masing K3 dapat menyusun kelompok PKL jurusannya.
              </p>
            </M3Card>
          ) : (
            <M3Card variant="elevated" className="overflow-x-auto">
              <table className="w-full text-left border-collapse text-xs">
                <thead>
                  <tr className="border-b border-m3-outline-variant/40 bg-m3-surface-container-low text-m3-on-surface-variant">
                    <th className="py-3 px-4 font-bold">Kode Jurusan</th>
                    <th className="py-3 px-4 font-bold">Nama Kompetensi Keahlian</th>
                    <th className="py-3 px-4 font-bold">Guru K3</th>
                    <th className="py-3 px-4 font-bold text-right">Aksi</th>
                  </tr>
                </thead>
                <tbody>
                  {k3Assignments.map((item) => (
                    <tr key={item.id} className="border-b border-m3-outline-variant/20">
                      <td className="py-3 px-4">
                        <span className="px-2 py-0.5 rounded bg-m3-secondary-container text-m3-on-secondary-container font-bold">
                          {item.jurusan_kode}
                        </span>
                      </td>
                      <td className="py-3 px-4 text-m3-on-surface">{item.jurusan_nama || item.jurusan_kode}</td>
                      <td className="py-3 px-4 font-bold text-m3-on-surface">{item.guru?.name || '-'}</td>
                      <td className="py-3 px-4 text-right">
                        <M3Button
                          variant="text"
                          size="sm"
                          disabled={deletingKey !== null}
                          onClick={() => handleDeleteK3(item)}
                          className="text-rose-700 hover:bg-rose-50"
                          icon={<Trash2 className="w-3.5 h-3.5" />}
                        >
                          {deletingKey === `k3:${item.id}` ? 'Mencabut...' : 'Cabut'}
                        </M3Button>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </M3Card>
          )}
        </div>
      )}

      {/* MODAL: CREATE / EDIT KELOMPOK PKL */}
      <M3Dialog
        isOpen={isGroupModalOpen}
        onClose={() => setIsGroupModalOpen(false)}
        title={editingGroup ? 'Ubah Kelompok PKL' : 'Buat Kelompok PKL Baru'}
        maxWidth="2xl"
      >
        <form onSubmit={handleSaveGroup} className="space-y-4">
          <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
            <div className="flex flex-col gap-1">
              <label htmlFor={groupJurusanId} className="text-xs font-semibold text-m3-on-surface-variant">
                Jurusan *
              </label>
              <select
                id={groupJurusanId}
                value={formJurusan}
                onChange={(e) => {
                  setFormJurusan(e.target.value);
                  setSelectedStudentIds([]);
                }}
                required
                className="w-full min-h-[44px] bg-m3-surface text-m3-on-surface text-xs sm:text-sm rounded-xl px-3 border border-m3-outline-variant focus:border-m3-primary focus-visible:ring-2 focus-visible:ring-m3-primary/40 outline-none"
              >
                <option value="">Pilih Jurusan</option>
                {jurusans.map((j) => (
                  <option key={j} value={j}>
                    {j}
                  </option>
                ))}
              </select>
            </div>

            <div className="flex flex-col gap-1">
              <div className="flex items-center justify-between">
                <label htmlFor={groupDudikaId} className="text-xs font-semibold text-m3-on-surface-variant">
                  Nama DUDIKA *
                </label>
                <button
                  type="button"
                  onClick={() => setShowQuickDudika((v) => !v)}
                  className="text-[11px] font-bold text-m3-primary hover:underline cursor-pointer"
                >
                  {showQuickDudika ? 'Batal tambah' : '+ DUDIKA Baru'}
                </button>
              </div>
              <select
                id={groupDudikaId}
                value={formDudikaId}
                onChange={(e) => setFormDudikaId(e.target.value)}
                required
                className="w-full min-h-[44px] bg-m3-surface text-m3-on-surface text-xs sm:text-sm rounded-xl px-3 border border-m3-outline-variant focus:border-m3-primary focus-visible:ring-2 focus-visible:ring-m3-primary/40 outline-none"
              >
                <option value="">Pilih DUDIKA</option>
                {dudikas.map((d) => (
                  <option key={d.id} value={d.id}>
                    {d.nama}
                  </option>
                ))}
              </select>
            </div>
          </div>

          {showQuickDudika && (
            <div className="p-3 rounded-xl bg-m3-surface-container-low border border-m3-outline-variant/50 space-y-2.5">
              <p className="text-xs font-bold text-m3-on-surface">Tambah Cepat DUDIKA Baru</p>
              <div className="grid grid-cols-1 sm:grid-cols-2 gap-2">
                <M3TextField
                  placeholder="Nama DUDIKA (misal: Bengkel Auto2000)"
                  value={quickDudikaNama}
                  onChange={(e) => setQuickDudikaNama(e.target.value)}
                />
                <M3TextField
                  placeholder="Alamat singkat (opsional)"
                  value={quickDudikaAlamat}
                  onChange={(e) => setQuickDudikaAlamat(e.target.value)}
                />
              </div>
              <M3Button
                type="button"
                size="sm"
                variant="tonal"
                disabled={isSubmitting || !quickDudikaNama.trim()}
                onClick={handleQuickAddDudika}
              >
                Simpan & Pilih DUDIKA Ini
              </M3Button>
            </div>
          )}

          <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
            <M3TextField
              label="Nama Tutor dari DUDIKA *"
              placeholder="Contoh: Bpk. Hendra Wijaya"
              value={formTutorNama}
              onChange={(e) => setFormTutorNama(e.target.value)}
              required
            />
            <M3TextField
              label="Jabatan Tutor (Opsional)"
              placeholder="Contoh: Kepala Mekanik / Owner"
              value={formTutorJabatan}
              onChange={(e) => setFormTutorJabatan(e.target.value)}
            />
          </div>

          <div className="grid grid-cols-1 sm:grid-cols-3 gap-3">
            <div className="sm:col-span-1 flex flex-col gap-1">
              <label htmlFor={groupPembimbingId} className="text-xs font-semibold text-m3-on-surface-variant">
                Guru Pembimbing Sekolah *
              </label>
              <select
                id={groupPembimbingId}
                value={formPembimbingId}
                onChange={(e) => setFormPembimbingId(e.target.value)}
                required
                className="w-full min-h-[44px] bg-m3-surface text-m3-on-surface text-xs sm:text-sm rounded-xl px-3 border border-m3-outline-variant focus:border-m3-primary focus-visible:ring-2 focus-visible:ring-m3-primary/40 outline-none"
              >
                <option value="">Pilih Guru Pembimbing</option>
                {teachers.map((t) => (
                  <option key={t.id} value={t.id}>
                    {t.name}
                  </option>
                ))}
              </select>
            </div>
            <M3TextField
              label="Tanggal Mulai"
              type="date"
              value={formTanggalMulai}
              onChange={(e) => setFormTanggalMulai(e.target.value)}
            />
            <M3TextField
              label="Tanggal Selesai"
              type="date"
              value={formTanggalSelesai}
              onChange={(e) => setFormTanggalSelesai(e.target.value)}
            />
          </div>

          {/* Student Selector with Anti-Duplicate Lock */}
          <div className="space-y-2 pt-1">
            <div className="flex flex-col sm:flex-row sm:items-center justify-between gap-2">
              <p className="text-xs font-bold text-m3-on-surface flex items-center gap-1.5">
                <Users className="w-4 h-4 text-m3-primary" />
                Pilih Siswa Anggota ({selectedStudentIds.length} dipilih)
              </p>
              <label className="inline-flex items-center gap-1.5 text-[11px] text-m3-on-surface-variant cursor-pointer">
                <input
                  type="checkbox"
                  checked={includeAllTingkat}
                  onChange={(e) => setIncludeAllTingkat(e.target.checked)}
                  className="rounded border-m3-outline"
                />
                Tampilkan semua tingkat (termasuk X & XI)
              </label>
            </div>

            <M3TextField
              placeholder="Cari nama siswa, kelas, NIS, atau NISN..."
              value={studentModalSearch}
              onChange={(e) => setStudentModalSearch(e.target.value)}
              leadingIcon={<Search className="w-4 h-4" />}
            />

            <div className="max-h-60 overflow-y-auto rounded-xl border border-m3-outline-variant/50 divide-y divide-m3-outline-variant/20 bg-m3-surface">
              {loadingStudents ? (
                <div className="p-6 text-center text-xs text-m3-on-surface-variant">
                  Memuat daftar siswa...
                </div>
              ) : filteredModalStudents.length === 0 ? (
                <div className="p-6 text-center text-xs text-m3-on-surface-variant">
                  Tidak ada siswa ditemukan untuk jurusan {formJurusan || '-'}.
                </div>
              ) : (
                filteredModalStudents.map((st) => {
                  const checked = selectedStudentIdSet.has(st.id);
                  const locked = st.is_placed;
                  return (
                    <label
                      key={st.id}
                      className={`flex items-center justify-between gap-3 px-3 py-2.5 text-xs ${
                        locked
                          ? 'bg-m3-surface-container-low/70 text-m3-on-surface-variant cursor-not-allowed'
                          : 'hover:bg-m3-surface-container-low cursor-pointer'
                      }`}
                    >
                      <div className="flex items-center gap-2.5 min-w-0">
                        <input
                          type="checkbox"
                          checked={checked}
                          disabled={locked}
                          onChange={() => !locked && toggleStudentSelection(st.id)}
                          className="w-4 h-4 rounded border-m3-outline accent-m3-primary"
                        />
                        <div className="min-w-0">
                          <span className={`font-semibold block truncate ${locked ? 'line-through opacity-75' : 'text-m3-on-surface'}`}>
                            {st.name}
                          </span>
                          <span className="text-[11px] text-m3-on-surface-variant">
                            {st.rombel_name} | NIS/NISN: {st.nis || '-'} / {st.nisn || '-'}
                          </span>
                        </div>
                      </div>

                      {locked && (
                        <span className="inline-flex items-center gap-1 text-[10px] font-semibold px-2 py-0.5 rounded bg-amber-100 text-amber-900 shrink-0">
                          <Lock className="w-3 h-3" />
                          {st.placed_dudika_nama || 'Sudah ditempatkan'} ({st.placed_pembimbing_nama || '-'})
                        </span>
                      )}
                    </label>
                  );
                })
              )}
            </div>
          </div>

          <div className="flex items-center justify-end gap-2 pt-3 border-t border-m3-outline-variant/30">
            <M3Button type="button" variant="text" onClick={() => setIsGroupModalOpen(false)}>
              Batal
            </M3Button>
            <M3Button type="submit" variant="filled" disabled={isSubmitting}>
              {isSubmitting ? 'Menyimpan...' : editingGroup ? 'Simpan Perubahan' : 'Buat Kelompok PKL'}
            </M3Button>
          </div>
        </form>
      </M3Dialog>

      {/* MODAL: DUDIKA */}
      <M3Dialog
        isOpen={isDudikaModalOpen}
        onClose={() => setIsDudikaModalOpen(false)}
        title={editingDudika ? 'Ubah Data DUDIKA' : 'Tambah Master DUDIKA'}
      >
        <form onSubmit={handleSaveDudika} className="space-y-3">
          <M3TextField
            label="Nama DUDIKA *"
            placeholder="Contoh: PT Auto2000 Banyuwangi"
            value={dudikaNama}
            onChange={(e) => setDudikaNama(e.target.value)}
            required
          />
          <M3TextField
            label="Bidang Usaha"
            placeholder="Contoh: Otomotif / Konveksi Busana / Jaringan Komputer"
            value={dudikaBidang}
            onChange={(e) => setDudikaBidang(e.target.value)}
          />
          <M3TextField
            label="Nama Pimpinan / Owner (Untuk Sertifikat)"
            placeholder="Contoh: H. Budi Santoso"
            value={dudikaPimpinan}
            onChange={(e) => setDudikaPimpinan(e.target.value)}
          />
          <M3TextField
            label="Alamat Lengkap"
            placeholder="Contoh: Jl. Raya Rogojampi No. 12, Banyuwangi"
            value={dudikaAlamat}
            onChange={(e) => setDudikaAlamat(e.target.value)}
          />
          <M3TextField
            label="Nomor Telepon"
            placeholder="Contoh: 0333-123456"
            value={dudikaTelepon}
            onChange={(e) => setDudikaTelepon(e.target.value)}
          />
          <div className="flex items-center justify-end gap-2 pt-3 border-t border-m3-outline-variant/30">
            <M3Button type="button" variant="text" onClick={() => setIsDudikaModalOpen(false)}>
              Batal
            </M3Button>
            <M3Button type="submit" variant="filled" disabled={isSubmitting}>
              {isSubmitting ? 'Menyimpan...' : 'Simpan DUDIKA'}
            </M3Button>
          </div>
        </form>
      </M3Dialog>

      {/* MODAL: TP PKL */}
      <M3Dialog
        isOpen={isTpModalOpen}
        onClose={() => setIsTpModalOpen(false)}
        title={editingTp ? 'Ubah Tujuan Pembelajaran PKL' : 'Tambah Tujuan Pembelajaran PKL'}
      >
        <form onSubmit={handleSaveTp} className="space-y-3">
          <div className="grid grid-cols-2 gap-3">
            <M3TextField
              label="Kode TP *"
              placeholder="TP-PKL-1"
              value={tpKode}
              onChange={(e) => setTpKode(e.target.value)}
              required
            />
            <M3TextField
              label="Urutan *"
              type="number"
              value={tpUrutan}
              onChange={(e) => setTpUrutan(e.target.value)}
              required
            />
          </div>
          <M3TextField
            label="Elemen PKL *"
            placeholder="Contoh: Penerapan Hard Skills"
            value={tpElemen}
            onChange={(e) => setTpElemen(e.target.value)}
            required
          />
          <div className="flex flex-col gap-1">
            <label className="text-xs font-semibold text-m3-on-surface-variant">Deskripsi Tujuan Pembelajaran *</label>
            <textarea
              rows={4}
              value={tpDeskripsi}
              onChange={(e) => setTpDeskripsi(e.target.value)}
              required
              placeholder="Contoh: mampu menerapkan kompetensi teknis pada pekerjaan sesuai POS yang berlaku di dunia industri"
              className="w-full rounded-xl bg-m3-surface text-m3-on-surface text-xs sm:text-sm p-3 border border-m3-outline-variant focus:border-m3-primary focus-visible:ring-2 focus-visible:ring-m3-primary/40 outline-none"
            />
          </div>
          <div className="flex items-center justify-end gap-2 pt-3 border-t border-m3-outline-variant/30">
            <M3Button type="button" variant="text" onClick={() => setIsTpModalOpen(false)}>
              Batal
            </M3Button>
            <M3Button type="submit" variant="filled" disabled={isSubmitting}>
              {isSubmitting ? 'Menyimpan...' : 'Simpan TP PKL'}
            </M3Button>
          </div>
        </form>
      </M3Dialog>

      {/* MODAL: PENUGASAN K3 (ADMIN ONLY) */}
      <M3Dialog
        isOpen={isK3ModalOpen}
        onClose={() => setIsK3ModalOpen(false)}
        title="Tetapkan Guru sebagai K3 Jurusan"
      >
        <form onSubmit={handleAddK3} className="space-y-3">
          <div className="flex flex-col gap-1">
            <label htmlFor={k3GuruSelectId} className="text-xs font-semibold text-m3-on-surface-variant">
              Pilih Guru *
            </label>
            <select
              id={k3GuruSelectId}
              value={k3GuruId}
              onChange={(e) => setK3GuruId(e.target.value)}
              required
              className="w-full min-h-[44px] bg-m3-surface text-m3-on-surface text-xs sm:text-sm rounded-xl px-3 border border-m3-outline-variant focus:border-m3-primary focus-visible:ring-2 focus-visible:ring-m3-primary/40 outline-none"
            >
              <option value="">Pilih Guru</option>
              {teachers.map((t) => (
                <option key={t.id} value={t.id}>
                  {t.name}
                </option>
              ))}
            </select>
          </div>

          <div className="flex flex-col gap-1">
            <label htmlFor={k3JurusanSelectId} className="text-xs font-semibold text-m3-on-surface-variant">
              Kode Jurusan (sesuai nama rombel) *
            </label>
            <select
              id={k3JurusanSelectId}
              value={k3JurusanKode}
              onChange={(e) => setK3JurusanKode(e.target.value)}
              required
              className="w-full min-h-[44px] bg-m3-surface text-m3-on-surface text-xs sm:text-sm rounded-xl px-3 border border-m3-outline-variant focus:border-m3-primary focus-visible:ring-2 focus-visible:ring-m3-primary/40 outline-none"
            >
              <option value="">Pilih Kode Jurusan</option>
              {jurusans.map((j) => (
                <option key={j} value={j}>
                  {j}
                </option>
              ))}
            </select>
          </div>

          <M3TextField
            label="Nama Lengkap Kompetensi Keahlian (Opsional)"
            placeholder="Contoh: Desain dan Produksi Busana"
            value={k3JurusanNama}
            onChange={(e) => setK3JurusanNama(e.target.value)}
          />

          <div className="flex items-center justify-end gap-2 pt-3 border-t border-m3-outline-variant/30">
            <M3Button type="button" variant="text" onClick={() => setIsK3ModalOpen(false)}>
              Batal
            </M3Button>
            <M3Button type="submit" variant="filled" disabled={isSubmitting}>
              {isSubmitting ? 'Menyimpan...' : 'Tetapkan K3'}
            </M3Button>
          </div>
        </form>
      </M3Dialog>
    </div>
  );
};
