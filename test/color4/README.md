# Color 4 computed values

Twelve files from [web-platform-tests](https://github.com/web-platform-tests/wpt),
`css/css-color/parsing/color-computed*.html`, vendored verbatim. Each states
an input and what it computes to, in one of two shapes:

```js
tests = [ ["hwb(120 30% 50%)", "rgb(77, 128, 77)"], … ]
test_computed_value("color", "#234", "rgb(34, 51, 68)")
fuzzy_test_computed_color(`color-mix(in srgb, red, blue)`, `color(srgb 0.5 0 0.5)`)
```

**THE SECOND SHAPE SCORES ITSELF WITH A TOLERANCE**, and that is the corpus's
decision and not this harness's. `css/support/color-testcommon.js` compares a
`fuzzy_test_computed_color` row by stripping the numbers out of both
serialisations, comparing the skeletons exactly and the numbers with
`assert_array_approx_equals` at an epsilon **defaulting to 0.01** — because,
in its own words, `color-mix` and relative colour syntax "perform float
arithmetic on color channels". `extract.py` carries each row's epsilon into
`color4.json` and `kin/scripts/color.go` compares with it; a row with none is
compared exactly, as every row here was before one of these files arrived.
**970 of the 7986 Color 4 rows need it**, and the widest of those uses 89% of
what its own row allows.

`extract.py` writes them out as `color4.json`, in the same input/expected shape
`test/css-parse/color3.json` uses, so `bb color` scores both halves with one
serialiser and one comparison.

## What is here, and what is not

`color-computed-lab.html` is the newest of the seven and the reason is worth
stating: the Lab and OKLab families **compute to themselves**. All 128 of its
rows have their expectation in the same space as their input — `lab(50 -20 0)`
computes to `lab(50 -20 0)` — so not one of them needs a conversion, a cube
root, or the sRGB transfer function. What they need is a colour carried in a
space that is not sRGB, which `ck-space` now is: 110 of the 128 are scored and
18 are excluded by name as the NaN and infinity divergence.

Four rows beside the corpus are LAWS rather than rows, and they are here
because the corpus cannot state what they state. Every percentage in the file
scales exactly, so nothing in it says how a scaling that does not divide
evenly is rounded; and Chrome cannot settle it, because `lab(0 0.720002% 0)`
is a tie at 0.9000025 and Chrome's answer comes from binary floating point.
SPEC §7.1 rule 4 says half away from zero. The four are scored against that.

`color-computed-color-function.html` is here too and answered: `color()`
computes to itself like the Lab family, out of a packed table of ten space
keywords. Reading it is what made the extractor unroll `for (const X of [ … ])`
loops — the file appears to state 179 rows and actually states 468.

Twenty-one rows are deferred in the whole corpus now, and none of them is a
colour space.

`color-computed-color-mix-function.html`, `-none.html` and `-powerless.html`
are here now, and between them they are 1741 of the rows above. **UNROLLED,
THE FIRST STATES A THOUSAND ROWS AND NOT 511**: two of its `for (const X of
[ … ])` loops double it, and one of their arrays is `["", "in oklab, "]` —
a comma inside a string, which `expand_loops` used to split on. The file's
own comment is where the default interpolation space is written down:
*"Absence of colorspace means OKLab."*

`-none.html` is named for the missing component and tests none of its
parsing: every one of its rows is relative colour syntax or `color-mix()`.
`-powerless.html` is where the epsilons live, and every one of its boundary
rows is written to sit exactly ON one — which is why `nome.mix` rounds each
epsilon to the nearest unit of 2^24 rather than truncating it.

`-relative-color.html` is here too, and it is the one that found things: a
named colour missing from the table (`rebeccapurple`, a Color 4 addition the
Color 3 keyword corpus cannot state), and **Rec.2020's transfer function**,
which css-color-4 §14 replaced with BT.1886's pure 2.4 power and which this
engine still had as the BT.2020 OETF. See `kin/convert.kin`.

ONE FILE IS STILL OUT AND WILL STAY OUT.
`-contrast-color-function.html` accepts EITHER `rgb(0, 0, 0)` or
`rgb(255, 255, 255)` for every one of its seventeen rows, because
css-color-5 §8 leaves the contrast algorithm UA-defined — so a coin flip
scores seventeen of seventeen and the file is not a gate. It also asks about
`background-color`, which `rows_of` does not read.

What IS scored is in `kin/scripts/color.go`, over the same seventeen inputs:
that the answer is one of the two colours, that the tie falls to white (which
is the one thing §8 does settle), and that the answer meets WCAG 2.1 §1.4.3
for AA large text — **at worst 5.32 to one**, where the threshold is 3.

## Why the computed tests and not the parsing ones

The parsing tests — `color-valid.html` and friends — ask whether a declaration
is valid, and nome already answers those through P2.11's grammar matcher: the
`<color>` grammar comes from webref and is Color 4's. **`lab()`, `oklch()`,
`color-mix()` and the rest parse today**; what they do not do is produce a
colour. These files ask the question that is still open, which is what the
channels come out as.

## A gate: 9024 of 9024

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
* **`light-dark()`**, whose answer is the used colour scheme and not a parse.
  Two rows.
* **An exponential or trigonometric math function** — `pow()`, `sqrt()`,
  `hypot()`, `log()`, `exp()` and the six trigonometric ones, which the math
  layer does not have. Twelve rows. It has the four arithmetic operators,
  `min`, `max`, `clamp`, the three roundings and `abs`/`sign`; these are the
  rest of CSS Values 4 §10 and they are their own item.
* **A container query unit** in the input, which needs a container and so
  needs P2.19. A relative length used to be here too, and is not any more:
  38 rows are `sign(1em - 10px)` inside a channel, which the tests use
  precisely to make a colour depend on a context, and `kin/scripts/color.go`
  now supplies the 16px one the expectations were written under. Reading that
  sixteen back off the expectations is what says it is the right number:
  `hsl(calc(50deg + (sign(1em - 10px) * 10deg)), …)` is hue 60, so the sign
  is `+1`, so `1em` is more than `10px`.
* **A bare number where an `hsl()` or `hwb()` component goes**, which is a
  Color 4 relaxation this build does not take: `hsl(0, 0, 0)` being invalid
  is part of what the Color 3 corpus checks. Six rows.

  **Nothing is deferred for a math function's type any more.** It used to be
  two categories — an angle and a percentage — and both were real: the math
  layer had a number and a length, so a `calc()` returning an angle had no
  sort to be, and a percentage inside one resolved against a *length* basis,
  which is right for `width` and wrong for a channel whose percentage is a
  fraction of its own range. Both are sorts now. With a basis a percentage
  still resolves to a length, so nothing that had one changed. 32 rows in
  total came back.

  The deferral predicate for the remaining six is **scanned, not matched**,
  and two regex attempts got it wrong in opposite directions first: one
  matched any numeral anywhere inside an `hsl()` and swallowed 2791 rows, the
  next counted parens to a fixed depth and missed
  `calc(50 + (sign(1em - 10px) * 10))`, which is three deep. Balanced
  delimiters are not a regular language; a counter is four lines.
* **A math function where an `hsl()` or `hwb()` component goes**, which is
  the same gap from the other side: `angle-degrees` reads a hue straight off
  its token, so even `hsl(calc(50 + 10), …)` is unreachable. These rows also
  want Color 4's bare-number components, which this build deliberately does
  not take yet, so the two land together.
* **`currentcolor`**, whose expectation is the *inherited* colour: the
  container sets `color: rgb(255, 0, 0)` and the row asks what that computes
  to. `parse-color` answers `currentcolor`, correctly; the question is the
  cascade's.
* **`var()`**, which needs custom property substitution (P2.18).

**One row found a real divergence rather than a gap.** `rgb(0% 0 0% / …)`
mixes a percentage and a number component, which Color 4's grammar allows —
it is `[<number> | <percentage> | none]{3}`, one choice per component — and
nome refused. The code required agreement in *both* syntaxes, with a comment
saying the spec requires it, which is true of the legacy comma form and was
applied to the space form as well. Now the agreement is required only when
commas are used. Mutation testing both ways: requiring it everywhere loses
that row, requiring it nowhere loses four.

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
         color-computed-rgb color-computed-hsl color-computed-hwb \
         color-computed-lab color-computed-color-function \
         color-computed-color-mix-function color-computed-none \
         color-computed-powerless; do
  curl -sLo test/color4/wpt/$f.html \
    https://raw.githubusercontent.com/web-platform-tests/wpt/master/css/css-color/parsing/$f.html
done
test/color4/extract.py > test/color4/color4.json
```

## `chromeconv.json` — a second implementation, not a second authority

324 rows written by `chromeconv.py`, which asks a browser what each of
twenty-seven colours is in each of twelve spaces. The question is
`color-mix(in <space>, C 100%, C 0%)`, because that is the only way CSS has
of asking for a conversion, and the answer is read back out of
`getComputedStyle`.

**It bounds and does not settle**, which is a decision rather than a
concession (D446). css-color-4 §14 specifies the conversions as arithmetic,
so the specification has already answered and D375's rule cuts the other
way: what a browser adds is a second implementation of the same arithmetic
in floating point, which is the only thing that can say whether an integer
engine's answers are where they should be rather than merely
self-consistent.

**Ten of the twelve spaces agree to 2.7e-4 of white and two agree to
8.7e-3**, and the two are `a98-rgb` and `prophoto-rgb` — the spaces whose
transfer function is steep near nothing, where a linear error of 3e-5
becomes an encoded error of 0.0087.

**Where the two diverge, the evidence points at the browser.** White in Lab
has `a = 0` exactly here and 0.0001881 there; sRGB blue has exactly no green
in `a98-rgb` here, because the two spaces share a blue primary and their
blue columns are therefore parallel, and -0.0086929 there; and sRGB white is
the D65 white point exactly here where Chrome's Y for it is 0.999965. None
of those is a rounding.

**Nine rows have a `none` hue**, which is css-color-4's powerless rule and
is the corpus's own statement of something the arithmetic cannot make:
nought is a number and `none` is not.

Regenerating it needs a browser, which is why it is committed rather than
computed by the gate — and why it is not in `bb tables`.
