// Component tests of the Devices tab (story 4.5, ECR-21, E04-REQ-81 to
// E04-REQ-83) against an in-memory Daemon: the list with the translated
// type, the last activity by the Service clock and the state; rename;
// remove without deleting any save; link a new Device with its code; the
// refusals translated. Synthetic data only.
import { render, screen, waitFor, within } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { describe, expect, it } from 'vitest';
import { App } from './App';
import { LocalApiError } from './api/transport';
import { deviceErrorKey, deviceTypeKey } from './components/DevicesView';
import { createTranslator } from './i18n';
import { formatDate } from './model/conflicts';
import { device, FakeTransport, statusOf } from './test/fixtures';

const t = createTranslator('fr');
const idA = '01890000-0000-7000-8000-0000000000d1';
const idB = '01890000-0000-7000-8000-0000000000d2';

function devicesFake(): FakeTransport {
  const fake = new FakeTransport();
  fake.devices = [
    device(idA, 'Living-room PC', { current: true }),
    device(idB, 'Steam Deck', { type: 'steam_deck', last_seen_at: null }),
  ];
  return fake;
}

async function openDevices(fake: FakeTransport) {
  const user = userEvent.setup();
  render(<App transport={fake} lang="fr" />);
  await user.click(await screen.findByRole('button', { name: t('desktop.tab.devices') }));
  await screen.findByTestId('devices-view');
  return user;
}

describe('Devices tab (ECR-21)', () => {
  it('lists each Device with its name, translated type, last activity and state', async () => {
    const fake = devicesFake();
    await openDevices(fake);
    const rows = await screen.findAllByTestId('device-row');
    expect(rows).toHaveLength(2);
    const [pc, deck] = rows as [HTMLElement, HTMLElement];
    expect(pc).toHaveTextContent('Living-room PC');
    expect(pc).toHaveTextContent(t('desktop.devices.current'));
    expect(pc).toHaveTextContent(t('desktop.devices.type.pc'));
    const seen = formatDate('2026-12-01T10:00:00Z', 'fr') ?? '';
    expect(pc).toHaveTextContent(t('desktop.devices.last_seen', { date: seen }));
    expect(pc).toHaveTextContent(t('desktop.devices.state_active'));
    expect(deck).toHaveTextContent(t('desktop.devices.type.steam_deck'));
    expect(deck).toHaveTextContent(t('desktop.devices.never_seen'));
    // The current Device cannot be removed from here.
    expect(within(pc).queryByRole('button', { name: t('desktop.devices.remove') })).toBeNull();
    expect(screen.getByRole('button', { name: t('desktop.tab.devices') })).toHaveAttribute('aria-current', 'page');
  });

  it('hints at a second device during the trial while only one is linked', async () => {
    const fake = new FakeTransport();
    fake.devices = [device(idA, 'Living-room PC', { current: true })];
    fake.status = statusOf([], {
      licence: { checked: true, upload_suspended: false, licence_state: 'trial', expires_at: null, upload_until: null, hosting_until: null },
    });
    await openDevices(fake);
    expect(await screen.findByText(t('account.trial_hint'))).toBeInTheDocument();
  });

  it('renames a Device', async () => {
    const fake = devicesFake();
    const user = await openDevices(fake);
    const deck = (await screen.findAllByTestId('device-row'))[1] as HTMLElement;
    await user.click(within(deck).getByRole('button', { name: t('desktop.devices.rename') }));
    const input = within(deck).getByLabelText(t('desktop.devices.rename_label'));
    await user.clear(input);
    await user.type(input, 'Deck of the living room');
    await user.click(within(deck).getByRole('button', { name: t('desktop.devices.save') }));
    await waitFor(() =>
      expect(fake.callsTo('POST', '/v1/devices/rename').map((c) => c.options.body)).toEqual([{ device: idB, name: 'Deck of the living room' }]),
    );
    expect(await screen.findByTestId('devices-notice')).toHaveTextContent(t('desktop.devices.renamed', { name: 'Deck of the living room' }));
  });

  it('removes a Device after a confirmation that says no save is deleted', async () => {
    const fake = devicesFake();
    fake.onRemove = async (body) => {
      const id = (body as { device: string }).device;
      const d = fake.devices.find((x) => x.device_id === id);
      if (d) d.state = 'removed';
      return { device: d, storage_notice: 'Revoke the app password.' };
    };
    const user = await openDevices(fake);
    const deck = (await screen.findAllByTestId('device-row'))[1] as HTMLElement;
    await user.click(within(deck).getByRole('button', { name: t('desktop.devices.remove') }));
    expect(within(deck).getByText(t('desktop.devices.remove_confirm', { name: 'Steam Deck' }))).toBeInTheDocument();
    expect(fake.callsTo('POST', '/v1/devices/remove')).toHaveLength(0);
    await user.click(within(within(deck).getByRole('group')).getByRole('button', { name: t('desktop.devices.remove') }));
    await waitFor(() => expect(fake.callsTo('POST', '/v1/devices/remove').map((c) => c.options.body)).toEqual([{ device: idB }]));
    const notice = await screen.findByTestId('devices-notice');
    await waitFor(() => expect(notice).toHaveTextContent(t('desktop.devices.removed', { name: 'Steam Deck' })));
    expect(notice).toHaveTextContent(t('desktop.devices.storage_notice'));
    // The text of the Daemon is not shown untranslated.
    expect(notice).not.toHaveTextContent('Revoke the app password.');
    await waitFor(() => expect(screen.getAllByTestId('device-row')[1]).toHaveAttribute('data-state', 'removed'));
  });

  it('links a new Device with the code it shows, and translates a refused code', async () => {
    const fake = devicesFake();
    const user = await openDevices(fake);
    const input = screen.getByTestId('pairing-input');
    await user.type(input, 'abcd-efgh');
    await user.click(screen.getByRole('button', { name: t('desktop.devices.approve') }));
    await waitFor(() => expect(fake.callsTo('POST', '/v1/approvals').map((c) => c.options.body)).toEqual([{ pairing_code: 'abcd-efgh' }]));
    expect(await screen.findByTestId('devices-notice')).toHaveTextContent(t('desktop.devices.approved', { name: 'Steam Deck' }));

    for (const code of ['pairing_code_expired', 'pairing_code_invalid', 'current_device', 'something_new']) {
      fake.onPair = async () => {
        throw new LocalApiError(code === 'current_device' ? 409 : 422, code);
      };
      await user.type(input, 'ZZZZ-ZZZZ');
      await user.click(screen.getByRole('button', { name: t('desktop.devices.approve') }));
      expect(await screen.findByTestId('devices-error')).toHaveTextContent(t(deviceErrorKey(code)));
      await user.clear(input);
    }
    expect(deviceErrorKey('something_new')).toBe('desktop.devices.error.generic');
    expect(deviceTypeKey('toaster')).toBe('desktop.devices.type.other');
  });
});
