# `srcset`

    <img src="a.png" srcset="a.png 1x, a@2x.png 2x, wide.png 1200w">

`bb srcset` exits non-zero on any failure. 37 cases, in `srcset.json`.

## Why this is written out character by character

HTML gives `srcset` a parsing algorithm in prose — a position, a state and a
list of collected characters — rather than a grammar, and the reason is in
the first two rules:

* **a URL may contain a comma and may not contain whitespace**, so
  `srcset="a.png,b.png"` is **one** candidate whose url has a comma in it,
  and `srcset="a.png, b.png"` is two;
* **the comma that ends a candidate belongs to the url**, which is why the
  algorithm collects the url first and *then* takes trailing commas off it.

A splitter that cut on commas would get both of those backwards, so there is
nothing here to reuse: `nome.srcset` scans bytes.

## What a descriptor may be

`w` (an integer, the picture's width in image pixels), `x` (a number, its
density) and `h` (an integer, and nothing else — it was dropped from HTML and
is still *parsed* so that a page which used it is not silently given the
wrong picture). At most one of `w` and `x`; an `h` only beside a `w`.

**An error drops the candidate and not the attribute.** That is what makes
`srcset` safe to write: a descriptor a future engine understands and this one
does not costs one picture out of a list, and the rest are still there to
choose from. Ten of the cases here are about exactly which mistakes cost
which candidate.

**Two stated narrowings**, both in `density`'s own comment: no sign and no
exponent. `-1.5x` is a parse error one line later anyway, and `1e1x` is a
conformant way to write `10x` that nobody writes — what it would cost is a
power of ten at a scale of a million, which leaves an i32 two digits in.

## And choosing one is not the spec's

> …then, **in an implementation-defined manner**, choose one image source.

So `ss-pick` is nome's rule and not HTML's, which is D375's distinction —
browsers choose and specs state. What it does is what browsers do: the
**smallest** candidate that is at least as dense as the device, and the
densest one there is when none of them reaches it. The smallest, because
that is the whole point of the attribute: a page that offers `1x` and `3x`
to a `1x` device should cost it the small picture.

A `w` descriptor becomes a density once the **source size** is known — the
picture's width in image pixels over the width it will be drawn at — and
working that out is the `sizes` attribute's job, which is the caller's. A
caller with no `sizes` uses the viewport width, which is what HTML's default
of `100vw` means.
