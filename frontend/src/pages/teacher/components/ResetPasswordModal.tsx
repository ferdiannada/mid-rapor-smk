import React, { useState } from 'react';
import { CheckCircle2, Copy, Check } from 'lucide-react';
import { Modal } from '../../../components/Modal';
import { TeacherItem } from '../../../types';

interface ResetPasswordModalProps {
  isOpen: boolean;
  teacher: TeacherItem | null;
  isSubmitting: boolean;
  resetResultPassword: string | null;
  onClose: () => void;
  onSubmit: (useCustom: boolean, customPassword?: string) => Promise<void>;
  onClearResult: () => void;
}

export const ResetPasswordModal: React.FC<ResetPasswordModalProps> = ({
  isOpen,
  teacher,
  isSubmitting,
  resetResultPassword,
  onClose,
  onSubmit,
  onClearResult,
}) => {
  const [useCustom, setUseCustom] = useState(false);
  const [customPassword, setCustomPassword] = useState('');
  const [copiedPassword, setCopiedPassword] = useState(false);

  const handleClose = () => {
    onClearResult();
    setUseCustom(false);
    setCustomPassword('');
    onClose();
  };

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    await onSubmit(useCustom, useCustom ? customPassword : undefined);
  };

  const handleCopy = () => {
    if (!resetResultPassword) return;
    navigator.clipboard.writeText(resetResultPassword);
    setCopiedPassword(true);
    setTimeout(() => setCopiedPassword(false), 2000);
  };

  return (
    <Modal isOpen={isOpen} onClose={handleClose} title="Reset Kata Sandi Akun Guru">
      <div className="space-y-4">
        <p className="text-xs sm:text-sm text-slate-600">
          Anda akan mereset kata sandi akun untuk <strong>{teacher?.name}</strong> (
          <span className="font-mono font-bold text-slate-800">
            {teacher?.nip_nik || teacher?.email || 'Tanpa NIP'}
          </span>
          ).
        </p>

        {!resetResultPassword ? (
          <form onSubmit={handleSubmit} className="space-y-4">
            <div className="space-y-2.5">
              <label className="flex items-start gap-3 p-3.5 rounded-xl border border-slate-200 cursor-pointer hover:bg-slate-50 transition-colors">
                <input
                  type="radio"
                  name="resetType"
                  checked={!useCustom}
                  onChange={() => setUseCustom(false)}
                  className="text-m3-primary focus:ring-m3-primary mt-1"
                />
                <div>
                  <p className="text-xs font-bold text-slate-800">Gunakan NIP / NIK sebagai Sandi Default</p>
                  <p className="text-[11px] text-slate-500 mt-0.5">
                    Sandi akan diatur ulang ke nomor NIP/NIK (atau "guru123" bila NIP belum terdaftar).
                  </p>
                </div>
              </label>

              <label className="flex items-start gap-3 p-3.5 rounded-xl border border-slate-200 cursor-pointer hover:bg-slate-50 transition-colors">
                <input
                  type="radio"
                  name="resetType"
                  checked={useCustom}
                  onChange={() => setUseCustom(true)}
                  className="text-m3-primary focus:ring-m3-primary mt-1"
                />
                <div className="w-full">
                  <p className="text-xs font-bold text-slate-800">Tentukan Kata Sandi Baru</p>
                  <p className="text-[11px] text-slate-500 mt-0.5">
                    Ketikkan kata sandi kustom minimal 6 karakter.
                  </p>
                  {useCustom && (
                    <input
                      type="text"
                      value={customPassword}
                      onChange={(e) => setCustomPassword(e.target.value)}
                      placeholder="Masukkan sandi baru (minimal 6 karakter)"
                      className="mt-2.5 w-full px-3.5 py-2 rounded-xl border border-slate-200 text-xs focus:outline-none focus:ring-2 focus:ring-m3-primary/20 focus:border-m3-primary min-h-[40px]"
                    />
                  )}
                </div>
              </label>
            </div>

            <div className="pt-3 border-t border-slate-100 flex items-center justify-end gap-2.5">
              <button
                type="button"
                onClick={handleClose}
                className="px-4 py-2.5 rounded-xl text-xs font-bold text-slate-600 hover:bg-slate-100 transition-colors cursor-pointer min-h-[44px]"
              >
                Batal
              </button>
              <button
                type="submit"
                disabled={isSubmitting || (useCustom && customPassword.length < 4)}
                className="px-5 py-2.5 rounded-xl bg-amber-600 hover:bg-amber-700 text-white text-xs font-bold shadow-xs transition-all cursor-pointer min-h-[44px] disabled:opacity-50"
              >
                {isSubmitting ? 'Mereset...' : 'Konfirmasi Reset Sandi'}
              </button>
            </div>
          </form>
        ) : (
          <div className="space-y-4">
            <div className="p-4 rounded-xl bg-emerald-50 border border-emerald-200 text-center">
              <CheckCircle2 className="w-8 h-8 text-emerald-600 mx-auto mb-2" />
              <p className="text-xs text-emerald-900 font-bold">Kata sandi berhasil diatur ulang!</p>
              <div className="mt-3 p-3 rounded-xl bg-white border border-emerald-300 flex items-center justify-between gap-2">
                <span className="font-mono text-base font-extrabold text-slate-900 tracking-wider">
                  {resetResultPassword}
                </span>
                <button
                  type="button"
                  onClick={handleCopy}
                  className="inline-flex items-center gap-1.5 px-3 py-1.5 rounded-lg bg-emerald-100 text-emerald-900 text-xs font-bold hover:bg-emerald-200 transition-colors cursor-pointer min-h-[36px]"
                >
                  {copiedPassword ? (
                    <Check className="w-4 h-4 text-emerald-700" />
                  ) : (
                    <Copy className="w-4 h-4 text-emerald-700" />
                  )}
                  <span>{copiedPassword ? 'Tersalin' : 'Salin Sandi'}</span>
                </button>
              </div>
              <p className="text-[11px] text-emerald-800 mt-2.5">
                Berikan kata sandi baru ini kepada guru yang bersangkutan. Guru disarankan untuk memperbarui sandi saat masuk pertama kali.
              </p>
            </div>

            <div className="flex justify-end">
              <button
                type="button"
                onClick={handleClose}
                className="px-5 py-2.5 rounded-xl bg-slate-900 hover:bg-slate-800 text-white text-xs font-bold cursor-pointer min-h-[44px]"
              >
                Selesai
              </button>
            </div>
          </div>
        )}
      </div>
    </Modal>
  );
};
