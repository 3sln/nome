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

## NOT A GATE YET

On the terms P2.6e settled: the number is here so it cannot fall, and there is
no green light to claim because the terminals are not all written and the data
the grammars come from does not always agree with the corpus. **1645 of 1718,
95.8%.**

## What the harness counts separately, and why

* **`cannot say` (187 rows).** A grammar that reaches a terminal nome cannot
  decide — seven of the 25 are unchecked — answers neither valid nor invalid,
  and so does a value with `var()` in it, which CSS says is valid at parse time
  whatever it turns out to be. Scoring those either way would be a claim the
  engine cannot make.
* **Not extracted (887 assertions).** Built inside a JavaScript loop or written
  as a template literal, and the extractor does not run JavaScript.
* **Only the validity half of a valid row is scored.** `test_valid_value` also
  carries the value's canonical serialization, and nome has no serializer.

## Where the remaining failures are

Two kinds, and they want different work:

1. **The engine.** Terminals that are not written, and grammar constructs
   whose finer points are not enforced.
2. **The data.** The grammars now come from w3c/webref, which is generated
   from the specs, falling back to mdn/data where webref publishes no
   definition — 815 from webref, 18 from mdn. That fixed `rgb()`'s mandatory
   comma, `<line-width>`'s missing `[0,∞]` bound and a hundred and fifty
   properties that had been reading their CSS 2 grammar.

   **Neither source is always current.** `align-items: flow-start` is valid
   per the corpus and is in neither, and `<baseline-position>` is
   `[first | last]? && baseline` in this snapshot where the spec has since
   made it a juxtaposition — which is why `align-items: baseline last` is
   accepted here and rejected by a browser. Re-vendoring webref moves those;
   nothing in the engine does.
