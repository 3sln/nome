# A rounded box's corners

css-backgrounds-3 §4.1, §4.2 and §4.5, vendored at
`../background/css-backgrounds-3.html`. `bb radius` — 22 boxes against Chrome,
**30 of 30**, thirteen mutations with two that found dead code.

`nome.radius` answers what the eight radii *are* — after percentages, after the
rule that keeps two corners from overlapping, and after stepping inwards to the
padding and content edges — and stops there. The curve itself is an ellipse
quarter and belongs to whatever draws paths.

**Eight radii and not four.** Every corner has a horizontal and a vertical
radius; `border-radius: 200px / 150px` sets them separately, and a module
carrying one number a corner would be right about circles and wrong about
everything else.

## The reduction is one factor over all eight

> Let f = min(Li/Si) … If f < 1, then **all** corner radii are reduced by
> multiplying them by f.

*All* of them, including the ones that had room — the note says so outright:
*"it may reduce corners that were already small enough."* The alternative,
fixing each side on its own, would turn a quarter circle into something else.
The `over-one-side` case is where that shows: a 10px corner opposite a 250px
one comes back **6.02px**, shrunk by a factor it did not need.

And the factor is found by comparing sides as fractions of ten thousand rather
than by cross-multiplication, because two lengths multiplied together do not
fit in the i32 that holds them. What that costs is a wrong answer between two
sides whose ratios differ by less than a ten-thousandth — at which point the
two reductions differ by less than a layout unit either way.

## A corner is square when either of its radii is

§4.2 steps inwards by **subtraction**: *"the padding edge (inner border) radius
is the outer border radius minus the corresponding border thickness. In the
case where this results in a negative value, the inner radius is zero."*

Applied to each number on its own, that leaves pairs like (9px, 0) — and a pair
with a zero in it is not an ellipse quarter, it is a line. Chrome draws the
square corner, and so does this: **either radius at nothing squares the whole
corner**. The `inner-flat` case is the one that says so, and it had to be built
on purpose — every other case in the corpus loses its *horizontal* radius
first, so a rule written for that axis alone would have passed.

And each radius loses **its own side's** thickness: a top-left horizontal
radius runs along the top, so it loses the *left* border, and the vertical one
loses the *top*. Every box whose borders are all the same width hides that, and
`inner-sides` (5/31/13/23) is what does not.

## Reading a radius off a printed path

Chrome prints a rounded background as a filled path and flattens each arc into
a long chain of small beziers. The radii are still in there, but **only at the
straight edges**: the point where the straight top edge ends is the tangent
where the top-left arc begins, and the distance from the corner to it *is* the
radius.

The extremes of the *curve* will not do. Where a corner is much wider than it
is tall the flattened arc runs within a hundredth of a pixel of the edge for
several pixels either side of the tangent — `over-spare`'s 290×30 corner put
its apparent tangent **7.4px** from the real one, which looked exactly like a
wrong reduction until the cause was found. So a radius is read from the
endpoints of a straight segment, and where two arcs meet and there is no
straight segment left, the path cannot say how the side was divided: both
radii come back as `-1` and the gate skips them.

The inner curve is a **clip** and not a fill. Asked for `background-clip:
padding-box`, Chrome clips to the *outer* curve and rasterises the inset
background into a form, so the inner radii are nowhere in the file. Asked for
`overflow: hidden` — which §4.3 says clips *"to the curved padding edge"* — it
writes that curve out as a clip path, and the same reading works on it.

Worst difference across every readable radius: **zero**.

## What a browser cannot be asked

* **Corner curves must not overlap** — after the reduction, the two radii on a
  side fit in the side, over a sweep of seven radius sets against every box.
* **A reduction only ever reduces**, and **the ratio between any two radii is
  kept**, which is what "one factor" means and what a per-side rule would
  break.
* **The used radii are themselves used radii**: they no longer overlap, so
  asking again changes nothing.
* **A percentage is of the corresponding dimension** — the width across, the
  height down, which on an oblong is the difference between an ellipse and a
  circle.

## Two mutations found dead code

A guard against a side with no radii on it, and a floor under a negative
radius. Neither could be reached: `rd-tighter` is only asked about a side whose
radii *overran* it, so its sum is positive by construction, and §4.1's
*"negative values are invalid"* means the cascade refuses a negative radius
before this sees one. Both were deleted rather than defended, and the identity
probe's answer did not move — which is what says they were unreachable and not
merely untested.

## What is not here

* **The margin-box radius** (§4.2's last paragraph), where a radius smaller
  than the margin is grown by `1 + (r−1)³` rather than by the margin itself.
  Nothing consumes it yet — it is `shape-outside`'s — and no browser paints the
  margin box, so there would be nothing to check it against.
* **The curve**, which is an ellipse quarter and belongs to the path builder.

(D401.)
