// The message of a refused operation (INV-9): every failure says something.
// A code with its own text has a decky.error.<code> key; the others take
// the fallback of the operation.
import { unreachable } from '../backend';

export const errorCodes = [
  'service_unreachable',
  'not_enrolled',
  'already_linked',
  'too_many_accounts',
  'too_many_pairings',
  'pairing_code_invalid',
  'pairing_code_expired',
  'pairing_code_used',
  'too_many_code_attempts',
  'unsent_version',
  'conflict_closed',
  'conflict_open',
  'version_gone',
] as const;

/** Codes that say the same as one with a text of its own. */
const aliases: Readonly<Record<string, string>> = {
  unknown_version: 'conflict_closed',
  storage_blob_missing: 'version_gone',
};

export function errorKey(code: string, fallback: string): string {
  if (code === unreachable) return 'decky.toast.daemon_unreachable';
  const own = aliases[code] ?? code;
  return (errorCodes as readonly string[]).includes(own) ? `decky.error.${own}` : fallback;
}
