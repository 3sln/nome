# Where a background image's tiles go

css-backgrounds-3 §2.4, §2.6 and §2.9 and css-images-3 §4.3, vendored at
`css-backgrounds-3.html` and `css-images-3.html`. `bb background` — 32 layers
against Chrome, **50 of 50**, twenty mutations and none surviving.

`nome.background` answers one question: given a positioning area and an image,
what rectangle does each tile occupy. The answer is **three numbers an axis** —
a tile size, a step, and where the first tile starts — because a background is
a lattice, and a list of rectangles would be the same three numbers written out
as many times as the area is wide. A PDF tiling pattern, an SVG `<pattern>` and
a blitting loop all want the lattice.

## The oracle is a PDF, and that is the whole trick

Chrome is the parity target (TESTING.md §3) and SPEC §9.3 keeps it out of the
runtime, so `kin/scripts/backgroundcorpus.py` runs **offline** and `tiles.txt`
is committed. `bb background` never looks for a browser.

But a *screenshot* of a background is the wrong question to ask. Chrome snaps
tiles to device pixels when it rasterises, and a tile of 33.4px and a
spec-exact one of 33.375px land on the same screen. **Printed**, the same page
comes out as a PDF tiling pattern whose `/Matrix`, `/XStep` and `/YStep` are
the unrounded numbers — and they are in units of a 64th of a CSS pixel, which
is Blink's LayoutUnit and SPEC §7's layout unit, the same number. So the corpus
is written in layout units and read back exactly.

Three things had to be got right to read it:

* **The page is 496×296 CSS px, both multiples of eight.** Chrome's print path
  rounds the page box to whole units of 0.32px, and a 300px page comes out
  0.16px short — which then lands in every number on it.
* **A pattern cell holds more than the tile.** Chrome pads it with one-pixel
  strips of the image stretched along each edge, so a seam cannot show where
  two cells meet. The draw whose XObject is the image *at its natural size* is
  the tile; the slivers are ignored.
* **A step is only a step where the tile repeats.** Where one tile covers the
  axis, Chrome still writes a pattern — padded, and with a step wider than the
  area so no second copy can land. That number is not a tiling period, and the
  corpus writes `-1` for it.

## Two levels of tolerance, and what they are

**Two layout units**, a 32nd of a pixel. Blink measures in the same 1/64 px but
**truncates** where SPEC §7 rounds half away from zero, and `background-size:
auto 23px` with `round` puts three of those in a row: a rounded height, a width
taken from it, and the ratio. One unit a rounding is what that costs. Every
formula error in this module is *whole pixels*: the mutation pass moved things
by 4 to 300 units.

## Chrome rounds `contain` and `cover`, and nome does not

A 2:1 image in a 301×203 area: the arithmetic says **301 × 150.5** and Chrome
says **301 × 151**. It is not a print artefact — the same number comes back
from a single draw and from a pattern — and it is not a misreading, because a
6×6 image in the same area gives 203×203 from both, an answer that is whole
either way.

§4.3.2 says a contain constraint is *"the largest rectangle that has the
object's **natural aspect ratio**"*, and 301×151 does not have it. So this is a
**divergence** in TESTING.md §4's sense: those cases are dropped from the
Chrome corpus, the generator says why in the file, and §4.3.2's own sentence is
what checks them instead — the result fits inside the area, touches at least
one side exactly (which is what *largest* means), keeps the ratio, and is never
bigger than what `cover` gives. The 301×150.5 is pinned by name.

## The third step is easy to miss, and `only` is load-bearing

> If background-repeat is round for one (or both) dimensions, there is a
> **second** step … `X' = W / round(W / X)` … If background-repeat is round
> for **one dimension only** and if background-size is **auto** for the other
> dimension, then there is a **third** step: that other dimension is scaled so
> that the original aspect ratio is restored.

So `round` is not a tiling rule applied after sizing — it is *part of* the
sizing, and it reaches back into the axis it was not asked about. A mutation
that dropped the *only* survived the first corpus, because every case with both
axes rounding also gave both a length. `round-auto-both-x` is the case that
tells the two readings apart: with both axes rounding and the height `auto`,
the height is the **rounded** 203/11, not the ratio's 18.8125.

## What a browser cannot be asked

* **`space`**, because Chrome's print path rasterises it into one bitmap and
  there is no geometry left in the file. §2.4's sentence is what checks it
  instead: *"the first and last images touch the edges of the area"* pins the
  step exactly — n copies, n−1 gaps, sharing what is left — and *"the value of
  background-position for this direction is ignored unless there is not enough
  space for two copies"* pins when the offset survives and when it does not.
* **The ends of `background-position`**: 0% puts the tile's near edge on the
  area's near edge and 100% puts the far edges together *exactly*, whatever the
  rounding did on the way; 50% centres it to within a unit; and `right 10px` is
  the same point as an offset of `area − tile − 10px` from the left, which is
  what makes it a different thing from a negative offset.
* **That rounding leaves an exact fit alone.** A tile that already fits a whole
  number of times comes back unchanged, and rounding a rounded tile moves it no
  further.

## What is not here

* **An image with no natural size** — css-images-3 §4.3.1's later branches, and
  §2.9's *"if the image has neither natural size, its size is determined as for
  contain"*. Every image this engine decodes has one; an SVG need not. The
  branches are left out rather than written untested, and a corpus for them
  wants SVG data URIs with and without a `viewBox`.
* **`background-clip`** — the painting area, as against the positioning area.
  The positioning area is pinned here (the `origin-padding` case gives the box
  a border and padding and the tiles move by both), but what *clips* the tiles
  is the display list's business.
* **Layering** — §2.1's comma-separated lists. One layer is one call.

(D398.)
