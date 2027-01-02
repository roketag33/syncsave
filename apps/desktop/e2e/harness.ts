// Harness of the end-to-end tests (CI only): a real Service behind a test
// gateway, a real Daemon on a synthetic save, and the interface served by
// Vite with the dev proxy of the browser mode.
//
// Prerequisites, from the environment: SYNCSAVE_DAEMON_BIN and
// SYNCSAVE_SERVER_BIN (binaries built by the CI), SYNCSAVE_E2E_DATABASE_URL
// (a disposable Postgres). Every value here is synthetic.

import { spawn, type ChildProcess } from 'node:child_process';
import { chmodSync, copyFileSync, existsSync, mkdirSync, mkdtempSync, openSync, readFileSync, rmSync, writeFileSync, closeSync } from 'node:fs';
import { createServer as createHttpServer, request as httpRequest, type Server } from 'node:http';
import { createServer as createNetServer, type AddressInfo } from 'node:net';
import { tmpdir } from 'node:os';
import path from 'node:path';
import { fileURLToPath } from 'node:url';
import { expect, type Page } from '@playwright/test';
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

/** The French messages of the interface, read from the catalogue, with the conflict.* messages it shares with the page. */
export function frenchMessages(): Record<string, string> {
  const read = (file: string) =>
    JSON.parse(readFileSync(path.join(repoRoot, 'i18n', 'fr', file), 'utf8')) as Record<string, string>;
  const shared = Object.fromEntries(Object.entries(read('landing.json')).filter(([key]) => key.startsWith('conflict.')));
  return { ...read('common.json'), ...shared, ...read('desktop.json') };
}

/** The French messages of the setup (story 4.5): those of the interface and the keys it shares with console.json, account.json and catalog.json. */
export function frenchSetupMessages(): Record<string, string> {
  const read = (file: string) =>
    JSON.parse(readFileSync(path.join(repoRoot, 'i18n', 'fr', file), 'utf8')) as Record<string, string>;
  const keep = (m: Record<string, string>) =>
    Object.fromEntries(
      Object.entries(m).filter(
        ([key]) =>
          ['account.start', 'account.join', 'account.no_password', 'licence.key_invalid', 'account.key_action'].includes(key) ||
          key.startsWith('catalog.'),
      ),
    );
  return { ...frenchMessages(), ...keep(read('console.json')), ...keep(read('account.json')), ...keep(read('catalog.json')) };
}

/** "Who's playing?", the first screen: the last player has the focus, Enter is enough. */
export async function enterAsLastPlayer(page: Page): Promise<void> {
  await expect(page.getByTestId('who')).toBeVisible();
  await expect(page.locator('[data-testid=player][aria-current=true]')).toBeFocused();
  await page.keyboard.press('Enter');
  await expect(page.getByTestId('change-player')).toBeVisible();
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
function startGateway(port: number, upstreamPort: number, seen: (path: string) => void = () => undefined): Promise<Server> {
  const server = createHttpServer((req, res) => {
    seen(new URL(req.url ?? '/', 'http://gateway.invalid').pathname);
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

/** The save file of the synthetic game in an Eden folder. */
function edenSaveFile(edenDir: string): string {
  return path.join(edenDir, 'nand', 'user', 'save', '0000000000000000', profileId, titleId, 'main.sav');
}

export interface HarnessOptions {
  /**
   * Story 4.5: the Daemon starts without an account and knows the Service
   * by SYNCSAVE_SERVER_URL; the synthetic Eden folder is where the Daemon
   * looks by itself (XDG_DATA_HOME, APPDATA), nothing is linked by hand.
   */
  fresh?: boolean;
}

export class Harness {
  readonly dir: string;
  readonly stateDir: string;
  readonly saveFile: string;
  /** The second Device of the player (addDevice): its state and its Eden folder. */
  readonly deviceStateDir: string;
  readonly deviceEdenDir: string;
  readonly deviceSaveFile: string;
  appUrl = '';
  /** Requests the gateway relayed to the telemetry relay of the Service (story 4.5, INV-19). */
  telemetryRequests = 0;
  private servicePort = 0;
  private gatewayPort = 0;
  private service: ChildProcess | undefined;
  private gateway: Server | undefined;
  private daemon: ChildProcess | undefined;
  private vite: ViteDevServer | undefined;
  private edits = 0;
  private deviceEdits = 0;
  /** The player of the first Device, printed by admin enroll. */
  private playerId = '';

  constructor(
    private readonly prereq: Prerequisites,
    private readonly options: HarnessOptions = {},
  ) {
    this.dir = mkdtempSync(path.join(tmpdir(), 'syncsave-e2e-'));
    this.stateDir = path.join(this.dir, 'state');
    this.saveFile = edenSaveFile(options.fresh ? path.join(this.dir, 'data', 'eden') : path.join(this.dir, 'eden'));
    this.deviceStateDir = path.join(this.dir, 'deck', 'state');
    this.deviceEdenDir = path.join(this.dir, 'deck', 'eden');
    this.deviceSaveFile = edenSaveFile(this.deviceEdenDir);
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

  /** The device of a fresh Daemon: the Service by default and its own data folders. */
  private freshEnv(root: string): NodeJS.ProcessEnv {
    const home = path.join(root, 'home');
    const data = path.join(root, 'data');
    mkdirSync(home, { recursive: true });
    mkdirSync(data, { recursive: true });
    return {
      SYNCSAVE_SERVER_URL: `http://127.0.0.1:${this.gatewayPort}`,
      HOME: home,
      USERPROFILE: home,
      XDG_DATA_HOME: data,
      APPDATA: data,
    };
  }

  private daemonEnv(): NodeJS.ProcessEnv {
    const fresh = this.options.fresh ? this.freshEnv(this.dir) : {};
    // What the Daemon starts inherits it: the fake emulator, which is Node.
    return { ...process.env, ...fresh, SYNCSAVE_STATE_DIR: this.stateDir, NODE_OPTIONS: `--require "${this.emulatorScript()}"` };
  }

  /** What the fake emulator does, and no other Node: a line in emulatorStarts, then 8 seconds of game. */
  private emulatorScript(): string {
    const script = path.join(this.dir, 'fake-emulator.cjs');
    if (!existsSync(script)) {
      const starts = JSON.stringify(this.emulatorStarts);
      writeFileSync(
        script,
        `if (/^eden(\\.exe)?$/.test(require('node:path').basename(process.execPath))) {
  require('node:fs').appendFileSync(${starts}, 'started\\n');
  setTimeout(() => process.exit(0), 8000);
}
`,
      );
    }
    return script.replaceAll('\\', '/');
  }

  private deviceEnv(): NodeJS.ProcessEnv {
    const fresh = this.options.fresh ? this.freshEnv(path.join(this.dir, 'deck')) : {};
    return { ...process.env, ...fresh, SYNCSAVE_STATE_DIR: this.deviceStateDir };
  }

  async start(): Promise<void> {
    this.servicePort = await freePort();
    this.gatewayPort = await freePort();
    mkdirSync(path.join(this.dir, 'blobs'), { recursive: true });
    await run(this.prereq.serverBin, ['admin', 'licence', 'keygen', '--out', path.join(this.dir, 'licence.pem')], this.serviceEnv());
    await this.startService();
    this.gateway = await startGateway(this.gatewayPort, this.servicePort, (pathname) => {
      if (pathname === '/v1/telemetry') this.telemetryRequests++;
    });

    // A synthetic save, then the Device: link, enrolment, Daemon.
    mkdirSync(path.dirname(this.saveFile), { recursive: true });
    writeFileSync(this.saveFile, Buffer.from('synthetic save 0\n'));
    if (this.options.fresh) {
      // Story 4.5: no account, nothing linked; the setup does the rest.
      await this.startDaemon();
      await this.startVite();
      return;
    }
    const enrolled = await run(this.prereq.serverBin, ['admin', 'enroll', '--device-name', 'E2E PC'], this.serviceEnv());
    const token = /^device_token: (\S+)$/m.exec(enrolled)?.[1];
    if (!token) throw new Error('admin enroll printed no device token');
    this.playerId = /^player_id: (\S+)$/m.exec(enrolled)?.[1] ?? '';
    await run(this.prereq.daemonBin, ['link', 'eden', path.join(this.dir, 'eden')], this.daemonEnv());
    await run(
      this.prereq.daemonBin,
      ['enroll', '--server', `http://127.0.0.1:${this.gatewayPort}`, '--token-file', '-'],
      this.daemonEnv(),
      token + '\n',
    );
    await this.startDaemon();
    await this.startVite();
  }

  /** The interface, with the dev proxy reading these variables. */
  private async startVite(): Promise<void> {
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

  /**
   * Adds a second Device of the same player, without a Daemon: its own
   * state and Eden folder, the same game with the same content as the
   * current save of the first Device, linked and enrolled.
   */
  async addDevice(name: string): Promise<void> {
    if (!this.playerId) throw new Error('admin enroll printed no player id');
    const enrolled = await run(
      this.prereq.serverBin,
      ['admin', 'enroll', '--device-name', name, '--player', this.playerId],
      this.serviceEnv(),
    );
    const token = /^device_token: (\S+)$/m.exec(enrolled)?.[1];
    if (!token) throw new Error('admin enroll printed no device token');
    mkdirSync(path.dirname(this.deviceSaveFile), { recursive: true });
    writeFileSync(this.deviceSaveFile, readFileSync(this.saveFile));
    await run(this.prereq.daemonBin, ['link', 'eden', this.deviceEdenDir], this.deviceEnv());
    await run(
      this.prereq.daemonBin,
      ['enroll', '--server', `http://127.0.0.1:${this.gatewayPort}`, '--token-file', '-'],
      this.deviceEnv(),
      token + '\n',
    );
  }

  /** Changes the content of the save of the second Device. */
  editDeviceSave(): void {
    this.deviceEdits++;
    writeFileSync(this.deviceSaveFile, Buffer.from(`synthetic deck save ${this.deviceEdits}\n`));
  }

  /** Synchronises the second Device once, in the process of the command (it has no Daemon). */
  async syncDevice(): Promise<void> {
    await run(this.prereq.daemonBin, ['sync'], this.deviceEnv());
  }

  /**
   * Starts a game on the first Device through `syncsave run` (story 4.3),
   * as a launcher would: the game is Node itself, which writes the witness
   * file as soon as it starts. Resolves with the exit code of syncsave run
   * and what it printed on stderr.
   */
  runGame(witness: string): Promise<{ code: number | null; stderr: string }> {
    const game = "require('node:fs').writeFileSync(process.argv[1], 'played\\n')";
    return new Promise((resolve, reject) => {
      const child = spawn(
        this.prereq.daemonBin,
        ['run', '--state-dir', this.stateDir, '--emulator', 'eden', '--', process.execPath, '-e', game, witness],
        { env: this.daemonEnv(), stdio: ['ignore', 'ignore', 'pipe'] },
      );
      let stderr = '';
      child.stderr?.on('data', (b: Buffer) => (stderr += b.toString('utf8')));
      child.on('error', reject);
      child.on('close', (code) => resolve({ code, stderr }));
    });
  }

  /** What the fake emulator writes each time it starts. */
  get emulatorStarts(): string {
    return path.join(this.dir, 'emulator-starts');
  }

  /**
   * A fake Eden in a folder of its own: Node under the name of the emulator.
   * A script read before anything else notes that it started, then ends after
   * a while. The player runs it once: the Daemon learns where it is.
   */
  async playOnceInEmulator(): Promise<void> {
    const folder = path.join(this.dir, 'apps', 'eden');
    mkdirSync(folder, { recursive: true });
    const exe = path.join(folder, process.platform === 'win32' ? 'eden.exe' : 'eden');
    copyFileSync(process.execPath, exe);
    chmodSync(exe, 0o755);
    const child = spawn(exe, [], { env: this.daemonEnv(), stdio: 'ignore' });
    await new Promise<void>((resolve, reject) => {
      child.on('error', reject);
      child.on('close', () => resolve());
    });
  }

  private deviceDaemon: ChildProcess | undefined;

  /** Starts a Daemon on the second Device, without an account (story 4.5). */
  async startDeviceDaemon(): Promise<void> {
    mkdirSync(this.deviceStateDir, { recursive: true });
    const log = openSync(path.join(this.deviceStateDir, 'daemon.log'), 'a');
    this.deviceDaemon = spawn(this.prereq.daemonBin, ['daemon'], { env: this.deviceEnv(), stdio: ['ignore', log, log] });
    closeSync(log);
    await waitFor(
      'the local API of the second Device',
      () => existsSync(path.join(this.deviceStateDir, 'localapi.addr')) && existsSync(path.join(this.deviceStateDir, 'localapi.token')),
    );
  }

  /** One call to the local API of the second Device, as its own window would make it. */
  deviceLocalApi(method: string, route: string, body?: unknown): Promise<{ status: number; json: unknown }> {
    const addr = readFileSync(path.join(this.deviceStateDir, 'localapi.addr'), 'utf8').trim();
    const token = readFileSync(path.join(this.deviceStateDir, 'localapi.token'), 'utf8').trim();
    const [host, port] = [addr.slice(0, addr.lastIndexOf(':')).replace(/^\[|\]$/g, ''), Number(addr.slice(addr.lastIndexOf(':') + 1))];
    const raw = body === undefined ? undefined : JSON.stringify(body);
    return new Promise((resolve, reject) => {
      const req = httpRequest(
        {
          host,
          port,
          method,
          path: route,
          headers: {
            Authorization: `Bearer ${token}`,
            Host: addr,
            ...(raw === undefined ? {} : { 'Content-Type': 'application/json', 'Content-Length': Buffer.byteLength(raw) }),
          },
        },
        (res) => {
          let text = '';
          res.on('data', (b: Buffer) => (text += b.toString('utf8')));
          res.on('end', () => resolve({ status: res.statusCode ?? 0, json: text.trim() === '' ? null : JSON.parse(text) }));
        },
      );
      req.on('error', reject);
      req.end(raw);
    });
  }

  /** Logs of the Service and the Daemon, for a failed run (no token is ever logged). */
  logs(): string {
    const read = (name: string) => {
      const file = path.join(this.dir, name);
      return existsSync(file) ? readFileSync(file, 'utf8') : '';
    };
    return `--- service.log\n${read('service.log')}\n--- daemon.log\n${read('daemon.log')}\n--- state/daemon.log\n${read(path.join('state', 'daemon.log'))}\n--- deck/state/daemon.log\n${read(path.join('deck', 'state', 'daemon.log'))}`;
  }

  async close(): Promise<void> {
    // Closing Vite stops the Daemon its proxy started, if any.
    await this.vite?.close();
    await stop(this.daemon);
    await stop(this.deviceDaemon);
    await stop(this.service);
    this.gateway?.closeAllConnections();
    await new Promise<void>((resolve) => (this.gateway ? this.gateway.close(() => resolve()) : resolve()));
    // A Daemon stopped a moment ago may still be writing its state.
    rmSync(this.dir, { recursive: true, force: true, maxRetries: 10, retryDelay: 200 });
  }
}
