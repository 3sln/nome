# nome — ACCEPTANCE TESTING

How nome is proved correct, and specifically how it is compared against
Chromium without that comparison quietly becoming the definition of correct.

`SPEC.md` §9 names five gates. This document designs the two that need design:
the acceptance corpus, and the Chromium differential.

The first document-level implementation is `test/acceptance/` (D1131):
24 realistic documents, `bb acceptance` for offline live Chrome comparison,
`bb acceptance --verify` for committed compact Chrome references without
Chrome, and `bb acceptance-check` for nome render/content contracts, repeated
bytes and an eight-document four-host subset. The live differential is excluded
from `bb gates`; the self gate is included. References store compressed ink
metrics and extracted words instead of full PNGs to keep the repository small.
`test/acceptance/README.md` documents dependencies, thresholds and regeneration;
`docs/research/acceptance.md` records every current failure. D1205 adds
`bb reftest` and `bb wpt`: per-feature match references and a pinned static WPT
subset, four-host PDF identity, exact/documented-fuzzy page pixels and explicit
pass/fail/skip ratchets. See `docs/conformance.md`. B18 grew the WPT subset to
110 print-relevant cases and added three gates. `bb resvg` compares SVG input
with a pinned resvg-suite subset under one tolerance. `bb fragassert` checks
general fragment invariants (page range, PageOf, sizes, continuations, order,
off-page and child-in-parent) over the whole inventory, against a known-count
list. `bb conformsweep` runs veraPDF over every PDF/A and PDF/UA claim on 80
documents.

---

## 1. Three kinds of test, and why parity cannot be the only one

Chromium is the parity target for everything it implements. But nome
deliberately implements things Chromium does not — footnotes, running elements,
page floats, sheeting, the `-nome-` extensions (SPEC §6, §12.2) — and for those,
**a parity comparison is not merely unavailable, it is meaningless**.

The wrong response is to leave those features untested because the oracle cannot
reach them. So coverage is routed by kind:

| Kind | Compares | Oracle | Covers |
| --- | --- | --- | --- |
| **parity** | nome's pages against Chromium's | Chromium, offline | everything Chromium implements |
| **reftest** | nome against nome | the reference document | **everything, Chromium's gaps included** |
| **assertion** | the fragment tree against stated facts | the assertion | pagination, geometry, structure |

The middle row is the one that solves the problem. A reftest says *this document
and this reference document must render identically*, and both are rendered by
nome — so a footnote test is perfectly testable by writing a reference that
places the same marks by absolute positioning. **Chromium's gaps cost us the
parity oracle, not the coverage.**

Assertion tests carry the load where a picture is a bad oracle: "this document is
7 pages", "this row repeats on every page", "this break was taken before the
heading, not after". Fragmentation is mostly assertion-tested, because a raster
diff tells you *that* pagination changed and never *why*.

---

## 2. Declaring parity eligibility

Every test declares whether it is parity-eligible, and a test that is not
**must name the feature that excludes it**, from a closed vocabulary:

    <!--nome-test
      kind:        parity
      title:       flex items with percentage bases fragment across pages
    -->

    <!--nome-test
      kind:        reftest
      ref:         footnote-basic-ref.html
      no-parity:   gcpm-footnotes
      title:       a footnote moves to the page its call lands on
    -->

`no-parity` is **not a boolean and not free text**. It names an entry in
`test/exclusions.toml`:

    [gcpm-footnotes]
    reason  = "Chromium does not implement css-gcpm-3 footnotes"
    spec    = "https://www.w3.org/TR/css-gcpm-3/#footnotes"
    checked = "2026-09-16"
    chrome  = "140.0.7339.80"

Three things this buys that a boolean does not:

1. **The exclusion list is auditable.** "47 tests are excluded: 20 footnotes, 15
   running elements, 8 sheeting, 4 `-nome-` extensions" is a sentence somebody
   can act on. "47 tests are excluded" is not.
2. **It shrinks by one edit.** When Chrome ships footnotes, one entry is deleted
   and twenty tests become parity-eligible at once. Without the grouping, twenty
   files need finding and editing, which means it never happens.
3. **It is checkable.** A lint fails on an exclusion naming no entry, and on an
   entry no test uses — the second being how a stale exclusion is noticed.

A test with `no-parity` **must** have a `ref` or assertions. Excluding a test
from parity is not a way to stop testing it, and the lint enforces that.

---

## 3. The Chromium differential

### 3.1 Chromium is offline, and its output is committed

Per SPEC §9.3 Chromium is **never a runtime dependency**. The harness has two
modes:

    nome-test verify        no Chrome; compares against committed expectations
    nome-test regenerate    needs Chrome; rewrites expectations, for review

CI runs `verify`. `regenerate` is a human action whose diff is read, because
**the diff is the interesting artefact**: when a Chrome upgrade changes
expectations, that is Chrome changing behaviour, and it should be seen rather
than absorbed.

The Chrome version is pinned in `test/exclusions.toml`'s header and recorded in
every expectation file. An expectation generated by a different version than the
one pinned is a failure, not a warning.

### 3.2 Compare rendered pages, not PDF bytes

PDF bytes will never match and comparing PDF *structure* is brittle — object
numbering, stream compression and font subsetting all differ legitimately. So
both PDFs are rasterized and the images compared.

**The same rasterizer renders both.** Using pdfium for Chrome's output and
something else for nome's would measure the rasterizers. One rasterizer, one
resolution, one colour space, and the comparison is about the documents.

Comparison runs cheapest-first, because the cheap check catches the biggest
class of bug:

1. **Page count.** A pagination difference is the failure that matters most and
   it is one integer. Report it as a page-count mismatch and stop — a raster
   diff of misaligned pages produces noise that hides the cause.
2. **Per-page raster diff**, with a WPT-style fuzzy allowance: a maximum
   per-channel difference and a maximum number of differing pixels, both declared
   per test. Antialiasing and subpixel positioning differ legitimately; a
   half-pixel glyph shift is not a bug and a moved paragraph is.

        fuzzy: maxDifference=2, totalPixels=800

3. **Text extraction**, compared as a sequence. Catches the case a raster diff
   passes and should not: text drawn correctly but with the wrong `ToUnicode`
   mapping, so the page looks right and copies out as mojibake.

### 3.3 Fonts must be identical, or the diff is about fonts

This is the practical trap. Chrome resolves fonts through the system; nome
resolves through the font set closure (SPEC §2.1). If they pick different faces,
**every glyph differs and the diff is meaningless** — and worse, it is
meaningless in a way that looks like a real failure.

So the corpus bundles its fonts, every test references them through `@font-face`
with a corpus-relative URL, and no test names a system family. A lint rejects a
bare `font-family` that is not defined by an `@font-face` in the corpus. Chrome
is pointed at the same files.

### 3.4 How Chrome is driven

`Page.printToPDF` over CDP, headless, with the settings that make the comparison
fair rather than the defaults:

    preferCSSPageSize: true     honour @page rather than imposing Letter
    marginTop/Bottom/Left/Right: 0   @page margins are the document's business
    printBackground: true       backgrounds are content here, not ink-saving
    scale: 1

`--headless=new`, a fixed window size, `--force-device-scale-factor=1`,
`--disable-lcd-text` (subpixel antialiasing is a per-platform difference nothing
can match), and a fixed timezone and locale so date and number formatting do not
drift.

---

## 4. When nome and Chromium disagree

A parity failure has exactly three resolutions, and **raising the fuzz threshold
is not one of them.**

1. **nome is wrong.** Fix nome. The common case.
2. **Chromium is wrong**, measured against the spec text. Record a
   **divergence**: the test keeps its Chromium expectation *and* gains a
   `divergence` block naming the spec clause Chromium contradicts, plus nome's own
   expected output. The test then asserts *both* — that nome matches its own
   expectation, and that it differs from Chromium in the stated way. If Chrome
   later fixes the bug, the test fails, and that is the point: a divergence
   record that cannot notice its own obsolescence becomes a lie.
3. **Print semantics differ legitimately** — `position: fixed` repeating per page,
   a scrollbar gutter Chrome reserves and nome does not. Same treatment as (2),
   with the reason naming the print behaviour rather than a Chromium bug.

Loosening `fuzzy` is permitted only for antialiasing, and the commit that does it
says which glyphs and at what size. A threshold raised to make a failure go away
is a test deleted with extra steps.

---

## 5. Corpus layout

    test/
      corpus/
        <area>/<name>.html          the test, with its nome-test block
        <area>/<name>-ref.html      its reference, for a reftest
        <area>/<name>.expected/     committed expectations
          chrome-<version>/page-N.png
          nome/page-N.png           for reftests and divergences
          fragments.json            the fragment tree, for assertion tests
        fonts/                      bundled, referenced by every test
      exclusions.toml
      wpt/                          vendored subset + manifest of what and why
      documents/                    real-world documents, for benchmarks and
                                    the perceptual corpus

**Areas** mirror `ALGORITHMS.md`: `block`, `inline`, `float`, `flex`, `grid`,
`table`, `multicol`, `fragmentation`, `paged`, `gcpm`, `paint`, `pdf`,
`expansion`, `resources`.

---

## 6. The other gates

Designed in SPEC §9 and §10; noted here so the harness covers them in one place.

* **Cross-target identity.** The corpus is serialized `Document`s, not HTML
  (SPEC §2.1), so the gate takes no filesystem, no network and no agreement
  between four resolvers. A difference it reports is a difference in nome.
* **Determinism.** Every corpus document rendered serial and parallel, and twice
  in a row: byte-identical each time.
* **kin drift.** Re-emit every source, compare against what is committed.
  IT IS A POST-COMMIT GATE and the only one: three of its five checks ask
  what `git` tracks, so a new module fails them until the commit that adds
  it exists. Every other gate can be run before a commit and should be; this
  one runs after, and a commit that adds a module is not done until it has.
  What it catches is the mistake nothing else can see: `gen/` is committed,
  so a module whose four generated arms were never `git add`ed builds
  perfectly in a working tree and not at all in a fresh clone.
* **Text completeness** (`bb textcomplete`, D1296). Every source word reaches
  the PDF: each inventory input (`test/**/*.html`, small documents, books) is
  rendered and its `pdftotext` words must include the HTML's rendered words
  as a multiset, extraction's own splits and joins forgiven. The first of the
  general fragment assertions P8.1 wants; it would have caught the five
  D1295 truncation probes, now `test/textcomplete/tall-*.html`. Inputs that
  may miss words are listed with a reason in `test/textcomplete/known.json`
  (clipped on purpose, past the right edge, the reader's limits) and may not
  miss more. An input with `<meta name=textcomplete content=ordered>` must
  also print its words in source order, each word's first occurrence in the
  PDF after those of the words before it (D1350: counting cannot see content
  printed out of order), and one whose meta also says `once`
  (`content="ordered once"`) must print no word more often than its source has
  it, a table's repeated header and footer words and a slice's band-edge line
  excepted (D1351: neither count nor order sees a cell's text drawn again on
  every continuation page). At runtime, `Projection.Sliced` (Go) counts the fragments a page
  shows only a slice of, and `MissingGlyphs` (every binding, D1299) the
  characters no face could draw, which print as a visible `.notdef`.
* **The cost of going through kin** (`bb bench`, SPEC §10). One representative
  function per BET is written by hand in Rust and kept as a comparator, and the
  two are measured against each other as a library. The corpus discipline
  applies here too: the ratio prints on every run whatever it is, and the
  threshold that fails the gate — more than twice — is deliberately loose,
  because a threshold a developer's machine cannot resolve is one that fails at
  random. `bench/README.md` has what it has found so far.

---

## 7. What this does not do yet

Stated so it is not mistaken for coverage.

* **No accessibility oracle.** Tagged PDF structure is assertion-tested against
  our own expectations; nothing checks it against what a screen reader does.
* **No print-fidelity oracle.** Nothing verifies that a PDF prints correctly on
  paper, only that it renders correctly in a rasterizer.
* **The perceptual threshold is a judgement.** `maxDifference` and `totalPixels`
  are chosen per test, and a wrong choice hides a real difference. The mitigation
  is that loosening one is a reviewed commit, not a tuning knob.
* **The corpus is the coverage.** A feature with no test is untested regardless
  of how carefully it was specified, and `ROADMAP.md` items are not done until
  they have one.
* **One comparator is a sample, not coverage.** `bb bench` measures one
  function per bet. It can say that going through kin is not inherently
  expensive; it cannot say that every generated function is fast, and nothing
  here does.

## 8. Adopter documentation (D1206)

`bb docs` regenerates CSS property/keyword tables from kin and curated
`docs/support.edn` statuses, the existing limits table, and both example PDFs.
`bb docs --check` is the CI gate: no tracked writes, every non-research docs
fence and root README fence classified, verified fences identical to sources
in `docs/snippets/`, local links checked, example PDFs byte-identical in all four
hosts with qpdf/page/text checks, and all nine SDK/CLI snippets compiled or
executed against fresh `bb package` artifacts in clean consumers. Maintainer
commands/illustrative CSS explicitly say unverified; historical research is
outside this adopter contract. `bb docs --lint` checks text/tables only.
See [the snippet contract](docs/snippets/README.md). Run sequentially under
`kin/scripts/cap 900`; `bb repeat` needs `kin/scripts/cap 1800` (D1204).
