// The conflict modal of the Deck (ECR-33, EXPERIENCE.md "Résolution des
// conflits"): one Conflict per screen (E05-REQ-57), two cards of the same
// weight, none selected nor recommended (INV-5), six lines each
// (E05-REQ-50). Holding A 800 ms on a card keeps its Version through
// POST /v1/resolutions (E05-REQ-53, INV-7); B postpones the Conflict through
// POST /v1/postponements and goes on, the Conflict staying open (INV-18).
// There is no action on every Conflict at once.
import type { Backend, ConflictEntry, ConflictVersion, SaveKey, SyncItem } from '../backend';
import { guarded } from '../backend';
import type { Translate } from '../i18n';
import type { Timers } from '../timers';
import { errorKey } from './errors';
import { formatDate, formatDuration, formatSize } from './format';
import type { HelpItem, PadEvent } from './gamepad';
import { Hold } from './hold';

export function sameKey(a: SaveKey | undefined, b: SaveKey | undefined): boolean {
  if (!a || !b) return false;
  return (
    a.system === b.system &&
    typeof a.title_id === 'string' &&
    typeof b.title_id === 'string' &&
    a.title_id.toUpperCase() === b.title_id.toUpperCase() &&
    a.format_family === b.format_family &&
    a.slot === b.slot
  );
}

/** The Versions of this Deck first, then the others, each group in the order of the API (INV-16). */
export function orderCards<T extends ConflictVersion>(versions: readonly T[]): T[] {
  return [...versions.filter((v) => v.this_device), ...versions.filter((v) => !v.this_device)];
}

/**
 * What B postpones (INV-18), as on the desktop: the Conflict by its id when
 * this Deck knows it, else its Version of this Deck; nothing when this Deck
 * does not know it (the local API could only postpone every Conflict).
 */
export function laterRef(entry: ConflictEntry): string | null {
  if (!entry.known_here) return null;
  if (entry.conflict_id) return entry.conflict_id;
  return entry.versions.find((v) => v.this_device)?.version_id ?? null;
}

/** A Conflict not sent yet has no id at the Service: it cannot be decided yet. */
export function resolvable(entry: ConflictEntry): boolean {
  return typeof entry.conflict_id === 'string' && entry.conflict_id !== '' && Array.isArray(entry.versions) && entry.versions.length > 0;
}

/**
 * The entries of GET /v1/conflicts that the items of a prepare or a finish
 * name: by a non-empty conflict_id, else by a key equal field by field.
 */
export function matchConflicts(items: readonly SyncItem[], entries: readonly ConflictEntry[]): ConflictEntry[] {
  const conflicted = items.filter((i) => i && (i.state === 'conflict' || i.action === 'conflict'));
  return entries.filter((entry) =>
    conflicted.some((item) =>
      typeof item.conflict_id === 'string' && item.conflict_id !== ''
        ? item.conflict_id === entry.conflict_id
        : sameKey(item.key, entry.key),
    ),
  );
}

export type CardRowId = 'origin' | 'emulator' | 'session' | 'upload' | 'saved' | 'size';

/** The six lines of a card, in the order of EXPERIENCE.md. */
export const cardRows: readonly CardRowId[] = ['origin', 'emulator', 'session', 'upload', 'saved', 'size'];

export interface CardRow {
  id: CardRowId;
  text: string;
  /** conflict.clock_warning beside a date of a doubtful clock (E05-REQ-51). */
  warning?: string;
}

export interface Card {
  versionId: string;
  thisDevice: boolean;
  rows: CardRow[];
}

export interface CardContext {
  t: Translate;
  lang: string;
  /** Display names of the emulators of this Deck. */
  names: ReadonlyMap<string, string>;
}

function rowOf(id: CardRowId, v: ConflictVersion, ctx: CardContext): CardRow {
  const { t, lang } = ctx;
  switch (id) {
    case 'origin': {
      if (v.this_device) return { id, text: t('conflict.this_device') };
      const device = typeof v.device_name === 'string' && v.device_name.trim() !== '' ? v.device_name : t('decky.card.other_device');
      return { id, text: t('conflict.from_device', { device }) };
    }
    case 'emulator': {
      const adapter = typeof v.adapter === 'string' ? v.adapter : '';
      if (adapter === '') return { id, text: t('decky.card.emulator_unknown') };
      return { id, text: ctx.names.get(adapter) ?? adapter };
    }
    case 'session': {
      const duration = formatDuration(v.session_duration_ms, lang, t);
      return { id, text: duration === null ? t('decky.card.session_unknown') : t('conflict.session', { duration }) };
    }
    case 'upload': {
      const date = formatDate(v.received_at, lang);
      return { id, text: date === null ? t('decky.card.not_sent') : t('decky.card.sent', { date }) };
    }
    case 'saved': {
      const date = formatDate(v.device_saved_at, lang);
      if (date === null) return { id, text: t('decky.card.date_unknown') };
      const row: CardRow = { id, text: t('decky.card.saved_on', { date }) };
      if (v.clock_doubtful === true) row.warning = t('conflict.clock_warning');
      return row;
    }
    case 'size': {
      const size = formatSize(v.size_bytes, lang);
      return { id, text: size ?? t('decky.card.size_unknown') };
    }
  }
}

/** The cards of the Versions of a Conflict: no card is selected, marked nor recommended. */
export function buildCards(versions: readonly ConflictVersion[], ctx: CardContext): Card[] {
  return orderCards(versions).map((v) => ({
    versionId: v.version_id,
    thisDevice: v.this_device,
    rows: cardRows.map((id) => rowOf(id, v, ctx)),
  }));
}

/** The device named by conflict.done: the chosen one. */
export function chosenDevice(entry: ConflictEntry, versionId: string, t: Translate): string {
  const chosen = entry.versions.find((v) => v.version_id === versionId);
  if (chosen && typeof chosen.device_name === 'string' && chosen.device_name.trim() !== '') return chosen.device_name;
  return t(chosen?.this_device ? 'decky.card.this_device_name' : 'decky.card.other_device');
}

/** B is not taken this soon after a Conflict appeared: a B pressed for the previous one never skips it. */
export const laterGuardMs = 300;

/** Where the modal opens: before the game, at its exit (fallback mode), or from "To decide". */
export type ConflictMode = 'gate' | 'exit' | 'panel';

export interface FlowResult {
  /** Conflicts kept by a choice the Daemon confirmed. */
  resolved: number;
  /** Conflicts left open: postponed, refused, or the modal closed. */
  open: number;
}

export interface ConflictFlowDeps {
  backend: Backend;
  timers: Timers;
  t: Translate;
  lang: string;
  names?: ReadonlyMap<string, string>;
  /** The name of the game of a Conflict, for conflict.title. */
  gameName?: (entry: ConflictEntry) => string | undefined;
  toast: (text: string) => void;
  simplePress?: boolean;
}

export interface CardView extends Card {
  focused: boolean;
  /** The gauge of the hold, 0 to 1, on the focused card only. */
  progress: number;
}

export interface ConflictView {
  title: string;
  body: string;
  reassure: string;
  /** "1 / 3" when several Conflicts wait. */
  position?: string;
  cards: CardView[];
  details: boolean;
  busy: boolean;
  help: HelpItem[];
}

export class ConflictFlow {
  readonly mode: ConflictMode;
  readonly entries: readonly ConflictEntry[];
  readonly finished: Promise<FlowResult>;
  private readonly deps: ConflictFlowDeps;
  private readonly hold: Hold;
  private readonly listeners = new Set<() => void>();
  private settle: (result: FlowResult) => void = () => {};
  private index = 0;
  private resolvedCount = 0;
  private closed = false;
  /** close() came while a request was in flight: the flow ends after it. */
  private closing = false;
  /** When the current Conflict appeared, on the monotonic clock. */
  private shownAt: number;
  focus: number | null = null;
  details = false;
  busy = false;

  constructor(entries: readonly ConflictEntry[], mode: ConflictMode, deps: ConflictFlowDeps) {
    this.entries = entries;
    this.mode = mode;
    this.deps = deps;
    this.hold = new Hold(deps.timers, () => this.confirmFocused(), deps.simplePress === true);
    this.finished = new Promise<FlowResult>((resolve) => (this.settle = resolve));
    this.shownAt = deps.timers.now();
    if (entries.length === 0) this.finish();
  }

  get current(): ConflictEntry | undefined {
    return this.closed ? undefined : this.entries[this.index];
  }

  get isClosed(): boolean {
    return this.closed;
  }

  /** Called on every change, for the screen to render again. */
  subscribe(fn: () => void): () => void {
    this.listeners.add(fn);
    return () => this.listeners.delete(fn);
  }

  cards(): Card[] {
    const entry = this.current;
    if (!entry) return [];
    return buildCards(entry.versions, { t: this.deps.t, lang: this.deps.lang, names: this.deps.names ?? new Map() });
  }

  view(): ConflictView {
    const { t } = this.deps;
    const entry = this.current;
    const game = (entry && this.deps.gameName?.(entry)) || entry?.key?.title_id || t('decky.game_fallback');
    const cards = this.cards().map((card, i) => ({
      ...card,
      focused: this.focus === i,
      progress: this.focus === i ? this.hold.progress() : 0,
    }));
    return {
      title: t('conflict.title', { game }),
      body: t('conflict.body'),
      reassure: t('conflict.reassure'),
      position: this.entries.length > 1 ? t('decky.conflict.position', { current: this.index + 1, total: this.entries.length }) : undefined,
      cards,
      details: this.details,
      busy: this.busy,
      help: [
        { button: t(this.deps.simplePress === true ? 'decky.help.press_a' : 'decky.help.hold_a'), label: t('conflict.continue') },
        { button: 'B', label: t(this.mode === 'gate' ? 'conflict.later' : 'decky.help.later') },
        { button: 'Y', label: t('decky.help.details') },
      ],
    };
  }

  /** The focus the screen moved to a card (null: no card). */
  focusCard(index: number | null): void {
    const count = this.cards().length;
    const next = index === null || index < 0 || index >= count ? null : index;
    if (next !== this.focus) this.hold.cancel();
    this.focus = next;
    this.changed();
  }

  /** A button of the Deck. */
  button({ button, down, repeat }: PadEvent): void {
    if (this.closed || this.closing) return;
    if (button === 'A' && !down) {
      this.hold.release();
      this.changed();
      return;
    }
    if (!down || this.busy) return;
    switch (button) {
      case 'left':
      case 'right': {
        const count = this.cards().length;
        if (count === 0) return;
        if (this.focus === null) this.focusCard(button === 'left' ? 0 : Math.min(1, count - 1));
        else this.focusCard(Math.max(0, Math.min(count - 1, this.focus + (button === 'left' ? -1 : 1))));
        return;
      }
      case 'A':
        // No card has the focus: nothing to choose (no preselection, INV-5).
        if (this.focus === null) return;
        this.hold.press(repeat === true);
        this.changed();
        return;
      case 'B':
        // A held or repeated B never skips a Conflict the player has not seen.
        if (repeat === true || this.deps.timers.now() - this.shownAt < laterGuardMs) return;
        void this.later();
        return;
      case 'Y':
        this.details = !this.details;
        this.changed();
        return;
      default:
        return;
    }
  }

  /** The progress of the gauge, for the screen to draw while A is held. */
  progress(): number {
    return this.hold.progress();
  }

  /** Closes the modal; the Conflicts not decided stay open. */
  close(): void {
    if (this.closed) return;
    this.hold.cancel();
    // A resolve or later in flight may still write (INV-3): the flow ends
    // once it answered, with its toast and its count.
    if (this.busy) {
      this.closing = true;
      return;
    }
    this.finish();
  }

  private confirmFocused(): void {
    const card = this.focus === null ? undefined : this.cards()[this.focus];
    if (card) void this.choose(card.versionId);
  }

  private async choose(versionId: string): Promise<void> {
    const entry = this.current;
    if (!entry || this.busy) return;
    const { backend, t } = this.deps;
    this.busy = true;
    this.changed();
    const answer = await guarded(() => backend.resolve(versionId));
    if (this.closed) return;
    if (answer.ok) {
      this.resolvedCount++;
      this.toast(t('conflict.done', { device: chosenDevice(entry, versionId, t) }));
    } else {
      // The Conflict stays open; the game starts on the version of the Deck.
      this.toast(t(errorKey(answer.code, 'decky.error.resolve_failed')));
    }
    this.next();
  }

  private async later(): Promise<void> {
    const entry = this.current;
    if (!entry || this.busy) return;
    this.hold.cancel();
    const ref = laterRef(entry);
    if (ref !== null) {
      this.busy = true;
      this.changed();
      // A refusal changes nothing: the Conflict is open either way.
      await guarded(() => this.deps.backend.later(ref));
      if (this.closed) return;
    }
    this.next();
  }

  private next(): void {
    this.busy = false;
    this.hold.cancel();
    this.focus = null;
    this.details = false;
    this.index++;
    this.shownAt = this.deps.timers.now();
    if (this.closing || this.index >= this.entries.length) this.finish();
    else this.changed();
  }

  private finish(): void {
    this.closed = true;
    this.settle({ resolved: this.resolvedCount, open: this.entries.length - this.resolvedCount });
    this.changed();
  }

  private toast(text: string): void {
    try {
      this.deps.toast(text);
    } catch {
      // A toast never breaks the modal.
    }
  }

  private changed(): void {
    for (const fn of this.listeners) {
      try {
        fn();
      } catch {
        // A screen error never breaks the flow.
      }
    }
  }
}
