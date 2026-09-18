# The fragment

SPEC §7 states the model: `layout(node, constraint-space, break-token) →
fragment`. `nome.cspace` is the second argument and this is the answer — the
**immutable output** of laying a box out: its size, its children with their
offsets, its baselines, and the break token that says whether it finished.

`bb fragment` exits non-zero on any failure. 69 checks.

## There is no setter in the module

Not restraint — a consequence of the model. Layout runs **bottom-up**, because
a parent's size depends on its children's, so every child is complete before
its parent exists.

`nome.boxtree` needs `bx-set` to patch `bf-first` and `bf-count` after
building children into scratch. A fragment never needs patching, which is
what makes immutability affordable rather than a rule to enforce. `cells-set`
is deliberately not imported.

Immutability is a claim about the module's surface, so the gate checks it from
outside: pushing a parent must not disturb the children it names, and neither
may pushing anything after it.

## The arena is an output, not a stack

This is the difference from `nome.cspace`, and it is worth stating because the
two files look alike:

| | grows with | given back |
| --- | --- | --- |
| a constraint space | the layout tree's **depth** | `cs-drop-to`, on the way up |
| a fragment tree | the tree's **size** | only `fr-reset`, between documents |

A fragment tree is built once and walked many times — by paint, by
`target-counter()`, by the projection fixpoint. So there is no `fr-drop-to`,
and nothing hands a region of it back.

## Two arenas, because a child is a fragment and an offset

`nome.boxtree` puts a flat list of box indices in `kids` and points at a span
of it. A fragment child needs three cells rather than one, so `links` is rows
of `(fragment, inline offset, block offset)` and a fragment names a span.

The indirection is the point: `fr-child`, `fr-child-inline` and
`fr-child-block` mean a caller never sees a link row, so the two-arena
representation is not part of the interface and a walk written against it will
not break when a child grows a fourth cell.

**Only `fr-child` can refuse an index**, and the asymmetry is real rather than
an oversight: −1 is not a fragment, so it can mean "no child", while 0 and
every negative number *are* legal offsets, so neither offset accessor has a
value left to answer with. A walk asks `fr-child` first and asks for offsets
only inside the range it answered.

## A fragment with no baseline is not one with baseline zero

The same trap `nome.cspace`'s indefinite size is, one concept over. Three
things have to be told apart:

| | baseline |
| --- | --- |
| an empty block | nothing to align on |
| a box whose baseline is at its top edge | `0` |
| a box pulled up by a negative margin | negative |

So neither `0` nor `-1` will do, and the answer is `nome.lu`'s not-a-length:
one past the limit, where no real length can reach. `fr-push` clamps lengths
and leaves that sentinel alone — clamping it would turn it into −limit, which
*is* a length, and a fragment would then claim a baseline nobody found.

**Two baselines and not one**, because CSS asks for both: an inline-block
aligns on its last line's baseline when it is in flow and its first when it is
not. A fragment that answered one would be wrong for one of the two callers.

## A break token is −1 or a child index

Not a flag, and the reason is the same one `nome.boxtree`'s `bf-split` gives:
"finished" and "resume at child 0" are different answers and a flag has one
bit. `fr-complete` is −1; anything else is the index of the child to resume
at.

`ff-break` is the *outgoing* token. SPEC §7 passes a break token back **in** to
produce the next fragment, which is the whole of how fragmentation stays a pure
function rather than becoming a resumable coroutine.

A clean break resumes past the children this fragment held, so `break ==
count`. A child that is itself split is held by *both* fragments and named by
the break, so `break == count − 1`. Both are legal, which is why the gate
asserts the shape — the break is a valid child index — and not the equation.

## What the first runs found

The corpus passed 69 of 69 on its first run, which is not a good sign on its
own — a corpus that never fails is a corpus that might not be asking anything.
That is what the mutation pass below is for.

What did fail was the **probe**, twice, and both in the direction the
four-language constraint always pushes:

- **Rust refused a nested mutable borrow**: `fr-child(frags, links, r,
  fr-at(frags, r, ff-count()))` borrows the arena twice in one call. Bound to
  a local first, which is the same fix this constraint has wanted every time.
- **Rust warned that a mutable's initial value was never read** — the probe
  held the leaf count in a `^:mut` set after the loop. Restructuring it so
  each parent's row is *the value its push answered* removed the variable and
  is better code besides: nothing in the probe does arithmetic on an arena
  index, which is also what a layout algorithm will do, because it has the
  row.

## What a mutation pass says

Twelve mutations, each a thing a reader could plausibly write, all caught:

| mutation | result |
| --- | --- |
| `clamp-len` clamps the not-a-length too | 4 checks lost |
| no-baseline is zero | 3 |
| complete is zero, colliding with resume-at-child-0 | 2 |
| `fr-attach` answers the row *after* its own pushes | **panic** |
| `fr-child` takes the span start from the count | **panic** |
| the bounds check is off by one | **panic** |
| `fr-is-complete` is inverted | 3 |
| `fr-child-block` answers the inline offset | 2 |
| `fr-reset` leaves the links behind | 1 |
| `fr-has-baseline` tests for zero | 4 |
| `fr-push` stores the baselines the other way round | 4 |
| a link is four cells | 9 |

**Three of the twelve panic rather than fail**, and that is the honest reading
of the two-arena design: a wrong link-row index is an out-of-range read into
the arena, not a wrong answer. Go's bounds check catches it, which means the
gate catches it — but it is caught by the *host* rather than by a check, and a
language whose arena did not bounds-check would read a neighbouring
fragment's cell instead. That is the price of `first`/`count` spans over a
flat arena, and it is the same price `nome.boxtree` already pays.

The narrowest margin is `fr-reset` leaving the links behind, at one check:
only the reset check reads the link count afterwards. It is enough to fail
the gate, and the first place to add rows if reset grows a second caller.

## What it does not cover

Each deferred on the thing that would read it:

- **Out-of-flow descendants.** LayoutNG's fragment carries the list of
  absolutely positioned descendants whose containing block is further up, so
  the ancestor can place them once it knows its own size. P3.16.
- **The break token's contents beyond a resume point** — the appeal to a
  better earlier break, the monolithic-overflow flag, the per-child tokens a
  nested fragmentation context needs. P3.14.
- **Baselines from real content.** A baseline is a number here. Where the
  number comes from is line layout, P3.11.
- **Physical coordinates.** The size and the child offsets are logical, in the
  fragment's own writing mode, which is why the mode travels with them.
  `nome.geom` converts at the paint edge and nothing here does.
- **Ink overflow**, which is not the size: a glyph, a shadow or an outline can
  paint outside the fragment. Paint needs it, phase 5 is where paint is.
