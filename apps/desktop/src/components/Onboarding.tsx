// The setup of the application (story 4.5, ECR-10 to ECR-15): account,
// storage, detection and first upload, in four steps. Nothing asks for a
// password, an email address nor a path (INV-20, E04-REQ-55): the account is
// created or joined without input, the folder of an emulator comes from the
// native picker only. The Daemon decides everything that touches a save; a
// save that differs from the account is decided by the player in the cards
// of story 4.2 (INV-3, INV-4, INV-17).
import { useCallback, useEffect, useMemo, useRef, useState } from 'react';
import catalogFile from '../../../../catalog/v0/catalog.json';
import type { ConflictEntry, ConflictsResult, LocalApi, SyncResult } from '../api/client';
import type { components } from '../api/generated/schema';
import { DaemonUnreachableError, type Transport } from '../api/transport';
import { errorCode, type Outcome } from '../hooks/useDaemon';
import { googleOffered, useGoogleDrive } from '../hooks/useGoogleDrive';
import { languages, type Lang, type Translate } from '../i18n';
import { emulatorNames, findEntry, laterRef } from '../model/conflicts';
import { gameLabel, gameNames as namesOfGames, pills, programName, type GameInfo } from '../model/games';
import { causeKey } from '../model/problems';
import { ConflictDialog } from './ConflictDialog';
import { ConflictList } from './ConflictList';
import { LicenceKeyForm } from './LicenceKeyForm';

export type SetupState = components['schemas']['SetupState'];
type JoinStatus = components['schemas']['JoinStatus'];
type ScanResult = components['schemas']['ScanResult'];

/** The steps of the setup and their fixed numbers (E04-REQ-63). */
export type SetupStep = 'welcome' | 'storage' | 'detection' | 'first_sync';
export const stepNumbers: Readonly<Record<SetupStep, number>> = { welcome: 1, storage: 2, detection: 3, first_sync: 4 };
const stepNameKeys: Readonly<Record<SetupStep, string>> = {
  welcome: 'desktop.setup.step_account',
  storage: 'desktop.setup.step_storage',
  detection: 'desktop.setup.step_detection',
  first_sync: 'desktop.setup.step_first_sync',
};
const stepCount = 4;

/** Codes of a refused setup operation that have their own message. */
export const setupErrorCodes = [
  'invalid_server_url',
  'service_unreachable',
  'service_error',
  'storage_not_offered',
  'too_many_accounts',
  'daemon_unreachable',
  'invalid_path',
] as const;

export function setupErrorKey(code: string): string {
  return (setupErrorCodes as readonly string[]).includes(code) ? `desktop.setup.error.${code}` : 'desktop.setup.error.generic';
}

/** Names of the languages, each in its own language (not translated). */
export const languageNames: Readonly<Record<Lang, string>> = { en: 'English', fr: 'Français', es: 'Español' };

/** The step the setup opens at, from the state the Daemon keeps. */
export function stepOf(setup: SetupState): SetupStep {
  if (!setup.enrolled) return 'welcome';
  if (setup.storage_needed) return 'storage';
  return 'detection';
}

/** A countdown as m:ss. */
export function countdown(ms: number): string {
  const total = Math.max(0, Math.ceil(ms / 1000));
  const minutes = Math.floor(total / 60);
  const seconds = total % 60;
  return `${minutes}:${String(seconds).padStart(2, '0')}`;
}

/**
 * The emulators the player may point at by hand, one per program, by name:
 * those of the catalogue embedded that a PC runs, then those it received. The
 * Daemon links every Adapter of the program with the one named here.
 */
export function emulatorChoices(received: readonly { adapter: string; display_name: string }[]): { adapter: string; name: string }[] {
  const known = catalogFile.adapters.filter((a) => 'windows' in a.roots || 'linux' in a.roots).map((a) => ({ adapter: a.id, display_name: a.display_name }));
  const others = received.filter((e) => !catalogFile.adapters.some((a) => a.id === e.adapter));
  return emulatorFamilies([...known, ...others])
    .map((f) => ({ adapter: f.adapters[0] as string, name: f.name }))
    .sort((a, b) => a.name.localeCompare(b.name));
}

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

/** The title of a step: it takes the keyboard focus when the step opens (E04-REQ-20). */
function StepTitle({ id, children }: { id: string; children: string }) {
  const ref = useRef<HTMLHeadingElement>(null);
  useEffect(() => ref.current?.focus(), []);
  return (
    <h2 id={id} tabIndex={-1} ref={ref} className="setup__title">
      {children}
    </h2>
  );
}

/**
 * The world of the site behind the setup: one place per step, from sunset to
 * sunrise, where the traveller walks when the step changes. A picture only.
 */
function Voyage({ step }: { step: SetupStep }) {
  return (
    <div className={`voyage voyage--${step}`} aria-hidden="true">
      <div className="voyage__world">
        <i className="voyage__moon" />
        <i className="voyage__save" />
        <i className="voyage__traveller" />
      </div>
    </div>
  );
}

function ErrorLine({ code, t }: { code: string | null; t: Translate }) {
  if (code === null) return null;
  return (
    <p className="setup__error" role="alert" data-testid="setup-error">
      {t(setupErrorKey(code))}
    </p>
  );
}

export function Onboarding({
  api,
  transport,
  setup,
  t,
  lang,
  onLang,
  onSetup,
  onDone,
  onUnreachable,
  onQuit,
}: {
  api: LocalApi;
  transport: Transport;
  setup: SetupState;
  t: Translate;
  lang: Lang;
  onLang: (lang: Lang) => void;
  /** A new state of the setup, as the Daemon answered it. */
  onSetup: (setup: SetupState) => void;
  /** The setup ended (POST /v1/setup/done): the main window opens on this tab. */
  onDone: (tab: 'devices' | 'games') => void;
  /** The Daemon stopped answering: the window shows the stopped screen. */
  onUnreachable: () => void;
  onQuit?: () => void;
}) {
  const [step, setStep] = useState<SetupStep>(() => stepOf(setup));
  const [games, setGames] = useState<GameInfo[]>([]);

  // The first launch starts the measure of the first upload (E04-REQ-74);
  // a later call changes nothing. The account waits for it: the Daemon
  // records the first launch only on a Device without an account, so an
  // account created first would leave the first upload unmeasured
  // (follow-up review). A failed record lets the account go on.
  const launch = useRef<Promise<void> | null>(null);
  useEffect(() => {
    if (launch.current !== null) return;
    launch.current = api
      .markFirstLaunch()
      .then((next) => onSetup(next))
      .catch((err: unknown) => {
        if (err instanceof DaemonUnreachableError) onUnreachable();
      });
  }, [api, onSetup, onUnreachable]);
  const launchRecorded = useCallback(() => launch.current ?? Promise.resolve(), []);

  /** Reads the setup again after an operation that changed it. */
  const reload = useCallback(async (): Promise<SetupState | null> => {
    try {
      const next = await api.setup();
      onSetup(next);
      return next;
    } catch (err) {
      if (err instanceof DaemonUnreachableError) onUnreachable();
      return null;
    }
  }, [api, onSetup, onUnreachable]);

  let content;
  if (step === 'welcome') {
    content = (
      <WelcomeStep
        api={api}
        setup={setup}
        t={t}
        lang={lang}
        onLang={onLang}
        onSetup={onSetup}
        onQuit={onQuit}
        onUnreachable={onUnreachable}
        beforeAccount={launchRecorded}
        onLinked={async (joined) => {
          const next = await reload();
          if (next === null) return;
          // A Device joined by a code takes the storage of the account over (E04-REQ-66).
          setStep(joined || !next.storage_needed ? 'detection' : 'storage');
        }}
      />
    );
  } else if (step === 'storage') {
    content = (
      <StorageStep
        api={api}
        transport={transport}
        setup={setup}
        t={t}
        onUnreachable={onUnreachable}
        onChosen={(next) => {
          onSetup(next);
          setStep('detection');
        }}
      />
    );
  } else if (step === 'detection') {
    content = (
      <DetectionStep
        api={api}
        transport={transport}
        t={t}
        onUnreachable={onUnreachable}
        onGames={setGames}
        onNext={() => setStep('first_sync')}
      />
    );
  } else {
    content = (
      <FirstSyncStep
        api={api}
        t={t}
        lang={lang}
        games={games}
        onUnreachable={onUnreachable}
        onFinish={async (tab) => {
          try {
            onSetup(await api.finishSetup());
            onDone(tab);
            return null;
          } catch (err) {
            if (err instanceof DaemonUnreachableError) onUnreachable();
            return errorCode(err);
          }
        }}
      />
    );
  }

  return (
    <main className="setup" data-testid="onboarding" data-step={step}>
      <Voyage step={step} />
      <div className="setup__panel">
        <p className="setup__progress" data-testid="setup-progress">
          {t('desktop.setup.step', { step: stepNumbers[step], total: stepCount })} · {t(stepNameKeys[step])}
        </p>
        {content}
      </div>
    </main>
  );
}

/** ECR-10: welcome, language, account created or joined without any input. */
export function WelcomeStep({
  api,
  setup,
  t,
  lang,
  onLang,
  onSetup,
  onLinked,
  onUnreachable,
  onQuit,
  beforeAccount = () => Promise.resolve(),
}: {
  api: LocalApi;
  setup: SetupState;
  t: Translate;
  lang: Lang;
  onLang: (lang: Lang) => void;
  onSetup: (setup: SetupState) => void;
  /** The Device is linked: joined by a code, or the first of a new account. */
  onLinked: (joined: boolean) => Promise<void>;
  onUnreachable: () => void;
  onQuit?: () => void;
  /** Resolves once the first launch is recorded: the account is created or joined after it. */
  beforeAccount?: () => Promise<void>;
}) {
  const mounted = useRef(true);
  useEffect(() => {
    mounted.current = true;
    return () => {
      mounted.current = false;
    };
  }, []);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const [join, setJoin] = useState<JoinStatus | null>(null);
  // The countdown runs on this window from the last expires_in_ms read.
  const [left, setLeft] = useState(0);
  const [consentBusy, setConsentBusy] = useState(false);
  // Story 4.6: the third choice, a licence key (ECR-10, E04-REQ-84).
  const [keyOpen, setKeyOpen] = useState(false);
  // The key request of LicenceKeyForm, in flight: Start and Join wait.
  const [keyBusy, setKeyBusy] = useState(false);

  const fail = useCallback(
    (err: unknown) => {
      if (err instanceof DaemonUnreachableError) onUnreachable();
      else if (mounted.current) setError(errorCode(err));
    },
    [onUnreachable],
  );

  const start = async () => {
    if (busy || keyBusy) return;
    setBusy(true);
    setError(null);
    try {
      await beforeAccount();
      await api.createAccount({});
      if (mounted.current) await onLinked(false);
    } catch (err) {
      fail(err);
    } finally {
      if (mounted.current) setBusy(false);
    }
  };

  const startJoin = async () => {
    if (busy || keyBusy) return;
    setBusy(true);
    setError(null);
    try {
      await beforeAccount();
      const status = await api.startJoin({});
      if (!mounted.current) return;
      setJoin(status);
      setLeft(status.expires_in_ms);
      if (status.state === 'linked') await onLinked(true);
    } catch (err) {
      fail(err);
    } finally {
      if (mounted.current) setBusy(false);
    }
  };

  const cancelJoin = async () => {
    setJoin(null);
    setError(null);
    try {
      await api.cancelJoin();
    } catch (err) {
      fail(err);
    }
  };

  // The wait: GET /v1/join every second; a new code shows alone when it changes.
  const waiting = join?.state === 'waiting';
  useEffect(() => {
    if (!waiting) return;
    let stopped = false;
    const timer = setInterval(() => {
      setLeft((ms) => Math.max(0, ms - 1000));
      void api
        .joinStatus()
        .then(async (status) => {
          if (stopped || !mounted.current) return;
          if (status.state === 'none') {
            setJoin(null);
            return;
          }
          setJoin((current) => {
            if (current?.pairing_code !== status.pairing_code) setLeft(status.expires_in_ms);
            return status;
          });
          if (status.state === 'linked') {
            stopped = true;
            clearInterval(timer);
            await onLinked(true);
          }
        })
        .catch((err: unknown) => {
          if (err instanceof DaemonUnreachableError) {
            stopped = true;
            clearInterval(timer);
            onUnreachable();
          }
        });
    }, 1000);
    return () => {
      stopped = true;
      clearInterval(timer);
    };
  }, [waiting, api, onLinked, onUnreachable]);

  const setConsent = async (consent: boolean) => {
    setConsentBusy(true);
    try {
      const next = await api.setReportsConsent({ consent });
      if (mounted.current) onSetup(next);
    } catch (err) {
      fail(err);
    } finally {
      if (mounted.current) setConsentBusy(false);
    }
  };

  if (waiting && join) {
    return (
      <section className="setup__step" aria-labelledby="setup-join-title">
        <StepTitle id="setup-join-title">{t('desktop.setup.join_title')}</StepTitle>
        <p>{t('desktop.setup.join_body')}</p>
        <p className="setup__code" data-testid="pairing-code" aria-live="polite">
          {join.pairing_code}
        </p>
        <p className="setup__secondary" data-testid="pairing-countdown">
          {t('desktop.setup.join_expires', { time: countdown(left) })}
        </p>
        <p className="setup__secondary" role="status">
          {t('desktop.setup.join_waiting')}
        </p>
        <ErrorLine code={error} t={t} />
        <div className="setup__actions">
          <button type="button" className="button button--secondary" onClick={() => void cancelJoin()}>
            {t('desktop.action.cancel')}
          </button>
        </div>
      </section>
    );
  }

  return (
    <section className="setup__step" aria-labelledby="setup-welcome-title">
      <StepTitle id="setup-welcome-title">{t('desktop.setup.welcome_title')}</StepTitle>
      <div>
        <p>{t('desktop.setup.welcome_body')}</p>
        <p className="setup__secondary">{t('account.no_password')}</p>
      </div>
      <label className="setup__field setup__language">
        <span>{t('desktop.setup.language')}</span>
        <select value={lang} onChange={(e) => onLang(e.target.value as Lang)} data-testid="setup-language">
          {languages.map((l) => (
            <option key={l} value={l} lang={l}>
              {languageNames[l]}
            </option>
          ))}
        </select>
      </label>
      <ul className="setup__choices">
        <li>
          <button
            type="button"
            className="button button--primary"
            onClick={() => void start()}
            aria-disabled={busy || keyBusy || undefined}
            aria-describedby="setup-start-hint"
          >
            {t('account.start')}
          </button>
          <p id="setup-start-hint" className="setup__secondary">
            {t('desktop.setup.start_hint')}
          </p>
        </li>
        <li>
          <button
            type="button"
            className="button button--secondary"
            onClick={() => void startJoin()}
            aria-disabled={busy || keyBusy || undefined}
            aria-describedby="setup-join-hint"
          >
            {t('account.join')}
          </button>
          <p id="setup-join-hint" className="setup__secondary">
            {t('desktop.setup.join_hint')}
          </p>
        </li>
        <li>
          <button
            type="button"
            className="button button--secondary"
            onClick={() => {
              if (busy || keyBusy) return;
              setKeyOpen((open) => !open);
            }}
            aria-expanded={keyOpen}
            aria-disabled={busy || keyBusy || undefined}
            aria-describedby="setup-key-hint"
            data-testid="setup-key"
          >
            {t('account.key')}
          </button>
          <p id="setup-key-hint" className="setup__secondary">
            {t('desktop.setup.key_hint')}
          </p>
        </li>
      </ul>
      {keyOpen ? (
        <LicenceKeyForm
          api={api}
          t={t}
          focusOnMount
          beforeSubmit={beforeAccount}
          disabled={busy}
          onBusy={setKeyBusy}
          onUnreachable={onUnreachable}
          onDone={async (result) => {
            // A new account, or the account the key is attached to (joined:
            // its storage is taken over): the setup goes on as the Daemon says.
            if (mounted.current) await onLinked(result.outcome === 'joined');
          }}
        />
      ) : null}
      <p className="setup__secondary" role="status">
        {busy ? t('desktop.setup.working') : ''}
      </p>
      <ErrorLine code={error} t={t} />
      <label className="setup__consent">
        <input
          type="checkbox"
          checked={setup.reports_consent}
          disabled={consentBusy}
          onChange={(e) => void setConsent(e.target.checked)}
          data-testid="setup-consent"
        />
        <span>{t('desktop.setup.consent')}</span>
      </label>
      {onQuit ? (
        <button type="button" className="button button--ghost" onClick={onQuit}>
          {t('desktop.action.quit')}
        </button>
      ) : null}
    </section>
  );
}

/** ECR-11: where the saves are kept; only the storages the Daemon offers can be chosen. */
export function StorageStep({
  api,
  transport,
  setup,
  t,
  onChosen,
  onUnreachable,
}: {
  api: LocalApi;
  transport: Transport;
  setup: SetupState;
  t: Translate;
  onChosen: (setup: SetupState) => void;
  onUnreachable: () => void;
}) {
  const mounted = useRef(true);
  useEffect(() => {
    mounted.current = true;
    return () => {
      mounted.current = false;
    };
  }, []);
  const [busy, setBusy] = useState(false);
  const [error, setError] = useState<string | null>(null);
  const offered = (setup.storage_kinds as readonly string[]).includes('service');
  const choose = async () => {
    if (busy) return;
    setBusy(true);
    setError(null);
    try {
      const next = await api.chooseStorage({ kind: 'service' });
      if (mounted.current) onChosen(next);
    } catch (err) {
      if (err instanceof DaemonUnreachableError) onUnreachable();
      else if (mounted.current) setError(errorCode(err));
    } finally {
      if (mounted.current) setBusy(false);
    }
  };
  // Google Drive shows only when the Service offers it (story 8.2,
  // E08-REQ-47); it is connected in the browser, then the setup goes on.
  const [google, setGoogle] = useState(false);
  useEffect(() => {
    let live = true;
    api.storageStatus().then(
      (status) => {
        if (live) setGoogle(googleOffered(status));
      },
      () => {
        // Not known: the card stays hidden.
      },
    );
    return () => {
      live = false;
    };
  }, [api]);
  const drive = useGoogleDrive({
    api,
    transport,
    onUnreachable,
    onConnected: () => {
      api.setup().then(
        (next) => {
          if (mounted.current) onChosen(next);
        },
        (err: unknown) => {
          if (err instanceof DaemonUnreachableError) onUnreachable();
          else if (mounted.current) setError(errorCode(err));
        },
      );
    },
  });
  // Assumption to confirm: until the connection screen of story 4.6 exists,
  // "Your storage" stays inactive; Dropbox comes later (story 8.5).
  const inactive = [
    { id: 'own', label: 'desktop.setup.storage_own', note: 'desktop.setup.storage_own_note' },
    { id: 'dropbox', label: 'desktop.setup.storage_dropbox', note: 'storage.later' },
  ];
  return (
    <section className="setup__step" aria-labelledby="setup-storage-title">
      <StepTitle id="setup-storage-title">{t('desktop.setup.storage_title')}</StepTitle>
      <ul className="setup__cards">
        <li>
          <button
            type="button"
            className="setup__card"
            data-testid="storage-service"
            disabled={!offered}
            aria-disabled={busy || undefined}
            onClick={() => void choose()}
          >
            <span className="setup__card-title">{t('desktop.setup.storage_service')}</span>
            <span className="setup__secondary">{t('desktop.setup.storage_service_body')}</span>
          </button>
        </li>
        {google ? (
          <li>
            <button
              type="button"
              className="setup__card"
              data-testid="storage-gdrive"
              aria-disabled={busy || drive.busy || undefined}
              onClick={() => {
                if (!busy && !drive.busy) void drive.start();
              }}
            >
              <span className="setup__card-title">{t('desktop.setup.storage_gdrive')}</span>
              <span className="setup__secondary">
                {drive.waiting ? t('desktop.setup.storage_gdrive_again') : t('desktop.setup.storage_gdrive_body')}
              </span>
            </button>
          </li>
        ) : null}
        {inactive.map((card) => (
          <li key={card.id}>
            <button type="button" className="setup__card" disabled data-testid={`storage-${card.id}`}>
              <span className="setup__card-title">{t(card.label)}</span>
              <span className="setup__secondary">{t(card.note)}</span>
            </button>
          </li>
        ))}
      </ul>
      <p className="setup__secondary" role="status">
        {busy ? t('desktop.setup.storage_testing') : drive.waiting ? t('desktop.setup.storage_gdrive_waiting') : ''}
      </p>
      <ErrorLine code={error ?? drive.error} t={t} />
    </section>
  );
}

/** ECR-12, ECR-13, ECR-25: the emulators found, the games to confirm, an emulator shown by hand. */
export function DetectionStep({
  api,
  transport,
  t,
  onGames,
  onNext,
  onUnreachable,
}: {
  api: LocalApi;
  transport: Transport;
  t: Translate;
  onGames: (games: GameInfo[]) => void;
  onNext: () => void;
  onUnreachable: () => void;
}) {
  const mounted = useRef(true);
  useEffect(() => {
    mounted.current = true;
    return () => {
      mounted.current = false;
    };
  }, []);
  const [scan, setScan] = useState<ScanResult | null>(null);
  const [games, setGames] = useState<GameInfo[]>([]);
  const [scanError, setScanError] = useState<string | null>(null);
  const [scanning, setScanning] = useState(true);
  const [manual, setManual] = useState(false);
  const [choices, setChoices] = useState<{ adapter: string; name: string }[] | null>(null);
  const [adapter, setAdapter] = useState('');
  const [linkError, setLinkError] = useState<string | null>(null);
  const [linking, setLinking] = useState(false);

  const fail = useCallback(
    (err: unknown, set: (code: string) => void) => {
      if (err instanceof DaemonUnreachableError) onUnreachable();
      else if (mounted.current) set(errorCode(err));
    },
    [onUnreachable],
  );

  const loadGames = useCallback(async () => {
    const list = (await api.games()).games;
    if (!mounted.current) return;
    setGames(list);
    onGames(list);
  }, [api, onGames]);

  const runScan = useCallback(async () => {
    try {
      const result = await api.scan();
      if (!mounted.current) return;
      setScan(result);
      await loadGames();
    } catch (err) {
      fail(err, setScanError);
    } finally {
      if (mounted.current) setScanning(false);
    }
  }, [api, loadGames, fail]);

  const started = useRef(false);
  useEffect(() => {
    if (started.current) return;
    started.current = true;
    void runScan();
  }, [runScan]);

  const noneFound = scan !== null && scan.emulators.length === 0;
  const showPicker = noneFound || manual;
  // The emulators to choose from, read once when the picker shows.
  useEffect(() => {
    if (!showPicker || choices !== null) return;
    void api
      .catalog()
      .then((c) => {
        if (mounted.current) setChoices(emulatorChoices(c.new_emulators));
      })
      .catch(() => {
        if (mounted.current) setChoices(emulatorChoices([]));
      });
  }, [showPicker, choices, api]);

  const pickFolder = async () => {
    if (adapter === '' || linking) return;
    setLinkError(null);
    const folder = await transport.pickFolder();
    // A cancelled picker changes nothing.
    if (folder === null || !mounted.current) return;
    setLinking(true);
    try {
      const result = await api.link({ adapter, path: folder });
      if (!mounted.current) return;
      setScan(result);
      setManual(false);
      await loadGames();
    } catch (err) {
      fail(err, setLinkError);
    } finally {
      if (mounted.current) setLinking(false);
    }
  };

  const active = games.filter((g) => g.status !== 'ignored');
  // Only a Game whose save is held needs an answer. One whose name alone is
  // missing is known by its id: its save leaves without a question, and the
  // player may name it.
  const toConfirm = active.filter((g) => g.held);
  const found = active.filter((g) => !g.held);
  const emulators = emulatorFamilies(scan?.emulators ?? []);
  const emulatorsOf = (g: GameInfo) => emulators.filter((e) => e.adapters.some((id) => g.adapters.includes(id)));

  return (
    <section className="setup__step" aria-labelledby="setup-detection-title">
      <StepTitle id="setup-detection-title">{t('desktop.setup.detection_title')}</StepTitle>
      <p className="setup__secondary">{t('detection.never')}</p>
      {scanning ? (
        <p role="status" data-testid="detection-scanning">
          {t('desktop.setup.detecting')}
        </p>
      ) : null}
      {scanError !== null ? (
        <div>
          <p role="alert">{t('desktop.setup.scan_failed')}</p>
          <button
            type="button"
            className="button button--secondary"
            onClick={() => {
              setScanning(true);
              setScanError(null);
              void runScan();
            }}
          >
            {t('desktop.action.retry')}
          </button>
        </div>
      ) : null}
      {scan !== null && scan.emulators.length > 0 ? (
        <>
          <p data-testid="detection-found">{t('detection.found', { n: emulators.length, m: active.length })}</p>
          <ul className="setup__emulators" data-testid="detection-emulators">
            {emulators.map((e) => (
              <li key={e.name}>
                {t('desktop.setup.emulator_games', { name: e.name, n: active.filter((g) => emulatorsOf(g).includes(e)).length })}
              </li>
            ))}
          </ul>
          {found.length > 0 ? (
            <ul className="setup__games" data-testid="detection-games">
              {found.map((g) => (
                <FoundGame
                  key={`${g.system}/${g.ref}`}
                  game={g}
                  emulators={emulatorsOf(g).map((e) => e.name)}
                  api={api}
                  t={t}
                  onDone={() => void loadGames().catch((err: unknown) => fail(err, setScanError))}
                  onUnreachable={onUnreachable}
                />
              ))}
            </ul>
          ) : null}
        </>
      ) : null}
      {noneFound ? <p data-testid="detection-none">{t('desktop.setup.none_found')}</p> : null}
      {toConfirm.length > 0 ? (
        <div className="setup__confirm" data-testid="detection-to-confirm">
          <p>{t('desktop.setup.to_confirm', { n: toConfirm.length })}</p>
          <ul className="setup__list">
            {toConfirm.map((g) => (
              <ConfirmRow
                key={`${g.system}/${g.ref}`}
                game={g}
                api={api}
                t={t}
                onDone={() => void loadGames().catch((err: unknown) => fail(err, setScanError))}
                onUnreachable={onUnreachable}
              />
            ))}
          </ul>
        </div>
      ) : null}
      {showPicker ? (
        <div className="setup__picker" data-testid="detection-picker">
          <label className="setup__field">
            <span>{t('desktop.setup.pick_emulator')}</span>
            <select value={adapter} onChange={(e) => setAdapter(e.target.value)} data-testid="pick-emulator">
              <option value="">{t('desktop.setup.pick_emulator_none')}</option>
              {(choices ?? []).map((c) => (
                <option key={c.adapter} value={c.adapter}>
                  {c.name}
                </option>
              ))}
            </select>
          </label>
          <button
            type="button"
            className="button button--secondary"
            onClick={() => void pickFolder()}
            disabled={adapter === ''}
            aria-disabled={linking || undefined}
          >
            {t('desktop.setup.pick_folder')}
          </button>
          {linkError !== null ? (
            <p className="setup__error" role="alert" data-testid="link-error">
              {t(linkError === 'invalid_path' ? 'desktop.setup.error.invalid_path' : setupErrorKey(linkError))}
            </p>
          ) : null}
        </div>
      ) : null}
      {scan !== null && !showPicker ? (
        <button type="button" className="link-button" onClick={() => setManual(true)}>
          {t('desktop.setup.missing')}
        </button>
      ) : null}
      <div className="setup__actions">
        <button type="button" className="button button--primary" onClick={onNext} disabled={scan === null}>
          {t('desktop.setup.continue')}
        </button>
      </div>
    </section>
  );
}

/** The two answers about a Game, sent once at a time. */
function useGameAnswer(api: LocalApi, game: GameInfo, onDone: () => void, onUnreachable: () => void) {
  const mounted = useRef(true);
  useEffect(() => {
    mounted.current = true;
    return () => {
      mounted.current = false;
    };
  }, []);
  const [failed, setFailed] = useState(false);
  const [busy, setBusy] = useState(false);
  const act = async (call: () => Promise<unknown>) => {
    if (busy) return;
    setBusy(true);
    setFailed(false);
    try {
      await call();
      if (mounted.current) onDone();
    } catch (err) {
      if (err instanceof DaemonUnreachableError) onUnreachable();
      else if (mounted.current) setFailed(true);
    } finally {
      if (mounted.current) setBusy(false);
    }
  };
  const ref = { system: game.system, ref: game.ref };
  return {
    failed,
    confirm: (name?: string) => act(() => api.confirmGame(name === undefined ? ref : { ...ref, name })),
    ignore: () => act(() => api.ignoreGame(ref)),
  };
}

/** The name the player gives to a Game. */
function NameForm({ t, onName }: { t: Translate; onName: (name: string) => void }) {
  const [name, setName] = useState('');
  return (
    <form
      className="setup__field"
      onSubmit={(e) => {
        e.preventDefault();
        if (name.trim() !== '') onName(name.trim());
      }}
    >
      <label className="setup__name">
        <span>{t('desktop.setup.confirm_other_name')}</span>
        <input type="text" value={name} onChange={(e) => setName(e.target.value)} maxLength={128} autoComplete="off" />
      </label>
      <button type="submit" className="button button--secondary" disabled={name.trim() === ''}>
        {t('desktop.setup.confirm_send')}
      </button>
    </form>
  );
}

function AnswerFailed({ t }: { t: Translate }) {
  return (
    <p className="setup__error" role="alert">
      {t('desktop.setup.error.generic')}
    </p>
  );
}

interface GameRowProps {
  game: GameInfo;
  api: LocalApi;
  t: Translate;
  onDone: () => void;
  onUnreachable: () => void;
}

/** A Game found, with its emulators; without a name, the player may give one. */
function FoundGame({ game, emulators, api, t, onDone, onUnreachable }: GameRowProps & { emulators: readonly string[] }) {
  const [naming, setNaming] = useState(false);
  const { failed, confirm } = useGameAnswer(api, game, onDone, onUnreachable);
  return (
    <li className="setup__game" data-testid="found-game" data-ref={game.ref}>
      <span className="setup__game-name">{game.name ?? t('desktop.games.unnamed', { title_id: game.ref })}</span>
      <span className="setup__secondary">{emulators.join(', ')}</span>
      {!game.name && !naming ? (
        <button type="button" className="link-button" onClick={() => setNaming(true)}>
          {t('desktop.setup.give_name')}
        </button>
      ) : null}
      {!game.name && naming ? <NameForm t={t} onName={(name) => void confirm(name)} /> : null}
      {failed ? <AnswerFailed t={t} /> : null}
    </li>
  );
}

/** The question of a Game whose name alone is unknown; any other message is a cause no answer lifts. */
const unknownTitleKey = 'catalog.unknown_title';

/** A held Game (ECR-25): yes, another game named by the player, or leave it aside. */
function ConfirmRow({ game, api, t, onDone, onUnreachable }: GameRowProps) {
  const [other, setOther] = useState(false);
  const { failed, confirm, ignore } = useGameAnswer(api, game, onDone, onUnreachable);
  const cause = game.message && game.message.key !== unknownTitleKey ? game.message : null;
  let question;
  if (cause) question = t(cause.key, cause.args);
  else if (game.name) question = t('desktop.setup.is_it', { name: game.name });
  else question = t('desktop.setup.which_game', { ref: game.ref });
  return (
    <li className="setup__confirm-row" data-testid="confirm-row" data-ref={game.ref}>
      <p>{question}</p>
      {!cause && (other || !game.name) ? <NameForm t={t} onName={(name) => void confirm(name)} /> : null}
      <div className="setup__actions">
        {!cause && game.name && !other ? (
          <>
            <button type="button" className="button button--secondary" onClick={() => void confirm()}>
              {t('desktop.setup.confirm_yes')}
            </button>
            <button type="button" className="button button--secondary" onClick={() => setOther(true)}>
              {t('desktop.setup.confirm_other')}
            </button>
          </>
        ) : null}
        <button type="button" className="button button--ghost" onClick={() => void ignore()}>
          {t('desktop.setup.confirm_ignore')}
        </button>
      </div>
      {failed ? <AnswerFailed t={t} /> : null}
    </li>
  );
}

/** ECR-14, ECR-15: the first upload, the saves to decide, then success. */
export function FirstSyncStep({
  api,
  t,
  lang,
  games,
  onFinish,
  onUnreachable,
}: {
  api: LocalApi;
  t: Translate;
  lang: Lang;
  games: readonly GameInfo[];
  /** Ends the setup; resolves to the code of a refusal, or null. */
  onFinish: (tab: 'devices' | 'games') => Promise<string | null>;
  onUnreachable: () => void;
}) {
  const mounted = useRef(true);
  useEffect(() => {
    mounted.current = true;
    return () => {
      mounted.current = false;
    };
  }, []);
  const [result, setResult] = useState<SyncResult | null>(null);
  const [syncError, setSyncError] = useState<string | null>(null);
  const [reached, setReached] = useState(false);
  const [conflicts, setConflicts] = useState<ConflictsResult | null>(null);
  const [conflictsError, setConflictsError] = useState<string | null>(null);
  const [postponed, setPostponed] = useState<readonly string[]>([]);
  const [open, setOpen] = useState<ConflictEntry | null>(null);
  const [trial, setTrial] = useState(false);
  const [emulators, setEmulators] = useState<ReadonlyMap<string, string>>(new Map());
  const [finishError, setFinishError] = useState<string | null>(null);
  const [finishing, setFinishing] = useState(false);
  const names = useMemo(() => namesOfGames(games), [games]);

  const loadConflicts = useCallback(async () => {
    try {
      const list = await api.conflicts();
      if (mounted.current) {
        setConflicts(list);
        setConflictsError(null);
      }
    } catch (err) {
      if (err instanceof DaemonUnreachableError) onUnreachable();
      else if (mounted.current) setConflictsError(errorCode(err));
    }
  }, [api, onUnreachable]);

  const run = useCallback(async () => {
    try {
      const res = await api.sync();
      if (!mounted.current) return;
      // Success only once the Daemon records the Service reached
      // (first_sync_done): an offline run leaves the saves on the device.
      const state = await api.setup();
      if (!mounted.current) return;
      setReached(state.first_sync_done);
      setResult(res);
      await loadConflicts();
    } catch (err) {
      if (err instanceof DaemonUnreachableError) onUnreachable();
      else if (mounted.current) setSyncError(errorCode(err));
      return;
    }
    // The trial hint and emulator names are extras: a failed read is not a
    // failed upload.
    try {
      const status = await api.status();
      if (mounted.current) {
        setTrial(status.licence?.licence_state === 'trial');
        setEmulators(emulatorNames(status));
      }
    } catch (err) {
      if (err instanceof DaemonUnreachableError) onUnreachable();
    }
  }, [api, loadConflicts, onUnreachable]);

  const started = useRef(false);
  useEffect(() => {
    if (started.current) return;
    started.current = true;
    void run();
  }, [run]);

  const keyId = (key: { system: string; title_id: string }) => `${key.system}/${key.title_id}`;
  // A local-only Conflict has an empty conflict_id: fall back to its key.
  const entryId = (e: ConflictEntry) => e.conflict_id || keyId(e.key);
  // The Conflicts still to decide before success (E04-REQ-78): "Later"
  // keeps a Conflict open and lets the setup end.
  const pending = (conflicts?.conflicts ?? []).filter((e) => !e.postponed && !postponed.includes(entryId(e)));
  const saved = new Set(
    (result?.items ?? []).filter((i) => i.state === 'up_to_date' && i.key).map((i) => keyId(i.key as { system: string; title_id: string })),
  ).size;
  const done = result !== null && conflicts !== null && pending.length === 0;

  const finish = async (tab: 'devices' | 'games') => {
    if (finishing) return;
    setFinishing(true);
    setFinishError(null);
    const code = await onFinish(tab);
    if (mounted.current) {
      setFinishing(false);
      setFinishError(code);
    }
  };

  let body;
  if (syncError !== null) {
    body = (
      <div data-testid="first-sync-failed">
        <p role="alert">{t('desktop.setup.sync_failed')}</p>
        <p className="setup__secondary">{t(causeKey(syncError))}</p>
        <button
          type="button"
          className="button button--secondary"
          onClick={() => {
            setSyncError(null);
            setResult(null);
            void run();
          }}
        >
          {t('desktop.action.retry')}
        </button>
      </div>
    );
  } else if (result === null) {
    body = (
      <>
        <p role="status" data-testid="first-sync-running">
          {t('desktop.setup.syncing')}
        </p>
        <ul className="setup__list">
          {games
            .filter((g) => g.status !== 'ignored' && g.key)
            .map((g) => (
              <li key={`${g.system}/${g.ref}`} data-state="syncing">
                {g.key ? gameLabel(names, g.key, t) : g.ref} · {t(pills.syncing.labelKey)}
              </li>
            ))}
        </ul>
      </>
    );
  } else if (!done) {
    body = (
      <div data-testid="first-sync-conflicts">
        <p>{t('desktop.setup.conflicts')}</p>
        <ConflictList
          conflicts={conflicts === null ? null : { ...conflicts, conflicts: pending }}
          error={conflictsError}
          loading={false}
          t={t}
          gameNames={names}
          onRetry={() => void loadConflicts()}
          onDecide={(entry) => setOpen(entry)}
        />
      </div>
    );
  } else if (!reached) {
    body = (
      <div data-testid="first-sync-not-reached">
        <p role="alert">{t('desktop.setup.not_reached')}</p>
        <button
          type="button"
          className="button button--secondary"
          onClick={() => {
            setResult(null);
            void run();
          }}
        >
          {t('desktop.action.retry')}
        </button>
      </div>
    );
  } else {
    body = (
      <div data-testid="first-sync-done">
        <p className="setup__done">{t('first_sync.done')}</p>
        <p>{t('desktop.setup.saves_count', { n: saved })}</p>
        <ul className="setup__list">
          {result.items
            .filter((i) => i.key)
            .map((i) => (
              <li key={`${i.adapter}/${i.key?.title_id ?? ''}`} data-state={i.state}>
                {i.key ? gameLabel(names, i.key, t) : ''} · {t(pills[i.state].labelKey)}
              </li>
            ))}
        </ul>
        {trial ? <p className="setup__hint">{t('account.trial_hint')}</p> : null}
        <div className="setup__actions">
          <button type="button" className="button button--primary" onClick={() => void finish('devices')}>
            {t('desktop.setup.add_device')}
          </button>
          <button type="button" className="button button--secondary" onClick={() => void finish('games')}>
            {t('desktop.setup.view_games')}
          </button>
        </div>
        <ErrorLine code={finishError} t={t} />
      </div>
    );
  }

  let dialog = null;
  if (open) {
    const entry = findEntry(conflicts?.conflicts, open.key) ?? open;
    dialog = (
      <ConflictDialog
        entry={entry}
        offline={conflicts?.offline ?? false}
        t={t}
        lang={lang}
        names={emulators}
        gameNames={names}
        onLater={() => {
          // "Later" keeps the Conflict open (INV-18).
          setOpen(null);
          setPostponed((list) => [...list, entryId(entry)]);
          const ref = laterRef(entry);
          if (ref !== null) void api.later({ ref }).catch(() => undefined);
        }}
        onClose={() => {
          setOpen(null);
          void loadConflicts();
        }}
        onResolve={async (versionId, keepBoth): Promise<Outcome<unknown>> => {
          try {
            const value = await api.resolve(keepBoth ? { version: versionId, keep_both: true } : { version: versionId });
            if (mounted.current) {
              setOpen(null);
              await loadConflicts();
            }
            return { ok: true, value };
          } catch (err) {
            if (err instanceof DaemonUnreachableError) onUnreachable();
            else void loadConflicts();
            return { ok: false, code: errorCode(err) };
          }
        }}
      />
    );
  }

  return (
    <section className="setup__step" aria-labelledby="setup-first-sync-title">
      <StepTitle id="setup-first-sync-title">{t('desktop.setup.first_sync_title')}</StepTitle>
      {body}
      {dialog}
    </section>
  );
}
