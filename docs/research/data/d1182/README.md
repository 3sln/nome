# D1182 receipts

`baseline.json` freezes D1181 commit 29e45753 and its four-host driver before any
mask changes. The predecessor's post-commit drift and push logs are retained.
`before-engine.txt.gz` records the initial 2/78 control-only result. The final
input set has 47 scenes with 134 assertions; all pass on the implementation.

`chrome.json` uses the acceptance CDP harness and records source/observer hashes,
Chrome156 computed values, independent print-media screen/print samples and ink
bounds, and the primary document reference. The screen and spec columns remain
separate where the browser disagrees. Forty-seven scenes contribute 940 sample
points, including .5/.25 fractional-alpha composites. Three additional page-geometry
probes check actual physical-page coverage and transformed negative coordinates. `chrome-isolated-composites`
records fresh-process print witnesses for each binary operator. Combined-page
trials, primary asset failures, viewport errors and pixel-phase observations are
retained rather than relabeled as passing evidence.

`pdf-proof.json` contains source-checked four-host binaries, qpdf checks, matching
PDF hashes, the primary/frozen Chrome comparison, every supplementary spec pixel
and ink bound, PDF/A-2b plus A2a/UA masked/control semantics, the separate page-geometry PDF, and all four PDF/A-1
transparency refusals. Both text variants retain two MCIDs. No HTML content is
flattened to a bitmap; gradient and SVG mask paint remains native.

`mutations.json` records final-source compiling assertion-RED mutants and the
exact original source hashes. The runner acquires `.mutation-lock`, restores in
`finally` and re-emits; the final engine/unit gates run after restoration. One
mutant deliberately loses SVG concrete-size integration and must fail the real
native PDF region proof after compiling all four drivers.

`gates.json` binds final foreground command results to the complete Kin source
fingerprint. Every command is capped independently at 900 seconds, must exit 0
and contain no FAIL. `gate-*.txt.gz` retain full output. `acceptance.json` records
verification against the committed independent references;
`acceptance-preservation.json` checks earlier contracts, primary Chrome records
and the unchanged manual reference.

The four `inventory-*.json` cohorts cover every prior tracked HTML input, 200
small documents, 100 SVG invoice variants and seven books. The frozen arm reuses
D1181's hash-validated after evidence; all four current hosts are rendered anew.
`smalldocs-cpu*` records 21 alternating 100-document CPU pairs with min/median and
paired intervals. Standard benchmark logs cover `bb bench-doc 6 3` and the
100-document path10x/Chrome entrypoint. Exact final counts and measurements are
reported in `css-html-masks.md` and ROADMAP D1182.

`before-page-geometry/` archives superseded validation and the independent RED
witnesses that exposed the early viewport limit. Final root receipts are rerun
after the correction; the historical receipts are not final-source evidence.

The cssgradient and webp-proof commands accept output directories. Their
`results.json` manifests are retained as `cssgradient.json` and `webp-proof.json`;
the generated PDF/operator artifacts were temporary and have been removed.
