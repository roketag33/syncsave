// The controller of the plugin in Game mode: the gate before a game starts
// (prepare), the end of a session (finish) and the catch-up on resume
// (sync). It knows Steam, the backend and the screen only through injected
// ports, and time only through injected timers, so that tests drive it with
// fake timers. It imitates the gate of the consoles
// (internal/client/console/gate.go): nothing during the first second, then
// a message; the game starts when the preparation ends or after 10 s, and
// never waits for a frozen Daemon.
import { guarded, unreachable, type Backend, type Outcome, type ShortcutLink, type SyncCounts, type SyncResult } from './backend';
import { createTranslator, defaultLanguage, type Lang, type Translate } from './i18n';
import { isShortcut, type ExitSignal, type LaunchSignal, type SteamPort, type Unsubscribe } from './steam';

/** How long the gate stays invisible (E05-REQ-14). */
export const gateShowAfterMs = 1_000;
/** How long the gate holds the game at most (E05-REQ-16). */
export const gateLimitMs = 10_000;
/** The prepare request closes this long before the cap. */
const prepareMarginMs = 500;
/** Below this time left, no prepare is sent: the game starts without it. */
const prepareFloorMs = 200;
/** A finish longer than this ends with a "synced" toast (E05-REQ-32). */
export const slowFinishMs = 30_000;
/** How long an exit of a closed session is still recognised as a duplicate. */
const closedMemoryMs = 60_000;

export interface Timers {
  setTimeout(fn: () => void, ms: number): unknown;
  clearTimeout(handle: unknown): void;
  /** Monotonic clock in milliseconds. */
  now(): number;
}

export interface Screen {
  /** Shows the non-interactive gate message; returns what closes it. */
  showModal(text: string): () => void;
  toast(text: string): void;
}

export interface ControllerDeps {
  backend: Backend;
  steam: SteamPort;
  screen: Screen;
  timers?: Timers;
}

const realTimers: Timers = {
  setTimeout: (fn, ms) => globalThis.setTimeout(fn, ms),
  clearTimeout: (handle) => globalThis.clearTimeout(handle as ReturnType<typeof globalThis.setTimeout>),
  now: () => globalThis.performance.now(),
};

type LinkState = { kind: 'pending' } | { kind: 'linked'; name: string } | { kind: 'unlinked' } | { kind: 'unknown' };

interface Session {
  gameId: string;
  link: LinkState;
  /** Settles when the link answer is known (never rejects). */
  linked: Promise<void>;
  /** Settles when the gate is over: prepare settled, or its 10 s cap. */
  ready: Promise<void>;
  /** A conflict seen at the gate: the game started on the Deck's save (E05-REQ-18). */
  conflict: boolean;
  /** The game runs: at once without a gate, else once run() was called. A
   *  held game cannot exit, so exit signals before it are not its own. */
  running: boolean;
  /** Starts a game the gate still holds (nothing once it started). */
  release: () => void;
}

/** The 32-bit app id of a 64-bit gameID: its high half, else the id itself. */
function appIdsOf(gameId: string): bigint[] {
  try {
    const id = BigInt(gameId);
    return [id >> 32n, id];
  } catch {
    return [];
  }
}

function matchesApp(gameId: string, appId: number): boolean {
  let app: bigint;
  try {
    app = BigInt(appId);
  } catch {
    return false;
  }
  return appIdsOf(gameId).some((id) => id === app && id !== 0n);
}

function hasState(result: Outcome<SyncResult>, state: string, cause?: string): boolean {
  if (!result.ok) return false;
  const items = Array.isArray(result.result?.items) ? result.result.items : [];
  return items.some((item) => item?.state === state && (cause === undefined || item.cause === cause));
}

export class Controller {
  private readonly backend: Backend;
  private readonly steam: SteamPort;
  private readonly screen: Screen;
  private readonly timers: Timers;
  private t: Translate = createTranslator(defaultLanguage);
  private readonly sessions = new Map<string, Session>();
  /** Recently closed sessions: gameID → when; their late exit signals are ignored. */
  private readonly closed = new Map<string, number>();
  private readonly unsubscribes: Unsubscribe[] = [];
  private readonly pending = new Set<unknown>();
  private syncing = false;
  private stopped = false;

  constructor(deps: ControllerDeps) {
    this.backend = deps.backend;
    this.steam = deps.steam;
    this.screen = deps.screen;
    this.timers = deps.timers ?? realTimers;
  }

  /** Subscribes to Steam at once, then picks the language of Steam (E05-REQ-09). */
  async start(): Promise<void> {
    this.unsubscribes.push(
      this.steam.onLaunch((signal) => this.safely(() => this.onLaunch(signal))),
      this.steam.onExit((signal) => this.safely(() => this.onExit(signal))),
      this.steam.onTerminate((gameId) => this.safely(() => this.onTerminate(gameId))),
      this.steam.onResume(() => this.safely(() => void this.onResume())),
    );
    let lang: Lang = defaultLanguage;
    try {
      lang = await this.steam.language();
    } catch {
      // English.
    }
    this.t = createTranslator(lang);
  }

  /** Starts every game a gate still holds, unsubscribes everything and drops the timers. */
  stop(): void {
    this.stopped = true;
    for (const session of this.sessions.values()) this.safely(session.release);
    for (const unsubscribe of this.unsubscribes.splice(0)) {
      try {
        unsubscribe();
      } catch {
        // Already gone.
      }
    }
    for (const handle of this.pending) this.timers.clearTimeout(handle);
    this.pending.clear();
  }

  private safely(fn: () => void): void {
    try {
      fn();
    } catch {
      // A plugin error never reaches Steam.
    }
  }

  private toast(key: string, args?: Readonly<Record<string, string | number>>): void {
    if (this.stopped) return;
    this.safely(() => this.screen.toast(this.t(key, args)));
  }

  private after(ms: number, fn: () => void): () => void {
    const handle = this.timers.setTimeout(() => {
      this.pending.delete(handle);
      this.safely(fn);
    }, ms);
    this.pending.add(handle);
    return () => {
      if (this.pending.delete(handle)) this.timers.clearTimeout(handle);
    };
  }

  // Launch.

  private onLaunch({ actionId, gameId }: LaunchSignal): void {
    // A launch signal for a game already in a session is a duplicate, or
    // the signal of our own run() (a relaunch): it passes untouched.
    // A Steam game (not a non-Steam shortcut) is never held nor linked.
    if (!isShortcut(gameId)) return;
    const held = this.sessions.get(gameId);
    if (held) {
      // Followup review: the player pressed Play again while the gate holds
      // the game; that new action is held too, or the game would start
      // while the Daemon may still write its save (INV-3). Our own run()
      // marks the session running before it signals.
      if (!held.running) this.steam.cancel(actionId);
      return;
    }
    this.closed.delete(gameId);
    const blocking = this.steam.canDelay();
    if (blocking) this.steam.cancel(actionId);
    this.gate(gameId, blocking);
  }

  private gate(gameId: string, blocking: boolean): void {
    let started = false;
    let settled = false;
    let closeModal: (() => void) | undefined;
    let endReady: () => void = () => {};
    const ready = new Promise<void>((resolve) => (endReady = resolve));
    let endLinked: () => void = () => {};
    const linked = new Promise<void>((resolve) => (endLinked = resolve));
    const signalAt = this.timers.now();
    const session: Session = {
      gameId,
      link: { kind: 'pending' },
      linked,
      ready,
      conflict: false,
      running: !blocking,
      release: () => startGame(),
    };
    this.sessions.set(gameId, session);

    const cancelShow = blocking
      ? this.after(gateShowAfterMs, () => {
          if (!started && !settled) closeModal = this.screen.showModal(this.t('gate.fetching'));
        })
      : () => {};
    const startGame = (): void => {
      cancelShow();
      if (closeModal) {
        const close = closeModal;
        closeModal = undefined;
        this.safely(close);
      }
      if (!blocking || started) return;
      started = true;
      session.running = true;
      this.safely(() => this.steam.run(gameId));
    };
    const cancelCap = this.after(gateLimitMs, () => {
      startGame();
      endReady();
    });

    const run = async (): Promise<void> => {
      const link = await guarded<ShortcutLink>(() => this.backend.linkShortcut(gameId));
      if (!link.ok) {
        session.link = { kind: 'unknown' };
        endLinked();
        settled = true;
        startGame();
        if (link.code === unreachable) this.toast('decky.toast.daemon_unreachable');
        return;
      }
      if (!link.result?.linked || typeof link.result.name !== 'string' || link.result.name === '') {
        // Not a game of SyncSave: no gate, no toast (E05-REQ-12).
        session.link = { kind: 'unlinked' };
        endLinked();
        settled = true;
        startGame();
        return;
      }
      const name = link.result.name;
      session.link = { kind: 'linked', name };
      endLinked();
      // The request closes before the cap: the Daemon writes nothing once
      // the game may have started. Followup review (INV-3): once the cap
      // started the game during a slow link, or when too little time is
      // left, no prepare is sent at all: a prepare after the start could
      // write the save under the game.
      const leftMs = gateLimitMs - (this.timers.now() - signalAt) - prepareMarginMs;
      if (started || leftMs < prepareFloorMs) {
        settled = true;
        startGame();
        return;
      }
      const prepared = await guarded<SyncResult>(() => this.backend.prepare(name, leftMs / 1000));
      const late = started;
      settled = true;
      startGame();
      if (hasState(prepared, 'conflict')) session.conflict = true;
      // Once the cap started the game, a late answer only records a conflict.
      if (late) return;
      if (!prepared.ok) {
        if (prepared.code === unreachable) this.toast('decky.toast.daemon_unreachable');
        return;
      }
      if (hasState(prepared, 'unverified', 'offline')) this.toast('gate.offline');
    };
    void run()
      .catch(() => {
        session.link = session.link.kind === 'pending' ? { kind: 'unknown' } : session.link;
        settled = true;
        startGame();
      })
      .finally(() => {
        endLinked();
        cancelCap();
        endReady();
      });
  }

  // Exit.

  private onExit({ appId }: ExitSignal): void {
    for (const gameId of this.recentlyClosed()) {
      if (matchesApp(gameId, appId)) return;
    }
    const open = [...this.sessions.values()].filter((s) => s.running);
    // Only an unknown app id (0) falls back on the only open session; any
    // other app id that matches no session is another game's.
    const session = open.find((s) => matchesApp(s.gameId, appId)) ?? (appId === 0 && open.length === 1 ? open[0] : undefined);
    if (session) void this.end(session);
  }

  private onTerminate(gameId: string): void {
    const session = this.sessions.get(gameId);
    if (session?.running) void this.end(session);
  }

  private recentlyClosed(): string[] {
    const now = this.timers.now();
    for (const [gameId, at] of this.closed) {
      if (now - at > closedMemoryMs) this.closed.delete(gameId);
    }
    return [...this.closed.keys()];
  }

  /** Ends a session once: the first exit signal removes it. */
  private async end(session: Session): Promise<void> {
    if (this.sessions.get(session.gameId) !== session) return;
    this.sessions.delete(session.gameId);
    this.closed.set(session.gameId, this.timers.now());
    try {
      await session.ready;
      const name = await this.nameOf(session);
      if (name === undefined) {
        if (session.conflict) this.toastConflict(session.gameId);
        return;
      }
      const begin = this.timers.now();
      const finished = await guarded<SyncResult>(() => this.backend.finish(name));
      const took = this.timers.now() - begin;
      this.toastFinish(finished, session, took);
    } catch {
      // Never reached: guarded() does not throw.
    }
  }

  /** The adapter of a session; asks again when the Daemon did not answer at launch. */
  private async nameOf(session: Session): Promise<string | undefined> {
    await session.linked;
    if (session.link.kind === 'linked') return session.link.name;
    if (session.link.kind !== 'unknown') return undefined;
    const link = await guarded<ShortcutLink>(() => this.backend.linkShortcut(session.gameId));
    if (link.ok && link.result?.linked && typeof link.result.name === 'string' && link.result.name !== '') {
      return link.result.name;
    }
    if (!link.ok && link.code === unreachable) this.toast('decky.toast.daemon_unreachable');
    return undefined;
  }

  /** "Two versions of {game}…", with the name Steam shows (EXPERIENCE.md). */
  private toastConflict(gameId: string): void {
    let game: string | undefined;
    try {
      game = this.steam.gameName(gameId);
    } catch {
      game = undefined;
    }
    this.toast('decky.toast.conflict_next_launch', { game: game ?? this.t('decky.game_fallback') });
  }

  /** At most one toast per exit: failed > conflict > pending > uploaded. */
  private toastFinish(result: Outcome<SyncResult>, session: Session, took: number): void {
    if (!result.ok && result.code === unreachable) {
      this.toast('decky.toast.daemon_unreachable');
    } else if (!result.ok || hasState(result, 'failed')) {
      this.toast('decky.toast.upload_failed');
    } else if (session.conflict || hasState(result, 'conflict')) {
      this.toastConflict(session.gameId);
    } else if (hasState(result, 'upload_pending')) {
      this.toast('decky.toast.upload_pending');
    } else if (took > slowFinishMs) {
      this.toast('decky.toast.uploaded');
    }
  }

  // Resume.

  private async onResume(): Promise<void> {
    if (this.syncing) return;
    this.syncing = true;
    try {
      const synced = await guarded<SyncCounts>(() => this.backend.sync());
      if (!synced.ok) {
        // INV-9: a catch-up that failed is always said.
        this.toast(synced.code === unreachable ? 'decky.toast.daemon_unreachable' : 'decky.toast.catchup_failed');
        return;
      }
      const sent = Number(synced.result?.sent) || 0;
      const failed = Number(synced.result?.failed) || 0;
      if (failed > 0) this.toast('decky.toast.catchup_failed');
      else if (sent > 0) this.toast('decky.toast.catchup', { n: sent });
    } finally {
      this.syncing = false;
    }
  }
}
