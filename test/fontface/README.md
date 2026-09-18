# The `src` descriptor

```css
@font-face {
  src: local("Acme"),
       url(acme.woff2) format("woff2") tech(variations),
       url(acme.ttf);
}
```

A comma-separated list of sources, tried in order until one loads. Each is
either a `local()` naming a face the host might already have, or a `url()` with
optional `format()` and `tech()` hints.

`bb fontface` exits non-zero on any failure. 18 cases.

A row is written as `kind text format tech ok` per source, so it reads as what
the parser answered rather than as a prose summary:

```json
{ "name": "a list is in written order",
  "css": "src: local(\"A\"), url(b.woff2) format(woff2), url(c.ttf)",
  "want": ["local A - 0 1", "url b.woff2 woff2 0 1", "url c.ttf - 0 1"] }
```

## The bug that had to be fixed first

**Every `@font-face` in every stylesheet nome had ever parsed was empty.**

`values/decl-keeps` kept a declaration if it was a custom property, dropped it
if its name had no row in the property table, and checked it against the
grammar otherwise. `src` has no row — it is not a property, it is a
*descriptor* — so it was read as an unknown property and dropped. So were
`unicode-range`, `ascent-override`, `size-adjust`, `system`, `inherits`, and
every other descriptor in CSS.

The rule now is the owner rule's kind and nothing finer: **a declaration inside
an at-rule is a descriptor**. Every at-rule in CSS whose body is declarations
carries descriptors, and a style rule nested inside `@media` is still
`rk-style`, so its declarations are still properties. Which descriptor grammar
applies is the at-rule's own question, which nome does not ask yet — so this is
the same *cannot say is kept* rule the file already had, reached one step
earlier.

The identity gate caught the change: `test/ir/sheet.ir` moved by two cells, the
`@font-face` rule's last declaration going from 5 to 6 and declaration 5
gaining a link to 6. The fixture had recorded the bug.

## The hints are for pruning *before* the fetch

That is the whole reason `format()` and `tech()` exist: `url(a.woff2)
format("woff2")` may be skipped **without downloading it** by an engine that
cannot unwrap WOFF2. So getting the list right decides whether a font is
fetched that cannot be used.

Which is why `an unrecognised format is recorded, not dropped`. CSS Fonts says
a `format()` naming something unrecognised makes that source invalid — but
"unrecognised" is the *caller's* word, not this parser's, and it changes:
P2.21b is where WOFF2 arrives. `ff-src` records which format was named and
`format-code` answers a code; what to do about it is the caller's.

`every format name` walks all seven, and `woff and woff2 are told apart by
length` is there because the comparison is by length plus the first four code
points — enough to separate every format name, and one fewer chance to mistype
`embedded-opentype` than spelling all seventeen of it. Which is not
hypothetical: the first version had it as sixteen.

## Both spellings, and both cases

`a url with a format string` and `a url with a bare format keyword` are the two
spellings CSS Fonts 3 and 4 allow, and neither is more correct. `format is case
insensitive` and `the function name is case insensitive` are the folding —
`LOCAL("A")` is a local source.

`a comma inside a local does not split the list` is why a function is skipped
whole rather than scanned token by token. `local("A, B")` is one source.

## Errors are per source

CSS Fonts 4 skips a component that does not parse rather than invalidating the
whole descriptor, so `sf-ok` is recorded per row. `a bare keyword where a
source goes is an error` and `and only for that source` are the pair: the
second has a good `url()` after the bad component and expects it to survive.

`two urls in one source is an error for that source` keeps the **first** url
and marks the row bad, so a caller reporting the error can still say which url
it was about.

## What it does not cover

- **Everything else in an `@font-face`**: `font-family`, `unicode-range`,
  `font-weight`/`style`/`stretch` ranges, `font-display`, the override
  descriptors. P2.21c.
- **Actually fetching anything.** This is the descriptor taken apart; the
  fetch is P2.20's and the unwrapping is P2.21b's.
- **`tech()`'s argument.** It is recorded as present or absent and not as
  which technology, because nothing yet decides anything by it.
