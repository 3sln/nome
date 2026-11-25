"""Split the non-English pattern arrays from a staged Rust Wasm build."""

from array import array
from pathlib import Path
import re
import sys
from zlib import crc32


def split(staged_source, asset):
    source = staged_source.read_text()
    first = source.index("pub(crate) static HY_EXTRA_CHAR_0:")
    after = source.index("pub static HYPH_DICTIONARIES:", first)
    payload = array('H')
    calls = []
    for group in ('CHAR', 'VALUE', 'ROW'):
        arrays = re.findall(
            r'static HY_EXTRA_' + group + r'_(\d+): \[i32; (\d+)\] = \[(.*?)\];',
            source[first:after], re.S)
        if not arrays:
            raise ValueError(f"missing hyphenation array {group}")
        start = len(payload)
        for index, (part, count, data) in enumerate(arrays):
            values = [int(cell) for cell in data.split(',') if cell.strip()]
            if int(part) != index or len(values) != int(count):
                raise ValueError(f"malformed hyphenation array {group} {part}")
            payload.extend(values)
        count = len(payload) - start
        calls.append(
            f"pub fn hy_extra_{group.lower()}(i: i32) -> i32 {{\n"
            f"    crate::hyphenation::get(i, {start}, {count})\n}}\n"
        )
    if payload.itemsize != 2:
        raise ValueError('expected 16-bit hyphenation cells')
    if sys.byteorder != 'little':
        payload.byteswap()
    packed = payload.tobytes()
    if asset:
        asset.write_bytes(packed)
    replacement = (f"pub const PACK_BYTES: usize = {len(packed)};\n"
                   f"pub const PACK_CRC: u32 = {crc32(packed)};\n"
                   + ''.join(calls))
    staged_source.write_text(source[:first] + replacement + source[after:])
    shaper = staged_source.with_name('hyphen.rs')
    code = shaper.read_text()
    longest = '    let longest: i32 = HYPH_DICTIONARIES[(dictionary * 5 + 2) as usize];'
    if code.count(longest) != 1:
        raise ValueError("unexpected hyphenation metadata accessor")
    shaper.write_text(code.replace(longest, """    // A zero maximum pattern length skips all probes until the pack arrives.
    let longest: i32 = if dictionary == 0 || crate::hyphenation::ready() {
        HYPH_DICTIONARIES[(dictionary * 5 + 2) as usize]
    } else {
        0
    };"""))



if __name__ == '__main__':
    split(Path(sys.argv[1]), Path(sys.argv[2]) if len(sys.argv) > 2 else None)
