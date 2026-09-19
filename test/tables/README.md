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

---

# Automatic table layout

The algorithm the specification declines to specify. P4.5b, `bb tableauto`.

## Three disclaimers in one section

§17.5.2.2 is the only section this engine implements that disowns itself
three times:

> This algorithm reflects the behavior of several popular HTML user agents at
> the writing of this specification. UAs are not required to implement this
> algorithm to determine the table layout in the case that 'table-layout' is
> 'auto'; they can use any other algorithm even if it results in different
> behavior.

> The remainder of this section is non-normative.

So what is here is **a decision and not a reading**, per SPEC §13.3. The
shape is the specification's — a minimum and a maximum for every column,
spanning cells widening what they cross, a used width chosen between those
two, and the width given back to the columns — and every place the prose
stops short is answered in the module, beside the code that answers it.

One sentence in the section *is* normative, and it is the one that shapes the
interface:

> Input to the automatic table layout must only include the width of the
> containing block and the content of, and any CSS properties set on, the
> table and any of its descendants.

A cell therefore arrives as the two numbers its content decides — its minimum
content width and its maximum — and nothing here asks what the content was.
Measuring is the caller's; choosing is this module's.

## The sentence that does not work as written

> If the 'table' or 'inline-table' element has 'width: auto', the used width
> is the greater of the table's containing block width, CAPMIN, and MIN.
> However, if **either** CAPMIN or the maximum width required by the columns
> plus cell spacing or borders (MAX) is less than that of the containing
> block, use max(MAX, CAPMIN).

CAPMIN is zero for the great majority of tables, which have no caption. So
"either ... is less than that of the containing block" is satisfied by almost
every table there is, and the used width becomes `max(MAX, CAPMIN)` whatever
MAX is — a table with wide content **overflows its containing block** even
where its columns would have fitted inside it. The containing block is
discarded by the sentence that was meant to respect it.

`ta-used` implements **shrink-to-fit** instead, which is what the sentence is
reaching for and what the rest of CSS 2.1 calls the same shape elsewhere:
`min(MAX, containing block)`, floored at MIN and at CAPMIN. A table narrower
than its containing block keeps its own width; a wider one fills it; one that
cannot fit overflows by exactly what it cannot give up.

## What else was decided here

* **A cell's maximum is never below its minimum.** The prose gives the
  maximum as the content unbroken and says nothing about the specified width,
  but a cell whose `width` forces it wider than its own longest line *is*
  wider. This is what makes the rest arithmetic rather than case analysis.
* **A spanning cell widens the columns it crosses by equal amounts.** "If
  possible, widen all spanned columns by approximately the same amount" says
  so in as many words; browsers mostly widen in proportion to what the
  columns already hold. The two readings differ and the corpus has the case
  where they differ, with the spec's reading recorded.
* **The spacing a spanning cell crosses counts toward holding it**, exactly
  as in fixed layout above.
* **The extra is shared in proportion to how much room each column still
  wants** — its maximum less its minimum — and once every column is at its
  maximum, anything left over is shared equally. Equal shares of the extra
  would be the other reading and it is worse: two columns holding a word and
  a paragraph would grow by the same number of pixels, and the word would end
  up padded while the paragraph was still wrapping.

## The remainder is one unit each, and that is a bound

Integer division truncates, so the proportional shares come to a little less
than the extra. Handing the whole remainder to the first column that wanted
any **pushes that column past its own maximum** when its share was already
nearly all it could take — which is what the first version did, and what a
mutation and a new invariant both said.

One unit to a column instead, to as many columns as there is remainder for.
That is provably in bounds rather than merely better: a column that wants
anything wants at least one unit more than its truncated share (the share is
less than the gap because the extra is less than what the columns want
between them), and the remainder is smaller than the number of such columns
because each truncation loses less than a unit.

## A second implementation, and where the two are allowed to differ

As above, the harness divides by cumulative boundaries where the module
divides by a truncated proportion or an equal share — and the spanning
widening is divided too, so the **minima and maxima** are compared with the
same rounding freedom as the answer. The two agree exactly on MIN, MAX, the
used width and the sum of the columns.

## The invariants are where the specification actually is

* No column is ever below its own minimum. The table may overflow; what it
  may not do is overflow by squeezing a column below its content.
* No column is above its own maximum either, **until** every column is at its
  maximum and the leftover has nowhere else to go.
* The columns and the spacing come to the table exactly.
* A wider containing block never makes a column narrower.

## Fourteen mutations, one of them equivalent

Three survivors were gaps and are closed by the last three tables in
`auto.txt`: a cell whose specified `width` is *narrower* than its content, a
spanning cell whose `width` floors its maximum as well as its minimum, and
the remainder case above.

One survivor is an **equivalent mutant** and is recorded rather than fixed. A
column element's width is pushed into both the minimum and the maximum, and
removing it from the maximum changes no answer — because the same width is
still in the minimum, and the maximum is lifted to the minimum at the end of
`ta-columns` anyway. The push stays because §17.5.2.2 states the floor for
*both* ("or the column 'width', whichever is larger", twice), and leaving the
maximum's floor to a normalising step would make a stated rule an accident of
a different one.

## What is not here

**Percentage column widths**, which §17.5.2.2 describes as a constraint a user
agent should try to satisfy and admits cannot always be satisfied; they need
the table width they are relative to, which is the answer. **Row heights**,
which is §17.5.3 and the other axis. And `border-collapse`, which is P4.6:
everything here is the separated border model, where the spacing is a number
the caller passes.

---

# Border conflict resolution

Which border wins where two cells meet. P4.6, `bb tableborder`.

## One border, six opinions

In the collapsing border model there is **one** border at each edge, and up
to six elements may have set it: the two cells, their rows, their row groups,
their columns, their column groups and the table. So the model is not "draw
both borders" — it is "decide which border this is".

> The rule of thumb is that at each edge the most "eye catching" border style
> is chosen, except that any occurrence of the style 'hidden' unconditionally
> turns the border off.

## The four rules are one comparison, and the style codes are the rules

`hidden` above everything, `none` below everything, and between them the
specification's own list read from the top:

> …styles are preferred in this order: 'double', 'solid', 'dashed',
> 'dotted', 'ridge', 'outset', 'groove', and the lowest: 'inset'.

Numbering the styles in that order — `none` 0, `inset` 1 … `double` 8,
`hidden` 9 — makes rules 2 and 3 the same `>` and leaves rule 1 as the only
special case. Nothing about the numbering is a choice; it is the list.

What remains is rule 4, which reads as though it were about colour:

> If border styles differ only in color, then a style set on a cell wins over
> one on a row, which wins over a row group, column, column group and,
> lastly, table.

"Differ only in color" means "everything the earlier rules compare is equal",
and colour is not modelled here at all — the winning *element* is the answer,
and its colour comes with it. So rule 4 is implemented as what it does:
nearest element first, then further up, then further toward the start.

## The direction appears exactly once

> …the one further to the left (if the table's 'direction' is 'ltr'; right,
> if it is 'rtl') and further to the top wins.

That is the only place in the whole algorithm where the writing direction
appears, and it appears because the rule is about which element came *first*,
not about which side of the page it is on.

Two elements of the same kind meeting at one edge can differ in only one
coordinate — two cells at a vertical edge differ in column, two rows at a
horizontal edge differ in row — so whether the row or the column is compared
first is unobservable. Row first, here, because the sentence has to be read
in some order and a tie the corpus cannot show is not a decision worth
inventing.

## Two hidden borders, and two none borders, are still ordered

Rules 1 and 2 stop the comparison, and stopping it makes two `hidden`
candidates — or two `none` candidates — **incomparable**. Nothing is drawn
either way, so it changes no picture; what it costs is that the resolution
then depends on the order the candidates arrived in, which the gate noticed
on the all-`none` case immediately.

So both rules fall through to the rest of the comparison when both sides are
the same kind. That makes `bc-beats` a **total order**, which is what lets a
caller gather the six candidates in whatever order the box tree hands them
over. The gate asserts it from both sides: the winner beats every other
candidate, no other candidate beats the winner, and reversing and rotating
the candidate list picks the same border.

## An odd border has no halves

§17.6.2 centres the collapsed border on the grid line, and CSS 2.1 does no
arithmetic in integers, so an odd width has to give its extra unit to one
side by decision (SPEC §7). It goes to the **end** side — below a horizontal
edge, after a vertical one — so that a table's own border, which is the start
side of its first edge and the end side of its last, is not systematically
thicker at the top and left than at the bottom and right. The two halves sum
to the width at every width from 0 to 64, which the gate checks, because a
border that lost a unit would put every row below it half a pixel out.

## The specification's own examples are the first four cases

The worked example in §17.6.2.1 — a 5px yellow table, a 3px black first
column, 1px red cells, and two 5px cells in the middle row — decides four
different edges by four different rules, and all four are in `borders.txt`.
The hidden example after it is the next two.

## Sixteen mutations, and six that were the gate's fault

Six survived the first pass, in two groups, and neither group was about the
module.

**Three mutated a constant the harness had copied.** The Go side held its own
`styles` and `origins` maps with the numbers written out again, so moving
`solid` down a rank, or swapping `ridge` and `outset`, or letting a row group
outrank a row, changed the module and left the corpus reading the old
numbering — a mutation nothing could see. The harness now takes every code
from the module, which fixes the drift but cannot catch a *swap*, because
swapping two constants moves the corpus with them. What catches a swap is
naming the two rankings in the specification's own order and asserting the
module's codes run strictly down them, which is what the gate does now.

**Three needed a candidate CSS itself would never build**: a `hidden` or a
`none` carrying a non-zero width. CSS computes the width of both to zero, so
every corpus case had one — and rule 2, and the two guards in
`bc-used-width`, were all invisible behind that. The module says in as many
words that it does not depend on the caller having zeroed them, so the corpus
has to contain what the module claims to survive. The last three cases in
`borders.txt` are those, and the first is the trap the specification flags
itself: "note that 'none' is the default value for the border style", so
`border-width: 10px` alone is a **wide none**, and an implementation
comparing only widths draws it.

## What is not here

The **geometry** of the collapsed model beyond halving — that a table in this
model has no padding, and that its width includes half its own border — which
belongs with the table box rather than with the edge. And `empty-cells`,
which is about whether a cell's borders are drawn at all and not about which
border wins.

---

# A table across pages

Its header and footer on every piece. P4.7, `bb tablepage`.

## The specification says "may", twice, and stops

> **table-header-group** … Print user agents **may** repeat header rows on
> each page spanned by a table.

> **table-footer-group** … Print user agents **may** repeat footer rows on
> each page spanned by a table.

That is the whole of it: a permission, no algorithm, and nothing about what
repeating costs. So this is a written decision against what print engines do,
per SPEC §13.3, and there are four of them.

**The header and footer are on every fragment**, which means their height
comes off **every** page and not just the first. A reader who turns the page
in the middle of a table needs to know what the columns are, which is the
whole reason the feature exists; and a footer that appeared only at the end
would leave the first page's last row sitting on nothing. The visible
consequence is in the second case of `pages.txt`: five rows of thirty on
pages of a hundred with a ten-and-ten frame come out two, two and one — not
two and then three, which is what a table that paid for its frame once would
give.

**A row is atomic here.** Splitting a row across pages is a fragmentation
question about its cells, not about the table, and it belongs with P4.9. A
row that does not fit moves to the next page whole.

**Every fragment takes at least one row**, even where the header, the footer
and that row together overflow the page. A fragment with no rows makes no
progress, and a table that never ends is not a document. So the overflow is
reported in the fragment's height and the table advances — the one place this
module answers something a page cannot hold, and it answers it because the
alternative is not answering at all.

**A forced break before a row starts a fragment**, whatever room is left. The
flag comes from `nome.breaks`, which is where break values are read; this
module only honours the answer, so the two compose instead of each knowing
half of the other's rules.

## The first page is usually shorter

A table that begins half way down a page has less of that page than of the
next, so `tp-fragments` takes both numbers. They are the same for a table
that starts at the top, and a caller that passed only one would silently
assume every table did.

## A repeated header is not the same box

`tp-repeated` answers whether fragment *i*'s header is a repeat, and exists
to be the place that says so: a repeated header cannot be the target of a
link, is not counted again by `counter-increment`, and is not the row a
reader means by "the" header. Once the fragments are a list of row ranges the
distinction has nowhere else to live.

## What the gate asserts, since there is no oracle

* The fragments **partition** the rows — in order, none dropped, none twice.
* Every fragment takes a row, unless the table has none.
* A fragment overflows its page **only** where it holds exactly one row.
* The fragment heights come to the rows plus **one frame per fragment**, so
  the cost of repeating is visible in the total rather than hidden inside the
  pagination.
* A forced break never falls inside a fragment.
* More room never makes more pages.

And a second implementation paginates by accumulation — walking the rows one
at a time and closing a fragment when the next will not go in — where the
module asks "how many fit" and then takes them.

## Twelve mutations, and one that could not be run the usual way

Eleven are ordinary and all eleven are caught. The twelfth is the guarantee
itself — remove the line that gives a fragment its one row and `tp-fragments`
**does not terminate**, which is what the module's own comment says it would
do. It does not merely spin: it pushes three cells per fragment into the
output arena on every turn, so it allocates without bound, and left to run it
took 1.8GB in eight minutes and the machine ran out of memory before the
gate's timeout could fire.

So it is run on its own, under a hundred-second bound, and reported for what
it is: **non-termination, not a catch**. Which is the strongest evidence the
guard is load-bearing that any of these passes has produced — and the pass
also carries a version of the same mutation that gives the fragment *two*
rows instead of one, which does terminate and is caught by the corpus, so the
guard's other half is checked the ordinary way.

One thing to know before running that check again: a timeout kills the shell
and not the compiled program under it, so the runaway outlives the pass and
has to be killed by hand.

## What is not here

Splitting a **row** across pages, which is P4.9; `break-inside: avoid` on a
row, which is `nome.breaks` deciding and this module honouring; and a caption,
which sits outside the table box and so outside the row list.
