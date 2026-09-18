# Resolving the inline size

CSS 2.1 §10.3.3. A block-level, non-replaced box in normal flow has one
equality to satisfy:

    margin-start + border-start + padding-start + inline-size
      + padding-end + border-end + margin-end = containing block's size

and up to three of those seven are `auto`. §10.3.3 resolves it with five rules
in a stated **order**, and the order is the whole difficulty — the rules
overlap, and applying them in another order gives different answers for cases
that occur constantly.

`bb sizing` exits non-zero on any failure. 3945 checks.

## The spec, vendored

`css2-visudet.html` is CSS 2 §10 as published, fetched 2026-09-18.

    sha256  12e8bc0e6b7c96d81c85f40690f296333342c0babe26ecee1fbf8a1fbd7f3834

## One function, three answers

`sz-inline` takes a `which` argument — 0 the used size, 1 the used
margin-start, 2 the used margin-end — the same shape `cs-avail` takes for its
axis. Three separate functions would be the rule written three times, and
three implementations of an *ordered* rule set is three places for the order
to drift.

The gate checks the three agree, over the whole input sweep: their sum plus
the border and padding is the containing block's size. They cannot fail that
unless the rule is implemented more than once.

## The equality is a property, not a case

§10.3.3 opens with the equality and every rule is a way of satisfying it — so
it holds for **every** input, including the over-constrained ones, where the
ignored margin is recomputed to make it hold. That makes it checkable over the
whole input space rather than in chosen cases: six values for each of three
`auto`-able inputs, two edge widths each side, both directions, two container
sizes. 3456 of the checks are that one property.

## `auto` is the not-a-length, for the third time

After `cs-indefinite` and `fr-no-baseline`. A margin of `0` satisfies the
equality and a margin of `auto` is solved for, so they cannot be the same
value — and a negative margin is entirely ordinary, so no in-range value could
mean `auto`.

## The two orderings that matter

**Rule one protects rule five.** A box wider than its container with two
`auto` margins: without rule one, rule five would centre it on *negative* free
space and give it two equal negative margins. Rule one zeroes the margins
first, the box then over-constrains, and the overflow lands on the end margin
in `ltr`. The gate states the value rule one exists to avoid, so dropping rule
one fails a check rather than passing a different one.

Rule one fires on **strictly** larger, so a box that exactly fills its
container still centres — on zero free space. One unit wider and it does not.

**Rule four precedes rule five.** With both an auto size and two auto margins,
rule four zeroes the margins and the size takes everything; rule five first
would centre a box whose size is not yet known.

## Rule two is unconditional, and that is correct

§10.3.3 describes over-constraint as a *case*: "if all of the above have a
computed value other than `auto`, the values are said to be over-constrained".
The implementation has no such test. By the time the last rule runs nothing is
`auto`, and recomputing the ignored margin answers the value it already had
whenever the equality holds.

So there is no "is it over-constrained" predicate that could be wrong, and no
case where a box is over-constrained and nothing noticed. The gate checks a
box that already fits comes back unchanged in all three answers.

## The odd unit goes to the start margin

Free space is a whole number of 64ths and half of an odd one is not, so
something takes the remainder. It is the **start** margin, because `lu-div` is
the project's one rounding rule and rounds half away from zero.

The first version of this gate asserted the *end* margin, on the reasoning
that Chromium's truncating division would put it there. nome rounds instead,
so the check was wrong and the code was right. Choosing by the unit's own rule
rather than by taste is what D245 argued for: a second rounding rule here
would be exactly the drift that argument exists to stop.

`margin-end` is then computed as the remainder rather than by a second
halving, so the sum is exact whatever the rounding did.

## What a mutation pass says

Fourteen mutations, all caught, none survived — after the corpus grew the two
cases the first pass exposed:

| mutation | checks lost of 3945 |
| --- | --- |
| `which` picks the wrong answer for the start margin | 3663 |
| the edges are counted once rather than on both sides | 2172 |
| an `auto` value reads as zero, so nothing is solved for | 787 |
| rule four's guard never fires, so it no longer precedes rule five | 419 |
| over-constraint ignores the wrong margin | 18 |
| rule five halves the container rather than the free space | 12 |
| rule one is dropped | 11 |
| rule one fires whenever the box is not empty | 11 |
| rule one counts `auto` margins as themselves | 6 |
| rule four forgets the border and padding | 6 |
| rule one zeroes only the start margin | 4 |
| the end margin is a second halving rather than the remainder | 3 |
| rule five forgets the border and padding | **1** |
| `auto` is −1 rather than the not-a-length | **1** |

Two rows are worth reading against each other. `which` picking the wrong
answer costs **3663** checks and is the kind of mistake that could not survive
a single run; `auto` being −1 costs **one**, and is the kind that would ship.
The one check that catches it is the explicit `sz-is-auto(-640)` — a negative
margin is not `auto` — because everywhere else a −1 sentinel behaves close
enough to a real margin to pass.

**A check count says how often a corpus asks, not how much the answer
matters**, which is the lesson D261 drew from the orthogonal-flow gate. This
table is the clearest illustration of it in the project: the two gaps this
pass actually found sat at 1 and 3 checks *after* being closed, below eleven
mutations that matter less.

## What the mutation pass found

Six of fourteen survived the first pass. Three were equivalent mutants, one
was a harness error, and **two were real gaps** — the best yield of any pass
in this project so far, and worth reading case by case.

### The real gap: rule one counts the *definite* margin

§10.3.3's rule one reads "plus any of `margin-left` or `margin-right` that are
not `auto`". Dropping that clause survived every check the gate had.

The reason is an exact coincidence. All the existing over-constraint checks put
the `auto` margin on the side rule two **ignores** — and there the two paths
give the same number:

| | zeroing then over-constraining | solving for the auto margin |
| --- | --- | --- |
| `auto` end margin, ltr | `avail − fixed − size − ms` | `avail − fixed − size − ms` |

The case that tells them apart is the other way round: `margin-left: auto` with
a definite `margin-right`, on a box that overflows, in `ltr`. Correct gives
`(start 0, end 400)`; without the clause it gives `(start −600, end 1000)`.

That is a real pattern — an `auto` margin on the side that is *not* ignored is
what `margin-left: auto; margin-right: 10px` is — and the gate had no case for
it. It does now, in both directions, with the value the clause exists to avoid
stated so dropping it fails rather than passing differently.

### The second gap: half of rule five was untested

Rule two is unconditional and runs **last**, so it recomputes one margin from
the other — the end margin in `ltr`, the start margin in `rtl`. That makes each
of rule five's two assignments live in exactly **one** direction:

| | `ms` from rule five | `me` from rule five |
| --- | --- | --- |
| ltr | live | overwritten by rule two |
| rtl | overwritten by rule two | live |

So a mutation replacing `margin-end = free − ms` with a second halving
survived: the only odd-free-space check was in `ltr`, where that line is dead.
An odd free space now runs in both directions, and the two are required to
agree — which they do, so the extra unit lands on the start margin either way.

This is not dead code; it is code each half of which is reachable only in one
direction, which is a harder thing to notice than dead code and exactly what a
mutation pass is for.

### Three equivalent mutants, proven rather than argued

Each was checked exhaustively against an independent model of §10.3.3 over
16,384 inputs — four container sizes, eight values for each of three
`auto`-able terms, two edge widths each side, both directions — with **zero**
differing inputs:

- **Rule one firing on `>=` rather than `>`.** At an exact fit the free space
  is zero, so an `auto` value resolves to zero anyway — which is what zeroing
  it does. The boundary of rule one is unobservable.
- **Rule one running even for an `auto` size.** `lu-clamp` of the not-a-length
  is −limit, so the sum can never exceed the container and the rule cannot
  fire. The spec's guard is documentation of an impossibility here.
- **Rule four solving for the size without zeroing the `auto` margins.** Rule
  three then solves for them with the same equality, and gets zero.

All three were replaced with mutations that are not equivalent, and all three
replacements are caught.

## The logical form, not the physical one

Nothing here mentions left or right. §7.2 says the computation is the same with
the logical substitutions, and `dir` enters in exactly one place: which margin
is ignored when the box is over-constrained.

## What it does not cover

- **`min-width` and `max-width`** (§10.4). An `auto` size can come out
  negative here and is not floored, because §10.3.3 does not floor it —
  `min-width`, whose initial value is 0, does. The gate checks the raw
  negative answer rather than hiding the deferral.
- **Percentages.** A percentage margin or size resolves against the containing
  block's inline size, which is an argument here — so the resolution belongs
  to whoever turns a computed value into a used one, not to this.
- **Floats and absolutely positioned boxes** (§10.3.5, §10.3.7). A float's
  `auto` margins are zero and its `auto` width is the shrink-to-fit width,
  which needs min-content and max-content sizes. P3.13 and P3.16.
- **Replaced elements** (§10.3.4). The used size comes from the intrinsic
  dimensions first and then these rules apply to the margins, so this is half
  of that algorithm already.
- **The block size** (§10.6.3), which is the other half of §10 and needs a
  layout to have placed the children.
