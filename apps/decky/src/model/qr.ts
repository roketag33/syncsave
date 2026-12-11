// The QR code of an address (story 5.3): the modules of the code, encoded by
// qrcode-generator (error correction M, version chosen by the length), and
// the SVG path that draws them. The component only draws the path, black on
// white with a quiet zone of 4 modules, so that a phone reads it on the Deck.
import qrcode from 'qrcode-generator';

/** The quiet zone around the code, in modules (ISO/IEC 18004). */
export const quietZone = 4;

/** The modules of the QR code of text, dark = true, row by row. */
export function qrModules(text: string): boolean[][] {
  const qr = qrcode(0, 'M');
  qr.addData(text, 'Byte');
  qr.make();
  const n = qr.getModuleCount();
  const rows: boolean[][] = [];
  for (let r = 0; r < n; r++) {
    const row: boolean[] = [];
    for (let c = 0; c < n; c++) row.push(qr.isDark(r, c));
    rows.push(row);
  }
  return rows;
}

/** The side of the drawing in modules, quiet zone included. */
export function qrSide(modules: readonly (readonly boolean[])[]): number {
  return modules.length + 2 * quietZone;
}

/** One SVG path of every dark module, in module units, shifted by the quiet zone. */
export function qrPath(modules: readonly (readonly boolean[])[]): string {
  const parts: string[] = [];
  modules.forEach((row, r) => {
    row.forEach((dark, c) => {
      if (dark) parts.push(`M${c + quietZone} ${r + quietZone}h1v1h-1z`);
    });
  });
  return parts.join('');
}
