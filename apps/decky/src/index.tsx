// Entry point of the Decky plugin: wires the controller to Steam, to the
// Python backend and to the screen of Decky. Story 5.1: the gate, the end
// of a session and the catch-up on resume. Story 5.2: the panel, the
// pairing, the conflict modal and the history, all with the controller.
import { callable, definePlugin, toaster } from '@decky/api';
import { ModalRoot, showModal, staticClasses } from '@decky/ui';

import { createBackend } from './backend';
import { Controller } from './controller';
import { productName } from './i18n';
import type { ConflictFlow } from './model/conflicts';
import { FirstLaunch } from './model/firstlaunch';
import { loadSimplePress } from './settings';
import { createSteamPort } from './steam';
import { text } from './styles';
import { ConflictModal } from './ui/ConflictModal';
import { Panel, createPanelState } from './ui/Panel';

function GateModal({ text: message }: { text: string }) {
  return (
    <ModalRoot bHideCloseIcon bDisableBackgroundDismiss bCancelDisabled bOKDisabled>
      <div style={text.body}>{message}</div>
    </ModalRoot>
  );
}

/**
 * Shows the conflict modal until the flow is over. Should Steam close the
 * modal on its own while Conflicts remain, it opens again on the next one
 * [HYPOTHÈSE : onCancel of ModalRoot may close the modal itself].
 */
function showConflicts(flow: ConflictFlow): void {
  let reopen = flow.entries.length + 2;
  const open = () => {
    const modal = showModal(<ConflictModal flow={flow} />);
    void flow.finished.then(() => modal.Close());
    void modal.ClosedPromise.then(() => {
      // While a choice or a postponement is in flight, B was Steam's, not a
      // Conflict skipped: reopen without spending the budget.
      if (!flow.isClosed && (flow.busy || reopen-- > 0)) open();
      else if (!flow.isClosed) flow.close();
    });
  };
  open();
}

export default definePlugin(() => {
  const product = productName();
  const backend = createBackend(callable);
  const controller = new Controller({
    backend,
    steam: createSteamPort(),
    screen: {
      showModal(message) {
        const modal = showModal(<GateModal text={message} />);
        return () => modal.Close();
      },
      toast(message) {
        toaster.toast({ title: product, body: message });
      },
      showConflicts,
    },
    simplePress: () => loadSimplePress(),
  });
  void controller.start();
  // E05-REQ-61: once per load, when the Deck has no account yet.
  const firstLaunch = new FirstLaunch(backend);
  void firstLaunch.atLoad();
  const panel = createPanelState(backend, controller, firstLaunch);

  return {
    name: product,
    titleView: <div className={staticClasses.Title}>{product}</div>,
    content: <Panel state={panel} />,
    icon: <span>{product.charAt(0)}</span>,
    onDismount() {
      panel.dispose();
      controller.stop();
    },
  };
});
