# Multi-column

How many columns, how wide, and how tall they have to be to come out even.
P4.8, `bb multicol`.

`bb multicol` exits non-zero on any failure. **css-multicol-1 is vendored.**

| file | sha256 |
| --- | --- |
| `css-multicol-1.html` | `0768f4526ac5b4be220169db13f1db9fb617c81c8112062a9df4883078220d09` |

## Two questions with very different answers

**§3.4 is written out as a program.** Eleven numbered lines give the used
`column-count` and `column-width`, and `mu-count` and `mu-width` are those
lines. There is nothing to decide, so the corpus is a transcription check.

**§7 is a "should" and a sentence.**

> If columns are balanced, user agents **should** try to minimize variations
> in column height, while honoring forced breaks, widows and orphans, and
> other properties that may affect column heights.

So balancing is a written decision per SPEC §13.3.

## The balanced height, decided

**It is the smallest height at which the content still fits in the columns it
is allowed.** "Minimise variations in column height" is not something to
optimise directly — columns hold atomic blocks, so their heights are whatever
the blocks make them — but a shorter column box makes every column shorter,
and the shortest box that still fits is the one where the variation has been
squeezed as far as the content allows.

**And never shorter than the tallest block.** This is the correction the
corpus forced, and it is the commonest case there is: filling always makes
progress by overflowing a box rather than leaving it empty, so "does it fit in
*n* columns" is true at a height of **zero**. Two blocks in five columns
"fit" in two columns of no height at all, each hanging out of its own. A
column shorter than its own content has not been balanced; it has overflowed,
and a search that cannot tell the difference always answers nothing. So the
interval starts at `mu-tallest` rather than at zero.

**Found by halving the interval**, which is exact and terminates — because
more room never needs more columns, which is the property `bb fragmentainer`
asserts over every room there is. An engine that guessed a height and iterated
would need a rule for when to stop; this one has an answer, and the gate
checks both halves of the claim: at the answer the content fits, and one unit
shorter it does not.

**Where no height fits**, the answer is the whole flow. Forced breaks can
demand more columns than are allowed; the content then overflows into further
columns, which is what §8 describes, and the tallest the container need ever
be is the flow itself.

## The truncation goes at the end

`W := max(0, ((U + column-gap)/N - column-gap))` is real division in the
specification and integer division here, so the columns and the gaps between
them can come to a unit or two less than the container. The gate checks that
they never come to *more*, and that what is left over is less than the number
of columns — the truncation and nothing else. The slack is at the end, where
the last column's edge falls short, rather than every column being fattened by
a fraction.

## A zero column-width would be a division by zero

> For the purpose of finding the number of auto-repeated columns, the UA must
> floor the column size to a UA-specified value to avoid division by zero. It
> is suggested that this floor be 1px or less.

One layout unit — a sixty-fourth of a CSS pixel (SPEC §7) — which is the
smallest number this engine can hold and so the least the floor can distort.

## Not a multicol container at all

Line 01 exits when both properties are `auto`, so `mu-is-multicol` is a
question and not an assumption: such an element is an ordinary block, and a
caller that asked for its column count would get an answer to a question it
should not have asked. `mu-count` answers zero, which no real multicol
container ever does.

## Twelve mutations, one of them equivalent

Eleven are caught. One survives and is recorded rather than removed: delete
the early exit that hands back the whole flow when no height fits, and the
answer does not change — the search runs over an interval where nothing
satisfies the predicate, so `lo` climbs to `hi`, which *is* the whole flow.

It stays for the reason D322 kept a redundant floor: the early exit states
the rule, and leaving it to be derived from where a binary search happens to
land would make a stated rule an accident of a different one. A reader
deciding what a container does when its forced breaks demand more columns
than it has should find the answer written, not have to reason about the loop
below it.

The one real gap the pass found is the last case in `columns.txt`: a
container narrower than its own gaps. `W` comes out negative there, and until
that case existed the clamp that stops it was doing nothing the corpus could
see.

## What is not here

**`column-span`**, which interrupts the flow and splits a multicol container
into column rows — that is a box-tree question, and §7.1's own wording
("content in a multi-column line that does not immediately precede a
spanner") makes it the next thing rather than part of this one. **Column
rules and gaps as drawn**, which are paint. And **widows and orphans**, which
§7 names and which are about line boxes inside a block, not about the blocks.
