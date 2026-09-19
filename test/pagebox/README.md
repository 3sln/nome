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

## Two rules about other languages, learned the hard way

The Rust arm will not lend the same arena twice in one call, so
`pb-outer(boxes, i, pb-min-content(boxes, i))` is an error there and fine
everywhere else; every read is bound to a local first. And C# refuses a local
that a sibling scope already named, so the three distribution branches cannot
all call their variable `space`. Neither is a fact about page margins.
`kin/scripts/rustc-arm` exists so the first of those is found in thirty
seconds rather than in the four-arm gate.
