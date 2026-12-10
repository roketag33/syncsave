// Fakes shared by the tests: a SteamPort, a Backend and a screen that record
// what the controller does. Not bundled: only the tests import it.
import type { Backend, Outcome, ShortcutLink, SyncCounts, SyncResult } from './backend';
import type { Screen, Timers } from './controller';
import type { Lang } from './i18n';
import type { ExitSignal, LaunchSignal, SteamPort } from './steam';

export interface Deferred<T> {
  promise: Promise<T>;
  resolve(value: T): void;
  reject(reason: unknown): void;
}

export function deferred<T>(): Deferred<T> {
  let resolve!: (value: T) => void;
  let reject!: (reason: unknown) => void;
  const promise = new Promise<T>((res, rej) => {
    resolve = res;
    reject = rej;
  });
  return { promise, resolve, reject };
}

export class FakeSteam implements SteamPort {
  readonly calls: string[] = [];
  delay: boolean;
  lang: Lang;
  echoRun = true;
  names = new Map<string, string>();
  private launchCb?: (signal: LaunchSignal) => void;
  private exitCb?: (signal: ExitSignal) => void;
  private terminateCb?: (gameId: string) => void;
  private resumeCb?: () => void;

  constructor(delay = true, lang: Lang = 'en') {
    this.delay = delay;
    this.lang = lang;
  }

  onLaunch(cb: (signal: LaunchSignal) => void) {
    this.launchCb = cb;
    return () => (this.launchCb = undefined);
  }
  canDelay() {
    return this.delay;
  }
  cancel(actionId: number) {
    this.calls.push(`cancel:${actionId}`);
  }
  run(gameId: string) {
    this.calls.push(`run:${gameId}`);
    // Steam signals the launch again for our own run().
    if (this.echoRun) this.launchCb?.({ actionId: 1000, gameId });
  }
  onExit(cb: (signal: ExitSignal) => void) {
    this.exitCb = cb;
    return () => (this.exitCb = undefined);
  }
  onTerminate(cb: (gameId: string) => void) {
    this.terminateCb = cb;
    return () => (this.terminateCb = undefined);
  }
  onResume(cb: () => void) {
    this.resumeCb = cb;
    return () => (this.resumeCb = undefined);
  }
  gameName(gameId: string) {
    return this.names.get(gameId);
  }
  async language() {
    return this.lang;
  }

  launch(gameId: string, actionId = 1) {
    this.launchCb?.({ actionId, gameId });
  }
  exit(appId: number) {
    this.exitCb?.({ appId });
  }
  terminate(gameId: string) {
    this.terminateCb?.(gameId);
  }
  resume() {
    this.resumeCb?.();
  }
  subscribed() {
    return [this.launchCb, this.exitCb, this.terminateCb, this.resumeCb].filter(Boolean).length;
  }
}

type Answer<T> = Outcome<T> | Promise<Outcome<T>> | (() => Outcome<T> | Promise<Outcome<T>>);

function answer<T>(a: Answer<T>): Promise<Outcome<T>> {
  return Promise.resolve(typeof a === 'function' ? a() : a);
}

export class FakeBackend implements Backend {
  readonly calls: string[] = [];
  link: (gameId: string) => Answer<ShortcutLink> = (gameId) => ({ ok: true, result: linked(gameId, 'dolphin') });
  prepareAnswer: (adapter: string) => Answer<SyncResult> = () => ok([]);
  finishAnswer: (adapter: string) => Answer<SyncResult> = () => ok([]);
  syncAnswer: () => Answer<SyncCounts> = () => ({ ok: true, result: { sent: 0, failed: 0, pending: 0 } });

  linkShortcut(gameId: string) {
    this.calls.push(`link:${gameId}`);
    return answer(this.link(gameId));
  }
  /** The timeouts prepare received, in seconds. */
  readonly prepareTimeouts: number[] = [];
  prepare(adapter: string, timeoutS: number) {
    this.prepareTimeouts.push(timeoutS);
    this.calls.push(`prepare:${adapter}`);
    return answer(this.prepareAnswer(adapter));
  }
  finish(adapter: string) {
    this.calls.push(`finish:${adapter}`);
    return answer(this.finishAnswer(adapter));
  }
  sync() {
    this.calls.push('sync');
    return answer(this.syncAnswer());
  }
}

export function linked(gameId: string, name: string): ShortcutLink {
  return { game_id: gameId, linked: true, adapter: name, adapters: [name], name };
}

export function notLinked(gameId: string): ShortcutLink {
  return { game_id: gameId, linked: false, adapter: '', adapters: [], name: '' };
}

export function ok(items: Array<{ state: string; cause?: string }>): Outcome<SyncResult> {
  return { ok: true, result: { items: items.map((i) => ({ adapter: 'dolphin', ...i })) } };
}

export class FakeScreen implements Screen {
  readonly toasts: string[] = [];
  readonly modals: string[] = [];
  open = 0;
  showModal(text: string) {
    this.modals.push(text);
    this.open++;
    return () => {
      this.open--;
    };
  }
  toast(text: string) {
    this.toasts.push(text);
  }
}

/** Timers on the (faked) globals, read at call time. */
export const globalTimers: Timers = {
  setTimeout: (fn, ms) => setTimeout(fn, ms),
  clearTimeout: (handle) => clearTimeout(handle as ReturnType<typeof setTimeout>),
  now: () => Date.now(),
};
