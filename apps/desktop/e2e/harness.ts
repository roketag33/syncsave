// Harness of the end-to-end tests (CI only): a real Service behind a test
// gateway, a real Daemon on a synthetic save, and the interface served by
// Vite with the dev proxy of the browser mode.
//
// Prerequisites, from the environment: SYNCSAVE_DAEMON_BIN and
// SYNCSAVE_SERVER_BIN (binaries built by the CI), SYNCSAVE_E2E_DATABASE_URL
// (a disposable Postgres). Every value here is synthetic.

import { spawn, type ChildProcess } from 'node:child_process';
import { existsSync, mkdirSync, mkdtempSync, openSync, readFileSync, rmSync, writeFileSync, closeSync } from 'node:fs';
import { createServer as createHttpServer, request as httpRequest, type Server } from 'node:http';
import { createServer as createNetServer, type AddressInfo } from 'node:net';
import { tmpdir } from 'node:os';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { createServer as createViteServer, type ViteDevServer } from 'vite';

const appDir = fileURLToPath(new URL('..', import.meta.url));
const repoRoot = path.resolve(appDir, '..', '..');

/** Synthetic profile and title of the save (Eden layout). */
export const profileId = '0123456789ABCDEF0123456789ABCDEF';
export const titleId = '0100000000010000';

export interface Prerequisites {
  daemonBin: string;
  serverBin: string;
  databaseUrl: string;
}

/** The binaries and database of the run, or the names of those missing. */
export function prerequisites(): Prerequisites | { missing: string[] } {
  const daemonBin = process.env.SYNCSAVE_DAEMON_BIN ?? '';
  const serverBin = process.env.SYNCSAVE_SERVER_BIN ?? '';
  const databaseUrl = process.env.SYNCSAVE_E2E_DATABASE_URL ?? '';
  const missing = [
    ...(daemonBin ? [] : ['SYNCSAVE_DAEMON_BIN']),
    ...(serverBin ? [] : ['SYNCSAVE_SERVER_BIN']),
    ...(databaseUrl ? [] : ['SYNCSAVE_E2E_DATABASE_URL']),
  ];
  return missing.length > 0 ? { missing } : { daemonBin, serverBin, databaseUrl };
}

/** The French messages of the interface, read from the catalogue. */
export function frenchMessages(): Record<string, string> {
  const read = (file: string) =>
    JSON.parse(readFileSync(path.join(repoRoot, 'i18n', 'fr', file), 'utf8')) as Record<string, string>;
  return { ...read('common.json'), ...read('desktop.json') };
}

function sleep(ms: number): Promise<void> {
  return new Promise((resolve) => setTimeout(resolve, ms));
}

async function freePort(): Promise<number> {
  const server = createNetServer();
  await new Promise<void>((resolve) => server.listen(0, '127.0.0.1', resolve));
  const { port } = server.address() as AddressInfo;
  await new Promise<void>((resolve) => server.close(() => resolve()));
  return port;
}

async function waitFor(what: string, check: () => Promise<boolean> | boolean, timeoutMs = 30_000): Promise<void> {
  const deadline = performance.now() + timeoutMs;
  while (performance.now() < deadline) {
    if (await check()) return;
    await sleep(200);
  }
  throw new Error(`timed out waiting for ${what}`);
}

function httpStatus(url: string): Promise<number> {
  return new Promise((resolve) => {
    const req = httpRequest(url, { timeout: 2_000 }, (res) => {
      res.resume();
      resolve(res.statusCode ?? 0);
    });
    req.on('timeout', () => req.destroy());
    req.on('error', () => resolve(0));
    req.end();
  });
}

/** Runs a command to its end and returns its standard output. */
function run(bin: string, args: string[], env: NodeJS.ProcessEnv, input?: string): Promise<string> {
  return new Promise((resolve, reject) => {
    const child = spawn(bin, args, { env, stdio: ['pipe', 'pipe', 'pipe'] });
    let out = '';
    let err = '';
    child.stdout.on('data', (b: Buffer) => (out += b.toString('utf8')));
    child.stderr.on('data', (b: Buffer) => (err += b.toString('utf8')));
    child.on('error', reject);
    child.on('close', (code) => {
      if (code === 0) resolve(out);
      // The output names commands and synthetic paths only, never a token:
      // the device token goes through standard input.
      else reject(new Error(`${path.basename(bin)} ${args[0]} exited with ${code}: ${err}`));
    });
    child.stdin.end(input ?? '');
  });
}

function stop(child: ChildProcess | undefined): Promise<void> {
  if (!child || child.exitCode !== null || child.signalCode !== null) return Promise.resolve();
  return new Promise((resolve) => {
    const timer = setTimeout(() => child.kill('SIGKILL'), 10_000);
    child.once('exit', () => {
      clearTimeout(timer);
      resolve();
    });
    child.kill('SIGTERM');
  });
}

/**
 * The gateway in front of the Service, as Traefik on roketlab: it relays
 * every request, and answers 502 Bad Gateway in plain text when the Service
 * refuses the connection.
 */
function startGateway(port: number, upstreamPort: number): Promise<Server> {
  const server = createHttpServer((req, res) => {
    const upstream = httpRequest(
      { host: '127.0.0.1', port: upstreamPort, method: req.method, path: req.url, headers: req.headers },
      (up) => {
        res.writeHead(up.statusCode ?? 502, up.headers);
        up.pipe(res);
      },
    );
    upstream.on('error', () => {
      if (!res.headersSent) {
        res.writeHead(502, { 'Content-Type': 'text/plain; charset=utf-8' });
        res.end('Bad Gateway');
      } else {
        res.destroy();
      }
    });
    req.pipe(upstream);
  });
  return new Promise((resolve) => server.listen(port, '127.0.0.1', () => resolve(server)));
}

export class Harness {
  readonly dir: string;
  readonly stateDir: string;
  readonly saveFile: string;
  appUrl = '';
  private servicePort = 0;
  private gatewayPort = 0;
  private service: ChildProcess | undefined;
  private gateway: Server | undefined;
  private daemon: ChildProcess | undefined;
  private vite: ViteDevServer | undefined;
  private edits = 0;

  constructor(private readonly prereq: Prerequisites) {
    this.dir = mkdtempSync(path.join(tmpdir(), 'syncsave-e2e-'));
    this.stateDir = path.join(this.dir, 'state');
    this.saveFile = path.join(
      this.dir,
      'eden',
      'nand',
      'user',
      'save',
      '0000000000000000',
      profileId,
      titleId,
      'main.sav',
    );
  }

  private serviceEnv(): NodeJS.ProcessEnv {
    return {
      ...process.env,
      SYNCSAVE_DATABASE_URL: this.prereq.databaseUrl,
      SYNCSAVE_HTTP_ADDR: `127.0.0.1:${this.servicePort}`,
      SYNCSAVE_BLOB_DIR: path.join(this.dir, 'blobs'),
      // Since story 7.2, serve needs the licence signing key (a Docker
      // secret on roketlab); start() creates a synthetic one.
      SYNCSAVE_LICENCE_KEY_FILE: path.join(this.dir, 'licence.pem'),
    };
  }

  private daemonEnv(): NodeJS.ProcessEnv {
    return { ...process.env, SYNCSAVE_STATE_DIR: this.stateDir };
  }

  async start(): Promise<void> {
    this.servicePort = await freePort();
    this.gatewayPort = await freePort();
    mkdirSync(path.join(this.dir, 'blobs'), { recursive: true });
    await run(this.prereq.serverBin, ['admin', 'licence', 'keygen', '--out', path.join(this.dir, 'licence.pem')], this.serviceEnv());
    await this.startService();
    this.gateway = await startGateway(this.gatewayPort, this.servicePort);

    // A synthetic save, then the Device: link, enrolment, Daemon.
    mkdirSync(path.dirname(this.saveFile), { recursive: true });
    writeFileSync(this.saveFile, Buffer.from('synthetic save 0\n'));
    const enrolled = await run(this.prereq.serverBin, ['admin', 'enroll', '--device-name', 'E2E PC'], this.serviceEnv());
    const token = /^device_token: (\S+)$/m.exec(enrolled)?.[1];
    if (!token) throw new Error('admin enroll printed no device token');
    await run(this.prereq.daemonBin, ['link', 'eden', path.join(this.dir, 'eden')], this.daemonEnv());
    await run(
      this.prereq.daemonBin,
      ['enroll', '--server', `http://127.0.0.1:${this.gatewayPort}`, '--token-file', '-'],
      this.daemonEnv(),
      token + '\n',
    );
    await this.startDaemon();

    // The interface, with the dev proxy reading these variables.
    process.env.SYNCSAVE_STATE_DIR = this.stateDir;
    process.env.SYNCSAVE_DAEMON_BIN = this.prereq.daemonBin;
    const port = await freePort();
    this.vite = await createViteServer({
      configFile: path.join(appDir, 'vite.config.ts'),
      root: appDir,
      logLevel: 'warn',
      server: { host: '127.0.0.1', port, strictPort: true },
    });
    await this.vite.listen();
    this.appUrl = `http://127.0.0.1:${port}/`;
  }

  async startService(): Promise<void> {
    const log = openSync(path.join(this.dir, 'service.log'), 'a');
    this.service = spawn(this.prereq.serverBin, ['serve'], { env: this.serviceEnv(), stdio: ['ignore', log, log] });
    closeSync(log);
    await waitFor('the Service', async () => (await httpStatus(`http://127.0.0.1:${this.servicePort}/healthz`)) === 200);
  }

  async stopService(): Promise<void> {
    await stop(this.service);
    this.service = undefined;
  }

  async startDaemon(): Promise<void> {
    const log = openSync(path.join(this.dir, 'daemon.log'), 'a');
    this.daemon = spawn(this.prereq.daemonBin, ['daemon'], { env: this.daemonEnv(), stdio: ['ignore', log, log] });
    closeSync(log);
    await waitFor(
      'the local API',
      () => existsSync(path.join(this.stateDir, 'localapi.addr')) && existsSync(path.join(this.stateDir, 'localapi.token')),
    );
  }

  /** Stops the Daemon started by the harness; it removes its address and token files. */
  async stopDaemon(): Promise<void> {
    await stop(this.daemon);
    this.daemon = undefined;
    await waitFor('the local API files to go', () => !existsSync(path.join(this.stateDir, 'localapi.addr')));
  }

  /** Changes the content of the save, as a game would. */
  editSave(): void {
    this.edits++;
    writeFileSync(this.saveFile, Buffer.from(`synthetic save ${this.edits}\n`));
  }

  /** Logs of the Service and the Daemon, for a failed run (no token is ever logged). */
  logs(): string {
    const read = (name: string) => {
      const file = path.join(this.dir, name);
      return existsSync(file) ? readFileSync(file, 'utf8') : '';
    };
    return `--- service.log\n${read('service.log')}\n--- daemon.log\n${read('daemon.log')}\n--- state/daemon.log\n${read(path.join('state', 'daemon.log'))}`;
  }

  async close(): Promise<void> {
    // Closing Vite stops the Daemon its proxy started, if any.
    await this.vite?.close();
    await stop(this.daemon);
    await stop(this.service);
    this.gateway?.closeAllConnections();
    await new Promise<void>((resolve) => (this.gateway ? this.gateway.close(() => resolve()) : resolve()));
    // A Daemon stopped a moment ago may still be writing its state.
    rmSync(this.dir, { recursive: true, force: true, maxRetries: 10, retryDelay: 200 });
  }
}
