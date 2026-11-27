#!/usr/bin/env python3
"""The inputs of test/shape/langtags.txt (D1363), one BCP 47 tag a line;
test/shape/langtags-oracle.c turns them into HarfBuzz's answers.

    python3 test/shape/langtags-inputs.py | ./langtags-oracle > test/shape/langtags.txt

Every subtag the vendored table names (alone, with a region, a script and a
private-use part), every multi-subtag rule's strings in the places they
match and the places they must not (case, `_`, a following letter, past
the limit, inside the private part), `-hbot`/`-hbsc` in each spelling, and
seeded random tags built from the same pieces. Deterministic: same file
in, same lines out.
"""
import os
import random
import re

here = os.path.dirname(os.path.abspath(__file__))
text = open(os.path.join(here, "hb-ot-tag-table.hh"), encoding="utf-8").read()

subtags = sorted(set(m.rstrip() for m in
                     ("".join(t) for t in re.findall(r"\{HB_TAG\('(.)','(.)','(.)','(.)'\)", text))))
strings = sorted(set(re.findall(r'"([a-z0-9-]+)"', text)))
firsts = sorted(set(re.findall(r"case '(.)':", text)))

out = []


def add(s):
    if s and "\t" not in s and "\n" not in s:
        out.append(s)


for s in subtags:
    add(s)
    add(s + "-us")
    add(s.upper() + "_Latn")
    add(s + "-x-foo")
for first in firsts:
    for s in strings:
        add(first + s)
        add(first + s + "-x-q")
        add((first + s).upper())
        add((first + s).replace("-", "_"))
        add(first + s + "a")
        add(first + s + "-1")
        add("x-" + first + s)
for s in strings:
    if s.startswith("-"):
        for lang in ["und", "el", "hy", "oc", "zh", "syr", "ab"]:
            add(lang + s)
            add(lang + "-latn" + s)
            add(lang + s + "x")
            add(lang + "-x" + s)
            add(lang + "-u-nu" + s)
            add(lang + s + s)
            # a first occurrence followed by a letter, the second not:
            # `subtag_matches` searches on past the first
            add(lang + s + "x" + s)
            add(lang + "-latn" + s + "1" + s)
for first in firsts:
    for s in strings:
        if not s.startswith("-"):
            for t in strings:
                if t.startswith("-") and len(t) <= 4:
                    add(first + s + t[1:] + "q" + t)
for t in ["x-hbotmar", "en-x-hbotmar", "en-x-hbotMARX", "en-x-hbotma", "en-x-hbot",
          "en-x-hbot-4d415220", "en-x-hbot-4D415220", "en-x-hbot-4d4152", "en-x-hbot-6d617220",
          "en-x-hbot-00000000", "en-x-hbot-ff000000", "en-x-hbot-ff00", "en-x-hbot-4d41522",
          "en-x-hbot-4d415220ab", "en-x-hbot-7b000000", "en-x-hbot-44464c54", "en-x-hbot-64666c74",
          "zh-hkx-hk", "zh-hk1-hk", "zh-latn-hkx-hk", "el-polytonx-polyton",
          "en-x-hbotdflt", "en-x-hbotDFLT", "en-x-hbsclatn", "en-x-hbsclatn-hbotmar",
          "en-x-hbotmar-hbsclatn", "en-x-foo-hbotmar", "en-x-hbotm-ar", "en-x-hbot1234",
          "x-hbot", "x-foo", "x", "x-", "-", "--", "a", "ab-", "-ab", "en--us", "en-a-bc",
          "zh-yue", "zh-yue-hk", "yue-hk", "zh-min-nan-x-a", "zh-min", "zh-hant-hk-x-a",
          "en us", "ené", "mr ", "zh-HK", "el-polyton", "art-lojban", "i-navajo",
          "zh-TW", "zh-MO", "zh-Hans-HK", "und-fonipa", "sgn-be-fr", "zh-x-hk", "zh-u-hk",
          "abcdefg", "ab-cdefghij", "en-x-hbotmaé", "ar-syrc", "ab-cd-ef-gh-ij-kl"]:
    add(t)

rng = random.Random(1363)
pieces = (subtags[:400:7] + [s.strip("-") for s in strings] +
          ["x", "u", "a", "hk", "mo", "tw", "hant", "hans", "latn", "hbotmar", "hbsclatn",
           "polyton", "1", "12", "123", "1234", "_", "A", "Q"])
for _ in range(6000):
    k = rng.randint(1, 5)
    tag = "-".join(rng.choice(pieces) for _ in range(k))
    if rng.random() < 0.2:
        tag = tag.upper()
    if rng.random() < 0.1:
        tag = tag.replace("-", "_")
    add(tag)

seen = set()
for s in out:
    if s not in seen:
        seen.add(s)
        print(s)
