# Paint order

CSS 2.1 Appendix E, vendored at `css2-zindex.html`. `bb paint`.

The rest of CSS says what a box *is*. This says in what order the boxes reach
the page, and it is the first question the emission stage has to answer,
because a display list is an **order** before it is anything else.

## A stacking context is not a box tree

Appendix E's ten steps sort a context's descendants into six groups — negative
`z-index`, in-flow block backgrounds, floats, content, `z-index: auto` and
`z-index: 0` positioned boxes, then positive `z-index` — and only the last
three recurse the way a reader expects. The other three interleave descendants
from all over the subtree, which is why painting cannot be a single walk of the
tree.

The most visible consequence is that **a block's background and its text are
not adjacent**: step 4 paints every in-flow block's background and border,
*then* step 6 paints every one of their line boxes. A box's own background can
be several other boxes away from its own text.

## The hard part is the pseudo stacking context

Said three times in the same words — of floats, of `z-index: auto` positioned
boxes, and of inline-blocks:

> Treat the element as if it created a new stacking context, but **any
> positioned descendants and descendants which actually create a new stacking
> context should be considered part of the parent stacking context, not this
> new one.**

So a float paints its own in-flow content as a unit — nothing slides between a
float's background and its text — while a positioned box inside that float
*escapes* to the float's own stacking context and is painted at step 8 or 9,
over everything the float drew. Half a stacking context, and the half it is
missing is the half that sorts.

The sharpest case: a `z-index: -1` box written inside a `position: relative`
parent paints **beneath that parent**, because `z-index: auto` cannot contain
it. Give the parent `z-index: 0` instead and it can, and the child paints
between the parent's background and everything after it. That single keyword
is the whole difference, and it is the difference between step 8's two halves:
`z-index: 0` makes a real stacking context, `auto` does not.

## Which boxes make a real stacking context

CSS 2.1's answer and only that: the root, and a positioned box whose `z-index`
is not `auto`. Later specifications add triggers — opacity, transforms,
filters, isolation, containment — but none of them changes the *order*, only
which boxes are subject to it, so that belongs to the caller that computes the
flag rather than here.

## A block has no content phase of its own

Step 6 paints "each box that is a child of that element, in that line box, in
tree order". The line boxes, not the block. A block with only block children
paints nothing at step 6 at all, and that is not an omission — there is
nothing there to paint. What paints is a run of text, a replaced element, or
an inline box's own background.

**An inline box's background is painted in the line**, not at step 4. That is
what separates an inline box from a block one, and it is why a float slides
*over* a block's background but *under* an inline's.

## Every outline is last

> Implementations that do not draw outlines in steps above must draw outlines
> from this stacking context at this stage. (It is recommended to draw outlines
> in this step and not in the steps above.)

A recommendation, so it is taken. "From *this stacking context*" is doing work:
a pseudo unit has no step 10 of its own, so the outlines of the boxes inside a
float are drawn by the real stacking context that encloses it. Membership for
step 10 therefore walks up *through* pseudo boundaries where step 4's
membership stops at them — two different questions that look like one.

## Two orders stated rather than walked

A table's backgrounds are one phase here, with `pa-table-layer` naming the
seven layers in order: table, column group, column, row group, row, cell, then
**all** the borders. Outside in, and the borders last rather than with the box
they belong to — a cell background covers a column background, and every
border covers every background. The boxes those layers belong to are a table
painter's, and this module does not model them; the order is stated, the boxes
are not.

The same for a run of text: `pa-text-layer` gives underline, overline, the
text, line-through. The text sits between the lines that go *under* it and the
line that goes *through* it, which is the only order that leaves a
strikethrough visible and an underline not covering the glyphs.

## One function and not three

kin has no mutual recursion — a pair of functions calling each other cannot be
written — and step 6 paints an inline-block, which is a painting unit in its
own right. So the three shapes are one function with a mode: a real stacking
context runs all ten steps, a pseudo unit runs steps 2, 4, 5 and 6, and the
line walk runs step 6's inner part. The mode is exactly the specification's own
distinction, so what the flag skips is precisely the three steps that sort.

## Fifteen mutations, one equivalent

The survivor drops the guard that stops a pseudo unit running step 8. It
survives because no positioned box is ever *in* a pseudo unit's group — they
escape — so the loop finds nothing either way. That is a fact about the escape
rule rather than about which steps a mode runs; the two agree today and would
part the moment step 8 covered anything that does not escape, so the guard
keeps its line.

One other was first caught by a Go compile error, which is not a catch, and was
rewritten to compile and re-run.

## What the gate checks

The corpus records **whole orders**, not spot checks: every case writes out the
complete sequence of (box, phase) pairs from the canvas up. An order is exactly
the kind of answer where a spot check passes while the thing is wrong.

The second opinion walks the same ten steps from the specification's list in
Go. Six invariants hold whatever the tree is: every box is painted; a box's
phases are in order; the root's background is first and goes over the canvas,
never as an ordinary background; a stacking context is painted **contiguously**,
nothing from outside it appearing between its first phase and its last; and
negative `z-index` contexts precede everything their parent puts down while
positive ones follow it. The sweep runs them over 2,187 trees.

## The later triggers' specifications (D1436)

Fetched 2026-12-02 from the W3C's dated `/TR/` pages, byte for byte, so that
`kin/stacking.kin` and `kin/paint.kin` quote sentences `bb paint` can read
back. Each is the version `/TR/<shortname>/` served that day:

| File | Source | Status | SHA-256 |
| --- | --- | --- | --- |
| `css-contain-2.html` | https://www.w3.org/TR/css-contain-2/ | WD (Bikeshed 2022-01-14) | `d26c8b725efe73df0f4ec215f44903d5128b3d61e74654f92f0d37be3631bfb9` |
| `css-contain-3.html` | https://www.w3.org/TR/css-contain-3/ | WD (Bikeshed 2022-07-29) | `7e6b410172bfecf8b5fcccca2c5d6862ea87b81f20c34cd508934199f5373ec7` |
| `css-will-change-1.html` | https://www.w3.org/TR/css-will-change-1/ | CRD (Bikeshed 2022-03-01) | `66d3e479cd2b49c5998afa78cb8a571235c04fa42c3a47a053494d296b1bd9f4` |
| `css-position-3.html` | https://www.w3.org/TR/css-position-3/ | WD, revision `01d6cc6f` | `3c8a8120af2c32d9259eb2feb80506cadffb29c716dbf571b9c1154ab06079a6` |
| `filter-effects-2.html` | https://www.w3.org/TR/filter-effects-2/ | FPWD, revision `3562dab0` | `17a3725256a76e6c24e55d98e9d1b5592eed6c95d2942fbaa0e022f2c3745691` |

`compositing-1` (P5.2's, `test/surface/`) already said that a blend mode
other than `normal` `must establish a new stacking context`; the ROADMAP leaf
that called it unreadable had searched for the isolation sentence only.
css-transforms-2 (`perspective`, `preserve-3d`) is `test/transform/`'s.
