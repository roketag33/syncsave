// E04-REQ-06, E04-REQ-07: the notification menu and its icon follow the
// global state; labels come from the catalogue.
import { describe, expect, it } from 'vitest';
import { catalog, createTranslator, type Translate } from '../i18n';
import type { GlobalState } from './global';
import { maxTooltip, trayModel } from './tray';

const t = createTranslator('fr');
const product = catalog.fr['product.name'] ?? '';

const ok: GlobalState = { icon: 'ok', textKey: 'desktop.status.ok', animated: false, offline: false };
const stopped: GlobalState = { icon: 'error', textKey: 'desktop.status.stopped', animated: false, offline: false };

describe('trayModel', () => {
  it('lists the status line (inactive), Sync now, Open and Quit', () => {
    const m = trayModel(ok, 0, t);
    expect(m.items).toEqual([
      { id: 'status', label: t('desktop.status.ok'), enabled: false },
      { id: 'sync_now', label: t('desktop.action.sync_now'), enabled: true },
      { id: 'open', label: t('desktop.action.open'), enabled: true },
      { id: 'quit', label: t('desktop.action.quit'), enabled: true },
    ]);
  });

  it('adds the saves to decide only when there are some', () => {
    const m = trayModel({ icon: 'attention', textKey: 'desktop.conflicts', textArgs: { n: 2 }, animated: false, offline: false }, 2, t);
    expect(m.items.map((i) => i.id)).toEqual(['status', 'sync_now', 'open', 'conflicts', 'quit']);
    expect(m.items[3]).toEqual({ id: 'conflicts', label: t('desktop.action.conflicts', { n: 2 }), enabled: true });
    expect(m.items[0]?.label).toBe(t('desktop.conflicts', { n: 2 }));
  });

  it('disables Sync now while the synchronisation is stopped', () => {
    const m = trayModel(stopped, 0, t);
    expect(m.items.find((i) => i.id === 'sync_now')?.enabled).toBe(false);
    expect(m.items.find((i) => i.id === 'open')?.enabled).toBe(true);
    expect(m.icon).toBe('error');
  });

  it('uses the icon of the global state', () => {
    for (const icon of ['ok', 'syncing', 'attention', 'error', 'offline'] as const) {
      expect(trayModel({ ...ok, icon }, 0, t).icon).toBe(icon);
    }
  });

  it('names the product and the state in the tooltip, cut at the limit', () => {
    expect(trayModel(ok, 0, t).tooltip).toBe(`${product} · ${t('desktop.status.ok')}`);
    const long: Translate = (key) => (key === 'product.name' ? product : 'x'.repeat(300));
    const tooltip = trayModel(ok, 0, long).tooltip;
    expect(tooltip.length).toBe(maxTooltip);
    expect(tooltip.endsWith('…')).toBe(true);
    expect(tooltip.startsWith(`${product} · `)).toBe(true);
  });
});
