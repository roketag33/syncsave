// The mark over a running game, on Windows: what the player chose, kept in the
// window as the language is, and given to the shell with the messages already
// translated, for the time there is no window.
import type { InGameModel } from '../api/transport';
import type { Translate } from '../i18n';

/** What the mark may say, by the names the shell knows. */
export const inGameKinds = ['sending', 'sent', 'offline', 'later', 'nothing', 'attention', 'silence'] as const;

/** The shortcuts offered: Ctrl and Shift with one key. */
export const inGameShortcuts = ['ctrl+shift+s', 'ctrl+shift+e', 'ctrl+shift+f9'] as const;
export type InGameShortcut = (typeof inGameShortcuts)[number];

export interface InGameChoice {
  on: boolean;
  shortcut: InGameShortcut | null;
  reminder: boolean;
}

export const inGameKey = 'syncsave.ingame';
export const defaultInGame: InGameChoice = { on: true, shortcut: 'ctrl+shift+s', reminder: true };

function isShortcut(value: unknown): value is InGameShortcut {
  return (inGameShortcuts as readonly unknown[]).includes(value);
}

/** The choice kept in this window; what cannot be read is as by default. */
export function readInGame(): InGameChoice {
  try {
    const kept = JSON.parse(localStorage.getItem(inGameKey) ?? 'null') as Partial<Record<keyof InGameChoice, unknown>> | null;
    if (kept === null || typeof kept !== 'object') return defaultInGame;
    return {
      on: typeof kept.on === 'boolean' ? kept.on : defaultInGame.on,
      shortcut: kept.shortcut === null || isShortcut(kept.shortcut) ? kept.shortcut : defaultInGame.shortcut,
      reminder: typeof kept.reminder === 'boolean' ? kept.reminder : defaultInGame.reminder,
    };
  } catch {
    return defaultInGame;
  }
}

export function keepInGame(choice: InGameChoice): void {
  try {
    localStorage.setItem(inGameKey, JSON.stringify(choice));
  } catch {
    // Not kept: as by default at the next start.
  }
}

export const backKey = 'syncsave.back_to_shelf';

/** Whether the window comes back on the shelf after a game it opened: yes unless the player said no. */
export function readBack(): boolean {
  try {
    return localStorage.getItem(backKey) !== 'no';
  } catch {
    return true;
  }
}

export function keepBack(back: boolean): void {
  try {
    localStorage.setItem(backKey, back ? 'yes' : 'no');
  } catch {
    // Not kept: as by default at the next start.
  }
}

/** The name of a shortcut, as the keys of the player say it. */
export function shortcutLabel(shortcut: InGameShortcut, t: Translate): string {
  const key = shortcut.slice(shortcut.lastIndexOf('+') + 1).toUpperCase();
  return t('desktop.ingame.keys', { key });
}

/** What the shell shows over the game for this choice, in this language. */
export function inGameModel(choice: InGameChoice, t: Translate): InGameModel {
  return {
    ...choice,
    texts: Object.fromEntries(
      inGameKinds.map((kind) => [kind, { title: t(`desktop.ingame.${kind}_title`), body: t(`desktop.ingame.${kind}_body`) }]),
    ),
  };
}
