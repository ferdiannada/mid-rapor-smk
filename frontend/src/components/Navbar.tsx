import React, { useState, useEffect } from 'react';
import { Menu, Wifi, WifiOff, RefreshCw } from 'lucide-react';
import { useAuth } from '../context/AuthContext';
import { useOfflineSync } from '../hooks/useOfflineSync';
import { ProfileDropdown } from './layout/ProfileDropdown';
import { getSemesterEventMeta } from '../utils/semester';

interface NavbarProps {
  isScrolled?: boolean;
  onOpenMobileMenu?: () => void;
}

const getTodayFormattedDate = (): string => {
  return new Date().toLocaleDateString('id-ID', {
    weekday: 'long',
    year: 'numeric',
    month: 'long',
    day: 'numeric',
  });
};

export const Navbar: React.FC<NavbarProps> = ({ isScrolled = false, onOpenMobileMenu }) => {
  const { user, activeSemester, logout } = useAuth();
  const { isOnline, unsyncedCount, isSyncing, triggerSync } = useOfflineSync();
  const [formattedDate, setFormattedDate] = useState('');
  const semMeta = getSemesterEventMeta(activeSemester);

  useEffect(() => {
    setFormattedDate(getTodayFormattedDate());
  }, []);

  return (
    <div
      className={`absolute top-0 left-0 right-0 z-[60] flex justify-center pointer-events-none transition-all duration-300 ease-out ${
        isScrolled ? 'pt-3 px-3 sm:px-6' : 'pt-0 px-0'
      }`}
    >
      <header
        className={`pointer-events-auto flex items-center justify-between text-m3-on-surface transition-all duration-300 ease-out ${
          isScrolled
            ? 'h-14 w-full px-4 sm:px-6 py-2 rounded-full bg-m3-surface/95 backdrop-blur-md shadow-md border border-m3-outline-variant/30'
            : 'h-16 w-full px-4 lg:px-8 py-3 bg-m3-surface shadow-none border-b border-m3-outline-variant/20 rounded-none'
        }`}
      >
        {/* Left: Mobile hamburger button & Greeting */}
        <div className="flex items-center gap-2.5 sm:gap-3 min-w-0">
          {onOpenMobileMenu && (
            <button
              type="button"
              onClick={onOpenMobileMenu}
              className="md:hidden flex items-center justify-center p-2 rounded-full text-m3-on-surface-variant hover:text-m3-on-surface hover:bg-m3-surface-container-high min-h-[40px] min-w-[40px] transition-colors cursor-pointer shrink-0"
              aria-label="Buka menu navigasi"
            >
              <Menu className="w-5 h-5 text-m3-on-surface" />
            </button>
          )}

          <div className={`min-w-0 transition-all duration-300 ${isScrolled ? 'hidden md:flex flex-col' : 'flex flex-col'}`}>
            <span className="text-sm font-bold text-m3-on-surface tracking-tight truncate max-w-[140px] sm:max-w-none">
              Halo, <span className="text-m3-primary">{user?.name?.split(' ')[0] || 'Pengguna'}</span> 👋
            </span>
            <span className="text-[10px] text-m3-on-surface-variant font-medium hidden sm:inline">
              {formattedDate}
            </span>
          </div>
        </div>

        {/* Right: Active Event Pill, Connection Status & Profile */}
        <div className="flex items-center gap-2 sm:gap-2.5 shrink-0">
          {/* Global Active Assessment Event Pill */}
          <div
            title={`Event Aktif: ${semMeta.fullLabel}${semMeta.hasSemester ? ` (${semMeta.tieredMapping})` : ''}`}
            aria-label={`Event Aktif: ${semMeta.fullLabel}`}
            className={`inline-flex items-center gap-1.5 px-2.5 sm:px-3 py-1 rounded-full text-[11px] sm:text-xs font-bold border ${semMeta.pillClasses}`}
          >
            <span className={`w-2 h-2 rounded-full shrink-0 ${semMeta.dotClasses}`} />
            {semMeta.hasSemester ? (
              <>
                <span className="sm:hidden">{semMeta.shortCode}</span>
                <span className="hidden sm:inline xl:hidden">
                  {semMeta.shortCode} • {semMeta.periodShort}
                </span>
                <span className="hidden xl:inline">
                  {semMeta.eventName} • {semMeta.periodShort}
                </span>
              </>
            ) : (
              <span>Belum Ada Periode</span>
            )}
          </div>

          {/* Global Connection & Outbox Sync Status */}
          {!isOnline ? (
            <div className="flex items-center gap-1.5 px-2.5 py-1 rounded-full text-xs font-semibold bg-amber-500/15 text-amber-800 dark:text-amber-300 border border-amber-500/30">
              <WifiOff className="w-3.5 h-3.5" />
              <span className="hidden sm:inline">Offline</span>
              {unsyncedCount > 0 && (
                <span className="px-1.5 py-0.2 text-[10px] bg-amber-600/20 rounded-full font-bold">
                  {unsyncedCount}
                </span>
              )}
            </div>
          ) : isSyncing ? (
            <div className="flex items-center gap-1.5 px-2.5 py-1 rounded-full text-xs font-semibold bg-blue-500/15 text-blue-800 dark:text-blue-300 border border-blue-500/30">
              <RefreshCw className="w-3.5 h-3.5 animate-spin text-blue-600 dark:text-blue-400" />
              <span className="hidden sm:inline">Menyinkronkan...</span>
            </div>
          ) : unsyncedCount > 0 ? (
            <button
              type="button"
              onClick={() => triggerSync()}
              title="Klik untuk menyinkronkan data offline ke server"
              className="flex items-center gap-1.5 px-2.5 py-1 rounded-full text-xs font-semibold bg-blue-500/15 text-blue-800 dark:text-blue-300 border border-blue-500/30 hover:bg-blue-500/25 transition cursor-pointer"
            >
              <RefreshCw className="w-3.5 h-3.5" />
              <span>{unsyncedCount} Antrean</span>
            </button>
          ) : (
            <div className="hidden lg:flex items-center gap-1.5 px-2.5 py-1 rounded-full text-xs font-medium text-emerald-800 dark:text-emerald-300 bg-emerald-500/10 border border-emerald-500/20">
              <Wifi className="w-3.5 h-3.5 text-emerald-600 dark:text-emerald-400" />
              <span>Terhubung</span>
            </div>
          )}

          <ProfileDropdown user={user} logout={logout} />
        </div>
      </header>
    </div>
  );
};
