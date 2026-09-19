# Grid placement

Where an item goes when it does not say. P4.2.

`bb gridplace` exits non-zero on any failure. **css-grid-2 is vendored.**

| file | sha256 |
| --- | --- |
| `css-grid-2.html` | `05aa64853c4428146973943b35caf121e44c1076bdf5b8c29f8896dba9b778e2` |

## Four passes and a cursor

§8.5 resolves every automatic position into a definite one:

1. **Items that say where they go**, in both axes, are placed first and occupy
   their cells.
2. **Items locked to a row** take the earliest free column in it.
3. **The implicit grid's width** is then known: the explicit columns,
   stretched to hold every definite position, and stretched again if some
   auto-placed item spans more columns than that.
4. **The cursor** walks everything else into place.

The order matters: step 3 cannot run before step 2, because step 2 creates
definite column positions that step 3 has to accommodate.

## Written for `row`, and that is the specification's instruction

> To aid in clarity, this algorithm is written with the assumption that
> `grid-auto-flow` has `row` specified. If it is instead set to `column`, swap
> all mentions of rows and columns, inline and block, etc.

So a caller with `column` transposes its items on the way in and its answers
on the way out. That is half the code and exactly the same algorithm.

## Sparse and dense differ in one sentence each

Sparse keeps the cursor where the last item left it, so an item never goes
behind one already placed. Dense starts every search from the beginning, so a
small item fills a hole a larger one left.

Sparse is the default because dense **reorders the document visually** and a
reader's eye follows the source.

The difference does not show in any single placement, so the gate asserts the
property instead: **in sparse packing, each auto-placed item starts at or
after the previous one** in row-major order. A dense grid may violate that and
is allowed to.

## A backwards column costs a row

> Set the column position of the cursor to the grid item's column-start line.
> If this is less than the previous column position of the cursor, increment
> the row position by 1.

An item with a definite column and no row does not fill a gap behind the
cursor — it starts a new row. The corpus has the three-item case where that is
the whole answer.

## Step 2 has no right-hand edge, and a mutation said so

This is the bug the mutation pass found, and it is a bug about **order**.

Step 3 decides how many columns the implicit grid has. Step 2 places the
items locked to a row. The first implementation here computed the column
count first, because the occupancy array needs a stride — and that made step 2
search inside a grid that was not yet wide enough to be searched in. A
row-locked item in a row with no room left would have looked for a column for
ever.

> Among all the items with a definite column position (explicitly positioned
> items, **items positioned in the previous step**, and items not yet
> positioned but with a definite column) add columns to the beginning and end
> of the implicit grid as necessary to accommodate those items.

"Items positioned in the previous step" is the sentence. Step 2 places without
an edge; step 3 then counts where it put things. So the array's **stride** and
the grid's **edge** are two different numbers, and only the cursor step has an
edge at all.

The corpus case is a two-column grid whose row 2 is filled by a definite item:
the row-locked item after it goes into column 3 and takes the grid with it.

## Two guards that hide each other

Two mutations survive on their own and neither is dead code:

* the edge check inside `gp-fits`, which refuses a position that would hang
  off the right of the grid;
* the cursor's wrap, which moves to the next row when the column it is about
  to try could not hold the item.

Remove either and the answers are unchanged, because the other one gets there
first. Remove **both** and a two-column item is placed hanging off the edge of
a three-column grid — which is what the gate says when the experiment is run.
So they are kept, and the pair is recorded here rather than one of them being
deleted as redundant.

## The grid grows, the item does not shrink

An item three columns wide cannot go in a grid two columns wide, so §8.5 adds
columns rather than clipping the item. Same for a definite position that ends
past the last explicit line: the example in the specification is
`grid-column: 4 / span 3` in a five-column grid needing a sixth column, and
the corpus has its own version.
