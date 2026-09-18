# Shaping

Characters to glyphs, glyphs to positions, and both back to the text they
came from. P3.9a, P3.9b and the cluster half of P3.9c.

`bb shape` exits non-zero on any failure. **1,115,094 assertions**: both
columns of the shaper's property table against the UCD for every one of the
1,114,112 code points, and 949 cases shaped twice — once by nome and once by
`hb-shape` — whose **glyphs, clusters, advances and offsets** must all be
equal, five numbers a glyph.

Three fonts, all committed with the repository because TESTING.md requires a
corpus to bundle its fonts, and the corpus switches between them with an
`@font` line:

| font | what it is for |
| --- | --- |
| `LiberationSansBold.ttf` | real text — ligatures, kerning, mark attachment, Hebrew |
| `SubsetLatin.ttf` | a repertoire with **holes**, so the rules that ask the font what it has can fail |
| `LookupsLatin.ttf` | the lookup **types** no Latin font uses |

The oracle is `hb-shape` 14.3.1.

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

| table | lookup types |
| --- | --- |
| GSUB | 1 single, 2 multiple, 3 alternate, 4 ligature, 5 context, 6 chaining, 7 extension, 8 reverse chaining |
| GPOS | 1 single, 2 pair, 3 cursive, 4 mark-to-base, 5 mark-to-ligature, 6 mark-to-mark, 7 context, 8 chaining, 9 extension |

**Every type, and every subtable format the corpus fonts contain.** Two
assertions keep that honest rather than hopeful: every lookup the plans reach
is one whose *flags* the shaper can obey — the mark filtering set is the one
left — and every *subtable format* in every corpus font is one the shaper
implements. The second matters more than it sounds: a chaining lookup runs
other lookups the plan never names, and an unimplemented format would be a
silent wrong answer rather than a failure.

The class-based context formats (GSUB 5.1, 5.2, 6.2 and GPOS 7.1, 7.2, 8.2)
are not implemented, and no corpus font has one. The assertion is what will
say so when one arrives.

## A font built for the lookup types nobody's Latin font uses

Single, multiple, alternate, plain contextual and reverse-chaining
substitution; cursive attachment, mark-to-ligature and plain contextual
positioning. Every real font that has them is either proprietary or Arabic —
proprietary ones cannot be committed, and Arabic ones need a complex shaper
before `hb-shape` and nome would agree about anything at all.

So `LookupsLatin.ttf` is **built**, out of Liberation's outlines and a feature
file, with every lookup under a feature the default shaper turns on. The
glyphs are nonsense — `q` becomes `Q`, `w` becomes two `v`s — because the
point is the table format and not the typography.

Two of its rules exist to reach halves of the algorithm nothing else does:

* its ligature lookup **ignores marks**, so `f ´ i` still ligates and the
  accent becomes component 1 of the ligature — the only way to reach the half
  of mark-to-ligature positioning that uses a component index at all;
* plain context, GSUB 5 and GPOS 7, is what chaining context replaced, and
  **no feature file can ask for it** — feaLib compiles every contextual rule
  as chaining — so those two subtables are written by hand in the builder.

One thing the font taught: a language system lists feature *indices* and a
shaper takes the **first** whose tag matches, so a second `ccmp` feature
appended to the list is never reached. The hand-built lookups had to go under
tags the font did not already use.

## A cluster says where a glyph came from, and two rules decide it

A cluster is an index into the text. HarfBuzz's default level merges each mark
into the cluster of the character before it, so a letter and its accent report
**one** position whether or not they compose — which is what a caller mapping
a glyph back to what the reader typed depends on.

**Every combining mark continues a cluster, including the ignorable ones.** A
variation selector and the combining grapheme joiner are both `Mn` and both
`Default_Ignorable`, and both belong to the character they follow; being
hidden is about what is *drawn*.

**And the zero-width joiner continues one too, alone among the format
characters.** It is `Cf`, like the zero-width space and the soft hyphen and
the bidi controls, and unlike all of them it joins what it sits between — an
emoji sequence is one cluster. U+200B, U+200C, U+00AD, U+2060, U+180E and
U+FEFF all stand alone; U+200D does not. That list was derived by asking
`hb-shape`, one character at a time.

**Merging a range grows it.** If the glyph after the range already shares the
cluster of the last glyph *in* it, it is part of the same thing and comes
along: a Hebrew ligature of two letters with a point on the second would
otherwise leave the point pointing at a letter that is no longer there.
HarfBuzz has a backward half as well, bounded by the buffer's read cursor —
which for every caller here *is* the start of the range, so it cannot run, and
a mutation that deleted it changed no answer. It is absent rather than
unreachable.

## Three rules about positions that are not in the font

**A mark has no advance, whatever `hmtx` says.** Liberation gives one Hebrew
point 682 units of width, and a shaper that believed it would push the rest of
the word along. HarfBuzz zeroes the advance of every glyph GDEF calls a mark —
and leaves the offset alone, which is the variant the default shaper uses.

**A mark's offset is measured from its base, and the sum is done at the end.**
A mark lookup records the anchor difference and *which glyph* the mark is
attached to; the offsets are added up afterwards, in ascending order, so a
mark on a mark on a base inherits both. The pen has moved in between, so the
advances between them come off the total.

**And "in between" depends on the direction.** Going forwards the pen is past
the base by everything from the base up to the glyph before the mark; going
backwards it is short by everything from the glyph after the base up to the
mark itself. Getting this wrong puts a Hebrew point a whole letter to the
left, which is how it was found.

## Fifty-eight mutations, and what no font here can reach

Each mutation is a single edit to `kin/shape.kin` or `kin/igtable.kin`, run
against the whole gate. Fifty-one of fifty-eight are caught. The seven that
survive are worth listing, because **every one of them names a thing this font or this corpus
cannot express** — which is a sharper statement of the limits than prose.

| # | mutation | why it survives |
| --- | --- | --- |
| M1 | the script falls back to `DFLT` before trying its own tag | the font has no `DFLT` script |
| M2 | a language system ignores the required feature | the font makes no feature required |
| M5 | a lookup named twice runs twice | no two enabled features share a lookup |
| M17 | a chaining substitution consumes nothing when it matches | the nested lookup has already done the work; re-examining the position changes nothing here |
| M20 | an extension subtable is taken at face value | the font has no type 7 lookup |
| M29 | the mark attachment class filter is ignored | the lookups' own coverages already exclude the other class |
| M37 | a class pair table is indexed by the wrong stride | the font kerns by glyph pairs, never by classes |

Two more used to be on that list and are not: the font-aware half of
normalization — decompose only what the font lacks, compose only what it has —
**cannot be tested with a font that has everything**, and Liberation has
everything. `SubsetLatin.ttf` keeps ASCII, a handful of marks and exactly one
precomposed letter, so `e + U+0301` composes, `a + U+0300` does not, `U+00E0`
decomposes and `U+05D0` is glyph 0. Four rules, four different answers, where
the parent font gives one.

Five survivors were closed by adding cases rather than excusing them, and each
one is a case nobody would have thought to write. Two more were closed by
building a font that could express them at all:

* **Blocking.** `a` followed by COMBINING GRAVE BELOW and COMBINING DOT BELOW
  — two marks of the *same* combining class, so the second is blocked from
  composing with the base. An implementation that ignores blocking composes
  the dot below into U+1EA1 and loses a glyph.
* **Lookup order.** A Hebrew word with `+dlig` on, where the discretionary
  ligature is lookup 0 and `ccmp` is lookups 1 and 2: the features name them
  in the order `ccmp, dlig`, and running them that way lets `ccmp` eat a glyph
  the ligature needed. Lookups run in **index** order.
* **A pair advances past both glyphs only when the second got a value.** This
  font's kerning has an empty second value record, so `AVA` kerns twice — and
  a shaper that stepped over the `V` regardless would kern it once.
* **The single-adjustment table's second format.** Six glyphs, five of which
  move by 540 units and the sixth — the meteg — by 400. The only input that
  tells the two formats apart is a meteg preceded by a meteg preceded by a
  vowel, which is `05D0 05B8 05BD 05BD`.
* **A ligature merges the clusters of everything that shared one with its
  last component.** `05D0 05DC 05BC` with `+dlig` on: the dagesh sits on the
  lamed, the ligature swallows the lamed, and the dagesh has to come with it.

## One hb-shape per group, not per case

`hb-shape` reads a text file a line at a time and prints one answer per line,
so the corpus is grouped by (script, language, features) and costs one fork
per group rather than one per case. That is what makes it affordable to sweep
whole Unicode blocks — ASCII, Latin-1, Latin Extended-A and -B, Greek,
Cyrillic, the Hebrew letters and points — instead of picking samples.
