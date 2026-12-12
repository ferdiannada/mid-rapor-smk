import React, { useState, useEffect, useCallback, useRef } from 'react';
import { Link } from 'react-router-dom';
import {
  Calendar,
  Plus,
  CheckCircle2,
  Trash2,
  Loader2,
  AlertCircle,
  Clock,
  AlertTriangle,
} from 'lucide-react';
import { masterService } from '../services/master.service';
import { api } from '../services/api';
import { useAuth } from '../context/AuthContext';
import { Semester } from '../types';
import { M3Card, M3Button, M3TextField, M3Dialog } from '../components/m3';
import { Skeleton } from '../components/common/Skeleton';
import { GreetingCard, GreetingCardButton } from '../components/common/GreetingCard';
import { getTieredSemesterMapping, getTieredSemesterShort, isFinalSemester } from '../utils/semester';

const getDefaultAcademicYear = (): string => {
  const now = new Date();
  const year = now.getFullYear();
  return now.getMonth() >= 6 ? `${year}/${year + 1}` : `${year - 1}/${year}`;
};

export const SemesterManagement: React.FC = () => {
  const { activeSemester, refreshActiveSemester, syncActiveSemester } = useAuth();
  const [semesters, setSemesters] = useState<Semester[]>([]);
  const [isLoading, setIsLoading] = useState(true);
  const [isActivating, setIsActivating] = useState<string | null>(null);
  const [isDeleting, setIsDeleting] = useState<string | null>(null);
  const semesterMutationLockRef = useRef<boolean>(false);
  const [semesterToDelete, setSemesterToDelete] = useState<Semester | null>(null);
  const [message, setMessage] = useState<{ type: 'success' | 'error'; text: string } | null>(null);

  // Modal create state
  const [showCreateModal, setShowCreateModal] = useState(false);
  const [tahunAjaran, setTahunAjaran] = useState(() => getDefaultAcademicYear());
  const [semesterNum, setSemesterNum] = useState(1);
  const [jenisRapor, setJenisRapor] = useState('mid');
  const [isActive, setIsActive] = useState(false);
  const [isSubmitting, setIsSubmitting] = useState(false);

  const loadSemesters = useCallback(async () => {
    setIsLoading(true);
    try {
      const res = await masterService.getSemesters();
      setSemesters(res.semesters || []);
    } catch (err: any) {
      console.error(err);
      setMessage({ type: 'error', text: 'Gagal memuat daftar semester.' });
    } finally {
      setIsLoading(false);
    }
  }, []);

  useEffect(() => {
    loadSemesters();
  }, [loadSemesters]);

  const handleActivate = async (id: string) => {
    if (semesterMutationLockRef.current || isActivating !== null || isDeleting !== null) return;
    semesterMutationLockRef.current = true;
    setIsActivating(id);
    setMessage(null);
    try {
      const res = await masterService.activateSemester(id);
      api.clearCache();
      if (res.semester) {
        syncActiveSemester(res.semester);
      } else {
        await refreshActiveSemester();
      }
      setMessage({ type: 'success', text: res.message });
      await loadSemesters();
    } catch (err: any) {
      setMessage({ type: 'error', text: err.message || 'Gagal mengaktifkan semester' });
    } finally {
      semesterMutationLockRef.current = false;
      setIsActivating(null);
    }
  };

  const confirmDelete = async () => {
    if (!semesterToDelete || semesterMutationLockRef.current || isActivating !== null || isDeleting !== null) return;
    semesterMutationLockRef.current = true;
    setIsDeleting(semesterToDelete.id);
    setMessage(null);
    try {
      const res = await masterService.deleteSemester(semesterToDelete.id);
      setMessage({ type: 'success', text: res.message });
      setSemesterToDelete(null);
      await loadSemesters();
    } catch (err: any) {
      setMessage({ type: 'error', text: err.message || 'Gagal menghapus semester' });
    } finally {
      semesterMutationLockRef.current = false;
      setIsDeleting(null);
    }
  };

  const handleCreate = async (e: React.FormEvent) => {
    e.preventDefault();
    setIsSubmitting(true);
    try {
      const res = await masterService.createSemester({
        tahun_ajaran: tahunAjaran.trim(),
        semester: Number(semesterNum),
        jenis_rapor: jenisRapor,
        is_active: isActive,
      });
      if (isActive) {
        api.clearCache();
        if (res.semester) {
          syncActiveSemester(res.semester);
        } else {
          await refreshActiveSemester();
        }
      }
      setShowCreateModal(false);
      setMessage({ type: 'success', text: res.message });
      await loadSemesters();
    } catch (err: any) {
      setMessage({ type: 'error', text: err.message || 'Gagal membuat semester' });
    } finally {
      setIsSubmitting(false);
    }
  };

  return (
    <div className="space-y-6">
      <GreetingCard
        badge="Kalender Akademik"
        title="Manajemen Semester & Tahun Ajaran"
        description="Tentukan periode dan jenis asesmen aktif (Tengah Semester / STS atau Akhir Semester / SAS) yang menjadi rujukan seluruh akun guru dan pencetakan rapor."
        actions={
          <GreetingCardButton
            variant="primary"
            icon={<Plus className="w-4 h-4" />}
            onClick={() => {
              if (activeSemester?.tahun_ajaran) {
                setTahunAjaran(activeSemester.tahun_ajaran);
              }
              setShowCreateModal(true);
            }}
          >
            Tambah Semester
          </GreetingCardButton>
        }
      />

      <div className="p-3.5 sm:p-4 rounded-2xl bg-m3-surface-container border border-m3-outline-variant/40 text-xs text-m3-on-surface-variant flex items-start gap-2.5">
        <AlertCircle className="w-4 h-4 text-m3-primary shrink-0 mt-0.5" />
        <div className="space-y-1 leading-relaxed">
          <p>
            Admin cukup membuat periode <strong className="text-m3-on-surface">Ganjil</strong> atau <strong className="text-m3-on-surface">Genap</strong> per Tahun Ajaran. Pada cetak rapor dan halaman guru, nomor semester otomatis berjenjang mengikuti tingkat kelas: <strong className="text-m3-on-surface">Ganjil (X: Sem. 1, XI: Sem. 3, XII: Sem. 5)</strong> dan <strong className="text-m3-on-surface">Genap (X: Sem. 2, XI: Sem. 4, XII: Sem. 6)</strong>.{' '}
            <Link to="/settings/school" className="text-m3-primary font-bold hover:underline">
              Atur format penomoran rapor
            </Link>
          </p>
          <p>
            Setiap periode (<strong className="text-m3-on-surface">Tengah Semester / STS</strong> dan <strong className="text-m3-on-surface">Akhir Semester / SAS</strong>) menyimpan nilai secara terpisah. Mengaktifkan periode baru otomatis memperbarui banner info pada seluruh akun guru tanpa menghapus data periode sebelumnya.
          </p>
        </div>
      </div>

      {message && (
        <div
          role="alert"
          className={`p-4 rounded-2xl text-xs font-semibold flex items-center justify-between gap-3 animate-in fade-in ${
            message.type === 'success'
              ? 'bg-m3-secondary-container text-m3-on-secondary-container'
              : 'bg-m3-error-container text-m3-on-error-container'
          }`}
        >
          <div className="flex items-center gap-2.5 min-w-0">
            {message.type === 'success' ? (
              <CheckCircle2 className="w-4 h-4 shrink-0" />
            ) : (
              <AlertCircle className="w-4 h-4 shrink-0" />
            )}
            <span className="truncate">{message.text}</span>
          </div>
          <button
            type="button"
            onClick={() => setMessage(null)}
            className="text-xs font-bold hover:underline shrink-0 ml-2 cursor-pointer"
          >
            Tutup
          </button>
        </div>
      )}

      {/* Semesters Table */}
      <M3Card variant="outlined" className="overflow-hidden">
        <div className="p-4 sm:p-5 border-b border-m3-outline-variant/20 flex items-center justify-between bg-m3-surface">
          <div className="flex items-center gap-2">
            <Clock className="w-5 h-5 text-m3-primary" />
            <h2 className="text-sm font-bold text-m3-on-surface">Daftar Periode Semester</h2>
          </div>
          <span className="text-xs text-m3-on-surface-variant font-medium">
            Total {semesters.length} periode
          </span>
        </div>

        {isLoading ? (
          <div className="p-8 space-y-3">
            <Skeleton className="h-10 w-full rounded-xl" />
            <Skeleton className="h-10 w-full rounded-xl" />
            <Skeleton className="h-10 w-full rounded-xl" />
          </div>
        ) : semesters.length === 0 ? (
          <div className="p-12 text-center text-m3-on-surface-variant space-y-3">
            <Calendar className="w-12 h-12 mx-auto text-m3-outline" />
            <p className="text-sm font-semibold text-m3-on-surface">Belum ada periode semester dibuat</p>
            <p className="text-xs max-w-sm mx-auto">
              Silakan klik tombol Tambah Semester di atas untuk membuat semester aktif.
            </p>
          </div>
        ) : (
          <div className="overflow-x-auto">
            <table className="w-full text-xs min-w-[580px]">
              <thead>
                <tr className="border-b border-m3-outline-variant/20 bg-m3-surface-container text-m3-on-surface-variant text-left">
                  <th className="py-3 px-5 font-bold">Tahun Ajaran</th>
                  <th className="py-3 px-5 font-bold">Semester</th>
                  <th className="py-3 px-5 font-bold">Jenis Rapor</th>
                  <th className="py-3 px-5 font-bold">Status</th>
                  <th className="py-3 px-5 font-bold text-right">Aksi</th>
                </tr>
              </thead>
              <tbody className="divide-y divide-m3-outline-variant/10 text-m3-on-surface">
                {semesters.map((s) => (
                  <tr key={s.id} className="hover:bg-m3-surface-container/40 transition-colors">
                    <td className="py-3.5 px-5 font-bold font-mono text-sm">{s.tahun_ajaran}</td>
                    <td className="py-3.5 px-5">
                      <span className="font-bold block text-m3-on-surface">
                        {getTieredSemesterShort(s.semester)}
                      </span>
                      <span className="text-[11px] text-m3-on-surface-variant font-medium">
                        {getTieredSemesterMapping(s.semester)}
                      </span>
                    </td>
                    <td className="py-3.5 px-5">
                      <span
                        className={`text-[11px] font-bold px-2.5 py-0.5 rounded-full border ${
                          isFinalSemester(s)
                            ? 'bg-violet-50 text-violet-900 border-violet-300'
                            : 'bg-sky-50 text-sky-900 border-sky-300'
                        }`}
                      >
                        {isFinalSemester(s) ? 'Akhir Semester (SAS)' : 'Tengah Semester (STS)'}
                      </span>
                    </td>
                    <td className="py-3.5 px-5">
                      {s.is_active ? (
                        <span className="inline-flex items-center gap-1.5 px-3 py-1 rounded-full text-[11px] font-bold bg-emerald-100 text-emerald-800">
                          <CheckCircle2 className="w-3.5 h-3.5 text-emerald-600" />
                          <span>Aktif Digunakan</span>
                        </span>
                      ) : (
                        <span className="text-[11px] text-m3-outline font-medium">Nonaktif</span>
                      )}
                    </td>
                    <td className="py-3.5 px-5 text-right">
                      <div className="flex items-center justify-end gap-2">
                        {!s.is_active && (
                          <M3Button
                            variant="tonal"
                            size="sm"
                            disabled={isActivating !== null || isDeleting !== null}
                            onClick={() => handleActivate(s.id)}
                            icon={isActivating === s.id ? <Loader2 className="w-3 h-3 animate-spin" /> : undefined}
                          >
                            Aktifkan
                          </M3Button>
                        )}
                        {!s.is_active && (
                          <button
                            type="button"
                            onClick={() => setSemesterToDelete(s)}
                            disabled={isActivating !== null || isDeleting !== null}
                            aria-label={`Hapus semester ${s.tahun_ajaran}`}
                            className="p-2 text-m3-error hover:bg-m3-error-container/40 disabled:opacity-40 disabled:cursor-not-allowed rounded-full transition cursor-pointer min-h-[36px] min-w-[36px] flex items-center justify-center"
                          >
                            <Trash2 className="w-4 h-4" />
                          </button>
                        )}
                      </div>
                    </td>
                  </tr>
                ))}
              </tbody>
            </table>
          </div>
        )}
      </M3Card>

      {/* Modal Create Semester */}
      <M3Dialog
        isOpen={showCreateModal}
        onClose={() => setShowCreateModal(false)}
        title="Tambah Periode Semester Baru"
        icon={<Calendar className="w-5 h-5 text-m3-primary" />}
      >
        <form onSubmit={handleCreate} className="space-y-4">
          <M3TextField
            label="Tahun Ajaran"
            value={tahunAjaran}
            onChange={(e) => setTahunAjaran(e.target.value)}
            required
            placeholder="Contoh: 2024/2025"
            helperText="Gunakan format YYYY/YYYY"
          />

          <div className="space-y-1">
            <label className="text-xs font-semibold text-m3-on-surface-variant px-1">
              Pilihan Semester
            </label>
            <div className="grid grid-cols-2 gap-3">
              <button
                type="button"
                onClick={() => setSemesterNum(1)}
                className={`py-2.5 px-3 rounded-xl border text-xs font-bold transition cursor-pointer text-left ${
                  semesterNum === 1
                    ? 'border-m3-primary bg-m3-primary-container text-m3-on-primary-container'
                    : 'border-m3-outline-variant hover:bg-m3-surface-container'
                }`}
              >
                <span className="block">Semester Ganjil</span>
                <span className="text-[10px] font-medium opacity-80 block mt-0.5">
                  X: Sem. 1 • XI: Sem. 3 • XII: Sem. 5
                </span>
              </button>
              <button
                type="button"
                onClick={() => setSemesterNum(2)}
                className={`py-2.5 px-3 rounded-xl border text-xs font-bold transition cursor-pointer text-left ${
                  semesterNum === 2
                    ? 'border-m3-primary bg-m3-primary-container text-m3-on-primary-container'
                    : 'border-m3-outline-variant hover:bg-m3-surface-container'
                }`}
              >
                <span className="block">Semester Genap</span>
                <span className="text-[10px] font-medium opacity-80 block mt-0.5">
                  X: Sem. 2 • XI: Sem. 4 • XII: Sem. 6
                </span>
              </button>
            </div>
          </div>

          <div className="space-y-1">
            <label className="text-xs font-semibold text-m3-on-surface-variant px-1">
              Jenis Asesmen Rapor
            </label>
            <select
              value={jenisRapor}
              onChange={(e) => setJenisRapor(e.target.value)}
              className="w-full bg-m3-surface text-m3-on-surface border border-m3-outline-variant rounded-xl py-2.5 px-3 text-xs outline-none focus:border-2 focus:border-m3-primary"
            >
              <option value="mid">Tengah Semester (STS)</option>
              <option value="final">Akhir Semester (SAS)</option>
            </select>
          </div>

          <div className="pt-2 flex items-center gap-2">
            <input
              type="checkbox"
              id="isActiveCheck"
              checked={isActive}
              onChange={(e) => setIsActive(e.target.checked)}
              className="w-4 h-4 rounded text-m3-primary focus:ring-m3-primary"
            />
            <label htmlFor="isActiveCheck" className="text-xs text-m3-on-surface font-medium cursor-pointer">
              Langsung aktifkan periode ini sebagai rujukan aktif
            </label>
          </div>

          <div className="pt-4 flex justify-end gap-2 border-t border-m3-outline-variant/20">
            <M3Button variant="text" onClick={() => setShowCreateModal(false)}>
              Batal
            </M3Button>
            <M3Button
              type="submit"
              variant="filled"
              disabled={isSubmitting || !tahunAjaran.trim()}
              icon={isSubmitting ? <Loader2 className="w-4 h-4 animate-spin" /> : undefined}
            >
              {isSubmitting ? 'Menyimpan...' : 'Simpan Semester'}
            </M3Button>
          </div>
        </form>
      </M3Dialog>

      {/* Delete Confirmation M3 Dialog */}
      <M3Dialog
        isOpen={Boolean(semesterToDelete)}
        onClose={() => setSemesterToDelete(null)}
        title="Hapus Periode Semester"
        icon={<AlertTriangle className="w-5 h-5 text-m3-error" />}
        actions={
          <>
            <M3Button variant="text" onClick={() => setSemesterToDelete(null)}>
              Batal
            </M3Button>
            <M3Button
              variant="danger"
              disabled={isActivating !== null || isDeleting !== null}
              onClick={confirmDelete}
              icon={isDeleting ? <Loader2 className="w-4 h-4 animate-spin" /> : undefined}
            >
              {isDeleting ? 'Menghapus...' : 'Ya, Hapus'}
            </M3Button>
          </>
        }
      >
        <p className="text-xs sm:text-sm text-m3-on-surface-variant leading-relaxed">
          Apakah Anda yakin ingin menghapus semester{' '}
          <strong className="text-m3-on-surface">{semesterToDelete?.tahun_ajaran} (Semester {semesterToDelete?.semester})</strong>?
          Tindakan ini tidak dapat dibatalkan.
        </p>
      </M3Dialog>
    </div>
  );
};
