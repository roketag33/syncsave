// The connection of Google Drive from the window (story 8.2, E08-REQ-62).
// The Daemon gives a single-use link to the web account space, opened in the
// browser of the system; the player approves SyncSave there, and the window
// follows the state of the storage at the Daemon. No token, code nor account
// goes through the window.
import { useCallback, useEffect, useRef, useState } from 'react';
import type { LocalApi } from '../api/client';
import type { components } from '../api/generated/schema';
import { DaemonUnreachableError, type Transport } from '../api/transport';
import { errorCode } from './useDaemon';

export type StorageStatus = components['schemas']['StorageStatus'];

export const googleDrive = 'google_drive';

/** Period at which the window asks the Daemon whether the storage is connected. */
export const storagePollMs = 2000;

/** Whether the Service offers Google Drive; hidden otherwise (E08-REQ-47). */
export function googleOffered(status: StorageStatus | null): boolean {
  return status?.offered_kinds?.includes(googleDrive) ?? false;
}

export interface GoogleDriveConnection {
  /** The browser is open: the window waits for the player. */
  waiting: boolean;
  /** The connection is being started. */
  busy: boolean;
  /** Code of the last failure, or null. */
  error: string | null;
  start: () => Promise<void>;
}

export function useGoogleDrive({
  api,
  transport,
  onConnected,
  onUnreachable,
}: {
  api: LocalApi;
  transport: Transport;
  onConnected: (status: StorageStatus) => void;
  onUnreachable: () => void;
}): GoogleDriveConnection {
  const mounted = useRef(true);
  useEffect(() => {
    mounted.current = true;
    return () => {
      mounted.current = false;
    };
  }, []);
  const [waiting, setWaiting] = useState(false);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const done = useRef({ onConnected, onUnreachable });
  useEffect(() => {
    done.current = { onConnected, onUnreachable };
  });

  const fail = useCallback((err: unknown) => {
    if (err instanceof DaemonUnreachableError) done.current.onUnreachable();
    else if (mounted.current) {
      setWaiting(false);
      setError(errorCode(err));
    }
  }, []);

  const start = useCallback(async () => {
    setBusy(true);
    setError(null);
    try {
      const status = await api.connectStorage({ kind: googleDrive });
      if (!status.login_url) throw new Error('no login_url');
      if (mounted.current) setWaiting(true);
      await transport.openUrl(status.login_url);
    } catch (err) {
      fail(err);
    } finally {
      if (mounted.current) setBusy(false);
    }
  }, [api, transport, fail]);

  useEffect(() => {
    if (!waiting) return;
    let live = true;
    let timer: ReturnType<typeof setTimeout> | undefined;
    const poll = async () => {
      try {
        const status = await api.storageStatus();
        if (!live) return;
        if (status.state === 'connected') {
          setWaiting(false);
          done.current.onConnected(status);
          return;
        }
      } catch (err) {
        if (live) fail(err);
        return;
      }
      if (live) timer = setTimeout(() => void poll(), storagePollMs);
    };
    timer = setTimeout(() => void poll(), storagePollMs);
    return () => {
      live = false;
      clearTimeout(timer);
    };
  }, [waiting, api, fail]);

  return { waiting, busy, error, start };
}
