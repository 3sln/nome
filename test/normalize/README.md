# Normalization

UAX #15. Four normal forms out of two algorithms: **NFD** is
decompose-then-order, **NFC** is NFD then compose, and **NFKD** and **NFKC**
are the same two with the compatibility mappings folded in as well.

`bb normalize` exits non-zero on any failure. **2,613,407 assertions**: the three
generated tables compared row for row against a second parse of the UCD, every
line of Unicode's own `NormalizationTest.txt` — 20,171 of them, each asserting
twenty equalities — and the Part 1 rule over the other 1,094,910 code points.

Unicode 18.0.0, fetched 2026-09-18:

| file | sha256 |
| --- | --- |
| `UnicodeData.txt` | `0736451de439ae7baf1425136617da495e09ee5afbe6e394374db7009ea08950` |
| `DerivedNormalizationProps.txt` | `98ac7f67d985fe781e317f6182e885e94cabb0c314769e6dd73e48b226931ccd` |
| `NormalizationTest.txt` | `25a50d816764b04abfb4a646d3eb2b2a803284c3873d9a06757b94fe4513dde3` |
| `SpecialCasing.txt` | `8538dea57c184f1ef3783885ea79677b10f6efa06423717157e63712f14d1ad2` |

## Why nome has a normalizer at all

It was not on the roadmap. It arrived because **shaping parity is
normalization parity**: HarfBuzz normalizes the buffer before it applies a
single lookup, so

    $ hb-shape LiberationSansBold.ttf $'é'
    [eacute=0+1139]

— `e` followed by COMBINING ACUTE comes out as the one glyph a shaper that
did not normalize would never reach. P3.9 could not have matched HarfBuzz on
any text with a combining mark in it, and that is most text.

Two other consumers were already waiting: CSS says an identifier and a
`font-family` name match after normalization, and a text search over the
document tree has to compare strings the reader considers equal.

## The order of the two steps is not negotiable

Composing before ordering gives a different answer, and the case that shows it
is in Unicode's own file: `q` followed by DOT ABOVE (class 230) and DOT BELOW
(class 220). The two marks are not in canonical order; the dot below has to
move in front of the dot above before anything can compose with the `q`. An
implementation that composes first sees the wrong neighbour and stops.

## The exclusions are not a detail

A canonical decomposition of length two is usually reversible, and a thousand
or so are not. U+0958 DEVANAGARI LETTER QA decomposes to U+0915 U+093C and
must **not** compose back — if it did, normalizing twice would not be
normalizing, which is the one property the whole design exists for.

`Full_Composition_Exclusion` is the derived property that says which, and it
folds in the singleton and non-starter cases too, so the generator needs no
other list. The primary composites table is the canonical mappings of length
two, run backwards, minus those.

## The leading non-starter is the case implementations get wrong

A buffer that begins with a combining mark has no starter to compose with. The
reference algorithm handles it by setting the "last class" to a value no real
combining class can reach, rather than to the mark's own class — so the first
real starter that arrives cannot be composed onto a mark that preceded it.
Setting it to the mark's own class instead passes a great many cases and fails
the ones that matter.

## Blocking is what the combining classes are for

A character composes with the last starter unless something **blocks** it.
`lastClass < thisClass` means nothing in between occupies the same position on
the glyph, so the two can join; **equal classes block**, because two marks at
the same position are ordered by the text rather than by the table. A run of
starters with no marks between them has `lastClass == 0` and always composes
if it can.

## Hangul is arithmetic

11,172 syllables, in neither table. Composition and decomposition are the
formulas in UAX #15, which are shorter than the rows would be — and the one
place to go wrong is the trailing jamo: an LV syllable has none, and emitting
`TBase` for it produces a character that is not in the text.

## Decomposition is a fixpoint, not a recursion

A mapping may name a character that itself decomposes, and kin has no stack to
recurse on. Each pass expands every character once and the loop stops when a
pass changes nothing. The deepest chain in Unicode is four; the cap is
sixteen, and it is there to turn a cyclic table into a wrong answer rather
than a hang.

## Nineteen mutations, one survivor, and what the corpus does not cover

Two mutations survived that should not have: **a bogus row at the head of the
combining-class table, and another at the head of the primary-composites
table**. Part 1's rule covers the *decompositions* — a code point with a
mapping it should not have normalizes to something else — but a combining
class is invisible in a one-character string, and a composite needs a pair to
be reached. It is `bb bidi`'s lesson again (D286) in a third shape.

So the generated arrays are now compared **row for row** against a second
parse of the same UCD files, in Go rather than Python, and the lookups are
checked as well as the arrays.

The survivor is an equivalent mutant, and the reason is worth keeping:
composition sets a leading combining mark's class to a value no real class can
reach, and setting it to the mark's own class instead **changes no answer**. A
decomposition whose first character is a non-starter is always a composition
exclusion, so no row of the primary-composites table has one, so
`composite(mark, x)` is always −1 and the guard is never reached.

That is an invariant rather than an excuse, so the gate checks it: for every
canonical decomposition of length two that is *not* excluded, the first
character's combining class must be zero. The line stays in the code because
UAX #15 states it and the invariant is Unicode's to change.

## What the Part 1 rule buys

> Any code point not listed in Part 1 has the property that it is unchanged
> under all four normalization forms.

That is an assertion about **1,094,910 code points**, and it is the only thing
in the file that says the table has no rows it should not have. The gate runs
it. It is the same hole `bb bidi` found the hard way (D286), closed here by
the corpus itself rather than by a second parse.

## And SpecialCasing, for `text-transform` (D890)

css-text-3 §2.1 says `uppercase` and `lowercase` use Unicode's FULL case
mappings, which is `UnicodeData.txt`'s simple ones overridden by
`SpecialCasing.txt` -- where `ß` uppercases to `SS` and `ŉ` to `ʼN`. The
unconditional mappings are generated into `kin/casetable.kin` by
`kin/scripts/casetable.py`; the sixteen CONDITIONAL ones (Final_Sigma, and the
Lithuanian, Turkish and Azeri rules) want a context and a language and are a
leaf.
