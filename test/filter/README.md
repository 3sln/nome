# What a filter does to a colour

`colours.txt` is 296 cases: eight colours through eight filter functions at
several amounts each, and what Chrome printed. Written offline by
`kin/scripts/filtercorpus.py`; SPEC §9.3 keeps Chromium out of the runtime, so
the file is committed and `bb filter` never looks for a browser. The
specification is vendored at `test/clip/filter-effects-1.html`.

## A filter makes Chrome rasterise, and that is the good news

Every one of them: the box stops being a path and becomes an `/Image`. For
geometry that would end the measurement — but a **solid box through a colour
filter is a solid bitmap**, so one pixel of it is the filtered colour exactly,
with no sampling and no averaging. Eight bits a channel, `DeviceRGB`,
`FlateDecode`, and the pixel read is well inside the box.

It is also the only oracle available: there is no geometry in a filtered
element at all, so there is nothing else to compare.

Each page holds every filter for one input colour, side by side, so the run is
one Chrome invocation per colour rather than one per case.

## All but two are one affine map of a colour

§13.1 gives each CSS filter function its *"filter primitive representation"* —
an `feColorMatrix` or an `feComponentTransfer` — and all but two come out as
four rows of five, the fifth column an offset:

```
R' = a00 R + a01 G + a02 B + a03 A + a04
```

`blur()` and `drop-shadow()` are the two that are not, and they are not here:
a blur is `nome.blur`'s Gaussian and a drop shadow is that over
`nome.shadow`'s shape. Everything else is this one shape of arithmetic, which
is why they share a module rather than getting eight.

The four that arrive as `feComponentTransfer` are still affine, once read:

* **`invert(k)`** is a two-entry table `[k] (1-k)`, which for a table of two is
  `v0 + C(v1 - v0)` — slope `1 - 2k`, offset `k`. At a half the slope is
  *zero*: every channel comes out at a half, a flat grey.
* **`opacity(k)`** is `0 k` on alpha alone: `0 + A(k - 0)`.
* **`brightness(k)`** is a slope and nothing else.
* **`contrast(k)`** is a slope with intercept `-(0.5k) + 0.5` — a line through
  the half-way grey, which is what makes `contrast(0)` a flat grey rather than
  black.

## In sRGB, not in linear light

The corpus settles this to the unit. `grayscale(0.5)` of `rgb(200, 80, 40)` is
`rgb(151, 91, 71)`, which is the matrix applied to **the bytes themselves**.
An engine that linearised first would be wrong by about twenty in every
channel.

## The specification gives two sets of luminance coefficients

§13.1.1 writes `grayscale` with `0.2126 / 0.7152 / 0.0722`. §8's
`feColorMatrix type="saturate"` — which §13.1.3 says `grayscale` *is* —
writes `0.213 / 0.715 / 0.072`. A note in the same document says *"the
precision of the luminance coefficients increased in comparison to previous
specification texts"*, which makes the first pair the newer one.

**The corpus cannot settle which Chrome uses.** The two differ by six
hundredths of a byte at their worst, and eight bits cannot hold the
difference: every colour in the file gives the same answer either way, and
`grayscale(1)` and `saturate(0)` agree in the file exactly as they agree in
the module.

So D375 applies — a corpus whose authority is another implementation cannot
settle what it cannot see — and the more precise pair is used for both. That
also makes `grayscale(1)` and `saturate(0)` *the same function* at their ends,
which is what a reader would expect them to be, and it means `grayscale` is
written as a call to `saturate` rather than as a second copy of nine
constants.

### The mutation that proves it

Twenty mutations, eighteen caught. One of the two survivors is **the coarser
pair substituted for the finer one** — and it survives every one of the 296
cases, which is the claim above demonstrated rather than asserted. It is
recorded as equivalent *for this corpus*: not equivalent in arithmetic, but
indistinguishable in eight bits, which is all any browser's file can hold.

The other survivor was a real gap and is now a law: no corpus case uses an
amount over 100%, because a browser given `grayscale(150%)` and one given
`grayscale(100%)` paint the **same pixel** and the file cannot say which rule
produced it. §13.1's *"UAs must clamp the values to 1"* is a rule about the
argument, so it is held by a law — in both directions, since `brightness`,
`contrast` and `saturate` are explicitly **not** clamped (*"providing
brighter results"*, *"under- or oversaturates"*) and a clamp there would be a
quiet ceiling on what an author asked for.

## The clamp is per filter, not per list

Each CSS filter function is its own filter primitive, and a primitive's result
is a colour — so the clamp to `[0, 1]` happens **between** the functions in a
list. `brightness(2) brightness(0.5)` is therefore **not** the identity on
anything bright enough to have clipped in between.

That is also why there is no `fl-then` in this module. Multiplying two
matrices would compose them *without* the clamp between, which is a different
answer and a tempting one.

## What is not here

* **`blur()` and `drop-shadow()`**, which are `nome.blur`'s and
  `nome.shadow`'s.
* **`backdrop-filter`**, which filters what is behind rather than what is
  there — a compositing question, and the display list's.
* **SVG filter primitives** proper: `feTurbulence`, `feDisplacementMap`,
  `feImage` and the rest of filter-effects-1 §7. The CSS shorthands are the
  subset a print engine meets.
* **Applying a filter to anything**, which is the display list's: this module
  answers what a colour becomes.

(D417.)
