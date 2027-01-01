//! The pictures of the mark with the texts players read, in each language and
//! at each display scale. With SYNCSAVE_OVERLAY_PICTURES, they are written as
//! PNG files: the CI publishes them.

mod common;

use common::{texts, write_png, LANGUAGES};
use syncsave_overlay::draw::{draw, has_letters, Picture};
use syncsave_overlay::Kind;

/// 100 to 250 %.
const SCALES: [u32; 6] = [96, 120, 144, 168, 192, 240];

/// The pictures one above the other.
fn sheet(pictures: &[Picture], gap: usize) -> Picture {
    let width = pictures.iter().map(|p| p.width).max().unwrap_or(0) + 2 * gap;
    let height = pictures.iter().map(|p| p.height + gap).sum::<usize>() + gap;
    let mut pixels = vec![0; width * height];
    let mut top = gap;
    for picture in pictures {
        for (y, row) in picture.pixels.chunks(picture.width).enumerate() {
            let start = (top + y) * width + gap;
            pixels[start..start + picture.width].copy_from_slice(row);
        }
        top += picture.height + gap;
    }
    Picture {
        width,
        height,
        pixels,
    }
}

#[test]
fn every_message_is_drawn_in_each_language_at_each_scale() {
    for language in LANGUAGES {
        let texts = texts(language);
        for dpi in SCALES {
            let pictures: Vec<Picture> = Kind::ALL
                .iter()
                .map(|kind| draw(*kind, &texts[*kind as usize], dpi))
                .collect();
            for (kind, picture) in Kind::ALL.iter().zip(&pictures) {
                // A quarter of a display 1920 wide, as tall as four lines.
                let (width, height) = (480 * dpi as usize / 96, 130 * dpi as usize / 96);
                assert!(
                    picture.width <= width && picture.height <= height,
                    "{language} {} at {dpi}: {} x {}",
                    kind.name(),
                    picture.width,
                    picture.height
                );
            }
            let sheet = sheet(&pictures, 16 * dpi as usize / 96);
            let half = sheet.width / 2;
            // Over a dark game on the left, a bright one on the right.
            write_png(
                &format!("{language}-{}.png", dpi * 100 / 96),
                &sheet,
                |x, _| if x < half { 0x20_2830 } else { 0xcf_e6f2 },
            );
        }
    }
}

#[test]
fn every_letter_of_the_messages_has_a_drawing() {
    for language in LANGUAGES {
        for text in texts(language) {
            assert!(has_letters(&text.title), "{language}: {}", text.title);
            assert!(has_letters(&text.body), "{language}: {}", text.body);
        }
    }
}
