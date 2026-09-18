# Shaping

Characters to glyphs. This is P3.9a — **glyph ids only**; positions are P3.9b.

`bb shape` exits non-zero on any failure. **1,114,976 assertions**: the
default-ignorable table against the UCD for every one of the 1,114,112 code
points, and 860 cases shaped twice — once by nome and once by `hb-shape` —
whose glyph lists must be equal.

The font is `test/fonts/LiberationSansBold.ttf` (SIL OFL), committed with the
repository because TESTING.md requires a corpus to bundle its fonts. The
oracle is `hb-shape` 14.3.1.

## A shaper is three things in order

1. **The characters become glyphs**, which is `cmap` and is nearly trivial.
2. **The plan** decides which lookups run: a script, a language and a set of
   feature tags select an ordered list of lookup indices out of GSUB. That
   list is the entire policy.
3. **The lookups run** over the buffer in index order, each rewriting it.

Conflating (2) and (3) is the usual mistake. Which features are on by default
is a decision every shaper makes and no specification states;
`sh-default-features` is HarfBuzz's list for horizontal text, and a caller
that wants something else passes its own.

## Normalization is font-aware and is not NFC

HarfBuzz decomposes a character only when the font has **no** glyph for it,
and recomposes a pair only when the font **has** a glyph for the composite. So
`e` followed by U+0301 comes out as one `eacute` in a font that has it and as
two glyphs in a font that does not.

`nome.normalize` (P3.8d) is the substrate rather than the answer: UAX #15
supplies the mappings and the combining classes, and the font decides which of
them to use.

## The combining class a shaper sorts by is not Unicode's

This one costs an hour if you do not know it. HarfBuzz permutes the
fixed-position combining classes — the Hebrew block into the order the SBL
Hebrew manual gives, and the Arabic, Syriac, Telugu, Thai, Lao and Tibetan
blocks likewise — and sorts marks by **that**.

It matters more than a sort order usually does:

    שִׁ    U+05E9 SHIN, U+05C1 SHIN DOT, U+05B8 QAMATS

Canonical ordering puts the qamats (class 18) before the shin dot (class 24),
which separates the shin from its dot — and then the font's `ccmp` cannot see
them side by side, so the presentation form never forms and the text is shaped
with three glyphs instead of two. Under HarfBuzz's permutation the shin dot is
10 and the qamats is 21, the two stay adjacent, and the substitution happens.

The table is `_hb_modified_combining_class`, transcribed from HarfBuzz.

## A default-ignorable character is hidden, not drawn

A soft hyphen, a zero-width joiner, a variation selector and a bidi control
all have glyphs in some fonts. Liberation Sans has a real hyphen glyph for
U+00AD — and drawing it would put a hyphen in the middle of a word that did
not break there.

HarfBuzz replaces each with the font's **space** glyph rather than removing
it, so the glyph count still matches the characters and a caller mapping
glyphs back to text does not lose its place. Positioning gives it a zero
advance, which is P3.9b. A font with no space at all has nowhere to hide them
and they are deleted instead.

## What the font covers, and what it does not

One font covers more than it looks:

| table | lookup types this font uses |
| --- | --- |
| GSUB | 4 (ligature), 6 (chaining context, format 3) |
| GPOS | 1, 2, 4 (mark-to-base), 6 (mark-to-mark), 8 (chaining) |

P3.9a implements the GSUB half plus extension unwrapping. **The gate asserts
that every lookup the plans reach is one the shaper can actually run**: the
lookup flags' ignore bits and the mark attachment class need GDEF and are
P3.9b, so a plan that selected such a lookup is a failure rather than a
silent wrong answer. A limitation that is checked is a limitation; one that is
assumed is a bug waiting.

GSUB types 1, 2, 3, 5 and 8 and GPOS 3, 5 and 7 need a second font, and are
P3.9c.

## Twenty-four mutations, and what one font cannot reach

Each mutation is a single edit to `kin/shape.kin` or `kin/igtable.kin`, run
against the whole gate. Seventeen are caught. The seven that survive are worth
listing, because **every one of them names a thing this font cannot express**
— which is a sharper statement of the corpus's limits than any prose could be.

| # | mutation | why it survives |
| --- | --- | --- |
| M1 | the script falls back to `DFLT` before trying its own tag | the font has no `DFLT` script |
| M2 | a language system ignores the required feature | the font makes no feature required |
| M5 | a lookup named twice runs twice | no two enabled features share a lookup |
| M8 | composition does not ask whether the font has the composite | the font's Latin, Greek, Cyrillic and Hebrew coverage is **complete** — every composite Unicode can form, it has |
| M9 | glyph 0 counts as a glyph the font has | the same completeness, from the other side |
| M20 | an extension subtable is taken at face value | the font has no type 7 lookup |
| M23 | a ligature takes the cluster it starts at rather than the smallest | P3.9a compares glyph ids, not clusters |

M8 and M9 are the interesting pair. The font-aware half of normalization —
decompose only what the font lacks, compose only what it has — **cannot be
tested with a font that has everything**. Closing them needs a subset font
built for the purpose, which is P3.9c's, and until then the rule is written
from HarfBuzz's source rather than from a passing test.

Two survivors were closed by adding cases rather than excusing them:

* **Blocking.** `a` followed by COMBINING GRAVE BELOW and COMBINING DOT BELOW
  — two marks of the *same* combining class, so the second is blocked from
  composing with the base. An implementation that ignores blocking composes
  the dot below into U+1EA1 and loses a glyph. HarfBuzz keeps three.
* **Lookup order.** A Hebrew word with `+dlig` on, where the discretionary
  ligature is lookup 0 and `ccmp` is lookups 1 and 2: the features name them
  in the order `ccmp, dlig`, and running them that way lets `ccmp` eat a glyph
  the ligature needed. Lookups run in **index** order, which is the one thing
  about the plan the OpenType specification states outright.

## One hb-shape per group, not per case

`hb-shape` reads a text file a line at a time and prints one answer per line,
so the corpus is grouped by (script, language, features) and costs one fork
per group rather than one per case. That is what makes it affordable to sweep
whole Unicode blocks — ASCII, Latin-1, Latin Extended-A and -B, Greek,
Cyrillic, the Hebrew letters and points — instead of picking samples.
