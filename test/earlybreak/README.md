# The backtracking

Which break to retreat to when the one you took turns out to be illegal.
P3.14b, `bb earlybreak`.

The spec is css-break-3, vendored under `test/breaks/`.

## The centre of gravity

ALGORITHMS.md §2.8 calls this the centre of gravity, and it is: you discover
at the bottom of a page that the break you took is illegal and must retreat to
an earlier one. **This is the thing that makes fragmentation not a single
forward pass.** Chromium's answer is to track *early break candidates* during
layout and re-run the fragmentainer with a forced earlier break; the naive
alternative is exponential.

This module is the **"which one"** and not the search. Layout collects the
candidates as it goes; this says which of them are legal and which to retreat
to. Nothing here lays anything out, and nothing here decides where the page
ends.

## It needs no appeal enum, and that is the point

Chromium orders the ways a break can be bad in an enumeration of its own
invention: perfect, violating orphans and widows, violating `break-inside:
avoid`, last resort. **css-break-3 §4 already orders them, normatively**, as a
ladder of rules to drop — rule 3 (orphans and widows) goes first, then rules
1, 2 and 4 (the avoids), and then a user agent may break anywhere at all.
`nome.breaks` has taken that ladder as a parameter since P3.14a, so the
ordering here is read from the specification rather than borrowed.

The two agree, which is worth knowing about Chromium's enum rather than about
this module: violating orphans and widows is preferred over violating an
avoid, in both, and in css-break-3's case because the spec says which rule is
dropped first.

So retreating is: ask for a legal break at the strictest rung; if there is
none, drop a rung and ask again. Three rungs and a last resort, **one backward
scan each** — which is what collecting candidates during layout buys, and the
whole reason the alternative is exponential and this is not.

## The last legal break, not the first

`eb-best` answers the **last** candidate at or before the limit, because
retreating further than you have to wastes the page: every candidate behind
the limit is legal by the same rules at a given rung, and the one nearest the
limit leaves the least white space at the bottom.

But a *less-violating* break further back still beats a worse one nearer,
because the rung is chosen before the candidate. The last case in
`retreat.txt` is exactly that: a line break at 20 that only breaks orphans,
and a sibling break at 80 that breaks an avoid. Rung 1 reaches the first and
not the second, so the page ends at 20 — thirty units of white space rather
than a violated `break-inside: avoid`.

## A forced break is not a candidate

It is a certainty: the fragmentainer ends there whatever else is legal and
however much room is left. So `eb-forced` is asked first and separately, and
it takes the **earliest** forced break at or before the limit — a fragmentainer
that ran past one would contain a break it was told not to contain.

It is asked at rung zero, since relaxing only ever allows more breaks and
cannot turn a forced break into an optional one.

And a forced break inside **monolithic** content is not a break at all:
`bk-monolithic` has the last word on every answer, because content that cannot
be fragmented has no break points in it (§4.1).

## The rung is part of the answer

`eb-retreat` writes two cells: the candidate and the rung it needed. The rung
is not decoration — a caller that got a break at rung 2 has been told that the
page it is about to set **violates a `break-inside: avoid` somebody wrote**,
which is worth knowing and is invisible in the offset.

## The ladder is monotone, checked exhaustively

Anything legal at one rung is legal at every rung below it. The gate checks
this over **every break value against every break value, in every kind of
fragmentainer, monolithic and not** for class A, and over every combination of
line counts, orphans and widows for class B.

It is not a nicety. If the ladder were not monotone, climbing it could take
away a break it had already offered, and the retreat would not be a retreat —
the search could go backwards and forwards for ever, which is precisely the
failure this module exists to prevent.

## Twelve mutations, and one that needed two numbers to differ

Eleven are caught. The twelfth swaps `orphans` and `widows` on the way into
`nome.breaks`, and it survived the first pass because **every class B case in
the corpus had the two set to the same number**. Two cases where they differ —
one needing a single line before the break and three after, and the mirror of
it — make the swap visible, and they are the last two in `retreat.txt`.

It is the same shape as the rest of this project's gate gaps: a corpus that
uses the same value for two different things cannot tell the two apart, and
the mutation is what says so.

## What is not here

**The search itself**: re-running the fragmentainer with the chosen break
forced is layout's, and this is the question that search asks. **Break
propagation** — a forced break discovered deep in a subtree rising to the
fragmentation root — which is the other half of P3.14 and is about the tree,
not about the candidates.
