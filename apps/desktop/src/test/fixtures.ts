// Synthetic statuses of the local API and an in-memory transport, for the
// unit and component tests. No real save, device or token.
import type {
  ConflictEntry,
  Covers,
  CoversRequest,
  ConflictsResult,
  ConflictVersions,
  HistoryEntry,
  LaunchState,
  LibraryResult,
  OpenGameRequest,
  OpenGameResult,
  SaveKey,
  StateCode,
  StatusBinding,
  StatusResult,
  StatusSave,
} from '../api/client';
import type { GameInfo } from '../model/games';
import type { components } from '../api/generated/schema';
import type { SetupState } from '../components/Onboarding';

type JoinStatus = components['schemas']['JoinStatus'];
type DeviceItem = components['schemas']['DeviceItem'];
type LicenceStatus = components['schemas']['LicenceStatus'];
import type { CallOptions, HttpMethod } from '../api/generated/operations';
import {
  type AppMenuLabels,
  DaemonUnreachableError,
  LocalApiError,
  routePath,
  type AppInfo,
  type InGameModel,
  type InGameState,
  type AutostartState,
  type DaemonStatus,
  type Transport,
  type TrayAction,
  type TrayModel,
} from '../api/transport';

export const titleA = '0100000000010000';
export const titleB = '0100000000020000';
export const titleC = '0100000000030000';
export const profileA = '0123456789ABCDEF0123456789ABCDEF';
export const profileB = 'FEDCBA9876543210FEDCBA9876543210';
export const versionA = 'sha256:' + 'a'.repeat(64);
export const versionB = 'sha256:' + 'b'.repeat(64);
export const versionC = 'sha256:' + 'c'.repeat(64);
export const conflictIdA = '01890000-0000-7000-8000-00000000000a';
export const saveIdA = '01890000-0000-7000-8000-0000000000aa';

const displayNames: Record<string, string> = { eden: 'Eden', lichii: 'Lichii' };

export const allStates: readonly StateCode[] = [
  'up_to_date',
  'local_changes',
  'behind',
  'conflict',
  'unverified',
  'upload_pending',
  'failed',
];

export function binding(adapter: string, state: StateCode, extra: Partial<StatusBinding> = {}): StatusBinding {
  const b: StatusBinding = {
    adapter,
    profile_id: profileA,
    state,
    base_version_id: null,
    pending_write: null,
    ...extra,
  };
  if (!('display_name' in extra) && displayNames[adapter]) b.display_name = displayNames[adapter];
  return b;
}

export function saveKey(titleId: string): SaveKey {
  return { system: 'switch', title_id: titleId, format_family: 'switch-save-fs', slot: 'account' };
}

export function save(titleId: string, bindings: StatusBinding[], extra: Partial<StatusSave> = {}): StatusSave {
  return {
    key: saveKey(titleId),
    bindings,
    ...extra,
  };
}

/** A Version of a Conflict; every field this Device would not know is null. */
export function conflictVersion(extra: Partial<ConflictVersions> = {}): ConflictVersions {
  return {
    version_id: versionA,
    this_device: false,
    adapter: '',
    device_name: '',
    session_duration_ms: null,
    received_at: null,
    size_bytes: null,
    ...extra,
  };
}

/** A distinct Conflict id per game: conflictIdA for titleA, derived from the title id otherwise. */
export function conflictIdOf(titleId: string): string {
  return titleId === titleA ? conflictIdA : `01890000-0000-7000-8000-${titleId.slice(-12).toLowerCase()}`;
}

export function conflictEntry(titleId: string, versions: ConflictVersions[], extra: Partial<ConflictEntry> = {}): ConflictEntry {
  return { key: saveKey(titleId), conflict_id: conflictIdOf(titleId), postponed: false, known_here: true, versions, ...extra };
}

export function historyEntry(extra: Partial<HistoryEntry> = {}): HistoryEntry {
  return { ...conflictVersion(), head: false, in_open_conflict: false, ...extra };
}

export function keylessSave(bindings: StatusBinding[]): StatusSave {
  return { bindings };
}

export function statusOf(saves: StatusSave[], extra: Partial<StatusResult> = {}): StatusResult {
  return { enrolled: true, saves, queue_length: 0, upload_delays: [], sessions: null, ...extra };
}

/** The library of an account with one player and no game. */
export const soloLibrary: LibraryResult = { profile: 'main', profiles: [{ id: 'main', rank: 0 }], games: [] };

/** A Game of GET /v1/games for a Switch title id, named or not. */
export function game(titleId: string, name?: string, extra: Partial<GameInfo> = {}): GameInfo {
  return {
    system: 'switch',
    ref: titleId.toUpperCase(),
    game_id: titleId,
    level: 'internal_id',
    status: name ? 'identified' : 'to_confirm',
    held: false,
    key: { system: 'switch', title_id: titleId, format_family: 'switch-save-fs', slot: 'account' },
    adapters: ['eden'],
    confirmation_pending: false,
    ...(name ? { name, name_source: 'catalog' as const } : {}),
    ...extra,
  };
}

export interface RecordedCall {
  method: HttpMethod;
  path: string;
  options: CallOptions;
}

export interface Deferred<T> {
  promise: Promise<T>;
  resolve: (value: T) => void;
  reject: (err: unknown) => void;
}

export function deferred<T>(): Deferred<T> {
  let resolve!: (value: T) => void;
  let reject!: (err: unknown) => void;
  const promise = new Promise<T>((res, rej) => {
    resolve = res;
    reject = rej;
  });
  return { promise, resolve, reject };
}

/**
 * An in-memory Daemon behind the Transport interface: it answers status
 * from `status`, records every call, and lets a test take over sync and
 * confirmations.
 */
export class FakeTransport implements Transport {
  readonly kind = 'browser' as const;
  status: StatusResult = statusOf([]);
  unreachable = false;
  calls: RecordedCall[] = [];
  trays: TrayModel[] = [];
  titles: string[] = [];
  restarts = 0;
  /** What quitInWindow answers, and how many times quit was called. */
  quitAvailable = false;
  quits = 0;
  /** When set, GET /v1/status fails with it. */
  statusFailure: unknown = null;
  /** What GET /v1/games answers. */
  games: GameInfo[] = [];
  onSync: () => Promise<unknown> = async () => ({ items: [] });
  /** Whether a sync reaches the Service: then GET /v1/setup says first_sync_done, as the Daemon would. */
  syncReaches = true;
  onConfirm: (body: unknown) => Promise<unknown> = async (body) => body;
  /**
   * What GET /v1/library answers, and what a change of it gives (AD-25). By
   * default none, as an older Daemon: the window opens on the games. With one,
   * it asks who plays first.
   */
  library: LibraryResult | null = null;
  onLibrary: (path: string, body: unknown) => Promise<LibraryResult> = async () => this.library ?? soloLibrary;
  /** What GET /v1/game-images answers: a PNG in base64; by default this device has none any more. */
  onGameImage: (id: string) => Promise<{ png: string }> = async () => {
    throw new LocalApiError(404, 'unknown_image');
  };
  /** What GET /v1/covers answers; null is a Daemon that downloads none. */
  covers: Covers | null = null;
  onCovers: (body: CoversRequest) => Promise<Covers> = async (body) => {
    this.covers = { ...(this.covers as Covers), ...body, ...(body.allowed === undefined ? {} : { answered: true }) };
    return this.covers;
  };
  onRemoveCover: (body: { adapter: string; title_id: string }) => Promise<LibraryResult> = async (body) => {
    const game = this.library?.games.find((g) => g.adapter === body.adapter && g.title_id === body.title_id);
    if (!game) throw new LocalApiError(404, 'unknown_game');
    for (const key of ['cover_id', 'cover_source', 'image_id', 'image_kind'] as const) delete game[key];
    return this.library as LibraryResult;
  };
  /** What POST /v1/games/open answers; by default the save asked is in place and the game opens. */
  onOpenGame: (body: OpenGameRequest) => Promise<OpenGameResult> = async (body) => {
    const game = this.library?.games.find((g) => g.adapter === body.adapter && g.title_id === body.title_id);
    if (game && body.playthrough) for (const p of game.playthroughs) p.active = p.here = p.id === body.playthrough;
    return { outcome: game?.opens_game ? 'opened_game' : 'opened_emulator', emulator: 'Eden' };
  };
  /**
   * What GET /v1/conflicts answers; when null, one entry without Versions
   * for each Save the status says is in conflict.
   */
  conflicts: ConflictsResult | null = null;
  /** When set, GET /v1/conflicts fails with it. */
  conflictsFailure: unknown = null;
  onResolve: (body: unknown) => Promise<unknown> = async (body) => ({
    key: saveKey(titleA),
    conflict_id: conflictIdA,
    chosen: (body as { version: string }).version,
    head: (body as { version: string }).version,
    sync: { items: [] },
  });
  onLater: (body: unknown) => Promise<unknown> = async () => ({ conflicts: [] });
  onHistory: (query: Readonly<Record<string, string>>) => Promise<unknown> = async (query) => ({
    key: saveKey(query.title_id ?? titleA),
    save_id: saveIdA,
    versions: [],
  });
  onRestore: (body: unknown) => Promise<unknown> = async (body) => {
    const b = body as { title_id: string; version: string };
    return { key: saveKey(b.title_id), version_id: b.version, head: b.version, sync: { items: [] } };
  };
  /** What GET /v1/launches answers (story 4.3); when set, it fails with launchesFailure. */
  launches: LaunchState[] = [];
  launchesFailure: unknown = null;
  /** POST /v1/launches/release; by default it drops the launch from `launches`. */
  onReleaseLaunch: (body: unknown) => Promise<unknown> = async (body) => {
    const id = (body as { launch_id: string }).launch_id;
    this.launches = this.launches.filter((l) => l.launch_id !== id);
    return { launch_id: id, waiting: false, conflicts: [] };
  };
  /** How many times the window was asked to show itself. */
  windowShown = 0;
  /**
   * What GET /v1/setup answers (story 4.5); by default a linked Device whose
   * setup is ended, so that the main window opens. When set, it fails with
   * setupFailure.
   */
  setup: SetupState = setupState();
  setupFailure: unknown = null;
  /** The answers of the setup operations; by default they change `setup` as the Daemon would. */
  onConsent: (body: unknown) => Promise<unknown> = async (body) => {
    this.setup = { ...this.setup, reports_consent: (body as { consent: boolean }).consent };
    return this.setup;
  };
  /** Google Drive: the Daemon answers with the link to the web account space (story 8.2). */
  onConnectStorage: (body: unknown) => Promise<unknown> = async () => ({ state: 'waiting_login', kind: 'google_drive', login_url: accountLinkUrl });
  onChooseStorage: (body: unknown) => Promise<unknown> = async () => {
    this.setup = { ...this.setup, storage_chosen: true, storage_needed: false };
    return this.setup;
  };
  /** Runs before POST /v1/setup/launch answers (a slow Daemon). */
  onLaunch: () => Promise<void> = async () => undefined;
  onFinishSetup: () => Promise<unknown> = async () => {
    this.setup = { ...this.setup, setup_pending: false };
    return this.setup;
  };
  onCreateAccount: (body: unknown) => Promise<unknown> = async () => {
    this.setup = { ...this.setup, enrolled: true, setup_pending: true, storage_chosen: false, storage_needed: true };
    return accountResult();
  };
  /** The answers of GET /v1/join in order, then the last one again. */
  joins: JoinStatus[] = [];
  onStartJoin: (body: unknown) => Promise<unknown> = async () => this.nextJoin();
  onCancelJoin: () => Promise<unknown> = async () => ({ state: 'none', expires_in_ms: 0 });
  /** What GET /v1/devices answers. */
  devices: DeviceItem[] = [];
  onPair: (body: unknown) => Promise<unknown> = async () => ({ device_name: 'Steam Deck', device_type: 'steam_deck' });
  onRename: (body: unknown) => Promise<unknown> = async (body) => {
    const b = body as { device: string; name: string };
    const device = this.devices.find((d) => d.device_id === b.device);
    if (device) device.name = b.name;
    return { device };
  };
  onRemove: (body: unknown) => Promise<unknown> = async (body) => {
    const b = body as { device: string };
    const device = this.devices.find((d) => d.device_id === b.device);
    if (device) device.state = 'removed';
    return { device };
  };
  /** What POST /v1/scan answers. */
  onScan: () => Promise<unknown> = async () => scanResult([]);
  onLink: (body: unknown) => Promise<unknown> = async (body) =>
    scanResult([(body as { adapter: string }).adapter]);
  onConfirmGame: (body: unknown) => Promise<unknown> = async (body) => body;
  onIgnoreGame: (body: unknown) => Promise<unknown> = async (body) => body;
  /** What the native folder picker gives; null is a cancel. */
  pickedFolder: string | null = null;
  folderPicks = 0;
  /**
   * Story 4.6: POST /v1/licence/key. By default a Device without an account
   * gets a new account whose licence is active (created), a linked one
   * attaches the key.
   */
  onLicenceKey: (body: unknown) => Promise<unknown> = async () => {
    if (!this.setup.enrolled) {
      this.setup = { ...this.setup, enrolled: true, setup_pending: true, storage_chosen: false, storage_needed: true };
      return { outcome: 'created', licence_state: 'active', ...accountResult() };
    }
    return { outcome: 'attached', licence_state: 'active' };
  };
  onAccountLink: () => Promise<unknown> = async () => ({ url: accountLinkUrl, expires_at: '2026-12-01T10:10:00Z' });
  onPurchaseLink: () => Promise<unknown> = async () => ({ url: purchaseLinkUrl, expires_at: '2026-12-01T10:30:00Z' });
  onExport: (body: unknown) => Promise<unknown> = async (body) => ({
    out: (body as { out: string }).out,
    saves: [{ key: saveKey(titleA), version_id: versionA, folder: '/synthetic/export/switch' }],
    offline: false,
    missing: [],
  });
  onStorage: () => Promise<unknown> = async () => ({ state: 'connected', kind: 'webdav', url: 'https://cloud.example/remote.php/dav' });
  onUpdateCheck: () => Promise<unknown> = async () => ({
    state: 'up_to_date',
    current_version: '0.1.0',
    kind: 'desktop',
    target: 'windows-amd64',
    restart_required: false,
  });
  onUpdateApply: () => Promise<unknown> = async () => ({
    state: 'installed',
    current_version: '0.1.0',
    available_version: '0.2.0',
    kind: 'desktop',
    target: 'windows-amd64',
    restart_required: true,
  });
  onUpdateSettings: (body: unknown) => Promise<unknown> = async (body) => {
    const update = { waiting: false, ready: false, ...this.status.update, automatic: (body as { automatic: boolean }).automatic };
    this.status = { ...this.status, update };
    return update;
  };
  /** Whether GET /v1/launches says that a game runs. */
  playing = false;
  /** The links opened in the browser, the system notifications shown, in order. */
  opened: string[] = [];
  openUrlFailure: unknown = null;
  notifications: { title: string; body: string }[] = [];
  /** The start with the session as the shell reports it; setAutostart fails with autostartFailure when set. */
  autostartState: AutostartState = { supported: true, enabled: true };
  autostartFailure: unknown = null;
  autostartSets: boolean[] = [];
  appVersion: string | null = '0.1.0';
  /** The mark over a game as the shell reports it, and what it was given, in order. */
  inGameState: InGameState = { supported: false, shortcut_taken: false };
  inGameModels: InGameModel[] = [];

  private joinIndex = 0;
  private nextJoin(): JoinStatus {
    const list = this.joins.length > 0 ? this.joins : [joinStatus('waiting')];
    const status = list[Math.min(this.joinIndex, list.length - 1)] as JoinStatus;
    this.joinIndex++;
    return structuredClone(status);
  }
  onRestart: () => Promise<DaemonStatus> = async () => {
    this.unreachable = false;
    return { state: 'connected', launched_by_app: true };
  };
  private trayHandlers = new Set<(action: TrayAction) => void>();

  async call<T>(method: HttpMethod, path: string, options: CallOptions): Promise<T> {
    // Same allow list as the real transports.
    routePath(method, path, options.query);
    this.calls.push({ method, path, options });
    if (this.unreachable) throw new DaemonUnreachableError();
    switch (`${method} ${path}`) {
      case 'GET /v1/status':
        if (this.statusFailure) throw this.statusFailure;
        return structuredClone(this.status) as T;
      case 'GET /v1/library':
        if (this.library === null) throw new LocalApiError(404, 'not_found');
        return structuredClone(this.library) as T;
      case 'POST /v1/library/profiles':
      case 'POST /v1/library/profile':
      case 'POST /v1/library/playthroughs':
        this.library = await this.onLibrary(path, options.body);
        return structuredClone(this.library) as T;
      case 'GET /v1/game-images':
        return (await this.onGameImage(options.query?.image_id ?? '')) as T;
      case 'GET /v1/covers':
        if (this.covers === null) throw new LocalApiError(404, 'not_found');
        return structuredClone(this.covers) as T;
      case 'POST /v1/covers':
        return structuredClone(await this.onCovers(options.body as CoversRequest)) as T;
      case 'POST /v1/covers/remove':
        return structuredClone(await this.onRemoveCover(options.body as { adapter: string; title_id: string })) as T;
      case 'POST /v1/games/open':
        return (await this.onOpenGame(options.body as OpenGameRequest)) as T;
      case 'GET /v1/games':
        return { games: structuredClone(this.games) } as T;
      case 'POST /v1/sync': {
        const result = await this.onSync();
        if (this.syncReaches) this.setup = { ...this.setup, first_sync_done: true };
        return result as T;
      }
      case 'POST /v1/confirmations':
        return (await this.onConfirm(options.body)) as T;
      case 'GET /v1/conflicts':
        if (this.conflictsFailure) throw this.conflictsFailure;
        return structuredClone(this.conflicts ?? this.conflictsOfStatus()) as T;
      case 'POST /v1/resolutions':
        return (await this.onResolve(options.body)) as T;
      case 'POST /v1/postponements':
        return (await this.onLater(options.body)) as T;
      case 'GET /v1/history':
        return (await this.onHistory(options.query ?? {})) as T;
      case 'POST /v1/restorations':
        return (await this.onRestore(options.body)) as T;
      case 'GET /v1/launches':
        if (this.launchesFailure) throw this.launchesFailure;
        return { launches: structuredClone(this.launches), attention: this.attention, playing: this.playing } as T;
      case 'POST /v1/launches/release':
        return (await this.onReleaseLaunch(options.body)) as T;
      case 'GET /v1/setup':
        if (this.setupFailure) throw this.setupFailure;
        return structuredClone(this.setup) as T;
      case 'POST /v1/setup/consent':
        return structuredClone(await this.onConsent(options.body)) as T;
      case 'POST /v1/setup/storage':
        return structuredClone(await this.onChooseStorage(options.body)) as T;
      case 'POST /v1/setup/launch':
        await this.onLaunch();
        // As the Daemon: recorded only on a Device without an account.
        if (!this.setup.enrolled) this.setup = { ...this.setup, first_launch_recorded: true };
        return structuredClone(this.setup) as T;
      case 'POST /v1/setup/done':
        return structuredClone(await this.onFinishSetup()) as T;
      case 'POST /v1/account':
        return (await this.onCreateAccount(options.body)) as T;
      case 'POST /v1/join':
        return (await this.onStartJoin(options.body)) as T;
      case 'GET /v1/join': {
        const status = this.nextJoin();
        if (status.state === 'linked') {
          this.setup = { ...this.setup, enrolled: true, setup_pending: true, storage_chosen: true, storage_needed: false };
        }
        return status as T;
      }
      case 'DELETE /v1/join':
        return (await this.onCancelJoin()) as T;
      case 'GET /v1/devices':
        return { devices: structuredClone(this.devices) } as T;
      case 'POST /v1/devices/rename':
        return structuredClone(await this.onRename(options.body)) as T;
      case 'POST /v1/devices/remove':
        return structuredClone(await this.onRemove(options.body)) as T;
      case 'POST /v1/approvals':
        return (await this.onPair(options.body)) as T;
      case 'POST /v1/scan':
        return (await this.onScan()) as T;
      case 'POST /v1/links':
        return (await this.onLink(options.body)) as T;
      case 'GET /v1/catalog':
        return { version: 1, origin: 'embedded', embedded_version: 1, new_emulators: [] } as T;
      case 'POST /v1/games/confirm':
        return (await this.onConfirmGame(options.body)) as T;
      case 'POST /v1/games/ignore':
        return (await this.onIgnoreGame(options.body)) as T;
      case 'POST /v1/licence/key':
        return structuredClone(await this.onLicenceKey(options.body)) as T;
      case 'POST /v1/account/link':
        return (await this.onAccountLink()) as T;
      case 'POST /v1/purchases':
        return (await this.onPurchaseLink()) as T;
      case 'POST /v1/exports':
        return (await this.onExport(options.body)) as T;
      case 'POST /v1/storage/connect':
        return (await this.onConnectStorage(options.body)) as T;
      case 'GET /v1/storage':
        return (await this.onStorage()) as T;
      case 'POST /v1/update/check':
        return (await this.onUpdateCheck()) as T;
      case 'POST /v1/update/apply':
        return (await this.onUpdateApply()) as T;
      case 'POST /v1/update/settings':
        return structuredClone(await this.onUpdateSettings(options.body)) as T;
      default:
        throw new Error(`unexpected call ${method} ${path}`);
    }
  }

  private conflictsOfStatus(): ConflictsResult {
    const conflicts = this.status.saves
      .filter((s) => s.key && (s.conflict || s.bindings.some((b) => b.state === 'conflict')))
      .map((s) => conflictEntry(s.key?.title_id ?? '', [], { key: s.key as SaveKey }));
    return { conflicts, offline: false };
  }

  callsTo(method: HttpMethod, path: string): RecordedCall[] {
    return this.calls.filter((c) => c.method === method && c.path === path);
  }

  async daemonState(): Promise<DaemonStatus> {
    return { state: this.unreachable ? 'unreachable' : 'connected', launched_by_app: false };
  }

  async restartDaemon(): Promise<DaemonStatus> {
    this.restarts++;
    return this.onRestart();
  }

  async updateTray(model: TrayModel): Promise<void> {
    this.trays.push(model);
  }

  async quitInWindow(): Promise<boolean> {
    return this.quitAvailable;
  }

  async quit(): Promise<void> {
    this.quits++;
  }

  onTrayAction(handler: (action: TrayAction) => void): () => void {
    this.trayHandlers.add(handler);
    return () => this.trayHandlers.delete(handler);
  }

  emitTray(action: TrayAction): void {
    for (const h of this.trayHandlers) h(action);
  }

  setTitle(title: string): void {
    this.titles.push(title);
    document.title = title;
  }

  /** The mark of GET /v1/launches. */
  attention = 'quiet';
  /** The marks the application rested with. */
  rests: string[] = [];
  async startedInBackground(): Promise<boolean> {
    return false;
  }
  async startedAfterGame(): Promise<string | null> {
    return null;
  }
  /** What the shell was told of the games opened, in order: 'coming', then the game and whether the window comes back. */
  plays: (string | [game: string, back: boolean])[] = [];
  /** Whether the emulator shows; by default at once. */
  onGameOpened: () => Promise<boolean> = async () => true;
  async gameComing(): Promise<void> {
    this.plays.push('coming');
  }
  async gameOpened(game: string, back: boolean): Promise<boolean> {
    this.plays.push([game, back]);
    return this.onGameOpened();
  }
  private gameOverHandlers = new Set<(game: string) => void>();
  onGameOver(handler: (game: string) => void): () => void {
    this.gameOverHandlers.add(handler);
    return () => this.gameOverHandlers.delete(handler);
  }
  emitGameOver(game: string): void {
    for (const h of this.gameOverHandlers) h(game);
  }
  async rest(mark: string): Promise<void> {
    this.rests.push(mark);
  }
  async showWindow(): Promise<void> {
    this.windowShown++;
  }

  async pickFolder(): Promise<string | null> {
    this.folderPicks++;
    return this.pickedFolder;
  }

  async openUrl(url: string): Promise<void> {
    if (this.openUrlFailure) throw this.openUrlFailure;
    this.opened.push(url);
  }

  async notify(title: string, body: string): Promise<void> {
    this.notifications.push({ title, body });
  }

  async autostart(): Promise<AutostartState> {
    return { ...this.autostartState };
  }

  async setAutostart(enabled: boolean): Promise<AutostartState> {
    this.autostartSets.push(enabled);
    if (this.autostartFailure) throw this.autostartFailure;
    this.autostartState = { ...this.autostartState, enabled };
    return { ...this.autostartState };
  }

  async inGame(): Promise<InGameState> {
    return { ...this.inGameState };
  }

  async setInGame(model: InGameModel): Promise<InGameState> {
    this.inGameModels.push(model);
    return { ...this.inGameState };
  }

  async appInfo(): Promise<AppInfo | null> {
    return this.appVersion === null ? null : { version: this.appVersion, ...this.appPlace };
  }

  /** The system and the place of the application (macOS). */
  appPlace: { platform?: string; misplaced?: boolean } = {};
  menuLabels: AppMenuLabels | null = null;
  async setAppMenu(labels: AppMenuLabels): Promise<void> {
    this.menuLabels = labels;
  }
}

/** The links of the account space and of the purchase page the fake Daemon gives (synthetic). */
export const accountLinkUrl = 'https://sync.example/account/open?code=acl_SYNTHETIC';
export const purchaseLinkUrl = 'https://sync.example/buy?ref=spr_SYNTHETIC';

/** The licence part of a status (story 7.2): by default a checked trial with 11 days left. */
export function licence(extra: Partial<LicenceStatus> = {}): LicenceStatus {
  return {
    checked: true,
    upload_suspended: false,
    licence_state: 'trial',
    expires_at: '2026-12-31T12:00:00Z',
    upload_until: '2026-12-15T12:00:00Z',
    hosting_until: null,
    trial_days_left: 11,
    ...extra,
  };
}

/** A setup of GET /v1/setup: by default a linked Device whose setup is ended. */
export function setupState(extra: Partial<SetupState> = {}): SetupState {
  return {
    enrolled: true,
    setup_pending: false,
    reports_consent: false,
    storage_kinds: ['service'],
    storage_chosen: true,
    storage_needed: false,
    first_launch_recorded: false,
    first_sync_done: false,
    first_sync_duration_ms: null,
    first_sync_interrupted: false,
    first_sync_reported: false,
    ...extra,
  };
}

/** A new device without an account, at its first launch. */
export function newDeviceSetup(): SetupState {
  return setupState({ enrolled: false, storage_chosen: false });
}

export function accountResult() {
  return {
    server_url: 'http://localhost:8080',
    player_id: '01890000-0000-7000-8000-0000000000f1',
    device_id: '01890000-0000-7000-8000-0000000000d1',
    device_name: 'Living-room PC',
    device_type: 'pc',
    trial_started_at: '2026-12-01T10:00:00Z',
    trial_ends_at: '2026-12-15T10:00:00Z',
  };
}

export const pairingCode = 'ABCD-EFGH';

export function joinStatus(state: JoinStatus['state'], extra: Partial<JoinStatus> = {}): JoinStatus {
  return state === 'waiting'
    ? { state, pairing_code: pairingCode, expires_in_ms: 600_000, ...extra }
    : { state, expires_in_ms: 0, ...extra };
}

export function device(id: string, name: string, extra: Partial<DeviceItem> = {}): DeviceItem {
  return { device_id: id, name, type: 'pc', state: 'active', last_seen_at: '2026-12-01T10:00:00Z', current: false, ...extra };
}

/** A scan that found these emulators (synthetic folders only). */
export function scanResult(adapters: readonly string[]) {
  const names: Record<string, string> = { eden: 'Eden', lichii: 'Lichii' };
  return {
    emulators: adapters.map((a) => ({
      adapter: a,
      display_name: names[a] ?? a,
      method: 'auto' as const,
      root: `/synthetic/${a}`,
      profiles: [profileA],
      profile: profileA,
    })),
    saves: [],
    profile_choices: [],
  };
}

/** A launch of syncsave run that waits for the choice on the Save of titleId. */
export function waitingLaunch(id: string, titleId: string): LaunchState {
  return { launch_id: id, waiting: true, conflicts: [saveKey(titleId)] };
}
