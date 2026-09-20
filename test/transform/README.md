# Where a transformed box lands

`boxes.txt` is twenty-six boxes, each with a transform and a
`transform-origin`, and where Chrome put their four corners when it printed
the page. Written offline by `kin/scripts/transformcorpus.py`; SPEC §9.3 keeps
Chromium out of the runtime, so the file is committed and `bb transform` never
looks for a browser. The specification is vendored beside it as
`css-transforms-1.html` and `css-transforms-2.html`.

## Six numbers, and the same six in PDF

§14 writes every transform function as a four-by-four matrix, but a 2D
transform only ever fills six of those cells:

```
x' = a x + c y + e
y' = b x + d y + f
```

**Those are the same six numbers in the same order as PDF's `cm`**, and as
CSS's own `matrix()`. PDF multiplies a *row* vector on the left and CSS a
*column* vector on the right, which sounds like the opposite convention and is
not: the two disagreements cancel, and `a b c d e f` means the same mapping in
both. A writer can hand these straight to the page.

**Two scales live in one tape.** `a` through `d` are ratios, held at 65536
like every other fraction in the engine; `e` and `f` are distances, held in
layout units like every other distance. The alternative is to carry a
translation in fractions of a pixel, which either loses the sub-unit or
overflows a page. The asymmetry shows up in exactly one place — composing,
where the four ratios come back down by 65536 and the two distances come down
by 65536 *and then add the second matrix's own distance, which does not*.

## What is recorded is where the corners went

Not the matrix Chrome wrote. §3's model is a statement about points —
*"post-multiply the transformation matrix TM of the element by p local"* — and
how a browser factored the matrix on the way is its own business.

It factors them differently for a scale, as it happens. **Every `scale()` case
came back with nothing filled on the first run**: Chrome draws most transformed
boxes inline under a `cm`, but a scale makes it emit `/X4 Do` against a *form
XObject* whose own `/Matrix` carries the scaling. The corpus reader follows
`Do` and composes the form's matrix, and then all twenty-six cases read the
same way. Recording corner positions rather than matrices is what makes that a
detail of the reader instead of a difference in the answer.

## The corpus is its own source of truth

Each case is a list of operations in the units nome works in — lengths in
64ths of a pixel, ratios at 65536, angles in 64ths of a degree — and **the CSS
handed to Chrome is derived from those numbers**, so the two halves cannot
drift apart. There is one deliberate exception: `translate-percent` carries a
`css` override, because what a percentage resolves against is a question about
used values rather than about matrices, and the corpus records that Chrome
resolves `25%` of a 160px box to 40px.

## Rounding by adding a half is wrong for negatives

The first draft brought every product down by 65536 with `(v + 32768) / 65536`.
That rounds up for a positive number and up *towards zero* for a negative one,
so `round(-1 × 65536)` came out `0`: **the identity matrix moved −1 to 0**, and
a box straddling the origin came back a unit narrower on one side. The identity
law caught it — 585 points out of one sweep — and it is now folded through the
sign first, half away from zero, matching `nome.lu`'s own `round-div` so the
engine leans one way everywhere.

Fixing it also tightened the agreement with Chrome from three layout units to
**one**.

The mutation that only *half* fixed it — rounding negatives and truncating
positives — survived everything above, because every tolerance here is wider
than the unit it loses. What catches it is a law rather than a bound: **a
linear map has no preferred side**, so a matrix with no translation in it
takes `-p` exactly where it takes `p` and back again. An arithmetic that
leaned one way for a positive number and another for a negative one would
quietly make a rotated box a unit wider on one side of the origin than the
other. Half away from zero is what makes the map odd, and that is the only
law here that can tell it from truncation.

## What a browser cannot be asked

* **Composing is doing one and then the other.** The law the whole module rests
  on: the matrix for `m then n` maps a point where `n` maps where `m` put it,
  within two units — going through the point loses the sub-unit once more than
  going through the matrix.
* **The origin is a point that does not move**, which is all
  `transform-origin` means, and the four ratios come through a
  `tf-around` untouched — where the origin sits cannot change what a matrix
  does to a *direction*. That is also why the sandwich is computed directly
  rather than as three matrices: twelve of the multiplications are known in
  advance to cancel, and composing them would need two scratch tapes.
* **§9.2's derived functions are the primitives with a neutral argument.**
  `translateX` is `translate` with a zero and `scaleX` is `scale` with a one,
  which is why they are not written out.
* **A short tape is not a matrix.** Every entry point reads six cells, so every
  one of them says so rather than reading past the end — and the one that
  merely returned early, leaving a stale matrix in its output, was found by
  asking.

## The tangent

§14 writes a skew with `tan(alpha)` off the diagonal, and that is the only
place the engine needs a tangent, so `tg-tan` lives in `nome.trig` (sine over
cosine, which is what a tangent *is* and so cannot disagree with either) and
its laws are gated here, beside its only caller.

**A tangent has no bound**, so its tolerance is relative: a degree short of the
quarter turn it is already sixty, and a thousandth of *one* there is not the
same question as a thousandth at forty-five degrees. Within 0.00067 of itself
across the range. At the quarter turn exactly it has no value, and the answer
is the top of the type signed the way the approach was — a skew of ninety
degrees flattens a box to a line, which is a real thing to ask for and a real
thing to draw nothing for.

## What is not here

* **3D and flattened 3D** (css-transforms-2), which is the next step: a 4x4
  matrix, `perspective`, and the flattening a print backend has to do.
* **`transform-box`**, which chooses the reference box a percentage origin
  resolves against — a question about used values, like the percentages
  themselves.
* **Where a transform puts a box for layout purposes** (it does not; §3 is
  about rendering), and the painting, which is the display list's.

(D413.)
