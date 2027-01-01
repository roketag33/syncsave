// E04-REQ-01, E04-REQ-21: the typed client calls only the routes of the
// contract, through a transport; both transports refuse any other route
// before a call, and turn the answers of the local API into values or
// errors.
import { readFileSync } from 'node:fs';
import { dirname, resolve } from 'node:path';
import { fileURLToPath } from 'node:url';
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest';
import { parse } from 'yaml';
import { titleA, versionA } from '../test/fixtures';
import { createClient } from './client';
import { createLocalApi, routes, type CallOptions, type CallTransport, type HttpMethod } from './generated/operations';
import {
  browserTransport,
  DaemonUnreachableError,
  defaultTransport,
  isAllowedRoute,
  LocalApiError,
  parseAnswer,
  routePath,
  tauriTransport,
} from './transport';

const tauri = vi.hoisted(() => ({
  invoke: vi.fn(),
  listen: vi.fn(),
  setTitle: vi.fn(),
}));

vi.mock('@tauri-apps/api/core', () => ({ invoke: tauri.invoke }));
vi.mock('@tauri-apps/api/event', () => ({ listen: tauri.listen }));
vi.mock('@tauri-apps/api/window', () => ({ getCurrentWindow: () => ({ setTitle: tauri.setTitle }) }));

const here = dirname(fileURLToPath(import.meta.url));
const contractPath = resolve(here, '../../../../contracts/localapi/localapi-v1.yaml');

interface Recorded {
  method: HttpMethod;
  path: string;
  options: CallOptions;
}

function recorder(): CallTransport & { calls: Recorded[] } {
  const calls: Recorded[] = [];
  return {
    calls,
    async call<T>(method: HttpMethod, path: string, options: CallOptions): Promise<T> {
      calls.push({ method, path, options });
      return { ok: true } as T;
    },
  };
}

function expectRefused(fn: () => unknown) {
  try {
    fn();
  } catch (err) {
    expect(err).toBeInstanceOf(LocalApiError);
    expect((err as LocalApiError).code).toBe('route_not_allowed');
    return;
  }
  throw new Error('route accepted');
}

async function expectRejectedCode(promise: Promise<unknown>, code: string) {
  await expect(promise).rejects.toMatchObject({ code });
}

describe('generated routes', () => {
  it('list every operation of the contract, in contract order', () => {
    const doc = parse(readFileSync(contractPath, 'utf8')) as {
      paths: Record<string, Record<string, { operationId?: string }>>;
    };
    const want: { operationId: string; method: string; path: string }[] = [];
    for (const [path, item] of Object.entries(doc.paths)) {
      for (const [method, op] of Object.entries(item)) {
        if (op && typeof op === 'object' && typeof op.operationId === 'string') {
          want.push({ operationId: op.operationId, method: method.toUpperCase(), path });
        }
      }
    }
    expect(want.length).toBeGreaterThan(0);
    expect(routes.map((r) => ({ ...r }))).toEqual(want);
  });

  it('match the route list of the native shell', () => {
    const shell = JSON.parse(readFileSync(resolve(here, '../../src-tauri/local-api-routes.json'), 'utf8')) as {
      method: string;
      path: string;
      operationId: string;
    }[];
    expect(shell.map((r) => `${r.method} ${r.path} ${r.operationId}`)).toEqual(
      routes.map((r) => `${r.method} ${r.path} ${r.operationId}`),
    );
  });
});

describe('typed client', () => {
  const confirm = { adapter: 'eden', title_id: titleA };
  const cases: { name: string; run: (api: ReturnType<typeof createLocalApi>) => Promise<unknown>; want: Recorded }[] = [
    { name: 'scan', run: (a) => a.scan(), want: { method: 'POST', path: '/v1/scan', options: {} } },
    {
      name: 'setProfile',
      run: (a) => a.setProfile({ adapter: 'eden', profile: 'p' } as never),
      want: { method: 'POST', path: '/v1/profiles', options: { body: { adapter: 'eden', profile: 'p' } } },
    },
    {
      name: 'link',
      run: (a) => a.link({ adapter: 'eden', root: '/tmp/synthetic' } as never),
      want: { method: 'POST', path: '/v1/links', options: { body: { adapter: 'eden', root: '/tmp/synthetic' } } },
    },
    {
      name: 'enroll',
      run: (a) => a.enroll({ server_url: 'http://127.0.0.1:1' } as never),
      want: { method: 'POST', path: '/v1/enroll', options: { body: { server_url: 'http://127.0.0.1:1' } } },
    },
    { name: 'sync', run: (a) => a.sync(), want: { method: 'POST', path: '/v1/sync', options: {} } },
    { name: 'push', run: (a) => a.push(), want: { method: 'POST', path: '/v1/push', options: {} } },
    {
      name: 'finish',
      run: (a) => a.finish({ adapter: 'eden' }),
      want: { method: 'POST', path: '/v1/finish', options: { body: { adapter: 'eden' } } },
    },
    { name: 'status', run: (a) => a.status(), want: { method: 'GET', path: '/v1/status', options: {} } },
    // The mark over a running game: the shell asks for both by itself.
    { name: 'play', run: (a) => a.play(), want: { method: 'GET', path: '/v1/play', options: {} } },
    { name: 'sendPlayed', run: (a) => a.sendPlayed(), want: { method: 'POST', path: '/v1/play/send', options: {} } },
    {
      name: 'confirmShrink',
      run: (a) => a.confirmShrink(confirm),
      want: { method: 'POST', path: '/v1/confirmations', options: { body: confirm } },
    },
    { name: 'saves', run: (a) => a.saves(), want: { method: 'GET', path: '/v1/saves', options: {} } },
    {
      name: 'prepare',
      run: (a) => a.prepare({ adapter: 'eden' }),
      want: { method: 'POST', path: '/v1/prepare', options: { body: { adapter: 'eden' } } },
    },
    { name: 'conflicts', run: (a) => a.conflicts(), want: { method: 'GET', path: '/v1/conflicts', options: {} } },
    {
      name: 'resolve',
      run: (a) => a.resolve({ version: versionA }),
      want: { method: 'POST', path: '/v1/resolutions', options: { body: { version: versionA } } },
    },
    {
      name: 'later',
      run: (a) => a.later(),
      want: { method: 'POST', path: '/v1/postponements', options: { body: undefined } },
    },
    {
      name: 'history',
      run: (a) => a.history({ adapter: 'eden', title_id: titleA }),
      want: { method: 'GET', path: '/v1/history', options: { query: { adapter: 'eden', title_id: titleA } } },
    },
    {
      name: 'createAccount',
      run: (a) => a.createAccount({ server_url: 'http://127.0.0.1:1' } as never),
      want: { method: 'POST', path: '/v1/account', options: { body: { server_url: 'http://127.0.0.1:1' } } },
    },
    {
      name: 'startJoin',
      run: (a) => a.startJoin({ server_url: 'http://127.0.0.1:1' } as never),
      want: { method: 'POST', path: '/v1/join', options: { body: { server_url: 'http://127.0.0.1:1' } } },
    },
    { name: 'joinStatus', run: (a) => a.joinStatus(), want: { method: 'GET', path: '/v1/join', options: {} } },
    { name: 'cancelJoin', run: (a) => a.cancelJoin(), want: { method: 'DELETE', path: '/v1/join', options: {} } },
    {
      name: 'pair',
      run: (a) => a.pair({ pairing_code: 'ABCD-EFGH' } as never),
      want: { method: 'POST', path: '/v1/approvals', options: { body: { pairing_code: 'ABCD-EFGH' } } },
    },
    { name: 'devices', run: (a) => a.devices(), want: { method: 'GET', path: '/v1/devices', options: {} } },
    {
      name: 'renameDevice',
      run: (a) => a.renameDevice({ device: '0190a1b2', name: 'Portable' } as never),
      want: { method: 'POST', path: '/v1/devices/rename', options: { body: { device: '0190a1b2', name: 'Portable' } } },
    },
    {
      name: 'removeDevice',
      run: (a) => a.removeDevice({ device: '0190a1b2' } as never),
      want: { method: 'POST', path: '/v1/devices/remove', options: { body: { device: '0190a1b2' } } },
    },
    { name: 'catalog', run: (a) => a.catalog(), want: { method: 'GET', path: '/v1/catalog', options: {} } },
    { name: 'games', run: (a) => a.games(), want: { method: 'GET', path: '/v1/games', options: {} } },
    {
      name: 'confirmGame',
      run: (a) => a.confirmGame({ system: 'switch', ref: titleA, name: 'Synthetic' }),
      want: {
        method: 'POST',
        path: '/v1/games/confirm',
        options: { body: { system: 'switch', ref: titleA, name: 'Synthetic' } },
      },
    },
    {
      name: 'ignoreGame',
      run: (a) => a.ignoreGame({ system: 'switch', ref: titleA }),
      want: { method: 'POST', path: '/v1/games/ignore', options: { body: { system: 'switch', ref: titleA } } },
    },
    {
      name: 'unignoreGame',
      run: (a) => a.unignoreGame({ system: 'switch', ref: titleA }),
      want: { method: 'POST', path: '/v1/games/unignore', options: { body: { system: 'switch', ref: titleA } } },
    },
    {
      name: 'restore',
      run: (a) => a.restore({ adapter: 'eden', title_id: titleA, version: versionA }),
      want: {
        method: 'POST',
        path: '/v1/restorations',
        options: { body: { adapter: 'eden', title_id: titleA, version: versionA } },
      },
    },
    {
      name: 'export',
      run: (a) => a.export({ out: '/tmp/synthetic-export' }),
      want: { method: 'POST', path: '/v1/exports', options: { body: { out: '/tmp/synthetic-export' } } },
    },
    {
      name: 'connectStorage',
      run: (a) => a.connectStorage({ nextcloud: 'https://cloud.example.test' }),
      want: {
        method: 'POST',
        path: '/v1/storage/connect',
        options: { body: { nextcloud: 'https://cloud.example.test' } },
      },
    },
    { name: 'storageStatus', run: (a) => a.storageStatus(), want: { method: 'GET', path: '/v1/storage', options: {} } },
    {
      name: 'reconnectStorage',
      run: (a) => a.reconnectStorage({ nextcloud: 'https://cloud.example.test' }),
      want: {
        method: 'POST',
        path: '/v1/storage/reconnect',
        options: { body: { nextcloud: 'https://cloud.example.test' } },
      },
    },
    {
      name: 'purchaseLink',
      run: (a) => a.purchaseLink(),
      want: { method: 'POST', path: '/v1/purchases', options: {} },
    },
    {
      name: 'accountLink',
      run: (a) => a.accountLink(),
      want: { method: 'POST', path: '/v1/account/link', options: {} },
    },
    {
      name: 'enterLicenceKey',
      run: (a) => a.enterLicenceKey({ licence_key: 'FAKE-KEY0-TEST-0001' }),
      want: { method: 'POST', path: '/v1/licence/key', options: { body: { licence_key: 'FAKE-KEY0-TEST-0001' } } },
    },
    { name: 'updateCheck', run: (a) => a.updateCheck(), want: { method: 'POST', path: '/v1/update/check', options: { body: undefined } } },
    { name: 'updateApply', run: (a) => a.updateApply({}), want: { method: 'POST', path: '/v1/update/apply', options: { body: {} } } },
    {
      name: 'updateSettings',
      run: (a) => a.updateSettings({ automatic: false }),
      want: { method: 'POST', path: '/v1/update/settings', options: { body: { automatic: false } } },
    },
    {
      name: 'startLaunch',
      run: (a) => a.startLaunch({ executable: 'eden.exe' }),
      want: { method: 'POST', path: '/v1/launches', options: { body: { executable: 'eden.exe' } } },
    },
    { name: 'launches', run: (a) => a.launches(), want: { method: 'GET', path: '/v1/launches', options: {} } },
    {
      name: 'launchState',
      run: (a) => a.launchState({ launch_id: 'fedcba9876543210fedcba9876543210' }),
      want: { method: 'GET', path: '/v1/launches/state', options: { query: { launch_id: 'fedcba9876543210fedcba9876543210' } } },
    },
    {
      name: 'releaseLaunch',
      run: (a) => a.releaseLaunch({ launch_id: 'fedcba9876543210fedcba9876543210' }),
      want: { method: 'POST', path: '/v1/launches/release', options: { body: { launch_id: 'fedcba9876543210fedcba9876543210' } } },
    },
    {
      name: 'resolveShortcut',
      run: (a) => a.resolveShortcut({ game_id: '11400291203571089408' }),
      want: { method: 'POST', path: '/v1/shortcuts/resolve', options: { body: { game_id: '11400291203571089408' } } },
    },
    // Story 4.5: the setup of the application.
    { name: 'setup', run: (a) => a.setup(), want: { method: 'GET', path: '/v1/setup', options: {} } },
    {
      name: 'setReportsConsent',
      run: (a) => a.setReportsConsent({ consent: true }),
      want: { method: 'POST', path: '/v1/setup/consent', options: { body: { consent: true } } },
    },
    {
      name: 'chooseStorage',
      run: (a) => a.chooseStorage({ kind: 'service' }),
      want: { method: 'POST', path: '/v1/setup/storage', options: { body: { kind: 'service' } } },
    },
    { name: 'markFirstLaunch', run: (a) => a.markFirstLaunch(), want: { method: 'POST', path: '/v1/setup/launch', options: {} } },
    { name: 'finishSetup', run: (a) => a.finishSetup(), want: { method: 'POST', path: '/v1/setup/done', options: {} } },
    // AD-25: the profiles of the account, the playthroughs of a game.
    { name: 'library', run: (a) => a.library(), want: { method: 'GET', path: '/v1/library', options: {} } },
    {
      name: 'putProfile',
      run: (a) => a.putProfile({ name: 'Zoe' }),
      want: { method: 'POST', path: '/v1/library/profiles', options: { body: { name: 'Zoe' } } },
    },
    {
      name: 'useProfile',
      run: (a) => a.useProfile({ id: 'main' }),
      want: { method: 'POST', path: '/v1/library/profile', options: { body: { id: 'main' } } },
    },
    {
      name: 'putPlaythrough',
      run: (a) => a.putPlaythrough({ adapter: 'eden', title_id: titleA, id: 'main', use: true }),
      want: { method: 'POST', path: '/v1/library/playthroughs', options: { body: { adapter: 'eden', title_id: titleA, id: 'main', use: true } } },
    },
    // The shelf: the picture of a game, and "Play".
    {
      name: 'gameImage',
      run: (a) => a.gameImage({ image_id: 'ab'.repeat(32) }),
      want: { method: 'GET', path: '/v1/game-images', options: { query: { image_id: 'ab'.repeat(32) } } },
    },
    { name: 'covers', run: (a) => a.covers(), want: { method: 'GET', path: '/v1/covers', options: {} } },
    {
      name: 'setCovers',
      run: (a) => a.setCovers({ allowed: true, shown: true }),
      want: { method: 'POST', path: '/v1/covers', options: { body: { allowed: true, shown: true } } },
    },
    {
      name: 'removeCover',
      run: (a) => a.removeCover({ adapter: 'eden', title_id: titleA }),
      want: { method: 'POST', path: '/v1/covers/remove', options: { body: { adapter: 'eden', title_id: titleA } } },
    },
    {
      name: 'openGame',
      run: (a) => a.openGame({ adapter: 'eden', title_id: titleA, playthrough: 'main' }),
      want: { method: 'POST', path: '/v1/games/open', options: { body: { adapter: 'eden', title_id: titleA, playthrough: 'main' } } },
    },
    // Story 6.3: a device leaves the account.
    { name: 'unpair', run: (a) => a.unpair(), want: { method: 'POST', path: '/v1/devices/unpair', options: {} } },
  ];

  it('has one function per operation of the contract', () => {
    const api = createLocalApi(recorder());
    expect(Object.keys(api).sort()).toEqual(routes.map((r) => r.operationId).sort());
    expect(cases.map((c) => c.name).sort()).toEqual(routes.map((r) => r.operationId).sort());
  });

  for (const c of cases) {
    it(`${c.name} calls ${c.want.method} ${c.want.path}`, async () => {
      const t = recorder();
      await c.run(createLocalApi(t));
      expect(t.calls).toEqual([c.want]);
      expect(isAllowedRoute(c.want.method, c.want.path)).toBe(true);
    });
  }

  it('postpones one Conflict by its reference', async () => {
    const t = recorder();
    await createLocalApi(t).later({ ref: versionA });
    expect(t.calls).toEqual([{ method: 'POST', path: '/v1/postponements', options: { body: { ref: versionA } } }]);
  });

  it('is bound to a transport by createClient', async () => {
    const t = { ...recorder(), kind: 'browser' as const } as unknown as Parameters<typeof createClient>[0];
    const api = createClient(t);
    await api.status();
    expect((t as unknown as { calls: Recorded[] }).calls).toEqual([{ method: 'GET', path: '/v1/status', options: {} }]);
  });
});

describe('routePath', () => {
  it('keeps a route of the contract and encodes its query', () => {
    expect(routePath('GET', '/v1/status')).toBe('/v1/status');
    expect(routePath('GET', '/v1/history', { adapter: 'eden', title_id: '0100 ü&=?' })).toBe(
      '/v1/history?adapter=eden&title_id=0100%20%C3%BC%26%3D%3F',
    );
  });

  it('refuses every path or method outside the contract', () => {
    expectRefused(() => routePath('GET', '/v1/sync'));
    expectRefused(() => routePath('POST', '/v1/status'));
    expectRefused(() => routePath('GET', '/v1/unknown'));
    expectRefused(() => routePath('GET', '/v1/status/../saves'));
    expectRefused(() => routePath('GET', 'http://127.0.0.1:9/v1/status'));
    expectRefused(() => routePath('GET', '//127.0.0.1/v1/status'));
    expectRefused(() => routePath('GET', '/v1/status?x=1'));
    expectRefused(() => routePath('GET', '/localapi/v1/status'));
  });
});

describe('parseAnswer', () => {
  it('returns the JSON of a 2xx answer', () => {
    expect(parseAnswer(200, '{"saves":[]}')).toEqual({ saves: [] });
    expect(parseAnswer(204, '')).toBeUndefined();
  });

  it('throws the problem of the local API', () => {
    try {
      parseAnswer(400, '{"type":"about:blank","title":"Bad","status":400,"code":"invalid_request","detail":"no adapter"}');
      throw new Error('no error');
    } catch (err) {
      expect(err).toBeInstanceOf(LocalApiError);
      expect(err).toMatchObject({ status: 400, code: 'invalid_request', detail: 'no adapter' });
    }
  });

  it('keeps the HTTP status as code when the body is not a problem', () => {
    expect(() => parseAnswer(502, 'Bad Gateway')).toThrow(expect.objectContaining({ code: 'http_502', status: 502 }));
    expect(() => parseAnswer(500, '{"code":""}')).toThrow(expect.objectContaining({ code: 'http_500' }));
  });

  it('turns daemon_unreachable into DaemonUnreachableError', () => {
    expect(() => parseAnswer(503, '{"code":"daemon_unreachable"}')).toThrow(DaemonUnreachableError);
  });
});

describe('browserTransport', () => {
  let fetchMock: ReturnType<typeof vi.fn>;

  beforeEach(() => {
    fetchMock = vi.fn();
    vi.stubGlobal('fetch', fetchMock);
  });
  afterEach(() => {
    vi.unstubAllGlobals();
  });

  function answer(status: number, body: string, type = 'application/json') {
    return new Response(body, { status, headers: { 'Content-Type': type } });
  }

  it('sends the calls to /localapi of the dev server', async () => {
    fetchMock.mockResolvedValueOnce(answer(200, '{"saves":[],"queue_length":0,"upload_delays":[],"sessions":null}'));
    const api = createClient(browserTransport());
    await expect(api.status()).resolves.toMatchObject({ saves: [] });
    expect(fetchMock).toHaveBeenCalledTimes(1);
    const [url, init] = fetchMock.mock.calls[0] as [string, RequestInit];
    expect(url).toBe('/localapi/v1/status');
    expect(init.method).toBe('GET');
    expect(init.body).toBeUndefined();
  });

  it('sends a JSON body and the query of a call', async () => {
    fetchMock.mockImplementation(async () => answer(200, '{}'));
    const api = createClient(browserTransport('http://127.0.0.1:5173'));
    await api.confirmShrink({ adapter: 'eden', title_id: titleA });
    await api.history({ adapter: 'eden', title_id: titleA });
    const [url, init] = fetchMock.mock.calls[0] as [string, RequestInit];
    expect(url).toBe('http://127.0.0.1:5173/localapi/v1/confirmations');
    expect(init.method).toBe('POST');
    expect(init.headers).toEqual({ 'Content-Type': 'application/json' });
    expect(JSON.parse(init.body as string)).toEqual({ adapter: 'eden', title_id: titleA });
    expect(fetchMock.mock.calls[1]?.[0]).toBe(`http://127.0.0.1:5173/localapi/v1/history?adapter=eden&title_id=${titleA}`);
  });

  it('sends the decisions of a Conflict and a restoration with their bodies, and encodes the history query', async () => {
    fetchMock.mockImplementation(async () => answer(200, '{}'));
    const api = createClient(browserTransport());
    await api.conflicts();
    await api.resolve({ version: versionA });
    await api.later({ ref: versionA });
    await api.history({ adapter: 'eden', title_id: '0100 ü&' });
    await api.restore({ adapter: 'eden', title_id: titleA, version: versionA });
    const sent = (fetchMock.mock.calls as [string, RequestInit][]).map(([url, init]) => [
      init.method,
      url,
      init.body === undefined ? undefined : JSON.parse(init.body as string),
    ]);
    expect(sent).toEqual([
      ['GET', '/localapi/v1/conflicts', undefined],
      ['POST', '/localapi/v1/resolutions', { version: versionA }],
      ['POST', '/localapi/v1/postponements', { ref: versionA }],
      ['GET', '/localapi/v1/history?adapter=eden&title_id=0100%20%C3%BC%26', undefined],
      ['POST', '/localapi/v1/restorations', { adapter: 'eden', title_id: titleA, version: versionA }],
    ]);
  });

  it('refuses a route outside the contract without any request', async () => {
    const t = browserTransport();
    await expectRejectedCode(t.call('GET', '/v1/admin', {}), 'route_not_allowed');
    await expectRejectedCode(t.call('DELETE' as HttpMethod, '/v1/status', {}), 'route_not_allowed');
    expect(fetchMock).not.toHaveBeenCalled();
  });

  it('reports a stopped Daemon as DaemonUnreachableError', async () => {
    fetchMock.mockResolvedValueOnce(answer(503, '{"code":"daemon_unreachable"}', 'application/problem+json'));
    await expect(createClient(browserTransport()).status()).rejects.toBeInstanceOf(DaemonUnreachableError);
    fetchMock.mockRejectedValueOnce(new TypeError('Failed to fetch'));
    await expect(createClient(browserTransport()).sync()).rejects.toBeInstanceOf(DaemonUnreachableError);
  });

  it('reports a problem of the local API as LocalApiError', async () => {
    fetchMock.mockResolvedValueOnce(answer(404, '{"code":"unknown_save","detail":"no binding"}', 'application/problem+json'));
    await expect(createClient(browserTransport()).confirmShrink({ adapter: 'eden', title_id: titleA })).rejects.toMatchObject({
      name: 'LocalApiError',
      status: 404,
      code: 'unknown_save',
    });
  });

  it('asks the dev server for the state of the Daemon and restarts it', async () => {
    fetchMock.mockResolvedValueOnce(answer(200, '{"state":"connected","launched_by_app":false}'));
    const t = browserTransport();
    await expect(t.daemonState()).resolves.toEqual({ state: 'connected', launched_by_app: false });
    expect(fetchMock.mock.calls[0]).toEqual(['/native/daemon', { method: 'GET' }]);

    fetchMock.mockResolvedValueOnce(answer(200, '{"state":"connected","launched_by_app":true}'));
    await expect(t.restartDaemon()).resolves.toEqual({ state: 'connected', launched_by_app: true });
    expect(fetchMock.mock.calls[1]).toEqual(['/native/daemon/restart', { method: 'POST' }]);

    fetchMock.mockResolvedValueOnce(answer(500, 'oops', 'text/plain'));
    await expect(t.restartDaemon()).resolves.toEqual({ state: 'unreachable', launched_by_app: false });
    fetchMock.mockRejectedValueOnce(new TypeError('Failed to fetch'));
    await expect(t.daemonState()).resolves.toEqual({ state: 'unreachable', launched_by_app: false });
  });

  it('has no notification menu and sets the document title', async () => {
    const t = browserTransport();
    await expect(t.updateTray({ icon: 'ok', tooltip: 'x', items: [] })).resolves.toBeUndefined();
    const stop = t.onTrayAction(() => undefined);
    expect(typeof stop).toBe('function');
    stop();
    t.setTitle('Title A');
    expect(document.title).toBe('Title A');
    expect(fetchMock).not.toHaveBeenCalled();
  });
});

describe('tauriTransport', () => {
  beforeEach(() => {
    tauri.invoke.mockReset();
    tauri.listen.mockReset();
    tauri.setTitle.mockReset();
  });

  it('relays a call through the local_api command, without any token', async () => {
    tauri.invoke.mockResolvedValueOnce({ status: 200, body: '{"items":[]}' });
    const api = createClient(tauriTransport());
    await expect(api.sync()).resolves.toEqual({ items: [] });
    expect(tauri.invoke).toHaveBeenCalledWith('local_api', { method: 'POST', path: '/v1/sync', body: null });

    tauri.invoke.mockResolvedValueOnce({ status: 200, body: '{}' });
    await api.confirmShrink({ adapter: 'eden', title_id: titleA });
    expect(tauri.invoke).toHaveBeenLastCalledWith('local_api', {
      method: 'POST',
      path: '/v1/confirmations',
      body: JSON.stringify({ adapter: 'eden', title_id: titleA }),
    });

    tauri.invoke.mockResolvedValueOnce({ status: 200, body: '{"versions":[]}' });
    await api.history({ adapter: 'eden', title_id: titleA });
    expect(tauri.invoke).toHaveBeenLastCalledWith('local_api', {
      method: 'GET',
      path: `/v1/history?adapter=eden&title_id=${titleA}`,
      body: null,
    });
  });

  it('refuses a route outside the contract before invoking the shell', async () => {
    await expectRejectedCode(tauriTransport().call('POST', '/v1/admin', {}), 'route_not_allowed');
    expect(tauri.invoke).not.toHaveBeenCalled();
  });

  it('maps the rejections of the shell', async () => {
    tauri.invoke.mockRejectedValueOnce({ code: 'daemon_unreachable' });
    await expect(createClient(tauriTransport()).status()).rejects.toBeInstanceOf(DaemonUnreachableError);
    tauri.invoke.mockRejectedValueOnce({ code: 'route_not_allowed' });
    await expect(createClient(tauriTransport()).status()).rejects.toMatchObject({ name: 'LocalApiError', code: 'route_not_allowed' });
    tauri.invoke.mockRejectedValueOnce('broken');
    await expect(createClient(tauriTransport()).status()).rejects.toMatchObject({ code: 'internal_error' });
    tauri.invoke.mockResolvedValueOnce({ status: 409, body: '{"code":"conflict_open"}' });
    await expect(createClient(tauriTransport()).sync()).rejects.toMatchObject({ status: 409, code: 'conflict_open' });
  });

  it('uses the native commands for the Daemon and the menu', async () => {
    const t = tauriTransport();
    tauri.invoke.mockResolvedValue({ state: 'connected', launched_by_app: true });
    await t.daemonState();
    await t.restartDaemon();
    const model = { icon: 'ok' as const, tooltip: 'x', items: [{ id: 'open' as const, label: 'Open', enabled: true }] };
    await t.updateTray(model);
    expect(tauri.invoke.mock.calls).toEqual([['daemon_state'], ['restart_daemon'], ['update_tray', { model }]]);
  });

  it('forwards only the known actions of the menu', async () => {
    let emit: ((e: { payload: string }) => void) | undefined;
    const unlisten = vi.fn();
    tauri.listen.mockImplementation(async (_name: string, cb: (e: { payload: string }) => void) => {
      emit = cb;
      return unlisten;
    });
    const seen: string[] = [];
    const stop = tauriTransport().onTrayAction((a) => seen.push(a));
    await Promise.resolve();
    await Promise.resolve();
    expect(tauri.listen).toHaveBeenCalledWith('tray-action', expect.any(Function));
    emit?.({ payload: 'sync_now' });
    emit?.({ payload: 'quit' });
    emit?.({ payload: 'conflicts' });
    emit?.({ payload: 'rm -rf' });
    expect(seen).toEqual(['sync_now', 'conflicts']);
    stop();
    expect(unlisten).toHaveBeenCalled();
  });

  it('gives the place of the window to a game, and hears of its end', async () => {
    const t = tauriTransport();
    tauri.invoke.mockResolvedValueOnce(undefined).mockResolvedValueOnce(false);
    await t.gameComing();
    await expect(t.gameOpened('nds/A', true)).resolves.toBe(false);
    expect(tauri.invoke.mock.calls).toEqual([['game_coming'], ['game_opened', { game: 'nds/A', back: true }]]);
    // A shell that fails tells nothing wrong to the player.
    tauri.invoke.mockRejectedValue({ code: 'internal_error' });
    await t.gameComing();
    await expect(t.gameOpened('nds/A', true)).resolves.toBe(true);

    let emit: ((e: { payload: string }) => void) | undefined;
    tauri.listen.mockImplementation(async (_name: string, cb: (e: { payload: string }) => void) => {
      emit = cb;
      return () => undefined;
    });
    const over: string[] = [];
    t.onGameOver((game) => over.push(game));
    expect(tauri.listen).toHaveBeenCalledWith('game-over', expect.any(Function));
    emit?.({ payload: 'nds/A' });
    expect(over).toEqual(['nds/A']);
  });

  it('asks once why the window opened', async () => {
    tauri.invoke.mockResolvedValue({ background: false, action: null, game: 'nds/A' });
    const t = tauriTransport();
    await expect(t.startedAfterGame()).resolves.toBe('nds/A');
    await expect(t.startedInBackground()).resolves.toBe(false);
    expect(tauri.invoke).toHaveBeenCalledTimes(1);
  });

  it('sets the title of the window', async () => {
    tauri.setTitle.mockResolvedValue(undefined);
    tauriTransport().setTitle('Title B');
    expect(document.title).toBe('Title B');
    expect(tauri.setTitle).toHaveBeenCalledWith('Title B');
  });
});

describe('defaultTransport', () => {
  afterEach(() => {
    delete (window as unknown as Record<string, unknown>).__TAURI_INTERNALS__;
  });

  it('picks the shell inside Tauri and the dev proxy elsewhere', () => {
    expect(defaultTransport().kind).toBe('browser');
    (window as unknown as Record<string, unknown>).__TAURI_INTERNALS__ = {};
    expect(defaultTransport().kind).toBe('tauri');
  });
});
