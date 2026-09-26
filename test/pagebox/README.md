# Page-margin boxes

How three boxes share one edge of a page. P3.15a.

`bb pagebox` exits non-zero on any failure. **css-page-3 is vendored**, so the
rules can be quoted.

| file | sha256 |
| --- | --- |
| `css-page-3.html` | `6051274a159df3f315c0e6474faf5c7b595b9e0f8c23e1402dc956b765812f57` |

## Sixteen boxes, one algorithm, eight runs of it

A page has sixteen margin boxes. Four are corners, sized by the two margins
that meet there. The other twelve are **groups of three along an edge**, and
§5.3.2.5 says the three down the left edge are sized by the same rules as the
three along the top with "width" read as "height" and "center" as "middle". So
there is one algorithm here and the caller runs it per edge.

## The priorities are stated, and they are in order

> The high-level goals are (in order of priority) to center the middle box (B)
> if it is generated, to minimize overflow and overlap, and to distribute
> space proportionally to the amount of content.

Centring comes first, and that is why the middle box is resolved against an
**imaginary box twice the larger of its two neighbours**. It is the only way
to keep B centred while A and C take what they need: whatever the sides take,
B sees it as symmetric.

## Three cases, one piece of arithmetic

When both side boxes are `auto`, the space goes:

* in proportion to the **max-content** widths, if those fit;
* otherwise in proportion to how much each box *wants to grow* — its
  max-content less its min-content — if the min-contents fit;
* otherwise in proportion to the **min-content** widths, which is the case
  where everything overflows and the only question is how the overflow is
  shared.

The same three lines of arithmetic with three different factors. And *"both
flex factors are assumed to be 1 if their sum is equal to zero"*, which is two
boxes with no content at all: the corpus has that case because a mutation
pointed out that nothing else reached it.

## What the corpus got wrong

Two of its answers were wrong when they were written, and the second
implementation in the harness caught both:

* the min-content case distributes by the **difference** between max and min
  content, not by the max — 320 and 680, not 275 and 725;
* a middle box between two auto sides takes 428 of 1000 and not 600. Working
  it out needs the imaginary box, and guessing does not.

## `min-width` and `max-width` are a ladder, not a clamp

§5.3.2.3 is three sentences:

> The tentative used widths are calculated (without `min-width` and
> `max-width`) …
>
> If the tentative used width of any of the three boxes is greater than
> `max-width`, **the rules above are applied again**, but this time using the
> computed value of `max-width` as the computed value for `width`.
>
> If the resulting width of any of the three boxes is smaller than
> `min-width`, the rules above are applied again, but this time using the
> value of `min-width` as the computed value for `width`.

Trimming the answer would be a different algorithm. The three boxes share one
edge, so a box held back by its ceiling leaves space the other two are
entitled to — and they only get it if the whole distribution runs again with
that box's width **fixed**. Clamping leaves the space nowhere.

And the second pass feeds the third: "the rules above" in the third sentence
includes the second, so a box pinned to its `max-width` stays pinned while the
`min-width` pass runs. The corpus has the case that says so — A pinned at 200,
C floored at 900 — where a `min-width` pass run against the original boxes
would leave A `auto` and give it 100 instead.

**Pinning can overflow the edge, and that is not a bug.** A box floored by its
`min-width` is a box with a used width, and §5.3.2.4 puts A at the start and C
at the end whatever they measure.

## Four mutations that cannot be caught, and why

Fourteen mutations, four surviving, all of them equivalent:

* **`>` instead of `>=` at either bound.** Re-running the distribution with a
  box pinned to the width it already had is a **fixed point** — when one of
  two boxes is fixed the other takes exactly what is left, and what is left is
  exactly what it had. So a box pinned at its bound comes out where it already
  was, and the boundary is unobservable.
* **The `auto` test on `min-width`.** "No bound" and "`auto`" are the same
  number, `-1`, so pinning a box to "no bound" pins it to `auto`, which is the
  width it already had.
* **The generated test.** An ungenerated box's width never reaches the output,
  so pinning it changes nothing that can be read.

(D377.)

## The fixed dimension, and why the corners need nothing else

§5.3.3 gives the other dimension — a top box's height, a left box's width —
and it is not distributed at all. It is solved from an equality, the way
CSS 2.1 §10.6.4 solves a block's height:

> `margin-top + border-top-width + padding-top + height + padding-bottom +
> border-bottom-width + margin-bottom = top page margin`

**And a corner box is nothing but this, twice.** §5.3.1 says its containing
block is "the rectangle defined by the intersection of the two page margins
meeting at that corner", so a corner has two fixed dimensions and no variable
one: run the equality against the top margin for its height and against the
left margin for its width, and there is nothing left to share.

The ladder has five rungs and **they are in order**, which is the whole
difficulty:

1. an auto margin is **zeroed** if the box already overflows — "for the
   following rules, treated as zero", so it stops being auto;
2. *then* the over-constrained case is decided — which is why a margin that
   was auto and got zeroed in rung 1 can make a box over-constrained and be
   turned back into an auto;
3. exactly one auto follows from the equality;
4. an auto size sets any other auto to zero and takes the rest;
5. two auto margins are equal, which centres the box.

**Rungs 4 and 5 are alternatives and the test that tells them apart is
whether the size is auto — which rung 4 then stops it being.** Written as two
separate tests they both fire: the first sets the very thing the second asks
about, and a box with an auto size and one auto margin comes out centred
instead. The corpus caught that on its first run.

The margin that gives way when a box is over-constrained is the only
difference between the four edges: `margin-top` for the top boxes,
`margin-bottom` for the bottom, `margin-left` for the left, `margin-right` for
the right. The specification states it twice rather than deriving it, and so
does this.

**One mutation survives and it is equivalent**: testing the overflow with
`>=` instead of `>`. When the box exactly fills its margin the equality is
already satisfied, so zeroing an auto margin gives the number the equality
would have given it anyway.

## Two rules about other languages, learned the hard way

The Rust arm will not lend the same arena twice in one call, so
`pb-outer(boxes, i, pb-min-content(boxes, i))` is an error there and fine
everywhere else; every read is bound to a local first. And C# refuses a local
that a sibling scope already named, so the three distribution branches cannot
all call their variable `space`. Neither is a fact about page margins.
`kin/scripts/rustc-arm` exists so the first of those is found in thirty
seconds rather than in the four-arm gate.

## Named pages (`named.txt`, `bb namedpage`)

`named.txt` is the other half of §8.1, and it shares this directory because it
shares the vendored specification. A case is a BOX TREE in document order and
what §8.1 makes of it -- the used, start and end page value of every box, and
whether a page break is forced between two boxes that meet at a class A break
point:

```
case the specification's own example
box -1 1 auto
box 0 1 narrow
box 1 1 rotated
box 1 1 rotated
box 1 1 auto
used - narrow rotated rotated narrow
start rotated rotated rotated rotated narrow
end narrow narrow rotated rotated narrow
break 3 4 yes
```

`-` is the empty string, which is what the root's `auto` resolves to; `applies?`
-- the second field of a `box` -- is whether the property applies to that box,
which §8.1 defines as *boxes that create class A break points* and is the
caller's question rather than this module's.

**THE TREE IS GIVEN AND NOT BUILT FROM A DOCUMENT**, for the reason
`test/breakprop` gives: the property's answer is a fact about the tree and about
one cell per box, so a case that built a document would be testing the box tree
builder instead.
