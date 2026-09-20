# A rounded box's corners

css-backgrounds-3 §4.1, §4.2 and §4.5, vendored at
`../background/css-backgrounds-3.html`. `bb radius` — 22 boxes against Chrome, **34 of 34**, twenty-one mutations with
two that found dead code.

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

## The curve itself, and the one constant it needs

§4.2 says a corner is *"a quarter of an ellipse"*, and a cubic Bézier is not
one — no polynomial is. What a cubic **can** do is match the two ends and the
two tangents and be wrong in between by a bounded amount, and the closest such
cubic puts its control points `4/3 × (√2 − 1)` of the way along: 0.5522847498,
written at the same 65536 the sine table uses.

`rd-corner` gives one corner's arc as four points, **clockwise** in a
coordinate system whose y runs down the page — the direction a border walks its
own box in, so a corner that ran the other way would reverse the winding of the
path it belongs to. A radius of nothing is a corner and not a curve: both ends
and both controls collapse onto the box's corner, so a caller can emit the
cubic without first asking whether there is one.

**What the approximation costs is measured and not quoted.** The gate samples
every arc at 65 points and asks each one whether it is on the ellipse, by the
ellipse's own equation. The bound it allows is the constant's **plus the
unit's**: about 0.00055 in that measure — which moves twice as fast as the
radius — and four units over the smaller radius on top, because the control
points are rounded into whole layout units and on a one-pixel corner that
rounding is the larger error by far. Worst seen across six shapes and four
corners: **0.0057**, which is the one-pixel corner and not the arithmetic.

And two things hold exactly rather than nearly: **the ends are on the
ellipse's axes**, and **the tangents are axis-aligned** — the first control
point shares a coordinate with the start and the second with the end — so the
curve leaves each straight edge along it and a border meets it without a kink.

## What is not here

* **The margin-box radius** (§4.2's last paragraph), where a radius smaller
  than the margin is grown by `1 + (r−1)³` rather than by the margin itself.
  Nothing consumes it yet — it is `shape-outside`'s — and no browser paints the
  margin box, so there would be nothing to check it against.
* **The curve**, which is an ellipse quarter and belongs to the path builder.

(D401, D408.)
