# Hyphenation

Liang's algorithm over the American English patterns. P3.12.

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

| file | sha256 |
| --- | --- |
| `hyph_en_US.dic` | `486fb6840b1049d5d252ef784be11cd4dc2be0bf296568b74b41e4f4e17cba7d` |

Redistributable: the file carries a BSD-style notice permitting unlimited
copying, redistribution and modification.

## The oracle is `pyphen`, run rather than transcribed

`pyphen` is an independent implementation of the same algorithm, and the gate
runs it over the **same dictionary** at gate time. So what is compared is the
reading of eleven thousand patterns, not a list of answers recorded on the day
this was written — the argument the shaping gate makes about `hb-shape` and
the metrics gate about `hb-info`.

359 words, and two invariants ride along because an oracle says what and not
why: a break is never closer to either end than the limits allow, whatever the
patterns say, and capitalising the word changes nothing.

## The limits are not the algorithm's

`hyphenate-limit-chars` says how many letters must stay on each side of a
break. The dictionary states two and three in a header, and CSS makes it a
property — German wants different numbers — so they are parameters and the
module has no opinion. `pyphen` ignores the header too, and the gate asks it
for the same two and three nome is asked for.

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
