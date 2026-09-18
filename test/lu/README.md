# The layout unit

SPEC §7 is the whole of this module's argument. Identical input gives
byte-identical output, and what that costs is that layout arithmetic is
**fixed point**: geometry is carried in 1/64 of a CSS pixel as a 32-bit
integer, as Chromium's `LayoutUnit` does, because four languages agree
exactly on integer arithmetic and do not agree on floating point — libm
differs, FMA contraction differs, and the rounding of transcendentals is not
specified anywhere the four agree.

`bb lu` exits non-zero on any failure. 46 checks.

There is no corpus file and no spec table to extract, because 1/64 of a pixel
in an `i32` is **nome's decision and not CSS's**. What a gate can check is
that the decision is kept, so every check is an identity or a boundary: the
middle of the range is where integer arithmetic is uninteresting.

## The unit had no home

`nome.cssvalues` has read lengths at 1/64 since P2.11 and held the scale, the
limit and the rounding rule as its own. That was right while the only thing
that needed them was the value parser, and wrong the moment layout was about
to add two lengths together — a layout module that required the CSS value
parser to do it would have the dependency backwards.

So the unit lives in `nome.lu` and `nome.cssvalues` refers it, which also
means there is **one** definition of 64 and one of the limit rather than two
that could drift apart. `round-div` moved too: half away from zero is the
engine's one rounding rule and belongs with the unit it rounds to.
`nome.media` refers it from there as well.

## One rounding rule, and why this one

Half away from zero. That is the rule `nome.cssvalues` has used since P2.11 —
`12.5%` of 255 is 31.875 and must come out 32 in every language — and
geometry gets the same one, so a length rounded while it was a *value* and a
length rounded while it was a *position* agree.

It is also the rule that keeps rounding symmetric about zero, which a
coordinate system wants. Chromium rounds half toward positive infinity and so
answers −2 for −2.5 and 3 for 2.5; a mirrored layout under that rule is not a
mirror.

`lu-floor` goes **down** and not toward zero, for the same kind of reason: a
floor that flipped direction at the origin would put the point at −0.5 and
the point at +0.5 in the same pixel.

## What the first run found

`lu-add` was `lu-clamp` of the sum, under a comment saying both operands are
in range so the sum is at most twice the limit and cannot overflow before the
clamp sees it.

**Twice the limit is 2,400,000,000 and an `i32` stops at 2,147,483,647.** So
`limit + limit` wrapped to a negative number and the clamp answered the wrong
end: the check wanted the limit and got minus the limit. The comment claimed
a property the arithmetic did not have, and the boundary row said so on the
first run — which is what a gate of nothing but identities and boundaries is
for.

It checks before it adds now, and the tests themselves cannot overflow:
`limit - b` is asked only where `b` is positive, so it lies between zero and
the limit, and `-limit - b` only where `b` is negative. Operands of opposite
sign cannot overflow at all, because the sum is no further from zero than the
further of the two.

`lu-mul` had the check from the start, for the same reason stated the other
way round: an `i32` that has already overflowed says nothing about which way
it went, so `limit * 3` wraps negative and clamping that answers the opposite
end.

## What the module list found

`nome.cssvalues` gaining a dependency on `nome.lu` broke six gates at once,
and none of them for a behavioural reason: a gate copies the generated
modules it needs into a temporary tree, so every gate that copies
`cssvalues` now has to copy `lu` as well. `bb lengths` said `package nome/lu
is not in std`, which is a build error and not a wrong answer.

That is the cost of the move, paid once and visible. It is also the reason
the move is worth making now rather than when layout arrives: the same edit
against a larger dependency graph is the same edit against more gates.

Five mutations, each killed by named checks: clamping after the fact loses
two, rounding half toward positive infinity loses two, a floor that
truncates toward zero loses two, multiplication that does not check first
loses four, and a fraction added instead of scaled loses one.

## The limit

1,200,000,000 units, which is 18.75 million CSS pixels — past any page anyone
will set. It is `nome.cssvalues`' old `px-limit` unchanged, so no length that
parsed before parses differently now.

SPEC §7 states what it means: a result that would be infinite **saturates**
here, and one that would be NaN makes the **declaration invalid**. Both are
observable and neither is silent. `test/css-lengths/exclusions.txt` names the
conformance rows this costs.

## What it does not cover

- **Anything above the unit.** A point, a size, a rectangle and their logical
  counterparts are P3.4's, and they are what `nome.wm`'s mapping will be
  used through.
- **Device pixels.** `lu-px` answers the whole CSS pixel a length is nearest,
  which is not the same question as which device pixel it lands on at a
  scale factor other than one. That belongs with the PDF's coordinate space.
