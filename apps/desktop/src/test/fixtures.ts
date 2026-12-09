// Synthetic statuses of the local API and an in-memory transport, for the
// unit and component tests. No real save, device or token.
import type { StateCode, StatusBinding, StatusResult, StatusSave } from '../api/client';
import type { GameInfo } from '../model/games';
import type { CallOptions, HttpMethod } from '../api/generated/operations';
import { DaemonUnreachableError, routePath, type DaemonStatus, type Transport, type TrayAction, type TrayModel } from '../api/transport';

export const titleA = '0100000000010000';
export const titleB = '0100000000020000';
export const titleC = '0100000000030000';
export const profileA = '0123456789ABCDEF0123456789ABCDEF';
export const profileB = 'FEDCBA9876543210FEDCBA9876543210';
export const versionA = 'sha256:' + 'a'.repeat(64);
export const versionB = 'sha256:' + 'b'.repeat(64);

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

export function save(titleId: string, bindings: StatusBinding[], extra: Partial<StatusSave> = {}): StatusSave {
  return {
    key: { system: 'switch', title_id: titleId, format_family: 'switch-save-fs', slot: 'account' },
    bindings,
    ...extra,
  };
}

export function keylessSave(bindings: StatusBinding[]): StatusSave {
  return { bindings };
}

export function statusOf(saves: StatusSave[], extra: Partial<StatusResult> = {}): StatusResult {
  return { saves, queue_length: 0, upload_delays: [], sessions: null, ...extra };
}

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
  onConfirm: (body: unknown) => Promise<unknown> = async (body) => body;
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
      case 'GET /v1/games':
        return { games: structuredClone(this.games) } as T;
      case 'POST /v1/sync':
        return (await this.onSync()) as T;
      case 'POST /v1/confirmations':
        return (await this.onConfirm(options.body)) as T;
      default:
        throw new Error(`unexpected call ${method} ${path}`);
    }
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
}
