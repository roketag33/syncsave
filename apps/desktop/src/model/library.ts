// Names and refusals of the profiles and playthroughs (AD-25). The main ones
// have no name until the player gives one: the interface names them.
import type { LibraryGame, LibraryPlaythrough, LibraryProfile, LibraryResult } from '../api/client';
import type { Translate } from '../i18n';

export const mainId = 'main';

export function playthroughName(p: LibraryPlaythrough, t: Translate): string {
  return p.name || t('desktop.playthroughs.main');
}

export function profileName(p: LibraryProfile, t: Translate): string {
  return p.name || t('desktop.profiles.main');
}

/** The game of a row of the window; undefined while the library is not known. */
export function libraryGame(library: LibraryResult | null, system: string, titleId: string): LibraryGame | undefined {
  return library?.games.find((g) => g.system === system && g.title_id === titleId);
}

/** The active playthrough of a game that has several, to show it beside its name. */
export function openPlaythrough(library: LibraryResult | null, system: string, titleId: string): LibraryPlaythrough | undefined {
  const list = libraryGame(library, system, titleId)?.playthroughs ?? [];
  return list.length > 1 ? list.find((p) => p.active) : undefined;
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
