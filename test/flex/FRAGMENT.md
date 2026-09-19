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

---

# A flex item's automatic minimum size

css-flexbox-1 §4.5, `bb automin`. The keyword is the **initial value** of
`min-width` and `min-height`, so this is what every flex item does unless an
author says otherwise.

## A scroll container is zero, and that is not an exception

> …the used value of a main axis automatic minimum size on a flex item whose
> computed `overflow` value is **non-scrollable** is its content-based
> minimum size; for scroll containers the automatic minimum size is zero, as
> usual.

Something that scrolls has already been told what to do when it does not
fit, so there is nothing for a minimum to protect.

## Replaced and non-replaced content disagree about which suggestion to take

> For **replaced** elements: use the **smaller** of the content size
> suggestion and the transferred size suggestion (if one exists), capped by
> the specified size suggestion (if one exists).

> For **non-replaced** elements: use the **larger** of the content size
> suggestion and the transferred size suggestion (if one exists), capped by
> the specified size suggestion (if one exists).

Smaller for one and larger for the other, and the reason is what the content
can do when it is squeezed: **an image scales**, so the smaller suggestion is
still a size it can be shown at; **a paragraph does not**, so the larger
suggestion is the one that keeps its longest word on the line. An
implementation that used one rule for both would either crush images or
refuse to wrap text.

The corpus has the pair both ways up, so the asymmetry cannot be mistaken for
a coincidence of which number happened to be bigger.

## Two clamps, in opposite orders

> **transferred size suggestion**: …that size (**clamped** by its minimum and
> maximum cross sizes if they are definite), **converted** through the aspect
> ratio.

> **content size suggestion**: the min-content size in the main axis,
> **clamped** … by any definite minimum and maximum cross sizes **converted**
> through the aspect ratio.

The transferred suggestion is clamped in the **cross** axis and converted
after. The content suggestion is already in the **main** axis, so it is the
**bounds** that get converted. Two sentences, two orders, and doing either
the other way round gives a different number whenever the ratio is not one —
which the corpus shows: a preferred cross size of 30 under a maximum of 10
through a 3:1 ratio is 30, where converting first would give 10.

## The ratio arrives already oriented

`ratio-main` to `ratio-cross`, so this module never asks which axis is which.
A row container and a column container hand it over the other way up and
everything below is the same arithmetic — which is how `nome.flexline` is
written too.

## Twelve mutations, and the twelfth deleted a line

Eleven are caught, including both clamp-order traps. The twelfth removed a
floor at zero and changed nothing — because **every size here is a used CSS
size and so is not negative**: a min-content size, a preferred size, a
minimum or a maximum, and a ratio of two lengths. Nothing below can produce a
negative, so the guard was a line that never fires, defending a caller that
cannot exist. §4.5 asks for no such clamp either; the only zero it names is
the scroll container's.

The line is gone. The gate still asserts the answer is never negative — it
now holds by the contract rather than by a clamp, which is the stronger
statement.

## What the gate does beyond the corpus

A second implementation transcribes §4.5's four definitions with an explicit
"have I got one" beside each suggestion, where the module encodes "no
suggestion" as a sentinel. Agreement means the sentinel is never being
mistaken for a size, which is the failure that encoding invites.

Then a sweep of 112,500 input shapes — scrollable and not, replaced and not,
with a ratio and without, and each of the four optional sizes present and
absent — checking that the answer is never negative, never exceeds a definite
maximum main size, and is always zero for a scroll container.

---

# Collecting flex items into lines

css-flexbox-1 §9.3 step 5, which comes before resolving any flexible length:
the items have to be in a line before a line's free space means anything.
`bb flexline`.

## It is `nome.fragmentainer`'s fill, and the specification says so

> Otherwise, starting from the first uncollected item, collect consecutive
> items one by one until the first time that the next collected item would
> not fit into the flex container's inner main size (**or until a forced
> break is encountered, see § 10 Fragmenting Flex Layout**). If the very
> first uncollected item wouldn't fit, collect just it into the line.

Greedy, atomic items, at least one a line, and a forced break ends one — the
same four rules `fg-fill` was written for, and the parenthesis is the
specification joining them rather than this implementation doing so.

What flex adds is two things: `nowrap` takes everything onto one line
however little room there is, and the sizes are outer hypothetical main sizes
rather than block heights.

## "Would not fit", not "would fill"

> Note that the "collect as many" line will collect **zero-sized flex items
> onto the end of the previous line even if the last non-zero item exactly
> "filled up" the line**.

An item of no size fits in no space. `fg-fit`'s `used + h > room` says that
without a special case — and `>=` would not. The corpus has the note's own
shape: 60 and 40 exactly filling 100, then two zero-sized items joining them.

## An item's size can be negative

The specification notes it in parentheses, because an outer hypothetical main
size includes margins and a margin may be negative. Nothing in the fill
treats a size as a magnitude, so a negative one simply leaves more room for
the next item — which is what a negative margin is for.

## `wrap` and `wrap-reverse` collect the same items

The difference between them is the **order of the lines in the cross axis**,
not which items are on them. So `fx-collect` takes a single-line flag rather
than a `flex-wrap` value, and the reversal is the cross axis's business.

## And `nowrap` takes no notice of a forced break

§10's Class A break opportunities are **between** flex lines, and a single
line has no such gap. The break value propagates outward instead, which is
`nome.linefrag`'s job — so the two modules agree about a case neither of them
handles alone.
