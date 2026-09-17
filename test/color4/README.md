# Color 4 computed values

Six files from [web-platform-tests](https://github.com/web-platform-tests/wpt),
`css/css-color/parsing/color-computed*.html`, vendored verbatim. Each states
an input and what it computes to:

```js
tests = [ ["hwb(120 30% 50%)", "rgb(77, 128, 77)"], … ]
test_computed_value("color", "#234", "rgb(34, 51, 68)")
```

`extract.py` writes them out as `color4.json`, in the same input/expected shape
`test/css-parse/color3.json` uses, so `bb color` scores both halves with one
serialiser and one comparison.

## Why the computed tests and not the parsing ones

The parsing tests — `color-valid.html` and friends — ask whether a declaration
is valid, and nome already answers those through P2.11's grammar matcher: the
`<color>` grammar comes from webref and is Color 4's. **`lab()`, `oklch()`,
`color-mix()` and the rest parse today**; what they do not do is produce a
colour. These files ask the question that is still open, which is what the
channels come out as.

## A gate: 5185 of 5185

`bb color` exits non-zero on any failure across both corpora. It gated the
Color 3 half alone while this one was not green, which is the discipline
`P2.6e` settled: a corpus becomes a gate once it passes, and not before,
because the way to make it pass early is to vendor only the rows that already
do.

## What the extractor leaves out, and why

By category, with a count `bb color` prints on every run — an exclusion nobody
sees is a corpus chosen to agree with the implementation.

* **`none`, the missing component.** Color 4 carries "this channel was not
  given" all the way through computation: `hsl(none none none)` computes to
  `hsl(none none none)`, and `rgb(128 none none)` to
  `color(srgb 0.50196078 none none)`. Scoring one needs a missing mask on
  nome's answer *and* a serialiser for the non-legacy spaces.
* **Another colour space** in the expectation — `color(srgb …)` and the
  Lab/OKLab family — which needs the conversions.
* **A relative length or a container query unit** in the input, which needs
  the cascade's resolution context (P2.17).
* **`currentcolor`**, whose expectation is the *inherited* colour: the
  container sets `color: rgb(255, 0, 0)` and the row asks what that computes
  to. `parse-color` answers `currentcolor`, correctly; the question is the
  cascade's.
* **`var()`**, which needs custom property substitution (P2.18).

A row nome answers differently **on purpose** is not deferred — it is named
one by one in `exclusions.txt`, which is the file for a divergence rather than
a gap. There are eight, all one divergence: `rgb(calc(NaN), 0, 0)` and
`rgb(calc(0 / 0), 0, 0)` are `rgb(0, 0, 0)` in CSS and are not colours at all
under SPEC §7, which carries every number as a 32-bit integer and so has no
NaN to clamp into a channel.

## Re-vendoring

The files are verbatim. To take a newer WPT:

```sh
for f in color-computed color-computed-hex-color color-computed-named-color \
         color-computed-rgb color-computed-hsl color-computed-hwb; do
  curl -sLo test/color4/wpt/$f.html \
    https://raw.githubusercontent.com/web-platform-tests/wpt/master/css/css-color/parsing/$f.html
done
test/color4/extract.py > test/color4/color4.json
```
