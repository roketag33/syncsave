// The refusals of the setup, and of an emulator shown by hand, in words.

/** Codes of a refused setup operation that have their own message. */
export const setupErrorCodes = [
  'invalid_server_url',
  'service_unreachable',
  'service_error',
  'storage_not_offered',
  'too_many_accounts',
  'daemon_unreachable',
  'invalid_path',
] as const;

export function setupErrorKey(code: string): string {
  return (setupErrorCodes as readonly string[]).includes(code) ? `desktop.setup.error.${code}` : 'desktop.setup.error.generic';
}
