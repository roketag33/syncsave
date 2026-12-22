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

/** SaveKey of the contract: the logical Save. */
export interface SaveKey {
  system: string;
  title_id: string;
  format_family: string;
  slot: string;
}

/** An item of SyncResult (localapi-v1.yaml); only the fields the plugin reads. */
export interface SyncItem {
  key?: SaveKey;
  adapter: string;
  state: string;
  cause?: string;
  action?: string;
  version_id?: string;
  head?: string;
  conflict_id?: string;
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

/** StatusBinding (subset). */
export interface StatusBinding {
  adapter: string;
  display_name?: string;
  state: string;
  cause?: string;
}

/** StatusSave (subset): no key when the Adapter left the catalogue. */
export interface StatusSave {
  key?: SaveKey;
  bindings: StatusBinding[];
  conflict?: { conflict_id?: string; versions: Array<{ version_id: string; adapter: string }> };
}

/** Session (subset): oldest first in StatusResult. */
export interface StatusSession {
  adapter: string;
}

/**
 * LicenceStatus (story 7.2, story 5.3): what the Daemon knows of the licence.
 * The days of trial left and the end of the hosted option are counted by the
 * Daemon on the latest time of the Service seen, never by the plugin (INV-16).
 */
export interface LicenceStatus {
  checked?: boolean;
  upload_suspended?: boolean;
  cause?: string;
  licence_state?: string;
  expires_at?: string | null;
  upload_until?: string | null;
  hosting_until?: string | null;
  trial_days_left?: number | null;
  hosting_ended?: boolean;
  hosting_kept_until?: string | null;
}

/** StatusResult (subset). */
export interface StatusResult {
  enrolled: boolean;
  saves: StatusSave[];
  sessions?: StatusSession[] | null;
  offline?: boolean;
  licence?: LicenceStatus | null;
  /** Story 5.4; absent from an older Daemon, and when nothing is downloaded. */
  update_progress?: UpdateProgress | null;
}

/** UpdateProgress: the download of an update in progress (story 5.4). */
export interface UpdateProgress {
  version: string;
  received_bytes: number;
  size_bytes: number;
}

/**
 * UpdateResult as the backend hands it (story 5.4): the fields of the local
 * API that are texts, the version of the plugin, and what the backend saw.
 */
export interface UpdateResult {
  /** Those of the contract, "unsupported" (a Daemon without the operation) or "rolled_back". */
  state: string;
  code?: string;
  current_version?: string;
  available_version?: string;
  kind?: string;
  /** The short address of the download page of the Service. */
  download_url?: string;
  plugin_version?: string;
  /** "rolled_back": the Daemon of the plugin did not start when it was installed. */
  setup?: string;
  /** The new Daemon runs. */
  restarted?: boolean;
}

/** ConflictVersions: a Version of a Conflict; a field the Device does not know is null. */
export interface ConflictVersion {
  version_id: string;
  this_device: boolean;
  adapter: string;
  device_name: string;
  session_duration_ms: number | null;
  received_at: string | null;
  size_bytes: number | null;
  device_saved_at?: string | null;
  clock_doubtful?: boolean;
}

/** ConflictEntry: its Versions in the order of the Service (INV-16). */
export interface ConflictEntry {
  key: SaveKey;
  conflict_id: string;
  postponed: boolean;
  known_here: boolean;
  versions: ConflictVersion[];
}

export interface ConflictsResult {
  conflicts: ConflictEntry[] | null;
  offline: boolean;
}

/** HistoryEntry: a Version of the history, newest reception first. */
export interface HistoryEntry extends ConflictVersion {
  head: boolean;
  in_open_conflict: boolean;
}

export interface HistoryResult {
  key: SaveKey;
  versions: HistoryEntry[] | null;
}

export interface ResolveResult {
  chosen: string;
  head: string;
}

export interface RestoreResult {
  key?: SaveKey;
  version_id: string;
  head: string;
  sync?: SyncResult;
}

/** JoinStatus: the pairing of this Device. */
export interface JoinStatus {
  state: 'none' | 'waiting' | 'linked' | string;
  pairing_code?: string;
  expires_in_ms: number;
  server_url?: string;
  device_name?: string;
}

export interface AccountResult {
  device_name: string;
}

export interface PairResult {
  device_name: string;
  device_type: string;
}

/** PurchaseLink and AccountLink: an address with a single-use reference, never logged. */
export interface LinkResult {
  url: string;
  expires_at: string | null;
}

/** What the backend makes of POST /v1/sync for "Download my saves" (story 5.3). */
export interface RecoverCounts {
  /** Items whose received Version was written in the save folder. */
  written: number;
  /** Items whose version of this device stays (local_changes, upload_pending): never written over (INV-3). */
  kept: number;
  conflict: number;
  failed: number;
  /** Items whose emulator is open: nothing written, the Daemon writes at its closing. */
  waiting?: number;
  /** Items still behind (or unverified) without a write: tried again later. */
  missed?: number;
}

export interface Backend {
  linkShortcut(gameId: string): Promise<Outcome<ShortcutLink>>;
  /** timeoutS: how long the request may stay open, in seconds (the time left before the 10 s cap). */
  prepare(adapter: string, timeoutS: number): Promise<Outcome<SyncResult>>;
  finish(adapter: string): Promise<Outcome<SyncResult>>;
  sync(): Promise<Outcome<SyncCounts>>;
  // Story 5.2: one method per operation of the local API.
  status(): Promise<Outcome<StatusResult>>;
  conflicts(): Promise<Outcome<ConflictsResult>>;
  resolve(version: string): Promise<Outcome<ResolveResult>>;
  later(ref: string): Promise<Outcome<unknown>>;
  history(adapter: string, titleId: string): Promise<Outcome<HistoryResult>>;
  restore(adapter: string, titleId: string, version: string): Promise<Outcome<RestoreResult>>;
  createAccount(): Promise<Outcome<AccountResult>>;
  startJoin(): Promise<Outcome<JoinStatus>>;
  joinStatus(): Promise<Outcome<JoinStatus>>;
  cancelJoin(): Promise<Outcome<JoinStatus>>;
  pair(code: string): Promise<Outcome<PairResult>>;
  markFirstLaunch(): Promise<Outcome<unknown>>;
  // Story 5.3: the licence screen.
  purchaseLink(): Promise<Outcome<LinkResult>>;
  accountLink(): Promise<Outcome<LinkResult>>;
  recover(): Promise<Outcome<RecoverCounts>>;
  // Story 5.4: a check installs nothing; an apply answers once the new
  // Daemon runs, or once the previous one is back.
  updateCheck(): Promise<Outcome<UpdateResult>>;
  updateApply(): Promise<Outcome<UpdateResult>>;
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
  const status = callable<[], unknown>('status');
  const conflicts = callable<[], unknown>('conflicts');
  const resolve = callable<[string], unknown>('resolve');
  const later = callable<[string], unknown>('later');
  const history = callable<[string, string], unknown>('history');
  const restore = callable<[string, string, string], unknown>('restore');
  const createAccount = callable<[], unknown>('create_account');
  const startJoin = callable<[], unknown>('start_join');
  const joinStatus = callable<[], unknown>('join_status');
  const cancelJoin = callable<[], unknown>('cancel_join');
  const pair = callable<[string], unknown>('pair');
  const markFirstLaunch = callable<[], unknown>('mark_first_launch');
  const purchaseLink = callable<[], unknown>('purchase_link');
  const accountLink = callable<[], unknown>('account_link');
  const recover = callable<[], unknown>('recover');
  const updateCheck = callable<[], unknown>('update_check');
  const updateApply = callable<[], unknown>('update_apply');
  return {
    linkShortcut: (gameId) => guarded(() => link(gameId)),
    prepare: (adapter, timeoutS) => guarded(() => prepare(adapter, timeoutS, Math.round(wallNow() + timeoutS * 1000))),
    finish: (adapter) => guarded(() => finish(adapter)),
    sync: () => guarded(() => sync()),
    status: () => guarded(() => status()),
    conflicts: () => guarded(() => conflicts()),
    resolve: (version) => guarded(() => resolve(version)),
    later: (ref) => guarded(() => later(ref)),
    history: (adapter, titleId) => guarded(() => history(adapter, titleId)),
    restore: (adapter, titleId, version) => guarded(() => restore(adapter, titleId, version)),
    createAccount: () => guarded(() => createAccount()),
    startJoin: () => guarded(() => startJoin()),
    joinStatus: () => guarded(() => joinStatus()),
    cancelJoin: () => guarded(() => cancelJoin()),
    pair: (code) => guarded(() => pair(code)),
    markFirstLaunch: () => guarded(() => markFirstLaunch()),
    purchaseLink: () => guarded(() => purchaseLink()),
    accountLink: () => guarded(() => accountLink()),
    recover: () => guarded(() => recover()),
    updateCheck: () => guarded(() => updateCheck()),
    updateApply: () => guarded(() => updateApply()),
  };
}
