# /// script
# requires-python = ">=3.12"
# dependencies = ["numpy==2.5.5", "pillow==13.0.0"]
# ///
"""Draws the camp of "Who plays?" and its travellers, from the hand of the site.

    uv run apps/android/art/draw.py apps/android/app/src/main/assets/players

The world, its palettes and the traveller are those of web/landing/art/draw.py.
The same input always gives the same files.
"""
import importlib.util
import sys
from pathlib import Path

import numpy as np
from PIL import Image

ROOT = Path(__file__).resolve().parents[3]
spec = importlib.util.spec_from_file_location('draw', ROOT / 'web/landing/art/draw.py')
art = importlib.util.module_from_spec(spec)
sys.modules['draw'] = art
spec.loader.exec_module(art)

# The capes, in the order of the players of the account (Players.CAPES): cloth,
# shade, light. Never yellow, which is the save.
CAPES = {
    'red': ('#d8402c', '#96271f', '#f4714f'), 'blue': ('#2f6fb0', '#1d4677', '#62a5dc'),
    'green': ('#3f8f58', '#27603b', '#74c285'), 'violet': ('#8253a8', '#553374', '#b288d4'),
    'orange': ('#c8651b', '#8a3f12', '#ee9347'), 'pink': ('#d0608f', '#95395f', '#f095b8'),
    'turquoise': ('#2a9c98', '#1a6567', '#62d0c5'), 'grey': ('#7b8790', '#4f5961', '#aebac0'),
}
W, H, FEET = 320, 420, 290  # the scene, and the line the travellers stand on


def traveller(cape):
    cloth, shade, light = CAPES[cape]
    a = art.Canvas(0, 0, 16, 18)
    rows = (art.HERO + art.LEGS[0])[-18:]
    a.sprite(0, 18 - len(rows), rows, dict(art.HERO_PAL, R=cloth, r=shade, O=light))
    return a.px


def nobody():
    """The one who is not there yet: an outline."""
    px = traveller('blue')
    full = px[..., 3] > 0
    h, w = full.shape
    edge = np.array([[full[y, x] and any(
        not (0 <= y + dy < h and 0 <= x + dx < w and full[y + dy, x + dx]) for dx, dy in ((1, 0), (-1, 0), (0, 1), (0, -1)))
        for x in range(w)] for y in range(h)])
    px[full], px[edge] = (20, 44, 60, 255), (127, 176, 171, 255)
    return px


def scene():
    """The camp at night, without its fire: the screen shows the middle of it,
    as tall as it needs."""
    left = 75 - W // 2
    a = art.Canvas(left, art.GROUND + 1 - FEET, W, H, mood=1, seed=11)
    art.sky(a, (art.Sun(art.NIGHT, 75, 176, 150, 90),), 0.2)
    art.stars(a, 150, (), a.y + 2, 140)
    art.mountains(a, [(-62, 150, 30, 24), (-20, 156, 22, 20), (18, 140, 26, 26), (52, 154, 18, 20), (128, 136, 26, 30), (176, 150, 24, 24), (212, 144, 26, 26)], lambda x: x < 75)
    near = [(left, 158), (-30, 164), (0, 168), (34, 175), (75, 179), (116, 175), (150, 167), (186, 162), (left + W, 158)]
    side = lambda x: 1 if x < 75 else -1  # noqa: E731
    art.firs(a, near, art.NEAR, left, 14, 7, (18, 30), side)
    art.firs(a, near, art.NEAR, 138, left + W, 7, (18, 30), side)
    art.ridge(a, near, art.NEAR, side)
    art.soil(a)
    return a.px


def glow():
    """The light of the fire, sown on what is behind it."""
    w, h = 116, 48
    px = np.zeros((h, w, 4), np.uint8)
    for y in range(h):
        for x in range(w):
            d = np.hypot((x - w / 2) / (w / 2), (y - h / 2) / (h / 2))
            if d < 1 and art.BAYER[y % 4, x % 4] < (1 - d) * 0.6:
                px[y, x] = (255, 138, 52, 72)
    return px


def fire():
    a = art.Canvas(0, 0, 14, 14)
    a.sprite(0, 0, [''.join(ch * 2 for ch in row) for row in art.FIRE for _ in (0, 1)], art.FIRE_PAL)
    return a.px


def main():
    out = Path(sys.argv[1])
    pictures = {f'who-{c}': traveller(c) for c in CAPES}
    pictures |= {'who-none': nobody(), 'camp': scene(), 'glow': glow(), 'fire': fire()}
    for name, px in pictures.items():
        image = Image.fromarray(px, 'RGBA')
        if name == 'camp':
            image = image.convert('RGB').convert('P', palette=Image.Palette.ADAPTIVE, colors=64)
        image.save(out / f'{name}.png', optimize=True)


if __name__ == '__main__':
    main()
