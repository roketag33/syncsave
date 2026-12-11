// Pairing with the controller (ECR-31): without an account, the two ways
// only, the focus on "I already use it elsewhere"; joining shows the code in
// 28 px with what is left of its validity. No password, nothing typed.
import type { PanelState, ScreenView } from '../model/panelstate';
import { text } from '../styles';
import { RowItem } from './RowItem';

export function Pairing({ state, view }: { state: PanelState; view: ScreenView }) {
  if (view.code) {
    return (
      <>
        <div style={text.body}>{view.code.prompt}</div>
        <div style={text.code}>{view.code.code}</div>
        {view.code.countdown && <div style={text.detail}>{view.code.countdown}</div>}
        {view.note && <div style={text.detail}>{view.note}</div>}
      </>
    );
  }
  return (
    <>
      {view.rows.map((row, i) => (
        <RowItem key={row.id} state={state} row={row} index={i} focused={view.focus === i} />
      ))}
      {view.note && <div style={text.detail}>{view.note}</div>}
    </>
  );
}
