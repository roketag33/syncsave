# /// script
# requires-python = ">=3.11"
# dependencies = ["numpy==2.5.5", "pillow==13.0.0"]
# ///
"""Draws the background of the disk image: a morning of the game world of the
site (web/landing/art/draw.py), and the arrow from the application to the
Applications folder (dmg-settings.py).

    uv run packaging/macos/background.py

A cloud stands where Finder writes the name of each icon, in black or in white
with the theme of the Mac: its colour lets both be read. The same input always
gives the same files, which are committed.
"""
import importlib.util
import sys
from pathlib import Path

import numpy as np
from PIL import Image

here = Path(__file__).resolve().parent
spec = importlib.util.spec_from_file_location('draw', here / '../../web/landing/art/draw.py')
art = importlib.util.module_from_spec(spec)
sys.modules['draw'] = art
spec.loader.exec_module(art)

# The window is 640 x 428 points: squares of 4 points, the ground at the bottom.
P, W, H, TOP = 4, 160, 107, 101
ARROW = [
    '................#....',
    '................##...',
    '................###..',
    '####################.',
    '#####################',
    '####################.',
    '................###..',
    '................##...',
    '................#....',
]


NAMES = (40, 120)  # the middle of the two icons of dmg-settings.py


def name_cloud(a, middle):
    for row, half in enumerate((11, 15, 17, 17, 17, 16, 13)):
        for x in range(middle - half, middle + half):
            a.put(x, TOP + 63 + row, '#f6b98c' if row == 6 else '#b3837a')


def background():
    a = art.Canvas(0, TOP, W, H, mood=2, seed=7)
    art.sky(a, (art.Sun(art.SUNRISE, 80, 150, 260, 110),))
    for x, y, n in ((4, 106, 34), (108, 104, 44), (60, 113, 26)):
        art.cloud(a, x, y, n, False)
    for middle in NAMES:
        name_cloud(a, middle)
    wood = [(0, 180), (40, 178), (80, 180), (120, 178), (160, 180)]
    light = lambda x: 1 if x < 80 else -1
    art.firs(a, wood, art.MID, 0, W, 6, (5, 8), light)
    art.ridge(a, wood, art.MID, light)
    art.soil(a)
    art.stand(a, 72)
    left, top = 70, TOP + 43
    for dx, dy, colour in ((0, 1, '#7a2f33'), (0, 0, '#e3482f')):
        a.sprite(left + dx, top + dy, ARROW, {'#': colour})
    return a.px


px = background()
for name, scale in (('background', P), ('background@2x', 2 * P)):
    big = np.kron(px, np.ones((scale, scale, 1), np.uint8))
    Image.fromarray(big, 'RGBA').convert('RGB').save(here / f'{name}.png', optimize=True)
    print(f'wrote packaging/macos/{name}.png')
