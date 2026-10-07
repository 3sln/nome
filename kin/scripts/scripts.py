#!/usr/bin/env python3
"""Regenerate kin/sctable.kin -- the script data itemization needs.

    kin/scripts/scripts.py test > kin/sctable.kin

THE SCRIPT NUMBERS ARE ICU'S `UScriptCode`, NOT AN ORDER OF OUR OWN, and that
is load-bearing rather than convenient. Blink's itemizer breaks ties between
two candidate scripts by COMPARING THE NUMBERS -- `dst.at(i) < dst.at(0)` --
so a different numbering gives different runs for the same text, and nome's
goal is parity. The numbers are read out of `uscript.h`, which is vendored
beside the UCD files for exactly that reason.

Five tables, and each one is a different shape because the property is:

    sc-rows      first, last, script     the Script property, as ranges
    sx-rows      first, last, offset     Script_Extensions, into a pool
    sx-pool      count, s1 .. sn         the sets themselves, sorted
    eaw-rows     first, last             East_Asian_Width in {W, F, H}
    iso-tag-rows one row per ICU number  ISO 15924 short name, packed

`sc-rows` DOES NOT USE THE `class 0 is the default` CONVENTION the other
generated tables share (D281). Their default is class 0; this one's is
`Unknown`, which ICU numbers 103, and renumbering to make the convention fit
would break the tie-break above. So the lookup answers `Unknown` when no
range matches, and the table carries no `Unknown` rows.

`iso-tag-rows` IS DENSE AND INDEXED DIRECTLY BY ICU NUMBER, not a range
table -- there are only a few hundred scripts rather than 1114112 code
points, so a binary search buys nothing. Each entry is the four-byte ISO
15924 short name `uscript.h`'s own comment carries (`Latn`, `Arab`, ...),
packed big-endian exactly as `kin/scripts/shape.go`'s `tag()` packs an
OpenType tag, CASE PRESERVED -- `nome.script`'s `sc-ot-tag` is what
lower-cases it (and special-cases the few scripts whose OpenType tag is not
simply their own name folded), not this table.
"""
import sys
import os
import re

sys.path.insert(0, os.path.dirname(os.path.abspath(__file__)))
import ucd

root = sys.argv[1]

# --- the numbering, from ICU's header ----------------------------------------
codes = {}
enum = re.compile(r"USCRIPT_([A-Z0-9_]+)\s*=\s*(\d+)\s*,?\s*/\*+\s*([A-Za-z]{4})\b")
for m in enum.finditer(open(os.path.join(root, "script/uscript.h"),
                            encoding="utf-8", errors="replace").read()):
    codes[m.group(3)] = int(m.group(2))
if len(codes) < 200:
    raise SystemExit("scripts.py: only %d script codes parsed out of "
                     "uscript.h; it has over two hundred" % len(codes))
COMMON, INHERITED, UNKNOWN = codes["Zyyy"], codes["Zinh"], codes["Zzzz"]
if (COMMON, INHERITED) != (0, 1):
    raise SystemExit("scripts.py: Common and Inherited are %d and %d, and the "
                     "itemizer's `<= INHERITED` tests need 0 and 1"
                     % (COMMON, INHERITED))

# --- the ISO 15924 short name per ICU number, for `sc-ot-tag` ----------------
#
# `codes` is ISO short name -> ICU number; inverted, and checked DENSE, so a
# gap cannot silently leave a row holding the previous script's name.
iso_by_number = {v: k for k, v in codes.items()}
MAX_SCRIPT = max(iso_by_number)
if sorted(iso_by_number) != list(range(MAX_SCRIPT + 1)):
    raise SystemExit("scripts.py: ICU script numbers are not dense 0..%d, "
                     "and the ISO-tag table is indexed by number" % MAX_SCRIPT)

def pack_tag(s):
    s = (s + "    ")[:4]
    v = 0
    for c in s:
        v = v * 256 + ord(c)
    return v

iso_tag_rows = [[pack_tag(iso_by_number[i])] for i in range(MAX_SCRIPT + 1)]

# --- long name to short code, from the aliases --------------------------------
short = {}
for line in open(os.path.join(root, "script/PropertyValueAliases.txt"),
                 encoding="utf-8"):
    line = line.split("#", 1)[0].strip()
    if not line:
        continue
    p = [x.strip() for x in line.split(";")]
    if p[0] != "sc" or len(p) < 3:
        continue
    for name in p[2:]:
        short[name] = p[1]
    short[p[1]] = p[1]

def number(name):
    s = short.get(name, name)
    if s not in codes:
        raise SystemExit("scripts.py: %r is not a script uscript.h knows" % name)
    return codes[s]

# --- Script, as ranges --------------------------------------------------------
script = {}
for a, b, value in ucd.ranges(root, "script/Scripts.txt"):
    v = number(value)
    for cp in range(a, b + 1):
        script[cp] = v
assigned = len(script)

# --- Script_Extensions, as sets ----------------------------------------------
#
# A set is stored SORTED BY SCRIPT NUMBER, which is what ICU answers and what
# the itemizer's ordering rules assume. The pool holds each distinct set once.
sets = {}
pool = []
offsets = {}

def intern(members):
    key = tuple(members)
    if key not in offsets:
        offsets[key] = len(pool)
        pool.append(len(members))
        pool.extend(members)
    return offsets[key]

for a, b, value in ucd.ranges(root, "script/ScriptExtensions.txt"):
    members = sorted(number(x) for x in value.split())
    if not members:
        raise SystemExit("scripts.py: an empty Script_Extensions set")
    for cp in range(a, b + 1):
        sets[cp] = members

# --- East_Asian_Width in {W, F, H} -------------------------------------------
#
# Only the open brackets ever reach the fixup that reads this, and they are all
# assigned, so the block defaults the file states in PROSE -- unassigned CJK
# code points are `W` -- are not folded in. `# @missing:` says `N` for
# everything and that is what is honoured here.
wide = {}
for a, b, value in ucd.ranges(root, "script/EastAsianWidth.txt"):
    if value in ("W", "F", "H"):
        for cp in range(a, b + 1):
            wide[cp] = 1

def to_ranges(m):
    rows = []
    for cp in sorted(m):
        v = m[cp]
        if rows and rows[-1][1] == cp - 1 and rows[-1][2] == v:
            rows[-1][1] = cp
        else:
            rows.append([cp, cp, v])
    return rows

sc_rows = to_ranges({cp: v for cp, v in script.items() if v != UNKNOWN})
eaw_rows = to_ranges(wide)
sx_rows = to_ranges({cp: intern(v) for cp, v in sorted(sets.items())})

print(";; GENERATED by kin/scripts/scripts.py -- do not edit.")
print(";;")
print(";; The script data itemization needs: UAX #24's Script and")
print(";; Script_Extensions, and the East_Asian_Width membership one bracket")
print(";; rule reads.")
print(";;")
print(";; THE SCRIPT NUMBERS ARE ICU'S `UScriptCode`. The itemizer breaks ties")
print(";; between candidate scripts by comparing them, so the numbering is part")
print(";; of the answer rather than an internal detail, and it is read out of a")
print(";; vendored `uscript.h` rather than invented here.")
print(";;")
print(";; Common is %d, Inherited is %d and Unknown is %d. A code point with no"
      % (COMMON, INHERITED, UNKNOWN))
print(";; `sc-ranges` row is Unknown -- this table does NOT use the `class 0 is")
print(";; the default` convention the other generated tables share, because its")
print(";; default is not 0 and renumbering would change the tie-break.")
print(";;")
print(";; %d ranges over %d assigned code points, %d Script_Extensions ranges"
      % (len(sc_rows), assigned, len(sx_rows)))
print(";; over %d distinct sets, %d East_Asian_Width ranges, and an ISO"
      % (len(offsets), len(eaw_rows)))
print(";; 15924 short name for each of the %d ICU script numbers."
      % (MAX_SCRIPT + 1))
print("(ns nome.sctable")
print("  (:require [nome.lang :refer [I32]]")
print("            [kin.lang :refer [defdata]]))")


def emit(name, stride, rows, accessors, heading):
    print()
    print(";; " + heading)
    print("(defdata ^:pub %s" % name)
    print("  :emitter kin.lang/flat-array")
    if stride:
        print("  :stride %d" % stride)
    print("  :data [", end="")
    for i, row in enumerate(rows):
        print(("\n         " if i else "") +
              " ".join(str(x) for x in row), end="")
    print("]")
    print("  :accessors {%s})" % accessors)


emit("sc-ranges", 3, sc_rows,
     "^I32 sc-range-count [^I32 ignored]\n"
     "              ^I32 sc-range-at [^I32 ignored ^I32 row ^I32 field]",
     "first, last, script")
emit("sx-ranges", 3, sx_rows,
     "^I32 sx-range-count [^I32 ignored]\n"
     "              ^I32 sx-range-at [^I32 ignored ^I32 row ^I32 field]",
     "first, last, offset into the pool")
emit("sx-pool", None, [[x] for x in pool],
     "^I32 sx-pool-len [^I32 ignored]\n"
     "              ^I32 sx-pool-at [^I32 ignored ^I32 i]",
     "count, then that many script numbers, sorted")
emit("eaw-ranges", 2, [[a, b] for a, b, _ in eaw_rows],
     "^I32 eaw-range-count [^I32 ignored]\n"
     "              ^I32 eaw-range-at [^I32 ignored ^I32 row ^I32 field]",
     "first, last -- East_Asian_Width is W, F or H")
emit("sc-iso-tag", None, iso_tag_rows,
     "^I32 sc-iso-tag-len [^I32 ignored]\n"
     "              ^I32 sc-iso-tag-at [^I32 ignored ^I32 icu]",
     "ISO 15924 short name per ICU script number, indexed directly and not "
     "ranged -- a few hundred scripts, not 1114112 code points -- packed "
     "big-endian ASCII, case preserved")
