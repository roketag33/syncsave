// Drives the Daemon through the local API only (AD-03): polls GET /v1/status
// (every 2 s while the window is visible, 10 s while hidden, never two
// requests in flight), runs "Sync now" (exactly one POST /v1/sync at a time),
// confirms a shrunken save, restarts a stopped Daemon, and keeps the failed
// requests and their toasts (a toast never carries a failure alone,
// E04-REQ-14).
import { useCallback, useEffect, useRef, useState } from 'react';
import type { LocalApi, StatusResult } from '../api/client';
import { DaemonUnreachableError, LocalApiError, type Transport } from '../api/transport';
import { buildRows, emptyActivity, updateActivity, type Activity } from '../model/games';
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
  });
  const inFlight = useRef(false);
  const syncing = useRef(false);
  const everConnected = useRef(false);
  const startedAt = useRef<number | null>(null);
  const timer = useRef<ReturnType<typeof setTimeout> | null>(null);
  const toastSeq = useRef(0);
  const mounted = useRef(true);
  const pollRef = useRef<() => void>(() => undefined);

  const schedule = useCallback((delay?: number) => {
    if (timer.current !== null) clearTimeout(timer.current);
    const hidden = typeof document !== 'undefined' && document.visibilityState === 'hidden';
    timer.current = setTimeout(() => pollRef.current(), delay ?? (hidden ? pollHiddenMs : pollVisibleMs));
  }, []);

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
  }, [api, now, schedule]);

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
      if (mounted.current) setView((v) => ({ ...v, requestError: null }));
    } catch (err) {
      if (err instanceof DaemonUnreachableError) {
        everConnected.current = true;
        if (mounted.current) setView((v) => ({ ...v, unreachable: true }));
      } else if (mounted.current) {
        // The entry in Problems first, then its toast (E04-REQ-14).
        setView((v) => ({ ...v, requestError: errorCode(err) }));
        pushToast('desktop.toast.sync_failed', requestProblemId);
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
