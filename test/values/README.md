# Declaration validity

294 files from [web-platform-tests](https://github.com/web-platform-tests/wpt),
`css/<spec>/parsing/*-valid.html` and `*-invalid.html`, vendored verbatim.
Each asserts declaration validity and nothing else:

```js
test_valid_value("background-attachment", "scroll, fixed, local")
test_invalid_value("background-attachment", "auto")
```

which is exactly the question `nome.values` answers. `extract.py` writes them
out as `values.json`.

## A gate: 1688 of 1688

Every row the vendored spec data can answer is answered. The 42 it cannot are
excluded by name in `exclusions.txt`, each under a heading saying which
grammar is older than the test — `<self-position>` without `flow-start`,
`<baseline-position>` still written with `&&`, the two legacy `grid-*-gap`
aliases and `word-wrap`. **Re-vendoring `test/props/webref` moves those, and
nothing in the engine does**, which is why the headings name the grammar
rather than the value.

## What the harness counts separately, and why

* **`cannot say` (187 rows).** A grammar that reaches a terminal nome cannot
  decide — seven of the 25 are unchecked — answers neither valid nor invalid,
  and so does a value with `var()` in it, which CSS says is valid at parse time
  whatever it turns out to be. Scoring those either way would be a claim the
  engine cannot make.
* **Not extracted (883 assertions).** Built inside a JavaScript loop or written
  as a template literal, and the extractor does not run JavaScript.
* **Commented out.** WPT disables an assertion by commenting it out — the
  `css-box` `height` test has `// test_valid_value("height", "available")`
  beneath a note that the value left the spec — and those are dropped by the
  extractor rather than scored. A `//` counts only where it starts the
  statement, because `url(http://example.com)` is a value the corpus uses.
* **Only the validity half of a valid row is scored.** `test_valid_value` also
  carries the value's canonical serialization, and nome has no serializer.

## Where the grammars come from

w3c/webref, which is generated from the specs, falling back to mdn/data where
webref publishes no definition. That is what fixed `rgb()`'s mandatory comma,
`<line-width>`'s missing `[0,∞]` bound, and a hundred and fifty properties
that had been reading their CSS 2 grammar.

**Neither source is always current**, and the exclusions are what that costs.
