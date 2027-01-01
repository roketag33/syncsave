# /// script
# requires-python = ">=3.12"
# dependencies = ["numpy==2.5.5", "pillow==13.0.0"]
# ///
"""Draws the pictures of the site and of the applications, pixel by pixel.

    uv run web/landing/art/draw.py web/landing/static/img [--look DIR]

One game world goes from sunset, on the left, to sunrise, on the right. Fixed
palettes, ordered dithering, no scaling, no blur: styles.css shows each pixel
as a square of --p (3 to 6 CSS pixels). The same input always gives the same
files. --look also writes enlarged previews, which are not part of the site.
"""
import functools
import sys
from pathlib import Path

import numpy as np
from PIL import Image

# The window of the hero on the world. The three devices stand in x 24..359;
# styles.css uses the same numbers.
X0, Y0, W, H = -128, -75, 640, 320
GROUND = 181
SCREENS = {'pc': (28, 130, 110, 69), 'deck': (181, 147, 73, 46), 'hand': (304, 160, 40, 28)}
BODIES = (24, 126, 336, 92)
STAND = {'pc': 92, 'deck': 204, 'hand': 307}  # where the traveller stops

BAYER = np.array([[0, 8, 2, 10], [12, 4, 14, 6], [3, 11, 1, 9], [15, 7, 13, 5]]) / 16 + 1 / 32


@functools.lru_cache(maxsize=None)
def rgb(h):
    return tuple(int(h[i:i + 2], 16) for i in (1, 3, 5))


DEEP = '#08131d'  # the page below the hero
NIGHT = ['#0a1826', '#0d2130', '#122d3b', '#193b47']
SUNSET = NIGHT[:3] + ['#3a2c45', '#74344a', '#b2463f', '#e06a3a', '#f79a48', '#ffc868', '#ffeba4']
SUNRISE = NIGHT[:3] + ['#33415c', '#6a5670', '#a96f78', '#dd8f7a', '#f7b581', '#ffd797', '#fff4c9']
SAVE = '#ffcf4d'  # yellow is the save, on every picture and every page

# Three moods of each material: evening, night, morning; from dark to light.
FAR = [['#5a2f43', '#7f3d44', '#b4573f', '#f0a45c'], ['#16303f', '#1d3f4d', '#2a5661', '#7fb0ab'], ['#5c5069', '#7d6473', '#b3837a', '#f6cf9e']]
MID = [['#3d2235', '#552c39', '#8a4038'], ['#0f2733', '#14343f', '#1f4b52'], ['#44374c', '#5b4857', '#8f6a64']]
NEAR = [['#27172a', '#3a1f2f', '#6b3233'], ['#0a1c27', '#0f2a34', '#1b4247'], ['#2d2738', '#413443', '#745457']]
GRASS = [['#3b2a26', '#6a4a2b', '#a87434', '#e0ac4e'], ['#0f2f33', '#1a4a45', '#2d6a58', '#569070'], ['#4a4238', '#746444', '#ab9157', '#e6ca85']]
DIRT = [['#1f1220', '#311b26', '#47282b', '#5f3830'], ['#07131d', '#0b1f2a', '#112c37', '#1a3c45'], ['#241b2a', '#362836', '#4b383f', '#67504c']]


class Sun:
    def __init__(self, ramp, x, y, rx, ry, flat=None):
        """flat: (side, x) beyond which the glow hardly fades any more."""
        self.ramp, self.x, self.y, self.rx, self.ry, self.flat = ramp, x, y, rx, ry, flat

    def glow(self, x, y):
        d = abs(x - self.x)
        if self.flat and (x - self.flat[1]) * self.flat[0] > 0:
            d = abs(self.flat[1] - self.x) + abs(x - self.flat[1]) * 0.12
        return 0.22 + 0.80 * (1 - float(np.hypot(d / self.rx, (y - self.y) / self.ry)))


EVENING = Sun(SUNSET, 114, 147, 150, 92, (-1, 20))
MORNING = Sun(SUNRISE, 331, 168, 128, 74, (1, 380))


class Canvas:
    """A window on the world, in the coordinates of the world."""

    def __init__(self, x, y, w, h, mood=None, seed=5):
        self.x, self.y, self.w, self.h, self.fixed = x, y, w, h, mood
        self.px = np.zeros((h, w, 4), np.uint8)
        self.rng = np.random.default_rng(seed)

    @property
    def xs(self):
        return range(self.x, self.x + self.w)

    @property
    def ys(self):
        return range(self.y, self.y + self.h)

    def put(self, x, y, col):
        i, j = x - self.x, y - self.y
        if 0 <= i < self.w and 0 <= j < self.h:
            self.px[j, i] = (*(rgb(col) if isinstance(col, str) else col), 255)

    def get(self, x, y):
        return tuple(int(v) for v in self.px[y - self.y, x - self.x, :3])

    def mood(self, x, y):
        """0 evening, 1 night, 2 morning: the frontier is dithered, never blended."""
        if self.fixed is not None:
            return self.fixed
        d = BAYER[(y + 2) % 4, (x + 1) % 4]
        if x < 200:
            return 1 if (x - 128) / 44 > d else 0
        return 2 if (x - 262) / 40 > d else 1

    def mat(self, x, y, table, tone):
        t = table[self.mood(x, y)]
        self.put(x, y, t[min(tone, len(t) - 1)])

    def sprite(self, x, y, rows, pal, flip=False):
        for j, row in enumerate(rows):
            for i, ch in enumerate(row[::-1] if flip else row):
                if ch in pal:
                    self.put(x + i, y + j, pal[ch])

    def paste(self, x, y, px):
        for j in range(px.shape[0]):
            for i in range(px.shape[1]):
                if px[j, i, 3]:
                    self.put(x + i, y + j, tuple(int(v) for v in px[j, i, :3]))

    def crop(self, x, y, w, h):
        return self.px[y - self.y:y - self.y + h, x - self.x:x - self.x + w].copy()

    def copy(self):
        c = Canvas(self.x, self.y, self.w, self.h, self.fixed)
        c.px = self.px.copy()
        return c

    def n(self, lo, hi):
        return int(self.rng.integers(lo, hi))


# The sky.

def sky(a, suns, base=0.27):
    for y in a.ys:
        for x in a.xs:
            ramp, glow = None, None
            for s in suns:
                g = s.glow(x, y)
                if glow is None or g > glow:
                    ramp, glow = s.ramp, g
            t = max(0.0, min(max(base * y / 170, glow), 0.999)) * (len(ramp) - 1)
            i = min(int(t), len(ramp) - 2)
            a.put(x, y, ramp[i + (t - i > BAYER[y % 4, x % 4])])


def stars(a, count, suns, top, bottom, faint=lambda x: False):
    """faint: where words stand; a clear star there would read as a dot."""
    for _ in range(count):
        x, y = a.n(a.x + 2, a.x + a.w - 2), a.n(top, bottom)
        if all(s.glow(x, y) < 0.26 for s in suns):
            a.put(x, y, '#1c3946' if faint(x) else ['#3d6470', '#31535f', '#7fa3a6'][a.n(0, 3)])


def cloud(a, x0, y0, n, warm):
    """A long flat cloud, lit from below by the sun."""
    top, body, edge = ('#5a2f47', '#8d3d47', '#f08b48') if warm else ('#5b5570', '#94697a', '#f6b98c')
    for row, (inset, col) in enumerate(((n // 3, top), (n // 7, top), (0, body), (n // 9, edge))):
        left, right = x0 + inset + a.n(0, 4), x0 + n - inset - a.n(0, 5)
        for x in range(left, right):
            if not (x in (left + 1, right - 2) and row % 2):
                a.put(x, y0 + row, col)


def disc_of_sun(a, sx, sy, rad, heart, rim):
    for y in range(-rad, rad + 1):
        for x in range(-rad, rad + 1):
            if x * x + y * y <= rad * rad + rad * 0.6 and not (y > 2 and y % 3 == 0):
                a.put(sx + x, sy + y, heart if x * x + y * y < (rad - 2) ** 2 else rim)


def moon():
    a = Canvas(-15, -15, 31, 31)
    for y in a.ys:
        for x in a.xs:
            d = np.hypot(x, y)
            if 9 < d < 15 and BAYER[y % 4, x % 4] < (15 - d) / 11:
                a.put(x, y, '#1b4650')
            if x * x + y * y <= 74:
                shade = (x - 1) + (y - 1) > 6 or (x * x + y * y > 58 and x + y > 2)
                a.put(x, y, '#cfdcc0' if shade else '#fffdea')
    for x, y, n in ((-4, -3, 3), (-3, -2, 2), (1, 1, 4), (2, 2, 2), (-2, 4, 2), (3, -4, 2)):
        for i in range(n):
            a.put(x + i, y, '#e6e9cd')
    return a.px


# The land.

PEAKS = [
    (-122, 122, 40, 40), (-74, 112, 44, 42), (-24, 120, 40, 36), (30, 116, 44, 40), (150, 112, 40, 46), (246, 118, 40, 40), (300, 120, 40, 26),
    (392, 122, 40, 40), (438, 112, 42, 42), (492, 118, 44, 40), (-98, 104, 40, 40), (-48, 128, 34, 34), (62, 103, 42, 38), (187, 102, 40, 44),
    (274, 105, 42, 36), (366, 113, 30, 40), (416, 126, 34, 30), (464, 104, 40, 42), (510, 128, 34, 30), (8, 126, 34, 34), (90, 130, 30, 17),
    (138, 131, 15, 32), (222, 124, 34, 34), (318, 141, 26, 10), (346, 140, 11, 32),
]


def mountains(a, peaks, lit_right, base=178, haze=138):
    for px, py, wl, wr in peaks:
        right = lit_right(px)
        el = er = sp = 0
        for y in range(py, base):
            k = y - py
            if k % 2 == 0:
                el, er = a.n(-1, 2), a.n(-1, 2)
            else:
                sp = max(-4, min(4, sp + a.n(-1, 2)))
            left, rght = px - wl * k / (base - py) + el * (k > 2), px + wr * k / (base - py) + er * (k > 2)
            split = px + sp + (-1 if right else 1) * k * 0.16
            for x in range(int(round(left)), int(round(rght)) + 1):
                lit = x > split if right else x < split
                tone = 2 if lit else 0
                cap = 7 + (x * 5 % 4) - abs(x - px) // 4
                if k < cap:
                    tone = 3 if lit else 1
                elif lit and k > 13 and (x * 3 + y * 5) % 19 < 4:
                    tone = 1
                elif not lit and (x * 5 + y * 3) % 23 < 3:
                    tone = 1
                if y > haze and BAYER[y % 4, x % 4] < (y - haze) / 60:
                    tone = 1
                a.mat(x, y, FAR, tone)


def fir(a, x, base, h, table, light):
    """A fir of stepped branches; light -1 or 1: the side of the light."""
    for j in range(h):
        y, tier = base - h + j, j % 5
        half = int(max(0, (j * 0.42) - (2 if tier < 2 and j > 3 else 0)) + (1 if tier == 4 else 0))
        for i in range(-half, half + 1):
            edge = i * light >= half - 1 and tier >= 2
            a.mat(x + i, y, table, 2 if edge else (0 if i * light < 0 and tier == 0 else 1))
    for y in range(base, base + 2):
        a.mat(x, y, table, 0)


def ridge(a, line, table, light_at, depth=62):
    tops = {x: int(round(np.interp(x, *zip(*line)))) for x in a.xs}
    for x, top in tops.items():
        for y in range(top, top + depth):
            deep = y - top
            a.mat(x, y, table, 1 if deep < 2 or (deep < 11 and BAYER[y % 4, x % 4] < 0.30) else 0)
        if (x * 13) % 7 < 3:
            a.mat(x, top, table, 2)
    return tops


def firs(a, line, table, lo, hi, step, sizes, light_at):
    x = lo
    while x < hi:
        top = int(round(np.interp(x, *zip(*line))))
        fir(a, x, top + 2, a.n(*sizes), table, light_at(x))
        x += step + a.n(0, 3)


def soil(a, fade=None):
    """Grass and earth. fade: (y, height) over which the earth turns DEEP."""
    for x in a.xs:
        for y in range(GROUND, a.y + a.h):
            d = y - GROUND
            if d == 0:
                a.mat(x, y, GRASS, 3 if (x * 11) % 5 < 2 else 2)
            elif d == 1:
                a.mat(x, y, GRASS, 2 if (x * 7) % 9 != 4 else 1)
            elif d < 4 + ((x * 5) % 11 < 4) + ((x * 3) % 17 < 3) * 2:
                a.mat(x, y, GRASS, 1 if d < 3 else 0)
            else:
                a.mat(x, y, DIRT, 1 if d < 16 or BAYER[y % 4, x % 4] > (d - 16) / 22 else 0)
    bottom = a.y + a.h
    if bottom - GROUND > 8:
        for _ in range(int(a.w * (bottom - GROUND) / 53)):
            x, y = a.n(a.x, a.x + a.w - 6), a.n(GROUND + 6, bottom)
            kind, deep = a.rng.random(), (y - GROUND) > 24
            if kind < 0.42:
                for i in range(a.n(2, 5)):
                    a.mat(x + i, y, DIRT, 1 if deep else 2)
            elif kind < 0.72:
                for i in range(a.n(2, 6)):
                    a.mat(x + i, y, DIRT, 0)
            else:
                n = a.n(2, 4)
                for i in range(n):
                    a.mat(x + i, y, DIRT, 2 if deep else 3)
                    a.mat(x + i, y + 1, DIRT, 1 if deep else 2)
                a.mat(x + n, y + 1, DIRT, 0)
    for x in a.xs:  # blades that stand out of the line of the grass
        r = (x * 37 + 11) % 23
        if r < 6:
            a.mat(x, GROUND - 1, GRASS, 3 if r < 2 else 2)
        if r in (1, 4):
            a.mat(x, GROUND - 2, GRASS, 3)
    if fade:
        dissolve(a, *fade)


def dissolve(a, top, height, col=DEEP):
    for y in range(top, a.y + a.h):
        for x in a.xs:
            if BAYER[y % 4, x % 4] < (y - top + 1) / height:
                a.put(x, y, col)


# What stands in the game.

MILL = [
    '....rr....', '...rrRr...', '..rrRRRr..', '.rrRRRRRr.', 'rrrrrrrrrr', '.dwwwwwl..', '.dwwwwwl..', '.dwkywwl..', '.dwkywwl..', '.dwwwwwl..', '.dddwwwl..',
    '.dwwwwwl..', 'dwwwwwwwl.', 'dwwwwwwwl.', 'dwwkkywwl.', 'dwwkyywwl.', 'dwwwwwwwl.', 'ddddwwwwl.', 'dwwwwwwwl.', 'dwwwkkkwwl', 'dwwkkkkkwl', 'dwwkkkkkwl', 'dwwkkkokwl', 'dwwkkkkkwl', 'dddkkkkkdl',
]
MILL_PAL = {'r': '#7a2f33', 'R': '#b4473a', 'd': '#6d3f3a', 'w': '#c98a5b', 'l': '#ffd891', 'k': '#2f1826', 'y': '#ffd45e', 'o': '#e0ac4e'}
TOWER = [
    'ss..sss..ssl', 'ssssssssssll', 'ddddddddddds', '.dsbssssbsl.', '.dsssbsssbl.', '.dssykkssll.', '.dbsyyksssl.', '.dssyykbssl.', '.dssssssssl.', '.dsbsssbssl.', '.dssssssssl.', '.dssbssssbl.',
    '.dsssssbssl.', '.dbssssssll.', '.dssssssssl.', '.dssbsskssl.', '.dsssskkssl.', '.dsbssskbsl.', '.dssssssssl.', 'ddssbsssssll', 'dsssssssbsll', 'dsbssssssssl', 'dssssbssssbl', 'dsssssssssll', 'dsssbsssbssl', 'ddssssssssll',
]
TOWER_PAL = {'d': '#12303a', 's': '#35626a', 'b': '#274c55', 'l': '#8fc4b8', 'k': '#071119', 'y': '#ffd45e'}
TENT = ['......p.......', '.....pcC......', '....pccCC.....', '....pcccCC....', '...pcckkCCC...', '..ppcckkkCCC..', '..pcckkkkCCCC.', '.ppcckkkkkCCC.', '.pcckkkkkkCCCC', 'ppcckkkkkkCCCC']
TENT_PAL = {'p': '#8a4a4a', 'c': '#f2b25c', 'C': '#ffdf94', 'k': '#4a2738'}
FIRE = ['...y...', '..yy...', '..yoy..', '.yoooy.', '.orroo.', 'bbrrbb.', '.bbbbbb']
FIRE_PAL = {'y': '#ffe680', 'o': '#ff9a3d', 'r': '#e3482f', 'b': '#4a2a2c'}
FLAG = ['n......', 'nrrrr..', 'nrrRRRr', 'nrRRRr.', 'nrrr...', 'n......', 'n......', 'n......', 'n......', 'n......', 'n......', 'n......', 'n......']
FLAG_PAL = {'n': '#4b383f', 'r': '#c8382a', 'R': '#f2694a'}
CHEST = [
    '..kkkkkkkkkkkk..', '.kWWWWWWWWWWWWk.', 'kwWwwwwwwwwwwWwk', 'kwWwwwwwwwwwwWwk', 'kwWwwwwwwwwwwWwk', 'kmmmmmmyymmmmmmk',
    'kMMMMMMyyMMMMMMk', 'kwwwwwwyywwwwwwk', 'kwdwwwwwwwwwwdwk', 'kwdwwwwwwwwwwdwk', 'kddddddddddddddk', 'kkkkkkkkkkkkkkkk',
]
CHEST_PAL = {'k': '#160d16', 'W': '#e0a35c', 'w': '#a8643a', 'd': '#6d3b2e', 'm': '#d9cdb4', 'M': '#8f8168', 'y': SAVE}
SAVE_ROWS = ['...y...', '..yYy..', '.yYWYy.', 'yYWYYoy', '.yYYoy.', '..yoy..', '...y...']
SAVE_PAL = {'y': SAVE, 'Y': '#ffe386', 'W': '#fffbe0', 'o': '#d9942c'}


def sails(a, cx, cy):
    for ang in (0.32, 0.32 + np.pi / 2, 0.32 + np.pi, 0.32 + 1.5 * np.pi):
        dx, dy = np.sin(ang), -np.cos(ang)
        for k in range(1, 14):
            x, y = cx + dx * k, cy + dy * k
            if k > 3:
                for w in range(1, 5):
                    a.put(int(round(x + dy * -w)), int(round(y + dx * w)), '#8d5a45' if k % 3 == 0 or w == 4 else '#ffe7b5')
            a.put(int(round(x)), int(round(y)), '#5b2f33')
    for dx, dy in ((0, 0), (1, 0), (0, 1), (1, 1)):
        a.put(cx + dx, cy + dy, '#ffe7b5')


def lake(a, left, right, bed):
    for y in range(GROUND, bed):
        d = y - GROUND
        spread = min(d, 6) + d // 3
        if y > bed - 15:  # the bed is round
            spread -= int(round((1 - np.sqrt(1 - ((y - bed + 15) / 15) ** 2)) * 30))
        for x in range(left - spread, right + spread + 1):
            if d < 2 and (x < left or x > right):
                continue
            col = '#1b4a55' if d < 4 or BAYER[y % 4, x % 4] >= 0.35 else '#23606a'
            if (y * 5 + x // 7 * 3) % 13 == 0 and (x + y * 3) % 11 < 7:
                col = '#3f8b8b'
            a.put(x, y, col)
        for x in (left - spread, right + spread):
            a.put(x, y, '#0b1f2a')
    for y in range(GROUND + 5, bed - 8, 2):  # the moon on the water
        w = 2 + (y * 7 % 5)
        for x in range(209 - w, 209 + w - (y % 3)):
            a.put(x, y, '#d8ddbb' if (x + y) % 3 else '#7fb0ab')


def bridge(a, left, right):
    for x in range(left - 3, right + 4):
        a.put(x, GROUND, '#8a6a4a' if x % 4 else '#3a2a2a')
        a.put(x, GROUND + 1, '#5f4636' if x % 4 else '#241a20')
        a.put(x, GROUND + 2, '#2c2024')
    for x in range(left - 2, right + 4, 9):
        for y in range(GROUND - 7, GROUND + 9):
            a.put(x, y, '#6d5240' if y < GROUND else '#2c2024')
        a.put(x, GROUND - 8, '#9a7a56')
        if x + 9 <= right + 4:
            for k in range(1, 9):
                a.put(x + k, GROUND - 6 + (1 if 2 < k < 7 else 0), '#9a7a56' if k % 2 else '#6d5240')


def fence(a, left, right):
    for x in range(left, right):
        if x % 7 == 0:
            for y in range(GROUND - 6, GROUND):
                a.put(x, y, '#5b2f33')
            a.put(x, GROUND - 6, '#c98a5b')
        a.put(x, GROUND - 4, '#8d5a45')


def wheat(a, left, right):
    for x in range(left, right):
        for k in range(3 + (x * 7 % 3)):
            a.put(x, GROUND - 1 - k, ['#a87434', '#c98f3c', '#ffd170'][min(k, 2)] if (x + k) % 3 else '#6a4a2b')


def camp(a, x):
    a.sprite(x + 5, GROUND - 10, TENT, TENT_PAL)
    a.sprite(x, GROUND - 7, FIRE, FIRE_PAL)
    a.sprite(x + 18, GROUND - 13, FLAG, FLAG_PAL, flip=True)
    for i, (dx, dy) in enumerate(((3, 10), (4, 12), (2, 14), (3, 16), (5, 18))):
        a.put(x + dx, GROUND - dy, '#c9a99a' if i < 3 else '#e6c3a6')


GLYPH = {'4': ['x.x', 'x.x', 'xxx', '..x', '..x'], '1': ['.x.', 'xx.', '.x.', '.x.', 'xxx'], '2': ['xxx', '..x', 'xxx', 'x..', 'xxx'], '0': ['xxx', 'x.x', 'x.x', 'x.x', 'xxx'], ':': ['.', 'x', '.', 'x', '.']}
HEART = ['.x.x.', 'xoxxx', 'xxxxx', '.xxx.', '..x..']


def hud(a, x, y, hearts):
    """What the game shows of the save: hearts, and the time played."""
    cells, at = [], 0
    for _ in range(hearts):
        cells += [(at + i, j, '#ffb3a0' if ch == 'o' else '#e3402f') for j, row in enumerate(HEART) for i, ch in enumerate(row) if ch != '.']
        at += 7
    for ch in '41:20':
        cells += [(at + i, j, '#fff6da') for j, row in enumerate(GLYPH[ch]) for i, q in enumerate(row) if q == 'x']
        at += len(GLYPH[ch][0]) + 1
    for i, j, _ in cells:
        for dx, dy in ((1, 0), (0, 1), (-1, 0), (0, -1)):
            a.put(x + i + dx, y + j + dy, '#150c14')
    for i, j, col in cells:
        a.put(x + i, y + j, col)


def world():
    a = Canvas(X0, Y0, W, H)
    suns = (EVENING, MORNING)
    sky(a, suns)
    stars(a, 300, suns, Y0 + 2, 116, lambda x: 16 < x < 200 or 238 < x < 350)
    for x, y, n, warm in ((-122, 96, 46, 1), (-64, 112, 40, 1), (-22, 101, 34, 1), (8, 102, 46, 1), (60, 105, 58, 1), (142, 106, 34, 1), (22, 119, 30, 1),
                          (150, 122, 24, 1), (276, 119, 36, 0), (322, 117, 44, 0), (372, 110, 26, 0), (410, 98, 46, 0), (466, 110, 40, 0)):
        cloud(a, x, y, n, warm)
    disc_of_sun(a, EVENING.x, EVENING.y, 11, '#fff6cf', '#ffe48f')
    disc_of_sun(a, MORNING.x, MORNING.y, 8, '#fffdf0', '#fff0b8')

    def side(x):
        if x < 175:
            return 1 if x < EVENING.x else -1
        return 1 if 250 < x < MORNING.x else -1

    mountains(a, PEAKS, lambda px: (EVENING.x if px < 176 else MORNING.x if px > 262 else px - 60) > px)
    mid = [(-128, 152), (-84, 158), (-36, 150), (0, 156), (50, 150), (105, 158), (150, 149), (205, 156), (260, 150), (310, 158), (360, 163), (400, 156), (450, 150), (512, 157)]
    near = [(-128, 168), (-70, 172), (0, 172), (60, 169), (130, 173), (175, 166), (240, 170), (290, 167), (330, 176), (400, 172), (460, 168), (512, 172)]
    firs(a, mid, MID, X0, X0 + W, 5, (7, 12), side)
    ridge(a, mid, MID, side)
    firs(a, near, NEAR, X0, 16, 8, (16, 34), side)
    firs(a, near, NEAR, 142, 300, 8, (15, 27), side)
    firs(a, near, NEAR, 368, X0 + W, 8, (16, 34), side)
    ridge(a, near, NEAR, side)
    soil(a)
    lake(a, 197, 226, 241)
    bridge(a, 197, 226)
    dissolve(a, 224, 21)
    return a


def game(base):
    a = base.copy()
    wheat(a, 74, 90)
    fence(a, 28, 56)
    a.sprite(56, GROUND - 25, MILL, MILL_PAL)
    sails(a, 60, GROUND - 20)
    a.sprite(234, GROUND - 26, TOWER, TOWER_PAL)
    camp(a, 322)
    return a


def around(px):
    """The world around the devices: the same colours, further away."""
    out = px.copy()
    out[..., :3] = (px[..., :3].astype(float) * 0.80 + np.array(rgb('#0d2130')) * 0.20).round()
    deep = (px[..., :3] == rgb(DEEP)).all(-1)
    out[deep, :3] = rgb(DEEP)
    return out


# The devices: charcoal, dark plastic, pale plastic; light from above. None
# copies the colours or the marks of a brand.

class Body:
    def __init__(self, w, h, x=0, y=0):
        self.a = Canvas(x, y, w, h)

    def set(self, x, y):
        a = self.a
        return 0 <= x - a.x < a.w and 0 <= y - a.y < a.h and a.px[y - a.y, x - a.x, 3] > 0

    def shell(self, x0, y0, x1, y1, r, base, light, dark):
        a = self.a
        for y in range(y0, y1 + 1):
            for x in range(x0, x1 + 1):
                dx, dy = max(x0 + r - x, x - (x1 - r), 0), max(y0 + r - y, y - (y1 - r), 0)
                if dx * dx + dy * dy <= r * r + r * 0.6:
                    a.put(x, y, base)
        for y in range(y0, y1 + 1):
            row = [x for x in range(x0, x1 + 1) if self.set(x, y) and a.get(x, y) == rgb(base)]
            if row:
                a.put(row[0], y, light if y < (y0 + y1) // 2 else base)
                a.put(row[-1], y, dark)
        for x in range(x0, x1 + 1):
            col = [y for y in range(y0, y1 + 1) if self.set(x, y)]
            if col:
                a.put(x, col[0], light)
                a.put(x, col[-1], dark)

    def hole(self, x, y, w, h, rim, glass=None):
        a = self.a
        for j in range(y - 1, y + h + 1):
            for i in range(x - 1, x + w + 1):
                if y <= j < y + h and x <= i < x + w:
                    if glass:
                        a.put(i, j, glass)
                    else:
                        a.px[j - a.y, i - a.x] = 0
                else:
                    a.put(i, j, rim)

    def cross(self, x, y, col, dark, n=3):
        a, t = self.a, 1 if n > 2 else 0
        for i in range(-n, n + 1):
            for j in range(-t, t + 1):
                a.put(x + i, y + j, col)
                a.put(x + j, y + i, col)
        if t:
            for i in range(-n, n + 1):
                if abs(i) > 1:
                    a.put(x + i, y + 1, dark)
        for j in range(-t, t + 1):
            a.put(x + j, y + n, dark)

    def disc(self, x, y, r, col, light, dark):
        for j in range(-r, r + 1):
            for i in range(-r, r + 1):
                if i * i + j * j <= r * r + r * 0.7:
                    self.a.put(x + i, y + j, light if i + j < -r * 0.8 else (dark if i + j > r * 0.9 else col))


COAL = ('#2a3340', '#5c6b7a', '#141a22')
DARK = ('#23272f', '#525b68', '#12151a')
PALE = ('#d9cdb4', '#fbf3df', '#8f8168')
STICK = ('#3a414c', '#6d7886', '#1a1e25')
KNOB = ('#525b68', '#8c98a6', '#3a414c')
BUTTON = ('#6f6354', '#a3937b', '#43392f')


def bodies():
    x, y, w, h = BODIES
    b = Body(w, h, x, y)
    # A flat monitor and its foot.
    b.shell(24, 126, 141, 204, 3, *COAL)
    b.hole(*SCREENS['pc'], '#0a0e13')
    b.a.put(134, 202, '#7fe0a0')
    b.a.put(135, 202, '#7fe0a0')
    for yy in range(205, 213):
        for xx in range(75, 91):
            b.a.put(xx, yy, '#1d2530' if xx < 86 else '#141a22')
    b.shell(62, 213, 103, 216, 1, *COAL)
    # A wide handheld PC: two grips, sticks, cross, buttons.
    b.shell(153, 141, 282, 198, 12, *DARK)
    for x0, x1 in ((153, 173), (262, 282)):
        for yy in range(180, 206):
            for xx in range(x0, x1 + 1):
                cx, r = (x0 + x1) / 2, 10.4
                if abs(xx - cx) <= r and (yy < 196 or (xx - cx) ** 2 + (yy - 195) ** 2 <= r * r):
                    b.a.put(xx, yy, DARK[0])
        for yy in range(180, 206):
            row = [xx for xx in range(x0, x1 + 1) if b.set(xx, yy)]
            if row:
                b.a.put(row[-1], yy, DARK[2])
                if yy < 200:
                    b.a.put(row[0], yy, '#3a414c')
        for xx in range(x0, x1 + 1):
            col = [yy for yy in range(196, 206) if b.set(xx, yy)]
            if col:
                b.a.put(xx, col[-1], DARK[2])
    b.hole(*SCREENS['deck'], '#080a0d')
    for xx in (167, 268):
        b.disc(xx, 157, 6, *STICK)
        b.disc(xx, 156, 3, *KNOB)
    b.cross(167, 175, '#525b68', '#1a1e25')
    for xx, yy in ((268, 169), (268, 181), (262, 175), (274, 175)):
        b.disc(xx, yy, 2, '#525b68', '#8c98a6', '#1a1e25')
    for xx in (177, 178, 257, 258):
        b.a.put(xx, 150, '#6d7886')
    # A small console of pale plastic; its buttons are all of one colour.
    b.shell(290, 153, 358, 195, 9, *PALE)
    b.hole(*SCREENS['hand'], '#3b342c')
    b.cross(297, 170, '#4b4238', '#2a241e')
    for xx, yy in ((351, 165), (351, 175), (347, 170), (355, 170)):
        b.disc(xx, yy, 2, *BUTTON)
    for x0 in (294, 348):
        for xx in range(x0, x0 + 6):
            b.a.put(xx, 185, '#8f8168')
    for k in range(3):
        for j in range(3):
            b.a.put(350 + k * 2, 188 + j, '#8f8168')
    return b.a.px


def small(kind):
    """The same devices, small, with the same save on each screen."""
    def screen(b, x, y, w, h, rim):
        b.hole(x, y, w, h, rim, '#0f2a38')
        for xx in range(x, x + w):
            b.a.put(xx, y + h - 2, '#2d6a58')
            b.a.put(xx, y + h - 1, '#163f45')
        cx, cy = x + w // 2 - 3, y + h // 2 - 4
        for yy in range(y, y + h - 2):
            for xx in range(x, x + w):
                if np.hypot(xx - cx - 3, yy - cy - 3) < 6.5 and (xx + yy) % 2:
                    b.a.put(xx, yy, '#4d5a45')
        b.a.sprite(cx, cy, SAVE_ROWS, SAVE_PAL)

    if kind == 'pc':
        b = Body(40, 34)
        b.shell(0, 0, 39, 26, 2, *COAL)
        screen(b, 3, 3, 34, 20, '#0a0e13')
        for yy in range(27, 31):
            for xx in range(16, 24):
                b.a.put(xx, yy, '#1d2530' if xx < 21 else '#141a22')
        b.shell(11, 31, 28, 33, 1, *COAL)
    elif kind == 'deck':
        b = Body(48, 21)
        b.shell(0, 0, 47, 18, 5, *DARK)
        for x0 in (0, 39):
            for yy in range(12, 21):
                for xx in range(x0, x0 + 9):
                    if yy < 18 or abs(xx - x0 - 4) < 4 - (yy - 18):
                        b.a.put(xx, yy, DARK[0] if xx < x0 + 8 else DARK[2])
        screen(b, 11, 2, 26, 14, '#080a0d')
        for xx in (5, 42):
            b.disc(xx, 5, 2, *KNOB)
        b.cross(5, 12, '#525b68', '#525b68', 1)
        for xx, yy in ((42, 10), (42, 14), (40, 12), (44, 12)):
            b.a.put(xx, yy, '#8c98a6')
    elif kind == 'hand':
        b = Body(32, 19)
        b.shell(0, 0, 31, 18, 4, *PALE)
        screen(b, 7, 2, 18, 13, '#3b342c')
        b.cross(3, 7, '#4b4238', '#2a241e', 1)
        for xx, yy in ((28, 5), (28, 9), (26, 7), (30, 7)):
            b.a.put(xx, yy, '#6f6354')
        for xx in (2, 3, 4, 27, 28, 29):
            b.a.put(xx, 15, '#8f8168')
    else:  # a phone still to come: only its outline
        b = Body(16, 28)
        for yy in range(28):
            for xx in range(16):
                corner = min(xx, 15 - xx) + min(yy, 27 - yy)
                rim = xx in (0, 15) or yy in (0, 27)
                if (rim and corner > 1 or corner == 2 and not rim) and (xx // 2 + yy // 2) % 2 == 0:
                    b.a.put(xx, yy, '#6fa0a4')
    return b.a.px


# The traveller: 5 frames of 16 x 18, the first one at rest.

HERO_PAL = {'K': '#33101c', 'R': '#d8402c', 'r': '#96271f', 'O': '#f4714f', 'S': '#ffd6ad', 's': '#d99a78', 'H': '#6a3424', 'E': '#2a0f16', 'B': '#4b2a1c', 'b': '#2c1812', 'L': '#ffe27a', 'l': '#7a5530', 'W': '#fffbe0'}
HERO = [
    '.....RRRR.......', '....ROOORR......', '...ROOORRRr.....', '...RORRRRRr.....', '...RRHHHHHr.....', '...RRHSSSSs.....', '...RrSSESES.....', '...rRSSSSSs.....',
    '....rRsssR......', '...RROORRRr.....', '...ROOORRRRss...', '..RROOORRRrs.l..', '..ROOORRRRr.lll.', '..ROOORRRRr.LWL.', '..rRRRRRRrr.LWL.', '...rrrrrrr..lll.',
]
LEGS = [['....BB..BB......', '....bbb.bbb.....'], ['...BB...BB......', '..bbb....bbb....'], ['....BBBB........', '....bb.bbb......'], ['....BB.BB.......', '...bbb..bbb.....'], ['.....BBB........', '....bbbbb.......']]


def traveller():
    a = Canvas(0, 0, 80, 18)
    for f, legs in enumerate(LEGS):
        rows = ((HERO[:15] if f in (2, 4) else HERO) + legs)[-18:]
        a.sprite(f * 16, 18 - len(rows), rows, HERO_PAL)
    return a.px


def stand(a, x, frame=0):
    a.paste(x, GROUND - 18, traveller()[:, frame * 16:frame * 16 + 16])


# Scenes of the page.

SCENE = (0, 122, 120, 68)


def scene(mood, seed, suns=(), peaks=(), wood=None, near=None, lit=lambda x: True):
    a = Canvas(*SCENE, mood=mood, seed=seed)
    sky(a, suns or (Sun(NIGHT, 60, 60, 400, 400),), 0.10)
    if peaks:
        mountains(a, peaks, lit, haze=150)
    side = lambda x: 1 if lit(x) else -1
    if wood:
        firs(a, wood, MID, 0, 120, 5, (7, 12), side)
        ridge(a, wood, MID, side)
    if near:
        firs(a, near, NEAR, 0, 120, 9, (12, 20), side)
        ridge(a, near, NEAR, side)
    soil(a)
    return a


def step_install():
    """Evening: the same save on the three devices."""
    a = scene(0, 11, (Sun(SUNSET, 62, 150, 90, 62),), [(18, 142, 30, 30), (98, 138, 34, 34), (56, 148, 26, 26)], [(0, 166), (40, 170), (80, 164), (120, 169)], lit=lambda x: x < 62)
    a.paste(3, GROUND - 34, small('pc'))
    a.paste(39, GROUND - 21, small('deck'))
    a.paste(85, GROUND - 19, small('hand'))
    return a


def step_find():
    """Night: the lantern finds the chests on its own."""
    a = scene(1, 23, (), [(30, 140, 34, 34), (92, 136, 36, 36)], [(0, 164), (60, 158), (120, 165)], [(0, 175), (60, 172), (120, 176)], lit=lambda x: x < 60)
    stars(a, 26, (), 124, 146)
    for y in a.ys:
        for x in a.xs:
            d = np.hypot((x - 60) / 62, (y - 172) / 25)
            if d < 1 and y < GROUND + 5 and BAYER[y % 4, x % 4] < 0.62 * (1 - d) ** 0.7:
                a.put(x, y, '#8a5a34' if d > 0.55 else '#c98540')
    for x in (44, 68, 92):
        a.sprite(x, GROUND - 12, CHEST, CHEST_PAL)
        a.sprite(x + 5, GROUND - 24 - (x // 24 % 2) * 2, SAVE_ROWS, SAVE_PAL)
    stand(a, 14)
    return a


def step_play():
    """Morning: the traveller walks, the save follows."""
    a = scene(2, 31, (Sun(SUNRISE, 98, 158, 100, 60),), [(24, 138, 34, 34), (66, 144, 28, 28), (112, 146, 26, 20)], [(0, 165), (50, 170), (90, 167), (120, 171)], lit=lambda x: x < 98)
    disc_of_sun(a, 98, 157, 7, '#fffdf0', '#fff0b8')
    ridge(a, [(0, 172), (60, 176), (120, 174)], NEAR, None)
    soil(a)
    stand(a, 66, 1)
    a.sprite(49, GROUND - 15, SAVE_ROWS, SAVE_PAL)
    for x, y, col in ((45, 170, '#ffe386'), (42, 171, SAVE), (38, 173, '#d9942c'), (33, 174, '#d9942c')):
        a.put(x, y, col)
    return a


def dawn():
    """The end of the page: the camp in the morning, under the whole sky."""
    a = Canvas(X0, 90, W, 122, mood=2, seed=43)
    sky(a, (Sun(SUNRISE, 192, 166, 330, 74),), 0.0)
    for x, y, n in ((-110, 138, 44), (-40, 130, 52), (40, 140, 36), (118, 128, 44), (236, 132, 56), (318, 141, 34), (380, 129, 50), (454, 138, 42)):
        cloud(a, x, y, n, 0)
    disc_of_sun(a, 192, 160, 13, '#fffdf0', '#fff0b8')
    lit = lambda px: px < 192
    mountains(a, [(px, py + 22, int(wl * 0.8), int(wr * 0.8)) for px, py, wl, wr in PEAKS if abs(px - 192) > 28], lit, haze=152)
    line = [(-128, 163), (-60, 168), (20, 160), (90, 168), (160, 173), (230, 172), (300, 164), (380, 169), (450, 161), (512, 166)]
    near = [(-128, 172), (0, 175), (110, 178), (192, 180), (270, 177), (400, 174), (512, 176)]
    side = lambda x: 1 if x < 192 else -1
    firs(a, line, MID, X0, X0 + W, 5, (7, 12), side)
    ridge(a, line, MID, side, 40)
    firs(a, near, NEAR, X0, 110, 9, (14, 30), side)
    firs(a, near, NEAR, 280, X0 + W, 9, (14, 30), side)
    ridge(a, near, NEAR, side, 40)
    soil(a)
    camp(a, 226)
    stand(a, 204)
    for y in range(90, 104):  # the top row is the page above
        for x in a.xs:
            if BAYER[y % 4, x % 4] > (y - 89) / 14:
                a.put(x, y, DEEP)
    dissolve(a, 194, 18)
    return a


def lost():
    """The error page: a lantern in the dark, on the ground of the footer."""
    a = Canvas(0, 120, 160, GROUND - 120, mood=1, seed=7)
    for y in a.ys:
        for x in a.xs:
            a.put(x, y, DEEP)
    wood = [(0, 172), (80, 176), (160, 171)]
    firs(a, wood, NEAR, 0, 160, 9, (18, 38), lambda x: 1 if x < 74 else -1)
    ridge(a, wood, NEAR, None)
    for y in a.ys:
        for x in a.xs:
            d = np.hypot((x - 80) / 46, (y - 174) / 24)
            if d < 1 and BAYER[y % 4, x % 4] < 0.5 * (1 - d) ** 0.8:
                a.put(x, y, '#5a4634' if d > 0.5 else '#a36a38')
            elif d > 1.1 and BAYER[y % 4, x % 4] < (d - 1.1) / 0.55:
                a.put(x, y, DEEP)
    stand(a, 66)
    return a


def rest():
    """The confirmation page: the camp at night, on the ground of the footer."""
    a = Canvas(0, 120, 160, GROUND - 120, mood=1, seed=9)
    for y in a.ys:
        for x in a.xs:
            a.put(x, y, DEEP)
    stars(a, 30, (), 122, 150)
    wood = [(0, 168), (80, 173), (160, 167)]
    firs(a, wood, NEAR, 0, 160, 9, (14, 30), lambda x: 1 if x < 78 else -1)
    ridge(a, wood, NEAR, None)
    for y in a.ys:
        for x in a.xs:
            d = np.hypot((x - 82) / 52, (y - 174) / 27)
            if d < 1 and BAYER[y % 4, x % 4] < 0.6 * (1 - d) ** 0.8:
                a.put(x, y, '#6a4030' if d > 0.5 else '#c0683a')
            elif d > 1.05 and BAYER[y % 4, x % 4] < (d - 1.05) / 0.45:
                a.put(x, y, DEEP)
    camp(a, 82)
    stand(a, 62)
    return a


# The players of the applications, around the fire.

# The cape of each player, in the order of the Service, the main one first:
# red, blue, green, violet, orange, pink, turquoise, grey. Never yellow, which
# is the save. Each one: cape, shade, light.
CAPES = [
    ('#d8402c', '#96271f', '#f4714f'), ('#2f6fb0', '#1d4677', '#62a5dc'), ('#3f8f58', '#27603b', '#74c285'), ('#8253a8', '#553374', '#b288d4'),
    ('#e07a1f', '#944c12', '#ffab5c'), ('#cf5f93', '#8a3560', '#f092bb'), ('#2f9c9a', '#1b6264', '#6bd0c8'), ('#7f8a96', '#525b68', '#b3bdc6'),
]


def players():
    """One traveller of 16 x 18 by cape, then the outline of a new one."""
    a = Canvas(0, 0, 16 * (len(CAPES) + 1), 18)
    rows = (HERO + LEGS[0])[-18:]
    for i, (cape, shade, light) in enumerate(CAPES):
        a.sprite(i * 16, 0, rows, dict(HERO_PAL, R=cape, r=shade, O=light))
    x0 = len(CAPES) * 16
    solid = {(i, j) for j, row in enumerate(rows) for i, ch in enumerate(row) if ch in HERO_PAL}
    for i, j in solid:
        rim = any((i + dx, j + dy) not in solid for dx, dy in ((1, 0), (-1, 0), (0, 1), (0, -1)))
        a.put(x0 + i, j, '#7fb0ab' if rim else '#142c3c')
    return a.px


def fireside():
    """Who plays: a camp at night, the fire in the middle, room on both sides.

    The travellers stand on row 176 of 216. The top rows turn into NIGHT[0] and
    the last one is DIRT: a page larger than the picture goes on in plain colour.
    """
    a = Canvas(0, GROUND - 176, 640, 216, mood=1, seed=11)
    mid = 320
    sky(a, (Sun(NIGHT, mid, 176, 300, 118),), 0.2)
    stars(a, 250, (), a.y + 2, 140, lambda x: abs(x - mid) < 62)
    lit = lambda x: x < mid
    mountains(a, [(px, py, wl, wr) for px, py, wl, wr in (
        (20, 128, 40, 44), (98, 138, 34, 34), (172, 124, 40, 44), (263, 140, 26, 26), (297, 154, 18, 20), (373, 136, 26, 30), (446, 142, 30, 34), (520, 122, 44, 40), (604, 134, 38, 40))], lit)
    near = [(0, 160), (90, 167), (200, 165), (279, 174), (320, 179), (361, 174), (440, 165), (550, 168), (640, 161)]
    side = lambda x: 1 if x < mid else -1
    firs(a, near, NEAR, 0, 268, 8, (16, 32), side)
    firs(a, near, NEAR, 374, 640, 8, (16, 32), side)
    ridge(a, near, NEAR, side)
    soil(a)
    for y in a.ys:
        for x in a.xs:
            d = np.hypot((x - mid) / 58, (y - 177) / 24)
            if d < 1 and BAYER[y % 4, x % 4] < (1 - d) * 0.6:
                r, g, b = a.get(x, y)
                a.put(x, y, (min(255, r + 64), min(255, g + 30), min(255, b + 4)))
    fire = [''.join(ch * 2 for ch in row) for row in FIRE for _ in (0, 1)]
    a.sprite(mid - 7, GROUND - 13, fire, FIRE_PAL)
    for y in range(a.y, a.y + 12):
        for x in a.xs:
            if BAYER[y % 4, x % 4] > (y - a.y) / 12:
                a.put(x, y, NIGHT[0])
    dissolve(a, GROUND + 26, 13, DIRT[1][0])
    return a


# The shelf of the applications: each game stands on a plank, in the shape of
# what its console reads. Generic shapes: no mark, no name, no colour of a brand.

CART = (56, 50)  # a cell of carts.png; each shape stands at its bottom left


class Cart(Body):
    """A shape with a window: the label shows through it, drawn by the page."""

    def __init__(self, w, h, label, round_label=False):
        super().__init__(w, h)
        self.label, self.round_label = label, round_label

    def rect(self, x0, y0, x1, y1, col):
        for y in range(y0, y1):
            for x in range(x0, x1):
                self.a.put(x, y, col)

    def clear(self, x0, y0, x1, y1):
        self.a.px[y0:y1, x0:x1] = 0

    def window(self, rim):
        x, y, w, h = self.label
        self.rect(x - 1, y - 1, x + w + 1, y + h + 1, rim)
        self.clear(x, y, x + w, y + h)

    def pins(self, x0, x1, y, step=4, w=2, h=2):
        for x in range(x0, x1, step):
            self.rect(x, y, x + w, y + h, '#c9a24a')


def cart_nds():
    b = Cart(44, 46, (6, 7, 32, 32))
    b.shell(0, 0, 43, 45, 1, '#2b323d', '#5d6878', '#171c24')
    b.clear(0, 6, 1, 12)
    b.clear(43, 6, 44, 12)
    b.rect(4, 5, 40, 41, '#11161d')
    b.window('#11161d')
    b.pins(8, 36, 42)
    return b


def cart_n3ds():
    b = Cart(46, 46, (6, 8, 32, 31))
    b.shell(0, 0, 43, 45, 1, '#8f9aa5', '#c6d0d6', '#5a6570')
    b.shell(40, 3, 45, 13, 1, '#8f9aa5', '#c6d0d6', '#5a6570')
    b.rect(40, 4, 44, 13, '#8f9aa5')
    b.rect(4, 6, 40, 41, '#5a6570')
    b.window('#3a434d')
    b.pins(8, 36, 42)
    return b


def cart_switch():
    b = Cart(32, 46, (4, 7, 24, 29))
    b.shell(0, 0, 31, 45, 1, '#1c2029', '#4b5566', '#0e1117')
    b.rect(3, 4, 29, 37, '#39424f')
    b.window('#39424f')
    b.rect(11, 39, 21, 43, '#0e1117')
    b.rect(12, 39, 20, 40, '#39424f')
    return b


def cart_gba():
    b = Cart(56, 34, (8, 7, 40, 20))
    b.shell(0, 0, 55, 33, 1, '#4a4f63', '#868ca6', '#2b2f3e')
    b.clear(0, 26, 3, 34)
    b.clear(53, 26, 56, 34)
    b.rect(3, 26, 4, 34, '#868ca6')
    b.rect(52, 26, 53, 34, '#2b2f3e')
    b.window('#1a1d28')
    b.pins(9, 48, 30)
    return b


def cart_gb():
    b = Cart(44, 50, (6, 13, 32, 30))
    b.shell(0, 0, 43, 49, 1, '#8a8f98', '#c3c8cd', '#565b65')
    b.clear(39, 0, 44, 5)
    b.rect(38, 1, 39, 5, '#565b65')
    b.rect(38, 5, 43, 6, '#c3c8cd')
    for y in (3, 6, 9):
        b.rect(4, y, 36, y + 1, '#565b65')
        b.rect(4, y + 1, 36, y + 2, '#c3c8cd')
    b.window('#565b65')
    for i, n in enumerate((7, 5, 3, 1)):
        b.rect(22 - n // 2, 45 + i, 23 + n // 2, 46 + i, '#565b65')
    return b


def cart_nes():
    b = Cart(50, 50, (17, 5, 28, 36))
    b.shell(0, 0, 49, 49, 1, '#7d8087', '#b5b8bd', '#4b4d55')
    for y in range(5, 41, 4):
        b.rect(4, y, 13, y + 2, '#4b4d55')
        b.rect(4, y + 2, 13, y + 3, '#a0a3a9')
    b.window('#4b4d55')
    b.rect(8, 44, 42, 50, '#2b2d34')
    b.pins(11, 40, 46, 3, 2, 4)
    return b


def cart_snes():
    b = Cart(56, 42, (12, 8, 32, 23))
    b.shell(0, 9, 55, 41, 2, '#8d8a99', '#c5c2cf', '#575466')
    b.shell(7, 0, 48, 41, 3, '#8d8a99', '#c5c2cf', '#575466')
    b.rect(1, 41, 55, 42, '#575466')
    for x in (3, 50):
        for y in range(15, 36, 4):
            b.rect(x, y, x + 3, y + 2, '#575466')
    b.window('#575466')
    b.rect(18, 35, 38, 39, '#575466')
    b.rect(18, 38, 38, 39, '#c5c2cf')
    return b


def cart_n64():
    b = Cart(54, 42, (10, 9, 34, 25))
    for x in range(54):  # a round top
        top = int(round(7 * (abs(x - 26.5) / 27) ** 2.4))
        for y in range(top, 42):
            b.a.put(x, y, '#c5c2cf' if y == top else '#9ba0a8' if x in (0, 1) else '#4f545d' if x in (52, 53) or y == 41 else '#737983')
    b.rect(5, 6, 6, 38, '#4f545d')
    b.rect(48, 6, 49, 38, '#4f545d')
    b.window('#4f545d')
    b.rect(14, 37, 40, 41, '#33373e')
    return b


def cart_md():
    b = Cart(54, 42, (9, 8, 36, 24))
    b.shell(0, 4, 53, 41, 5, '#22252b', '#565c66', '#0d0f13')
    b.shell(4, 0, 49, 36, 3, '#22252b', '#565c66', '#0d0f13')
    b.rect(1, 9, 53, 34, '#22252b')
    b.rect(0, 9, 1, 34, '#565c66')
    b.rect(53, 9, 54, 34, '#0d0f13')
    b.window('#0d0f13')
    for x in range(12, 42, 4):
        b.rect(x, 36, x + 2, 39, '#0d0f13')
        b.rect(x + 2, 36, x + 3, 39, '#3a3f48')
    return b


def cart_disc(n, rim, light, hub, core):
    """A disc; its label is a circle, and the hub stands on it."""
    b = Cart(n, n, (1, 1, n - 2, n - 2), True)
    mid = (n - 1) / 2
    for y in range(n):
        for x in range(n):
            r = np.hypot(x - mid, y - mid)
            if r <= mid and r > mid - 1.6:
                b.a.put(x, y, light if x + y < n * 0.8 else rim)
            elif r <= 3:
                b.a.put(x, y, '#08131d')
            elif r <= 6:
                b.a.put(x, y, core)
            elif r <= 8:
                b.a.put(x, y, light if x + y < n - 1 else hub)
    return b


def cart_umd():
    b = Cart(46, 46, (6, 5, 34, 34), True)
    b.shell(0, 0, 45, 45, 10, '#b9c0c6', '#eef2f2', '#727c86')
    b.rect(0, 34, 46, 46, '#b9c0c6')
    b.shell(0, 30, 45, 45, 2, '#b9c0c6', '#b9c0c6', '#727c86')
    b.rect(1, 29, 45, 32, '#b9c0c6')
    for y in range(46):
        for x in range(46):
            r = np.hypot(x - 22.5, y - 21.5)
            if r <= 17:
                b.a.px[y, x] = 0
            elif r <= 18.2:
                b.a.put(x, y, '#727c86')
            if r <= 2.5:
                b.a.put(x, y, '#08131d')
            elif r <= 6:
                b.a.put(x, y, '#eef2f2' if x + y < 44 else '#8d98a2')
    b.rect(16, 42, 30, 44, '#727c86')
    return b


def cart_card():
    """Any other console."""
    b = Cart(38, 46, (4, 5, 30, 34))
    b.shell(0, 0, 37, 45, 2, '#35515c', '#7fa3a6', '#16303a')
    b.window('#16303a')
    b.rect(10, 41, 28, 43, '#16303a')
    return b


def cart_none():
    """The outline of a game that is not there, as the one of a new player."""
    b = Cart(38, 46, (4, 5, 30, 34))
    for y in range(46):
        for x in range(38):
            edge = min(x, 37 - x, y, 45 - y)
            corner = min(x, 37 - x) + min(y, 45 - y)
            if corner >= 2:
                b.a.put(x, y, '#7fb0ab' if edge == 0 or corner == 2 else '#142c3c')
    for x in range(13, 25):
        for d in (0, 1):
            b.a.put(x, 22 + d, '#7fb0ab')
            b.a.put(18 + d, x + 4, '#7fb0ab')
    return b


# In the order of carts.png. apps/desktop/src/model/shelf.ts has the same
# sizes and labels: change both.
CARTS = {
    'nds': cart_nds, 'n3ds': cart_n3ds, 'switch': cart_switch, 'gba': cart_gba, 'gb': cart_gb, 'nes': cart_nes, 'snes': cart_snes, 'n64': cart_n64, 'md': cart_md,
    'gc': lambda: cart_disc(40, '#7d8792', '#c9d0d8', '#9aa3ad', '#6d7886'), 'wii': lambda: cart_disc(46, '#a9b4bb', '#f1f5f5', '#c3ccd1', '#8b979f'),
    'wiiu': lambda: cart_disc(46, '#2f5f74', '#9fd3e0', '#5f93a6', '#274c5c'), 'ps': lambda: cart_disc(46, '#22252b', '#6d7480', '#3a3f48', '#14161b'),
    'umd': cart_umd, 'card': cart_card, 'none': cart_none,
}


def carts():
    w, h = CART
    a = Canvas(0, 0, w * len(CARTS), h)
    for i, draw in enumerate(CARTS.values()):
        b = draw()
        a.paste(i * w, h - b.a.h, b.a.px)
    return a.px


# The drawn label of a game without a picture: one of four views, in the shade
# of one of the capes. The page writes the name over the plain part, above.

LABEL = 48


def label(hue, view):
    cape, shade, light = CAPES[hue]
    dark = '#%02x%02x%02x' % tuple(int(v * 0.52) for v in rgb(shade))
    mid = '#%02x%02x%02x' % tuple(int(a * 0.55 + b * 0.45) for a, b in zip(rgb(shade), rgb(cape)))
    a = Canvas(0, 0, LABEL, LABEL, seed=hue * 4 + view)
    for y in a.ys:
        for x in a.xs:
            a.put(x, y, mid if (y - 24) / 26 > BAYER[y % 4, x % 4] else shade)
    if view == 0:  # two peaks
        for px, top in ((15, 30), (35, 35)):
            for y in range(top, LABEL):
                for x in range(px - (y - top), px + (y - top) + 1):
                    a.put(x, y, light if x < px and y < top + 4 else cape if x < px else dark)
    elif view == 1:  # the sea
        for y in range(36, LABEL):
            for x in a.xs:
                wave = (x + (y // 3) * 5) % 12
                a.put(x, y, light if y % 3 == 0 and wave < 4 else cape if y % 3 == 0 and wave < 7 else dark)
    elif view == 2:  # firs
        for px, top in ((6, 35), (17, 30), (28, 34), (40, 31)):
            for y in range(top, LABEL):
                k = (y - top) % 6 // 2 + (y - top) // 6 * 2 + 1
                for x in range(px - k, px + k + 1):
                    a.put(x, y, cape if x < px - k // 2 else dark)
        for x in a.xs:
            for y in (46, 47):
                a.put(x, y, dark)
    else:  # towers
        for px, w, top in ((3, 9, 36), (14, 12, 30), (28, 7, 38), (37, 9, 33)):
            for y in range(top, LABEL):
                for x in range(px, px + w):
                    if y < top + 2 and (x - px) % 4 > 1:
                        continue
                    a.put(x, y, cape if x < px + 2 else dark)
            a.put(px + w // 2, top + 5, light)
            a.put(px + w // 2, top + 6, light)
        for x in a.xs:
            for y in (45, 46, 47):
                a.put(x, y, dark)
    return a.px


def labels():
    """The capes from left to right, the views from top to bottom."""
    return np.concatenate([np.concatenate([label(h, v) for h in range(len(CAPES))], 1) for v in range(4)], 0)


def plank():
    a = Canvas(0, 0, 300, 14)
    for x in a.xs:
        for y in a.ys:
            col = '#e0a35c' if y == 0 else '#a8643a' if y < 5 else '#8a4f30' if y < 9 else '#6d3b2e' if y < 12 else '#3a1f20'
            if 1 < y < 12 and (x * 7 + y * 13) % 41 < 3:
                col = '#6d3b2e' if y < 9 else '#552c26'
            a.put(x, y, col)
    return a.px


# What the page never syncs, in cold greys: nothing here is a save.

COLD = ('#7f979d', '#b7c6c4', '#3f5963')


def never():
    size, n = 22, 5
    b = Body(size * n, size)
    a, (col, light, dark) = b.a, COLD
    b.disc(11, 11, 9, col, light, dark)  # a disc
    b.disc(11, 11, 3, '#5f7981', '#5f7981', '#5f7981')
    b.disc(11, 11, 1, DEEP, DEEP, DEEP)
    o = size  # a chip
    b.shell(o + 5, 5, o + 16, 16, 1, *COLD)
    for k in (7, 10, 13):
        for d in (2, 3):
            for p, q in ((o + k, d), (o + k + 1, d), (o + k, 21 - d), (o + k + 1, 21 - d), (o + d, k), (o + d, k + 1), (o + 21 - d, k), (o + 21 - d, k + 1)):
                a.put(p, q, light if d == 2 else dark)
    a.put(o + 7, 7, dark)
    o = size * 2  # a key
    b.disc(o + 6, 11, 5, *COLD)
    b.disc(o + 6, 11, 2, DEEP, DEEP, DEEP)
    for x in range(o + 11, o + 21):
        a.put(x, 10, light)
        a.put(x, 11, col)
        a.put(x, 12, dark)
    for x in (o + 15, o + 16, o + 19, o + 20):
        a.put(x, 13, col)
        a.put(x, 14, dark)
    o = size * 3  # a cog
    for k in range(8):
        cx, cy = o + 11 + 8 * np.cos(k * np.pi / 4), 11 + 8 * np.sin(k * np.pi / 4)
        for i in (-1, 0, 1):
            for j in (-1, 0, 1):
                a.put(int(round(cx)) + i, int(round(cy)) + j, light if k in (4, 5, 6) else col)
    b.disc(o + 11, 11, 7, *COLD)
    b.disc(o + 11, 11, 3, DEEP, DEEP, DEEP)
    o = size * 4  # a snapshot
    b.shell(o + 1, 6, o + 20, 18, 1, *COLD)
    for x in range(o + 7, o + 13):
        a.put(x, 4, light)
        a.put(x, 5, col)
    b.disc(o + 10, 12, 4, dark, dark, dark)
    b.disc(o + 10, 12, 2, '#5f7981', light, DEEP)
    a.put(o + 17, 8, light)
    a.put(o + 18, 8, light)
    return a.px


def save_icon():
    a = Canvas(0, 0, 9, 9)
    for j, row in enumerate(SAVE_ROWS):
        for i, ch in enumerate(row):
            if ch != '.':
                for dx, dy in ((1, 0), (-1, 0), (0, 1), (0, -1)):
                    a.put(1 + i + dx, 1 + j + dy, '#5a3614')
    a.sprite(1, 1, SAVE_ROWS, SAVE_PAL)
    return a.px


def mark(a, x, y):
    """Two screens that share one save."""
    for x0, y0 in ((0, 0), (6, 4)):
        for j in range(10):
            for i in range(12):
                if (i in (0, 1, 10, 11) or j in (0, 1, 8, 9)) and not (i in (0, 11) and j in (0, 9)):
                    a.put(x + x0 + i, y + y0 + j, '#fff6da')
    for j in range(6, 8):
        for i in range(8, 10):
            a.put(x + i, y + j, SAVE)


def tick():
    a = Canvas(0, 0, 9, 7)
    for i, j in ((0, 3), (1, 4), (2, 5), (3, 4), (4, 3), (5, 2), (6, 1), (7, 0)):
        for dx, dy in ((0, 0), (1, 0), (0, 1), (1, 1)):
            a.put(i + dx, min(j + dy, 6), '#a32d17')
    return a.px


def sky_tile():
    a = Canvas(0, 0, 200, 90, seed=3)
    stars(a, 34, (), 2, 88, lambda x: x % 5)
    return a.px


def ground_tile():
    a = Canvas(0, GROUND - 3, 160, 27, mood=1, seed=21)
    soil(a, (GROUND + 8, 16))
    return a.px


def main():
    args = sys.argv[1:]
    look = Path(args[args.index('--look') + 1]) if '--look' in args else None
    out = Path(args[0])
    out.mkdir(parents=True, exist_ok=True)

    def save(px, name):
        # A palette of the very colours of the drawing: nothing is lost.
        colours, index = np.unique(np.where(px[..., 3:] > 0, px, 0).reshape(-1, 4), axis=0, return_inverse=True)
        im = Image.fromarray(index.reshape(px.shape[:2]).astype(np.uint8))
        im.putpalette(colours[:, :3].tobytes())
        if colours[0, 3] == 0:
            im.info['transparency'] = 0
        im.save(out / f'{name}.png', optimize=True)
        print(f'{name:14} {px.shape[1]:4} x {px.shape[0]:3}  {len(colours):4} colours  {(out / (name + ".png")).stat().st_size:6} bytes')

    base = world()
    play = game(base)
    shown = around(base.px)
    save(shown, 'world')
    print('the sky at the top is #%02x%02x%02x' % tuple(shown[0, 0, :3]))
    device = bodies()
    save(device, 'devices')
    with_hud = play.copy()
    hud(with_hud, 32, 134, 3)
    hud(with_hud, 185, 151, 3)
    hud(with_hud, 325, 162, 0)
    for name, at in SCREENS.items():
        save(with_hud.crop(*at), f'screen-{name}')
    slots = play.copy()
    for x in (85, STAND['deck'], STAND['hand']):
        stand(slots, x)
    for name, x in (('pc', 50), ('deck', 192), ('hand', 298)):
        save(slots.crop(x, 146, 52, 40), f'slot-{name}')
    save(moon(), 'moon')
    save(traveller(), 'walk')
    save(players(), 'players')
    save(carts(), 'carts')
    save(labels(), 'labels')
    save(plank(), 'plank')
    for name, draw in (('step-1', step_install), ('step-2', step_find), ('step-3', step_play), ('dawn', dawn), ('lost', lost), ('rest', rest), ('fireside', fireside)):
        save(draw().px, name)
    for kind in ('pc', 'deck', 'hand', 'phone'):
        save(small(kind), f'small-{kind}')
    save(never(), 'never')
    save(save_icon(), 'save')
    save(tick(), 'tick')
    save(sky_tile(), 'stars')
    save(ground_tile(), 'ground')
    logo = Canvas(0, 0, 18, 14)
    mark(logo, 0, 0)
    save(logo.px, 'mark')
    icon = Canvas(0, 0, 24, 24)
    for y in range(24):
        for x in range(24):
            if min(x, 23 - x) + min(y, 23 - y) > 2:
                icon.put(x, y, NIGHT[2])
    mark(icon, 3, 5)
    save(np.kron(icon.px, np.ones((4, 4, 1), np.uint8)), 'icon')

    if look:
        look.mkdir(parents=True, exist_ok=True)
        full = Image.fromarray(shown, 'RGBA')
        for name, (x, y, w, h) in SCREENS.items():
            view = Canvas(x, y, w, h)
            view.px = with_hud.crop(x, y, w, h)
            stand(view, STAND[name])
            full.alpha_composite(Image.fromarray(view.px, 'RGBA'), (x - X0, y - Y0))
        full.alpha_composite(Image.fromarray(device, 'RGBA'), (BODIES[0] - X0, BODIES[1] - Y0))
        full.resize((W * 3, H * 3), Image.NEAREST).convert('RGB').save(look / 'look-world.png')
        names = ['step-1', 'step-2', 'step-3', 'slot-pc', 'slot-deck', 'slot-hand', 'lost', 'rest', 'small-pc', 'small-deck', 'small-hand', 'small-phone', 'never', 'save', 'tick', 'mark', 'icon', 'moon', 'walk', 'players']
        sheet, x, y, line = Image.new('RGBA', (1500, 1320), rgb('#0b1a28') + (255,)), 10, 10, 0
        for name in names:
            im = Image.open(out / f'{name}.png').convert('RGBA')
            im = im.resize((im.width * 4, im.height * 4), Image.NEAREST)
            if x + im.width > 1490:
                x, y, line = 10, y + line + 14, 0
            sheet.alpha_composite(im, (x, y))
            x, line = x + im.width + 14, max(line, im.height)
        sheet.convert('RGB').save(look / 'look-scenes.png')
        shelf = Image.new('RGBA', (CART[0] * len(CARTS), LABEL * 4 + CART[1]), rgb('#0b1a28') + (255,))
        shelf.alpha_composite(Image.open(out / 'labels.png').convert('RGBA'), (0, CART[1]))
        for i, draw in enumerate(CARTS.values()):
            b, view = draw(), label(i % len(CAPES), i % 4)
            x, y, w, h = b.label
            left, top = i * CART[0], CART[1] - b.a.h
            if list(CARTS)[i] != 'none':
                part = Image.fromarray(view[LABEL - h:, (LABEL - w) // 2:(LABEL - w) // 2 + w].copy(), 'RGBA')
                if b.round_label:
                    yy, xx = np.mgrid[0:h, 0:w]
                    part.putalpha(Image.fromarray(np.where(np.hypot(xx - (w - 1) / 2, yy - (h - 1) / 2) <= w / 2, 255, 0).astype(np.uint8)))
                shelf.alpha_composite(part, (left + x, top + y))
            shelf.alpha_composite(Image.fromarray(b.a.px, 'RGBA'), (left, top))
        shelf.resize((shelf.width * 2, shelf.height * 2), Image.NEAREST).convert('RGB').save(look / 'look-shelf.png')
        Image.open(out / 'dawn.png').convert('RGB').resize((W * 3, 122 * 3), Image.NEAREST).save(look / 'look-dawn.png')


if __name__ == '__main__':
    main()
