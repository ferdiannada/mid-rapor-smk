import React, { useState, useRef, useEffect, Suspense, lazy } from 'react';
import { BrowserRouter, Routes, Route, Navigate, useLocation } from 'react-router-dom';
import { AuthProvider, useAuth } from './context/AuthContext';
import { ToastProvider } from './context/ToastContext';
import { ErrorBoundary } from './components/ErrorBoundary';
import { PageLoadingFallback } from './components/common/Skeleton';
import { Sidebar } from './components/Sidebar';
import { Navbar } from './components/Navbar';
import { MobileBottomNav } from './components/layout/MobileBottomNav';
import { InPlaceReauthModal } from './components/common/InPlaceReauthModal';
import { SyncProgressWidget } from './components/common/SyncProgressWidget';
import { PwaUpdatePrompt } from './components/common/PwaUpdatePrompt';

// Helper untuk menangani chunk load error saat deployment versi baru
function lazyRetry<T extends React.ComponentType<any>>(
  factory: () => Promise<{ default: T }>
): React.LazyExoticComponent<T> {
  return lazy(async () => {
    try {
      return await factory();
    } catch (error: any) {
      const isChunkError =
        error?.message?.includes('Failed to fetch dynamically imported module') ||
        error?.message?.includes('Importing a module script failed') ||
        error?.name === 'ChunkLoadError';

      if (isChunkError) {
        const retryKey = 'chunk_retry_refresh';
        const hasRefreshed = sessionStorage.getItem(retryKey);
        const now = Date.now();
        if (!hasRefreshed || now - parseInt(hasRefreshed, 10) > 10000) {
          sessionStorage.setItem(retryKey, now.toString());
          window.location.reload();
          return new Promise<{ default: T }>(() => {});
        }
      }
      throw error;
    }
  });
}

// Code Splitting / Lazy Loaded Pages
const Login = lazyRetry(() => import('./pages/Login').then((m) => ({ default: m.Login })));
const ForceChangePassword = lazyRetry(() =>
  import('./pages/ForceChangePassword').then((m) => ({ default: m.ForceChangePassword }))
);
const Dashboard = lazyRetry(() => import('./pages/Dashboard').then((m) => ({ default: m.Dashboard })));
const DapodikSettings = lazyRetry(() =>
  import('./pages/DapodikSettings').then((m) => ({ default: m.DapodikSettings }))
);
const SchoolSettings = lazyRetry(() =>
  import('./pages/SchoolSettings').then((m) => ({ default: m.SchoolSettings }))
);
const SemesterManagement = lazyRetry(() =>
  import('./pages/SemesterManagement').then((m) => ({ default: m.SemesterManagement }))
);
const TeacherManagement = lazyRetry(() =>
  import('./pages/TeacherManagement').then((m) => ({ default: m.TeacherManagement }))
);
const StudentList = lazyRetry(() =>
  import('./pages/StudentList').then((m) => ({ default: m.StudentList }))
);
const StudentTranscript = lazyRetry(() =>
  import('./pages/StudentTranscript').then((m) => ({ default: m.StudentTranscript }))
);
const SubjectList = lazyRetry(() =>
  import('./pages/SubjectList').then((m) => ({ default: m.SubjectList }))
);
const SubjectGroups = lazyRetry(() =>
  import('./pages/SubjectGroups').then((m) => ({ default: m.SubjectGroups }))
);
const GradeInput = lazyRetry(() =>
  import('./pages/GradeInput').then((m) => ({ default: m.GradeInput }))
);
const LearningObjectives = lazyRetry(() =>
  import('./pages/LearningObjectives').then((m) => ({ default: m.LearningObjectives }))
);
const GradeRecap = lazyRetry(() =>
  import('./pages/GradeRecap').then((m) => ({ default: m.GradeRecap }))
);
const Attendance = lazyRetry(() =>
  import('./pages/Attendance').then((m) => ({ default: m.Attendance }))
);
const ExtracurricularManagement = lazyRetry(() =>
  import('./pages/ExtracurricularManagement').then((m) => ({ default: m.ExtracurricularManagement }))
);
const Reports = lazyRetry(() => import('./pages/Reports').then((m) => ({ default: m.Reports })));
const PklManagement = lazyRetry(() =>
  import('./pages/PklManagement').then((m) => ({ default: m.PklManagement }))
);
const PklGradeInput = lazyRetry(() =>
  import('./pages/PklGradeInput').then((m) => ({ default: m.PklGradeInput }))
);
const PklReports = lazyRetry(() =>
  import('./pages/PklReports').then((m) => ({ default: m.PklReports }))
);

// Protected Layout Frame
const ProtectedLayout: React.FC<{ children: React.ReactNode }> = ({ children }) => {
  const { user, isAuthenticated, isLoading } = useAuth();
  const location = useLocation();
  const [isScrolled, setIsScrolled] = useState(false);
  const [isMobileMenuOpen, setIsMobileMenuOpen] = useState(false);
  const mainRef = useRef<HTMLElement>(null);

  // Close mobile drawer and reset scroll on route navigation
  useEffect(() => {
    setIsMobileMenuOpen(false);
    if (mainRef.current) {
      mainRef.current.scrollTo({ top: 0, left: 0, behavior: 'instant' });
    }
    setIsScrolled(false);
  }, [location.pathname]);

  useEffect(() => {
    if (isLoading || !isAuthenticated) return;
    const mainEl = mainRef.current;
    if (!mainEl) return;

    const handleScroll = () => {
      setIsScrolled(mainEl.scrollTop > 10);
    };
    handleScroll();
    mainEl.addEventListener('scroll', handleScroll, { passive: true });
    return () => {
      mainEl.removeEventListener('scroll', handleScroll);
    };
  }, [isLoading, isAuthenticated]);

  if (isLoading) {
    return (
      <div className="h-screen w-full flex items-center justify-center bg-m3-surface">
        <div className="flex flex-col items-center gap-3">
          <div className="w-12 h-12 rounded-2xl bg-m3-primary flex items-center justify-center text-white font-black text-xl animate-pulse">
            R
          </div>
          <p className="text-xs font-semibold text-m3-on-surface-variant">Memuat sistem rapor...</p>
        </div>
      </div>
    );
  }

  if (!isAuthenticated) {
    return <Navigate to="/login" replace state={{ from: location }} />;
  }

  if (user?.is_initial_password && location.pathname !== '/force-change-password') {
    return <Navigate to="/force-change-password" replace />;
  }

  return (
    <div className="h-screen overflow-hidden flex bg-m3-surface selection:bg-m3-primary-container selection:text-m3-on-primary-container">
      {/* Sidebar (Desktop + Mobile Slide-Over Drawer) */}
      <Sidebar
        mobileOpen={isMobileMenuOpen}
        onCloseMobile={() => setIsMobileMenuOpen(false)}
      />

      {/* Main Content Area */}
      <div className="flex flex-col flex-1 overflow-hidden min-w-0 relative">
        <Navbar
          isScrolled={isScrolled}
          onOpenMobileMenu={() => setIsMobileMenuOpen(true)}
        />

        <main
          ref={mainRef}
          className="flex-1 overflow-y-auto overflow-x-hidden min-w-0 relative"
        >
          <div className="max-w-[1600px] mx-auto w-full px-3 sm:px-6 lg:px-8 pt-20 sm:pt-24 pb-24 md:pb-12 animate-m3-enter">
            <Suspense fallback={<PageLoadingFallback />}>{children}</Suspense>
          </div>
        </main>

        {/* Mobile Bottom Navigation */}
        <MobileBottomNav onOpenMenu={() => setIsMobileMenuOpen(true)} />
      </div>

      {/* In-Place Re-Authentication Dialog on Session Expiration */}
      <InPlaceReauthModal />

      {/* Real-time Offline & Sync Progress Indicator Bar & Widget */}
      <SyncProgressWidget />
    </div>
  );
};

// Admin Route Guard
const AdminRoute: React.FC<{ children: React.ReactNode }> = ({ children }) => {
  const { user } = useAuth();
  if (user?.role !== 'admin') {
    return <Navigate to="/" replace />;
  }
  return <>{children}</>;
};

// Teacher Route Guard (Grade Input is exclusive to teachers, not admin)
const GuruRoute: React.FC<{ children: React.ReactNode }> = ({ children }) => {
  const { user } = useAuth();
  if (user?.role === 'admin') {
    return <Navigate to="/" replace />;
  }
  return <>{children}</>;
};

// Wali Kelas Route Guard (Attendance and Class Notes are exclusive to Wali Kelas)
const WaliKelasRoute: React.FC<{ children: React.ReactNode }> = ({ children }) => {
  const { user } = useAuth();
  const hasWaliAccess = Boolean(
    user?.wali_kelas_rombel ||
      (user?.wali_kelas_rombels && user.wali_kelas_rombels.length > 0)
  );
  if (!hasWaliAccess) {
    return <Navigate to="/" replace />;
  }
  return <>{children}</>;
};

// Admin or K3 Route Guard (PKL Management)
const AdminOrK3Route: React.FC<{ children: React.ReactNode }> = ({ children }) => {
  const { user } = useAuth();
  if (user?.role !== 'admin' && !user?.is_k3) {
    return <Navigate to="/" replace />;
  }
  return <>{children}</>;
};

// PKL Pembimbing Route Guard
const PklPembimbingRoute: React.FC<{ children: React.ReactNode }> = ({ children }) => {
  const { user } = useAuth();
  if (!user?.is_pkl_pembimbing) {
    return <Navigate to="/" replace />;
  }
  return <>{children}</>;
};

export const App: React.FC = () => {
  return (
    <ErrorBoundary>
      <BrowserRouter>
        <ToastProvider>
          <AuthProvider>
            <Suspense
              fallback={
                <div className="h-screen w-full flex items-center justify-center bg-m3-surface">
                  <div className="w-10 h-10 rounded-2xl bg-m3-primary animate-pulse" />
                </div>
              }
            >
              <Routes>
                {/* Public Auth */}
                <Route path="/login" element={<Login />} />
                <Route path="/force-change-password" element={<ForceChangePassword />} />

                {/* Protected Routes */}
                <Route
                  path="/"
                  element={
                    <ProtectedLayout>
                      <Dashboard />
                    </ProtectedLayout>
                  }
                />

                {/* Master Data */}
                <Route
                  path="/students"
                  element={
                    <ProtectedLayout>
                      <StudentList />
                    </ProtectedLayout>
                  }
                />
                <Route
                  path="/students/:studentId/history"
                  element={
                    <ProtectedLayout>
                      <StudentTranscript />
                    </ProtectedLayout>
                  }
                />

                {/* Settings & Admin */}
                <Route
                  path="/settings/school"
                  element={
                    <ProtectedLayout>
                      <AdminRoute>
                        <SchoolSettings />
                      </AdminRoute>
                    </ProtectedLayout>
                  }
                />
                <Route
                  path="/settings/dapodik"
                  element={
                    <ProtectedLayout>
                      <AdminRoute>
                        <DapodikSettings />
                      </AdminRoute>
                    </ProtectedLayout>
                  }
                />
                <Route
                  path="/settings/semester"
                  element={
                    <ProtectedLayout>
                      <AdminRoute>
                        <SemesterManagement />
                      </AdminRoute>
                    </ProtectedLayout>
                  }
                />
                <Route
                  path="/settings/teachers"
                  element={
                    <ProtectedLayout>
                      <AdminRoute>
                        <TeacherManagement />
                      </AdminRoute>
                    </ProtectedLayout>
                  }
                />
                <Route
                  path="/settings/subjects"
                  element={
                    <ProtectedLayout>
                      <AdminRoute>
                        <SubjectList />
                      </AdminRoute>
                    </ProtectedLayout>
                  }
                />
                <Route
                  path="/settings/subject-groups"
                  element={
                    <ProtectedLayout>
                      <AdminRoute>
                        <SubjectGroups />
                      </AdminRoute>
                    </ProtectedLayout>
                  }
                />
                <Route path="/admin/subjects" element={<Navigate to="/settings/subjects" replace />} />
                <Route path="/admin/subject-groups" element={<Navigate to="/settings/subject-groups" replace />} />

                {/* Grades & Reports */}
                <Route
                  path="/learning-objectives"
                  element={
                    <ProtectedLayout>
                      <LearningObjectives />
                    </ProtectedLayout>
                  }
                />
                <Route
                  path="/grades/input"
                  element={
                    <ProtectedLayout>
                      <GradeInput />
                    </ProtectedLayout>
                  }
                />
                <Route
                  path="/grades/recap"
                  element={
                    <ProtectedLayout>
                      <GradeRecap />
                    </ProtectedLayout>
                  }
                />
                <Route
                  path="/attendance"
                  element={
                    <ProtectedLayout>
                      <WaliKelasRoute>
                        <Attendance />
                      </WaliKelasRoute>
                    </ProtectedLayout>
                  }
                />
                <Route
                  path="/extracurriculars"
                  element={
                    <ProtectedLayout>
                      <ExtracurricularManagement />
                    </ProtectedLayout>
                  }
                />
                <Route
                  path="/reports"
                  element={
                    <ProtectedLayout>
                      <Reports />
                    </ProtectedLayout>
                  }
                />
                <Route
                  path="/pkl/manage"
                  element={
                    <ProtectedLayout>
                      <AdminOrK3Route>
                        <PklManagement />
                      </AdminOrK3Route>
                    </ProtectedLayout>
                  }
                />
                <Route
                  path="/pkl/grades"
                  element={
                    <ProtectedLayout>
                      <PklPembimbingRoute>
                        <PklGradeInput />
                      </PklPembimbingRoute>
                    </ProtectedLayout>
                  }
                />
                <Route
                  path="/pkl/reports"
                  element={
                    <ProtectedLayout>
                      <PklReports />
                    </ProtectedLayout>
                  }
                />
                <Route
                  path="/change-password"
                  element={
                    <ProtectedLayout>
                      <ForceChangePassword />
                    </ProtectedLayout>
                  }
                />

                {/* Fallback */}
                <Route path="*" element={<Navigate to="/" replace />} />
              </Routes>
            </Suspense>
            <PwaUpdatePrompt />
          </AuthProvider>
        </ToastProvider>
      </BrowserRouter>
    </ErrorBoundary>
  );
};

export default App;
