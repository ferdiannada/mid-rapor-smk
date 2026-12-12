import React, { useState, useMemo } from 'react';
import {
  Search,
  X,
  Users,
  UserPlus,
  RefreshCw,
  Phone,
  Shield,
  GraduationCap,
  UserCheck,
  Plus,
  Edit2,
  KeyRound,
  Trash2,
} from 'lucide-react';
import { TeacherItem, Rombel } from '../../../types';
import { PaginationBar } from '../../../components/common/PaginationBar';
import { getInitials } from '../../../utils/formatters';
import { useDebouncedValue } from '../../../hooks/useDebouncedValue';

interface TeachersTabProps {
  teachers: TeacherItem[];
  rombels: Rombel[];
  isLoading: boolean;
  onAddTeacher: () => void;
  onEditTeacher: (teacher: TeacherItem) => void;
  onResetPassword: (teacher: TeacherItem) => void;
  onDeactivateTeacher: (teacher: TeacherItem) => void;
  onAssignWali: (rombel?: Rombel, teacher?: TeacherItem) => void;
  onRemoveWali: (rombel: Rombel, teacher: TeacherItem) => void;
  onViewAssignments: (teacherId: string) => void;
  getTeacherWaliRombels: (teacher: TeacherItem) => Rombel[];
}

export const TeachersTab: React.FC<TeachersTabProps> = ({
  teachers,
  isLoading,
  onAddTeacher,
  onEditTeacher,
  onResetPassword,
  onDeactivateTeacher,
  onAssignWali,
  onRemoveWali,
  onViewAssignments,
  getTeacherWaliRombels,
}) => {
  const [teacherSearch, setTeacherSearch] = useState('');
  const debouncedTeacherSearch = useDebouncedValue(teacherSearch, 200);
  const [roleFilter, setRoleFilter] = useState<'all' | 'guru' | 'admin'>('all');
  const [statusFilter, setStatusFilter] = useState<'all' | 'active' | 'inactive'>('all');
  const [waliFilter, setWaliFilter] = useState<'all' | 'wali' | 'non_wali'>('all');
  const [teacherPage, setTeacherPage] = useState(1);
  const [teacherPageSize, setTeacherPageSize] = useState(10);

  const isTeacherFiltered =
    Boolean(teacherSearch.trim()) ||
    roleFilter !== 'all' ||
    statusFilter !== 'all' ||
    waliFilter !== 'all';

  const handleResetFilters = () => {
    setTeacherSearch('');
    setRoleFilter('all');
    setStatusFilter('all');
    setWaliFilter('all');
    setTeacherPage(1);
  };

  const filteredTeachers = useMemo(() => {
    const search = debouncedTeacherSearch.toLowerCase().trim();
    return teachers.filter((t) => {
      const matchSearch =
        !search ||
        t.name.toLowerCase().includes(search) ||
        (t.nip_nik && t.nip_nik.toLowerCase().includes(search)) ||
        (t.email && t.email.toLowerCase().includes(search));

      const matchRole = roleFilter === 'all' || t.role === roleFilter;

      const isTeacherActive = t.is_active !== false;
      const matchStatus =
        statusFilter === 'all' ||
        (statusFilter === 'active' && isTeacherActive) ||
        (statusFilter === 'inactive' && !isTeacherActive);

      const teacherWaliList = getTeacherWaliRombels(t);
      const isWali = teacherWaliList.length > 0;
      const matchWali =
        waliFilter === 'all' ||
        (waliFilter === 'wali' && isWali) ||
        (waliFilter === 'non_wali' && !isWali);

      return matchSearch && matchRole && matchStatus && matchWali;
    });
  }, [teachers, debouncedTeacherSearch, roleFilter, statusFilter, waliFilter, getTeacherWaliRombels]);

  const teacherTotalPages = useMemo(() => {
    if (teacherPageSize <= 0) return 1;
    return Math.max(1, Math.ceil(filteredTeachers.length / teacherPageSize));
  }, [filteredTeachers.length, teacherPageSize]);

  const paginatedTeachers = useMemo(() => {
    if (teacherPageSize <= 0) return filteredTeachers;
    const start = (teacherPage - 1) * teacherPageSize;
    return filteredTeachers.slice(start, start + teacherPageSize);
  }, [filteredTeachers, teacherPage, teacherPageSize]);

  return (
    <div className="space-y-4">
      {/* Filters Bar */}
      <div className="bg-white p-3.5 rounded-2xl border border-slate-200 shadow-xs flex flex-col md:flex-row items-stretch md:items-center justify-between gap-3">
        <div className="relative flex-1">
          <Search className="w-4 h-4 text-slate-400 absolute left-3.5 top-1/2 -translate-y-1/2 pointer-events-none" />
          <input
            type="text"
            value={teacherSearch}
            onChange={(e) => {
              setTeacherSearch(e.target.value);
              setTeacherPage(1);
            }}
            placeholder="Cari nama guru, NIP/NIK, atau alamat email..."
            className="w-full pl-10 pr-9 py-2 rounded-xl bg-slate-50 border border-slate-200 text-xs sm:text-sm text-slate-900 placeholder:text-slate-400 focus:outline-none focus:ring-2 focus:ring-m3-primary/20 focus:border-m3-primary min-h-[44px]"
          />
          {teacherSearch && (
            <button
              type="button"
              onClick={() => {
                setTeacherSearch('');
                setTeacherPage(1);
              }}
              className="absolute right-2.5 top-1/2 -translate-y-1/2 p-1.5 text-slate-400 hover:text-slate-600 rounded-md cursor-pointer"
              title="Bersihkan kata kunci"
              aria-label="Bersihkan pencarian"
            >
              <X className="w-4 h-4" />
            </button>
          )}
        </div>

        <div className="flex flex-wrap items-center gap-2 shrink-0">
          <select
            value={roleFilter}
            onChange={(e) => {
              setRoleFilter(e.target.value as 'all' | 'guru' | 'admin');
              setTeacherPage(1);
            }}
            aria-label="Filter berdasarkan hak akses"
            className="px-3 py-2 rounded-xl bg-slate-50 border border-slate-200 text-xs font-semibold text-slate-700 focus:outline-none focus:border-m3-primary cursor-pointer min-h-[44px]"
          >
            <option value="all">Semua Peran</option>
            <option value="guru">Guru Mapel</option>
            <option value="admin">Administrator</option>
          </select>

          <select
            value={statusFilter}
            onChange={(e) => {
              setStatusFilter(e.target.value as 'all' | 'active' | 'inactive');
              setTeacherPage(1);
            }}
            aria-label="Filter berdasarkan status keaktifan"
            className="px-3 py-2 rounded-xl bg-slate-50 border border-slate-200 text-xs font-semibold text-slate-700 focus:outline-none focus:border-m3-primary cursor-pointer min-h-[44px]"
          >
            <option value="all">Semua Status</option>
            <option value="active">Status Aktif</option>
            <option value="inactive">Status Nonaktif</option>
          </select>

          <select
            value={waliFilter}
            onChange={(e) => {
              setWaliFilter(e.target.value as 'all' | 'wali' | 'non_wali');
              setTeacherPage(1);
            }}
            aria-label="Filter berdasarkan status wali kelas"
            className="px-3 py-2 rounded-xl bg-slate-50 border border-slate-200 text-xs font-semibold text-slate-700 focus:outline-none focus:border-m3-primary cursor-pointer min-h-[44px]"
          >
            <option value="all">Semua Penugasan Wali</option>
            <option value="wali">Wali Kelas</option>
            <option value="non_wali">Bukan Wali Kelas</option>
          </select>

          {isTeacherFiltered && (
            <button
              type="button"
              onClick={handleResetFilters}
              className="flex items-center gap-1.5 px-3 py-2 rounded-xl border border-rose-200 bg-rose-50 hover:bg-rose-100 text-rose-700 text-xs font-bold transition-colors cursor-pointer min-h-[44px]"
              title="Bersihkan seluruh filter guru"
            >
              <X className="w-4 h-4" />
              <span>Reset Filter</span>
            </button>
          )}
        </div>
      </div>

      {/* Table Container */}
      <div className="bg-white rounded-2xl border border-slate-200 shadow-xs overflow-hidden">
        {isLoading ? (
          <div className="py-16 text-center text-slate-500">
            <RefreshCw className="w-8 h-8 animate-spin mx-auto text-m3-primary mb-3" />
            <p className="text-sm font-bold text-slate-700">Memuat data guru dan tenaga pendidik...</p>
            <p className="text-xs text-slate-400 mt-1">Mengambil data dari server lokal dan sinkronisasi Dapodik</p>
          </div>
        ) : filteredTeachers.length === 0 ? (
          <div className="py-16 text-center text-slate-500 px-4">
            <div className="w-12 h-12 rounded-full bg-slate-100 text-slate-400 flex items-center justify-center mx-auto mb-3">
              <Users className="w-6 h-6" />
            </div>
            <p className="text-base font-bold text-slate-800">Data guru tidak ditemukan</p>
            <p className="text-xs text-slate-500 mt-1 max-w-sm mx-auto">
              Tidak ada data yang cocok dengan kriteria pencarian atau filter yang Anda terapkan.
            </p>
            {isTeacherFiltered ? (
              <button
                type="button"
                onClick={handleResetFilters}
                className="mt-4 inline-flex items-center gap-2 px-4 py-2 rounded-xl bg-slate-100 hover:bg-slate-200 text-slate-700 text-xs font-bold transition-colors cursor-pointer min-h-[40px]"
              >
                <RefreshCw className="w-4 h-4" />
                <span>Bersihkan Filter</span>
              </button>
            ) : (
              <button
                type="button"
                onClick={onAddTeacher}
                className="mt-4 inline-flex items-center gap-2 px-4 py-2 rounded-xl bg-m3-primary text-white text-xs font-bold hover:bg-blue-700 transition-colors cursor-pointer min-h-[40px]"
              >
                <UserPlus className="w-4 h-4" />
                <span>Tambah Guru Baru</span>
              </button>
            )}
          </div>
        ) : (
          <>
            <div className="overflow-x-auto">
              <table className="w-full text-left border-collapse min-w-[760px]">
                <thead>
                  <tr className="bg-slate-50/90 border-b border-slate-200 text-[11px] font-bold uppercase tracking-wider text-slate-500">
                    <th scope="col" className="py-3 px-4">Guru / Tenaga Pendidik</th>
                    <th scope="col" className="py-3 px-4">NIP / NIK & Kontak</th>
                    <th scope="col" className="py-3 px-4">Hak Akses</th>
                    <th scope="col" className="py-3 px-4">Wali Kelas</th>
                    <th scope="col" className="py-3 px-4">Beban Mapel</th>
                    <th scope="col" className="py-3 px-4">Status & Sumber</th>
                    <th scope="col" className="py-3 px-4 text-right">Aksi</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-slate-100 text-xs sm:text-sm">
                  {paginatedTeachers.map((teacher) => {
                    const isTeacherActive = teacher.is_active !== false;
                    const teacherWaliList = getTeacherWaliRombels(teacher);
                    const hasWali = teacherWaliList.length > 0;

                    return (
                      <tr
                        key={teacher.id}
                        className={`hover:bg-slate-50/80 transition-colors ${
                          !isTeacherActive ? 'bg-slate-50/50 opacity-70' : ''
                        }`}
                      >
                        {/* Nama & Avatar */}
                        <td className="py-3 px-4">
                          <div className="flex items-center gap-3">
                            <div
                              className={`w-9 h-9 rounded-xl flex items-center justify-center font-bold text-xs shrink-0 border ${
                                teacher.role === 'admin'
                                  ? 'bg-purple-50 text-purple-700 border-purple-200'
                                  : 'bg-blue-50 text-m3-primary border-blue-200'
                              }`}
                            >
                              {getInitials(teacher.name)}
                            </div>
                            <div className="min-w-0">
                              <p className="font-bold text-slate-900 truncate">{teacher.name}</p>
                              <p className="text-[11px] text-slate-500 truncate">{teacher.email || 'Tanpa alamat email'}</p>
                            </div>
                          </div>
                        </td>

                        {/* NIP / NIK & Kontak */}
                        <td className="py-3 px-4">
                          <div className="space-y-0.5">
                            <p className="font-mono text-xs font-semibold text-slate-800">
                              {teacher.nip_nik || '-'}
                            </p>
                            {teacher.phone ? (
                              <a
                                href={`https://wa.me/${teacher.phone.replace(/[^0-9]/g, '')}`}
                                target="_blank"
                                rel="noreferrer"
                                className="text-[11px] text-slate-500 hover:text-emerald-700 hover:underline flex items-center gap-1"
                                title="Hubungi via WhatsApp"
                              >
                                <Phone className="w-3 h-3 text-emerald-600 shrink-0" />
                                <span>{teacher.phone}</span>
                              </a>
                            ) : (
                              <p className="text-[11px] text-slate-400">-</p>
                            )}
                          </div>
                        </td>

                        {/* Hak Akses */}
                        <td className="py-3 px-4">
                          {teacher.role === 'admin' ? (
                            <span className="inline-flex items-center gap-1.5 px-2.5 py-1 rounded-md text-[11px] font-bold bg-purple-50 text-purple-700 border border-purple-200">
                              <Shield className="w-3 h-3" /> Administrator
                            </span>
                          ) : (
                            <span className="inline-flex items-center gap-1.5 px-2.5 py-1 rounded-md text-[11px] font-bold bg-blue-50 text-m3-primary border border-blue-200">
                              <GraduationCap className="w-3.5 h-3.5" /> Guru Mapel
                            </span>
                          )}
                        </td>

                        {/* Wali Kelas */}
                        <td className="py-3 px-4">
                          {hasWali ? (
                            <div className="flex flex-wrap gap-1.5 items-center">
                              {teacherWaliList.map((rombel) => (
                                <div
                                  key={rombel.id}
                                  className="inline-flex items-center gap-1 pl-2.5 pr-1 py-1 rounded-lg text-xs font-bold bg-amber-50 text-amber-900 border border-amber-200"
                                >
                                  <button
                                    type="button"
                                    onClick={() => onAssignWali(rombel, teacher)}
                                    className="inline-flex items-center gap-1.5 hover:text-amber-700 transition-colors cursor-pointer"
                                    title={`Wali Kelas ${rombel.name}. Klik untuk ubah rombel/wali.`}
                                  >
                                    <UserCheck className="w-3.5 h-3.5 text-amber-700 shrink-0" />
                                    <span>{rombel.name}</span>
                                  </button>
                                  <button
                                    type="button"
                                    onClick={(e) => {
                                      e.stopPropagation();
                                      onRemoveWali(rombel, teacher);
                                    }}
                                    className="p-1 rounded-md text-amber-700 hover:text-rose-700 hover:bg-rose-100/80 transition-colors cursor-pointer"
                                    title={`Batalkan penugasan ${teacher.name} sebagai wali kelas ${rombel.name}`}
                                    aria-label={`Batalkan penugasan wali kelas ${rombel.name}`}
                                  >
                                    <X className="w-3.5 h-3.5" />
                                  </button>
                                </div>
                              ))}
                              <button
                                type="button"
                                onClick={() => onAssignWali(undefined, teacher)}
                                className="inline-flex items-center gap-1 text-[11px] font-semibold text-slate-500 hover:text-m3-primary transition-colors cursor-pointer py-1 px-2 rounded-lg border border-dashed border-slate-300 hover:border-blue-400 hover:bg-blue-50/50 min-h-[28px]"
                                title={`Tambah rombel perwalian untuk ${teacher.name}`}
                              >
                                <Plus className="w-3 h-3" />
                                <span>Tambah</span>
                              </button>
                            </div>
                          ) : (
                            <button
                              type="button"
                              onClick={() => onAssignWali(undefined, teacher)}
                              className="inline-flex items-center gap-1 text-xs font-semibold text-slate-500 hover:text-m3-primary transition-colors cursor-pointer py-1 px-2.5 rounded-lg border border-dashed border-slate-200 hover:border-blue-300 hover:bg-blue-50/50 min-h-[32px]"
                            >
                              <Plus className="w-3.5 h-3.5" />
                              <span>Tetapkan Wali</span>
                            </button>
                          )}
                        </td>

                        {/* Beban Mapel */}
                        <td className="py-3 px-4">
                          <button
                            type="button"
                            onClick={() => onViewAssignments(teacher.id)}
                            className="inline-flex items-center gap-1 px-2.5 py-1 rounded-lg bg-slate-100 hover:bg-slate-200 text-slate-700 text-xs font-bold transition-colors cursor-pointer"
                            title="Lihat rincian penugasan mengajar guru ini"
                          >
                            <span>{teacher.assignment_count} Mapel</span>
                          </button>
                        </td>

                        {/* Status & Sumber */}
                        <td className="py-3 px-4">
                          <div className="flex flex-col gap-1 items-start">
                            {isTeacherActive ? (
                              <span className="inline-flex items-center gap-1 px-2 py-0.5 rounded-full text-[10px] font-bold bg-emerald-50 text-emerald-800 border border-emerald-200">
                                <span className="w-1.5 h-1.5 rounded-full bg-emerald-500" />
                                Aktif
                              </span>
                            ) : (
                              <span className="inline-flex items-center gap-1 px-2 py-0.5 rounded-full text-[10px] font-bold bg-slate-100 text-slate-600 border border-slate-200">
                                <span className="w-1.5 h-1.5 rounded-full bg-slate-400" />
                                Nonaktif
                              </span>
                            )}

                            {teacher.is_manual_override ? (
                              <span className="inline-flex items-center px-1.5 py-0.5 rounded text-[9px] font-bold bg-amber-50 text-amber-800 border border-amber-200">
                                Manual
                              </span>
                            ) : (
                              <span className="inline-flex items-center px-1.5 py-0.5 rounded text-[9px] font-bold bg-blue-50 text-m3-primary border border-blue-200">
                                Dapodik
                              </span>
                            )}
                          </div>
                        </td>

                        {/* Aksi */}
                        <td className="py-3 px-4 text-right">
                          <div className="flex items-center justify-end gap-1">
                            <button
                              type="button"
                              onClick={() => onEditTeacher(teacher)}
                              className="p-2 rounded-lg text-slate-500 hover:text-m3-primary hover:bg-blue-50 transition-colors cursor-pointer min-h-[36px] min-w-[36px] flex items-center justify-center"
                              title="Edit Profil Guru"
                              aria-label={`Edit ${teacher.name}`}
                            >
                              <Edit2 className="w-4 h-4" />
                            </button>

                            <button
                              type="button"
                              onClick={() => onResetPassword(teacher)}
                              className="p-2 rounded-lg text-slate-500 hover:text-amber-700 hover:bg-amber-50 transition-colors cursor-pointer min-h-[36px] min-w-[36px] flex items-center justify-center"
                              title="Reset Kata Sandi"
                              aria-label={`Reset kata sandi ${teacher.name}`}
                            >
                              <KeyRound className="w-4 h-4" />
                            </button>

                            <button
                              type="button"
                              onClick={() => onDeactivateTeacher(teacher)}
                              className="p-2 rounded-lg text-slate-500 hover:text-rose-600 hover:bg-rose-50 transition-colors cursor-pointer min-h-[36px] min-w-[36px] flex items-center justify-center"
                              title="Nonaktifkan Guru"
                              aria-label={`Nonaktifkan ${teacher.name}`}
                            >
                              <Trash2 className="w-4 h-4" />
                            </button>
                          </div>
                        </td>
                      </tr>
                    );
                  })}
                </tbody>
              </table>
            </div>

            <PaginationBar
              currentPage={teacherPage}
              totalPages={teacherTotalPages}
              totalItems={filteredTeachers.length}
              pageSize={teacherPageSize}
              pageSizeOptions={[10, 20, 50, 0]}
              itemLabel="guru"
              onPageChange={setTeacherPage}
              onPageSizeChange={(size) => {
                setTeacherPageSize(size);
                setTeacherPage(1);
              }}
            />
          </>
        )}
      </div>
    </div>
  );
};
