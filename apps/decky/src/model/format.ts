// Formats of the cards, localised by Intl: dates in absolute terms (never
// "yesterday" from the clock of the Deck), durations and sizes with their
// units. A value the Daemon does not know gives null; the caller says so.
import type { StatusResult } from '../backend';
import type { Translate } from '../i18n';

export function formatDate(iso: string | null | undefined, lang: string): string | null {
  if (typeof iso !== 'string' || iso === '') return null;
  const d = new Date(iso);
  if (Number.isNaN(d.getTime())) return null;
  return new Intl.DateTimeFormat(lang, { dateStyle: 'medium', timeStyle: 'short' }).format(d);
}

function unit(lang: string, name: string, value: number, digits = 0): string {
  return new Intl.NumberFormat(lang, { style: 'unit', unit: name, unitDisplay: 'short', maximumFractionDigits: digits }).format(value);
}

/** A session length, measured on the monotonic clock by the Daemon. */
export function formatDuration(ms: number | null | undefined, lang: string, t: Translate): string | null {
  if (typeof ms !== 'number' || !Number.isFinite(ms) || ms < 0) return null;
  const minutes = Math.floor(ms / 60_000);
  if (minutes < 1) return t('decky.duration.under_minute');
  const hours = Math.floor(minutes / 60);
  if (hours === 0) return unit(lang, 'minute', minutes);
  const rest = minutes % 60;
  return rest === 0 ? unit(lang, 'hour', hours) : `${unit(lang, 'hour', hours)} ${unit(lang, 'minute', rest)}`;
}

/** A size in bytes, then kilobytes and megabytes (base 1024), one decimal at most. */
export function formatSize(bytes: number | null | undefined, lang: string): string | null {
  if (typeof bytes !== 'number' || !Number.isFinite(bytes) || bytes < 0) return null;
  if (bytes < 1024) return unit(lang, 'byte', bytes);
  if (bytes < 1024 * 1024) return unit(lang, 'kilobyte', bytes / 1024, 1);
  return unit(lang, 'megabyte', bytes / (1024 * 1024), 1);
}

/** Display names of the emulators of this Deck, from the Bindings of the status. */
export function emulatorNames(status: StatusResult | null | undefined): Map<string, string> {
  const names = new Map<string, string>();
  for (const save of status?.saves ?? []) {
    for (const b of save.bindings ?? []) {
      if (b.display_name && b.display_name.trim() !== '' && !names.has(b.adapter)) names.set(b.adapter, b.display_name);
    }
  }
  return names;
}
