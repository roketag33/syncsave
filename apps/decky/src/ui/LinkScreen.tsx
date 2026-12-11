// "Buy the licence" (level 1) and "Account space" (level 2): an address in
// text and its QR code, to open on a phone or a PC (E05-REQ-64,
// E05-REQ-69). No payment, no field, no input in the plugin (E05-REQ-65).
// The address carries a single-use reference: it is drawn, never logged.
import type { ScreenView } from '../model/panelstate';
import { text } from '../styles';
import { QrCode } from './QrCode';

export function LinkScreen({ view }: { view: ScreenView }) {
  const link = view.link;
  if (!link) return view.loading ? <div style={text.detail}>…</div> : null;
  return (
    <>
      <div style={text.body}>{link.prompt}</div>
      <div style={{ ...text.body, wordBreak: 'break-all', marginTop: 8 }}>{link.url}</div>
      <QrCode modules={link.modules} label={link.url} />
      {link.expires && <div style={text.detail}>{link.expires}</div>}
    </>
  );
}
