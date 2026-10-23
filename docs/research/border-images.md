# Border images (D1163)

Specification checked on 2026-10-23 against the current published
[CSS Backgrounds and Borders 3](https://www.w3.org/TR/css-backgrounds-3/#border-images)
and [CSS Fragmentation 3 §5.4](https://www.w3.org/TR/css-break-3/#break-decoration).
The border-image sections numbered §6 in earlier editions are §5 in the
current TR. Cascade 5 §3 also requires CSS-wide shorthand values to include
reset-only subproperties.

The initial production checks are preserved in data/d1163/before-engine.txt:
5/13 pass, with eight failures proving missing vector sources, nine-slice
regions, fill, square border-image corners, and shorthand production paint.
No existing engine expectation was changed to establish those failures.

## Geometry and resource ownership

All runtime changes are in kin. Native hosts are unchanged. Sparse computed
slots 128–132 leave the 125-slot dense table unchanged. The source joins the
existing closed CSS image graph, including image-set selection and URL bases.
Its entry follows the ordinary background layers in resource order and never
joins their background-paint chain. No border-image properties change layout.

`borderimagevalue` resolves number/percentage cuts, the fill keyword, the
one-to-four side expansion, and width/outset length contexts. Slice numbers
are converted from the evaluator's wide value to source image coordinates
before narrowing. Width/outset numbers retain millionth precision, including
wide multipliers. Percent-plus-length calculations retain both terms.

`borderimage` clamps each source cut independently. Overlapping opposing cuts
empty the affected edges and center without shrinking the corners. Destination
widths use one shared reduction factor, min(1, width/(left+right),
height/(top+bottom)); opposite sums and products use wide arithmetic. Auto
uses an intrinsic slice dimension where available and computed border width
otherwise. Outsets expand the painting area without changing the box model.

Each of nine regions becomes one resolved cropped tile lattice. Corners
stretch in both axes; edge images scale proportionally to their perpendicular
border widths. The filled center uses the top/left scale, then bottom/right,
then unity when those scales vanish. Repeat centers a tile; round chooses the
nearest positive copy count; space has n+1 equal gaps and discards partial
tiles, including the whole side if no tile fits. Stretch fills its region.

The display list carries the full source viewport separately from the crop.
SVG/gradient preparation therefore sees a complete image, once per equivalent
asset/viewport, and produces native Forms and shadings. Raster slices reuse the
original image XObject directly in PDF tiling patterns. Pattern BBoxes clip
source matrices to each slice; no decoded pixel crops or border bitmaps are
created. Ordinary background pattern operators retain their original bytes. The four-host
probe caught an initial call-order regression (column rules preceding ordinary
bands); restoring the existing order preserves its historical hash unchanged.

Border-image bypasses border-radius while ordinary background clipping keeps
its radii. The ordinary border remains the fallback for unavailable sources.
The border shorthand now resets the five image subproperties; CSS-wide
expansion includes them as required by Cascade 5. Collapsed internal/table
borders retain ordinary conflict-resolved edges, following Backgrounds 3 §5.8's
recommendation for its undefined table case. Applicability follows the owning
table, rather than a cell's unused computed border-collapse. Empty hidden cells
suppress decoration. The new nonempty-cell control exposed an existing reader
error: text nodes store their text in nf-start/nf-span, whereas nf-data names
the processing-instruction union. Correcting the reader preserves visible text
cells and still recognizes whitespace-only cells.

Clone paints each fragment independently. Slice reassembles physical fragment
rectangles, including ordinary shaped inline visual pieces, and clips the
joined decoration back to each fragment. Cross sizes remain the fragment's;
the source sizing constraint uses the widest fragment. Block/inline axes and
reverse progression are physicalized before paint. Inline geometry reuses the
existing shaped advances and bidi pieces; only documents with border-image
inlines request those placements and bypass paragraph replay while gathering
them. Footer continuation geometry retains its existing cursor path.

Tile operators are PDF artifacts, with no Figure owner or MCID. SVG source
text/resources retain their existing native Form pipeline.

## Independent references

Three original parcel-frame documents append to the existing 43 acceptance
documents: vector SVG frames, raster frames, and gradient frames. All 43 old
reference records, old asset fingerprints, manifest entries and thresholds are
preserved. The new references use Google Chrome 156.0.8078.48, isolated loopback
HTTP, pinned fonts, print media and MacAppCodeSignClone disabled. Whole-page
page/text/raster checks accompany twelve independent 288-dpi RGB regions.

The original 60×60 SVG and PNG have identical solid-color regions. The raster
PDF must contain exactly one original Image XObject and no Form; four SVG
frames must share one vector Form with zero Images. The gradient sheet checks
axial, radial and conic shadings and zero Images. All four hosts must produce
identical PDFs, and every output must pass qpdf validation.

The new high-frequency graphics regions use MAE 0.012 and normalized ink 0.08.
Initial inspection at tighter exploratory bounds exposed edge-filtering and
pixel-grid differences, not tile-count or source-coordinate differences:
SVG repeat/round ink 0.05880/0.04967; raster mixed-repeat ink 0.06439 and the
asymmetric-width region MAE 0.00945. These bounds apply only to the twelve new
regions. The original 43 documents retain every earlier tolerance. Mutation
controls independently require genuine geometry/paint errors to fail.

Chrome 156 has a distinct repeating-gradient `space` discrepancy: its fourth
frame paints partial source tiles into the gaps. Backgrounds 3 requires whole
tiles with equal space on both ends. With source 240×132, 20% cuts, 14px widths
and a 212px edge, the proportional tile is 840/11 px, two copies fit, and each
of three gaps is 652/33 px. Nome follows that arithmetic. The original Chrome
reference is retained (MAE 0.03526 / ink 0.31757). An independently constructed
manual reference expands only that frame into exact rational positioned,
clipped full-source SVG gradient rectangles; it imports no nome geometry or PDF
operators. Explicit SVG clips also permit a same-engine reference check; an
initial HTML overflow-based reference exceeded nome's transformed clipping
support and was replaced, with no runtime changes. Its Chrome comparison is MAE 0.00638 / ink 0.06353. The manifest
records this oracle gap; source and normalizer hashes are checked by acceptance.

A supplemental scaled-viewBox source pins coordinate semantics independently:
Chrome's numeric cut 20 on a 120px intrinsic image equals 16.666667% exactly;
33.333333% differs at MAE 0.06301 / ink 0.36732. The vector source's viewBox is
60 units: slicing is in the resolved image viewport and precedes its internal
viewBox transformation. Supplementary source hashes and RGB bytes are pinned
in borderimageinput/coordinates-reference.json.

## Bounds and evidence

Layout remains at 1/64 CSS px; destination arithmetic rounds half away from
zero and saturates at the existing 1,200,000,000-unit layout limit. Lattices
avoid per-copy memory growth. Round/space periods are quantized to layout
units, as in the existing background renderer. SVG curves, paint servers and
CSS gradients retain their previously documented numerical bounds and admitted
color/interpolation methods. This change does not add mask-border rendering.

Final gate, mutation, acceptance, PDF identity and CPU measurements are stored
under data/d1163. The frozen baseline is the clean D1162 tree and its cached
four-host build; explicit binary hashes and baseline commit are recorded there.

## Final validation

Engine 1806 → 1848: 42 new assertions and no changed historical expectations.
Unit 1124 → 1140 laws per Go, Rust and C#; the four-language probe retains
its historical hash. Four exclusive-lock mutations compiled and failed their
intended assertions: missing center fill, uncentered repeat, missing common
width-overlap factor, and missing shaped inline placements. Sources were
restored in finally and re-emitted; final full engine/unit runs cover the
restored implementation.

Seventy-six distinct precommit gates pass sequentially, each capped at 900s,
with exit zero and no FAIL in its final output. The gate history retains the
initial locale, table-generator, call-order and new-manifest contract failures
and their successful reruns. Native host sources are unchanged. Acceptance
self-check and pinned verification each pass 46/46, including every previous
43 pass and all three new documents. The dedicated proof validates 28
four-host PDFs, twelve main RGB regions and three source-coordinate regions;
PDF/A-2a + UA outputs have complete artifact ownership through Patterns/Forms.

The frozen D1162 comparison covers all 429 prior tracked HTML inputs, 200
small documents, 100 SVG invoices and seven books: 736 inputs, 2944 four-host
comparisons, zero changed PDF bytes and zero host differences. Its recorded
source/binary hashes establish the baseline independently of the new build.

Eleven interleaved pairs of 100-document, single-process batches alternate
before/after order; child user+system CPU and machine load are recorded. Go
median CPU is 1.123307 → 1.117283s (-0.54%); Rust 0.627260 → 0.624660s
(-0.41%). Minima are 1.108183 → 1.109952s and 0.618898 → 0.620764s,
respectively; ranges overlap. These measurements support neutral cost rather
than a speedup claim. The standard 100-document small-doc entrypoint also
completes with Chrome156 interleaving; its per-process timing quantization is
not used for these before/after conclusions. `bb bench-doc 48 3` completes
(18,922 elements, 2,901,953-byte PDF; best total 2093.7ms). Raw samples and
entrypoint output are committed alongside the final acceptance/proof results.

Post-commit generated-code drift is checked before pushing origin main.
