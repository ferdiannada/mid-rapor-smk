import { API_BASE } from '../api';

export type ConnectionChangeCallback = (isOnline: boolean) => void;

const CONNECTION_CHANNEL_NAME = 'rapor_connection_channel';
const DEFAULT_HEARTBEAT_MS = 15000;

class ConnectionManager {
  private isOnlineState: boolean = typeof navigator !== 'undefined' ? navigator.onLine : true;
  private listeners: Set<ConnectionChangeCallback> = new Set();
  private intervalId: number | null = null;
  private isChecking: boolean = false;
  private lastPingAt: number = 0;
  private channel: BroadcastChannel | null = null;

  constructor() {
    if (typeof window !== 'undefined') {
      if (typeof BroadcastChannel !== 'undefined') {
        this.channel = new BroadcastChannel(CONNECTION_CHANNEL_NAME);
        this.channel.onmessage = (event) => {
          if (event.data?.type === 'HEALTH_STATUS') {
            const { isOnline, timestamp } = event.data as { isOnline: boolean; timestamp: number };
            if (typeof timestamp === 'number' && timestamp > this.lastPingAt) {
              this.lastPingAt = timestamp;
            }
            this.notifyStatus(Boolean(isOnline), false);
          }
        };
      }

      window.addEventListener('online', () => this.handleNetworkEvent(true));
      window.addEventListener('offline', () => this.handleNetworkEvent(false));

      this.startHeartbeat();
    }
  }

  public get isOnline(): boolean {
    return this.isOnlineState;
  }

  public subscribe(callback: ConnectionChangeCallback): () => void {
    this.listeners.add(callback);
    callback(this.isOnlineState);
    return () => {
      this.listeners.delete(callback);
    };
  }

  private isOnLoginPage(): boolean {
    return typeof window !== 'undefined' && window.location.pathname === '/login';
  }

  public async checkServerHealth(): Promise<boolean> {
    if (this.isChecking) return this.isOnlineState;
    this.isChecking = true;

    try {
      const controller = new AbortController();
      const timeoutId = setTimeout(() => controller.abort(), 3500);

      let response = await fetch(`${API_BASE}/ping`, {
        method: 'GET',
        signal: controller.signal,
        cache: 'no-store',
      });
      clearTimeout(timeoutId);

      if (response.status === 404) {
        const fallbackCtrl = new AbortController();
        const fallbackTimeout = setTimeout(() => fallbackCtrl.abort(), 3500);
        try {
          response = await fetch(`${API_BASE}/health`, {
            method: 'GET',
            signal: fallbackCtrl.signal,
            cache: 'no-store',
          });
        } finally {
          clearTimeout(fallbackTimeout);
        }
      }

      const isHealthy = response.status === 204 || response.status === 200;
      this.lastPingAt = Date.now();
      this.notifyStatus(isHealthy, true);
      return isHealthy;
    } catch {
      this.lastPingAt = Date.now();
      this.notifyStatus(false, true);
      return false;
    } finally {
      this.isChecking = false;
    }
  }

  private handleNetworkEvent(online: boolean) {
    if (!online) {
      this.lastPingAt = Date.now();
      this.notifyStatus(false, true);
    } else if (!this.isOnLoginPage()) {
      void this.checkServerHealth();
    } else {
      this.notifyStatus(true, false);
    }
  }

  private notifyStatus(online: boolean, broadcast: boolean) {
    if (broadcast && this.channel) {
      this.channel.postMessage({
        type: 'HEALTH_STATUS',
        isOnline: online,
        timestamp: this.lastPingAt || Date.now(),
      });
    }

    if (this.isOnlineState !== online) {
      this.isOnlineState = online;
      this.listeners.forEach((cb) => {
        try {
          cb(online);
        } catch (err) {
          console.error('[ConnectionManager] Listener error:', err);
        }
      });
    }
  }

  public startHeartbeat(intervalMs: number = DEFAULT_HEARTBEAT_MS): void {
    if (this.intervalId !== null) return;
    this.intervalId = window.setInterval(() => {
      if (document.visibilityState !== 'visible' || this.isOnLoginPage()) {
        return;
      }
      // Skip ping if another open tab already verified server health recently
      if (Date.now() - this.lastPingAt < intervalMs - 1500) {
        return;
      }
      void this.checkServerHealth();
    }, intervalMs);
  }

  public stopHeartbeat(): void {
    if (this.intervalId !== null) {
      clearInterval(this.intervalId);
      this.intervalId = null;
    }
  }
}

export const connectionManager = new ConnectionManager();
