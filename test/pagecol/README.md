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

## What is not here

**`column-span`**, which interrupts the flow and makes a multicol container a
sequence of column rows — a box-tree question, and the next thing rather than
part of this one. **Nested multicol containers**, a multicol container inside
a multicol container, which is the same shape again with `room` coming from
the outer container's column height rather than from a page. And **widows and
orphans**, which §7 names and which are about line boxes inside a block.
