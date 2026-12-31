// The profiles of the account and the playthroughs of the games (AD-25), as
// GET /v1/library gives them: read at the end of a status poll when the saves
// changed, never beside another request, and answered by every change. The
// Daemon decides everything; a change sends what the folders hold, then
// writes what is chosen, so it may take a while.
import { useCallback, useEffect, useRef, useState } from 'react';
import type { LibraryResult, LocalApi, StatusResult } from '../api/client';
import { errorCode, type Outcome } from './useDaemon';

export type LibraryChange = (run: (api: LocalApi) => Promise<LibraryResult>) => Promise<Outcome<LibraryResult>>;

export interface LibraryView {
  library: LibraryResult | null;
  /** A change is in progress: one at a time. */
  busy: boolean;
  change: LibraryChange;
  /** Reads the library when this status calls for it; never rejects. */
  follow(status: StatusResult): Promise<void>;
}

/** What makes the library worth another read: the saves and their states. */
export function librarySignature(status: StatusResult): string {
  return JSON.stringify(status.saves.map((s) => [s.key, s.bindings.map((b) => [b.adapter, b.state])]));
}

/** The library is read again after a status at least this often: another Device may have changed it. */
export const libraryRefreshMs = 60_000;

export function useLibrary(api: LocalApi, now: () => number = () => performance.now()): LibraryView {
  const [library, setLibrary] = useState<LibraryResult | null>(null);
  const [busy, setBusy] = useState(false);
  const running = useRef(false);
  const read = useRef<{ signature: string; at: number } | null>(null);
  const mounted = useRef(true);
  const clock = useRef(now);
  useEffect(() => {
    mounted.current = true;
    return () => {
      mounted.current = false;
    };
  }, []);

  const follow = useCallback(
    async (status: StatusResult) => {
      if (running.current) return;
      const signature = librarySignature(status);
      const at = clock.current();
      if (read.current?.signature === signature && at - read.current.at < libraryRefreshMs) return;
      read.current = { signature, at };
      try {
        const value = await api.library();
        // A change made meanwhile knows more than this read.
        if (mounted.current && !running.current) setLibrary(value);
      } catch {
        // An older Daemon has none: the games show without playthroughs.
      }
    },
    [api],
  );

  const change = useCallback<LibraryChange>(
    async (run) => {
      if (running.current) return { ok: false, code: 'busy' };
      running.current = true;
      setBusy(true);
      try {
        const value = await run(api);
        if (mounted.current) setLibrary(value);
        return { ok: true, value };
      } catch (err) {
        return { ok: false, code: errorCode(err) };
      } finally {
        running.current = false;
        read.current = null;
        if (mounted.current) setBusy(false);
      }
    },
    [api],
  );

  return { library, busy, change, follow };
}
