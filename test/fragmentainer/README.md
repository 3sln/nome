# Fragmentainers

Blocks flowed into boxes of a given size. `bb fragmentainer`.

## One algorithm, two callers

css-break-3 has a word for the box:

> A **fragmentation container** (or "fragmentainer") is a box — such as a page
> box, column box, or region — that contains a portion (or all) of a
> fragmented flow.

A page and a column differ in what surrounds them and in how their size is
decided. What happens *inside* them is the same thing, so it is written once
here and the two callers add what is theirs: `nome.tablepage` takes a header
and footer off every fragmentainer and puts them back on every height,
`nome.multicol` makes them all the same height and then searches for the
height.

This module was extracted from `nome.tablepage` when `nome.multicol` needed
the same loop. The alternative was two copies of the three rules below, which
is two places for them to stop agreeing.

## Three rules make it an algorithm rather than a division

**A block is atomic.** Splitting one is a question about its own contents and
belongs to whatever is inside it.

**Every fragmentainer takes at least one block**, even where that block
overflows it. This is the guarantee that makes the loop terminate, and it is
load-bearing in the strongest sense the mutation passes have produced:
remove it and `fg-fill` does not merely spin, it pushes three cells per
fragmentainer into the output arena on every turn, so it allocates until the
machine stops. That mutation is run on its own under a hard bound and
reported as **non-termination, not a catch**; the ordinary pass carries a
version that takes *two* blocks instead of one, which terminates and is
caught by the corpus.

**A forced break starts one**, whatever room is left. The flag comes from
`nome.breaks`, which is where break values are read.

## The first box is often smaller

A table that begins half way down a page has less of that page than of the
next, so `fg-fill` takes both numbers. They are the same for a flow that
starts at the top, and always the same for columns.

## More room never makes more boxes

Checked at every room from nothing to more than the whole flow, on every case
in the corpus. It is not decoration: it is the property that lets
`nome.multicol` find the balanced column height by halving an interval rather
than trying every height there is, and a balancer built on a filling rule
that lacked it would answer nonsense without ever looping.

## What the gate asserts, since there is no oracle

The fragmentainers partition the flow, in order; each holds what it says it
holds; every one takes a block unless the flow is empty; one overflows only
where it holds exactly one block; a forced break never falls inside one; and
a second implementation fills by accumulation — walking the blocks one at a
time and closing a box when the next will not go in — where the module asks
"how many fit" and then takes them.
