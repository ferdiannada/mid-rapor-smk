import React, { useEffect, useRef } from 'react';
import { Loader2, CheckCircle2, CloudOff, RefreshCw, AlertCircle } from 'lucide-react';
import { useOfflineSync } from '../../hooks/useOfflineSync';
import { useToast } from '../../context/ToastContext';

export const SyncProgressWidget: React.FC = () => {
  const { isOnline, unsyncedCount, isSyncing, syncProgress, triggerSync } = useOfflineSync();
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

  // Sembunyikan widget jika online, tidak sedang sync, dan tidak ada progress yang perlu ditampilkan
  const isVisible = isSyncing || syncProgress !== null || (!isOnline && unsyncedCount > 0);
  if (!isVisible) return null;

  const percentage = syncProgress ? Math.min(100, Math.max(0, syncProgress.percentage)) : 0;
  const isComplete = percentage === 100;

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
            ) : (
              <p>
                Perangkat sedang offline. Nilai dan presensi tersimpan aman di memori lokal komputer ini dan akan otomatis dikirim saat internet pulih.
              </p>
            )}
          </div>

          {/* Aksi Manual jika Offline & Ada Antrean */}
          {!isSyncing && isOnline && unsyncedCount > 0 && (
            <button
              onClick={() => triggerSync()}
              className="w-full py-1.5 px-3 text-xs font-semibold bg-blue-600 hover:bg-blue-700 text-white rounded-xl flex items-center justify-center gap-1.5 transition-colors cursor-pointer"
            >
              <RefreshCw className="w-3.5 h-3.5" />
              Sinkronkan Sekarang ({unsyncedCount} Data)
            </button>
          )}
        </div>
      </aside>
    </>
  );
};
