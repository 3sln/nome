# HTML's user-agent stylesheet

`display`'s initial value is `inline`. A document cascaded against no
user-agent sheet is therefore a document with no blocks in it: `<head>`
renders, `<div>` is inline, `<li>` is not a list item, and the box tree is
one long run of text. Every other gap in this engine makes an answer worse;
this one made it meaningless, which is why the roadmap put it first in P3.

`bb ua` exits non-zero on any failure. 13 cases and 19 accounted deferrals.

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
| `hints` | 6 | presentational hints — an attribute-to-declaration mapping per element, not a stylesheet |
| `quirks` | 5 | conditional on the document's quirks mode |
| `select` | 6 | scoped to `<select>`'s user-agent shadow tree, and conditional on an appearance mode |
| `shadow` | 1 | `<details>`'s user-agent shadow tree |
| `encoding` | 1 | conditional on the document's character encoding being ISO-8859-8 |

Each deferral has a cause readable off the code:

- **hints.** There is no attribute-to-hint mapping anywhere in `kin/`. It is
  a mechanism and not a sheet, and it belongs with the other mechanisms.
- **quirks.** `nome.tree` decides the document's quirks mode into
  `st-doc-quirks` — a **parser state cell**. No node field preserves it, so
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
compile. 10086 bytes, 122 rules, 119 of them style rules, 19 unparsed, 182
declarations.

A style rule nome could not compile a selector for has `rf-sel` of -1 and
`cc-collect` skips it, which is what CSS says to do with a rule anywhere — an
invalid selector invalidates its rule, and a sheet from the spec gets no
privilege over a sheet from an embedder. So the count of those rules is the
distance between this engine and the spec's sheet, and it is printed rather
than believed.

**Both directions are checked.** An unparsed selector the corpus does not
list is a new gap and fails; a listed selector that parses is a deferral that
has been fixed and also fails, so that the list cannot outlive its causes.

**The cascade**: thirteen documents built from a default config, each row
every element's computed `display`. That is the plumbing question — a sheet
that did not arrive looks exactly like a sheet that arrived and said nothing,
and `display` is the property whose absence is loudest.

## The one deferral that changes an ordinary document

`:heading`. It appears in `article, aside, :heading, hgroup, nav, section {
display: block }`, and because an invalid selector in a list invalidates the
whole list, `<section>`, `<article>`, `<aside>`, `<nav>` and `<hgroup>` lose
their `display: block` along with the headings. The corpus records that
plainly — `section=inline article=inline … h1=inline` — rather than leaving it
out, because a row that states the gap flips to `block` the day the gap
closes and a missing row does not.

Selectors 5 defines `:heading` and `:heading(<An+B>#)`; HTML defines the
level, as the digit in `h1`–`h6` plus a `headingoffset`/`headingreset`
ancestor walk, clamped to 9. `:heading(6, 7, 8, 9)` needs the list form,
which no op in `nome.selectors` has a shape for yet. P3.1 has the item.

The other seventeen are pseudo-classes and pseudo-elements a print engine
cannot answer at all — `:modal`, `:popover-open`, `:autofill`,
`:focus-visible`, `::backdrop`, `::file-selector-button` — plus `:dir()`,
which needs a directionality nome computes nowhere and which P3.6 is where it
would be computed. `unicode-bidi: isolate` is lost with it and nothing reads
`unicode-bidi` yet.

## What this found

`<dl><dt>t</dt><dd>d</dd></dl>` lost its `<dd>`. nome had a handler for
`</li>` and none for `</dd>` and `</dt>`, so those two fell through to the
generic special-element branch, which generates implied end tags with a `but`
of -1 — and `dd` and `dt` are themselves implied-end-tag elements, so `</dt>`
popped the `dt` and then asked `pop-through` for a `dt` that was no longer
there. That emptied the stack down past the `dl`.

`<dl><dt>t<dd>d` was always right, because an implied end goes through
`close-list-item`, which passes the right `but`. That is why no fixture caught
it: 1960 WPT tree-construction rows and 7021 html5lib tokenizer rows, and the
shape that breaks is the one a person writes by hand.

## What it does not cover

- **What the declarations mean.** `bb ua` reads `display` and no other
  property, because `display` is the only one anything downstream consumes
  yet. The sheet carries 182 declarations and the box tree reads about
  twenty of them.
- **The quirks sheet, the hints and the shadow sheets**, above.
- **`@media (scripting)`**, which the sheet uses to hide `<noscript>`. SPEC
  4 has no script, so the condition is false and `<noscript>` renders — which
  is what the spec asks of a user agent that does not script.
