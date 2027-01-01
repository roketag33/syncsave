// The profiles of the account and the playthroughs of the games (AD-25), as
// GET /v1/library gives them: read after a status when the saves changed, and answered by every change. The
// Daemon decides everything; a change sends what the folders hold, then
// writes what is chosen, so it may take a while.
import { useCallback, useEffect, useRef, useState } from 'react';
import type { LibraryResult, LocalApi, OpenGameRequest, OpenGameResult, StatusResult } from '../api/client';
import { DaemonUnreachableError } from '../api/transport';
import { errorCode, type Outcome } from './useDaemon';

export type LibraryChange = (run: (api: LocalApi) => Promise<LibraryResult>) => Promise<Outcome<LibraryResult>>;

export interface LibraryView {
  library: LibraryResult | null;
  /** The Daemon answered once, even that it has no library (an older one). */
  answered: boolean;
  /** A change is in progress: one at a time. */
  busy: boolean;
  change: LibraryChange;
  /** Puts a save in place and opens its game, then reads the library again. */
  open(request: OpenGameRequest): Promise<Outcome<OpenGameResult>>;
  /** Reads the library again now; never rejects. */
  reload(): Promise<void>;
  /** Reads the library when this status calls for it, and says whether there is one; never rejects. */
  follow(status: StatusResult): Promise<boolean>;
}

/** What makes the library worth another read: the saves and their states. */
export function librarySignature(status: StatusResult): string {
  return JSON.stringify(status.saves.map((s) => [s.key, s.bindings.map((b) => [b.adapter, b.state])]));
}

/** The library is read again after a status at least this often: another Device may have changed it. */
export const libraryRefreshMs = 60_000;

export function useLibrary(api: LocalApi, now: () => number = () => performance.now()): LibraryView {
  const [library, setLibrary] = useState<LibraryResult | null>(null);
  const [answered, setAnswered] = useState(false);
  const [busy, setBusy] = useState(false);
  const running = useRef(false);
  const read = useRef<{ signature: string; at: number } | null>(null);
  const has = useRef(false);
  const mounted = useRef(true);
  const clock = useRef(now);
  useEffect(() => {
    mounted.current = true;
    return () => {
      mounted.current = false;
    };
  }, []);

  /** Reads the library; only a Daemon that does not answer leaves the question open. */
  const load = useCallback(async () => {
    let value: LibraryResult | null = null;
    try {
      value = await api.library();
    } catch (err) {
      if (err instanceof DaemonUnreachableError) return;
      // An older Daemon has none: the games show without their saves.
    }
    if (!mounted.current) return;
    setAnswered(true);
    has.current ||= value !== null;
    // A change made meanwhile knows more than this read.
    if (value !== null && !running.current) setLibrary(value);
  }, [api]);

  const follow = useCallback(
    async (status: StatusResult) => {
      if (running.current) return has.current;
      const signature = librarySignature(status);
      const at = clock.current();
      if (read.current?.signature === signature && at - read.current.at < libraryRefreshMs) return has.current;
      read.current = { signature, at };
      await load();
      return has.current;
    },
    [load],
  );

  /** One request at a time. */
  const alone = useCallback(async function alone<T>(run: () => Promise<T>): Promise<Outcome<T>> {
    if (running.current) return { ok: false, code: 'busy' };
    running.current = true;
    setBusy(true);
    try {
      return { ok: true, value: await run() };
    } catch (err) {
      return { ok: false, code: errorCode(err) };
    } finally {
      running.current = false;
      read.current = null;
      if (mounted.current) setBusy(false);
    }
  }, []);

  const change = useCallback<LibraryChange>(
    async (run) => {
      const outcome = await alone(() => run(api));
      if (outcome.ok && mounted.current) setLibrary(outcome.value);
      return outcome;
    },
    [alone, api],
  );

  const open = useCallback(
    async (request: OpenGameRequest) => {
      const outcome = await alone(() => api.openGame(request));
      // Whatever became of it, the save asked may be in place now.
      if (outcome.ok || outcome.code !== 'busy') await load();
      return outcome;
    },
    [alone, api, load],
  );

  return { library, answered, busy, change, open, reload: load, follow };
}
