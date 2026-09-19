# Settling

Convergence, oscillation, and the tie-break between them. P3.18a.

`bb settle` exits non-zero on any failure.

## There is no specification to quote

SPEC §2.2 requires projection to iterate to a fixpoint and requires three
things of the loop: a **specified iteration order**, a **cap that errors**,
and a **documented tie-break**. The spike P1.2 built the first two and said
plainly that it could not test the third:

> THE THIRD, an oscillation tie-break, HAS NOTHING TO TEST HERE, and that is a
> finding rather than an omission. This model cannot oscillate: the extra is
> monotone in the page number and the page number is monotone in the extra, so
> the loop can only grow and must stop.

A general projection **can** oscillate. A running header that grows *removes*
a line rather than adding one, so a round can undo what the round before it
did, and two states can alternate for ever.

## A cycle is an answer, not an error

A cap alone answers an oscillation with a named error. That is right for a
runaway document and wrong for one that is merely **ambiguous** — it has two
consistent answers and no reason to prefer either. So:

* a loop still moving when the rounds run out **breaches**, which is what the
  limit is for;
* a loop that is going round **does not**. It has an answer; the tie-break
  says which.

## The rule, and the property it was chosen for

When a round repeats a state seen before, the winner is the **smallest state
in the cycle** under a lexicographic order over the state's cells.

Any rule would do for typography. Only a rule that is a **function of the
input** will do for determinism (SPEC §7) — and "keep whatever the loop was
holding when it noticed" is not one, because it depends on where the loop
started. So the gate does not check that the answer is right in some external
sense, there being no such sense. It checks the property:

**the answer does not depend on where the cycle was noticed** — every cycle is
entered at each of its members, and all entries must produce the same winning
state.

## The earliest repeat, not the latest

A state that recurs after three rounds and again after six is the same cycle
seen twice. Taking the later match would tie-break over half of it and give a
different answer for the same document, which is the thing the rule exists to
prevent.

## Settling is a cycle of length one

It is checked first, because a state that repeats the one before it is the
ordinary end of a fixpoint and not an ambiguity to be broken.

## Ten mutations, and the two that are equivalent on purpose

Eight turn the gate red. Two do not, and both for the same reason, which is
worth knowing rather than working around: **the round that closes a cycle
holds a state that is already in the cycle**. So seeding the search with it,
or letting the search run one round past the end, changes nothing — the
minimum is over the same set either way.

That is a property of the representation, not an accident: a history's last
state is the repeat, so the cycle is `[from, n-1)` and `[from, n]` describes
the same states. An off-by-one at that end cannot produce a wrong answer.

Two others needed the gate to grow rather than the code to change: nothing
asserted `se-repeat-of`'s own contract (the **earliest** repeat, which matters
when a cycle is seen twice and the winning state is the same either way), and
nothing checked the round **below** the cap, so a cap that fired one round
early looked correct.
