# D1172 evidence

The frozen library is D1171 (`7ba036e3`, full revision in `sources.json`).
`before-engine.txt` preserves the first 29 assertions (8 controls, 21 RED).
The final frozen harness has 46 assertions: 12 controls and 34 assertion
failures. Current engine count is 2,180 with all 2,134 historical assertions
unchanged. Nine added laws bring each of Go/Rust/C# to 1,229.

`font-arithmetic.json` independently decodes the pinned sfnt: A is 1479 font
units at 2048 upem, hence 739.5 LU rounded to 740 at 16px. U+2026 is 1024 LU.
Two As plus the marker occupy 2504 LU in the 2560-LU fixture; three need 3244.
The composed-accent initial prediction and fixed-height initial pagination
prediction are retained in original logs. The fixed-height container already
keeps both overflowing children on its owner page; both receive its same clip.

`mutations.json` retains five compiled assertion-RED mutants, restoration
hashes and raw output. Final unit/engine gates follow restoration and re-emit.
`gates.json` retains the sequential gate matrix, including initial `check`
compile-fixture failures. Its explicit copies needed the new ellipsis/overflow
modules and the usedtext/casemap/casetable/valuelist dependency closure;
`module-closure.json` records the investigation and final empty missing sets.
Later engine/proof logs include the two extra controls and a stronger rounded
corner probe, whose child reaches the padding edge with negative margins.

The Chrome observer uses acceptance CDP, fonts and network restrictions.
`chrome-initial.json`, `probes-initial.html`, `initial-document-reference.json`
and `acceptance-initial.json` retain original sample/crop predictions and
failures. The final browser observations are in
`test/acceptance/overflowinput/reference.json`. Pure native RGB may differ by
one channel unit. New-only empty-area crops avoid an antialiased border edge;
no comparator threshold or primary raster/word sequence is loosened.
All 56 earlier contracts/references are preserved, checked independently in
`reference-preservation.json`; final acceptance is 57/57. The frozen driver
is evaluated against the same new document contract as a negative control.

`production-proof.json` requires identical vector, qpdf-valid PDFs in all four
hosts for the report, axis/positioning probes and both rounded two-page
slice/clone fixtures. The report has 28 exact Chrome words and maximum
origins 0.111336pt x / 0.413453pt y. Spec RGB samples include/exclude descendant
paint on both fragment pages. The raw mixed clip/auto Chrome computed-style
difference is retained rather than changing the published rule.

`performance.json` retains 21 alternating 100-document CPU pairs in Go/Rust,
with min/median and seeded paired-median intervals in its summary. Every
batch is exactly 107 pages and 2,210,652 bytes. The initial adapter read only
stdout even though both standard one-process harnesses report to stderr;
no samples from that failed attempt are accepted. Both output streams are
captured in the final run. Standard benchmark entrypoint logs are retained.

The four `pdf-identity-N.json` files cover disjoint, sequential cohorts of
458 prior tracked HTML inputs, 200 deterministic small documents, 100 SVG
invoice title variants and seven books. Every input renders before/after in
Go/Rust/Java/C#, with hashes saved after each complete input. The script can
resume completed inputs only with matching runtime and source hashes.
`pdf-summary.json` lists the complete intended change set. Changed PDFs get
an additional display-list proof: removing clip push/pop commands leaves
identical pages and paint commands. No host source is changed.

`archived-logs.json` maps lossless `.txt.gz` logs to original byte counts and
SHA-256. `gzip -dc FILE.txt.gz` reproduces an original log. `sources.json`
records the exact restored kin/generated tree and frozen baseline revision.
