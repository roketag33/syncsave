// Entry point of the Decky plugin: wires the controller to Steam, to the
// Python backend and to the screen of Decky. Story 5.1 only: the gate, the
// end of a session and the catch-up on resume. The panel, pairing, conflict
// choice and history come with story 5.2.
import { callable, definePlugin, toaster } from '@decky/api';
import { ModalRoot, showModal, staticClasses } from '@decky/ui';

import { createBackend } from './backend';
import { Controller } from './controller';
import { productName } from './i18n';
import { createSteamPort } from './steam';

function GateModal({ text }: { text: string }) {
  return (
    <ModalRoot bHideCloseIcon bDisableBackgroundDismiss bCancelDisabled bOKDisabled>
      <div>{text}</div>
    </ModalRoot>
  );
}

export default definePlugin(() => {
  const product = productName();
  const controller = new Controller({
    backend: createBackend(callable),
    steam: createSteamPort(),
    screen: {
      showModal(text) {
        const modal = showModal(<GateModal text={text} />);
        return () => modal.Close();
      },
      toast(text) {
        toaster.toast({ title: product, body: text });
      },
    },
  });
  void controller.start();

  return {
    name: product,
    titleView: <div className={staticClasses.Title}>{product}</div>,
    content: <div>{product}</div>,
    icon: <span>{product.charAt(0)}</span>,
    onDismount() {
      controller.stop();
    },
  };
});
