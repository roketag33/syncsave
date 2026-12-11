// The conflict modal (ECR-33): two cards of the same weight side by side,
// none selected, no default button; the focus starts outside the cards.
// A held on a card keeps its Version, B is "later", Y shows the details. A
// thin view of ConflictFlow.
import { Focusable, ModalRoot, type GamepadEvent } from '@decky/ui';
import { useEffect, useReducer } from 'react';

import type { ConflictFlow } from '../model/conflicts';
import { colors, css, focusClass, focusRing, text, toneColors } from '../styles';
import { HoldGauge } from './HoldGauge';

const okButton = 1;
const gaugeTickMs = 50;

export function ConflictModal({ flow }: { flow: ConflictFlow; closeModal?: () => void }) {
  const [, render] = useReducer((n: number) => n + 1, 0);
  useEffect(() => flow.subscribe(() => render()), [flow]);
  useEffect(() => {
    const id = globalThis.setInterval(() => {
      const p = flow.progress();
      if (p > 0 && p < 1) render();
    }, gaugeTickMs);
    return () => globalThis.clearInterval(id);
  }, [flow]);

  const view = flow.view();
  const onDown = (e: GamepadEvent) => {
    if (e.detail.button === okButton) flow.button({ button: 'A', down: true, repeat: e.detail.is_repeat === true });
  };
  const onUp = (e: GamepadEvent) => {
    if (e.detail.button === okButton) flow.button({ button: 'A', down: false });
  };
  const later = () => flow.button({ button: 'B', down: true });
  const details = () => flow.button({ button: 'Y', down: true });

  return (
    <ModalRoot bAllowFullSize bHideCloseIcon bDisableBackgroundDismiss onCancel={later}>
      <style>{css}</style>
      {/* B reaches onCancel of ModalRoot only: one B, one Conflict. */}
      <Focusable onOptionsButton={details}>
        <div style={text.title}>{view.title}</div>
        {view.position && <div style={text.detail}>{view.position}</div>}
        <div style={text.body}>{view.body}</div>
        <Focusable style={{ display: 'flex', gap: 16, marginTop: 12 }} flow-children="horizontal">
          {view.cards.map((card, i) => (
            <Focusable
              key={card.versionId}
              focusClassName={focusClass}
              onGamepadFocus={() => flow.focusCard(i)}
              onButtonDown={onDown}
              onButtonUp={onUp}
              onOKButton={() => {}}
              style={{
                flex: 1,
                padding: 12,
                borderRadius: 12,
                background: card.focused ? focusRing.background : colors.surface,
                outline: card.focused ? `${focusRing.width}px solid ${focusRing.color}` : `1px solid ${colors.border}`,
              }}
            >
              {card.rows.map((row) => (
                <div key={row.id} style={row.id === 'origin' ? text.title : text.body}>
                  {row.text}
                  {row.warning && <div style={{ ...text.detail, color: toneColors.attention }}>⚠ {row.warning}</div>}
                </div>
              ))}
              {view.details && <div style={text.detail}>{card.versionId.replace(/^sha256:/, '').slice(0, 12)}</div>}
              {card.focused && card.progress > 0 && <HoldGauge progress={card.progress} />}
            </Focusable>
          ))}
        </Focusable>
        <Focusable preferredFocus onGamepadFocus={() => flow.focusCard(null)} onOKButton={() => {}} style={{ marginTop: 12 }}>
          <div style={text.body}>{view.reassure}</div>
          <div style={text.help}>{view.help.map((h) => `${h.button}: ${h.label}`).join(' · ')}</div>
        </Focusable>
      </Focusable>
    </ModalRoot>
  );
}
