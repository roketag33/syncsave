// Pairing with the controller (ECR-31, INV-20): without an account, only two
// ways (E05-REQ-43), the focus on "I already use it elsewhere"; joining shows
// the code the Daemon gives (E05-REQ-44), asks every second whether it was
// approved and shows a new code as soon as the Daemon replaces it; starting
// creates the account without any input (E05-REQ-45). A linked Deck enters
// the code of another device with the Steam keyboard (E05-REQ-46). No
// password anywhere.
import type { Backend, JoinStatus } from '../backend';
import { guarded, unreachable } from '../backend';
import type { Translate } from '../i18n';
import type { Timers } from '../timers';
import { errorKey } from './errors';

/** How often a code waiting for its approval is checked (as the desktop). */
export const joinPollMs = 1_000;

export type PairingStep = 'choices' | 'joining' | 'starting' | 'linked';
export type Choice = 'join' | 'start';

export interface PairingState {
  step: PairingStep;
  /** The choice with the focus on the two choices. */
  focus: Choice;
  /** The code to show while joining, XXXX-XXXX. */
  code?: string;
  /** When the code expires, on the monotonic clock. */
  expiresAt?: number;
  /** The address where the code is entered, without its scheme. */
  pairUrl?: string;
  /** The message key of the last failure (INV-9). */
  errorKey?: string;
}

/** The page of the Service where a code is entered: <server_url>/pair, shown without its scheme. */
export function pairUrlOf(serverUrl: string | undefined): string | undefined {
  if (typeof serverUrl !== 'string' || serverUrl.trim() === '') return undefined;
  return `${serverUrl.trim().replace(/\/+$/, '')}/pair`.replace(/^https?:\/\//, '');
}

/** m:ss of what is left, rounded up to the second. */
export function formatCountdown(ms: number): string {
  const s = Math.ceil(Math.max(0, ms) / 1000);
  return `${Math.floor(s / 60)}:${String(s % 60).padStart(2, '0')}`;
}

export class PairingFlow {
  private readonly backend: Backend;
  private readonly timers: Timers;
  private readonly onChange: () => void;
  private readonly onLinked: () => void;
  private poll: unknown = undefined;
  private polling = false;
  private disposed = false;
  /** The panel is closed: no poll, but an answer in flight still lands. */
  private paused = false;
  /** Bumped by each new join or cancel: a late answer of an older one is dropped. */
  private generation = 0;
  state: PairingState = { step: 'choices', focus: 'join' };

  constructor(backend: Backend, timers: Timers, onChange: () => void = () => {}, onLinked: () => void = () => {}) {
    this.backend = backend;
    this.timers = timers;
    this.onChange = onChange;
    this.onLinked = onLinked;
  }

  setFocus(focus: Choice): void {
    this.set({ ...this.state, focus });
  }

  /** "I already use it on another device": asks the Daemon for a code. */
  async join(): Promise<void> {
    if (this.state.step !== 'choices') return;
    const gen = ++this.generation;
    this.set({ step: 'joining', focus: 'join' });
    const answer = await guarded<JoinStatus>(() => this.backend.startJoin());
    if (gen !== this.generation || this.disposed) return;
    if (!answer.ok) {
      this.fail('join', answer.code);
      return;
    }
    this.apply(answer.result, gen);
  }

  /** "Start on this device": the Daemon creates the account, nothing typed. */
  async start(): Promise<void> {
    if (this.state.step !== 'choices') return;
    const gen = ++this.generation;
    this.set({ step: 'starting', focus: 'start' });
    const answer = await guarded(() => this.backend.createAccount());
    if (gen !== this.generation || this.disposed) return;
    if (!answer.ok) {
      this.fail('start', answer.code);
      return;
    }
    this.linked();
  }

  /**
   * The panel opened on a Deck not linked: a join started before the menu
   * closed shows its code again and its polling goes on; one approved
   * meanwhile links the Deck. Nothing else changes the two choices.
   */
  async resume(): Promise<void> {
    if (this.state.step !== 'choices') return;
    const gen = ++this.generation;
    const answer = await guarded<JoinStatus>(() => this.backend.joinStatus());
    if (gen !== this.generation || this.disposed || this.state.step !== 'choices') return;
    const state = answer.ok ? answer.result?.state : undefined;
    if (state === 'waiting' || state === 'linked') this.apply(answer.ok ? answer.result : undefined, gen);
  }

  /** B while the code shows: the Daemon forgets the pairing, back to the two choices. */
  back(): boolean {
    if (this.state.step !== 'joining') return false;
    this.generation++;
    this.stopPolling();
    void guarded(() => this.backend.cancelJoin());
    this.set({ step: 'choices', focus: 'join' });
    return true;
  }

  /** What is left of the code, m:ss. */
  countdown(): string | undefined {
    if (this.state.expiresAt === undefined) return undefined;
    return formatCountdown(this.state.expiresAt - this.timers.now());
  }

  dispose(): void {
    this.disposed = true;
    this.generation++;
    this.stopPolling();
  }

  /**
   * Followup review (2026-12-11): the panel closed. The poll stops, but a
   * join or a start in flight is not forgotten: its answer still sets the
   * step, so that the panel opened again shows its code or its outcome
   * instead of the two choices (a second account request would be refused
   * with already_linked, a false message).
   */
  pause(): void {
    this.paused = true;
    this.stopPolling();
  }

  /** The panel opened again: a code still waiting is checked again. */
  unpause(): void {
    if (this.disposed) return;
    this.paused = false;
    if (this.state.step === 'joining' && this.state.code) this.schedule(this.generation);
  }

  /** The Deck is linked: the pairing in progress, if any, is over. */
  reset(): void {
    if (this.state.step === 'choices' && this.state.errorKey === undefined) return;
    this.generation++;
    this.stopPolling();
    this.set({ step: 'choices', focus: 'join' });
  }

  private apply(status: JoinStatus | null | undefined, gen: number): void {
    const state = status?.state;
    if (state === 'linked') {
      this.linked();
      return;
    }
    if (state !== 'waiting' || typeof status?.pairing_code !== 'string' || status.pairing_code === '') {
      // No pairing any more (none): back to the two choices.
      this.stopPolling();
      this.set({ step: 'choices', focus: 'join' });
      return;
    }
    const left = typeof status.expires_in_ms === 'number' && status.expires_in_ms > 0 ? status.expires_in_ms : 0;
    this.set({
      step: 'joining',
      focus: 'join',
      code: status.pairing_code,
      expiresAt: this.timers.now() + left,
      pairUrl: pairUrlOf(status.server_url) ?? this.state.pairUrl,
    });
    this.schedule(gen);
  }

  private schedule(gen: number): void {
    if (this.poll !== undefined || this.polling || this.paused || this.disposed) return;
    this.poll = this.timers.setTimeout(() => {
      this.poll = undefined;
      void this.check(gen);
    }, joinPollMs);
  }

  private async check(gen: number): Promise<void> {
    if (gen !== this.generation || this.disposed) return;
    this.polling = true;
    const answer = await guarded<JoinStatus>(() => this.backend.joinStatus());
    this.polling = false;
    if (gen !== this.generation || this.disposed) return;
    if (answer.ok) {
      this.apply(answer.result, gen);
      return;
    }
    // The Service or the Daemon did not answer: the wait goes on.
    if (answer.code === unreachable || answer.code === 'service_unreachable') {
      this.schedule(gen);
      return;
    }
    this.stopPolling();
    this.fail('join', answer.code);
  }

  private linked(): void {
    this.stopPolling();
    this.set({ step: 'linked', focus: this.state.focus });
    try {
      this.onLinked();
    } catch {
      // The panel reloads on its own next time.
    }
  }

  private fail(focus: Choice, code: string): void {
    // Followup review (2026-12-11): the Daemon says this Deck is linked
    // already (an answer lost earlier, a request sent twice): the pairing
    // reached its end, never a failure message.
    if (code === 'already_linked') {
      this.linked();
      return;
    }
    this.set({ step: 'choices', focus, errorKey: errorKey(code, 'decky.error.pairing_failed') });
  }

  private stopPolling(): void {
    if (this.poll !== undefined) {
      this.timers.clearTimeout(this.poll);
      this.poll = undefined;
    }
  }

  private set(state: PairingState): void {
    this.state = state;
    try {
      this.onChange();
    } catch {
      // A screen error never breaks the pairing.
    }
  }
}

export type PairOutcome = { ok: true; deviceName: string } | { ok: false; errorKey: string };

/** A linked Deck approves the code of another device, sent as typed (E05-REQ-46). */
export async function pairDevice(backend: Backend, code: string, t: Translate): Promise<PairOutcome> {
  if (code.trim() === '') return { ok: false, errorKey: 'decky.error.pairing_code_invalid' };
  const answer = await guarded<{ device_name?: string }>(() => backend.pair(code));
  if (!answer.ok) return { ok: false, errorKey: errorKey(answer.code, 'decky.error.pairing_failed') };
  const name = typeof answer.result?.device_name === 'string' && answer.result.device_name.trim() !== '' ? answer.result.device_name : t('decky.card.other_device');
  return { ok: true, deviceName: name };
}
