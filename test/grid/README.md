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

Percentages, `fit-content()`, and the min-content and max-content constraints
a grid is sized under when its own width is intrinsic. Every phase those
constraints add is named in the source where it would go.

---

## Three contributions, not two

§12.5 names the **minimum contribution** separately from the min-content
contribution — "the smallest outer size it can have", which for an item with
`min-width: auto` comes from §6.6's automatic minimum size and not from its
content. The specification states the order in a note:

> minimum contribution ≤ min-content contribution ≤ max-content contribution

and then uses all three in different places. For **auto** minimums it is the
*minimum* contributions; for **min-content** minimums the min-content ones;
for **max-content** minimums the max-content ones. An implementation with two
contributions has to guess what `auto` means, and either guess is wrong
somewhere.

This module guessed max-content, which makes an `auto` track refuse to shrink
below its content's widest form under pressure — the opposite of what the
word means. It was invisible for as long as it was, because with room to
spare §12.6 grows the track to its growth limit anyway and the final answer
coincides. The corpus case that pins it has no room at all.

## The last sentence of §12.5 is the last sentence

> If any track still has an infinite growth limit … set its growth limit to
> its base size.

That runs **after** the spanning steps, not with the non-spanning ones. While
nothing came in between, the difference was invisible; the spanning steps
come in between and are built around growth limits still being infinite. The
`infinitely growable` flag exists precisely to tell a limit that was just
made finite from one that always was, and a module that finished them all off
early has no such distinction left to draw.

For the same reason, **a track with no item of its own is not sized to zero**.
Every clause in the first half begins "consider the items in it with a span
of 1", and with no such items there is nothing to take a maximum of — so the
growth limit stays infinite.

## Items that span several tracks

§12.5's second half, with §12.5.1 underneath it. The specification warns in a
note that this is not derivable:

> There is no single way to satisfy intrinsic sizing constraints when items
> span across multiple tracks. This algorithm embodies a number of heuristics
> which have been seen to deliver good results on real-world use-cases.

So it is transcribed, and the gate's second opinion is a second transcription
rather than a derivation. Three things in it are load-bearing:

**Ascending span order.** "Repeat incrementally for items with greater spans
until all items have been considered." A span of two is settled before a span
of three is looked at, so the wider item adds only what is still missing.
Reversed, an item spanning three tracks would spread its whole contribution
over tracks a narrower item was about to size exactly — and the corpus case
that shows it has to be built on purpose, because the obvious one gives the
same answer either way.

**The planned increase is a maximum, not a sum.** "This prevents the size
increases from becoming order-dependent." Two items each wanting thirty more
across the same two tracks do not make sixty.

**Space handed to a non-affected track is thrown away.** Only affected tracks
have their sizes updated at the end, so the non-affected round is a *sink*:
its whole purpose is that the space stops somewhere else. "This distributes
any remaining space into tracks that have not yet reached their growth
limits, instead of violating the growth limits of the affected tracks."

And a fixed maximum is not a wall. When every affected track has frozen and
space is still owed, §12.5.1 unfreezes them — an item's minimum contribution
cannot be refused — so a track can finish above the length its `minmax()`
named, and §12.4 then raises the growth limit to match.

## The worked example the specification stops to explain

The aside headed "why does the infinitely growable flag exist?" gives a grid,
an item, and every intermediate value, so the corpus can transcribe it:

> Two "auto" tracks. Item 1 is in track 1, and has min-content = max-content
> = 10. Item 2 spans tracks 1 and 2, and has min-content = 30, max-content =
> 100. … By not considering the just-set growth limit as a constraint during
> space distribution (i.e. by treating it as infinity), we get growth limits
> of [10, 90] rather than [45, 55], which we considered a better result
> **because the first track remains sized exactly to the first item**.

Tracing it found two more defects. Phase 3 there sets track 2's growth limit
to 20 while distributing *nothing* — the update step's parenthesis, "if the
affected size is an infinite growth limit, set it to the track's base size
plus the planned increase", runs even when the planned increase is zero. And
it must only touch tracks that some considered item actually spans, or one
narrow item would finitise every growth limit in the grid.

## The step after: items crossing a flexible track

> Next, repeat the previous step instead considering (**together, rather than
> grouped by span size**) all items that *do* span a track with a flexible
> sizing function

Three changes, and the first is the one that decides the shape. §12.5's first
half is "for each track with an intrinsic track sizing function **and not a
flexible sizing function**", so a `1fr` track is never sized there — and an
item sitting inside a single `1fr` track has not been looked at by anything
when this step begins. There is no span floor of two here. The two spanning
steps partition the items between them and neither sees the other's.

Grouping by span would be meaningless anyway: ascending order exists so a
wide item can see what narrow ones established, and the planned increase is a
maximum, so one pass over all of them gives each the same view.

Space goes **only to the flexible tracks** — everything else is "treated as
having a fixed sizing function", which is neither intrinsic nor max-content,
so every other track falls out of every phase's test at once and lands in the
non-affected round.

## Factors under one do not share everything between them

> If the sum of the flexible sizing functions of all flexible tracks spanned
> by the item is greater than or equal to one, distributing space to such
> tracks **according to the ratios** of their flexible sizing functions
> rather than distributing space equally; and if the sum is less than one,
> distributing **that proportion** of space according to the ratios of their
> flexible sizing functions **and the rest equally**.

`1fr` and `3fr` take a quarter and three quarters. But `0.5fr` and `0.25fr`
sum to three quarters, so three quarters of the space goes by ratio — two
thirds and one third of *that* — and the remaining quarter is split down the
middle. A flex factor below one means the track is asking for less than a
full share, and the shortfall has to go somewhere; it is the same reading as
§12.7's "if the sum is less than one, the tracks take that fraction of the
free space".

A `0fr` span has no ratio to divide by, so the rule falls back to equal
shares rather than dividing by zero. That is not defensive: `0fr` is legal,
and a span whose *takers* all have a zero factor can arise even where the
span's total is not zero, because a flexible track with a length minimum is
not affected in the first phase while its factor still counts towards the sum
that chooses the rule.

The share here is read off a running total in one pass, so its odd units land
on the **later** tracks — where the equal distribution in the previous step
hands out a share at a time and re-rounds after each freeze, so its odd units
land on the earliest tracks that can take them. Both are equal to within one
and both add up exactly; they differ only in which end keeps the remainder.

## Twenty-eight mutations, two equivalent

Twenty-six turn the gate red. Two survive and both keep their line:

- dropping the `fallback`'s base-size guard survives because phases 3 and 4
  choose their affected tracks by the same test the beyond-limits round uses,
  so every affected track is already narrow. That is a coincidence between
  two predicates, not the sentence the guard states — the constraint-dependent
  phases and `fit-content()` would both break it.
- keeping the `infinitely growable` mask when a phase produces an empty one
  survives because the flag has exactly one reader and one writer, a phase
  apart, and is cleared for every span size. The lifetime is one phase wide,
  so keeping and replacing cannot be told apart.
- sending the flexible step's non-affected round through the ratio share
  survives because a non-affected track in these grids carries no flex
  factor, so the ratio sum is zero and the rule degenerates into the equal
  one it replaced. A flexible track with a *length* minimum is non-affected
  in the first phase and does carry a factor, and there the two would part
  company.

Five of the flexible step's ten mutations survived the first pass, and four
of the five were gaps rather than equivalences — each needed a grid built to
separate two rules that agree on every ordinary one.

Two others were first caught by a Go compile error — an unused local after
the deletion — which is not a catch, and were rewritten to compile and
re-run.

---

# Gutters

css-grid-2 §11.1, `bb gridgap`. The whole rule is one sentence, and it is a
**transformation** rather than a change to the algorithm:

> For the purpose of track sizing, each gutter is treated as **an extra,
> empty, fixed-size track of the specified size**, which is spanned by any
> grid items that span across its corresponding grid line.

and §12.2 says it again in the imperative: "gutters are treated as fixed-size
tracks — tracks with their min and max sizing functions both set to the
gutter's used size — for the purpose of the grid sizing algorithm."

So `nome.gridtrack` never learns about gaps. A list of n tracks becomes one of
2n−1, every other one a fixed track of the gap's size; every item's span
widens to cover the gutters it crosses; the answer is read back off the even
positions.

## What the transformation buys

Three rules come out of it that would each have been separate code in an
implementation carrying the gap alongside the track list:

- §12.5's "subtract the affected size of **every spanned track** — not just
  the affected tracks" already counts the gutters an item crosses, because
  they are tracks it spans. **A spanning item's contribution is partly
  absorbed by the gutters under it**, which is easy to miss and is visible in
  the corpus: an item wanting fifty across two tracks with ten between them
  leaves twenty for each, not twenty-five.
- §12.6's free space already has them taken out, because they are tracks with
  a base size.
- §12.7 already subtracts them before dividing what is left among the
  flexible tracks, because they are not flexible.

And a gutter can never take space from anything: both its sizing functions
are fixed, so it is not intrinsic in §12.5, not growable in §12.6, not
flexible in §12.7 and not `auto` in §12.8. It sits in §12.5.1's non-affected
round with no room to give.

## A gap of zero is a no-op, and that is the gate's spine

Expanding with no gap and sizing gives exactly what sizing the unexpanded list
gives, track for track and limit for limit. If that ever fails, the extra
tracks are perturbing something they have no business touching. The sweep
checks it on every shape.

The companion property is narrower than it looks: **where nothing spans**, a
gap of *g* in a container of *a* gives the same sizes as no gap in a container
of *a* − (n−1)*g*. Where something does span, it does not — because the
gutters absorb part of that item's contribution, which is the point.

## Widening a gap can make a track one unit bigger

Not because it was given more room. §12.7 divides the leftover by the flex
factors with truncating division, and a narrower leftover can round
differently, so the unit that used to vanish into the truncation reaches
§12.8's stretch instead. The gate asserts the bound of one rather than
monotonicity, which is simply false.

## Twelve mutations, and two that took the process with them

Both were caught by an index running past the arena — a crash, which is not a
catch, because a gate that dies cannot say what was wrong. The harness now
bounds-checks the expansion, the widened spans and the readback positions
before reading any of them, and `gu-gutter` was given a named index function
(`gu-gutter-at`) for the same reason `gu-at` has one: **an index a caller
cannot see is one the gate cannot check.** Both are now caught by assertion.

A thirteenth survived: a floor forcing a span to at least one. The grammar is
`span <integer [1,∞]>`, so nothing can reach it; it went, and the gate asserts
the precondition instead.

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

## Eighteen mutations, and six the compiler caught first

The gutter layer's ten mutations sent **six** of the ten red by a Go compile
error rather than by the gate — an unused local after the deletion — which is
not a catch. All six were rewritten in a form that compiles and re-run, and
all six are caught on their merits. That ratio is a property of the code's
shape rather than of the rules: this module binds each layer to its own local
before adding them, so removing a layer strands its name.

Of the earlier eight, four survived the first pass, and all four for one
reason: **every case in the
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

## The gutter difference is the complement of the edge layer

> Meanwhile, half the size of the difference between the subgrid's gutters
> (`row-gap`/`column-gap`) and its parent grid's gutters is applied as an
> extra layer of (potentially negative) margin **to the items not at those
> edges**.

The two layers divide each item's two sides between them without overlapping.
The subgrid's own edges take the margin-border-padding layer; every *other*
side of every item faces a gutter and takes half the difference. An item in
the middle of the subgrid has two such sides and takes the whole difference;
an item at an edge has one.

It is **half** because the note says what it is for: "the subgrid's gutters
will visually center-align with the parent grid's gutters" — one half pushing
the item before the gutter and one half the item after it.

And **the two halves are not the same half.** An odd difference cannot be
halved, so the leading side takes the larger piece and the trailing side the
smaller, and the pair still adds up to the difference across every gutter
(SPEC §7). Giving both sides the truncated half would leave every gutter a
unit short of centred.

An item's trailing side is at its **last** track, not its first — a mutation
that asks where the item begins survives every case where the item spans one
track, and needed a case built for it: an item that starts in the middle and
reaches the subgrid's last track has a gutter on one side and the subgrid's
own edge on the other.

## A span is clamped, and is at least one before it gets here

> Each grid item's grid area is clamped to the subgrid's explicit grid … if a
> span 1 subgrid has a grid item with `grid-column: 2 / span 3`, then that
> item is instead forced into (and limited to) the first (only) track.

So the span is clamped as well as the start. There is no *floor* of one,
though: the grammar is `span <integer [1,∞]>` and placement has already
refused zero. A mutation removing such a floor survived because nothing can
reach it, and it went — an unreachable guard is a claim the reader has to
check. The gate asserts the precondition instead.

## Counting the subgrid twice

`sg-own-contribution` answers zero and exists to be the place that says so. A
caller that adds the subgrid box to its parent's item list *as well as* the
subgrid's children has counted its contents twice — and the answer would look
plausible, which is what makes it worth a named function rather than a
comment.

---

# What a subgrid's lines are called

css-grid-2 §9.4, `bb subline`. "Subgrid" above answers what the *parent* sees
of a subgrid's items; this answers what the *subgrid* sees of its parent's
names, and its output is a named-line table in the subgrid's own numbering —
which is `nome.gridline`'s input.

## Two kinds of name, travelling differently

> Since subgrids can be placed before their contents are placed, the
> subgridded lines automatically receive the **explicitly-assigned** line
> names specified on the corresponding lines of the parent grid.

> When a subgrid overlaps a named grid area in its parent … **implicitly-assigned**
> line names are assigned to represent the parent's named grid area *within the
> subgrid*. … If a named grid area only partially overlaps the subgrid, its
> implicitly-assigned line names will be assigned to the **first and/or last
> line of the subgrid** such that a named grid area exists representing that
> partially overlapped area.

So an explicit name is carried across unchanged — it is a name on a line and
the line is still there — while an area's two names are **recomputed** from
the part of the area the subgrid can see. The specification states the
consequence itself: "the line name assignments of the subgrid might not always
correspond exactly to the line name assignments of the parent grid."

Only areas from `grid-template-areas` are recomputed. An *implicitly-named*
area — one that exists because an author wrote `foo-start` and `foo-end` line
names (§7.3.3) — is not: those are explicit line names and inherit straight
through like any other.

## Touching an area is not overlapping it

The clipped range has to hold at least one track, because the names have to
"represent a named grid area" and an area of no tracks is not one. The
specification's own example turns on this: `.middle` covers the parent from
`main-start` onwards, which is exactly where the `gutter` area *ends*, and
`.middle` gets no `gutter-start` or `gutter-end` at all.

## The clipping composes

Clipping an area through a subgrid and then through a subgrid of that is
clipping it once against the two spans overlaid — intersection being what it
is — so nesting needs no rule of its own. The gate checks it both ways over
every placement.

That composition is also why a missing clip can hide: a nested subgrid lies
*inside* its parent, so clipping to the inner range already subsumes the outer
one, and a mutation removing the outer clip composes to the same answer. It is
caught by the contract instead — the areas handed on name lines *this* subgrid
has.

## One line is one line, however many times it is listed

A line really can carry the same name twice: `[a a] 1fr` is legal, and §9.4
makes it routine, since the names inherited from the parent are "in addition
to any line names specified locally on the subgrid". So this module merges
three sources onto a line and does not deduplicate them.

That found a defect in `nome.gridline`, which counted name **entries**. §8.3
counts lines — "only *lines* with that name are counted" — so `x 2` on a grid
whose line 3 is named `x` twice was resolving to line 3 again instead of
moving on to the next line with that name. Fixed in all four places that walk
the table, forwards and backwards, for indices and for spans.

## Twelve mutations

All caught. The specification's three-level worked example is the first three
corpus cases, transcribed with its printed answer: an outer grid with both
explicit names and `grid-template-areas`, a subgrid covering part of it, and a
subgrid of that covering part again.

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

## A constraint is not a size

§12.6 and §12.7 both ask a question about the **container** rather than about
the tracks: is this grid being fitted to a definite space, or is it being
asked what its own min-content or max-content size would be? The answer
changes the free space, and it changes it in three different ways.

> **§12.6** For the purpose of this step: if sizing the grid container under a
> max-content constraint, the free space is **infinite**; if sizing under a
> min-content constraint, the free space is **zero**.

> **§12.7** If the free space is zero or if sizing the grid container under a
> min-content constraint: the used flex fraction is zero. … Otherwise, if the
> free space is an **indefinite** length: the used flex fraction is the
> **maximum** of …

So max-content is *infinite* in one step and *indefinite* in the next, and
those are not the same word: infinite free space means every track reaches its
growth limit, and indefinite free space means the flex fraction is the largest
any one flexible track or any one item crossing one would need — a maximum
rather than a share. And §12.8's stretch wants "remaining positive, **definite**
free space", so it does not run under either constraint at all.

The available size is still passed in and still used where a definite size is
used. What the constraint says is whether that number means anything.

### Three cases that had to be built on purpose

* **Infinite free space is not a large number.** With six hundred units to
  spare the ordinary distribution reaches the growth limits too, so only a
  container *smaller* than the limits tells the two apart: fifty units shared
  equally is twenty-five each, and a max-content constraint ignores the fifty.
* **A flex factor below one is not divided by.** "If the flexible track's flex
  factor is greater than one, the result of dividing the track's base size by
  its flex factor; **otherwise, the track's base size**." A `0.5fr` track
  holding forty asks for forty and not eighty — and the `1fr` beside it takes
  forty rather than eighty because of it.
* **An item that crosses no flexible track is not measured.** "For each grid
  item **that crosses a flexible track**" — an item in a fixed track has a
  max-content contribution that would otherwise set the fr for the whole grid.

### And one branch that was deleted rather than written

"If the free space is zero … the used flex fraction is zero" **cannot change
an answer**, and it is not implemented. When the free space is zero, "find the
size of an fr" has a leftover equal to the flexible tracks' own base sizes, so
every flexible track's share comes out at or below the base it already had and
the last line does nothing. A test for it would be a branch no input could
distinguish — a mutation that cannot be killed, dressed up as diligence.

(D382.)
