// The menu bar of macOS: every displayed text comes from the web view, the
// shell builds the entries (set_app_menu).
import type { AppMenuLabels } from '../api/transport';
import type { Translate } from '../i18n';

export const appMenuEntries = [
  'about',
  'hide',
  'hide_others',
  'show_all',
  'quit',
  'edit',
  'undo',
  'redo',
  'cut',
  'copy',
  'paste',
  'select_all',
  'window',
  'minimize',
  'close',
] as const satisfies readonly (keyof AppMenuLabels)[];

export function appMenuLabels(t: Translate): AppMenuLabels {
  return Object.fromEntries(appMenuEntries.map((id) => [id, t(`desktop.menubar.${id}`)])) as AppMenuLabels;
}
