# Coverage into a pixel buffer

CSS Compositing and Blending 1 §5.1, vendored at `compositing-1.html`.
`bb surface` — 13 composites, 43 of 43, twenty-four mutations and none
surviving.

`nome.raster` answers how much of each pixel a path covers and stops there.
This is the layer that turns that number into an image: a buffer, a colour
model, and one compositing rule.

## The rule is not a written decision — it is a specification

> co = Cs x αs + Cb x αb x (1 - αs)
>
> αo = αs + αb x (1 - αs)
>
> … Often, it can be more efficient to store a pre-multiplied value … Thus the
> formula for simple alpha compositing using pre-multiplied values becomes
> **co = cs + cb x (1 - αs)**

§5.1.1's own four worked examples are the first four rows of the corpus.

## What *is* a written decision

* **The buffer is premultiplied**, eight bits a channel, because source-over
  in that form is one multiply and one add per channel with **no division** —
  and the division the other form needs (`Co = co / αo`) has no answer at all
  when `αo` is zero. A fully transparent pixel has no colour, and a
  representation that insists on one has to invent it.
* **Eight bits because the comparison is eight bits.** P5.2 exists so the WPT
  and Chromium harnesses have something to compare, and what they compare is a
  PNG.
* **One rounding rule**, `nome.lu`'s, half away from zero. `a × b / 255`
  appears four times per pixel, and four roundings that disagreed would be
  four places for a channel to drift. §5.1 works in fractions of one and says
  nothing about how to hold them, so the rule is pinned by its own table in
  the corpus — the rows that matter are the ones where `a × b` is not a
  multiple of 255, because every other row agrees with truncation and says
  nothing.
* **A premultiplied channel never exceeds its alpha**, and that is preserved
  *exactly* rather than approximately: `round(255 × αs / 255)` is `αs`, so the
  composite of two valid pixels is valid without a clamp. `su-set` clamps
  because a caller can write anything; `su-over` does not, because it cannot
  produce anything invalid.

## Three things the corpus cannot say

The corpus has one composite per row, so the laws are checked over a sweep
instead: a **transparent source changes nothing exactly** (not nearly), an
**opaque source replaces the backdrop exactly**, and **source-over is
associative** to within the rounding of the intermediate pixel.

## A wrong stride that the reader shares is invisible

The mutation that survived longest addressed a row by the buffer's **height**
instead of its width. Writing a pixel and reading it back cannot see that: the
value comes back from wherever it went. Nor can a square buffer, where the two
are the same number. What it cannot hide is **two coordinates landing on one
cell** — so every pixel of a 16×2 buffer is given its own number and they are
all asked for afterwards.

The same shape of blindness cost two more: a row that ignored where it was
told to start looks right when it always starts at zero, and coverage used
*as* the source alpha looks right when the source is opaque, because
`su-mul x 255` is `x`. Both are now drawn off the left edge and in a
half-transparent colour.

## And the whole stack in one line

A glyph is rasterised and then blitted, and the total alpha in the buffer has
to equal the total coverage times the colour's alpha. That is what says the
row the rasteriser produced is the row the blitter consumed — and black text
leaves every colour channel at zero, however much of a pixel it covers.

(D384.)


---

# And the other twelve operators

CSS Compositing and Blending 1 §9.1. `bb surface` — 1,280 cells against
cairo, **76 of 76**, eighteen further mutations and none surviving.

Source-over is one of thirteen. Each of the others is the *same equation*
with two fractions filled in:

```
co = αs × Fa × Cs + αb × Fb × Cb
αo = αs × Fa + αb × Fb
```

So the operators are **a table and not thirteen functions**. Every line of
§9.1 that looks like arithmetic (`co = αs × Cs × αb`) is that equation with
`Fa` and `Fb` substituted, and writing each one out separately would be
writing the equation thirteen times for thirteen chances to get it wrong.

And because the buffer is premultiplied, the backdrop's half gets *simpler*:
`αb × Fb × Cb` is `Fb × cb`, because `cb` **is** `αb × Cb`.

## ImageMagick was tried first and is not an oracle here

Its `Over`, `DstOver`, `Atop` and `DstOut` come back un-premultiplied; its
`Src`, `In`, `DstAtop` and `Xor` come back **premultiplied** — the same
command answering in two conventions depending on the operator. A second
implementation that disagrees with itself cannot settle anything.

**Inkscape can.** Five of the twelve are SVG's `feComposite` operators
(`over`, `in`, `out`, `atop`, `xor`), and Inkscape composites through cairo,
which is the reference implementation of the Porter-Duff algebra. One SVG
per operator, sixty-four cells apiece, each cell a filtered 1×1 rect with two
`feFlood`s — and the comparison is **premultiplied**, because a renderer
writes a PNG and dividing a small contribution by a small alpha turns a
rounding into twenty levels. At an output alpha of 4, one step of the
premultiplied value is sixty-four steps of the colour. Both sides go back
into contributions, which is what the arithmetic actually produced. Worst
difference: **one level**.

## The eight nobody will render

`feComposite`'s `arithmetic` cannot express the rest — its constants
multiply whole channels and Porter-Duff's fractions are the *alphas*. So the
other operators are reached by what they **are**, and none of these checks is
the table restated:

* **Every `destination-X` is `source-X` with the two pixels swapped.** That
  is the definition of the pair, and it ties four unrendered operators to
  four rendered ones.
* **Clear leaves nothing**, whatever it was handed.
* **Copy does not look at the backdrop** — §9.1.2's *only the source will be
  present* means the answer does not change when the backdrop does.
* **Destination leaves it alone.**
* **XOR is source-out plus destination-out**, source-atop is source-in plus
  destination-out, destination-atop is destination-in plus source-out, and
  lighter is copy plus destination. The fractions add because the operators
  are *regions* and the regions do not overlap.
* And **source-over is `su-over`**, which §5.1's corpus already checked
  against the specification's own worked examples — so the anchor of the
  whole table is the one operator that was verified first.

## The blend happens first

§6 orders the two steps — apply the blend in place, then composite — and with
the `normal` mode the first step is the identity. A table of operators tested
with `normal` cannot see whether the blend happened at all, and one mutation
proved it: dropping the blend entirely changed nothing. `su-composite` with
source-over is now required to equal `su-blend` for every one of the sixteen
modes.

(D395.)


---

# And §8's transparency groups

CSS Compositing and Blending 1 §8. `bb surface` — group invariance over
12,288 pictures, 160 group cells against cairo, **85 of 85**, fifteen
further mutations and none surviving.

> A compositing group is rendered by first compositing the elements of the
> group onto the initial backdrop. The result of this is a single element
> containing color and alpha information. This element is then composited
> onto the group backdrop.

**So a group is a surface, and there is nothing else to it.** The elements
composite into a buffer of their own and the buffer composites onto another
one — which is all `su-group` is: one surface onto another at an offset, with
the group's own alpha, blend mode and operator.

§8.2 says an isolated group's initial backdrop is *black and fully
transparent*, and `su-new` already makes exactly that. There is no second
constructor and no `isolate` flag, because **isolation is not an attribute of
the compositing step** — it is a statement about which buffer the elements
were painted into, and a fresh surface is the isolated one.

## The alpha is the group's, not the elements'

`opacity: 0.5` on a box does not halve each glyph and composite them; it
composites them and halves the result, and **the two differ wherever the
elements overlap**. That is the whole content of *a single element*, and it
is checked both ways: onto a transparent page the group at an alpha is its
own picture scaled exactly, and pushing the same alpha into each element
gives a different picture — which the gate requires to happen, because a law
that holds vacuously proves nothing.

The mode and the operator are the group's too: a group holding one element is
that element composited with the group's attributes, over all thirteen
operators and all sixteen modes.

## Group invariance is the law worth having

> Adding or removing grouping with default attributes shall not show visual
> differences. so: A + B + C = A + (B + C) = (A + B) + C.

Every backdrop against every ordered triple of the eight sources, each
picture painted four ways — flat, with the tail grouped, with the head
grouped, and with all three grouped: **12,288 comparisons**. Worst
difference **two levels**, and that is not free rounding. A group hands its
pixel on as a *colour*, so it un-premultiplies and the composite multiplies
back, and at a small alpha that round trip costs a level in each direction.
The number is measured and printed rather than assumed.

## And cairo agrees about the alpha

SVG's `<g opacity>` **is** §8's group with default attributes and an alpha,
so Inkscape can be asked the same question: forty columns of one pixel, the
backdrop painted first and two elements inside the group, five alphas.
Premultiplied comparison again, worst difference two levels.

## The square that hid two mutations

The placement test started as a 3×3 group at (2,1), and two mutations lived
through it: reading the group's **height** for its width, and addressing its
pixels by **(y,x)**. Both are invisible when the two numbers are the same
number — §5.1's own stride mutation, one layer down, taught exactly this.

Making it 3×2 was not enough either. The far column then landed *off* the
page, so a loop that never reached that column was still invisible. It takes
**both**: a non-square group placed once well inside the page and once
hanging off two edges at the same time.

## What is not here

A **non-isolated** group, whose initial backdrop is the page itself, needs
the page's contribution removed from the result before the group is
composited back — otherwise the backdrop is counted twice. §8 says only that
*steps shall be taken*; ISO 32000-1 §11.4.6 gives the arithmetic. It waits
on a caller that has a backdrop to remove, which is the display list.

(D396.)
