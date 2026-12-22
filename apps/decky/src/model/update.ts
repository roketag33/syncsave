// The update of SyncSave from the panel (story 5.4). The Daemon verifies and
// installs its own new version once the player asks for it; the plugin is
// replaced by Decky only, so the panel gives the address of its file. A check
// is asked when the panel opens and installs nothing. What an older or a
// newer Daemon says otherwise is said simply, never thrown (E05-REQ-79).
import { guarded, unreachable, type Backend, type StatusResult, type UpdateProgress, type UpdateResult } from '../backend';
import type { Translate } from '../i18n';
import type { Timers } from '../timers';
import { qrModules } from './qr';

/** [HYPOTHÈSE : a panel opened again within the hour does not ask again.] */
export const checkEveryMs = 60 * 60_000;
export const progressPollMs = 1_000;

/** Codes of an answer, or of UpdateResult, → the text that says them. */
const causeKeys: Readonly<Record<string, string>> = {
  update_invalid_signature: 'desktop.cause.update_not_authentic',
  update_untrusted_key: 'desktop.cause.update_not_authentic',
  update_invalid_manifest: 'desktop.cause.update_not_authentic',
  update_size_mismatch: 'desktop.cause.update_corrupted',
  update_digest_mismatch: 'desktop.cause.update_corrupted',
  update_downgrade: 'desktop.cause.update_downgrade',
  update_no_file: 'desktop.cause.update_no_file',
  update_unreachable: 'desktop.cause.update_unreachable',
  update_install_failed: 'desktop.cause.update_install_failed',
  update_game_running: 'decky.update.game_running',
  update_in_progress: 'decky.update.in_progress',
  [unreachable]: 'decky.toast.daemon_unreachable',
};
export const otherCauseKey = 'desktop.cause.update_refused';
export const updateTextKeys = [...new Set([...Object.values(causeKeys), otherCauseKey])];

export function updateCauseKey(code: string | undefined): string {
  return (code !== undefined && Object.hasOwn(causeKeys, code) ? causeKeys[code] : undefined) ?? otherCauseKey;
}

const versionPattern = /^(\d+)\.(\d+)\.(\d+)(-[0-9A-Za-z.-]+)?(?:\+[0-9A-Za-z.-]+)?$/;

/** True when version a is later than b; false when either cannot be read. */
export function isNewer(a: string | undefined, b: string | undefined): boolean {
  const x = versionPattern.exec(a ?? '');
  const y = versionPattern.exec(b ?? '');
  if (!x || !y) return false;
  for (let i = 1; i <= 3; i++) {
    const d = Number(x[i]) - Number(y[i]);
    if (d !== 0) return d > 0;
  }
  return x[4] === undefined && y[4] !== undefined;
}

export interface UpdateView {
  /** The label of the row of the panel; absent when there is nothing to say. */
  row?: string;
  /** What the update screen says, in order. */
  lines: string[];
  /** A failure and its cause (INV-9). */
  failure?: string;
  /** "Update" can be asked. */
  canApply: boolean;
  /** The download page of the plugin: its short address and its QR code. */
  page?: { url: string; modules: boolean[][] };
}

export class UpdateFlow {
  private info: UpdateResult | undefined;
  private failureKey: string | undefined;
  private applying = false;
  private checking = false;
  private restarting = false;
  private progress: UpdateProgress | undefined;
  /** The version this session installed, to say so. */
  private installed: { version: string; restarted: boolean } | undefined;
  private checkedAt: number | undefined;
  private poll: unknown;

  /** change runs a mutation, then renders; it keeps the focus on its row. */
  constructor(
    private readonly backend: Backend,
    private readonly timers: Timers,
    private readonly change: (mutate: () => void) => void,
    private readonly onInstalled: () => void = () => {},
  ) {}

  get busy(): boolean {
    return this.applying;
  }

  /** Asks whether a newer version is published, when the panel opens. */
  async check(): Promise<void> {
    if (this.applying || this.checking) return;
    if (this.checkedAt !== undefined && this.timers.now() - this.checkedAt < checkEveryMs) return;
    this.checking = true;
    const answer = await guarded<UpdateResult>(() => this.backend.updateCheck());
    this.checking = false;
    if (this.applying) return;
    // The panel already says that the Daemon does not answer.
    if (!answer.ok) {
      if (answer.code === 'update_in_progress') this.change(() => (this.failureKey = updateCauseKey(answer.code)));
      return;
    }
    const info = answer.result && typeof answer.result === 'object' ? answer.result : { state: '' };
    this.change(() => {
      this.info = info;
      this.failureKey = undefined;
      if (info.setup === 'rolled_back') this.failureKey = 'decky.update.rolled_back';
      else if (info.state === 'unsupported') this.failureKey = 'decky.update.unsupported';
      // [HYPOTHÈSE : a check that nobody asked for says nothing offline, the
      // panel says it; it goes again at the next opening.]
      else if (info.state === 'refused' && info.code !== 'update_unreachable') this.failureKey = updateCauseKey(info.code);
    });
    const settled = info.state === 'up_to_date' || info.state === 'available';
    this.checkedAt = settled ? this.timers.now() : undefined;
  }

  /** "Update", pressed by the player: the only way to install (E05-REQ-72). */
  async apply(): Promise<void> {
    if (this.applying || !this.canApply) return;
    this.change(() => {
      this.applying = true;
      this.restarting = false;
      this.failureKey = undefined;
      this.installed = undefined;
      this.progress = undefined;
    });
    this.schedulePoll();
    const answer = await guarded<UpdateResult>(() => this.backend.updateApply());
    this.timers.clearTimeout(this.poll);
    this.change(() => {
      this.applying = false;
      this.progress = undefined;
      if (!answer.ok) {
        this.failureKey = updateCauseKey(answer.code);
        return;
      }
      const result = answer.result && typeof answer.result === 'object' ? answer.result : { state: '' };
      // What the answer leaves out stays as the check said it.
      this.info = { ...this.info, ...result };
      switch (result.state) {
        case 'installed':
          this.installed = { version: this.info.available_version ?? '', restarted: result.restarted === true };
          return;
        case 'up_to_date':
          return;
        case 'rolled_back':
          this.failureKey = 'decky.update.rolled_back';
          return;
        case 'unsupported':
          this.failureKey = 'decky.update.unsupported';
          return;
        default:
          this.failureKey = updateCauseKey(result.code);
      }
    });
    if (this.installed) this.onInstalled();
  }

  dispose(): void {
    this.timers.clearTimeout(this.poll);
  }

  private get canApply(): boolean {
    const info = this.info;
    if (this.applying || !info || info.state === 'installed' || info.state === 'unsupported' || info.state === 'up_to_date') return false;
    return isNewer(info.available_version, info.current_version);
  }

  private schedulePoll(): void {
    this.poll = this.timers.setTimeout(() => void this.readProgress(), progressPollMs);
  }

  /** How far the download is, from the status of the Daemon; nothing from an older one. */
  private async readProgress(): Promise<void> {
    const status = await guarded<StatusResult>(() => this.backend.status());
    if (!this.applying) return;
    const next = status.ok ? status.result?.update_progress : undefined;
    this.change(() => {
      // The Daemon stops answering once it restarts on the new version.
      if (!status.ok && status.code === unreachable) this.restarting = true;
      this.progress = next && typeof next === 'object' && next.size_bytes > 0 ? next : undefined;
    });
    this.schedulePoll();
  }

  view(t: Translate): UpdateView {
    const info = this.info;
    const version = info?.available_version ?? '';
    const pluginNewer = isNewer(info?.available_version, info?.plugin_version);
    const failure = this.failureKey === undefined ? undefined : t(this.failureKey);
    const lines: string[] = [];
    let row: string | undefined;
    if (this.applying) {
      row = t('decky.update.running');
      if (this.restarting) lines.push(t('decky.update.restarting'));
      else if (this.progress) {
        const percent = Math.floor((100 * Math.min(this.progress.received_bytes, this.progress.size_bytes)) / this.progress.size_bytes);
        lines.push(t('decky.update.downloading', { percent }));
      } else lines.push(t('decky.update.running'));
      lines.push(t('decky.update.keep_playing_later'));
      return { row, lines, canApply: false };
    }
    if (this.installed) {
      lines.push(t(this.installed.restarted ? 'decky.update.installed' : 'decky.update.installed_later', { version: this.installed.version }));
    } else if (this.canApply) {
      row = t('decky.update.available', { version });
      lines.push(row, t('decky.update.current', { version: info?.current_version ?? '' }));
    }
    let page: UpdateView['page'];
    if (pluginNewer || info?.state === 'unsupported') {
      row ??= t(pluginNewer ? 'decky.update.plugin_row' : 'decky.update.title', { version });
      page = pageOf(info?.download_url);
      if (pluginNewer) lines.push(t(page ? 'decky.update.plugin' : 'decky.update.plugin_no_address', { version }));
    }
    if (failure !== undefined) row ??= t('decky.update.title');
    return { row, lines, failure, canApply: this.canApply, page };
  }
}

/** The address as a person types it, and its QR code; undefined when it is not one. */
function pageOf(url: string | undefined): UpdateView['page'] {
  if (url === undefined || !/^https?:\/\/[^\s/]+\S*$/i.test(url)) return undefined;
  try {
    return { url: url.replace(/^https:\/\//i, ''), modules: qrModules(url) };
  } catch {
    return undefined;
  }
}
