// The first opening of the plugin on a Deck without an account (E05-REQ-61,
// OKR-5): POST /v1/setup/launch once per load of the plugin, which starts the
// measure of the first synchronisation on the monotonic clock of the Daemon
// (E04, setup.go RecordFirstLaunch; the Daemon records it only once and only
// without an account). A failure is ignored in silence.
import type { Backend, StatusResult } from '../backend';
import { guarded } from '../backend';

export class FirstLaunch {
  private readonly backend: Backend;
  private decided = false;

  constructor(backend: Backend) {
    this.backend = backend;
  }

  /** At the load of the plugin: reads the status, then records the launch when needed. */
  async atLoad(): Promise<void> {
    if (this.decided) return;
    const status = await guarded<StatusResult>(() => this.backend.status());
    // An unreachable Daemon (still starting): the panel tries again when it reads the status.
    if (status.ok && status.result) await this.onStatus(status.result);
  }

  /** After a status read: the first one decides, once per load. */
  async onStatus(status: StatusResult): Promise<void> {
    if (this.decided) return;
    this.decided = true;
    if (status.enrolled !== false) return;
    await guarded(() => this.backend.markFirstLaunch());
  }
}
