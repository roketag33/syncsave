// The controller of the plugin in Game mode: the gate before a game starts
// (prepare), the end of a session (finish) and the catch-up on resume
// (sync). It knows Steam, the backend and the screen only through injected
// ports, and time only through injected timers, so that tests drive it with
// fake timers. It imitates the gate of the consoles
// (internal/client/console/gate.go): nothing during the first second, then
// a message; the game starts when the preparation ends or after 10 s, and
// never waits for a frozen Daemon.
//
// Story 5.2: a conflict the gate finds opens the conflict modal before the
// game (E05-REQ-48); in the fallback mode, a conflict at the exit opens the
// same modal (E05-REQ-20). Every conflict modal goes through decide(), which
// never opens one over another.
import {
  guarded,
  unreachable,
  type Backend,
  type ConflictEntry,
  type ConflictsResult,
  type Outcome,
  type ShortcutLink,
  type StatusResult,
  type SyncCounts,
  type SyncItem,
  type SyncResult,
} from './backend';
import { createTranslator, defaultLanguage, type Lang, type Translate } from './i18n';
import { ConflictFlow, matchConflicts, resolvable, type ConflictMode, type FlowResult } from './model/conflicts';
import { emulatorNames } from './model/format';
import { hasLicenceCause } from './model/licence';
import { isShortcut, type ExitSignal, type LaunchSignal, type SteamPort, type Unsubscribe } from './steam';
import { realTimers, type Timers } from './timers';

export type { Timers } from './timers';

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

export interface Screen {
  /** Shows the non-interactive gate message; returns what closes it. */
  showModal(text: string): () => void;
  toast(text: string): void;
  /** Shows the conflict modal of flow; it closes once flow.finished settles. */
  showConflicts(flow: ConflictFlow): void;
}

export interface ControllerDeps {
  backend: Backend;
  steam: SteamPort;
  screen: Screen;
  timers?: Timers;
  /** The simple press of the settings (E05-REQ-58), read at each modal. */
  simplePress?: () => boolean;
}

type LinkState = { kind: 'pending' } | { kind: 'linked'; name: string } | { kind: 'unlinked' } | { kind: 'unknown' };

interface Session {
  gameId: string;
  link: LinkState;
  /** Settles when the link answer is known (never rejects). */
  linked: Promise<void>;
  /** Settles when the gate is over: prepare settled, or its 10 s cap. */
  ready: Promise<void>;
  /** A conflict seen at the gate and left open: the game started on the Deck's save (E05-REQ-18). */
  conflict: boolean;
  /** The gate holds the game (false: the fallback mode, the game runs at once). */
  blocking: boolean;
  /** The items in conflict the prepare answered, to find their Conflicts at the exit. */
  items: SyncItem[];
  /** The game runs: at once without a gate, else once run() was called. A
   *  held game cannot exit, so exit signals before it are not its own. */
  running: boolean;
  /** The gate is over: ready settled. */
  gateOver: boolean;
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

function itemsOf(result: Outcome<SyncResult>): SyncItem[] {
  if (!result.ok) return [];
  const items = Array.isArray(result.result?.items) ? result.result.items : [];
  return items.filter((item): item is SyncItem => Boolean(item) && typeof item === 'object');
}

function hasState(result: Outcome<SyncResult>, state: string, cause?: string): boolean {
  return itemsOf(result).some((item) => item.state === state && (cause === undefined || item.cause === cause));
}

export class Controller {
  private readonly backend: Backend;
  private readonly steam: SteamPort;
  private readonly screen: Screen;
  private readonly timers: Timers;
  private readonly simplePress: () => boolean;
  private t: Translate = createTranslator(defaultLanguage);
  private lang: Lang = defaultLanguage;
  /** Display names of the emulators, as the panel last read them. */
  private names: ReadonlyMap<string, string> = new Map();
  /** The conflict modal shown, if any: never a modal over a modal. */
  private flow: ConflictFlow | undefined;
  /** A decide() is reading the emulator names before its modal opens. */
  private opening = false;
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
    this.simplePress = deps.simplePress ?? (() => false);
  }

  /** The language of Steam once start() read it. */
  get language(): Lang {
    return this.lang;
  }

  /** The emulator names of the status, for the emulator line of the cards. */
  setEmulatorNames(names: ReadonlyMap<string, string>): void {
    this.names = names;
  }

  /** True while a conflict modal is shown. */
  get deciding(): boolean {
    return this.flow !== undefined || this.opening;
  }

  /**
   * Shows the conflict modal for entries, one Conflict per screen, and
   * settles once the player went through them all. null when nothing was
   * shown: no entry, the controller stopped, a modal is already open, or
   * (from the panel) a game is still at its gate.
   */
  async decide(entries: readonly ConflictEntry[], mode: ConflictMode, gameId?: string): Promise<FlowResult | null> {
    if (this.stopped || this.deciding || entries.length === 0) return null;
    // A choice from the panel would write a save the gate is preparing
    // (INV-3): it waits until every gate is over.
    if (mode === 'panel' && [...this.sessions.values()].some((s) => !s.running || !s.gateOver)) return null;
    // Followup review (2026-12-11): the gate reads the names itself while
    // its 10 s cap still runs; once the cap is suspended nothing more is read.
    if (mode !== 'gate' && this.names.size === 0) {
      this.opening = true;
      try {
        await this.loadNames();
      } finally {
        this.opening = false;
      }
      if (this.stopped || this.flow !== undefined) return null;
    }
    const gameName = gameId === undefined ? undefined : () => this.gameNameOf(gameId);
    const flow = new ConflictFlow(entries, mode, {
      backend: this.backend,
      timers: this.timers,
      t: this.t,
      lang: this.lang,
      names: this.names,
      gameName,
      toast: (text) => {
        if (!this.stopped) this.safely(() => this.screen.toast(text));
      },
      simplePress: this.readSimplePress(),
    });
    this.flow = flow;
    try {
      try {
        this.screen.showConflicts(flow);
      } catch {
        flow.close();
      }
      return await flow.finished;
    } finally {
      this.flow = undefined;
    }
  }

  /** The cards name the emulator; the panel may not have read the status yet. */
  private async loadNames(): Promise<void> {
    if (this.names.size > 0) return;
    try {
      const status = await guarded<StatusResult>(() => this.backend.status());
      if (status.ok && status.result) this.names = emulatorNames(status.result);
    } catch {
      // The cards show the adapter ids.
    }
  }

  private readSimplePress(): boolean {
    try {
      return this.simplePress();
    } catch {
      return false;
    }
  }

  private gameNameOf(gameId: string): string | undefined {
    try {
      return this.steam.gameName(gameId);
    } catch {
      return undefined;
    }
  }

  /** The open Conflicts that items name and that can be decided now; none when the read fails. */
  private async conflictsFor(items: readonly SyncItem[]): Promise<ConflictEntry[]> {
    const answer = await guarded<ConflictsResult>(() => this.backend.conflicts());
    if (!answer.ok || answer.result?.offline === true) return [];
    const list = Array.isArray(answer.result?.conflicts) ? answer.result.conflicts : [];
    return matchConflicts(items, list.filter((e) => e && typeof e === 'object')).filter(resolvable);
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
    this.lang = lang;
    this.t = createTranslator(lang);
  }

  /** Starts every game a gate still holds, unsubscribes everything and drops the timers. */
  stop(): void {
    this.stopped = true;
    // The modal closes: its Conflicts stay open, and a held game starts.
    if (this.flow) this.safely(() => this.flow?.close());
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
      blocking,
      items: [],
      running: !blocking,
      gateOver: false,
      release: () => startGame(),
    };
    const endGate = (): void => {
      session.gateOver = true;
      endReady();
    };
    this.sessions.set(gameId, session);

    const cancelShow = blocking
      ? this.after(gateShowAfterMs, () => {
          if (!started && !settled) closeModal = this.screen.showModal(this.t('gate.fetching'));
        })
      : () => {};
    const closeGateModal = (): void => {
      cancelShow();
      if (closeModal) {
        const close = closeModal;
        closeModal = undefined;
        this.safely(close);
      }
    };
    const startGame = (): void => {
      closeGateModal();
      if (!blocking || started) return;
      started = true;
      session.running = true;
      this.safely(() => this.steam.run(gameId));
    };
    const cancelCap = this.after(gateLimitMs, () => {
      startGame();
      endGate();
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
      session.items = itemsOf(prepared).filter((i) => i.state === 'conflict' || i.action === 'conflict');
      if (!late && blocking && session.items.length > 0) {
        // E05-REQ-48: the Conflicts of the game are read while the cap still
        // runs; once the modal opens, the prepare is over and nothing writes
        // until the player chooses, so the cap is suspended [HYPOTHÈSE : the
        // modal suspends the 10 s cap and stays open until a choice or B].
        // The gate message closes first: never a modal over a modal.
        const entries = await this.conflictsFor(session.items);
        // The emulator names of the cards are read under the cap too: past
        // it, the game started and no modal opens.
        if (!started && !this.stopped && entries.length > 0) await this.loadNames();
        if (!started && !this.stopped && entries.length > 0 && !this.deciding) {
          cancelCap();
          closeGateModal();
          const decided = await this.decide(entries, 'gate', gameId);
          // Without a choice, the game starts on the Deck's save and the
          // Conflict stays open (INV-18, E05-REQ-18); so does one of an item
          // no shown entry named.
          const unshown = session.items.some((item) => matchConflicts([item], entries).length === 0);
          session.conflict = decided === null || decided.open > 0 || unshown;
          startGame();
          return;
        }
      }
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
        endGate();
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
        if (session.conflict) await this.conflictAtExit(session, []);
        return;
      }
      const begin = this.timers.now();
      const finished = await guarded<SyncResult>(() => this.backend.finish(name));
      const took = this.timers.now() - begin;
      await this.toastFinish(finished, session, took);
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

  /**
   * A conflict at the exit. In the fallback mode the game ran without a
   * gate, so the conflict modal opens now when its Conflicts are found (B
   * closes it, the Conflict stays open; E05-REQ-20); otherwise, and when
   * none is found, the toast of story 5.1.
   */
  private async conflictAtExit(session: Session, finishItems: readonly SyncItem[]): Promise<void> {
    if (!session.blocking && !this.stopped && this.flow === undefined) {
      const items = [...session.items, ...finishItems.filter((i) => i.state === 'conflict' || i.action === 'conflict')];
      const entries = await this.conflictsFor(items);
      if (entries.length > 0 && (await this.decide(entries, 'exit', session.gameId)) !== null) return;
    }
    this.toastConflict(session.gameId);
  }

  /** At most one toast per exit: failed > conflict > pending > uploaded. */
  private async toastFinish(result: Outcome<SyncResult>, session: Session, took: number): Promise<void> {
    if (!result.ok && result.code === unreachable) {
      this.toast('decky.toast.daemon_unreachable');
    } else if (!result.ok || hasState(result, 'failed')) {
      this.toast('decky.toast.upload_failed');
    } else if (session.conflict || hasState(result, 'conflict')) {
      await this.conflictAtExit(session, itemsOf(result));
    } else if (hasState(result, 'upload_pending')) {
      this.toast('decky.toast.upload_pending');
    } else if (took > slowFinishMs && !hasLicenceCause(itemsOf(result))) {
      // Story 5.3: a Version that waits for the licence was not synced; no
      // licence toast is added either (E05-REQ-63, the game is never interrupted).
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
