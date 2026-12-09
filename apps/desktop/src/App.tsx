// The window of the desktop application (ECR-16, ECR-24, ECR-22): global
// status, Sync now, banners, the Games tab and Problems; the stopped screen
// when the local API does not answer.
import { useEffect, useMemo, useRef, useState } from 'react';
import { createClient } from './api/client';
import type { Transport } from './api/transport';
import { Banners } from './components/Banners';
import { DaemonStopped } from './components/DaemonStopped';
import { GameList } from './components/GameList';
import { Header } from './components/Header';
import { ProblemsView } from './components/ProblemsView';
import { Toasts } from './components/Toast';
import { useDaemon } from './hooks/useDaemon';
import { createTranslator, type Lang } from './i18n';
import { buildRows } from './model/games';
import { conflictCount, globalState } from './model/global';
import { allProblems, withActiveProblem } from './model/problems';
import { trayModel } from './model/tray';

type Screen = 'games' | 'problems';

export function App({ transport, lang }: { transport: Transport; lang: Lang }) {
  const api = useMemo(() => createClient(transport), [transport]);
  const t = useMemo(() => createTranslator(lang), [lang]);
  const [view, actions] = useDaemon(api, transport);
  const [screen, setScreen] = useState<Screen>('games');
  // Without a reliable tray, closing only minimizes: the window offers Quit.
  const [canQuit, setCanQuit] = useState(false);
  useEffect(() => {
    let live = true;
    void transport
      .quitInWindow()
      .then((value) => {
        if (live) setCanQuit(value);
      })
      .catch(() => undefined);
    return () => {
      live = false;
    };
  }, [transport]);
  const onQuit = canQuit ? () => void transport.quit().catch(() => undefined) : undefined;

  const rows = useMemo(
    () => (view.status ? buildRows(view.status, t, lang, view.names) : []),
    [view.status, t, lang, view.names],
  );
  const requestError = view.requestError ?? view.statusError;
  const problems = useMemo(() => allProblems(rows, requestError), [rows, requestError]);
  // A toast leaves with its entry in Problems (E04-REQ-14).
  const toasts = withActiveProblem(view.toasts, problems);

  // Back on the games (from Problems or the stopped screen), the keyboard
  // focus goes to the Games tab, the title of that view (E04-REQ-20).
  const gamesTab = useRef<HTMLButtonElement>(null);
  const shown = view.unreachable ? 'stopped' : screen;
  const previous = useRef(shown);
  useEffect(() => {
    if (previous.current !== shown && shown === 'games') gamesTab.current?.focus();
    previous.current = shown;
  }, [shown]);
  const global = globalState({
    unreachable: view.unreachable,
    status: view.status,
    rows,
    syncInFlight: view.syncInFlight,
    problems: problems.length,
  });
  const conflicts = conflictCount(rows);
  const tray = trayModel(global, conflicts, t);
  const trayKey = JSON.stringify(tray);

  // Title of the window: the product name, from the catalogue only.
  useEffect(() => {
    document.documentElement.lang = lang;
    transport.setTitle(t('product.name'));
  }, [transport, t, lang]);

  // The notification menu and icon follow the global state (E04-REQ-06, E04-REQ-07).
  useEffect(() => {
    void transport.updateTray(JSON.parse(trayKey)).catch(() => undefined);
  }, [transport, trayKey]);

  const { syncNow } = actions;
  useEffect(
    () =>
      transport.onTrayAction((action) => {
        if (action === 'sync_now') void syncNow();
        if (action === 'conflicts' || action === 'open') setScreen('games');
      }),
    [transport, syncNow],
  );

  return (
    <div className="app">
      {view.unreachable ? (
        <main className="app__main">
          <DaemonStopped t={t} restart={view.restart} onRestart={() => void actions.restartDaemon()} onQuit={onQuit} />
        </main>
      ) : (
        <>
          <Header global={global} t={t} onSyncNow={() => void actions.syncNow()} syncDisabled={view.syncInFlight} onQuit={onQuit} />
          <Banners conflicts={conflicts} problems={problems.length} t={t} onViewProblems={() => setScreen('problems')} />
          <nav className="tabs" aria-label={t('desktop.tab.games')}>
            <button
              type="button"
              className="tab"
              ref={gamesTab}
              aria-current={screen === 'games' ? 'page' : undefined}
              onClick={() => setScreen('games')}
            >
              {t('desktop.tab.games')}
            </button>
          </nav>
          <main className="app__main">
            {screen === 'problems' ? (
              <ProblemsView
                problems={problems}
                t={t}
                onBack={() => setScreen('games')}
                onRetry={() => void actions.syncNow()}
                onSendAnyway={(targets) => void actions.sendAnyway(targets)}
                busy={view.syncInFlight}
              />
            ) : (
              <GameList
                rows={rows}
                loading={view.status === null}
                t={t}
                activity={view.activity.changedAt}
                now={view.statusAt}
              />
            )}
          </main>
        </>
      )}
      <Toasts toasts={toasts} t={t} onDismiss={actions.dismissToast} />
    </div>
  );
}
