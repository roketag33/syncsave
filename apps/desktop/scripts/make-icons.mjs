// Draws the icons of the desktop application as deterministic RGBA PNG and
// ICO files (Tauri needs RGBA): the application icon and one notification
// icon per global state (E04-REQ-07). Both have the mark of the site; a state
// adds a badge, a neutral shape in the colours of DESIGN.md; no text. The
// produced files are committed; run `npm run icons` after changing this script.
import { mkdir, writeFile } from 'node:fs/promises';
import { dirname, join } from 'node:path';
import { fileURLToPath } from 'node:url';
import { deflateSync } from 'node:zlib';

const iconsDir = fileURLToPath(new URL('../src-tauri/icons/', import.meta.url));

// DESIGN.md tokens.
const colors = {
  surface: [0x11, 0x13, 0x18],
  ink: [0xec, 0xee, 0xf2],
  inkOnAttention: [0x1a, 0x12, 0x00],
  ok: [0x4f, 0xc9, 0x8b],
  sync: [0x8a, 0xb4, 0xff],
  attention: [0xf2, 0xb8, 0x4b],
  error: [0xff, 0x7a, 0x7a],
  neutral: [0xa9, 0xb0, 0xbc],
};

// --- PNG encoding -----------------------------------------------------------

const crcTable = Array.from({ length: 256 }, (_, n) => {
  let c = n;
  for (let k = 0; k < 8; k++) c = c & 1 ? 0xedb88320 ^ (c >>> 1) : c >>> 1;
  return c >>> 0;
});

function crc32(buf) {
  let c = 0xffffffff;
  for (const b of buf) c = crcTable[(c ^ b) & 0xff] ^ (c >>> 8);
  return (c ^ 0xffffffff) >>> 0;
}

function chunk(type, data) {
  const out = Buffer.alloc(12 + data.length);
  out.writeUInt32BE(data.length, 0);
  out.write(type, 4, 'ascii');
  data.copy(out, 8);
  out.writeUInt32BE(crc32(out.subarray(4, 8 + data.length)), 8 + data.length);
  return out;
}

/** Encodes size x size RGBA pixels (Uint8Array) as a PNG, colour type 6. */
function png(size, rgba) {
  const ihdr = Buffer.alloc(13);
  ihdr.writeUInt32BE(size, 0);
  ihdr.writeUInt32BE(size, 4);
  ihdr[8] = 8; // bit depth
  ihdr[9] = 6; // RGBA
  const raw = Buffer.alloc(size * (size * 4 + 1));
  for (let y = 0; y < size; y++) {
    raw[y * (size * 4 + 1)] = 0; // filter: none
    Buffer.from(rgba.buffer, rgba.byteOffset + y * size * 4, size * 4).copy(raw, y * (size * 4 + 1) + 1);
  }
  return Buffer.concat([
    Buffer.from([0x89, 0x50, 0x4e, 0x47, 0x0d, 0x0a, 0x1a, 0x0a]),
    chunk('IHDR', ihdr),
    chunk('IDAT', deflateSync(raw, { level: 9 })),
    chunk('IEND', Buffer.alloc(0)),
  ]);
}

/** Wraps PNG images in an ICO file (PNG entries, 32 bits per pixel). */
function ico(images) {
  const header = Buffer.alloc(6 + 16 * images.length);
  header.writeUInt16LE(0, 0);
  header.writeUInt16LE(1, 2);
  header.writeUInt16LE(images.length, 4);
  let offset = header.length;
  images.forEach(({ size, data }, i) => {
    const e = 6 + 16 * i;
    header[e] = size >= 256 ? 0 : size;
    header[e + 1] = size >= 256 ? 0 : size;
    header[e + 2] = 0;
    header[e + 3] = 0;
    header.writeUInt16LE(1, e + 4);
    header.writeUInt16LE(32, e + 6);
    header.writeUInt32LE(data.length, e + 8);
    header.writeUInt32LE(offset, e + 12);
    offset += data.length;
  });
  return Buffer.concat([header, ...images.map((im) => im.data)]);
}

/** Wraps PNG images in an ICNS file, the icon of macOS: [type, PNG] entries. */
function icns(entries) {
  const blocks = entries.map(([type, data]) => {
    const head = Buffer.alloc(8);
    head.write(type, 0, 'ascii');
    head.writeUInt32BE(8 + data.length, 4);
    return Buffer.concat([head, data]);
  });
  const body = Buffer.concat(blocks);
  const head = Buffer.alloc(8);
  head.write('icns', 0, 'ascii');
  head.writeUInt32BE(8 + body.length, 4);
  return Buffer.concat([head, body]);
}

// --- Drawing ----------------------------------------------------------------

/** Distance from p to the segment ab. */
function segment(px, py, ax, ay, bx, by) {
  const dx = bx - ax;
  const dy = by - ay;
  const t = Math.max(0, Math.min(1, ((px - ax) * dx + (py - ay) * dy) / (dx * dx + dy * dy)));
  return Math.hypot(px - ax - t * dx, py - ay - t * dy);
}

function roundedBox(px, py, cx, cy, hw, hh, r) {
  const qx = Math.abs(px - cx) - hw + r;
  const qy = Math.abs(py - cy) - hh + r;
  return Math.hypot(Math.max(qx, 0), Math.max(qy, 0)) + Math.min(Math.max(qx, qy), 0) - r;
}

/**
 * Renders layers on a size x size canvas in unit coordinates (0..1), with
 * 4x4 supersampling. Each layer is [colour, inside(x, y)].
 */
function render(size, layers) {
  const out = new Uint8Array(size * size * 4);
  const n = 4;
  for (let y = 0; y < size; y++) {
    for (let x = 0; x < size; x++) {
      let r = 0;
      let g = 0;
      let b = 0;
      let a = 0;
      for (let sy = 0; sy < n; sy++) {
        for (let sx = 0; sx < n; sx++) {
          const u = (x + (sx + 0.5) / n) / size;
          const v = (y + (sy + 0.5) / n) / size;
          let colour = null;
          for (const [c, inside] of layers) if (inside(u, v)) colour = c;
          if (colour) {
            r += colour[0];
            g += colour[1];
            b += colour[2];
            a += 1;
          }
        }
      }
      const i = (y * size + x) * 4;
      if (a > 0) {
        out[i] = Math.round(r / a);
        out[i + 1] = Math.round(g / a);
        out[i + 2] = Math.round(b / a);
      }
      out[i + 3] = Math.round((255 * a) / (n * n));
    }
  }
  return out;
}

const disc = (u, v) => Math.hypot(u - 0.5, v - 0.5) <= 0.47;
const stroke = 0.075;

const glyphs = {
  // Ring with a gap, as a turning arrow.
  syncing: (u, v) => {
    const d = Math.hypot(u - 0.5, v - 0.5);
    const angle = Math.atan2(v - 0.5, u - 0.5);
    const head = segment(u, v, 0.74, 0.38, 0.74, 0.5) <= stroke * 0.9 || segment(u, v, 0.74, 0.5, 0.62, 0.5) <= stroke * 0.9;
    return (Math.abs(d - 0.22) <= stroke && !(angle > -0.2 && angle < 0.9)) || head;
  },
  // Two pages.
  attention: (u, v) =>
    Math.abs(roundedBox(u, v, 0.44, 0.45, 0.13, 0.17, 0.03)) <= stroke * 0.6 ||
    Math.abs(roundedBox(u, v, 0.56, 0.57, 0.13, 0.17, 0.03)) <= stroke * 0.6,
  // Exclamation mark.
  error: (u, v) => segment(u, v, 0.5, 0.26, 0.5, 0.56) <= stroke || Math.hypot(u - 0.5, v - 0.72) <= stroke * 1.1,
  // A bar: nothing passes.
  offline: (u, v) => segment(u, v, 0.3, 0.5, 0.7, 0.5) <= stroke * 1.2,
};

const trayColours = {
  ok: null, // the mark alone
  syncing: [colors.sync, colors.surface],
  attention: [colors.attention, colors.inkOnAttention],
  error: [colors.error, colors.surface],
  offline: [colors.neutral, colors.surface],
};

// The mark of the site (web/landing/static/img/icon.png): two boxes linked by
// the save, on the same squares. `#` the tile, `o` the boxes, `*` the save.
const mark = `
...##################...
..####################..
.######################.
########################
########################
####oooooooooo##########
###oooooooooooo#########
###oo########oo#########
###oo########oo#########
###oo#####oooooooooo####
###oo####oooooooooooo###
###oo####oo**oo####oo###
###oo####oo**oo####oo###
###oooooooooooo####oo###
####oooooooooo#####oo###
#########oo########oo###
#########oo########oo###
#########oooooooooooo###
##########oooooooooo####
########################
########################
.######################.
..####################..
...##################...`
  .trim()
  .split('\n');
const markColours = { '#': [0x12, 0x2d, 0x3b], o: [0xff, 0xf6, 0xda], '*': [0xff, 0xcf, 0x4d] };

/** The layers of the mark, its tile covering `side` of the icon. */
function markLayers(side) {
  const at = (u) => Math.floor(((u - 0.5) / side + 0.5) * mark.length);
  return Object.entries(markColours).map(([square, colour]) => [colour, (u, v) => mark[at(v)]?.[at(u)] === square]);
}

/** The icon of macOS: the same drawing in the margins its icons have. */
function macIcon(size) {
  return render(size, markLayers(0.804));
}

function appIcon(size) {
  return render(size, markLayers(1));
}

/**
 * The icon of a state: the mark, so that the player recognises the application,
 * with a badge of the state in its corner. Nothing to tell: no badge.
 */
function trayIcon(name, size) {
  const layers = markLayers(1);
  if (name === 'ok') return render(size, layers);
  const [bg, fg] = trayColours[name];
  const [side, x, y] = [0.62, 0.38, 0.38];
  const at = (inside) => (u, v) => inside((u - x) / side, (v - y) / side);
  const middle = [x + side / 2, y + side / 2];
  const near = (u, v) =>
    Math.hypot(u - middle[0], v - middle[1]) <= 0.47 * side + 0.05 || (u > middle[0] && v > middle[1]);
  return render(size, [
    // Cut out of the mark, so that the badge stands apart at 16 pixels.
    ...layers.map(([colour, inside]) => [colour, (u, v) => inside(u, v) && !near(u, v)]),
    [bg, at(disc)],
    [fg, at((u, v) => disc(u, v) && glyphs[name](u, v))],
  ]);
}

async function save(relative, data) {
  const file = join(iconsDir, relative);
  await mkdir(dirname(file), { recursive: true });
  await writeFile(file, data);
  console.log(`wrote src-tauri/icons/${relative}`);
}

for (const name of Object.keys(trayColours)) {
  await save(`tray/${name}.png`, png(32, trayIcon(name, 32)));
}
await save('icon.png', png(256, appIcon(256)));
await save('32x32.png', png(32, appIcon(32)));
await save('128x128.png', png(128, appIcon(128)));
await save('icon.ico', ico([16, 32, 48, 256].map((size) => ({ size, data: png(size, appIcon(size)) }))));
await save(
  'icon.icns',
  icns(
    [
      ['ic11', 32],
      ['ic12', 64],
      ['ic07', 128],
      ['ic13', 256],
      ['ic08', 256],
      ['ic14', 512],
      ['ic09', 512],
      ['ic10', 1024],
    ].map(([type, size]) => [type, png(size, macIcon(size))]),
  ),
);
