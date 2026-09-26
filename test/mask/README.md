# What a CSS mask is worth at a point

`bb mask`. The specifications are vendored at `test/clip/css-masking-1.html`
(§7, positioned masks) and `test/clip/filter-effects-1.html` (§9.6,
`feColorMatrix`), which is why this directory holds no file of its own: the
gate reads sentences out of those two and arithmetic out of `nome.mask`.

## There is no printed oracle for a mask

Every other gate in this area has one. A clip path is `W n` in the content
stream; a transform is a `cm`; a gradient is an axial shading with its own
`/Coords`. A **mask makes Chrome rasterise**, and the bitmap it writes is the
masked *result* — so a page tells you what the answer looked like and nothing
about which mask value produced it. Two different luminance formulas give two
bitmaps that differ by a few counts per pixel, which is also what a JPEG
round trip does.

So the gate is laws plus transcription, the way `bb roles` is. What it can be
sure of:

* **the arithmetic** — four Porter-Duff operators over one channel, one
  luminance, and the identities that make them those operators rather than
  four formulas (`exclude` is the two `source out`s added; `add` never loses a
  layer; `intersect` never keeps more than both);
* **the transcription** — three keyword sets and three used-value mappings,
  asserted against the vendored text sentence by sentence, because a
  transcription nothing checks is a transcription that drifts.

## The same keyword list is three lists

`<geometry-box>` is seven keywords. `mask-clip` takes those seven **and
`no-clip`**; `mask-origin` takes the seven; `transform-box` (css-transforms-1
§6) takes **five** of them — no `padding-box`, no `margin-box`. The
specification says as much in a note: *"the mask-origin property is similar to
the background-origin property, but it has a different set of values, and a
different initial value"*.

And the used-value mappings differ, which is the part a reader skims:

| keyword | `mask-clip` | `mask-origin` | `transform-box` |
| --- | --- | --- | --- |
| `fill-box` | content box | **border box** | content box |
| `stroke-box` | border box | border box | border box |
| `view-box` | border box | border box | border box |

So `fill-box` means the **content** box for `mask-clip` and the **border** box
for `mask-origin`, on one element, in one declaration. The gate asserts the
two functions disagree there, and that `mask-clip` and `transform-box` agree
everywhere their keyword sets overlap.

## And a CSS luminance mask is not a PDF one

ISO 32000-1 §11.5.3 converts a colour to luminosity with `0.30 0.59 0.11`;
css-masking-1 sends you to `feColorMatrix`, whose `luminanceToAlpha` row is
`0.2126 0.7152 0.0722`. Different numbers for the same pixel — so a CSS
luminance mask cannot be handed to a viewer as `/S /Luminosity`. It is
computed here and emitted as an **alpha** mask, which is D397's note and is
why `nome.surface`'s `su-luminosity` and `nome.mask`'s `ma-luminance-of` are
two functions that must not be merged. The gate asserts they disagree.

The luminance is **not** linearised on the way, which that note had wrong.
§7.10.1 conditions it: *"If the computed value of `color-interpolation` on the
mask element is `linearRGB`, convert…"* — a property of an SVG `mask` element
whose initial value is `sRGB`. A CSS mask layer image has no mask element at
all, so the channels are read as they are held.
