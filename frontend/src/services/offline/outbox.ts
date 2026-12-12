import {
  getPendingOutbox,
  updateOutboxStatus,
  deleteOutboxItem,
  getOutboxCounts,
  deleteDraftIfOlderOrEqual,
  hasNewerOutboxForDraft,
  recoverStaleSyncingOutbox,
  requeueAuthBlockedOutbox,
  requeueRetryableFailedOutbox,
  resolveOutboxDraftKey,
  getActiveOfflineUserId,
} from './db';
import { connectionManager } from './connection';
import { API_BASE } from '../api';
import type { OutboxItem, OfflineSyncEvent } from './types';

const SYNC_LOCK_NAME = 'rapor_outbox_sync_lock';
const BROADCAST_CHANNEL_NAME = 'rapor_sync_channel';
const MAX_TRANSIENT_RETRIES = 5;

type ProcessItemResult = 'SUCCEEDED' | 'AUTH_EXPIRED' | 'RETRY_LATER' | 'PERMANENT_FAILURE';

class OutboxSyncWorker {
  private isProcessing = false;
  private rerunRequested = false;
  private cachedUnsyncedCount = 0;
  private channel: BroadcastChannel | null = null;
  private syncListeners: Set<(event: OfflineSyncEvent) => void> = new Set();
  private beforeUnloadHandler: ((e: BeforeUnloadEvent) => void) | null = null;

  constructor() {
    if (typeof window !== 'undefined') {
      if (typeof BroadcastChannel !== 'undefined') {
        this.channel = new BroadcastChannel(BROADCAST_CHANNEL_NAME);
        this.channel.onmessage = (event) => {
          if (event.data?.type === 'QUEUE_CHANGED') {
            this.notifyQueueChanged();
          }
        };
      }

      connectionManager.subscribe((isOnline) => {
        if (isOnline && getActiveOfflineUserId()) {
          this.scheduleJitteredFlush();
        }
      });

      this.setupBeforeUnloadProtection();
      void this.refreshCachedUnsyncedCount();
    }
  }

  private async refreshCachedUnsyncedCount(): Promise<number> {
    const counts = await getOutboxCounts();
    this.cachedUnsyncedCount = counts.total;
    return counts.total;
  }

  public subscribe(callback: (event: OfflineSyncEvent) => void): () => void {
    this.syncListeners.add(callback);
    return () => {
      this.syncListeners.delete(callback);
    };
  }

  private emit(event: OfflineSyncEvent) {
    this.cachedUnsyncedCount = event.unsyncedCount;
    this.syncListeners.forEach((cb) => {
      try {
        cb(event);
      } catch (err) {
        console.error('[OutboxWorker] Listener error:', err);
      }
    });
  }

  public async notifyQueueChanged(): Promise<void> {
    const counts = await getOutboxCounts();
    this.cachedUnsyncedCount = counts.total;
    this.emit({
      type: 'QUEUE_UPDATED',
      unsyncedCount: counts.total,
      failedCount: counts.failed,
      authBlockedCount: counts.retryAuth,
    });
  }

  public async resetForUserSwitch(): Promise<void> {
    this.rerunRequested = false;
    await this.notifyQueueChanged();
  }

  public async resumeAfterReauth(): Promise<void> {
    await requeueAuthBlockedOutbox();
    await this.notifyQueueChanged();
    await this.flushQueue();
  }

  private broadcastChange(): void {
    if (this.channel) {
      this.channel.postMessage({ type: 'QUEUE_CHANGED' });
    }
    void this.notifyQueueChanged();
  }

  private scheduleJitteredFlush(): void {
    const jitter = Math.floor(Math.random() * 2500);
    setTimeout(() => {
      void this.flushQueue();
    }, jitter);
  }

  public async flushQueue(options?: { retryFailed?: boolean }): Promise<void> {
    if (!connectionManager.isOnline || !getActiveOfflineUserId()) return;

    if (options?.retryFailed) {
      await requeueAuthBlockedOutbox();
      await requeueRetryableFailedOutbox();
    }

    if (this.isProcessing) {
      this.rerunRequested = true;
      return;
    }

    const userLockName = `${SYNC_LOCK_NAME}_${getActiveOfflineUserId()}`;
    if (typeof navigator !== 'undefined' && 'locks' in navigator && navigator.locks) {
      try {
        await navigator.locks.request(userLockName, { ifAvailable: true }, async (lock) => {
          if (!lock) {
            return;
          }
          await this.executeSequentialFlush();
        });
      } catch {
        await this.executeSequentialFlush();
      }
    } else {
      await this.executeSequentialFlush();
    }
  }

  private getItemTitle(item: OutboxItem): string {
    if (item.action === 'SAVE_GRADES') {
      return 'Menyinkronkan Nilai Siswa';
    }
    if (item.action === 'SAVE_ATTENDANCE') {
      return 'Menyinkronkan Presensi Siswa';
    }
    if (item.action === 'SAVE_WALI_NOTES') {
      return 'Menyinkronkan Catatan Wali Kelas';
    }
    return 'Menyinkronkan Data';
  }

  private async executeSequentialFlush(): Promise<void> {
    if (this.isProcessing) {
      this.rerunRequested = true;
      return;
    }
    this.isProcessing = true;

    try {
      await recoverStaleSyncingOutbox();

      const attemptedFailedThisRun = new Set<string>();
      let totalSucceeded = 0;
      let totalProcessedInRun = 0;
      let authExpiredDuringRun = false;

      // Loop until no fresh pending items remain (captures items enqueued mid-flush)
      while (connectionManager.isOnline && getActiveOfflineUserId()) {
        this.rerunRequested = false;
        const allPending = await getPendingOutbox();
        const items = allPending.filter((item) => !attemptedFailedThisRun.has(item.id));
        if (items.length === 0) {
          break;
        }

        const totalItems = totalProcessedInRun + items.length;
        if (totalProcessedInRun === 0) {
          this.emit({
            type: 'SYNC_STARTED',
            unsyncedCount: totalItems,
            progress: {
              current: 0,
              total: totalItems,
              percentage: 0,
              currentItemTitle: 'Menyiapkan sinkronisasi data...',
            },
          });
        }

        for (const item of items) {
          if (!connectionManager.isOnline || !getActiveOfflineUserId()) break;

          const title = this.getItemTitle(item);
          this.emit({
            type: 'SYNC_PROGRESS',
            unsyncedCount: Math.max(1, totalItems - totalSucceeded),
            progress: {
              current: totalProcessedInRun + 1,
              total: totalItems,
              percentage: Math.round((totalProcessedInRun / totalItems) * 100),
              currentItemTitle: title,
            },
          });

          const outcome = await this.processSingleItem(item);
          totalProcessedInRun++;

          if (outcome === 'SUCCEEDED') {
            totalSucceeded++;
          } else if (outcome === 'AUTH_EXPIRED') {
            authExpiredDuringRun = true;
            attemptedFailedThisRun.add(item.id);
            break;
          } else {
            attemptedFailedThisRun.add(item.id);
          }
        }

        if (authExpiredDuringRun) {
          break;
        }
        if (!this.rerunRequested) {
          // One final check for items enqueued while processing the last item
          const newlyAdded = (await getPendingOutbox()).filter((it) => !attemptedFailedThisRun.has(it.id));
          if (newlyAdded.length === 0) break;
        }
      }

      if (totalProcessedInRun === 0) {
        await this.refreshCachedUnsyncedCount();
        return;
      }

      const finalCounts = await getOutboxCounts();
      if (finalCounts.total === 0) {
        this.emit({
          type: 'SYNC_COMPLETED',
          unsyncedCount: 0,
          failedCount: 0,
          authBlockedCount: 0,
          progress: {
            current: totalProcessedInRun,
            total: totalProcessedInRun,
            percentage: 100,
            currentItemTitle: 'Semua data offline berhasil tersimpan di server',
          },
        });
      } else {
        const message = authExpiredDuringRun
          ? 'Sesi kedaluwarsa. Verifikasi kata sandi untuk melanjutkan sinkronisasi.'
          : `${finalCounts.total} data menunggu dicoba ulang`;
        this.emit({
          type: 'QUEUE_UPDATED',
          unsyncedCount: finalCounts.total,
          failedCount: finalCounts.failed,
          authBlockedCount: finalCounts.retryAuth,
          progress: {
            current: totalSucceeded,
            total: totalProcessedInRun,
            percentage: Math.round((totalSucceeded / Math.max(1, totalProcessedInRun)) * 100),
            currentItemTitle: message,
          },
        });
      }
      this.broadcastChange();
    } finally {
      this.isProcessing = false;
    }
  }

  private async processSingleItem(item: OutboxItem): Promise<ProcessItemResult> {
    const activeUserId = getActiveOfflineUserId();
    if (!activeUserId || (item.userId && item.userId !== activeUserId)) {
      return 'RETRY_LATER';
    }

    await updateOutboxStatus(item.id, 'SYNCING');

    const sentToken = localStorage.getItem('rapor_token');
    const headers: Record<string, string> = {
      'Content-Type': 'application/json',
      'Idempotency-Key': item.idempotencyKey,
    };
    if (sentToken) {
      headers['Authorization'] = `Bearer ${sentToken}`;
    }

    try {
      const normalizedEndpoint = item.endpoint.startsWith('/') ? item.endpoint : `/${item.endpoint}`;
      const url = normalizedEndpoint.startsWith('/api/v1')
        ? `${API_BASE}${normalizedEndpoint.replace('/api/v1', '')}`
        : `${API_BASE}${normalizedEndpoint}`;

      const response = await fetch(url, {
        method: item.method || 'POST',
        headers,
        body: JSON.stringify(item.payload),
      });

      if (response.ok) {
        await deleteOutboxItem(item.id);

        // Only delete the related draft if no newer edits or newer queued mutations exist
        const draftKey = item.draftKey || resolveOutboxDraftKey(item.action, item.payload);
        if (draftKey) {
          const hasNewer = await hasNewerOutboxForDraft(draftKey, item.createdAt);
          if (!hasNewer) {
            await deleteDraftIfOlderOrEqual(draftKey, item.createdAt);
          }
        }

        return 'SUCCEEDED';
      }

      if (response.status === 401) {
        await updateOutboxStatus(item.id, 'RETRY_AUTH', 'Sesi kedaluwarsa. Silakan verifikasi kata sandi.', {
          permanentFailure: false,
        });
        const currentToken = localStorage.getItem('rapor_token');
        if (typeof window !== 'undefined' && sentToken && sentToken === currentToken) {
          window.dispatchEvent(
            new CustomEvent('rapor:session-expired', {
              detail: { message: 'Sesi kedaluwarsa saat sinkronisasi offline.' },
            })
          );
        }
        return 'AUTH_EXPIRED';
      }

      if (response.status === 409) {
        await updateOutboxStatus(item.id, 'PENDING', 'Sedang diproses oleh server, menunggu konfirmasi...');
        return 'RETRY_LATER';
      }

      const errText = await response.text().catch(() => '');
      const isTransientServerError = response.status === 408 || response.status === 429 || response.status >= 500;

      if (isTransientServerError) {
        const nextRetry = item.retryCount + 1;
        if (nextRetry >= MAX_TRANSIENT_RETRIES) {
          await updateOutboxStatus(
            item.id,
            'FAILED',
            `Gangguan server (${response.status}) setelah ${nextRetry} percobaan. Klik Sinkronkan untuk mencoba ulang.`,
            { incrementRetry: true, permanentFailure: false }
          );
        } else {
          await updateOutboxStatus(
            item.id,
            'PENDING',
            `Server sibuk (${response.status}), dijadwalkan ulang...`,
            { incrementRetry: true, permanentFailure: false }
          );
        }
        return 'RETRY_LATER';
      }

      // 400 / 403 / 404 / 422 are non-retryable validation or authorization errors
      await updateOutboxStatus(
        item.id,
        'FAILED',
        `Server menolak (${response.status}): ${errText || 'Data tidak valid atau akses ditolak.'}`,
        { incrementRetry: true, permanentFailure: true }
      );
      return 'PERMANENT_FAILURE';
    } catch (err: unknown) {
      const msg = err instanceof Error ? err.message : 'Jaringan terputus saat mengirim.';
      await updateOutboxStatus(item.id, 'PENDING', msg, { incrementRetry: false, permanentFailure: false });
      void connectionManager.checkServerHealth();
      return 'RETRY_LATER';
    }
  }

  private setupBeforeUnloadProtection(): void {
    if (this.beforeUnloadHandler) return;

    // Must be strictly synchronous: browsers ignore preventDefault() called after an await.
    this.beforeUnloadHandler = (e: BeforeUnloadEvent) => {
      if (this.isProcessing || this.cachedUnsyncedCount > 0) {
        e.preventDefault();
        e.returnValue = '';
      }
    };

    window.addEventListener('beforeunload', this.beforeUnloadHandler);
  }
}

export const outboxWorker = new OutboxSyncWorker();
