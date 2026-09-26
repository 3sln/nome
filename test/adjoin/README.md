# Which margins are adjoining

CSS 2.1 §8.3.1. `nome.strut` collapses margins that adjoin; this decides
**which ones do**, and the two halves are separate for the reason §8.3.1
itself separates them — the arithmetic is a sentence and the adjoining
conditions are a page.

`bb adjoin` exits non-zero on any failure. 100 checks.

## The spec, vendored

`css2-box.html` is CSS 2 §8 as published, fetched 2026-09-18.

    sha256  8875bbcdefe6edc0d14fbd4a8d336b1062d2feb60aa65985bef60e86c530d99f

The module is written against that text rather than against a recollection of
it, and the seven implied rules the gate checks are quoted from it verbatim in
`kin/scripts/adjoin.go`.

## A definition, and then its consequences

§8.3.1 has a shape worth naming. It gives a **definition** — two margins are
adjoining *if and only if* three things hold — and then a list of seven rules
that "the above rules imply".

`nome.adjoin` implements only the definition:

1. both belong to in-flow block-level boxes participating in the same block
   formatting context;
2. no line boxes, no clearance, no padding and no border separate them;
3. both belong to vertically-adjacent box edges, forming one of four pairs.

And the gate checks the seven consequences. That division is the whole design,
because **a consequence checked against an independent implementation of
itself is a tautology**, and one checked against the definition is a test. The
spec handed over the properties; refusing to implement them is what makes them
worth checking.

## The four pairs

| pair | function | what separates them |
| --- | --- | --- |
| a box's top margin and its first in-flow child's top | `aj-parent-first` | the **parent's** top border or padding |
| a box's bottom margin and its next in-flow sibling's top | `aj-siblings` | only clearance on the second |
| a last in-flow child's bottom and its parent's bottom | `aj-last-parent` | the parent's bottom edge, or a decided height |
| a box's own top and bottom margins | `aj-through` | any of six things, recursively |

The asymmetry in the first row is the one a reader gets wrong: the **child's**
own top border is inside the child and is not between the two margins. The
gate checks both directions of it.

## `auto` and zero are different fields

§8.3.1 asks for different ones in different places, which is why the facts row
carries both:

- a parent's bottom margin adjoins its last child's only if the parent's
  computed height is **`auto`**;
- a box collapses **through** itself if its height is `auto` **or** zero.

So a box with `height: 0` collapses through itself and does *not* let its
child's bottom margin reach its own — the height is decided, so the bottom
edge is where the height puts it. That pair of checks sits side by side in the
gate, because a single `height-is-auto-or-zero` field passes one and fails the
other and there is no third case to notice.

## "Always" is a word worth checking exhaustively

Rule 5 says the bottom margin of an in-flow block-level element **always**
collapses with the top margin of its next in-flow sibling, unless that sibling
has clearance. So the gate tries every combination of the four fields that
could plausibly separate two siblings — the first's bottom edge and BFC and
line box, the second's top edge — and requires yes in all sixteen.

Their own borders and paddings are inside them. A line box between them would
belong to the parent's inline content, and a parent with inline content has no
block-level children to be siblings.

## One field carries four of the seven rules

Rules 1 through 4 — floats, new block formatting contexts, absolutely
positioned boxes, inline-blocks — are all "does not collapse with its in-flow
children", and all four fall out of `af-bfc` together with `af-flow` or
`af-block`. That no extra field is needed for any of them **is** the check:
each is written separately in the gate and none required a new condition in
the module.

A float between two blocks is a case worth its own row: it does **not**
separate them, because it is not in flow and so is not between them for this
purpose. Skipping the out-of-flow children is the walk every pair needs.

## The recursion, and where the spec is stronger than itself

§8.3.1's fourth pair says a box's own margins adjoin if it "has no in-flow
children". Its note list says the same box collapses if "all of its in-flow
children's margins (if any) collapse". The second contains the first, so
`aj-through` implements the second and recurses — and the gate checks that one
child which does not collapse through is enough to stop the parent, and that
an out-of-flow child is not asked.

The recursion terminates because a box tree is finite and acyclic: `bt-build`
built it by walking a document.

## The exception that is not a condition

> If the top and bottom margins of an element with clearance are adjoining,
> its margins collapse with the adjoining margins of following siblings but
> that resulting margin does not collapse with the bottom margin of the
> parent block.

This is a restriction on the **result**, not on the pairs — the margins do
adjoin, and the collapsed margin they form still does not reach the parent. So
it is a separate question, `aj-reaches-parent-bottom`, and folding it into
`aj-through` would answer the wrong one: the box does collapse through.

## The facts are the host's

One row of eleven per box, the same argument `nome.boxtree` makes for `disp`.
Whether a box has a top border, what its computed `min-height` is, whether it
has clearance and whether it contains a line box that counts are answers from
the cascade and from float resolution — a module that computed them would need
the cascade and the floats.

A box past the end of the arena reads as **zero in every field**, which is the
honest default: not in flow, not block-level, no edges. A box nothing has said
anything about adjoins nothing.

## What a mutation pass says

Fourteen mutations, all caught, none survived:

| mutation | checks lost of 100 |
| --- | --- |
| the next in-flow sibling starts at the box itself | 4 |
| the root's margins collapse after all | 4 |
| an out-of-flow box is eligible | 2 |
| an inline-level box is eligible | 2 |
| the child's top edge separates the pair, not the parent's | 2 |
| clearance on the *first* sibling stops the pair | 2 |
| a box past the end of the arena reads as in flow | 11 |
| a new BFC collapses with its first child | 1 |
| a zero height lets a child's bottom margin reach the parent's | 1 |
| collapsing through needs an auto height and not zero | 1 |
| collapsing through ignores its children | 1 |
| collapsing through asks the out-of-flow children too | 1 |
| the clearance exception is folded into adjoining | 1 |
| the first in-flow child is the first child | 1 |

Seven mutations cost exactly one check, and that is what this gate looks like
on purpose: each is a single clause of §8.3.1, and the corpus asks about each
clause once, in the one configuration where it decides the answer. A gate
built from a specification's clauses has thin margins everywhere and no thin
spots — the risk it carries is a *missing* clause, not an under-tested one,
which is what the seven implied rules are there to catch.

## A survivor that was a real gap

A mutation making an out-of-range box read as `1` in **every** field —
claiming a box nobody said anything about is in flow, block-level and
everything else — survived. The gate already had two checks aimed at exactly
that:

```go
check("a box nothing was said about is not", adjoin.AjEligible(f, 99), 0)
check("nor is box -1",                       adjoin.AjEligible(f, -1), 0)
```

They pass under the mutation, and not by luck: reading `1` in every field also
sets `af-root`, and §8.3.1's first exception rejects the root's margins. **One
wrong answer was masked by another.** `aj-eligible` gave the right answer for
the wrong reason, and asking it was never going to find out.

This is a different failure from the two equivalent mutants elsewhere in the
project. There the mutation changed nothing and the corpus was right to be
silent. Here the mutation changed something real and the corpus asked a
question whose answer happened not to move.

The fix is the obvious one once named: a documented default is asked for
**directly**, field by field, rather than through a predicate that reads
several fields and collapses them to one bit. Twenty-three checks, and the
mutation is caught.

## What it does not cover

- **Where the margins then go.** §8.3.1's last paragraphs say what a collapsed
  margin does to a box's top border edge when it collapses through, and that
  is a position rather than a relation. P3.5's block layout.
- **Deriving the facts.** Each of the eleven is a question for the cascade,
  for `nome.boxtree` plus computed style, or for float resolution (P3.13).
  This module reads them.
- **Zero-height line boxes.** §9.4.2 says certain ones are ignored for this
  purpose; `af-line-box` therefore means "contains a line box that counts".
  WHICH ONES COUNT IS NOW A FUNCTION — `nome.linebox`'s `zl-ignored`, over the
  five facts §9.4.2 lists (D753) — and what stays the host's is reporting those
  five, which needs the inline content in hand.
- **Same block formatting context, in general.** Every pair §8.3.1 names is a
  parent and a child or two siblings, so the same-BFC test reduces to "the
  parent does not establish one". §8.3.1's own note that adjoining margins can
  be generated by elements "not related as siblings or ancestors" is about
  collapsed margins propagating, which is block layout's problem.
- **Horizontal margins never collapse** (§8.3.1's third sentence). There is
  nothing to implement: the module has no function that takes a side.
