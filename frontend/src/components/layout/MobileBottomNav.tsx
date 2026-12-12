import React from 'react';
import { NavLink } from 'react-router-dom';
import {
  LayoutDashboard,
  Award,
  FileSpreadsheet,
  Users,
  Printer,
  Menu,
} from 'lucide-react';
import { useAuth } from '../../context/AuthContext';

interface MobileBottomNavProps {
  onOpenMenu?: () => void;
}

export const MobileBottomNav: React.FC<MobileBottomNavProps> = ({ onOpenMenu }) => {
  const { user } = useAuth();
  const isWaliKelas = Boolean(
    user?.wali_kelas_rombel ||
    (user?.wali_kelas_rombels && user.wali_kelas_rombels.length > 0)
  );
  const isAdmin = user?.role === 'admin';

  const items = [
    { to: '/', label: 'Beranda', icon: LayoutDashboard, show: true },
    { to: '/grades/input', label: 'Nilai', icon: Award, show: true },
    { to: '/grades/recap', label: 'Rekap', icon: FileSpreadsheet, show: isAdmin || isWaliKelas },
    { to: '/students', label: 'Siswa', icon: Users, show: !isWaliKelas || isAdmin },
    { to: '/reports', label: 'Rapor', icon: Printer, show: isAdmin || isWaliKelas },
  ];

  return (
    <nav
      aria-label="Navigasi Utama Mobile"
      className="md:hidden fixed bottom-0 left-0 right-0 z-50 bg-white/95 backdrop-blur-lg border-t border-slate-200/80 px-2 py-1.5 shadow-lg shadow-slate-900/10 flex items-center justify-around select-none"
    >
      {items
        .filter((item) => item.show)
        .slice(0, 4)
        .map((item) => {
          const Icon = item.icon;
          return (
            <NavLink
              key={item.to}
              to={item.to}
              end={item.to === '/'}
              className={({ isActive }) =>
                `flex flex-col items-center justify-center py-1 px-2 rounded-xl transition-all duration-150 min-w-[50px] ${
                  isActive
                    ? 'text-indigo-600 font-bold scale-105'
                    : 'text-slate-500 hover:text-slate-800 font-medium'
                }`
              }
            >
              {({ isActive }) => (
                <>
                  <div
                    className={`p-1.5 rounded-xl transition-colors ${
                      isActive ? 'bg-indigo-50 text-indigo-700' : 'text-slate-500'
                    }`}
                  >
                    <Icon className="w-5 h-5 shrink-0" />
                  </div>
                  <span className="text-[10px] tracking-tight mt-0.5 leading-none">
                    {item.label}
                  </span>
                  {isActive && (
                    <span className="w-1 h-1 rounded-full bg-indigo-600 mt-0.5"></span>
                  )}
                </>
              )}
            </NavLink>
          );
        })}

      {/* Menu item that opens the drawer */}
      {onOpenMenu && (
        <button
          type="button"
          onClick={onOpenMenu}
          className="flex flex-col items-center justify-center py-1 px-2 rounded-xl text-slate-500 hover:text-slate-800 font-medium transition-all min-w-[50px] cursor-pointer"
          aria-label="Buka navigasi selengkapnya"
        >
          <div className="p-1.5 rounded-xl text-slate-500">
            <Menu className="w-5 h-5 shrink-0" />
          </div>
          <span className="text-[10px] tracking-tight mt-0.5 leading-none">
            Menu
          </span>
        </button>
      )}
    </nav>
  );
};
