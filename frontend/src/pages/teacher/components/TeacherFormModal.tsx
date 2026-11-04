import React, { useState } from 'react';
import { Info } from 'lucide-react';
import { Modal } from '../../../components/Modal';
import { TeacherItem } from '../../../types';

export interface TeacherFormData {
  name: string;
  nip_nik?: string;
  email?: string;
  phone?: string;
  role: 'guru' | 'admin';
  password?: string;
  is_active?: boolean;
}

interface TeacherFormModalProps {
  isOpen: boolean;
  mode: 'add' | 'edit';
  teacher?: TeacherItem | null;
  isSubmitting: boolean;
  onClose: () => void;
  onSubmit: (data: TeacherFormData) => Promise<void>;
}

export const TeacherFormModal: React.FC<TeacherFormModalProps> = ({
  isOpen,
  mode,
  teacher,
  isSubmitting,
  onClose,
  onSubmit,
}) => {
  const [name, setName] = useState(mode === 'edit' && teacher ? teacher.name || '' : '');
  const [nipNik, setNipNik] = useState(mode === 'edit' && teacher ? teacher.nip_nik || '' : '');
  const [email, setEmail] = useState(mode === 'edit' && teacher ? teacher.email || '' : '');
  const [phone, setPhone] = useState(mode === 'edit' && teacher ? teacher.phone || '' : '');
  const [role, setRole] = useState<'guru' | 'admin'>(
    mode === 'edit' && teacher ? (teacher.role as 'guru' | 'admin') || 'guru' : 'guru'
  );
  const [password, setPassword] = useState('');
  const [isActive, setIsActive] = useState(
    mode === 'edit' && teacher ? teacher.is_active !== false : true
  );

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!name.trim()) return;

    await onSubmit({
      name: name.trim(),
      nip_nik: nipNik.trim() || undefined,
      email: email.trim() || undefined,
      phone: phone.trim() || undefined,
      role,
      password: password.trim() || undefined,
      is_active: isActive,
    });
  };

  const title = mode === 'add' ? 'Tambah Guru / PTK Manual' : 'Edit Profil Guru & Hak Akses';

  return (
    <Modal isOpen={isOpen} onClose={onClose} title={title}>
      <form onSubmit={handleSubmit} className="space-y-4">
        {mode === 'add' && (
          <div className="p-3.5 rounded-xl bg-blue-50/70 border border-blue-200 text-xs text-blue-950 flex items-start gap-2.5">
            <Info className="w-4 h-4 text-m3-primary shrink-0 mt-0.5" />
            <p className="leading-relaxed">
              Guru yang ditambahkan secara mandiri akan diproteksi dengan flag <strong>Manual Override</strong> agar tidak tertimpa saat sinkronisasi Dapodik dilakukan kembali.
            </p>
          </div>
        )}

        <div>
          <label className="block text-xs font-bold text-slate-700 mb-1">
            Nama Lengkap & Gelar <span className="text-rose-500">*</span>
          </label>
          <input
            type="text"
            required
            value={name}
            onChange={(e) => setName(e.target.value)}
            placeholder="Contoh: Dra. Hj. Siti Aminah, M.Pd"
            className="w-full px-3.5 py-2.5 rounded-xl border border-slate-200 text-xs sm:text-sm focus:outline-none focus:ring-2 focus:ring-m3-primary/20 focus:border-m3-primary min-h-[44px]"
          />
        </div>

        <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
          <div>
            <label className="block text-xs font-bold text-slate-700 mb-1">
              NIP / NIK {mode === 'add' ? '(Opsional)' : ''}
            </label>
            <input
              type="text"
              value={nipNik}
              onChange={(e) => setNipNik(e.target.value)}
              placeholder="198001012005011001"
              className="w-full px-3.5 py-2.5 rounded-xl border border-slate-200 text-xs sm:text-sm font-mono focus:outline-none focus:ring-2 focus:ring-m3-primary/20 focus:border-m3-primary min-h-[44px]"
            />
          </div>

          <div>
            <label className="block text-xs font-bold text-slate-700 mb-1">
              Hak Akses Sistem
            </label>
            <select
              value={role}
              onChange={(e) => setRole(e.target.value as 'guru' | 'admin')}
              className="w-full px-3.5 py-2.5 rounded-xl border border-slate-200 text-xs sm:text-sm font-semibold focus:outline-none focus:ring-2 focus:ring-m3-primary/20 focus:border-m3-primary min-h-[44px]"
            >
              <option value="guru">Guru Mata Pelajaran</option>
              <option value="admin">Administrator Sekolah</option>
            </select>
          </div>
        </div>

        <div className="grid grid-cols-1 sm:grid-cols-2 gap-3">
          <div>
            <label className="block text-xs font-bold text-slate-700 mb-1">Alamat Email</label>
            <input
              type="email"
              value={email}
              onChange={(e) => setEmail(e.target.value)}
              placeholder="nama.guru@smk.sch.id"
              className="w-full px-3.5 py-2.5 rounded-xl border border-slate-200 text-xs sm:text-sm focus:outline-none focus:ring-2 focus:ring-m3-primary/20 focus:border-m3-primary min-h-[44px]"
            />
          </div>

          <div>
            <label className="block text-xs font-bold text-slate-700 mb-1">Nomor WhatsApp / HP</label>
            <input
              type="text"
              value={phone}
              onChange={(e) => setPhone(e.target.value)}
              placeholder="08123456789"
              className="w-full px-3.5 py-2.5 rounded-xl border border-slate-200 text-xs sm:text-sm focus:outline-none focus:ring-2 focus:ring-m3-primary/20 focus:border-m3-primary min-h-[44px]"
            />
          </div>
        </div>

        {mode === 'add' ? (
          <div>
            <label className="block text-xs font-bold text-slate-700 mb-1">
              Kata Sandi Awal (Opsional)
            </label>
            <input
              type="password"
              value={password}
              onChange={(e) => setPassword(e.target.value)}
              placeholder="Kosongkan jika ingin default ke NIP atau guru123"
              className="w-full px-3.5 py-2.5 rounded-xl border border-slate-200 text-xs sm:text-sm focus:outline-none focus:ring-2 focus:ring-m3-primary/20 focus:border-m3-primary min-h-[44px]"
            />
            <p className="text-[11px] text-slate-500 mt-1">
              Bila dikosongkan, sandi otomatis diatur ke nomor NIP/NIK atau "guru123" (guru wajib mengganti saat login perdana).
            </p>
          </div>
        ) : (
          <div className="p-3.5 rounded-xl bg-slate-50 border border-slate-200 flex items-center justify-between gap-3">
            <div>
              <p className="text-xs font-bold text-slate-800">Status Akun Aktif</p>
              <p className="text-[11px] text-slate-500 mt-0.5">
                Jika dinonaktifkan, akun guru tidak dapat masuk ke sistem, tetapi seluruh riwayat penilaian lampau tetap tersimpan utuh.
              </p>
            </div>
            <label className="relative inline-flex items-center cursor-pointer shrink-0">
              <input
                type="checkbox"
                checked={isActive}
                onChange={(e) => setIsActive(e.target.checked)}
                className="sr-only peer"
                aria-label="Toggle status aktif guru"
              />
              <div className="w-11 h-6 bg-slate-200 peer-focus:outline-none rounded-full peer peer-checked:after:translate-x-full peer-checked:after:border-white after:content-[''] after:absolute after:top-[2px] after:left-[2px] after:bg-white after:border-slate-300 after:border after:rounded-full after:h-5 after:w-5 after:transition-all peer-checked:bg-m3-primary"></div>
            </label>
          </div>
        )}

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
            disabled={isSubmitting}
            className="px-5 py-2.5 rounded-xl bg-m3-primary hover:bg-blue-700 text-white text-xs font-bold shadow-xs transition-all cursor-pointer min-h-[44px] disabled:opacity-50"
          >
            {isSubmitting ? 'Menyimpan...' : mode === 'add' ? 'Simpan Guru Baru' : 'Perbarui Data'}
          </button>
        </div>
      </form>
    </Modal>
  );
};
