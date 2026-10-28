# D1187 evidence

`baseline.json` identifies the frozen D1186 runtime. Its original 35 new
assertions passed 12 and failed 23. The final frozen-engine receipt runs the
expanded assertions against that same production build: 28 pass, 45 fail of
73; current production passes 73/73, full engine 3,347/3,347 and 1,399 laws
per Go/Rust/C#.

`chrome-final.json` records Chrome 156.0.8078.74, source hashes, printed words,
initial DOM state and computed rectangles for all 43 supplemental scenes.
`chrome.json` retains the earlier observation. The acceptance manifest/global
browser pin remains unchanged; the per-feature receipt names the actual browser.
`initial-appearance/` preserves the exact original 16px invoice source, both
PDFs and its failed comparison. The final invoice uses authored 20px text.
The research note explains the theme corrections and remaining appearance bounds.

`native-proof.json` records identical PDF hashes across Go/Rust/Java/C# for the
invoice and all 43 scenes, qpdf validity, native paths/selectable text and
four-host tagged PDF/A-2a plus PDF/UA checks. The invoice has exact text;
MAE 0.004884979 and ink difference 0.083999133 under unchanged thresholds.
All three 288-dpi regions pass. No AcroForm, Widget or control raster is emitted.

`acceptance-preservation.json` verifies all 71 earlier documents, 100 prior
fingerprints, existing manifest contracts and global thresholds are exact.
The new document is the 72nd. No earlier reference or allowance changed.

`mutations/` retains compiling assertion-RED cases and full restored positive
unit/engine outputs. `mutation-trial/` is historical: the unused-variable
compile failure is explicitly excluded from assertion-RED counts. The original
font-readiness failure is an identified transcript excerpt, not a full raw log.
`harness-closure-trial.txt.gz` records selective module-list gaps before correction.

The inventory files compare every pre-change HTML fixture, 200 small documents,
seven book sizes and 100 SVG variations in all four hosts. `intended-inputs.json`
identifies the control-containing prior inputs allowed to change, before the
inventory. Unaffected inputs must retain exact PDF bytes.

Performance receipts retain alternating frozen/current CPU samples and the
standard book and smalldocs entrypoints. Gate logs are compressed without
truncation. `gates.json` contains the final corrected-source results.

`pre-count-review/` is historical evidence from the first positive sweep,
including its completed/partial inventory and original gate logs. It predates
public command-count normalization, the automatic-legend arena fix and
artifact handling for decorative bars. Its interruption receipt distinguishes
the deliberate SIGINT from a 900-second cap. `review-boundaries-red` records
assertion failures followed by the default-legend panic; it is not counted as
a compiling assertion-RED mutation. Final validation is tied to
`source-state.json`, nine restored mutants and the corrected drivers.

The final inventory has 1,044 unchanged inputs and 4,176 unchanged host
comparisons. No prior PDF changed, including all nine predeclared candidates.
All 56 precommit gates pass; postcommit drift is recorded separately. Both
acceptance entrypoints pass 72/72 on the corrected source.

The 21 paired CPU batches preserve 107 pages/2,210,652 bytes. Median CPU rises
3.97% in Go (1.224989→1.273660s) and 8.26% in Rust (0.621009→0.672283s).
Both paired 95% intervals are above zero; this is a measured regression.
The raw samples, min/median/interval summary and standard benchmark logs are
retained.

Postcommit drift passes for all 1,810 generated destinations; the
implementation hash stays fixed when adding this documentation receipt.
