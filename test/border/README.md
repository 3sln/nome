# A border's four bands

css-backgrounds-3 §3 and §4.4, vendored at
`../background/css-backgrounds-3.html`. `bb border` — 14 bands and 8 runs of dashes against Chrome, **29 of 29**,
eighteen mutations, two of which found dead code.

A border is four bands between the border box and the padding box, and the only
question that is not arithmetic is what happens at a **corner**, where two
bands would otherwise overlap.

## The corner is split by a line between the two corners

§4.4 calls it the *colour and style transition*. For a corner with no radius it
is the straight line from the box's **outer** corner to its **inner** one — so
each band is a trapezium whose parallel edges are the outer and inner edges of
its own side, and whose slanted ends are those transitions.

**Which means the split is not a diagonal.** A forty-five degree line is what a
corner gets when the two widths are *equal*, and nothing else: a 20px top
against a 27px left is split by a line that runs 27 across for 20 down. An
engine that mitred at a constant angle would be right about the common case and
wrong wherever a border is thicker on one side — and the gate says so directly,
requiring that the transition runs the two widths and that it is diagonal
exactly when they match.

## Only two of the four bands are in the file

Chrome paints the top and bottom as **full-width rectangles** and then covers
their corners with the left and right ones, which go down last as trapezia. So
only two bands have a shape of their own in the printed page — and they are
enough, because the transition they name is the same line the top and bottom
are cut by.

Each band is read as the path filled in that side's colour, which is why the
four sides are given four colours nothing else on the page uses. A side of zero
width is not painted at all, and the corpus records the bands it found rather
than assuming four.

## What a browser cannot be asked

* **The four bands tile the frame.** Twice the sum of their areas, by the
  shoelace formula, is exactly twice the border box less the padding box — no
  gap and no overlap, over four box shapes and forty frames each. That is what
  makes the transition a *line* rather than a seam.
* **Two adjoining bands share the whole of it**: the top band's near
  transition and the left band's far one are the same two points.
* **A side of no width has no area**, which is the degenerate case a painter
  must not draw.
* **A band is eight numbers and starts on the border box**, wherever the box
  is.

## §3.2's patterns, where the specification stops

> There is no control over the spacing of the dots and dashes, nor over the
> length of the dashes. Implementations are **encouraged to choose a spacing
> that makes the corners symmetrical**.

So this is a decision with one sentence of guidance, and the guidance decides
it: **a mark at each end of the side and the rest spread between them**, which
makes every corner the same whichever two sides meet there. A dash is twice the
border's width, a dot is as wide as it is round, and the gap wanted is one
width — so the pattern repeats every three widths for a dash and every two for
a dot, and the count is whatever fits nearest.

**The position is computed and the gap is not.** What is left over after the
marks rarely divides evenly between the gaps, and a single floored gap would
leave the last mark *short of the corner* — exactly the asymmetry §3.2 asks an
implementation to avoid. Placing each mark instead pins both ends and leaves
the gaps differing by at most one unit.

**Two branches turned out to be unreachable and were deleted.** A guard
against two rounded thirds overrunning the width cannot fire — rounding a third
away from zero adds at most half a unit, so two of them are at most two thirds
and one more unit, which is under the width for every width but one and two,
where the third rounds to nothing and to one. And the last mark of a run needs
no case of its own: scaling the room by the last index over the same number is
the room itself, exactly, so the far corner is pinned by the arithmetic rather
than by a branch.

`double` is the one pattern with a constraint: *"the thickness of the lines is
not specified, but the **sum** of the lines and the space must equal
border-width."* Each line is as close to a third as a layout unit allows and
**the remainder goes to the space**, which keeps the two lines equal — a border
whose lines differed would not read as one rule applied twice. `groove`,
`ridge`, `inset` and `outset` are one band cut in half, and **the outer half
gets the odd unit**, which makes a one-unit border a single line of the outer
colour.

## Corroboration, not authority

`styles.txt` records what Chrome draws, and D375 is the precedent for what that
means: a corpus whose authority is another implementation cannot settle
undefined behaviour. The **dashes** agree exactly — the same count, the same
length, the same positions to the layout unit, across eight sides and 47 marks
— and recording that keeps the agreement from being lost by accident.

Two things are looked at and **not** recorded:

* **The dots.** Chrome pins both corners as this does, but distributes what is
  left over at the *start* of the run rather than evenly along it — a 97px side
  of 3px dots gets one gap of 5 and the rest of 6 — and it sometimes counts one
  dot differently. Neither is wrong; §3.2 defines neither. The dots are checked
  by law instead.
* **A hairline border.** Every other width gets a gap of about its own; a
  one-pixel border gets a gap of three, which is what keeps a hairline dash
  visible on a screen. Also undefined, also recorded rather than expected.

## What a browser cannot be asked (patterns)

* **A run pins both corners**: the first mark starts at the corner and the last
  ends on the far one, whatever the arithmetic left over, over every width and
  every side length in a sweep.
* **A mark is the size its style asks for**, and **two gaps in one run differ
  by at most a unit**.
* **A doubled border adds up to its width**, its two lines are equal, **each
  is a third to within the unit** — which §3.2 does not require, so that law is
  the decision being held rather than the specification, since a half would
  satisfy the sum and the equality and is not what a doubled border looks like
  — and its space is never negative — including at widths of one and two units, where a
  third of the width rounds to something two of which would not fit.
* **A carved border's two halves add up**, and the outer is never the smaller.

## §4.4's corner, where it is round, and the sentence that ends it

§4.4's last sentence is the one that decides what this test can be:

> the center of color and style transitions between adjoining borders is a
> point along the curve that is a continuous monotonic function of the ratio
> of the border widths. **However it is not defined what these transitions
> look like or what function maps from this ratio to a point on the curve.**

So there is **no corpus for this at all**, and that is the specification's
doing rather than a gap in the measuring. D375 says a corpus whose authority
is another implementation cannot settle undefined behaviour; what Chrome puts
there is one browser's choice, and recording it as an expectation would write
a coin toss down as a rule. (An earlier draft of this file quoted §4.4 as
putting the transition *"at an angle proportional to the ratio of the border
widths"*. That phrase is nowhere in the specification — it was a paraphrase of
the undefined part, stated as though it were the defined part.)

**What §4.4 does decide is three things**, and all three are gated:

* **The region.** `Color and style transitions must be contained within the
  segment of the border that intersects the smallest rectangle that contains
  both border radii as well as the center of the inner curve (which may be a
  point representing the corner of the padding edge, if the border radii are
  smaller than the border width).` The gate asks that the region hold both
  radii and that inner centre, that it be *smallest* — no wider than the
  larger of the two — and that the transition itself land inside it.
* **The zero-width sentence.** `If one of these borders is zero-width, then
  the other border takes up the entire transitional area.` This is the one
  value §4.4 names, so it is checked exactly rather than within a tolerance.
* **Continuous and monotonic** in the ratio of the widths: the point only ever
  moves one way along the arc as the ratio rises, and never by more than a
  hundredth of the arc between neighbouring ratios.

### The region is two maxima and not four cases

The rectangle spanning the radii runs `rx` by `ry` out from the outer corner.
The centre of the inner curve is the *same point* as the outer curve's centre
— which is that rectangle's far corner — **unless** a radius is no larger than
the width beside it, in which case there is no inner curve at all: it is the
padding edge's own corner, `across` by `down` out, and it can fall outside.
Taking each side's maximum covers both at once, because a radius larger than
its width is already its own maximum. That is the specification's case D, and
it needs no branch.

### The angle is nome's, and it makes the zero-width sentence free

The transition sits at the quarter turn shared between the two widths,
measured from the end of the arc on the left or right edge: a left border
twice the thickness of the top one takes two thirds of the corner. It is
continuous and monotonic in the ratio, which is what is asked for — and **at a
width of nothing the angle is an end of the arc**, so the other border has all
of it. The sentence that looks like a special case falls out of the
arithmetic instead of being written twice.

**And a corner with no radii is its own outer corner**, which is exactly where
`bd-side`'s straight transition starts. The round corner and the square one
meet rather than merely agreeing.

### What it costs to be on the ellipse

17280 transitions, each asked whether it satisfies the corner's own ellipse
equation, worst **0.64 layout units** — a hundredth of a pixel. The first
tolerance written here was a *proportion* of the radius and a one-pixel corner
failed it: the sine table is interpolated and each part is rounded to the
layout unit, so the error is a fixed size however small the corner is. A
tolerance stated as a proportion says a small corner is worse when it is not.

## What is not here

* **The colours** of `groove`, `ridge`, `inset` and `outset` — §3.2 says only
  *"two colors that are slightly lighter and darker than the specified
  border-color"*, with a note that colours near black or white *"may need
  different color calculations"*. The geometry is here; which two colours is a
  decision this module does not need to make until something paints.
* **The styles** — `dotted`, `dashed`, `double`, `groove`, `ridge`, `inset`,
  `outset` — which subdivide or pattern the band this module hands them. Only
  the band's shape is here.
* **`border-collapse`**, which is `nome.tableborder`'s and already done.

(D406, D407, D412.)
