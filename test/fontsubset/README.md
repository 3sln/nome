# The font, with only the glyphs the document used

The OpenType specification for the tables, ISO 32000-1 §9.9.1 for which of
them an embedded subset has to carry. `bb fontsubset` — 34 subsets,
**770 of 770**, thirty-six mutations and none surviving.

A page that sets six words in Liberation Sans does not need Liberation Sans.
It needs six words' worth of outlines, and the difference is most of a
megabyte per face per document.

## Two jobs that fail differently

**Choosing the glyph set is an algorithm.** A composite glyph refers to other
glyphs, transitively — `agrave` is `a` and `grave`, and Composites.ttf has a
chain six deep. Getting it wrong writes a font that parses, passes every
structural check, and draws nothing where the accent was.

**Writing the file is a copy.** Getting *that* wrong writes something no
reader will open.

So the two are checked by two different things. The set is **hb-subset's**
answer, in `closures.txt` (D244) — `--retain-gids` because nome does not
renumber either, `--no-layout-closure` because HarfBuzz otherwise also pulls
in whatever GSUB could substitute, which is a question about shaping. The
file is taken apart by a reader in the harness that shares no code with nome:
the directory, the checksums, the padding, and **every kept glyph's bytes
compared against the original font's**, because a subsetter that is copying
has nothing to be creative about. And then HarfBuzz is handed nome's output
and asked to subset it again, which is a claim this repository cannot make
about itself.

## What is decided here

* **Glyph ids are not renumbered.** A subsetter may compact them and most do;
  a PDF `CIDFontType2` with `/CIDToGIDMap /Identity` addresses glyphs by their
  number in the font program, and the numbers the rest of nome has been
  carrying since `cmap` are the original font's. A renumbering is a second
  mapping to hold, to serialize into the IR, and to be wrong about. So a
  dropped glyph is not removed — it is **emptied**.
* **Nine tables**, which is §9.9.1's list and not this module's taste. `cmap`
  is on that list only for a font used as a *simple* font; a CIDFontType2
  does not need one, so it goes with `name`, `post`, `OS/2` and the layout
  tables.
* **`loca` in the long form always.** The short form stores an offset divided
  by two and cannot reach past 128K of outlines, so choosing it means knowing
  in advance whether what you are about to write fits — and writing a
  different `head` for a document that grew.
* **An empty `glyf` is one byte and not no bytes.** Every glyph a document
  kept can be an empty one, and HarfBuzz refuses a font with a zero-length
  `glyf` outright. One byte is the smallest thing that is not nothing.

## Two fonts that had to be built

**`Scaled.ttf`.** A component record carries an optional transform whose
*length* a subsetter has to know — two bytes for a scale, four for an
x-and-y scale, eight for a two-by-two — and a walk that skips the wrong
number reads the next component's flags out of the middle of this one's
arithmetic. Every composite in the real fonts is a plain offset, so all three
lengths were unreachable and the code could have said anything (D373).

Two things had to be true before the fixture worked at all. The transform has
to sit on a composite with **two** components, because on a composite with
one the skip length does not matter — the component is already marked and the
loop is about to end. And the **second component has to be one that nothing
else pulls in**: 115's components are 114 and 113, and 114 names 113 itself,
so losing the second component entirely still produced the right set. They
are reversed in the fixture for that reason.

**`Unhinted.ttf`.** Three of the nine tables — `cvt `, `fpgm`, `prep` — are
carried only *if present*, and every font in `test/fonts` has all three, so a
directory sized for nine tables regardless was indistinguishable from one
that counted. It is HarfBuzz's own `--no-hinting` output.

## And two lines that were deleted

A rounding of a table's length up to a four-byte boundary sat in the checksum
and two mutations proved it could say anything: a byte is added multiplied by
its place in its word, and the bytes the specification pads with are zero, so
summing them cannot change the answer. An unkillable line is not diligence.

(D387.)
