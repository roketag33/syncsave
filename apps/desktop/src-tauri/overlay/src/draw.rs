//! The drawing of the mark: a pure function from a message and a display scale
//! to a picture. The stepped frame, the letters and the colours are those of
//! the application (DESIGN.md); yellow is the save and it alone.

use crate::glyphs::{Glyph, GLYPHS};
use crate::{Kind, Text};

/// A picture, each pixel `0xAARRGGBB` with its colours multiplied by its alpha,
/// as Windows wants it.
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct Picture {
    pub width: usize,
    pub height: usize,
    pub pixels: Vec<u32>,
}

const BOARD: u32 = 0xff0e_2130;
const LINE: u32 = 0xff27_4552;
const RIM: u32 = 0xff4c_7f86;
const SNOW: u32 = 0xffff_f6da;
const MIST: u32 = 0xffb7_c6c4;
const OK: u32 = 0xff8f_dba0;
const SYNC: u32 = 0xff9f_d3e0;
const ATTENTION: u32 = 0xfff2_b84b;

/// A pixel of the frame, and one of the drawings.
const UNIT: usize = 3;
/// The widest line of text.
const MAX_LINE: usize = 380;
const LEFT: usize = 18;
const ICON: usize = 11 * UNIT;
const GAP: usize = 12;
const RIGHT: usize = 21;
/// From the top to the capitals of the title, and below the last line.
const TOP: usize = 15;
const BOTTOM: usize = 18;
/// The capitals of the letters, from the top of their drawing.
const CAPITALS: usize = 13;
const CAPITAL_HEIGHT: usize = 15;
const PITCH: usize = 24;

/// The save of the site.
const SAVE: [&str; 7] = [
    "...y...", "..yYy..", ".yYWYy.", "yYWYYoy", ".yYYoy.", "..yoy..", "...y...",
];
/// The place of a save that is not there.
const HOLLOW: [&str; 7] = [
    "...m...", "..m.m..", ".m...m.", "m.....m", ".m...m.", "..m.m..", "...m...",
];
const TICK: [&str; 5] = ["......g", ".....gg", "g...gg.", "gg.gg..", ".ggg..."];
const UP: [&str; 5] = ["..b..", ".bbb.", "bbbbb", "..b..", "..b.."];
const DOTS: [&str; 2] = ["mm.mm.mm", "mm.mm.mm"];
const MARK: [&str; 6] = ["aa", "aa", "aa", "..", "aa", "aa"];
const CLOCK: [&str; 11] = [
    "...aaaaa...",
    "..a.....a..",
    ".a...a...a.",
    "a....a....a",
    "a....a....a",
    "a....aaa..a",
    "a.........a",
    "a.........a",
    ".a.......a.",
    "..a.....a..",
    "...aaaaa...",
];

/// Draws the message `text` of `kind` for a display at `dpi` (96 is 100 %).
pub fn draw(kind: Kind, text: &Text, dpi: u32) -> Picture {
    scaled(&plain(kind, text), dpi.clamp(96, 480))
}

/// The picture at 100 %: one pixel of the letters is one pixel.
fn plain(kind: Kind, text: &Text) -> Picture {
    let title = wrapped(&text.title);
    let body = wrapped(&text.body);
    let lines = || {
        let title = title.iter().map(|line| (line, SNOW));
        title.chain(body.iter().map(|line| (line, MIST)))
    };
    let widest = lines().map(|(line, _)| width(line)).max().unwrap_or(0);
    let count = (title.len() + body.len()).max(1);
    let mut picture = framed(
        LEFT + ICON + GAP + widest + RIGHT,
        TOP + CAPITAL_HEIGHT + PITCH * (count.max(2) - 1) + BOTTOM,
    );
    let icon_top = (picture.height - ICON) / 2;
    icon(&mut picture, kind, LEFT, icon_top);
    for (i, (line, colour)) in lines().enumerate() {
        write(
            &mut picture,
            line,
            LEFT + ICON + GAP,
            TOP + PITCH * i,
            colour,
        );
    }
    picture
}

/// A board with its corners in two steps, a rim, and a light line on top.
fn framed(width: usize, height: usize) -> Picture {
    let mut pixels = vec![0; width * height];
    for y in 0..height {
        for x in 0..width {
            let side = x.min(width - 1 - x) / UNIT;
            let end = y.min(height - 1 - y) / UNIT;
            let corner = 2usize.saturating_sub(end);
            pixels[y * width + x] = if side < corner {
                0
            } else if end == 0 || side == 0 || side < (4usize.saturating_sub(end)) {
                RIM
            } else if y / UNIT == 1 {
                LINE
            } else {
                BOARD
            };
        }
    }
    Picture {
        width,
        height,
        pixels,
    }
}

fn icon(picture: &mut Picture, kind: Kind, x: usize, y: usize) {
    let mut sprite = |rows: &[&str], col: usize, row: usize| {
        for (j, line) in rows.iter().enumerate() {
            for (i, c) in line.chars().enumerate() {
                if let Some(colour) = ink(c) {
                    let left = x + (col + i) * UNIT;
                    fill(picture, left, y + (row + j) * UNIT, UNIT, UNIT, colour);
                }
            }
        }
    };
    match kind {
        Kind::Silence => sprite(&CLOCK, 0, 0),
        Kind::Nothing => sprite(&HOLLOW, 2, 2),
        Kind::Sending => {
            sprite(&SAVE, 0, 3);
            sprite(&UP, 6, 0);
        }
        Kind::Sent => {
            sprite(&SAVE, 0, 0);
            sprite(&TICK, 4, 6);
        }
        Kind::Offline | Kind::Later => {
            sprite(&SAVE, 2, 0);
            sprite(&DOTS, 1, 9);
        }
        Kind::Attention => {
            sprite(&SAVE, 0, 2);
            sprite(&MARK, 9, 2);
        }
    }
}

fn ink(c: char) -> Option<u32> {
    Some(match c {
        'y' => 0xffff_cf4d,
        'Y' => 0xffff_e386,
        'W' => 0xffff_fbe0,
        'o' => 0xffd9_942c,
        'g' => OK,
        'b' => SYNC,
        'a' => ATTENTION,
        'm' => MIST,
        _ => return None,
    })
}

fn fill(picture: &mut Picture, x: usize, y: usize, w: usize, h: usize, colour: u32) {
    for row in y..(y + h).min(picture.height) {
        for col in x..(x + w).min(picture.width) {
            picture.pixels[row * picture.width + col] = colour;
        }
    }
}

/// Whether every letter of `text` has a drawing.
pub fn has_letters(text: &str) -> bool {
    text.chars().all(|c| is_fixed_space(c) || find(c).is_some())
}

fn is_fixed_space(c: char) -> bool {
    matches!(c, '\u{a0}' | '\u{202f}')
}

fn find(c: char) -> Option<&'static Glyph> {
    GLYPHS.iter().find(|glyph| glyph.0 == c)
}

/// The drawing of `c`, a question mark without one.
fn glyph(c: char) -> Option<&'static Glyph> {
    let c = if is_fixed_space(c) { ' ' } else { c };
    find(c).or_else(|| find('?'))
}

fn width(line: &str) -> usize {
    let letters = line.chars().filter_map(glyph);
    letters.map(|glyph| usize::from(glyph.1)).sum()
}

/// The lines of `text`, as even as they can be: no word alone on the last one.
fn wrapped(text: &str) -> Vec<String> {
    let lines = wrapped_at(text, MAX_LINE);
    if lines.len() < 2 {
        return lines;
    }
    let (mut narrow, mut wide) = (0, MAX_LINE);
    while wide - narrow > 1 {
        let middle = (narrow + wide) / 2;
        if wrapped_at(text, middle).len() <= lines.len() {
            wide = middle;
        } else {
            narrow = middle;
        }
    }
    wrapped_at(text, wide)
}

fn wrapped_at(text: &str, limit: usize) -> Vec<String> {
    let mut lines: Vec<String> = Vec::new();
    for word in text.split(' ').filter(|word| !word.is_empty()) {
        if let Some(last) = lines.last_mut() {
            let longer = format!("{last} {word}");
            if width(&longer) <= limit {
                *last = longer;
                continue;
            }
        }
        lines.push(word.to_owned());
    }
    lines
}

/// Writes a line, the top of its capitals at `y`.
fn write(picture: &mut Picture, line: &str, x: usize, y: usize, colour: u32) {
    let mut pen = x;
    for (_, advance, left, top, rows) in line.chars().filter_map(glyph) {
        for (j, row) in rows.iter().enumerate() {
            let at = (y + usize::from(*top) + j).saturating_sub(CAPITALS);
            for i in (0..32usize).filter(|i| row >> i & 1 == 1) {
                let column = (pen + i).saturating_add_signed(isize::from(*left));
                fill(picture, column, at, 1, 1, colour);
            }
        }
        pen += usize::from(*advance);
    }
}

/// Each pixel of the result is the mean of what it covers: exact at a whole
/// scale, and even letters at the others, without a blur.
fn scaled(from: &Picture, dpi: u32) -> Picture {
    let dpi = dpi as usize;
    if dpi == 96 {
        return from.clone();
    }
    let columns = cover(from.width, dpi);
    let rows = cover(from.height, dpi);
    let mut pixels = Vec::with_capacity(columns.len() * rows.len());
    for row in &rows {
        for column in &columns {
            let mut sums = [0usize; 4];
            let mut total = 0;
            for (y, high) in row {
                for (x, wide) in column {
                    let pixel = from.pixels[y * from.width + x];
                    let weight = high * wide;
                    total += weight;
                    for (sum, shift) in sums.iter_mut().zip([0, 8, 16, 24]) {
                        *sum += (pixel >> shift & 0xff) as usize * weight;
                    }
                }
            }
            let mean = |i: usize| ((sums[i] + total / 2) / total) as u32;
            pixels.push(mean(0) | mean(1) << 8 | mean(2) << 16 | mean(3) << 24);
        }
    }
    Picture {
        width: columns.len(),
        height: rows.len(),
        pixels,
    }
}

/// For each pixel of the result along one side, the pixels it covers and how
/// much of each, in parts of 1/dpi.
fn cover(length: usize, dpi: usize) -> Vec<Vec<(usize, usize)>> {
    let size = (length * dpi).div_ceil(96);
    (0..size)
        .map(|i| {
            let (start, end) = (i * 96, ((i + 1) * 96).min(length * dpi));
            (start / dpi..end.div_ceil(dpi))
                .map(|j| (j, end.min((j + 1) * dpi) - start.max(j * dpi)))
                .collect()
        })
        .collect()
}

#[cfg(test)]
mod tests {
    use super::*;

    fn text() -> Text {
        Text {
            title: "Partie envoyée".to_owned(),
            body: "À l'abri, ¿ñ?".to_owned(),
        }
    }

    #[test]
    fn the_same_message_gives_the_same_picture() {
        for kind in Kind::ALL {
            for dpi in [96, 120, 144, 168, 192, 240] {
                let picture = draw(kind, &text(), dpi);
                assert_eq!(picture.pixels.len(), picture.width * picture.height);
                assert_eq!(picture, draw(kind, &text(), dpi));
            }
        }
    }

    #[test]
    fn the_size_follows_the_scale() {
        let one = draw(Kind::Sent, &text(), 96);
        let two = draw(Kind::Sent, &text(), 192);
        assert_eq!((two.width, two.height), (one.width * 2, one.height * 2));
        // At 200 %, each pixel is exactly four.
        for y in 0..two.height {
            for x in 0..two.width {
                let pixel = two.pixels[y * two.width + x];
                assert_eq!(pixel, one.pixels[y / 2 * one.width + x / 2]);
            }
        }
        let more = draw(Kind::Sent, &text(), 120);
        assert_eq!(more.width, (one.width * 120).div_ceil(96));
        // A scale Windows does not have is brought back among the others.
        assert_eq!(draw(Kind::Sent, &text(), 0), one);
    }

    #[test]
    fn the_corners_let_the_game_through() {
        for dpi in [96, 120, 240] {
            let picture = draw(Kind::Sent, &text(), dpi);
            let last = picture.pixels.len() - 1;
            for corner in [0, picture.width - 1, last + 1 - picture.width, last] {
                assert_eq!(picture.pixels[corner], 0);
            }
            let middle = picture.height / 2 * picture.width + picture.width / 2;
            assert_eq!(picture.pixels[middle] >> 24, 0xff);
            // No colour above its alpha: Windows would draw it wrong.
            for pixel in &picture.pixels {
                let alpha = pixel >> 24;
                assert!([0, 8, 16].iter().all(|s| pixel >> s & 0xff <= alpha));
            }
        }
    }

    #[test]
    fn a_long_message_goes_to_the_next_line() {
        let long = Text {
            title: "Un titre".to_owned(),
            body: "des mots ".repeat(20),
        };
        assert!(wrapped(&long.body).len() > 2);
        assert!(wrapped(&long.body).iter().all(|l| width(l) <= MAX_LINE));
        let short = draw(Kind::Sent, &text(), 96);
        let tall = draw(Kind::Sent, &long, 96);
        assert!(tall.height > short.height);
        assert!(tall.width <= LEFT + ICON + GAP + MAX_LINE + RIGHT);
    }

    #[test]
    fn two_lines_are_even() {
        let lines = wrapped("Votre dernière sauvegarde est vraiment bien à l'abri.");
        assert_eq!(lines.len(), 2);
        assert!(width(&lines[1]) * 2 > width(&lines[0]), "{lines:?}");
        assert_eq!(wrapped("").len(), 0);
    }

    #[test]
    fn unknown_letters_are_noticed() {
        assert!(has_letters("Éèêëàâäôöûüùçñ¿¡œ’…\u{a0}!"));
        assert!(!has_letters("日本"));
        // Drawn as a question mark rather than dropped.
        assert_eq!(width("日"), width("?"));
    }
}
