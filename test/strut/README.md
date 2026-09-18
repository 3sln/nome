# The margin strut

CSS 2.1 §8.3.1. Two adjoining vertical margins do not add — they **collapse**
into one, and the rule is stated as three cases: if both are positive the
larger wins, if both are negative the more negative wins, and if they are
mixed the result is the sum of the largest positive and the most negative.

Those three cases are **one sum**. Keep the running maximum of the positive
parts and the running minimum of the negative parts, and the collapsed value
is the two added together — `(10, 20)` gives `20 + 0`, `(-10, -20)` gives
`0 + -20`, and `(10, -20)` gives `10 + -20`. No branch distinguishes them.

`bb strut` exits non-zero on any failure. 2032 checks.

## Collapsing is n-ary, and that is the whole argument for a strut

This is the thing the gate found, and it found it in the **test** rather than
in the code.

§8.3.1 says *"when two or more margins collapse"* and then describes one
computation over the whole **set** of adjoining margins: the maximum of the
absolute values of the negative ones deducted from the maximum of the positive
ones. The first version of this corpus computed its expectation by folding the
two-margin rule pairwise, which is a different operation. The smallest case
that tells them apart is `{-320, +320, -320}`:

| | answer |
| --- | --- |
| over the set | max positive 320, max negative −320 → **0** |
| folded pairwise | `collapse(collapse(-320, 320), -320)` → **−320** |

Because collapsing −320 with +320 to 0 **loses the fact that a positive of 320
was ever seen**. Once it is a single number, the information needed to collapse
the next margin correctly is gone.

That loss is exactly what ALGORITHMS.md §2.1 means by *"carry a margin strut
(the set of adjoining margins seen so far, positive and negative maxima)
rather than a number."* A number cannot hold a positive and a negative maximum
at once, so it cannot be folded into. Two numbers can — and the fold **over
the pair** is associative and commutative, because a max and a min separately
are.

So `st-collapse` is §8.3.1's two-margin case and nothing more. It exists
because that is how the specification's prose reads and a corpus should be able
to ask the specification's own question; the module says in as many words that
it must not be folded over a run, and the gate keeps a check that pins the
disagreement so nobody re-derives the wrong expectation later.

## A strut whose value is zero is not an empty strut

Three states that a value cannot distinguish:

| | value | empty |
| --- | --- | --- |
| nothing contributed | 0 | **yes** |
| a single margin of `0` | 0 | no |
| `+10` and `−10` | 0 | no |

Emptiness decides whether a block's own position is still open — LayoutNG
resolves a BFC offset on the first thing that cannot collapse through, and
"has anything been contributed yet" *is* that question — so it is a field and
not a comparison against the value.

The same shape as `cs-indefinite` and `fr-no-baseline`: a state that a
plausible sentinel value would collide with. Here the answer is not an
out-of-range sentinel but a **count**, because a count answers a second
question too.

## The count is not a flag

`sr-seen` counts contributions rather than recording that there were some,
because a walk asks two things of it:

- **Is this strut open at all** — whether a BFC offset is still unresolved.
- **Did exactly one margin reach it** — how a self-collapsing block is told
  from a block whose own top and bottom margins collapsed together.

A flag answers the first and not the second. Same reasoning as
`nome.boxtree`'s `bf-split`, which is an index rather than a boolean for the
same kind of reason.

## Why the maxima keep their signs

`sr-positive` is never below zero and `sr-negative` never above it, which is
what makes their sum the answer with no case distinction. A strut given only
negative margins still has a positive maximum of zero — and that is not a
missing value, it is §8.3.1's *"if there are no positive margins, the maximum
of the absolute values of the adjoining margins is deducted from zero."* The
spec's special case is the identity element.

It also means the sum cannot overflow: each margin is clamped into ±limit on
the way in, so the positive maximum is at most `+limit` and the negative at
least `−limit`, and their sum lands inside the range. The gate checks that
with both extremes in one strut, where a naive implementation would wrap.

## A reset is an interruption

A border, a padding edge or a clearance **interrupts** the run of adjoining
margins: §8.3.1's adjoining conditions are all conditions on there being
nothing in between. So `st-reset` is not a convenience — it is the mechanism
by which "adjoining" stops being true, and after it a margin stands alone.

## A copy is for going back

ALGORITHMS.md §2.1: a BFC block offset may not be known until a child forces
it, and LayoutNG's answer is to leave it unresolved and re-lay-out the subtree
if the guess was wrong — *"one of the few places a speculative layout is
unavoidable."* A walk that may have to go back needs the strut it had before
it guessed, so `st-copy` pushes a duplicate and the gate checks that changing
either one does not touch the other.

## What a mutation pass says

Fourteen mutations, all caught, none survived:

| mutation | checks lost of 2032 |
| --- | --- |
| the positive maximum takes the margin's *negative* part | 1280 |
| the negative minimum takes the margin's *positive* part | 1276 |
| the value subtracts the maxima instead of adding them | 1272 |
| `st-collapse` takes the larger of the two margins | 111 |
| `st-collapse` adds the margins | 70 |
| joining adds the two struts' values | 32 |
| `st-copy` aliases the original's row | 3 |
| a margin is not clamped into range | 2 |
| emptiness is a comparison against the value | 2 |
| a fresh strut's positive field starts below zero | **1** |
| a reset leaves the count behind | 1 |
| appending replaces the positive maximum | *compile* |
| the count saturates at one, as a flag would | *compile* |
| joining overwrites rather than folds | *compile* |

The one-check margins are both deliberate and both about a single distinct
state: the invariant check that a fresh strut's positive field is not negative,
and the reset check that the count goes back to zero. Each is the only place a
corpus *can* see that state, so one check is the right number rather than a
thin one.

## The two "survivors" that were not

A mutation pass reported two survivors: removing the inner clamp in
`st-append`, so `max(p, max(m, 0))` becomes `max(p, m)`, and the negative
analogue.

They are **equivalent mutants**, not gaps in the corpus. `sr-positive` is `0`
after a push or a reset and is only ever assigned `max(p, …)`, which is `≥ p`
— so `p ≥ 0` at every reachable state, and for every such `p`:

```
max(p, m) == max(p, max(m, 0))
```

Checked exhaustively over the reachable range rather than argued: zero
counterexamples for `p ≥ 0`, and the equality fails the moment `p` could be
negative (`p = −5, m = −3` gives `−3` against `0`). No corpus can catch the
removal of a clamp that does nothing.

The clamp stays, because it makes the field's sign a **local** property of
`st-append` rather than a consequence of reading the whole module. But the
argument for keeping it is only as good as the invariant, so the invariant is
now checked directly — at every reachable state, after an append, after a
join, and after a reset — and the mutation pass carries a replacement that
breaks the invariant rather than the redundancy. That one is catchable, and
caught.

The general point: a surviving mutant is a claim about the corpus, and it is
worth one step of checking before it is believed. Sometimes the answer is that
the mutation changed nothing, and then the honest response is to say so and
test the reason.

## What it does not cover

The strut is the data structure. The algorithm that uses it is the rest of
P3.5, and each piece is deferred on the thing that would drive it:

- **Which margins are adjoining.** §8.3.1's conditions — no border, no
  padding, no inline content, no clearance, no line boxes between them — are
  questions about a box tree, and answering them is block layout itself.
- **Self-collapsing blocks**, whose top and bottom margins collapse together
  so the block has no height of its own. `sr-seen` is what will tell one
  apart; nothing yet asks.
- **The BFC block offset and its late resolution**, including the speculative
  re-layout. That needs a layout to speculate.
- **Clearance**, which interacts with collapsing by preventing collapse
  through — so it is a reason to call `st-reset`, and floats (P3.13) are
  where clearance comes from.
- **Quirks-mode margin collapsing.** LayoutNG's strut carries extra fields for
  it; nome has no quirks mode for margins yet, and a field nothing writes is
  a field that can disagree with itself.
