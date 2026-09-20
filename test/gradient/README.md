# A linear gradient's line, and the stops on it

css-images-3 §3.1 and §3.4.3, vendored at `../background/css-images-3.html`.
`bb gradient` — 22 gradient lines, 15 ending shapes, 7 repetitions and 8 cones
against Chrome, **81 of 81**, forty-nine mutations and none surviving.

A gradient is *"specified by defining the starting point and ending point of a
**gradient line**"*, and everything else — the colours, the interpolation, the
painting — happens along it. `nome.gradient` says where the line is and where
on it each stop lands.

## The best oracle in this repository

A gradient prints as a PDF **axial shading**. `/Coords` is the gradient line's
two endpoints as exact numbers, and the stitching function's `/Bounds` are the
stops' positions along it as fractions of one. Nothing is rasterised, nothing
is rounded to a pixel: §3.1's `|W sin A| + |H cos A|` comes back to seven
digits, and the two layout units of slack the gate allows are the sine table's,
not Chrome's.

## Two gradient lines are the same gradient when they differ perpendicularly

§3.1's line runs through the **centre** of the box, and Chrome writes that one
out for an angle. For a gradient along a side it puts the line on the **edge**
instead — `to right` on a 301×203 box comes back as `(0,0)→(301,0)`, not
`(0,101.5)→(301,101.5)`. That paints the same picture, because every point of a
perpendicular has the same colour.

So the gate compares the line's **vector**, which carries its direction and its
length, and then checks that the two lines lie on top of each other: the offset
between their midpoints has no component along the direction. Centring is a law
instead — `x₀ + x₁ = W` for every angle and box.

## The endpoints are not the corners

> Starting from the center of the gradient box, extend a line at the specified
> angle in both directions. The **ending point** is the point on the gradient
> line where a line drawn **perpendicular** to the gradient line would
> intersect the **corner** of the gradient box in the specified direction.

That is what makes a gradient *"pure white exactly at the corner, and pure
black exactly at the opposite corner"* whatever the box's shape, and the
arithmetic that falls out is one line: `|W sin A| + |H cos A|`. The gate checks
the *sentence* as well as the formula — the corner in the line's direction,
projected onto the direction, is half the line's length — so a formula that
happened to be right for square boxes would still fail.

And the absolute values are the whole of the four quadrants: a line at 200° is
as long as one at 20°, because the corner it reaches is the opposite one.
Without them the length goes negative in two quadrants out of four.

## Sine, without floating point

kin has no trigonometry, so `nome.trigtable` holds a quarter turn of sine
sampled **every quarter degree** and scaled by **65536**, and `nome.trig`
interpolates between two samples.

* **A quarter degree** because linear interpolation between two samples of sine
  is wrong by at most `h²/8` in radians — two parts in a million here — and a
  gradient line the length of a page is twenty thousand layout units, so the
  error cannot reach one of them. Measured against Chrome: **two**.
* **65536** because a length times a sine is then one multiply and one rounded
  division by a power of two.
* **A quarter turn is the whole table.** The other three quadrants are the same
  numbers read backwards or negated, and writing the three reflections out is
  both smaller than four tables and an explanation of why they are what they
  are.
* **The angle wraps here and nowhere else.** `nome.cssvalues`' `angle-of`
  deliberately does not — `calc(2turn + 50deg)` is 770 degrees, and an addition
  that wrapped would be a wrong answer rather than a large one — so the wrap
  belongs to the consumer that needs a *direction*.

## §3.4.3's three steps, in order

> If the **first** color stop does not have a position, set its position to 0%.
> If the **last** … 100%. … If a color stop … has a position that is **less
> than** the specified position of any … before it, set its position to be
> equal to the **largest** … before it. … If any color stop **still** does not
> have a position, then, for each run of adjacent color stops without
> positions, set their positions so that they are **evenly spaced** between the
> preceding and following color stops with positions.

The order is the rule. A backwards stop is dragged forward *before* the runs
are spread, so it changes where its neighbours land — a reader who spread first
would spread through the wrong gaps. `stops-both` is the case: `red, lime 40%,
aqua, yellow 20%, blue` puts yellow at 40% and then aqua at 40% too.

**A percentage is of the gradient line, not of the box.** Invisible while the
line runs along a side, and 30% of 339px rather than of 301px the moment it
does not — `stops-angled` is what says so.

## What Chrome does that the specification does not

* **It nudges two coincident stops apart by one layout unit**, so the hard
  transition between them stays hard. `stops-backwards` comes back as
  `0, 11558, 11559, 19264` where the fixup gives `0, 11558, 11558, 19264`; the
  gate's two units of slack covers it.
* **It merges stops that land on the same point.** `red, lime 40%, aqua,
  yellow 20%, blue` is four stops in the file where five were declared, so that
  case is recorded in the corpus as one it could not read rather than as an
  expectation.
* **A first stop that is not at the start makes it insert a flat segment**, and
  the bounds stop being the stops. Every fixup case here therefore leaves both
  ends without positions of their own — which exercises step one anyway.

## §3.2's ending shape

A radial gradient prints as a PDF **radial** shading (type 3), and PDF has no
elliptical one — so Chrome writes a *circle* and squashes it with the pattern's
matrix. The y radius is the circle's times what the matrix does to y, and the
centre has to come back through the same matrix to be in pixels again. With
that, all four keywords and both shapes read exactly.

**A corner ellipse is its side ellipse times the square root of two**, and that
is not an approximation. §3.2 says a corner shape *"has the same aspect ratio
as it would if closest-side were specified"* — so the ratio is `a:b`, the
corner it must pass through is at exactly `(a, b)`, and an ellipse of ratio
`a:b` through `(a, b)` has radii `a√2` and `b√2`. The general case never
arises, because the corner and the ratio are the same two numbers.

**A circle through a corner is the one that needs the diagonal.** `lu-hypot`
gives it as a **floor** — the largest integer whose square does not exceed the
sum — by bisection in sixty-four bits, for SPEC §7's reason: `sqrt` is a
floating-point function and four languages round it four ways at the last bit.
Two lengths at the limit square to 1.4 × 10¹⁸, which an i32 cannot hold and an
i64 can with room to spare; scaling the smaller by the larger first would put a
rounding *inside* the square root instead of after it.

**And a circle's closest side is the nearest of all four**, not one per axis.
That is the difference between the two shapes, and it is the mistake a reader
makes: an ellipse takes the nearest side *in each axis*, a circle takes one
number. `r-circle-closest-side` is 60.9px where the ellipse is 120.4 × 60.9.

The centre may be **outside the box** — `at -40px 250px` — so every distance is
taken by absolute value rather than assumed positive.

## §3.3's repetition, and the two things Chrome will not do

> the color-stops are repeated infinitely in both directions, with their
> positions shifted by multiples of the difference between the **last**
> specified color-stop's position and the **first**

So the period is *that difference* — not the line's length, and not the
distance between the outermost stops after the fixup moved them. And *"in both
directions"* is the whole of why the remainder is taken towards negative
infinity: a point before the first stop is in the **previous copy**, not in a
mirror of the next one.

**A repeating gradient does not print as geometry.** Chrome writes it as a
function-based shading whose function is a PostScript program — the tiling
lives inside `dup truncate sub`, and the period is buried in the shading's
matrix and domain. So this corpus is **drawn** instead, with stops that make
hard edges: two colours, each held across part of the period, so the boundary
is a step a screenshot resolves exactly. 536 colour changes across seven
gradients, every one of them where the module puts it.

**And §3.3's degenerate rules are two divergences.** When the period is zero
the specification says to *"find the average color of the gradient and render
the gradient as a solid-color image equal to the average color"*, and works one
out: `repeating-linear-gradient(red 0px, white 0px, blue 0px)` is *"a solid
light-purple image (equal to rgb(75%,50%,75%))"*.

* Chrome renders that one **pure blue** — the last stop.
* And `repeating-linear-gradient(red 13px, blue 13px)` it renders as **nothing
  at all**, letting the page show through.

`gd-average` follows the specification, and the gate pins the worked example by
name. Four mutations wanted laws the corpus could not reach: **one stop is its
own average**, **the colours are premultiplied before they are weighed** (an
opaque stop and a transparent one of the same colour average to that colour at
half alpha), **the average is rounded and not truncated**, and **a period of
nothing stands still** rather than dividing by nothing. The algorithm is the trapezium rule under another name: every stop is
counted once for the gap on each side of it, at half the weight, which makes
the two ends count half as much as an even sampling would. A period of nothing
is not a division by nothing — *"the remaining color-stops equally spaced
between them"* makes every gap the same, so the arbitrary distance cancels and
the weights are one over the number of gaps.

## css-images-4 §3.3's cone, and the arctangent it needs

> Rays are then drawn emerging from the center and pointing in all directions,
> with the color of each ray equal to the color of the gradient-line where they
> intersect it.

So a conic gradient is an **arctangent** and then the same stop list every
other gradient has, with a turn where a line's length would be. And the centre
does not change the picture, only where it is — the specification says as much:
*"since color stop positions always resolve to angles, the only effect of the
`at` is a 2D translation of the gradient"* — which is why `gd-conic-at` takes
an offset and not a centre.

**The arctangent is the sine table read backwards**, not a table of its own.
The cross product of the answer's direction with the vector is zero and falls
through zero exactly once in any half turn, so the quadrant is read off the two
signs and thirteen halvings settle the rest to a single unit. A second table
would be a second thing to get wrong, and would have to agree with the first at
every quarter. It is done in sixty-four bits, because a sine is 65536 and a
page is tens of thousands of layout units across.

**And an angle is in its turn.** A ray a hair west of north is at
359-and-something degrees, and the bisection's upper end there is the whole
turn itself — the same direction as nothing, which has to come back as nothing
or a stop list would be asked about a position past its end.

**And the centre has no angle.** A ray needs a direction and the centre is
where they all start, so nought is the answer — a choice, and the alternative
is to leave a pixel of a gradient undefined.

### Two half-pixels that were most of the measurement

A conic gradient does not print as geometry either — PDF has no conic shading —
so the corpus is **drawn**, with hard-edged sectors, and read round a circle of
sixty pixels. Two corrections were needed before the numbers meant anything,
and each was worth about half a degree where the whole measurement resolves
about one:

* **The angle recorded is the sampled pixel's own**, computed back from its
  integer coordinates, not the angle that was aimed for. A point on a circle of
  sixty pixels lands half a pixel from where it was aimed.
* **A pixel's centre is half a pixel past its index.** The gradient's centre is
  a *point* on the grid, so the offset is measured from the pixel's centre to
  it.

With both, all sixteen sector boundaries across eight gradients bracket the
angle the module puts them at.

## §3.4.2's transition hint, and the exponent under it

A `<percentage>` on its own between two stops is not a stop. It says **where
the halfway colour goes**, and §3.4.2 turns that one number into a curve for
everything between the two stops it sits in:

> Let `H` be the location of the color hint, `P` the percentage distance from
> the first stop to the point, and `C` the color weighting at that point. Then
> `C = P^(log_H(.5))`.

`test/gradient/hints.txt` is eight of those curves, per Chrome. **The hint is
recorded in the colour, not in the geometry.** A hinted gradient prints as a
type-3 *stitching* function: the pieces are straight, the `/Bounds` say where
each begins, and with pure red at one stop and pure blue at the other, the blue
component of a piece's endpoint **is** the weighting `C` at that position. So
nine points of each curve are read straight off the PDF with nothing rendered
and nothing sampled.

**The one value every row confirms is the hint's own.** In each of the eight,
the weighting at the hint's position is `32768` — exactly half — which is the
whole of what §3.4.2 says a hint means, and the only value the arithmetic has
to reach exactly whatever it did on the way.

**A hint at the midpoint is dropped, and its being droppable is the point.**
Chrome writes that gradient as a single exponential rather than a stitched
curve, because there is nothing to bend: §3.4.2's own note says that a hint
exactly halfway `happens to produce the ordinary linear interpolation`. The
gate checks that case against the straight line instead of against a corpus.

### A power, from a logarithm and roots of two

`log_H(.5)` and `P^e` are the first things in the engine that are not a ratio
or a polynomial, so `nome.pow` is a new module — at 65536, the scale
`nome.trig` already writes fractions at, so that a caller mixing them needs no
conversion. Neither half uses a table:

* **The logarithm comes out a bit at a time.** For a value in `[1, 2)`, square
  it: if the square reached two, the next bit of the answer is one and the
  square is halved. Sixteen squarings, sixteen bits, and the only operations
  are a multiply and a comparison.
* **The exponential is a product of roots of two.** `2^-f` is `2^(-1/2)`,
  `2^(-1/4)`, `2^(-1/8)` … over the bits of `f`, and each root is the square
  root of the one before — so the constants are *made* on the way rather than
  stored, and there is no table to disagree with the logarithm's.

Two orderings had to be got right. The chain starts at `sqrt(1/2)` and is
rooted **after** each multiply, not before; and the whole halvings are applied
**last**, after the fractional product, because a value shifted down first has
lost the bits the multiplications would have used. The first arrangement was
wrong by a quarter at its worst; `kin/scripts/pow` now measures the module
against `math` over its whole range and finds the logarithm within 0.000024 of
one, the exponential within 0.000238, and the power within 0.000301 — against
which the hint curve agrees with Chrome's to within **14 units in 65536**, a
five-thousandth of the way between two colours.

### What the mutations found

Twenty-four, and the three that lived are recorded rather than engineered
away. Two are guards the arithmetic below already satisfies — an exponential
of a positive argument comes out at one anyway, and a base of one comes out at
one anyway — and they stay because they state the domain, and because removing
them would rest on four languages agreeing about the remainder of a negative
number. The third is the **rounding of the final halving**, worth at most one
unit in 65536 where the root chain's own error is fifteen times that; a bias
law was added to look for it, on the grounds that a division which truncates
loses half a unit *every* time rather than half the time, and it could not
separate the two.

Two mutations found holes in the gate and one found dead code:

* the sweep for a very small exponential **stopped one halving short** of
  where `2^n` leaves an i32, and `pw-exp2` is public;
* no case put a hint **and** a position at the same end — which is the one
  place `gd-hint`'s rules disagree, because a stop's own position keeps the
  stop's own colour whatever a hint sitting on it asked for;
* and a second guard on the logarithm's sign was unreachable, because the
  hint guards above it already hold the hint between nothing and one. It is
  deleted, and the comment there now says which guard keeps the divisor away
  from zero.

## What is not here
* **The colours themselves**, which are `nome.cspace`'s, and the painting,
  which is the display list's.

(D403, D404, D405, D410, D411.)
