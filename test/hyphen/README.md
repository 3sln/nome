# Hyphenation

Liang's algorithm over the American English and hyph-utf8 patterns. P3.12.

`bb hyphen` exits non-zero on any failure. **Not optional for print**: a narrow
column without hyphenation has rivers of white down the middle of it and lines
that stop half way. The reason a browser can leave it off by default is that a
screen is wide and a page is not (ALGORITHMS.md §2.2).

## The algorithm is one sentence and a dictionary

Wrap the word in dots, find every pattern that is a substring of it, and at
each position between two letters take the **highest** priority any matching
pattern put there. An odd winner is a place the word may break; an even one is
a place it may not.

That is the whole of it. The intelligence is in the eleven thousand patterns,
which Liang's thesis computed from a dictionary and which have been corrected
by hand ever since — `hyph_en_US.dic` is the OpenOffice conversion of the
plain-TeX patterns plus the TUGboat hyphenation exception log.

The OpenOffice file carries a BSD-style notice permitting unlimited copying,
redistribution and modification. The unmodified TeX files under `tex/` are
from [hyph-utf8 at 5684c0f](https://github.com/hyphenation/tex-hyphen/tree/5684c0f51c0b81133db2efbe60a408b4155a3ff5/hyph-utf8/tex/generic/hyph-utf8/patterns/tex).
The `tables` gate checks the files against [SHA256SUMS](SHA256SUMS) before
reproducing the generated Kin table.

| Language | Snapshot stated by upstream | Licence used |
| --- | --- | --- |
| Danish | 2011-01-11 | MIT |
| Dutch | 1.1, November 1996 | MIT |
| French | 2.13, 2016-05-12 | MIT |
| German, reformed spelling | 2024-02-28 | MIT |
| Italian | 4.9, 2014-04-22 | MIT |
| Portuguese | 1.4, 2024-07-13 | BSD-3-Clause |
| Spanish | 5.0, 2019-09-24 | MIT/X11 |
| Swedish | 1994-03-03 | LPPL 1.2 or later |
| Hungarian | huhyphn v20110815, patch 2025-12-13 | MPL 1.1 (of MPL/GPL/LGPL) |
| Turkish | 2011-08-10 | LPPL 1.0 or later |

Swedish is hyph-utf8's `hyph-sv.tex`, unmodified, under the LaTeX Project
Public License: nome ships a table generated from it, never a modified copy
of the file, and the notice carries the LPPL 1.3c text; Turkish, hyph-utf8's
`hyph-tr.tex` (LPPL 1.0 or later), is taken the same way. Hungarian is
LibreOffice's `hyph_hu_HU.dic` (under `libreoffice/`, from
[dictionaries at 0f7ce30](https://github.com/LibreOffice/dictionaries/tree/0f7ce308ab88755131a3811ce493b00932f2c89c/hu_HU)),
the one pinned dictionary with libhyphen's non-standard patterns, taken under
the MPL 1.1 of its three licences; the notice states where its source is.
GPL-only dictionaries are not used.

The engine packages carry these notices.
[English](../../release/hyphenation/Hyphenation-English.txt),
[MIT](../../release/hyphenation/Hyphenation-MIT.txt),
[Portuguese](../../release/hyphenation/Hyphenation-Portuguese.txt),
[Swedish](../../release/hyphenation/Hyphenation-Swedish.txt),
[Hungarian](../../release/hyphenation/Hyphenation-Hungarian.txt),
[Turkish](../../release/hyphenation/Hyphenation-Turkish.txt).

## Turkish case folding

Turkish has two letters i: dotted `i`/`İ` and dotless `ı`/`I`. Unicode's
default lower case maps `I` to `i` and `İ` to `i` plus U+0307, two
characters no pattern has, so a Turkish word folds as SpecialCasing.txt's
`tr` rows say (`I` to `ı`, `İ` to `i`) before the patterns see it
(`hy-turkic`, D1363). A decomposed `İ` (`I` U+0307) is composed first. The
text is the paragraph's after `text-transform`, which already upper-cases
`i` to `İ` in `tr` and `az`. hyph-utf8 has no Azerbaijani or Crimean Tatar
patterns; `az` and `crh` text is not hyphenated. Turkish is the eleventh
dictionary, after Hungarian, so the optional Wasm pack's earlier addresses
stand.

## Non-standard patterns

libhyphen's `pat1tern/change,start,cut` (its `README.nonstandard`) changes
letters at a break: Hungarian `as5szon2y/sz=,2,1` breaks `asszony` as
`asz-szony`. Where such a pattern wins an odd point inside its change region,
the letters `start .. start + cut - 1` (1-based, a leading dot not counted)
become `change`, whose `=` is the break. Every pinned non-standard point
reduces, once unchanged letters cancel, to letters ADDED BEFORE THE HYPHEN
with the text after the break untouched, and that is the one shape the table
holds: the line fitter charges the added letters with the hyphen and the
painter prints them in the case of the letter before the break (`ASZ-SZONY`).
A strictly higher plain value at the point clears the change; an equal one
does not. The generator counts and refuses any other shape: one Hungarian
line (`gic5csetek/cs=,3,1 ,1,9`) has no odd point in its region and stays a
plain pattern. Changes that remove letters (pre-1996 German `ck` to `k-k`) or
rewrite the text after the break (Dutch `omaatje` to `oma-tje`) have no
pinned dictionary and are not read.

The 11,703 Hungarian patterns over the presentation-form ligatures
U+FB00-U+FB06 (`ﬁl5lye`) are left out: they copy the plain-letter patterns
for text a word processor ligated, and HTML text carries the letters.

## Canonical normalization

The patterns are NFC. A word with a combining mark (U+0300 and up) is
matched after UAX #15 canonical composition: each run from a starter to the
next is composed alone, and a break before a composed character lands on the
start of its run in the source. Where the runs composed alone differ from
the whole word's NFC (Hangul jamo, starters that compose backward) the word
is matched as written. `re&#x301;apparition` hyphenates as `réapparition`.

## The oracle reads the original dictionaries

The gate uses `pyphen` for the American English rows when available. The
other rows and the English fallback use a Python reference that overlays all
matching patterns directly and handles TeX exceptions as whole words.
The engine walks the generated trie (below). The gate also
checks that the left and right limits hold and that capitalising the initial
letter preserves the breaks.

## The limits are not the algorithm's

The table keeps each dictionary's typesetting minima. English and Portuguese
use two letters before the break and three after it. The other dictionaries,
Swedish and Hungarian included, use two on either side. The gate passes these minima to the engine and oracle.
CSS `hyphenate-limit-chars` remains open.

## The table is a trie

Each dictionary is a trie of its patterns' letters, written by
`kin/scripts/hyphen.py` as six-bit units (`0` to `o`) in one string literal
and walked where it lies: nothing is decoded first. From each letter of the
dotted word the walk meets every pattern that starts there, shortest first,
and applies its value entry, which patterns share (Hungarian's 94,116
patterns have 2,025 distinct entries). As arrays of numbers the ten
dictionaries were 8.6 MB of Kin and 33 MB of Java; as units the Kin table is
0.79 MB and each generated language under 0.9 MB. The generator reads every
pattern back through a copy of the reader's walk before it writes the table.
Since B15 (D1370) only English is a generated table (`kin/hyphtable.kin`);
the other ten are the BUNDLED registry, `kin/hyphdefaults.kin`, the bytes
registering their sources packs to (`bb hyphen` checks it), which default
native builds link, slim builds leave out, and WebAssembly fetches as
`patterns.bin`; the same sources are the `hyphenation-LANG` resource packs.

Seven mutations of the reader turn a gate red: a varint's scale, the
sibling skip, the tie rule for non-standard points, applying only a leaf's
entry, the alphabet search, the radix of a fixed number, and the Wasm pack
read one unit early. The tie rule survived at first -- no gate word met it --
and `visszacsempésszük`, whose last break is an equal value from a
non-standard pattern, was added for it.

## Ten mutations, one survivor, and what it was worth (the sorted table)

Nine turn the gate red: the priority rule, the odd/even rule, both of the
boundary dots, the chopped-zero offset, both limits, the case folding and the
binary search's ordering.

The tenth removes the caller's guard against asking for a substring longer
than the word that is left. It survived — and the answer was to make it
survive **on purpose**: the bound now belongs to the read rather than to the
caller, so `hy-compare` cannot run off the end whatever it is asked, and the
guard in `hy-points` is an optimisation rather than a safety. A reader that
cannot be misused is worth more than a caller that remembers not to.
