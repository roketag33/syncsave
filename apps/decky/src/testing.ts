// Fakes shared by the tests: a SteamPort, a Backend and a screen that record
// what the controller does. Not bundled: only the tests import it.
import type {
  AccountResult,
  Backend,
  ConflictEntry,
  ConflictsResult,
  HistoryEntry,
  HistoryResult,
  JoinStatus,
  LinkResult,
  Outcome,
  PairResult,
  RecoverCounts,
  ResolveResult,
  RestoreResult,
  SaveKey,
  ShortcutLink,
  StatusResult,
  SyncCounts,
  SyncResult,
  UpdateResult,
} from './backend';
import type { Screen, Timers } from './controller';
import jsQR from 'jsqr';

import type { ConflictFlow } from './model/conflicts';
import { qrSide, quietZone } from './model/qr';
import type { Lang } from './i18n';
import type { ExitSignal, LaunchSignal, SteamPort } from './steam';

export interface Deferred<T> {
  promise: Promise<T>;
  resolve(value: T): void;
  reject(reason: unknown): void;
}

export function deferred<T>(): Deferred<T> {
  let resolve!: (value: T) => void;
  let reject!: (reason: unknown) => void;
  const promise = new Promise<T>((res, rej) => {
    resolve = res;
    reject = rej;
  });
  return { promise, resolve, reject };
}

export class FakeSteam implements SteamPort {
  readonly calls: string[] = [];
  delay: boolean;
  lang: Lang;
  echoRun = true;
  names = new Map<string, string>();
  private launchCb?: (signal: LaunchSignal) => void;
  private exitCb?: (signal: ExitSignal) => void;
  private terminateCb?: (gameId: string) => void;
  private resumeCb?: () => void;

  constructor(delay = true, lang: Lang = 'en') {
    this.delay = delay;
    this.lang = lang;
  }

  onLaunch(cb: (signal: LaunchSignal) => void) {
    this.launchCb = cb;
    return () => (this.launchCb = undefined);
  }
  canDelay() {
    return this.delay;
  }
  cancel(actionId: number) {
    this.calls.push(`cancel:${actionId}`);
  }
  run(gameId: string) {
    this.calls.push(`run:${gameId}`);
    // Steam signals the launch again for our own run().
    if (this.echoRun) this.launchCb?.({ actionId: 1000, gameId });
  }
  onExit(cb: (signal: ExitSignal) => void) {
    this.exitCb = cb;
    return () => (this.exitCb = undefined);
  }
  onTerminate(cb: (gameId: string) => void) {
    this.terminateCb = cb;
    return () => (this.terminateCb = undefined);
  }
  onResume(cb: () => void) {
    this.resumeCb = cb;
    return () => (this.resumeCb = undefined);
  }
  gameName(gameId: string) {
    return this.names.get(gameId);
  }
  async language() {
    return this.lang;
  }

  launch(gameId: string, actionId = 1) {
    this.launchCb?.({ actionId, gameId });
  }
  exit(appId: number) {
    this.exitCb?.({ appId });
  }
  terminate(gameId: string) {
    this.terminateCb?.(gameId);
  }
  resume() {
    this.resumeCb?.();
  }
  subscribed() {
    return [this.launchCb, this.exitCb, this.terminateCb, this.resumeCb].filter(Boolean).length;
  }
}

type Answer<T> = Outcome<T> | Promise<Outcome<T>> | (() => Outcome<T> | Promise<Outcome<T>>);

function answer<T>(a: Answer<T>): Promise<Outcome<T>> {
  return Promise.resolve(typeof a === 'function' ? a() : a);
}

export class FakeBackend implements Backend {
  readonly calls: string[] = [];
  link: (gameId: string) => Answer<ShortcutLink> = (gameId) => ({ ok: true, result: linked(gameId, 'dolphin') });
  prepareAnswer: (adapter: string) => Answer<SyncResult> = () => ok([]);
  finishAnswer: (adapter: string) => Answer<SyncResult> = () => ok([]);
  syncAnswer: () => Answer<SyncCounts> = () => ({ ok: true, result: { sent: 0, failed: 0, pending: 0 } });
  statusAnswer: () => Answer<StatusResult> = () => ({ ok: true, result: { enrolled: true, saves: [], sessions: [] } });
  conflictsAnswer: () => Answer<ConflictsResult> = () => ({ ok: true, result: { conflicts: [], offline: false } });
  resolveAnswer: (version: string) => Answer<ResolveResult> = (version) => ({ ok: true, result: { chosen: version, head: version } });
  laterAnswer: (ref: string) => Answer<unknown> = () => ({ ok: true, result: { conflicts: [] } });
  historyAnswer: (adapter: string, titleId: string) => Answer<HistoryResult> = (_a, titleId) => ({
    ok: true,
    result: { key: { system: 'gc', title_id: titleId, format_family: 'gci', slot: '' }, versions: [] },
  });
  restoreAnswer: (adapter: string, titleId: string, version: string) => Answer<RestoreResult> = (_a, _t, version) => ({
    ok: true,
    result: { version_id: version, head: version },
  });
  accountAnswer: () => Answer<AccountResult> = () => ({ ok: true, result: { device_name: 'Steam Deck' } });
  startJoinAnswer: () => Answer<JoinStatus> = () => ({
    ok: true,
    result: { state: 'waiting', pairing_code: '7K4M-Q2XD', expires_in_ms: 600_000, server_url: 'https://sync.example.test' },
  });
  /** A join started and not cancelled: GET /v1/join answers waiting, else none. */
  joinStarted = false;
  joinStatusAnswer: () => Answer<JoinStatus> = () =>
    this.joinStarted
      ? { ok: true, result: { state: 'waiting', pairing_code: '7K4M-Q2XD', expires_in_ms: 599_000 } }
      : { ok: true, result: { state: 'none', expires_in_ms: 0 } };
  cancelJoinAnswer: () => Answer<JoinStatus> = () => ({ ok: true, result: { state: 'none', expires_in_ms: 0 } });
  pairAnswer: (code: string) => Answer<PairResult> = () => ({ ok: true, result: { device_name: 'Living room PC', device_type: 'pc' } });
  firstLaunchAnswer: () => Answer<unknown> = () => ({ ok: true, result: {} });
  purchaseAnswer: () => Answer<LinkResult> = () => ({ ok: true, result: { url: purchaseUrl, expires_at: '2026-12-11T13:00:00Z' } });
  accountLinkAnswer: () => Answer<LinkResult> = () => ({ ok: true, result: { url: accountUrl, expires_at: '2026-12-11T12:15:00Z' } });
  recoverAnswer: () => Answer<RecoverCounts> = () => ({ ok: true, result: { written: 0, kept: 0, conflict: 0, failed: 0 } });

  updateCheckAnswer: () => Answer<UpdateResult> = () => ({ ok: true, result: { state: 'up_to_date' } });
  updateApplyAnswer: () => Answer<UpdateResult> = () => ({ ok: true, result: { state: 'up_to_date' } });

  updateCheck() {
    this.calls.push('updateCheck');
    return answer(this.updateCheckAnswer());
  }
  updateApply() {
    this.calls.push('updateApply');
    return answer(this.updateApplyAnswer());
  }
  status() {
    this.calls.push('status');
    return answer(this.statusAnswer());
  }
  conflicts() {
    this.calls.push('conflicts');
    return answer(this.conflictsAnswer());
  }
  resolve(version: string) {
    this.calls.push(`resolve:${version}`);
    return answer(this.resolveAnswer(version));
  }
  later(ref: string) {
    this.calls.push(`later:${ref}`);
    return answer(this.laterAnswer(ref));
  }
  history(adapter: string, titleId: string) {
    this.calls.push(`history:${adapter}:${titleId}`);
    return answer(this.historyAnswer(adapter, titleId));
  }
  restore(adapter: string, titleId: string, version: string) {
    this.calls.push(`restore:${adapter}:${titleId}:${version}`);
    return answer(this.restoreAnswer(adapter, titleId, version));
  }
  createAccount() {
    this.calls.push('createAccount');
    return answer(this.accountAnswer());
  }
  startJoin() {
    this.calls.push('startJoin');
    this.joinStarted = true;
    return answer(this.startJoinAnswer());
  }
  joinStatus() {
    this.calls.push('joinStatus');
    return answer(this.joinStatusAnswer());
  }
  cancelJoin() {
    this.calls.push('cancelJoin');
    this.joinStarted = false;
    return answer(this.cancelJoinAnswer());
  }
  pair(code: string) {
    this.calls.push(`pair:${code}`);
    return answer(this.pairAnswer(code));
  }
  markFirstLaunch() {
    this.calls.push('markFirstLaunch');
    return answer(this.firstLaunchAnswer());
  }
  purchaseLink() {
    this.calls.push('purchaseLink');
    return answer(this.purchaseAnswer());
  }
  accountLink() {
    this.calls.push('accountLink');
    return answer(this.accountLinkAnswer());
  }
  recover() {
    this.calls.push('recover');
    return answer(this.recoverAnswer());
  }

  linkShortcut(gameId: string) {
    this.calls.push(`link:${gameId}`);
    return answer(this.link(gameId));
  }
  /** The timeouts prepare received, in seconds. */
  readonly prepareTimeouts: number[] = [];
  prepare(adapter: string, timeoutS: number) {
    this.prepareTimeouts.push(timeoutS);
    this.calls.push(`prepare:${adapter}`);
    return answer(this.prepareAnswer(adapter));
  }
  finish(adapter: string) {
    this.calls.push(`finish:${adapter}`);
    return answer(this.finishAnswer(adapter));
  }
  sync() {
    this.calls.push('sync');
    return answer(this.syncAnswer());
  }
}

/** Synthetic links of story 5.3: a single-use reference in the query. */
export const purchaseUrl = 'https://sync.example/buy?ref=spr_' + 'A'.repeat(43);
export const accountUrl = 'https://sync.example/account/open?t=sal_' + 'B'.repeat(43);

export function linked(gameId: string, name: string): ShortcutLink {
  return { game_id: gameId, linked: true, adapter: name, adapters: [name], name };
}

export function notLinked(gameId: string): ShortcutLink {
  return { game_id: gameId, linked: false, adapter: '', adapters: [], name: '' };
}

export function ok(items: Array<{ state: string; cause?: string }>): Outcome<SyncResult> {
  return { ok: true, result: { items: items.map((i) => ({ adapter: 'dolphin', ...i })) } };
}

export class FakeScreen implements Screen {
  readonly toasts: string[] = [];
  readonly modals: string[] = [];
  /** The conflict modals shown, in turn. */
  readonly flows: ConflictFlow[] = [];
  open = 0;
  /** The most modals open at once (gate message and conflict modal). */
  maxOpen = 0;
  /** What the screen does when a conflict modal opens (the test drives it). */
  onConflicts: (flow: ConflictFlow) => void = () => {};
  showModal(text: string) {
    this.modals.push(text);
    this.opened();
    return () => {
      this.open--;
    };
  }
  toast(text: string) {
    this.toasts.push(text);
  }
  showConflicts(flow: ConflictFlow) {
    this.flows.push(flow);
    this.opened();
    void flow.finished.then(() => {
      this.open--;
    });
    this.onConflicts(flow);
  }
  private opened() {
    this.open++;
    this.maxOpen = Math.max(this.maxOpen, this.open);
  }
}

/** A clock and timers the test moves by hand (monotonic, from 0). */
export class ManualTimers implements Timers {
  private time = 0;
  private seq = 0;
  private readonly due = new Map<number, { at: number; fn: () => void }>();
  setTimeout(fn: () => void, ms: number) {
    const id = ++this.seq;
    this.due.set(id, { at: this.time + ms, fn });
    return id;
  }
  clearTimeout(handle: unknown) {
    this.due.delete(handle as number);
  }
  now() {
    return this.time;
  }
  /** Moves the clock by ms, running each timer that falls due, in order. */
  advance(ms: number) {
    const end = this.time + ms;
    for (;;) {
      let next: [number, { at: number; fn: () => void }] | undefined;
      for (const entry of this.due) if (entry[1].at <= end && (!next || entry[1].at < next[1].at)) next = entry;
      if (!next) break;
      this.due.delete(next[0]);
      this.time = next[1].at;
      next[1].fn();
    }
    this.time = end;
  }
  pending() {
    return this.due.size;
  }
}

/** Lets pending promises run (no timer moves). */
export async function flush(times = 10): Promise<void> {
  for (let i = 0; i < times; i++) await Promise.resolve();
}

const hex = (c: string) => `sha256:${c.repeat(64)}`;

export const versionIds = { deck: hex('a'), pc: hex('b'), third: hex('c') } as const;

export function gameKey(titleId = 'GALE01'): SaveKey {
  return { system: 'gc', title_id: titleId, format_family: 'gci', slot: '' };
}

/** A Conflict of two Versions: the Deck's (not sent) and the PC's (received). */
export function conflictEntry(over: Partial<ConflictEntry> = {}, n = 1): ConflictEntry {
  return {
    key: gameKey(),
    conflict_id: `0000000${n}-0000-4000-8000-000000000000`,
    postponed: false,
    known_here: true,
    versions: [
      {
        version_id: hex(String.fromCharCode(97 + ((2 * n) % 6))),
        this_device: false,
        adapter: '',
        device_name: 'Living room PC',
        session_duration_ms: 6_900_000,
        received_at: '2026-12-09T21:14:00Z',
        size_bytes: 32_768,
        device_saved_at: '2026-12-09T21:10:00Z',
        clock_doubtful: true,
      },
      {
        version_id: hex(String.fromCharCode(98 + ((2 * n) % 6))),
        this_device: true,
        adapter: 'dolphin',
        device_name: 'Steam Deck',
        session_duration_ms: 2_400_000,
        received_at: null,
        size_bytes: 30_720,
        device_saved_at: '2026-12-10T08:00:00Z',
      },
    ],
    ...over,
  };
}

/** Timers on the (faked) globals, read at call time. */
export const globalTimers: Timers = {
  setTimeout: (fn, ms) => setTimeout(fn, ms),
  clearTimeout: (handle) => clearTimeout(handle as ReturnType<typeof setTimeout>),
  now: () => Date.now(),
};

/** Seven Saves of the Deck, one of them failed with write_error (synthetic data). */
export function sevenSaves(): StatusResult {
  const save = (title: string, adapter: string, state: string, cause?: string) => ({
    key: { system: 'gc', title_id: title, format_family: 'gci', slot: '' },
    bindings: [{ adapter, display_name: adapter === 'dolphin' ? 'Dolphin' : undefined, state, ...(cause ? { cause } : {}) }],
  });
  return {
    enrolled: true,
    saves: [
      save('GAME01', 'dolphin', 'up_to_date'),
      save('GAME02', 'retroarch', 'local_changes'),
      save('GAME03', 'pcsx2', 'failed', 'write_error'),
      save('GAME04', 'dolphin', 'behind'),
      save('GAME05', 'ppsspp', 'up_to_date'),
      save('GAME06', 'duckstation', 'upload_pending'),
      save('GAME07', 'melonds', 'unverified'),
    ],
    sessions: [{ adapter: 'melonds' }, { adapter: 'ppsspp' }],
  };
}

/** Three Versions of a history, newest reception first; their device dates out of order. */
export function threeVersions(): HistoryEntry[] {
  const v = (c: string, received: string, saved: string, head: boolean) => ({
    version_id: `sha256:${c.repeat(64)}`,
    this_device: false,
    adapter: 'dolphin',
    device_name: 'Living room PC',
    session_duration_ms: 3_600_000,
    received_at: received,
    size_bytes: 2048,
    device_saved_at: saved,
    head,
    in_open_conflict: false,
  });
  return [
    v('1', '2026-12-09T20:00:00Z', '2026-12-01T10:00:00Z', true),
    v('2', '2026-12-08T20:00:00Z', '2026-12-09T23:00:00Z', false),
    v('3', '2026-12-07T20:00:00Z', '2026-11-20T08:00:00Z', false),
  ];
}

/** Draws the modules as the component does (black on white, quiet zone), scale px per module, and decodes them. */
export function decodeQr(modules: boolean[][], scale = 4): string | undefined {
  const side = qrSide(modules) * scale;
  const data = new Uint8ClampedArray(side * side * 4).fill(255);
  modules.forEach((row, r) =>
    row.forEach((dark, c) => {
      if (!dark) return;
      for (let y = 0; y < scale; y++) {
        for (let x = 0; x < scale; x++) {
          const i = (((r + quietZone) * scale + y) * side + (c + quietZone) * scale + x) * 4;
          data[i] = data[i + 1] = data[i + 2] = 0;
        }
      }
    }),
  );
  return jsQR(data, side, side)?.data;
}
