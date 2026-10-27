# D1183 receipts

`baseline.json` freezes D1182 commit 187a99e9 and its four-host driver before any
blend changes. Its post-commit drift and push logs are retained. The initial
engine baseline passes only the three normal-mode controls out of 74 assertions.
The final 51st scene adds a native SVG group combining blending and opacity.

`chrome.json` records independent floating-point spec colors, 1,020 screen/print
samples, computed properties, fixture hashes and Chrome156 observer/source
hashes. The arithmetic and fixtures are reproducible with
`kin/scripts/htmlblends-cases.py`. Earlier layout-box and page-break trials are
retained with explicit names. The positioned SVG diagnostic identifies an
existing replaced-element ordering admission; final sources use ordinary
positioned HTML wrappers.

`pdf-proof.json` binds the four compiled hosts to their generated sources and
checks byte-identical, qpdf-valid vector output, all independent pixels, primary
whole-page/region comparisons, PDF/A-2b and tagged A2a/UA semantic controls, and
all four A1 transparency refusals. Both text variants retain two MCIDs. The
primary's six independent regions must all fail on the frozen driver.

`mutations.json` records compiling assertion-RED mutants and original source
hashes. The lock remains held through exact source restoration and re-emission.
The noncompiling trial is explicitly excluded. Final full unit and engine gates
run on restored source. `gates.json` binds the sequential capped foreground
commands to the complete Kin fingerprint. Green requires exit0 and no FAIL.
Temporary CSS-gradient/WebP PDF artifacts are removed after retaining their
result manifests.

The mask regression proof uses the hash-validated D1181 driver recorded in
`mask-proof-baseline.json`, so its negative control still predates HTML masks.
All 67 existing acceptance contracts, references, measurements and the complete
manual reference are compared independently. Inventory cohorts cover every prior
tracked HTML input, 200 small documents, 100 SVG invoice variants and seven books;
the frozen arm reuses D1182's hash-validated evidence where available. All four
current hosts are rendered anew. Twenty-one alternating CPU pairs and both
standard benchmark entrypoints retain raw measurements and summaries.
