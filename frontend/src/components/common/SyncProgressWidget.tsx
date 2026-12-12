import React, { useEffect, useRef } from 'react';
import { Loader2, CheckCircle2, CloudOff, RefreshCw, AlertCircle, Trash2 } from 'lucide-react';
import { useOfflineSync } from '../../hooks/useOfflineSync';
import { useToast } from '../../context/ToastContext';
import type { OutboxItem } from '../../services/offline';

function formatOutboxActionLabel(action: OutboxItem['action']): string {
  if (action === 'SAVE_GRADES') return 'Nilai Siswa';
  if (action === 'SAVE_ATTENDANCE') return 'Presensi Siswa';
  if (action === 'SAVE_WALI_NOTES') return 'Catatan Wali Kelas';
  return 'Data Offline';
}

export const SyncProgressWidget: React.FC = () => {
  const { isOnline, unsyncedCount, failedItems, isSyncing, syncProgress, triggerSync, discardOutboxItem } = useOfflineSync();
  const { success, error } = useToast();
  const prevSyncingRef = useRef<boolean>(false);

  // Trigger toast notifikasi saat proses sinkronisasi baru saja tuntas
  useEffect(() => {
    if (prevSyncingRef.current && !isSyncing) {
      if (unsyncedCount === 0 && syncProgress?.percentage === 100) {
        success('Sinkronisasi selesai! Seluruh data nilai & presensi telah berhasil tersimpan di server.');
      } else if (unsyncedCount > 0) {
        error(`Sinkronisasi belum tuntas. Masih ada ${unsyncedCount} data yang tersimpan lokal.`);
      }
    }
    prevSyncingRef.current = isSyncing;
  }, [isSyncing, unsyncedCount, syncProgress?.percentage, success, error]);

  // Sembunyikan widget jika online, tidak sedang sync, tidak ada progress, dan tidak ada item gagal
  const hasFailed = failedItems.length > 0;
  const isVisible = isSyncing || syncProgress !== null || hasFailed || (!isOnline && unsyncedCount > 0);
  if (!isVisible) return null;

  const percentage = syncProgress ? Math.min(100, Math.max(0, syncProgress.percentage)) : 0;
  const isComplete = !hasFailed && percentage === 100;

  return (
    <>
      {/* 1. Slim Top Progress Bar (Visual Header) */}
      {(isSyncing || syncProgress !== null) && (
        <div className="fixed top-0 left-0 right-0 z-[9999] h-1 bg-slate-200/50 backdrop-blur-xs overflow-hidden">
          <div
            className={`h-full transition-all duration-300 ease-out ${
              isComplete ? 'bg-emerald-500' : 'bg-[#0059B2]'
            }`}
            style={{ width: `${percentage}%` }}
            role="progressbar"
            aria-valuenow={percentage}
            aria-valuemin={0}
            aria-valuemax={100}
            aria-label="Progres sinkronisasi data"
          />
        </div>
      )}

      {/* 2. Floating Card Widget di Pojok Kanan Bawah */}
      <aside
        aria-live="polite"
        className="fixed bottom-5 right-5 z-[9990] max-w-sm w-full animate-m3-enter"
      >
          <div
            className={`p-4 rounded-2xl shadow-xl border backdrop-blur-md transition-all duration-300 ${
              isComplete
                ? 'bg-emerald-950/95 border-emerald-500/40 text-emerald-50'
                : hasFailed
                ? 'bg-slate-900/95 border-rose-500/40 text-slate-100'
                : !isOnline
                ? 'bg-slate-900/95 border-amber-500/40 text-slate-100'
                : 'bg-slate-900/95 border-blue-500/40 text-slate-100'
            }`}
          >
            {/* Header Status */}
            <div className="flex items-center justify-between gap-3 mb-2">
              <div className="flex items-center gap-2.5">
                {isSyncing && !isComplete ? (
                  <Loader2 className="w-4 h-4 text-blue-400 animate-spin shrink-0" />
                ) : isComplete ? (
                  <CheckCircle2 className="w-4 h-4 text-emerald-400 shrink-0" />
                ) : hasFailed ? (
                  <AlertCircle className="w-4 h-4 text-rose-400 shrink-0" />
                ) : !isOnline ? (
                  <CloudOff className="w-4 h-4 text-amber-400 shrink-0" />
                ) : (
                  <AlertCircle className="w-4 h-4 text-blue-400 shrink-0" />
                )}
                <span className="text-xs font-bold tracking-wide uppercase">
                  {isSyncing && !isComplete
                    ? 'Menyinkronkan Data'
                    : isComplete
                    ? 'Sinkronisasi Selesai'
                    : hasFailed
                    ? 'Antrean Perlu Ditinjau'
                    : 'Mode Offline'}
                </span>
              </div>

            {/* Indikator Angka */}
            {syncProgress && syncProgress.total > 0 && (
              <span className="text-xs font-semibold px-2 py-0.5 rounded-full bg-white/10 text-white/90">
                {syncProgress.current} / {syncProgress.total} ({percentage}%)
              </span>
            )}
            {!isSyncing && !isOnline && unsyncedCount > 0 && (
              <span className="text-xs font-semibold px-2 py-0.5 rounded-full bg-amber-500/20 text-amber-200">
                {unsyncedCount} antrean
              </span>
            )}
          </div>

          {/* Progress Bar Container */}
          {(isSyncing || syncProgress !== null) && (
            <div className="w-full bg-white/15 h-2 rounded-full overflow-hidden mb-2.5">
              <div
                className={`h-full transition-all duration-300 ease-out rounded-full ${
                  isComplete ? 'bg-emerald-400' : 'bg-blue-400'
                }`}
                style={{ width: `${percentage}%` }}
              />
            </div>
          )}

          {/* Subtext Informasi */}
          <div className="text-xs text-slate-300 leading-relaxed mb-3">
            {isSyncing && !isComplete ? (
              <p className="truncate">
                {syncProgress?.currentItemTitle || 'Mengirim perubahan ke server database...'}
              </p>
            ) : isComplete ? (
              <p className="text-emerald-200 font-medium">
                Seluruh draf nilai & presensi telah aman tersimpan di server.
              </p>
            ) : hasFailed ? (
              <div className="space-y-2">
                <p className="text-rose-200">
                  {failedItems.length} antrean gagal dikirim ke server. Periksa pesan atau hapus jika sudah diperbaiki di formulir.
                </p>
                <ul className="space-y-1.5 max-h-36 overflow-y-auto pr-0.5">
                  {failedItems.map((item) => (
                    <li
                      key={item.id}
                      className="flex items-start justify-between gap-2 p-2 rounded-xl bg-white/5 border border-white/10"
                    >
                      <div className="min-w-0">
                        <p className="font-semibold text-slate-100 truncate">
                          {formatOutboxActionLabel(item.action)}
                        </p>
                        <p className="text-[11px] text-rose-200/90 line-clamp-2">
                          {item.lastError || 'Ditolak oleh server.'}
                        </p>
                      </div>
                      <button
                        type="button"
                        onClick={() => void discardOutboxItem(item.id)}
                        className="shrink-0 p-1.5 rounded-lg text-rose-300 hover:text-white hover:bg-rose-500/30 transition-colors cursor-pointer"
                        aria-label={`Hapus antrean gagal ${formatOutboxActionLabel(item.action)}`}
                        title="Hapus antrean gagal"
                      >
                        <Trash2 className="w-3.5 h-3.5" />
                      </button>
                    </li>
                  ))}
                </ul>
              </div>
            ) : (
              <p>
                Perangkat sedang offline. Nilai dan presensi tersimpan aman di memori lokal komputer ini dan akan otomatis dikirim saat internet pulih.
              </p>
            )}
          </div>

          {/* Aksi Manual jika Online & Ada Antrean yang bisa dicoba ulang */}
          {!isSyncing && isOnline && unsyncedCount > failedItems.filter((i) => i.permanentFailure).length && (
            <button
              type="button"
              onClick={() => void triggerSync()}
              className="w-full py-1.5 px-3 text-xs font-semibold bg-blue-600 hover:bg-blue-700 text-white rounded-xl flex items-center justify-center gap-1.5 transition-colors cursor-pointer"
            >
              <RefreshCw className="w-3.5 h-3.5" />
              Sinkronkan Sekarang ({unsyncedCount - failedItems.filter((i) => i.permanentFailure).length} Data)
            </button>
          )}
        </div>
      </aside>
    </>
  );
};
