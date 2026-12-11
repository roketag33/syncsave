// The settings of the plugin. The Daemon has none for the interfaces: as on
// the desktop, they live in the local storage of the page [HYPOTHÈSE : the
// localStorage of the CEF of Steam, set from "Device and account"].

export interface KeyValueStore {
  getItem(key: string): string | null;
  setItem(key: string, value: string): void;
}

/** The simple press instead of holding A (E05-REQ-58). */
export const simplePressKey = 'syncsave.decky.simple_press';

/** The localStorage of the page, or null when it cannot be read. */
export function browserStore(): KeyValueStore | null {
  try {
    return typeof globalThis.localStorage === 'undefined' ? null : globalThis.localStorage;
  } catch {
    return null;
  }
}

/** Holding A is the default; anything unreadable reads as holding. */
export function loadSimplePress(store: KeyValueStore | null = browserStore()): boolean {
  try {
    return store?.getItem(simplePressKey) === 'true';
  } catch {
    return false;
  }
}

/** Keeps the setting; false when it could not be kept. */
export function saveSimplePress(value: boolean, store: KeyValueStore | null = browserStore()): boolean {
  if (!store) return false;
  try {
    store.setItem(simplePressKey, value ? 'true' : 'false');
    return true;
  } catch {
    return false;
  }
}
