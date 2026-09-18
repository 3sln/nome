#!/usr/bin/env python3
"""Build JoinOrderArabic.ttf: NotoSansArabicSubset with its GSUB lookups
PERMUTED so that index order contradicts feature order.

A plan is (stage, lookup, mask) and the stage is a barrier: `rlig` runs after
the seven joining features because HarfBuzz pauses between them. In every real
font the lookups are laid out in feature order too, so sorting the plan by
lookup index alone gives the same answer and nothing can tell the two apart.

This font moves the `rlig` lookups IN FRONT of the joining ones and remaps
every reference to them. HarfBuzz's answer does not change -- it goes by
stages -- so the corpus keeps its expectations, and a shaper that ordered its
plan by lookup index now runs `rlig` over letters that have not taken their
joined forms yet.
"""
import sys
from fontTools.ttLib import TTFont

SRC = "test/fonts/NotoSansArabicSubset.ttf"
DST = sys.argv[1] if len(sys.argv) > 1 else "test/fonts/JoinOrderArabic.ttf"

f = TTFont(SRC)
g = f["GSUB"].table
lookups = g.LookupList.Lookup
n = len(lookups)

JOIN = {"init", "medi", "fina", "isol", "fin2", "fin3", "med2"}
join_idx, rlig_idx = set(), set()
for fr in g.FeatureList.FeatureRecord:
    if fr.FeatureTag in JOIN:
        join_idx.update(fr.Feature.LookupListIndex)
    elif fr.FeatureTag == "rlig":
        rlig_idx.update(fr.Feature.LookupListIndex)
# a lookup both features name would be in two stages at once; leave it put
rlig_idx -= join_idx
if not join_idx or not rlig_idx:
    print("no joining or no rlig lookups to permute", file=sys.stderr)
    sys.exit(1)
first_join = min(join_idx)
if min(rlig_idx) < first_join:
    print("rlig already precedes the joining lookups", file=sys.stderr)
    sys.exit(1)

# the new order: everything before the first joining lookup, then the rlig
# ones, then everything else in its old relative order
moved = sorted(rlig_idx)
order = [i for i in range(first_join) if i not in rlig_idx]
order += moved
order += [i for i in range(first_join, n) if i not in rlig_idx]
assert sorted(order) == list(range(n))
new_of = {old: new for new, old in enumerate(order)}

g.LookupList.Lookup = [lookups[i] for i in order]

for fr in g.FeatureList.FeatureRecord:
    fr.Feature.LookupListIndex = [new_of[i] for i in fr.Feature.LookupListIndex]

# context and chaining subtables name lookups by index too
def remap(st):
    for attr in ("SubstLookupRecord",):
        for rules in (getattr(st, attr, None) or []):
            rules.LookupListIndex = new_of[rules.LookupListIndex]
    for attr in ("SubRuleSet", "ChainSubRuleSet"):
        for rs in (getattr(st, attr, None) or []):
            for r in (getattr(rs, "SubRule", None)
                      or getattr(rs, "ChainSubRule", None) or []):
                for rec in (r.SubstLookupRecord or []):
                    rec.LookupListIndex = new_of[rec.LookupListIndex]
    for attr in ("SubClassSet", "ChainSubClassSet"):
        for cs in (getattr(st, attr, None) or []):
            if cs is None:
                continue
            for r in (getattr(cs, "SubClassRule", None)
                      or getattr(cs, "ChainSubClassRule", None) or []):
                for rec in (r.SubstLookupRecord or []):
                    rec.LookupListIndex = new_of[rec.LookupListIndex]

for lk in g.LookupList.Lookup:
    for st in lk.SubTable:
        if st.__class__.__name__ == "ExtensionSubst":
            st = st.ExtSubTable
        remap(st)

for rec in f["name"].names:
    if rec.nameID in (1, 4):
        rec.string = "Join Order Arabic"
    elif rec.nameID == 6:
        rec.string = "JoinOrderArabic"
f.save(DST)
print("%s: %d lookups, %s moved in front of %s"
      % (DST, n, sorted(moved), sorted(join_idx)))
