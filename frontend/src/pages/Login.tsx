import React, { useState } from 'react';
import { useAuth } from '../context/AuthContext';
import { useNavigate } from 'react-router-dom';
import {
  Mail,
  KeyRound,
  Eye,
  EyeOff,
  AlertCircle,
  X,
  Loader2,
} from 'lucide-react';
import { M3Button, M3TextField } from '../components/m3';

export const Login: React.FC = () => {
  const { login } = useAuth();
  const navigate = useNavigate();

  const [identifier, setIdentifier] = useState('');
  const [password, setPassword] = useState('');
  const [showPassword, setShowPassword] = useState(false);
  const [isLoading, setIsLoading] = useState(false);
  const [error, setError] = useState<string | null>(null);

  const handleSubmit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!identifier.trim() || !password) return;

    setIsLoading(true);
    setError(null);
    try {
      await login(identifier.trim(), password);
      navigate('/');
    } catch (err: any) {
      setError(err.message || 'Login gagal. Periksa kembali NIP/NIK/Email dan kata sandi Anda.');
    } finally {
      setIsLoading(false);
    }
  };

  return (
    <div className="min-h-screen bg-m3-surface-container-low flex flex-col justify-center items-center p-4 sm:p-8 relative text-m3-on-surface">
      {/* Main Login Card - M3 Elevated / 28px radius */}
      <div className="w-full max-w-[420px] bg-m3-surface-container-lowest rounded-[28px] shadow-m3-elevation-2 p-6 sm:p-8 space-y-6 relative z-10 animate-m3-enter border border-m3-outline-variant/30">
        {/* Brand Header */}
        <div className="flex flex-col items-center text-center space-y-3">
          <div className="w-14 h-14 rounded-2xl bg-m3-primary flex items-center justify-center text-m3-on-primary font-black text-2xl shadow-xs">
            R
          </div>
          <div>
            <h1 className="text-2xl font-black text-m3-on-surface tracking-tight">
              RAPOR <span className="text-m3-primary">SMK</span>
            </h1>
            <p className="text-xs text-m3-on-surface-variant font-medium mt-1">
              Sistem Rapor Tengah Semester Kurikulum Merdeka
            </p>
          </div>
        </div>

        {/* Error Alert */}
        {error && (
          <div
            role="alert"
            className="p-3.5 rounded-2xl bg-m3-error-container text-m3-on-error-container text-xs font-medium flex items-start gap-2.5 animate-in fade-in"
          >
            <AlertCircle className="w-4 h-4 shrink-0 mt-0.5" />
            <div className="flex-1 min-w-0">
              <p>{error}</p>
            </div>
            <button
              type="button"
              onClick={() => setError(null)}
              className="text-m3-on-error-container hover:bg-black/10 p-1 rounded-full cursor-pointer"
              aria-label="Tutup notifikasi error"
            >
              <X className="w-3.5 h-3.5" />
            </button>
          </div>
        )}

        {/* Login Form */}
        <form onSubmit={handleSubmit} className="space-y-4">
          <M3TextField
            label="NIP / NIK / Email"
            type="text"
            value={identifier}
            onChange={(e) => setIdentifier(e.target.value)}
            required
            autoFocus
            placeholder="Masukkan NIP, NIK, atau Email..."
            leadingIcon={<Mail className="w-4 h-4" />}
          />

          <M3TextField
            label="Kata Sandi"
            type={showPassword ? 'text' : 'password'}
            value={password}
            onChange={(e) => setPassword(e.target.value)}
            required
            placeholder="Masukkan kata sandi..."
            leadingIcon={<KeyRound className="w-4 h-4" />}
            trailingIcon={
              <button
                type="button"
                onClick={() => setShowPassword(!showPassword)}
                aria-label={showPassword ? 'Sembunyikan kata sandi' : 'Tampilkan kata sandi'}
                className="p-1 text-m3-outline hover:text-m3-on-surface rounded-full cursor-pointer transition-colors"
              >
                {showPassword ? <EyeOff className="w-4 h-4" /> : <Eye className="w-4 h-4" />}
              </button>
            }
          />

          <div className="pt-2">
            <M3Button
              type="submit"
              variant="filled"
              size="lg"
              className="w-full"
              disabled={isLoading || !identifier.trim() || !password}
              icon={isLoading ? <Loader2 className="w-4 h-4 animate-spin" /> : undefined}
            >
              {isLoading ? 'Memverifikasi Akun...' : 'Masuk ke Sistem'}
            </M3Button>
          </div>
        </form>

        {/* Footer info */}
        <div className="pt-2 text-center text-xs text-m3-on-surface-variant/80 border-t border-m3-outline-variant/20">
          <p>© 2026 Rapor SMK • Terintegrasi Dapodik</p>
        </div>
      </div>
    </div>
  );
};
