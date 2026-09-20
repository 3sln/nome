# Where a box-shadow falls

css-backgrounds-3 §6.1.1, vendored at `../background/css-backgrounds-3.html`.
`bb shadow` — 19 shadows against Chrome, **27 of 27**, eleven mutations of
which one found dead code.

`nome.shadow` says what rectangle a shadow covers and with what corners.
§6.1.2's blur is a Gaussian over those pixels and §6.1.3's ordering is the
display list's; this is the shape underneath both.

## Two shadows, and they are not mirrors of each other

> An **outer** box-shadow casts a shadow as if the **border-box** … were
> opaque … it is clipped **inside** the border-box. An **inner** box-shadow
> casts a shadow as if everything outside the **padding edge** were opaque …
> it is clipped **outside** the padding box.

So the two start from different boxes, and each is clipped by the box it came
from — which is why a shadow never shows through the element it belongs to.
The corpus proves the difference: `inset-border` puts a 13px border on the box
and the inner shadow moves in by it, corners and all.

## The spread moves the edges, and the corners follow by a cubic

> the shadow perimeter … is expanded outward … by **outsetting** the shadow's
> **straight edges** by the spread distance (and flooring the resulting
> width/height at zero) … To preserve the box's shape when spread is applied,
> the corner radii … are also increased … **However**, in order to create a
> sharper corner when the border radius is small … when the border radius is
> less than the spread distance … the spread distance is first multiplied by
> the proportion 1 + (r−1)³ …
>
> For example, if the border radius is 10px and the spread distance is 20px
> (r = .5), the corner radius of the shadow shape will be 10px + 20px ×
> (1 + (.5 − 1)³) = **27.5px**

That example is in the corpus as `cubic`, and Chrome draws **27.5px**.

**A square corner stays square** — at a radius of nothing the proportion is
1 + (−1)³ = 0, so a box with no rounding acquires none however far the shadow
spreads. **And the two branches meet**: at a radius equal to the spread the
proportion is 1, which is the *continuity* the sentence claims and what
`just-meets` checks against Chrome.

The rule lives in `nome.radius`, not here, because css-backgrounds-3 states it
**twice in the same words** — §4.2 for a margin box's corners and §6.1.1 for a
shadow's spread. Writing it once is the only way the two cannot drift apart.

And the cube is taken a third at a time: `d³ / amount²` overflows an i32 at any
realistic size if it is multiplied out, while `d/amount` twice through
`lu-scale` never leaves the range its operands were already in.

## Four cases that are two

The cubic is stated for a positive spread on an outer shadow, and again in a
parenthesis for *"the absolute value of a **negative** spread distance"* on an
inner one. Those are the two cases where the shape **grows**; the other two
shrink, and shrinking is a plain subtraction floored at nothing. So the sign of
the movement is the whole of the difference, and `sh-radius` takes one number:
how far the shape moved outward at that corner.

## Chrome does not follow the parenthesis

An inner shadow with a spread of **−20px** on an 8px corner should come out at
8 + 20 × (1 + (0.4 − 1)³) = **23.68px**. Chrome squares the corner instead.

`shapes.txt` records that case with what Chrome drew and the reason it is not
an expectation, per TESTING.md §4; the gate holds the sentence in place by
requiring that growing a corner is the same function whichever side asked for
it, which the outer cases pin against Chrome directly.

## Reading a shadow off a printed page

Every shadow in the corpus has a **blur of zero**, which is what makes it a
shape: a blurred shadow prints as a bitmap with no geometry left in it, an
unblurred one as a path.

* **The shadow is the path filled in the shadow's colour.** A page with a
  shadow on it fills at least two — the shadow, and the element's own
  background over the top — and the fill colour in force is what tells them
  apart.
* **An inner shadow is two subpaths, filled even-odd**: a rectangle covering
  everything the shadow touches, and the hole the light still reaches. The
  *hole* is the shape, and it is the smaller of the two because it is inside
  the other.
* Radii are read off the ends of the straight edges, exactly as
  `test/radius/README.md` describes, with `-1` where two arcs met.

Worst difference over nineteen shadows: **one layout unit**.

## What a browser cannot be asked

* **The width is floored and the position is not.** A spread that eats more
  than the box leaves a rectangle of nothing — §6.1.1's own *"flooring the
  resulting width/height at zero"* — but the corner it is anchored at is still
  where the insetting put it, because a caller clipping against an empty
  rectangle needs to know where it is.
* **A grown radius is bigger than it was and never bigger than adding the
  whole amount**, over every radius and every spread.

## One mutation found dead code

A guard against a negative amount in `rd-grow`. It cannot be reached: a shape
that moves the other way is sent to the subtraction instead, and at an amount
of *nothing* the first branch already answers, because a radius is at least as
big as nothing. Deleted rather than defended.

## What is not here

* **§6.1.2's blur** — a Gaussian with a standard deviation of half the blur
  radius, which is a filter over the shape rather than a shape.
* **§6.1.3's layering** — *"shadows are painted in reverse order"*, and the
  knockout that keeps a shadow out of its own box. Both are the display list's.

(D402.)
