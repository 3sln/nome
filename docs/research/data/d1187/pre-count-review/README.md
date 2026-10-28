# D1187 evidence

`baseline.json` identifies the frozen D1186 runtime. Its original 35 new
assertions passed 12 and failed 23. The final frozen-engine receipt runs the
expanded assertions against that same production build: 18 pass, 42 fail of
60; current production passes 60/60, full engine 3,334/3,334 and 1,398 laws
per Go/Rust/C#.

`chrome-final.json` records Chrome 156.0.8078.74, source hashes, printed words,
initial DOM state and computed rectangles for all 42 supplemental scenes.
`chrome.json` retains the earlier observation. The acceptance manifest/global
browser pin remains unchanged; the per-feature receipt names the actual browser.
`initial-appearance/` preserves the exact original 16px invoice source, both
PDFs and its failed comparison. The final invoice uses authored 20px text.
The research note explains the theme corrections and remaining appearance bounds.

`native-proof.json` records identical PDF hashes across Go/Rust/Java/C# for the
invoice and all 42 scenes, qpdf validity, native paths/selectable text and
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
`harness-closure-trial.txt` records selective module-list gaps before correction.

The inventory files compare every pre-change HTML fixture, 200 small documents,
seven book sizes and 100 SVG variations in all four hosts. `intended-inputs.json`
identifies the control-containing prior inputs allowed to change, before the
inventory. Unaffected inputs must retain exact PDF bytes.

Performance receipts retain alternating frozen/current CPU samples and the
standard book and smalldocs entrypoints. Gate logs are compressed without
truncation. `gates.json` retains earlier RED trials as well as final results.
