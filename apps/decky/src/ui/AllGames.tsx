// "All games" and "History" (level 1): one row per Save of the Deck, each
// with its state; A opens the history of the game (level 2).
import type { PanelState, ScreenView } from '../model/panelstate';
import { RowItem } from './RowItem';

export function AllGames({ state, view }: { state: PanelState; view: ScreenView }) {
  return (
    <>
      {view.rows.map((row, i) => (
        <RowItem key={row.id} state={state} row={row} index={i} focused={view.focus === i} />
      ))}
    </>
  );
}
