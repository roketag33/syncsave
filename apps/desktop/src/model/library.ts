// Names, dates and refusals of the players and their saves (AD-25). The main
// ones have no name until the player gives one: the interface names them.
import type { LibraryGame, LibraryPlaythrough, LibraryProfile, LibraryResult } from '../api/client';
import type { Translate } from '../i18n';

export const mainId = 'main';
/** The bounds of the Service (AD-25). */
export const maxPlayers = 8;
export const maxSaves = 20;
/** The capes of players.png; the outline of a new player comes after them. */
export const capes = 8;

export function playthroughName(p: LibraryPlaythrough, t: Translate): string {
  return p.name || t('desktop.playthroughs.main');
}

export function profileName(p: LibraryProfile, t: Translate): string {
  return p.name || t('desktop.profiles.main');
}

/** The player of this device. */
export function playerHere(library: LibraryResult | null): LibraryProfile | undefined {
  return library?.profiles.find((p) => p.id === library.profile);
}

/** The cape of a player: the same one on every device, whatever the names and the archives. */
export function capeOf(player: LibraryProfile): number {
  return player.rank % capes;
}

/** "Les jeux de Léo", "Les jeux d'Ana": only French has the two forms. */
export function gamesOf(name: string, t: Translate): string {
  const vowel = /^[aeiouœæ]/i.test(name.normalize('NFD'));
  return t(vowel ? 'desktop.games.of_vowel' : 'desktop.games.of', { name });
}

/** The game of a row of the window; undefined while the library is not known. */
export function libraryGame(library: LibraryResult | null, system: string, titleId: string): LibraryGame | undefined {
  return library?.games.find((g) => g.system === system && g.title_id === titleId);
}

/** The save the game opens. */
export function currentSave(game: LibraryGame | undefined): LibraryPlaythrough | undefined {
  return game?.playthroughs.find((p) => p.active);
}

const dayMs = 24 * 60 * 60_000;

/**
 * When a save was made, as somebody says it: "hier, 21 h 14", "mardi, 18 h 02",
 * "12 décembre, 9 h 30". The date is the one of the Service (INV-16); the clock
 * of this device only chooses the words.
 */
export function formatWhen(iso: string | undefined, lang: string, now: Date = new Date()): string | null {
  if (!iso) return null;
  const at = new Date(iso);
  if (Number.isNaN(at.getTime())) return null;
  // Days of the calendar: noon to noon, so that a change of hour does not count.
  const noon = (d: Date) => new Date(d.getFullYear(), d.getMonth(), d.getDate(), 12).getTime();
  const days = Math.round((noon(now) - noon(at)) / dayMs);
  let day: string;
  if (days === 0 || days === 1) day = new Intl.RelativeTimeFormat(lang, { numeric: 'auto' }).format(-days, 'day');
  else if (days > 1 && days < 7) day = new Intl.DateTimeFormat(lang, { weekday: 'long' }).format(at);
  else {
    // The year only when the month does not say it.
    const year = Math.abs(days) < 300 ? undefined : ('numeric' as const);
    day = new Intl.DateTimeFormat(lang, { day: 'numeric', month: 'long', year }).format(at);
  }
  const time = new Intl.DateTimeFormat(lang, { hour: 'numeric', minute: '2-digit' }).format(at);
  return `${day}, ${lang === 'fr' ? time.replace(/^0?(\d+):/, '$1\u00a0h\u00a0') : time}`;
}

/** How this device calls itself: "sur ce PC", "sur ce Mac", else "sur cet appareil". */
export function hereKey(platform: string | undefined): string {
  return platform === 'windows' || platform === 'macos' ? `desktop.playthroughs.here_${platform}` : 'desktop.playthroughs.here';
}

/** When and where a save was made last; empty when nobody knows. */
export function savedText(save: LibraryPlaythrough, t: Translate, lang: string, platform?: string, now?: Date): string {
  const when = formatWhen(save.last_saved_at, lang, now);
  const where = save.last_on_this_device
    ? t(hereKey(platform))
    : save.last_device_name
      ? t('desktop.playthroughs.on_device', { device: save.last_device_name })
      : null;
  if (when === null && !save.started) return t('desktop.playthroughs.not_started');
  return [when, where].filter((part) => part !== null).join(', ');
}

const errors = new Set([
  'too_many_profiles',
  'too_many_playthroughs',
  'playthrough_not_played',
  'emulator_open',
  'playthrough_not_sent',
  'invalid_request',
  'service_unreachable',
]);

export function libraryErrorKey(code: string): string {
  return `desktop.library.error.${errors.has(code) ? code : 'generic'}`;
}
