// Drives the Daemon through the local API only (AD-03, INV-7): polls GET
// /v1/status (every 2 s while the window is visible, 10 s while hidden,
// never two requests in flight), runs "Sync now" (exactly one POST /v1/sync
// at a time), confirms a shrunken save, restarts a stopped Daemon, and keeps
// the failed requests and their toasts (a toast never carries a failure
// alone, E04-REQ-14). It reads the open Conflicts only when they may have
// changed (GET /v1/conflicts reads the Service), and leaves every decision
// on a Conflict or a restoration to the Daemon.
import { useCallback, useEffect, useRef, useState } from 'react';
import type {
  ConflictEntry,
  ConflictsResult,
  HistoryResult,
  LocalApi,
  ResolveResult,
  RestoreResult,
  StatusResult,
} from '../api/client';
import { DaemonUnreachableError, LocalApiError, type Transport } from '../api/transport';
import { laterRef, newConflictKeys, saveKeyId, statusConflictKeys } from '../model/conflicts';
import { buildRows, emptyActivity, updateActivity, type Activity } from '../model/games';
import { rememberNotTaken } from '../model/history';
import { requestProblemId } from '../model/problems';

/** Row ids and signatures do not depend on the language. */
const keyOnly = (key: string) => key;

export const pollVisibleMs = 2_000;
export const pollHiddenMs = 10_000;
/** While the shell starts the Daemon, an unreachable API is not a stopped Daemon yet. */
export const startupGraceMs = 10_000;
export const toastMs = 8_000;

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
  /** Code of the last failed synchronisation request, until one succeeds. */
  requestError: string | null;
  /** Code of the last failed GET /v1/status other than unreachable, until one succeeds. */
  statusError: string | null;
  toasts: Toast[];
  restart: RestartState;
  /** performance.now() of the last status received. */
  statusAt: number;
  /** Last activity of each row, on the monotonic clock (INV-16). */
  activity: Activity;
  /** The last answer of GET /v1/conflicts; null before it, or when the last one failed. */
  conflicts: ConflictsResult | null;
  /** Code of the last failed GET /v1/conflicts, until one succeeds. */
  conflictsError: string | null;
  conflictsLoading: boolean;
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
  /** Keeps one Version of the Conflict; the Daemon writes it (INV-7). */
  resolve(entry: ConflictEntry, versionId: string): Promise<Outcome<ResolveResult>>;
  history(adapter: string, titleId: string): Promise<HistoryResult>;
  restore(target: RestoreTarget): Promise<Outcome<RestoreResult>>;
  /** Shows an information toast. */
  notify(messageKey: string, args?: Readonly<Record<string, ToastArg>>): void;
}

export function errorCode(err: unknown): string {
  if (err instanceof LocalApiError || err instanceof DaemonUnreachableError) return err.code;
  return 'daemon_error';
}

export function useDaemon(api: LocalApi, transport: Transport, now: () => number = monotonic): [DaemonView, DaemonActions] {
  const [view, setView] = useState<DaemonView>({
    status: null,
    unreachable: false,
    syncInFlight: false,
    requestError: null,
    statusError: null,
    toasts: [],
    restart: 'idle',
    statusAt: 0,
    activity: emptyActivity,
    conflicts: null,
    conflictsError: null,
    conflictsLoading: false,
  });
  const inFlight = useRef(false);
  const syncing = useRef(false);
  const everConnected = useRef(false);
  const startedAt = useRef<number | null>(null);
  const timer = useRef<ReturnType<typeof setTimeout> | null>(null);
  const toastSeq = useRef(0);
  const mounted = useRef(true);
  const pollRef = useRef<() => void>(() => undefined);
  const conflictsInFlight = useRef(false);
  const conflictsAgain = useRef(false);
  /** The Saves in conflict at the previous status; null before the first one. */
  const conflictKeys = useRef<string[] | null>(null);

  const schedule = useCallback((delay?: number) => {
    if (timer.current !== null) clearTimeout(timer.current);
    const hidden = typeof document !== 'undefined' && document.visibilityState === 'hidden';
    timer.current = setTimeout(() => pollRef.current(), delay ?? (hidden ? pollHiddenMs : pollVisibleMs));
  }, []);

  const pushToast = useCallback((toast: Omit<Toast, 'id'>) => {
    const id = ++toastSeq.current;
    setView((v) => ({ ...v, toasts: [...v.toasts, { ...toast, id }] }));
    setTimeout(() => {
      if (mounted.current) setView((v) => ({ ...v, toasts: v.toasts.filter((x) => x.id !== id) }));
    }, toastMs);
  }, []);

  const loadConflicts = useCallback(async () => {
    // One request at a time; a request asked meanwhile runs once after it.
    if (conflictsInFlight.current) {
      conflictsAgain.current = true;
      return;
    }
    conflictsInFlight.current = true;
    if (mounted.current) setView((v) => ({ ...v, conflictsLoading: true }));
    try {
      do {
        conflictsAgain.current = false;
        try {
          const conflicts = await api.conflicts();
          if (mounted.current) setView((v) => ({ ...v, conflicts, conflictsError: null }));
        } catch (err) {
          // A stopped Daemon is the business of the status poll; any other
          // failure leaves the count to the status and the list says so.
          if (!(err instanceof DaemonUnreachableError) && mounted.current) {
            const code = errorCode(err);
            setView((v) => ({ ...v, conflicts: null, conflictsError: code }));
          }
        }
      } while (conflictsAgain.current && mounted.current);
    } finally {
      conflictsInFlight.current = false;
      if (mounted.current) setView((v) => ({ ...v, conflictsLoading: false }));
    }
  }, [api]);

  /** Reads the Conflicts when the Saves in conflict changed, and tells about a new one without opening anything (E04-REQ-48). */
  const followConflicts = useCallback(
    (status: StatusResult) => {
      const keys = statusConflictKeys(status);
      const previous = conflictKeys.current;
      conflictKeys.current = keys;
      if (previous !== null && previous.join('|') === keys.join('|')) return;
      const fresh = newConflictKeys(previous, keys);
      const told = new Set<string>();
      for (const save of status.saves) {
        if (!save.key || !fresh.includes(saveKeyId(save.key))) continue;
        const game = `${save.key.system}/${save.key.title_id.toUpperCase()}`;
        if (told.has(game)) continue;
        told.add(game);
        pushToast({
          messageKey: 'desktop.toast.conflict_new',
          args: { game: { key: 'desktop.games.unnamed', args: { title_id: save.key.title_id } } },
          tone: 'attention',
        });
      }
      void loadConflicts();
    },
    [loadConflicts, pushToast],
  );

  const poll = useCallback(async () => {
    if (!mounted.current) return;
    if (inFlight.current) return; // never two requests of status in flight
    inFlight.current = true;
    startedAt.current ??= now();
    try {
      const status = await api.status();
      everConnected.current = true;
      const at = now();
      if (mounted.current) {
        setView((v) => ({
          ...v,
          status,
          unreachable: false,
          statusError: null,
          restart: 'idle',
          statusAt: at,
          activity: updateActivity(v.activity, buildRows(status, keyOnly, 'en'), at),
        }));
        followConflicts(status);
      }
    } catch (err) {
      if (err instanceof DaemonUnreachableError) {
        const graceOver = now() - (startedAt.current ?? now()) >= startupGraceMs;
        if (mounted.current && (everConnected.current || graceOver)) setView((v) => ({ ...v, unreachable: true }));
      } else if (mounted.current) {
        // Any other failure of status is listed in Problems until status
        // answers again (E04-REQ-12, INV-9); polling goes on.
        const code = errorCode(err);
        setView((v) => ({ ...v, statusError: code }));
      }
    } finally {
      inFlight.current = false;
      if (mounted.current) schedule();
    }
  }, [api, now, schedule, followConflicts]);

  useEffect(() => {
    pollRef.current = () => void poll();
  }, [poll]);

  useEffect(() => {
    mounted.current = true;
    pollRef.current = () => void poll();
    schedule(0);
    const onVisibility = () => schedule(document.visibilityState === 'hidden' ? pollHiddenMs : 0);
    document.addEventListener('visibilitychange', onVisibility);
    return () => {
      mounted.current = false;
      document.removeEventListener('visibilitychange', onVisibility);
      if (timer.current !== null) clearTimeout(timer.current);
    };
  }, [poll, schedule]);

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
      if (mounted.current) setView((v) => ({ ...v, requestError: null }));
    } catch (err) {
      if (err instanceof DaemonUnreachableError) {
        markUnreachable();
      } else if (mounted.current) {
        // The entry in Problems first, then its toast (E04-REQ-14).
        setView((v) => ({ ...v, requestError: errorCode(err) }));
        pushToast({ messageKey: 'desktop.toast.sync_failed', problemId: requestProblemId });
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
    },
    [api, loadConflicts, pushToast, markUnreachable],
  );

  const resolve = useCallback(
    async (entry: ConflictEntry, versionId: string): Promise<Outcome<ResolveResult>> => {
      try {
        const value = await api.resolve({ version: versionId });
        rememberNotTaken(
          entry.key,
          entry.versions.filter((v) => v.version_id !== versionId).map((v) => v.version_id),
        );
        void loadConflicts();
        if (mounted.current) schedule(0);
        return { ok: true, value };
      } catch (err) {
        if (err instanceof DaemonUnreachableError) markUnreachable();
        // A Conflict closed meanwhile leaves the list.
        else void loadConflicts();
        return { ok: false, code: errorCode(err) };
      }
    },
    [api, loadConflicts, schedule, markUnreachable],
  );

  const history = useCallback((adapter: string, titleId: string) => api.history({ adapter, title_id: titleId }), [api]);

  const restore = useCallback(
    async (target: RestoreTarget): Promise<Outcome<RestoreResult>> => {
      try {
        const value = await api.restore(target);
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

  return [
    view,
    { syncNow, sendAnyway, restartDaemon, dismissToast, refresh, loadConflicts, later, resolve, history, restore, notify },
  ];
}
