# The rasteriser

A polygon into coverage: for each pixel, how much of it the path covers.
`bb raster`.

Every raster backend is this and then a great deal of plumbing. Colour,
blending, clipping and text all sit on top; none of them can be written first.

## There is no specification for this

So per SPEC §13.3 it is a written decision, and the decisions are stated
rather than discovered in the code:

- **A coordinate is in 1/256 of a pixel.** A power of two, so the pixel a
  subpixel belongs to is a shift and never a rounding question.
- **Four sample rows per pixel, at their centres** — offsets 32, 96, 160 and
  224 within the 256. Centres, because a sample at the edge of a pixel belongs
  equally to the pixel on either side and the tie has to be broken somewhere
  arbitrary.
- **Horizontal coverage is exact and vertical coverage is sampled.** Within a
  sample row the covered span is measured in subpixel units, so a vertical
  edge anywhere in a pixel gives the right answer; a horizontal edge is
  quantised to a quarter of a pixel. Exact in both axes means area arithmetic,
  and area arithmetic in integers is where a rasteriser stops being checkable.
- So full coverage is 4 × 256 = **1024**, scaled to 0..255 at the end. 1024 ×
  255 / 1024 is 255 exactly, so nothing is lost at the top of the range.

## It needed sixty-four bits, and that is why the cast exists

`x0 + (y − y0) · (x1 − x0) / (y1 − y0)` has a product that is the **square** of
the coordinate range, whatever the answer turns out to be: at 1/256 of a pixel
over a page at 300 dpi that is forty-six bits and `I32` gives thirty-one.
Bounding the coordinates instead would bound the page, which is not a trade a
print engine can make — so `nome.lang` grew `i64` and `i32` casts, and this is
the line they exist for. The identity gate covering this module is what proves
the four targets agree on a 64-bit product.

## Three things the gate found

**The intersection must be computed from the lower end.** Truncating division
is not symmetric, so `x0 + (sy−y0)(x1−x0)/(y1−y0)` and the same expression
with the endpoints swapped can differ by a subpixel — an edge and its reverse
would cross the sample line in two different places. Nothing about a path's
*winding* should move its geometry, so the edge is normalised before the
division rather than apologised for afterwards.

**A clamped coordinate can still be negative.** The window may begin at a
negative pixel — a glyph hanging left of its origin, a shape straddling the
page edge — and then `from / 256` truncates *towards zero* where the pixel it
belongs to is the one below. Every target agrees on that truncation, so all
four would have been wrong together, which is the kind of wrong the identity
gate cannot see. Measuring from the window's own left edge puts everything at
or above zero and the division means what it looks like.

**The half-open crossing test needs two rings to show itself.** An edge owns
the sample lines from its lower y up to but *not including* its higher one,
which is what stops two edges meeting at a vertex from counting twice. Making
the test closed changes only the *downward* branch — the upward one fails a
different comparison — so a single rectangle gains one unpaired crossing at
its right-hand edge, and a span that begins after the last crossing is no span
at all. It takes a second ring further right for the spurious crossing to land
in the middle, where it opens a span that should not be there.

## What the gate checks

A **second reading** of the same definition, structured differently: it
accumulates coverage per pixel by intersecting each span with each pixel's own
range, where the module walks the span and clamps.

**Exact answers where the answer must be exact.** A pixel-aligned rectangle
covers whole pixels wholly, and horizontal coverage is exact within a sample
row, so a rectangle whose y bounds are whole pixels has an area the coverage
reproduces to the unit. Forty-five of them, every width and height and offset.
A rasteriser that is wrong by a subpixel everywhere still looks right in a spot
check and cannot survive being asked what it thinks the area is.

And the symmetries: reversing a polygon's winding cannot change what it
covers, translating it by a whole pixel translates the coverage, and coverage
never leaves 0..255.

The accumulator is **reused across calls**, because that is what a caller
rendering row after row does — and because a row that added to what was
already there would otherwise never be noticed.

## Seventeen mutations, one equivalent

The survivor runs the span loop one crossing further. It survives because a
**closed** path returns to its starting winding, so the span after the last
crossing is never inside under either rule and the read that would go past the
arena never happens. Nothing here checks that a path closes, though, so the
bound is what stands between an unclosed one and the end of the arena — a
different fact from the one that currently covers it, so it keeps its line.
