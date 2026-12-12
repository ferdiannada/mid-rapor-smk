import React from 'react';
import { CalendarClock, Info } from 'lucide-react';
import { Semester } from '../../types';
import { getSemesterEventMeta, RombelTierLike } from '../../utils/semester';

export type ActiveSemesterBannerContext = 'grade' | 'attendance' | 'ekskul' | 'recap' | 'pkl';

interface ActiveSemesterBannerProps {
  semester?: Semester | null;
  rombel?: RombelTierLike | null;
  context?: ActiveSemesterBannerContext;
  className?: string;
}

const CONTEXT_HELPER: Record<ActiveSemesterBannerContext, string> = {
  grade:
    'Nilai disimpan terpisah untuk setiap periode (STS dan SAS). Jika kolom nilai tampak kosong setelah pergantian periode oleh Admin, data nilai periode sebelumnya tetap tersimpan aman.',
  attendance:
    'Data presensi dan catatan wali kelas disimpan terpisah untuk setiap periode (STS dan SAS). Perubahan periode aktif oleh Admin tidak menghapus data periode sebelumnya.',
  ekskul:
    'Keanggotaan dan penilaian ekstrakurikuler tercatat khusus untuk periode aktif ini dan terpisah dari periode sebelumnya.',
  recap:
    'Matriks rekap nilai menampilkan capaian siswa khusus pada periode asesmen aktif ini.',
  pkl:
    'Penilaian dan dokumen PKL yang ditampilkan mengikuti periode semester aktif yang ditetapkan Admin.',
};

export const ActiveSemesterBanner: React.FC<ActiveSemesterBannerProps> = ({
  semester,
  rombel,
  context = 'grade',
  className = '',
}) => {
  const meta = getSemesterEventMeta(semester, rombel);

  return (
    <div
      role="status"
      className={`p-3.5 sm:p-4 rounded-2xl border flex flex-col sm:flex-row sm:items-center justify-between gap-3 text-xs ${meta.bannerClasses} ${className}`}
    >
      <div className="flex items-start gap-3 min-w-0">
        <div
          className={`w-9 h-9 rounded-xl flex items-center justify-center shrink-0 mt-0.5 sm:mt-0 border ${
            meta.hasSemester
              ? meta.isFinal
                ? 'bg-violet-100 text-violet-800 border-violet-300'
                : 'bg-sky-100 text-sky-800 border-sky-300'
              : 'bg-amber-100 text-amber-800 border-amber-300'
          }`}
        >
          <CalendarClock className="w-4 h-4" />
        </div>
        <div className="min-w-0 space-y-1">
          <div className="flex items-center gap-2 flex-wrap">
            <span
              className={`inline-flex items-center gap-1.5 px-2.5 py-0.5 rounded-full text-[11px] font-bold border ${meta.badgeClasses}`}
            >
              <span>Event Aktif: {meta.eventName}</span>
            </span>
            {meta.hasSemester && (
              <span className="font-bold text-xs">
                {meta.rombelSemesterLabel
                  ? `${meta.rombelSemesterLabel}${rombel?.name ? ` (${rombel.name})` : ''} • TA ${meta.tahunAjaran}`
                  : `TA ${meta.tahunAjaran} • ${meta.tieredMapping}`}
              </span>
            )}
          </div>
          <p className="text-[11px] opacity-90 leading-relaxed flex items-start gap-1.5">
            <Info className="w-3.5 h-3.5 shrink-0 mt-0.5 opacity-80" />
            <span>
              {meta.hasSemester
                ? CONTEXT_HELPER[context]
                : 'Admin belum mengaktifkan periode semester. Hubungi Administrator Kurikulum sebelum mengisi data.'}
            </span>
          </p>
        </div>
      </div>
    </div>
  );
};
