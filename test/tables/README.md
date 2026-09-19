# Fixed table layout

The columns decided before the content is. P4.5a, `bb tablefix`.

`bb tablefix` exits non-zero on any failure. **CSS 2.1 §17 is vendored.**

| file | sha256 |
| --- | --- |
| `css2-tables.html` | `201812dd6e3c9ce9133afbc8c5ac576c7033514b6748f764aa111cc563036dc1` |

## The algorithm is named for what it refuses to look at

> With this (fast) algorithm, the horizontal layout of the table does not
> depend on the contents of the cells; it only depends on the table's width,
> the width of the columns, and borders or cell spacing.

So a renderer can start drawing as soon as the **first row** has arrived,
which is the entire point of it, and a cell in a later row that is wider than
its column overflows rather than widening it. Later rows are not an input to
`tf-layout` at all — there is nowhere to pass one, and that is deliberate.

## Three sources, and the order is the algorithm

1. A **column element** with a width other than `auto` sets its column.
2. Otherwise a **cell in the first row** with a width other than `auto` sets
   the columns it spans.
3. Everything still automatic **divides what is left** equally.

Then, if the table is wider than its columns, the extra is spread over them —
`the width of the table is then the greater of the value of the width property
for the table element and the sum of the column widths`, so a wide table with
narrow columns grows the columns rather than leaving a gap at the end. The
converse does not hold: columns wider than the table **overflow** it, and the
returned width is then larger than the width asked for.

## What §17.5.2.1 leaves open, and what this module decided

The whole of the spanning rule is eleven words — *the width is divided over
the columns it spans* — and three things it does not say have to be decided
somewhere. They are decided here, in the module, with the reasoning written
next to the code:

* **A spanning cell covers the spacing between its columns as well as the
  columns.** That spacing comes off first; otherwise a cell asking for 150
  across two columns ends up 150 *plus a gap* wide.
* **A column element has already spoken**, so its width comes off too and only
  the columns still automatic divide what is left. A cell of 150 over a fixed
  100 and an automatic column makes the second one 50, not another 150 — the
  reading that ignores the fixed column makes the cell wider than it asked to
  be.
* **What is left is divided equally**, the remainder to the first of them, and
  a cell narrower than what is already fixed leaves nothing rather than going
  negative.

## The remainder goes to the first *automatic* column

An integer engine cannot divide 91 over two columns evenly, so one of them
gets the extra. Which one is a free choice — but it has to be a column that
step 3 is actually dividing among. Handing it to column 0 when column 0 was
fixed by a column element makes the column element's width a lie, and it is a
mutation that survived the first pass because every corpus case until then had
column 0 automatic. The last case in `fixed.txt` is the one that tells the
difference.

## A second implementation, and where the two are allowed to differ

The harness divides by **cumulative boundaries** — the *t*-th of *k* shares of
a total runs from `floor(t*total/k)` to `floor((t+1)*total/k)` — where the
module divides by an equal share with the remainder at the front. The two
agree **exactly** on the table width and on the sum of the columns, and
column by column to within the number of columns.

That slack is exactly the freedom the specification leaves and no more: a
remainder of up to one less than the number of columns goes to the front in
one and is spread over the back in the other, and a table that is divided
twice can do that twice. What the two must agree on is what the specification
does decide — which columns are fixed, which are automatic, and how much room
is left.

## More room never makes a column narrower

Checked on every case, by laying the same table out 100 wider. It is what
makes the answer usable while a table is still arriving: a column that could
shrink when the table grows would have to be redrawn.

## Twelve mutations, none surviving

Two of the twelve were first "caught" only by a Go compile error — dropping
the remainder left the variable holding it unused — which is not a catch. Both
were re-run in a form that compiles (`(* odd 0)` rather than deleting the
term), and one of the two then survived: it is the remainder case above, and
the corpus grew a fifteenth table to close it.

## What is not here

**Auto table layout** (§17.5.2.2) and the spanning cells that make it hard.
That section is explicitly under-specified —

> The exact algorithm is not defined by this specification

— so it needs a written decision against observed behaviour rather than a
reading, and it is its own sub-item. `border-collapse` (P4.6) is separate
again: this module is the separated border model, where the spacing is a
number the caller passes.
