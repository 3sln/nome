# Grapheme cluster boundaries

A **grapheme cluster** is what a reader calls a character, and almost nothing
in a text engine wants a code point instead: a cursor moves by clusters,
`text-transform` capitalises by clusters, a shaper may not break one apart, and
`text-overflow: ellipsis` truncates at one.

UAX #29 defines them with thirteen rules over a per-code-point class.
`nome.graphemes` is those rules; `kin/gbtable.kin` is that class.

`bb graphemes` exits non-zero on any failure. 3972 checks, of which 853 are
Unicode's own conformance cases.

## The corpus is Unicode's own

`GraphemeBreakTest.txt` ships with the Character Database and is the file every
implementation is checked against. A corpus of cases chosen by whoever wrote
the implementation would be the implementation restated; this one was written
by the people who wrote the rules, and it contains the cases they knew were
hard.

Unicode **18.0.0**, fetched 2026-09-18:

| file | sha256 |
| --- | --- |
| `DerivedCoreProperties.txt` | `09c928886a178fcafd93c29e4bd59073a058e5a100b716d425cb563ab50f68c9` |
| `GraphemeBreakProperty.txt` | `0839dcb79e4ac639ecd538b1abf7c9d22e3f9dd265b7e182d33627aa4d75b45a` |
| `GraphemeBreakTest.txt` | `b0cf047ee94485bbdc846de2b902f5f8a815f6b674f9d04223cddadd91c9df31` |
| `emoji-data.txt` | `80d00f8e616a0ef27fd6b8de3b758c06383b5d917e2977709578e68baf733bf1` |

Each line is a string of code points with ÷ (break) or × (no break) between
them, and a break before the first and after the last — so every line is a
full expected boundary set, not one assertion. The gate runs every boundary on
every line, **plus** the cluster count each line implies, which is a different
question: it walks with `gr-next` rather than asking pairwise, so a walk that
skipped or repeated a cluster fails there while every boundary answer is right.

**The case count prints every run.** A conformance file that shrank because the
parse stopped matching would otherwise look like a pass, so the gate also fails
outright below 800 cases.

## What the conformance file caught

Twenty failures on the first run, all the same shape: a bare
`Linker × Consonant` with no preceding consonant.

GB9c was stated as

    Consonant [Extend Linker]* Linker [Extend Linker]* × Consonant

through Unicode 15.1, and that is the form written here from memory. Its
current form is

    InCB=Linker InCB=Extend* × InCB=Consonant

with **no leading consonant at all**. Every case with a consonant before the
linker passes under either reading, which is why only twenty lines separated
them — and all twenty involve code points Unicode 18 added to InCB.

That is the whole argument for vendoring the corpus rather than writing one:
the cases that separate a remembered rule from the current one are exactly the
cases nobody thinks to invent.

## What a mutation pass says

Fifteen mutations, all caught, none survived — after the two gaps below were
closed:

| mutation | checks lost of 3972 |
| --- | --- |
| a ZWJ counts as an Extend, as before Unicode 11 | 3 |
| GB3 runs after GB4, so a CR breaks before its LF | 4 |
| the class table's first range is dropped | 853 |
| GB9c needs a leading consonant, as through Unicode 15.1 | 140 |
| GB6 lets L break before V | 78 |
| GB9a does not join a SpacingMark | 39 |
| GB11 does not need the pictograph before the ZWJ | 26 |
| GB11's left half allows anything, not just Extends | 6 |
| the Regional_Indicator run counts forwards | 7 |
| GB12/GB13 join every Regional_Indicator pair | 2 |
| GB1 does not break at the start of text | 2 |
| GB9b lets a Prepend break after itself | 2 |
| GB10 — the binary search misses the last range | 2 |
| GB4 after GB5 | *equivalent, replaced* |
| GB3 lets CR break before LF | 4 |

**Dropping the table's first range costs 853 checks** — every line — because
class 0 is `Other` and shifting every range by one makes almost every code
point wrong. **Reverting GB9c to its Unicode 15.1 form costs 140**, which is
the same twenty lines the first run failed plus the cluster counts they imply.

The two smallest are the two gaps, now closed: the double-ZWJ case and the
table's last range, each worth **2** or **3** checks and each invisible to all
853 conformance lines.

## What a conformance corpus does not cover

853 lines written by the people who wrote the rules, and a mutation pass still
found two gaps. Both are the same hazard, and it is specific to using someone
else's corpus: **it tests the rules, and it was not written to test your
table or your search.**

### Two ZWJs

`ExtPict Extend* ZWJ × ExtPict` needs exactly one ZWJ. Two do not match — the
second is the one before the boundary, and the first is neither an Extend nor
a pictograph — so GB999 breaks.

The string `200D 200D` **does not occur anywhere in GraphemeBreakTest.txt**.
So a `gc-is-extend` that counted ZWJ as an Extend, which is how UAX #29 read
before Unicode 11, passes all 853 lines. The case that separates them is
written here.

### The last range

The table's last range is `U+E01F0..U+E0FFF`, unassigned tag characters. The
conformance file's highest code point is nowhere near it, so a binary search
with `hi = count − 2` — never examining its last range — also passes all 853
lines.

Both ends of the table are now checked explicitly, and so is the range below
the last one, because a search that was off by one in the other direction
would otherwise answer the same.

## The class is a combination, not a property

Three properties feed the rules — `Grapheme_Cluster_Break`,
`Extended_Pictographic` (GB11) and `InCB` (GB9c) — and they co-occur in only
twenty ways. So one class per observed combination is one integer per range
instead of three tables, and `nome.graphemes` projects a class back onto
whichever property a rule asks for.

**The combinations are listed and not derived**, and the generator refuses to
run on one it does not know. That is how Unicode 18's three Zanabazar Square
`InCB=Linker` letters with `GCB=Other` were found: the rule that an
`InCB=Linker` is always `GCB=Extend` held through Unicode 15 and does not hold
now. Folding them onto Extend would have changed how they break under every
rule except GB9c — silently, and in a way no property check would notice.

## Two rules need more than the adjacent pair

Which is why `gr-break-between` takes a whole string rather than two code
points:

- **GB12/GB13** — an odd number of Regional_Indicators before the boundary
  joins, an even number breaks. A flag is two RIs, so three RIs is two
  clusters.
- **GB9c** — the linker may be any number of `InCB=Extend` back from the
  boundary.

A pairwise table cannot express either, which is why UAX #29 stopped being one
in Unicode 15.1.

## The rules are ordered and the first match wins

Each `if` in `gr-break-between` is one rule, in UAX #29's order, and the last
is GB999 — break everywhere else. **Reordering them is not a refactor, it is a
different algorithm**, and the conformance file is what says so.

GB1 and GB2 are the two that look like edge cases and are not: a boundary
outside the string is a break, which is what makes a walk that starts at −1 and
ends at n−1 produce exactly the clusters.

## The table is ranges

1641 ranges over 1.1 million code points, binary-searched, and `Other` is class 0
— so every code point with no entry needs none. A code point past the end of
Unicode, or a negative one, finds no range and is therefore `Other`, which the
gate checks because it is the answer the search gives rather than one anybody
wrote.

## What it does not cover

- **Legacy grapheme clusters.** UAX #29 defines both legacy and *extended*
  clusters; extended is what everything wants and what the conformance file
  tests. The legacy definition has no caller.
- **Word and sentence boundaries** (UAX #29's other two), which have their own
  properties and their own conformance files. Word boundaries are P3.6b —
  justification and `word-break` need them.
- **Tailoring.** UAX #29's clusters are the default; locale tailorings exist
  and CSS does not ask for them.
- **UTF-16 or UTF-8 indices.** `nome.graphemes` walks an arena of code points,
  because that is what the rules are written over. Whoever decodes the bytes
  owns the mapping back.
