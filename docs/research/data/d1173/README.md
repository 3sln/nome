# D1173 evidence

`css-transforms.md` explains the independently derived values, browser policy
and reproduction. Runtime source is Kin; all four native host trees are
unchanged. Primary browser observations and their source hashes live in
`test/acceptance/transforminput/reference.json`.

This directory retains the initial assertion failures and observer errors,
the expanded frozen-module run, acceptance negative controls, eight compiled
mutation failures, exact-tree gates, four-host native/tagged PDF proofs,
all-prior-input hashes and interleaved CPU samples. Original new-document
raster scores and fixtures are retained when corrected; previous acceptance
contracts, thresholds and all primary/manual records are preserved.

The baseline is the clean D1172 HEAD captured before implementation. Temporary
build directories and generated PDFs live under an owned `/tmp/nome-d1173`
directory during work and are removed before the final report. Log artifacts
are gzip-compressed; they can be read with `gzip -dc FILE`.
