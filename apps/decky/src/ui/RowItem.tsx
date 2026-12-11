// A row of the panel: a Focusable that tells the model where the focus is
// and passes A (pressed and released) to it. The focused row takes the
// focus-ring-controller ring; a state shows its icon and its word, never a
// colour alone.
import { Focusable, type GamepadEvent } from '@decky/ui';

import type { PanelState, Row } from '../model/panelstate';
import { focusClass, rowStyle, text, toneColors } from '../styles';
import { HoldGauge } from './HoldGauge';

const okButton = 1;

export function RowItem({ state, row, index, focused }: { state: PanelState; row: Row; index: number; focused: boolean }) {
  const onDown = (e: GamepadEvent) => {
    if (e.detail.button === okButton) {
      // A acts on this row even if its focus event has not reached the state yet.
      state.setFocus(index);
      state.button({ button: 'A', down: true, repeat: e.detail.is_repeat === true });
    }
  };
  const onUp = (e: GamepadEvent) => {
    if (e.detail.button === okButton) state.button({ button: 'A', down: false });
  };
  return (
    <Focusable
      focusClassName={focusClass}
      onGamepadFocus={() => state.setFocus(index)}
      onButtonDown={onDown}
      onButtonUp={onUp}
      onOKButton={() => {}}
      style={rowStyle(focused)}
    >
      <div style={{ display: 'flex', justifyContent: 'space-between', gap: 8, ...text.body }}>
        <span>
          {row.icon && row.kind !== 'game' ? `${row.icon} ` : ''}
          {row.label}
        </span>
        {row.stateLabel && (
          <span style={{ color: row.tone ? toneColors[row.tone] : undefined }}>
            {row.icon} {row.stateLabel}
          </span>
        )}
        {row.mark && <span>{row.mark}</span>}
      </div>
      {row.detail && <div style={text.detail}>{row.detail}</div>}
      {row.cause && <div style={{ ...text.detail, color: toneColors.error }}>{row.cause}</div>}
      {row.lines?.map((line) => (
        <div key={line.id} style={text.detail}>
          {line.text}
          {line.warning ? ` · ⚠ ${line.warning}` : ''}
        </div>
      ))}
      {focused && row.hold && (row.progress ?? 0) > 0 && (
        <>
          <div style={text.body}>{row.confirm}</div>
          <HoldGauge progress={row.progress ?? 0} />
        </>
      )}
    </Focusable>
  );
}
