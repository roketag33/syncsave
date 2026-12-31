// The update of the application, as the window shows it: the Daemon looks for
// a version by itself (status.update), one press of the button downloads it,
// installs it and opens the application again. A game postpones it; it goes on
// after the game, asked by this window while somebody looks at it, and by the
// shell otherwise (src-tauri/src/rest.rs), which installs an automatic version
// too.
import { useCallback, useEffect, useRef, useState } from 'react';
import type { LocalApi, StatusResult } from '../api/client';
import { DaemonUnreachableError } from '../api/transport';
import { errorCode } from './useDaemon';

/** How long an installed version may take to close the application, before the button is back. */
export const installingMs = 3 * 60_000;

export type AppUpdate =
  | { kind: 'none' }
  | { kind: 'available' }
  /** Asked; the Daemon waits for the end of a synchronisation, or begins. */
  | { kind: 'preparing' }
  | { kind: 'downloading'; received: number; size: number }
  | { kind: 'installing' }
  /** Asked during a game: it goes on after. */
  | { kind: 'waiting' }
  | { kind: 'failed'; code: string };

export function useAppUpdate(
  api: LocalApi,
  status: StatusResult | null,
  onRefresh: () => void,
): { update: AppUpdate; busy: boolean; apply: () => void } {
  const [busy, setBusy] = useState(false);
  const [installed, setInstalled] = useState(false);
  const [failure, setFailure] = useState<string | null>(null);
  /** This run downloaded something: what follows is the install. */
  const [downloaded, setDownloaded] = useState(false);
  const running = useRef(false);
  const mounted = useRef(true);
  const timer = useRef<ReturnType<typeof setTimeout> | null>(null);
  useEffect(() => {
    mounted.current = true;
    return () => {
      mounted.current = false;
      if (timer.current !== null) clearTimeout(timer.current);
    };
  }, []);

  const progress = status?.update_progress;
  if (progress && busy && !downloaded) setDownloaded(true);

  const apply = useCallback(() => {
    if (running.current) return;
    running.current = true;
    setBusy(true);
    setFailure(null);
    setDownloaded(false);
    api
      .updateApply()
      .then(
        (result) => {
          if (!mounted.current) return;
          if (result.state === 'installed') {
            setInstalled(true);
            timer.current = setTimeout(() => setInstalled(false), installingMs);
          } else if (result.state === 'refused' || result.state === 'disabled') setFailure(result.code ?? '');
        },
        (err: unknown) => {
          // A download longer than the wait goes on in the Daemon; a Daemon
          // that stops is the business of the status.
          const code = errorCode(err);
          if (mounted.current && !(err instanceof DaemonUnreachableError) && code !== 'daemon_timeout') setFailure(code);
        },
      )
      .finally(() => {
        running.current = false;
        if (mounted.current) setBusy(false);
        onRefresh();
      });
  }, [api, onRefresh]);

  // What the player asked during a game, once it ended.
  const resumes = status?.update?.waiting === true && status.update.ready && !busy && !installed;
  useEffect(() => {
    if (resumes && document.visibilityState === 'visible') apply();
  }, [resumes, status, apply]);

  let update: AppUpdate = { kind: 'none' };
  if (installed) update = { kind: 'installing' };
  else if (progress) update = { kind: 'downloading', received: progress.received_bytes, size: progress.size_bytes };
  else if (busy) update = { kind: downloaded ? 'installing' : 'preparing' };
  else if (status?.update?.waiting) update = { kind: 'waiting' };
  else if (failure !== null) update = { kind: 'failed', code: failure };
  else if (status?.update?.available_version) update = { kind: 'available' };
  return { update, busy: busy || installed || progress !== undefined, apply };
}
