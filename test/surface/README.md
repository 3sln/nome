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
