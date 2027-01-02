// What macOS needs of the window: where the application is, the folders it may
// not read, its menu bar and the emulators that exist there.
import { act, render, screen, waitFor } from '@testing-library/react';
import { beforeEach, describe, expect, it } from 'vitest';
import { App } from './App';
import { emulatorChoices } from './components/EmulatorPicker';
import { createTranslator } from './i18n';
import { allProblems } from './model/problems';
import { buildRows } from './model/games';
import { binding, FakeTransport, newDeviceSetup, save, statusOf, titleA, titleB } from './test/fixtures';

const t = createTranslator('fr');

function mac(misplaced: boolean): FakeTransport {
  const fake = new FakeTransport();
  fake.appPlace = { platform: 'macos', misplaced };
  fake.status = statusOf([save(titleA, [binding('eden', 'up_to_date')])]);
  return fake;
}

beforeEach(() => localStorage.clear());

describe('the application of macOS', () => {
  it('says to drag it into Applications, during the setup and after, only where it is not installed', async () => {
    const fake = mac(true);
    const { unmount } = render(<App transport={fake} lang="fr" />);
    await screen.findAllByTestId('game-row');
    expect(await screen.findByTestId('banner-misplaced')).toHaveTextContent(t('desktop.misplaced'));
    unmount();

    const fresh = mac(true);
    fresh.setup = newDeviceSetup();
    const setup = render(<App transport={fresh} lang="fr" />);
    expect(await screen.findByTestId('banner-misplaced')).toBeInTheDocument();
    setup.unmount();

    render(<App transport={mac(false)} lang="fr" />);
    await screen.findAllByTestId('game-row');
    expect(screen.queryByTestId('banner-misplaced')).toBeNull();
  });

  it('names its menu bar in the language of the player', async () => {
    const fake = mac(false);
    render(<App transport={fake} lang="fr" />);
    await waitFor(() => expect(fake.menuLabels?.quit).toBe('Quitter SyncSave'));
    await act(async () => undefined);
    expect(fake.menuLabels?.paste).toBe('Coller');
  });

  it('tells once, for an emulator and not for each of its games, that macOS does not let it read', () => {
    const denied = (title: string) =>
      save(title, [binding('retroarch-snes9x', 'failed', { cause: 'folder_access_denied', display_name: 'RetroArch (Snes9x)' })]);
    const rows = buildRows(statusOf([denied(titleA), denied(titleB)]), t, 'fr');
    const problems = allProblems(rows, null, null, ['RetroArch']);
    expect(problems.map((p) => p.id)).toEqual(['denied:RetroArch']);
    expect(t(problems[0]!.causeKey, { name: problems[0]!.emulator! })).toContain('RetroArch');
    // A folder refused inside an emulator that is read stays told with its game.
    expect(allProblems(rows, null, null)).toHaveLength(2);
  });

  it('offers by hand only the emulators that exist on a Mac', () => {
    const names = emulatorChoices([], 'macos').map((e) => e.name);
    expect(names).toContain('Dolphin');
    expect(names).toContain('Snes9x');
    expect(names).not.toContain('yuzu');
    expect(emulatorChoices([]).map((e) => e.name)).toContain('yuzu');
  });

  it('says that the Mac waits for the player, never that all is up to date nor that something failed', async () => {
    const fake = mac(false);
    fake.status = { ...statusOf([save(titleA, [binding('eden', 'up_to_date')])]), folder_access: 'waiting' };
    const { unmount } = render(<App transport={fake} lang="fr" />);
    expect(await screen.findByTestId('banner-folder')).toHaveTextContent(t('desktop.folder_waiting').replace(/\u00a0/g, ' '));
    expect(screen.queryByText(t('desktop.status.ok'))).toBeNull();
    expect(screen.queryByTestId('banner-problems')).toBeNull();
    unmount();

    render(<App transport={mac(false)} lang="fr" />);
    await screen.findAllByTestId('game-row');
    expect(screen.queryByTestId('banner-folder')).toBeNull();
  });
});
