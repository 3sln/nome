D1185 receipts are produced by the stickyprint fixture/Chrome/native/mutation
scripts and the standard capped foreground gates. The Chrome data includes
actual 96dpi print pixels with an explicit240×180 viewport, computed CSS,
source hashes, initial uncontrolled-viewport and padding-edge trials.
`engine-cases` and `spill` logs preserve failed development attempts; no
expectations for supported cases were loosened to hide those failures.
`spill` is a removed development branch; its oversized fixed-height block
comparison remains a documented pre-existing fragmentation gap.
`baseline-engine` confirms missing first-position top constraint before fixing.
The native proof uses all four host PDFs, qpdf, exact Chrome text/raster
contracts and independently calculated scene rectangles. Frozen engines run
the new assertions against the pre-change compiled source snapshot.
All original69 acceptance documents/contracts/reference rows/manual reference
are preserved; only the additive seventieth document and fingerprints change.

Final counts:3,105/3,105 engine assertions;1,360 laws per Go/Rust/C#;
four final compiling assertion-RED mutants;51 green module gates;
both acceptance gates70/70;907 prior inputs/3,628 unchanged comparisons.
The initial check-closure failure is gate-check-initial.txt.gz; its final
passing log is gate-check.txt.gz. A failed compile mutation is excluded and
retained separately. Final mutation SHA records and frozen-engine source SHA
identify the actual final checks rather than the removed spill experiment.
