// Wasm loads the non-English pattern data when layout first asks for it.
use std::cell::{Cell, OnceCell};
use crate::nome::hyphtable::{PACK_BYTES, PACK_CRC};

thread_local! {
    static DATA: OnceCell<Box<[u8]>> = const { OnceCell::new() };
    static WANTED: Cell<bool> = const { Cell::new(false) };
    static ABSENT: Cell<bool> = const { Cell::new(false) };
}

pub fn ready() -> bool {
    let loaded = DATA.with(|data| data.get().is_some());
    if !loaded && !ABSENT.with(Cell::get) {
        WANTED.with(|wanted| wanted.set(true));
    }
    loaded
}

pub fn get(index: i32, start: usize, count: usize) -> i32 {
    if index < 0 || index as usize >= count {
        return 0;
    }
    DATA.with(|data| match data.get() {
        Some(bytes) => {
            let at = (start + index as usize) * 2;
            u16::from_le_bytes([bytes[at], bytes[at + 1]]) as i32
        }
        None => 0,
    })
}

#[no_mangle]
pub extern "C" fn nome_hyphenation_wanted() -> i32 {
    i32::from(WANTED.with(Cell::get))
}

#[no_mangle]
pub extern "C" fn nome_hyphenation_absent() {
    ABSENT.with(|absent| absent.set(true));
    WANTED.with(|wanted| wanted.set(false));
}

#[no_mangle]
pub unsafe extern "C" fn nome_hyphenation_supply(bytes: *const u8, size: usize) -> i32 {
    if size != PACK_BYTES || bytes.is_null() {
        return 0;
    }
    let bytes = std::slice::from_raw_parts(bytes, size);
    let mut crc = u32::MAX;
    for &byte in bytes {
        let i = ((crc as u8 ^ byte) as usize) * 2;
        let table = &crate::nome::fontdata::BF_CRC;
        let value = table[i] as u32 | ((table[i + 1] as u32) << 16);
        crc = (crc >> 8) ^ value;
    }
    if !crc != PACK_CRC {
        return 0;
    }
    DATA.with(|data| {
        let _ = data.set(bytes.into());
    });
    WANTED.with(|wanted| wanted.set(false));
    1
}
