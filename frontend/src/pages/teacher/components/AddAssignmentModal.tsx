import React, { useState } from 'react';
import { Modal } from '../../../components/Modal';
import { TeacherItem, Subject, Rombel } from '../../../types';
import { SearchableTeacherSelect } from '../../../components/common/SearchableTeacherSelect';
import { SearchableSubjectSelect } from '../../../components/common/SearchableSubjectSelect';
import { SearchableRombelMultiSelect } from '../../../components/common/SearchableRombelMultiSelect';

interface AddAssignmentModalProps {
  isOpen: boolean;
  teachers: TeacherItem[];
  subjects: Subject[];
  activeRombels: Rombel[];
  initialGuruId?: string;
  isSubmitting: boolean;
  onClose: () => void;
  onSubmit: (guruId: string, subjectId: string, rombelIds: string[]) => Promise<void>;
}

export const AddAssignmentModal: React.FC<AddAssignmentModalProps> = ({
  isOpen,
  teachers,
  subjects,
  activeRombels,
  initialGuruId = '',
  isSubmitting,
  onClose,
  onSubmit,
}) => {
  const [guruId, setGuruId] = useState(initialGuruId);
  const [subjectId, setSubjectId] = useState('');
  const [rombelIds, setRombelIds] = useState<string[]>([]);

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!guruId || !subjectId || rombelIds.length === 0) return;
    await onSubmit(guruId, subjectId, rombelIds);
  };

  return (
    <Modal
      isOpen={isOpen}
      onClose={onClose}
      title="Tambah Penugasan Mengajar"
      maxWidth="max-w-xl"
    >
      <form onSubmit={handleSubmit} className="space-y-4">
        <div>
          <label className="block text-xs font-bold text-slate-700 mb-1">
            Guru Pengampu <span className="text-rose-500">*</span>
          </label>
          <SearchableTeacherSelect
            id="assign-teaching-teacher"
            teachers={teachers}
            selectedTeacherId={guruId}
            onSelect={(id) => setGuruId(id)}
            placeholder="Pilih Guru Pengampu"
          />
        </div>

        <div>
          <label className="block text-xs font-bold text-slate-700 mb-1">
            Mata Pelajaran <span className="text-rose-500">*</span>
          </label>
          <SearchableSubjectSelect
            id="assign-teaching-subject"
            subjects={subjects}
            selectedSubjectId={subjectId}
            onSelect={(id) => setSubjectId(id)}
            placeholder="Pilih Mata Pelajaran"
          />
        </div>

        <div>
          <label className="block text-xs font-bold text-slate-700 mb-1">
            Rombongan Belajar (Kelas) <span className="text-rose-500">* (Dapat memilih lebih dari 1 kelas)</span>
          </label>
          <SearchableRombelMultiSelect
            id="assign-teaching-rombel-multi"
            rombels={activeRombels}
            selectedRombelIds={rombelIds}
            onSelectionChange={(ids) => setRombelIds(ids)}
            filterEmpty={false}
            placeholder="Pilih satu atau lebih rombongan belajar..."
          />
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
            disabled={isSubmitting || !guruId || !subjectId || rombelIds.length === 0}
            className="px-5 py-2.5 rounded-xl bg-m3-primary hover:bg-blue-700 text-white text-xs font-bold shadow-xs transition-all cursor-pointer min-h-[44px] disabled:opacity-50"
          >
            {isSubmitting
              ? 'Menyimpan...'
              : rombelIds.length > 1
              ? `Tambahkan ${rombelIds.length} Penugasan`
              : 'Tambahkan Penugasan'}
          </button>
        </div>
      </form>
    </Modal>
  );
};
