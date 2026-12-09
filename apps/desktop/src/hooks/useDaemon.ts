// Drives the Daemon through the local API only (AD-03): polls GET /v1/status
// (every 2 s while the window is visible, 30 s while hidden, slower when the
// Daemon answers slowly, never two requests in flight), reads the names of
// the games (GET /v1/games) when the set of games changes, runs "Sync now"
// (exactly one POST /v1/sync at a time), confirms a shrunken save, restarts
// a stopped Daemon, and keeps the failed requests and their toasts (a toast
// never carries a failure alone, E04-REQ-14).
import { useCallback, useEffect, useRef, useState } from 'react';
import type { LocalApi, StatusResult } from '../api/client';
import { DaemonUnreachableError, LocalApiError, type Transport } from '../api/transport';
import {
  buildRows,
  emptyActivity,
  gameNames,
  gamesSignature,
  noNames,
  updateActivity,
  type Activity,
  type GameNames,
} from '../model/games';
import { isSettled, requestProblemId } from '../model/problems';

/** Row ids and signatures do not depend on the language. */
const keyOnly = (key: string) => key;

export const pollVisibleMs = 2_000;
export const pollHiddenMs = 30_000;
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

/** The monotonic clock (INV-16). One function for every render, so that the
 * polling callbacks keep their identity and polling keeps its pace. */
const monotonic = () => performance.now();

export interface Toast {
  id: number;
  messageKey: string;
  /** The problem entry this toast points to (E04-REQ-14). */
  problemId: string;
}

export type RestartState = 'idle' | 'restarting' | 'failed';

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
  /** Last activity of each row, on the monotonic clock (INV-16). */
  activity: Activity;
  /** Names of the games the Daemon knows (GET /v1/games), by row id. */
  names: GameNames;
}

export interface DaemonActions {
  syncNow(): Promise<void>;
  sendAnyway(targets: { adapter: string; title_id: string }[]): Promise<void>;
  restartDaemon(): Promise<void>;
  dismissToast(id: number): void;
  refresh(): void;
}

function errorCode(err: unknown): string {
  if (err instanceof LocalApiError) return err.code;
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
    names: noNames,
  });
  const inFlight = useRef(false);
  const syncing = useRef(false);
  const everConnected = useRef(false);
  const startedAt = useRef<number | null>(null);
  const timer = useRef<ReturnType<typeof setTimeout> | null>(null);
  const toastSeq = useRef(0);
  const mounted = useRef(true);
  const pollRef = useRef<() => void>(() => undefined);
  /** Duration of the last GET /v1/status, on the monotonic clock. */
  const lastAnswerMs = useRef(0);
  /** Set of games the names were last asked for; null asks again. */
  const namesFor = useRef<string | null>(null);
  /** Bumped by every failed request: a status asked before it cannot clear it. */
  const errorSeq = useRef(0);

  const schedule = useCallback((delay?: number) => {
    if (timer.current !== null) clearTimeout(timer.current);
    const hidden = typeof document !== 'undefined' && document.visibilityState === 'hidden';
    timer.current = setTimeout(() => pollRef.current(), delay ?? pollDelay(hidden, lastAnswerMs.current));
  }, []);

  /** Asks for the names of the games when the set of games changed; a failure keeps the generic labels. */
  const refreshNames = useCallback(
    async (status: StatusResult) => {
      const signature = gamesSignature(status);
      if (signature === namesFor.current) return;
      namesFor.current = signature;
      try {
        const names = gameNames((await api.games()).games);
        if (mounted.current) setView((v) => ({ ...v, names }));
      } catch {
        // The rows keep "Game {title_id}"; asked again when the games change.
      }
    },
    [api],
  );

  const poll = useCallback(async () => {
    if (!mounted.current) return;
    if (inFlight.current) return; // never two requests of status in flight
    inFlight.current = true;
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
          activity: updateActivity(v.activity, buildRows(status, keyOnly, 'en'), at),
        }));
        // After the status, never beside it: one request at a time.
        await refreshNames(status);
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
      if (mounted.current) schedule();
    }
  }, [api, now, schedule, refreshNames]);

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

  const pushToast = useCallback((messageKey: string, problemId: string) => {
    const id = ++toastSeq.current;
    setView((v) => ({ ...v, toasts: [...v.toasts, { id, messageKey, problemId }] }));
    setTimeout(() => {
      if (mounted.current) setView((v) => ({ ...v, toasts: v.toasts.filter((x) => x.id !== id) }));
    }, toastMs);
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
        everConnected.current = true;
        if (mounted.current) setView((v) => ({ ...v, unreachable: true }));
      } else if (mounted.current) {
        // The entry in Problems first, then its toast (E04-REQ-14). A
        // request that outlasted its wait still runs in the Daemon: its
        // entry says so, without a "failed" toast.
        errorSeq.current++;
        const code = errorCode(err);
        setView((v) => ({ ...v, requestError: code }));
        if (code !== 'daemon_timeout') pushToast('desktop.toast.sync_failed', requestProblemId);
      }
    } finally {
      syncing.current = false;
      if (mounted.current) {
        setView((v) => ({ ...v, syncInFlight: false }));
        schedule(0);
      }
    }
  }, [api, pushToast, schedule]);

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
          pushToast('desktop.toast.sync_failed', requestProblemId);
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

  return [view, { syncNow, sendAnyway, restartDaemon, dismissToast, refresh }];
}
