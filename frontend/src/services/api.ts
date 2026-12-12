export const API_BASE = (import.meta.env.VITE_API_URL
  ? `${(import.meta.env.VITE_API_URL as string).replace(/\/$/, '')}/api/v1`
  : '/api/v1');

export interface ApiRequestOptions {
  signal?: AbortSignal;
  headers?: Record<string, string>;
  bypassCache?: boolean;
}

const MASTER_GET_CACHE_TTL_MS = 30_000;
const CACHEABLE_MASTER_ENDPOINTS = new Set([
  '/semesters',
  '/rombels',
  '/subjects',
  '/subject-groups/summary',
  '/school-profile',
  '/teaching-assignments',
  '/teaching-assignments/my',
  '/pkl/jurusans',
  '/pkl/teachers',
  '/pkl/dudikas',
]);

interface CachedGetEntry {
  data: unknown;
  expiresAt: number;
  token: string | null;
}

function isCacheableMasterGet(endpoint: string): boolean {
  const pathOnly = endpoint.split('?')[0];
  return CACHEABLE_MASTER_ENDPOINTS.has(pathOnly) && !endpoint.includes('?');
}

function raceWithSignal<T>(promise: Promise<T>, signal?: AbortSignal): Promise<T> {
  if (!signal) return promise;
  if (signal.aborted) {
    return Promise.reject(new ApiError('Permintaan dibatalkan.', { status: 0, isAborted: true }));
  }
  return new Promise<T>((resolve, reject) => {
    const onAbort = () => {
      reject(new ApiError('Permintaan dibatalkan.', { status: 0, isAborted: true }));
    };
    signal.addEventListener('abort', onAbort, { once: true });
    promise.then(
      (value) => {
        signal.removeEventListener('abort', onAbort);
        resolve(value);
      },
      (err) => {
        signal.removeEventListener('abort', onAbort);
        reject(err);
      }
    );
  });
}

export class ApiError extends Error {
  public readonly status: number;
  public readonly isNetworkError: boolean;
  public readonly isAborted: boolean;
  public readonly data?: unknown;

  constructor(
    message: string,
    opts: { status: number; isNetworkError?: boolean; isAborted?: boolean; data?: unknown }
  ) {
    super(message);
    this.name = 'ApiError';
    this.status = opts.status;
    this.isNetworkError = Boolean(opts.isNetworkError);
    this.isAborted = Boolean(opts.isAborted);
    this.data = opts.data;
  }
}

export function isAbortError(err: unknown): boolean {
  if (!err) return false;
  if (err instanceof ApiError && err.isAborted) return true;
  if (err instanceof DOMException && err.name === 'AbortError') return true;
  return typeof err === 'object' && (err as { name?: string }).name === 'AbortError';
}

/**
 * Returns true ONLY for real offline/network disconnects or gateway unavailability (502/503/504).
 * Validation (400/422), auth (401/403), not-found (404), and application 500 errors return false
 * so rejected payloads are never silently enqueued into the offline outbox.
 */
export function isRetryableOfflineError(err: unknown): boolean {
  if (isAbortError(err)) return false;
  if (typeof navigator !== 'undefined' && !navigator.onLine) return true;
  if (err instanceof ApiError) {
    if (err.isNetworkError) return true;
    return err.status === 502 || err.status === 503 || err.status === 504;
  }
  return err instanceof TypeError;
}

class ApiClient {
  private getCache = new Map<string, CachedGetEntry>();
  private inFlightGets = new Map<string, Promise<unknown>>();
  private cacheToken: string | null = null;

  public clearCache(): void {
    this.getCache.clear();
    this.inFlightGets.clear();
  }

  private ensureCacheMatchesToken(token: string | null): void {
    if (this.cacheToken !== token) {
      this.getCache.clear();
      this.inFlightGets.clear();
      this.cacheToken = token;
    }
  }

  private getToken(): string | null {
    return localStorage.getItem('rapor_token');
  }

  private dispatchSessionExpiredIfCurrent(sentToken: string | null, message: string): void {
    if (typeof window === 'undefined') return;
    // Ignore stale 401 responses from an older JWT that already got replaced by in-place re-auth
    const currentToken = this.getToken();
    if (sentToken && currentToken && sentToken !== currentToken) {
      return;
    }
    window.dispatchEvent(
      new CustomEvent('rapor:session-expired', {
        detail: { message },
      })
    );
  }

  private async request<T>(
    endpoint: string,
    options: RequestInit = {}
  ): Promise<T> {
    const headers: Record<string, string> = {
      'Content-Type': 'application/json',
      ...(options.headers as Record<string, string>),
    };

    const sentToken = this.getToken();
    if (sentToken) {
      headers['Authorization'] = `Bearer ${sentToken}`;
    }

    const url = `${API_BASE}${endpoint}`;
    let response: Response;
    try {
      response = await fetch(url, {
        ...options,
        headers,
      });
    } catch (err: unknown) {
      if (isAbortError(err)) {
        throw new ApiError('Permintaan dibatalkan.', { status: 0, isAborted: true });
      }
      throw new ApiError(
        err instanceof Error ? err.message : 'Gagal terhubung ke server.',
        { status: 0, isNetworkError: true }
      );
    }

    if (response.status === 401) {
      if (endpoint.includes('/auth/login')) {
        const errorData = await response.json().catch(() => ({}));
        throw new ApiError(
          errorData.message || errorData.error || 'NIP/NIK/Email atau kata sandi salah.',
          { status: 401, data: errorData }
        );
      }

      this.dispatchSessionExpiredIfCurrent(sentToken, 'Sesi Anda telah kedaluwarsa.');
      throw new ApiError('Sesi Anda telah kedaluwarsa. Silakan verifikasi akun kembali.', {
        status: 401,
      });
    }

    const contentType = response.headers.get('content-type') || '';
    let data: any = null;
    if (contentType.includes('application/json')) {
      data = await response.json().catch(() => null);
    } else {
      const text = await response.text();
      if (!response.ok) {
        throw new ApiError(text || `Request gagal dengan status HTTP ${response.status}`, {
          status: response.status,
          data: text,
        });
      }
      try {
        data = JSON.parse(text);
      } catch {
        data = text;
      }
    }

    if (!response.ok) {
      throw new ApiError(
        data?.message || data?.error || `Terjadi kesalahan pada server (${response.status})`,
        { status: response.status, data }
      );
    }

    return data as T;
  }

  get<T>(endpoint: string, options?: ApiRequestOptions): Promise<T> {
    const token = this.getToken();
    this.ensureCacheMatchesToken(token);

    const canUseCache = !options?.bypassCache && !options?.headers && isCacheableMasterGet(endpoint);
    if (canUseCache) {
      const cached = this.getCache.get(endpoint);
      if (cached && cached.token === token && cached.expiresAt > Date.now()) {
        return raceWithSignal(Promise.resolve(cached.data as T), options?.signal);
      }

      const inFlight = this.inFlightGets.get(endpoint);
      if (inFlight) {
        return raceWithSignal(inFlight as Promise<T>, options?.signal);
      }

      // Run shared fetch without caller's abort signal so cancelling one caller doesn't fail another
      const sharedPromise = this.request<T>(endpoint, { method: 'GET' })
        .then((data) => {
          if (this.cacheToken === token) {
            this.getCache.set(endpoint, {
              data,
              expiresAt: Date.now() + MASTER_GET_CACHE_TTL_MS,
              token,
            });
          }
          return data;
        })
        .finally(() => {
          if (this.inFlightGets.get(endpoint) === sharedPromise) {
            this.inFlightGets.delete(endpoint);
          }
        });

      this.inFlightGets.set(endpoint, sharedPromise);
      return raceWithSignal(sharedPromise, options?.signal);
    }

    return this.request<T>(endpoint, {
      method: 'GET',
      signal: options?.signal,
      headers: options?.headers,
    });
  }

  post<T>(endpoint: string, body?: any, options?: ApiRequestOptions): Promise<T> {
    return this.request<T>(endpoint, {
      method: 'POST',
      body: body ? JSON.stringify(body) : undefined,
      signal: options?.signal,
      headers: options?.headers,
    }).then((res) => {
      this.getCache.clear();
      return res;
    });
  }

  put<T>(endpoint: string, body?: any, options?: ApiRequestOptions): Promise<T> {
    return this.request<T>(endpoint, {
      method: 'PUT',
      body: body ? JSON.stringify(body) : undefined,
      signal: options?.signal,
      headers: options?.headers,
    }).then((res) => {
      this.getCache.clear();
      return res;
    });
  }

  delete<T>(endpoint: string, options?: ApiRequestOptions): Promise<T> {
    return this.request<T>(endpoint, {
      method: 'DELETE',
      signal: options?.signal,
      headers: options?.headers,
    }).then((res) => {
      this.getCache.clear();
      return res;
    });
  }

  async postFormData<T>(
    endpoint: string,
    formData: FormData,
    options?: ApiRequestOptions
  ): Promise<T> {
    const headers: Record<string, string> = {
      ...(options?.headers || {}),
    };
    const sentToken = this.getToken();
    if (sentToken) {
      headers['Authorization'] = `Bearer ${sentToken}`;
    }

    const url = `${API_BASE}${endpoint}`;
    let response: Response;
    try {
      response = await fetch(url, {
        method: 'POST',
        headers,
        body: formData,
        signal: options?.signal,
      });
    } catch (err: unknown) {
      if (isAbortError(err)) {
        throw new ApiError('Unggahan dibatalkan.', { status: 0, isAborted: true });
      }
      throw new ApiError(
        err instanceof Error ? err.message : 'Gagal terhubung ke server.',
        { status: 0, isNetworkError: true }
      );
    }

    if (response.status === 401) {
      // Trigger in-place re-auth modal instead of hard redirect so unsaved form edits stay intact
      this.dispatchSessionExpiredIfCurrent(sentToken, 'Sesi Anda telah kedaluwarsa saat mengunggah berkas.');
      throw new ApiError('Sesi Anda telah kedaluwarsa. Silakan verifikasi akun kembali.', {
        status: 401,
      });
    }

    const contentType = response.headers.get('content-type') || '';
    let data: any = null;
    if (contentType.includes('application/json')) {
      data = await response.json().catch(() => null);
    } else {
      const text = await response.text();
      if (!response.ok) {
        throw new ApiError(text || `Request gagal dengan status HTTP ${response.status}`, {
          status: response.status,
          data: text,
        });
      }
      try {
        data = JSON.parse(text);
      } catch {
        data = text;
      }
    }

    if (!response.ok) {
      throw new ApiError(
        data?.message || data?.error || `Terjadi kesalahan pada server (${response.status})`,
        { status: response.status, data }
      );
    }

    this.getCache.clear();
    return data as T;
  }

  async downloadBlob(
    endpoint: string,
    filename: string,
    fallbackErrorMessage: string,
    options?: ApiRequestOptions
  ): Promise<void> {
    const headers: Record<string, string> = {
      ...(options?.headers || {}),
    };
    const sentToken = this.getToken();
    if (sentToken) {
      headers['Authorization'] = `Bearer ${sentToken}`;
    }

    let response: Response;
    try {
      response = await fetch(`${API_BASE}${endpoint}`, {
        headers,
        signal: options?.signal,
      });
    } catch (err: unknown) {
      if (isAbortError(err)) {
        throw new ApiError('Unduhan dibatalkan.', { status: 0, isAborted: true });
      }
      throw new ApiError(
        err instanceof Error ? err.message : fallbackErrorMessage,
        { status: 0, isNetworkError: true }
      );
    }

    if (response.status === 401) {
      this.dispatchSessionExpiredIfCurrent(sentToken, 'Sesi Anda telah kedaluwarsa saat mengunduh berkas.');
      throw new ApiError('Sesi Anda telah kedaluwarsa. Silakan verifikasi akun kembali.', {
        status: 401,
      });
    }

    if (!response.ok) {
      let msg = fallbackErrorMessage;
      const contentType = response.headers.get('content-type') || '';
      if (contentType.includes('application/json')) {
        const errData = await response.json().catch(() => null);
        if (errData?.message) msg = errData.message;
      }
      throw new ApiError(msg, { status: response.status });
    }

    const blob = await response.blob();
    const url = window.URL.createObjectURL(blob);
    const a = document.createElement('a');
    a.href = url;
    a.download = filename;
    document.body.appendChild(a);
    a.click();
    document.body.removeChild(a);
    // Delay revocation so slow browser download managers finish reading the object URL
    setTimeout(() => window.URL.revokeObjectURL(url), 15000);
  }
}

export const api = new ApiClient();
