#!/usr/bin/env python3
"""Make the legacy (old-specification) Indic fixtures (D1363).

    python3 -m venv venv && venv/bin/pip install fonttools==4.55.3
    venv/bin/python -I test/fonts/legacy-indic.py test/fonts test/shape/runs.txt

No OFL face this repository can pin ships ONLY the pre-2005 Indic tags
(`deva`, `beng`, `gujr`, `guru`, `orya`, `taml`, `telu`, `knda`, `mlym`), and
HarfBuzz shapes a face with its old-specification rules exactly when the
script it finds is one of those (`is_old_spec`: the chosen tag does not end
in `2`). So each fixture is a pinned Noto face, subset with fontTools to the
characters of its script's `bb shape` cases, whose GSUB and GPOS name the
old tag where the face named the `*2` one (a record already under the old
tag is dropped, the records re-sorted). The lookups are the face's own, so
`hb-shape` and nome must agree on what the old rules do with them: halant
movement after the base, `blwf` before it, reph and pre-base matra
placement, and the Malayalam and Tamil quirks.

Writes `Noto<Script>Legacy.ttf` beside the sources. Deterministic: same
inputs, same bytes (the subsetter's timestamps are pinned below).
"""
import re
import sys
from pathlib import Path

from fontTools import subset
from fontTools.ttLib import TTFont

fonts, runs = Path(sys.argv[1]), Path(sys.argv[2])

# source face, ISO script in runs.txt, *2 tag, old tag, fixture name
FIXTURES = [
    ("NotoSansDevanagari-Regular.ttf", "Deva", "dev2", "deva", "NotoSansDevanagariLegacy.ttf"),
    ("NotoSansBengali-Regular.ttf", "Beng", "bng2", "beng", "NotoSansBengaliLegacy.ttf"),
    ("NotoSansGujaratiSubset.ttf", "Gujr", "gjr2", "gujr", "NotoSansGujaratiLegacy.ttf"),
    ("NotoSansGurmukhiSubset.ttf", "Guru", "gur2", "guru", "NotoSansGurmukhiLegacy.ttf"),
    ("NotoSansOriyaSubset.ttf", "Orya", "ory2", "orya", "NotoSansOriyaLegacy.ttf"),
    ("NotoSansTamil-Regular.ttf", "Taml", "tml2", "taml", "NotoSansTamilLegacy.ttf"),
    ("NotoSansTeluguSubset.ttf", "Telu", "tel2", "telu", "NotoSansTeluguLegacy.ttf"),
    ("NotoSansKannadaSubset.ttf", "Knda", "knd2", "knda", "NotoSansKannadaLegacy.ttf"),
    ("NotoSansMalayalamSubset.ttf", "Mlym", "mlm2", "mlym", "NotoSansMalayalamLegacy.ttf"),
]

# The characters each source face's cases use.
chars = {}
font = None
for line in runs.read_text(encoding="utf-8").splitlines():
    if line.startswith("@font "):
        font = line.split()[1]
        continue
    fields = line.split()
    if len(fields) >= 4 and not line.startswith("#"):
        chars.setdefault((font, fields[0]), set()).update(
            int(h, 16) for h in fields[3:] if re.fullmatch(r"[0-9A-Fa-f]{4,6}", h))

for source, iso, new_tag, old_tag, name in FIXTURES:
    text = chars.get((source, iso))
    if not text:
        raise SystemExit("legacy-indic.py: no %s cases on %s" % (iso, source))
    text |= {0x25CC, 0x200C, 0x200D, 0x20}
    face = TTFont(fonts / source, recalcTimestamp=False)
    options = subset.Options()
    options.layout_features = ["*"]
    options.name_IDs = ["*"]
    options.notdef_outline = True
    options.recalc_timestamp = False
    sub = subset.Subsetter(options)
    sub.populate(unicodes=sorted(text))
    sub.subset(face)
    renamed = 0
    for table in ("GSUB", "GPOS"):
        if table not in face:
            continue
        records = face[table].table.ScriptList.ScriptRecord
        if any(r.ScriptTag == new_tag for r in records):
            records[:] = [r for r in records if r.ScriptTag != old_tag]
        for r in records:
            if r.ScriptTag == new_tag:
                r.ScriptTag = old_tag
                renamed += 1
        records.sort(key=lambda r: r.ScriptTag)
        face[table].table.ScriptList.ScriptCount = len(records)
    if renamed == 0:
        raise SystemExit("legacy-indic.py: %s names no %s" % (source, new_tag))
    face.save(fonts / name, reorderTables=True)
    print(name, len(text), "characters,", renamed, "tables renamed")
