// The mark over a running game (Windows): what the shell is given without a
// window to ask, and the three lines of the Settings tab.
import { render, screen, waitFor } from '@testing-library/react';
import userEvent from '@testing-library/user-event';
import { beforeEach, describe, expect, it } from 'vitest';
import { App } from './App';
import { catalog, createTranslator, languages, type Lang } from './i18n';
import { defaultInGame, inGameKey, inGameKinds, inGameModel, readInGame, shortcutLabel } from './model/ingame';
import { FakeTransport, licence, statusOf } from './test/fixtures';

function windows(taken = false): FakeTransport {
  const fake = new FakeTransport();
  fake.status = statusOf([], { licence: licence() });
  fake.inGameState = { supported: true, shortcut_taken: taken };
  return fake;
}

async function openSettings(fake: FakeTransport, lang: Lang = 'fr') {
  const user = userEvent.setup();
  render(<App transport={fake} lang={lang} />);
  await user.click(await screen.findByRole('button', { name: createTranslator(lang)('desktop.tab.settings') }));
  await screen.findByTestId('settings-view');
  return user;
}

beforeEach(() => localStorage.clear());

describe('the mark over a game', () => {
  it('gives the shell its messages at the start, without any action', async () => {
    const fake = windows();
    render(<App transport={fake} lang="fr" background />);
    await waitFor(() => expect(fake.inGameModels).toHaveLength(1));
    const model = fake.inGameModels[0];
    expect(model).toMatchObject({ on: true, shortcut: 'ctrl+shift+s', reminder: true });
    expect(Object.keys(model?.texts ?? {}).sort()).toEqual([...inGameKinds].sort());
    expect(model?.texts.sent?.title).toBe(catalog.fr['desktop.ingame.sent_title']);
  });

  it('gives them again in the language the player chooses', async () => {
    const fake = windows();
    const user = await openSettings(fake);
    await user.selectOptions(screen.getByTestId('settings-language-select'), 'es');
    await waitFor(() => expect(fake.inGameModels.at(-1)?.texts.sent?.title).toBe(catalog.es['desktop.ingame.sent_title']));
  });

  it('shows nothing of it in the settings where the system has no mark', async () => {
    const fake = windows();
    fake.inGameState = { supported: false, shortcut_taken: false };
    await openSettings(fake);
    await screen.findByTestId('settings-back');
    expect(screen.queryByTestId('settings-ingame-on')).toBeNull();
    expect(screen.queryByTestId('settings-ingame-shortcut')).toBeNull();
    expect(screen.queryByTestId('settings-ingame-reminder')).toBeNull();
  });

  it('changes the shortcut, the reminder and the mark, and keeps them', async () => {
    const fake = windows();
    const user = await openSettings(fake);
    await user.selectOptions(await screen.findByTestId('settings-ingame-shortcut'), 'ctrl+shift+f9');
    await user.click(screen.getByTestId('settings-ingame-reminder'));
    await waitFor(() => expect(fake.inGameModels.at(-1)).toMatchObject({ on: true, shortcut: 'ctrl+shift+f9', reminder: false }));
    expect(readInGame()).toEqual({ on: true, shortcut: 'ctrl+shift+f9', reminder: false });
    await user.selectOptions(screen.getByTestId('settings-ingame-shortcut'), '');
    await waitFor(() => expect(fake.inGameModels.at(-1)?.shortcut).toBeNull());
    await user.click(screen.getByTestId('settings-ingame-on'));
    await waitFor(() => expect(fake.inGameModels.at(-1)?.on).toBe(false));
    expect(screen.queryByTestId('settings-ingame-shortcut')).toBeNull();
    expect(screen.queryByTestId('settings-ingame-reminder')).toBeNull();
  });

  it('says that another program has the shortcut', async () => {
    const fake = windows(true);
    const user = await openSettings(fake);
    expect(await screen.findByTestId('settings-ingame-taken')).toHaveTextContent(catalog.fr['desktop.ingame.taken'] ?? '');
    fake.inGameState = { supported: true, shortcut_taken: false };
    await user.selectOptions(screen.getByTestId('settings-ingame-shortcut'), 'ctrl+shift+e');
    await waitFor(() => expect(screen.queryByTestId('settings-ingame-taken')).toBeNull());
  });

  it('reads a damaged choice as the default one', () => {
    for (const kept of ['not json', '3', '{"on":"yes","shortcut":"ctrl+c"}']) {
      localStorage.setItem(inGameKey, kept);
      expect(readInGame()).toEqual(defaultInGame);
    }
  });

  it('has every message in each language, without a long dash, and never says that it saves the game', () => {
    for (const lang of languages) {
      const t = createTranslator(lang);
      for (const { title, body } of Object.values(inGameModel(defaultInGame, t).texts)) {
        for (const text of [title, body]) {
          expect(text).not.toMatch(/desktop\.|[{}\u2013\u2014]/);
          expect(text).not.toMatch(/partie sauvegardée|game saved|partida guardada con/i);
        }
      }
    }
    expect(shortcutLabel('ctrl+shift+s', createTranslator('fr'))).toBe('Ctrl + Maj + S');
  });
});
