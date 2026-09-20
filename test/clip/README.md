# Where a clip-path's shape is

`shapes.txt` is thirty-five clip shapes and where Chrome put them when it
printed the page. Written offline by `kin/scripts/clipcorpus.py`; SPEC §9.3
keeps Chromium out of the runtime, so the file is committed and `bb clip`
never looks for a browser. The specifications are vendored beside it:
`css-masking-1.html`, `css-shapes-1.html` and `filter-effects-1.html`.

## A clip is a path, and the printed file has it

`W n`. Not a screenshot, not a bitmap — the actual path, at the page's own
scale, which makes this one of the exact oracles. Two shapes come out two
ways:

* **a polygon is its own points**, to the unit;
* **a circle, an ellipse and a rounded inset are flattened into cubics**,
  dozens of them, and what a reader can trust is that every endpoint *lies on*
  the curve. That is enough, and it is better than comparing paths: the gate
  asks nome's shape whether each of Chrome's points is on it, which pins the
  centre and the radii without either side having to agree about how an arc
  gets drawn. The control points are not on the curve and are not recorded.

**The last clip is the shape.** Chrome clips to the border box first for some
shapes and not others, so the file may hold one path or two, and the one that
matters is the one nearest the paint.

## The shapes are not new arithmetic

css-shapes-1 §3.1 defines `circle()` and `ellipse()` by pointing at
css-images-3's own `<radial-size>` — which is the ending shape a radial
gradient already has. So `nome.gradient`'s `gd-radial` answers both, and
`closest-side` has **one meaning in this engine and one place it is
computed** rather than two that have to agree. `inset()`'s corners are
`border-radius` values, so they are `nome.radius`'s.

What was actually new is three things: the reference box, the
over-constrained insets, and a percentage radius.

### A percentage radius is not a percentage of either side

css-shapes-1 calls it the **direction-agnostic size**: *"the length of the
diagonal of the box, divided by sqrt(2)"*, *"a method of averaging the width
and height of a box used by SVG in some cases, when a percentage of a box's
size is desired but the context doesn't specifically favor the width or the
height"*. For a square box it comes out as the side itself, which is what
makes it the right average rather than a compromise between two wrong
answers.

`ellipse()` does not need it: a percentage there is a percentage of its own
axis, because only `circle()` has one radius serving two directions.

### An over-constrained inset is empty, not merely smaller

*"A pair of insets in either dimension that add up to more than the used
dimension (such as left and right insets of 75% apiece) use the CSS
Backgrounds 3 §4.5 Overlapping Curves rules to proportionally reduce the inset
effect to 100%."*

§4.5's rule scales both insets by the same factor until they fit **exactly** —
and two insets that fit exactly *meet*. So the result is always a rectangle of
no height (or no width), every time, and not a smaller rectangle. The
specification's own example, `inset(75% 0 50% 0)` becoming `inset(60% 0 40%
0)`, spans from 60% to 60%.

Chrome paints nothing at all for those, which is why the two cases that
exercise it are **recorded as dropped** rather than as expectations: there is
no geometry in the file to compare against. The collapse is checked as a law
instead — and the mutation pass is what proved that necessary. Four mutations
survived the corpus, and all four were in the region no browser's file can
reach: the collapse itself, the proportionality, the boundary where the two
branches meet, and a reference box shrunk past nothing.

**The sharpest of those laws is the ratio.** The specification's own example
turns `inset(75% 0 50% 0)` into `inset(60% 0 40% 0)`, and 60:40 *is* 75:50 —
so where the two insets meet keeps their shares. That pins `proportionally`
exactly, with no geometry in any file, which is the only way to check a rule
whose result is a rectangle of no height.

And the two branches **meet at the edge**. Insets summing to exactly the size
are not over-constrained and take the first branch — but the second would give
the same answer, since `near × size / size` is `near` and the width is nothing
either way. A mutation turning the `<=` into a `<` survives for that reason
and not for want of a test: the rule is continuous there, which is what makes
the boundary a boundary rather than a step. It is recorded as an equivalent
mutant, which is a thing to prove rather than to assume — and the proof is one
line of arithmetic.

## Chrome implements the older grammar for two-keyword radii

`ellipse(closest-side farthest-side at 35% 65%)` — a keyword per axis — is not
what css-images-3's `<radial-size>` allows, which takes either one extent
keyword or two lengths. Chrome accepts it and produces a real ellipse, from
the older `<shape-radius>{2}` grammar css-shapes-1 used to have.

That is recorded rather than argued with: the corpus holds what Chrome draws,
and the gate resolves each axis separately to match it. A `<radial-size>` with
two keywords is two sizes, and `gd-radial` already answers one axis at a time,
so nothing new was needed to say it.

## What is not here

* **`clip-rule`**, which changes what *inside* means rather than where the
  vertices are. The fill rule travels with the points, and the corpus records
  which one Chrome wrote so the two halves stay together.
* **`path()` and `shape()`**, which are a path grammar rather than a shape —
  parsing, not geometry.
* **`mask-*`** (css-masking-1 §4), and with it D397's note: CSS's luminance
  (`0.2126/0.7152/0.0722`) is not PDF's (`0.30/0.59/0.11`), so a CSS luminance
  mask is **not** expressible as `/S /Luminosity`.
* **Filters** (filter-effects-1), which are pixels rather than paths — except
  `drop-shadow`, which is `nome.shadow`'s and `nome.blur`'s already.
* **The clipping itself**, which is the display list's: this module answers
  where the shape is, and a backend draws it with whatever it draws paths
  with.

(D416.)
