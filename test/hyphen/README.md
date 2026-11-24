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

The engine packages carry these notices.
[English](../../release/hyphenation/Hyphenation-English.txt),
[MIT](../../release/hyphenation/Hyphenation-MIT.txt),
[Portuguese](../../release/hyphenation/Hyphenation-Portuguese.txt).

## The oracle reads the original dictionaries

The gate uses `pyphen` for the American English rows when available. The
other rows and the English fallback use a Python reference that overlays all
matching patterns directly and handles TeX exceptions as whole words.
The engine searches the generated sorted table by substring. The gate also
checks that the left and right limits hold and that capitalising the initial
letter preserves the breaks.

## The limits are not the algorithm's

The table keeps each dictionary's typesetting minima. English and Portuguese
use two letters before the break and three after it. The other dictionaries
use two on either side. The gate passes these minima to the engine and oracle.
CSS `hyphenate-limit-chars` remains open.

## Ten mutations, one survivor, and what it was worth

Nine turn the gate red: the priority rule, the odd/even rule, both of the
boundary dots, the chopped-zero offset, both limits, the case folding and the
binary search's ordering.

The tenth removes the caller's guard against asking for a substring longer
than the word that is left. It survived — and the answer was to make it
survive **on purpose**: the bound now belongs to the read rather than to the
caller, so `hy-compare` cannot run off the end whatever it is asked, and the
guard in `hy-points` is an optimisation rather than a safety. A reader that
cannot be misused is worth more than a caller that remembers not to.
