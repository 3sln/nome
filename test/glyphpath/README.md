# Glyph outlines into edges

`bb glyphpath`. 138 glyphs at three sizes, 405 drawings, 84,485 edges.

`nome.outline` reads `glyf` and `nome.cff` runs a charstring; both answer a
**curve**, and `nome.raster` takes straight **edges**. This is the step
between — and it is the one place in the font stack where an exact answer
stops being available. A Bézier is not a polygon, and turning it into one is a
choice about how wrong to be.

## The choice, written down

* **A curve is cut into segments by the length of its control polygon**,
  measured in the Manhattan metric and divided by `gy-step` (one pixel). The
  control polygon is never shorter than the curve and never more than about a
  third longer, so this is a *bound* on the error and not a guess at it — and
  the Manhattan metric because a Euclidean one needs a square root, which four
  languages do not agree about.
* **Never fewer than one segment and never more than `gy-max`** (32). A curve
  shorter than a step is a straight line as far as a quarter of a pixel can
  tell; a curve longer than thirty-two steps is one whose next subdivision
  would move a point by less than a subpixel.
* **The points come from `t = k/N` directly and not by repeated
  subdivision**, because subdivision accumulates rounding and the Bernstein
  form does not: every point is one division of one exact integer product. The
  products are the square or the cube of a coordinate range, so they are taken
  in sixty-four bits — the same reason `nome.raster`'s intersection widens.

## Two off-curve points in a row, and a contour with none at all

TrueType's shorthand is that two consecutive off-curve points imply an
on-curve point halfway between them. `nome.outline` deliberately does *not*
expand it — it answers the points the font stores, because those are the ones
fontTools and FreeType and HarfBuzz all agree on. The expansion belongs here,
with the thing that draws. 88 of `SubsetLatin`'s 150 contours and 410 of
`JoinOrderArabic`'s 450 use it.

And **a contour may have no on-curve point at all**: an ellipse drawn as four
quadratics can be stored as four control points and nothing else, and the
start is then the midpoint of the last and the first. No font here has one —
27 and 131 contours *start* off-curve, but none is entirely so — so the gate
builds one by hand and checks that the path closes and passes through none of
its own control points. A reader that assumed point zero was on the curve
draws a diamond.

## Three oracles, and what each cannot see

* **fontTools' `AreaPen`** integrates the Béziers exactly rather than sampling
  them, so the area it reports is the curve's and not a fine polygon's. The
  tolerance is **derived rather than chosen**: a chord across a sub-arc whose
  control polygon is `step` long falls short of it by at most `step/8`, and
  the sliver between them has area at most two thirds of chord times sagitta —
  so the error in twice the area is bounded by `perimeter * step / 6`, plus a
  perimeter for the subpixel rounding. The worst case in the corpus uses 38%
  of that.
* **fontTools' `BoundsPen`** solves for the extrema rather than taking the
  control points, so a flattened path is inside them and reaches them to
  within a quarter of a step. The worst case uses 18%.
* **Closure**, checked as an equality: the edges chain end to start, and each
  run returns to the point it began at.

None of those three can see a contour **retraced**, a midpoint rounded the
other way, or a start point taken from the wrong end — all of which leave the
area and the bounds exactly where they were. Nine of twenty-seven mutations
survived on that account, and the repair was the usual one: **the walk written
out a second time in Go**, compared edge for edge.

## And the rasteriser fills it

The point of the item is that the two modules meet, so a glyph is rasterised
at 48px and the coverage is required to be zero above the page and something
inside it. That is the first time in this project that a font and a
rasteriser have been in the same sentence.

(D383.)
