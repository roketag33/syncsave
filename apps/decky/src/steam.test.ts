import { describe, expect, it, vi } from 'vitest';

import { createSteamPort, isShortcut, mapSteamLanguage, type SteamClientLike } from './steam';

function fakeClient() {
  const unregister = { launch: vi.fn(), exit: vi.fn(), resume: vi.fn() };
  let launchCb: ((actionId: number, gameId: string, action?: string) => void) | undefined;
  let exitCb: ((n: { unAppID?: number; bRunning?: boolean }) => void) | undefined;
  let resumeCb: (() => void) | undefined;
  const terminate = vi.fn((_gameId: string) => 'terminated');
  const client = {
    Apps: {
      RegisterForGameActionStart: vi.fn((cb: typeof launchCb) => {
        launchCb = cb;
        return { unregister: unregister.launch };
      }),
      CancelGameAction: vi.fn(),
      RunGame: vi.fn(),
      TerminateApp: terminate as (gameId: string, ...rest: unknown[]) => unknown,
    },
    GameSessions: {
      RegisterForAppLifetimeNotifications: vi.fn((cb: typeof exitCb) => {
        exitCb = cb;
        return { unregister: unregister.exit };
      }),
    },
    System: {
      RegisterForOnResumeFromSuspend: vi.fn((cb: () => void) => {
        resumeCb = cb;
        return { unregister: unregister.resume };
      }),
    },
    Settings: { GetCurrentLanguage: vi.fn(async () => 'french') },
  } satisfies SteamClientLike;
  return {
    client,
    unregister,
    terminate,
    fire: {
      launch: (actionId: number, gameId: string, action?: string) => launchCb?.(actionId, gameId, action),
      exit: (n: { unAppID?: number; bRunning?: boolean }) => exitCb?.(n),
      resume: () => resumeCb?.(),
    },
  };
}

describe('the real SteamPort on a global SteamClient', () => {
  it('registers, forwards and unregisters', async () => {
    const f = fakeClient();
    vi.stubGlobal('SteamClient', f.client);
    try {
      const port = createSteamPort();
      const launches: unknown[] = [];
      const exits: unknown[] = [];
      let resumes = 0;
      const offLaunch = port.onLaunch((s) => launches.push(s));
      const offExit = port.onExit((s) => exits.push(s));
      const offResume = port.onResume(() => resumes++);

      f.fire.launch(5, '12345678901234567890', 'LaunchApp');
      f.fire.launch(6, '1', 'InstallApp');
      f.fire.exit({ unAppID: 42, bRunning: true });
      f.fire.exit({ unAppID: 42, bRunning: false });
      f.fire.resume();
      expect(launches).toEqual([{ actionId: 5, gameId: '12345678901234567890' }]);
      expect(exits).toEqual([{ appId: 42 }]);
      expect(resumes).toBe(1);

      expect(port.canDelay()).toBe(true);
      port.cancel(5);
      port.run('77');
      expect(f.client.Apps.CancelGameAction).toHaveBeenCalledWith(5);
      expect(f.client.Apps.RunGame).toHaveBeenCalledWith('77', '', -1, 100);
      expect(await port.language()).toBe('fr');

      offLaunch();
      offExit();
      offResume();
      expect(f.unregister.launch).toHaveBeenCalledOnce();
      expect(f.unregister.exit).toHaveBeenCalledOnce();
      expect(f.unregister.resume).toHaveBeenCalledOnce();
    } finally {
      vi.unstubAllGlobals();
    }
  });

  it('wraps TerminateApp: the original runs, then the callback; unwrapped on unsubscribe', () => {
    const f = fakeClient();
    const port = createSteamPort(() => f.client);
    const seen: string[] = [];
    const off = port.onTerminate((gameId) => seen.push(gameId));
    expect(f.client.Apps.TerminateApp).not.toBe(f.terminate);
    expect(f.client.Apps.TerminateApp('99', false)).toBe('terminated');
    expect(f.terminate).toHaveBeenCalledWith('99', false);
    expect(seen).toEqual(['99']);
    off();
    expect(f.client.Apps.TerminateApp).toBe(f.terminate);
  });

  it('never throws when SteamClient or its functions are missing', async () => {
    for (const client of [undefined, {}, { Apps: {} }] as Array<SteamClientLike | undefined>) {
      const port = createSteamPort(() => client);
      expect(port.canDelay()).toBe(false);
      expect(() => {
        port.onLaunch(() => {})();
        port.onExit(() => {})();
        port.onTerminate(() => {})();
        port.onResume(() => {})();
        port.cancel(1);
        port.run('1');
      }).not.toThrow();
      expect(await port.language()).toBe('en');
    }
  });

  it('maps the Steam languages', () => {
    expect(mapSteamLanguage('french')).toBe('fr');
    expect(mapSteamLanguage('spanish')).toBe('es');
    expect(mapSteamLanguage('latam')).toBe('es');
    expect(mapSteamLanguage('german')).toBe('en');
    expect(mapSteamLanguage(undefined)).toBe('en');
  });
});

describe('shortcuts and game names', () => {
  it('only the gameID of a non-Steam shortcut counts as a shortcut', () => {
    expect(isShortcut(String((1234n << 32n) | 0x02000000n))).toBe(true);
    expect(isShortcut('570')).toBe(false);
    expect(isShortcut('not a number')).toBe(false);
  });

  it('gameName reads the appStore by the app id of the shortcut, undefined otherwise', () => {
    const port = createSteamPort(
      () => ({}),
      () => ({ GetAppOverviewByAppID: (appId: number) => (appId === 1234 ? { display_name: 'Invented Game' } : null) }),
    );
    expect(port.gameName(String((1234n << 32n) | 0x02000000n))).toBe('Invented Game');
    expect(port.gameName(String((99n << 32n) | 0x02000000n))).toBeUndefined();
    expect(
      createSteamPort(
        () => ({}),
        () => undefined,
      ).gameName('1'),
    ).toBeUndefined();
  });
});
