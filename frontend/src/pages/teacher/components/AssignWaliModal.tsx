import React, { useState } from 'react';
import { UserX } from 'lucide-react';
import { Modal } from '../../../components/Modal';
import { Rombel, TeacherItem } from '../../../types';
import { SearchableRombelSelect } from '../../../components/common/SearchableRombelSelect';
import { SearchableTeacherSelect } from '../../../components/common/SearchableTeacherSelect';

interface AssignWaliModalProps {
  isOpen: boolean;
  activeRombels: Rombel[];
  teachers: TeacherItem[];
  initialRombelId?: string;
  initialGuruId?: string;
  isSubmitting: boolean;
  onClose: () => void;
  onSubmit: (rombelId: string, guruId: string) => Promise<void>;
  onDeleteWali?: (rombel: Rombel) => void;
}

export const AssignWaliModal: React.FC<AssignWaliModalProps> = ({
  isOpen,
  activeRombels,
  teachers,
  initialRombelId = '',
  initialGuruId = '',
  isSubmitting,
  onClose,
  onSubmit,
  onDeleteWali,
}) => {
  const [rombelId, setRombelId] = useState(initialRombelId);
  const [guruId, setGuruId] = useState(initialGuruId);

  const selectedRombel = activeRombels.find((r) => r.id === rombelId);
  const currentWaliTeacher = selectedRombel
    ? teachers.find((t) => t.id === selectedRombel.wali_kelas_id) || selectedRombel.wali_kelas
    : null;
  const hasAssignedWali = Boolean(selectedRombel?.wali_kelas_id || currentWaliTeacher);

  const handleSelectRombel = (id: string) => {
    setRombelId(id);
    const targetRombel = activeRombels.find((r) => r.id === id);
    if (targetRombel && !initialGuruId) {
      setGuruId(targetRombel.wali_kelas_id || '');
    }
  };

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!rombelId) return;
    await onSubmit(rombelId, guruId);
  };

  return (
    <Modal isOpen={isOpen} onClose={onClose} title="Tetapkan / Ganti Wali Kelas">
      <form onSubmit={handleSubmit} className="space-y-4">
        <div>
          <label className="block text-xs font-bold text-slate-700 mb-1">
            Rombongan Belajar (Kelas) <span className="text-rose-500">*</span>
          </label>
          <SearchableRombelSelect
            id="assign-wali-rombel"
            rombels={activeRombels}
            selectedRombelId={rombelId}
            onSelect={handleSelectRombel}
            filterEmpty={false}
            placeholder="Pilih Rombongan Belajar"
          />
        </div>

        {hasAssignedWali && currentWaliTeacher && (
          <div className="p-3 rounded-xl bg-amber-50/80 border border-amber-200 text-xs text-amber-900 flex items-center justify-between gap-2">
            <div className="min-w-0">
              <span className="text-[10px] font-bold uppercase tracking-wider text-amber-700 block">
                Wali Kelas Saat Ini:
              </span>
              <p className="font-bold text-amber-950 truncate mt-0.5">
                {currentWaliTeacher.name}
              </p>
            </div>
            {onDeleteWali && selectedRombel && (
              <button
                type="button"
                onClick={() => onDeleteWali(selectedRombel)}
                className="shrink-0 inline-flex items-center gap-1 px-2.5 py-1 rounded-lg text-xs font-bold text-rose-700 bg-rose-50 hover:bg-rose-100 border border-rose-200 transition-colors cursor-pointer"
                title={`Batalkan penugasan ${currentWaliTeacher.name} sebagai wali kelas ${selectedRombel.name}`}
              >
                <UserX className="w-3.5 h-3.5 text-rose-600" />
                <span>Hapus Wali</span>
              </button>
            )}
          </div>
        )}

        <div>
          <label className="block text-xs font-bold text-slate-700 mb-1">
            Pilih Guru sebagai Wali Kelas
          </label>
          <SearchableTeacherSelect
            id="assign-wali-guru"
            teachers={teachers}
            selectedTeacherId={guruId}
            onSelect={(id) => setGuruId(id)}
            allowClear={true}
            emptyLabel="-- Kosongkan (Tanpa Wali Kelas) --"
            placeholder="Pilih Guru sebagai Wali Kelas"
          />
          <p className="text-[11px] text-slate-500 mt-1.5 leading-relaxed">
            Penetapan wali kelas langsung memperbarui hak akses presensi kehadiran, catatan kepribadian, dan nama yang tercantum pada cetak rapor.
          </p>
        </div>

        <div className="pt-3 border-t border-slate-100 flex items-center justify-end gap-2.5">
          {hasAssignedWali && selectedRombel && onDeleteWali && (
            <button
              type="button"
              disabled={isSubmitting}
              onClick={() => onDeleteWali(selectedRombel)}
              className="mr-auto inline-flex items-center gap-1.5 px-3.5 py-2.5 rounded-xl text-xs font-bold text-rose-700 bg-rose-50 hover:bg-rose-100 border border-rose-200 transition-colors cursor-pointer min-h-[44px] disabled:opacity-50"
              title={`Batalkan penugasan wali kelas untuk ${selectedRombel.name}`}
            >
              <UserX className="w-4 h-4 text-rose-600" />
              <span>Hapus Wali Kelas</span>
            </button>
          )}

          <button
            type="button"
            onClick={onClose}
            className="px-4 py-2.5 rounded-xl text-xs font-bold text-slate-600 hover:bg-slate-100 transition-colors cursor-pointer min-h-[44px]"
          >
            Batal
          </button>
          <button
            type="submit"
            disabled={isSubmitting || !rombelId}
            className="px-5 py-2.5 rounded-xl bg-m3-primary hover:bg-blue-700 text-white text-xs font-bold shadow-xs transition-all cursor-pointer min-h-[44px] disabled:opacity-50"
          >
            {isSubmitting ? 'Menyimpan...' : 'Simpan Wali Kelas'}
          </button>
        </div>
      </form>
    </Modal>
  );
};
