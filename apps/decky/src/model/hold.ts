// Hold to confirm (EXPERIENCE.md CONF-6, DESIGN.md hold-to-confirm): A held
// 800 ms confirms, releasing it earlier cancels and empties the gauge. With
// the simple press of the settings (E05-REQ-58), the first press confirms.
// A repeated key event (is_repeat) is not a new press.
import type { Timers } from '../timers';

export const holdMs = 800;

export class Hold {
  private readonly timers: Timers;
  private readonly onConfirm: () => void;
  private simple: boolean;
  private startedAt: number | null = null;
  private handle: unknown = undefined;
  private confirmed = false;

  constructor(timers: Timers, onConfirm: () => void, simple = false) {
    this.timers = timers;
    this.onConfirm = onConfirm;
    this.simple = simple;
  }

  setSimple(simple: boolean): void {
    this.simple = simple;
  }

  /** A pressed; a repeat of a held key, or a press after a confirmation not yet released, does nothing. */
  press(isRepeat = false): void {
    if (isRepeat || this.startedAt !== null || this.confirmed) return;
    if (this.simple) {
      this.confirm();
      return;
    }
    this.startedAt = this.timers.now();
    this.handle = this.timers.setTimeout(() => {
      this.handle = undefined;
      this.confirm();
    }, holdMs);
  }

  /** A released: before 800 ms nothing is chosen and the gauge empties. */
  release(): void {
    this.stopTimer();
    this.startedAt = null;
    this.confirmed = false;
  }

  /** The gauge, from 0 to 1, on the monotonic clock. */
  progress(): number {
    if (this.confirmed) return 1;
    if (this.startedAt === null) return 0;
    return Math.min(1, Math.max(0, (this.timers.now() - this.startedAt) / holdMs));
  }

  get holding(): boolean {
    return this.startedAt !== null;
  }

  /** Drops a hold in progress (the screen closed). */
  cancel(): void {
    this.release();
  }

  private confirm(): void {
    this.stopTimer();
    this.startedAt = null;
    this.confirmed = true;
    this.onConfirm();
  }

  private stopTimer(): void {
    if (this.handle !== undefined) {
      this.timers.clearTimeout(this.handle);
      this.handle = undefined;
    }
  }
}
