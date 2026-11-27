"""Split the non-English pattern units from a staged Rust Wasm build.

`nome.hyphtable` keeps English in one unit string and the other
dictionaries in another (kin/scripts/hyphen.py). The Wasm build keeps the
first and fetches the second when a page first asks for it: this writes the
second's units, one byte each, to the pack and has `hy_extra_unit` read them
from `crate::hyphenation`.
"""

from pathlib import Path
import re
import sys
from zlib import crc32


def split(staged_source, asset):
    source = staged_source.read_text()
    found = re.search(r'pub\(crate\) static HY_EXTRA_PACK: &\[u8\] = b"(.*?)(?<!\\)(?:\\\\)*";\n',
                      source, re.S)
    if not found:
        raise ValueError("missing hyphenation units")
    text = re.sub(r'\\\n\s*', '', source[found.start(1):found.end() - 3])
    text = text.replace('\\\\', '\\')
    if re.search(r'[^0-o]', text):
        raise ValueError("malformed hyphenation units")
    packed = bytes(ord(c) - 48 for c in text)
    function = re.search(r'pub fn hy_extra_unit\(i: i32\) -> i32 \{\n.*?\n\}\n', source, re.S)
    if not function:
        raise ValueError("unexpected hyphenation unit accessor")
    if asset:
        asset.write_bytes(packed)
    source = (source[:found.start()]
              + f"pub const PACK_BYTES: usize = {len(packed)};\n"
              + f"pub const PACK_CRC: u32 = {crc32(packed)};\n"
              + source[found.end():function.start()]
              + "pub fn hy_extra_unit(i: i32) -> i32 {\n"
              + "    crate::hyphenation::get(i)\n}\n"
              + source[function.end():])
    staged_source.write_text(source)
    shaper = staged_source.with_name('hyphen.rs')
    code = shaper.read_text()
    header = '    let header: i32 = HYPH_DICTIONARIES[(dictionary * 4 + 0) as usize];'
    if code.count(header) != 1:
        raise ValueError("unexpected hyphenation metadata accessor")
    shaper.write_text(code.replace(header, """    // No trie to walk until the pack arrives: every priority stays zero.
    let header: i32 = if dictionary == 0 || crate::hyphenation::ready() {
        HYPH_DICTIONARIES[(dictionary * 4 + 0) as usize]
    } else {
        -1
    };"""))


if __name__ == '__main__':
    split(Path(sys.argv[1]), Path(sys.argv[2]) if len(sys.argv) > 2 else None)
