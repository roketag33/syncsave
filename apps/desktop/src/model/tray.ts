// The notification menu (ECR-22, E04-REQ-06): the status line (inactive),
// Sync now, Open, "Needs your choice ({n})" when n > 0, Quit; the icon of the
// global state (E04-REQ-07). Labels are translated here; the native shell
// only draws them.
import type { TrayModel } from '../api/transport';
import type { Translate } from '../i18n';
import type { GlobalState } from './global';

export const maxTooltip = 120;

export function trayModel(global: GlobalState, conflicts: number, t: Translate): TrayModel {
  const statusText = t(global.textKey, global.textArgs);
  const tooltip = `${t('product.name')} · ${statusText}`;
  const items: TrayModel['items'] = [
    { id: 'status', label: statusText, enabled: false },
    { id: 'sync_now', label: t('desktop.action.sync_now'), enabled: global.textKey !== 'desktop.status.stopped' },
    { id: 'open', label: t('desktop.action.open'), enabled: true },
  ];
  if (conflicts > 0) items.push({ id: 'conflicts', label: t('desktop.action.conflicts', { n: conflicts }), enabled: true });
  items.push({ id: 'quit', label: t('desktop.action.quit'), enabled: true });
  return {
    icon: global.icon,
    tooltip: tooltip.length > maxTooltip ? tooltip.slice(0, maxTooltip - 1) + '…' : tooltip,
    items,
  };
}
