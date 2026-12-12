import React, { useState, useEffect, useMemo, useCallback } from 'react';
import {
  Users,
  UserCheck,
  UserPlus,
  Shield,
  Plus,
  BookOpen,
  Layers,
  AlertCircle,
  CheckCircle2,
  RefreshCw,
  X,
} from 'lucide-react';
import { masterService } from '../services/master.service';
import { api } from '../services/api';
import { TeacherItem, Rombel, Subject, TeachingAssignment, User } from '../types';
import { M3Card } from '../components/m3';
import { GreetingCard, GreetingCardButton } from '../components/common/GreetingCard';

// Subcomponents & Modals
import { TeachersTab } from './teacher/components/TeachersTab';
import { AssignmentsTab, TeacherAssignmentGroup } from './teacher/components/AssignmentsTab';
import { RombelsTab } from './teacher/components/RombelsTab';
import { TeacherFormModal, TeacherFormData } from './teacher/components/TeacherFormModal';
import { ResetPasswordModal } from './teacher/components/ResetPasswordModal';
import { AssignWaliModal } from './teacher/components/AssignWaliModal';
import { AddAssignmentModal } from './teacher/components/AddAssignmentModal';
import { AssignmentDetailModal } from './teacher/components/AssignmentDetailModal';
import { DeleteConfirmModal } from './teacher/components/DeleteConfirmModal';
import { AddRombelModal } from './teacher/components/AddRombelModal';

type ActiveTab = 'teachers' | 'assignments' | 'rombels';

export const TeacherManagement: React.FC = () => {
  const [activeTab, setActiveTab] = useState<ActiveTab>('teachers');
  const [isLoading, setIsLoading] = useState(true);
  const [isRefreshing, setIsRefreshing] = useState(false);

  // Core Data
  const [teachers, setTeachers] = useState<TeacherItem[]>([]);
  const [rombels, setRombels] = useState<Rombel[]>([]);
  const [subjects, setSubjects] = useState<Subject[]>([]);
  const [assignments, setAssignments] = useState<TeachingAssignment[]>([]);

  // Banner status
  const [statusBanner, setStatusBanner] = useState<{
    type: 'success' | 'error';
    message: string;
  } | null>(null);

  // Modal Dialog states
  const [isTeacherModalOpen, setIsTeacherModalOpen] = useState(false);
  const [teacherModalMode, setTeacherModalMode] = useState<'add' | 'edit'>('add');
  const [selectedTeacher, setSelectedTeacher] = useState<TeacherItem | null>(null);

  const [isResetPasswordOpen, setIsResetPasswordOpen] = useState(false);
  const [resetResultPassword, setResetResultPassword] = useState<string | null>(null);

  const [isDeleteTeacherOpen, setIsDeleteTeacherOpen] = useState(false);

  const [isAddAssignmentOpen, setIsAddAssignmentOpen] = useState(false);
  const [assignFormGuruId, setAssignFormGuruId] = useState('');

  const [isDetailModalOpen, setIsDetailModalOpen] = useState(false);
  const [selectedTeacherIdForDetail, setSelectedTeacherIdForDetail] = useState<string | null>(null);

  const [isDeleteAssignmentOpen, setIsDeleteAssignmentOpen] = useState(false);
  const [selectedAssignment, setSelectedAssignment] = useState<TeachingAssignment | null>(null);

  const [isAssignWaliOpen, setIsAssignWaliOpen] = useState(false);
  const [assignRombelId, setAssignRombelId] = useState('');
  const [assignGuruId, setAssignGuruId] = useState('');

  const [isDeleteWaliOpen, setIsDeleteWaliOpen] = useState(false);
  const [selectedRombelForWaliDelete, setSelectedRombelForWaliDelete] = useState<Rombel | null>(null);
  const [selectedTeacherForWaliDelete, setSelectedTeacherForWaliDelete] = useState<User | TeacherItem | null>(null);

  const [isAddRombelOpen, setIsAddRombelOpen] = useState(false);
  const [isSubmitting, setIsSubmitting] = useState(false);

  const activeRombels = useMemo(() => {
    return rombels.filter((r) => (r.student_count || 0) > 0);
  }, [rombels]);

  const showBanner = useCallback((type: 'success' | 'error', message: string) => {
    setStatusBanner({ type, message });
    setTimeout(() => {
      setStatusBanner(null);
    }, 6000);
  }, []);

  const loadAllData = useCallback(async (silent = false) => {
    if (!silent) setIsLoading(true);
    else setIsRefreshing(true);

    try {
      const [tRes, rRes, sRes, aRes] = await Promise.all([
        masterService.getTeachers(),
        masterService.getRombels(),
        masterService.getSubjects(),
        masterService.getTeachingAssignments(),
      ]);

      setTeachers(tRes.teachers || []);
      setRombels(rRes.rombels || []);
      setSubjects(sRes.subjects || []);
      setAssignments(aRes.assignments || []);
    } catch (err: unknown) {
      console.error(err);
      showBanner('error', 'Gagal memuat data master guru dan penugasan.');
    } finally {
      setIsLoading(false);
      setIsRefreshing(false);
    }
  }, [showBanner]);

  const refreshSlices = useCallback(
    async (slices: Array<'teachers' | 'rombels' | 'subjects' | 'assignments'>) => {
      setIsRefreshing(true);
      try {
        await Promise.all(
          slices.map(async (slice) => {
            if (slice === 'teachers') {
              const tRes = await masterService.getTeachers();
              setTeachers(tRes.teachers || []);
            } else if (slice === 'rombels') {
              const rRes = await masterService.getRombels();
              setRombels(rRes.rombels || []);
            } else if (slice === 'subjects') {
              const sRes = await masterService.getSubjects();
              setSubjects(sRes.subjects || []);
            } else if (slice === 'assignments') {
              const aRes = await masterService.getTeachingAssignments();
              setAssignments(aRes.assignments || []);
            }
          })
        );
      } catch (err: unknown) {
        console.error(err);
        showBanner('error', 'Gagal menyegarkan data.');
      } finally {
        setIsRefreshing(false);
      }
    },
    [showBanner]
  );

  useEffect(() => {
    loadAllData();
  }, [loadAllData]);

  const teacherById = useMemo(() => {
    const map = new Map<string, TeacherItem>();
    for (let i = 0; i < teachers.length; i += 1) {
      map.set(teachers[i].id, teachers[i]);
    }
    return map;
  }, [teachers]);

  const rombelsByWaliId = useMemo(() => {
    const map = new Map<string, Rombel[]>();
    for (let i = 0; i < rombels.length; i += 1) {
      const r = rombels[i];
      if (!r.wali_kelas_id) continue;
      const list = map.get(r.wali_kelas_id);
      if (list) list.push(r);
      else map.set(r.wali_kelas_id, [r]);
    }
    map.forEach((matched, waliId) => {
      if (matched.length > 1) {
        const withStudents = matched.filter((r) => (r.student_count || 0) > 0);
        if (withStudents.length > 0) {
          map.set(waliId, withStudents);
        }
      }
    });
    return map;
  }, [rombels]);

  const getTeacherWaliRombels = useCallback(
    (teacher: TeacherItem): Rombel[] => {
      if (teacher.wali_rombels && teacher.wali_rombels.length > 0) {
        return teacher.wali_rombels;
      }
      if (teacher.wali_rombel) {
        return [teacher.wali_rombel];
      }
      return rombelsByWaliId.get(teacher.id) || [];
    },
    [rombelsByWaliId]
  );

  // Single O(N) grouped assignments shared by AssignmentsTab and detail modal
  const { groupedAssignments, groupedAssignmentsByGuruId } = useMemo(() => {
    const map = new Map<string, TeacherAssignmentGroup>();
    const seenSubjectsByGuru = new Map<string, Set<string>>();
    const seenRombelsByGuru = new Map<string, Set<string>>();

    for (let i = 0; i < assignments.length; i += 1) {
      const assign = assignments[i];
      const guruId = assign.guru_id || assign.guru?.id || 'unknown';
      let group = map.get(guruId);
      if (!group) {
        const teacherObj: User =
          teacherById.get(guruId) ||
          assign.guru || {
            id: guruId,
            name: 'Guru Tidak Diketahui',
            role: 'guru',
            email: '',
            is_initial_password: false,
          };

        group = {
          guru: teacherObj,
          guru_id: guruId,
          total_assignments: 0,
          total_jam: 0,
          unique_subjects: [],
          unique_rombels: [],
          assignments: [],
          has_manual_override: false,
          has_dapodik: false,
        };
        map.set(guruId, group);
        seenSubjectsByGuru.set(guruId, new Set<string>());
        seenRombelsByGuru.set(guruId, new Set<string>());
      }

      group.total_assignments += 1;
      group.total_jam += assign.jam_per_minggu || 0;
      group.assignments.push(assign);

      if (assign.is_manual_override) group.has_manual_override = true;
      else group.has_dapodik = true;

      if (assign.subject) {
        const subSet = seenSubjectsByGuru.get(guruId)!;
        if (!subSet.has(assign.subject.id)) {
          subSet.add(assign.subject.id);
          group.unique_subjects.push(assign.subject);
        }
      }
      if (assign.rombel) {
        const romSet = seenRombelsByGuru.get(guruId)!;
        if (!romSet.has(assign.rombel.id)) {
          romSet.add(assign.rombel.id);
          group.unique_rombels.push(assign.rombel);
        }
      }
    }

    const sorted = Array.from(map.values()).sort((a, b) =>
      (a.guru?.name || '').localeCompare(b.guru?.name || '')
    );

    return { groupedAssignments: sorted, groupedAssignmentsByGuruId: map };
  }, [assignments, teacherById]);

  const currentDetailGroup = useMemo(() => {
    if (!selectedTeacherIdForDetail) return null;
    return groupedAssignmentsByGuruId.get(selectedTeacherIdForDetail) || null;
  }, [selectedTeacherIdForDetail, groupedAssignmentsByGuruId]);

  // Overall Statistics
  const stats = useMemo(() => {
    const totalTeachers = teachers.length;
    const activeTeachers = teachers.filter((t) => t.is_active !== false).length;
    const manualTeachers = teachers.filter((t) => t.is_manual_override).length;
    const totalRombels = rombels.length;
    const rombelsWithWali = rombels.filter((r) => Boolean(r.wali_kelas_id || r.wali_kelas)).length;
    const totalAssignments = assignments.length;

    return {
      totalTeachers,
      activeTeachers,
      manualTeachers,
      totalRombels,
      rombelsWithWali,
      totalAssignments,
    };
  }, [teachers, rombels, assignments]);

  // Handlers for Teacher Actions
  const handleOpenAddTeacher = () => {
    setTeacherModalMode('add');
    setSelectedTeacher(null);
    setIsTeacherModalOpen(true);
  };

  const handleOpenEditTeacher = (teacher: TeacherItem) => {
    setTeacherModalMode('edit');
    setSelectedTeacher(teacher);
    setIsTeacherModalOpen(true);
  };

  const handleSaveTeacher = async (data: TeacherFormData) => {
    setIsSubmitting(true);
    try {
      if (teacherModalMode === 'add') {
        const res = await masterService.createTeacher({
          name: data.name,
          nip_nik: data.nip_nik,
          email: data.email,
          phone: data.phone,
          role: data.role,
          password: data.password,
        });
        setIsTeacherModalOpen(false);
        showBanner('success', res.message || 'Guru baru berhasil ditambahkan.');
      } else if (selectedTeacher) {
        const res = await masterService.updateTeacher(selectedTeacher.id, {
          name: data.name,
          nip_nik: data.nip_nik,
          email: data.email,
          phone: data.phone,
          role: data.role,
          is_active: data.is_active,
        });
        setIsTeacherModalOpen(false);
        showBanner('success', res.message || 'Data profil guru berhasil diperbarui.');
      }
      await refreshSlices(['teachers']);
    } catch (err: unknown) {
      const msg = err instanceof Error ? err.message : 'Gagal menyimpan data guru.';
      showBanner('error', msg);
    } finally {
      setIsSubmitting(false);
    }
  };

  const handleOpenResetPassword = (teacher: TeacherItem) => {
    setSelectedTeacher(teacher);
    setResetResultPassword(null);
    setIsResetPasswordOpen(true);
  };

  const handleConfirmResetPassword = async (useCustom: boolean, customPassword?: string) => {
    if (!selectedTeacher) return;
    setIsSubmitting(true);
    try {
      const res = await masterService.resetTeacherPassword(
        selectedTeacher.id,
        useCustom ? customPassword : undefined
      );
      setResetResultPassword(res.new_password);
      showBanner('success', 'Kata sandi akun guru berhasil diatur ulang.');
    } catch (err: unknown) {
      const msg = err instanceof Error ? err.message : 'Gagal mereset kata sandi.';
      showBanner('error', msg);
    } finally {
      setIsSubmitting(false);
    }
  };

  const handleOpenDeactivateTeacher = (teacher: TeacherItem) => {
    setSelectedTeacher(teacher);
    setIsDeleteTeacherOpen(true);
  };

  const handleConfirmDeactivateTeacher = async () => {
    if (!selectedTeacher) return;
    setIsSubmitting(true);
    try {
      const res = await masterService.deleteTeacher(selectedTeacher.id);
      setIsDeleteTeacherOpen(false);
      showBanner('success', res.message || 'Akun guru berhasil dinonaktifkan.');
      await refreshSlices(['teachers', 'rombels']);
    } catch (err: unknown) {
      const msg = err instanceof Error ? err.message : 'Gagal menonaktifkan guru.';
      showBanner('error', msg);
    } finally {
      setIsSubmitting(false);
    }
  };

  // Handlers for Assignment Actions
  const handleOpenAddAssignment = (presetGuruId?: string) => {
    setAssignFormGuruId(presetGuruId || '');
    setIsAddAssignmentOpen(true);
  };

  const handleSaveAssignment = async (guruId: string, subjectId: string, rombelIds: string[]) => {
    if (rombelIds.length === 0) return;
    setIsSubmitting(true);
    try {
      const res = await masterService.createTeachingAssignment({
        guru_id: guruId,
        subject_id: subjectId,
        rombel_ids: rombelIds,
      });
      setIsAddAssignmentOpen(false);
      showBanner('success', res.message || `Berhasil menambahkan ${rombelIds.length} penugasan mengajar.`);
      await refreshSlices(['assignments']);
    } catch (err: unknown) {
      const msg = err instanceof Error ? err.message : 'Gagal menambahkan penugasan.';
      showBanner('error', msg);
    } finally {
      setIsSubmitting(false);
    }
  };

  const handleOpenDetailModal = (guruId: string) => {
    setSelectedTeacherIdForDetail(guruId);
    setIsDetailModalOpen(true);
  };

  const handleOpenDeleteAssignment = (assign: TeachingAssignment) => {
    setSelectedAssignment(assign);
    setIsDeleteAssignmentOpen(true);
  };

  const handleConfirmDeleteAssignment = async () => {
    if (!selectedAssignment) return;
    setIsSubmitting(true);
    try {
      const res = await masterService.deleteTeachingAssignment(selectedAssignment.id);
      setIsDeleteAssignmentOpen(false);
      showBanner('success', res.message || 'Penugasan mengajar berhasil dihapus.');
      await refreshSlices(['assignments']);
    } catch (err: unknown) {
      const msg = err instanceof Error ? err.message : 'Gagal menghapus penugasan.';
      showBanner('error', msg);
    } finally {
      setIsSubmitting(false);
    }
  };

  // Handlers for Wali Kelas & Rombel Actions
  const handleOpenAssignWali = (rombel?: Rombel, teacher?: TeacherItem) => {
    setAssignRombelId(rombel?.id || '');
    setAssignGuruId(teacher?.id || rombel?.wali_kelas_id || '');
    setIsAssignWaliOpen(true);
  };

  const handleOpenRemoveWali = (rombel: Rombel, teacher?: TeacherItem) => {
    setSelectedRombelForWaliDelete(rombel);
    const assignedTeacher =
      teacher || (rombel.wali_kelas_id ? teacherById.get(rombel.wali_kelas_id) : undefined) || rombel.wali_kelas;
    setSelectedTeacherForWaliDelete(assignedTeacher || null);
    setIsDeleteWaliOpen(true);
  };

  const handleConfirmRemoveWali = async () => {
    if (!selectedRombelForWaliDelete) return;
    setIsSubmitting(true);
    try {
      const res = await masterService.removeWaliKelas(selectedRombelForWaliDelete.id);
      setIsDeleteWaliOpen(false);
      setIsAssignWaliOpen(false);
      showBanner('success', res.message || 'Penugasan wali kelas berhasil dibatalkan.');
      setSelectedRombelForWaliDelete(null);
      setSelectedTeacherForWaliDelete(null);
      await refreshSlices(['rombels', 'teachers']);
    } catch (err: unknown) {
      const msg = err instanceof Error ? err.message : 'Gagal membatalkan penugasan wali kelas.';
      showBanner('error', msg);
    } finally {
      setIsSubmitting(false);
    }
  };

  const handleSaveWali = async (rombelId: string, guruId: string) => {
    setIsSubmitting(true);
    try {
      const res = await masterService.setWaliKelas(rombelId, guruId || null);
      setIsAssignWaliOpen(false);
      showBanner('success', res.message || 'Wali kelas berhasil disimpan.');
      await refreshSlices(['rombels', 'teachers']);
    } catch (err: unknown) {
      const msg = err instanceof Error ? err.message : 'Gagal menyimpan wali kelas.';
      showBanner('error', msg);
    } finally {
      setIsSubmitting(false);
    }
  };

  const handleOpenAddRombel = () => {
    setIsAddRombelOpen(true);
  };

  const handleSaveRombel = async (name: string, tingkat: number, waliId?: string) => {
    setIsSubmitting(true);
    try {
      const res = await masterService.createRombel({
        name,
        tingkat,
        wali_kelas_id: waliId || undefined,
      });
      setIsAddRombelOpen(false);
      showBanner('success', res.message || 'Rombel baru berhasil dibuat.');
      await refreshSlices(['rombels']);
    } catch (err: unknown) {
      const msg = err instanceof Error ? err.message : 'Gagal membuat rombel baru.';
      showBanner('error', msg);
    } finally {
      setIsSubmitting(false);
    }
  };

  return (
    <div className="space-y-6 max-w-full pb-16">
      <GreetingCard
        badge="Admin Master • Kurikulum Merdeka"
        title="Manajemen Guru & PTK"
        description="Kelola data pendidik, hak akses akun, penugasan mengajar, dan penetapan wali kelas."
        actions={
          <div className="flex items-center gap-2.5 flex-wrap">
            <GreetingCardButton
              variant="secondary"
              onClick={() => {
                api.clearCache();
                void loadAllData(true);
              }}
              disabled={isRefreshing}
              icon={<RefreshCw className={`w-4 h-4 ${isRefreshing ? 'animate-spin' : ''}`} />}
            >
              Segarkan
            </GreetingCardButton>

            {activeTab === 'teachers' && (
              <GreetingCardButton
                variant="primary"
                onClick={handleOpenAddTeacher}
                icon={<UserPlus className="w-4 h-4" />}
              >
                Tambah Guru Manual
              </GreetingCardButton>
            )}

            {activeTab === 'assignments' && (
              <GreetingCardButton
                variant="primary"
                onClick={() => handleOpenAddAssignment()}
                icon={<Plus className="w-4 h-4" />}
              >
                Tambah Penugasan Mengajar
              </GreetingCardButton>
            )}

            {activeTab === 'rombels' && (
              <GreetingCardButton
                variant="primary"
                onClick={handleOpenAddRombel}
                icon={<Plus className="w-4 h-4" />}
              >
                Tambah Rombel Baru
              </GreetingCardButton>
            )}
          </div>
        }
      />

      {/* Alert Banner */}
      {statusBanner && (
        <div
          role="status"
          className={`p-4 rounded-2xl flex items-center justify-between text-xs sm:text-sm font-semibold transition-all ${
            statusBanner.type === 'success'
              ? 'bg-emerald-50 text-emerald-900 border border-emerald-200'
              : 'bg-rose-50 text-rose-900 border border-rose-200'
          }`}
        >
          <div className="flex items-center gap-3">
            {statusBanner.type === 'success' ? (
              <CheckCircle2 className="w-5 h-5 text-emerald-600 shrink-0" />
            ) : (
              <AlertCircle className="w-5 h-5 text-rose-600 shrink-0" />
            )}
            <span>{statusBanner.message}</span>
          </div>
          <button
            type="button"
            onClick={() => setStatusBanner(null)}
            className="p-1.5 rounded-full hover:bg-black/5 text-slate-500 cursor-pointer min-h-[36px] min-w-[36px] flex items-center justify-center"
            aria-label="Tutup notifikasi"
          >
            <X className="w-4 h-4" />
          </button>
        </div>
      )}

      {/* Stats Cards */}
      <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-4 gap-3.5">
        <M3Card variant="elevated" className="p-4 flex flex-col justify-between">
          <div className="flex items-center justify-between">
            <span className="text-xs font-bold uppercase tracking-wider text-slate-500">Total Guru & PTK</span>
            <div className="w-8 h-8 rounded-xl bg-blue-50 text-m3-primary flex items-center justify-center">
              <Users className="w-4 h-4" />
            </div>
          </div>
          <div className="mt-2.5">
            <p className="text-3xl font-extrabold text-slate-900 tracking-tight">{stats.totalTeachers}</p>
            <div className="flex items-center gap-2 mt-1.5 text-xs text-slate-500 font-medium">
              <span className="inline-flex items-center gap-1 text-emerald-800 font-bold">
                <span className="w-2 h-2 rounded-full bg-emerald-600" />
                {stats.activeTeachers} Aktif
              </span>
              <span>•</span>
              <span>{stats.totalTeachers - stats.activeTeachers} Nonaktif</span>
            </div>
          </div>
        </M3Card>

        <M3Card
          variant="elevated"
          onClick={() => setActiveTab('rombels')}
          className="p-4 flex flex-col justify-between cursor-pointer hover:border-m3-primary/30 transition-all"
        >
          <div className="flex items-center justify-between">
            <span className="text-xs font-bold uppercase tracking-wider text-slate-500">Penetapan Wali Kelas</span>
            <div className="w-8 h-8 rounded-xl bg-purple-50 text-purple-700 flex items-center justify-center">
              <UserCheck className="w-4 h-4" />
            </div>
          </div>
          <div className="mt-2.5">
            <div className="flex items-baseline gap-1.5">
              <p className="text-3xl font-extrabold text-slate-900 tracking-tight">{stats.rombelsWithWali}</p>
              <span className="text-xs font-bold text-slate-500">/ {stats.totalRombels} Rombel</span>
            </div>
            <div className="mt-1.5">
              {stats.rombelsWithWali === stats.totalRombels && stats.totalRombels > 0 ? (
                <span className="inline-flex items-center gap-1 text-xs font-bold text-emerald-800">
                  <CheckCircle2 className="w-3.5 h-3.5 text-emerald-600" /> Semua Rombel Terisi
                </span>
              ) : (
                <span className="inline-flex items-center gap-1 text-xs font-bold text-amber-800">
                  <AlertCircle className="w-3.5 h-3.5 text-amber-600" /> {stats.totalRombels - stats.rombelsWithWali} Belum Ada Wali
                </span>
              )}
            </div>
          </div>
        </M3Card>

        <M3Card
          variant="elevated"
          onClick={() => setActiveTab('assignments')}
          className="p-4 flex flex-col justify-between cursor-pointer hover:border-m3-primary/30 transition-all"
        >
          <div className="flex items-center justify-between">
            <span className="text-xs font-bold uppercase tracking-wider text-slate-500">Penugasan Mengajar</span>
            <div className="w-8 h-8 rounded-xl bg-emerald-50 text-emerald-700 flex items-center justify-center">
              <BookOpen className="w-4 h-4" />
            </div>
          </div>
          <div className="mt-2.5">
            <p className="text-3xl font-extrabold text-slate-900 tracking-tight">{stats.totalAssignments}</p>
            <p className="text-xs text-slate-500 font-medium mt-1.5">Alokasi Guru & Mapel</p>
          </div>
        </M3Card>

        <M3Card variant="elevated" className="p-4 flex flex-col justify-between">
          <div className="flex items-center justify-between">
            <span className="text-xs font-bold uppercase tracking-wider text-slate-500">Akun Manual Override</span>
            <div className="w-8 h-8 rounded-xl bg-amber-50 text-amber-700 flex items-center justify-center">
              <Shield className="w-4 h-4" />
            </div>
          </div>
          <div className="mt-2.5">
            <p className="text-3xl font-extrabold text-slate-900 tracking-tight">{stats.manualTeachers}</p>
            <p className="text-xs text-slate-500 font-medium mt-1.5">Diproteksi dari sinkron Dapodik</p>
          </div>
        </M3Card>
      </div>

      {/* Tabs Navigation */}
      <div className="bg-slate-100 rounded-full p-1.5 border border-slate-200/80 flex items-center gap-1 overflow-x-auto [scrollbar-width:none]">
        <button
          type="button"
          onClick={() => setActiveTab('teachers')}
          className={`flex items-center gap-2.5 px-5 py-2.5 rounded-full text-xs sm:text-sm font-bold transition-all cursor-pointer whitespace-nowrap min-h-[44px] ${
            activeTab === 'teachers'
              ? 'bg-white text-slate-900 shadow-xs'
              : 'text-slate-600 hover:text-slate-900 hover:bg-white/60'
          }`}
        >
          <Users className="w-4 h-4" />
          <span>Guru & Tenaga Pendidik</span>
          <span
            className={`px-2 py-0.5 rounded-full text-[11px] font-bold ${
              activeTab === 'teachers' ? 'bg-slate-100 text-slate-800' : 'bg-slate-200 text-slate-600'
            }`}
          >
            {teachers.length}
          </span>
        </button>

        <button
          type="button"
          onClick={() => setActiveTab('assignments')}
          className={`flex items-center gap-2.5 px-5 py-2.5 rounded-full text-xs sm:text-sm font-bold transition-all cursor-pointer whitespace-nowrap min-h-[44px] ${
            activeTab === 'assignments'
              ? 'bg-white text-slate-900 shadow-xs'
              : 'text-slate-600 hover:text-slate-900 hover:bg-white/60'
          }`}
        >
          <BookOpen className="w-4 h-4" />
          <span>Penugasan Mengajar</span>
          <span
            className={`px-2 py-0.5 rounded-full text-[11px] font-bold ${
              activeTab === 'assignments' ? 'bg-slate-100 text-slate-800' : 'bg-slate-200 text-slate-600'
            }`}
          >
            {assignments.length}
          </span>
        </button>

        <button
          type="button"
          onClick={() => setActiveTab('rombels')}
          className={`flex items-center gap-2.5 px-5 py-2.5 rounded-full text-xs sm:text-sm font-bold transition-all cursor-pointer whitespace-nowrap min-h-[44px] ${
            activeTab === 'rombels'
              ? 'bg-white text-slate-900 shadow-xs'
              : 'text-slate-600 hover:text-slate-900 hover:bg-white/60'
          }`}
        >
          <Layers className="w-4 h-4" />
          <span>Rombel & Wali Kelas</span>
          <span
            className={`px-2 py-0.5 rounded-full text-[11px] font-bold ${
              activeTab === 'rombels' ? 'bg-slate-100 text-slate-800' : 'bg-slate-200 text-slate-600'
            }`}
          >
            {rombels.length}
          </span>
        </button>
      </div>

      {/* Tab Panels */}
      {activeTab === 'teachers' && (
        <TeachersTab
          teachers={teachers}
          rombels={rombels}
          isLoading={isLoading}
          onAddTeacher={handleOpenAddTeacher}
          onEditTeacher={handleOpenEditTeacher}
          onResetPassword={handleOpenResetPassword}
          onDeactivateTeacher={handleOpenDeactivateTeacher}
          onAssignWali={handleOpenAssignWali}
          onRemoveWali={handleOpenRemoveWali}
          onViewAssignments={(guruId) => {
            setActiveTab('assignments');
            handleOpenDetailModal(guruId);
          }}
          getTeacherWaliRombels={getTeacherWaliRombels}
        />
      )}

      {activeTab === 'assignments' && (
        <AssignmentsTab
          teachers={teachers}
          activeRombels={activeRombels}
          groupedAssignments={groupedAssignments}
          isLoading={isLoading}
          onAddAssignment={() => handleOpenAddAssignment()}
          onOpenDetail={handleOpenDetailModal}
        />
      )}

      {activeTab === 'rombels' && (
        <RombelsTab
          rombels={rombels}
          teachers={teachers}
          isLoading={isLoading}
          onAssignWali={handleOpenAssignWali}
          onRemoveWali={handleOpenRemoveWali}
        />
      )}

      {/* Modals */}
      {isTeacherModalOpen && (
        <TeacherFormModal
          isOpen={isTeacherModalOpen}
          mode={teacherModalMode}
          teacher={selectedTeacher}
          isSubmitting={isSubmitting}
          onClose={() => setIsTeacherModalOpen(false)}
          onSubmit={handleSaveTeacher}
        />
      )}

      {isResetPasswordOpen && (
        <ResetPasswordModal
          isOpen={isResetPasswordOpen}
          teacher={selectedTeacher}
          isSubmitting={isSubmitting}
          resetResultPassword={resetResultPassword}
          onClose={() => setIsResetPasswordOpen(false)}
          onSubmit={handleConfirmResetPassword}
          onClearResult={() => setResetResultPassword(null)}
        />
      )}

      {isDeleteTeacherOpen && (
        <DeleteConfirmModal
          isOpen={isDeleteTeacherOpen}
          title="Konfirmasi Nonaktifkan Guru"
          confirmLabel="Ya, Nonaktifkan"
          isSubmitting={isSubmitting}
          onClose={() => setIsDeleteTeacherOpen(false)}
          onConfirm={handleConfirmDeactivateTeacher}
          warningMessage={
            <p>
              Akun guru <strong>{selectedTeacher?.name}</strong> akan <strong>dinonaktifkan (soft delete)</strong>.
              Guru tidak dapat masuk ke aplikasi rapor lagi, namun riwayat penilaian lampau tetap tersimpan utuh.
            </p>
          }
        />
      )}

      {isAddAssignmentOpen && (
        <AddAssignmentModal
          isOpen={isAddAssignmentOpen}
          teachers={teachers}
          subjects={subjects}
          activeRombels={activeRombels}
          initialGuruId={assignFormGuruId}
          isSubmitting={isSubmitting}
          onClose={() => setIsAddAssignmentOpen(false)}
          onSubmit={handleSaveAssignment}
        />
      )}

      {isDetailModalOpen && (
        <AssignmentDetailModal
          isOpen={isDetailModalOpen}
          group={currentDetailGroup}
          onClose={() => setIsDetailModalOpen(false)}
          onAddClassForTeacher={(guruId) => {
            setIsDetailModalOpen(false);
            handleOpenAddAssignment(guruId);
          }}
          onDeleteAssignment={handleOpenDeleteAssignment}
        />
      )}

      {isDeleteAssignmentOpen && (
        <DeleteConfirmModal
          isOpen={isDeleteAssignmentOpen}
          title="Hapus Penugasan Mengajar"
          confirmLabel="Ya, Hapus Penugasan"
          isSubmitting={isSubmitting}
          onClose={() => setIsDeleteAssignmentOpen(false)}
          onConfirm={handleConfirmDeleteAssignment}
        >
          <p className="text-xs sm:text-sm text-slate-600 leading-relaxed">
            Apakah Anda yakin ingin menghapus penugasan mengajar mata pelajaran{' '}
            <strong className="text-slate-900">{selectedAssignment?.subject?.nama}</strong> untuk kelas{' '}
            <strong className="text-slate-900">{selectedAssignment?.rombel?.name}</strong> oleh guru{' '}
            <strong className="text-slate-900">{selectedAssignment?.guru?.name}</strong>?
          </p>
        </DeleteConfirmModal>
      )}

      {isDeleteWaliOpen && selectedRombelForWaliDelete && (
        <DeleteConfirmModal
          isOpen={isDeleteWaliOpen}
          title="Batalkan Penugasan Wali Kelas"
          confirmLabel="Ya, Batalkan Penugasan"
          variant="warning"
          isSubmitting={isSubmitting}
          onClose={() => {
            setIsDeleteWaliOpen(false);
            setSelectedRombelForWaliDelete(null);
            setSelectedTeacherForWaliDelete(null);
          }}
          onConfirm={handleConfirmRemoveWali}
          warningMessage="Membatalkan penugasan wali kelas akan mencabut hak akses guru terkait terhadap pengisian catatan wali, presensi kehadiran, dan cetak rapor kelas ini. Data nilai dan absensi yang telah tersimpan tidak akan terhapus."
        >
          <p className="text-xs sm:text-sm text-slate-600 leading-relaxed">
            Apakah Anda yakin ingin membatalkan atau menghapus penugasan{' '}
            <strong className="text-slate-900">
              {selectedTeacherForWaliDelete?.name || selectedRombelForWaliDelete.wali_kelas?.name || 'guru terkait'}
            </strong>{' '}
            sebagai wali kelas untuk rombongan belajar{' '}
            <strong className="text-slate-900">{selectedRombelForWaliDelete.name}</strong>?
          </p>
        </DeleteConfirmModal>
      )}

      {isAssignWaliOpen && (
        <AssignWaliModal
          isOpen={isAssignWaliOpen}
          activeRombels={activeRombels}
          teachers={teachers}
          initialRombelId={assignRombelId}
          initialGuruId={assignGuruId}
          isSubmitting={isSubmitting}
          onClose={() => setIsAssignWaliOpen(false)}
          onSubmit={handleSaveWali}
          onDeleteWali={(rombel) => handleOpenRemoveWali(rombel)}
        />
      )}

      {isAddRombelOpen && (
        <AddRombelModal
          isOpen={isAddRombelOpen}
          teachers={teachers}
          isSubmitting={isSubmitting}
          onClose={() => setIsAddRombelOpen(false)}
          onSubmit={handleSaveRombel}
        />
      )}
    </div>
  );
};
