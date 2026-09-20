# The sixteen ways two colours can be mixed

CSS Compositing and Blending 1 §10, vendored at
`test/surface/compositing-1.html`. `kin/blend.kin`, `bb blend` — 6,912 cells
over sixteen modes, **76 of 76**, thirty mutations with one equivalent.

`nome.surface` composites — it answers what a pixel becomes when another is
drawn over it — and this answers the one thing §6's general formula leaves
open:

```
Cs = (1 - αb) × Cs + αb × B(Cb, Cs)
```

`B` is the mixing function, and every mode here is a `B`.

## The oracle is a renderer

There is no corpus. ISO 32000-1 §11.3.5 defines **the same sixteen
functions** as CSS does, which means a second implementation of this
specification is on every machine that can open a PDF. So the gate writes one
page per mode — a backdrop image, and a source image drawn over it with
`/BM` set in an ExtGState — and asks **Ghostscript** what colour came out.

One pixel a cell and no scaling: row *j* of the backdrop is one colour,
column *i* of the source is another, both drawn at exactly their own size, so
device pixel (i, j) is `B(Bj, Si)` and nothing else. The colours go in as
**image samples** rather than as `rg` operands, because a PDF real is a
decimal and 128/255 is not one. And the source is fully opaque, which is what
isolates the mixing function from the compositing around it: with both alphas
at 1, §6 collapses to `Co = B(Cb, Cs)`.

## What the tolerance is, and what it is not

| | worst difference |
|---|---|
| the twelve separable modes | **0**, except soft-light and exclusion at **1** |
| hue, saturation, colour, luminosity | **2** |

Ghostscript blends in floating point and quantises at the end; this blends in
bytes the whole way, and two roundings of the same real number can land
either side of a boundary. What the tolerance is *not* is room for a
different formula — every mode is exact or one away, and the four that are
allowed two say so by name.

## Bytes, and where bytes are not enough

`nome.surface`'s decision (D384) is that a channel is a byte, so everything
here divides by 255. Where the arithmetic is exact — multiply, screen,
darken, difference — a byte is as good as a fraction.

**Soft-light takes a square root**, which is the only irrational number in
the whole of compositing. It is computed here by bisection, because `sqrt` is
a library function that four languages round four ways at the last bit and
SPEC §7 wants one answer. The root is a **floor** — the largest integer whose
square does not exceed the argument — which is what makes it one answer
rather than a nearly.

**And the four non-separable modes work in hundredths of a level.** §10.2's
weights are exact hundredths, and the four modes chain three or four steps: a
luminosity, a difference applied to every channel, a clip against a
luminosity computed again. Rounding to a byte between those steps lost two to
three levels by the end — a red backdrop under a brown source came out 238
where the answer is 241. In hundredths it comes out 241, and because the
weights sum to a hundred, a luminosity in hundredths is exactly
`30r + 59g + 11b` with no division at all.

## Things a renderer cannot be asked

The specification's own sentences are claims about *every* colour, not about
the ones on a page: multiplying by black is black and by white is unchanged;
screening with white is white; **overlay is hard-light with its arguments
swapped**, for all 65,536 pairs; dodging with black and burning with white
change nothing; difference with white inverts; and saturating a grey backdrop
does nothing at all. Each is checked over its whole domain.

## And a clamp that was deleted

There was a `bl-clamp` on the way out and a mutation proved it could say
anything. Every one of the sixteen answers a value inside the range for every
pair of colours inside it — the separable twelve by their own arithmetic, and
the non-separable four because `ClipColor` is a clamp already and the rounding
in it only ever pulls *towards* the luminosity. A line no input can reach is
not a safety net; it is a line nothing can test. The guarantee lives at the
door instead, where `nome.surface` clamps what it is handed — and *that* is
tested, by blending a source of 4000 and getting the same pixel as 255.

## The one that is equivalent

`SetSat` subtracts the minimum channel before scaling. Dropping the
subtraction shifts all three channels by the same amount — and `SetLum`, which
always follows it, removes any constant offset, because luminosity is affine
with weights that sum to one. The two spellings are the same function
wherever this file uses them.

(D393.)
