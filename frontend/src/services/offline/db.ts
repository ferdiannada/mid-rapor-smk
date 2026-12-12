import { openDB, deleteDB, type DBSchema, type IDBPDatabase } from 'idb';
import type { DraftRecord, OutboxItem, OutboxStatus, OfflineModule } from './types';

export interface MasterCacheRecord<T = unknown> {
  key: string;
  data: T;
  updatedAt: number;
}

export interface RaporOfflineDBSchema extends DBSchema {
  drafts: {
    key: string;
    value: DraftRecord;
    indexes: {
      'by_module': string;
      'by_teacher': string;
    };
  };
  outbox: {
    key: string;
    value: OutboxItem;
    indexes: {
      'by_status': string;
      'by_created': number;
    };
  };
  master_cache: {
    key: string;
    value: MasterCacheRecord;
  };
}

const LEGACY_DB_NAME = 'rapor_offline_db';
const DB_PREFIX = 'rapor_offline_db_u_';
const DB_VERSION = 2;

let activeUserId: string | null = null;
let activeDbName: string | null = null;
let dbPromise: Promise<IDBPDatabase<RaporOfflineDBSchema>> | null = null;
let legacyCleaned = false;

function readStoredUserId(): string | null {
  if (typeof window === 'undefined') return null;
  try {
    const raw = localStorage.getItem('rapor_user');
    if (!raw) return null;
    const parsed = JSON.parse(raw);
    return typeof parsed?.id === 'string' && parsed.id.trim() !== '' ? parsed.id.trim() : null;
  } catch {
    return null;
  }
}

function sanitizeDbSegment(userId: string): string {
  return userId.replace(/[^a-zA-Z0-9_-]/g, '_');
}

export function getActiveOfflineUserId(): string | null {
  if (activeUserId) return activeUserId;
  const stored = readStoredUserId();
  if (stored) {
    activeUserId = stored;
  }
  return activeUserId;
}

/**
 * Switches the active per-user IndexedDB namespace and closes any previous handle.
 * Prevents cross-user data/outbox leakage on shared school computers.
 */
export async function setActiveOfflineUser(userId: string | null): Promise<void> {
  const normalized = userId && userId.trim() !== '' ? userId.trim() : null;
  if (normalized === activeUserId && (normalized === null || activeDbName === `${DB_PREFIX}${sanitizeDbSegment(normalized)}`)) {
    return;
  }

  const prevPromise = dbPromise;
  dbPromise = null;
  activeDbName = null;
  activeUserId = normalized;

  if (prevPromise) {
    try {
      const prevDb = await prevPromise;
      prevDb.close();
    } catch {
      // Ignore close error on already-closed handle
    }
  }
}

/**
 * Removes legacy un-namespaced IndexedDB once so stale pre-isolation shared data cannot linger.
 */
export async function purgeLegacySharedOfflineDB(): Promise<void> {
  if (legacyCleaned || typeof indexedDB === 'undefined') return;
  legacyCleaned = true;
  try {
    await deleteDB(LEGACY_DB_NAME);
  } catch {
    // Non-fatal if blocked by another tab
  }
}

/**
 * Clears master_cache (PII lists like students/rombels/sheets) for the active user on logout,
 * while leaving user-isolated outbox/drafts intact under that user's own DB namespace.
 */
export async function clearActiveUserMasterCache(): Promise<void> {
  if (!getActiveOfflineUserId()) return;
  try {
    const db = await getOfflineDB();
    await db.clear('master_cache');
  } catch (err) {
    console.warn('[OfflineDB] Gagal membersihkan master cache saat logout:', err);
  }
}

export function getOfflineDB(): Promise<IDBPDatabase<RaporOfflineDBSchema>> {
  const userId = getActiveOfflineUserId();
  if (!userId) {
    return Promise.reject(new Error('Tidak ada pengguna aktif untuk penyimpanan offline.'));
  }

  const targetName = `${DB_PREFIX}${sanitizeDbSegment(userId)}`;
  if (!dbPromise || activeDbName !== targetName) {
    const prevPromise = dbPromise;
    activeDbName = targetName;
    if (prevPromise) {
      prevPromise.then((d) => d.close()).catch(() => {});
    }

    dbPromise = openDB<RaporOfflineDBSchema>(targetName, DB_VERSION, {
      upgrade(db) {
        if (!db.objectStoreNames.contains('drafts')) {
          const draftStore = db.createObjectStore('drafts', { keyPath: 'key' });
          draftStore.createIndex('by_module', 'module');
          draftStore.createIndex('by_teacher', 'teacherId');
        }

        if (!db.objectStoreNames.contains('outbox')) {
          const outboxStore = db.createObjectStore('outbox', { keyPath: 'id' });
          outboxStore.createIndex('by_status', 'status');
          outboxStore.createIndex('by_created', 'createdAt');
        }

        if (!db.objectStoreNames.contains('master_cache')) {
          db.createObjectStore('master_cache', { keyPath: 'key' });
        }
      },
    });
  }
  return dbPromise;
}

function generateUUID(): string {
  if (typeof crypto !== 'undefined' && crypto.randomUUID) {
    return crypto.randomUUID();
  }
  return 'xxxxxxxx-xxxx-4xxx-yxxx-xxxxxxxxxxxx'.replace(/[xy]/g, (c) => {
    const r = (Math.random() * 16) | 0;
    const v = c === 'x' ? r : (r & 0x3) | 0x8;
    return v.toString(16);
  });
}

// ----------------------------------------------------
// DRAFT STORE HELPERS (Single Composite Document per Form)
// ----------------------------------------------------

export async function getDraftRecord<T = unknown>(key: string): Promise<DraftRecord<T> | null> {
  if (!getActiveOfflineUserId()) return null;
  try {
    const db = await getOfflineDB();
    const record = await db.get('drafts', key);
    return record ? (record as DraftRecord<T>) : null;
  } catch (err) {
    console.error(`[OfflineDB] Gagal membaca draft record ${key}:`, err);
    return null;
  }
}

export async function getDraft<T = unknown>(key: string): Promise<T | null> {
  const record = await getDraftRecord<T>(key);
  return record ? record.data : null;
}

export async function saveDraft<T = unknown>(
  key: string,
  module: OfflineModule,
  data: T,
  meta?: { rombelId?: string; subjectId?: string; teacherId?: string }
): Promise<number> {
  const now = Date.now();
  if (!getActiveOfflineUserId()) return now;
  try {
    const db = await getOfflineDB();
    const record: DraftRecord<T> = {
      key,
      module,
      rombelId: meta?.rombelId || '',
      subjectId: meta?.subjectId,
      teacherId: meta?.teacherId || getActiveOfflineUserId() || undefined,
      data,
      updatedAt: now,
    };
    await db.put('drafts', record as unknown as DraftRecord);
  } catch (err) {
    console.error(`[OfflineDB] Gagal menyimpan draft ${key}:`, err);
  }
  return now;
}

export async function deleteDraft(key: string): Promise<void> {
  if (!getActiveOfflineUserId()) return;
  try {
    const db = await getOfflineDB();
    await db.delete('drafts', key);
  } catch (err) {
    console.error(`[OfflineDB] Gagal menghapus draft ${key}:`, err);
  }
}

/**
 * Deletes a draft atomically only if it has not been updated after `maxUpdatedAt`.
 * Prevents an older save/outbox flush from wiping newer local edits.
 */
export async function deleteDraftIfOlderOrEqual(key: string, maxUpdatedAt: number): Promise<boolean> {
  if (!getActiveOfflineUserId()) return false;
  try {
    const db = await getOfflineDB();
    const tx = db.transaction('drafts', 'readwrite');
    const existing = await tx.store.get(key);
    if (!existing) {
      await tx.done;
      return false;
    }
    if (existing.updatedAt <= maxUpdatedAt) {
      await tx.store.delete(key);
      await tx.done;
      return true;
    }
    await tx.done;
    return false;
  } catch (err) {
    console.error(`[OfflineDB] Gagal menghapus draft kondisional ${key}:`, err);
    return false;
  }
}

// ----------------------------------------------------
// OUTBOX STORE HELPERS (FIFO Queue for Batch Mutations)
// ----------------------------------------------------

export function resolveOutboxDraftKey(action: OutboxItem['action'], payload: unknown): string | undefined {
  const p = payload as Record<string, unknown> | null;
  if (!p) return undefined;
  if (action === 'SAVE_GRADES' && typeof p.rombel_id === 'string' && typeof p.subject_id === 'string') {
    return `grades:${p.rombel_id}:${p.subject_id}`;
  }
  if (action === 'SAVE_ATTENDANCE' && typeof p.rombel_id === 'string') {
    return `attendance:${p.rombel_id}:all`;
  }
  if (action === 'SAVE_WALI_NOTES' && typeof p.rombel_id === 'string') {
    return `notes:${p.rombel_id}:all`;
  }
  return undefined;
}

export async function enqueueOutbox<T = unknown>(params: {
  action: OutboxItem['action'];
  endpoint: string;
  method?: 'POST' | 'PUT';
  payload: T;
  draftKey?: string;
}): Promise<string> {
  const userId = getActiveOfflineUserId();
  if (!userId) {
    throw new Error('Sesi pengguna tidak ditemukan untuk antrean offline.');
  }
  const db = await getOfflineDB();
  const id = generateUUID();
  const idempotencyKey = generateUUID();
  const now = Date.now();

  const item: OutboxItem<T> = {
    id,
    idempotencyKey,
    userId,
    draftKey: params.draftKey || resolveOutboxDraftKey(params.action, params.payload),
    action: params.action,
    endpoint: params.endpoint,
    method: params.method || 'POST',
    payload: params.payload,
    status: 'PENDING',
    retryCount: 0,
    createdAt: now,
    updatedAt: now,
  };

  await db.put('outbox', item as unknown as OutboxItem);
  return id;
}

export async function getPendingOutbox(): Promise<OutboxItem[]> {
  if (!getActiveOfflineUserId()) return [];
  try {
    const db = await getOfflineDB();
    const index = db.transaction('outbox', 'readonly').store.index('by_status');
    const items = await index.getAll('PENDING');
    return items.sort((a, b) => a.createdAt - b.createdAt);
  } catch (err) {
    console.error('[OfflineDB] Gagal membaca outbox:', err);
    return [];
  }
}

export async function getFailedOutbox(): Promise<OutboxItem[]> {
  if (!getActiveOfflineUserId()) return [];
  try {
    const db = await getOfflineDB();
    const index = db.transaction('outbox', 'readonly').store.index('by_status');
    const items = await index.getAll('FAILED');
    return items.sort((a, b) => b.updatedAt - a.updatedAt);
  } catch (err) {
    console.error('[OfflineDB] Gagal membaca outbox gagal:', err);
    return [];
  }
}

/**
 * Resets stale SYNCING items (e.g., from a mid-flight browser crash or closed tab) back to PENDING.
 */
export async function recoverStaleSyncingOutbox(staleAfterMs = 2 * 60 * 1000): Promise<number> {
  if (!getActiveOfflineUserId()) return 0;
  try {
    const db = await getOfflineDB();
    const tx = db.transaction('outbox', 'readwrite');
    const syncingItems = await tx.store.index('by_status').getAll('SYNCING');
    const cutoff = Date.now() - staleAfterMs;
    let recovered = 0;

    for (const item of syncingItems) {
      if (item.updatedAt <= cutoff) {
        item.status = 'PENDING';
        item.updatedAt = Date.now();
        item.lastError = 'Dipulihkan otomatis setelah sesi sinkronisasi sebelumnya terputus.';
        await tx.store.put(item);
        recovered++;
      }
    }
    await tx.done;
    return recovered;
  } catch (err) {
    console.error('[OfflineDB] Gagal memulihkan item SYNCING stale:', err);
    return 0;
  }
}

/**
 * Requeues items blocked by 401 token expiration back to PENDING after successful in-place re-auth.
 */
export async function requeueAuthBlockedOutbox(): Promise<number> {
  if (!getActiveOfflineUserId()) return 0;
  try {
    const db = await getOfflineDB();
    const tx = db.transaction('outbox', 'readwrite');
    const [authBlocked, failedItems] = await Promise.all([
      tx.store.index('by_status').getAll('RETRY_AUTH'),
      tx.store.index('by_status').getAll('FAILED'),
    ]);

    let requeued = 0;
    const now = Date.now();

    for (const item of authBlocked) {
      item.status = 'PENDING';
      item.updatedAt = now;
      item.lastError = undefined;
      await tx.store.put(item);
      requeued++;
    }

    // Legacy compatibility: older sessions stored 401 failures as FAILED
    for (const item of failedItems) {
      if (!item.permanentFailure && item.lastError && /sesi|kedaluwarsa|401/i.test(item.lastError)) {
        item.status = 'PENDING';
        item.updatedAt = now;
        item.lastError = undefined;
        await tx.store.put(item);
        requeued++;
      }
    }

    await tx.done;
    return requeued;
  } catch (err) {
    console.error('[OfflineDB] Gagal mengantrekan ulang item RETRY_AUTH:', err);
    return 0;
  }
}

/**
 * Requeues non-permanent FAILED items when user explicitly clicks manual sync.
 */
export async function requeueRetryableFailedOutbox(): Promise<number> {
  if (!getActiveOfflineUserId()) return 0;
  try {
    const db = await getOfflineDB();
    const tx = db.transaction('outbox', 'readwrite');
    const failedItems = await tx.store.index('by_status').getAll('FAILED');
    let requeued = 0;
    const now = Date.now();

    for (const item of failedItems) {
      if (!item.permanentFailure) {
        item.status = 'PENDING';
        item.retryCount = 0;
        item.updatedAt = now;
        await tx.store.put(item);
        requeued++;
      }
    }
    await tx.done;
    return requeued;
  } catch (err) {
    console.error('[OfflineDB] Gagal mengantrekan ulang item FAILED:', err);
    return 0;
  }
}

export async function hasNewerOutboxForDraft(draftKey: string, afterCreatedAt: number): Promise<boolean> {
  if (!getActiveOfflineUserId() || !draftKey) return false;
  try {
    const db = await getOfflineDB();
    const all = await db.getAll('outbox');
    return all.some((item) => {
      const key = item.draftKey || resolveOutboxDraftKey(item.action, item.payload);
      return key === draftKey && item.createdAt > afterCreatedAt;
    });
  } catch {
    return false;
  }
}

export async function updateOutboxStatus(
  id: string,
  status: OutboxStatus,
  lastError?: string,
  options?: { incrementRetry?: boolean; permanentFailure?: boolean }
): Promise<void> {
  if (!getActiveOfflineUserId()) return;
  try {
    const db = await getOfflineDB();
    const tx = db.transaction('outbox', 'readwrite');
    const item = await tx.store.get(id);
    if (item) {
      item.status = status;
      item.updatedAt = Date.now();
      if (lastError !== undefined) {
        item.lastError = lastError;
      }
      if (options?.incrementRetry || status === 'FAILED') {
        item.retryCount += 1;
      }
      if (options?.permanentFailure !== undefined) {
        item.permanentFailure = options.permanentFailure;
      }
      await tx.store.put(item);
    }
    await tx.done;
  } catch (err) {
    console.error(`[OfflineDB] Gagal mengupdate status outbox ${id}:`, err);
  }
}

export async function deleteOutboxItem(id: string): Promise<void> {
  if (!getActiveOfflineUserId()) return;
  try {
    const db = await getOfflineDB();
    await db.delete('outbox', id);
  } catch (err) {
    console.error(`[OfflineDB] Gagal menghapus outbox ${id}:`, err);
  }
}

export async function getOutboxCounts(): Promise<{
  pending: number;
  syncing: number;
  retryAuth: number;
  failed: number;
  total: number;
}> {
  if (!getActiveOfflineUserId()) {
    return { pending: 0, syncing: 0, retryAuth: 0, failed: 0, total: 0 };
  }
  try {
    const db = await getOfflineDB();
    const index = db.transaction('outbox', 'readonly').store.index('by_status');
    const [pending, syncing, retryAuth, failed] = await Promise.all([
      index.count('PENDING'),
      index.count('SYNCING'),
      index.count('RETRY_AUTH'),
      index.count('FAILED'),
    ]);
    return {
      pending,
      syncing,
      retryAuth,
      failed,
      total: pending + syncing + retryAuth + failed,
    };
  } catch {
    return { pending: 0, syncing: 0, retryAuth: 0, failed: 0, total: 0 };
  }
}

export async function getUnsyncedCount(): Promise<number> {
  const counts = await getOutboxCounts();
  return counts.total;
}

// ----------------------------------------------------
// MASTER CACHE STORE HELPERS (Offline-Ready Data Store)
// ----------------------------------------------------

export async function saveMasterCache<T = unknown>(key: string, data: T): Promise<void> {
  if (!getActiveOfflineUserId()) return;
  try {
    const db = await getOfflineDB();
    const record: MasterCacheRecord<T> = {
      key,
      data,
      updatedAt: Date.now(),
    };
    await db.put('master_cache', record as unknown as MasterCacheRecord);
  } catch (err) {
    console.error(`[OfflineDB] Gagal menyimpan master cache ${key}:`, err);
  }
}

export async function getMasterCache<T = unknown>(key: string): Promise<T | null> {
  if (!getActiveOfflineUserId()) return null;
  try {
    const db = await getOfflineDB();
    const record = await db.get('master_cache', key);
    return record ? (record.data as T) : null;
  } catch (err) {
    console.error(`[OfflineDB] Gagal membaca master cache ${key}:`, err);
    return null;
  }
}

export async function getAllMasterCacheKeys(): Promise<string[]> {
  if (!getActiveOfflineUserId()) return [];
  try {
    const db = await getOfflineDB();
    return await db.getAllKeys('master_cache');
  } catch {
    return [];
  }
}
