# D1186 receipts

The final implementation SHA is pinned by `gates.json`. All 58 required/affected
foreground gates have green exit/no-FAIL receipts. `final-validation.json`
records Chrome/native proofs, acceptance-check, acceptance verification, a
compiled frozen-engine negative baseline, preservation, and full unit/engine
checks on the exact final inputs. The current source has 3,274 engine assertions
and 1,384 laws per Go/Rust/C#; no host changed.

`baseline.json` identifies D1185. `frozen-engine-final.json` and its complete
compressed output record 105/169 passing new checks in that runtime,64 failing;
the final runtime passes 169/169. The initial56-row baseline and original trials
are retained independently. `mutations.json` records seven mutations that compile and fail assertions; byte-exact restoration, emission and full checks followed.

`chrome.json` records Chrome 156.0.8078.74, 98 independent spec-derived scenes,
source/spec/generator/observer hashes, exact sample coordinates and computed
styles. `pdf-proof.json` records all 98 scenes in Go/Rust/Java/C#, identical hashes,
qpdf validity, exact text, native/sampled admissions, foreground preservation and
source compression. Gaussian profiles use 288 dpi; other scenes use 96 dpi. The
three-quarter SVG composite, native compression stream multiplicity, Gaussian
phase trials and long-chain precision failure are described in
[the research note](../../css-filters.md); their original receipts remain here.

`acceptance.json` records 71/71 passes with zero failures. The new
`filter-color-register` uses the original Chrome print reference, exact text and
one page: MAE 0.0031294117647, ink difference0.04326915256. No exception or global
threshold changed. `acceptance-preservation.json` verifies all 70 previous
contracts and Chrome rows, 99 prior fingerprints, and the complete manual
reference unchanged. `imagerender-proof.json` rechecks sampling hints, native
SVG and PDF/A interpolation refusal against the D1185 positive baseline.

`pre-precision/` contains the complete earlier sweep and superseded trials;
`pre-scope-check/` contains the earlier five-mutant pass. These are historical
receipts and do not replace the final results tied to the source hash. The C# local-name
collision and selective-check dependency-list corrections are retained as
trials. General blur(), backdrop-filter, URL filter graphs and bounded sampled
source admission gaps remain explicit in the research note.

The pre-sampling-projection directory retains the earlier complete 945-input
byte inventory and 21 CPU pairs before the sampling-reader correction. Final
measurements are rerun against the corrected implementation.

`inventory-summary.json` records all 945 prior inputs unchanged in four hosts
(3,780 comparisons); intended and observed changes are empty. The four
`inventory-N.json` files contain individual source/PDF hashes and the reused
D1185 baseline provenance. `measurements.json` records seven successful capped
commands. The 21 interleaved CPU pairs preserve 107 pages/2,210,652 bytes per
batch: Go min 1.128669→1.138172s / median 1.233391→1.250545s; Rust min 0.590324→0.586004s / median 0.627302→0.631133s. Go paired median 95% interval [-0.015687, 0.020561]s; Rust paired median 95% interval [-0.011152, 0.001929]s.
The standard book and smalldocs entrypoints complete without skips.

The post-commit drift receipt covers all 1,791 generated destinations; the
implementation SHA is unchanged by adding this documentation receipt.
