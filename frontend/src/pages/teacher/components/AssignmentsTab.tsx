import React, { useState, useMemo } from 'react';
import {
  Search,
  X,
  BookOpen,
  Plus,
  RefreshCw,
  Eye,
} from 'lucide-react';
import { TeacherItem, Rombel, TeachingAssignment, Subject, User } from '../../../types';
import { PaginationBar } from '../../../components/common/PaginationBar';
import { SearchableRombelSelect } from '../../../components/common/SearchableRombelSelect';

export interface TeacherAssignmentGroup {
  guru: User;
  guru_id: string;
  total_assignments: number;
  total_jam: number;
  unique_subjects: Subject[];
  unique_rombels: Rombel[];
  assignments: TeachingAssignment[];
  has_manual_override: boolean;
  has_dapodik: boolean;
}

interface AssignmentsTabProps {
  teachers: TeacherItem[];
  activeRombels: Rombel[];
  assignments: TeachingAssignment[];
  isLoading: boolean;
  onAddAssignment: () => void;
  onOpenDetail: (guruId: string) => void;
}

export const AssignmentsTab: React.FC<AssignmentsTabProps> = ({
  teachers,
  activeRombels,
  assignments,
  isLoading,
  onAddAssignment,
  onOpenDetail,
}) => {
  const [assignmentSearch, setAssignmentSearch] = useState('');
  const [assignmentRombelFilter, setAssignmentRombelFilter] = useState('all');
  const [assignmentTeacherFilter, setAssignmentTeacherFilter] = useState('all');
  const [assignmentPage, setAssignmentPage] = useState(1);
  const [assignmentPageSize, setAssignmentPageSize] = useState(10);

  const isAssignmentFiltered =
    Boolean(assignmentSearch.trim()) ||
    assignmentRombelFilter !== 'all' ||
    assignmentTeacherFilter !== 'all';

  const handleResetFilters = () => {
    setAssignmentSearch('');
    setAssignmentRombelFilter('all');
    setAssignmentTeacherFilter('all');
    setAssignmentPage(1);
  };

  const groupedAssignments = useMemo(() => {
    const map = new Map<string, TeacherAssignmentGroup>();

    assignments.forEach((assign) => {
      const guruId = assign.guru_id || assign.guru?.id || 'unknown';
      if (!map.has(guruId)) {
        const teacherObj: User =
          teachers.find((t) => t.id === guruId) ||
          assign.guru ||
          { id: guruId, name: 'Guru Tidak Diketahui', role: 'guru', email: '', is_initial_password: false };

        map.set(guruId, {
          guru: teacherObj,
          guru_id: guruId,
          total_assignments: 0,
          total_jam: 0,
          unique_subjects: [],
          unique_rombels: [],
          assignments: [],
          has_manual_override: false,
          has_dapodik: false,
        });
      }

      const group = map.get(guruId)!;
      group.total_assignments += 1;
      group.total_jam += assign.jam_per_minggu || 0;
      group.assignments.push(assign);

      if (assign.is_manual_override) group.has_manual_override = true;
      else group.has_dapodik = true;

      if (assign.subject && !group.unique_subjects.some((s) => s.id === assign.subject?.id)) {
        group.unique_subjects.push(assign.subject);
      }
      if (assign.rombel && !group.unique_rombels.some((r) => r.id === assign.rombel?.id)) {
        group.unique_rombels.push(assign.rombel);
      }
    });

    return Array.from(map.values()).sort((a, b) => {
      const nameA = a.guru?.name || '';
      const nameB = b.guru?.name || '';
      return nameA.localeCompare(nameB);
    });
  }, [assignments, teachers]);

  const filteredTeacherAssignmentGroups = useMemo(() => {
    return groupedAssignments.filter((g) => {
      const search = assignmentSearch.toLowerCase().trim();
      const teacherName = g.guru?.name?.toLowerCase() || '';
      const teacherNip = (g.guru as { nip_nik?: string })?.nip_nik?.toLowerCase() || '';

      const matchSearch =
        !search ||
        teacherName.includes(search) ||
        teacherNip.includes(search) ||
        g.unique_subjects.some((s) => s.nama.toLowerCase().includes(search)) ||
        g.unique_rombels.some((r) => r.name.toLowerCase().includes(search));

      const matchTeacher =
        assignmentTeacherFilter === 'all' || g.guru_id === assignmentTeacherFilter;

      const matchRombel =
        assignmentRombelFilter === 'all' ||
        g.unique_rombels.some((r) => r.id === assignmentRombelFilter);

      return matchSearch && matchTeacher && matchRombel;
    });
  }, [groupedAssignments, assignmentSearch, assignmentTeacherFilter, assignmentRombelFilter]);

  const assignmentTotalPages = useMemo(() => {
    if (assignmentPageSize <= 0) return 1;
    return Math.max(1, Math.ceil(filteredTeacherAssignmentGroups.length / assignmentPageSize));
  }, [filteredTeacherAssignmentGroups.length, assignmentPageSize]);

  const paginatedTeacherGroups = useMemo(() => {
    if (assignmentPageSize <= 0) return filteredTeacherAssignmentGroups;
    const start = (assignmentPage - 1) * assignmentPageSize;
    return filteredTeacherAssignmentGroups.slice(start, start + assignmentPageSize);
  }, [filteredTeacherAssignmentGroups, assignmentPage, assignmentPageSize]);

  return (
    <div className="space-y-4">
      {/* Filters Bar */}
      <div className="bg-white p-3.5 rounded-2xl border border-slate-200 shadow-xs flex flex-col md:flex-row items-stretch md:items-center justify-between gap-3">
        <div className="relative flex-1">
          <Search className="w-4 h-4 text-slate-400 absolute left-3.5 top-1/2 -translate-y-1/2 pointer-events-none" />
          <input
            type="text"
            value={assignmentSearch}
            onChange={(e) => {
              setAssignmentSearch(e.target.value);
              setAssignmentPage(1);
            }}
            placeholder="Cari mata pelajaran, guru pengampu, atau kelas..."
            className="w-full pl-10 pr-9 py-2 rounded-xl bg-slate-50 border border-slate-200 text-xs sm:text-sm text-slate-900 placeholder:text-slate-400 focus:outline-none focus:ring-2 focus:ring-m3-primary/20 focus:border-m3-primary min-h-[44px]"
          />
          {assignmentSearch && (
            <button
              type="button"
              onClick={() => {
                setAssignmentSearch('');
                setAssignmentPage(1);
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
          <SearchableRombelSelect
            id="filter-assignment-rombel"
            rombels={activeRombels}
            selectedRombelId={assignmentRombelFilter}
            onSelect={(id) => {
              setAssignmentRombelFilter(id);
              setAssignmentPage(1);
            }}
            showAllOption={true}
            allOptionLabel="Semua Rombel"
            filterEmpty={false}
            className="w-48 sm:w-56"
            buttonClassName="py-2 px-3 text-xs bg-slate-50 border-slate-200 min-h-[44px]"
          />

          <select
            value={assignmentTeacherFilter}
            onChange={(e) => {
              setAssignmentTeacherFilter(e.target.value);
              setAssignmentPage(1);
            }}
            aria-label="Filter berdasarkan guru pengampu"
            className="px-3 py-2 rounded-xl bg-slate-50 border border-slate-200 text-xs font-semibold text-slate-700 focus:outline-none focus:border-m3-primary cursor-pointer min-h-[44px] max-w-[220px] truncate"
          >
            <option value="all">Semua Guru Pengampu</option>
            {teachers.map((t) => (
              <option key={t.id} value={t.id}>
                {t.name}
              </option>
            ))}
          </select>

          {isAssignmentFiltered && (
            <button
              type="button"
              onClick={handleResetFilters}
              className="flex items-center gap-1.5 px-3 py-2 rounded-xl border border-rose-200 bg-rose-50 hover:bg-rose-100 text-rose-700 text-xs font-bold transition-colors cursor-pointer min-h-[44px]"
              title="Bersihkan filter penugasan"
            >
              <X className="w-4 h-4" />
              <span>Reset Filter</span>
            </button>
          )}
        </div>
      </div>

      {/* Assignments Table Container */}
      <div className="bg-white rounded-2xl border border-slate-200 shadow-xs overflow-hidden">
        {isLoading ? (
          <div className="py-16 text-center text-slate-500">
            <RefreshCw className="w-8 h-8 animate-spin mx-auto text-m3-primary mb-3" />
            <p className="text-sm font-bold text-slate-700">Memuat penugasan mengajar...</p>
            <p className="text-xs text-slate-400 mt-1">Mengambil data alokasi pembelajaran dan beban jam guru</p>
          </div>
        ) : filteredTeacherAssignmentGroups.length === 0 ? (
          <div className="py-16 text-center text-slate-500 px-4">
            <div className="w-12 h-12 rounded-full bg-slate-100 text-slate-400 flex items-center justify-center mx-auto mb-3">
              <BookOpen className="w-6 h-6" />
            </div>
            <p className="text-base font-bold text-slate-800">Tidak ada penugasan mengajar yang sesuai</p>
            <p className="text-xs text-slate-500 mt-1 max-w-md mx-auto">
              {isAssignmentFiltered
                ? 'Tidak ada data penugasan yang cocok dengan kata kunci atau filter terpilih.'
                : 'Belum ada data penugasan. Klik "Tambah Penugasan Mengajar" untuk menghubungkan guru, mata pelajaran, dan rombongan belajar.'}
            </p>
            {isAssignmentFiltered ? (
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
                onClick={onAddAssignment}
                className="mt-4 inline-flex items-center gap-2 px-4 py-2 rounded-xl bg-m3-primary text-white text-xs font-bold hover:bg-blue-700 transition-colors cursor-pointer min-h-[40px]"
              >
                <Plus className="w-4 h-4" />
                <span>Tambah Penugasan Mengajar</span>
              </button>
            )}
          </div>
        ) : (
          <>
            <div className="overflow-x-auto">
              <table className="w-full text-left border-collapse min-w-[760px]">
                <thead>
                  <tr className="bg-slate-50/90 border-b border-slate-200 text-[11px] font-bold uppercase tracking-wider text-slate-500">
                    <th scope="col" className="py-3 px-4">Guru Pengampu</th>
                    <th scope="col" className="py-3 px-4">Mata Pelajaran</th>
                    <th scope="col" className="py-3 px-4">Kelas / Rombel yang Diampu</th>
                    <th scope="col" className="py-3 px-4">Sumber Data</th>
                    <th scope="col" className="py-3 px-4 text-right">Aksi</th>
                  </tr>
                </thead>
                <tbody className="divide-y divide-slate-100 text-xs sm:text-sm">
                  {paginatedTeacherGroups.map((group) => (
                    <tr key={group.guru_id} className="hover:bg-slate-50/80 transition-colors">
                      <td className="py-3.5 px-4">
                        <div className="flex items-center gap-3">
                          <div className="w-9 h-9 rounded-xl bg-blue-50 text-m3-primary border border-blue-100 flex items-center justify-center font-bold text-xs shrink-0">
                            {group.guru?.name ? group.guru.name.substring(0, 2).toUpperCase() : 'G'}
                          </div>
                          <div className="min-w-0">
                            <p className="font-bold text-slate-900 truncate">{group.guru?.name || 'Guru Tidak Diketahui'}</p>
                            <p className="text-[11px] font-mono text-slate-500">{(group.guru as { nip_nik?: string })?.nip_nik || 'Tanpa NIP'}</p>
                          </div>
                        </div>
                      </td>

                      <td className="py-3.5 px-4">
                        <div className="flex flex-wrap gap-1 max-w-[280px]">
                          {group.unique_subjects.slice(0, 2).map((s) => (
                            <span
                              key={s.id}
                              className="inline-flex items-center px-2 py-0.5 rounded text-[11px] font-bold bg-slate-100 text-slate-700 border border-slate-200/60 truncate max-w-[180px]"
                              title={s.nama}
                            >
                              {s.nama}
                            </span>
                          ))}
                          {group.unique_subjects.length > 2 && (
                            <span className="inline-flex items-center px-1.5 py-0.5 rounded text-[10px] font-bold bg-slate-200 text-slate-700">
                              +{group.unique_subjects.length - 2} mapel
                            </span>
                          )}
                        </div>
                      </td>

                      <td className="py-3.5 px-4">
                        <div>
                          <div className="flex items-center gap-1.5">
                            <span className="inline-flex items-center px-2 py-0.5 rounded-md text-xs font-bold bg-blue-50 text-m3-primary border border-blue-100">
                              {group.unique_rombels.length} Kelas
                            </span>
                          </div>
                          <p
                            className="text-[11px] text-slate-500 mt-1 truncate max-w-[220px]"
                            title={group.unique_rombels.map((r) => r.name).join(', ')}
                          >
                            {group.unique_rombels.map((r) => r.name).join(', ') || '-'}
                          </p>
                        </div>
                      </td>

                      <td className="py-3.5 px-4">
                        {group.has_manual_override && group.has_dapodik ? (
                          <span className="inline-flex items-center px-2 py-0.5 rounded text-[10px] font-bold bg-purple-50 text-purple-700 border border-purple-200">
                            Campuran
                          </span>
                        ) : group.has_manual_override ? (
                          <span className="inline-flex items-center px-2 py-0.5 rounded text-[10px] font-bold bg-amber-50 text-amber-800 border border-amber-200">
                            Manual Override
                          </span>
                        ) : (
                          <span className="inline-flex items-center px-2 py-0.5 rounded text-[10px] font-bold bg-blue-50 text-m3-primary border border-blue-200">
                            Dapodik
                          </span>
                        )}
                      </td>

                      <td className="py-3.5 px-4 text-right">
                        <button
                          type="button"
                          onClick={() => onOpenDetail(group.guru_id)}
                          className="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-xl bg-slate-100 hover:bg-m3-primary hover:text-white text-slate-700 font-bold text-xs transition-colors cursor-pointer min-h-[36px]"
                          title="Lihat rincian kelas dan mata pelajaran yang diampu guru ini"
                        >
                          <Eye className="w-3.5 h-3.5" />
                          <span>Detail ({group.total_assignments})</span>
                        </button>
                      </td>
                    </tr>
                  ))}
                </tbody>
              </table>
            </div>

            <PaginationBar
              currentPage={assignmentPage}
              totalPages={assignmentTotalPages}
              totalItems={filteredTeacherAssignmentGroups.length}
              pageSize={assignmentPageSize}
              pageSizeOptions={[10, 20, 50, 0]}
              itemLabel="guru"
              onPageChange={setAssignmentPage}
              onPageSizeChange={(size) => {
                setAssignmentPageSize(size);
                setAssignmentPage(1);
              }}
            />
          </>
        )}
      </div>
    </div>
  );
};
