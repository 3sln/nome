# Line boxes

How tall a line is, and where its baseline sits. P3.11c.

`bb linebox` exits non-zero on any failure. **CSS 2.1 §10.8 is the oracle and
it is vendored**, so the corpus can cite it by sentence rather than by memory.

| file | sha256 |
| --- | --- |
| `css2-visudet.html` | `12e8bc0e6b7c96d81c85f40690f296333342c0babe26ecee1fbf8a1fbd7f3834` |

## The height is not the tallest box

> The line box height is the distance between the uppermost box top and the
> lowermost box bottom.

That sentence is the whole of §10.8's first paragraph and it is easy to read
past. It is not the maximum of the box heights: **two boxes of the same height
at different offsets make a taller line than either**, because one reaches
higher and the other reaches lower. The corpus has that case, with two
identical boxes raised and lowered by the same amount making a line half as
tall again as either.

## A and D are the font's, not the glyphs'

> Note that these are metrics of the font as a whole and need not correspond
> to the ascender and descender of any individual glyph.

The obvious implementation measures the ink and gets a line whose height
depends on whether the text happens to have a `g` in it. §10.8.1 says this
twice, in different words, which is usually a sign that implementations got it
wrong.

## The leading is split in half and may be negative

`L = line-height − AD`, half above and half below, and the spec adds `Note. L
may be negative` — a `line-height` smaller than the text is legal and
ordinary, it is how a heading is tightened. With a negative leading the box is
**shorter than its own text** and the descender hangs out of the line box
entirely, which the corpus has as its own case.

**An odd leading cannot be split evenly**, and §10.8.1 says the inline box is
*exactly* `line-height` tall. So `D'` is computed as `line-height − A'` rather
than as `D + L/2`: two independent halves of an odd leading do not add up to
it, and a line box one unit short of its own line-height is a line box that
drifts down the page. A mutation said so — it survived a corpus whose every
leading happened to be even.

## `text-top` names two different boxes

> Align the top of the box with the top of the parent's content area.

The *box* is the one whose height is `line-height` — A' above the baseline —
and the parent's *content area* is A above the parent's baseline. Those are
different boxes as soon as either has leading, and a corpus where every
`text-top` box had zero leading could not tell them apart. It now has one with
200 units of it.

## `top` and `bottom` are the undefined ones

> In case they are aligned 'top' or 'bottom', they must be aligned so as to
> minimize the line box height. If such boxes are tall enough, there are
> multiple solutions and CSS 2.1 does not define the position of the line
> box's baseline.

So the choice is stated rather than discovered: a `top` box takes its extra
room from **below** the baseline and a `bottom` box from **above**, in that
order. A `top` box therefore grows the line without moving the baseline, and a
`bottom` box moves it down. That is what browsers do, and — more to the point
for this project — it is a function of the input, which SPEC §7 requires and
the specification does not supply.

## Thirteen mutations, none surviving

Two survived the first pass and both were corpus holes rather than defects:
every leading in the corpus was even, and every `text-top` box had none. The
cases that close them are the two described above. That is the usual shape of
a survivor (D276).
