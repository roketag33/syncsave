// The words of a save and of a player: days as somebody says them, whatever the
// clock of the device, and capes that follow the rank of the Service.
import { describe, expect, it } from 'vitest';
import { createTranslator, languages } from '../i18n';
import { capeOf, formatWhen, gamesOf, hereKey, savedText } from './library';

const now = new Date(2027, 0, 1, 15, 0);
const at = (...d: [number, number, number, number, number]) => new Date(...d).toISOString();
const nb = '\u00a0';

describe('formatWhen', () => {
  it('says the day as somebody would', () => {
    expect(formatWhen(at(2027, 0, 1, 9, 5), 'fr', now)).toBe(`aujourd\u2019hui, 9${nb}h${nb}05`);
    expect(formatWhen(at(2026, 11, 31, 21, 14), 'fr', now)).toBe(`hier, 21${nb}h${nb}14`);
    expect(formatWhen(at(2026, 11, 29, 18, 2), 'fr', now)).toBe(`mardi, 18${nb}h${nb}02`);
    expect(formatWhen(at(2026, 11, 12, 8, 0), 'fr', now)).toBe(`12 décembre, 8${nb}h${nb}00`);
    expect(formatWhen(at(2027, 2, 3, 8, 0), 'fr', new Date(2028, 5, 1))).toBe(`3 mars 2027, 8${nb}h${nb}00`);
    expect(formatWhen(at(2026, 11, 31, 21, 14), 'en', now)).toMatch(/^yesterday, 9:14\sPM$/);
    expect(formatWhen(at(2026, 11, 31, 21, 14), 'es', now)).toBe('ayer, 21:14');
  });

  it('gives the date when the clock of the device is late, and nothing without one', () => {
    expect(formatWhen(at(2027, 0, 3, 8, 0), 'fr', now)).toBe(`3 janvier, 8${nb}h${nb}00`);
    expect(formatWhen(undefined, 'fr', now)).toBeNull();
    expect(formatWhen('not a date', 'fr', now)).toBeNull();
  });
});

describe('savedText', () => {
  const t = createTranslator('fr');
  const save = { id: 'main', active: true, here: true, started: true };
  it('says what it knows, and no more', () => {
    const iso = at(2026, 11, 31, 21, 14);
    expect(savedText({ ...save, last_saved_at: iso, last_device_name: 'PC', last_on_this_device: true }, t, 'fr', 'windows', now)).toBe(`hier, 21${nb}h${nb}14, sur ce PC`);
    expect(savedText({ ...save, last_saved_at: iso, last_device_name: 'Retroid' }, t, 'fr', 'windows', now)).toBe(`hier, 21${nb}h${nb}14, sur Retroid`);
    expect(savedText(save, t, 'fr')).toBe('');
    expect(savedText({ ...save, started: false }, t, 'fr')).toBe('Pas encore commencée');
  });

  it('names this device by its system', () => {
    for (const lang of languages) {
      const tr = createTranslator(lang);
      for (const system of ['windows', 'macos', 'linux', undefined]) expect(tr(hereKey(system))).not.toContain('desktop.');
    }
  });
});

describe('players', () => {
  it('elides in French only', () => {
    expect(gamesOf('Élodie', createTranslator('fr'))).toBe("Les jeux d'Élodie");
    expect(gamesOf('Zoé', createTranslator('fr'))).toBe('Les jeux de Zoé');
    expect(gamesOf('Ana', createTranslator('en'))).toBe("Ana's games");
    expect(gamesOf('Ana', createTranslator('es'))).toBe('Los juegos de Ana');
  });

  it('gives a cape by rank, again from the first one after eight', () => {
    expect([0, 7, 8].map((rank) => capeOf({ id: 'main', rank }))).toEqual([0, 7, 0]);
  });
});
