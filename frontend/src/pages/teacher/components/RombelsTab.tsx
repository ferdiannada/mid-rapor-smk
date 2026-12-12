import React, { useState, useMemo } from 'react';
import {
  Search,
  X,
  Layers,
  RefreshCw,
  AlertCircle,
  UserX,
} from 'lucide-react';
import { Rombel, TeacherItem } from '../../../types';
import { PaginationBar } from '../../../components/common/PaginationBar';
import { getInitials } from '../../../utils/formatters';
import { useDebouncedValue } from '../../../hooks/useDebouncedValue';

interface RombelsTabProps {
  rombels: Rombel[];
  teachers: TeacherItem[];
  isLoading: boolean;
  onAssignWali: (rombel?: Rombel) => void;
  onRemoveWali: (rombel: Rombel) => void;
}

export const RombelsTab: React.FC<RombelsTabProps> = ({
  rombels,
  teachers,
  isLoading,
  onAssignWali,
  onRemoveWali,
}) => {
  const [rombelSearch, setRombelSearch] = useState('');
  const debouncedRombelSearch = useDebouncedValue(rombelSearch, 200);
  const [rombelTingkatFilter, setRombelTingkatFilter] = useState('all');
  const [rombelWaliFilter, setRombelWaliFilter] = useState<'all' | 'assigned' | 'unassigned'>('all');
  const [rombelPage, setRombelPage] = useState(1);
  const [rombelPageSize, setRombelPageSize] = useState(12);

  const teacherById = useMemo(() => {
    const map = new Map<string, TeacherItem>();
    for (let i = 0; i < teachers.length; i += 1) {
      map.set(teachers[i].id, teachers[i]);
    }
    return map;
  }, [teachers]);

  const isRombelFiltered =
    Boolean(rombelSearch.trim()) ||
    rombelTingkatFilter !== 'all' ||
    rombelWaliFilter !== 'all';

  const handleResetFilters = () => {
    setRombelSearch('');
    setRombelTingkatFilter('all');
    setRombelWaliFilter('all');
    setRombelPage(1);
  };

  const filteredRombels = useMemo(() => {
    const search = debouncedRombelSearch.toLowerCase().trim();
    return rombels.filter((r) => {
      const matchSearch =
        !search ||
        r.name.toLowerCase().includes(search) ||
        (r.wali_kelas?.name && r.wali_kelas.name.toLowerCase().includes(search));

      const matchTingkat =
        rombelTingkatFilter === 'all' || String(r.tingkat) === rombelTingkatFilter;

      const hasWali = Boolean(r.wali_kelas_id || r.wali_kelas);
      const matchWali =
        rombelWaliFilter === 'all' ||
        (rombelWaliFilter === 'assigned' && hasWali) ||
        (rombelWaliFilter === 'unassigned' && !hasWali);

      return matchSearch && matchTingkat && matchWali;
    });
  }, [rombels, debouncedRombelSearch, rombelTingkatFilter, rombelWaliFilter]);

  const rombelTotalPages = useMemo(() => {
    if (rombelPageSize <= 0) return 1;
    return Math.max(1, Math.ceil(filteredRombels.length / rombelPageSize));
  }, [filteredRombels.length, rombelPageSize]);

  const paginatedRombels = useMemo(() => {
    if (rombelPageSize <= 0) return filteredRombels;
    const start = (rombelPage - 1) * rombelPageSize;
    return filteredRombels.slice(start, start + rombelPageSize);
  }, [filteredRombels, rombelPage, rombelPageSize]);

  return (
    <div className="space-y-4">
      {/* Filters Bar */}
      <div className="bg-white p-3.5 rounded-2xl border border-slate-200 shadow-xs flex flex-col md:flex-row items-stretch md:items-center justify-between gap-3">
        <div className="relative flex-1">
          <Search className="w-4 h-4 text-slate-400 absolute left-3.5 top-1/2 -translate-y-1/2 pointer-events-none" />
          <input
            type="text"
            value={rombelSearch}
            onChange={(e) => {
              setRombelSearch(e.target.value);
              setRombelPage(1);
            }}
            placeholder="Cari nama rombongan belajar atau nama wali kelas..."
            className="w-full pl-10 pr-9 py-2 rounded-xl bg-slate-50 border border-slate-200 text-xs sm:text-sm text-slate-900 placeholder:text-slate-400 focus:outline-none focus:ring-2 focus:ring-m3-primary/20 focus:border-m3-primary min-h-[44px]"
          />
          {rombelSearch && (
            <button
              type="button"
              onClick={() => {
                setRombelSearch('');
                setRombelPage(1);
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
            value={rombelTingkatFilter}
            onChange={(e) => {
              setRombelTingkatFilter(e.target.value);
              setRombelPage(1);
            }}
            aria-label="Filter berdasarkan tingkat kelas"
            className="px-3 py-2 rounded-xl bg-slate-50 border border-slate-200 text-xs font-semibold text-slate-700 focus:outline-none focus:border-m3-primary cursor-pointer min-h-[44px]"
          >
            <option value="all">Semua Tingkat</option>
            <option value="10">Kelas 10 (Fase E)</option>
            <option value="11">Kelas 11 (Fase F)</option>
            <option value="12">Kelas 12 (Fase F)</option>
          </select>

          <select
            value={rombelWaliFilter}
            onChange={(e) => {
              setRombelWaliFilter(e.target.value as 'all' | 'assigned' | 'unassigned');
              setRombelPage(1);
            }}
            aria-label="Filter berdasarkan status penetapan wali"
            className="px-3 py-2 rounded-xl bg-slate-50 border border-slate-200 text-xs font-semibold text-slate-700 focus:outline-none focus:border-m3-primary cursor-pointer min-h-[44px]"
          >
            <option value="all">Semua Status Wali</option>
            <option value="assigned">Sudah Ada Wali</option>
            <option value="unassigned">Belum Ada Wali</option>
          </select>

          {isRombelFiltered && (
            <button
              type="button"
              onClick={handleResetFilters}
              className="flex items-center gap-1.5 px-3 py-2 rounded-xl border border-rose-200 bg-rose-50 hover:bg-rose-100 text-rose-700 text-xs font-bold transition-colors cursor-pointer min-h-[44px]"
              title="Bersihkan filter rombel"
            >
              <X className="w-4 h-4" />
              <span>Reset Filter</span>
            </button>
          )}
        </div>
      </div>

      {/* Rombels Cards Grid */}
      {isLoading ? (
        <div className="bg-white rounded-2xl border border-slate-200 p-16 text-center text-slate-500 shadow-xs">
          <RefreshCw className="w-8 h-8 animate-spin mx-auto text-m3-primary mb-3" />
          <p className="text-sm font-bold text-slate-700">Memuat daftar rombongan belajar...</p>
          <p className="text-xs text-slate-400 mt-1">Mengambil data kelas dan wali binaan dari server</p>
        </div>
      ) : filteredRombels.length === 0 ? (
        <div className="bg-white rounded-2xl border border-slate-200 p-16 text-center text-slate-500 shadow-xs px-4">
          <div className="w-12 h-12 rounded-full bg-slate-100 text-slate-400 flex items-center justify-center mx-auto mb-3">
            <Layers className="w-6 h-6" />
          </div>
          <p className="text-base font-bold text-slate-800">Rombongan belajar tidak ditemukan</p>
          <p className="text-xs text-slate-500 mt-1 max-w-sm mx-auto">
            Tidak ada rombel yang sesuai dengan kata kunci atau filter tingkat yang Anda pilih.
          </p>
          {isRombelFiltered && (
            <button
              type="button"
              onClick={handleResetFilters}
              className="mt-4 inline-flex items-center gap-2 px-4 py-2 rounded-xl bg-slate-100 hover:bg-slate-200 text-slate-700 text-xs font-bold transition-colors cursor-pointer min-h-[40px]"
            >
              <RefreshCw className="w-4 h-4" />
              <span>Bersihkan Filter</span>
            </button>
          )}
        </div>
      ) : (
        <div className="space-y-4">
          <div className="grid grid-cols-1 sm:grid-cols-2 lg:grid-cols-3 gap-4">
            {paginatedRombels.map((rombel) => {
              const wali = (rombel.wali_kelas_id ? teacherById.get(rombel.wali_kelas_id) : undefined) || rombel.wali_kelas;
              const hasWali = Boolean(wali);

              return (
                <div
                  key={rombel.id}
                  className={`bg-white p-4 sm:p-5 rounded-2xl border transition-all flex flex-col justify-between ${
                    hasWali
                      ? 'border-slate-200/90 shadow-xs hover:border-slate-300'
                      : 'border-amber-200/80 bg-amber-50/20 shadow-xs hover:border-amber-300'
                  }`}
                >
                  <div>
                    {/* Header Card */}
                    <div className="flex items-start justify-between gap-3">
                      <div className="min-w-0">
                        <div className="flex items-center gap-1.5 flex-wrap">
                          <span className="px-2.5 py-0.5 rounded-md text-[10px] font-bold bg-blue-50 text-m3-primary border border-blue-200">
                            Tingkat {rombel.tingkat}
                          </span>
                          {rombel.is_manual_override ? (
                            <span className="px-2 py-0.5 rounded-md text-[9px] font-bold bg-amber-50 text-amber-800 border border-amber-200">
                              Manual
                            </span>
                          ) : (
                            <span className="px-2 py-0.5 rounded-md text-[9px] font-bold bg-blue-50 text-m3-primary border border-blue-200">
                              Dapodik
                            </span>
                          )}
                        </div>
                        <h3 className="text-base sm:text-lg font-extrabold text-slate-900 mt-2 truncate">
                          {rombel.name}
                        </h3>
                        <p className="text-xs text-slate-500 mt-0.5">
                          {rombel.student_count !== undefined
                            ? `${rombel.student_count} Peserta Didik`
                            : 'Jumlah siswa belum tercatat'}
                        </p>
                      </div>

                      <div className="w-10 h-10 rounded-xl bg-blue-50 text-m3-primary flex items-center justify-center font-bold text-sm shrink-0 border border-blue-100">
                        {rombel.tingkat}
                      </div>
                    </div>

                    {/* Wali Kelas Section */}
                    <div className="mt-4 p-3 rounded-xl bg-slate-50 border border-slate-200/70">
                      <div className="flex items-center justify-between mb-2">
                        <p className="text-[10px] font-bold uppercase tracking-wider text-slate-500">
                          Wali Kelas
                        </p>
                        {hasWali && (
                          <button
                            type="button"
                            onClick={() => onRemoveWali(rombel)}
                            className="text-[11px] font-bold text-rose-700 hover:text-rose-900 inline-flex items-center gap-1 cursor-pointer transition-colors"
                            title={`Batalkan penugasan ${wali?.name || 'wali kelas'} untuk ${rombel.name}`}
                          >
                            <UserX className="w-3.5 h-3.5 text-rose-600" />
                            <span>Batalkan</span>
                          </button>
                        )}
                      </div>
                      {hasWali && wali ? (
                        <div className="flex items-center gap-3">
                          <div className="w-8 h-8 rounded-lg bg-blue-100 text-m3-primary flex items-center justify-center font-bold text-xs shrink-0">
                            {getInitials(wali.name)}
                          </div>
                          <div className="min-w-0 flex-1">
                            <p className="font-bold text-xs text-slate-900 truncate">{wali.name}</p>
                            <p className="text-[11px] font-mono text-slate-500 truncate">
                              NIP: {wali.nip_nik || '-'}
                            </p>
                          </div>
                        </div>
                      ) : (
                        <div className="flex items-center gap-2 py-1 text-amber-800 text-xs font-semibold">
                          <AlertCircle className="w-4 h-4 text-amber-600 shrink-0" />
                          <span>Belum ada wali kelas yang ditugaskan</span>
                        </div>
                      )}
                    </div>
                  </div>

                  {/* Card Footer Actions */}
                  <div className="mt-4 pt-3.5 border-t border-slate-100 flex items-center justify-between gap-2">
                    <span className="text-[11px] text-slate-400 font-mono truncate max-w-[100px]" title={rombel.id}>
                      {rombel.id.slice(0, 10)}...
                    </span>
                    <div className="flex items-center gap-1.5">
                      {hasWali && (
                        <button
                          type="button"
                          onClick={() => onRemoveWali(rombel)}
                          className="px-3 py-1.5 rounded-xl text-xs font-bold text-rose-700 bg-rose-50 hover:bg-rose-100 border border-rose-200 transition-colors cursor-pointer min-h-[38px] flex items-center gap-1.5"
                          title={`Batalkan penugasan wali kelas untuk ${rombel.name}`}
                        >
                          <UserX className="w-3.5 h-3.5 text-rose-600" />
                          <span>Hapus</span>
                        </button>
                      )}
                      <button
                        type="button"
                        onClick={() => onAssignWali(rombel)}
                        className={`px-3.5 py-1.5 rounded-xl text-xs font-bold transition-colors cursor-pointer border min-h-[38px] ${
                          hasWali
                            ? 'bg-blue-50 hover:bg-blue-100 text-m3-primary border-blue-200'
                            : 'bg-amber-100 hover:bg-amber-200 text-amber-900 border-amber-300'
                        }`}
                      >
                        {hasWali ? 'Ganti Wali' : 'Tetapkan Wali'}
                      </button>
                    </div>
                  </div>
                </div>
              );
            })}
          </div>

          {/* Rombels Pagination */}
          <div className="bg-white rounded-2xl border border-slate-200 shadow-xs overflow-hidden">
            <PaginationBar
              currentPage={rombelPage}
              totalPages={rombelTotalPages}
              totalItems={filteredRombels.length}
              pageSize={rombelPageSize}
              pageSizeOptions={[12, 24, 48, 0]}
              itemLabel="rombel"
              onPageChange={setRombelPage}
              onPageSizeChange={(size) => {
                setRombelPageSize(size);
                setRombelPage(1);
              }}
            />
          </div>
        </div>
      )}
    </div>
  );
};
