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

---

# Track sizing

How big each track is. P4.3, `bb gridtrack`.

The largest single algorithm in the engine. The spike P1.5 answered whether
kin could express its shape at all and left a slice behind — three track
kinds, a hard-coded list, no `minmax()`. This is the algorithm over a track
list the caller supplies, and the spike's own verified answer (`100px auto 1fr
3fr auto` in 600 resolving to `100 30 105 315 50`) is a case in the corpus.

## Every track is a pair of sizing functions

`minmax(a, b)` is the general form. `auto` is `minmax(auto, auto)`, `100px` is
`minmax(100px, 100px)` and `1fr` is `minmax(auto, 1fr)`. A reader that
special-cases the shorthands writes the algorithm five times.

## Two rules the corpus caught before any mutation did

**§12.5's last sentence.**

> If any track still has an infinite growth limit (because, for example, it
> had no items placed in it or it is a flexible track), set its growth limit
> to its base size.

Without it, step 12.6 grows the flexible tracks equally — their growth limit
is infinite, so nothing stops it — and step 12.7 has nothing left to do. A
grid of `1fr 3fr` comes out half and half instead of a quarter and three
quarters. One sentence at the end of a long section, and it is the sentence
that makes the two steps after it mean anything.

**§12.8, stretch auto tracks**, which is the *ordinary* case rather than the
exception: `normal` is `align-content`'s initial value and behaves as
`stretch` for a grid. Without it the tracks huddle at the start of the
container and the rest is empty.

And one expectation of this corpus was wrong in the other direction:

> …by dividing any remaining positive, definite free space **equally**
> amongst them.

Equal **shares**, not equal sizes. Two auto tracks holding 30 and 50 of
content in a container of 600 come out at 240 and 260, not 250 each. The free
space is divided; the container is not.

## Infinity is −1

A growth limit can be infinite and this engine has no floats, so every
comparison against one asks whether it is infinite first. That is tedious, and
it is the price of not having a number that behaves like one.

## `find the size of an fr` is a loop

If a flexible track's share comes out **below its base size**, that track is
treated as inflexible — its base is already bigger than its share — and the
rest are divided again. That re-entry is the whole reason the specification
has a sub-algorithm here rather than a formula, and it is what the spike P1.5
was written to find out.

## Ten mutations, and two that were the mutation's fault

Both survivors were weak mutations rather than thin tests, which is worth
distinguishing from the usual case:

* one made maximise's equal share **smaller** rather than proportional — and
  the loop repeats until nothing moves, so a smaller share converges to the
  same answer. A genuinely proportional distribution is what discriminates,
  and the case that shows it has two tracks starting at 100 and 0 with the
  same limit: equal shares reach the limit together, proportional shares give
  the first one everything;
* the other guards against growing past an **infinite** growth limit — a state
  the whole pipeline never reaches, because §12.5's last sentence makes every
  limit finite before maximise runs. So the gate now calls `gt-init` and
  `gt-maximise` on their own, where that state does exist, and asserts what it
  implies: a track with no growth limit absorbs all the free space, so the
  tracks total the container exactly.

## What is not here

Items that span several tracks (§12.5's second half), percentages,
`fit-content()`, and the min-content and max-content constraints a grid is
sized under when its own width is intrinsic. None of them changes the shape.

---

# Subgrid

A grid whose tracks are its parent's. P4.4, `bb subgrid`.

## The question is not "how big am I"

A subgridded axis has **no track sizing functions of its own** — its tracks
*are* the parent's tracks over the span it covers. So there is nothing to
size, and the whole of the interesting behaviour is what the parent sees:

> The subgrid itself lays out as an ordinary grid item in its parent grid, but
> acts as if it was **completely empty** for track sizing purposes in the
> subgridded dimension. The subgrid's own grid items participate in the sizing
> of its parent grid in the subgridded dimension(s).

So the module is a **translation**: the subgrid's items, in the subgrid's own
track numbering, become the same items in the parent's numbering, ready to
hand to `nome.gridtrack` alongside the parent's own. And the gate sizes the
**parent**, because that is the only place the answer is visible.

The specification's own example is the first case: a parent of `300px auto
300px` with a subgrid covering the last two tracks, where an item in the
subgrid's *first* track sizes the parent's *middle* one.

## The edges become margins on the items against them

> The sum of the subgrid's margin, padding, scrollbar gutter, and border at
> each edge are applied as an extra layer of (potentially negative) margin to
> the items at those edges.

Only the items at the edges: one in the middle of a subgrid has the parent's
track to itself. A subgrid of **one** track is at both edges at once and its
item takes both.

## Nesting is applying it twice

> This extra layer of "margin" **accumulates** through multiple levels of
> subgrids.

That falls out rather than being written: translating through a subgrid inside
a subgrid gives the same answer as one subgrid whose edges are the sum, and
the gate asserts exactly that equality.

## Eight mutations, and the stretch that hid four of them

Four survived the first pass, and all four for one reason: **every case in the
corpus used tracks with an `auto` maximum**, and §12.8 stretches those to fill
the container whatever the items asked for. The edge margins, the clamping of
an out-of-range item and the track count were all invisible behind it —
the answers were right, and they would have been right for the wrong module.

A track whose maximum is `max-content` does not stretch, so its size *is* the
contribution. Two such cases make all four mutations observable, and they are
the two at the end of the corpus.

That is the same shape as the flex gate's `min-width` cases: a later step that
normalises the answer hides the step before it, and the corpus has to reach
past it.

## Counting the subgrid twice

`sg-own-contribution` answers zero and exists to be the place that says so. A
caller that adds the subgrid box to its parent's item list *as well as* the
subgrid's children has counted its contents twice — and the answer would look
plausible, which is what makes it worth a named function rather than a
comment.

---

# Turning a `<grid-line>` into a number

css-grid-2 §8.3 and §8.3.1, `bb gridline`. "Grid placement" above puts items
at line numbers; this is what produces the numbers, and it runs first.

## The names belong to the cascade and the counting belongs here

Turning `grid-row-start: foo` into a search for a line called `foo-start` is
string work. The cascade does it and hands both identifiers in already
interned, so this module sees a table of named lines and some integers. What
is left is arithmetic — and it is where the surprises are.

## A negative integer needs the explicit grid, not a count

> If a negative integer is given, it instead counts in reverse, **starting
> from the end edge of the explicit grid**.

Line −1 is the last *explicit* line however many implicit tracks the grid has
grown. That is why this module takes the track count rather than looking at
what exists: the implicit grid is not the thing being counted from.

## The search cannot fail

> If not enough lines with that name exist, **all implicit grid lines are
> assumed to have that name** for the purpose of finding this position.

So the sequence of lines called `foo` does not stop at the last one. It runs
past the explicit end into lines that do not exist yet, and backwards past
the start into lines numbered zero and below. Nothing here returns a "not
found" sentinel, because there is no such answer: asking for the fourth `C`
in a grid with three of them gives a line one past the explicit end.

This rests on a precondition worth stating: **every named line lies within
the explicit grid**. Names come from the track list and from
`grid-template-areas`, both of which *define* that grid, so a name outside it
does not arise — and if one did, the continuation past the end would double
back on itself. The gate asserts it of every grid it builds, which is how the
sweep caught itself generating grids that could not exist.

## Which side a span may reach into

A span searches in a direction, so the implicit lines it may reach are only
the ones on that side. The specification spends a worked example on exactly
this: one track, lines 1 and 2, an item whose column-end is line 4 and whose
column-start is `span foo` with no `foo` anywhere.

> Line 3 is not a candidate, **because it's on the endward side of the
> explicit grid**, while the `grid-column-start` span forces it to search
> startward.

The answer is line 0.

## §8.3.1 is four rules and one of them is not a clamp

> If the placement for a grid item contains two lines, and the start line is
> further end-ward than the end line, **swap** the two lines. If the start
> line is equal to the end line, **remove** the end line.

Those are different operations and the difference is easy to lose. A swap
keeps both lines, so `grid-column: 7 / 3` is lines 3 to 7 — the *end* is the
larger of the pair, not the start plus one. Equal lines really do lose one,
and the item then spans a single track: the specification's own
`grid-column: 8 / 8` is "**Error**: line 8 to line 9".

The first version of this module got that wrong, returning `start + 1` for a
swapped pair as though it were an equal one. The corpus case that found it
was one of the eight added beyond the specification's list.

The other two rules are about spans: two spans lose the end one, and a span
for a named line with nothing opposite becomes a span of 1, since an
auto-placed item has no edge to count that name from.

## What the gate checks

The corpus leads with **the specification's own worked example** — an
eight-column grid whose nine lines are named A B C A B C A B C, and eleven
declarations printed with their answers, transcribed rather than derived. The
second worked example, about which side a span may reach, is the twelfth.

The second opinion is a different algorithm rather than the same arithmetic
twice: it **materialises** the sequence of lines carrying a name — the
explicit ones, then the implicit ones on the relevant side — and indexes into
it. The module counts and extrapolates; the harness enumerates and
subscripts.

Four invariants hold whatever the grid is: a placed item's start is strictly
before its end; the Nth line with a name is strictly before the (N+1)th in
both directions; swapping a definite pair changes nothing, because §8.3.1
swaps it back; and an unnamed span of N covers exactly N tracks.

Seventeen mutations, none surviving. Two of them were first caught by a Go
compile error rather than by the gate — an unused local after the deletion —
which is not a catch, so both were rewritten in a form that compiles and
re-run. They are caught on their merits.
