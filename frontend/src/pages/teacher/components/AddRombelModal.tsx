import React, { useState } from 'react';
import { Modal } from '../../../components/Modal';
import { TeacherItem } from '../../../types';

interface AddRombelModalProps {
  isOpen: boolean;
  teachers: TeacherItem[];
  isSubmitting: boolean;
  onClose: () => void;
  onSubmit: (name: string, tingkat: number, waliId?: string) => Promise<void>;
}

export const AddRombelModal: React.FC<AddRombelModalProps> = ({
  isOpen,
  teachers,
  isSubmitting,
  onClose,
  onSubmit,
}) => {
  const [name, setName] = useState('');
  const [tingkat, setTingkat] = useState<number>(10);
  const [waliId, setWaliId] = useState('');

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!name.trim()) return;
    await onSubmit(name.trim(), tingkat, waliId || undefined);
  };

  return (
    <Modal isOpen={isOpen} onClose={onClose} title="Tambah Rombongan Belajar Baru">
      <form onSubmit={handleSubmit} className="space-y-4">
        <div>
          <label className="block text-xs font-bold text-slate-700 mb-1">
            Nama Rombel / Kelas <span className="text-rose-500">*</span>
          </label>
          <input
            type="text"
            required
            value={name}
            onChange={(e) => setName(e.target.value)}
            placeholder="Contoh: XI TKJ 2 atau XII RPL 3"
            className="w-full px-3.5 py-2.5 rounded-xl border border-slate-200 text-xs sm:text-sm focus:outline-none focus:ring-2 focus:ring-m3-primary/20 focus:border-m3-primary min-h-[44px]"
          />
        </div>

        <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
          <div>
            <label className="block text-xs font-bold text-slate-700 mb-1">
              Tingkat Kelas <span className="text-rose-500">*</span>
            </label>
            <select
              value={tingkat}
              onChange={(e) => setTingkat(Number(e.target.value))}
              className="w-full px-3.5 py-2.5 rounded-xl border border-slate-200 text-xs sm:text-sm font-semibold focus:outline-none focus:ring-2 focus:ring-m3-primary/20 focus:border-m3-primary min-h-[44px]"
            >
              <option value={10}>Tingkat 10 (Fase E)</option>
              <option value={11}>Tingkat 11 (Fase F)</option>
              <option value={12}>Tingkat 12 (Fase F)</option>
            </select>
          </div>

          <div>
            <label className="block text-xs font-bold text-slate-700 mb-1">
              Wali Kelas (Opsional)
            </label>
            <select
              value={waliId}
              onChange={(e) => setWaliId(e.target.value)}
              className="w-full px-3.5 py-2.5 rounded-xl border border-slate-200 text-xs sm:text-sm font-semibold focus:outline-none focus:ring-2 focus:ring-m3-primary/20 focus:border-m3-primary min-h-[44px]"
            >
              <option value="">-- Tetapkan Nanti --</option>
              {teachers
                .filter((t) => t.is_active !== false)
                .map((t) => (
                  <option key={t.id} value={t.id}>
                    {t.name}
                  </option>
                ))}
            </select>
          </div>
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
            disabled={isSubmitting || !name.trim()}
            className="px-5 py-2.5 rounded-xl bg-m3-primary hover:bg-blue-700 text-white text-xs font-bold shadow-xs transition-all cursor-pointer min-h-[44px] disabled:opacity-50"
          >
            {isSubmitting ? 'Membuat...' : 'Buat Rombel'}
          </button>
        </div>
      </form>
    </Modal>
  );
};
