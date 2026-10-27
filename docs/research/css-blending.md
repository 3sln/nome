# CSS blend modes and isolation (D1183)

The gap survey identified parsed blend/isolation properties with no HTML paint
consumer. The first 50-scene engine baseline passed 3/74 assertions: only the
normal-mode controls. Expectations come from vendored
`test/surface/compositing-1.html` §§3.1–3.4 and §10, together with
`test/transform/css-transforms-1.html` §3 and ISO 32000's transparency groups.
`htmlblends-cases.py` retains independent floating-point formulas for every
separable and non-separable mode, including SetLum/SetSat/ClipColor. The final
51-scene set includes overlapping children with both blend and group opacity.

All policy remains in Kin. Two optional computed-text slots leave the 125-slot
dense host table fixed. Escaped, case-insensitive whole keywords resolve to the
existing sixteen-mode order. A native group parameter keeps alpha in its low
byte, mode in the following four bits and isolation in the next bit. Existing
alpha-only parameters keep their exact representation. Negative soft-mask keys
retain their separate interpretation.

A non-normal HTML blend or explicit isolation creates an atomic stacking
context. When a document contains blending/isolation, every participating
non-root HTML stacking context receives an isolated native Form, including
contexts created by z-index, transforms, opacity, clip-path and masks. Ordinary
HTML elements retain their backdrop. The PDF page supplies the root isolation;
its propagated canvas background stays in the existing page paint order.
Native ca and BM states apply once when the completed Form is drawn, so
intersecting opaque children do not receive group opacity twice. Native PDF
names map directly to the existing mode order: Normal, Multiply, Screen,
Overlay, Darken, Lighten, ColorDodge, ColorBurn, HardLight, SoftLight, Difference,
Exclusion, Hue, Saturation, Color and Luminosity. Mode states are shared resources
of pages and their Forms.

SVG's cascade adds independent, non-inherited blend and isolation fields.
Graphics groups retain non-isolated behavior unless an operation requires
isolation. SVG `<g>` 2D transforms do not isolate. An outer SVG with a CSS layout
box follows the CSS transform stacking-context rule; Chrome screen and print
confirm that distinction. The selected inline SVG root's blend/isolation is
applied by its HTML layout box once. SVG descendants retain their own graphic
groups, including use instances. External SVG image roots isolate their content;
a transparent image containing a multiplying shape therefore does not blend
with HTML behind the image. Nested SVG images share that rule. Existing SVG
opacity-only parameters retain their lowering, while mixed blend/opacity groups
emit both states around one native Form draw.

The image row stride, native paths, original image pipeline, fonts and semantic
owners remain fixed. HTML and SVG graphics stay vector; no flattened HTML or SVG
bitmap is introduced. PDF/A-2 accepts the native transparency features, while
PDF/A-1 retains its transparency refusal. Existing D1166 luminance masks retain
their documented paint-level color approximation and decoder admission; this
slice adds no post-composite color-management transform.

## Independent observations and stronger fixtures

`htmlblends-chrome` uses the isolated acceptance CDP harness and Chrome156.
Fifty-one scenes supply 1,020 independently calculated interior pixels, checked
against both print-media screen captures and printed PDFs. Native Color-mode
probes use a one-byte bound, so their small luminance adjustment remains
distinguishable from Normal; other native color probes allow three bytes. Fixture source hashes,
computed properties and observer hashes bind those observations to the sources.
The new production card contains six independent 288-dpi RGB regions and a
whole-page reference. Its HTML examples include separable/non-separable modes
and shared versus isolated backdrops. Existing acceptance limits and references
remain fixed.

An initial expectation treated an outer SVG's CSS transform like an SVG graphics
group transform. Chrome disagreed. Transforms1 §3 applies stacking contexts to
CSS layout boxes, whereas Compositing1 §3.3's SVG graphics exception applies to
the transformed `<g>`. The corrected fixture preserves both cases, and
`chrome-root-layout-box-trial.json.gz` retains the original observation.

An additional blank page in the aggregate supplement also occurs with frozen
D1182. Trailing whitespace after the last forced page break causes it. The
machine-generated supplement follows the earlier mask supplement's protocol by
ending at the closing HTML tag; both versions then produce 51 pages. The before
and after diagnostic is retained. This is a fixture correction, not a change to
the fragmentation algorithm.

The first directly positioned SVG/image examples were covered by the HTML
backdrop in both D1182 and the new renderer. The existing replaced-element paint
order admits the ordinary positioned HTML wrapper used by the final supplement.
That wrapper has z-index:auto and preserves the shared backdrop. The frozen
pixel and failed proof receipts retain the ordering observation. Placement still
uses the existing HTML placement model and its admitted atomic contexts.

The four-host proof checks every pixel against the independent formulas, matching
PDF bytes, qpdf validity, native graphics, PDF/A-2b and A2a/UA semantic output.
Blended and normal-control text each retain two MCIDs and the same five words.
PDF/A-1 refuses transparency in all four hosts. The primary comparison has MAE
0.001520 and ink difference 0.011857; all six regions pass, with maximum region
MAE 0.002615. Every primary region fails against frozen D1182.

Final compiling mutation results, gate counts, acceptance preservation, complete
four-host PDF inventory and paired performance measurements are recorded in
`data/d1183/` and the D1183 decision row. The initial unused-local mutant did not
compile and does not count as mutation coverage; its diagnostic is retained.

The first full engine gate exposed an incomplete test harness after the SVG
wrapper correction: unlike the native/Chrome supplement, its inline SVG layout
had no pinned font. Adding the same font resolver restores all 75 new assertions;
all 2,952 earlier assertions passed throughout. `engine-font-fixture-trial/`
retains the failed runs. The two HTML mutations are repeated after a positive
engine baseline; the SVG inheritance/native-pixel mutations already had green
unit/pixel controls. Final unit and engine gates follow exact restoration.

The check harness has explicit module-copy manifests for each language. The
new low-level blend-value module is included in all four; the first Java/C#
copy-manifest failure is retained as `check-module-list-trial.*`. Production
drivers and unit suites already discover all generated modules automatically.

The harness dependency-closure gate also found the counters harness's explicit
module-copy list missing the new SVG-style dependency. Its list is updated and
the counters gate is included explicitly in final validation.

The final source passes 3,027/3,027 engine assertions (75 added; frozen D1182
passes 3/75) and 1,345 laws per Go/Rust/C# (six added). The new laws cover
whole escaped keywords, all 96 alpha/mode/isolation combinations, the complete
PDF name table, sparse admission with a fixed dense interface, SVG inheritance
and mixed SVG opacity/mode parameters. Five compiling assertion-RED mutants
cover HTML mode consumption, HTML isolation, SVG non-inheritance, image-root
isolation and combined SVG blend/opacity lowering. The HTML mutants are
repeated after the corrected positive engine fixture. Source restoration is
byte-exact, followed by re-emission and final full unit/engine checks.

All 82 distinct final foreground gate commands pass, including counters, the
mask and blend native proofs, acceptance-check and acceptance verify 68/68.

All 851 prior tracked HTML/generated inputs are byte-identical in all four
hosts, giving 3,404 comparisons. The intended and observed prior-document
change sets are empty; visual changes are limited to the new blend fixtures.
The final 67 earlier acceptance contracts, Chrome rows, measured rows and manual
reference are checked separately in the final validation receipts.

Twenty-one alternating 100-document CPU pairs record Go min
1.238019→1.234454 s and marginal median 1.552540→1.596740 s; Rust min
0.604856→0.616654 s and median 0.651975→0.651407 s. The Go paired median
after-minus-before difference is -0.015487 s, with 95% interval
[-0.032165, -0.003877] s. Its paired result favors the new version while the
separate medians move the other way, so no overall speed claim is made. Rust's
paired interval [-0.001510, 0.014155] s includes zero. Every batch retains
107 pages and 2,210,652 bytes. Both standard benchmark entrypoints pass.
The independent observations use Chrome156.0.8078.48; the standard small-documents
benchmark records the subsequently auto-updated Chrome156.0.8078.74. Historical
references remain unchanged.
