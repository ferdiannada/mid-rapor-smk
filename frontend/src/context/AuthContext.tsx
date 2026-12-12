import React, { createContext, useContext, useState, useEffect, useCallback, ReactNode } from 'react';
import { User } from '../types';
import { authService } from '../services/auth.service';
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
  isAuthenticated: boolean;
  isLoading: boolean;
  login: (identifier: string, password: string) => Promise<void>;
  logout: () => Promise<void>;
  refreshUser: () => Promise<void>;
}

const AuthContext = createContext<AuthContextType | undefined>(undefined);

export const AuthProvider: React.FC<{ children: ReactNode }> = ({ children }) => {
  const [user, setUser] = useState<User | null>(null);
  const [token, setToken] = useState<string | null>(null);
  const [isLoading, setIsLoading] = useState<boolean>(true);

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
          })
          .catch(() => {
            // 401 is handled in-place by ApiClient -> InPlaceReauthModal
          });
      } catch {
        localStorage.removeItem('rapor_token');
        localStorage.removeItem('rapor_user');
        void setActiveOfflineUser(null);
      }
    } else {
      void setActiveOfflineUser(null);
    }
    setIsLoading(false);

    return () => {
      active = false;
    };
  }, []);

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

  const login = useCallback(async (identifier: string, password: string) => {
    api.clearCache();
    const res = await authService.login(identifier, password);
    await setActiveOfflineUser(res.user.id);
    setToken(res.token);
    setUser(res.user);
    await outboxWorker.resetForUserSwitch();
  }, []);

  const logout = useCallback(async () => {
    api.clearCache();
    await clearActiveUserMasterCache();
    await setActiveOfflineUser(null);
    authService.logout();
    setToken(null);
    setUser(null);
    await outboxWorker.resetForUserSwitch();
    window.location.href = '/login';
  }, []);

  const refreshUser = useCallback(async () => {
    try {
      const res = await authService.getMe();
      await setActiveOfflineUser(res.user.id);
      setUser(res.user);
    } catch (err) {
      console.error('Failed to refresh user', err);
    }
  }, []);

  return (
    <AuthContext.Provider
      value={{
        user,
        token,
        isAuthenticated: !!token && !!user,
        isLoading,
        login,
        logout,
        refreshUser,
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
