// Component tests of the setup (story 4.5, ECR-10 to ECR-15) against an
// in-memory Daemon: the welcome without any field to type a password, an
// email address or a path (E04-REQ-54, E04-REQ-55, INV-20), the account
// created or joined (E04-REQ-56 to E04-REQ-58), the reports off by default
// (E04-REQ-61, INV-19), the storage (E04-REQ-64 to E04-REQ-67), the
// detection (E04-REQ-68 to E04-REQ-73, E04-REQ-77) and the first upload
// (E04-REQ-78 to E04-REQ-80). Synthetic data only.
import { act, render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { describe, expect, it } from 'vitest';
import { App } from './App';
import { DaemonUnreachableError, LocalApiError } from './api/transport';
import { emulatorChoices, emulatorFamilies } from './components/EmulatorPicker';
import { countdown, stepOf } from './components/Onboarding';
import { createTranslator, storageKey } from './i18n';
import {
  accountLinkUrl,
  conflictEntry,
  conflictVersion,
  FakeTransport,
  game,
  joinStatus,
  newDeviceSetup,
  pairingCode,
  scanResult,
  setupState,
  statusOf,
  titleA,
  titleB,
  versionA,
  versionB,
} from './test/fixtures';

const t = createTranslator('fr');
const slow = { timeout: 4_000 };

function start(fake: FakeTransport) {
  return render(<App transport={fake} lang="fr" />);
}

function newDevice(): FakeTransport {
  const fake = new FakeTransport();
  fake.setup = newDeviceSetup();
  return fake;
}

/** No field of the window takes a password, an email address or a path. */
function expectNoSecretField() {
  expect(document.querySelectorAll('input[type="password"], input[type="email"], input[type="file"], input[type="url"]')).toHaveLength(0);
  for (const input of document.querySelectorAll<HTMLInputElement>('input:not([type="checkbox"])')) {
    const label = `${input.name} ${input.id} ${input.closest('label')?.textContent ?? ''} ${input.getAttribute('aria-label') ?? ''}`.toLowerCase();
    for (const word of ['password', 'mot de passe', 'mail', 'path', 'chemin', 'dossier', 'folder']) expect(label).not.toContain(word);
  }
}

async function progress(step: number) {
  await waitFor(() =>
    expect(screen.getByTestId('setup-progress')).toHaveTextContent(t('desktop.setup.step', { step, total: 4 })),
  );
}

describe('welcome (ECR-10)', () => {
  it('shows only the setup, the language and the two choices, records the first launch, and asks nothing to type', async () => {
    const fake = newDevice();
    fake.quitAvailable = true;
    start(fake);
    expect(await screen.findByRole('heading', { name: t('desktop.setup.welcome_title') })).toBeInTheDocument();
    await progress(1);
    expect(screen.getByRole('button', { name: t('account.start') })).toBeInTheDocument();
    expect(screen.getByRole('button', { name: t('account.join') })).toBeInTheDocument();
    expect(screen.getByText(t('account.no_password'))).toBeInTheDocument();
    expect(screen.getByRole('button', { name: t('desktop.action.quit') })).toBeInTheDocument();
    // No tab, no Sync now, no status of the saves (E04-REQ-55).
    expect(screen.queryByRole('button', { name: t('desktop.tab.games') })).toBeNull();
    expect(screen.queryByRole('button', { name: t('desktop.action.sync_now') })).toBeNull();
    expect(fake.callsTo('GET', '/v1/status')).toHaveLength(0);
    // The reports are off by default (INV-19).
    expect(screen.getByTestId('setup-consent')).not.toBeChecked();
    expectNoSecretField();
    await waitFor(() => expect(fake.callsTo('POST', '/v1/setup/launch')).toHaveLength(1));
  });

  it('creates the account only once the first launch is recorded, so that the first upload is measured (OKR-5)', async () => {
    const user = userEvent.setup();
    const fake = newDevice();
    let release: () => void = () => undefined;
    fake.onLaunch = () => new Promise<void>((resolve) => (release = resolve));
    start(fake);
    await user.click(await screen.findByRole('button', { name: t('account.start') }));
    await waitFor(() => expect(fake.callsTo('POST', '/v1/setup/launch')).toHaveLength(1));
    expect(fake.callsTo('POST', '/v1/account')).toHaveLength(0);
    act(() => release());
    await waitFor(() => expect(fake.callsTo('POST', '/v1/account')).toHaveLength(1));
    const order = fake.calls.map((c) => `${c.method} ${c.path}`);
    expect(order.indexOf('POST /v1/setup/launch')).toBeLessThan(order.indexOf('POST /v1/account'));
    await progress(2);
  });

  it('changes the language of the window and records the choice', async () => {
    const user = userEvent.setup();
    start(newDevice());
    const select = await screen.findByTestId('setup-language');
    await user.selectOptions(select, 'es');
    const es = createTranslator('es');
    expect(await screen.findByRole('button', { name: es('account.start') })).toBeInTheDocument();
    expect(localStorage.getItem(storageKey)).toBe('es');
  });

  it('records the agreement to the anonymous reports only when the box is ticked', async () => {
    const user = userEvent.setup();
    const fake = newDevice();
    start(fake);
    const box = await screen.findByTestId('setup-consent');
    expect(fake.callsTo('POST', '/v1/setup/consent')).toHaveLength(0);
    await user.click(box);
    await waitFor(() => expect(box).toBeChecked());
    expect(fake.callsTo('POST', '/v1/setup/consent').map((c) => c.options.body)).toEqual([{ consent: true }]);
    await user.click(box);
    await waitFor(() => expect(box).not.toBeChecked());
    expect(fake.callsTo('POST', '/v1/setup/consent').map((c) => c.options.body)).toEqual([{ consent: true }, { consent: false }]);
  });

  it('creates the account without any input, then asks for the storage', async () => {
    const user = userEvent.setup();
    const fake = newDevice();
    start(fake);
    await user.click(await screen.findByRole('button', { name: t('account.start') }));
    expect(await screen.findByRole('heading', { name: t('desktop.setup.storage_title') })).toBeInTheDocument();
    await progress(2);
    expect(fake.callsTo('POST', '/v1/account').map((c) => c.options.body)).toEqual([{}]);
    expectNoSecretField();
  });

  it('keeps the welcome and tells why when the account cannot be created', async () => {
    const user = userEvent.setup();
    for (const code of ['invalid_server_url', 'service_unreachable']) {
      const fake = newDevice();
      fake.onCreateAccount = async () => {
        throw new LocalApiError(code === 'invalid_server_url' ? 400 : 503, code);
      };
      const view = start(fake);
      await user.click(await screen.findByRole('button', { name: t('account.start') }));
      expect(await screen.findByTestId('setup-error')).toHaveTextContent(t(`desktop.setup.error.${code}`));
      expect(screen.getByRole('heading', { name: t('desktop.setup.welcome_title') })).toBeInTheDocument();
      view.unmount();
    }
  });

  it('joins with a code and its countdown, skips the storage, and goes to the detection', async () => {
    const user = userEvent.setup();
    const fake = newDevice();
    fake.joins = [joinStatus('waiting'), joinStatus('waiting', { expires_in_ms: 598_000 }), joinStatus('linked')];
    start(fake);
    await user.click(await screen.findByRole('button', { name: t('account.join') }));
    expect(await screen.findByTestId('pairing-code')).toHaveTextContent(pairingCode);
    expect(screen.getByTestId('pairing-countdown')).toHaveTextContent(t('desktop.setup.join_expires', { time: '10:00' }));
    expect(fake.callsTo('POST', '/v1/join').map((c) => c.options.body)).toEqual([{}]);
    expect(await screen.findByRole('heading', { name: t('desktop.setup.detection_title') }, slow)).toBeInTheDocument();
    // Step 3 stays 3 when the storage is skipped (E04-REQ-63, E04-REQ-66).
    await progress(3);
    expect(fake.callsTo('POST', '/v1/setup/storage')).toHaveLength(0);
  });

  it('cancels the wait: the welcome comes back and no account is made', async () => {
    const user = userEvent.setup();
    const fake = newDevice();
    start(fake);
    await user.click(await screen.findByRole('button', { name: t('account.join') }));
    await screen.findByTestId('pairing-code');
    await user.click(screen.getByRole('button', { name: t('desktop.action.cancel') }));
    expect(await screen.findByRole('button', { name: t('account.start') })).toBeInTheDocument();
    expect(fake.callsTo('DELETE', '/v1/join')).toHaveLength(1);
    expect(fake.callsTo('POST', '/v1/account')).toHaveLength(0);
  });

  // Story 4.6, E04-REQ-84, INV-20: the third choice, a licence key pasted
  // with its spaces and dashes, sent as pasted (the Service normalises it),
  // after the first launch is recorded; the setup goes on, and the key stays
  // nowhere.
  it('takes a pasted licence key as the third choice and goes on with the setup', async () => {
    const user = userEvent.setup();
    const fake = newDevice();
    start(fake);
    await user.click(await screen.findByTestId('setup-key'));
    expect(screen.getByTestId('setup-key')).toHaveTextContent(t('account.key'));
    const input = screen.getByTestId('licence-key-input');
    expect(input).toHaveFocus();
    expect(input).toHaveAttribute('type', 'password');
    const submit = screen.getByRole('button', { name: t('account.key_action') });
    expect(submit).toBeDisabled();
    const pasted = ' ab12-cd34 ef ';
    await user.paste(pasted);
    await user.click(submit);
    expect(await screen.findByRole('heading', { name: t('desktop.setup.storage_title') })).toBeInTheDocument();
    expect(fake.callsTo('POST', '/v1/licence/key').map((c) => c.options.body)).toEqual([{ licence_key: 'ab12-cd34 ef' }]);
    const launch = fake.calls.findIndex((c) => c.path === '/v1/setup/launch');
    const key = fake.calls.findIndex((c) => c.path === '/v1/licence/key');
    expect(launch).toBeGreaterThanOrEqual(0);
    expect(launch).toBeLessThan(key);
    expect(fake.callsTo('POST', '/v1/account')).toHaveLength(0);
    for (let i = 0; i < localStorage.length; i++) {
      expect(localStorage.getItem(localStorage.key(i) ?? '') ?? '').not.toContain('ab12');
    }
    expect(JSON.stringify(fake.calls.filter((c) => c.path !== '/v1/licence/key'))).not.toContain('ab12');
  });

  // A key attached to an account: the Device joins it and takes its storage
  // over, as a code would (E04-REQ-66), even if the setup still asked for one.
  it('skips the storage when the key joins an account', async () => {
    const user = userEvent.setup();
    const fake = newDevice();
    fake.onLicenceKey = async () => {
      fake.setup = setupState({ setup_pending: true, storage_chosen: false, storage_needed: true });
      return { outcome: 'joined', licence_state: 'active' };
    };
    start(fake);
    await user.click(await screen.findByTestId('setup-key'));
    await user.type(screen.getByTestId('licence-key-input'), 'SYNT-HETI-CKEY');
    await user.click(screen.getByRole('button', { name: t('account.key_action') }));
    expect(await screen.findByRole('heading', { name: t('desktop.setup.detection_title') }, slow)).toBeInTheDocument();
    expect(fake.callsTo('POST', '/v1/setup/storage')).toHaveLength(0);
  });

  it('refuses Start, Join and the key choice while the key is sent', async () => {
    const user = userEvent.setup();
    const fake = newDevice();
    let answer: (value: unknown) => void = () => {};
    fake.onLicenceKey = () => new Promise((resolve) => (answer = resolve));
    start(fake);
    await user.click(await screen.findByTestId('setup-key'));
    await user.type(screen.getByTestId('licence-key-input'), 'SYNT-HETI-CKEY');
    await user.click(screen.getByRole('button', { name: t('account.key_action') }));
    await waitFor(() => expect(fake.callsTo('POST', '/v1/licence/key')).toHaveLength(1));
    await user.click(screen.getByRole('button', { name: t('account.start') }));
    await user.click(screen.getByRole('button', { name: t('account.join') }));
    await user.click(screen.getByTestId('setup-key'));
    expect(screen.getByTestId('setup-key')).toHaveAttribute('aria-expanded', 'true');
    expect(screen.getByTestId('setup-key')).toHaveAttribute('aria-disabled', 'true');
    expect(fake.callsTo('POST', '/v1/account')).toHaveLength(0);
    expect(fake.callsTo('POST', '/v1/join')).toHaveLength(0);
    await act(async () => {
      fake.setup = setupState({ setup_pending: true, storage_chosen: false, storage_needed: true });
      answer({ outcome: 'created', licence_state: 'active' });
    });
    expect(await screen.findByRole('heading', { name: t('desktop.setup.storage_title') })).toBeInTheDocument();
  });

  it('tells a refused key, clears the field and stays on the welcome (E04-REQ-85)', async () => {
    const user = userEvent.setup();
    const cases: [number, string, string][] = [
      [404, 'licence_key_invalid', 'licence.key_invalid'],
      [429, 'too_many_key_attempts', 'account.key_limit'],
      [500, 'internal_error', 'desktop.licence.key_error'],
    ];
    for (const [status, code, key] of cases) {
      const fake = newDevice();
      fake.onLicenceKey = async () => {
        throw new LocalApiError(status, code, 'detail without the key');
      };
      const view = start(fake);
      await user.click(await screen.findByTestId('setup-key'));
      await user.type(screen.getByTestId('licence-key-input'), 'WRONG-KEY1');
      await user.click(screen.getByRole('button', { name: t('account.key_action') }));
      expect(await screen.findByTestId('licence-key-error')).toHaveTextContent(t(key));
      expect(screen.getByTestId('licence-key-input')).toHaveValue('');
      expect(screen.getByRole('heading', { name: t('desktop.setup.welcome_title') })).toBeInTheDocument();
      expect(document.body.textContent ?? '').not.toContain('WRONG-KEY1');
      view.unmount();
    }
  });
});

describe('storage (ECR-11)', () => {
  it('offers the Service; Dropbox and your own storage are inactive, Google Drive hidden without its application (E08-REQ-47)', async () => {
    const user = userEvent.setup();
    const fake = new FakeTransport();
    fake.setup = setupState({ setup_pending: true, storage_chosen: false, storage_needed: true });
    start(fake);
    const service = await screen.findByTestId('storage-service');
    expect(service).toBeEnabled();
    expect(screen.getByTestId('storage-dropbox')).toBeDisabled();
    expect(screen.getByTestId('storage-dropbox')).toHaveTextContent(t('storage.later'));
    await waitFor(() => expect(fake.callsTo('GET', '/v1/storage').length).toBeGreaterThan(0));
    expect(screen.queryByTestId('storage-gdrive')).toBeNull();
    expect(screen.getByTestId('storage-own')).toBeDisabled();
    await user.click(service);
    expect(await screen.findByRole('heading', { name: t('desktop.setup.detection_title') })).toBeInTheDocument();
    expect(fake.callsTo('POST', '/v1/setup/storage').map((c) => c.options.body)).toEqual([{ kind: 'service' }]);
  });

  // E08-REQ-62: the browser opens on the account space, then the window goes
  // on by itself once the storage is connected.
  it('connects Google Drive in the browser, then goes on without any input', async () => {
    const user = userEvent.setup();
    const fake = new FakeTransport();
    fake.setup = setupState({ setup_pending: true, storage_chosen: false, storage_needed: true });
    fake.onStorage = async () => ({ state: 'not_connected', offered_kinds: ['webdav', 'google_drive'] });
    start(fake);
    await user.click(await screen.findByTestId('storage-gdrive'));
    await waitFor(() => expect(fake.opened).toEqual([accountLinkUrl]));
    expect(fake.callsTo('POST', '/v1/storage/connect').map((c) => c.options.body)).toEqual([{ kind: 'google_drive' }]);
    expect(await screen.findByText(t('desktop.setup.storage_gdrive_waiting'))).toBeInTheDocument();
    fake.onStorage = async () => {
      fake.setup = { ...fake.setup, storage_chosen: true, storage_needed: false };
      return { state: 'connected', kind: 'google_drive', account_label: 'player@example.test' };
    };
    expect(await screen.findByRole('heading', { name: t('desktop.setup.detection_title') }, { timeout: 5000 })).toBeInTheDocument();
    expect(fake.callsTo('POST', '/v1/setup/storage')).toHaveLength(0);
  }, 10_000);

  it('keeps the step and tells the cause when the test of the storage fails', async () => {
    const user = userEvent.setup();
    const fake = new FakeTransport();
    fake.setup = setupState({ setup_pending: true, storage_chosen: false, storage_needed: true });
    fake.onChooseStorage = async () => {
      throw new LocalApiError(503, 'service_unreachable');
    };
    start(fake);
    await user.click(await screen.findByTestId('storage-service'));
    expect(await screen.findByTestId('setup-error')).toHaveTextContent(t('desktop.setup.error.service_unreachable'));
    expect(screen.getByRole('heading', { name: t('desktop.setup.storage_title') })).toBeInTheDocument();
  });
});

function pendingDevice(): FakeTransport {
  const fake = new FakeTransport();
  fake.setup = setupState({ setup_pending: true });
  return fake;
}

describe('detection (ECR-12, ECR-13, ECR-25)', () => {
  it('lists the emulators found and their games, and reminds what is never touched', async () => {
    const fake = pendingDevice();
    fake.onScan = async () => scanResult(['eden', 'lichii']);
    fake.games = [game(titleA, 'Synthetic Quest', { adapters: ['eden', 'lichii'] }), game(titleB, 'Second Quest')];
    start(fake);
    await progress(3);
    expect(await screen.findByTestId('detection-found')).toHaveTextContent(t('detection.found', { n: 2, m: 2 }));
    const list = screen.getByTestId('detection-emulators');
    expect(within(list).getByText(t('desktop.setup.emulator_games', { name: 'Eden', n: 2 }))).toBeInTheDocument();
    expect(within(list).getByText(t('desktop.setup.emulator_games', { name: 'Lichii', n: 1 }))).toBeInTheDocument();
    expect(screen.getByText(t('detection.never'))).toBeInTheDocument();
    expect(fake.callsTo('POST', '/v1/scan')).toHaveLength(1);
    expectNoSecretField();
  });

  it('says that the Mac waits for the player, then goes on by itself', async () => {
    const fake = pendingDevice();
    let waiting = true;
    fake.onScan = async () => (waiting ? { ...scanResult([]), folder_access: 'waiting' } : scanResult(['eden']));
    fake.games = [game(titleA, 'Synthetic Quest')];
    start(fake);
    expect(await screen.findByTestId('detection-waiting')).toHaveTextContent(t('desktop.folder_waiting').replace(/\u00a0/g, ' '));
    expect(screen.queryByTestId('detection-none')).toBeNull();
    expect(screen.queryByRole('alert')).toBeNull();
    waiting = false;
    expect(await screen.findByTestId('detection-found', undefined, { timeout: 4000 })).toBeInTheDocument();
    expect(screen.queryByTestId('detection-waiting')).toBeNull();
  });

  it('asks nothing about a game whose save is not held; without a name, the player may give one', async () => {
    const user = userEvent.setup();
    const fake = pendingDevice();
    fake.onScan = async () => scanResult(['eden']);
    fake.games = [game(titleA), game(titleB, 'Second Quest', { name_source: 'device' })];
    start(fake);
    const rows = await screen.findAllByTestId('found-game');
    expect(rows).toHaveLength(2);
    expect(screen.queryByTestId('confirm-row')).toBeNull();
    expect(screen.queryByRole('textbox')).toBeNull();
    const unnamed = rows.find((r) => r.dataset.ref === titleA.toUpperCase()) as HTMLElement;
    const named = rows.find((r) => r.dataset.ref === titleB.toUpperCase()) as HTMLElement;
    expect(named).toHaveTextContent('Second Quest');
    expect(within(named).queryByRole('button')).toBeNull();
    await user.click(within(unnamed).getByRole('button', { name: t('desktop.setup.give_name') }));
    await user.type(within(unnamed).getByLabelText(t('desktop.setup.confirm_other_name')), ' Named Quest ');
    await user.click(within(unnamed).getByRole('button', { name: t('desktop.setup.confirm_send') }));
    await waitFor(() =>
      expect(fake.callsTo('POST', '/v1/games/confirm').map((c) => c.options.body)).toEqual([
        { system: 'switch', ref: titleA.toUpperCase(), name: 'Named Quest' },
      ]),
    );
  });

  it('asks about a held game: the name proposed, another one, or none, and lets the player leave it aside', async () => {
    const user = userEvent.setup();
    const fake = pendingDevice();
    fake.onScan = async () => scanResult(['eden']);
    fake.games = [game(titleA, undefined, { held: true }), game(titleB, 'Proposed Quest', { status: 'to_confirm', held: true })];
    start(fake);
    const rows = await screen.findAllByTestId('confirm-row');
    expect(rows).toHaveLength(2);
    expect(screen.queryByTestId('found-game')).toBeNull();
    const unknown = rows.find((r) => r.dataset.ref === titleA.toUpperCase()) as HTMLElement;
    const proposed = rows.find((r) => r.dataset.ref === titleB.toUpperCase()) as HTMLElement;
    expect(proposed).toHaveTextContent(t('desktop.setup.is_it', { name: 'Proposed Quest' }));
    await user.click(within(proposed).getByRole('button', { name: t('desktop.setup.confirm_yes') }));
    await waitFor(() =>
      expect(fake.callsTo('POST', '/v1/games/confirm').map((c) => c.options.body)).toEqual([{ system: 'switch', ref: titleB.toUpperCase() }]),
    );
    // Without a name there is nothing to say yes to: the field is there at once.
    expect(unknown).toHaveTextContent(t('desktop.setup.which_game', { ref: titleA.toUpperCase() }));
    expect(within(unknown).queryByRole('button', { name: t('desktop.setup.confirm_yes') })).toBeNull();
    expect(within(unknown).queryByRole('button', { name: t('desktop.setup.confirm_other') })).toBeNull();
    await user.type(within(unknown).getByLabelText(t('desktop.setup.confirm_other_name')), 'Named Quest');
    await user.click(within(unknown).getByRole('button', { name: t('desktop.setup.confirm_send') }));
    await waitFor(() => expect(fake.callsTo('POST', '/v1/games/confirm')).toHaveLength(2));
    expect(fake.callsTo('POST', '/v1/games/confirm')[1]?.options.body).toEqual({ system: 'switch', ref: titleA.toUpperCase(), name: 'Named Quest' });
    await user.click(within(proposed).getByRole('button', { name: t('desktop.setup.confirm_other') }));
    expect(within(proposed).getByLabelText(t('desktop.setup.confirm_other_name'))).toBeInTheDocument();
    await user.click(within(unknown).getByRole('button', { name: t('desktop.setup.confirm_ignore') }));
    await waitFor(() =>
      expect(fake.callsTo('POST', '/v1/games/ignore').map((c) => c.options.body)).toEqual([{ system: 'switch', ref: titleA.toUpperCase() }]),
    );
  });

  it('tells why a save is held when no answer can release it', async () => {
    const fake = pendingDevice();
    fake.onScan = async () => scanResult(['eden']);
    fake.games = [game(titleA, 'Twice Quest', { status: 'to_confirm', held: true, message: { key: 'catalog.duplicate_save', args: { ref: 'twice' } } })];
    start(fake);
    const row = await screen.findByTestId('confirm-row');
    expect(row).toHaveTextContent(t('catalog.duplicate_save', { ref: 'twice' }));
    expect(within(row).getAllByRole('button')).toHaveLength(1);
    expect(within(row).getByRole('button', { name: t('desktop.setup.confirm_ignore') })).toBeInTheDocument();
  });

  it('counts an emulator once, whatever the kinds of saves it has', () => {
    expect(
      emulatorFamilies([
        { adapter: 'eden', display_name: 'Eden' },
        { adapter: 'dolphin-gc', display_name: 'Dolphin (GameCube, GCI)' },
        { adapter: 'dolphin-wii', display_name: 'Dolphin (Wii)' },
      ]),
    ).toEqual([
      { name: 'Eden', adapters: ['eden'] },
      { name: 'Dolphin', adapters: ['dolphin-gc', 'dolphin-wii'] },
    ]);
  });

  it('says which saves of an emulator no longer made are left aside, and takes them on demand', async () => {
    const user = userEvent.setup();
    const fake = pendingDevice();
    const found = scanResult(['eden', 'yuzu']);
    fake.onScan = async () => ({ ...found, emulators: found.emulators.map((e) => (e.adapter === 'yuzu' ? { ...e, left_out: 3 } : e)) });
    start(fake);
    const line = await screen.findByTestId('detection-left-out');
    expect(line).toHaveTextContent(t('desktop.setup.left_out', { name: 'yuzu', n: 3 }));
    fake.onLink = async () => found;
    await user.click(within(line).getByRole('button', { name: t('desktop.setup.left_out_use') }));
    await waitFor(() => expect(fake.callsTo('POST', '/v1/links').map((c) => c.options.body)).toEqual([{ adapter: 'yuzu', path: '/synthetic/yuzu' }]));
    await waitFor(() => expect(screen.queryByTestId('detection-left-out')).toBeNull());
  });

  it('without an emulator found, links the folder the native picker gives; a cancelled picker does nothing', async () => {
    const user = userEvent.setup();
    const fake = pendingDevice();
    start(fake);
    expect(await screen.findByTestId('detection-none')).toHaveTextContent(t('desktop.setup.none_found'));
    const select = await screen.findByTestId('pick-emulator');
    await waitFor(() => expect(within(select).getByRole('option', { name: 'Eden' })).toBeInTheDocument());
    await user.selectOptions(select, 'eden');
    const pick = screen.getByRole('button', { name: t('desktop.setup.pick_folder') });
    await user.click(pick);
    await waitFor(() => expect(fake.folderPicks).toBe(1));
    expect(fake.callsTo('POST', '/v1/links')).toHaveLength(0);

    fake.pickedFolder = '/synthetic/eden';
    await user.click(pick);
    await waitFor(() => expect(fake.callsTo('POST', '/v1/links').map((c) => c.options.body)).toEqual([{ adapter: 'eden', path: '/synthetic/eden' }]));
    expect(await screen.findByTestId('detection-emulators')).toHaveTextContent('Eden');
    expectNoSecretField();
  });

  it('tells an invalid folder, and offers to try the scan again after an error', async () => {
    const user = userEvent.setup();
    const fake = pendingDevice();
    fake.onLink = async () => {
      throw new LocalApiError(400, 'invalid_path');
    };
    fake.pickedFolder = '/synthetic/elsewhere';
    start(fake);
    const select = await screen.findByTestId('pick-emulator');
    await waitFor(() => expect(within(select).getByRole('option', { name: 'Eden' })).toBeInTheDocument());
    await user.selectOptions(select, 'eden');
    await user.click(screen.getByRole('button', { name: t('desktop.setup.pick_folder') }));
    expect(await screen.findByTestId('link-error')).toHaveTextContent(t('desktop.setup.error.invalid_path'));

    const failing = pendingDevice();
    let scans = 0;
    failing.onScan = async () => {
      scans++;
      if (scans === 1) throw new LocalApiError(500, 'internal_error');
      return scanResult(['eden']);
    };
    const view = render(<App transport={failing} lang="fr" />);
    const retry = await view.findByRole('button', { name: t('desktop.action.retry') });
    await user.click(retry);
    expect(await view.findByTestId('detection-emulators')).toHaveTextContent('Eden');
  });
});

describe('the folders of a Mac', () => {
  it('says on a Mac, and there only, that the system may ask for a folder', async () => {
    const mac = pendingDevice();
    mac.appPlace = { platform: 'macos', misplaced: false };
    const view = render(<App transport={mac} lang="fr" />);
    expect(await view.findByTestId('detection-folders')).toHaveTextContent('Autoriser');
    view.unmount();
    const pc = pendingDevice();
    pc.appPlace = { platform: 'windows' };
    render(<App transport={pc} lang="fr" />);
    expect(await screen.findByRole('button', { name: t('desktop.setup.continue') })).toBeInTheDocument();
    expect(screen.queryByTestId('detection-folders')).toBeNull();
  });
});

describe('first upload (ECR-14, ECR-15)', () => {
  it('shows the saves to decide before success; "Later" keeps the Conflict open and lets the setup end', async () => {
    const user = userEvent.setup();
    const fake = pendingDevice();
    fake.onScan = async () => scanResult(['eden']);
    fake.games = [game(titleA, 'Synthetic Quest')];
    fake.onSync = async () => ({ items: [] });
    fake.conflicts = {
      conflicts: [conflictEntry(titleA, [conflictVersion({ version_id: versionA, this_device: true }), conflictVersion({ version_id: versionB })])],
      offline: false,
    };
    start(fake);
    await user.click(await screen.findByRole('button', { name: t('desktop.setup.continue') }));
    await progress(4);
    expect(await screen.findByTestId('first-sync-conflicts')).toBeInTheDocument();
    expect(screen.queryByTestId('first-sync-done')).toBeNull();
    expect(fake.callsTo('POST', '/v1/sync')).toHaveLength(1);
    await user.click(screen.getByRole('button', { name: t('desktop.action.decide') }));
    const dialog = await screen.findByRole('dialog');
    await user.click(within(dialog).getByRole('button', { name: t('conflict.later') }));
    expect(await screen.findByTestId('first-sync-done')).toHaveTextContent(t('first_sync.done'));
    expect(fake.callsTo('POST', '/v1/postponements')).toHaveLength(1);
    expect(fake.callsTo('POST', '/v1/resolutions')).toHaveLength(0);
  });

  it('counts the saves, hints at a second device during the trial, ends the setup and opens the Devices tab', async () => {
    const user = userEvent.setup();
    const fake = pendingDevice();
    fake.onScan = async () => scanResult(['eden']);
    fake.games = [game(titleA, 'Synthetic Quest'), game(titleB, 'Second Quest')];
    fake.status = statusOf([], {
      licence: { checked: true, upload_suspended: false, licence_state: 'trial', expires_at: null, upload_until: null, hosting_until: null },
    });
    fake.onSync = async () => ({
      items: [titleA, titleB].map((title) => ({
        key: { system: 'switch', title_id: title, format_family: 'switch-save-fs', slot: 'account' },
        adapter: 'eden',
        profile_id: 'p',
        state: 'up_to_date',
        action: 'upload',
        written: false,
        excluded_files: 0,
      })),
    });
    start(fake);
    await user.click(await screen.findByRole('button', { name: t('desktop.setup.continue') }));
    const done = await screen.findByTestId('first-sync-done');
    expect(done).toHaveTextContent(t('desktop.setup.saves_count', { n: 2 }));
    expect(done).toHaveTextContent(t('account.trial_hint'));
    await user.click(within(done).getByRole('button', { name: t('desktop.setup.add_device') }));
    expect(await screen.findByTestId('devices-view')).toBeInTheDocument();
    expect(fake.callsTo('POST', '/v1/setup/done')).toHaveLength(1);
    // The main window, with its tabs, once the setup ended.
    expect(screen.getByRole('button', { name: t('desktop.tab.games') })).toBeInTheDocument();
  });

  it('opens the Games tab with "See my games"', async () => {
    const user = userEvent.setup();
    const fake = pendingDevice();
    start(fake);
    await user.click(await screen.findByRole('button', { name: t('desktop.setup.continue') }));
    const done = await screen.findByTestId('first-sync-done');
    expect(done).not.toHaveTextContent(t('account.trial_hint'));
    await user.click(within(done).getByRole('button', { name: t('desktop.setup.view_games') }));
    expect(await screen.findByTestId('games-empty')).toBeInTheDocument();
    expect(fake.callsTo('POST', '/v1/setup/done')).toHaveLength(1);
  });

  it('tells a failed upload and tries again', async () => {
    const user = userEvent.setup();
    const fake = pendingDevice();
    let runs = 0;
    fake.onSync = async () => {
      runs++;
      if (runs === 1) throw new LocalApiError(409, 'not_enrolled');
      return { items: [] };
    };
    start(fake);
    await user.click(await screen.findByRole('button', { name: t('desktop.setup.continue') }));
    const failed = await screen.findByTestId('first-sync-failed');
    expect(failed).toHaveTextContent(t('desktop.setup.sync_failed'));
    expect(failed).toHaveTextContent(t('desktop.cause.not_enrolled'));
    await user.click(within(failed).getByRole('button', { name: t('desktop.action.retry') }));
    expect(await screen.findByTestId('first-sync-done')).toBeInTheDocument();
  });

  it('"Later" on one local-only Conflict keeps the other one shown', async () => {
    const user = userEvent.setup();
    const fake = pendingDevice();
    fake.games = [game(titleA, 'Synthetic Quest'), game(titleB, 'Second Quest')];
    const versions = [conflictVersion({ version_id: versionA, this_device: true }), conflictVersion({ version_id: versionB })];
    fake.conflicts = {
      conflicts: [conflictEntry(titleA, versions, { conflict_id: '' }), conflictEntry(titleB, versions, { conflict_id: '' })],
      offline: false,
    };
    start(fake);
    await user.click(await screen.findByRole('button', { name: t('desktop.setup.continue') }));
    const list = await screen.findByTestId('first-sync-conflicts');
    expect(within(list).getAllByRole('button', { name: t('desktop.action.decide') })).toHaveLength(2);
    // The setup has no previous view: no Back button.
    expect(within(list).queryByRole('button', { name: t('desktop.action.back') })).toBeNull();
    const [first] = within(list).getAllByRole('button', { name: t('desktop.action.decide') });
    await user.click(first as HTMLElement);
    await user.click(within(await screen.findByRole('dialog')).getByRole('button', { name: t('conflict.later') }));
    await waitFor(() => expect(screen.queryByRole('dialog')).toBeNull());
    const still = screen.getByTestId('first-sync-conflicts');
    expect(within(still).getAllByRole('button', { name: t('desktop.action.decide') })).toHaveLength(1);
    expect(screen.queryByTestId('first-sync-done')).toBeNull();
  });

  // A new device lists the Conflicts of the whole account: it has neither these
  // games nor their names.
  it('asks nothing about the games of other devices', async () => {
    const user = userEvent.setup();
    const fake = pendingDevice();
    fake.games = [];
    const versions = [conflictVersion({ version_id: versionA }), conflictVersion({ version_id: versionB })];
    fake.conflicts = { conflicts: [titleA, titleB].map((title) => conflictEntry(title, versions, { known_here: false })), offline: false };
    start(fake);
    await user.click(await screen.findByRole('button', { name: t('desktop.setup.continue') }));
    expect(await screen.findByTestId('first-sync-done')).toBeInTheDocument();
    expect(screen.queryByTestId('first-sync-conflicts')).toBeNull();
  });

  it('ends the setup with "Choose later" in plain sight, and postpones nothing', async () => {
    const user = userEvent.setup();
    const fake = pendingDevice();
    fake.games = [game(titleA, 'Synthetic Quest'), game(titleB, 'Second Quest')];
    const versions = [conflictVersion({ version_id: versionA, this_device: true }), conflictVersion({ version_id: versionB })];
    fake.conflicts = { conflicts: [conflictEntry(titleA, versions), conflictEntry(titleB, versions)], offline: false };
    start(fake);
    await user.click(await screen.findByRole('button', { name: t('desktop.setup.continue') }));
    const list = await screen.findByTestId('first-sync-conflicts');
    await user.click(within(list).getByRole('button', { name: t('desktop.setup.decide_later') }));
    expect(await screen.findByTestId('first-sync-done')).toBeInTheDocument();
    expect(fake.callsTo('POST', '/v1/postponements')).toHaveLength(0);
    expect(fake.callsTo('POST', '/v1/resolutions')).toHaveLength(0);
  });

  it('does not claim success while the sync service was not reached, and tries again', async () => {
    const user = userEvent.setup();
    const fake = pendingDevice();
    fake.syncReaches = false;
    fake.statusFailure = new LocalApiError(500, 'internal');
    start(fake);
    await user.click(await screen.findByRole('button', { name: t('desktop.setup.continue') }));
    const offline = await screen.findByTestId('first-sync-not-reached');
    expect(offline).toHaveTextContent(t('desktop.setup.not_reached'));
    // A failed status read is not a failed upload.
    expect(screen.queryByTestId('first-sync-failed')).toBeNull();
    expect(screen.queryByTestId('first-sync-done')).toBeNull();
    fake.syncReaches = true;
    await user.click(within(offline).getByRole('button', { name: t('desktop.action.retry') }));
    expect(await screen.findByTestId('first-sync-done')).toHaveTextContent(t('first_sync.done'));
    expect(fake.callsTo('POST', '/v1/sync')).toHaveLength(2);
  });
});

describe('the gate', () => {
  it('opens the main window when the setup is ended, and when the Daemon does not manage it', async () => {
    const fake = new FakeTransport();
    start(fake);
    expect(await screen.findByTestId('games-empty')).toBeInTheDocument();
    const old = new FakeTransport();
    old.setupFailure = new LocalApiError(404, 'not_found');
    render(<App transport={old} lang="fr" />);
    await waitFor(() => expect(screen.getAllByTestId('games-empty')).toHaveLength(2));
  });

  it('shows an error with Retry, and no tab, when the setup cannot be read for another reason', async () => {
    const user = userEvent.setup();
    const fake = newDevice();
    fake.setupFailure = new LocalApiError(500, 'internal');
    start(fake);
    const failed = await screen.findByTestId('setup-read-failed');
    expect(failed).toHaveTextContent(t('desktop.setup.load_failed'));
    expect(screen.queryByRole('button', { name: t('desktop.tab.games') })).toBeNull();
    expect(screen.queryByRole('button', { name: t('desktop.action.sync_now') })).toBeNull();
    fake.setupFailure = null;
    await user.click(within(failed).getByRole('button', { name: t('desktop.action.retry') }));
    expect(await screen.findByRole('heading', { name: t('desktop.setup.welcome_title') })).toBeInTheDocument();
    expect(fake.callsTo('GET', '/v1/setup')).toHaveLength(2);
  });

  it('opens the setup once a Daemon that did not answer at first answers', async () => {
    const fake = newDevice();
    fake.unreachable = true;
    start(fake);
    await waitFor(() => expect(fake.callsTo('GET', '/v1/status').length).toBeGreaterThan(0));
    expect(screen.queryByTestId('onboarding')).toBeNull();
    fake.unreachable = false;
    await act(async () => {
      document.dispatchEvent(new Event('visibilitychange'));
    });
    expect(await screen.findByRole('heading', { name: t('desktop.setup.welcome_title') }, slow)).toBeInTheDocument();
  });

  it('shows the stopped screen when the Daemon stops during the setup, then the setup again', async () => {
    const user = userEvent.setup();
    const fake = newDevice();
    fake.onCreateAccount = async () => {
      fake.unreachable = true;
      throw new DaemonUnreachableError();
    };
    start(fake);
    await user.click(await screen.findByRole('button', { name: t('account.start') }));
    expect(await screen.findByTestId('daemon-stopped', {}, slow)).toBeInTheDocument();
    await user.click(screen.getByRole('button', { name: t('desktop.action.restart_daemon') }));
    expect(await screen.findByRole('heading', { name: t('desktop.setup.welcome_title') }, slow)).toBeInTheDocument();
  });
});

describe('helpers', () => {
  it('opens at the right step and counts down as m:ss', () => {
    expect(stepOf(newDeviceSetup())).toBe('welcome');
    expect(stepOf(setupState({ setup_pending: true, storage_needed: true }))).toBe('storage');
    expect(stepOf(setupState({ setup_pending: true }))).toBe('detection');
    expect(countdown(600_000)).toBe('10:00');
    expect(countdown(61_001)).toBe('1:02');
    expect(countdown(-5)).toBe('0:00');
  });

  it('offers one line per program that a PC runs, by name, those received included', () => {
    const list = emulatorChoices([{ adapter: 'new-emu', display_name: 'New Emu' }, { adapter: 'eden', display_name: 'Other' }]);
    const names = list.map((e) => e.name);
    expect(names).toEqual([...names].sort((x, y) => x.localeCompare(y)));
    expect(new Set(names).size).toBe(names.length);
    expect(list).toContainEqual({ adapter: 'eden', name: 'Eden' });
    expect(list).toContainEqual({ adapter: 'new-emu', name: 'New Emu' });
    expect(list).toContainEqual({ adapter: 'dolphin-gc', name: 'Dolphin' });
    expect(names.filter((n) => n.startsWith('RetroArch'))).toEqual(['RetroArch']);
    // Android only.
    expect(names).not.toContain('GBA.emu');
    expect(names).not.toContain('Other');
  });
});
