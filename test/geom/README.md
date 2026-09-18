# Geometry above the unit

`nome.lu` is a length and `nome.wm` is which way the axes point. This is what
you can say with both: a **size** has an inline and a block extent, an
**offset** is measured from the block-start and inline-start sides, and a
physical size and position are what a page wants.

Layout is written in the logical terms and painted in the physical ones, so
this conversion is the edge between the two halves of the engine.

`bb geom` exits non-zero on any failure. 170 checks.

## There are no size or offset records

A kin function answers one integer, so a pair has to live in an arena or be
passed as two arguments — and an arena row for every intermediate size would
be an allocation per layout step in an engine that allocates nothing. So a
size is two arguments and a conversion answers one component, which is also
what makes each conversion a function a corpus can ask about directly.

## The offset conversion is one rule, not four cases

Chromium writes it as a switch with a branch per writing mode and the offsets
spelled out in each. The rule underneath is:

> A block offset is measured from whichever physical side `block-start` maps
> to, and an inline offset from whichever side `inline-start` maps to.

Ask §6.4's table which side that is, then measure from it — and every one of
those branches falls out without any of them being written. Two sides measure
forward and two measure back: `top` and `left` are the origins of their axes,
so an offset from them *is* the coordinate; `bottom` and `right` are the far
ends, so the coordinate is what is left after the offset and the box itself
are taken off.

**Exactly one of the two logical axes is horizontal in every writing mode**,
which is what makes the question well posed: asking whether `block-start`
lands on a horizontal side decides which offset is the x, and the other is
the y.

## The checks are properties and one anchor

A corpus that re-derived the same rule in another language would be the
implementation restated — it would catch a typo and nothing else. So:

| kind | what it says |
| --- | --- |
| **the anchor** | `horizontal-tb ltr` is the case CSS2.1 states in prose everywhere: x is the inline offset, y is the block offset |
| **the round trip** | logical → physical → logical is the identity, in every mode and direction. An off-by-one in either direction of `outer − offset − inner` breaks it |
| **the corners** | a box at logical zero sits at the corner `block-start` and `inline-start` name; a box at the far logical corner sits at the **opposite** corner |
| **§6.1** | which dimension is which, and that the size conversion is its own inverse |

The boxes include the degenerate ones on purpose: a box the same size as its
container, a container with no room at all, and negative offsets — a box
pushed outside its container is a thing layout does, and the conversion must
not treat it as a special case.

## The corner property I got wrong

The first version asserted that the far logical corner is the far *physical*
corner — `(width − w, height − h)`. It fails nine of those twenty rows.

A box at the far logical corner is at the largest offsets from the **start**
sides, so it touches the block-end and inline-end sides — which in
`horizontal-tb rtl` is the container's **left**, not its right. Asserting the
bottom right is what a reader whose intuition is `horizontal-tb ltr` writes,
and that intuition is exactly what a writing-mode-aware engine exists to stop
being load-bearing.

The property as it now reads is better than the one I meant: the far corner
is *opposite* logical zero, which is what makes the conversion a bijection
over the box's range rather than merely correct at one end.

## What it does not cover

- **The constraint space and the fragment**, which are the rest of P3.4 — a
  size and an offset are what they are made of, and they are records rather
  than pairs, so they are arena rows.
- **Rectangles.** A rect is an offset and a size, and every operation on one
  is one of these four conversions applied twice; there is nothing for a rect
  type to add until something holds one.
- **Orthogonal flows**, where a box's writing mode differs from its
  container's, so the conversion needs two modes and not one. §7.3 is where
  that is defined and P3.4 is where it will be needed.
