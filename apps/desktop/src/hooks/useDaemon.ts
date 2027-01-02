// Drives the Daemon through the local API only (AD-03, INV-7): polls GET
// /v1/status (every 2 s while the window is visible, 30 s while hidden,
// slower when the Daemon answers slowly, never two requests in flight).
// After a status, one after the other, it reads the names of the games (GET
// /v1/games) when the set of games changes, and the open Conflicts (GET
// /v1/conflicts reads the Service) only when they may have changed. It runs
// "Sync now" (exactly one POST /v1/sync at a time), confirms a shrunken
// save, restarts a stopped Daemon, and keeps the failed requests and their
// toasts (a toast never carries a failure alone, E04-REQ-14). It leaves
// every decision on a Conflict or a restoration to the Daemon.
//
// Story 4.3: each poll ends with GET /v1/launches, the games that syncsave
// run holds until the player chooses a version (E04-REQ-103); the read
// itself tells the Daemon the application is open. A new launch shows the
// window once.
import { useCallback, useEffect, useRef, useState } from 'react';
import type {
  ConflictEntry,
  ConflictsResult,
  HistoryResult,
  LaunchState,
  LocalApi,
  ResolveResult,
  RestoreResult,
  StatusResult,
} from '../api/client';
import { DaemonUnreachableError, LocalApiError, type Transport } from '../api/transport';
import { laterRef, newConflictKeys, saveKeyId, statusConflictKeys } from '../model/conflicts';
import {
  buildRows,
  gameNames,
  gameRowId,
  gamesSignature,
  noNames,
  type GameNames,
} from '../model/games';
import type { Translate } from '../i18n';
import { rememberNotTaken, restoreKeptInConflict } from '../model/history';
import { initialNotifyState, nextNotifications, recall, remember, stoppedNotifyMs, type NotifyState } from '../model/notifications';
import { allProblems, folderWaitingCode, isSettled, requestProblemId, stillWaits, toldSignature } from '../model/problems';

/** Where the window that goes keeps what it told, for the next one (rest mode of the shell). */
export const notifyStorageKey = 'syncsave.notify_state';

function readNotify(): string | null {
  try {
    return localStorage.getItem(notifyStorageKey);
  } catch {
    return null;
  }
}

function writeNotify(value: string): void {
  try {
    localStorage.setItem(notifyStorageKey, value);
  } catch {
    // Not kept: the next window tells nothing of what it finds open.
  }
}

/** Where the end of the trial already told is kept (ECR-23): one notification per end. */
export const trialNotifiedStorageKey = 'syncsave.notified_trial';

/** Where the new version already told is kept: one notification per version. */
export const updateNotifiedStorageKey = 'syncsave.notified_update';

function readTold(key: string): string | null {
  try {
    return localStorage.getItem(key);
  } catch {
    return null;
  }
}

function writeTold(key: string, value: string | null): void {
  try {
    if (value === null) localStorage.removeItem(key);
    else localStorage.setItem(key, value);
  } catch {
    // Not kept: the notification may come once more at the next launch.
  }
}

/** Row ids and signatures do not depend on the language. */
const keyOnly = (key: string) => key;

export const pollVisibleMs = 2_000;
export const pollHiddenMs = 30_000;
/**
 * The window stays while something waits, until the mark of GET /v1/launches
 * counts it (5 minutes): the notification area is then right when it ends.
 */
export const waitsRestMs = 6 * 60_000;
/** Upper bound of the adaptive interval. */
export const pollMaxMs = 60_000;
/** The next poll waits at least this many times the last answer took. */
export const pollSlowdown = 10;

/**
 * The wait before the next GET /v1/status. Each status hashes every save
 * under the Daemon's lock: the base interval (2 s visible, 30 s hidden)
 * grows to ten times the duration of the last answer, at most 60 s, so that
 * a slow Daemon spends most of its time free (monotonic durations, INV-16).
 */
export function pollDelay(hidden: boolean, lastAnswerMs: number): number {
  const base = hidden ? pollHiddenMs : pollVisibleMs;
  const adaptive = Math.min(pollMaxMs, Math.max(0, lastAnswerMs) * pollSlowdown);
  return Math.max(base, adaptive);
}
/** While the shell starts the Daemon, an unreachable API is not a stopped Daemon yet. */
export const startupGraceMs = 10_000;
export const toastMs = 8_000;
/**
 * The open Conflicts are read again after a status at least this often,
 * even when the status shows no change: a Conflict born or decided on
 * another Device only shows in GET /v1/conflicts.
 */
export const conflictsRefreshMs = 60_000;
/** Statuses during which a Conflict told by the toast of a restoration gets no toast of its own. */
const announcedStatuses = 3;

/** The monotonic clock (INV-16). One function for every render, so that the
 * polling callbacks keep their identity and polling keeps its pace. */
const monotonic = () => performance.now();

/** An argument of a toast: a value, or a message of the catalogue translated when shown. */
export type ToastArg = string | number | { key: string; args?: Readonly<Record<string, string | number>> };

export interface Toast {
  id: number;
  messageKey: string;
  args?: Readonly<Record<string, ToastArg>>;
  /** The problem entry of a failure this toast points to (E04-REQ-14); none for an information. */
  problemId?: string;
  /** An information that asks for the player's attention, as a new Conflict. */
  tone?: 'attention';
}

export type RestartState = 'idle' | 'restarting' | 'failed';

/** The answer of a decision: its result, or the code of its refusal. */
export type Outcome<T> = { ok: true; value: T } | { ok: false; code: string };

export interface RestoreTarget {
  adapter: string;
  title_id: string;
  version: string;
}

export interface DaemonView {
  status: StatusResult | null;
  /** The local API does not answer (after the startup grace, or after having answered once). */
  unreachable: boolean;
  syncInFlight: boolean;
  /**
   * Code of the last failed synchronisation request, until one succeeds or
   * a later status shows no failure and no waiting work (E04-REQ-13).
   */
  requestError: string | null;
  /** Code of the last failed GET /v1/status other than unreachable, until one succeeds. */
  statusError: string | null;
  toasts: Toast[];
  restart: RestartState;
  /** performance.now() of the last status received. */
  statusAt: number;
  /** Names of the games the Daemon knows (GET /v1/games), by row id. */
  names: GameNames;
  /** The last answer of GET /v1/conflicts; null before it, or when the last one failed. */
  conflicts: ConflictsResult | null;
  /** Code of the last failed GET /v1/conflicts, until one succeeds. */
  conflictsError: string | null;
  conflictsLoading: boolean;
  /**
   * The launches of syncsave run that wait for a choice (story 4.3), oldest
   * first; empty when none waits or the Daemon cannot say (an older one).
   */
  launches: LaunchState[];
}

export interface DaemonActions {
  syncNow(): Promise<void>;
  sendAnyway(targets: { adapter: string; title_id: string }[]): Promise<void>;
  restartDaemon(): Promise<void>;
  dismissToast(id: number): void;
  refresh(): void;
  /** Reads the open Conflicts again. */
  loadConflicts(): Promise<void>;
  /** Postpones one Conflict (INV-18); it stays open. */
  later(entry: ConflictEntry): Promise<void>;
  /**
   * Keeps one Version of the Conflict; the Daemon writes it (INV-7). With
   * keepBoth, each other one becomes a playthrough of its own (AD-25).
   */
  resolve(entry: ConflictEntry, versionId: string, keepBoth?: boolean): Promise<Outcome<ResolveResult>>;
  history(adapter: string, titleId: string): Promise<HistoryResult>;
  restore(target: RestoreTarget): Promise<Outcome<RestoreResult>>;
  /** Shows an information toast. */
  notify(messageKey: string, args?: Readonly<Record<string, ToastArg>>): void;
  /** Lets a waiting game start with the save of this Device, when its Conflict cannot be shown. */
  releaseLaunch(launchId: string): Promise<void>;
}

export function errorCode(err: unknown): string {
  if (err instanceof LocalApiError || err instanceof DaemonUnreachableError) return err.code;
  return 'daemon_error';
}

/**
 * translate, when given, turns the system notifications of each status
 * (ECR-23, model/notifications.ts) into texts of the window's language;
 * without it no notification is shown. follow, when given, adds to each
 * poll a read of its own, of this Device only, before those that may wait for
 * the Service (it never rejects). background: this window was opened
 * hidden, to tell what happened since the last one went. onQuiet is called after
 * a status with nothing left to tell, with the last mark of GET /v1/launches.
 */
export function useDaemon(
  api: LocalApi,
  transport: Transport,
  now: () => number = monotonic,
  translate?: Translate,
  follow?: (status: StatusResult) => Promise<void>,
  background = false,
  onQuiet?: (mark: string) => void,
): [DaemonView, DaemonActions] {
  const [view, setView] = useState<DaemonView>({
    status: null,
    unreachable: false,
    syncInFlight: false,
    requestError: null,
    statusError: null,
    toasts: [],
    restart: 'idle',
    statusAt: 0,
    names: noNames,
    conflicts: null,
    conflictsError: null,
    conflictsLoading: false,
    launches: [],
  });
  const inFlight = useRef(false);
  const syncing = useRef(false);
  const everConnected = useRef(false);
  const startedAt = useRef<number | null>(null);
  const timer = useRef<ReturnType<typeof setTimeout> | null>(null);
  const toastSeq = useRef(0);
  const mounted = useRef(true);
  const pollRef = useRef<() => void>(() => undefined);
  /** Settles when the status poll in flight, with its reads, is over. */
  const pollDone = useRef<Promise<void>>(Promise.resolve());
  /** Duration of the last GET /v1/status, on the monotonic clock. */
  const lastAnswerMs = useRef(0);
  /** Set of games the names were last asked for; null asks again. */
  const namesFor = useRef<string | null>(null);
  /** The names last read, for the toasts written outside a render. */
  const namesRef = useRef<GameNames>(noNames);
  /** Bumped by every failed request: a status asked before it cannot clear it. */
  const errorSeq = useRef(0);
  /** The GET /v1/conflicts in flight, with the reads asked meanwhile. */
  const conflictsInFlight = useRef<Promise<void> | null>(null);
  const conflictsAgain = useRef(false);
  /** A read of the Conflicts asked while a status poll was in flight: the poll does it. */
  const conflictsWanted = useRef(false);
  /** The Saves in conflict at the previous status; null before the first one. */
  const conflictKeys = useRef<string[] | null>(null);
  /** When the last GET /v1/conflicts started, on the monotonic clock; null before the first one. */
  const conflictsReadAt = useRef<number | null>(null);
  /**
   * Saves whose Conflict the toast of a restoration already told, with the
   * number of statuses that may still bring it: no second toast for them.
   */
  const announced = useRef(new Map<string, number>());
  /** The last list of open Conflicts read, for the reads outside a render. */
  const conflictsRef = useRef<ConflictsResult | null>(null);
  /** The launches already seen: the window shows itself once for each. */
  const seenLaunches = useRef(new Set<string>());
  /** The mark of the last GET /v1/launches; null before it. */
  const mark = useRef<string | null>(null);
  /** An emulator ran at the last GET /v1/launches. */
  const playing = useRef(false);
  /** A GET /v1/launches in flight outside a poll. */
  const launchesInFlight = useRef<Promise<void> | null>(null);

  const schedule = useCallback((delay?: number) => {
    if (timer.current !== null) clearTimeout(timer.current);
    const hidden = typeof document !== 'undefined' && document.visibilityState === 'hidden';
    timer.current = setTimeout(() => pollRef.current(), delay ?? pollDelay(hidden, lastAnswerMs.current));
  }, []);

  const pushToast = useCallback((toast: Omit<Toast, 'id'>) => {
    const id = ++toastSeq.current;
    setView((v) => ({ ...v, toasts: [...v.toasts, { ...toast, id }] }));
    setTimeout(() => {
      if (mounted.current) setView((v) => ({ ...v, toasts: v.toasts.filter((x) => x.id !== id) }));
    }, toastMs);
  }, []);

  /** Asks for the names of the games when the set of games changed; a failure keeps the generic labels. */
  const refreshNames = useCallback(
    async (status: StatusResult) => {
      const signature = gamesSignature(status);
      if (signature === namesFor.current) return;
      namesFor.current = signature;
      try {
        const names = gameNames((await api.games()).games);
        namesRef.current = names;
        if (mounted.current) setView((v) => ({ ...v, names }));
      } catch (err) {
        // The rows keep "Game {title_id}"; asked again when the games change,
        // or once the player answered macOS.
        if (errorCode(err) === folderWaitingCode) namesFor.current = null;
      }
    },
    [api],
  );

  /** Runs GET /v1/conflicts; the callers make sure no other read is in flight. */
  const readConflicts = useCallback(async () => {
    if (mounted.current) setView((v) => ({ ...v, conflictsLoading: true }));
    try {
      do {
        conflictsAgain.current = false;
        conflictsReadAt.current = now();
        try {
          const conflicts = await api.conflicts();
          conflictsRef.current = conflicts;
          if (mounted.current) setView((v) => ({ ...v, conflicts, conflictsError: null }));
        } catch (err) {
          conflictsRef.current = null;
          // A stopped Daemon is the business of the status poll; any other
          // failure leaves the count to the status and the list says so.
          if (!(err instanceof DaemonUnreachableError) && mounted.current) {
            const code = errorCode(err);
            setView((v) => ({ ...v, conflicts: null, conflictsError: code }));
          }
        }
      } while (conflictsAgain.current && mounted.current);
    } finally {
      if (mounted.current) setView((v) => ({ ...v, conflictsLoading: false }));
    }
  }, [api, now]);

  /** One GET /v1/conflicts at a time; a read asked meanwhile runs once after it. */
  const runConflicts = useCallback((): Promise<void> => {
    if (conflictsInFlight.current) {
      conflictsAgain.current = true;
      return conflictsInFlight.current;
    }
    const running = readConflicts().finally(() => {
      conflictsInFlight.current = null;
    });
    conflictsInFlight.current = running;
    return running;
  }, [readConflicts]);

  const loadConflicts = useCallback(async () => {
    // Never beside a status: a poll in flight reads the Conflicts at its end.
    while (inFlight.current) {
      conflictsWanted.current = true;
      await pollDone.current;
      if (!conflictsWanted.current) return;
    }
    conflictsWanted.current = false;
    await runConflicts();
  }, [runConflicts]);

  /**
   * Reads the Conflicts when the Saves in conflict changed (or a read was
   * asked during the poll, or the last read is older than
   * conflictsRefreshMs: a Conflict born or decided on another Device does
   * not show in the status of this one), and tells about a new one without
   * opening anything (E04-REQ-48), by the name of the game when the Daemon
   * knows it, unless the toast of a restoration already told it.
   */
  const followConflicts = useCallback(
    async (status: StatusResult) => {
      const keys = statusConflictKeys(status);
      const previous = conflictKeys.current;
      conflictKeys.current = keys;
      const changed = previous === null || previous.join('|') !== keys.join('|');
      const quiet = new Set(announced.current.keys());
      for (const [key, left] of announced.current) {
        if (keys.includes(key) || left <= 1) announced.current.delete(key);
        else announced.current.set(key, left - 1);
      }
      if (changed) {
        const fresh = newConflictKeys(previous, keys).filter((key) => !quiet.has(key));
        const told = new Set<string>();
        for (const save of status.saves) {
          if (!save.key || !fresh.includes(saveKeyId(save.key))) continue;
          const game = gameRowId(save.key.system, save.key.title_id);
          if (told.has(game)) continue;
          told.add(game);
          pushToast({
            messageKey: 'desktop.toast.conflict_new',
            args: { game: namesRef.current.get(game) ?? { key: 'desktop.games.unnamed', args: { title_id: save.key.title_id } } },
            tone: 'attention',
          });
        }
      }
      const stale = conflictsReadAt.current !== null && now() - conflictsReadAt.current >= conflictsRefreshMs;
      if (!changed && !conflictsWanted.current && !stale) return;
      conflictsWanted.current = false;
      await runConflicts();
    },
    [runConflicts, pushToast, now],
  );

  /**
   * Runs GET /v1/launches (story 4.3); the callers make sure no other read
   * is in flight. A launch never seen shows the window once, and reads the
   * Conflicts when one of its Saves is not in the last list. A failure (an
   * older Daemon answers 404) means nothing waits, without a toast or a
   * problem.
   */
  const readLaunches = useCallback(async () => {
    let launches: LaunchState[];
    try {
      const read = await api.launches();
      mark.current = read.attention ?? '';
      playing.current = read.playing;
      launches = (read.launches ?? []).filter((l) => l.waiting);
    } catch {
      launches = [];
    }
    if (!mounted.current) return;
    setView((v) => ({ ...v, launches }));
    const fresh = launches.filter((l) => !seenLaunches.current.has(l.launch_id));
    if (fresh.length === 0) return;
    for (const l of fresh) seenLaunches.current.add(l.launch_id);
    void transport.showWindow().catch(() => undefined);
    const known = new Set((conflictsRef.current?.conflicts ?? []).map((c) => saveKeyId(c.key)));
    if (fresh.some((l) => l.conflicts.some((key) => !known.has(saveKeyId(key))))) await runConflicts();
  }, [api, transport, runConflicts]);

  /**
   * Reads the launches again after a decision; a poll in flight reads them
   * at its end, and a read already in flight is enough.
   */
  const refreshLaunches = useCallback(async () => {
    if (inFlight.current) return;
    if (conflictsInFlight.current) await conflictsInFlight.current;
    if (inFlight.current || !mounted.current) return;
    if (launchesInFlight.current) return launchesInFlight.current;
    const running = readLaunches().finally(() => {
      launchesInFlight.current = null;
    });
    launchesInFlight.current = running;
    return running;
  }, [readLaunches]);

  const poll = useCallback(async () => {
    if (!mounted.current) return;
    if (inFlight.current) return; // never two requests of status in flight
    inFlight.current = true;
    let finish!: () => void;
    pollDone.current = new Promise<void>((resolve) => {
      finish = resolve;
    });
    // A read of the Conflicts or of the launches asked by a decision ends
    // before the status starts (neither ever rejects).
    if (conflictsInFlight.current) await conflictsInFlight.current;
    if (launchesInFlight.current) await launchesInFlight.current;
    if (!mounted.current) {
      inFlight.current = false;
      finish();
      return;
    }
    const asked = now();
    startedAt.current ??= asked;
    const seq = errorSeq.current;
    try {
      const status = await api.status();
      everConnected.current = true;
      const at = now();
      lastAnswerMs.current = at - asked;
      // A failed request leaves Problems once a status asked after it shows
      // no failure and no waiting work (E04-REQ-13, ECR-24).
      const clearRequest = seq === errorSeq.current && isSettled(status);
      if (mounted.current) {
        setView((v) => ({
          ...v,
          status,
          unreachable: false,
          statusError: null,
          requestError: clearRequest ? null : v.requestError,
          restart: 'idle',
          statusAt: at,
        }));
        // After the status, never beside it: one request at a time, the
        // names first so that a new Conflict is told by the name of its game.
        await refreshNames(status);
        if (mounted.current) await follow?.(status);
        if (mounted.current) await followConflicts(status);
        if (mounted.current) await readLaunches();
      }
    } catch (err) {
      if (err instanceof DaemonUnreachableError) {
        const graceOver = now() - (startedAt.current ?? now()) >= startupGraceMs;
        if (mounted.current && (everConnected.current || graceOver)) setView((v) => ({ ...v, unreachable: true }));
      } else if (mounted.current) {
        // Any other failure of status is listed in Problems until status
        // answers again (E04-REQ-12, INV-9); polling goes on.
        lastAnswerMs.current = now() - asked;
        const code = errorCode(err);
        setView((v) => ({ ...v, statusError: code }));
      }
    } finally {
      inFlight.current = false;
      finish();
      if (mounted.current) schedule();
    }
  }, [api, now, schedule, refreshNames, followConflicts, readLaunches, follow]);

  useEffect(() => {
    pollRef.current = () => void poll();
  }, [poll]);

  useEffect(() => {
    mounted.current = true;
    pollRef.current = () => void poll();
    schedule(0);
    const onVisibility = () => schedule(document.visibilityState === 'hidden' ? undefined : 0);
    document.addEventListener('visibilitychange', onVisibility);
    return () => {
      mounted.current = false;
      document.removeEventListener('visibilitychange', onVisibility);
      if (timer.current !== null) clearTimeout(timer.current);
    };
  }, [poll, schedule]);

  // System notifications (ECR-23, E04-REQ-94): the rule reads each status
  // with its monotonic time and the active problems; a successful upload is
  // never one of its inputs (E04-REQ-95). Shown whether the window is
  // visible or not [HYPOTHÈSE : notifications émises fenêtre visible ou non].
  const translateRef = useRef(translate);
  useEffect(() => {
    translateRef.current = translate;
  }, [translate]);
  const notifyState = useRef<NotifyState | null>(null);
  const waitsSince = useRef<number | null>(null);
  const lastTold = useRef('');
  const quietRef = useRef(onQuiet);
  useEffect(() => {
    quietRef.current = onQuiet;
  }, [onQuiet]);
  const { status: notifyStatus, statusAt: notifyAt, requestError: notifyRequestError } = view;
  useEffect(() => {
    const tr = translateRef.current;
    if (notifyStatus === null || tr === undefined) return;
    const told = [readTold(trialNotifiedStorageKey), readTold(updateNotifiedStorageKey)] as const;
    const prev = notifyState.current ?? (background ? recall(readNotify(), ...told) : initialNotifyState(...told));
    const rows = buildRows(notifyStatus, keyOnly, 'en');
    const problems = allProblems(rows, notifyRequestError, notifyStatus.update_failure, notifyStatus.denied_emulators).length;
    const { state, notifications } = nextNotifications(prev, { status: notifyStatus, problems, playing: playing.current }, notifyAt);
    notifyState.current = state;
    if (state.trialTold !== prev.trialTold) writeTold(trialNotifiedStorageKey, state.trialTold);
    if (state.updateTold !== prev.updateTold) writeTold(updateNotifiedStorageKey, state.updateTold);
    for (const n of notifications) void transport.notify(tr('product.name'), tr(n.bodyKey, n.args)).catch(() => undefined);
    if (stillWaits(notifyStatus)) waitsSince.current ??= notifyAt;
    else waitsSince.current = null;
    const waited = waitsSince.current === null || notifyAt - waitsSince.current >= waitsRestMs;
    // The mark was read after the previous status: it stands for this one when
    // nothing changed in between.
    const signature = toldSignature(notifyStatus);
    const same = signature === lastTold.current;
    lastTold.current = signature;
    // A problem not told yet keeps the window: it is told once it lasts.
    if (mark.current !== null && same && waited && (state.problemsSince === null || state.problemsTold)) {
      writeNotify(remember(state));
      quietRef.current?.(mark.current);
    }
  }, [notifyStatus, notifyAt, notifyRequestError, transport, background]);

  // A Daemon that stays silent: nothing is saved, and nobody sees the window.
  const { unreachable } = view;
  useEffect(() => {
    if (!unreachable) return;
    const told = setTimeout(() => {
      const tr = translateRef.current;
      if (tr !== undefined) void transport.notify(tr('product.name'), tr('desktop.notify.stopped')).catch(() => undefined);
    }, stoppedNotifyMs);
    return () => clearTimeout(told);
  }, [unreachable, transport]);

  /** A stopped Daemon met by a request: the stopped screen shows at once. */
  const markUnreachable = useCallback(() => {
    everConnected.current = true;
    if (mounted.current) setView((v) => ({ ...v, unreachable: true }));
  }, []);

  const syncNow = useCallback(async () => {
    if (syncing.current) return; // exactly one POST /v1/sync at a time
    syncing.current = true;
    setView((v) => ({ ...v, syncInFlight: true }));
    try {
      await api.sync();
      // A synchronisation may have named games (a confirmation elsewhere).
      namesFor.current = null;
      if (mounted.current) setView((v) => ({ ...v, requestError: null }));
    } catch (err) {
      if (err instanceof DaemonUnreachableError) {
        markUnreachable();
      } else if (errorCode(err) === folderWaitingCode) {
        // Nothing failed: the banner says what macOS waits for, and the Daemon
        // synchronises by itself after the answer.
      } else if (mounted.current) {
        // The entry in Problems first, then its toast (E04-REQ-14). A
        // request that outlasted its wait still runs in the Daemon: its
        // entry says so, without a "failed" toast.
        errorSeq.current++;
        const code = errorCode(err);
        setView((v) => ({ ...v, requestError: code }));
        if (code !== 'daemon_timeout') pushToast({ messageKey: 'desktop.toast.sync_failed', problemId: requestProblemId });
      }
    } finally {
      syncing.current = false;
      if (mounted.current) {
        setView((v) => ({ ...v, syncInFlight: false }));
        schedule(0);
      }
    }
  }, [api, pushToast, schedule, markUnreachable]);

  const sendAnyway = useCallback(
    async (targets: { adapter: string; title_id: string }[]) => {
      try {
        for (const target of targets) await api.confirmShrink(target);
      } catch (err) {
        if (err instanceof DaemonUnreachableError) {
          if (mounted.current) setView((v) => ({ ...v, unreachable: true }));
          return;
        }
        if (mounted.current) {
          errorSeq.current++;
          setView((v) => ({ ...v, requestError: errorCode(err) }));
          pushToast({ messageKey: 'desktop.toast.sync_failed', problemId: requestProblemId });
        }
        return;
      }
      // The next synchronisation sends the confirmed version.
      await syncNow();
    },
    [api, pushToast, syncNow],
  );

  const restartDaemon = useCallback(async () => {
    setView((v) => ({ ...v, restart: 'restarting' }));
    let ok = false;
    try {
      ok = (await transport.restartDaemon()).state === 'connected';
    } catch {
      ok = false;
    }
    if (!mounted.current) return;
    setView((v) => ({ ...v, restart: ok ? 'idle' : 'failed' }));
    if (ok) schedule(0);
  }, [transport, schedule]);

  const dismissToast = useCallback((id: number) => {
    setView((v) => ({ ...v, toasts: v.toasts.filter((x) => x.id !== id) }));
  }, []);

  const refresh = useCallback(() => schedule(0), [schedule]);

  const later = useCallback(
    async (entry: ConflictEntry) => {
      const ref = laterRef(entry);
      // A Conflict this Device does not know closes without any call: the
      // local API could only postpone every Conflict at once (E04-REQ-39).
      if (ref !== null) {
        try {
          await api.later({ ref });
        } catch (err) {
          if (err instanceof DaemonUnreachableError) markUnreachable();
          else if (mounted.current && !(err instanceof LocalApiError && err.status === 404)) {
            // The Conflict stays open, as Later promises (INV-18), and stays
            // listed in "To decide": nothing is lost, so no synchronisation
            // problem is listed, only an information toast. A 404 means the
            // Conflict was closed meanwhile: nothing to say.
            pushToast({ messageKey: 'desktop.toast.later_failed' });
          }
        }
      }
      await loadConflicts();
      // The Daemon released the launch that waited for this Conflict.
      await refreshLaunches();
    },
    [api, loadConflicts, pushToast, markUnreachable, refreshLaunches],
  );

  const resolve = useCallback(
    async (entry: ConflictEntry, versionId: string, keepBoth = false): Promise<Outcome<ResolveResult>> => {
      try {
        const value = await api.resolve(keepBoth ? { version: versionId, keep_both: true } : { version: versionId });
        if (!keepBoth) {
          rememberNotTaken(
            entry.key,
            entry.versions.filter((v) => v.version_id !== versionId).map((v) => v.version_id),
          );
        }
        // The read of the launches after that of the Conflicts, one at a time.
        void loadConflicts().then(refreshLaunches);
        if (mounted.current) schedule(0);
        return { ok: true, value };
      } catch (err) {
        if (err instanceof DaemonUnreachableError) markUnreachable();
        // A Conflict closed meanwhile leaves the list.
        else void loadConflicts().then(refreshLaunches);
        return { ok: false, code: errorCode(err) };
      }
    },
    [api, loadConflicts, schedule, markUnreachable, refreshLaunches],
  );

  const history = useCallback((adapter: string, titleId: string) => api.history({ adapter, title_id: titleId }), [api]);

  const restore = useCallback(
    async (target: RestoreTarget): Promise<Outcome<RestoreResult>> => {
      try {
        const value = await api.restore(target);
        // Its toast tells the Conflict: the status that shows it says nothing more.
        if (restoreKeptInConflict(value)) announced.current.set(saveKeyId(value.key), announcedStatuses);
        if (mounted.current) schedule(0);
        return { ok: true, value };
      } catch (err) {
        if (err instanceof DaemonUnreachableError) markUnreachable();
        return { ok: false, code: errorCode(err) };
      }
    },
    [api, schedule, markUnreachable],
  );

  const notify = useCallback(
    (messageKey: string, args?: Readonly<Record<string, ToastArg>>) => pushToast({ messageKey, args }),
    [pushToast],
  );

  const releaseLaunch = useCallback(
    async (launchId: string) => {
      // The launch leaves the list at once: the dialog does not open again.
      setView((v) => ({ ...v, launches: v.launches.filter((l) => l.launch_id !== launchId) }));
      try {
        await api.releaseLaunch({ launch_id: launchId });
      } catch {
        // The Daemon releases it anyway once the application stops reading.
      }
    },
    [api],
  );

  return [
    view,
    {
      syncNow,
      sendAnyway,
      restartDaemon,
      dismissToast,
      refresh,
      loadConflicts,
      later,
      resolve,
      history,
      restore,
      notify,
      releaseLaunch,
    },
  ];
}
