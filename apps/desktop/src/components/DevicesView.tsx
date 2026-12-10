// The Devices tab (ECR-21, story 4.5, E04-REQ-81 to E04-REQ-83): the
// Devices of the account with their name, type, last activity (Service
// clock) and state; rename, remove (no save is deleted) and link a new
// Device with the code it shows (INV-20).
import { useCallback, useEffect, useRef, useState } from 'react';
import type { LocalApi } from '../api/client';
import type { components } from '../api/generated/schema';
import { DaemonUnreachableError } from '../api/transport';
import { errorCode } from '../hooks/useDaemon';
import type { Translate } from '../i18n';
import { formatDate } from '../model/conflicts';

type DeviceItem = components['schemas']['DeviceItem'];

/** Device types with a name of their own in desktop.json. */
export const deviceTypes = ['pc', 'steam_deck', 'handheld', 'android', 'web'] as const;

export function deviceTypeKey(type: string): string {
  return (deviceTypes as readonly string[]).includes(type) ? `desktop.devices.type.${type}` : 'desktop.devices.type.other';
}

/** Refusals of the account operations that have their own message. */
export const deviceErrorCodes = [
  'pairing_code_invalid',
  'pairing_code_expired',
  'pairing_code_used',
  'too_many_code_attempts',
  'too_many_pairings',
  'current_device',
  'device_not_found',
  'unknown_device',
  'invalid_request',
  'service_unreachable',
  'not_enrolled',
] as const;

export function deviceErrorKey(code: string): string {
  return (deviceErrorCodes as readonly string[]).includes(code) ? `desktop.devices.error.${code}` : 'desktop.devices.error.generic';
}

export function DevicesView({
  api,
  t,
  lang,
  trialHint,
  onUnreachable,
}: {
  api: LocalApi;
  t: Translate;
  lang: string;
  /** During the trial: the account lives on the linked Devices (R-10). */
  trialHint: boolean;
  onUnreachable: () => void;
}) {
  const mounted = useRef(true);
  useEffect(() => {
    mounted.current = true;
    return () => {
      mounted.current = false;
    };
  }, []);
  const [devices, setDevices] = useState<DeviceItem[] | null>(null);
  const [loadError, setLoadError] = useState<string | null>(null);
  const [notice, setNotice] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [code, setCode] = useState('');
  const [busy, setBusy] = useState(false);
  const title = useRef<HTMLHeadingElement>(null);
  useEffect(() => title.current?.focus(), []);

  const fail = useCallback(
    (err: unknown) => {
      if (err instanceof DaemonUnreachableError) onUnreachable();
      else if (mounted.current) setError(errorCode(err));
    },
    [onUnreachable],
  );

  const load = useCallback(async () => {
    try {
      const list = await api.devices();
      if (mounted.current) {
        setDevices(list.devices ?? []);
        setLoadError(null);
      }
    } catch (err) {
      if (err instanceof DaemonUnreachableError) onUnreachable();
      else if (mounted.current) setLoadError(errorCode(err));
    }
  }, [api, onUnreachable]);

  // The first read; load() reads again after a change.
  useEffect(() => {
    let live = true;
    api.devices().then(
      (list) => {
        if (!live) return;
        setDevices(list.devices ?? []);
        setLoadError(null);
      },
      (err: unknown) => {
        if (!live) return;
        if (err instanceof DaemonUnreachableError) onUnreachable();
        else setLoadError(errorCode(err));
      },
    );
    return () => {
      live = false;
    };
  }, [api, onUnreachable]);

  const run = async (call: () => Promise<string | null>) => {
    if (busy) return;
    setBusy(true);
    setError(null);
    setNotice(null);
    try {
      const message = await call();
      if (mounted.current) setNotice(message);
      await load();
    } catch (err) {
      fail(err);
    } finally {
      if (mounted.current) setBusy(false);
    }
  };

  const active = (devices ?? []).filter((d) => d.state === 'active');

  return (
    <section className="devices" aria-labelledby="devices-title" data-testid="devices-view">
      <h2 id="devices-title" tabIndex={-1} ref={title}>
        {t('desktop.devices.title')}
      </h2>
      {trialHint && active.length <= 1 ? <p className="setup__hint">{t('account.trial_hint')}</p> : null}
      {devices === null && loadError === null ? <p role="status">{t('desktop.games.loading')}</p> : null}
      {loadError !== null ? (
        <div>
          <p role="alert">{t('desktop.devices.load_error')}</p>
          <button type="button" className="button button--secondary" onClick={() => void load()}>
            {t('desktop.action.retry')}
          </button>
        </div>
      ) : null}
      {devices !== null ? (
        <ul className="devices__list">
          {devices.map((d) => (
            <DeviceRow
              key={d.device_id}
              device={d}
              t={t}
              lang={lang}
              busy={busy}
              onRename={(name) =>
                void run(async () => {
                  await api.renameDevice({ device: d.device_id, name });
                  return t('desktop.devices.renamed', { name });
                })
              }
              onRemove={() =>
                void run(async () => {
                  const res = await api.removeDevice({ device: d.device_id });
                  const done = t('desktop.devices.removed', { name: d.name });
                  return res.storage_notice ? `${done} ${t('desktop.devices.storage_notice')}` : done;
                })
              }
            />
          ))}
        </ul>
      ) : null}
      <form
        className="devices__add"
        onSubmit={(e) => {
          e.preventDefault();
          const typed = code.trim();
          if (typed === '') return;
          void run(async () => {
            const res = await api.pair({ pairing_code: typed });
            if (mounted.current) setCode('');
            return t('desktop.devices.approved', { name: res.device_name });
          });
        }}
      >
        <h3>{t('desktop.devices.add_title')}</h3>
        <p className="setup__secondary">{t('desktop.devices.add_body')}</p>
        <label className="setup__field">
          <span>{t('desktop.devices.code_label')}</span>
          <input
            type="text"
            value={code}
            onChange={(e) => setCode(e.target.value)}
            autoComplete="off"
            spellCheck={false}
            maxLength={16}
            data-testid="pairing-input"
          />
        </label>
        <button type="submit" className="button button--primary" disabled={code.trim() === ''} aria-disabled={busy || undefined}>
          {t('desktop.devices.approve')}
        </button>
      </form>
      <p role="status" data-testid="devices-notice">
        {notice ?? ''}
      </p>
      {error !== null ? (
        <p className="setup__error" role="alert" data-testid="devices-error">
          {t(deviceErrorKey(error))}
        </p>
      ) : null}
    </section>
  );
}

function DeviceRow({
  device,
  t,
  lang,
  busy,
  onRename,
  onRemove,
}: {
  device: DeviceItem;
  t: Translate;
  lang: string;
  busy: boolean;
  onRename: (name: string) => void;
  onRemove: () => void;
}) {
  const [renaming, setRenaming] = useState(false);
  const [name, setName] = useState(device.name);
  const [confirming, setConfirming] = useState(false);
  const seen = formatDate(device.last_seen_at, lang);
  const removed = device.state === 'removed';
  return (
    <li className="devices__row" data-testid="device-row" data-state={device.state} data-current={device.current || undefined}>
      <p className="devices__name">
        {device.name}
        {device.current ? <span className="devices__tag"> · {t('desktop.devices.current')}</span> : null}
      </p>
      <p className="setup__secondary">
        {t(deviceTypeKey(device.type))} · {seen ? t('desktop.devices.last_seen', { date: seen }) : t('desktop.devices.never_seen')} ·{' '}
        {t(removed ? 'desktop.devices.state_removed' : 'desktop.devices.state_active')}
      </p>
      {!removed ? (
        <div className="setup__actions">
          <button type="button" className="button button--ghost" onClick={() => setRenaming((r) => !r)}>
            {t('desktop.devices.rename')}
          </button>
          {!device.current ? (
            <button type="button" className="button button--ghost" onClick={() => setConfirming(true)}>
              {t('desktop.devices.remove')}
            </button>
          ) : null}
        </div>
      ) : null}
      {renaming ? (
        <form
          className="setup__field"
          onSubmit={(e) => {
            e.preventDefault();
            const typed = name.trim();
            if (typed === '' || busy) return;
            setRenaming(false);
            onRename(typed);
          }}
        >
          <label>
            <span>{t('desktop.devices.rename_label')}</span>
            <input type="text" value={name} onChange={(e) => setName(e.target.value)} maxLength={64} autoComplete="off" />
          </label>
          <button type="submit" className="button button--secondary" disabled={name.trim() === ''}>
            {t('desktop.devices.save')}
          </button>
        </form>
      ) : null}
      {confirming ? (
        <div className="devices__confirm" role="group" aria-label={t('desktop.devices.remove')}>
          <p>{t('desktop.devices.remove_confirm', { name: device.name })}</p>
          <button
            type="button"
            className="button button--secondary"
            onClick={() => {
              setConfirming(false);
              onRemove();
            }}
          >
            {t('desktop.devices.remove')}
          </button>
          <button type="button" className="button button--ghost" onClick={() => setConfirming(false)}>
            {t('desktop.action.cancel')}
          </button>
        </div>
      ) : null}
    </li>
  );
}
