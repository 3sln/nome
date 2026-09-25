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

## The layout, which is decided and not read — D693

Everything above is the specified part. What follows is a **decision**, taken
because both specifications decline to define the layout and SPEC §13.3 carried
that as the project's largest open question.

**The decision is to take css-grid-2 §13.1 as the specification.** It is
labelled non-normative, calls itself "a rough draft of one possible
fragmentation algorithm", and asks the reader to "reference the rules above
instead as implementation guidance" — and it is still the only written
description of the undefined part, it is precise, and it is what Chromium's
grid fragmentation does: size the tracks once against an unlimited block size,
then let a row grow where its size came from *content* and fragmentation made
that content taller. D288's rule applies — an algorithm with no specification
takes its specification from the engine it must agree with — and here the draft
and the engine agree, so the draft is what gets written down.

### Size once, not per fragment

> Layout the grid … by using the fragmentation container's inline size and
> assume unlimited block size. During this step all `grid-row` `auto` and `fr`
> values must be resolved. … Layout the grid container using the values
> resolved in the previous step.

**Because the alternative does not terminate.** A row sized against the room
left on its page would make the row sizes a function of the pagination, and the
pagination is already a function of the row sizes. It is also what rule 5 of
both specifications asks for — "UAs should attempt to minimize distortion of
the container with respect to unfragmented flow" — and a track that keeps the
size it had unfragmented is the least distorted track there is.

`lx-sized-once` answers nought and exists to be the place that says so.

### A row grows where its size came from content

> If a grid area's size changes due to fragmentation (**do not include items
> that span rows in this decision**), increase the grid row size as necessary
> for rows that either have a content min track sizing function, or are in a
> grid that does not have an explicit height and the grid row is flexible.

Two cases, and both are cases where the size came from the content — directly
for a content min function, and through the leftover space for an `fr` row in a
grid with no height of its own. A row an author gave a length does **not** grow:
fragmentation is not a reason to disagree with them.

**A spanning item is excluded because it names no one row.** An item across
three rows that grew by ten has no answer to which of the three should be ten
taller, and every answer is arbitrary — so the draft declines to choose and so
does `lx-grows`. The item overflows its area, which is what an item taller than
its area does anywhere else in grid.

"Increase … **as necessary**" is a maximum and not a sum, which `lx-track-final`
is, and which two of the ten mutations are about.

### The container's own size, and the overflow that must not be measured twice

> If the grid height is `auto`, the height of the grid should be the sum of the
> **final** row sizes. … If a grid area overflows the grid container due to
> margins being collapsed during fragmentation, extend the grid container to
> contain this grid area (**this step is necessary in order to avoid circular
> layout dependencies due to fragmentation**).

The parenthesis is the whole reason extending is not the same as letting the
area overflow: an area whose end is past the container's would be measured
against a container that is about to move it, and the measurement would change
the container again. Extending is the fixed point of that loop, reached in one
step.

And a specified height is **not** recomputed, which §13.1 says by warning about
it: "if the grid's height is specified, steps three and four may cause the grid
rows to overflow the grid". A row that grew inside a container an author sized
overflows it, and that is the answer rather than a failure of it.

### The cross-check with flex is one mapping

§13.1 says it "still needs to be severely cross-checked with the
[CSS-FLEXBOX-1] algorithm for consistency", and this is that check.
css-flexbox-1 §10 has **no growth rule at all** — its eight rules say where
breaks go and nothing about sizes — so a flex container fragmented under its
own rules would have lines that never grow, and rule 3's "a forced break inside
a flex item effectively **increases the size of its contents**" would have
nowhere to land.

Reading §13.1 for both makes that sentence mean something, and the mapping is
exact: **a flex line is a grid row whose min track sizing function is
content-based**, unless the line's cross size came from a definite container
size — §9.4's "if the flex container is single-line and has a definite cross
size, the outer hypothetical cross size of that line is the container's inner
cross size", or §8.3's `align-content: stretch` — in which case it is a length.
`lx-line-min-kind` is that mapping, and the gate asserts the unification as an
equation rather than describing it: a flex line grows exactly when its size did
not come from a definite container size.

### Ten mutations

All ten red, and the two that matter most are the ones a reader would most
likely write: the growth as a sum rather than a maximum, and a definite
container making *every* line a length rather than only a stretched one.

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

---

# The cross axis

css-flexbox-1 §9.4 and §9.6, `bb flexcross`. §9.7 decides how a line's items
share the **main** axis; this is the other one, and it is three questions
rather than one loop: how big is the line, how big is each item in it, and
where does everything sit.

## A line can be taller than its tallest item

> Collect all the flex items whose inline-axis is parallel to the main-axis,
> whose `align-self` is `baseline`, and whose cross-axis margins are both
> non-auto. Find the largest of the distances between each item's baseline
> and its hypothetical outer **cross-start** edge, and the largest of the
> distances between each item's baseline and its hypothetical outer
> **cross-end** edge, and **sum these two values**.

The baseline group is measured from the baseline **outward**, in both
directions, and the two largest distances are added. So a line holding one
item 20 tall with its baseline in the middle and another 20 tall with its
baseline at the top is **30** tall, not 20 — because the two baselines have
to meet. That is the case a reader does not expect and the corpus leads with
it.

Everything else is measured whole, and the line is the larger of those two
numbers **and zero**. The zero is not defensive: negative margins make
negative outer cross sizes possible, and a line is a region of the page. It
is spelled as the running maximum's **starting value**, which is what taking
a maximum with zero is; a clamp afterwards as well would be one rule written
twice, and a mutation removing the clamp survived to say so.

## An auto cross margin takes an item out of the baseline group

The collection rule has three conditions and the third is the one that gets
missed: **both cross-axis margins non-auto**. An auto margin in the cross
axis is going to absorb whatever is left over (§9.6 step 1), so the item
cannot also be pinned to a shared baseline — it would be asking for two
positions at once.

The same condition appears again in §9.6 step 2: items are aligned per
`align-self` **only if neither cross-axis margin is auto**.

## Stretching has three conditions

> If a flex item has `align-self: stretch`, **its computed cross size
> property is `auto`**, and **neither of its cross-axis margins are auto**,
> the used outer cross size is the used cross size of its flex line, clamped
> according to the item's used min and max cross sizes.

`align-self: stretch` on an item whose cross size is a length stretches
nothing — the author said how tall it is. And where the clamps cross, the
**minimum wins**, because a minimum is applied last: a minimum of 60 under a
maximum of 25 gives 60.

## Equal amounts that add up exactly

> …increase the cross size of each flex line **by equal amounts** such that
> the sum of their cross sizes **exactly equals** the flex container's inner
> cross size.

Integers cannot do both: three lines sharing ten units get four, three and
three. The remainder goes to the first lines, so the sum is exact and the
amounts differ by at most one — "equal" as closely as a whole number allows
(SPEC §7). The gate checks the sum lands exactly, for every count and every
container size.

## Half a share at each end

`space-between` puts nothing at the ends and divides the rest between the
gaps. `space-around` gives every line an equal share and puts **half** of one
at each end — so the outer gaps are half the inner ones, which is the
difference between the two values and the thing a reader most often gets
backwards.

A single line makes `space-between` start-aligned, because there is no gap to
put the space in; `space-around` **centres** it, because its one share still
has two halves.

The offsets are **cumulative** — how much space has been inserted before a
line, not the size of one gap — because per-gap amounts do not divide evenly
and the ends have to land exactly. Reading the running total off a single
division puts the truncation where it cannot accumulate.

## Two of the six values are not safe

The slack can be **negative** — lines taller than the container — and §8.4
does not treat the six values alike there:

- `flex-end` still puts the **last** line's cross-end edge flush with the
  container's, so the lines hang off the *start*;
- `center` says it outright: "if the leftover free-space is negative, the
  lines will **overflow equally in both directions**";
- `space-between` falls back to **safe** `flex-start` and `space-around` to
  **safe** `center`, and *safe* means "aligned as if the alignment mode were
  `start`" once the content overflows — so both go to the start;
- `stretch` falls back to `flex-start` and grows nothing.

So the two distributing values are safe and the plain `center` is not: with
lines overflowing, `space-around` packs to the start while `center` still
straddles. An odd overflow cannot be halved, and truncating toward zero puts
the extra unit at the cross-end.

This was wrong when the module was first committed — every value returned
zero once the slack went negative — because the corpus never asked and the
sweep **skipped the overflow side entirely** (`if total > container {
continue }`). The sweep now runs there and asserts the four behaviours
above; putting the old line back turns three corpus cases and the sweep red.

## What the mutations said

Two of sixteen mutations survived, and they are not the same kind of
survivor. Each is a rule already implied by something else, but the *reason*
it is implied differs, and that is what decides whether the line stays.

**The zero floor is gone.** The running maximum starts at zero and the
baseline distances are non-negative, so the result cannot be negative before
the clamp ever runs. The clamp restated, four lines later and in the same
function, what the initialiser had already said. Two statements of one rule
in one function is one too many, so the clamp went and the initialiser
carries a comment naming it as §9.4's "and zero".

**The definite-size guard stays.** Removing `if the flex container has a
definite cross size` from the stretch rule also survives, because `ca-none`
is −1 and so makes the slack negative, which the `slack <= 0` test below
already refuses. But that is a fact about the **sentinel's sign**, not about
the specification: a sentinel chosen as a large positive number would turn
the coincidence into a bug, and nothing in the stretch rule would have
changed. The guard states a different fact from the one that happens to
cover it, so it keeps its own line and a comment saying why a mutation
survives there.

The distinction is worth stating once, because it recurs: delete a survivor
when the covering statement says the **same thing**, keep it when the
covering statement says a **different thing** that currently agrees.

---

# The main axis

css-flexbox-1 §9.5, with the values §8.2 defines. `kin/flexmain.kin`,
`bb flexmain`. §9.7 decided how big the items are and §9.4/§9.6 answered the
cross axis; this is the last question, and the specification asks it in two
steps that run **in order**.

## The order is the whole point

> 12. If the remaining free space is **positive** and at least one main-axis
>     margin on this line is `auto`, distribute the free space equally among
>     these margins. **Otherwise, set all auto margins to zero.**
> 13. Align the items along the main-axis per `justify-content`.

An auto margin eats the free space first, so `justify-content` is left with
nothing to distribute and has **no visible effect at all**. That is why
`margin-left: auto` on one item is the idiom for pushing the rest of a
toolbar over, and why adding `justify-content: center` to that toolbar does
nothing whatever. The two properties do not compete: the first one to run
wins outright.

## "Otherwise" covers zero

Free space of exactly none is not *positive*, so the auto margins collapse
rather than each taking nothing. That is the same answer by a different
route — but it also means a line that **overflows** zeroes its auto margins
and hands the negative space to `justify-content`, so the value the author
wrote is what decides where an overflowing line with an auto margin goes.

## `safe` again, on the other axis

The five values split exactly as the six `align-content` ones do, and for
the same one-word reason:

- `space-between` falls back to **safe** `flex-start` when the free space is
  negative *or there is a single item*;
- `space-around` falls back to **safe** `center` under the same two
  conditions — which, overflowing, is the start;
- and plain `center` has no `safe` in its clause and says the opposite in
  its own sentence: the items "will overflow **equally in both
  directions**".

So an overflowing `space-around` line packs to the start while an
overflowing `center` line still straddles. A single item makes
`space-between` start-aligned (there is no gap to put anything in) and
`space-around` **centred** (its one share still has two halves).

## Cumulative, so the ends land

Both distributions are read off a running total rather than a per-gap share,
as everywhere else in this engine: three items sharing fifteen units under
`space-between` get gaps of seven and eight, and the last item still lands
exactly on the main-end edge. The auto margins are shared the same way, so
two of them splitting eleven units get five and six rather than five and
five with a unit belonging to nobody.

## Seventeen mutations, none survived

All seventeen turned the gate red by assertion — including the four that
swap the two distributions for each other, the two that remove `safe`, the
one that makes `center` safe, and the one that rounds `center`'s odd unit to
the main-start.

The gate's second opinion is not the module's arithmetic written twice: it
is §8.2's prose turned into properties that pin the answer without computing
it — no two gaps differ by more than one, the ends are what each value says
they are, the pieces add up to the free space *exactly*, no gap is negative,
and step 12's margins take all of the free space or none of it. A sweep runs
those over 3,420 shapes, both sides of the line.
