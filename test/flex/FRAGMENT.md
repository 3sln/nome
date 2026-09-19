# Fragmenting a flex or grid container

The rules that *are* defined. P3.14 / P4.11, `bb linefrag`.

Specs vendored at `test/flex/css-flexbox-1.html` and
`test/grid/css-grid-2.html`.

## The largest unknown, read carefully

SPEC §13.3 calls this the largest unknown in the project, and both
specifications agree with it in the same words:

> The exact **layout** of a fragmented flex container is not defined in this
> level of Flexible Box Layout. — css-flexbox-1 §10

> The exact **layout** of a fragmented grid container is not defined in this
> level of Grid Layout. — css-grid-2 §13

But each sentence continues "**however, breaks inside a … container are
subject to the following rules**", and those rules are normative and precise:
eight for flex, five for grid, and nearly the same rules — grid's list is
flex's with the column cases removed.

So the unknown is narrower than its name. What is undefined is how the tracks
resize and where the content lands. What is defined is **where the break
opportunities are, how break values travel, and how much room the next
fragment gets** — and that is this module, so the undefined part becomes a
smaller question asked in one place rather than a fog over the whole of both
layouts.

## "Row" and "column" do not mean what they usually mean

The specification says so before it says anything else:

> For readability, in this section the terms "row" and "column" refer to the
> relative orientation of the flex container **with respect to the block flow
> direction of the fragmentation context**, rather than to that of the flex
> container itself.

So a "row" container is one whose **lines** stack along the direction the
pages break in, and a "column" container is one whose **items** do. The
module's names say that instead: `lx-across-lines` and `lx-across-items`.

A grid is always the first kind — its rows stack in the block direction —
which is exactly why css-grid-2's rule list is css-flexbox-1's with the
column cases removed.

## This is the rule §3.1.1 deferred to

`nome.breakprop` exempts a box that reorders its children, because
css-break-3 §3.1.1 says "except in layout modes which define more specific
rules to account for reordering and parallel layout (e.g. in flex layout or
grid layout)". **These are those rules.**

A flex item's break value does not go to its parent the way a block's does.
It goes to its **line**, because a line is what a break can happen between —
and then the first line's `break-before` and the last line's `break-after`
go to the container, which is §3.1.1's shape again with the line standing in
the middle.

## Every item on the line, not just the first

The items on a line sit **beside** one another, so there is no break
opportunity between them to carry a value: any of them asking for a break is
asking for it before the line. That is why `lx-line-before` folds every item
on the line and not the first one only, and the second case in `fragment.txt`
is the one that tells the difference.

Across **items** it is the other way: only the first item's `break-before` and
the last item's `break-after` reach the container, because "forced breaks on
other items are applied to the item itself" — they stay where they are, as
ordinary Class A breaks between siblings.

## A forced break inside an item reaches no sibling

> A forced break inside a flex item effectively increases the size of its
> contents; **it does not trigger a forced break inside sibling items.**

`lx-forced-reaches-siblings` answers zero and exists to be the place that
says so. Items on a line are laid out in parallel, so a break inside one of
them is not a position in the others; a reader who expected a page break in
the first column of a row to cut the second column too would be reasoning
about a block container. The break makes its **own** item taller, and the
line grows with it.

## The room left is clamped at zero, in the specification's own words

> If as a result of this adjustment the available space becomes negative, it
> is set to zero.

The clamp is there because the container's own height is a number an author
wrote: a container told to be 100 tall that has already spent 120 across two
pages has nothing left to give, and negative room would give it back. The
gate sweeps every room against every amount consumed and checks that the
answer is never negative, never larger than the room, and never grows as more
is spent.

## Moving the whole fragment needs both conditions

> If the first fragment of the flex container is **not at the top of the
> page**, and **none** of its flex items fit in the remaining space on the
> page, the entire fragment is moved to the next page.

The first condition is what makes it terminate: a fragment already at the top
of a page has nowhere better to go, so it stays and overflows rather than
being moved for ever. All four combinations are in the corpus, because the
condition a reader is most likely to drop is the one that stops the loop.

## Fourteen mutations, and the gap was the rule nothing tested

Thirteen are caught. The fourteenth folds *every* item's `break-before` into
an across-items container, and it survived because no case had a **later
item asking for a break the first one did not** — which is exactly the rule
"forced breaks on other items are applied to the item itself" going
unchecked. The last two containers in `fragment.txt` are that case and its
mirror.

## What is still unknown, and it is the layout

Everything above is the specified part. What remains is what both specs
decline to define and what browsers disagree about: **how a fragmented
container's tracks resize**, which css-grid-2 §13.1 sketches in a section
that calls itself non-normative, "a rough draft of one possible fragmentation
algorithm" that "still needs to be severely cross-checked with the
[CSS-FLEXBOX-1] algorithm for consistency".

That is a written decision against observed behaviour per SPEC §13.3, and it
is not made here. What this module buys is that it is now the *only* thing
left unmade in this area.
