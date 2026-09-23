#!/usr/bin/env python3
"""Turn Unicode's IdnaTestV2.txt into the rows `bb idna` scores.

    test/idna/extract.py test/idna/IdnaTestV2.txt > test/idna/idna.json

Only `toAsciiN` is extracted -- toASCII with Transitional_Processing=false,
which is what the URL Standard's `domain to ASCII` asks for. The transitional
column is a different answer to a different question and nome does not have
one.

THE BLANK COLUMNS INHERIT, which the file says and which is easy to read past:
a blank `toUnicode` means the source, a blank `toAsciiN` means the toUnicode
value, and a blank status means the status before it. A reader that treated
blank as empty would score thousands of rows against the empty string.

THE STATUS CODES ARE SPLIT THREE WAYS, and the file's own legend is what
splits them: some are ignorable because a flag nome sets to false governs
them, some are checks nome makes, and some are checks nome does not make yet.
The third list is named here rather than derived, so that implementing one
moves a number instead of quietly moving a definition.
"""
import json
import re
import sys

# Governed by a flag nome sets to FALSE, so the row is not an error for nome:
# VerifyDnsLength, CheckHyphens and UseSTD3ASCIIRules, per the file's legend.
BY_FLAG = {"A4_1", "A4_2", "V2", "V3", "U1"}

# Checks nome does not make. Each is a REFUSAL nome does not make, so a name
# that should be rejected is accepted -- which is the direction that matters
# and is why they are counted rather than hidden.
#
# BIDI, ContextJ AND THE LEADING COMBINING MARK USED TO BE HERE and are not
# any more: `nome.idna` makes all three. What is left is the pair about
# INPUT nome cannot represent -- an unpaired surrogate is not a code point,
# and a corpus row carrying one is a row about a string this engine's own
# type system will not hold.
DEFERRED = {"A3",   # a Punycode encoding error, from an unpaired surrogate
            "P4"}   # likewise, in the processing

ESCAPE = re.compile(r"\\u([0-9A-Fa-f]{4})|\\x\{([0-9A-Fa-f]{1,6})\}")


def unescape(s):
    return ESCAPE.sub(lambda m: chr(int(m.group(1) or m.group(2), 16)), s)


def codes(field):
    if not field.startswith("["):
        return None
    return set(re.findall(r"[A-Za-z0-9_]+", field))


def main():
    if len(sys.argv) != 2:
        sys.exit("usage: extract.py <IdnaTestV2.txt>")
    rows = []
    for line in open(sys.argv[1], encoding="utf-8"):
        line = line.split("#")[0].strip()
        if not line:
            continue
        f = [x.strip() for x in line.split(";")]
        if len(f) < 5:
            continue
        source = unescape(f[0])
        if source == '""':
            source = ""
        uni = unescape(f[1]) or source
        if uni == '""':
            uni = ""
        uni_status = codes(f[2]) or set()
        ascii_n = unescape(f[3]) or uni
        if ascii_n == '""':
            ascii_n = ""
        ascii_status = codes(f[4])
        if ascii_status is None:
            ascii_status = uni_status
        real = ascii_status - BY_FLAG
        rows.append({
            "source": [ord(c) for c in source],
            "want": [ord(c) for c in ascii_n],
            # The codes that survive nome's flags, and which of those are
            # checks nome has not written.
            "errors": sorted(real),
            "deferred": sorted(real & DEFERRED),
        })
    if len(rows) < 6000:
        sys.exit("idna: found %d rows, and the file has thousands" % len(rows))
    print(json.dumps({"note": "IdnaTestV2.txt, toAsciiN only -- see README.md",
                      "rows": rows}))


main()
