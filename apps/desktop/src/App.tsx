// The window of the desktop application (ECR-16 to ECR-20, ECR-22, ECR-24):
// global status, Sync now, banners, the Games tab, the detail and history
// of a game, the saves to decide, Problems; the stopped screen when the
// local API does not answer. One modal state at most: a dialog never opens
// over another.
import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { createClient, type ConflictEntry, type HistoryEntry } from './api/client';
import type { Transport } from './api/transport';
import { Banners } from './components/Banners';
import { ConflictDialog } from './components/ConflictDialog';
import { ConflictList } from './components/ConflictList';
import { DaemonStopped } from './components/DaemonStopped';
import { GameDetail } from './components/GameDetail';
import { GameList } from './components/GameList';
import { Header } from './components/Header';
import { ProblemsView } from './components/ProblemsView';
import { RestoreDialog } from './components/RestoreDialog';
import { Toasts } from './components/Toast';
import { useDaemon, type ToastArg } from './hooks/useDaemon';
import { createTranslator, type Lang } from './i18n';
import { emulatorNames, formatDate } from './model/conflicts';
import { buildRows, type RowSave } from './model/games';
import { conflictCount, globalState } from './model/global';
import { restoreToast } from './model/history';
import { allProblems, withActiveProblem } from './model/problems';
import { trayModel } from './model/tray';

type Screen = 'games' | 'problems' | 'conflicts' | 'game';

type ModalState = { kind: 'conflict'; entry: ConflictEntry } | { kind: 'restore'; save: RowSave; entry: HistoryEntry } | null;

/** Who the toast of a choice names: the Device that sent the Version kept. */
function chosenDevice(entry: ConflictEntry, versionId: string): ToastArg {
  const chosen = entry.versions.find((v) => v.version_id === versionId);
  if (chosen && chosen.device_name.trim() !== '') return chosen.device_name;
  return { key: chosen?.this_device ? 'desktop.card.this_device_name' : 'desktop.card.other_device' };
}

export function App({ transport, lang }: { transport: Transport; lang: Lang }) {
  const api = useMemo(() => createClient(transport), [transport]);
  const t = useMemo(() => createTranslator(lang), [lang]);
  const [view, actions] = useDaemon(api, transport);
  const [screen, setScreen] = useState<Screen>('games');
  const [gameId, setGameId] = useState<string | null>(null);
  const [modal, setModal] = useState<ModalState>(null);
  const [historyReload, setHistoryReload] = useState(0);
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
  const names = useMemo(() => emulatorNames(view.status), [view.status]);
  const requestError = view.requestError ?? view.statusError;
  const problems = useMemo(() => allProblems(rows, requestError), [rows, requestError]);
  // A toast of a failure leaves with its entry in Problems (E04-REQ-14); an
  // information toast stays its time.
  const toasts = withActiveProblem(view.toasts, problems);
  // The open Conflicts as the local API lists them; the status until it
  // answers. The banner, the menu and the status line show the same count.
  const conflicts = view.conflicts ? (view.conflicts.conflicts ?? []).length : conflictCount(rows);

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
    conflicts,
  });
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

  const { syncNow, loadConflicts, later, resolve, restore, notify } = actions;

  const openConflicts = useCallback(() => {
    setScreen('conflicts');
    void loadConflicts();
  }, [loadConflicts]);

  useEffect(
    () =>
      transport.onTrayAction((action) => {
        if (action === 'sync_now') void syncNow();
        if (action === 'conflicts') openConflicts();
        if (action === 'open') setScreen('games');
      }),
    [transport, syncNow, openConflicts],
  );

  /** Opens a dialog only when none is open. */
  const openModal = (next: NonNullable<ModalState>) => setModal((current) => current ?? next);

  const game = screen === 'game' ? rows.find((r) => r.id === gameId) : undefined;

  let content;
  if (screen === 'problems') {
    content = (
      <ProblemsView
        problems={problems}
        t={t}
        onBack={() => setScreen('games')}
        onRetry={() => void syncNow()}
        onSendAnyway={(targets) => void actions.sendAnyway(targets)}
        busy={view.syncInFlight}
      />
    );
  } else if (screen === 'conflicts') {
    content = (
      <ConflictList
        conflicts={view.conflicts}
        error={view.conflictsError}
        loading={view.conflictsLoading}
        t={t}
        gameNames={view.names}
        onBack={() => setScreen('games')}
        onRetry={() => void loadConflicts()}
        onDecide={(entry) => openModal({ kind: 'conflict', entry })}
      />
    );
  } else if (game) {
    content = (
      <GameDetail
        row={game}
        t={t}
        lang={lang}
        names={names}
        reload={historyReload}
        history={actions.history}
        onBack={() => setScreen('games')}
        onRestore={(save, entry) => openModal({ kind: 'restore', save, entry })}
      />
    );
  } else {
    content = (
      <GameList
        rows={rows}
        loading={view.status === null}
        t={t}
        activity={view.activity.changedAt}
        now={view.statusAt}
        onOpen={(id) => {
          setGameId(id);
          setScreen('game');
        }}
      />
    );
  }

  let dialog = null;
  if (modal?.kind === 'conflict') {
    const { entry } = modal;
    dialog = (
      <ConflictDialog
        entry={entry}
        offline={view.conflicts?.offline ?? false}
        t={t}
        lang={lang}
        names={names}
        gameNames={view.names}
        onLater={() => {
          // "Later" and Escape keep the Conflict open (INV-18).
          setModal(null);
          void later(entry);
        }}
        onResolve={async (versionId) => {
          const outcome = await resolve(entry, versionId);
          if (outcome.ok) {
            setModal(null);
            notify('conflict.done', { device: chosenDevice(entry, versionId) });
          }
          return outcome;
        }}
      />
    );
  } else if (modal?.kind === 'restore') {
    const { save, entry } = modal;
    dialog = (
      <RestoreDialog
        entry={entry}
        t={t}
        lang={lang}
        names={names}
        onCancel={() => setModal(null)}
        onConfirm={async () => {
          const outcome = await restore({ adapter: save.adapter, title_id: save.key.title_id, version: entry.version_id });
          if (outcome.ok) {
            setModal(null);
            setHistoryReload((n) => n + 1);
            const date = formatDate(entry.received_at, lang) ?? t('desktop.card.date_unknown');
            const toast = restoreToast(outcome.value, names, date);
            notify(toast.messageKey, toast.args);
          }
          return outcome;
        }}
      />
    );
  }

  return (
    <div className="app">
      {view.unreachable ? (
        <main className="app__main">
          <DaemonStopped t={t} restart={view.restart} onRestart={() => void actions.restartDaemon()} onQuit={onQuit} />
        </main>
      ) : (
        <>
          <Header global={global} t={t} onSyncNow={() => void syncNow()} syncDisabled={view.syncInFlight} onQuit={onQuit} />
          <Banners
            conflicts={conflicts}
            problems={problems.length}
            t={t}
            onViewConflicts={openConflicts}
            onViewProblems={() => setScreen('problems')}
          />
          <nav className="tabs" aria-label={t('desktop.tab.games')}>
            <button
              type="button"
              className="tab"
              ref={gamesTab}
              aria-current={screen === 'games' || screen === 'game' ? 'page' : undefined}
              onClick={() => setScreen('games')}
            >
              {t('desktop.tab.games')}
            </button>
          </nav>
          <main className="app__main">{content}</main>
          {dialog}
        </>
      )}
      <Toasts toasts={toasts} t={t} onDismiss={actions.dismissToast} />
    </div>
  );
}
