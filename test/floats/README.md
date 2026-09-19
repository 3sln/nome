# Floats

Where a float goes, and what room it leaves. P3.13.

`bb floats` exits non-zero on any failure. **CSS 2.1 §9.5 is vendored**, so
the corpus and this file can cite it by sentence.

| file | sha256 |
| --- | --- |
| `css2-visuren.html` | `3f334c530cf450f6964062e5badccc3e9f4fed9589917a0e62c6be10dabc72a4` |

## Nine rules, and two of them are the algorithm

> A floating box must be placed as high as possible.

> A left-floating box must be put as far to the left as possible… A higher
> position is preferred over one that is further to the left.

Those two are an **ordering on candidate positions**; the other seven say
which candidates are legal at all. So the module implements the ordering and
the gate checks the seven — the same division `bb adjoin` makes for §8.3.1,
where a consequence checked against an independent implementation of itself is
a tautology and one checked against the definition is a test.

## Try every shelf

A float can only begin at the flow position it arrived at or at the **bottom
edge of a float already placed**. Between two such edges nothing about the
available width changes, so no other offset can be the highest legal one.
Walk them in order and take the first where the box fits. That is the whole
placement algorithm.

Two cases in the corpus were **wrong when they were written** and the rule
assertions caught both:

* a float needing the whole width clears *both* floats above it, so it goes
  below the lower of their two bottoms — not below the first one;
* two end-side floats fit beside each other when the band is exactly wide
  enough, so the second stays on the top shelf. "As high as possible" is a
  rule about **room**, not about how crowded the shelf looks.

## A float wider than its container overflows

Rule 7 read backwards: a float already as far to its own side as it can go
may stick out at the far edge. Without that rule a float wider than its
container walks down the page for ever, looking for room that no shelf can
supply.

## Everything here is logical

`inline-start` is not `left`. In a right-to-left block a `float: left` is a
float to the inline **end**, and `nome.geom` is where the two are reconciled
(D258). The rules above say start and end where the specification says left
and right, and mean the same thing in a writing mode the specification did not
have.

## Ten mutations, and five that said the gate was thin

All ten turn the gate red now. Five did not at first, and none of the five was
a defect:

* two of them only show in `fl-band-start` and `fl-band-width`, and **nothing
  asked the band a question directly** — placement exercised it, but only at
  the offsets a float happened to land on. The gate now computes the band
  every twenty units down the container from the floats' own edges and
  compares;
* one only shows in `fl-clear`, which **nothing asked at all**. It is checked
  on all three sides now;
* two needed a case that could tell right from wrong — a float that fits on a
  nearer shelf than the furthest one, and a float that arrives below a shelf
  it would otherwise have fitted on.

The last one to fall was the zero-height float. A float ending exactly where a
line begins is already excluded by a different rule, so the rule about **no
height** only matters for one that sits *strictly inside* the band being asked
about. Every zero-height float in the corpus was at offset 0, where the first
rule got there first. One at offset 50 closed it.

72 assertions became 510.

## What the four arms disagreed about

Nothing, in the end — but getting there cost a C# warning. `fl-clear` skipped
zero-height floats with a `(set i i)`, which C# rejects as **CS1717,
assignment made to the same variable**, and the identity gate showed it as one
arm answering with a compiler message instead of a number. The skip is now an
inverted condition, which is what it should have been.
