// While the player plays, in the Settings tab: the way back to the shelf, and,
// where the system has it, the mark over the game, three lines. SyncSave cannot save in place of the game: the
// shortcut sends the last save made there, and the text says so.
import { useEffect, useState } from 'react';
import type { InGameState, Transport } from '../api/transport';
import type { Translate } from '../i18n';
import {
  inGameModel,
  inGameShortcuts,
  keepBack,
  keepInGame,
  readBack,
  readInGame,
  shortcutLabel,
  type InGameChoice,
  type InGameShortcut,
} from '../model/ingame';

export function InGameSettings({ transport, t }: { transport: Transport; t: Translate }) {
  const [choice, setChoice] = useState<InGameChoice>(readInGame);
  const [back, setBack] = useState(readBack);
  const [state, setState] = useState<InGameState | null>(null);
  useEffect(() => {
    let live = true;
    void transport.inGame(readInGame().shortcut).then((next) => {
      if (live) setState(next);
    });
    return () => {
      live = false;
    };
  }, [transport]);
  if (state === null) return null;

  const change = async (next: InGameChoice) => {
    setChoice(next);
    keepInGame(next);
    setState(await transport.setInGame(inGameModel(next, t)));
  };
  const taken = state.shortcut_taken && choice.shortcut !== null;
  return (
    <section className="settings__section" aria-labelledby="settings-ingame" data-testid="settings-ingame">
      <h3 id="settings-ingame">{t('desktop.ingame.section')}</h3>
      <label className="setup__consent">
        <input
          type="checkbox"
          checked={back}
          onChange={(e) => {
            setBack(e.target.checked);
            keepBack(e.target.checked);
          }}
          data-testid="settings-back"
        />
        <span>{t('desktop.ingame.back')}</span>
      </label>
      {state.supported ? (
        <label className="setup__consent">
          <input
            type="checkbox"
            checked={choice.on}
            onChange={(e) => void change({ ...choice, on: e.target.checked })}
            data-testid="settings-ingame-on"
          />
          <span>{t('desktop.ingame.on')}</span>
        </label>
      ) : null}
      {state.supported && choice.on ? (
        <>
          <label className="settings__choice">
            <span>{t('desktop.ingame.shortcut')}</span>
            <select
              value={choice.shortcut ?? ''}
              onChange={(e) => void change({ ...choice, shortcut: (e.target.value || null) as InGameShortcut | null })}
              aria-describedby={taken ? 'settings-ingame-taken' : undefined}
              data-testid="settings-ingame-shortcut"
            >
              {inGameShortcuts.map((shortcut) => (
                <option key={shortcut} value={shortcut}>
                  {shortcutLabel(shortcut, t)}
                </option>
              ))}
              <option value="">{t('desktop.ingame.no_shortcut')}</option>
            </select>
          </label>
          {taken ? (
            <p className="setup__secondary" id="settings-ingame-taken" role="status" data-testid="settings-ingame-taken">
              {t('desktop.ingame.taken')}
            </p>
          ) : null}
          <label className="setup__consent">
            <input
              type="checkbox"
              checked={choice.reminder}
              onChange={(e) => void change({ ...choice, reminder: e.target.checked })}
              data-testid="settings-ingame-reminder"
            />
            <span>{t('desktop.ingame.reminder')}</span>
          </label>
        </>
      ) : null}
    </section>
  );
}
