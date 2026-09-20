# A flat list of bookmarks becomes an outline tree

Two specifications meet here and neither is enough alone. **css-content-3 §3**
(vendored beside this file) says what an author writes: `bookmark-level`, an
integer from one, and `bookmark-state`, open or closed. **ISO 32000-1 §12.3.3**
(extracted into `test/pdf/iso32000-extract.txt`) says what a file holds: a tree
of items chained by `/Prev` and `/Next`, reached through `/First` and `/Last`,
each with a `/Count` that is *not* a count of children.

`css-gcpm-3.html` is here too, because that is where the bookmark properties
used to live and where a reader will look first; it now says only *"moved to
[CSS3-CONTENT]"*, and its appendix carries the UA stylesheet that maps `h1`
through `h6` onto levels one through six.

## There is no corpus and there will not be one

**Nothing that prints implements `bookmark-*`.** Chrome has no opinion to
record, so this is held up entirely by laws — the same shape of gate as
`bd-turn`'s (D412), and for a different reason: there the specification
declined to define the answer, here no implementation offers one.

What keeps that from being circular is that the harness computes every answer
a **second way**. The module walks runs forward, because the input is in
document order and everything under an item is a contiguous run. The check
recurses over a tree it builds itself from the specification's wording. Two
readings of the same two documents, and they have to meet on thirteen shapes
of outline.

## `/Count` is not a count of children

§12.3.3 spells out the recursion:

> Step 1. Initialize Count to zero.
> Step 2. Add to Count the number of immediate children.
> Step 3. For each of those immediate children **whose Count is positive and
> non-zero**, repeat steps 2 and 3.

The emphasised clause is the whole of it. A **closed** child has a negative
Count, so it is added as *one* — it is visible itself — and its own
descendants are not, because the recursion does not enter it. An
implementation that counted all descendants would be right only for a fully
open tree, which is the case nobody tests.

A closed item's own Count is the **negative of the same number**: *"its
absolute value is the number of descendants that would be visible if the
outline item were opened"*. So the arithmetic is done once and the sign is put
on afterwards, and the gate checks that opening an item flips the sign and
changes nothing else.

**Zero means "no descendants" and nothing else**, which is what lets it be the
sentinel for *omit the entry*. Table 153 requires `/Count` only *"if the item
has any descendants"*, and no item with descendants can count zero: an open one
has at least its immediate children, and a closed one is the negative of that.
So a caller writes the entry when this is not zero, with no second flag to
carry and none to get out of step.

## Siblings share a parent, not a level

This is the bug the gate caught, and it is invisible until a level skips.

`bookmark-level` values of `1 3 3 2` give the level-one item **three
children**, at levels three, three and *two* — because each of them has the
level-one item as its nearest earlier lower neighbour, so each is its child. A
search for the nearest item at the *same level* finds two of them and silently
drops the third, and the `/Next` chain then visits two children of a parent
that has three. Three of the thirteen shapes caught it.

The walk stops when it leaves the parent's run — an item no deeper than the
parent — because everything between two siblings belongs to the first of them.
A top-level item has no run to leave, and its siblings are every other
top-level item **however deep their numbers look**: `3 4 1` has two top-level
items, at levels three and one.

## A level that skips is not an error and not a gap

An `h3` after an `h1` with no `h2` between them is a level three whose nearest
lower neighbour is the level one, so it is that item's child: **the tree has
two levels while the numbers say one and three**. The alternative is to invent
an empty item to hang it on, which would put a bookmark in the file that no
element asked for and that has nowhere to point.

The gate states this as a law rather than a case: **levels are ranks, not
depths**, so shifting every level by seven, or multiplying every level by
three, gives *the same tree*. That is the decision made testable.

## A mutation that hangs is not a mutation that was caught

Twenty mutations here. Eighteen were caught, two were provably-equivalent
guards and were deleted — and one **exposed a flaw in the method rather than
in the code**.

`B19` takes one off the step that skips a closed item's run. When that run is
a single item the step no longer advances, and the gate loops forever. The
driver had no timeout and treated any non-zero exit as *"the gate caught it"*,
so a killed process was about to be recorded as a success. **A gate that hangs
has not failed; it has stopped answering, and only a clock can tell the
difference.** Every mutation driver now has a timeout and reports `HUNG — not
a catch`.

Thirteen earlier passes were only safe because no mutation happened to loop.

What *is* checkable is the property underneath, and it is now a law: **a run's
end is always strictly past the item whose run it is**, so stepping to it is
progress. The module has that by construction — `bo-end-of` starts at `j + 1`
and returns either a later index or the end of the list — and the law says so
rather than trusting it.

## What is not here

* **`bookmark-label`**, which is a string and `nome.counters`' content
  machinery — this module answers structure.
* **Where a bookmark points**, which wants the page a target landed on, and
  the destination machinery P5.11 leaves to the writer.
* **The dictionary**, which is `nome.pdfwrite`'s: Table 153's entries are
  *indices* here and *indirect references* there. This module has no object
  numbers and no opinion about them, which is also what lets the whole tree be
  one array the identity gate can hash.

(D420.)
