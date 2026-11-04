import { useState, useEffect, useCallback } from 'react';
import {
  connectionManager,
  outboxWorker,
  getUnsyncedCount,
  type OfflineSyncEvent,
  type SyncProgressDetail,
} from '../services/offline';

export interface UseOfflineSyncReturn {
  isOnline: boolean;
  unsyncedCount: number;
  isSyncing: boolean;
  syncProgress: SyncProgressDetail | null;
  triggerSync: () => Promise<void>;
  checkConnection: () => Promise<boolean>;
}

export function useOfflineSync(): UseOfflineSyncReturn {
  const [isOnline, setIsOnline] = useState<boolean>(connectionManager.isOnline);
  const [unsyncedCount, setUnsyncedCount] = useState<number>(0);
  const [isSyncing, setIsSyncing] = useState<boolean>(false);
  const [syncProgress, setSyncProgress] = useState<SyncProgressDetail | null>(null);

  useEffect(() => {
    // 1. Initial count
    getUnsyncedCount().then(setUnsyncedCount);

    // 2. Subscribe to network status
    const unsubConnection = connectionManager.subscribe((online) => {
      setIsOnline(online);
    });

    // 3. Subscribe to outbox sync worker events
    const unsubOutbox = outboxWorker.subscribe((event: OfflineSyncEvent) => {
      setUnsyncedCount(event.unsyncedCount);
      if (event.type === 'SYNC_STARTED' || event.type === 'SYNC_PROGRESS') {
        setIsSyncing(true);
        if (event.progress) setSyncProgress(event.progress);
      } else if (event.type === 'SYNC_COMPLETED') {
        setIsSyncing(false);
        if (event.progress) {
          setSyncProgress(event.progress);
          // Beri jeda 3 detik agar user melihat 100% tuntas
          setTimeout(() => setSyncProgress(null), 3000);
        } else {
          setSyncProgress(null);
        }
      } else if (event.type === 'QUEUE_UPDATED') {
        setIsSyncing(false);
        if (event.progress) {
          setSyncProgress(event.progress);
          setTimeout(() => setSyncProgress(null), 3500);
        }
      }
    });

    return () => {
      unsubConnection();
      unsubOutbox();
    };
  }, []);

  const triggerSync = useCallback(async () => {
    setIsSyncing(true);
    try {
      await outboxWorker.flushQueue();
    } finally {
      setIsSyncing(false);
      const count = await getUnsyncedCount();
      setUnsyncedCount(count);
    }
  }, []);

  const checkConnection = useCallback(async () => {
    return connectionManager.checkServerHealth();
  }, []);

  return {
    isOnline,
    unsyncedCount,
    isSyncing,
    syncProgress,
    triggerSync,
    checkConnection,
  };
}
