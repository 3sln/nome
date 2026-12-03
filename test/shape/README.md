# Shaping

Characters to glyphs, glyphs to positions, and both back to the text they
came from — for text where a letter's shape does not depend on its
neighbours, and for text where it does. P3.9a through P3.9d.

`bb shape` exits non-zero on any failure. **1,116,734 assertions**: both
columns of the shaper's property table against the UCD for every one of the
1,114,112 code points, 1024 cases shaped twice — once by nome and once by
`hb-shape` — whose **glyphs, clusters, advances, offsets and unsafe-to-break
flags** must all be equal, six numbers a glyph, and 785 safe cuts sliced out
of a shaped paragraph and shaped again to prove the cut was safe.

Five fonts, all committed with the repository because TESTING.md requires a
corpus to bundle its fonts, and the corpus switches between them with an
`@font` line:

| font | what it is for |
| --- | --- |
| `LiberationSansBold.ttf` | real text — ligatures, kerning, mark attachment, Hebrew |
| `SubsetLatin.ttf` | a repertoire with **holes**, so the rules that ask the font what it has can fail |
| `LookupsLatin.ttf` | the lookup **types** no Latin font uses |
| `NotoSansArabicSubset.ttf` | a **joining** script, which no Latin font can be |
| `JoinOrderArabic.ttf` | the same font with its lookups **out of feature order** |
| `ContextPosLatin.ttf` | plain contextual **positioning by glyph and by class** (GPOS 7.1, 7.2) |
| `NotoSansSyriacSubset.ttf` | **Syriac** joining: ALAPH and DALATH RISH, `fin2`, `fin3`, `med2` |
| `JoinStageSyriac.ttf` | a joining lookup that would read **another joining feature's output** |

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

The glyph- and class-based context formats (GSUB 5.1, 5.2, 6.2 and GPOS 7.1,
7.2, 8.2) are implemented by one matcher (D1326, D1358). The Indic Noto faces
reach the GSUB and chained ones; `ContextPosLatin.ttf`, built by
`kin/scripts/contextposfont.py`, is the only font with GPOS 7.1 and 7.2
(D1455) -- and its first run found both missing from the lookup digests
(D1086), so through a digest neither ever ran, and the word cache's cut
verdict calling them free.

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

## Fifty-five mutations, and what no font here can reach

Each mutation is a single edit to `kin/shape.kin` or `kin/igtable.kin`, run
against the whole gate: forty-five over the shaper the four Latin and Hebrew
fonts reach, and ten more over the joining shaper. Forty-seven of fifty-five
are caught. The nine that survive are worth listing, because **every one of
them names a thing this font or this corpus cannot express** — which is a
sharper statement of the limits than prose.

| # | mutation | why it survives |
| --- | --- | --- |
| M1 | the script falls back to `DFLT` before trying its own tag | the font has no `DFLT` script |
| M2 | a language system ignores the required feature | the font makes no feature required |
| M5 | a lookup named twice runs twice | no two enabled features share a lookup |
| M17 | a chaining substitution consumes nothing when it matches | the nested lookup has already done the work; re-examining the position changes nothing here |
| M20 | an extension subtable is taken at face value | the font has no type 7 lookup |
| M29 | the mark attachment class filter is ignored | the lookups' own coverages already exclude the other class |
| M37 | a class pair table is indexed by the wrong stride | the font kerns by glyph pairs, never by classes |
| ~~A7~~ | the seven joining features share one stage | CLOSED by D1455: `JoinStageSyriac.ttf` appends to `fina` a context reading `init`'s output, and its rows redden. Noto Syriac alone does not: its joining lookups are single substitutions under disjoint masks, which commute whatever the stages |
| ~~M45~~ | `sh-ccc`'s Telugu, Thai and Tibetan rows are deleted | CLOSED by D1356: the Telugu, Thai and Tibetan mark rows below redden it |

**M45 was found by deleting rather than by mutating a rule.** The Arabic rows
of the same table were in exactly this position until five cases reached them
(above), and the only way to tell a mechanism nothing reaches from one that is
not there is to take it out and see whether anything notices. The Hebrew rows
of that table redden 50 cases; the Arabic rows redden 5; the Telugu, Thai and
Tibetan rows redden none, and will until a font covering one of those scripts
is in `test/fonts/`. Reordering marks is invisible when they all map to glyph
0, so a font that merely *contains* the code points is not enough — it has to
draw them differently.

Two more used to be on that list and are not: the font-aware half of
normalization — decompose only what the font lacks, compose only what it has —
**cannot be tested with a font that has everything**, and Liberation has
everything. `SubsetLatin.ttf` keeps ASCII, a handful of marks and exactly one
precomposed letter, so `e + U+0301` composes, `a + U+0300` does not, `U+00E0`
decomposes and `U+05D0` is glyph 0. Four rules, four different answers, where
the parent font gives one.

**And the Arabic mark reordering was implemented and untested.** HarfBuzz
moves a shadda in front of a vowel before positioning, which `sh-ccc` does by
permuting the fixed-position combining classes — shadda is Unicode class 33
and comes back 27, in front of the vowels at 28–33. Every line of that table
was right and no case in the corpus had a shadda *and* a vowel, so removing
the seven Arabic rows changed nothing anywhere. Five cases now write both
orders of shadda-with-fatha, shadda-with-kasra and a shadda inside a joined
word; hb-shape converges the two orders and so does nome, and deleting the
Arabic rows reddens exactly those five.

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

## A joining script is a different shape of plan, not more features

Arabic is the default shaper's opposite. A letter's form depends on its
neighbours: `init` must reach the first letter of a word, `fina` the last,
`medi` the ones between, and `isol` the ones that join nothing — and a plan
that runs every lookup over every glyph cannot say any of that.

So a plan stopped being a list of lookups and became a list of **(stage,
lookup, mask)**.

**The mask is which glyphs a lookup may touch.** Each of the seven joining
features gets a bit of its own; the joining state machine gives each letter
exactly one of them; a lookup runs at a glyph only where the two masks meet.
For every other script every mask is 1 and nothing changes — which is how the
refactor landed without moving a single existing answer.

**The stage is a barrier.** HarfBuzz puts a pause after each of the seven,
meaning *apply everything so far before starting the next*, so the order is by
stage first and by lookup index only within one. Sorting every lookup together
gives the right answer for a font whose lookups happen to be in feature order
and the wrong one for any other.

Every real font is in feature order, Noto included — so that sentence was
unfalsifiable and a mutation that sorted the plan by lookup index alone walked
through 984 cases. `JoinOrderArabic.ttf` is the same font with its `rlig`
lookups moved in front of the joining ones and every reference remapped:
**HarfBuzz's answers do not change**, because HarfBuzz goes by stages, so the
35 cases are repeated verbatim and the mutation now turns all of them red.

kin has no bitwise operators, so `sh-mask-match` is eight comparisons rather
than one instruction — and because the masks are sums of distinct powers of
two, adding them is the same as or-ing them.

## The joining types, and the default that is prose again

`ArabicShaping.txt` gives five joining types — U joins nothing, R joins to its
right, L to its left, D to both, C causes joining without having forms of its
own — and T, transparent: a mark that neither joins nor interrupts a join
across it. The state machine is HarfBuzz's seven-state table, transcribed,
with two extra columns for the Syriac joining *groups* ALAPH and DALATH RISH,
whose behaviour no joining type describes.

The defaults are in the prose, and this time they are not a range:

> Those that are not explicitly listed and that are of General_Category Mn,
> Me, or Cf are Joining_Type=T. All others not explicitly listed are
> Joining_Type=U.

2,251 code points get T that way. A shaper that forgot it would let a
combining mark break a join — the difference between Arabic text and a row of
isolated letters — so the generator resolves the rule rather than leaving it
to the reader.

Two details worth keeping. **C takes D's column**: a tatweel or a zero-width
joiner joins on both sides, which is what D means, and having no forms of its
own is the font's business rather than the state machine's. And **each entry
rewrites the previous glyph as well as the current one**, which is the whole
reason a state machine is needed: a letter is only *initial* once you have
seen what follows it.

## Shape once per paragraph, and the flag that says where a line may cut

A line breaker that reshaped each candidate line would shape the same text
once per break it tried. It would also be **wrong**: a shaped run is not the
concatenation of its halves, because a kern, a ligature or a joining form
spans the boundary. So the paragraph is shaped once and a line takes a slice —
SPEC §2 says so as of D303, and this is where it is made true.

**The flag is HarfBuzz's `unsafe-to-break`**, one bit a glyph, and it is
compared the way the other five numbers are: `hb-shape --show-flags` prints
`#1` on a glyph the text may not be split in front of. Every lookup that
matches across a boundary sets it — a ligature over its components, a pair
over its two glyphs, a context over its backtrack, input and lookahead
together, a mark over the base it hangs from, and the Arabic state machine
over the letter it reached back to rewrite.

**A boundary is between CLUSTERS, not between glyphs**, which is the whole of
the subtlety. A mark lookup matches a base and its mark and they are one
cluster: there is no break between them to make unsafe, so nothing is flagged
— and a shaper that flagged it would disagree with HarfBuzz on almost every
line of Latin text with an accent in it. A kern matches two letters, which are
two clusters, and the second one's glyphs are flagged. The flag is per cluster,
so it goes on **every** glyph of one, including a decomposed letter's dots.

**And the flag has to survive the reversal.** A right-to-left run is shaped in
logical order and reversed at the end; the mask and the attachment are spent
by then, but the flag is an answer and belongs to its glyph wherever the glyph
lands. Fifty Hebrew cases said so.

### What the flag found: a chain advances by what it LEAVES

Liberation's Hebrew `ccmp` is a chaining context — input `[alef…][patah…]`,
lookahead `[a Hebrew letter]` — that runs a ligature at position 0. When it
fires, the buffer gets shorter by one, and nome's chain returned the length it
MATCHED rather than the length that is now there. So the cursor landed one
glyph too far, and the next letter was never tried as the start of a chain.

Every glyph came out right, because the chain that was skipped had no ligature
for that pair anyway. The flag is what noticed: the skipped match would have
marked the following letter unsafe, and HarfBuzz marked it. A chain now
returns `input + (len after - len before)`.

Fourteen mutations over the flag and the slice. Twelve turn the gate red. Of
the two that do not:

* one said the first glyph of a matched range is flagged too — and it is not,
  because its cluster is the head and the same comparison excludes it. The
  loop that started one glyph later was saying it twice, and the second saying
  is **gone** rather than documented;
* one removes the marking a mark-to-base attachment does, and changes no
  answer at all, because **a base and its mark are always one cluster** here.
  It would take a font whose mark lookup reaches back past another base — the
  attachment-class filter makes that possible — and no corpus font has one.
  The call stays, because it is right and one line; the survivor is the note
  that nothing here can prove it.

### A safe cut is checked by taking it

The flag is worth nothing if it is merely recorded. So for every cut the
shaper calls safe, the gate **shapes both halves and compares them with the
slice**: 785 of them, against 1164 the flag held back. `sh-slice-first`,
`sh-slice-last` and `sh-slice-width` are checked against the same glyphs added
up the long way, so the slice API is measured rather than assumed.

`sh-cut-safe` answers no for two different reasons wearing one answer: the cut
may land inside a cluster — between a letter and its accent, or inside a
ligature — where it is not a boundary at all and no glyph carries that
cluster; or it may be a boundary a lookup reached across.

## One hb-shape per group, not per case

`hb-shape` reads a text file a line at a time and prints one answer per line,
so the corpus is grouped by (script, language, features) and costs one fork
per group rather than one per case. That is what makes it affordable to sweep
whole Unicode blocks — ASCII, Latin-1, Latin Extended-A and -B, Greek,
Cyrillic, the Hebrew letters and points — instead of picking samples.

## Indic syllables

The Devanagari, Bengali and Tamil rows use the pinned Noto faces described
in [the font fixtures](../fonts/README.md). HarfBuzz answers with glyph IDs,
source clusters, advances, offsets and unsafe-to-break flags. The rows
cover pre-base and split vowel signs, half forms, conjuncts, reph, joiners,
detached marks and word boundaries. The same comparison runs with the
GPOS lookup digests enabled.

Since D1358 the shaper is HarfBuzz's `hb-ot-shaper-indic.cc` ported
decision for decision, for all nine scripts, and the Gujarati, Gurmukhi,
Kannada, Malayalam, Oriya and Telugu rows (Noto subsets, `*2` tags) join
them. The categories and positions come from the same Unicode files plus
`Blocks.txt` (18.0.0) through `kin/scripts/indictable.py` -- HarfBuzz's
`gen-indic-table.py` rule for rule; run once against HarfBuzz's own
generator on the same files, the two agree on all 1,251 code points
either names (docs/research/data/d1358/). The three grammars (Indic, Khmer,
Myanmar) are compiled by `kin/scripts/machine.py`, which `usetable.py`
shares, and each is checked against its rules read directly. The rows
cover each script's reph (implicit, ZWJ-only in Telugu, the encoded dot
reph in Malayalam, Kannada's legacy Ra+H+ZWJ), its pre-base forms
(Malayalam Ra), split vowels, below and post-base forms, chillus, the
Oriya candrabindu, broken clusters and the vowel constraints.

## Khmer, Myanmar, Thai and Lao (D1358)

`hb-ot-shaper-khmer.cc`, `-myanmar.cc` and `-thai.cc` on the Noto subsets:
Khmer's Coeng+Ro `pref` and `cfar`, its pre-base and split vowels and
robat; Myanmar's kinzi, medial Ra, pre-base vowel, stacks and asat; Thai's
and Lao's SARA AM, decomposed and its NIKHAHIT moved back over a tone
mark.

THAI'S PUA FALLBACK (D1363, `sh-thai-pua`): a Thai run in a face whose GSUB
names no `thai` script has its marks moved to the face's private-use glyphs
by HarfBuzz's two cluster state machines (`do_thai_pua_shaping`): a tone
over a plain consonant shifts down, over an ascender shifts left, after an
above vowel on an ascender shifts left; a below vowel under yo ying or tho
than takes the descender-less base, under a strict descender shifts down;
the Windows code points first, then the Mac ones. The 21 rows use
`NotoSansThaiPUA.ttf` (no GSUB, PUA cmap entries; test/fonts/thai-pua.py).

## Vowel constraints and Mongolian (D1358)

`ms-use/IndicShapingInvalidCluster.txt` (vendored from HarfBuzz 14.3.1) is
the list of an independent vowel and a sign that spell another vowel;
`indictable.py` merges it as `gen-vowel-constraints.py` does and checks
the 100 sequences against that generator's own reading. The Devanagari,
Bengali, Gujarati, Gurmukhi, Kannada, Malayalam, Oriya, Telugu and Sinhala
rows get the dotted circle before the sign. The Mongolian rows put free
variation selectors after letters: a selector reads its base's joining
action through the cluster they share, which is HarfBuzz's
`mongolian_variation_selectors`, so those rows held before D1358 too.

## Lookups match through their flags (D1358)

A contextual rule in coverage format (GSUB 5.3, 6.3, GPOS 7.3, 8.3) or
glyph format (6.1, 8.1) matched consecutive glyphs before D1358; it now
walks past what the lookup's flags ignore, as the class format did. Mark
filtering sets (flag 0x10, GDEF 1.2) are read, and positioning walks past
default-ignorable characters. Each of the three was found by a row above:
Oriya's `pres` (a chain over a vowel sign of another attachment class),
Kannada's `akhn` (a ligature over a sign outside its filtering set) and
Gujarati's kern across a ZWJ.

## The Universal Shaping Engine (B9)

The Javanese, Balinese, Sinhala, Tibetan and Cham rows use the Noto subsets
in [the font fixtures](../fonts/README.md). The USE categories come from
`IndicSyllabicCategory.txt` and `IndicPositionalCategory.txt` (Unicode
18.0.0, here) and Microsoft's override files in `ms-use/` (vendored from
HarfBuzz 14.3.1, MIT, `ms-use/COPYING`), through `kin/scripts/usetable.py`
-- HarfBuzz's `gen-use-table.py` rule for rule. Run once against HarfBuzz's
own generator on the same files (its output dumped instead of packed), the
two agree on all 15,813 code points either names. The syllable grammar is
compiled to a DFA by the same script and checked there against the rules
read directly. The rows cover pre-base vowels and the `pref` form that
reorders like one, the repha `rphf` makes, split vowels that decompose and
stay split, subjoined consonants, broken clusters and their dotted circle,
and syllables joined across a space.

The Tibetan rows with two vowels written out of canonical order are what
reach `sh-ccc`'s Tibetan rows, and the Telugu and Thai rows -- shaped as
Latin, so both sides use the default shaper -- reach its Telugu and Thai
ones: HarfBuzz sorts U+0C55 and U+0C56 (classes 84 and 91, modified 4 and
5) in front of the virama (9) and U+0E38 (103, modified 3) in front of
U+0E3A (9). M45 is no longer a survivor.

`Deva:rtl` and the other forced right-to-left rows are a left-to-right
script at an odd level: HarfBuzz reverses its graphemes and keeps the
script's own shaper, and so does nome.

## Language systems (B9 S4)

A row's language field is a BCP 47 subtag when it is lower case: `hb-shape
--language=mr` on one side, `nome.lttable` (from HarfBuzz's generated
`hb-ot-tag-table.hh`, vendored here with `HARFBUZZ-COPYING`) on the other.
Noto Sans Devanagari has `MAR ` and `NEP ` language systems and the Arabic
subset `URD `, `SND ` and `KSH `.

THE WHOLE TAG IS READ AS HARFBUZZ READS IT (D1363): `-x-hbot` names a
system itself, then HarfBuzz's multi-subtag rules (`zh-HK`, `el-polyton`,
`art-lojban`, `i-navajo`...: `hb_ot_tags_from_complex_language`, generated
code that `kin/scripts/langtags.py` reads as data and refuses to read if
its shape changes), then the primary or extended subtag. `langtags.txt`
holds HarfBuzz 14.3.1's own answers (`langtags-oracle.c` over
`langtags-inputs.py`'s 37,419 tags: every table subtag, every rule string
where it must and must not match, `-hbot` in each spelling, seeded random
tags) and the gate reads each through `ut-language-key` and `sh-lang-tag`.
Eleven are read as `dflt` by decision (a tag whose first byte is a
lower-case letter or not printable ASCII). The `Hani` rows shape the CJK
fixture under `zh-HK`, `zh-TW`, `zh-MO`, `zh-Hans-HK`, `zh-yue` and two
`-hbot` spellings: its `ZHH `, `ZHT ` and `ZHS ` systems draw 書 and 漢
differently.

## The old-specification Indic rules (D1363)

The 206 rows after the last heading shape every Indic case again in a face
whose GSUB and GPOS name the pre-2005 tag (`deva`, `beng`, `gujr`, `guru`,
`orya`, `taml`, `telu`, `knda`, `mlym`; test/fonts/legacy-indic.py), which
is when HarfBuzz uses the old rules. 42 of them come out differently from the
same subset under its `*2` tag (Tamil none), and nome agrees with
`hb-shape` on all 206.
