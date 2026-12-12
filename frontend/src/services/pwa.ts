type UpdateListener = (needsRefresh: boolean) => void;

let needsRefreshState = false;
let applyUpdateFn: ((reloadPage?: boolean) => Promise<void>) | null = null;
const listeners = new Set<UpdateListener>();

export function registerPwaUpdateHandler(
  updater: (reloadPage?: boolean) => Promise<void>
): void {
  applyUpdateFn = updater;
}

export function notifyPwaUpdateAvailable(): void {
  needsRefreshState = true;
  listeners.forEach((listener) => listener(true));
}

export function dismissPwaUpdatePrompt(): void {
  needsRefreshState = false;
  listeners.forEach((listener) => listener(false));
}

export async function applyPwaUpdate(): Promise<void> {
  needsRefreshState = false;
  listeners.forEach((listener) => listener(false));
  if (applyUpdateFn) {
    await applyUpdateFn(true);
  } else {
    window.location.reload();
  }
}

export function subscribePwaUpdate(listener: UpdateListener): () => void {
  listeners.add(listener);
  if (needsRefreshState) {
    listener(true);
  }
  return () => {
    listeners.delete(listener);
  };
}
