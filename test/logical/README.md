# The logical properties

CSS Logical Properties and Values 1. `margin-block-start`,
`inset-inline-end`, `padding-block-end` and the rest are **the same
properties** as their physical counterparts, chosen by the writing mode — and
HTML's user-agent sheet is full of them, so nothing can cascade a real
document without knowing which pairs with which.

`bb logical` exits non-zero on any failure. 2350 checks.

## `worked-cases.json`

The worked cases the specification states **in prose**: which physical
property a logical one is, in a given writing mode and used direction. Each
row is `{prop, mode, dir, want}`, with `mode` and `dir` in the spec's own
spellings.

**They are not derived, which is the whole point of them.** An expectation
derived from the same naming convention `logical.py` uses would be wrong
exactly where the generator is wrong. These thirty-eight are transcribed from
the prose instead.

**They were a Go literal until D593** — thirty-eight string pairs inside
`kin/scripts/logical.go`'s `main`, which is a corpus that had not been written
down: nothing but that one gate could read them, and that gate runs in one
language. Now `bb driverrows logical` answers them on three arms and
`bb logical` reads the same file, so the fact lives in one place.

## What was missing was the pairing, not a rule

The roadmap entry said it: *"CSS Logical Properties states it and `mdn/data`
does not record it, so it is a table to be extracted rather than a rule to be
written."*

`mdn/data` has the logical property **names** — 70 of them, standard and
unprefixed — and records nothing about which physical property each one is.
So `kin/scripts/logical.py` derives the pairing from the naming convention the
specification uses:

```
<family>-<flow-relative side>[-<part>]  ->  <family>-<physical side>[-<part>]
[min-|max-]<axis>-size                  ->  [min-|max-]<physical axis>
```

and then **asserts every physical name it produces against mdn's
standard-property list**. If the rule paired `margin-block-start` with
something mdn does not call a standard property, the generator refuses to run.
That is the same argument `properties.py` already makes for shorthand longhand
order: the order is derived by a rule stated in the generator and asserted,
not typed out.

### Four families break the pattern

Each is listed rather than guessed, because a rule that covered three of them
would be a rule that got the fourth wrong:

| logical | physical | why it is not the pattern |
| --- | --- | --- |
| `inset-block-start` | `top` | the physical family is the **bare** side — what CSS 2.1 named them before there was an `inset` shorthand |
| `border-block-start-width` | `border-top-width` | the side goes in the **middle** |
| `overflow-block` | `overflow-y` | an **axis** mapping, and the physical names are x and y rather than the extents |
| `contain-intrinsic-inline-size` | `contain-intrinsic-width` | the family is a prefix and the axis word a suffix |

### A logical shorthand is not in the table

`margin-block` sets two longhands and the cascade expands it before anything
asks which physical property it is, so pairing it with one would be pairing it
with two. `properties.py` already records its longhands. 44 longhands are in
the table; the 12 logical shorthands and the 4 corner properties are out, each
for a stated reason the generated file prints.

## Two files that know nothing about each other

| | knows | checked by |
| --- | --- | --- |
| `nome.wm` | which physical side `block-start` is, per writing mode | `bb wm`, 204 cases |
| `kin/logicaltable.kin` | which family and side each logical name is | its generator, against mdn |
| `nome.logical` | nothing else — it puts those two together | this gate |

`lg-physical-slot` is the one line the module exists for. Nothing in it knows
which side `block-start` maps to; that is the point of §6.4's table living in
one place.

## A side depends on direction; an axis does not

This is the whole difference between the two kinds of row, and the gate checks
it for **every** row rather than for a chosen few:

- an **axis** mapping gives the same answer in `ltr` and `rtl`, because a
  direction reverses an axis and does not rotate one;
- a **block** side also ignores direction — §6.4's table only reverses the
  inline axis;
- an **inline** side must differ between `ltr` and `rtl`.

So `inline-size` is `height` in a vertical mode and `width` in a horizontal
one, and the same either way in `rtl`. An axis mapping asks a strictly smaller
question than a side one.

## The mapping is a bijection over the four sides

In every writing mode and direction, the four logical sides of one family land
on four **different** physical properties, and between them on all four. The
gate checks that for eight families across five modes and two directions.

A table that paired two logical sides with one physical property would pass
every named case and fail only here — and it is the mistake a hand-typed table
would most plausibly contain.

## The two enumerations must agree

The table's side codes are 0…3 for block-start, block-end, inline-start,
inline-end. `nome.wm`'s `lg-*` are its own numbering, and the two are written
in different files by different generators. So the gate resolves
`margin-<side>` through `nome.logical` and separately through
`wm-physical(lg-<side>, …)`, and requires the same answer — in every mode and
direction. A table whose codes drifted from the module that reads them would
be a table read wrongly, silently, in every writing mode at once.

## What the spec's worked cases are for

Thirty-nine of them, spelled out rather than derived. If the generator's naming
rule is wrong, a *derived* expectation is wrong the same way and agrees with
it. These are the rows that would catch that.

## What a mutation pass says

Eleven mutations, all caught, none survived. The two sources are mutated
separately: the reader in `kin/logical.kin` and the generated table in
`kin/logicaltable.kin`, because the table is committed and a reader of this
repo could break either.

| mutation | checks lost of 2350 |
| --- | --- |
| `right` and `left` are the same slot | 113 |
| the table's side codes are read in the wrong order | 108 |
| a side mapping ignores the direction | 96 |
| `lg-find` stops at the first row instead of the first match | 90 |
| `lg-find` is case sensitive | 44 |
| an axis mapping asks the direction too | 33 |
| the four physical candidates are rotated (in the table) | 25 of 2421 |
| the name and its length come from different slots | 21 |
| the block axis is the inline one | 14 |
| `lg-find` matches a prefix | 2 |
| the blob does not refuse an index past the end | **panic** |

Two rows there are worth a second look. **Rotating the table's candidates
changes the totals** — 25 of 2421, not of 2350 — because the mutation inserts
a row, and the gate's checks are per-row. A count that moves with the mutation
is a reminder that these numbers measure the corpus and not the defect.

And **`lg-find` matching a prefix costs two checks**, which is as thin as this
gate gets: only the two deliberate prefix cases see it. It is enough to fail,
and it is where to add rows if name lookup grows a second caller.

The blob mutation panics rather than failing, for the same reason three of
`nome.fragment`'s did: an unguarded index into a flat array is an
out-of-range read, caught by Go's bounds check rather than by a check of
ours.

## Another survivor that was not

`lg-find` walks the table and guards its assignment with `found == -1` — kin
has no `break`, so that is how a linear search stops looking. Removing the
guard, so the walk takes the **last** match instead of the first, survives.

It is an equivalent mutant: the table's 44 names are **distinct**, so at most
one row matches and first and last are the same row. Checked exhaustively —
44 rows, 44 distinct names, 946 pairwise comparisons in the gate now, where
before the uniqueness was true and untested.

Same resolution as `nome.strut`'s redundant clamp. The guard stays, because
"stop once found" is what the code means and the alternative reads as though
overwriting were intended. The invariant it relies on is now checked. And the
mutation was replaced by one that is not equivalent: `lg-find` answering the
first *row* rather than the first *match*, which returns `margin-block-end`
for every name and is caught immediately.

Two equivalent mutants in two modules is a pattern worth naming: both were
**redundant guards whose redundancy depended on an untested invariant**. The
mutation pass could not see them, and that is the right answer — what it
surfaced was a missing check, one level up from the code.

## What it does not cover

- **The corner properties** — `corner-block-start-shape` and its three
  siblings. A flow-relative corner is two sides at once and needs §6.5's
  line-relative mapping as well, which is a different question from §6.4's.
  Deferred rather than mis-paired, and the generated table prints the reason.
- **Which wins when both are set.** CSS Logical says the cascade decides
  between `margin-top` and `margin-block-start` by declaration order after
  the logical one is resolved, and that is a cascade change, not a table.
  `nome.cascade` is where it goes.
- **Logical values** — `float: inline-start`, `text-align: start`,
  `caption-side: block-end`. Those are values rather than property names and
  map through the same table, but nothing yet reads them.
- **`inset` as a shorthand of four logical longhands.** `properties.py`
  records the longhands; nothing yet asks this table about a shorthand and it
  refuses to answer about one.

## `caption-side` — css-logical-1, vendored for D874

| file | sha256 |
| --- | --- |
| `css-logical-1.html` | `af60f2a2e9be99c77e756da9a98f403afb402db371c08d0f4c3549e02b0d9927` |

The **Editor's Draft of 12 December 2025**, fetched from
`drafts.csswg.org/css-logical-1/`. §2.1 settles the roadmap leaf that waited on
it, and not the way the leaf expected. It adds **only** `inline-start |
inline-end` to `caption-side` -- not `block-start | block-end` -- and adds even
those *"only for implementations that support left and right values for
caption-side"*, which nome, whose `caption-side` is `top | bottom`, does not.
And it says the existing two are *"idiosyncratically redefined as assigning to
the block-start and block-end sides of the table"*, with the mapping taken from
*"the writing mode of the caption's containing block (that is, the table
wrapper box)"*. So there is no value to add; `top` and `bottom` are already
flow-relative.
