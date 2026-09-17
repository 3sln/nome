# Pixels

**The first gate that goes end to end.** Everything before it tests one stage:
the tokenizer against a token list, the cascade against a winning declaration,
the resolver against a specified value. This one parses a document, parses
stylesheets, expands shorthands, cascades every element, resolves the specified
value, builds a length context from the element's own computed font size, and
prints **a number of pixels**. Anything wrong anywhere in that chain shows up
here as the wrong number.

```json
{ "name": "font-size chains down the tree",
  "html": "<html><body><div id=a><div id=b><p id=c>t</p></div></div></body></html>",
  "sheets": [{ "css": "#a { font-size: 10px } #b { font-size: 2em } #c { font-size: 2em; width: 1em }",
               "origin": "author", "ctx": 0 }],
  "on": "c", "vw": 51200, "vh": 38400, "want": { "width": "40.000px" } }
```

`bb absolute` exits non-zero on any failure. 30 cases, 33 assertions.

The viewport is in **1/64 of a pixel**, which is the engine's unit throughout,
so `51200` is 800px. Answers are printed to three decimal places — enough to
tell 1/64 (`0.016`) from 1/32 (`0.031`), and so enough to catch a rounding that
went the wrong way, without printing a resolution the engine does not have.

## Absolute units, which are ratios and nothing else

`an inch is ninety six pixels`, `and so is two point five four centimetres`,
and `a point is four thirds of a pixel` — the last printing `1.328px`, which is
85/64 rather than 85.33/64, because the unit is a sixty-fourth and the gate
says so rather than hiding it.

## The font-relative units, and the three with a stated fallback

`ex is half an em when there is no font to ask`, `ch is half an em for the same
reason` and `ic is one em for the same reason`. Those three ratios are not
guesses: CSS Values 4 states each of them for exactly the case where there is
no font to measure, and `cssvalues/ctx-fill` derives them so that every caller
derives them identically.

`cap` and `lh` are **not** derived, and that is the difference worth noting.
The spec's fallback for `cap` is the font's *ascent*, which is a metric rather
than a ratio, and `lh` is the computed `line-height`, which is a cascade
answer. Both are parameters; a caller with neither passes zero and gets a
visibly wrong answer rather than an invisibly guessed one.

## Font size comes first, and it comes top-down

`font-size: 2em` is twice the **parent's** computed font size and
`font-size: 150%` is one and a half times it, so an element's own size is not
knowable until its ancestors' are. Four rows are about nothing else:
`em is against the element's own font size`, `em uses an inherited font size`,
`font-size in em is against the parent's`,
`font-size in percent is against the parent's`, and
`font-size chains down the tree`.

That loop is the **host's**, for the reason D190 gives about the expansion
loop: kin owns what to do with one declaration's tokens and cannot hold a
collection of sheets to walk between, because the cascade's winner names a
sheet and a sheet is its own set of arenas. So `cssvalues/abs-length` takes a
**token range** rather than a declaration index, and the harness walks the
document in order asking for each element's size against its parent's.

`rem is against the root, not the element` is the row that keeps the two
apart: the element's font size is 32px and the answer is 32px, not 64px.

## A declaration is computed where it was *written*

`an inherited length was computed WHERE IT WAS WRITTEN` and
`and the same declaration on the element uses the element's em` are one
question from both sides, and they found a design error before the corpus was
finished.

Inheritance passes the **computed** value. With
`#a { font-size: 10px; letter-spacing: 1em }` and a `#c` whose font size is
20px, `#c`'s letter-spacing is **10px** — the `1em` was resolved at `#a`, where
it was written. The obvious implementation resolves the winning declaration in
the *asking* element's context and answers 20px.

The fix needed nothing remembered: the style arena row already names the
element it was found on, so the context is looked up by that rather than by the
element being asked about. `a length behind inherit computes at the parent` is
the same rule reached through an explicit `inherit`, and both rows go red
against the obvious version.

## `calc()` and percentages

`calc mixes units` and `calc multiplies by a number` go through the same door a
plain `10px` does — `parse-math-range` compiles a bare dimension to one
literal, so there is no branch for the easy case and therefore no second place
for the easy case to be got wrong.

`a percentage needs a basis` expects `?no length`, which is the honest answer
rather than a failure: a percentage on `width` resolves against the containing
block, which is a *layout* question. The context carries a basis and a flag
saying whether it is known; with no basis the program is unresolvable and the
gate prints that. `and resolves against one when there is` supplies a basis of
200px and gets `110.000px` from `calc(50% + 10px)`.

## The rest of the chain, still visible

`a shorthand's longhands compute too` computes all four sides of
`margin: 2em 3em` at a 10px font size, so it exercises the shape rule, the
splice, the cascade and the length context in one row.
`the cascade still decides which declaration is computed` puts an `!important`
rule against an id selector. `a property with no declaration is initial`
expects `?initial`, because the initial value of `height` is a keyword rather
than a length and this gate deliberately does not pretend otherwise.

## What it does not cover

- **`font-size` keywords.** `medium`, `larger`, `xx-small` and the rest scale
  against a table in CSS Fonts, and nothing here reads it yet — a case asking
  for `font-size: large` would answer `?no length`. Named in the roadmap.
- **Keyword computed values.** `display: block` computes to `block`; this gate
  only computes lengths and numbers, and prints `?no length` for anything
  else. Colours already parse to an absolute form in `cssvalues` and are not
  joined up here.
- **Percentages that stay percentages.** A computed `width: 50%` *is* `50%` in
  CSS — it is the used value that resolves it. This gate treats a percentage
  as computable when a basis is supplied, which is the used-value question
  asked early; it is the right number for the wrong stage, and the stage
  boundary is P2.20's.
- **Font metrics**, so `cap` and `lh` are zero and anything measured in them
  is zero.
