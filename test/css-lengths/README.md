# CSS length corpora

Two files from [web-platform-tests](https://github.com/web-platform-tests/wpt),
`css/css-values/`, vendored verbatim, with WPT's licence beside them.

| file | what it asserts |
| --- | --- |
| `viewport-units-compute.html` | what a viewport-relative value computes to in a 200×100 viewport, as `test_computed_value('100vw', '200px')` |
| `absolute-length-units-001.html` | that seven pairs of absolute lengths are equal, chaining `px`, `cm`, `mm`, `Q`, `in`, `pc` and `pt` |
| `minmax-length-computed.html` | that eighty pairs have the same used value, covering `min()`, `max()`, nesting, and `calc()` over both |

`extract.py` reads what each one asserts and writes `lengths.json`, which is
what the harness scores. The files stay third-party and unedited; what nome is
measured against is derived by a script somebody can read — the same
arrangement `test/selectors/extract.mjs` makes, for the same reason.

## What the harness normalises, stated rather than assumed

* **The expected side of a computed row is parsed by the harness's own
  language, not by nome.** Scoring nome's parse against nome's parse would let
  a bug in it cancel itself out.
* **The font metrics are the harness's, not the corpus's**, and they have to
  be: `min(1ex, 2ex)` says nothing about what an ex is. They are set to
  plausible fractions of the font size. Every row that uses them compares like
  with like, so no choice of value can make a row pass or fail — only a choice
  of *zero* could, by making both sides zero, which is why they are not zero.
  The font size itself is the corpus's own: it is declared in the markup and
  changed twice by a line of script, and each row carries the size in force
  where it was written.
* **`vi` and `vb` are resolved as though `writing-mode` were `horizontal-tb`**,
  which is what the corpus's own document is. The kin function takes the
  writing mode as an argument; the harness passes the corpus's.
* **The equality rows are scored as equalities**, because that is all the file
  claims. It never says what `2.54cm` is — only that it is whatever `96px` is.
  That is still the only oracle here that pins the physical units to the pixel,
  and it pins them as a chain rather than one at a time.

`exclusions.txt` names the rows this harness cannot answer and why. It is
empty: every row in all three files is scored.

## Why not more of WPT's css-values

Nearly everything else in that directory asserts through `getComputedStyle`,
which needs the cascade and a layout — neither of which exists yet. Those tests
become available as evidence at P2.17, not before, and vendoring them now would
mean vendoring a corpus that could only be excluded.
