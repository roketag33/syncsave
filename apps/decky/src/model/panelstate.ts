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
//
// Story 5.3: while the licence suspends the upload, or once the hosted
// option ended, the panel opens on the licence screen (ECR-27): its text,
// then "Download my saves" and "Buy the licence" (level 1, an address and
// its QR code). "Device and account" shows the days of trial left and
// "Account space" (level 2, the single-use access link and its QR code).
// A link shown is forgotten when its screen is left. Nothing here reads the
// clock of the Deck (INV-16).
//
// Story 5.4: when a newer version is published, one row opens the update
// screen (level 1): "Update" installs the new Daemon, and the address of the
// download page serves for the plugin, which Decky alone replaces.
import type {
  Backend,
  ConflictEntry,
  ConflictsResult,
  HistoryEntry,
  HistoryResult,
  LinkResult,
  RecoverCounts,
  RestoreResult,
  StatusResult,
  SyncCounts,
} from '../backend';
import { guarded } from '../backend';
import { createTranslator, type Lang, type Translate } from '../i18n';
import { loadSimplePress, saveSimplePress, type KeyValueStore } from '../settings';
import type { Timers } from '../timers';
import { resolvable, type CardRow } from './conflicts';
import { errorKey } from './errors';
import { emulatorNames, formatDate } from './format';
import type { HelpItem, PadEvent } from './gamepad';
import { historyLines, restoreOutcome, restoreRefusal, type HistoryLine } from './history';
import { Hold } from './hold';
import { licenceNotice, linkErrorKey, trialLine } from './licence';
import { Navigation } from './navigation';
import { buildPanel, type GameLine, type PanelView } from './panel';
import { PairingFlow, pairDevice } from './pairing';
import { qrModules } from './qr';
import type { GlobalState, Tone } from './states';
import { UpdateFlow } from './update';

export type ScreenId =
  | { kind: 'all_games' }
  | { kind: 'history_games' }
  | { kind: 'history'; line: GameLine }
  | { kind: 'device' }
  | { kind: 'purchase' }
  | { kind: 'account_link' }
  | { kind: 'update' };

/** The screens that show a link: the purchase page, the account space. */
export type LinkKind = 'purchase' | 'account_link';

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
  | 'version'
  | 'recover'
  | 'buy'
  | 'account_space'
  | 'update'
  | 'update_apply';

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

/** An address and its QR code (E05-REQ-64, E05-REQ-69): no payment, no input. */
export interface LinkView {
  url: string;
  prompt: string;
  expires?: string;
  /** The modules of the QR code that encodes url. */
  modules: boolean[][];
}

export interface LicenceView {
  title: string;
  text: string;
  tone: Tone;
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
  /** The licence screen at the head of the panel (ECR-27). */
  licence?: LicenceView;
  /** The days of trial left, in "Device and account" (E05-REQ-68). */
  trial?: string;
  /** The link of the purchase or account space screen, once received. */
  link?: LinkView;
  /** The lines of the update screen (story 5.4). */
  lines?: string[];
  /** Why the last update failed (INV-9). */
  failure?: string;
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
  readonly update: UpdateFlow;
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
  private recovering = false;
  /** The link shown: forgotten when its screen is left or the panel closes. */
  private link: { kind: LinkKind; url: string; expiresAt: string | null; modules: boolean[][] } | undefined;
  private linkSeq = 0;
  /** The opened panel to render again; none while the menu is closed. */
  private listener: (() => void) | undefined;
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
    this.update = new UpdateFlow(
      deps.backend,
      deps.timers,
      (mutate) => this.keepingFocus(mutate),
      () => void this.load(),
    );
  }

  /**
   * Runs mutate, then puts the focus back on the row it was on: a row that
   * appears above must not slide under the thumb of the player.
   */
  private keepingFocus(mutate: () => void): void {
    const id = this.view().rows[this.focus]?.id;
    mutate();
    const rows = this.view().rows;
    const at = rows.findIndex((r) => r.id === id);
    this.focus = at >= 0 ? at : Math.max(0, Math.min(this.focus, rows.length - 1));
    this.changed();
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
      // Linked meanwhile (a code approved while the menu was closed): the
      // pairing is over, its code is never shown again.
      this.pairing.reset();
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

  /** The plugin unloads: polls and holds stop for good. */
  dispose(): void {
    this.pairing.dispose();
    this.update.dispose();
    this.hold.cancel();
    this.forgetLink();
  }

  /**
   * Followup review (2026-12-11): the panel state lives as long as the
   * plugin, not as long as one opening of the menu, so that a sync, a
   * recovery, a restoration, an account or a pairing still in flight when
   * the menu closes is not sent a second time from the menu opened again
   * (a second answer would say pairing_code_used or already_linked over a
   * success). Closing drops what is shown (screen, hold, link, message) and
   * the poll; the requests in flight end, and an outcome that lands while
   * the menu is closed shows at the next opening.
   */
  attach(onChange: () => void): void {
    this.listener = onChange;
    this.pairing.unpause();
    void this.load().then(() => {
      // Before an account, the Daemon has no Service to ask.
      if (this.listener !== undefined && this.enrolled) void this.update.check();
    });
  }

  detach(): void {
    this.listener = undefined;
    this.pairing.pause();
    this.hold.cancel();
    this.holdTarget = undefined;
    this.forgetLink();
    this.nav.reset();
    this.messageText = undefined;
    this.focus = 0;
    this.resumed = false;
  }

  /** The link shown is dropped, and an answer still on its way is ignored. */
  private forgetLink(): void {
    this.link = undefined;
    this.linkSeq++;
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
      const notice = panel ? licenceNotice(this.status?.licence, t, this.deps.lang()) : undefined;
      if (notice) {
        rows.push({ id: 'recover', kind: 'recover', label: t(this.recovering ? 'decky.global.syncing' : 'decky.licence.recover') });
        if (notice.buy) rows.push({ id: 'buy', kind: 'buy', label: t(notice.buyKey) });
      }
      if (panel) {
        rows.push({ id: 'sync', kind: 'sync', label: t(this.syncing ? 'state.syncing' : 'decky.panel.sync_now') });
        if (panel.toDecide) rows.push({ id: 'to_decide', kind: 'to_decide', label: panel.toDecide, icon: '⧉' });
        const update = this.update.view(t);
        if (update.row !== undefined) rows.push({ id: 'update', kind: 'update', label: update.row, cause: update.failure });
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
        licence: notice ? { title: t('decky.licence.title'), text: notice.text, tone: 'attention' } : undefined,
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
          trial: trialLine(this.status?.licence, t),
          rows: [
            { id: 'simple_press', kind: 'simple_press', label: t('decky.settings.simple_press'), checked: this.simplePress },
            { id: 'pair_code', kind: 'pair_code', label: t('decky.device.add'), detail: this.pairText },
            { id: 'pair_send', kind: 'pair_send', label: t('decky.device.send_code') },
            { id: 'account_space', kind: 'account_space', label: t('decky.licence.account_space') },
          ],
          help: [
            { button: 'A', label: t('decky.help.select') },
            { button: 'B', label: t('decky.help.back') },
          ],
        };
      case 'purchase':
      case 'account_link':
        return { ...base, ...this.linkView(top.kind, t) };
      case 'update': {
        const update = this.update.view(t);
        return {
          ...base,
          title: t('decky.update.title'),
          lines: update.lines,
          failure: update.failure,
          rows: update.canApply
            ? [{ id: 'update_apply', kind: 'update_apply', label: t(update.failure === undefined ? 'decky.update.apply' : 'decky.update.retry') }]
            : [],
          link: update.page ? { ...update.page, prompt: t('decky.update.page') } : undefined,
          help: [
            ...(update.canApply ? [{ button: 'A', label: t('decky.help.select') }] : []),
            { button: 'B', label: t('decky.help.back') },
          ],
        };
      }
    }
  }

  /** The address and its QR code; no row, no field, no payment (E05-REQ-65). */
  private linkView(kind: LinkKind, t: Translate): Pick<ScreenView, 'title' | 'rows' | 'loading' | 'link' | 'help'> {
    const link = this.link?.kind === kind ? this.link : undefined;
    const expires = formatDate(link?.expiresAt, this.deps.lang());
    // The title says what the row said: "Renew the hosted option" in the hosted variant.
    const notice = licenceNotice(this.status?.licence, t, this.deps.lang());
    const buyTitle = notice?.variant === 'hosting' ? notice.buyKey : 'decky.licence.buy_title';
    return {
      title: t(kind === 'purchase' ? buyTitle : 'decky.licence.account_title'),
      rows: [],
      loading: link === undefined && this.messageText === undefined,
      link: link
        ? {
            url: link.url,
            prompt: t(kind === 'purchase' ? 'decky.licence.buy_body' : 'decky.licence.account_body'),
            expires: expires === null ? undefined : t('decky.licence.link_expires', { date: expires }),
            modules: link.modules,
          }
        : undefined,
      help: [{ button: 'B', label: t('decky.help.back') }],
    };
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
    this.forgetLink();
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
    if (screen.kind === 'purchase' || screen.kind === 'account_link') void this.loadLink(screen.kind);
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
      case 'recover':
        void this.recover();
        return;
      case 'buy':
        this.open({ kind: 'purchase' });
        return;
      case 'account_space':
        this.open({ kind: 'account_link' });
        return;
      case 'update':
        this.open({ kind: 'update' });
        return;
      case 'update_apply':
        // Never under an operation of the panel that may write a save.
        if (this.syncing || this.recovering || this.restoring || this.deciding) this.message('decky.global.syncing');
        else {
          this.messageText = undefined;
          void this.update.apply();
        }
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
    if (this.syncing || this.recovering) return;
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

  /**
   * "Download my saves" (E05-REQ-66): one POST /v1/sync, never a second one
   * while it runs. The Daemon writes the Head of each Save, archives before
   * it writes, and never writes over a version of this Deck not sent yet
   * (INV-3, INV-7); a Conflict stays the player's (INV-4, INV-5).
   */
  async recover(): Promise<void> {
    if (this.recovering || this.syncing) return;
    this.recovering = true;
    this.messageText = undefined;
    this.changed();
    // The outcome is said on the screen the recovery started from, never on
    // a screen opened meanwhile (a link screen, the history).
    const screen = this.nav.top;
    const depth = this.nav.depth;
    const answer = await guarded<RecoverCounts>(() => this.deps.backend.recover());
    this.recovering = false;
    await this.load();
    if (this.nav.top !== screen || this.nav.depth !== depth) {
      this.changed();
      return;
    }
    if (!answer.ok) {
      this.message(errorKey(answer.code, 'decky.licence.recover_failed'));
      return;
    }
    const count = (v: unknown) => (typeof v === 'number' && Number.isFinite(v) && v > 0 ? Math.floor(v) : 0);
    const written = count(answer.result?.written);
    const kept = count(answer.result?.kept);
    const conflict = count(answer.result?.conflict);
    const failed = count(answer.result?.failed);
    const waiting = count(answer.result?.waiting);
    const missed = count(answer.result?.missed);
    const t = this.t;
    const parts: string[] = [];
    if (written > 0) parts.push(t('decky.licence.recovered', { n: written }));
    // Followup review (2026-12-11): "already the latest" only when nothing
    // is left to write; an open emulator writes nothing (the Daemon writes
    // at its closing), a save still behind is tried again.
    if (written + kept + conflict + failed + waiting + missed === 0) parts.push(t('decky.licence.recover_nothing'));
    if (waiting > 0) parts.push(t('decky.licence.recover_on_close'));
    if (missed > 0) parts.push(t('decky.licence.recover_later'));
    if (kept > 0) parts.push(t('decky.licence.recover_kept'));
    // A Conflict stays the player's choice (INV-4, INV-5).
    if (conflict > 0) parts.push(t('decky.licence.recover_conflict'));
    if (failed > 0) parts.push(t('decky.panel.sync_failed'));
    this.messageText = parts.join(' ');
    this.changed();
  }

  /** The purchase link or the account space link, asked once per opening of its screen. */
  private async loadLink(kind: LinkKind): Promise<void> {
    const seq = ++this.linkSeq;
    this.link = undefined;
    const answer = await guarded<LinkResult>(() =>
      kind === 'purchase' ? this.deps.backend.purchaseLink() : this.deps.backend.accountLink(),
    );
    if (seq !== this.linkSeq || this.nav.top?.kind !== kind) return;
    if (!answer.ok) {
      this.message(linkErrorKey(answer.code));
      return;
    }
    const url = answer.result?.url;
    if (typeof url !== 'string' || !/^https?:\/\/\S+$/i.test(url)) {
      this.message('decky.licence.link_failed');
      return;
    }
    const expiresAt = typeof answer.result?.expires_at === 'string' ? answer.result.expires_at : null;
    let modules: boolean[][];
    try {
      modules = qrModules(url);
    } catch {
      // Too long for a QR code: no address without its code, never a wait forever.
      this.message('decky.licence.link_failed');
      return;
    }
    this.link = { kind, url, expiresAt, modules };
    this.changed();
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
      this.listener?.();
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
