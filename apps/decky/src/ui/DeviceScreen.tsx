// "Device and account" (level 1) of a linked Deck: the simple press setting
// (E05-REQ-58) and "add a device", whose code is typed with the Steam
// keyboard (E05-REQ-46). No pairing of the Deck itself is asked here
// (E05-REQ-47), nor any licence key, rename or removal. Story 5.3 adds the
// days of trial left and "Account space" (a link and its QR code, level 2).
import { TextField, ToggleField } from '@decky/ui';

import type { PanelState, ScreenView } from '../model/panelstate';
import { text } from '../styles';
import { RowItem } from './RowItem';

export function DeviceScreen({ state, view }: { state: PanelState; view: ScreenView }) {
  return (
    <>
      {view.note && <div style={text.detail}>{view.note}</div>}
      {/* Story 5.3: the days of trial left, counted by the Daemon on the Service time (E05-REQ-68). */}
      {view.trial && <div style={text.body}>{view.trial}</div>}
      {view.rows.map((row, i) => {
        if (row.kind === 'simple_press') {
          return (
            <div key={row.id} onFocus={() => state.setFocus(i)} style={text.body}>
              <ToggleField label={row.label} checked={row.checked === true} onChange={(on) => state.setSimplePress(on)} />
            </div>
          );
        }
        if (row.kind === 'pair_code') {
          return (
            <div key={row.id} style={text.body}>
              <TextField
                label={row.label}
                value={state.pairText}
                onFocus={() => state.setFocus(i)}
                onChange={(e) => state.setPairText(e.target.value)}
              />
            </div>
          );
        }
        return <RowItem key={row.id} state={state} row={row} index={i} focused={view.focus === i} />;
      })}
    </>
  );
}
