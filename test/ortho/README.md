# Orthogonal flows

A box whose `writing-mode` is perpendicular to its containing block's
**establishes an orthogonal flow**, and then two writing modes are in play at
once. `nome.geom`'s conversions take one — which was right while every box
shared its container's — so this is where two meet, and `nome.geom` stays
single-mode on purpose: each of its conversions takes exactly the one mode its
phase uses, and `nome.ortho` decides which.

The spec's own note on §7.3 reads: *"We appreciate feedback in general, but we
are particularly interested in feedback on this particularly complicated
section."* That is a fair warning.

`bb ortho` exits non-zero on any failure. 216 checks.

## Two phases, one mode each

§7.3 divides layout in two, and the whole of the section is which mode
governs which:

| phase | what it decides | whose mode |
| --- | --- | --- |
| **sizing** | the width and height of the box | **the box's** |
| **positioning** | the offsets, margins, borders, padding | **the containing block's** |

So a vertical child in a horizontal parent takes the parent's physical
**height** as its available **inline** size — and that same child's vertical
margins collapse with its horizontal parent's, even though they are in the
child's *inline* axis. §7.4 says it again for the box properties: flow-relative
directions are calculated with respect to the writing mode of the containing
block.

**The mistake the section exists to prevent is using one mode for both**, and
it is not a careless mistake — it is what you get by writing the obvious
thing. So `or-place-x` and `or-place-y` take both modes and use each for
exactly one phase, which makes a call site that got it wrong wrong *at the
call site*.

## Parallel or perpendicular is a question about axes

Five modes make twenty-five pairs, and the classification is not a comparison
of the modes: it is whether the two agree about which axis is the block one.
**Direction does not enter into it** — a direction reverses an axis and does
not rotate one, the same fact `nome.geom`'s size conversion relies on — so
`or-perpendicular` takes no direction at all, and `vertical-rl` is parallel to
`vertical-lr`.

The gate checks all twenty-five pairs, and that the two answers are
**exclusive and exhaustive**: every pair is exactly one of the two, which is
what makes "orthogonal flow" a well-defined noun rather than a description.

## §7.3.1's opposite

The usual case in CSS is a containing block with a definite inline size and an
indefinite block size — an `auto` height, whose block size depends on its
contents. Putting a box in an orthogonal flow produces **the opposite**:

| | available inline | available block |
| --- | --- | --- |
| a parallel box in an `auto`-height container | definite | **indefinite** |
| a perpendicular box in the same container | **indefinite** | definite |

That is the whole reason the swap needs a function and not a comment.
`nome.lu`'s not-a-length travels through it untouched, so definiteness swaps
with the axes and a percentage in the orthogonal box's inline axis cannot be
resolved.

**The swap is its own inverse**, and the gate says so over every pair: the two
axes together always account for both of the container's sizes, and they are
never equal. A version that swapped one axis and forgot the other passes every
named check and fails these.

## The fallback is total

When the available inline space is indefinite, §7.3.1 falls back to the
smallest of three candidates: the containing block's fixed inner size, the
nearest ancestor scrollport's, and the initial containing block's. Each may be
"not fixed" — `lu-none` — except the initial containing block, **which never
is**, and that is what makes the fallback total.

The property worth stating: an orthogonal box does not fail to lay out. It
lays out against a stated fallback, and the gate checks that the answer is
never the not-a-length, even when two of the three candidates are missing.

Zero and negative candidates are candidates, because both are sizes — the same
reason the sentinel is neither.

## The compatibility anchor

When the two modes are equal, `or-place-x` is exactly `gm-x`. The gate checks
that for every mode and both directions, which makes the orthogonal case the
**general** one and the old one a special case of it — rather than two code
paths that have to be kept in agreement.

## The check that was vacuous

The first version of "a square box's placement ignores its own writing mode"
compared two placements in a `horizontal-tb` **ltr** container. In an ltr
container the x *is* the inline offset and the box's size never enters the
answer, so the check passed for any size conversion at all — including none.

Measuring back from the far side is what puts the size in the arithmetic, so
the container is `rtl` now and the answer is `1280 − 64 − width`. The
companion check is the one that discriminates: a non-square box's width is its
**block** size when its own mode is vertical and its **inline** size when it
is horizontal, so the two differ, and a placement that took the size in the
container's mode gets both wrong.

## What a mutation pass says

Twelve mutations, all caught, none survived:

| mutation | checks lost of 316 |
| --- | --- |
| the placement offsets the box in its *own* mode | 42 |
| `or-parallel` is not the complement of `or-perpendicular` | 47 |
| `or-place-y` offsets in the box's mode | 29 |
| the available-space swap only swaps one axis | 27 |
| `or-perpendicular` compares the modes instead of the axes | 26 |
| a parallel box swaps too | 23 |
| the swap is unconditional | 23 |
| the placement sizes the box in its *container's* mode | 14 |
| the fallback lets the not-a-length through | 4 |
| the fallback takes the last candidate rather than the smallest | 3 |
| `or-indefinite` tests for zero | 2 |
| the fallback ignores the scrollport | 2 |

## The margin that was one check, and what widening it took

The first version of this gate had 216 checks, and the three mutations that
attack §7.3's central rule — each phase using the wrong mode — cost **6**,
**10** and **1**. One. `or-place-y` offsetting in the box's own mode was
caught by a single check: §7.3's worked example, in the one container where
the two answers differ.

That is a gate that passes for the right reason once and by luck everywhere
else. The obvious repair — more hand-computed placements — would have been
the implementation restated in Go, which the geometry corpus already refused
for the same reason.

What was added instead is a property:

> The box's own writing mode enters a placement **only** through the size
> conversion, and never through the offset. So a box is placed where a box of
> the same *physical* size, written in the container's own mode, would be.

The left side of that equation converts the size in the box's mode and the
offset in the container's; the right side describes the same physical box in
the container's mode, so its size conversion is the identity. The two agree
exactly when the offset ignored the box's mode. Over all twenty-five pairs and
both directions it is 100 checks, and it takes the three central mutations from
6, 10 and 1 to **14, 42 and 29**.

It is worth noticing what the table looks like without it. The mutations that
break the *classification* cost 47 and 26 — not because the classification
matters more, but because twenty-five pairs times two answers is simply a lot
of checks. Check counts measure how often a corpus asks a question, not how
much the answer matters, and the only defence against mistaking one for the
other is to ask whether the central rule is carried by more than a handful of
rows.

## What it does not cover

- **Auto-sizing an orthogonal flow root** (§7.3.2, §7.3.3) — the shrink-to-fit
  formula `min(max-content, max(min-content, constraint))`, and the
  requirement that a block container with infinite available inline space
  triggers multi-column layout so documents do not come out T-shaped. Both
  need min-content and max-content sizes, which are P3.5's, and columns,
  which are P4.
- **The dependency inversion §7.3 requires**: when a shrink-to-fit box's child
  establishes an orthogonal flow, the child's sizing phase must run *first*
  and its used block size becomes an input to the parent's inline-size
  formula. That is a change to the order layout runs in, so it belongs with
  the layout that runs.
- **Flooring and capping the fallback candidates.** §7.3.1 words each as an
  inner max size floored by an inner min size; resolving `min-` and `max-`
  against a percentage basis is P3.5's, so a candidate arrives here already
  resolved or as the not-a-length.
- **Fragmenting orthogonal flows** (§7.3.4, informative): breaks occur between
  line boxes and not inside them, and content that spills outside the root's
  pagination stream need not print. P3.14.
