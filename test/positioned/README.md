# Absolutely positioned boxes

CSS 2.1 §10.3.7 and §10.6.4, vendored at `../sizing/css2-visudet.html`.
`bb positioned` — 24 inline boxes, 14 block boxes, 159 of 159, twenty-six
mutations and none surviving.

`nome.blocklayout` lays out the boxes that are in flow. This resolves the ones
that are not, against a containing block they were **handed** rather than one
they sit in.

## One constraint, nine terms, four of them `auto`

```
left + margin-left + border-left + padding-left + width
     + padding-right + border-right + margin-right + right
  = width of containing block
```

So the ladder is six rules deep and the specification numbers them. **The six
are not a cascade of fallbacks** — they are a partition on which of `left`,
`width` and `right` is missing, and exactly one applies. The gate checks the
constraint itself on every answer, which is the one claim independent of all
six rungs.

## The two axes are not the same ladder

Three differences, and each is a sentence:

* The inline axis **shrinks to fit** where the block axis takes the content
  height. §10.3.7 spells the shrink-to-fit out; §10.6.4 says "the height is
  based on the content per 10.6.7" and stops.
* An over-constrained inline box ignores `right` — or `left` when the
  containing block is right-to-left. An over-constrained block box **always**
  ignores `bottom`. There is no vertical writing direction in CSS 2.1 for it
  to depend on.
* Two auto inline margins that would come out **negative** are not split: the
  start one goes to zero and the end one takes the whole deficit (the other
  way round in a right-to-left containing block). Two auto block margins are
  split whatever their sign — §10.6.4 has no such clause, and adding one
  would be adding a rule.

And the direction decides twice more on the inline axis: which offset gets the
static position when both are missing, and which rule "all three are `auto`"
hands over to — rule three going one way and rule **one** going the other, so
the two directions land mirrored rather than shifted.

## The available width is not the containing block

> Calculate the **available width**: this is found by solving for 'width'
> after setting 'left' (in case 1) or 'right' (in case 3) to 0.

So the margins, the frame *and the other offset* are already out of it. The
only corpus cases that can say so are the ones where the shrink-to-fit lands
**between** the two content widths rather than on the maximum: with a
four-hundred-unit answer and a thousand-unit maximum, an available width that
forgot the other offset gives five hundred and pushes the box a hundred units
out. Every earlier case clamped to the maximum and agreed either way.

## `auto` is not minus one

`left` and `top` are offsets and an offset may be negative — `left: -10px` is
an ordinary declaration — so the sentinel is `nome.lu`'s `lu-none`, which is
outside the engine's range in a way `-1` is not. The corpus has a `left: -1`
case for exactly that reason, and the gate checks the sentinel is beyond any
length a box could reach.

## Why it is here and not in P3.16

`position: fixed` in paged media is two facts and only the second is about
pages: the containing block is the page area, and the box is drawn on every
page. Neither is in this file. What is here is the arithmetic, which
`position: absolute` needs in exactly the same shape — and writing it twice
would be two places for §10.3.7's six rules to be counted wrongly. (D381.)
