// The Python backend of the plugin (main.py) as the controller sees it. The
// backend talks to the local API of the Daemon (contracts/localapi); it
// answers {ok: true, result} or {ok: false, code}, code being "unreachable"
// or the problem code of the Daemon.

export type Outcome<T> = { ok: true; result: T } | { ok: false; code: string };

export const unreachable = 'unreachable';

/** POST /v1/shortcuts/resolve. */
export interface ShortcutLink {
  game_id: string;
  linked: boolean;
  adapter: string;
  adapters: string[];
  /** What to pass to prepare and finish. */
  name: string;
}

/** An item of SyncResult (localapi-v1.yaml); only the fields the plugin reads. */
export interface SyncItem {
  adapter: string;
  state: string;
  cause?: string;
  action?: string;
  version_id?: string;
  head?: string;
}

export interface SyncResult {
  items: SyncItem[];
}

/** What the backend makes of POST /v1/sync, counted by the upload queue. */
export interface SyncCounts {
  sent: number;
  failed: number;
  pending: number;
}

export interface Backend {
  linkShortcut(gameId: string): Promise<Outcome<ShortcutLink>>;
  /** timeoutS: how long the request may stay open, in seconds (the time left before the 10 s cap). */
  prepare(adapter: string, timeoutS: number): Promise<Outcome<SyncResult>>;
  finish(adapter: string): Promise<Outcome<SyncResult>>;
  sync(): Promise<Outcome<SyncCounts>>;
}

type Callable = <Args extends unknown[], R>(route: string) => (...args: Args) => Promise<R>;

/** Anything not shaped as an Outcome counts as an unreachable backend. */
function normalize<T>(value: unknown): Outcome<T> {
  if (value && typeof value === 'object' && 'ok' in value) {
    const v = value as { ok: unknown; result?: unknown; code?: unknown };
    if (v.ok === true) return { ok: true, result: v.result as T };
    if (v.ok === false && typeof v.code === 'string' && v.code !== '') return { ok: false, code: v.code };
  }
  return { ok: false, code: unreachable };
}

/** Calls fn; a throw or a rejection becomes {ok: false, code: "unreachable"}. */
export async function guarded<T>(fn: () => Promise<unknown>): Promise<Outcome<T>> {
  try {
    return normalize<T>(await fn());
  } catch {
    return { ok: false, code: unreachable };
  }
}

/**
 * The Backend on the callable of @decky/api. wallNow is the system clock in
 * milliseconds since the epoch (Date.now by default).
 *
 * Followup review (INV-3): prepare also sends the moment its request must be
 * closed by, on the system clock that the Python backend shares on the same
 * device. A call that waited in Decky before reaching Python (a busy or
 * frozen backend) then opens no request after the game may have started.
 * [HYPOTHÈSE : the system clock only shortens the timeout, never lengthens
 * it; a clock that jumps forward skips the prepare, which is safe.]
 */
export function createBackend(callable: Callable, wallNow: () => number = () => Date.now()): Backend {
  const link = callable<[string], unknown>('link_shortcut');
  const prepare = callable<[string, number, number], unknown>('prepare');
  const finish = callable<[string], unknown>('finish');
  const sync = callable<[], unknown>('sync');
  return {
    linkShortcut: (gameId) => guarded(() => link(gameId)),
    prepare: (adapter, timeoutS) => guarded(() => prepare(adapter, timeoutS, Math.round(wallNow() + timeoutS * 1000))),
    finish: (adapter) => guarded(() => finish(adapter)),
    sync: () => guarded(() => sync()),
  };
}
