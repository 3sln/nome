# `image-set()`

    background-image: image-set("a.png" 1x, "a@2x.png" 2x);
    background-image: image-set(url(a.avif) type("image/avif"),
                                url(a.png)  type("image/png"));

`bb imageset` exits non-zero on any failure. 24 cases, in `imageset.json`.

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

## Not done

**A nested `image-set()`** inside an option. `<image>` includes one, so it is
legal; here it makes the option unreadable and the option is dropped. Nothing
writes it.

**`calc()` in a resolution.** `image-set("a.png" calc(1x * 2))` is a valid
resolution and is refused, for the same reason: the dimension reader is a
unit and a number, not the math layer.
