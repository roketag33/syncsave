// The history of a game (ECR-34, level 2): its Versions in the order the
// Service received them, as compact cards; A held 800 ms restores one
// (or a press, with the simple press of the settings).
import type { PanelState, ScreenView } from '../model/panelstate';
import { text } from '../styles';
import { RowItem } from './RowItem';

export function HistoryScreen({ state, view }: { state: PanelState; view: ScreenView }) {
  if (view.rows.length === 0 && !view.message) return <div style={text.detail}>…</div>;
  return (
    <>
      {view.rows.map((row, i) => (
        <RowItem key={row.id} state={state} row={row} index={i} focused={view.focus === i} />
      ))}
    </>
  );
}
