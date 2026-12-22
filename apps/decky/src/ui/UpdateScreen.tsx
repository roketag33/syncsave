// "Update" (level 1, story 5.4): what is installed and what is published, the
// progress or the cause of a failure (INV-9), the button that installs, and
// the address where Decky finds the new plugin.
import type { PanelState, ScreenView } from '../model/panelstate';
import { text, toneColors } from '../styles';
import { LinkScreen } from './LinkScreen';
import { RowItem } from './RowItem';

export function UpdateScreen({ state, view }: { state: PanelState; view: ScreenView }) {
  return (
    <>
      <div role="status" style={text.body}>
        {view.lines?.map((line) => (
          <div key={line} style={{ marginTop: 4 }}>
            {line}
          </div>
        ))}
        {view.failure && <div style={{ color: toneColors.error, marginTop: 4 }}>{view.failure}</div>}
      </div>
      {view.rows.map((row, i) => (
        <RowItem key={row.id} state={state} row={row} index={i} focused={view.focus === i} />
      ))}
      {view.link && <LinkScreen view={view} />}
    </>
  );
}
