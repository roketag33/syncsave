# /// script
# requires-python = ">=3.11"
# dependencies = ["pillow==13.0.0"]
# ///
"""Draws the letters of the mark over the game into src/glyphs.rs.

    uv run apps/desktop/src-tauri/overlay/art/bake.py

Jersey 15 is drawn on 27 pixels to the em: at that size each pixel of the
letter is one pixel of the picture, and nothing is lost. Same input, same file.
"""
from pathlib import Path

from PIL import Image, ImageDraw, ImageFont

HERE = Path(__file__).resolve().parent
FONT = HERE.parents[3] / 'android/app/src/main/assets/fonts/jersey-15.ttf'
EM, WIDTH, HEIGHT, BASE = 27, 32, 40, 28
CHARS = [chr(c) for c in range(0x20, 0x7F)] + [chr(c) for c in range(0xA1, 0x100) if c != 0xAD] + list('ŒœŸ‘’“”…€')


def main():
    font = ImageFont.truetype(str(FONT), EM)
    out = [
        '//! The letters of Jersey 15 (SIL Open Font License 1.1, see',
        '//! web/landing/static/fonts), drawn by art/bake.py. DO NOT EDIT.',
        '',
        '/// A letter: how far the next one starts, the first column and the first',
        '/// row of its drawing (from the top of the line), then its rows, the',
        '/// leftmost pixel in the lowest bit.',
        'pub type Glyph = (char, u8, i8, u8, &\'static [u32]);',
        '',
        '#[rustfmt::skip]',
        'pub const GLYPHS: &[Glyph] = &[',
    ]
    low, high = HEIGHT, 0
    for c in CHARS:
        if c != ' ' and font.getmask(c).getbbox() is None:
            raise SystemExit(f'no drawing for {c!r}')
        im = Image.new('L', (WIDTH + 8, HEIGHT))
        ImageDraw.Draw(im).text((8, BASE), c, 255, font=font, anchor='ls')
        gray = sum(1 for v in im.tobytes() if 32 < v < 223)
        if gray:
            raise SystemExit(f'{c!r} is off the grid: {gray} gray pixels')
        box = im.getbbox()
        left, top, rows = 0, 0, []
        if box:
            left, top = box[0] - 8, box[1]
            low, high = min(low, top), max(high, box[3])
            for y in range(box[1], box[3]):
                rows.append(sum(1 << (x - box[0]) for x in range(box[0], box[2]) if im.getpixel((x, y)) > 127))
        name = {"'": "\\'", '\\': '\\\\'}.get(c, c)
        out.append(f"    ('{name}', {round(font.getlength(c))}, {left}, {top}, &[{', '.join(map(str, rows))}]),")
    out.append('];')
    (HERE.parent / 'src/glyphs.rs').write_text('\n'.join(out) + '\n', encoding='utf-8', newline='\n')
    print(f'{len(CHARS)} letters, rows {low} to {high}, base line {BASE}')


main()
