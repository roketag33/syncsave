//! What the tests share: the texts of the application and a PNG writer.
#![allow(dead_code)]

use std::fs;
use std::path::PathBuf;

use syncsave_overlay::draw::Picture;
use syncsave_overlay::{Kind, Text};

pub const LANGUAGES: [&str; 3] = ["fr", "en", "es"];

/// The messages players read, from i18n/, in the order of `Kind::ALL`.
pub fn texts(language: &str) -> [Text; 7] {
    let root = PathBuf::from(env!("CARGO_MANIFEST_DIR")).join("../../../../i18n");
    let read = |file: &str| -> serde_json::Value {
        let text = fs::read_to_string(root.join(language).join(file)).expect("the catalogue");
        serde_json::from_str(&text).expect("JSON")
    };
    let (desktop, common) = (read("desktop.json"), read("common.json"));
    let product = common["product.name"].as_str().expect("the product name");
    Kind::ALL.map(|kind| {
        let get = |part: &str| {
            let key = format!("desktop.ingame.{}_{part}", kind.name());
            let text = desktop[&key].as_str();
            let text = text.unwrap_or_else(|| panic!("{language}: no {key}"));
            text.replace("{product}", product)
        };
        Text {
            title: get("title"),
            body: get("body"),
        }
    })
}

/// Where the pictures go for somebody to look at them, when asked.
pub fn folder() -> Option<PathBuf> {
    let folder = PathBuf::from(std::env::var_os("SYNCSAVE_OVERLAY_PICTURES")?);
    fs::create_dir_all(&folder).expect("the folder of the pictures");
    Some(folder)
}

/// Writes `picture` as a PNG without compression. What shows through is drawn
/// over `behind`.
pub fn write_png(name: &str, picture: &Picture, behind: impl Fn(usize, usize) -> u32) {
    let Some(folder) = folder() else {
        return;
    };
    let mut rows = Vec::new();
    for y in 0..picture.height {
        rows.push(0);
        for x in 0..picture.width {
            let (over, under) = (picture.pixels[y * picture.width + x], behind(x, y));
            let clear = 255 - (over >> 24);
            for shift in [16, 8, 0] {
                let mixed = (over >> shift & 0xff) + (under >> shift & 0xff) * clear / 255;
                rows.push(mixed.min(255) as u8);
            }
        }
    }
    let mut stream = vec![0x78, 0x01];
    let mut blocks = rows.chunks(0xffff).peekable();
    while let Some(block) = blocks.next() {
        stream.push(u8::from(blocks.peek().is_none()));
        let length = block.len() as u16;
        stream.extend(length.to_le_bytes());
        stream.extend((!length).to_le_bytes());
        stream.extend(block);
    }
    let (mut a, mut b) = (1u32, 0u32);
    for byte in &rows {
        a = (a + u32::from(*byte)) % 65521;
        b = (b + a) % 65521;
    }
    stream.extend((b << 16 | a).to_be_bytes());

    let mut header = Vec::new();
    header.extend((picture.width as u32).to_be_bytes());
    header.extend((picture.height as u32).to_be_bytes());
    header.extend([8, 2, 0, 0, 0]);
    let mut file = b"\x89PNG\r\n\x1a\n".to_vec();
    for (kind, data) in [(b"IHDR", header), (b"IDAT", stream), (b"IEND", Vec::new())] {
        file.extend((data.len() as u32).to_be_bytes());
        let start = file.len();
        file.extend(kind);
        file.extend(data);
        let mut crc = u32::MAX;
        for byte in &file[start..] {
            crc ^= u32::from(*byte);
            for _ in 0..8 {
                crc = (crc >> 1) ^ (0xedb8_8320 * (crc & 1));
            }
        }
        file.extend((!crc).to_be_bytes());
    }
    fs::write(folder.join(name), file).expect("the picture");
}
