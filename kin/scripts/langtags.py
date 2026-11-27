#!/usr/bin/env python3
"""Regenerate kin/lttable.kin: BCP 47 language subtags to OpenType language
system tags.

    kin/scripts/langtags.py test > kin/lttable.kin

HTML's `lang` names a BCP 47 language; a font's GSUB and GPOS name OpenType
language systems (`MAR `, `NEP `, `URD `...). The mapping between them is
the OpenType language-system registry read against the IANA subtag
registry, with the overrides HarfBuzz has accumulated -- and HarfBuzz's
`gen-tag-table.py` is where that reading lives. Its OUTPUT, HarfBuzz
14.3.1's `src/hb-ot-tag-table.hh`, is vendored at test/shape/ and is the
source here (HarfBuzz's "Old MIT" licence, test/shape/HARFBUZZ-COPYING):

  * `ot_languages2`: a two-letter subtag's tags, in the order to try;
  * `ot_languages3`: a three-letter subtag's one tag;
  * `ot_languages3_multi` / `_values`: three-letter subtags with several;
  * `ot_languages3_blocked`: three-letter subtags that must NOT be taken
    as the upper-cased tag of the same letters (that rule covers every
    other three-letter subtag, and the shaper applies it).

Rows are (subtag, tag), the subtag packed like a tag with trailing spaces,
sorted by subtag with each subtag's tags in HarfBuzz's order; a blocked
subtag has one row with tag 0.

HarfBuzz's multi-subtag rules (`hb_ot_tags_from_complex_language`, generated
code in the same file: `zh-HK`, `-polyton`, `art-lojban`...) are read as data
too (D1363): the generated function is a fixed sequence of four condition
shapes, each followed by one or two tags, and the parser below refuses any
shape it does not know. `lt-cx-rows` keeps them in HarfBuzz's order:

  kind first a-from a-len b-from b-len tag1 tag2

  kind 0  a variant anywhere before the private-use part, `subtag_matches
          (p, limit, a)` -- the block guarded by a dash and seven characters;
  kind 1  the whole tag is `first` + a (`strcmp`);
  kind 2  `lang_matches (&lang_str[1], limit, a)`: first + a, then the end
          or a dash;
  kind 3  `strncmp (&lang_str[1], a)` and `subtag_matches (lang_str, limit,
          b)` (`zh-` ... `-hk`).

`a` and `b` index `lt-cx-chars`; tag2 is 0 for a single tag. The matcher is
`ut-language-key` (`kin/usedtext.kin`), which reads HarfBuzz's
`hb-ot-tag.cc` around this function as code.
"""
import os
import re
import sys

root = sys.argv[1]
path = os.path.join(root, "shape", "hb-ot-tag-table.hh")
text = open(path, encoding="utf-8").read()
if "gen-tag-table.py languagetags language-subtag-registry" not in text:
    raise SystemExit("langtags.py: %s is not HarfBuzz's generated tag table" % path)

TAG = r"HB_TAG\('(.)','(.)','(.)','(.)'\)"


def pack(chars):
    v = 0
    for c in chars:
        v = v * 256 + ord(c)
    return v


def block(name):
    m = re.search(r"static const \w+ %s\[\] = \{(.*?)\n\};" % name, text, re.S)
    if not m:
        raise SystemExit("langtags.py: no %s in the table" % name)
    return m.group(1)


rows = []
pairs2 = re.findall(r"\{%s,\s*%s\}" % (TAG, TAG), block("ot_languages2"))
for p in pairs2:
    rows.append((pack(p[:4]), pack(p[4:])))
pairs3 = re.findall(r"\{%s,\s*%s\}" % (TAG, TAG), block("ot_languages3"))
for p in pairs3:
    rows.append((pack(p[:4]), pack(p[4:])))
values = [pack(t) for t in re.findall(TAG, block("ot_languages3_multi_values"))]
multi = re.findall(r"\{%s,\s*(\d+),\s*(\d+)\}" % TAG, block("ot_languages3_multi"))
for m in multi:
    key, off, n = pack(m[:4]), int(m[4]), int(m[5])
    if off + n > len(values):
        raise SystemExit("langtags.py: a multi range runs past its values")
    for v in values[off:off + n]:
        rows.append((key, v))
blocked = [pack(t) for t in re.findall(TAG, block("ot_languages3_blocked"))]
for k in blocked:
    rows.append((k, 0))

# ---- hb_ot_tags_from_complex_language, read as data.
cm = re.search(r"hb_ot_tags_from_complex_language \(const char.*?\n\{\n(.*?)\n\}\n", text, re.S)
if not cm:
    raise SystemExit("langtags.py: no hb_ot_tags_from_complex_language")
cbody = re.sub(r"/\*.*?\*/", "", cm.group(1), flags=re.S)
if cbody.count("\nout:\n") != 1:
    raise SystemExit("langtags.py: the complex rules have no single `out:`")
cpre, csw = cbody.split("\nout:\n")
chead = """  if (limit - lang_str >= 7)
  {
    const char *p = strchr (lang_str, '-');
    if (!p || p >= limit || limit - p < 5) goto out;"""
if not cpre.startswith(chead):
    raise SystemExit("langtags.py: the variant block's guard changed")
cpre = cpre[len(chead):]


def cx_tags(b):
    b = b.strip()
    one = re.fullmatch(r"tags\[0\] = %s;\s*\*count = 1;" % TAG, b)
    if one:
        return [pack(one.groups())]
    many = re.fullmatch(r"unsigned int i;\s*hb_tag_t possible_tags\[\] = \{(.*?)\};\s*"
                        r"for \(i = 0; i < (\d) && i < \*count; i\+\+\)\s*"
                        r"tags\[i\] = possible_tags\[i\];\s*\*count = i;", b, re.S)
    if many:
        ts = [pack(t) for t in re.findall(TAG, many.group(1))]
        if len(ts) != int(many.group(2)):
            raise SystemExit("langtags.py: a tag list's count disagrees")
        return ts
    raise SystemExit("langtags.py: unknown complex-rule body %r" % b)


crules = []


def cx_parse(seg, first):
    pos = 0
    while True:
        m = re.match(r"\s*if \((.*?)\)\s*\{(.*?)return true;\s*\}", seg[pos:], re.S)
        if not m:
            return seg[pos:]
        cond = " ".join(m.group(1).split())
        ts = cx_tags(m.group(2))
        pos += m.end()
        shapes = [(0, r'subtag_matches \(p, limit, "([^"]*)", (\d+)\)'),
                  (1, r'0 == strcmp \(&lang_str\[1\], "([^"]*)"\)'),
                  (2, r'lang_matches \(&lang_str\[1\], limit, "([^"]*)", (\d+)\)'),
                  (3, r'0 == strncmp \(&lang_str\[1\], "([^"]*)", (\d+)\) && '
                      r'subtag_matches \(lang_str, limit, "([^"]*)", (\d+)\)')]
        for kind, rx in shapes:
            if (kind == 0) != (first is None):
                continue
            c = re.fullmatch(rx, cond)
            if not c:
                continue
            g = c.groups()
            a, b = g[0], (g[2] if kind == 3 else "")
            if kind in (0, 2, 3) and len(a) != int(g[1]):
                raise SystemExit("langtags.py: a length disagrees in %r" % cond)
            if kind == 3 and len(b) != int(g[3]):
                raise SystemExit("langtags.py: a length disagrees in %r" % cond)
            if len(ts) > 2:
                raise SystemExit("langtags.py: a rule has more than two tags")
            if "-" not in a + b:
                raise SystemExit("langtags.py: %r needs no dash (the matcher's fast path)" % cond)
            crules.append((kind, ord(first) if first else 0, a, b, ts))
            break
        else:
            raise SystemExit("langtags.py: unknown complex-rule condition %r" % cond)


if cx_parse(cpre, None).strip() != "}":
    raise SystemExit("langtags.py: the variant block has more than its rules")
csw = csw.strip()
if not (csw.startswith("switch (lang_str[0])\n  {") and csw.endswith("}\n  return false;")):
    raise SystemExit("langtags.py: the complex switch changed shape")
csw = csw[len("switch (lang_str[0])\n  {"):-len("}\n  return false;")]
ccases = re.findall(r"case '(.)':(.*?)break;", csw, re.S)
if re.sub(r"case '(.)':(.*?)break;", "", csw, flags=re.S).strip():
    raise SystemExit("langtags.py: the complex switch has more than cases")
for first, seg in ccases:
    if cx_parse(seg, first).strip():
        raise SystemExit("langtags.py: case %r has more than its rules" % first)
cchars = []
crows = []
for kind, first, a, b, ts in crules:
    af = len(cchars)
    cchars.extend(ord(ch) for ch in a)
    bf = len(cchars)
    cchars.extend(ord(ch) for ch in b)
    crows.append((kind, first, af, len(a), bf, len(b), ts[0], ts[1] if len(ts) > 1 else 0))
if len(crows) < 140:
    raise SystemExit("langtags.py: only %d complex rules" % len(crows))

# Stable by subtag: each subtag's rows keep HarfBuzz's order.
keys = {}
for k, _ in rows:
    keys.setdefault(k, len(keys))
rows.sort(key=lambda r: r[0])
singles = {}
for k, v in rows:
    singles.setdefault(k, []).append(v)
for k in blocked:
    if len(singles[k]) != 1:
        raise SystemExit("langtags.py: blocked subtag %08x also has tags" % k)


def name(v):
    return "".join(chr((v >> s) & 255) for s in (24, 16, 8, 0)).rstrip()


# Spot checks the registry itself states.
for sub, want in [("mr", ["MAR"]), ("ne", ["NEP"]), ("ur", ["URD"]),
                  ("hi", ["HIN"]), ("bn", ["BEN"]), ("sa", ["SAN"]),
                  ("ta", ["TAM"]), ("si", ["SNH"]), ("jv", ["JAV"])]:
    got = [name(v) for v in singles.get(pack(sub.ljust(4)), [])]
    if got[:len(want)] != want:
        raise SystemExit("langtags.py: %s maps to %r, not %r" % (sub, got, want))

print(";; GENERATED by kin/scripts/langtags.py -- do not edit.")
print(";;")
print(";; BCP 47 language subtags to OpenType language-system tags, from")
print(";; HarfBuzz 14.3.1's generated `hb-ot-tag-table.hh`: %d two-letter rows," % len(pairs2))
print(";; %d three-letter, %d from %d multi-tag subtags, %d blocked (tag 0)." %
      (len(pairs3), sum(int(m[5]) for m in multi), len(multi), len(blocked)))
print(";; Subtag, tag -- sorted by subtag, its tags in the order to try.")
print("(ns nome.lttable")
print("  (:require [nome.lang :refer [I32]]")
print("            [kin.lang :refer [defdata defn return let set while if")
print("                              comment do and or + - < > <= >= == != quot]]))")
print()
print("(defdata ^:pub lt-rows")
print("  :emitter kin.lang/flat-array")
print("  :stride 2")
print("  :data [", end="")
for i, (k, v) in enumerate(rows):
    print(("\n         " if i else "") + "%d %d" % (k, v), end="")
print("]")
print("  :accessors {^I32 lt-row-count [^I32 ignored]")
print("              ^I32 lt-row-at [^I32 ignored ^I32 row ^I32 field]})")
print("""
;; HarfBuzz's multi-subtag rules, in its order (the header above): kind,
;; first letter, a from/len, b from/len into `lt-cx-chars`, one or two tags.
;; %d rules: %d variants, %d whole tags, %d prefixes, %d prefix+subtag.""" %
      (len(crows), *[sum(1 for r in crows if r[0] == k) for k in range(4)]))
print("(defdata ^:pub lt-cx-rows")
print("  :emitter kin.lang/flat-array")
print("  :stride 8")
print("  :data [", end="")
for i, r in enumerate(crows):
    print(("\n         " if i else "") + " ".join(str(x) for x in r), end="")
print("]")
print("  :accessors {^I32 lt-cx-count [^I32 ignored]")
print("              ^I32 lt-cx-at [^I32 ignored ^I32 row ^I32 field]})")
print()
print("(defdata ^:pub lt-cx-chars")
print("  :emitter kin.lang/flat-array")
print("  :stride 1")
print("  :data [", end="")
for i in range(0, len(cchars), 20):
    print(("\n         " if i else "") + " ".join(str(x) for x in cchars[i:i + 20]), end="")
print("]")
print("  :accessors {^I32 lt-cx-char-count [^I32 ignored]")
print("              ^I32 lt-cx-char-at [^I32 ignored ^I32 row ^I32 field]})")
print("""
(defn ^:pub ^I32 lt-first [^I32 key]
  (comment "The first row for a packed subtag, or -1.")
  (let [^:mut ^I32 lo 0
        ^:mut ^I32 hi (- (lt-row-count 0) 1)
        ^:mut ^I32 found -1]
    (while (<= lo hi)
      (let [^I32 mid (+ lo (quot (- hi lo) 2))
            ^I32 k (lt-row-at 0 mid 0)]
        (if (< k key)
          (set lo (+ mid 1))
          (do (if (== k key) (set found mid))
              (set hi (- mid 1))))))
    (return found)))

(defn ^:pub ^I32 lt-key-at [^I32 row]
  (if (or (< row 0) (>= row (lt-row-count 0))) (return 0))
  (return (lt-row-at 0 row 0)))

(defn ^:pub ^I32 lt-tag-at [^I32 row]
  (return (lt-row-at 0 row 1)))""")
