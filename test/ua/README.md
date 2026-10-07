# HTML's user-agent stylesheet

`display`'s initial value is `inline`. A document cascaded against no
user-agent sheet is therefore a document with no blocks in it: `<head>`
renders, `<div>` is inline, `<li>` is not a list item, and the box tree is
one long run of text. Every other gap in this engine makes an answer worse;
this one made it meaningless, which is why the roadmap put it first in P3.

`bb ua` exits non-zero on any failure. 25 cases and 10 accounted deferrals.

## Where the sheet comes from

`rendering.html` is HTML's rendering section as published, vendored verbatim
— Living Standard, last updated 17 September 2026,
`https://html.spec.whatwg.org/multipage/rendering.html`,
`sha256 e675ef60799defbf3e1b59c3a5e38286977b20811f45a3645ac0adbf0162c110`.

`kin/scripts/uasheet.py` turns it into `kin/uasheet.kin`, a byte table, and
`bb tables` proves the committed table is what the vendored page says. The
bytes live in kin rather than in four host files for the reason every table
here lives in kin: `bb identity` can only say the four cascades agree if the
four are cascading the same sheet.

## Which blocks, and why not the others

The section's CSS lives in `<pre><code class=css>` blocks and nowhere else,
so extraction is one regex. What is not one regex is which of the 38 blocks
belong in a sheet every document gets — the section holds six kinds of CSS:

| kind | blocks | what it is |
| --- | --- | --- |
| `ua` | 19 | the sheet |
| `hints` | 6 | **taken**, at the author origin — see below |
| `quirks` | 5 | **taken**, as a second sheet — see below |
| `select` | 6 | scoped to `<select>`'s user-agent shadow tree, and conditional on an appearance mode |
| `shadow` | 1 | `<details>`'s user-agent shadow tree |
| `encoding` | 1 | **taken**, on `Config.Encoding` — see below |

And a seventh kind that is not a spec block at all: three rules appended to
the `ua` sheet, written by hand in `uasheet.py` rather than extracted. 15.3.5's
own `dir`-attribute rules use `:dir()`, which nome does not parse (still on
the `unparsed` list below), so the whole rule is invalid and `direction`
never moves for a `dir` attribute — `<p dir=rtl>` stayed `ltr`. The
supplement reads the literal attribute VALUE instead: `[dir=ltr i]`/
`[dir=rtl i]` set `direction` directly, and `[dir=auto i]` sets
`unicode-bidi: plaintext` (HTML's own documented approximation — the P2/P3
strong-character scan `plaintext` already runs per paragraph, D1020/D1022,
IS the directionality algorithm `:dir()` itself would otherwise run). D1024.

Each deferral has a cause readable off the code:

- **hints — TAKEN.** This entry used to say there was no attribute-to-hint
  mapping anywhere in `kin/`, that it was a mechanism and not a sheet, and
  that it belonged with the other mechanisms. All three were wrong. The six
  blocks are ordinary attribute selectors — `pre[wrap]`, `br[clear=left i]`,
  `table[align=right i]` — which nome's matcher has always handled; what made
  them different was the **cascade position**. HTML says which:
  *"the author-level zero-specificity presentational hints part of the CSS
  cascade"*, and both halves are expressible in CSS. Author-level is an origin
  the cascade already has; zero-specificity is `:where()`, which takes nothing.
  So the generator wraps every hint selector and the host adds the sheet at the
  author origin before any author sheet — 7527 bytes, no cascade machinery.
  `bb engine` gates that an author rule beats a hint, that a specificity-zero
  author rule does too, and that a **user** sheet does not.
- **encoding — TAKEN.** The block applies when the document's character
  encoding is ISO-8859-8, which is visual-order Hebrew. nome never sees the
  bytes — by the time a document reaches `Expand` it is already text — so it
  cannot sniff a `<meta charset>` or a BOM, and the encoding is the embedder's
  to state: `Config.Encoding`. The canonical name and not a label, because
  resolving `visual` or `iso-ir-138` to it is a table that belongs with
  whoever decoded. `bb engine` gates all four.
- **quirks — TAKEN.** `nome.tree` decides the document's quirks mode into
  `st-doc-quirks`, a **parser state cell**, and the arena that holds it is one
  `tree/build` already fills for its caller. Every caller handed it a fresh
  one and dropped it; keeping it is the whole of what was missing, and no node
  field was needed. The five blocks are 578 bytes and go out as a second
  sheet, which a host adds at the same origin when the document is in quirks
  mode. `bb engine` gates all five. The paragraph below is what the entry used
  to say, kept because the reasoning it gives is the one that turned out to be
  wrong: no node field preserves it, so
  nothing downstream can ask. The roadmap has the item; the sheet is ready
  the day the answer survives parsing.
- **select** and **shadow.** nome attaches no user-agent shadow trees;
  `nome.slots` serves author roots. `appearance`'s values name platform
  widgets besides.
- **encoding.** nome records a document's character encoding nowhere —
  `encoding` in `nome.tree` is MathML's attribute on `annotation-xml`.

**The generator walks a LOCKSTEP TABLE**, one row per block in document
order, each row a phrase that must appear in the prose introducing that
block. A block inserted, removed or reworded anywhere fails the generator by
name and line. The alternative is a default, and a default is what swept the
ISO-8859-8 rules into the first draft of this sheet: `unicode-bidi:
bidi-override` on `*|*`, in a sheet meant for every document. **A conditional
sheet that loses its condition is worse than a missing one**, and it looks
exactly like a working one.

**Every block repeats `@namespace "http://www.w3.org/1999/xhtml";`** so that
it can stand alone in the spec. One sheet needs it once; keeping nineteen
would report eighteen dropped at-rules the spec never wrote.

## What the gate checks

**The shape**, printed every run: the sheet's size, its rule and declaration
counts, and how many of its style rules carry a selector nome could not
compile. 10312 bytes, 131 rules, 128 of them style rules, 10 unparsed, 191
declarations -- the last 3 style rules and 3 declarations are nome's own
supplement for the `dir` attribute (see "Which blocks, and why not the
others", below), not from the spec's own blocks.

A style rule nome could not compile a selector for has `rf-sel` of -1 and
`cc-collect` skips it, which is what CSS says to do with a rule anywhere — an
invalid selector invalidates its rule, and a sheet from the spec gets no
privilege over a sheet from an embedder. So the count of those rules is the
distance between this engine and the spec's sheet, and it is printed rather
than believed.

**Both directions are checked.** An unparsed selector the corpus does not
list is a new gap and fails; a listed selector that parses is a deferral that
has been fixed and also fails, so that the list cannot outlive its causes.

**The cascade**: twenty-two documents built from a default config, each row
every element's computed value for one property. That is the plumbing
question — a sheet that did not arrive looks exactly like a sheet that
arrived and said nothing — and the property is `display` for most of them,
because `display`'s absence is the loudest.

**Two rows are about the sheet's ORIGIN and not its content**, and they exist
because a gate without them cannot tell a user-agent sheet from an author
sheet that happens to come first: every rule in it wins against nothing
either way. The sheet says `marquee { overflow: hidden !important }`, an
author says `marquee { overflow: visible !important }`, and only the origin
decides — user-agent important beats author important, so `hidden` wins.
Moving the sheet to the author origin flips it, which is exactly the mutation
the row is for.

## Heading levels, which are the sheet's own arithmetic

`:heading` and `:heading(<level>#)` are Selectors 5 §8; the LEVEL is HTML's,
and it is not the digit in the name. `getting an element's computed heading
level` is the digit in `h1`–`h6` plus `getting an element's computed heading
offset` — a walk of the inclusive ancestors adding each `headingoffset` and
stopping at the first `headingreset` — clamped to nine. An element that is
not one of those six has no level at all, which `heading-level` answers as 0,
and a level is never 0, so `:heading` and `:heading(n)` are both false for it
without a case of their own.

Six cases read `font-size`, because the sheet's own rules are the readout:
`:heading(1)` sets `2.00em`, `:heading(2)` `1.50em`, down to
`:heading(6, 7, 8, 9)` at `0.67em`. So the level a document computes comes
back as a length, through the sheet, and the whole path is under test at
once:

| markup | level | `font-size` |
| --- | --- | --- |
| `<h2>` | 2 | `1.50em` |
| `<article headingoffset=1><h1>` | 2 | `1.50em` |
| `<article headingoffset=1><section headingoffset=1><h1>` | 3 | `1.17em` |
| `<article headingoffset=1><div headingreset><h1>` | 1 | `2.00em` |
| `<div headingoffset=8><h6>` | 9 (from 14) | `0.67em` |
| `<article headingoffset=x><h1>` | 1 | `2.00em` |

The clamp row is the one worth reading twice: without the clamp the level is
14, which `:heading(6, 7, 8, 9)` does not list, so the `<h6>` would come back
`medium` and not `0.67em`. The row proves the clamp rather than merely
agreeing with it.

**The shadow boundary needs no case.** HTML says to step from a node whose
parent is a shadow root to that root's *host*; in this arena a shadow root's
parent IS its host, so a plain parent walk crosses the boundary already and
the root contributes nothing because it is not an element.

## What this found

Three things, none of them about the sheet.

**`:is(table, thead, tbody, tfoot, tr) > form` beat an author's
`table > form`** whichever order the two were written in. A functional
pseudo's argument is compiled inline after its length and the specificity
walk stopped at an `op-end`, so it counted everything after the pseudo twice
— see `test/selectors/README.md`. The sheet is full of that shape and
§17's own examples have none of it.

**`<dl><dt>t</dt><dd>d</dd></dl>` lost its `<dd>`.** nome had a handler for
`</li>` and none for `</dd>` and `</dt>`, so those two fell through to the
generic special-element branch, which generates implied end tags with a `but`
of -1 — and `dd` and `dt` are themselves implied-end-tag elements, so `</dt>`
popped the `dt` and then asked `pop-through` for a `dt` that was no longer
there. That emptied the stack down past the `dl`.

`<dl><dt>t<dd>d` was always right, because an implied end goes through
`close-list-item`, which passes the right `but`. That is why no fixture caught
it: 1960 WPT tree-construction rows and 7021 html5lib tokenizer rows, and the
shape that breaks is the one a person writes by hand.

**An engine-gate fixture had recorded the sheet's absence as a fact.** It
asked for a `<p>`'s `display` and wanted `inline`, which was the right answer
only while nothing declared one. It asks for `visibility` now — a property
the sheet does not mention on a `p` — so it asks what it meant to ask.

## What it does not cover

- **What most of the declarations mean.** `bb ua` reads `display`,
  `font-size` and `overflow`, because those are the ones something
  downstream consumes or the ones that read a level back. The sheet carries
  182 declarations and the box tree reads about twenty.
- **The quirks sheet, the hints and the shadow sheets**, above.
- **`@media (scripting)`**, which the sheet uses to hide `<noscript>`. SPEC
  4 has no script, so the condition is false and `<noscript>` renders — which
  is what the spec asks of a user agent that does not script.
