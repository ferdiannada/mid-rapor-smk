import { useState, useEffect, useCallback, useRef } from 'react';
import {
  connectionManager,
  outboxWorker,
  getUnsyncedCount,
  getFailedOutbox,
  deleteOutboxItem,
  type OfflineSyncEvent,
  type OutboxItem,
  type SyncProgressDetail,
} from '../services/offline';

export interface UseOfflineSyncReturn {
  isOnline: boolean;
  unsyncedCount: number;
  failedItems: OutboxItem[];
  isSyncing: boolean;
  syncProgress: SyncProgressDetail | null;
  triggerSync: () => Promise<void>;
  discardOutboxItem: (id: string) => Promise<void>;
  checkConnection: () => Promise<boolean>;
}

export function useOfflineSync(): UseOfflineSyncReturn {
  const [isOnline, setIsOnline] = useState<boolean>(connectionManager.isOnline);
  const [unsyncedCount, setUnsyncedCount] = useState<number>(0);
  const [failedItems, setFailedItems] = useState<OutboxItem[]>([]);
  const [isSyncing, setIsSyncing] = useState<boolean>(false);
  const [syncProgress, setSyncProgress] = useState<SyncProgressDetail | null>(null);
  const clearProgressTimerRef = useRef<ReturnType<typeof setTimeout> | null>(null);

  useEffect(() => {
    const clearPendingProgressTimer = () => {
      if (clearProgressTimerRef.current !== null) {
        clearTimeout(clearProgressTimerRef.current);
        clearProgressTimerRef.current = null;
      }
    };

    const refreshOutboxState = () => {
      void getUnsyncedCount().then(setUnsyncedCount);
      void getFailedOutbox().then(setFailedItems);
    };

    refreshOutboxState();

    const unsubConnection = connectionManager.subscribe((online) => {
      setIsOnline(online);
    });

    const unsubOutbox = outboxWorker.subscribe((event: OfflineSyncEvent) => {
      setUnsyncedCount(event.unsyncedCount);
      void getFailedOutbox().then(setFailedItems);

      if (event.type === 'SYNC_STARTED' || event.type === 'SYNC_PROGRESS') {
        clearPendingProgressTimer();
        setIsSyncing(true);
        if (event.progress) setSyncProgress(event.progress);
      } else if (event.type === 'SYNC_COMPLETED') {
        clearPendingProgressTimer();
        setIsSyncing(false);
        if (event.progress) {
          setSyncProgress(event.progress);
          clearProgressTimerRef.current = setTimeout(() => {
            clearProgressTimerRef.current = null;
            setSyncProgress(null);
          }, 3000);
        } else {
          setSyncProgress(null);
        }
      } else if (event.type === 'QUEUE_UPDATED') {
        setIsSyncing(false);
        if (event.progress) {
          clearPendingProgressTimer();
          setSyncProgress(event.progress);
          clearProgressTimerRef.current = setTimeout(() => {
            clearProgressTimerRef.current = null;
            setSyncProgress(null);
          }, 3500);
        }
      }
    });

    return () => {
      clearPendingProgressTimer();
      unsubConnection();
      unsubOutbox();
    };
  }, []);

  const triggerSync = useCallback(async () => {
    setIsSyncing(true);
    try {
      await outboxWorker.flushQueue({ retryFailed: true });
    } finally {
      setIsSyncing(false);
      const [count, failed] = await Promise.all([getUnsyncedCount(), getFailedOutbox()]);
      setUnsyncedCount(count);
      setFailedItems(failed);
    }
  }, []);

  const discardOutboxItem = useCallback(async (id: string) => {
    await deleteOutboxItem(id);
    await outboxWorker.notifyQueueChanged();
  }, []);

  const checkConnection = useCallback(async () => {
    return connectionManager.checkServerHealth();
  }, []);

  return {
    isOnline,
    unsyncedCount,
    failedItems,
    isSyncing,
    syncProgress,
    triggerSync,
    discardOutboxItem,
    checkConnection,
  };
}
