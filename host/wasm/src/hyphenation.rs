// WebAssembly is a slim build (B15): it carries English and loads the ten
// bundled dictionaries -- the registry blob a native default build links as
// `nome.hyphdefaults` -- when a projection first meets a language they answer.
use std::cell::Cell;
use crate::nome::hyphtable::{hy_bundled_bytes, hy_bundled_crc};

thread_local! {
    static ABSENT: Cell<bool> = const { Cell::new(false) };
}

#[no_mangle]
pub extern "C" fn nome_hyphenation_wanted() -> i32 {
    let wanted = crate::port::bundled_hyphenation_wanted()
        && crate::port::bundled_hyphenation().is_empty()
        && !ABSENT.with(Cell::get);
    i32::from(wanted)
}

#[no_mangle]
pub extern "C" fn nome_hyphenation_absent() {
    ABSENT.with(|absent| absent.set(true));
    crate::port::clear_bundled_hyphenation_want();
}

#[no_mangle]
pub unsafe extern "C" fn nome_hyphenation_supply(bytes: *const u8, size: usize) -> i32 {
    if size != hy_bundled_bytes() as usize || bytes.is_null() {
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
    if !crc != hy_bundled_crc() as u32 {
        return 0;
    }
    crate::port::supply_bundled_hyphenation(bytes);
    crate::port::clear_bundled_hyphenation_want();
    1
}
