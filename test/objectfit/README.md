# A replaced element's content in its box

css-images-3 §4.5 and §4.6, vendored at `../background/css-images-3.html`.
`bb objectfit` — 22 elements against Chrome, **29 of 29**, ten mutations and
none surviving.

An `<img>` is laid out as a box and then something has to be drawn inside it.
That is the same question `background-size` asks, against the content box
instead of the positioning area, and the specification answers it by pointing
at the same §4.3:

> **fill** — the object's concrete object size is the element's used width and
> height. **contain** / **cover** — resolved as a contain constraint / as a
> cover constraint against those. **none** — the default sizing algorithm with
> **no specified size**, and a default object size equal to the replaced
> element's used width and height. **scale-down** — as if none or contain were
> specified, **whichever would result in a smaller** concrete object size.

So `nome.objectfit` is five lines of arithmetic and a table of names. Every one
of them is already in `nome.background`, because a background asks for them
too, and writing §4.3 twice would be two places for it to be wrong. §4.6 says
the same thing about the position — *"the `<position>` value type (**which is
also used for background-position**) … is resolved using the concrete object
size as the object area and the content box as the positioning area"* — and the
gate requires the two to be the same function, not merely to agree.

## An `<img>` prints as one image draw

Chrome's printed PDF puts a `cm` matrix in front of it, and that matrix is the
content's rectangle. Simpler than a background's tiling pattern, and one step
coarser: **Chrome rounds a replaced element's paint rectangle to whole CSS
px**, so a `contain` of 150.5 comes back 151. The gate allows a pixel, which is
nothing next to what the five values differ by — 8×4 against 301×203 against
406×203. Worst difference actually seen: **half a pixel**.

## A cropped draw has no origin in it

When the content overflows its box Chrome re-encodes only the part that shows,
cropped to whole **source** pixels: `cover` of an 8×4 image comes out as 6 of
its columns drawn 304.5px wide rather than all 8 drawn 406px wide. The full
size is recoverable — the XObject says how many columns it holds and the scale
is the same — but **how many columns were dropped off the near edge is not in
the file**. So a case that crops is only read back when its near corner is
still in the box, and the generator drops the others by name rather than
guessing: two of the twenty-four.

## What a browser cannot be asked

* **`fill` is the box**, whatever the content is, over every box in a sweep.
* **`scale-down` is one of the other two, exactly** — never a third answer, and
  never the larger of them.
* **`none` never looks at the box.** With a content that has both natural
  dimensions the box cannot reach it at all, which is what makes `none` the one
  value that can overflow.
* **A content never comes out with no size** for a box that has one.

## The second comparison, and the content that reaches it

`scale-down` compares two sizes, and the specification says why that is
meaningful: *"both none and contain respect the content's natural aspect ratio,
so the concept of smaller is well-defined."* Where there **is** a ratio the two
sizes are the same shape, either axis answers for both, and a one-axis test is
indistinguishable from a two-axis one — the mutation that deleted the second
comparison survived a sweep of ordinary images.

A content **300 tall with no width and no ratio** is what reaches it: it is the
box's width either way, so only the height says which is smaller. That is an
SVG, and it is in the laws rather than in the corpus because Chrome rasterises
an SVG `<img>` the same way it rasterises an SVG background.

(D400.)
