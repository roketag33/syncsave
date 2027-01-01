// An emulator shown by hand (ECR-25): the player chooses it, then its folder;
// the Daemon finds the data in it. In the setup, and under the list of games.
import { useEffect, useRef, useState } from 'react';
import type { LocalApi, ScanResult } from '../api/client';
import { DaemonUnreachableError, type Transport } from '../api/transport';
import { errorCode } from '../hooks/useDaemon';
import type { Translate } from '../i18n';
import { programName } from '../model/games';
import catalogFile from '../../../../catalog/v0/catalog.json';
import { setupErrorKey } from './setupErrors';

/** An emulator as the player knows it, with the Adapters that read its saves. */
interface EmulatorFamily {
  name: string;
  adapters: string[];
}

/** The emulators found, one per program. */
export function emulatorFamilies(found: readonly { adapter: string; display_name: string }[]): EmulatorFamily[] {
  const out: EmulatorFamily[] = [];
  for (const e of found) {
    const name = programName(e.display_name);
    const family = out.find((f) => f.name === name);
    if (family) family.adapters.push(e.adapter);
    else out.push({ name, adapters: [e.adapter] });
  }
  return out;
}

/**
 * The emulators the player may point at by hand, one per program, by name:
 * those of the catalogue embedded that this computer runs, then those it received. The
 * Daemon links every Adapter of the program with the one named here.
 */
export function emulatorChoices(
  received: readonly { adapter: string; display_name: string }[],
  platform?: string,
): { adapter: string; name: string }[] {
  // macOS: only the emulators that exist there, which the Daemon sees running.
  const runs = (roots: object) => (platform === 'macos' ? 'darwin' in roots : 'windows' in roots || 'linux' in roots);
  const known = catalogFile.adapters.filter((a) => runs(a.roots)).map((a) => ({ adapter: a.id, display_name: a.display_name }));
  const others = received.filter((e) => !catalogFile.adapters.some((a) => a.id === e.adapter));
  return emulatorFamilies([...known, ...others])
    .map((f) => ({ adapter: f.adapters[0] as string, name: f.name }))
    .sort((a, b) => a.name.localeCompare(b.name));
}

export function EmulatorPicker({
  api,
  transport,
  t,
  onLinked,
  onUnreachable,
}: {
  api: LocalApi;
  transport: Transport;
  t: Translate;
  /** The folder is linked: what the Daemon finds now. */
  /** saves: the folder holds some of this emulator. */
  onLinked: (result: ScanResult, saves: boolean) => Promise<void> | void;
  onUnreachable: () => void;
}) {
  const mounted = useRef(true);
  useEffect(() => {
    mounted.current = true;
    return () => {
      mounted.current = false;
    };
  }, []);
  const [choices, setChoices] = useState<{ adapter: string; name: string }[]>([]);
  const [adapter, setAdapter] = useState('');
  const [error, setError] = useState<string | null>(null);
  const [linking, setLinking] = useState(false);
  useEffect(() => {
    let live = true;
    void Promise.all([
      api.catalog().then(
        (c) => c.new_emulators,
        () => [],
      ),
      transport.appInfo(),
    ]).then(([received, info]) => {
      if (live) setChoices(emulatorChoices(received, info?.platform));
    });
    return () => {
      live = false;
    };
  }, [api, transport]);

  const pickFolder = async () => {
    if (adapter === '' || linking) return;
    setError(null);
    const folder = await transport.pickFolder();
    // A cancelled picker changes nothing.
    if (folder === null || !mounted.current) return;
    setLinking(true);
    try {
      const result = await api.link({ adapter, path: folder });
      if (!mounted.current) return;
      const program = emulatorFamilies(result.emulators).find((f) => f.adapters.includes(adapter));
      const saves = result.saves.some((s) => s.bindings.some((b) => program?.adapters.includes(b.adapter)));
      // Linked all the same: its first save may come later.
      if (!saves) setError('no_save');
      await onLinked(result, saves);
    } catch (err) {
      if (err instanceof DaemonUnreachableError) onUnreachable();
      else if (mounted.current) setError(errorCode(err));
    } finally {
      if (mounted.current) setLinking(false);
    }
  };

  return (
    <div className="setup__picker" data-testid="detection-picker">
      <label className="setup__field">
        <span>{t('desktop.setup.pick_emulator')}</span>
        <select value={adapter} onChange={(e) => setAdapter(e.target.value)} data-testid="pick-emulator">
          <option value="">{t('desktop.setup.pick_emulator_none')}</option>
          {choices.map((c) => (
            <option key={c.adapter} value={c.adapter}>
              {c.name}
            </option>
          ))}
        </select>
      </label>
      <button type="button" className="button button--secondary" onClick={() => void pickFolder()} disabled={adapter === ''} aria-disabled={linking || undefined}>
        {t('desktop.setup.pick_folder')}
      </button>
      <p className="setup__secondary">{t('desktop.setup.pick_or_open')}</p>
      {error !== null ? (
        <p className="setup__error" role="alert" data-testid="link-error">
          {t(error === 'no_save' ? 'desktop.setup.error.no_save' : error === 'invalid_path' ? 'desktop.setup.error.invalid_path' : setupErrorKey(error))}
        </p>
      ) : null}
    </div>
  );
}
