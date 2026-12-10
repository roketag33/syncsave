// The Steam client as the plugin sees it: a small port, so that the
// controller is tested without Steam, and its real implementation on the
// global SteamClient of the Steam UI.
//
// [ASSUMPTION: the SteamClient functions and argument orders below come from
// the Decky community typings (OQ-20, E05); they are to be checked on a real
// Steam Deck. Every registration is guarded: a missing function never
// throws, it only disables what depends on it.]
import { isLang, type Lang, defaultLanguage } from './i18n';

export interface LaunchSignal {
  /** The game action of Steam, to cancel it. */
  actionId: number;
  /** The 64-bit gameID as a decimal string: the session identity. */
  gameId: string;
}

export interface ExitSignal {
  /** The 32-bit app id of the lifetime notification (unAppID). */
  appId: number;
}

export type Unsubscribe = () => void;

export interface SteamPort {
  onLaunch(cb: (signal: LaunchSignal) => void): Unsubscribe;
  /** True when a launch can be held: cancelled, then run again. */
  canDelay(): boolean;
  cancel(actionId: number): void;
  run(gameId: string): void;
  onExit(cb: (signal: ExitSignal) => void): Unsubscribe;
  /** The player quit the game with the Steam button (TerminateApp). */
  onTerminate(cb: (gameId: string) => void): Unsubscribe;
  onResume(cb: () => void): Unsubscribe;
  language(): Promise<Lang>;
  /** The name Steam shows for a game; undefined when unknown. */
  gameName(gameId: string): string | undefined;
}

/** True for the gameID of a non-Steam shortcut: low half 0x02000000. */
export function isShortcut(gameId: string): boolean {
  try {
    return (BigInt(gameId) & 0xffffffffn) === 0x02000000n;
  } catch {
    return false;
  }
}

/** The subset of the global appStore of the Steam UI the plugin uses. */
export interface AppStoreLike {
  GetAppOverviewByAppID?: (appId: number) => { display_name?: unknown } | null | undefined;
}

/** Maps a Steam language name to a language of the catalogue (E05-REQ-09). */
export function mapSteamLanguage(steam: unknown): Lang {
  if (typeof steam !== 'string') return defaultLanguage;
  const name = steam.toLowerCase();
  if (name === 'french') return 'fr';
  if (name === 'spanish' || name === 'latam') return 'es';
  if (name === 'english') return 'en';
  return isLang(name) ? name : defaultLanguage;
}

type AnyFn = (...args: never[]) => unknown;

interface Registration {
  unregister?: () => void;
}

/** The subset of the global SteamClient the plugin uses; every part may be missing. */
export interface SteamClientLike {
  Apps?: {
    RegisterForGameActionStart?: (cb: (actionId: number, gameId: string, action?: string, ...rest: unknown[]) => void) => unknown;
    CancelGameAction?: (actionId: number) => unknown;
    RunGame?: (gameId: string, launchOptions: string, param2: number, param3: number) => unknown;
    TerminateApp?: (gameId: string, ...rest: unknown[]) => unknown;
  };
  GameSessions?: {
    RegisterForAppLifetimeNotifications?: (cb: (n: { unAppID?: number; bRunning?: boolean }) => void) => unknown;
  };
  System?: {
    RegisterForOnResumeFromSuspend?: (cb: () => void) => unknown;
  };
  Settings?: {
    GetCurrentLanguage?: () => unknown;
  };
}

function isFn(value: unknown): value is AnyFn {
  return typeof value === 'function';
}

/** Turns what a Steam registration returns into an unsubscribe that never throws. */
function toUnsubscribe(handle: unknown): Unsubscribe {
  return () => {
    try {
      if (isFn(handle)) {
        (handle as () => void)();
      } else if (handle && isFn((handle as Registration).unregister)) {
        (handle as Registration).unregister?.();
      }
    } catch {
      // Steam already dropped the registration.
    }
  };
}

const noop: Unsubscribe = () => {};

/** Runs a Steam registration; a missing function or a throw gives a no-op. */
function register(fn: () => unknown): Unsubscribe {
  try {
    return toUnsubscribe(fn());
  } catch {
    return noop;
  }
}

/** The SteamPort on a SteamClient object (the global one by default). */
export function createSteamPort(
  getClient: () => SteamClientLike | undefined = globalSteamClient,
  getAppStore: () => AppStoreLike | undefined = globalAppStore,
): SteamPort {
  return {
    gameName(gameId) {
      // [ASSUMPTION: appStore.GetAppOverviewByAppID takes the 32-bit app id,
      // the high half of the gameID of a shortcut.]
      try {
        const store = getAppStore();
        if (!isFn(store?.GetAppOverviewByAppID)) return undefined;
        const name = store.GetAppOverviewByAppID(Number(BigInt(gameId) >> 32n))?.display_name;
        return typeof name === 'string' && name.trim() !== '' ? name : undefined;
      } catch {
        return undefined;
      }
    },
    onLaunch(cb) {
      const apps = getClient()?.Apps;
      if (!isFn(apps?.RegisterForGameActionStart)) return noop;
      return register(() =>
        apps.RegisterForGameActionStart?.((actionId, gameId, action) => {
          // [ASSUMPTION: the action of a game start is "LaunchApp"; other
          // actions (install, update) are left alone.]
          if (typeof action === 'string' && action !== 'LaunchApp') return;
          cb({ actionId, gameId: String(gameId) });
        }),
      );
    },
    canDelay() {
      const apps = getClient()?.Apps;
      return isFn(apps?.CancelGameAction) && isFn(apps?.RunGame);
    },
    cancel(actionId) {
      try {
        getClient()?.Apps?.CancelGameAction?.(actionId);
      } catch {
        // Nothing to cancel.
      }
    },
    run(gameId) {
      try {
        getClient()?.Apps?.RunGame?.(gameId, '', -1, 100);
      } catch {
        // Steam refused: the player can still start the game again.
      }
    },
    onExit(cb) {
      const sessions = getClient()?.GameSessions;
      if (!isFn(sessions?.RegisterForAppLifetimeNotifications)) return noop;
      return register(() =>
        sessions.RegisterForAppLifetimeNotifications?.((n) => {
          if (n && n.bRunning === false && typeof n.unAppID === 'number') cb({ appId: n.unAppID });
        }),
      );
    },
    onTerminate(cb) {
      const apps = getClient()?.Apps;
      const original = apps?.TerminateApp;
      if (!apps || !isFn(original)) return noop;
      const wrapper = function (this: unknown, gameId: string, ...rest: unknown[]) {
        const result = original.call(this, gameId, ...rest);
        try {
          cb(String(gameId));
        } catch {
          // The plugin never breaks the Steam button.
        }
        return result;
      };
      try {
        apps.TerminateApp = wrapper;
      } catch {
        return noop;
      }
      return () => {
        try {
          if (apps.TerminateApp === wrapper) apps.TerminateApp = original;
        } catch {
          // Left as is.
        }
      };
    },
    onResume(cb) {
      const system = getClient()?.System;
      if (!isFn(system?.RegisterForOnResumeFromSuspend)) return noop;
      return register(() => system.RegisterForOnResumeFromSuspend?.(cb));
    },
    async language() {
      try {
        const settings = getClient()?.Settings;
        if (!isFn(settings?.GetCurrentLanguage)) return defaultLanguage;
        return mapSteamLanguage(await settings.GetCurrentLanguage());
      } catch {
        return defaultLanguage;
      }
    },
  };
}

function globalAppStore(): AppStoreLike | undefined {
  return (globalThis as { appStore?: AppStoreLike }).appStore;
}

function globalSteamClient(): SteamClientLike | undefined {
  return (globalThis as { SteamClient?: SteamClientLike }).SteamClient;
}
