import React, { useState } from 'react';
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
}) => {
  const [rombelId, setRombelId] = useState(initialRombelId);
  const [guruId, setGuruId] = useState(initialGuruId);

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
            onSelect={(id) => setRombelId(id)}
            filterEmpty={false}
            placeholder="Pilih Rombongan Belajar"
          />
        </div>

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
