import { describe, expect, it } from 'vitest';

import { loadSimplePress, saveSimplePress, simplePressKey, type KeyValueStore } from './settings';

function memory(): KeyValueStore & { data: Map<string, string> } {
  const data = new Map<string, string>();
  return { data, getItem: (k) => data.get(k) ?? null, setItem: (k, v) => void data.set(k, v) };
}

describe('settings', () => {
  it('E05-REQ-58: holding A by default; the simple press is kept by the plugin', () => {
    const store = memory();
    expect(loadSimplePress(store)).toBe(false);
    expect(saveSimplePress(true, store)).toBe(true);
    expect(store.data.get(simplePressKey)).toBe('true');
    expect(simplePressKey).toBe('syncsave.decky.simple_press');
    expect(loadSimplePress(store)).toBe(true);
  });

  it('an unreadable store reads as holding', () => {
    const broken: KeyValueStore = {
      getItem: () => {
        throw new Error('denied');
      },
      setItem: () => {
        throw new Error('denied');
      },
    };
    expect(loadSimplePress(broken)).toBe(false);
    expect(saveSimplePress(true, broken)).toBe(false);
    expect(loadSimplePress(null)).toBe(false);
  });
});
