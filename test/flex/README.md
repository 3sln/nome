# Flexible lengths

How one flex line's items share the main axis. P4.1a.

`bb flexline` exits non-zero on any failure. **css-flexbox-1 is vendored**.

| file | sha256 |
| --- | --- |
| `css-flexbox-1.html` | `b0e3b097bc6db0688d4712968c290cda280f8f750eb998bc358c28df490ff3f5` |

Everything else in flexbox — the lines, the cross axis, the alignment — is
arrangement. §9.7 is the arithmetic.

## It is a freeze loop, not a division

The obvious implementation divides the free space by the flex factors and
stops. That is wrong the moment an item has a `min-width`: its proportional
share may be below its minimum, and clamping it there leaves the other items
short.

So the algorithm distributes, **clamps**, and freezes the items whose clamping
went the same way as the **total** violation — then goes round again with what
is left. The specification notes that this freezes at least one item per pass,
which is why it terminates rather than why it is correct.

## Shrinking is weighted by the base size

Growing shares the free space by the flex factor. Shrinking multiplies the
factor by the item's **inner flex base size** first — the *scaled flex shrink
factor* — and that asymmetry is not decoration:

> …note this may result in a negative inner main size; it will be corrected in
> the next step.

Taking the same proportion of each item's *factor* would take the same number
of pixels from a 100px item and a 600px one, and the small one would vanish
first. Scaling by the base size takes the same **fraction** from each instead.

## A factor under one shares less than all of it

> If the sum of the unfrozen flex items' flex factors is less than one,
> multiply the initial free space by this sum.

That is what stops a single `flex-grow: 0.5` item from taking all the space
rather than half of it — the item grows by half the free space and the rest
stays free.

**The factors are in thousandths here.** `flex-grow: 1` is 1000 and
`flex-grow: 0.5` is 500, because a flex factor is a CSS `<number>` — a real
one — and this engine has no floats (SPEC §7: four languages agree on integer
arithmetic and do not agree on floating point). The one place the
specification compares a factor against a constant is a comparison against
1000 here, and reads the same.

## An inflexible item is frozen at its hypothetical size

Not at its base size. An item whose base size is already past its hypothetical
size *in the direction the line is going* has nothing to contribute, so it is
frozen where it wanted to be rather than where it started. That is §9.7's step
3, and it is three lines that look like a special case and are not.

## Ten mutations, and one of them hangs

Nine turn the gate red. The tenth stops the loop freezing anything when the
total violation is zero — and the gate does not go red, it **does not
finish**. That is the specification's own note read backwards:

> Note: This freezes at least one item, ensuring that the loop makes progress
> and eventually terminates.

A mutation that removes the guarantee removes the termination. The harness
reports it as a timeout, which is a true answer to a different question, so it
is recorded here as what it is rather than counted as a catch.

Two others needed cases the corpus did not have. Both are about the difference
between an item's **base size** and its **hypothetical size**, which are equal
for every ordinary item and differ the moment a `max-width` clamps one:

* freezing an inflexible item at its base rather than its hypothetical size is
  invisible until an inflexible item has been clamped;
* and a line with **exactly** no free space shrinks rather than grows — `if
  the sum is less than the inner main size` is not `less than or equal` — which
  only shows when the two directions freeze different items in step 3.

## What the gate checks

The corpus records the size each item ends with, worked out by hand. A second
implementation re-runs §9.7 from its own reading. And four invariants hold
whatever the line is: every item ends within its own min and max and never
below zero; flexing has a **direction** (nothing shrinks on a growing line);
an item with a zero factor does not move; and the loop freezes **every** item,
which is what says it terminated rather than gave up.
