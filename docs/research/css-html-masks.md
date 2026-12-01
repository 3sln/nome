# HTML masks (D1182)

The CSS gap survey identified an absent production HTML consumer for masks.
Initial engine rows passed only the two `none` controls (2/78); every actual
mask context and PDF assertion failed. The final input set adds explicit
contain/cover/auto sizing, fractional-alpha composite cases and an invalid
margin-origin control. Expectations
come from vendored `test/clip/css-masking-1.html` §§7.1–7.10, the existing
`mask.kin` Porter-Duff arithmetic, and background sizing/position/repeat rules.

All policy lives in Kin. The 125-slot dense computed-text table, image row
stride, native hosts and public host interfaces remain fixed. Eight optional
sparse slots retain image, mode, size, position, repeat, origin, clip and
composite lists. Every authored mask image layer retains its index, including
`none` and unavailable images. An all-none list disables masking; unavailable
non-none sources remain transparent black. Omitting a failed/none layer from a
multi-layer list would change list cycling and composition.

`maskvalue.kin` makes temporary background-value aliases while retaining each
value's declaring element. `paintfill.kin` reuses the existing background image
resource keys, natural dimensions, sizing, percentages, four-part positions and
repeat/space/round arithmetic. Background rows and resource order remain intact;
optional mask ranges follow them. Mask positioning/painting boxes are resolved
separately, including the different fill/stroke/view mappings for origin and
clip. No-clip uses the page paint scope. Geometry uses resolved physical border
and padding edges and the shared radius overlap reduction.

`htmlmask.kin` builds per-placement mask tapes and `maskeffect.kin` applies one
mask to the complete atomic HTML paint context. Native content, text owners,
opacity and ancestor transforms remain in the normal page stream. Multiple
placements contribute a union on a page. Each layer becomes an opaque gray
result over black: original alpha, or CSS-weighted luminance, masks a white
source. Existing isolated SVG Forms contain those operations. Add, intersect
and exclude then use Screen, Multiply and Exclusion over the gray values;
subtract multiplies the source by a Difference-produced inverse destination.
The bottom layer's composite is ignored. Intermediate gray results are flattened
into native Forms before applying blend state, so the state applies once to the
layer rather than separately to its black background and white source.

The final gray result uses D1166's native luminosity soft mask. At most 256 visible cells use exact native image positions; larger lattices
use the existing SVG/PDF pattern machinery. No per-tile surface, pixel
enumeration or flattened HTML screenshot is introduced. Mask vector resources
retain the existing downward reciprocal normalization policy. PDF tiling type1
can distort a cell by a device pixel; the bounded native-placement path avoids
accumulating that quantization across small fractional round/space lattices. External SVG images without a viewBox paint in
their natural viewport before CSS concrete-size scaling; this correction is
scoped to mask image preparation. Gradient and SVG content remains vector.

PNG/WebP luminance uses D1166's CSS weights 0.2126/0.7152/0.0722 and preserves
pixel alpha, rather than relying on PDF's different colored-RGB luminosity
weights. JPEG works as an alpha image; JPEG luminance remains outside the
existing D1166 decoder admission. Failed luminance conversion refuses output
instead of silently dropping a valid layer. Local SVG mask references reuse the
SVG cascade, mask/content units, region, interpretation and admitted resource
geometry. External SVG image preparation retains the actual document fonts.

## Independent browser checks and discovered failures

`htmlmasks-chrome` uses the isolated acceptance CDP harness with Chrome156.
Forty-seven independent scenes record 940 sample points, computed values,
printed PDFs and print-media screen pixels. Screen samples cross-check the
spec arithmetic, while printed samples independently expose print-path limits.
The first combined-page trial and four cold-process composite prints are
retained in `data/d1182/`.

Chrome's screen result agrees with the four binary composite formulas; its PDF
print path does not. In the recorded cases, subtraction prints a symmetric
difference, intersection prints the upper mask, and exclusion prints a union.
An unavailable mask image is transparent on screen but ignored when printed.
Chrome also maps HTML fill-box origin to content-box instead of the specified
initial border-box and drops a none layer during intersection. These differences
are explicit observations, not replacement spec expectations. The primary
acceptance card uses additive compositing, for which both Chrome paths agree.
The native supplementary PDFs use interior color samples plus independent ink
bounds (one device pixel for hard edges, two for sampled gradient thresholds).
Exact engine tile coordinates remain separate assertions. This avoids treating
hard-edge antialiasing or soft-mask pixel-grid phase as a color error while
bounding the phase explicitly. The supplementary PDFs are checked against
spec-derived values, including
the browser-difference cases. Radial printed samples retain an eight-channel-unit
bound for Chrome's print approximation; other independent checks use four.

The longhand grammar uses `<coord-box>` and excludes margin-box, while the mask
shorthand uses the wider `<geometry-box>`. This pre-existing discrepancy is
already documented by the property generator. The final margin-origin scene is
an invalid-value control retaining border-box; no existing grammar expectation
is silently changed.

The first context/SMask checks were insufficient: 20 stronger tile assertions
found that a present intrinsic-less gradient had been confused with an
unavailable image. Resource availability now uses the fetched row's admission,
while absent natural dimensions remain available to the shared auto-size rules.
A separate geometry law checks natural-viewport scaling without a viewBox.
Fractional-alpha scenes independently check .625/.375/.125/.5 results for
add/subtract/intersect/exclude on .5 and .25 inputs.
Independent pixels also caught shifted padding/content origins before the
pattern normalization policy was applied.

The initial primary SVG and PNG URLs were outside the acceptance server's served
asset directory. Chrome's print path ignored those failed masks, and two frozen
regions misleadingly matched. The frozen-region proof rejected that trial. The
assets now live under `assets/htmlmask/`, are included in acceptance fingerprints,
and the new reference is regenerated. The proof requires all six independent
regions to fail against the frozen D1181 driver.

Validation receipts, final gate counts, PDF inventory and measured performance
are recorded in `data/d1182/` and the D1182 decision row.


The final prototype adds 134 engine assertions across 47 scenes: context/PDF
presence, 20 exact tile geometries, interpretation modes and blend lowering.
Thirteen new unit laws cover admission versus missing natural dimensions, immutable
value aliases, declaration ownership, independent list cycling, retained empty
layers, natural SVG viewport scaling, explicit luminance-conversion refusal and
period-shift invariance of visible cell placement, inverse physical-page bounds
with margins and rotation, and deferred page coverage. Unit totals are 1,339 per
Go/Rust/C#. The primary and 47-page supplement agree byte-for-byte across four
hosts and pass qpdf. PDF/A-2b plus masked/control A2a/UA output passes profile
and complete semantic validation; both text variants retain two MCIDs. The
PDF/A-1 transparency refusal is asserted in every host.

The final page-geometry controls exposed a viewport-sized normalization canvas:
on a 1200×1000 page, a mask at content position 1060,820 disappeared. The same
early viewport clip incorrectly removed negative local coordinates after a
translation or rotation with no-clip. Chrome confirms three independent interior
colors. `pageeffect.kin` now resolves deferred gray canvases and no-clip tiles
after pagination. It inverts the actual current paint frame, including page
margins and ancestor transforms, with conservative fixed-point rounding bounds.
Nested SVG mask viewports retain their explicit dimensions. Singular frames
paint nothing; unsupported coordinate bounds refuse output. Two engine rows,
three unit laws and a four-host native page proof cover this failure. The
pre-correction receipts are archived under `before-page-geometry/` and do not
claim to validate the final tree.

All 800 prior inputs are byte-identical in all four hosts (3,200 comparisons);
the intended and observed prior-document change sets are empty. Changes are
limited to the new mask fixtures. Twenty-one alternating 100-document CPU pairs
measure Go min 1.213160→1.207492 s and median 1.359471→1.343710 s; Rust min
0.615568→0.620444 s and median 0.661099→0.656258 s. Paired median-difference
95% intervals are [-0.013948, 0.026286] s and [-0.002424, 0.004876] s, respectively.
Both include zero, so no regression or speedup is detected. Every measured
batch retains 107 pages and 2,210,652 bytes. The final primary comparison has
MAE 0.003283 and ink difference 0.034528; all six regions pass, including the
last region at MAE 0.002643 after the page-coverage correction.

All 80 distinct final foreground gate commands pass, including the standalone
blend laws, acceptance-check and acceptance verify 67/67. All 66 earlier
contracts, Chrome records, measured rows and the manual reference are exact.
Both standard benchmark entrypoints complete. Seven final-source compiling
assertion-RED mutants restore exactly before final unit and engine checks.

## The mask border (D1406)

css-masking-1 §8 (TR, read 2026-11-30). The six longhands are sparse
computed slots (`us-mask-border-*`, extra fields 74-79); `mask` resets them
(§7.9, `nome.shorthand`'s reset-only list beside `border`'s). Values go
through `border-image`'s reader (`be-read-from`) with the mask border's own
initial values: an absent slice row is 0 and an absent width row is `auto`
(`border-image` has 100% and 1). Without `fill` the record's fill cell is 2
and `be-paint-sized` paints the middle REGION opaque white (§8.3: `discarded
and treated as fully opaque white`).

The picture is one more row of the element's mask layer table (item -1, as a
`border-image` row is in the background tables; picture key
`pf-mask-border-picture`), so the alias lattice's border tail carries the
record and its picture is numbered after the background and mask-image
pictures. An image that cannot be displayed has no row: §8.1 says it `does
not mask the element`, unlike an unavailable mask-image layer (transparent
black, §7.1).

`hm-build` draws the record with `db-image-border` -- the same geometry as a
border image, including `box-decoration-break` -- into its own gray mask
(`mask-border-mode`; §8.2 says `mask-mode` does not apply), and multiplies it
into the layers' result (§8.1: `masked by both masking operations one after
the other`). A mask Form does not take the page's cropped patterns, so
`hm-uncrop` writes each piece's tiles as plain tiles of the whole picture,
scaled so the slice lands on the tile and clipped to tile and area. Outside
the mask border image area the mask is transparent black (§7.10.1).

Evidence: 30 `b19 mask-border` engine rows (pixels on Poppler, PNG output,
SVG structure, computed values), the `maskborder` svgout fixture (Chrome draws
the SVG output against Poppler's raster of the PDF), mutants in
docs/research/data/d1406/mutations.txt.
