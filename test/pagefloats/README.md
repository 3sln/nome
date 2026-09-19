# Page floats

css-page-floats-3, vendored at `css-page-floats-3.html`. `bb pagefloat`.

An ordinary float (CSS 2.1 §9.5, `bb floats`) is placed against the line boxes
beside it. A page float is placed against a **fragmentation container** — a
page, a column or a region — and the question it asks is not "how far down"
but **which container**.

## The answer is a search forward and never backward

> Determine if the given float reference has enough space or can be expanded
> to host the page float … If this is not the case, and the float reference is
> not the last fragmentation container … then make **the following**
> fragmentation container … the float reference. Repeat this step until the
> float reference can be expanded enough to host the page float or it is the
> last fragmentation container.

So a float that does not fit moves *on*, one container at a time, and never
back — whatever room is going spare behind it. A float that fits nowhere falls
off the end, where the specification offers one more container if the context
allows one and otherwise marks the region **overset** and places nothing.

## One float finishes before the next begins

> The placement of a single page float is a process that has to be terminated
> entirely before the placement of a subsequent page float can be initiated.

That is what makes this a fold over the floats in order rather than a
constraint system: each float sees the space the ones before it took, and none
sees the ones after.

## All the page floats go first

> All page floats with `float-reference` set to `page` are placed, in document
> order, **before** those with `float-reference` set to `region` and `column`.
> Thereafter, page floats with `float-reference` set to `column` and `region`
> are placed in document order.

Two passes over one list. The rule is worth stating because it is observable:
against the same document placed purely in document order, a **page** float
can only land *earlier* and every other float can only land *later*. The gate
checks exactly that, both directions, which is what makes the two passes
something other than decoration.

## `float-defer` and the sentence that catches the rest

`none` is the anchor's container and `last` is the last one. A positive
integer counts on from the anchor and clamps: "if N is larger than the order
number of the last fragmentation container … then N is the order number of the
last". A negative integer counts back from the end, so −1 is the last and −2
the next-to-last.

But a negative value that runs off the front **does not clamp to the first
container**:

> If the value of the `float-defer` property would cause the initial float
> reference to be an inexistent fragmentation container, the property is
> interpreted **as if it were zero**.

and zero is the same as `none` — the *anchor's* container. So `float-defer: -9`
in a three-container flow lands where the anchor is, which is a different
answer from the first container, and the two coincide only when the anchor is
in the first container. That asymmetry between the two directions — clamp
going forward, fall back to the anchor going backward — is the one thing here
a reader is likely to get wrong.

## The offset is charged once per float

§8.2 keeps a distance N "between the page float's margin edge and the padding
edge of the float reference **as well as** between the page float's margin
edge and the margin edge of the last previously placed page float with the
same float reference and the same float value". One sentence, one value, both
distances — so each float pays its own offset and no offset is shared between
a pair. Three floats of ten with an offset of seven sit at 7, 24 and 41.

The two block edges stack apart but draw on the same room, because §8.2 says a
block float is assumed to "fill the entire line size of the float reference":
the inline axis is not in question and only the total block size has to fit.

## What is not here

The float's own size is given. §8.1's growth — "float references can grow up
to their `max-height` and `max-width` or their available size, whichever is
the lowest" — is taken by the caller, which hands in the result; this module
never sees a `max-height`. Adding a container when the context allows one is
likewise the caller's: this module reports `overset` and lets the caller
decide whether another page exists to be made.

## Thirteen mutations

All caught. One of them removes the guard that stops an unplaceable float from
being written into container −1, and its absence is a memory error inside the
module rather than a wrong answer — no bounds check in the harness can come
first, because the index happens inside `pf-run`. The harness recovers the
panic and reports it as a named failure, which is the difference between a
catch and a coincidence.
