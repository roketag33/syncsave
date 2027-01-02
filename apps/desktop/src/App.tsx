// The window of the desktop application (ECR-16 to ECR-20, ECR-22, ECR-24):
// global status, Sync now, banners, the Games tab, the detail and history
// of a game, the saves to decide, Problems; the stopped screen when the
// local API does not answer. One modal state at most: a dialog never opens
// over another. Before it, the setup of story 4.5 (ECR-10 to ECR-15) while
// the Device has no account or has not ended its setup; the Devices tab
// (ECR-21) beside the Games tab. Story 4.6: the Settings tab (ECR-26), ECR-27
// while the licence suspends the upload, and the system notifications
// (ECR-23, through useDaemon).
import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import { createClient, type ConflictEntry, type HistoryEntry, type LocalApi, type SaveKey, type StatusResult } from './api/client';
import { DaemonUnreachableError, LocalApiError, type Transport } from './api/transport';
import { Banners } from './components/Banners';
import { ConflictDialog } from './components/ConflictDialog';
import { ConflictList } from './components/ConflictList';
import { CoversQuestion, CoversSection } from './components/Covers';
import { DaemonStopped } from './components/DaemonStopped';
import { DevicesView } from './components/DevicesView';
import { GameDetail } from './components/GameDetail';
import { GamePanel } from './components/GamePanel';
import { Header } from './components/Header';
import { appMenuLabels } from './model/appmenu';
import { EmulatorPicker } from './components/EmulatorPicker';
import { NewSave } from './components/Playthroughs';
import { ProfilesSection } from './components/Profiles';
import { FolderBanner } from './components/FolderBanner';
import { MisplacedBanner } from './components/MisplacedBanner';
import { LicencePaused, rememberLicenceCause, seenLicenceCause } from './components/LicencePaused';
import { Onboarding, type SetupState } from './components/Onboarding';
import { ProblemsView } from './components/ProblemsView';
import { RestoreDialog } from './components/RestoreDialog';
import { Shelf } from './components/Shelf';
import { SettingsView } from './components/SettingsView';
import { Toasts, toastText } from './components/Toast';
import { Traveller } from './components/Traveller';
import { UpdateBanner } from './components/UpdateBanner';
import { WhoPlays, WhoWaits } from './components/WhoPlays';
import { useAppUpdate } from './hooks/useAppUpdate';
import { useArrivingCovers, useCovers } from './hooks/useCovers';
import { useGamepad } from './hooks/useGamepad';
import { pollHiddenMs, useDaemon, type RestartState, type ToastArg } from './hooks/useDaemon';
import { useLibrary, type LibraryChange } from './hooks/useLibrary';
import { createTranslator, storageKey, type Lang } from './i18n';
import { concernsHere, emulatorNames, findEntry, formatDate, sameKey, saveKeyId } from './model/conflicts';
import { buildRows, type RowSave } from './model/games';
import { conflictCount, globalState } from './model/global';
import { inGameModel, readBack, readInGame } from './model/ingame';
import { forgetNotTaken, restoreToast, waitingUpload } from './model/history';
import { currentSave, gamesOf, libraryErrorKey, libraryGame, playerHere, playthroughName, profileName } from './model/library';
import { allProblems, withActiveProblem } from './model/problems';
import { pictureOf, shelfGames } from './model/shelf';
import { trayModel } from './model/tray';

type Screen = 'games' | 'problems' | 'conflicts' | 'game' | 'new_save' | 'devices' | 'settings';
/** The tabs the main window may open on. */
export type Tab = 'games' | 'devices' | 'settings';

/**
 * The open dialog, with the id of the last toast shown when it opened: the
 * dialog announces the toasts that come after (aria-modal hides the rest).
 */
type ModalState =
  | { kind: 'conflict'; entry: ConflictEntry; toastFloor: number; launchId?: string }
  | { kind: 'restore'; save: RowSave; entry: HistoryEntry; toastFloor: number }
  | { kind: 'licence'; cause: string | undefined; toastFloor: number }
  | null;
type ModalRequest =
  | { kind: 'conflict'; entry: ConflictEntry }
  | { kind: 'restore'; save: RowSave; entry: HistoryEntry }
  | { kind: 'licence'; cause: string | undefined };

/** Who the toast of a choice names: the Device that sent the Version kept. */
function chosenDevice(entry: ConflictEntry, versionId: string): ToastArg {
  const chosen = entry.versions.find((v) => v.version_id === versionId);
  if (chosen && chosen.device_name.trim() !== '') return chosen.device_name;
  return { key: chosen?.this_device ? 'desktop.card.this_device_name' : 'desktop.card.other_device' };
}

function MainWindow({
  transport,
  api,
  lang,
  initialTab,
  onConnected,
  onLang = () => undefined,
  setup = null,
  onSetup = () => undefined,
  background = false,
  unseen = false,
  after = null,
  misplaced = false,
  platform,
}: {
  transport: Transport;
  api: LocalApi;
  lang: Lang;
  /** The tab the window opens on; the Games tab by default. */
  initialTab?: Tab;
  /** The local API answers a status, at first or after the stopped screen. */
  onConnected?: () => void;
  /** The player chose another language in Settings: every text changes, without a restart (E04-REQ-87). */
  onLang?: (lang: Lang) => void;
  /** The setup the Daemon keeps (the agreement to the reports, story 4.6). */
  setup?: SetupState | null;
  onSetup?: (setup: SetupState) => void;
  /** This window was opened hidden, to tell what happened. */
  background?: boolean;
  /** Nobody looked at it yet. */
  unseen?: boolean;
  /** The game that has just ended, on which the shelf opens. */
  after?: string | null;
  /** macOS: the application is not in an Applications folder. */
  misplaced?: boolean;
  /** The system, for a save to say "on this PC". */
  platform?: string;
}) {
  const t = useMemo(() => createTranslator(lang), [lang]);
  const { library, answered, busy: libraryBusy, change, open, reload, follow: followLibrary } = useLibrary(api);
  const coversView = useCovers(api, lang);
  const { covers, look, turn, answer, follow: followCovers } = coversView;
  const follow = useCallback<(status: StatusResult) => Promise<void>>(
    async (status) => {
      if (await followLibrary(status)) await followCovers();
    },
    [followLibrary, followCovers],
  );
  // A window nobody looks at goes once nothing is left to do or to tell; the
  // shell refuses while it shows. A dialog or a change in progress keeps it.
  const occupied = useRef(false);
  const onQuiet = useCallback(
    (mark: string) => {
      if (!occupied.current) void transport.rest(mark);
    },
    [transport],
  );
  const [view, actions] = useDaemon(api, transport, undefined, t, follow, background, onQuiet);
  const { refresh } = actions;
  // What a change wrote shows with the next status.
  const changeLibrary = useCallback<LibraryChange>((run) => change(run).finally(refresh), [change, refresh]);
  const openGame = useCallback<typeof open>(
    async (request) => {
      await transport.gameComing();
      return open(request).finally(refresh);
    },
    [transport, open, refresh],
  );
  const [screen, setScreen] = useState<Screen>(initialTab ?? 'games');
  // "Who's playing?" comes first, whatever the number of players (decided by the
  // user on 2027-01-01), when somebody opens the window; then when the player
  // asks for it. Never after a game: the same one plays.
  const [asking, setAsking] = useState<'first' | 'asked' | null>(screen === 'games' && after === null ? 'first' : null);
  // Settings opened from ECR-27 "Enter a licence key": the key field takes the focus.
  const [focusLicence, setFocusLicence] = useState(false);
  // Once the local API answers a status (again), the setup is read again
  // when it could not be (story 4.5).
  const connected = useRef(false);
  useEffect(() => {
    if (view.unreachable) {
      connected.current = false;
      return;
    }
    if (view.status !== null && !connected.current) {
      connected.current = true;
      onConnected?.();
    }
  }, [view.unreachable, view.status, onConnected]);
  const [gameId, setGameId] = useState<string | null>(after);
  /** Counts the games the window came back from: what "Play" said of the last one goes. */
  const [backs, setBacks] = useState(0);
  const toShelf = useRef(after !== null);
  useEffect(
    () =>
      transport.onGameOver((game) => {
        toShelf.current = true;
        setScreen('games');
        setAsking(null);
        setGameId(game);
        setBacks((n) => n + 1);
        refresh();
      }),
    [transport, refresh],
  );
  const [modal, setModal] = useState<ModalState>(null);
  const { update, busy: updating, apply: applyUpdate } = useAppUpdate(api, view.status, refresh);
  const working =
    modal !== null || view.launches.length > 0 || libraryBusy || view.syncInFlight || updating || view.restart === 'restarting';
  useEffect(() => {
    occupied.current = working;
  }, [working]);
  // A stopped Daemon closes the dialog: it would come back stale, without
  // its focus, when the Daemon restarts.
  if (view.unreachable && modal !== null) setModal(null);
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
  const shelf = useMemo(() => shelfGames(rows, library, t), [rows, library, t]);
  const coverless = shelf.filter((g) => g.game !== undefined && !pictureOf(g.game, 'covers').cover).length;
  useArrivingCovers(coversView, coverless, reload);
  const names = useMemo(() => emulatorNames(view.status), [view.status]);
  const requestError = view.requestError ?? view.statusError;
  // The last refused update, until one succeeds (story 4.1, INV-9).
  const updateFailure = view.status?.update_failure ?? null;
  const denied = view.status?.denied_emulators;
  const problems = useMemo(
    () => allProblems(rows, requestError, updateFailure, denied),
    [rows, requestError, updateFailure, denied],
  );
  // A toast of a failure leaves with its entry in Problems (E04-REQ-14); an
  // information toast stays its time.
  const toasts = withActiveProblem(view.toasts, problems);
  // The open Conflicts as the local API lists them; the status until it
  // answers. The banner, the menu and the status line show the same count.
  const listed = useMemo(() => {
    if (!view.conflicts) return null;
    const here = new Set([...view.names.keys(), ...rows.map((row) => row.id)]);
    return { ...view.conflicts, conflicts: (view.conflicts.conflicts ?? []).filter((e) => concernsHere(e, here)) };
  }, [view.conflicts, view.names, rows]);
  const conflicts = listed ? listed.conflicts.length : conflictCount(rows);

  // Back on the games (from Problems or the stopped screen), the keyboard
  // focus goes to the Games tab, the title of that view (E04-REQ-20).
  const gamesTab = useRef<HTMLButtonElement>(null);
  // A status that fails says why on the games.
  const who = asking !== null && !unseen && (view.status !== null || view.statusError === null);
  const shown = view.unreachable ? 'stopped' : who ? 'who' : screen;
  const previous = useRef(shown);
  useEffect(() => {
    if (previous.current !== shown && shown === 'games') {
      // Once the player is chosen, the next choice is the game; back from the
      // pages of a game, it is that game.
      const from = ['who', 'game', 'new_save'].includes(previous.current);
      const first = from ? document.querySelector<HTMLElement>('.shelf__cart[aria-current="true"]') : null;
      (first ?? gamesTab.current)?.focus();
    }
    previous.current = shown;
  }, [shown]);
  // Back from a game, the keyboard and the gamepad are on that game.
  useEffect(() => {
    if (!toShelf.current || shown !== 'games' || library === null) return;
    const cart = document.querySelector<HTMLElement>('.shelf__cart[aria-current="true"]');
    if (!cart) return;
    toShelf.current = false;
    cart.focus();
  }, [shown, library, shelf, backs]);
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

  const { syncNow, loadConflicts, later, resolve, restore, notify, releaseLaunch } = actions;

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
  const lastToast = view.toasts.at(-1)?.id ?? 0;
  const openModal = (next: ModalRequest) => setModal((current) => current ?? { ...next, toastFloor: lastToast });

  // Story 4.3 (E04-REQ-103, E04-REQ-104): a game started by syncsave run
  // waits for the choice on a Conflict: when no dialog is open, the dialog
  // of that Conflict opens, once per set of Saves the launch waits for, as
  // "Decide" opens it: after a choice on one Save of a launch that waits
  // for several, the dialog of the next one opens. A launch whose Saves are
  // not in the Conflicts read without error cannot be shown: it is
  // released, the game starts with the save of this Device.
  const [launchesSeen, setLaunchesSeen] = useState<readonly string[]>([]);
  const [launchesUnshown, setLaunchesUnshown] = useState<readonly string[]>([]);
  const { launches, conflicts: conflictsRead, conflictsLoading } = view;
  const launchToken = (l: { launch_id: string; conflicts: readonly SaveKey[] }) =>
    `${l.launch_id} ${l.conflicts.map(saveKeyId).join(',')}`;
  // A dialog opened by this render: no second one opens beside it.
  let opening = false;
  if (modal === null && !view.unreachable && conflictsRead !== null && !conflictsLoading) {
    const next = launches.find((l) => !launchesSeen.includes(launchToken(l)));
    if (next) {
      setLaunchesSeen([...launchesSeen, launchToken(next)]);
      const entry = next.conflicts
        .map((key) => findEntry(conflictsRead.conflicts, key))
        .find((e): e is ConflictEntry => e !== undefined);
      if (entry) {
        opening = true;
        setModal({ kind: 'conflict', entry, toastFloor: lastToast, launchId: next.launch_id });
      } else setLaunchesUnshown([...launchesUnshown, next.launch_id]);
    }
  }

  // Story 4.6, E04-REQ-91: while the licence suspends the upload, ECR-27
  // opens once for each new cause, when no other dialog is open; the cause
  // shown is kept across launches. Settings > Licence opens it again.
  const licence = view.status?.licence;
  const [licenceSeen, setLicenceSeen] = useState<string | null>(() => seenLicenceCause());
  if (modal === null && !opening && !view.unreachable && licence?.upload_suspended) {
    const cause = licence.cause ?? 'unknown';
    if (cause !== licenceSeen) {
      setLicenceSeen(cause);
      setModal({ kind: 'licence', cause: licence.cause, toastFloor: lastToast });
    }
  }
  useEffect(() => {
    if (licenceSeen !== null) rememberLicenceCause(licenceSeen);
  }, [licenceSeen]);
  const launchesReleased = useRef(new Set<string>());
  useEffect(() => {
    for (const id of launchesUnshown) {
      if (launchesReleased.current.has(id)) continue;
      launchesReleased.current.add(id);
      void releaseLaunch(id);
    }
  }, [launchesUnshown, releaseLaunch]);

  // Never before a choice that waits: a Conflict, a game on hold. Nor without
  // the players, which an older Daemon does not know.
  const choiceWaits = modal !== null || opening || launches.length > 0 || screen !== 'games';
  if (asking !== null && !view.unreachable && (choiceWaits || (answered && library === null) || (asking === 'first' && conflicts > 0))) {
    setAsking(null);
  }

  // The toasts that came while the dialog is open, announced inside it.
  const live = modal
    ? toasts
        .filter((toast) => toast.id > modal.toastFloor)
        .map((toast) => toastText(toast, t))
        .join(' ')
    : '';

  const game = screen === 'game' || screen === 'new_save' ? rows.find((r) => r.id === gameId) : undefined;
  const played = game ? libraryGame(library, game.system, game.titleId) : undefined;
  const player = playerHere(library);
  const onChosen = (name: string, here: boolean) => {
    setHistoryReload((n) => n + 1);
    // Not there yet: its slot says what it waits for.
    if (here) notify('desktop.playthroughs.opened', { name });
  };
  // Escape, and the right button of a gamepad: back to the games.
  const away = shown !== 'games' && shown !== 'who' && shown !== 'stopped' && modal === null;
  useEffect(() => {
    if (!away) return;
    const onKey = (e: KeyboardEvent) => {
      if (e.key !== 'Escape' || e.defaultPrevented || e.target instanceof HTMLInputElement || e.target instanceof HTMLSelectElement) return;
      setScreen('games');
    };
    window.addEventListener('keydown', onKey);
    return () => window.removeEventListener('keydown', onKey);
  }, [away]);
  const changePlayer = () => {
    setScreen('games');
    setAsking('asked');
  };
  const play = async (id: string) => {
    // The one who already plays: nothing to change, nothing to wait for.
    if (id !== library?.profile) {
      const outcome = await changeLibrary((a) => a.useProfile({ id }));
      if (!outcome.ok) return outcome;
      // Another player, another shelf: it opens on their last game.
      setGameId(null);
    }
    setAsking(null);
    setScreen('games');
    return { ok: true as const, value: null };
  };
  const chooseProfile = async (id: string) => {
    const outcome = await changeLibrary((a) => a.useProfile({ id }));
    if (!outcome.ok) {
      if (outcome.code !== 'busy') notify(libraryErrorKey(outcome.code));
      return;
    }
    const chosen = outcome.value.profiles.find((p) => p.id === outcome.value.profile);
    if (chosen) notify('desktop.profiles.opened', { name: profileName(chosen, t) });
  };

  let content;
  if (screen === 'settings') {
    content = (
      <SettingsView
        api={api}
        transport={transport}
        t={t}
        lang={lang}
        onLang={onLang}
        setup={setup}
        onSetup={onSetup}
        licence={licence}
        automaticUpdates={view.status?.update?.automatic}
        focusLicence={focusLicence}
        onShowLicence={() => openModal({ kind: 'licence', cause: licence?.cause })}
        onUnreachable={actions.refresh}
        onRefresh={actions.refresh}
        profiles={
          <>
            {library ? (
              <ProfilesSection library={library} busy={libraryBusy} t={t} onChange={changeLibrary} onUse={(id) => void chooseProfile(id)} />
            ) : null}
            {covers && (covers.available || covers.answered) ? (
              <CoversSection covers={covers} t={t} onAnswer={answer} onOpen={(url) => void transport.openUrl(url).catch(() => undefined)} />
            ) : null}
          </>
        }
      />
    );
  } else if (screen === 'devices') {
    content = (
      <DevicesView
        api={api}
        t={t}
        lang={lang}
        trialHint={view.status?.licence?.licence_state === 'trial'}
        onUnreachable={actions.refresh}
      />
    );
  } else if (screen === 'problems') {
    content = (
      <ProblemsView
        problems={problems}
        t={t}
        onBack={() => setScreen('games')}
        onRetry={() => void syncNow()}
        onSendAnyway={(targets) => void actions.sendAnyway(targets)}
        busy={view.syncInFlight}
        onCheckUpdate={() =>
          void api
            .updateCheck()
            .catch(() => undefined)
            .finally(() => actions.refresh())
        }
      />
    );
  } else if (screen === 'conflicts') {
    content = (
      <ConflictList
        conflicts={listed}
        error={view.conflictsError}
        loading={view.conflictsLoading}
        t={t}
        gameNames={view.names}
        onBack={() => setScreen('games')}
        onRetry={() => void loadConflicts()}
        onDecide={(entry) => {
          // The cards may be stale: read the list again (one read at a
          // time, never beside a status); the dialog follows the new read.
          openModal({ kind: 'conflict', entry });
          void loadConflicts();
        }}
      />
    );
  } else if (game && played && screen === 'new_save') {
    content = (
      <NewSave
        game={played}
        busy={libraryBusy}
        t={t}
        onChange={changeLibrary}
        onCreated={(name, here) => {
          setScreen('games');
          onChosen(name, here);
        }}
      />
    );
  } else if (game) {
    const held = played?.playthroughs.find((p) => p.here) ?? currentSave(played);
    content = (
      <GameDetail
        row={game}
        t={t}
        lang={lang}
        names={names}
        reload={historyReload}
        history={actions.history}
        onRestore={(save, entry) => openModal({ kind: 'restore', save, entry })}
        held={held ? playthroughName(held, t) : undefined}
      />
    );
  } else {
    content = (
      <Shelf
        // Each player has a shelf of their own.
        key={library?.profile}
        games={shelf}
        loading={view.status === null}
        known={library !== null || answered}
        api={api}
        t={t}
        lang={lang}
        title={player ? gamesOf(profileName(player, t), t) : t('desktop.tab.games')}
        chosen={gameId}
        onChoose={setGameId}
        look={look}
        onLook={turn}
        onLeave={player ? changePlayer : undefined}
        panel={(shelf) => (
          <GamePanel
            key={`${shelf.id} ${backs}`}
            shelf={shelf}
            busy={libraryBusy}
            offline={global.offline}
            t={t}
            lang={lang}
            platform={platform}
            onChange={changeLibrary}
            onOpen={openGame}
            onOpened={() => transport.gameOpened(shelf.id, readBack())}
            onChosen={onChosen}
            onNew={() => {
              setGameId(shelf.id);
              setScreen('new_save');
            }}
            onHistory={() => {
              setGameId(shelf.id);
              setScreen('game');
            }}
            onDecide={openConflicts}
            onSync={() => void syncNow()}
            look={look}
            question={
              look === 'covers' && covers?.available && !covers.answered && coverless > 0 ? (
                <CoversQuestion covers={covers} t={t} lang={lang} onAnswer={answer} onYes={() => notify('desktop.covers.coming')} />
              ) : null
            }
          />
        )}
        // An emulator that was not found (ECR-25): what it holds leaves at once.
        missing={
          <EmulatorPicker
            api={api}
            transport={transport}
            t={t}
            onLinked={(_, saves) => {
              if (saves) setGameId(null);
              void syncNow();
            }}
            onUnreachable={actions.refresh}
          />
        }
      />
    );
  }

  let dialog = null;
  if (modal?.kind === 'conflict') {
    // The Conflict as last read: a Version that joined it since the dialog
    // opened shows as a new card.
    const entry = findEntry(view.conflicts?.conflicts, modal.entry.key) ?? modal.entry;
    dialog = (
      <ConflictDialog
        entry={entry}
        offline={view.conflicts?.offline ?? false}
        t={t}
        lang={lang}
        names={names}
        gameNames={view.names}
        live={live}
        onLater={() => {
          // "Later" and Escape keep the Conflict open (INV-18).
          setModal(null);
          void later(entry);
        }}
        onClose={() => {
          // A game that waited for this dialog starts with the save of this
          // Device: the dialog does not open again for it.
          if (modal.launchId) void releaseLaunch(modal.launchId);
          setModal(null);
          void loadConflicts();
        }}
        onResolve={async (versionId, keepBoth) => {
          const outcome = await resolve(entry, versionId, keepBoth);
          if (outcome.ok) {
            setModal(null);
            if (keepBoth) notify('desktop.conflict.kept_both');
            else notify('conflict.done', { device: chosenDevice(entry, versionId) });
          }
          return outcome;
        }}
      />
    );
  } else if (modal?.kind === 'licence') {
    dialog = (
      <LicencePaused
        api={api}
        transport={transport}
        t={t}
        cause={modal.cause}
        live={live}
        onClose={() => setModal(null)}
        onEnterKey={() => {
          setModal(null);
          setFocusLicence(true);
          setScreen('settings');
        }}
        onUnreachable={actions.refresh}
        onSynced={actions.refresh}
      />
    );
  } else if (modal?.kind === 'restore') {
    const { save, entry } = modal;
    const bindings = view.status?.saves.find((s) => s.key && sameKey(s.key, save.key))?.bindings ?? [];
    dialog = (
      <RestoreDialog
        entry={entry}
        t={t}
        lang={lang}
        names={names}
        waiting={waitingUpload(bindings)}
        live={live}
        onCancel={() => setModal(null)}
        onConfirm={async () => {
          const outcome = await restore({ adapter: save.adapter, title_id: save.key.title_id, version: entry.version_id });
          if (outcome.ok) {
            forgetNotTaken(save.key, entry.version_id);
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
      ) : who ? (
        <>
          <FolderBanner status={view.status} t={t} />
          {view.status !== null && library !== null ? (
            <WhoPlays
              library={library}
              t={t}
              onPlay={play}
              onName={(named) => changeLibrary((a) => a.putProfile(named))}
              onBack={() => setAsking(null)}
            />
          ) : (
            <WhoWaits t={t} />
          )}
        </>
      ) : (
        <>
          <Header
            global={global}
            t={t}
            onSyncNow={game ? undefined : () => void syncNow()}
            syncDisabled={view.syncInFlight}
            onQuit={onQuit}
            lead={
              game ? (
                <>
                  <button type="button" className="button button--secondary" onClick={() => setScreen('games')}>
                    {t('desktop.action.back')}
                  </button>
                  <p className="header__trail">
                    {player ? <span>{profileName(player, t)} › </span> : null}
                    <strong>{game.name}</strong>
                  </p>
                </>
              ) : player ? (
                <button
                  type="button"
                  className="header__player"
                  data-testid="change-player"
                  title={player.name}
                  onClick={changePlayer}
                >
                  <Traveller player={player} />
                  <span className="header__name">{profileName(player, t)}</span>
                  <span className="header__change">{t('desktop.profiles.change')}</span>
                </button>
              ) : null
            }
            tabs={
              <nav className="tabs" aria-label={t('desktop.tab.games')}>
                <button
                  type="button"
                  className="tab"
                  ref={gamesTab}
                  data-view-title={screen === 'games' ? '' : undefined}
                  aria-current={screen === 'games' || game ? 'page' : undefined}
                  onClick={() => setScreen('games')}
                >
                  {t('desktop.tab.games')}
                </button>
                <button
                  type="button"
                  className="tab"
                  aria-current={screen === 'devices' ? 'page' : undefined}
                  onClick={() => setScreen('devices')}
                >
                  {t('desktop.tab.devices')}
                </button>
                <button
                  type="button"
                  className="tab"
                  aria-current={screen === 'settings' ? 'page' : undefined}
                  onClick={() => {
                    setFocusLicence(false);
                    setScreen('settings');
                  }}
                  data-testid="tab-settings"
                >
                  {t('desktop.tab.settings')}
                </button>
              </nav>
            }
          />
          <MisplacedBanner misplaced={misplaced} t={t} />
          <FolderBanner status={view.status} t={t} />
          <UpdateBanner update={update} t={t} onApply={applyUpdate} />
          <Banners
            conflicts={conflicts}
            problems={problems.length}
            t={t}
            onViewConflicts={openConflicts}
            onViewProblems={() => setScreen('problems')}
          />
          <main className={screen === 'games' ? 'app__main app__main--shelf' : 'app__main'}>{content}</main>
          {dialog}
        </>
      )}
      <Toasts toasts={toasts} t={t} onDismiss={actions.dismissToast} />
    </div>
  );
}

/**
 * A setup read that failed for a reason other than a stopped Daemon or an
 * older Daemon without the setup (404 not_found, which shows the main window).
 */
function setupReadFailed(err: unknown): boolean {
  if (err instanceof DaemonUnreachableError) return false;
  return !(err instanceof LocalApiError && err.status === 404 && err.code === 'not_found');
}

/**
 * The application (story 4.5): the setup while this Device has no account
 * or has not ended its setup (E04-REQ-55: nothing else shows, no tab, no
 * Sync now), else the main window. A Daemon that does not answer, or an older
 * one without the setup (404 not_found), opens the main window (and its stopped screen);
 * the setup is read again when the local API answers. A Daemon that stops
 * during the setup shows the stopped screen at once, then the setup again.
 * Any other failed read shows an error with Retry, and nothing else.
 */
export function App({
  transport,
  lang: initialLang,
  background = false,
  after = null,
}: {
  transport: Transport;
  lang: Lang;
  background?: boolean;
  /** The game that has just ended, on which this window opens. */
  after?: string | null;
}) {
  const api = useMemo(() => createClient(transport), [transport]);
  useGamepad();
  const [lang, setLang] = useState<Lang>(initialLang);
  const t = useMemo(() => createTranslator(lang), [lang]);
  // The mark over a game shows while there is no window: the shell gets its
  // messages as soon as there is one, and again in another language.
  useEffect(() => {
    void transport.setInGame(inGameModel(readInGame(), t));
  }, [transport, t]);
  const [misplaced, setMisplaced] = useState(false);
  const [platform, setPlatform] = useState<string>();
  useEffect(() => {
    let live = true;
    void transport.appInfo().then((info) => {
      if (!live) return;
      setPlatform(info?.platform);
      if (info?.platform !== 'macos') return;
      setMisplaced(info.misplaced === true);
      void transport.setAppMenu(appMenuLabels(t));
    });
    return () => {
      live = false;
    };
  }, [transport, t]);
  const [setup, setSetup] = useState<SetupState | null>(null);
  const [setupRead, setSetupRead] = useState(false);
  // The setup could not be read because the Daemon did not answer: read it
  // again once the main window reaches the Daemon.
  const [setupMissed, setSetupMissed] = useState(false);
  // The setup read failed for another reason: an error with Retry, no tabs.
  const [setupFailed, setSetupFailed] = useState(false);
  const [tab, setTab] = useState<Tab>('games');
  // A Daemon that stopped during the setup: the stopped screen, then the setup.
  const [stopped, setStopped] = useState(false);
  const [restart, setRestart] = useState<RestartState>('idle');
  // Without a reliable tray, closing only minimizes: the setup offers Quit too.
  const [canQuit, setCanQuit] = useState(false);

  const readSetup = useCallback(async () => {
    try {
      const next = await api.setup();
      setSetup(next);
      setStopped(false);
      setSetupMissed(false);
      setSetupFailed(false);
    } catch (err) {
      // A stopped Daemon (or an older one without the setup): the main window shows.
      setSetup(null);
      setSetupMissed(err instanceof DaemonUnreachableError);
      setSetupFailed(setupReadFailed(err));
    } finally {
      setSetupRead(true);
    }
  }, [api]);

  // The first read; readSetup() reads again once the Daemon answers.
  useEffect(() => {
    let live = true;
    api
      .setup()
      .then(
        (next) => {
          if (live) setSetup(next);
        },
        (err: unknown) => {
          if (!live) return;
          setSetupMissed(err instanceof DaemonUnreachableError);
          setSetupFailed(setupReadFailed(err));
        },
      )
      .finally(() => {
        if (live) setSetupRead(true);
      });
    return () => {
      live = false;
    };
  }, [api]);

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

  const chooseLang = useCallback((next: Lang) => {
    setLang(next);
    try {
      localStorage.setItem(storageKey, next);
    } catch {
      // Not recorded: the system language is chosen again at the next start.
    }
  }, []);
  const onUnreachable = useCallback(() => {
    setStopped(true);
    setSetupMissed(true);
  }, []);
  const restartDaemon = useCallback(async () => {
    setRestart('restarting');
    const state = await transport.restartDaemon().catch(() => null);
    const ok = state?.state === 'connected';
    setRestart(ok ? 'idle' : 'failed');
    if (ok) await readSetup();
  }, [transport, readSetup]);
  const onQuit = canQuit ? () => void transport.quit().catch(() => undefined) : undefined;
  const onDone = useCallback((next: 'games' | 'devices') => setTab(next), []);
  const onConnected = useCallback(() => void readSetup(), [readSetup]);

  // A window opened hidden shows no setup to anybody: once there is an account,
  // the main window tells what happened and goes, as always. The setup is back
  // as soon as somebody looks.
  const [unseen, setUnseen] = useState(background);
  useEffect(() => {
    if (!unseen) return;
    const seen = () => {
      if (document.visibilityState === 'visible') setUnseen(false);
    };
    window.addEventListener('focus', seen);
    document.addEventListener('visibilitychange', seen);
    return () => {
      window.removeEventListener('focus', seen);
      document.removeEventListener('visibilitychange', seen);
    };
  }, [unseen]);

  const pending = !stopped && setup !== null && (!setup.enrolled || setup.setup_pending);
  const inSetup = pending && !(unseen && setup.enrolled);
  // A setup left there, its window closed, goes too: the Daemon keeps where it
  // is. Without an account, it may wait for a code: it stays.
  const leaves = inSetup && setup.enrolled;
  useEffect(() => {
    if (!leaves) return;
    const timer = setInterval(() => {
      api.launches().then(
        (read) => transport.rest(read.attention ?? ''),
        () => undefined,
      );
    }, pollHiddenMs);
    return () => clearInterval(timer);
  }, [leaves, api, transport]);
  useEffect(() => {
    if (!inSetup) return;
    document.documentElement.lang = lang;
    transport.setTitle(t('product.name'));
  }, [inSetup, transport, t, lang]);

  if (!setupRead) return <div className="app" data-testid="app-loading" />;
  if (stopped) {
    return (
      <div className="app">
        <main className="app__main">
          <DaemonStopped t={t} restart={restart} onRestart={() => void restartDaemon()} onQuit={onQuit} />
        </main>
      </div>
    );
  }
  if (setupFailed) {
    return (
      <div className="app">
        <main className="app__main">
          <section className="stopped" data-testid="setup-read-failed">
            <p role="alert">{t('desktop.setup.load_failed')}</p>
            <button type="button" className="button button--primary" onClick={() => void readSetup()}>
              {t('desktop.action.retry')}
            </button>
          </section>
        </main>
      </div>
    );
  }
  if (inSetup) {
    return (
      <div className="app">
        <MisplacedBanner misplaced={misplaced} t={t} />
        <Onboarding
          api={api}
          transport={transport}
          setup={setup}
          t={t}
          lang={lang}
          onLang={chooseLang}
          onSetup={setSetup}
          onDone={onDone}
          onUnreachable={onUnreachable}
          onQuit={onQuit}
          platform={platform}
        />
      </div>
    );
  }
  return (
    <MainWindow
      key={tab}
      transport={transport}
      api={api}
      lang={lang}
      initialTab={tab}
      onConnected={setupMissed ? onConnected : undefined}
      onLang={chooseLang}
      setup={setup}
      onSetup={setSetup}
      background={background}
      unseen={unseen}
      after={after}
      misplaced={misplaced}
      platform={platform}
    />
  );
}
