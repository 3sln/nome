# Media query corpora

Two vendored files, and neither is nome's.

| file | from | what it is |
| --- | --- | --- |
| `test_media_queries.html` | [web-platform-tests](https://github.com/web-platform-tests/wpt), `css/mediaqueries/` | the self-contained media-query suite, verbatim |
| `mediaqueries-5.json` | [w3c/webref](https://github.com/w3c/webref), `ed/css/` | Media Queries Level 5's own machine-readable descriptor list |

`extract.py` reads what the WPT file asserts and writes `queries.json`, which
is what the harness scores. `kin/scripts/mediafeatures.py` turns the webref
file into `kin/mediafeatures.kin` — **the feature table comes from the spec's
own machine-readable form**, not from a list typed alongside the
implementation, which is the argument every other table in this project makes.

## What the corpus asserts, and what each half proves

* **parseable / not-parseable** — the query matches the grammar, or does not.
  No medium is involved; this is the grammar alone.
* **known / unknown** — the expression names a feature the engine recognises,
  with a value it accepts. The file asks it as `(e), not all and (e)`, which is
  only answerable with **three-valued logic**: an unknown feature's negation is
  unknown rather than true, so both halves are false exactly when the feature
  is unknown. With two-valued logic every unknown expression would look known.
* **apply / not-apply** — the query matches the medium the iframe is.

## What the harness normalises, stated rather than assumed

* **The medium is the harness's.** The file runs in a browser on a screen and
  nome's own medium is a page box. What is under test is the grammar and the
  evaluation, not which medium nome describes, so the harness describes the one
  the corpus was written against: a screen of the size the file sets, with
  ordinary values for everything else, and `scan` marked as not applying —
  which is a thing a medium can say, and which the corpus checks.
* **The viewport is tracked in order.** The file resizes its iframe as it runs,
  so each assertion carries the size in force where it was written — the same
  arrangement `test/css-lengths/extract.py` makes for a font size.
* **Assertions built inside a JavaScript loop, or written as template
  literals, are not extracted**, because the extractor does not run
  JavaScript. The count is printed on every run, so the gap is a number rather
  than a silence. It is a large number here — the file builds most of its
  width and height assertions in a loop — and what is left still covers the
  whole grammar, the three-valued logic and every feature the file names.

`exclusions.txt` names the rows this harness cannot answer and why.
