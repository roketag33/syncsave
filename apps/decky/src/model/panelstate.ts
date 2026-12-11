// The Decky panel as a state machine driven by the buttons of the Deck
// (ECR-30, ECR-31, ECR-34): the components only draw view() and pass the
// button events in, so that the whole path, pairing, conflict, history, is
// played in the tests by controller events alone (E05-REQ-41).
//
// Screens: the panel, then at most two levels below it (E05-REQ-39):
// "All games" or "History" (level 1), then the history of one game
// (level 2); "Device and account" (level 1). B goes up one level
// (E05-REQ-40). "To decide (n)" opens the conflict modal, which is not a
// level of the panel.
import type { Backend, ConflictEntry, ConflictsResult, HistoryEntry, HistoryResult, RestoreResult, StatusResult, SyncCounts } from '../backend';
import { guarded } from '../backend';
import { createTranslator, type Lang, type Translate } from '../i18n';
import { loadSimplePress, saveSimplePress, type KeyValueStore } from '../settings';
import type { Timers } from '../timers';
import { resolvable, type CardRow } from './conflicts';
import { errorKey } from './errors';
import { emulatorNames } from './format';
import type { HelpItem, PadEvent } from './gamepad';
import { historyLines, restoreOutcome, restoreRefusal, type HistoryLine } from './history';
import { Hold } from './hold';
import { Navigation } from './navigation';
import { buildPanel, type GameLine, type PanelView } from './panel';
import { PairingFlow, pairDevice } from './pairing';
import type { GlobalState, Tone } from './states';

export type ScreenId =
  | { kind: 'all_games' }
  | { kind: 'history_games' }
  | { kind: 'history'; line: GameLine }
  | { kind: 'device' };

export type RowKind =
  | 'sync'
  | 'to_decide'
  | 'game'
  | 'all_games'
  | 'history_games'
  | 'device'
  | 'join'
  | 'start'
  | 'simple_press'
  | 'pair_code'
  | 'pair_send'
  | 'version';

export interface Row {
  id: string;
  kind: RowKind;
  label: string;
  detail?: string;
  icon?: string;
  stateLabel?: string;
  tone?: Tone;
  /** The cause of a failed Save (INV-9). */
  cause?: string;
  /** A held A acts on this row (restoration). */
  hold?: boolean;
  /** The gauge while A is held on this row. */
  progress?: number;
  /** The simple press setting. */
  checked?: boolean;
  /** The lines of a Version of the history. */
  lines?: CardRow[];
  /** decky.history.current on the Head. */
  mark?: string;
  /** restore.confirm, shown while A is held. */
  confirm?: string;
}

export interface CodeView {
  code: string;
  prompt: string;
  countdown?: string;
}

export interface ScreenView {
  depth: number;
  title: string;
  global?: GlobalState;
  /** The last failure or outcome (INV-9). */
  message?: string;
  loading: boolean;
  rows: Row[];
  /** The index of the first recent game among the rows, for its heading. */
  recentFrom?: number;
  recentLabel?: string;
  /** The pairing code a joining Deck shows. */
  code?: CodeView;
  /** account.no_password beside the two ways. */
  note?: string;
  focus: number;
  help: HelpItem[];
}

export interface PanelDeps {
  backend: Backend;
  timers: Timers;
  /** The language of Steam, read at each view. */
  lang: () => Lang;
  /** Shows the conflict modal in its "To decide" form; settles once it closes. */
  decide: (entries: readonly ConflictEntry[]) => Promise<unknown>;
  store?: KeyValueStore | null;
  /** The emulator names of the last status, for the cards of the gate. */
  onNames?: (names: ReadonlyMap<string, string>) => void;
  /** Called after each status read, to record the first launch (OKR-5). */
  onStatus?: (status: StatusResult) => void;
  onChange?: () => void;
}

export class PanelState {
  readonly nav = new Navigation<ScreenId>();
  private readonly deps: PanelDeps;
  private readonly hold: Hold;
  readonly pairing: PairingFlow;
  private status: StatusResult | undefined;
  private conflicts: ConflictEntry[] = [];
  /** GET /v1/conflicts could not reach the Service: no Version can be chosen. */
  private conflictsOffline = false;
  private resumed = false;
  private pairingInFlight = false;
  private history: { line: GameLine; versions: HistoryEntry[]; lines: HistoryLine[] } | undefined;
  private messageText: string | undefined;
  private loading = false;
  private syncing = false;
  private restoring = false;
  private deciding = false;
  private loadSeq = 0;
  private holdTarget: string | undefined;
  simplePress: boolean;
  pairText = '';
  focus = 0;

  constructor(deps: PanelDeps) {
    this.deps = deps;
    this.simplePress = loadSimplePress(deps.store ?? null);
    this.hold = new Hold(deps.timers, () => void this.restoreHeld(), this.simplePress);
    this.pairing = new PairingFlow(
      deps.backend,
      deps.timers,
      () => this.changed(),
      () => void this.load(),
    );
  }

  private get t(): Translate {
    return createTranslator(this.deps.lang());
  }

  /** Reads the status and the open Conflicts again (the panel opened, or after an action). */
  async load(): Promise<void> {
    const seq = ++this.loadSeq;
    this.loading = true;
    this.changed();
    const status = await guarded<StatusResult>(() => this.deps.backend.status());
    if (seq !== this.loadSeq) return;
    if (!status.ok || !status.result || typeof status.result !== 'object') {
      this.status = undefined;
      this.loading = false;
      this.message(status.ok ? 'decky.toast.daemon_unreachable' : errorKey(status.code, 'decky.error.status_failed'));
      return;
    }
    this.status = status.result;
    try {
      this.deps.onStatus?.(status.result);
      this.deps.onNames?.(emulatorNames(status.result));
    } catch {
      // The panel shows the status anyway.
    }
    if (status.result.enrolled === true) {
      const conflicts = await guarded<ConflictsResult>(() => this.deps.backend.conflicts());
      if (seq !== this.loadSeq) return;
      this.conflicts = conflicts.ok && Array.isArray(conflicts.result?.conflicts) ? conflicts.result.conflicts : [];
      this.conflictsOffline = conflicts.ok && conflicts.result?.offline === true;
    } else {
      this.conflicts = [];
      this.conflictsOffline = false;
      // A join started before the menu closed goes on: its code shows
      // again, and an approval meanwhile is taken (GET /v1/join stores the token).
      if (!this.resumed) {
        this.resumed = true;
        void this.pairing.resume();
      }
    }
    this.loading = false;
    this.changed();
  }

  /** The panel closed: polls and holds stop. */
  dispose(): void {
    this.pairing.dispose();
    this.hold.cancel();
  }

  private panel(): PanelView | undefined {
    return this.status ? buildPanel(this.status, this.conflicts.length, this.syncing, this.t) : undefined;
  }

  private get enrolled(): boolean {
    return this.status?.enrolled === true;
  }

  view(): ScreenView {
    const t = this.t;
    const top = this.nav.top;
    const base = {
      depth: this.nav.depth,
      message: this.messageText,
      loading: this.loading,
      focus: this.focus,
    };
    if (this.status && !this.enrolled) return { ...base, ...this.pairingView(t) };
    const panel = this.panel();
    if (!top) {
      const rows: Row[] = [];
      if (panel) {
        rows.push({ id: 'sync', kind: 'sync', label: t(this.syncing ? 'state.syncing' : 'decky.panel.sync_now') });
        if (panel.toDecide) rows.push({ id: 'to_decide', kind: 'to_decide', label: panel.toDecide, icon: '⧉' });
      }
      const recentFrom = rows.length;
      for (const line of panel?.recent ?? []) rows.push(gameRow(line));
      if (panel) {
        rows.push({ id: 'all_games', kind: 'all_games', label: t('decky.panel.all_games') });
        rows.push({ id: 'history_games', kind: 'history_games', label: t('decky.panel.history') });
        rows.push({ id: 'device', kind: 'device', label: t('decky.panel.device') });
      }
      return {
        ...base,
        title: t('product.name'),
        global: panel?.global,
        rows,
        recentFrom: panel && panel.recent.length > 0 ? recentFrom : undefined,
        recentLabel: t('decky.panel.recent'),
        help: [
          { button: 'A', label: t('decky.help.open') },
          { button: 'X', label: t('decky.panel.sync_now') },
        ],
      };
    }
    switch (top.kind) {
      case 'all_games':
      case 'history_games':
        return {
          ...base,
          title: t(top.kind === 'all_games' ? 'decky.panel.all_games' : 'decky.panel.history'),
          rows: (panel?.all ?? []).filter((l) => top.kind === 'all_games' || l.key !== undefined).map((l) => gameRow(l)),
          help: [
            { button: 'A', label: t('decky.help.history') },
            { button: 'B', label: t('decky.help.back') },
          ],
        };
      case 'history': {
        const rows: Row[] = (this.history?.line.id === top.line.id ? this.history.lines : []).map((l) => ({
          id: l.versionId,
          kind: 'version',
          label: l.rows[0]?.text ?? '',
          lines: l.rows.slice(1),
          mark: l.mark,
          confirm: l.confirm,
          hold: !l.head,
          progress: this.holdTarget === l.versionId ? this.hold.progress() : 0,
        }));
        return {
          ...base,
          title: t('decky.history.title', { game: top.line.name }),
          rows,
          help: [
            { button: t(this.simplePress ? 'decky.help.press_a' : 'decky.help.hold_a'), label: t('decky.help.restore') },
            { button: 'B', label: t('decky.help.back') },
          ],
        };
      }
      case 'device':
        return {
          ...base,
          title: t('decky.panel.device'),
          note: t('decky.device.linked'),
          rows: [
            { id: 'simple_press', kind: 'simple_press', label: t('decky.settings.simple_press'), checked: this.simplePress },
            { id: 'pair_code', kind: 'pair_code', label: t('decky.device.add'), detail: this.pairText },
            { id: 'pair_send', kind: 'pair_send', label: t('decky.device.send_code') },
          ],
          help: [
            { button: 'A', label: t('decky.help.select') },
            { button: 'B', label: t('decky.help.back') },
          ],
        };
    }
  }

  private pairingView(t: Translate): Omit<ScreenView, 'depth' | 'loading' | 'focus'> {
    const s = this.pairing.state;
    const title = t('product.name');
    if (s.step === 'joining' && s.code) {
      return {
        title,
        rows: [],
        code: {
          code: s.code,
          prompt: s.pairUrl ? t('pairing.show', { url: s.pairUrl }) : t('decky.pairing.show_elsewhere'),
          countdown: this.pairing.countdown() === undefined ? undefined : t('decky.pairing.expires', { time: this.pairing.countdown() ?? '' }),
        },
        note: t('account.no_password'),
        help: [{ button: 'B', label: t('decky.help.cancel') }],
      };
    }
    if (s.step === 'joining' || s.step === 'starting' || s.step === 'linked') {
      return { title, rows: [], note: t('decky.pairing.wait'), help: [] };
    }
    return {
      title,
      rows: [
        { id: 'join', kind: 'join', label: t('account.join') },
        { id: 'start', kind: 'start', label: t('account.start') },
      ],
      message: s.errorKey ? t(s.errorKey) : this.messageText,
      note: t('account.no_password'),
      help: [{ button: 'A', label: t('decky.help.select') }],
    };
  }

  /** The focus Steam moved to a row. */
  setFocus(index: number): void {
    const rows = this.view().rows;
    const next = Math.max(0, Math.min(rows.length - 1, index));
    if (next !== this.focus) this.cancelHold();
    this.focus = rows.length === 0 ? 0 : next;
    if (this.status && !this.enrolled) {
      const kind = rows[this.focus]?.kind;
      if (kind === 'join' || kind === 'start') this.pairing.setFocus(kind);
    }
    this.changed();
  }

  /** The text typed with the Steam keyboard, as typed (E05-REQ-46). */
  setPairText(text: string): void {
    this.pairText = text;
    this.changed();
  }

  /** A button of the Deck on the panel. */
  button({ button, down, repeat }: PadEvent): void {
    if (button === 'A' && !down) {
      this.cancelHold();
      return;
    }
    if (!down) return;
    const rows = this.view().rows;
    switch (button) {
      case 'up':
      case 'down':
        this.setFocus(this.focus + (button === 'up' ? -1 : 1));
        return;
      case 'A': {
        const row = rows[this.focus];
        if (row) this.activate(row, repeat === true);
        return;
      }
      case 'B':
        this.back();
        return;
      case 'X':
        if (this.enrolled) void this.sync();
        return;
      default:
        return;
    }
  }

  /** B: the pairing code is forgotten, or up one level; nothing on the panel. */
  back(): boolean {
    this.cancelHold();
    if (this.status && !this.enrolled) return this.pairing.back();
    if (!this.nav.back()) return false;
    this.messageText = undefined;
    this.focus = 0;
    this.changed();
    return true;
  }

  private open(screen: ScreenId): void {
    if (!this.nav.push(screen)) return;
    this.messageText = undefined;
    this.focus = 0;
    this.changed();
    if (screen.kind === 'history') void this.loadHistory(screen.line);
  }

  private activate(row: Row, repeat: boolean): void {
    // A held down repeats: only a hold (restoration) may see it; elsewhere a
    // repeat would open one screen after another.
    if (repeat && row.kind !== 'version') return;
    switch (row.kind) {
      case 'sync':
        void this.sync();
        return;
      case 'to_decide':
        void this.decide();
        return;
      case 'game': {
        const line = this.lineOf(row.id);
        if (line?.key && line.adapter) this.open({ kind: 'history', line });
        else this.message('decky.history.unavailable');
        return;
      }
      case 'all_games':
        this.open({ kind: 'all_games' });
        return;
      case 'history_games':
        this.open({ kind: 'history_games' });
        return;
      case 'device':
        this.open({ kind: 'device' });
        return;
      case 'join':
        this.messageText = undefined;
        void this.pairing.join();
        return;
      case 'start':
        this.messageText = undefined;
        void this.pairing.start();
        return;
      case 'simple_press':
        this.setSimplePress(!this.simplePress);
        return;
      case 'pair_code':
        // The component opens the Steam keyboard on this field.
        return;
      case 'pair_send':
        void this.pairOther();
        return;
      case 'version': {
        const line = this.history?.lines.find((l) => l.versionId === row.id);
        if (!line) return;
        const refusal = restoreRefusal(line, this.history?.lines ?? []);
        if (refusal) {
          this.message(refusal);
          return;
        }
        if (this.restoring) return;
        this.holdTarget = line.versionId;
        this.hold.press(repeat);
        this.changed();
        return;
      }
    }
  }

  private lineOf(id: string): GameLine | undefined {
    return this.panel()?.all.find((l) => l.id === id);
  }

  setSimplePress(value: boolean): void {
    this.simplePress = value;
    this.hold.setSimple(value);
    saveSimplePress(value, this.deps.store ?? null);
    this.changed();
  }

  /** X, or A on "Sync now" (E05-REQ-36): one sync at a time. */
  async sync(): Promise<void> {
    if (this.syncing) return;
    this.syncing = true;
    this.messageText = undefined;
    this.changed();
    const answer = await guarded<SyncCounts>(() => this.deps.backend.sync());
    this.syncing = false;
    await this.load();
    // INV-9: a sync that failed, or left a Save failed, says so.
    if (!answer.ok) this.message(errorKey(answer.code, 'decky.panel.sync_failed'));
    else if ((Number(answer.result?.failed) || 0) > 0) this.message('decky.panel.sync_failed');
  }

  /** "To decide (n)": the Conflicts one by one in the modal, then the panel again. */
  async decide(): Promise<void> {
    if (this.deciding) return;
    // Offline, no Version can be chosen (POST /v1/resolutions needs the Service).
    if (this.conflictsOffline) {
      this.message('decky.error.service_unreachable');
      return;
    }
    const entries = this.conflicts.filter(resolvable);
    if (entries.length === 0) {
      this.message('decky.conflict.not_yet');
      return;
    }
    this.deciding = true;
    try {
      await this.deps.decide(entries);
    } catch {
      // The Conflicts stay open.
    } finally {
      this.deciding = false;
    }
    await this.load();
  }

  private async loadHistory(line: GameLine): Promise<void> {
    if (!line.key || !line.adapter) return;
    this.history = undefined;
    const answer = await guarded<HistoryResult>(() => this.deps.backend.history(line.adapter as string, line.key?.title_id ?? ''));
    if (this.nav.top?.kind !== 'history' || this.nav.top.line.id !== line.id) return;
    if (!answer.ok) {
      this.message(errorKey(answer.code, 'decky.error.history_failed'));
      return;
    }
    const versions = Array.isArray(answer.result?.versions) ? answer.result.versions : [];
    const ctx = { t: this.t, lang: this.deps.lang(), names: emulatorNames(this.status) };
    this.history = { line, versions, lines: historyLines(versions, ctx) };
    this.changed();
  }

  private async restoreHeld(): Promise<void> {
    const target = this.holdTarget;
    const history = this.history;
    if (!target || !history || this.restoring || !history.line.key || !history.line.adapter) return;
    this.restoring = true;
    this.changed();
    const answer = await guarded<RestoreResult>(() =>
      this.deps.backend.restore(history.line.adapter as string, history.line.key?.title_id ?? '', target),
    );
    this.restoring = false;
    this.cancelHold();
    await this.loadHistory(history.line);
    if (!answer.ok) {
      this.message(errorKey(answer.code, 'decky.error.restore_failed'));
      return;
    }
    const outcome = restoreOutcome(answer.result, history.line.key, emulatorNames(this.status));
    this.messageText = this.t(outcome.key, outcome.args);
    this.changed();
  }

  private async pairOther(): Promise<void> {
    // One request at a time: a second press would answer pairing_code_used over the success.
    if (this.pairingInFlight) return;
    this.pairingInFlight = true;
    let outcome;
    try {
      outcome = await pairDevice(this.deps.backend, this.pairText, this.t);
    } finally {
      this.pairingInFlight = false;
    }
    if (outcome.ok) {
      this.pairText = '';
      this.messageText = this.t('decky.device.paired', { device: outcome.deviceName });
      this.changed();
    } else {
      this.message(outcome.errorKey);
    }
  }

  private cancelHold(): void {
    this.hold.cancel();
    this.holdTarget = undefined;
    this.changed();
  }

  /** The gauge of the row held, for the component to draw. */
  progress(): number {
    return this.hold.progress();
  }

  private message(key: string): void {
    this.messageText = this.t(key);
    this.changed();
  }

  private changed(): void {
    try {
      this.deps.onChange?.();
    } catch {
      // A screen error never breaks the panel.
    }
  }
}

function gameRow(line: GameLine): Row {
  return {
    id: line.id,
    kind: 'game',
    label: line.name,
    detail: line.detail,
    icon: line.icon,
    stateLabel: line.stateLabel,
    tone: line.tone,
    cause: line.cause,
  };
}
