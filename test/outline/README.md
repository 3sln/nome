# Outlines

`glyf` and `loca`, from the OpenType specification. `bb outline`.

Everything before this in the font stack answers a question about a glyph
*without* looking at its shape: `cmap` says which glyph, `GSUB` and `GPOS`
say which glyphs and where, `hmtx` says how wide. This says what it looks
like — the first thing phase 6 needs and the last thing layout does.

3,803 glyphs and 115,642 points across six fonts, every coordinate agreeing
with fontTools.

## The expected points come from fontTools

`glyf` is the most decoded format in a font. Coordinates are **deltas**, the
flags that say how wide each delta is are **run-length coded**, two of those
flags mean different things together than apart, and a composite glyph is a
reference to other glyphs entirely. Every one of those is a place to be wrong
in a way that still parses, so a corpus written by the reader under test
would prove only that it agrees with itself (D244).

`kin/scripts/outlinefont.py` writes `outlines.txt` from
`glyph.getCoordinates(glyf)`, in two shapes because they answer different
questions: a **digest** for every glyph of every font, which catches a
difference anywhere at the cost of not saying where, and the **points
themselves** for a few hundred, which say exactly where. The digest is the
same `h*31 + v` accumulator the identity probes use, wrapped to a signed
32-bit integer so both sides compute the same number.

## Two bits that mean four things

> `X_SHORT_VECTOR`: if set, the corresponding x-coordinate is 1 byte long …
> `X_IS_SAME_OR_POSITIVE_X_SHORT_VECTOR`: if `X_SHORT_VECTOR` is set, this
> bit describes the **sign** of the value … If `X_SHORT_VECTOR` is not set
> and this bit is set, then the current x-coordinate is **the same as the
> previous** x-coordinate. If `X_SHORT_VECTOR` is not set and this bit is
> also not set, the current x-coordinate is a signed 16-bit delta.

So the second bit is a sign in two of the four cases, a repeat in one, and
nothing in the last. A reader that treated it as a sign throughout would be
right three times in four, which is the worst possible score: it would decode
most of most fonts.

## `Composites.ttf` is not a real font, and that is the point

`test/fonts` holds five real fonts with 2,817 composite components between
them, and **every one is a plain offset**. Nothing is scaled, nothing is
sheared, nothing is positioned by matching a point to a point, and nothing
nests. So the code that handles those forms had no corpus, and code with no
corpus is code that is wrong and does not know it.

`kin/scripts/compositefont.py` builds one from glyphs taken out of
`SubsetLatin`, so the *outlines* are a real font's and what is synthetic is
the composition — the thing under test. It carries a composite of a composite
of a composite, a chain twelve deep, one scaled component (drawn since B16)
and one point-matched one. fontTools then says what each decodes to, exactly as it
does for the real fonts.

It found a bug on its first run. **Components are expanded depth-first**, and
the first version used a work queue, which is breadth-first. For a
single-level composite the two are the same order, which is why five real
fonts and 2,817 components could not tell them apart. For a two-level one
they are not: a contour is delimited by the **index** of its last point, so
the order points arrive in is part of the answer, and a breadth-first
expansion produces the same points in the wrong places. (D373.)

## What it refuses, and why that is an answer

A `refuses` row says a glyph must come back with a named code rather than an
outline. Two reasons:

* **`unsupported`** — a component positioned by point matching: legal
  OpenType, absent from every font here. A scaled or sheared component was
  refused too until B16, which draws it: the matrix is F2Dot14, composed down
  the nesting at that scale, the offsets carried in 16384ths, and each point's
  exact value rounded half up once (`og-place`) -- fontTools' otRound of its
  floating-point coordinates. `Transforms.ttf` (`compositefont.py
  transforms`) holds a scale, an x and y scale, a shear, a mirror, a scaled
  offset and a scaled composite of a scaled composite, every scale a sum of
  powers of two so fontTools' floats are exact.
* **`too-deep`** — a chain of more than eight composites. The specification
  sets no limit, and a font that named itself as its own component would be a
  loop that never ends rather than a font that never draws.

## And nothing may be read outside the font

`loca` is written by the font and points wherever it says, so every read here
is against a hostile number and is checked. The port's blob readers are the
fast path under `cmap`, which validates once and then walks a subtable it has
already measured; a glyph is not that. The gate truncates a real font at
every 37th byte and asks for twenty glyphs out of each stub, and none of them
may step outside the blob.
