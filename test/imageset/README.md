# `image-set()`

    background-image: image-set("a.png" 1x, "a@2x.png" 2x);
    background-image: image-set(url(a.avif) type("image/avif"),
                                url(a.png)  type("image/png"));

`bb imageset` exits non-zero on any failure. 32 cases, in `imageset.json`.

## The same choice and a different syntax

`srcset` and `image-set()` ask one question — *which of these pictures should
this device be given* — in two places, and the answer must not differ. So
`nome.imageset` holds only the **syntax**: its candidates come out in
`nome.srcset`'s row shape and `ss-pick` chooses among them. A second copy of
the choosing rule would be a second place for a one-times device to be handed
a three-times picture.

A case with a `dpr` in this corpus is therefore measuring the same rule
`bb srcset` measures, reached through different syntax.

## A function is one image

`background-image: image-set(a, b), url(c)` names **two** images and not
three. The function chooses between `a` and `b` itself, which is the whole
reason a page writes one instead of listing them: the option it does not take
is never fetched. The walk in the resolve phase steps *over* the function
rather than into it, which is also why `nome.sheet` gained `url-here` beside
`url-ref` — a search would find the first url *inside* the function and call
that the value's image.

## What is decided where

**Resolutions** are `x`, `dppx`, `dpi` and `dpcm`. `x` and `dppx` are the
same unit, which is why a density is the natural scale: one dppx *is* one
device pixel per CSS pixel. The other two are conversions — 96 dots to the
inch is CSS's own definition of a pixel, and a centimetre is 2.54 of those
inches.

**A bare string is a url here**, which is the second place in CSS that says
so: css-images writes the option as `[ <image> | <string> ]` for the reason
css-cascade does it for `@import` — the function's whole subject is which
*file*, so there is nothing else a string could be. It is also why the pass
that decides which properties are worth walking has to know about the
function: an `image-set()` of bare strings holds no `url()` anywhere.

**`type()` is not decided here.** Which MIME types can be read is a property
of the *build* — its decoders — and kin has none. The type spans come out
beside the rows and the host drops what it cannot read *before* choosing, so
a page that offers an AVIF first and a PNG second gets the PNG rather than
nothing. It is the same division `<source type>` already makes.

**An option that does not parse is dropped and the rest are not**, which is
D175's rule one level down. CSS would call the whole function invalid; nome
cannot decide that here, because the grammar layer is what refuses a value —
so refusing the *option* and choosing among what is left is the answer that
still puts a picture on the page. Four of the cases are about exactly which
mistakes cost which option.

**`-webkit-image-set` is the same function**, and that is not a courtesy: it
is what a decade of pages wrote, browsers still read it as the same thing,
and an engine that did not would fetch the one-times picture on a
three-hundred-dot printer and call that correct.

## Two things that were once listed as not done

**A nested `image-set()`** inside an option is **not legal**, and this file
used to say it was. `<image>` does include `image-set()`, but css-images-4 2.4
says in so many words that *the `image-set()` function can not be nested
inside of itself, either directly or indirectly*. So dropping the option is
not a gap: it is D175's rule applied to an option the grammar refuses. The
case `a nested image-set is refused and the option after it is not` holds it.

**`calc()` in a resolution** is read (D1446). `image-set("a.png" calc(1x * 2))`
is two times: a math function in an option goes to the math layer
(`abs-length`), which already answers a resolution in dots per pixel at the
scale `ss-one` is, so there is no second reader of `calc()` here. A negative
answer costs the option the way a negative literal does, and a math function
that is not a resolution (`calc(2px * 1)`, `calc(1x + 1em)`) or is not a math
function at all (a nested `image-set()`) is refused. Seven cases.
