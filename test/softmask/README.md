# A mask made of a group

ISO 32000-1 §11.5 (deriving a soft mask from a transparency group) and
§11.6.5 (the soft-mask dictionary that asks for one), extracted at
`test/pdf/iso32000-extract.txt`. `bb softmask` — 1,440 masked cells against
Ghostscript, **35 of 35**, seventeen mutations with one equivalent.

> The shape and opacity values used in compositing an object may include
> components called the mask shape (fm) and mask opacity (qm), which may be
> supplied in a PDF file from a source **independent of the object**.

And a mask *"may be defined by creating a transparency group and painting
objects into it"* — so §8's group is what a mask is **made of**, and the two
derivations are two readings of the same surface. That is why this lands in
`nome.surface` beside `su-group` rather than in a module of its own:
`su-mask-at` is a *reading* of a pixel, and `su-through` is `su-group` with
one more multiply.

## The sentence about what lies outside needs no code

§11.5.2 ends with *"outside the bounding box of the transparency group, the
mask value shall be the result of applying the transfer function to the
input value 0.0"*, and §11.5.3 with *"outside the transparency group's
bounding box, the mask value shall be derived by transforming the BC colour
to luminosity"*. Two special cases, in two places, about a rectangle.

Neither is written here. The mask surface is **filled before the group lands
on it** — with nothing for an alpha mask, with `/BC` for a luminosity one —
and what lies outside the group is then simply what the fill left. The
special case is a consequence of doing the general thing in the right order,
and half the rendered pages exist to prove it: a form XObject whose `/BBox`
covers only the left eight of twelve columns.

## The colour is read as it is held

`su-mask-at` does not un-premultiply. §11.5.3 composites the group with a
**fully opaque** backdrop, so the surface it hands over is opaque everywhere
and the division would be by 255. Where a caller hands one that is *not*
opaque, a premultiplied contribution **is** that colour over black — which
is the backdrop NOTE 4 calls *"most likely to be useful"* and the one `/BC`
defaults to. Undoing the multiply would instead claim a half-transparent
white is a fully bright mask, which is the one answer the section rules out.

The mutation that removed the division survived until this was understood;
the answer was to delete the division rather than to defend it, and to
require that **a mask with no backdrop is a black-backdrop mask**.

## Ghostscript has to be told not to colour-manage

§11.5.3's normative sentence is *"for device colour spaces, convert the
colour to DeviceGray **by implementation-defined means**"*. The formula —
`Y = 0.30 × R + 0.59 × G + 0.11 × B` — is in a **NOTE**.

So two conforming implementations may disagree, and these two do. Asked
plainly, Ghostscript renders DeviceRGB through ICC profiles and puts pure
red at 79 where this puts it at 77, with mixed colours as much as **seven**
levels apart. `-dUseFastColor=true` turns the management off, and
Ghostscript then computes the note's formula to the byte: worst difference
across 1,440 cells, **one level**.

A renderer asked the wrong question cannot settle anything. The flag is what
asks the right one — and the disagreement is worth knowing about, because it
is what a reader will actually show.

## These are not CSS's coefficients

css-masking-1's luminance is `0.2126 / 0.7152 / 0.0722`, which is a
different number for the same pixel. **A CSS luminance mask is therefore not
expressible as `/S /Luminosity`**: a document that wrote one would render one
way in nome's own raster backend and another in a viewer. When P5.10 arrives,
a CSS mask has to be computed here and emitted as `/S /Alpha` — or as an
`/SMask` image — so that the numbers in the file are the numbers that were
meant.

## What a renderer cannot be asked

* **A grey is its own luminosity**, at every one of the 256 levels. The three
  coefficients add to one, and that is what says so.
* **Luminosity never falls** as a channel rises — not *strictly*, because
  0.30 moves the answer by less than a level for most single steps of red,
  but never downward, and over the whole range it moves.
* **The primaries are 77, 150 and 28.** Equal thirds would pass both laws
  above and fail this one.
* **An alpha mask ignores the group's colours** (§11.5.2: *"the colours of
  the constituent objects shall be ignored"*) — and a luminosity mask does
  *not*, or the two subtypes would be one subtype.
* **A mask of 1 everywhere is no mask at all**, exactly: `su-through` and
  `su-group` are then the same picture. A mask of 0 everywhere leaves the
  backdrop untouched.
* **The mask does not travel with the object.** §11.6.5.2 fixes the mask's
  coordinate system at the moment the mask is *established*, so the same
  group placed at two offsets takes the mask value of wherever each pixel
  **lands**. A mask sampled in the object's own coordinates would be a
  texture instead, and the same two placements are what tells them apart.

## What is not here

**`/TR`, the transfer function.** Its default is `Identity` and every page
above uses it; an actual function object is a PDF function, which needs the
function evaluator this engine does not have yet.

(D397.)
