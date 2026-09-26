#!/usr/bin/env python3
"""Regenerate kin/csdefs.kin from css-counter-styles-3's own §6.

    kin/scripts/predefined.py test/counters/css-counter-styles-3.html \
        > kin/csdefs.kin

THE STYLES ARE THE SPECIFICATION'S, not a list typed here. §6 gives all
forty-four simple predefined counter styles as complete `@counter-style`
rules, so this reads the rules rather than a summary of them.

AND THE SPECIFICATION WRITES EVERY SYMBOL TWICE. The `symbols` descriptor
carries CSS escapes -- `"\\3B1" "\\3B2" "\\3B3"` -- and a comment beside it
carries the characters themselves -- `/* α β γ */`. The two are independent
encodings of one answer, written by different hands at different times, so
this script ASSERTS THEY AGREE and refuses to emit if they do not. That is
D244's rule (a generated table's corpus comes through a second program)
satisfied inside the source: the second program is the comment.

Thirty-one styles carry a `symbols` list, six carry `additive-symbols`, and
the remaining seven have neither because they extend another style or are
`fixed` over a list given elsewhere. Twelve override the suffix, seven narrow
the range, one pads, and five extend.
"""
import re, sys, html, unicodedata

SYSTEMS = {"cyclic": 0, "fixed": 1, "symbolic": 2, "alphabetic": 3,
           "numeric": 4, "additive": 5}


def unescape_css(text):
    """A CSS string or ident with backslash escapes, as a list of code points."""
    out, i = [], 0
    while i < len(text):
        c = text[i]
        if c != "\\":
            out.append(ord(c))
            i += 1
            continue
        j = i + 1
        hexa = ""
        while j < len(text) and len(hexa) < 6 and text[j] in "0123456789abcdefABCDEF":
            hexa += text[j]
            j += 1
        if not hexa:
            out.append(ord(text[j]))
            i = j + 1
            continue
        if j < len(text) and text[j] == " ":
            j += 1
        out.append(int(hexa, 16))
        i = j
    return out


def strings_in(value):
    """The quoted strings, or bare idents, of a descriptor value."""
    out = []
    for m in re.finditer(r'"([^"]*)"|\'([^\']*)\'|(\\[0-9A-Fa-f]{1,6}\s?|[^\s,;]+)',
                         value):
        # A QUOTED STRING IS NOT STRIPPED. `korean-hangul-formal`'s negative
        # sign is "\B9C8\C774\B108\C2A4  " -- two spaces, the first
        # ending the escape and the second a literal part of the symbol, and
        # the specification flags it in a comment because it is so easy to
        # lose. Stripping the content of a quoted string loses it silently.
        quoted = m.group(1) is not None or m.group(2) is not None
        s = m.group(1) if m.group(1) is not None else (
            m.group(2) if m.group(2) is not None else m.group(3))
        if s is None:
            continue
        if not quoted:
            s = s.strip()
            if s == "":
                continue
        out.append(unescape_css(s))
    return out


def main(path):
    raw = open(path, encoding="utf-8", errors="replace").read()
    text = html.unescape(re.sub(r"<[^>]+>", "", raw))
    # THE HEADING APPEARS THREE TIMES -- twice in tables of contents and
    # once over the section itself -- so the section is found by its
    # CONTENT: it starts at the first rule and ends where §7 begins.
    # §6's forty-four AND §7.1's five, which are `@counter-style` rules
    # like any other -- `complex` in §7's title means `not in §6's list`,
    # and the Japanese and Korean longhand styles are plain `additive` ones.
    # What is genuinely algorithmic there -- the Chinese styles and
    # `ethiopic-numeric` -- has no rule to read and is not here.
    start = text.index("@counter-style decimal {")
    # §7.1 ends where the Chinese styles begin, and those have no rule.
    end = text.index("Simplified Chinese", start)
    section = text[start:end]

    blocks = re.findall(r"@counter-style\s+([a-z0-9-]+)\s*\{(.*?)\n\s*\}",
                        section, re.S)
    if len(blocks) != 49:
        sys.exit("expected 49 predefined styles, found %d" % len(blocks))

    names = [n for n, _ in blocks]

    # AND WHICH OF THEM AN AUTHOR MAY NOT REDEFINE, which is one sentence of
    # §3: `The keywords decimal, disc, square, circle, disclosure-open, and
    # disclosure-closed are valid <counter-style-name>s, but are invalid when
    # used here.` -- `here` being the name of an `@counter-style` rule. Read
    # rather than typed, for D229's reason, and checked against the list of
    # styles: a reserved name that is not a predefined style would mean the
    # sentence had moved to be about something else.
    m = re.search(r"The keywords ([a-z0-9, \-]+?) are valid "
                  r"<counter-style-name>\s?s?, but are invalid when used here",
                  re.sub(r"\s+", " ", text))
    if m is None:
        sys.exit("predefined: §3 no longer names the reserved counter styles")
    reserved = [w for w in re.split(r"[,\s]+", m.group(1)) if w and w != "and"]
    # NEITHER OF THE NEXT TWO CHECKS CAN BE MADE RED BY TODAY'S SPEC, which
    # is what they are for: the sentence names six names and all six are
    # predefined styles, so deleting either check leaves the table identical.
    # They are refusals about a revision that has not happened -- a seventh
    # reserved name would be silently unreserved, and a reserved name that
    # was not a predefined style would mean the sentence had become about
    # something else and the flag was being written on the wrong rows.
    if len(reserved) != 6:
        sys.exit("predefined: expected 6 reserved names, found %d: %s"
                 % (len(reserved), " ".join(reserved)))
    if not set(reserved) <= set(names):
        sys.exit("predefined: a reserved name is not a predefined style: "
                 + " ".join(sorted(set(reserved) - set(names))))
    styles = []
    points, rows = [], []
    checked = 0

    def add_symbol(cps, weight):
        rows.append((len(points), len(cps), weight))
        points.extend(cps)
        return len(rows) - 1

    for name, body in blocks:
        comments = re.findall(r"/\*(.*?)\*/", body, re.S)
        clean = re.sub(r"/\*.*?\*/", "", body, flags=re.S)
        decl = {}
        for m in re.finditer(r"([a-z-]+)\s*:\s*([^;]*);", clean):
            decl[m.group(1)] = m.group(2).strip()

        st = {"name": name, "fixed_first": 1, "pad_width": 0,
              "pad_symbol": -1, "suffix": -1, "extends": -1,
              "neg_before": -1, "neg_after": -1, "fallback": -1,
              "range": None, "first": len(rows), "count": 0}

        system = decl["system"]
        head = system.split()[0]
        if head == "extends":
            st["system"] = -1
            st["extends"] = system.split()[1]
        else:
            st["system"] = SYSTEMS[head]
            if head == "fixed" and len(system.split()) > 1:
                st["fixed_first"] = int(system.split()[1])

        syms = []
        if "symbols" in decl:
            syms = strings_in(decl["symbols"])
            for cps in syms:
                add_symbol(cps, 0)
        elif "additive-symbols" in decl:
            for m in re.finditer(r"(-?\d+)\s+((?:\\[0-9A-Fa-f]{1,6}\s?)+|\"[^\"]*\"|'[^']*'|[^\s,;]+)",
                                 decl["additive-symbols"]):
                weight = int(m.group(1))
                # ONE SYMBOL, WHICH MAY BE SEVERAL CODE POINTS. Hebrew's
                # thousands are a letter and a geresh -- `\\5D9\\5F3` is
                # one symbol and not two -- so the escapes of a tuple are
                # unescaped together rather than split apart first.
                literal = m.group(2).strip()
                if literal[:1] in "\"'" and literal[-1:] == literal[:1]:
                    literal = literal[1:-1]
                cps = unescape_css(literal)
                syms.append(cps)
                add_symbol(cps, weight)
        st["count"] = len(rows) - st["first"]

        # THE COMMENT IS THE SECOND OPINION. Where the rule carries one
        # listing the characters, it must spell the same symbols the escapes
        # do -- otherwise one of the two is wrong and neither can be trusted.
        for c in comments:
            # THE WEIGHTS ARE ASCII AND THE SYMBOLS MAY NOT BE. `\d` in
            # Python matches ٠ and ١ as readily as 0 and 1, so filtering the
            # additive weights out with it silently ate the Arabic-Indic,
            # Devanagari, Thai and Tibetan digit listings -- seventeen rules
            # whose cross-check was quietly doing nothing.
            listed = [w for w in c.replace(",", " ").split()
                      if not re.fullmatch(r"-?[0-9]+", w)]
            if not syms:
                break
            if len(listed) != len(syms):
                sys.exit("%s: %d symbols and a comment listing %d things: %r"
                         % (name, len(syms), len(listed), c.strip()))
            for want, got in zip(syms, listed):
                if "".join(chr(p) for p in want) != got:
                    sys.exit("%s: the escapes spell %r and the comment %r"
                             % (name, "".join(chr(p) for p in want), got))
            checked += 1
            break

        if "negative" in decl:
            # `<symbol> <symbol>?` -- a sign before the representation and
            # optionally another after it, which is how a parenthesised
            # negative would be written.
            got = strings_in(decl["negative"])
            st["neg_before"] = add_symbol(got[0], 0)
            if len(got) > 1:
                st["neg_after"] = add_symbol(got[1], 0)
        if "fallback" in decl:
            st["fallback"] = decl["fallback"].strip()
        if "suffix" in decl:
            got = strings_in(decl["suffix"])
            st["suffix"] = add_symbol(got[0] if got else [], 0)
        if "pad" in decl:
            m = re.match(r"(\d+)\s+(.*)", decl["pad"])
            st["pad_width"] = int(m.group(1))
            st["pad_symbol"] = add_symbol(strings_in(m.group(2))[0], 0)
        if "range" in decl and decl["range"] != "auto":
            pieces = []
            for part in decl["range"].split(","):
                lo, hi = part.split()
                pieces.append((0 if lo == "infinite" else int(lo),
                               1 if lo == "infinite" else 0,
                               0 if hi == "infinite" else int(hi),
                               1 if hi == "infinite" else 0))
            st["range"] = pieces
        styles.append(st)

    for st in styles:
        if isinstance(st["fallback"], str):
            if st["fallback"] not in names:
                sys.exit("%s falls back to %s, which is not here"
                         % (st["name"], st["fallback"]))
            st["fallback"] = names.index(st["fallback"])
        if st["extends"] != -1:
            if st["extends"] not in names:
                sys.exit("%s extends %s, which is not here"
                         % (st["name"], st["extends"]))
            st["extends"] = names.index(st["extends"])

    name_points, name_rows = [], []
    for st in styles:
        name_rows.append((len(name_points), len(st["name"])))
        name_points.extend(ord(c) for c in st["name"])

    ranges = []
    for st in styles:
        st["range_first"] = len(ranges)
        for piece in (st["range"] or []):
            ranges.append(piece)
        st["range_count"] = len(ranges) - st["range_first"]

    w = sys.stdout.write
    w(";; GENERATED by kin/scripts/predefined.py -- do not edit.\n;;\n")
    w(";; css-counter-styles-3 §6's forty-four simple predefined counter\n")
    w(";; styles, read from the specification's own `@counter-style` rules.\n;;\n")
    w(";; EVERY SYMBOL IS WRITTEN TWICE IN THE SOURCE -- once as CSS escapes\n")
    w(";; and once as a comment listing the characters -- and the generator\n")
    w(";; refuses to emit unless the two agree. %d of the rules carry such a\n"
      % checked)
    w(";; comment, so that many are checked against a second encoding written\n")
    w(";; by a different hand; the rest have symbols too plain to gloss.\n;;\n")
    w(";; §7.1's five longhand East Asian styles are here too: `complex` in\n")
    w(";; §7's title means `not in §6's list`, and the Japanese and Korean\n")
    w(";; ones are plain `additive` rules. What is genuinely algorithmic\n")
    w(";; there -- the Chinese styles and `ethiopic-numeric` -- has no rule\n")
    w(";; to read and is not here.\n;;\n")
    w(";; %d styles, %d symbols over %d code points, %d ranges.\n"
      % (len(styles), len(rows), len(points), len(ranges)))
    w("(ns nome.csdefs\n  (:require [nome.lang :refer [I32]]\n")
    w("            [kin.lang :refer [defdata]]))\n\n")

    def emit(varname, comment, stride, data, per_line):
        w(";; %s\n(defdata ^:pub %s\n  :emitter kin.lang/flat-array\n"
          % (comment, varname))
        w("  :stride %d\n  :data [" % stride)
        flat = []
        for row in data:
            flat.extend(row if isinstance(row, (list, tuple)) else [row])
        for i in range(0, len(flat), per_line):
            if i:
                w("\n         ")
            w(" ".join(str(x) for x in flat[i:i + per_line]))
        w("]\n  :accessors {^I32 %s-count [^I32 ignored]\n" % varname)
        w("              ^I32 %s-at [^I32 ignored ^I32 row ^I32 field]})\n\n"
          % varname)

    # §7.1.3's four Chinese styles are an ALGORITHM over a character table
    # rather than an additive list, so the table comes out on its own: ten
    # digits, three digit markers and a negative sign, for each of the four.
    cjk_section = text[text.index("Simplified Chinese informal numbering"):]
    cjk_section = cjk_section[:cjk_section.index("For reference, here are")]
    labels = ["Digit %d" % d for d in range(10)] + [
        "Tens Digit Marker", "Hundreds Digit Marker",
        "Thousands Digit Marker", "Negative Sign"]
    cjk = []
    for label in labels:
        at = cjk_section.index(label + " \n")
        rest = cjk_section[at + len(label):]
        found = re.findall(r"U\+([0-9A-F]{4,6})", rest[:400])
        if len(found) < 4:
            sys.exit("the Chinese table has %d columns for %r"
                     % (len(found), label))
        row = [int(h, 16) for h in found[:4]]
        # THE CHARACTER IS GIVEN TWICE HERE TOO -- once literally and once
        # as U+XXXX -- so the two are held against each other.
        literal = re.findall(r"(\S)\s*U\+([0-9A-F]{4,6})", rest[:400])[:4]
        for (ch, hexa) in literal:
            if ord(ch) != int(hexa, 16):
                sys.exit("the Chinese table spells %r and says U+%s"
                         % (ch, hexa))
        cjk.append(row)

    # §7.2's Ethiopic numerals: nine units, nine tens and the two group
    # separators, read the same way -- the character and its U+XXXX held
    # against each other.
    # The heading is in the tables of contents as well, so the section is
    # the occurrence with the codepoint table under it.
    eth, section = None, None
    for m in re.finditer("Ethiopic Numeric Counter Style", text):
        window = text[m.start():m.start() + 6000]
        if "U+1372" in window:
            section = window
            # THE TABLE AND NOT THE PROSE AROUND IT. The worked examples
            # below put a whole Ethiopic string in front of a run of
            # codepoints, which would read as a character and its own code.
            eth = window[:window.index("For each group with an odd index")]
            break
    if eth is None:
        sys.exit("7.2's table is not where it was")
    # The prose says `return "፩" (U+1369)`, so a bare `(` sits before a
    # codepoint too -- the literal check is for characters in the Ethiopic
    # block and the rest are read for their codepoints only.
    pairs = re.findall(r"(\S)\s*U\+([0-9A-F]{4,6})", eth)
    for (ch, hexa) in pairs:
        if 0x1200 <= ord(ch) <= 0x137F and ord(ch) != int(hexa, 16):
            sys.exit("the Ethiopic table spells %r and says U+%s"
                     % (ch, hexa))
    codes = [int(h, 16) for (_, h) in pairs]
    tens = [c for c in codes if 0x1372 <= c <= 0x137A]
    units = [c for c in codes if 0x1369 <= c <= 0x1371]
    if len(set(tens)) != 9 or len(set(units)) != 9:
        sys.exit("the Ethiopic table has %d tens and %d units"
                 % (len(set(tens)), len(set(units))))
    # The two group separators are named in steps 6 and 7 rather than in
    # the table, so they come from the section and are checked the same way.
    seps = {}
    for (ch, hexa) in re.findall(r"(\S)\s*U\+(137[BC])", section):
        if not (0x1200 <= ord(ch) <= 0x137F):
            continue
        if ord(ch) != int(hexa, 16):
            sys.exit("the Ethiopic separator spells %r and says U+%s"
                     % (ch, hexa))
        seps[int(hexa, 16)] = True
    if 0x137B not in seps or 0x137C not in seps:
        sys.exit("the Ethiopic separators are missing")
    ethiopic = [sorted(set(units)), sorted(set(tens)),
                [0x137B, 0x137C] + [0] * 7]
    emit("cd-ethiopic",
         "units 1-9, then tens 10-90, then the group separators "
         "(hundred, ten-thousand) and seven unused", 9, ethiopic, 9)

    emit("cd-cjk",
         "simp-informal, simp-formal, trad-informal, trad-formal: "
         "digits 0-9, then the tens, hundreds and thousands markers "
         "and the negative sign", 4, cjk, 4)

    emit("cd-points", "every symbol's code points, end to end", 1,
         points, 16)
    emit("cd-rows", "offset into cd-points, how many, and the additive weight",
         3, rows, 12)
    emit("cd-name-points", "every style's name, end to end", 1, name_points, 20)
    emit("cd-name-rows", "offset into cd-name-points, and how many", 2,
         name_rows, 14)
    emit("cd-ranges", "low, low-is-infinite, high, high-is-infinite", 4,
         ranges, 12)
    emit("cd-styles",
         "system, first symbol row, how many, fixed-first, pad width, "
         "pad symbol row, suffix row, extends, first range, how many, "
         "negative before, negative after, fallback, reserved", 14,
         [(st["system"], st["first"], st["count"], st["fixed_first"],
           st["pad_width"], st["pad_symbol"], st["suffix"], st["extends"],
           st["range_first"], st["range_count"], st["neg_before"],
           st["neg_after"], st["fallback"],
           1 if st["name"] in reserved else 0) for st in styles], 14)


if __name__ == "__main__":
    main(sys.argv[1])
