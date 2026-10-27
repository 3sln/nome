# CSS image rendering (D1184)

The frozen D1183 engine passes the auto control and fails the three explicit
sampling cases. [CSS Images3 §5.2](https://drafts.csswg.org/css-images-3/#the-image-rendering) defines pixelated/crisp-edges versus smooth;
[SVG1.1 §11.7.5](https://www.w3.org/TR/SVG11/painting.html#ImageRenderingProperty) supplies the legacy optimizeSpeed/optimizeQuality aliases.
The new engine cases cover inherited/replaced/background and native SVG image
occurrences. This is PDF's sampling hint, rather than a promise of a particular
reader's reconstruction kernel or Images3's intermediate integer scaling.

All production logic stays in Kin; hosts are unchanged. A sparse text slot keeps
the dense 125-cell interface. A transient sampling scope surrounds the affected
paint phase, independently of opacity/masks. Native SVG contexts inherit their
sampling preference. After document-local SVG variants have resolved, scopes
select raster image variants. The image row stride remains 13; reserved upper
bits beside JPEG's inversion flag carry the sampling hint. Source bytes, PNG
predictors/palettes/alpha and JPEG passthrough remain intact. Distinct sampling
preferences cannot share a PDF XObject. Auto omits the dictionary entry and
preserves previous output. Explicit nearest values write `/Interpolate false`;
smooth/optimizeQuality write true. PDF/A retains its interpolation refusal.

`imagerender-chrome` uses the isolated acceptance CDP harness. Chrome
156.0.8078.74 accepts pixelated/crisp-edges but rejects smooth and the legacy
SVG aliases, reporting auto. Those original observations remain in
`data/d1184/chrome.json`; they are not used to change normative expectations.
The primary document compares original Chrome print pixels and exact text,
including a constant-color smooth image next to two nearest checker images.
The supplement and engine rows also give the same asset two different hints.
The reference is additive; all 68 earlier documents and their limits remain fixed.

The first standalone unit run found that display-list fixtures may omit the
background arena, so sampling has the same absent-table default as opacity.
Sampling scopes surround paint phases and never split group begin/end steps.
An initial traversal rejected a pre-existing unavailable image id; negative
resource ids now remain the backend's ordinary unavailable-image case.

Final laws, compiling RED mutations, capped sequential gates, four-host PDF
inventory, frozen controls and paired CPU measurements are recorded in
`data/d1184/`. Intended prior-document PDF changes: none.

The first primary used a smooth 2×2 checker. Chrome rejects smooth and prints
that checker sharply; the original comparison fails (MAE0.03180). A separate
pixel-center bilinear oracle also fails because Poppler's permitted PDF image
interpolation anchors its reconstruction differently (region MAE0.15555).
PDF Table89 does not prescribe a reconstruction kernel. The final primary uses
a constant-color smooth patch, whose appearance is independent of that choice;
the explicit true dictionary contract and same-asset sharp/smooth cases remain
mandatory. Both failed sources, independent oracle arithmetic and scores are
retained with trial names. No observed reconstruction kernel was adopted as a
normative expectation, no limits were relaxed, and the complete prior manual
reference stays byte-exact. The frozen primary can look the same because PDF's
absent default is already false; its dictionary negative control is mandatory.

The original absolute-position footer paragraphs also exposed an existing margin
placement difference. Explicit zero margins and 24px left coordinates make the
final fixture's authored geometry independent of that unrelated behavior.

The check harness uses explicit Java/C# copy lists as well as its Go/Rust
manifests. Its first complete run found the two missing capitalized module
paths; those are added and the failure is retained. Production four-host
builds and Go/Rust laws already passed.

The final restored tree passes all 3,056 engine assertions (29 added) and 1,352
laws in each of Go/Rust/C# (seven added). Frozen D1183 passes 5/29 new controls.
Three compiling assertion-RED mutants cover keyword choice, HTML consumption
and sampling-aware XObject deduplication; byte-exact restoration and emission
precede full unit/engine checks. All 51 required/affected module gates pass,
including four-target check, harness closure, SVG/profile and WebP proofs.
Both acceptance-check and reference verify pass 69/69 documents, preserving all
68 earlier contracts, Chrome rows, fingerprints, limits and the entire manual
reference. The final primary has MAE0.00581686/ink0.0506211 and exact text; both
288-dpi regions pass without exceptions. Four-host primary and 24-page SVG/HTML
supplement PDFs are byte-identical and qpdf-valid. True interpolation retains
its four-host PDF/A refusal.

The complete inventory contains 905 prior inputs, including every earlier HTML,
200 small documents, 100 SVG invoice variants and seven books. All 904 unaffected
inputs remain byte-identical in four hosts: 3,616 unchanged comparisons out of
3,620 total. The sole intended/observed change is
`test/acceptance/svgmaskinput/raster.html`, whose two SVG mask images already
request pixelated. They now receive explicit false interpolation metadata.

Twenty-one alternating frozen/current 100-document CPU pairs preserve 107 pages
and 2,210,652 bytes in every batch:

| Host | Minimum CPU before → after | Median CPU before → after | Paired median delta | Paired 95% interval |
|---|---:|---:|---:|---:|
| Go | 1.298827 → 1.261644 s | 1.521531 → 1.417066 s | -0.033814 s | [-0.248734, 0.092229] s |
| Rust | 0.632714 → 0.614056 s | 0.659429 → 0.678910 s | -0.000137 s | [-0.011306, 0.008241] s |

Both paired intervals include zero; no detected regression or speedup is claimed.
The standard three-chapter/three-run book benchmark and twenty-document
small-documents entrypoint complete without skips. Their raw output remains in
`data/d1184/`; the paired measurements, rather than coarse per-process clock
quantization, are the basis of this comparison.

The sole changed prior SVG mask supplement is additionally rendered in all four
hosts before/after, qpdf-checked, and compared at 288dpi. Its pixels are
byte-identical; only explicit sampling metadata changes.
