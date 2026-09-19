# Columns inside pages

One fragmentation context nested in another. P4.9, `bb pagecol`.

The spec is css-multicol-1, vendored under `test/multicol/`.

## The columns do not grow — they start again on the next page

> A multicol container can have more columns than it has room for due to …
> **the size of the page. In this case, additional column boxes are moved to
> the next page(s).**

So a multi-column container in a paged context is not one row of columns that
gets taller. It is a row of columns **per page**, each no taller than the room
that page has, and the container fragments like anything else. `columns`
itself comes from `nome.multicol`'s §3.4 arithmetic and is not decided here:
how many columns a container has depends on its width, and fragmenting it
down the page does not change its width.

## Only the last fragment is balanced

> **balance**: Balance content equally between columns, as far as possible.
> **In fragmented contexts, only the last fragment is balanced.**

That one clause decides the shape of the module, and it is the opposite of
what a reader expects. It is also obviously right once stated: a fragment
that is not the last has more content waiting, so shortening its columns only
pushes that content further along. **There is nothing to balance until the
content runs out.** Every fragment but the last fills its page; the last one —
the only one with slack in it — is balanced the way §7 describes.

The three values then differ in exactly one place each:

| | not the last fragment | the last fragment |
| --- | --- | --- |
| `auto` | the page's height | the page's height |
| `balance` | the page's height | balanced |
| `balance-all` | balanced within the page | balanced |

**`balance-all` needs a reading**, because "even in fragmented contexts" does
not say what a fragment with more content after it is balanced *around*. It
is this: the fragment takes whatever fills its page, and is then as short as
it can be while still taking that. Shortening it further would move content to
the next page, which is a different fragmentation and not a balancing of this
one. The corpus has the pair that shows the difference — the same six blocks
on the same pages under `balance` and under `balance-all`.

## One function is the whole module

`pc-covered` answers: how many blocks do the first *n* columns hold, when the
columns are *h* tall and the flow carries on from block *k*? Whether a page is
the last one, how much it takes if it is not, and how short its columns can be
while still taking that are all **that question asked with different
arguments**.

It does not decrease as *h* grows, because filling does not — which `bb
fragmentainer` asserts over every room there is — so `pc-shortest` halves an
interval rather than stepping through one.

## A block taller than the page overflows its column

`pc-shortest` is floored at the tallest block in the range (D326's rule, asked
of a range rather than of the whole flow) and capped at the page. When the
floor is above the cap — a block taller than the page it is on — the cap wins
and the block overflows its column, which is §8.1: "content that extends
outside column boxes visibly overflows and is not clipped to the column box".
A column taller than its own page would be the alternative, and that is not a
page.

## What the gate asserts

The fragments partition the flow; no fragment is taller than its page; each
fragment's blocks really do fit in its columns at its height, asked of the
module's own filling rather than assumed; every fragment but the last uses
every column, because one that did not would have had room for what went to
the next page; each fill value keeps its promise from the table above; a
balanced fragment is minimal — one unit shorter and it no longer holds what it
holds, unless it is already as short as its tallest block; and more room never
makes more pages.

## Fourteen mutations, none surviving

One was at first caught only by a Go compile error — removing the branch that
gives the last fragment fewer columns left the variable holding the count
unused, which is not a catch. Re-run in a form that compiles, the corpus
catches it: four cases have a last fragment that does not reach every column.

---

# One context inside another

`pc-nested`, and the second half of P3.14's nested fragmentation contexts.

## A block's break value is not a flag

`fg-fill` takes a boolean — does a break happen here — and that is enough
when there is **one** fragmentation context to break. Inside a multi-column
container on a page there are two, and `break-before: column` and
`break-before: page` are not the same instruction: the first starts a new
column, the second **ends the page**, taking the whole row of columns with
it.

So the value is asked **twice, with a different kind each time** — which is
what `bk-forces` has taken a kind for since P3.14a, and what was missing was
anybody asking it twice. The inner answer becomes the flag the columns are
filled with; the outer answer caps the page.

The first two cases in `values.txt` are the same three blocks under the two
values, and they come out differently: the column break gives one page of two
columns, the page break gives a first page with its **second column empty**
and a second page holding the rest.

## The two directions are not symmetric

A forced page break is also a column break — leaving the page necessarily
leaves the column that was on it — so a block that forces a page also forces
a column, and `bk-forces` says so without this module arranging it. The
converse is false, which is why the cap is a separate question and not the
same one.

## A page ended by a forced break is not the last page

So under `balance` it keeps its page's height, with the slack showing. §7.1
says only the last fragment is balanced and means it: the content has not run
out, it has been **interrupted**, and there is still nothing to balance.
`balance-all` shortens it, which is what that value is for — and the corpus
has the same document under both.

## The far end became a parameter

`nome.fragmentainer` grew `fg-fit-to` and `fg-fill-range`, because a flow can
be cut short by something outside it as well as begun part way along: a
multicol container whose content forces a page break part way down is filling
its columns only as far as that break. `fg-fit` and `fg-fill-from` are those
with the far end at the end of the flow.

## Ten mutations, one hang, and two equivalents with proofs

**One does not terminate.** Take the `+ 1` out of `pc-page-end` and a page
whose own first block forces an outer break caps at itself: no progress, and
the loop pushes four cells per fragment until the machine stops. It reached
3.8GB before it was killed — the process-group kill added after P4.7's hang
works, but a two-hundred-second window is long enough for an unbounded
allocator to do real damage. Reported as **non-termination, not a catch**.

**Two survive, and both are equivalent for provable reasons.**

*Filling past the cap.* `pc-covered-to`'s boxes are the unbounded ones
truncated at the cap, so its count is exactly `min(what the columns would
hold, what the cap allows)`. The branch that reads it asks `reach >= rest`,
and `min(u, rest) >= rest` exactly when `u >= rest` — so counting past the
cap cannot change the decision. The clamp that used to sit beside it was
deleted for the same reason: it was arithmetic restating a bound that held by
construction, and the mutation is what said so.

*The bounded count ignoring its far end.* `fg-fill-range` never *starts* a box
past its far end, so a box may over-claim but the **number** of boxes is the
same either way — and the over-claimed count only reaches the branch above,
which does not depend on it. It stays because `fg-fill-range` is a general
function whose contract is to fill a range, and a box claiming blocks outside
that range is wrong even where no present caller can see it.

## The two questions can disagree completely

The last case in `values.txt` is a region chain inside a page. A `page` value
ends the page and does **not** force a region break — `nome.breaks` decided
that in P3.14a — so the inner flag stays clear and the page is capped by the
outer question alone. With a multicol container the two answers travel
together, because a page break is also a column break; with a region chain
they come apart, which is why asking twice is the design and not a formality.

## What the gate adds for the nested cases

The flags really are the inner answer, block for block; every fragment ends
either at a forced outer break or because its columns filled, and never in
the middle of neither; and the fragments still partition the flow.

## What is not here

**`column-span`**, which interrupts the flow and makes a multicol container a
sequence of column rows — a box-tree question, and the next thing rather than
part of this one. **Nested multicol containers**, a multicol container inside
a multicol container, which is the same shape again with `room` coming from
the outer container's column height rather than from a page. And **widows and
orphans**, which §7 names and which are about line boxes inside a block.
