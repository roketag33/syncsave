// The only module that talks to the outside of the web view (E04-REQ-01,
// AD-03). Two transports carry the calls of the typed client to the local
// API of the Daemon:
//   - Tauri: the native shell relays the call (command `local_api`); the
//     local API token stays in the shell and never reaches the web view;
//   - browser: the Vite dev proxy (dev/localapi-proxy.ts) relays
//     `/localapi/v1/...`, for the end-to-end tests.
// Both refuse a route that is not in the contract before any call.
import { invoke } from '@tauri-apps/api/core';
import { listen } from '@tauri-apps/api/event';
import { getCurrentWindow } from '@tauri-apps/api/window';
import { routes, type CallOptions, type CallTransport, type HttpMethod } from './generated/operations';

/** The local API cannot be reached: the Daemon is stopped or not started. */
export class DaemonUnreachableError extends Error {
  readonly code = 'daemon_unreachable';
  constructor() {
    super('daemon_unreachable');
    this.name = 'DaemonUnreachableError';
  }
}

/** A refused call: an RFC 9457 problem of the local API, or a refusal of the relay. */
export class LocalApiError extends Error {
  readonly status: number;
  readonly code: string;
  readonly detail: string;
  constructor(status: number, code: string, detail = '') {
    super(code);
    this.name = 'LocalApiError';
    this.status = status;
    this.code = code;
    this.detail = detail;
  }
}

/** State of the Daemon as the native layer (or the dev proxy) sees it. */
export interface DaemonStatus {
  state: 'connected' | 'unreachable';
  launched_by_app: boolean;
}

export type TrayIcon = 'ok' | 'syncing' | 'attention' | 'error' | 'offline';
export type TrayItemId = 'status' | 'sync_now' | 'open' | 'conflicts' | 'quit';
export type TrayAction = 'sync_now' | 'open' | 'conflicts';

/** The notification menu, computed by the interface with translated labels. */
export interface TrayModel {
  icon: TrayIcon;
  tooltip: string;
  items: { id: TrayItemId; label: string; enabled: boolean }[];
}

export interface Transport extends CallTransport {
  readonly kind: 'tauri' | 'browser';
  daemonState(): Promise<DaemonStatus>;
  restartDaemon(): Promise<DaemonStatus>;
  updateTray(model: TrayModel): Promise<void>;
  /** Whether the window must offer Quit: closing only minimizes it, there may be no tray (E04-REQ-08). */
  quitInWindow(): Promise<boolean>;
  /** Quits the application (a Daemon it launched stops with it). */
  quit(): Promise<void>;
  /** Subscribes to the actions of the notification menu; returns the unsubscribe function. */
  onTrayAction(handler: (action: TrayAction) => void): () => void;
  setTitle(title: string): void;
  /** Shows and focuses the window, for a game that waits for a choice (story 4.3); never fails. */
  showWindow(): Promise<void>;
  /** Why this window was opened: hidden, to tell what happened since the last one, or not; never fails. */
  startedInBackground(): Promise<boolean>;
  /** The game that has just ended, on which this window opens, by the name gameOpened gave it; never fails. */
  startedAfterGame(): Promise<string | null>;
  /** "Play" was pressed: the emulator, which the Daemon starts, may come in front of this window; never fails. */
  gameComing(): Promise<void>;
  /**
   * The Daemon opened the emulator of `game` (any name): once it shows, the
   * window leaves it the place, and comes back when it closes if `back`.
   * False when no emulator came: the window stays; never fails.
   */
  gameOpened(game: string, back: boolean): Promise<boolean>;
  /** The window is back after the game it left for; returns the unsubscribe function. */
  onGameOver(handler: (game: string) => void): () => void;
  /**
   * Nothing is left to do nor to tell: a window hidden long enough goes, and
   * the shell watches in its place until the mark of GET /v1/launches changes
   * (`attention`); never fails.
   */
  rest(mark: string): Promise<void>;
  /**
   * Opens the native folder picker (story 4.5, E04-REQ-72): the folder
   * chosen, or null when the player cancels or no picker exists. The
   * string goes as it is to `POST /v1/links`, where the Daemon checks it.
   */
  pickFolder(): Promise<string | null>;
  /**
   * Opens a link the Daemon gave (the account space, the purchase page) in
   * the browser of the system (story 4.6, E04-REQ-90, E04-REQ-93). The shell
   * refuses anything but an http(s) link without credentials: rejects with a
   * LocalApiError whose code is `invalid_url` or `internal_error`.
   */
  openUrl(url: string): Promise<void>;
  /** Shows a system notification with texts already translated (ECR-23); never fails. */
  notify(title: string, body: string): Promise<void>;
  /** Whether the application starts with the session, where the system allows the setting; never fails. */
  autostart(): Promise<AutostartState>;
  /** Turns the start with the session on or off; rejects with a LocalApiError when the system refused. */
  setAutostart(enabled: boolean): Promise<AutostartState>;
  /** The version of the application; null when the shell cannot tell. */
  appInfo(): Promise<AppInfo | null>;
  /** Names the entries of the menu bar of macOS; does nothing elsewhere, never fails. */
  setAppMenu(labels: AppMenuLabels): Promise<void>;
  /** The mark over a running game: whether this system has it, and whether another program holds the shortcut; never fails. */
  inGame(shortcut: string | null): Promise<InGameState>;
  /** Applies what the player chose for the mark, with the messages in their language; never fails. */
  setInGame(model: InGameModel): Promise<InGameState>;
}

/** The mark over a running game, as the shell reports it. */
export interface InGameState {
  supported: boolean;
  shortcut_taken: boolean;
}

/** What the shell needs for the mark, which shows while there is no window. */
export interface InGameModel {
  on: boolean;
  shortcut: string | null;
  reminder: boolean;
  texts: Record<string, { title: string; body: string }>;
}

const noInGame: InGameState = { supported: false, shortcut_taken: false };

/** The start with the session (ECR-26): `supported` false where the shell cannot set it. */
export interface AutostartState {
  supported: boolean;
  enabled: boolean;
}

export interface AppInfo {
  version: string;
  /** The system: `macos`, `windows` or `linux`. */
  platform?: string;
  /** macOS: the application runs from the disk image or the downloads, not from an Applications folder. */
  misplaced?: boolean;
}

/** The entries of the menu bar of macOS, in the language of the player. */
export type AppMenuLabels = Record<
  'about' | 'hide' | 'hide_others' | 'show_all' | 'quit' | 'edit' | 'undo' | 'redo' | 'cut' | 'copy' | 'paste' | 'select_all' | 'window' | 'minimize' | 'close',
  string
>;

const noAutostart: AutostartState = { supported: false, enabled: false };

/** Characters a query value may keep; everything else is percent-encoded. */
const unreserved = /[A-Za-z0-9._~-]/;

function encodeQueryValue(value: string): string {
  let out = '';
  for (const ch of value) {
    if (unreserved.test(ch)) {
      out += ch;
      continue;
    }
    for (const byte of new TextEncoder().encode(ch)) {
      out += '%' + byte.toString(16).toUpperCase().padStart(2, '0');
    }
  }
  return out;
}

/** The path and query of a call, refused unless the route is in the contract. */
export function routePath(method: HttpMethod, path: string, query?: Readonly<Record<string, string>>): string {
  if (!isAllowedRoute(method, path)) {
    throw new LocalApiError(0, 'route_not_allowed');
  }
  const pairs = Object.entries(query ?? {}).map(([k, v]) => `${encodeQueryValue(k)}=${encodeQueryValue(v)}`);
  return pairs.length > 0 ? `${path}?${pairs.join('&')}` : path;
}

/** Whether method and path name a route of the contract (exact match). */
export function isAllowedRoute(method: string, path: string): boolean {
  return routes.some((r) => r.method === method && r.path === path);
}

/** Turns the status and text of an answer into its JSON value, or throws its problem. */
export function parseAnswer<T>(status: number, text: string): T {
  if (status >= 200 && status < 300) {
    return (text.trim() === '' ? undefined : JSON.parse(text)) as T;
  }
  let code = `http_${status}`;
  let detail = '';
  try {
    const problem = JSON.parse(text) as { code?: unknown; detail?: unknown };
    if (typeof problem.code === 'string' && problem.code !== '') code = problem.code;
    if (typeof problem.detail === 'string') detail = problem.detail;
  } catch {
    // Not a problem document (a proxy page): keep the HTTP status as code.
  }
  if (code === 'daemon_unreachable') throw new DaemonUnreachableError();
  throw new LocalApiError(status, code, detail);
}

function rejectionCode(err: unknown): string {
  if (typeof err === 'object' && err !== null && 'code' in err && typeof err.code === 'string') {
    return err.code;
  }
  return 'internal_error';
}

/** Why the shell opened this window: hidden, for an action of the notification menu, or after a game. */
interface Start {
  background: boolean;
  action: string | null;
  game: string | null;
}

async function readStart(): Promise<Start> {
  try {
    const start = await invoke<Partial<Start> | undefined>('started');
    return { background: start?.background === true, action: start?.action ?? null, game: start?.game ?? null };
  } catch {
    return { background: false, action: null, game: null };
  }
}

/** The transport of the Tauri shell. */
export function tauriTransport(): Transport {
  // Why the window was opened: asked once, the shell gives the action once.
  let start: Promise<Start> | undefined;
  const started = () => (start ??= readStart());
  return {
    kind: 'tauri',
    async call<T>(method: HttpMethod, path: string, options: CallOptions): Promise<T> {
      const target = routePath(method, path, options.query);
      let answer: { status: number; body: string };
      try {
        answer = await invoke<{ status: number; body: string }>('local_api', {
          method,
          path: target,
          body: options.body === undefined ? null : JSON.stringify(options.body),
        });
      } catch (err) {
        const code = rejectionCode(err);
        if (code === 'daemon_unreachable') throw new DaemonUnreachableError();
        throw new LocalApiError(0, code);
      }
      return parseAnswer<T>(answer.status, answer.body);
    },
    daemonState: () => invoke<DaemonStatus>('daemon_state'),
    restartDaemon: () => invoke<DaemonStatus>('restart_daemon'),
    async updateTray(model: TrayModel) {
      await invoke('update_tray', { model });
    },
    quitInWindow: () => invoke<boolean>('quit_in_window').catch(() => false),
    async quit() {
      await invoke('quit');
    },
    onTrayAction(handler) {
      let unlisten: (() => void) | undefined;
      let stopped = false;
      const run = (action: string | null) => {
        if (action === 'sync_now' || action === 'open' || action === 'conflicts') handler(action);
      };
      void listen<string>('tray-action', (event) => run(event.payload)).then((fn) => {
        if (stopped) return fn();
        unlisten = fn;
        // The action that opened this window, once.
        void started().then((start) => run(start.action));
      });
      return () => {
        stopped = true;
        unlisten?.();
      };
    },
    setTitle(title: string) {
      document.title = title;
      void getCurrentWindow()
        .setTitle(title)
        .catch(() => undefined);
    },
    async showWindow() {
      await invoke('show_window').catch(() => undefined);
    },
    startedInBackground: async () => (await started()).background,
    startedAfterGame: async () => (await started()).game,
    async gameComing() {
      await invoke('game_coming').catch(() => undefined);
    },
    gameOpened: (game, back) => invoke<boolean>('game_opened', { game, back }).catch(() => true),
    onGameOver(handler) {
      let unlisten: (() => void) | undefined;
      let stopped = false;
      void listen<string>('game-over', (event) => handler(event.payload)).then((fn) => {
        if (stopped) fn();
        else unlisten = fn;
      });
      return () => {
        stopped = true;
        unlisten?.();
      };
    },
    async rest(mark: string) {
      await invoke('rest', { mark }).catch(() => undefined);
    },
    async pickFolder() {
      const folder = await invoke<string | null>('pick_folder').catch(() => null);
      return typeof folder === 'string' && folder !== '' ? folder : null;
    },
    async openUrl(url: string) {
      try {
        await invoke('open_url', { url });
      } catch (err) {
        throw new LocalApiError(0, rejectionCode(err));
      }
    },
    async notify(title: string, body: string) {
      await invoke('show_notification', { title, body }).catch(() => undefined);
    },
    autostart: () => invoke<AutostartState>('autostart_state').catch(() => noAutostart),
    async setAutostart(enabled: boolean) {
      try {
        return await invoke<AutostartState>('set_autostart', { enabled });
      } catch (err) {
        throw new LocalApiError(0, rejectionCode(err));
      }
    },
    async appInfo() {
      const info = await invoke<AppInfo>('app_info').catch(() => null);
      return info && typeof info.version === 'string' ? info : null;
    },
    async setAppMenu(labels: AppMenuLabels) {
      await invoke('set_app_menu', { labels }).catch(() => undefined);
    },
    inGame: (shortcut) => invoke<InGameState>('ingame_state', { shortcut }).catch(() => noInGame),
    setInGame: (model) => invoke<InGameState>('set_ingame', { model }).catch(() => noInGame),
  };
}

/** The transport of the browser mode, through the Vite dev proxy. */
export function browserTransport(base = ''): Transport {
  async function native(method: 'GET' | 'POST', path: string): Promise<DaemonStatus> {
    try {
      const res = await fetch(base + path, { method });
      if (!res.ok) return { state: 'unreachable', launched_by_app: false };
      return (await res.json()) as DaemonStatus;
    } catch {
      return { state: 'unreachable', launched_by_app: false };
    }
  }
  return {
    kind: 'browser',
    async call<T>(method: HttpMethod, path: string, options: CallOptions): Promise<T> {
      const target = routePath(method, path, options.query);
      let res: Response;
      try {
        res = await fetch(`${base}/localapi${target}`, {
          method,
          headers: options.body === undefined ? undefined : { 'Content-Type': 'application/json' },
          body: options.body === undefined ? undefined : JSON.stringify(options.body),
        });
      } catch {
        // The dev server itself is gone.
        throw new DaemonUnreachableError();
      }
      return parseAnswer<T>(res.status, await res.text());
    },
    daemonState: () => native('GET', '/native/daemon'),
    restartDaemon: () => native('POST', '/native/daemon/restart'),
    async updateTray() {
      // No notification area in a browser.
    },
    async quitInWindow() {
      // The browser closes its own tabs.
      return false;
    },
    async quit() {
      // Nothing to quit in a browser.
    },
    onTrayAction() {
      return () => undefined;
    },
    setTitle(title: string) {
      document.title = title;
    },
    async showWindow() {
      // A browser tab cannot bring itself to the front.
    },
    async startedInBackground() {
      return false;
    },
    async startedAfterGame() {
      return null;
    },
    async gameComing() {
      // A browser tab stays where it is.
    },
    async gameOpened() {
      return true;
    },
    onGameOver() {
      return () => undefined;
    },
    async rest() {
      // A browser tab stays.
    },
    async pickFolder() {
      // The dev proxy plays the picker (a folder set for the end-to-end tests).
      try {
        const res = await fetch(`${base}/native/pick-folder`, { method: 'POST' });
        if (!res.ok) return null;
        const answer = (await res.json()) as { path?: unknown };
        return typeof answer.path === 'string' && answer.path !== '' ? answer.path : null;
      } catch {
        return null;
      }
    },
    async openUrl(url: string) {
      // The same first rule as the shell: an http(s) link only.
      if (!/^https?:\/\//i.test(url)) throw new LocalApiError(0, 'invalid_url');
      window.open(url, '_blank', 'noopener,noreferrer');
    },
    async notify() {
      // No system notification from a browser tab.
    },
    async autostart() {
      return noAutostart;
    },
    async setAutostart() {
      throw new LocalApiError(0, 'autostart_unsupported');
    },
    async appInfo() {
      return null;
    },
    async setAppMenu() {
      // A browser tab has no menu of its own.
    },
    async inGame() {
      return noInGame;
    },
    async setInGame() {
      return noInGame;
    },
  };
}

/** The transport of this window: Tauri inside the shell, else the browser mode. */
export function defaultTransport(): Transport {
  return typeof window !== 'undefined' && '__TAURI_INTERNALS__' in window ? tauriTransport() : browserTransport();
}
