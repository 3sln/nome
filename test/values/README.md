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
the grammars come from does not always agree with the corpus. **1603 of 1706,
94.0%.**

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
2. **The data.** mdn/data's grammars are curated and lag the specs in places:
   `align-items: flow-start` is valid per WPT and absent from the grammar,
   `align-items: anchor-center` is the reverse, `column-gap`'s `[0,∞]` bound is
   missing, and `rgb( <number>#{3} , <alpha-value>? )` makes the comma
   mandatory where the spec brackets it with the alpha. Moving the SYNTAXES to
   w3c/webref — which is generated from the specs — while keeping mdn for the
   longhand mapping is in the roadmap, and is the fix for all of these at once.
