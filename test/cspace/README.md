# The constraint space

LayoutNG's central claim is that layout is a **pure function** of a node and a
constraint space. That is the property SPEC §7 wants for the whole engine,
arrived at from the other direction: it is what makes a layout result
cacheable, what makes two runs agree, and what makes a layout algorithm
testable without a document around it.

The claim only holds if the space holds **everything** the algorithm may read
and **nothing** it may not. So `nome.cspace` is a record with named fields and
no behaviour beyond the two questions a field cannot answer for itself.

`bb cspace` exits non-zero on any failure. 49 checks.

## A row in an arena

A kin function answers one integer, and a record with nine fields cannot be
passed as nine arguments down a layout tree. The arena grows with the
**depth** of that tree and not with its size: a space is pushed on the way
down and `cs-drop-to` gives the region back on the way up — the discipline
`nome.boxtree`'s `scratch` already keeps.

## The two questions a field cannot answer

**An indefinite size is not a number.** A block container given no height
offers its children a block dimension that is not yet decided, and CSS has no
number for that.

The sentinel is **one past the engine's limit**, which is where the limit
earns its keep twice: every real length is clamped into ±limit, so a value one
further out cannot be a length. The obvious candidates both fail:

| candidate | why not |
| --- | --- |
| `-1` | an available inline size can legitimately be negative — that is what an over-constrained box has |
| `0` | that is what an empty box has |

So `cs-push` clamps sizes on the way in and leaves the sentinel alone, which
is the one place the two have to be told apart: clamping an indefinite size
would turn it into −limit, a real length, and the space would then offer a
child a definite size nobody chose.

The sentinel's cost is stated rather than hidden: a caller who computes
`-limit - 1` by hand and means a length gets an indefinite size.

**The used direction is never the stored one.** A vertical writing mode with
`text-orientation: upright` uses `ltr` whatever `direction` said (§6.4's
note), and every mapping in `nome.wm` is indexed by the *used* value.

`cs-used-dir` is asked and never stored. A stored used-direction is a field
that can disagree with the three it derives from, and a layout algorithm
reaching for `cf-dir` directly would read the computed value and be wrong for
every upright box. There is nothing to reach for.

## Why both sizes are fields

A percentage inside a block whose height is `auto` resolves against the
block's own percentage basis, not against the space it was given. An
algorithm that used the available size for both would be right whenever they
agreed and silently wrong when they did not — which is why they are two
fields and not one with a comment.

## What the first run found

`want 1200000000, got -1200000000`, on the check that a real size is clamped.
The out-of-range input was `limit * 2`, which **overflows an int32 in the
test** and arrives negative, so the clamp did exactly the right thing with
the wrong number. The check was wrong, not the clamp — the same trap
`lu-add`'s first version fell into, one layer up. It passes `limit + 1000`
now.

## What it does not cover

Everything a constraint space will eventually carry that nothing yet reads,
each deferred on the thing that would read it:

- **Fragmentation** — the block fragmentation type, the fragmentainer's block
  size and the offset into it. P3.14.
- **The BFC offset and the margin strut** — P3.5, where margin collapsing
  is, and the strut is the mechanism it needs.
- **The exclusion space** — the floats a line has to avoid. P3.13.
- **Cache slots.** LayoutNG's space carries what its cache needs to decide a
  hit. nome has no layout cache, and a field for one would be a field
  nothing writes.

## What a mutation pass says

Eight mutations, each a thing a reader could plausibly write, all caught:

| mutation | checks lost |
| --- | --- |
| `clamp-size` clamps the sentinel too | 2 |
| the sentinel is `-1` | 2 |
| `cs-used-dir` answers the computed direction | 4 |
| `cs-pct` answers the available size | 2 |
| `cs-avail` has its axes the other way round | 2 |
| `cs-drop-to` drops rows as if they were cells | 1 |
| `cs-definite` tests for zero | 4 |
| `cs-fixed` has its axes the other way round | 2 |

Two of them are worth reading as a pair. The sentinel's two mutations — the
clamp swallowing it, and the sentinel moving to `-1` — each cost only **two**
checks, which is thin for the file's central invariant; they are caught
because `cs-push` is asked for an indefinite block size in the arena checks
and `cs-definite` is asked of what comes back. That is the narrowest margin
here and the place to add rows first if the space grows a third size.

`cs-drop-to` costs one: only the arena-depth check reads the count after a
drop. It is enough to fail the gate, and a note for whoever adds a nested
push.
