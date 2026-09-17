// A HAND-WRITTEN `cmap` format 4 lookup, for one purpose: to be the baseline
// the generated one is measured against (SPEC 10, third rule).
//
// THE ALGORITHM IS HELD CONSTANT. This walks the segments linearly, chooses
// the subtable by the same ranking, and reads the same fields in the same
// order as `kin/cmap.kin` -- because the question is what going through kin
// costs, and a comparator that also changed the algorithm would answer a
// different one. Where it differs is in the SPELLING, which is the point:
// `usize` indices rather than `i32`, `from_be_bytes` rather than a port call,
// and `return` where kin has to set a flag.
//
// Nothing here is generated and nothing generates from it. It is checked
// against the generated code for EQUALITY before it is timed, in the driver,
// because a comparator that answers something else is not a comparator.

#[inline(always)]
fn u16at(b: &[u8], i: usize) -> u16 {
    u16::from_be_bytes([b[i], b[i + 1]])
}

#[inline(always)]
fn i16at(b: &[u8], i: usize) -> i16 {
    i16::from_be_bytes([b[i], b[i + 1]])
}

#[inline(always)]
fn u32at(b: &[u8], i: usize) -> u32 {
    u32::from_be_bytes([b[i], b[i + 1], b[i + 2], b[i + 3]])
}

/// Where a table lives, by its four-byte tag.
///
/// THIS RETURNS EARLY and the generated one cannot: kin has no `break`, so
/// its directory scan reads every record of the table directory whether or
/// not it has already found the tag. That difference is deliberate here --
/// it is what a Rust programmer would write, and a comparator that copied
/// kin's limitation would measure nothing.
pub fn table_offset(b: &[u8], tag: u32) -> Option<usize> {
    let n = u16at(b, 4) as usize;
    for i in 0..n {
        let rec = 12 + i * 16;
        if u32at(b, rec) == tag {
            return Some(u32at(b, rec + 8) as usize);
        }
    }
    None
}

/// The same scan WITHOUT the early return, kept only to ATTRIBUTE the
/// difference the early return makes.
///
/// A ratio says the generated code is slower; it does not say why. With this
/// as the comparator the two do identical work, so whatever gap remains is
/// the spelling and whatever gap disappears was the early return.
pub fn table_offset_scan_all(b: &[u8], tag: u32) -> Option<usize> {
    let n = u16at(b, 4) as usize;
    let mut found = None;
    for i in 0..n {
        let rec = 12 + i * 16;
        if u32at(b, rec) == tag {
            found = Some(u32at(b, rec + 8) as usize);
        }
    }
    found
}

/// The best Unicode subtable: (3,10), then (3,1), then (3,0), then (0,*).
pub fn unicode_subtable(b: &[u8], cmap_off: usize) -> Option<usize> {
    let n = u16at(b, cmap_off + 2) as usize;
    let mut best = None;
    let mut rank = -1i32;
    for i in 0..n {
        let rec = cmap_off + 4 + i * 8;
        let plat = u16at(b, rec);
        let enc = u16at(b, rec + 2);
        let off = u32at(b, rec + 4) as usize;
        let r = match (plat, enc) {
            (3, 1) => 3,
            (3, 10) => 4,
            (3, 0) => 2,
            (0, _) => 1,
            _ => -1,
        };
        if r > rank {
            rank = r;
            best = Some(cmap_off + off);
        }
    }
    best
}

/// Codepoint to glyph id, through a format 4 subtable.
pub fn glyph_in_format4(b: &[u8], sub: usize, cp: u32) -> u16 {
    let seg_x2 = u16at(b, sub + 6) as usize;
    let ends = sub + 14;
    let starts = ends + seg_x2 + 2;
    let deltas = starts + seg_x2;
    let ranges = deltas + seg_x2;
    let n = seg_x2 / 2;
    for i in 0..n {
        let e = u16at(b, ends + i * 2) as u32;
        if e < cp {
            continue;
        }
        // The first segment that reaches the codepoint is the one, and there
        // is no later one to try: the arrays are sorted and the last segment
        // ends at 0xFFFF.
        let s = u16at(b, starts + i * 2) as u32;
        if s > cp {
            return 0;
        }
        let delta = i16at(b, deltas + i * 2) as i32;
        let ro_at = ranges + i * 2;
        let ro = u16at(b, ro_at) as usize;
        if ro == 0 {
            return ((cp as i32 + delta) & 0xFFFF) as u16;
        }
        // A byte offset from its OWN address, which is why `ro_at` is kept.
        let g = u16at(b, ro_at + ro + (cp - s) as usize * 2) as i32;
        return if g == 0 { 0 } else { ((g + delta) & 0xFFFF) as u16 };
    }
    0
}

/// The whole path: directory, subtable, lookup.
pub fn glyph_for(b: &[u8], cp: u32) -> u16 {
    let cmap = match table_offset(b, 0x636D6170) {
        Some(o) => o,
        None => return 0,
    };
    let sub = match unicode_subtable(b, cmap) {
        Some(o) => o,
        None => return 0,
    };
    glyph_in_format4(b, sub, cp)
}

/// `glyph_for` over the scan-all directory lookup, for the same attribution.
pub fn glyph_for_scan_all(b: &[u8], cp: u32) -> u16 {
    let cmap = match table_offset_scan_all(b, 0x636D6170) {
        Some(o) => o,
        None => return 0,
    };
    let sub = match unicode_subtable(b, cmap) {
        Some(o) => o,
        None => return 0,
    };
    glyph_in_format4(b, sub, cp)
}

/// How many records the table directory holds -- printed, because the whole
/// question above is "how many of these does each one read".
pub fn table_count(b: &[u8]) -> usize {
    u16at(b, 4) as usize
}

/// Which record carries the tag, counting from zero.
pub fn table_index(b: &[u8], tag: u32) -> Option<usize> {
    (0..table_count(b)).find(|i| u32at(b, 12 + i * 16) == tag)
}
