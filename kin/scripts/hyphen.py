#!/usr/bin/env python3
"""Regenerate kin/hyphtable.kin from the pinned hyphenation dictionaries.

    python3 kin/scripts/hyphen.py test/hyphen > kin/hyphtable.kin

THE PATTERNS ARE THE DICTIONARY'S, not a list typed here. `hyph_en_US.dic` is
the OpenOffice conversion of Knuth and Liang's plain-TeX patterns plus the
TUGboat exception log, under a BSD-style notice that permits redistribution,
and it is vendored beside this script with its sha256 in the README.

A PATTERN IS LETTERS WITH DIGITS BETWEEN THEM. `.ad4der` means: at the start
of a word, the letters `adder` with a 4 between the second `d` and the `e`.
The digits are priorities -- the highest one at a position wins, and an ODD
winner is a place the word may break. Liang's whole algorithm is that
sentence plus a dictionary.

EACH DICTIONARY IS A TRIE of its patterns' letters, written as six-bit units
in one string literal (`nome.lang/units`) and walked where it lies by
`nome.hyphen`: from each letter of the word the walk meets every pattern that
starts there, shortest first. As arrays of numbers the ten dictionaries
were 8.6 MB of Kin and 33 MB of Java, a store instruction per cell; as units
they are under 0.9 MB in each. The layout is documented at `pack` below, and
the generator reads every pattern back through the reader's walk before it
writes anything.

NON-STANDARD PATTERNS (libhyphen's README.nonstandard) are
`pat1tern/change,start,cut`: where the pattern wins an odd point inside its
change region, letters `start .. start + cut - 1` (1-based, a leading dot not
counted) become `change`, whose `=` is the break. The reader supports the
shape every pinned non-standard pattern reduces to once the unchanged letters
are cancelled: the text after the break is the source's own, and `change`
adds letters before the hyphen (Hungarian `asz-szony` for `asszony`). Each is
a row of `hyph-alts` keyed by the pattern's row and the point's slot. A
pattern whose change does not reduce to that shape keeps its points as plain
breaks; the generator counts them and refuses a count it was not told.
"""
from pathlib import Path
from collections import Counter
from hashlib import sha256
from zlib import crc32
import re
import sys

parse = re.compile(r"(\d?)(\D?)").findall
IGNORED = ("%", "#", "LEFTHYPHENMIN", "RIGHTHYPHENMIN",
           "COMPOUNDLEFTHYPHENMIN", "COMPOUNDRIGHTHYPHENMIN", "NEXTLEVEL")

root = Path(sys.argv[1])
TEX_TAGS = ("de-1996", "fr", "es", "it", "nl", "pt", "da", "sv")
# LibreOffice dictionaries with non-standard patterns, after the TeX ones.
DIC_TAGS = ("hu_HU",)
# TeX dictionaries added after Hungarian, so the dictionaries before them
# keep their addresses in the optional Wasm pack (D1363).
LATE_TEX_TAGS = ("tr",)
# Dictionaries whose words fold case as Turkish does (`I` to dotless `ı`,
# `İ` to `i`), SpecialCasing.txt's `tr` and `az` conditions (D1363).
TURKIC = ("tr",)
# Non-standard points kept as plain breaks, by dictionary. Hungarian:
# `gic5csetek/cs=,3,1 ,1,9`, whose change region holds no odd point.
PLAIN_NONSTANDARD = {"hu_HU": 1}
# Patterns over the presentation-form ligatures U+FB00-U+FB06 (`ﬁl5lye`),
# copies of the plain-letter patterns for text a word processor ligated.
# HTML text carries the letters, so the generator leaves these out and
# counts them.
LIGATURE_PATTERNS = {"hu_HU": 11703, "en_US": 1343}

pins = dict(reversed(line.split()) for line in (root / "SHA256SUMS").read_text().splitlines())
expected_files = {"hyph_en_US.dic", *(f"tex/hyph-{tag}.tex" for tag in TEX_TAGS + LATE_TEX_TAGS),
                  *(f"libreoffice/hyph_{tag}.dic" for tag in DIC_TAGS),
                  *(f"libreoffice/README_hyph_{tag}.txt" for tag in DIC_TAGS)}
if pins.keys() != expected_files:
    raise ValueError("hyphenation source pins do not match the dictionary list")
for name, digest in pins.items():
    if sha256((root / name).read_bytes()).hexdigest() != digest:
        raise ValueError(f"hyphenation checksum mismatch: {name}")


def nonstandard(line, plain):
    """Split `pat/change,start,cut` into the plain pattern and its points.

    Returns the pattern text and {slot: insert}, where slot k is the gap
    before the key's letter k and insert the letters added before the
    hyphen there. Unsupported points are counted in `plain`.
    """
    pattern, change = line.split("/", 1)
    fields = [field.strip() for field in change.split(",")]
    if len(fields) < 3 or fields[0].count("=") != 1:
        raise ValueError(f"unsupported non-standard pattern: {line!r}")
    before_text, after_text = fields[0].split("=")
    start, cut = int(fields[1]), int(fields[2])
    pairs = parse(pattern)
    key = "".join(letter for _, letter in pairs)
    first = start - 1 + (1 if pattern.startswith(".") else 0)
    region = key[first:first + cut]
    if len(region) != cut:
        raise ValueError(f"non-standard change outside its pattern: {line!r}")
    points, odd = {}, 0
    for slot, (digit, _) in enumerate(pairs):
        if not digit or int(digit) % 2 == 0 or not first <= slot <= first + cut:
            continue
        odd += 1
        kept_before, kept_after = region[:slot - first], region[slot - first:]
        if after_text == kept_after and before_text.startswith(kept_before) \
                and len(before_text) > len(kept_before):
            points[slot] = before_text[len(kept_before):]
        else:
            plain.append(line)
    if odd == 0:
        plain.append(line)
    return pattern, points


def parse_patterns(lines, alternatives=None, plain=None):
    patterns = {}
    for line in lines:
        line = line.strip()
        if not line or line.startswith(IGNORED):
            continue
        points = {}
        if "/" in line and alternatives is not None:
            line, points = nonstandard(line, plain)
        if not all(c.isalpha() or c in "0123456789.'’‐-" for c in line):
            raise ValueError(f"unsupported hyphenation pattern: {line!r}")
        tags, values = zip(*[(s, int(d or "0")) for d, s in parse(line)])
        key = "".join(tags)
        if key in patterns:
            old = patterns[key]
            merged = tuple(max(a, b) for a, b in zip(old, values))
            if alternatives is not None and (points or key in alternatives):
                raise ValueError(f"non-standard pattern repeated: {line!r}")
            values = merged
        patterns[key] = values
        if points:
            alternatives[key] = points
    return patterns


def dic_patterns(tag):
    lines = (root / "libreoffice" / f"hyph_{tag}.dic").read_text(encoding="utf-8").splitlines()
    if lines[0] != "UTF-8":
        raise ValueError("expected a UTF-8 dictionary")
    alternatives, plain = {}, []
    ligated = [line for line in lines[1:] if any(0xFB00 <= ord(c) <= 0xFB06 for c in line)]
    if len(ligated) != LIGATURE_PATTERNS[tag]:
        raise ValueError(f"{tag}: {len(ligated)} ligature patterns")
    patterns = parse_patterns([line for line in lines[1:]
                               if not any(0xFB00 <= ord(c) <= 0xFB06 for c in line)],
                              alternatives, plain)
    if len(plain) != PLAIN_NONSTANDARD[tag]:
        raise ValueError(f"{tag}: {len(plain)} non-standard points kept plain: {plain}")
    return patterns, alternatives


def english_patterns():
    lines = (root / "hyph_en_US.dic").read_text(encoding="utf-8").splitlines()
    if lines[0] != "UTF-8":
        raise ValueError("expected a UTF-8 dictionary")
    # English's words are ASCII letters (`ln-letter`), so its ligature
    # patterns never matched; left out as Hungarian's are, so a dictionary
    # registered from this file at run time (B15) is these units exactly.
    ligated = [line for line in lines[1:] if any(0xFB00 <= ord(c) <= 0xFB06 for c in line)]
    if len(ligated) != LIGATURE_PATTERNS["en_US"]:
        raise ValueError(f"en_US: {len(ligated)} ligature patterns")
    return parse_patterns([line for line in lines[1:]
                           if not any(0xFB00 <= ord(c) <= 0xFB06 for c in line)])


def tex_patterns(tag):
    filename = root / "tex" / f"hyph-{tag}.tex"
    source = re.sub(r"%[^\n]*", "", filename.read_text(encoding="utf-8"))
    body = re.search(r"\\patterns\s*\{([^}]*)\}", source)
    patterns = parse_patterns(body[1].split())
    exceptions = re.search(r"\\hyphenation\s*\{([^}]*)\}", source)
    if exceptions:
        for entry in exceptions[1].split():
            word = entry.replace("-", "")
            # A TeX exception overrides every interior point of the word.
            # Values 10 and 11 outrank all ordinary pattern weights.
            values = [0, 0] + [10] * (len(word) - 1) + [0, 0]
            for at in (i - entry[:i].count("-") for i, c in enumerate(entry) if c == "-"):
                values[1 + at] = 11
            patterns[f".{word}."] = values
    return patterns


# ------------------------------------------------------------------ the pack
#
# Six-bit units (`nome.lang/units`). A dictionary is, at its first unit:
#
#   [A]                    the alphabet's size, A < 64
#   A x 3 units            its code points, ascending; a letter's SYMBOL is
#                          its index
#   A x 4 units            per symbol, the record of the one-letter prefix,
#                          relative to the dictionary, or 0
#   E x 4 units            per value entry, its offset from the dictionary
#   the entries            [start count value... alt-count alt...], an alt
#                          [slot length letter x 3 units...]
#   the records            the trie in preorder
#
# A RECORD is a trie node seen from its parent: [symbol flags skip?
# children...] where `flags` is a varint `last + 2 * children + 4 * entry`
# (entry 0 is none, else the entry's index + 1), and `skip`, a varint, is
# the length of the children and present when there are children and a
# sibling after them. Siblings are sorted by symbol. A varint is five bits a
# unit, low first, 32 set on all but the last.
#
# AN ENTRY is a pattern's values -- `start` leading zeros chopped, then
# `count` priorities -- and its non-standard points, each the gap `slot` of
# the pattern's letters and the letters it adds before the hyphen. Patterns
# share entries: Hungarian's 94,116 patterns have 2,025 distinct ones, most
# frequent first so the commonest index is the shortest varint.


def varint(x):
    assert 0 <= x < 1 << 20, x
    out = []
    while x >= 32:
        out.append(32 | (x & 31))
        x >>= 5
    out.append(x)
    return out


def fixed(x, n):
    assert 0 <= x < 1 << (6 * n), (x, n)
    return [(x >> (6 * (n - 1 - i))) & 63 for i in range(n)]


def entry_of(key, weights, alternatives):
    nonzero = [i for i, weight in enumerate(weights) if weight]
    if not nonzero:
        return None
    start = nonzero[0]
    return (start, tuple(weights[start:nonzero[-1] + 1]),
            tuple(sorted(alternatives.get(key, {}).items())))


def pack(patterns, alternatives):
    """One dictionary's units, addressed from its first."""
    alphabet = sorted({c for key in patterns for c in key})
    assert len(alphabet) < 64 and all(ord(c) < 1 << 18 for c in alphabet)
    symbol = {c: i for i, c in enumerate(alphabet)}
    counts = Counter(entry for key, weights in patterns.items()
                     if (entry := entry_of(key, weights, alternatives)))
    ranked = sorted(counts, key=lambda entry: (-counts[entry], entry))
    index = {entry: i for i, entry in enumerate(ranked)}
    if set(alternatives) - {key for key, w in patterns.items() if entry_of(key, w, alternatives)}:
        raise ValueError("a non-standard pattern without values")
    root = {}
    for key, weights in patterns.items():
        node = None
        children = root
        for c in key:
            node = children.setdefault(symbol[c], [{}, 0])
            children = node[0]
        entry = entry_of(key, weights, alternatives)
        if entry is not None:
            node[1] = index[entry] + 1
    size = len(alphabet)
    entries, offsets = [], []
    for start, values, alts in ranked:
        offsets.append(len(entries))
        assert start < 64 and len(values) < 64 and len(alts) < 64
        entries += [start, len(values), *values, len(alts)]
        for slot, insert in alts:
            assert slot < 64 and len(insert) < 64
            entries += [slot, len(insert)] + [u for c in insert for u in fixed(ord(c), 3)]
    entries_at = 1 + 7 * size + 4 * len(ranked)
    records_at = entries_at + len(entries)

    def records(children):
        out, starts = [], {}
        items = sorted(children.items())
        for n, (s, (kids, entry)) in enumerate(items):
            last = n == len(items) - 1
            below = records(kids)[0] if kids else []
            starts[s] = len(out)
            out += [s] + varint(last + 2 * bool(kids) + 4 * entry)
            if kids and not last:
                out += varint(len(below))
            out += below
        return out, starts

    body, starts = records(root)
    return ([size] + [u for c in alphabet for u in fixed(ord(c), 3)]
            + [u for s in range(size)
               for u in fixed(records_at + starts[s] if s in starts else 0, 4)]
            + [u for offset in offsets for u in fixed(entries_at + offset, 4)]
            + entries + body)


def points(units, at, word, starts=None, alphabets={}):
    """The reader's walk, here so the generator can check what it wrote."""
    def fixed_at(a, n):
        x = 0
        for i in range(n):
            x = x * 64 + units[a + i]
        return x

    def varint_at(a):
        x, shift, n = 0, 0, 0
        while True:
            u = units[a + n]
            n += 1
            x |= (u & 31) << shift
            shift += 5
            if u < 32:
                return x, n
    size = units[at]
    key = (id(units), at)
    if key not in alphabets:
        alphabets[key] = {chr(fixed_at(at + 1 + 3 * i, 3)): i for i in range(size)}
    symbols = [alphabets[key].get(c, -1) for c in word]
    found = {}
    for first in range(len(word)) if starts is None else starts:
        s = symbols[first]
        relative = fixed_at(at + 1 + 3 * size + 4 * s, 4) if s >= 0 else 0
        node, k = (at + relative if relative else -1), first
        while node >= 0:
            flags, n = varint_at(node + 1)
            child = node + 1 + n
            if flags & 2 and not flags & 1:
                child += varint_at(child)[1]
            if flags >> 2:
                entry = at + fixed_at(at + 1 + 7 * size + 4 * ((flags >> 2) - 1), 4)
                count = units[entry + 1]
                alts, a = {}, entry + 3 + count
                for _ in range(units[entry + 2 + count]):
                    length = units[a + 1]
                    alts[units[a]] = "".join(chr(fixed_at(a + 2 + 3 * i, 3)) for i in range(length))
                    a += 2 + 3 * length
                found[word[first:k + 1]] = (units[entry], tuple(units[entry + 2:entry + 2 + count]),
                                            tuple(sorted(alts.items())))
            node, k = -1, k + 1
            if flags & 2 and k < len(word) and symbols[k] >= 0:
                while True:
                    s, (f, n) = units[child], varint_at(child + 1)
                    if s >= symbols[k]:
                        node = child if s == symbols[k] else -1
                        break
                    if f & 1:
                        break
                    child += 1 + n
                    if f & 2:
                        skip, m = varint_at(child)
                        child += m + skip
    return found


def checked(patterns, alternatives, units):
    """Every pattern reads back as its entry, through the reader's walk."""
    for key, weights in patterns.items():
        if points(units, 0, key, (0,)).get(key) != entry_of(key, weights, alternatives):
            raise ValueError(f"the pack does not read back {key!r}")
    return units


def lines(units, per=100):
    text = "".join(chr(48 + u) for u in units).replace("\\", "\\\\")
    out, i = [], 0
    while i < len(text):
        j = min(i + per, len(text))
        if text[j - 1] == "\\" and (len(text[i:j]) - len(text[i:j].rstrip("\\"))) % 2:
            j += 1
        out.append(text[i:j])
        i = j
    return "\n         ".join(f'"{line}"' for line in out)


english = checked(english_patterns(), {}, pack(english_patterns(), {}))
# B15: the other built-in dictionaries are BUNDLED, not built in: each is
# registered as `nome.hyphenreg` registers one from its source, and the ten
# together are the registry blob `nome.hyphen` reads (its layout is there) --
# directory, tags, tries -- precompiled into kin/hyphdefaults.kin, which the
# default native builds link and slim ones leave out (SPEC "Bundled
# dictionaries"). The registration order is the old dictionary order.
bundled = []
for tag in TEX_TAGS + DIC_TAGS + LATE_TEX_TAGS:
    alternatives = {}
    if tag in DIC_TAGS:
        source, alternatives = dic_patterns(tag)
    else:
        source = tex_patterns(tag)
    units = checked(source, alternatives, pack(source, alternatives))
    bundled.append((tag.split("-")[0].split("_")[0], 2, 3 if tag == "pt" else 2,
                    1 if alternatives else 0, 1 if tag in TURKIC else 0, units))


def be32(x):
    return [(x >> 24) & 255, (x >> 16) & 255, (x >> 8) & 255, x & 255]


def registry():
    """The ten as `hr-pack` packs them: [count] [16-byte records] tags tries."""
    count = len(bundled)
    tags = sum(len(b[0]) for b in bundled)
    tag_at, trie_at = 4 + 16 * count, 4 + 16 * count + tags
    head = be32(count)
    for tag, left, right, alt, turk, units in bundled:
        head += be32(trie_at) + be32(tag_at) + [len(tag), left, right, alt, turk, 0, 0, 0]
        tag_at += len(tag)
        trie_at += len(units)
    for b in bundled:
        head += [ord(c) for c in b[0]]
    return head, [u for b in bundled for u in b[5]]


head, tries = registry()
blob = bytes(head + tries)
mode = sys.argv[2] if len(sys.argv) > 2 else ""

if mode == "--defaults-blob":
    Path(sys.argv[3]).write_bytes(blob)
    sys.exit(0)

if mode == "--defaults":
    print(f''';; The bundled hyphenation dictionaries, generated by kin/scripts/hyphen.py.
;;
;; The original data, upstream pins and licences are in test/hyphen.
;;
;; B15: TEN DICTIONARIES ARE BUNDLED, NOT BUILT IN -- {", ".join(b[0] for b in bundled)}.
;; Each is what `nome.hyphenreg` makes of its source (`bb hyphen` checks the
;; bytes), so a default build behaves as though they had been registered
;; first, before anything an embedder registers, and a slim build -- which
;; leaves this module out -- as though they had not (SPEC "Bundled
;; dictionaries"). `hd-pack` writes the registry blob `nome.hyphen` reads: a
;; host builds it once, when a paragraph first asks for a dictionary.
(ns nome.hyphdefaults
  (:require [nome.lang :refer [I32 Bytes bytes-push]]
            [kin.lang :refer [defdata defn return let while do set comment + <]]))

;; The blob's directory and tags, a byte each.
(defdata hd-head
  :emitter kin.lang/flat-array
  :stride 1
  :data [{" ".join(map(str, head))}]
  :accessors {{^I32 hd-head-count [^I32 ignored]
              ^I32 hd-head-at [^I32 ignored ^I32 i ^I32 f]}})

;; The tries, in registration order, a six-bit unit a byte.
(defdata hd-tries
  :emitter nome.lang/units
  :data [{lines(tries)}]
  :accessors {{^I32 hd-tries-size [^I32 ignored]
              ^I32 hd-tries-at [^I32 ignored ^I32 i]}})

(defn ^:pub ^I32 hd-pack [^:mut ^Bytes out]
  (comment "The bundled dictionaries' registry blob onto `out`; its length.")
  (let [^I32 hn (hd-head-count 0) ^I32 tn (hd-tries-size 0) ^:mut ^I32 i 0 ^:mut ^I32 j 0]
    (while (< i hn)
      (do (bytes-push out (hd-head-at 0 i 0)) (set i (+ i 1))))
    (while (< j tn)
      (do (bytes-push out (hd-tries-at 0 j)) (set j (+ j 1))))
    (return (+ hn tn))))''')
    sys.exit(0)

print(f''';; The hyphenation patterns, generated by kin/scripts/hyphen.py.
;;
;; The original data, upstream pins and licences are in test/hyphen.
;;
;; A PATTERN IS LETTERS WITH DIGITS BETWEEN THEM -- `.ad4der` is the letters
;; `.adder` with a 4 between the second `d` and the `e` -- and the digits are
;; priorities: the highest at a position wins and an ODD winner is a place the
;; word may break.
;;
;; EACH DICTIONARY IS A TRIE of its patterns' letters in six-bit units, read
;; where it lies by `nome.hyphen`; kin/scripts/hyphen.py documents the layout.
;; ENGLISH IS THE ONE BUILT-IN DICTIONARY (B15): every other one is a
;; registered one's trie in the registry blob, addressed after English --
;; including the ten bundled ones (kin/hyphdefaults.kin), which a default
;; build registers first and a slim build and WebAssembly load as a pack.
(ns nome.hyphtable
  (:require [nome.lang :refer [I32 Blob]]
            [nome.port :refer [blob-u8]]
            [kin.lang :refer [defdata defn return if comment - <]]))

(defdata hy-english-pack
  :emitter nome.lang/units
  :data [{lines(english)}]
  :accessors {{^I32 hy-english-size [^I32 ignored]
              ^I32 hy-english-at [^I32 ignored ^I32 i]}})

(defn ^:pub ^I32 hy-static-units []
  (comment "How many units the built-in dictionary holds: a registered")
  (comment "dictionary's units are addressed after them (B15, `nome.hyphen`).")
  (return {len(english)}))

(defn ^:pub ^I32 hy-unit-in [^Blob reg ^I32 at]
  (comment "The unit at an address: English's, then a registered one's (B15):")
  (comment "`reg`'s byte at the address less `hy-static-units`.")
  (if (< at {len(english)})
    (return (hy-english-at 0 at)))
  (return (blob-u8 reg (- at {len(english)}))))

(defn ^:pub ^I32 hy-bundled-bytes []
  (comment "The bundled dictionaries' registry blob (kin/hyphdefaults.kin):")
  (comment "its length and CRC-32, which a pack supplied at run time must")
  (comment "match (the WebAssembly build's optional pattern pack).")
  (return {len(blob)}))

(defn ^:pub ^I32 hy-bundled-crc []
  (return {crc32(blob) - (1 << 32) if crc32(blob) >= 1 << 31 else crc32(blob)}))

;; Each dictionary gives [first-unit left-min right-min has-non-standard-points].
(defdata ^:pub hyph-dictionaries
  :emitter kin.lang/flat-array
  :stride 4
  :data [0 2 3 0]
  :accessors {{^I32 hy-dictionary-count [^I32 ignored]
              ^I32 hy-dictionary [^I32 ignored ^I32 i ^I32 f]}})

;; 1 for each dictionary whose words fold case as Turkish does (`I` to
;; dotless `ı`, `İ` to `i`; SpecialCasing.txt's `tr` condition), by
;; dictionary.
(defdata ^:pub hyph-turkic
  :emitter kin.lang/flat-array
  :stride 1
  :data [0]
  :accessors {{^I32 hy-turkic-count [^I32 ignored]
              ^I32 hy-turkic-at [^I32 ignored ^I32 i ^I32 f]}})''')
