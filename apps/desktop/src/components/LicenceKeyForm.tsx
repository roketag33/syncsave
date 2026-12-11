// The licence key (story 4.6, ECR-10 and ECR-26, E04-REQ-84, E04-REQ-85):
// one masked field that accepts a pasted key, sent as typed (trimmed only)
// in the JSON body of POST /v1/licence/key; the Service ignores spaces,
// dashes and case (E07-REQ-73). INV-20: the key lives only in the state of
// this field, is cleared once sent, and never goes to a log, a URL, the
// local storage, a toast nor a message shown: errors are catalogue texts.
import { useEffect, useId, useRef, useState } from 'react';
import type { LocalApi } from '../api/client';
import type { components } from '../api/generated/schema';
import { DaemonUnreachableError } from '../api/transport';
import { errorCode } from '../hooks/useDaemon';
import type { Translate } from '../i18n';

export type LicenceKeyResult = components['schemas']['LicenceKeyResult'];

/** Refusals of a licence key with a message of their own. */
export const licenceKeyErrorCodes = [
  'licence_key_invalid',
  'too_many_key_attempts',
  'licence_key_other_account',
  'too_many_accounts',
  'service_unreachable',
] as const;

const licenceKeyErrorKeys: Readonly<Record<(typeof licenceKeyErrorCodes)[number], string>> = {
  licence_key_invalid: 'licence.key_invalid',
  too_many_key_attempts: 'account.key_limit',
  licence_key_other_account: 'account.key_other_account',
  too_many_accounts: 'desktop.setup.error.too_many_accounts',
  service_unreachable: 'desktop.setup.error.service_unreachable',
};

export function licenceKeyErrorKey(code: string): string {
  return (licenceKeyErrorCodes as readonly string[]).includes(code)
    ? licenceKeyErrorKeys[code as (typeof licenceKeyErrorCodes)[number]]
    : 'desktop.licence.key_error';
}

/** The message of an accepted key on a linked Device; none when the caller moves on. */
export function licenceKeyDoneKey(outcome: LicenceKeyResult['outcome']): string | null {
  if (outcome === 'attached') return 'account.done_key_attached';
  if (outcome === 'already_attached') return 'account.done_key_already';
  return null;
}

export function LicenceKeyForm({
  api,
  t,
  onDone,
  onUnreachable,
  beforeSubmit = () => Promise.resolve(),
  focusOnMount = false,
  disabled = false,
  onBusy = () => {},
}: {
  api: LocalApi;
  t: Translate;
  /** The Daemon accepted the key. */
  onDone: (result: LicenceKeyResult) => void | Promise<void>;
  onUnreachable: () => void;
  /** Resolves before the key is sent (the setup records the first launch first). */
  beforeSubmit?: () => Promise<void>;
  /** The field takes the focus when it shows (ECR-27 "Enter a licence key"). */
  focusOnMount?: boolean;
  /** Another request of the page is in flight: the key is not sent. */
  disabled?: boolean;
  /** Told when the key request starts and ends. */
  onBusy?: (busy: boolean) => void;
}) {
  const fieldId = useId();
  const mounted = useRef(true);
  useEffect(() => {
    mounted.current = true;
    return () => {
      mounted.current = false;
    };
  }, []);
  const input = useRef<HTMLInputElement>(null);
  useEffect(() => {
    if (focusOnMount) input.current?.focus();
  }, [focusOnMount]);
  const [key, setKey] = useState('');
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [done, setDone] = useState<string | null>(null);

  const submit = async () => {
    const typed = key.trim();
    if (typed === '' || busy || disabled) return;
    setBusy(true);
    onBusy(true);
    setError(null);
    setDone(null);
    try {
      await beforeSubmit();
      // The key leaves the field as soon as it is sent, whatever the answer.
      const pending = api.enterLicenceKey({ licence_key: typed });
      setKey('');
      const result = await pending;
      if (!mounted.current) return;
      setDone(licenceKeyDoneKey(result.outcome));
      await onDone(result);
    } catch (err) {
      if (err instanceof DaemonUnreachableError) onUnreachable();
      else if (mounted.current) setError(errorCode(err));
    } finally {
      onBusy(false);
      if (mounted.current) {
        setKey('');
        setBusy(false);
      }
    }
  };

  return (
    <form
      className="licence-key"
      data-testid="licence-key-form"
      onSubmit={(e) => {
        e.preventDefault();
        void submit();
      }}
    >
      <label className="setup__field" htmlFor={fieldId}>
        <span>{t('account.key_label')}</span>
      </label>
      <input
        id={fieldId}
        ref={input}
        type="password"
        value={key}
        onChange={(e) => setKey(e.target.value)}
        autoComplete="off"
        autoCorrect="off"
        autoCapitalize="off"
        spellCheck={false}
        maxLength={256}
        data-testid="licence-key-input"
      />
      <button type="submit" className="button button--primary" disabled={busy || disabled || key.trim() === ''}>
        {t('account.key_action')}
      </button>
      <p className="setup__secondary" role="status" data-testid="licence-key-done">
        {busy ? t('desktop.setup.working') : done ? t(done) : ''}
      </p>
      {error !== null ? (
        <p className="setup__error" role="alert" data-testid="licence-key-error">
          {t(licenceKeyErrorKey(error))}
        </p>
      ) : null}
    </form>
  );
}
