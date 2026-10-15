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

`bb absolute` exits non-zero on any failure. 92 cases, 107 assertions.

The viewport is in **1/64 of a pixel**, which is the engine's unit throughout,
so `51200` is 800px. Answers are printed to three decimal places — enough to
tell 1/64 (`0.016`) from 1/32 (`0.031`), and so enough to catch a rounding that
went the wrong way, without printing a resolution the engine does not have.

## Absolute units, which are ratios and nothing else

`an inch is ninety six pixels`, `and so is two point five four centimetres`,
and `a point is four thirds of a pixel` — the last printing `1.328px`, which is
85/64 rather than 85.33/64, because the unit is a sixty-fourth and the gate
says so rather than hiding it.

## The font-relative units, measured in a real font

The bundled Liberation Sans Bold is loaded and every element measures in it.
Nothing here picks a font — there is no `font-family` matching and no font set
closure — so this is honestly a placeholder for P2.21a, and it is enough to
make `ex`, `ch`, `cap` and `lh` mean something.

| case | what it says |
| --- | --- |
| `ex is the font's x-height` | `sxHeight` 1082 at 20px is `10.562px` |
| `ch is the advance of the font's zero` | 1139 units, `11.125px` |
| `cap is the font's cap height` | `sCapHeight` 1409, `13.765px` |
| `lh is the font's own idea of a line` | ascent − descent + gap, `23.000px` |
| `rem is the root's font, not the element's` | measured at the root's size, in the root's face |

CSS Values 4 states a fallback for three of these — half an em for `ex` and
`ch`, one em for `ic` — and it states them for exactly one case: when the
metric *cannot be determined*. Five rows marked `"nofont": true` are that case,
and they exist because otherwise the ratios would never be exercised again:

| case | what it says |
| --- | --- |
| `with no font ex is half an em` | and `ch` likewise, and `ic` is one em |
| `with no font cap is zero, because it has no ratio to fall back to` | the spec's fallback for `cap` is the font's *ascent*, which is a metric and not a ratio |
| `and lh is zero for the same reason` | `lh` is the computed `line-height`, which no ratio supplies either |

The fallbacks are applied **per metric**, keyed off a metric of zero, which is
what the spec describes: a font that has `sCapHeight` but no `sxHeight` gets
the real number for one and the ratio for the other. An unfilled arena makes
every metric zero, so "no font" is not a special case in the code — it is the
same rule with nothing to read.

`ic falls back to one em when the font has no water ideograph` is the row that
found a bug. `cmap` answers **glyph 0** for a character a font does not have,
and glyph 0 is `.notdef`, which has a real advance — usually the width of the
missing-glyph box. Taking it made `ic` in a Latin font `15px` where CSS says
`20px`. Glyph 0 now reads as absent.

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

## The size keywords, which are a table nobody publishes

`font-size: large` is not a length and the math layer has nothing to say about
it, so `cssvalues/abs-font-size` is asked first and answers -1 for everything
that is not one of the ten — which makes the fall-through to `abs-length` the
whole of the other case.

| keyword | of medium | at a medium of 16px |
| --- | --- | --- |
| `xx-small` | 3/5 | 9.593px |
| `x-small` | 3/4 | 12.000px |
| `small` | 8/9 | 14.218px |
| `medium` | 1 | 16.000px |
| `large` | 6/5 | 19.203px |
| `x-large` | 3/2 | 24.000px |
| `xx-large` | 2 | 32.000px |
| `xxx-large` | 3 | 48.000px |
| `larger` | 6/5 **of the parent** | — |
| `smaller` | 5/6 **of the parent** | — |

**The table is typed, not generated, and that is a decision rather than an
oversight.** mdn/data and webref both publish the *grammar* — that
`<absolute-size>` is one of eight words — and neither publishes what the eight
words mean; there is no file to generate from. Eight rationals out of CSS
Fonts 4 §3.1, with a row apiece, is a table nobody has to maintain.

**And the spec's factors are not what a browser answers.** Every engine carries
its own integer table instead — 13px for `small` at a medium of 16, where 8/9
is 14.22 — and §3.1 says in as many words that a user agent *may* compute
differently to accommodate a minimum font size. So the browsers are choosing
and the spec is stating, which is D375's rule; what is implemented is the
stated table.

**Eight keywords are two words and a count of `x`s**, which is why the decoder
spells five names and not ten. The count is also what refuses the words that
are not there: `xxx-` only ever precedes `large` and `medium` takes no prefix,
so `xxx-small` and `x-medium` are refused without a list of refusals — and both
have a row, each landing on the parent's 10px because the declaration is
dropped. `a size keyword may be written with an escape` reads `\\78 -large` as
`x-large`, which is the same `name-cp` door `none` and `currentcolor` go
through.

Mutating `larger` and `smaller` to scale against *medium* rather than the
parent turns two rows red.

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

## Not a length is not nothing

A computed value is not always a number of pixels, and the gate now says so
in three more ways rather than printing `?no length` for all of them.

| case | what it says |
| --- | --- |
| `a keyword computes to itself` | `display: block` is `block` |
| `a keyword inherits` | and it travels the same walk a length does |
| `initial is the property table's value` | `display: initial` is `inline`, read out of the 495-row table |
| `revert crosses an origin on a keyword property` | the cascade's own machinery, seen from the other side |
| `a named colour reached through the cascade` | `red` is `rgb(255, 0, 0)` |
| `a colour inherits` | as a colour, not as text |
| `a colour keeps its alpha` | `rgb(0 128 0 / 0.5)` |
| `inherit on a colour` | a wide keyword and a colour in one answer |
| `a colour with no declaration is the property's initial` | which for `color` is `canvastext` |
| `a colour resolves against the element's OWN font size` | `rgb(calc(sign(1em - 10px) * 255), 0, 0)` at 20px is red |
| `and the same declaration under a smaller one answers differently` | and at 5px is black |

**The last two are the reason this is worth joining up.** `bb color` asks the
value layer about a bare string with a fixed sixteen-pixel context; only a
document has an element with a font size of its own, so only here can the
context a colour resolves against be *wrong*. The same declaration, two font
sizes, two answers.

**`?initial` became the initial value.** The gate used to print a placeholder
saying there was one; it now prints what the property table spells, so
`height` with no declaration is `auto` and the table is one more thing read
end to end.

**One serialiser, not two.** `kin/scripts/valuefmt.go` is shared by `bb color`,
`bb computed` and `bb absolute` — every rule about how a colour is written
(six significant digits, `none` for a missing component, the `/ a` that
disappears at an alpha of one) lives there once. Two copies would be a
difference in the harness able to look like a difference in the engine.

**And it widens what the gate can SAY without widening what it will accept.**
A value that is neither a length, a number, a colour nor a lone ident is
still `?no length`: `b.ident` takes one IDENT token and nothing else, so
`10px 20px` does not become text, and a corpus row cannot pass by echoing
what was written.

## `currentcolor`, where two specs disagree

CSS Color 3 made the *computed* value of `currentcolor` the computed value of
`color`. CSS Color 4 does not: "its used value is determined by resolving
color values", so it **computes to itself** and is resolved at used-value
time. The difference is observable, and it is which colour an inheriting child
resolves — its own or its parent's.

**Color 4 is the reading**, and `which-wide-on` is where it is written.

| case | what it says |
| --- | --- |
| `currentcolor on color itself is inherit` | the one case both specs agree on, and WPT's own row transcribed into a document |
| `currentcolor on color with nothing above it is the initial value` | the inherit walk runs to the top and lands on `canvastext` |
| `currentcolor on any other property computes to itself` | Color 4's rule, said out loud |
| `and an inheriting child keeps the keyword, not the parent's colour` | `#a { color: red; caret-color: currentcolor }` over a child with `color: blue` — Color 3 would have frozen red here |

`currentcolor` on `color` itself would be a definition of itself, which is why
both specs make it `inherit` — and answering `inherit` in `which-wide-on`,
rather than carrying a sixth keyword code, is that sentence said once: nothing
downstream learns a rule it could then get wrong. Mutating the property test
off turns two rows red.

**`test/color4` still defers its three `currentcolor` rows**, and that is the
right place for them to stay: the value layer has no document, so resolving
them there would be the harness applying the rule rather than the engine.
The rows are asked here instead.

## `var()`, computed rather than printed

`bb computed` prints the substituted *text*; this gate computes it, which is
the other half and the one that can be wrong. `width: var(--w)` is a number of
pixels here, and everything the length path already knows applies to the
result: a substituted `em` is the element's own em, a substitution inside a
`calc()` is arithmetic, and a substituted `font-size` feeds the top-down
chain that every other `em` depends on.

| case | what it says |
| --- | --- |
| `a substituted length computes to pixels` | the base case |
| `a substitution inside a calc` | `calc(var(--w) + 10px)` |
| `a custom property inherits and substitutes at the child` | the custom property is declared on an ancestor |
| `a substituted em is the ELEMENT'S em` | `--w: 2em` on `#a`, resolved where the `var()` was written |
| `a substituted font-size feeds the chain` | `font-size: var(--s)` then `width: 2em` |
| `a substituted colour resolves` | through the same door a written colour goes |
| `a substituted keyword computes to itself` | `display: var(--d)` |
| `a var() fallback is used when the property is missing` | `var(--nope, 7px)` |
| `a var() cycle is invalid at computed-value time` | `--a: var(--b); --b: var(--a)`, and the answer is `unset` |
| `a var() with no fallback and no property is invalid too` | the same |
| `a substituted value the property cannot take is unset` | the grammar re-check, whose rows are in `test/computed/README.md` |
| `and on an inherited property that is the parent's computed value` | an invalid `font-size: var(--s)` takes the parent's 30px, so `1em` is 30px |
| `a registered initial value computes to pixels` | `@property`'s `initial-value`, through the length path |
| `and inherits: false keeps an ancestor's value out` | the registered flag reaching the cascade |
| `while inherits: true lets it through` | and the same rule the other way |
| `a registered syntax refuses a value and the initial one computes` | `--w: red` under `<length>` gives the registered 6px |
| `and a value it describes goes through` | `--w: 2em` at a 20px font is 40px |

**Substitution is text surgery, and since D1106 it is kin's** (`nome.substitute`):
the cascade keeps every declaration's text as its sheet is handed in, so a
`var()` naming a property another sheet declared needs no second blob, and
`Bytes` is the buffer the surgery splices into. `kin/scripts/substitute.go` is
the Go resolver every host ran before that, kept as the REFERENCE: `bb
computed` holds `nome.substitute` to it on every element, property and
pseudo-element of its corpus, and this gate resolves through it because it
asks the one thing the engine does not do -- coerce a registered custom
property's value to an absolute length (D484) -- which is its `coerce`
parameter.

**A declaration with no `var()` keeps the sheet's own arenas**, which is both
cheaper and the proof that nothing changed for it: the substituted path
tokenizes a fresh string, and only a declaration that needed it takes it.

## A registered custom property computes to its syntax

css-properties-values-api makes the *computed* value of a registered custom
property depend on the syntax it registered: a `<length>` computes to an
**absolute** length, a `<custom-ident>` computes to itself. That matters
because inheritance and `var()` pass the computed value, so the same
declaration answers differently depending on whether anything registered it.

| case | what it says |
| --- | --- |
| `a registered length computes WHERE IT WAS WRITTEN` | `--w: 2em` under a 10px font is 20px wherever it is read |
| `and an UNREGISTERED one carries the text and resolves where it is read` | the same stylesheet without the `@property` is 40px |
| `a registered colour computes where it was written too` | a colour whose channel depends on `1em`, declared at 20px and read at 5px |
| `a registered number computes too` | `calc(1 + 2)` |
| `a registered colour computes to a colour` | `#0f0` |
| `a custom-ident computes to itself` | which is the rule for two of the fifteen types |
| `a registered angle computes where it was written` | `calc(45deg * sign(1em - 10px))` declared at a 20px font is 45deg |
| `and an unregistered angle resolves where it is read` | the same declaration read at 5px is -45deg |

**The first two rows are the whole point**, and they are the same stylesheet
with and without one `@property` rule. D209's principle — a declaration is
computed where it was *written* — reaches custom properties only through the
registration, because without one there is nothing to compute and the text
travels.

**It needs a length context, which is why this gate has it and `bb computed`
does not.** `bb computed` is the specified-value gate and has no font-size
chain, so it passes no coercion and sees the value as written; the one gate
that can compute a length is the one that checks this.

**Six of the fifteen types are coerced** — `<length>`,
`<length-percentage>`, `<number>`, `<integer>`, `<angle>` and `<color>` — and
the rest are left as specified. That is *correct* for `<custom-ident>` and `<string>`,
and a stated gap for `<time>`, `<resolution>`, `<image>`, `<url>` and the two
transform types. Answering `?no length` inside a substitution
would be worse than leaving the text alone.

**The gate prints an angle now**, for the same reason it prints a number:
the math layer answers one, so a property that takes one is a property this
can be asked about. It is what makes a registered `<angle>` observable at all
— `hsl()` cannot take a `calc()` hue, so a colour is no use for looking at
one.

Turning the coercion off turns three rows red — and only two, which is the
honest measure: the coercion is observable exactly where a *relative* value is
involved.

## What it does not cover

- **Percentages that stay percentages.** A computed `width: 50%` *is* `50%` in
  CSS — it is the used value that resolves it. This gate treats a percentage
  as computable when a basis is supplied, which is the used-value question
  asked early; it is the right number for the wrong stage, and the stage
  boundary is P2.20's.
- **Choosing** a font. One face is loaded for every element; `font-family`
  matching and the font set closure are P2.20's and P2.21a's.
- **Vertical metrics**, so `ic` uses the horizontal advance of the water
  ideograph and there is no `vhea` to ask.
