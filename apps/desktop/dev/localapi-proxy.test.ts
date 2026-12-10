// @vitest-environment node
import { EventEmitter } from 'node:events';
import { mkdtempSync, readFileSync, rmSync, writeFileSync } from 'node:fs';
import { createServer, request, type IncomingMessage, type Server, type ServerResponse } from 'node:http';
import type { AddressInfo } from 'node:net';
import { tmpdir } from 'node:os';
import path from 'node:path';
import type { ChildProcess } from 'node:child_process';
import { afterEach, beforeEach, describe, expect, it } from 'vitest';
import {
  addrFile,
  defaultStateDir,
  isAllowed,
  LocalApiProxy,
  parseLoopbackAddr,
  redact,
  tokenFile,
  type ProxyOptions,
  type Route,
  type SpawnFn,
} from './localapi-proxy';

const routes = JSON.parse(
  readFileSync(path.join(import.meta.dirname, '..', 'src-tauri', 'local-api-routes.json'), 'utf8'),
) as Route[];

// Synthetic token: 64 hex characters, never a real one.
const token = 'ab'.repeat(32);

interface Seen {
  method: string;
  url: string;
  authorization: string | undefined;
  host: string | undefined;
  body: string;
}

/** A fake Daemon: checks the bearer token like the real guard. */
class FakeDaemon {
  seen: Seen[] = [];
  server: Server;
  constructor(private readonly reply: (req: IncomingMessage, res: ServerResponse, body: string) => void) {
    this.server = createServer((req, res) => {
      const chunks: Buffer[] = [];
      req.on('data', (c: Buffer) => chunks.push(c));
      req.on('end', () => {
        const body = Buffer.concat(chunks).toString('utf8');
        this.seen.push({ method: req.method ?? '', url: req.url ?? '', authorization: req.headers.authorization, host: req.headers.host, body });
        if (req.headers.authorization !== `Bearer ${token}`) {
          res.statusCode = 401;
          res.setHeader('Content-Type', 'application/problem+json');
          res.end(JSON.stringify({ code: 'invalid_local_token' }));
          return;
        }
        if (req.method === 'OPTIONS') {
          res.statusCode = 405;
          res.setHeader('Content-Type', 'application/problem+json');
          res.end(JSON.stringify({ code: 'method_not_allowed' }));
          return;
        }
        this.reply(req, res, body);
      });
    });
  }
  async listen(): Promise<string> {
    await new Promise<void>((resolve) => this.server.listen(0, '127.0.0.1', resolve));
    return `127.0.0.1:${(this.server.address() as AddressInfo).port}`;
  }
  close(): Promise<void> {
    return new Promise((resolve) => this.server.close(() => resolve()));
  }
}

let stateDir: string;
let proxyServer: Server | undefined;
let daemons: FakeDaemon[] = [];

beforeEach(() => {
  stateDir = mkdtempSync(path.join(tmpdir(), 'syncsave-proxy-'));
});

afterEach(async () => {
  if (proxyServer) await new Promise<void>((resolve) => proxyServer?.close(() => resolve()));
  proxyServer = undefined;
  await Promise.all(daemons.map((d) => d.close()));
  daemons = [];
  rmSync(stateDir, { recursive: true, force: true });
});

function writeConnection(addr: string, tok = token): void {
  writeFileSync(path.join(stateDir, tokenFile), tok + '\n');
  writeFileSync(path.join(stateDir, addrFile), addr + '\n');
}

async function startDaemon(reply: (req: IncomingMessage, res: ServerResponse, body: string) => void): Promise<FakeDaemon> {
  const d = new FakeDaemon(reply);
  daemons.push(d);
  writeConnection(await d.listen());
  return d;
}

/** Serves the proxy alone and returns its base URL. */
async function serve(options: ProxyOptions = {}): Promise<{ base: string; proxy: LocalApiProxy }> {
  const proxy = new LocalApiProxy({ stateDir, daemonBin: '', startTimeoutMs: 1_500, ...options });
  proxyServer = createServer((req, res) =>
    proxy.handle(req, res, () => {
      res.statusCode = 418;
      res.end();
    }),
  );
  await new Promise<void>((resolve) => proxyServer?.listen(0, '127.0.0.1', resolve));
  return { base: `http://127.0.0.1:${(proxyServer.address() as AddressInfo).port}`, proxy };
}

describe('isAllowed', () => {
  it('accepts the routes of the contract with their method only', () => {
    expect(isAllowed(routes, 'GET', '/v1/status')).toBe(true);
    expect(isAllowed(routes, 'POST', '/v1/sync')).toBe(true);
    expect(isAllowed(routes, 'GET', '/v1/history?adapter=eden&title_id=0100000000010000')).toBe(true);
    expect(isAllowed(routes, 'POST', '/v1/status')).toBe(false);
    expect(isAllowed(routes, 'GET', '/v1/sync')).toBe(false);
    expect(isAllowed(routes, 'DELETE', '/v1/status')).toBe(false);
  });

  it('refuses anything outside the list', () => {
    for (const target of [
      '/v1/unknown',
      '/v1/../v1/status',
      '/v1//status',
      '/v1\\status',
      'http://evil.example/v1/status',
      '//evil.example/v1/status',
      '/v2/status',
      '/v1/status/',
      '/v1/status?x=<script>',
      '/v1/status?x=a b',
      '/v1/history?path=/etc/passwd',
    ]) {
      expect(isAllowed(routes, 'GET', target), target).toBe(false);
    }
  });
});

describe('helpers', () => {
  it('redacts every occurrence of the token', () => {
    expect(redact(`a ${token} b ${token}`, token)).toBe('a [redacted] b [redacted]');
    expect(redact('nothing', '')).toBe('nothing');
  });

  it('reads loopback addresses only', () => {
    expect(parseLoopbackAddr('127.0.0.1:4000')).toEqual({ host: '127.0.0.1', port: 4000 });
    expect(parseLoopbackAddr('[::1]:4000')).toEqual({ host: '::1', port: 4000 });
    for (const bad of ['10.0.0.1:4000', 'example.com:80', '127.0.0.1', '127.0.0.1:0', '127.0.0.1:70000', '[::2]:4000', '']) {
      expect(parseLoopbackAddr(bad), bad).toBeNull();
    }
  });

  it('follows the state folder rule of the Daemon', () => {
    expect(defaultStateDir({ SYNCSAVE_STATE_DIR: stateDir }, 'linux')).toBe(path.resolve(stateDir));
    expect(defaultStateDir({ LOCALAPPDATA: 'C:\\Users\\player\\AppData\\Local' }, 'win32')).toBe(
      'C:\\Users\\player\\AppData\\Local\\SyncSave',
    );
    expect(defaultStateDir({ XDG_STATE_HOME: '/home/player/.state', HOME: '/home/player' }, 'linux')).toBe(
      '/home/player/.state/syncsave',
    );
    expect(defaultStateDir({ XDG_STATE_HOME: 'relative', HOME: '/home/player' }, 'linux')).toBe(
      '/home/player/.local/state/syncsave',
    );
    expect(() => defaultStateDir({}, 'linux')).toThrow();
    expect(() => defaultStateDir({}, 'win32')).toThrow();
  });
});

describe('relay', () => {
  it('forwards a route of the contract with the token and the Host, and redacts the answer', async () => {
    const daemon = await startDaemon((_req, res) => {
      res.statusCode = 200;
      res.setHeader('Content-Type', 'application/json');
      // A broken Daemon that echoes its token must not leak it to the page.
      res.end(JSON.stringify({ saves: [], echo: token }));
    });
    const { base } = await serve();
    const res = await fetch(`${base}/localapi/v1/status`);
    const text = await res.text();
    expect(res.status).toBe(200);
    expect(res.headers.get('content-type')).toBe('application/json');
    expect(text).not.toContain(token);
    expect(JSON.parse(text)).toEqual({ saves: [], echo: '[redacted]' });
    expect(daemon.seen).toHaveLength(1);
    expect(daemon.seen[0]).toMatchObject({
      method: 'GET',
      url: '/v1/status',
      authorization: `Bearer ${token}`,
      host: readFileSync(path.join(stateDir, addrFile), 'utf8').trim(),
    });
  });

  it('passes the body, the query and the problem of the Daemon through', async () => {
    const daemon = await startDaemon((req, res, body) => {
      res.statusCode = req.url?.startsWith('/v1/confirmations') ? 409 : 200;
      res.setHeader('Content-Type', res.statusCode === 200 ? 'application/json' : 'application/problem+json');
      res.end(res.statusCode === 200 ? JSON.stringify({ got: req.url }) : JSON.stringify({ code: 'nothing_to_confirm', body }));
    });
    const { base } = await serve();
    const confirm = await fetch(`${base}/localapi/v1/confirmations`, {
      method: 'POST',
      headers: { 'Content-Type': 'application/json' },
      body: JSON.stringify({ adapter: 'eden', title_id: '0100000000010000' }),
    });
    expect(confirm.status).toBe(409);
    expect(confirm.headers.get('content-type')).toBe('application/problem+json');
    expect(await confirm.json()).toEqual({ code: 'nothing_to_confirm', body: '{"adapter":"eden","title_id":"0100000000010000"}' });
    const history = await fetch(`${base}/localapi/v1/history?adapter=eden&title_id=0100000000010000`);
    expect(await history.json()).toEqual({ got: '/v1/history?adapter=eden&title_id=0100000000010000' });
    expect(daemon.seen.map((s) => `${s.method} ${s.url}`)).toEqual([
      'POST /v1/confirmations',
      'GET /v1/history?adapter=eden&title_id=0100000000010000',
    ]);
  });

  it('refuses a route outside the contract without calling the Daemon', async () => {
    const daemon = await startDaemon((_req, res) => res.end('{}'));
    const { base } = await serve();
    for (const [method, target] of [
      ['GET', '/localapi/v1/unknown'],
      ['GET', '/localapi/v1/sync'],
      ['POST', '/localapi/v1/status'],
      ['GET', '/localapi/v1/status?x=a;b'],
    ] as const) {
      const res = await fetch(base + target, { method });
      expect(res.status, `${method} ${target}`).toBe(404);
      expect(await res.json()).toMatchObject({ code: 'route_not_allowed' });
    }
    expect(daemon.seen).toHaveLength(0);
  });

  it('answers daemon_unreachable when the Daemon is not there', async () => {
    const { base } = await serve();
    const missing = await fetch(`${base}/localapi/v1/status`);
    expect(missing.status).toBe(503);
    expect(await missing.json()).toMatchObject({ code: 'daemon_unreachable' });

    // Files left by a Daemon that is gone: nothing listens on the port.
    const gone = new FakeDaemon((_req, res) => res.end('{}'));
    const addr = await gone.listen();
    await gone.close();
    writeConnection(addr);
    const refused = await fetch(`${base}/localapi/v1/status`);
    expect(refused.status).toBe(503);
    expect(await refused.json()).toMatchObject({ code: 'daemon_unreachable' });
  });

  it('never contacts an address that is not loopback, nor uses a malformed token', async () => {
    const { base } = await serve();
    writeConnection('10.0.0.1:4000');
    expect((await fetch(`${base}/localapi/v1/status`)).status).toBe(503);
    const daemon = await startDaemon((_req, res) => res.end('{}'));
    writeConnection(readFileSync(path.join(stateDir, addrFile), 'utf8').trim(), 'not-a-token');
    expect((await fetch(`${base}/localapi/v1/status`)).status).toBe(503);
    expect(daemon.seen).toHaveLength(0);
  });

  it('leaves other URLs to the next middleware', async () => {
    const { base } = await serve();
    expect((await fetch(`${base}/index.html`)).status).toBe(418);
  });

  it('refuses a request sent by another site of the browser, without calling the Daemon', async () => {
    const daemon = await startDaemon((_req, res) => {
      res.setHeader('Content-Type', 'application/json');
      res.end('{"items":[]}');
    });
    const { base } = await serve();
    const host = new URL(base).host;
    // Raw requests: fetch would not let the test choose these headers.
    const send = (target: string, headers: Record<string, string>) =>
      new Promise<number>((resolve, reject) => {
        const req = request(`${base}${target}`, { method: 'POST', headers }, (res) => {
          res.resume();
          resolve(res.statusCode ?? 0);
        });
        req.on('error', reject);
        req.end('{}');
      });
    expect(await send('/localapi/v1/sync', { Origin: 'https://evil.example', 'Content-Type': 'text/plain' })).toBe(403);
    expect(await send('/localapi/v1/sync', { 'Sec-Fetch-Site': 'cross-site' })).toBe(403);
    expect(await send('/localapi/v1/sync', { Origin: 'null' })).toBe(403);
    expect(await send('/native/daemon/restart', { Origin: 'http://localhost:1' })).toBe(403);
    expect(daemon.seen).toHaveLength(0);
    // The page of the dev server itself.
    expect(await send('/localapi/v1/sync', { Origin: `http://${host}`, 'Sec-Fetch-Site': 'same-origin' })).toBe(200);
    expect(daemon.seen.map((s) => `${s.method} ${s.url}`)).toEqual(['POST /v1/sync']);
  });

  it('refuses any Host but a loopback name with its own port (DNS rebinding), without calling the Daemon', async () => {
    const daemon = await startDaemon((_req, res) => {
      res.setHeader('Content-Type', 'application/json');
      res.end('{"items":[]}');
    });
    const { base } = await serve();
    const port = new URL(base).port;
    const send = (target: string, host: string) =>
      new Promise<{ status: number; body: string }>((resolve, reject) => {
        // A rebound page sends its own name as Host and a matching Origin.
        const headers = { Host: host, Origin: `http://${host}` };
        const req = request(`${base}${target}`, { method: 'POST', headers }, (res) => {
          const chunks: Buffer[] = [];
          res.on('data', (c: Buffer) => chunks.push(c));
          res.on('end', () => resolve({ status: res.statusCode ?? 0, body: Buffer.concat(chunks).toString('utf8') }));
        });
        req.on('error', reject);
        req.end('{}');
      });
    for (const host of [`evil.example:${port}`, 'evil.example', `127.0.0.1.evil.example:${port}`, `localhost:${Number(port) + 1}`, `[::2]:${port}`]) {
      const answer = await send('/localapi/v1/sync', host);
      expect(answer.status, host).toBe(403);
      expect(JSON.parse(answer.body)).toMatchObject({ code: 'forbidden_host' });
    }
    expect((await send('/native/daemon/restart', `evil.example:${port}`)).status).toBe(403);
    expect(daemon.seen).toHaveLength(0);
    for (const host of [`localhost:${port}`, `127.0.0.1:${port}`, `LOCALHOST:${port}`]) {
      expect((await send('/localapi/v1/sync', host)).status, host).toBe(200);
    }
    expect(daemon.seen).toHaveLength(3);
  });

  it('tells a call that outlasts its wait from a stopped Daemon', async () => {
    let held: ServerResponse | undefined;
    await startDaemon((_req, res) => {
      held = res; // never answered
    });
    const { base } = await serve({ callTimeoutMs: 200 });
    const slowCall = await fetch(`${base}/localapi/v1/sync`, { method: 'POST' });
    expect(slowCall.status).toBe(504);
    expect(await slowCall.json()).toMatchObject({ code: 'daemon_timeout' });
    held?.end('{}');

    // The same silence from a Daemon that no longer answers the probe.
    writeConnection('127.0.0.1:1');
    const gone = await fetch(`${base}/localapi/v1/sync`, { method: 'POST' });
    expect(gone.status).toBe(503);
    expect(await gone.json()).toMatchObject({ code: 'daemon_unreachable' });
  });
});

describe('native', () => {
  it('plays the folder picker: the folder of SYNCSAVE_E2E_PICK_FOLDER, else a cancel', async () => {
    const folder = path.join(stateDir, 'Eden saves');
    const { base } = await serve({ env: { SYNCSAVE_E2E_PICK_FOLDER: folder } });
    expect(await (await fetch(`${base}/native/pick-folder`, { method: 'POST' })).json()).toEqual({ path: folder });
    expect((await fetch(`${base}/native/pick-folder`)).status).toBe(405);
    await new Promise<void>((resolve) => proxyServer?.close(() => resolve()));
    const none = await serve({ env: {} });
    expect(await (await fetch(`${none.base}/native/pick-folder`, { method: 'POST' })).json()).toEqual({ path: null });
    // Another site of the browser gets nothing.
    const status = await new Promise<number>((resolve, reject) => {
      const req = request(`${none.base}/native/pick-folder`, { method: 'POST', headers: { Origin: 'https://evil.example' } }, (res) => {
        res.resume();
        resolve(res.statusCode ?? 0);
      });
      req.on('error', reject);
      req.end();
    });
    expect(status).toBe(403);
  });

  it('reports the Daemon connected only when the probe answers 405', async () => {
    const { base } = await serve();
    expect(await (await fetch(`${base}/native/daemon`)).json()).toEqual({ state: 'unreachable', launched_by_app: false });
    const daemon = await startDaemon((_req, res) => res.end('{}'));
    expect(await (await fetch(`${base}/native/daemon`)).json()).toEqual({ state: 'connected', launched_by_app: false });
    expect(daemon.seen.map((s) => `${s.method} ${s.url}`)).toEqual(['OPTIONS /v1/status']);
    // A stale token: the probe gets 401, not 405.
    writeConnection(daemon.seen[0]?.host ?? '', 'cd'.repeat(32));
    expect(await (await fetch(`${base}/native/daemon`)).json()).toEqual({ state: 'unreachable', launched_by_app: false });
  });

  it('does not start anything when a Daemon already answers or no executable is set', async () => {
    let spawned = 0;
    const spawn: SpawnFn = () => {
      spawned++;
      throw new Error('must not spawn');
    };
    const { base } = await serve({ spawn });
    const none = await fetch(`${base}/native/daemon/restart`, { method: 'POST' });
    expect(await none.json()).toEqual({ state: 'unreachable', launched_by_app: false });
    await startDaemon((_req, res) => res.end('{}'));
    const alive = await fetch(`${base}/native/daemon/restart`, { method: 'POST' });
    expect(await alive.json()).toEqual({ state: 'connected', launched_by_app: false });
    expect(spawned).toBe(0);
    expect((await fetch(`${base}/native/daemon/restart`)).status).toBe(405);
  });

  it('starts the Daemon with the state folder, waits for it and stops it on close', async () => {
    const calls: { command: string; args: readonly string[]; stateDir: string | undefined }[] = [];
    let killed = 0;
    const spawn: SpawnFn = (command, args, options) => {
      calls.push({ command, args, stateDir: options.env?.SYNCSAVE_STATE_DIR });
      const child = new EventEmitter() as EventEmitter & { exitCode: number | null; signalCode: string | null; kill: () => boolean };
      child.exitCode = null;
      child.signalCode = null;
      child.kill = () => {
        killed++;
        child.signalCode = 'SIGTERM';
        return true;
      };
      // The fake Daemon writes its files a little later, like the real one.
      setTimeout(() => void startDaemon((_req, res) => res.end('{}')), 300);
      return child as unknown as ChildProcess;
    };
    const { base, proxy } = await serve({ daemonBin: '/opt/syncsave/syncsave', spawn, startTimeoutMs: 5_000 });
    const [first, second] = await Promise.all([
      fetch(`${base}/native/daemon/restart`, { method: 'POST' }),
      fetch(`${base}/native/daemon/restart`, { method: 'POST' }),
    ]);
    expect(await first.json()).toEqual({ state: 'connected', launched_by_app: true });
    expect(await second.json()).toEqual({ state: 'connected', launched_by_app: true });
    expect(calls).toEqual([{ command: '/opt/syncsave/syncsave', args: ['daemon'], stateDir }]);
    expect(await (await fetch(`${base}/native/daemon`)).json()).toEqual({ state: 'connected', launched_by_app: true });
    proxy.close();
    expect(killed).toBe(1);
    proxy.close();
    expect(killed).toBe(1);
  });

  it('gives up after the start timeout when the Daemon never answers', async () => {
    const spawn: SpawnFn = () => {
      const child = new EventEmitter() as EventEmitter & { exitCode: number | null; signalCode: string | null; kill: () => boolean };
      child.exitCode = 1;
      child.signalCode = null;
      child.kill = () => true;
      return child as unknown as ChildProcess;
    };
    const { base } = await serve({ daemonBin: '/opt/syncsave/syncsave', spawn, startTimeoutMs: 600 });
    const res = await fetch(`${base}/native/daemon/restart`, { method: 'POST' });
    expect(await res.json()).toEqual({ state: 'unreachable', launched_by_app: false });
  });

  it('launches again after a launch that failed (a missing executable)', async () => {
    let spawned = 0;
    const spawn: SpawnFn = () => {
      spawned++;
      // Like node:child_process for a missing file: no exit code yet, then
      // an "error" event.
      const child = new EventEmitter() as EventEmitter & { exitCode: number | null; signalCode: string | null; kill: () => boolean };
      child.exitCode = null;
      child.signalCode = null;
      child.kill = () => true;
      setTimeout(() => child.emit('error', new Error('spawn ENOENT')), 10);
      return child as unknown as ChildProcess;
    };
    const { base } = await serve({ daemonBin: '/missing/syncsave', spawn, startTimeoutMs: 300 });
    for (let i = 0; i < 2; i++) {
      const res = await fetch(`${base}/native/daemon/restart`, { method: 'POST' });
      expect(await res.json()).toEqual({ state: 'unreachable', launched_by_app: false });
    }
    expect(spawned).toBe(2);
  });
});
