import React, { useEffect, useState } from 'react';
import { RefreshCw, X } from 'lucide-react';
import {
  applyPwaUpdate,
  dismissPwaUpdatePrompt,
  subscribePwaUpdate,
} from '../../services/pwa';

export const PwaUpdatePrompt: React.FC = () => {
  const [visible, setVisible] = useState(false);
  const [isUpdating, setIsUpdating] = useState(false);

  useEffect(() => {
    return subscribePwaUpdate((needsRefresh) => {
      setVisible(needsRefresh);
    });
  }, []);

  if (!visible) return null;

  const handleReload = async () => {
    if (isUpdating) return;
    setIsUpdating(true);
    try {
      await applyPwaUpdate();
    } finally {
      setIsUpdating(false);
    }
  };

  return (
    <div
      role="status"
      aria-live="polite"
      className="fixed bottom-20 md:bottom-6 left-4 right-4 sm:left-auto sm:right-6 z-50 max-w-md rounded-2xl bg-m3-inverse-surface text-m3-inverse-on-surface px-4 py-3 shadow-m3-elevation-3 border border-white/10 flex items-center gap-3"
    >
      <RefreshCw
        className={`w-4 h-4 shrink-0 text-m3-primary-container ${
          isUpdating ? 'animate-spin' : ''
        }`}
        aria-hidden="true"
      />
      <p className="text-xs leading-snug flex-1">
        Versi aplikasi terbaru tersedia. Simpan pekerjaan Anda lalu muat ulang halaman.
      </p>
      <button
        type="button"
        onClick={handleReload}
        disabled={isUpdating}
        className="min-h-[44px] px-3.5 py-2 rounded-xl bg-m3-primary-container text-m3-on-primary-container text-xs font-bold hover:brightness-95 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-m3-primary-container cursor-pointer disabled:opacity-60 shrink-0"
      >
        {isUpdating ? 'Memuat...' : 'Muat Ulang'}
      </button>
      <button
        type="button"
        onClick={dismissPwaUpdatePrompt}
        aria-label="Tutup pemberitahuan pembaruan"
        className="min-w-[44px] min-h-[44px] flex items-center justify-center rounded-xl text-m3-inverse-on-surface/80 hover:text-white hover:bg-white/10 focus-visible:outline-2 focus-visible:outline-offset-2 focus-visible:outline-white cursor-pointer shrink-0"
      >
        <X className="w-4 h-4" />
      </button>
    </div>
  );
};
