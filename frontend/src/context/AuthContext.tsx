import React, { createContext, useContext, useState, useEffect, useCallback, useRef, ReactNode } from 'react';
import { Semester, User } from '../types';
import { authService } from '../services/auth.service';
import { masterService } from '../services/master.service';
import { api } from '../services/api';
import {
  precacheMasterData,
  setActiveOfflineUser,
  clearActiveUserMasterCache,
  purgeLegacySharedOfflineDB,
  outboxWorker,
} from '../services/offline';

interface AuthContextType {
  user: User | null;
  token: string | null;
  activeSemester: Semester | null;
  isAuthenticated: boolean;
  isLoading: boolean;
  login: (identifier: string, password: string) => Promise<void>;
  logout: () => Promise<void>;
  refreshUser: () => Promise<void>;
  refreshActiveSemester: () => Promise<Semester | null>;
  syncActiveSemester: (sem?: Semester | null) => void;
}

const AuthContext = createContext<AuthContextType | undefined>(undefined);

const ACTIVE_SEMESTER_STORAGE_KEY = 'rapor_active_semester';
const SEMESTER_REVALIDATE_INTERVAL_MS = 45_000;

function readStoredActiveSemester(): Semester | null {
  try {
    const raw = localStorage.getItem(ACTIVE_SEMESTER_STORAGE_KEY);
    if (!raw) return null;
    const parsed = JSON.parse(raw) as Semester;
    if (parsed && parsed.id && parsed.tahun_ajaran) {
      return parsed;
    }
  } catch {
    localStorage.removeItem(ACTIVE_SEMESTER_STORAGE_KEY);
  }
  return null;
}

function isSameSemester(a: Semester | null, b: Semester | null): boolean {
  if (a === b) return true;
  if (!a || !b) return false;
  return (
    a.id === b.id &&
    a.tahun_ajaran === b.tahun_ajaran &&
    a.semester === b.semester &&
    a.jenis_rapor === b.jenis_rapor &&
    a.is_active === b.is_active
  );
}

export const AuthProvider: React.FC<{ children: ReactNode }> = ({ children }) => {
  const [user, setUser] = useState<User | null>(null);
  const [token, setToken] = useState<string | null>(null);
  const [activeSemester, setActiveSemester] = useState<Semester | null>(() => readStoredActiveSemester());
  const [isLoading, setIsLoading] = useState<boolean>(true);
  const activeSemesterRef = useRef<Semester | null>(activeSemester);
  const lastSemesterCheckAtRef = useRef<number>(0);

  const commitActiveSemester = useCallback((nextSem: Semester | null, clearCacheOnSwitch = true) => {
    const prevSem = activeSemesterRef.current;
    if (clearCacheOnSwitch && prevSem?.id && nextSem?.id && prevSem.id !== nextSem.id) {
      api.clearCache();
    }

    if (nextSem) {
      localStorage.setItem(ACTIVE_SEMESTER_STORAGE_KEY, JSON.stringify(nextSem));
    } else {
      localStorage.removeItem(ACTIVE_SEMESTER_STORAGE_KEY);
    }

    if (!isSameSemester(prevSem, nextSem)) {
      activeSemesterRef.current = nextSem;
      setActiveSemester(nextSem);
    }
  }, []);

  const syncActiveSemester = useCallback(
    (sem?: Semester | null) => {
      if (!sem || !sem.id || !sem.tahun_ajaran) return;
      commitActiveSemester(sem, true);
    },
    [commitActiveSemester]
  );

  const refreshActiveSemester = useCallback(async (): Promise<Semester | null> => {
    try {
      const res = await masterService.getSemesters({ bypassCache: true });
      const list = res.semesters || [];
      const active = list.find((s) => s.is_active) || list[0] || null;
      lastSemesterCheckAtRef.current = Date.now();
      commitActiveSemester(active, true);
      return active;
    } catch {
      return activeSemesterRef.current;
    }
  }, [commitActiveSemester]);

  useEffect(() => {
    let active = true;
    const savedToken = localStorage.getItem('rapor_token');
    const savedUserStr = localStorage.getItem('rapor_user');

    void purgeLegacySharedOfflineDB();

    if (savedToken && savedUserStr) {
      try {
        const parsedUser: User = JSON.parse(savedUserStr);
        void setActiveOfflineUser(parsedUser?.id ?? null).then(() => {
          void outboxWorker.resetForUserSwitch();
        });
        setToken(savedToken);
        setUser(parsedUser);

        authService
          .getMe()
          .then(async (res) => {
            if (!active) return;
            await setActiveOfflineUser(res.user.id);
            setUser(res.user);
            if (res.active_semester !== undefined) {
              lastSemesterCheckAtRef.current = Date.now();
              commitActiveSemester(res.active_semester ?? null, true);
            }
          })
          .catch(() => {
            // 401 is handled in-place by ApiClient -> InPlaceReauthModal
          });
      } catch {
        localStorage.removeItem('rapor_token');
        localStorage.removeItem('rapor_user');
        localStorage.removeItem(ACTIVE_SEMESTER_STORAGE_KEY);
        void setActiveOfflineUser(null);
      }
    } else {
      void setActiveOfflineUser(null);
    }
    setIsLoading(false);

    return () => {
      active = false;
    };
  }, [commitActiveSemester]);

  // Revalidate active semester when returning to the tab so teachers see admin switches without re-login
  useEffect(() => {
    if (!token || !user) return;

    const handleResume = () => {
      if (document.visibilityState === 'hidden' || !navigator.onLine) return;
      const now = Date.now();
      if (now - lastSemesterCheckAtRef.current < SEMESTER_REVALIDATE_INTERVAL_MS) return;
      lastSemesterCheckAtRef.current = now;
      void refreshActiveSemester();
    };

    window.addEventListener('focus', handleResume);
    document.addEventListener('visibilitychange', handleResume);
    return () => {
      window.removeEventListener('focus', handleResume);
      document.removeEventListener('visibilitychange', handleResume);
    };
  }, [token, user, refreshActiveSemester]);

  // Run precache keyed on user identity (user?.id) rather than object reference
  const userId = user?.id ?? null;
  useEffect(() => {
    if (user && userId) {
      void setActiveOfflineUser(userId).then(() => {
        void precacheMasterData(user);
      });
    }
    // eslint-disable-next-line react-hooks/exhaustive-deps
  }, [userId]);

  const login = useCallback(
    async (identifier: string, password: string) => {
      api.clearCache();
      const res = await authService.login(identifier, password);
      await setActiveOfflineUser(res.user.id);
      setToken(res.token);
      setUser(res.user);
      lastSemesterCheckAtRef.current = Date.now();
      commitActiveSemester(res.active_semester ?? null, false);
      await outboxWorker.resetForUserSwitch();
    },
    [commitActiveSemester]
  );

  const logout = useCallback(async () => {
    api.clearCache();
    await clearActiveUserMasterCache();
    await setActiveOfflineUser(null);
    authService.logout();
    setToken(null);
    setUser(null);
    activeSemesterRef.current = null;
    setActiveSemester(null);
    await outboxWorker.resetForUserSwitch();
    window.location.href = '/login';
  }, []);

  const refreshUser = useCallback(async () => {
    try {
      const res = await authService.getMe();
      await setActiveOfflineUser(res.user.id);
      setUser(res.user);
      if (res.active_semester !== undefined) {
        lastSemesterCheckAtRef.current = Date.now();
        commitActiveSemester(res.active_semester ?? null, true);
      }
    } catch (err) {
      console.error('Failed to refresh user', err);
    }
  }, [commitActiveSemester]);

  return (
    <AuthContext.Provider
      value={{
        user,
        token,
        activeSemester,
        isAuthenticated: !!token && !!user,
        isLoading,
        login,
        logout,
        refreshUser,
        refreshActiveSemester,
        syncActiveSemester,
      }}
    >
      {children}
    </AuthContext.Provider>
  );
};

export const useAuth = (): AuthContextType => {
  const context = useContext(AuthContext);
  if (!context) {
    throw new Error('useAuth must be used within an AuthProvider');
  }
  return context;
};
