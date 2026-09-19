# Break propagation

A forced break found deep in a subtree, carried up to where it can happen.
P3.14, `bb breakprop`.

The spec is css-break-3, vendored under `test/breaks/`.

## Why it exists is in the first sentence

> **Since breaks are only allowed between siblings, not between a box and its
> container** … break values applied to children at the start/end of a parent
> are propagated to the parent, **where they can take effect**.

So `<div><p style="break-before: page">` asks for a break in a place where no
break is allowed, and the value has to travel outward until it reaches a gap
between siblings. This module is that travelling, and it is a fact about the
**box tree** rather than about any break point: nothing here asks whether a
break is legal, which is `nome.breaks`, or which one to take, which is
`nome.earlybreak`.

> Specifically … a `break-before` value on a **first** in-flow child box is
> propagated to its container. Likewise a `break-after` value on a **last**
> in-flow child box is propagated to its container. … This propagation stops
> before it breaks through the nearest matching fragmentation context.

## The stop rule is about the value's own kind

`bk-forces` says a forced **page** break is also a column break — which is
true, and is the wrong question here. A `break-before: page` inside a
multi-column container must travel *past* the container, to the page;
stopping it at the first context it could break would leave it inside the
columns, where it would set a column break and lose the page.

So `pr-target` answers what kind of fragmentainer a value is *asking for*,
and propagation stops at a context of that kind and no other. `left`,
`right`, `recto` and `verso` all target a page: the side is a constraint on
the page, not a different kind of break.

The two cases that pin this sit next to each other in `propagate.txt` — a
column break inside a multicol container, which stays, and a page break in
the same place, which goes.

## Forced values only, and that is not a simplification

The avoids reach a break point **by a different road**: §4's rules ask each
break class whether any *ancestor* says `break-inside: avoid`, so an avoid is
read downward from the break point rather than carried upward from the box. A
module that propagated both would say the same thing twice — and
`bk-combine`, which §3.1.1 points at for combining conflicting values, is
defined for forced values only.

The corpus has the case: an `avoid` on a first child stays on that child.

## Flex and grid are exempt by name

> …except in layout modes which define more specific rules to account for
> reordering and parallel layout (e.g. in flex layout or grid layout)…

A box that reorders its children takes nothing from them here, rather than
taking the wrong thing. What those rules *are* is P4.11's, which SPEC §13.3
calls the largest unknown in the project; this module's job is to not guess.

## One backward pass, and the gate is mostly about that claim

The boxes are in document order, every box after its parent, so a box is
always seen after every one of its descendants and a value travels the whole
way out in a single sweep rather than needing a walk per box.

The second implementation walks **downward** from each box in turn, building
the chain of first (or last) in-flow children and folding it from the deepest
end — per box rather than per tree, and in the other direction. Agreement
means the single sweep really does carry every value the whole way, which is
the only interesting thing about the implementation.

The gate also checks the assumption the module cannot check for itself
without doing the walk it is avoiding: that every box comes after its parent,
and that a parent has at most one first and one last in-flow child.

## A value that finds no context does nothing, and that is fine

A `break-before: column` with no multi-column ancestor travels all the way to
the root and sits there. It forces nothing — `bk-forces(column, page)` is
zero — so the effect is exactly what a value asking for a fragmentainer that
does not exist should have. The corpus records it rather than pretending the
value disappears somewhere.

## Twelve mutations, one gap and one equivalent

**The gap** was the mirror of a case that was already there. A `break-before`
on a child that is not the first had a tree; a `break-after` on a child that
is not the last did not, so the mutation that propagates `break-after` from
*any* child survived. A corpus with only one of the pair cannot tell `first`
from `last`, and the fifteenth tree in `propagate.txt` is the other half.

**The equivalent** is the first line of `pr-stops`: a box establishing no
context stops nothing. Remove it and no answer changes, because
`pr-no-context` and "this value targets no kind of fragmentainer" are the
same integer, so the comparison below it already answers `no` for every value
that could reach that line — and a value with no target contributes nothing
to `bk-combine` anyway.

It stays because those are **two different facts that happen to share a
sentinel**: one about a box, one about a value. Leaving the first to fall out
of the second would make a stated rule an accident of an encoding, which is
D322's reason and the same call made there.

## What is not here

**Whether the break is then legal**, which is `nome.breaks`, and **which of
several to take**, which is `nome.earlybreak`. Propagation does not affect
computed values — "it is part of interpreting the elements' computed values
for layout" — which is why the answers go into arenas of their own and each
box's own values are left where they are.
