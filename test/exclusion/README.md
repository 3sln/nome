# Where a float area is, where it is not a rectangle

`bb exclusion`. css-shapes-1 is vendored at `test/clip/css-shapes-1.html`
beside `clip-path`'s own specification, which is why this directory holds no
file of its own.

## The oracle is the shape's own equation

There is no corpus here and there should not be. A band query claims exactly
one thing — *over this block range, the float area reaches this far and no
further* — and that claim can be checked against the shape's definition at
every row, in floating point, which is a stronger test than a table of
expected numbers and does not need a browser:

* every row's true extent must lie **inside** the band's answer;
* the band must not exceed the **widest** row by more than the outward
  rounding the module promises.

Chrome would be a weaker oracle even if it were available: a shaped float
shows up on a printed page only as where the *text* went, so a disagreement of
one layout unit in the band is invisible until it moves a word.

## Every rounding goes outward, and that is the specification's doing

css-shapes-1 §1.3: *"line boxes next to a float are shortened **as necessary
to avoid intersections** with the float area."* A half-width rounded down is a
line box that overlaps the shape by up to a unit, and nothing downstream can
correct it because the band is all a line box is told. So the floor `lu-root`
gives — a floor by SPEC §7, because four languages round a square root four
ways — is turned into a ceiling here, and the band is closed at both ends
where every other block range in the engine is half-open.

**One ceiling and not two.** The root of `rinline² × (rblock² − dy²)` divided
by `rblock` is the same number as `rinline` times the root of the bracket over
`rblock`, but not the same rounding: taking the root first multiplies its own
ceiling by `rinline/rblock`, which for a flat ellipse is three units of
overstatement rather than one. Rooting the product is exact while
`rinline × rblock` stays under 2³¹ — 46,000 layout units each, or **724 CSS
pixels of radius** — and past that the two-step answer is taken and is wider
by up to `1 + rinline/rblock` units. Wider is safe; narrower is not.

## A vertical line narrows and a horizontal line does not

Two sentences three paragraphs apart in §2 mean one rule:

> If a shape does not enclose any area, the shape's edges are still used to
> define the float area.

> If the shape is only a horizontal line, then it is an empty float area and
> has no effect on wrapping.

A float area is empty exactly when its **block** extent is empty, because a
band is a block range. `nome.floats` already says the same of a float of zero
height in `fl-overlaps`, and the gate asserts the two functions agree over
every band and every extent it tries — the agreement is the seam.

## And the shape is not what the float takes

Two more rules from §2 that are not arithmetic:

* *"the shape is clipped to the float's margin box … a shape can only ever
  reduce a float area, not increase it"* — the section's own example is
  `polygon(0 0, 500% 500%, 0 500%)`, which it says renders the same as
  `polygon(0 0, 100% 100%, 0 100%)`. The gate asks both for their band at
  every offset and requires the clipped answers to be **equal**.
* *"this does not allow content to wrap on both sides of a float"* — so a
  start-side float takes everything from its margin box's start edge to the
  shape's inline **end**. The gap a shape opens on the float's own side is not
  a gap a line may use, and `ex-taken` is where that is decided rather than in
  whatever calls it.

## What is not here

`shape-margin` (§6.3), whose expansion is *"the smallest contour (in the
shrink-wrap sense) that includes all the points that are the shape-margin
distance outward in the perpendicular direction"* — one addition for a circle
and an offset curve for everything else, which is not a basic shape and has to
be **constructed** (§6.3 says so: *"must be constructed before making any wrap
decisions"*). A box with corner shaping, which §5's `margin-box` value asks
for, is `nome.radius`'s eight radii read at a row. `shape-image-threshold`
(§6.2) needs a decoded image's alpha. And which shape a float has is the
cascade's answer.
