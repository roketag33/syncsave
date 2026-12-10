// Dev proxy of the browser mode (E04-REQ-01, E04-REQ-04, E04-REQ-05).
//
// In the browser the interface has no shell: this Vite plugin plays its part.
// It relays /localapi/<route> to the local API of the Daemon, for the routes
// of the contract only, and adds the token read from the state folder; the
// page never sees the token. /native/daemon probes the Daemon and
// /native/daemon/restart starts it again; /native/pick-folder plays the
// native folder picker (SYNCSAVE_E2E_PICK_FOLDER, story 4.5). The Daemon is never started on its
// own: the "sync is stopped" screen must show when it is not running.

import { spawn as nodeSpawn, type ChildProcess, type SpawnOptions } from 'node:child_process';
import { closeSync, mkdirSync, openSync } from 'node:fs';
import { readFile } from 'node:fs/promises';
import { request as httpRequest, type IncomingMessage, type ServerResponse } from 'node:http';
import { isIP } from 'node:net';
import path from 'node:path';
import type { Plugin, ViteDevServer } from 'vite';
import contractRoutes from '../src-tauri/local-api-routes.json' with { type: 'json' };

/** A route of the local API contract. */
export interface Route {
  method: string;
  path: string;
  operationId: string;
}

/** What the page learns about the Daemon; never the token. */
export interface DaemonState {
  state: 'connected' | 'unreachable';
  launched_by_app: boolean;
}

export type SpawnFn = (command: string, args: readonly string[], options: SpawnOptions) => ChildProcess;

export interface ProxyOptions {
  /** State folder of the Daemon; default: SYNCSAVE_STATE_DIR, then the rule of the Daemon. */
  stateDir?: string;
  /** Daemon executable started by /native/daemon/restart; default: SYNCSAVE_DAEMON_BIN. */
  daemonBin?: string;
  /** Routes that may be relayed; default: the list generated from the contract. */
  routes?: readonly Route[];
  /** How long a start waits for the Daemon to answer (milliseconds). */
  startTimeoutMs?: number;
  /** How long a relayed call may wait for its answer (milliseconds); default 10 min. */
  callTimeoutMs?: number;
  /** Starts a process (tests replace it). */
  spawn?: SpawnFn;
  /** Environment read for the defaults. */
  env?: NodeJS.ProcessEnv;
}

export const addrFile = 'localapi.addr';
export const tokenFile = 'localapi.token';

const tokenPattern = /^[0-9a-f]{64}$/;
const queryPattern = /^[A-Za-z0-9._~%&=-]*$/;
const maxBodyBytes = 1 << 20;
const probeTimeoutMs = 2_000;
const defaultCallTimeoutMs = 10 * 60_000;
/** Host names the dev server answers its own page by (DNS rebinding guard). */
const loopbackHosts: readonly string[] = ['localhost', '127.0.0.1', '[::1]'];

/**
 * The state folder of the Daemon, by the rule of internal/client/state:
 * SYNCSAVE_STATE_DIR, else %LOCALAPPDATA%\SyncSave on Windows, else
 * $XDG_STATE_HOME/syncsave when absolute, else $HOME/.local/state/syncsave.
 */
export function defaultStateDir(env: NodeJS.ProcessEnv = process.env, platform: NodeJS.Platform = process.platform): string {
  const explicit = env.SYNCSAVE_STATE_DIR;
  if (explicit) return path.resolve(explicit);
  if (platform === 'win32') {
    if (!env.LOCALAPPDATA) throw new Error('LOCALAPPDATA is not set: set SYNCSAVE_STATE_DIR');
    return path.win32.join(env.LOCALAPPDATA, 'SyncSave');
  }
  const xdg = env.XDG_STATE_HOME;
  if (xdg && xdg.replaceAll('\\', '/').startsWith('/')) return path.posix.join(xdg, 'syncsave');
  if (env.HOME) return path.posix.join(env.HOME, '.local', 'state', 'syncsave');
  throw new Error('HOME is not set: set SYNCSAVE_STATE_DIR');
}

/**
 * Whether method and target (path and query) name a route of the contract:
 * a path under /v1/ equal to a route of the same method, without dot
 * segments, empty segments, backslashes, scheme or host, and a query limited
 * to unreserved characters, percent escapes, "=" and "&".
 */
export function isAllowed(routes: readonly Route[], method: string, target: string): boolean {
  const q = target.indexOf('?');
  const pathname = q < 0 ? target : target.slice(0, q);
  const query = q < 0 ? '' : target.slice(q + 1);
  if (!pathname.startsWith('/v1/')) return false;
  if (pathname.includes('..') || pathname.includes('//') || pathname.includes('\\')) return false;
  if (!queryPattern.test(query)) return false;
  return routes.some((r) => r.method === method && r.path === pathname);
}

/** Replaces every occurrence of token in text; an empty token changes nothing. */
export function redact(text: string, token: string): string {
  return token === '' ? text : text.split(token).join('[redacted]');
}

/** A loopback address read from localapi.addr: 127.x.y.z:port or [::1]:port. */
export function parseLoopbackAddr(addr: string): { host: string; port: number } | null {
  const m = /^(?:\[([0-9A-Fa-f:]+)\]|([0-9.]+)):([0-9]{1,5})$/.exec(addr);
  if (!m) return null;
  const port = Number(m[3]);
  if (port < 1 || port > 65535) return null;
  if (m[2] !== undefined) {
    return isIP(m[2]) === 4 && m[2].startsWith('127.') ? { host: m[2], port } : null;
  }
  const v6 = m[1] ?? '';
  return isIP(v6) === 6 && /^(0{0,4}:){2,7}0{0,3}1$/.test(v6) ? { host: '::1', port } : null;
}

/**
 * Whether a request comes from the page of this dev server, not from
 * another site open in the same browser (a cross-site form or fetch would
 * otherwise reach the local API with the token the proxy adds). Browsers
 * mark cross-site requests with Sec-Fetch-Site and send Origin with every
 * POST; a request without either (a test client, curl) is local.
 */
export function fromOwnPage(req: IncomingMessage): boolean {
  const site = req.headers['sec-fetch-site'];
  if (site !== undefined && site !== 'same-origin' && site !== 'none') return false;
  const origin = req.headers.origin;
  if (origin === undefined) return true;
  try {
    return new URL(origin).host === req.headers.host?.toLowerCase();
  } catch {
    return false;
  }
}

/**
 * Whether the Host header names this dev server by a loopback name and the
 * port the request came in on. A page of another site that rebinds its own
 * name to 127.0.0.1 sends that name as Host, and its Origin matches that
 * Host: only the Host itself tells it apart. The port is read from the
 * socket, which the page cannot choose.
 */
export function fromLoopbackHost(req: IncomingMessage): boolean {
  const host = req.headers.host;
  if (host === undefined) return false;
  const m = /^(\[[^\]]*\]|[^:]*)(?::([0-9]{1,5}))?$/.exec(host.toLowerCase());
  if (!m || !loopbackHosts.includes(m[1] ?? '')) return false;
  const port = m[2] === undefined ? 80 : Number(m[2]);
  return port === req.socket.localPort;
}

/** A call that got no answer within its wait; the Daemon may still run. */
class CallTimeout extends Error {}

interface Connection {
  host: string;
  port: number;
  addr: string;
  token: string;
}

interface Answer {
  status: number;
  contentType: string | undefined;
  body: Buffer;
}

function problem(res: ServerResponse, status: number, code: string): void {
  const body = JSON.stringify({ type: 'about:blank', title: code.replaceAll('_', ' '), status, code });
  res.statusCode = status;
  res.setHeader('Content-Type', 'application/problem+json');
  res.setHeader('Cache-Control', 'no-store');
  res.end(body);
}

function json(res: ServerResponse, value: DaemonState): void {
  res.statusCode = 200;
  res.setHeader('Content-Type', 'application/json');
  res.setHeader('Cache-Control', 'no-store');
  res.end(JSON.stringify(value));
}

function readBody(req: IncomingMessage): Promise<Buffer | null> {
  return new Promise((resolve, reject) => {
    const chunks: Buffer[] = [];
    let size = 0;
    req.on('data', (chunk: Buffer) => {
      size += chunk.length;
      if (size > maxBodyBytes) {
        reject(new Error('body too large'));
        req.destroy();
        return;
      }
      chunks.push(chunk);
    });
    req.on('end', () => resolve(size === 0 ? null : Buffer.concat(chunks)));
    req.on('error', reject);
  });
}

function delay(ms: number): Promise<void> {
  return new Promise((resolve) => setTimeout(resolve, ms));
}

/** The proxy itself, independent of Vite so that it can be tested alone. */
export class LocalApiProxy {
  readonly stateDir: string;
  private readonly daemonBin: string;
  private readonly routes: readonly Route[];
  private readonly startTimeoutMs: number;
  private readonly callTimeoutMs: number;
  private readonly spawn: SpawnFn;
  private readonly env: NodeJS.ProcessEnv;
  private child: ChildProcess | undefined;
  private starting: Promise<DaemonState> | undefined;

  constructor(options: ProxyOptions = {}) {
    this.env = options.env ?? process.env;
    this.stateDir = options.stateDir ?? defaultStateDir(this.env);
    this.daemonBin = options.daemonBin ?? this.env.SYNCSAVE_DAEMON_BIN ?? '';
    this.routes = options.routes ?? (contractRoutes as Route[]);
    this.startTimeoutMs = options.startTimeoutMs ?? 10_000;
    this.callTimeoutMs = options.callTimeoutMs ?? defaultCallTimeoutMs;
    this.spawn = options.spawn ?? nodeSpawn;
  }

  /** Handles /localapi/*, /native/daemon* and /native/pick-folder; calls next for anything else. */
  handle = (req: IncomingMessage, res: ServerResponse, next: () => void): void => {
    const url = req.url ?? '';
    const ours =
      url.startsWith('/localapi/') || url === '/native/daemon' || url === '/native/daemon/restart' || url === '/native/pick-folder';
    // This middleware runs before Vite's own server.allowedHosts: the Host
    // first, then the Origin (the token is added to whatever passes).
    if (ours && !fromLoopbackHost(req)) {
      req.resume();
      problem(res, 403, 'forbidden_host');
      return;
    }
    if (ours && !fromOwnPage(req)) {
      req.resume();
      problem(res, 403, 'forbidden_origin');
      return;
    }
    if (url.startsWith('/localapi/')) {
      void this.relay(req, res, url.slice('/localapi'.length));
      return;
    }
    if (url === '/native/daemon') {
      void this.state(req, res);
      return;
    }
    if (url === '/native/daemon/restart') {
      void this.restart(req, res);
      return;
    }
    if (url === '/native/pick-folder') {
      this.pickFolder(req, res);
      return;
    }
    next();
  };

  /** Stops the Daemon this proxy started, if any. */
  close(): void {
    const child = this.child;
    this.child = undefined;
    if (child && child.exitCode === null && child.signalCode === null) child.kill();
  }

  private launchedByApp(): boolean {
    const child = this.child;
    return child !== undefined && child.exitCode === null && child.signalCode === null;
  }

  private async connection(): Promise<Connection | null> {
    try {
      const [addrText, tokenText] = await Promise.all([
        readFile(path.join(this.stateDir, addrFile), 'utf8'),
        readFile(path.join(this.stateDir, tokenFile), 'utf8'),
      ]);
      const addr = addrText.trim();
      const token = tokenText.trim();
      const where = parseLoopbackAddr(addr);
      if (!where || !tokenPattern.test(token)) return null;
      return { ...where, addr, token };
    } catch {
      return null;
    }
  }

  private send(conn: Connection, method: string, target: string, body: Buffer | null, timeoutMs: number): Promise<Answer> {
    return new Promise((resolve, reject) => {
      const headers: Record<string, string | number> = {
        Authorization: `Bearer ${conn.token}`,
        Host: conn.addr,
        Accept: 'application/json',
        'Content-Length': body?.length ?? 0,
      };
      if (body) headers['Content-Type'] = 'application/json';
      const req = httpRequest({ host: conn.host, port: conn.port, method, path: target, headers, timeout: timeoutMs }, (res) => {
        const chunks: Buffer[] = [];
        res.on('data', (chunk: Buffer) => chunks.push(chunk));
        res.on('end', () =>
          resolve({ status: res.statusCode ?? 502, contentType: res.headers['content-type'], body: Buffer.concat(chunks) }),
        );
        res.on('error', () => reject(new Error('local API answer interrupted')));
      });
      // Errors never carry the request headers, hence never the token.
      let timedOut = false;
      req.on('timeout', () => {
        timedOut = true;
        req.destroy();
      });
      req.on('error', () => reject(timedOut ? new CallTimeout('local API timeout') : new Error('local API unreachable')));
      req.on('close', () => {
        if (timedOut) reject(new CallTimeout('local API timeout'));
      });
      req.end(body ?? undefined);
    });
  }

  /** OPTIONS /v1/status answers 405 when the Daemon runs and the token is right. */
  async probe(): Promise<boolean> {
    const conn = await this.connection();
    if (!conn) return false;
    try {
      const answer = await this.send(conn, 'OPTIONS', '/v1/status', null, probeTimeoutMs);
      return answer.status === 405;
    } catch {
      return false;
    }
  }

  private async relay(req: IncomingMessage, res: ServerResponse, target: string): Promise<void> {
    const method = req.method ?? 'GET';
    if (!isAllowed(this.routes, method, target)) {
      req.resume();
      problem(res, 404, 'route_not_allowed');
      return;
    }
    let body: Buffer | null;
    try {
      body = await readBody(req);
    } catch {
      problem(res, 413, 'request_too_large');
      return;
    }
    const conn = await this.connection();
    if (!conn) {
      problem(res, 503, 'daemon_unreachable');
      return;
    }
    let answer: Answer;
    try {
      answer = await this.send(conn, method, target, body, this.callTimeoutMs);
    } catch (err) {
      // A call that outlasts its wait (a sync of over 10 min) is not a
      // stopped Daemon when the Daemon still answers the probe.
      if (err instanceof CallTimeout && (await this.probe())) {
        problem(res, 504, 'daemon_timeout');
        return;
      }
      problem(res, 503, 'daemon_unreachable');
      return;
    }
    res.statusCode = answer.status;
    if (answer.contentType) res.setHeader('Content-Type', answer.contentType);
    res.setHeader('Cache-Control', 'no-store');
    res.end(redact(answer.body.toString('utf8'), conn.token));
  }

  /**
   * POST /native/pick-folder plays the native folder picker of the shell
   * (story 4.5): the folder SYNCSAVE_E2E_PICK_FOLDER names, for the
   * end-to-end tests, else null as a cancelled picker.
   */
  private pickFolder(req: IncomingMessage, res: ServerResponse): void {
    req.resume();
    if (req.method !== 'POST') {
      problem(res, 405, 'method_not_allowed');
      return;
    }
    const folder = this.env.SYNCSAVE_E2E_PICK_FOLDER;
    res.statusCode = 200;
    res.setHeader('Content-Type', 'application/json');
    res.setHeader('Cache-Control', 'no-store');
    res.end(JSON.stringify({ path: folder ? folder : null }));
  }

  private async state(req: IncomingMessage, res: ServerResponse): Promise<void> {
    req.resume();
    if (req.method !== 'GET') {
      problem(res, 405, 'method_not_allowed');
      return;
    }
    const alive = await this.probe();
    json(res, { state: alive ? 'connected' : 'unreachable', launched_by_app: alive && this.launchedByApp() });
  }

  private async restart(req: IncomingMessage, res: ServerResponse): Promise<void> {
    req.resume();
    if (req.method !== 'POST') {
      problem(res, 405, 'method_not_allowed');
      return;
    }
    this.starting ??= this.start().finally(() => {
      this.starting = undefined;
    });
    json(res, await this.starting);
  }

  /** Starts the Daemon unless one answers, then waits for it to answer. */
  async start(): Promise<DaemonState> {
    if (await this.probe()) return { state: 'connected', launched_by_app: this.launchedByApp() };
    if (this.daemonBin === '') return { state: 'unreachable', launched_by_app: false };
    if (!this.launchedByApp()) {
      let log: number | undefined;
      try {
        mkdirSync(this.stateDir, { recursive: true });
        log = openSync(path.join(this.stateDir, 'daemon.log'), 'w');
        const child = this.spawn(this.daemonBin, ['daemon'], {
          env: { ...this.env, SYNCSAVE_STATE_DIR: this.stateDir },
          stdio: ['ignore', log, log],
          windowsHide: true,
        });
        // A failed launch (a missing executable) leaves no child behind, so
        // that the next restart launches again.
        child.on('error', () => {
          if (this.child === child) this.child = undefined;
        });
        this.child = child;
      } catch {
        return { state: 'unreachable', launched_by_app: false };
      } finally {
        if (log !== undefined) closeSync(log);
      }
    }
    // A child that exits early may have met another Daemon holding the lock:
    // keep probing until the deadline.
    const deadline = performance.now() + this.startTimeoutMs;
    while (performance.now() < deadline) {
      if (await this.probe()) return { state: 'connected', launched_by_app: this.launchedByApp() };
      await delay(200);
    }
    return { state: 'unreachable', launched_by_app: false };
  }
}

/** The Vite plugin of the browser mode (dev server only). */
export function localApiProxy(options: ProxyOptions = {}): Plugin {
  return {
    name: 'syncsave-localapi-proxy',
    apply: 'serve',
    configureServer(server: ViteDevServer) {
      const proxy = new LocalApiProxy(options);
      server.middlewares.use(proxy.handle);
      const stop = () => proxy.close();
      server.httpServer?.once('close', stop);
      process.once('exit', stop);
      const close = server.close.bind(server);
      server.close = async () => {
        stop();
        process.off('exit', stop);
        await close();
      };
    },
  };
}
