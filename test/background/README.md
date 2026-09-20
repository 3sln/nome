# Where a background image's tiles go

css-backgrounds-3 §2.4, §2.6 and §2.9 and css-images-3 §4.3, vendored at
`css-backgrounds-3.html` and `css-images-3.html`. `bb background` — 32 layers
printed and 21 drawn against Chrome, **72 of 72**, twenty-eight mutations and
none surviving.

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

## An image with no size of its own

§4.3.1's later branches are about an object with **no natural width, no natural
height, or neither** — and every image nome can decode has both. An SVG need
not, which makes it the only way to ask a browser what those branches mean, and
`svg.txt` is 21 cases built out of SVG data URIs: a `viewBox` alone (a ratio and
no size), a `width` alone (one natural dimension and no ratio), and a bare
`<svg>` (nothing at all).

**The printed page cannot answer this one.** With an SVG background Chrome
rasterises the whole page into a single bitmap, and there is no pattern left to
read. So these are measured off a **screenshot** by `kin/scripts/backgroundsvg.py`,
which costs precision — and the gate allows them **a pixel and a half**, because
where only one tile fits an axis its size is read as twice the painted block,
which doubles the half-pixel an antialiased edge is good to, and Chrome's
rounding of `contain` adds another half. What the cases are about is *which rule
applies*, and the rules differ by tens of pixels: the wrong branch gives 203
where the right one gives 150.5.

Three things the fixtures had to get right:

* **The image paints a quarter of itself, top left.** A solid tile repeated
  over an area is a solid area with no lattice in it.
* **The step is read from the first and last block**, not from one gap, so a
  tile of 18.5px comes back as 18.5 and not as an alternation of 18 and 19.
* **A ratio image is never given both axes.** A `viewBox` is letterboxed inside
  a viewport of a different shape, so a tile of 37×23 from an 8×4 viewBox paints
  its corner 2.25px down — a measurement of SVG's centring rather than of where
  the tile is. `preserveAspectRatio="none"` would stop that and cannot be used:
  it is also what tells a browser the image **has** no ratio, which is the thing
  these cases are asking about.

And the order of §4.3.1's three answers for a missing dimension is a rule, not a
preference: **the ratio first**, then the natural dimension, then the default
object size. A ratio and a natural size that disagree can only come from an SVG
that states both, and an engine that reached for the natural dimension first
would be right about every raster image and wrong about that one.

**A ratio is a pair.** Both numbers are positive or there is no ratio, and only
`rw` is tested. The mutation pass is what settled that: two guards, one per
number, each survived the other's removal — a masking pair, and the answer is
one test on the path everything takes.

**And a rounding has to move the tile far enough to see.** `background-size:
37px` rounds to 37.625 and the restored height lands 0.3px from where it
started, which a screenshot cannot tell from no third step at all. 120px rounds
*down* to 100.33 and the restored height moves ten pixels; that is the case that
kills the mutation.

## What is not here
* **`background-clip`** — the painting area, as against the positioning area.
  The positioning area is pinned here (the `origin-padding` case gives the box
  a border and padding and the tiles move by both), but what *clips* the tiles
  is the display list's business.
* **Layering** — §2.1's comma-separated lists. One layer is one call.

(D398, D399.)
