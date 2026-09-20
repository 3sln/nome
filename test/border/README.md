# A border's four bands

css-backgrounds-3 §3 and §4.4, vendored at
`../background/css-backgrounds-3.html`. `bb border` — 14 bands against Chrome,
**14 of 14**, eight mutations and none surviving.

A border is four bands between the border box and the padding box, and the only
question that is not arithmetic is what happens at a **corner**, where two
bands would otherwise overlap.

## The corner is split by a line between the two corners

§4.4 calls it the *colour and style transition*. For a corner with no radius it
is the straight line from the box's **outer** corner to its **inner** one — so
each band is a trapezium whose parallel edges are the outer and inner edges of
its own side, and whose slanted ends are those transitions.

**Which means the split is not a diagonal.** A forty-five degree line is what a
corner gets when the two widths are *equal*, and nothing else: a 20px top
against a 27px left is split by a line that runs 27 across for 20 down. An
engine that mitred at a constant angle would be right about the common case and
wrong wherever a border is thicker on one side — and the gate says so directly,
requiring that the transition runs the two widths and that it is diagonal
exactly when they match.

## Only two of the four bands are in the file

Chrome paints the top and bottom as **full-width rectangles** and then covers
their corners with the left and right ones, which go down last as trapezia. So
only two bands have a shape of their own in the printed page — and they are
enough, because the transition they name is the same line the top and bottom
are cut by.

Each band is read as the path filled in that side's colour, which is why the
four sides are given four colours nothing else on the page uses. A side of zero
width is not painted at all, and the corpus records the bands it found rather
than assuming four.

## What a browser cannot be asked

* **The four bands tile the frame.** Twice the sum of their areas, by the
  shoelace formula, is exactly twice the border box less the padding box — no
  gap and no overlap, over four box shapes and forty frames each. That is what
  makes the transition a *line* rather than a seam.
* **Two adjoining bands share the whole of it**: the top band's near
  transition and the left band's far one are the same two points.
* **A side of no width has no area**, which is the degenerate case a painter
  must not draw.
* **A band is eight numbers and starts on the border box**, wherever the box
  is.

## What is not here

* **A corner with a radius**, where §4.4 puts the transition *"at the point on
  the curve that is at an angle proportional to the ratio of the border
  widths"* rather than on a straight line. Chrome prints that as one long
  flattened path per band, which the corpus reader cannot take apart.
* **The styles** — `dotted`, `dashed`, `double`, `groove`, `ridge`, `inset`,
  `outset` — which subdivide or pattern the band this module hands them. Only
  the band's shape is here.
* **`border-collapse`**, which is `nome.tableborder`'s and already done.

(D406.)
