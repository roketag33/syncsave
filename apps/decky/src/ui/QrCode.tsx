// The QR code of an address (story 5.3): dark modules on white, with a
// quiet zone of 4 modules, about 200 px wide so that a phone reads it on the
// screen of the Deck. The modules come from model/qr.ts.
import { qrPath, qrSide } from '../model/qr';
import { qrStyle } from '../styles';

export function QrCode({ modules, label }: { modules: boolean[][]; label: string }) {
  const side = qrSide(modules);
  return (
    <svg
      role="img"
      aria-label={label}
      width={qrStyle.size}
      height={qrStyle.size}
      viewBox={`0 0 ${side} ${side}`}
      shapeRendering="crispEdges"
      style={{ display: 'block', margin: '8px auto' }}
    >
      <rect width={side} height={side} fill={qrStyle.light} />
      <path d={qrPath(modules)} fill={qrStyle.dark} />
    </svg>
  );
}
