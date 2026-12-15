# SVG input and MathML

> **Superseded by D1146–D1158, D1162 and D1166** ([ROADMAP](../../ROADMAP.md)), for the initial missing-feature inventory and slice plan: the vector SVG/MathML work landed as recorded below; [WebP](webp.md) extends image admission and [SVG masks](svg-masks.md) implements the originally parked mask slice. Remaining exclusions retain their stated scope.

Research and implementation plan, 2026-10-21 (D1145).

Build SVG input as a vector rendering subsystem in kin, with external logos and sprite icons as the first production milestones. MathML needs a separate layout subsystem that shares nome’s fonts, shaping, and PDF emission.

**Repository findings.** [SPEC §1.3](../../SPEC.md) makes small-document throughput, accessibility, and byte identity across Go/Rust/Java/C# the governing requirements. The research notes reinforce three implementation rules: connect production callers before claiming support, measure whole-document cost, and use an independent oracle.

Several foundations already exist:

- [The HTML tree builder](../../kin/tree.kin) handles SVG/MathML foreign content, integration points, case adjustment, CDATA, and namespaced attributes. Inline parsing does not need replacement.
- D1125’s [resolve state machine](../../kin/resolveloop.kin) owns resource decisions. Hosts execute requested fetch/storage operations.
- Production image recognition and emission accept PNG/JPEG. Image tables still need generalization beyond paired natural dimensions.
- The display list carries polygon fills/clips, glyphs, images, tiles, and opacity groups. It lacks native curved paths and strokes. PDF tiling and transparency forms exist; tested gradient/mask arithmetic is not equivalent to integrated SVG paint-server emission.
- Selectors currently assume HTML case matching, lack `@namespace`, and need attribute-namespace enforcement.

[ROADMAP P5.15](../../ROADMAP.md) concerns **SVG output**. SVG input deserves a separate promoted track, including the parked ratio-only image case.

**Architecture and data ownership.** Preserve the existing stages:

```text
HTML foreign-content DOM ─┐
                         ├→ SVG tree → cascade → geometry → display list → PDF
fetched SVG bytes → XML ─┘                    ↑
                                      used viewport
```

Proposed kin modules:

| Modules | Responsibility |
|---|---|
| `xmlread`, `svgparse` | XML namespaces, SVG recognition, source spans, ID index |
| `svgstyle`, `svgprops` | Presentation declarations, SVG property decoding, inheritance |
| `svgresolve` | Reference graph, resource closure, instance records, caching |
| `svgpath`, `svggeom` | Path grammar, arcs, viewports, bounds, transforms |
| `svgpaint`, `svgtext` | Paint traversal, servers, markers, positioned text |
| `vectorpath`, `pdfvector` | Backend-neutral curves/strokes and PDF resource emission |
| `otmath`, `mathlayout`, `mathoperators` | MATH tables, mathematical boxes, operator data |

Use immutable source `Blobs`, indexed `Cells` records, and reusable scratch arenas. Keep source nodes distinct from `<use>` instances. Store SVG-specific styles sparsely rather than adding every property to every HTML node’s computed-text table.

Stage 1 retains parsed assets, styles, intrinsic metadata, and the complete resource graph. Stage 2 resolves viewport-dependent geometry and atomic layout metrics. Stage 3 receives resolved commands and resources, with no selectors, URLs, or fetching.

Extend `resolveplan`/`resolveloop` to discover SVG dependencies and finish their closure before projection, including referenced fonts. Hosts need **no SVG/XML/geometry library**: fetch bytes through existing resolvers, retain handles/arenas, and execute existing Task primitives. Parsing, cache policy, dependency ordering, and error decisions remain kin’s.

Reuse `transform`, `trig`, `lu`, `clip`’s command-state helpers, font parsing/shaping/subsetting, PNG/JPEG readers, `background`, `objectfit`, tagging, and deterministic `deflate`. `glyphpath` helps verification/raster consumers; PDF curves should remain curves.

**SVG parsing and styling.** Support a documented static SVG 1.1 subset plus selected SVG 2 behavior, rather than claiming complete conformance.

External SVG needs a genuine XML reader: case-sensitive names, namespace bindings by URI, default namespaces, prefixed attributes, entities, comments, CDATA, and well-formedness errors. Accept ordinary XML declarations and common SVG doctypes without fetching external subsets; disable external entities. Start with UTF-8 and add BOM-detected UTF-16 as a bounded follow-up.

Normalize external and inline SVG into the same rendering representation. Preserve `href` and deprecated `xlink:href`, with SVG 2 precedence.

Feed presentation attributes into the existing cascade as zero-specificity author declarations before authored sheets. Support embedded `<style>`, style attributes, applicable linked/imported sheets, custom properties, inheritance, `currentColor`, and SVG defaults such as black fill/no stroke. Presentation attributes require property-specific parsing. [SVG styling](https://www.w3.org/TR/SVG2/styling.html)

Inline SVG participates in its HTML document’s cascade. External image documents have isolated styling; HTML selectors and the embedding element’s `color` must not leak inside. Add namespace-aware selectors and update selector hashes/buckets alongside matching.

**Coordinates, sizing, and geometry.** Implement nested `<svg>` viewports, `viewBox`, all `preserveAspectRatio` alignments with `meet`/`slice`/`none`, percentage bases, clipping/overflow, and ordered affine transforms. Keep geometric, stroke, and painted bounds distinct. [SVG coordinates](https://www.w3.org/TR/SVG2/coords.html)

Represent intrinsic width, height, and ratio independently, including “absent.” Derive them from definite dimensions and valid `viewBox`; percentages do not become definite natural sizes. Reuse `sizing`, `objectfit`, and `background` for CSS sizing, default-object-size rules, `object-position`, and background lattices. Apply object fitting and SVG viewport fitting at their respective boundaries.

Provide rectangles with rounded corners, circles, ellipses, lines, polylines, polygons, and paths. Parse every absolute/relative command: `M L H V C S Q T A Z`, repeated operands, implicit commands, exponent numbers, and compact separators. Convert quadratics exactly to cubics. Convert arcs using endpoint-to-centre normalization, radii correction, sweep/large-arc flags, and deterministic cubic subdivision with an error bound measured after scaling. [Arc implementation requirements](https://www.w3.org/TR/SVG11/implnote.html#ArcImplementationNotes)

Introduce length-prefixed display commands for curve paths, strokes, transforms, curved clips, paint references, and reusable resource instances. Preserve existing polygon commands and unchanged-document bytes.

**Painting and PDF resources.** Emit native PDF `m/l/c/h`, `f/f*`, and stroke operations. Support stroke width, butt/round/square caps, miter/round/bevel joins, miter limits, dash arrays/offsets, zero-length segments, and `pathLength` scaling. Preserve the CTM around native stroking: transforming vertices alone breaks nonuniform stroke scaling. Add `paint-order`; treat non-scaling strokes as a separately tested extension. [SVG painting](https://www.w3.org/TR/SVG2/painting.html)

Implement:

- **Gradients:** linear/radial PDF shadings, multistop functions, focal geometry, `gradientUnits`, `gradientTransform`, inherited definitions, stop opacity, and sRGB/linearRGB interpolation. `pad` maps naturally; `repeat`/`reflect` require bounded repeated function domains, not merely PDF `/Extend`. Transparent stops need a matching alpha soft mask. [Paint servers](https://www.w3.org/TR/SVG/latest/pservers.html)
- **Patterns:** vector PDF tiling patterns with content units, transforms, viewports, and dependency resources. SVG backgrounds should tile a vector Form using the existing background lattice.
- **Opacity:** separate fill/stroke alpha from group opacity. Extend existing transparency groups and resource scoping. PDF/A-1 must retain named transparency refusal; its existing CIDSet limitation also remains.
- **Clipping:** `clipPathUnits`, transforms, `clip-rule`, child union, and nested intersection. Mixed child rules may require vector Boolean normalization; successive PDF clips would incorrectly intersect children.
- **Markers:** start/mid/end instances, tangent orientation, `markerUnits`, reference points, marker viewports, and context paint.
- **Images:** nested SVG remains vector; supported raster children use existing image XObjects.

Implement alpha masks first and luminance masks later. PDF luminosity conversion must be checked against SVG/CSS color-space semantics; `/S /Luminosity` alone is not proof of equivalence. [Masking](https://www.w3.org/TR/css-masking-1/)

**References, sprites, and sharing.** Index IDs per source document. Split the canonical fetch URL from its fragment, resolve references against their originating document/stylesheet, and detect cycles across `<use>`, paint servers, masks, and nested assets. `<defs>` and `<symbol>` do not paint directly. `<use>` instantiates referenced content with its own inheritance, viewport, and SVG shadow-tree styling rules; avoid ordinary DOM cloning followed by unrestricted HTML selector matching. [SVG document structure](https://www.w3.org/TR/SVG2/struct.html)

Make `<svg><use href="sprite.svg#icon"></use></svg>` an early production milestone. Do not interpret `<img src="sprite.svg#icon">` as equivalent: image fragments follow SVG image/view semantics.

Extend resolution for `<img>`, CSS backgrounds, list images, and generated `content:url()`. Observe context-specific loading restrictions: SVG used as an image has secure-static behavior; inline SVG can load permitted external references. Embedded data assets remain usable. [SVG processing modes](https://www.w3.org/TR/SVG2/conform.html)

Add an engine-owned cache reusable across HTML documents in one process. Keys include resource identity/version, base URL, processing mode, and parser version. Parsed assets can be shared broadly; rendered variants additionally depend on viewport, inherited/context paint, and fonts.

Within each PDF, reuse one Form XObject per equivalent symbol/image variant. PDF object numbers cannot be shared between separate PDF files. Cache immutable geometry/tapes across jobs, then assign document-local resources deterministically.

**Text and accessibility.** Shape `<text>/<tspan>` through nome’s existing font pipeline. Implement whitespace processing, `x/y/dx/dy`, positioning lists, chunk boundaries, rotation, `text-anchor`, and basic `dominant-baseline` values. Emit embedded glyphs with ToUnicode; use outlines only where a paint effect requires them. Park `textPath`, SVG fonts, and SVG 2 flowing text. [SVG text](https://www.w3.org/TR/SVG2/text.html)

Map meaningful SVG to `/Figure`, using embedding alternatives first, then SVG ARIA labeling/`<title>`. Explicit decorative alternatives and presentation roles produce artifacts. Wrap each shared Form occurrence with its own semantic owner; cached forms must not contain occurrence-specific MCIDs. Preserve the existing ParentTree machinery for genuinely tagged nested forms.

Skip filters and `foreignObject` initially, with named unsupported-feature reporting when active. Scripting, event execution, SMIL, and CSS animation remain inert; render base static values without introducing a clock.

**MathML design.** Treat MathML as mathematical layout directly to glyphs and rules, independent of SVG serialization.

Create mathematical boxes carrying advance, ascent, descent, baseline, italic correction, and stretch requirements. Integrate outer `<math>` as an atomic inline or block formatting root; preserve its baseline in HTML lines.

The requested scope includes inferred/explicit `mrow`; `mi/mn/mo`; operator forms and dictionary spacing; `mtext/mspace`; fractions; radicals; sub/sup combinations; under/over limits and accents; matrices; and stretchy fences/operators. Implement mathematical style/depth, script sizing, embellished operators, and automatic identifier italics. Full Core labeling additionally requires its remaining elements and error behavior, including multiscripts, padding, phantom, and error boxes. [MathML Core](https://www.w3.org/TR/mathml-core/)

Parse `MathConstants`, glyph corrections/kerns/accent attachments, variants, and glyph assemblies. Stretch through variants and extender pieces with defined overlap, rather than arbitrarily scaling glyphs. Ensure every selected assembly glyph reaches font-subset closure. [OpenType MATH](https://learn.microsoft.com/en-us/typography/opentype/spec/math)

Initial table-directory inspection, before Slice 0 added its fixture, found **no MATH table in any of the six original `test/fonts` fonts**. Vendor an unmodified, version-pinned **STIX Two Math** fixture, with checksum and notices. It uses OFL 1.1; **Libertinus Math** also uses OFL 1.1. **Latin Modern Math** uses the distinct GUST Font License. Preserve applicable reserved-name requirements for modified distributions. [STIX licence](https://raw.githubusercontent.com/stipub/stixfonts/master/OFL.txt), [Libertinus licence](https://raw.githubusercontent.com/alerque/libertinus/master/OFL.txt), [Latin Modern Math](https://ctan.org/pkg/lm-math)

Without MATH data, follow Core’s fallback constants and ordinary glyph fallback, with unstretched fallback where construction is unavailable. Make degraded coverage observable; never depend on a platform-selected math font.

Retain the MathML tree internally and emit `/Formula` with authored ARIA/MathML alternative text. `ro-formula` already exists. PDF 1.7 does not provide standard structure names for every MathML element; richer role-mapped structure is separate work.

**Verification.** Extend `bb acceptance` and `acceptance-check`; Chrome supports MathML Core and supplies an independent print oracle. [Chrome support](https://developer.chrome.com/blog/new-in-chrome-109?hl=en)

The harness needs explicit work: replace its single-font assumptions with a pinned font allowlist, recursively fingerprint assets, distinguish namespace URIs from fetch URLs, handle fragments/data URLs, and serve fixtures through isolated loopback HTTP for same-origin external sprites. Give nome identical base URLs and bytes.

Add documents for logos, sprite icons, inline invoice graphics, charts, gradients, patterned backgrounds, QR/barcodes, SVG text, and mathematical reports. Check whole pages plus high-resolution graphic regions; current grayscale cell averages can hide color errors and damaged thin bars. Inspect PDF objects/operators to prove vector output and Form reuse.

Neither resvg nor `rsvg-convert` was found on PATH or common installation paths; no suite is vendored. Prefer a pinned subset of the **MIT-licensed resvg test suite**. Librsvg can corroborate results, but its LGPL library licence must not be assumed to cover every imported fixture. Audit fixture/font notices individually. MathML WPT subsets are another source under their applicable licences. [resvg suite](https://github.com/linebender/resvg-test-suite), [librsvg licence](https://raw.githubusercontent.com/GNOME/librsvg/main/COPYING.LIB), [WPT licence](https://raw.githubusercontent.com/web-platform-tests/wpt/master/LICENSE.md)

Geometry laws should cover arc endpoints/tangents/error bounds, transform composition/reflection, conservative stroke bounds, dash periodicity, and viewport alignment. Test missing/cyclic references, malformed XML, deferred resolution, bundle round trips, cache eviction, and cold/warm caches. Require four-target byte identity, reordered-document runs, and serial/Task parity.

**Ordered implementation slices.** Estimates are engineer-weeks, including integration and verification. Each row should become several reviewable, gate-green commits.

| Slice | Delivery and dependency | Size | Acceptance document enabled |
|---|---|---:|---|
| 0 | Oracle/resource/font harness changes; record current failures | 0.5–1 | New corpus registered |
| 1 | Curve/stroke display contract, path grammar/arcs, PDF operators | 1.5–3 | Geometry reference sheet |
| 2 | XML SVG, basic styles/viewports, intrinsic metadata, `<img>` Form | 2–3 | `invoice-svg-logo` |
| 3 | Minimal inline root plus external/local `<use>`, symbols, cache | 2–3 | `invoice-svg-sprites` |
| 4 | Full inline cascade, namespace selectors, nested SVG | 1.5–3 | `invoice-inline-svg` |
| 5 | Background/list/generated-image consumers; nested images | 1–2 | `svg-image-contexts`, `shipping-svg-code` |
| 6 | Gradient pad, then repeat/reflect and stop alpha | 2–4 | `report-svg-gradients` |
| 7 | Group opacity, complete clipping, Figure ownership/profile checks | 1.5–3 | `svg-compositing-tagged` |
| 8 | SVG text/tspan positioning and font closure | 2–4 | `report-svg-chart` |
| 9 | Patterns and markers | 2–4 | `svg-patterns-diagram` |
| 10 | MATH reader/font, operator dictionary, tokens/rows/baseline | 2–3 | `report-math-inline` |
| 11 | Fractions, roots, scripts, limits/accents | 3–5 | `report-math-formulas` |
| 12 | Stretch assemblies, matrices, remaining Core/tagging | 4–7 | `report-math-matrices` |
| D1166 | Alpha/luminance mask slice; see [mask implementation](svg-masks.md) for scope and evidence | implemented | `svg-masks` |

For every slice: establish failing production assertions, run core and affected gates sequentially, add targeted assertion-failing mutations, preserve unaffected PDFs byte-for-byte, and run stored Chrome verification. Host agreement alone cannot establish correctness.

**Effort and risks.** Useful external logos should arrive after roughly **4–7 engineer-weeks**. Broad static SVG is approximately **17–33 weeks**; MathML adds **9–15**, with masks and advanced compatibility beyond that. These are planning estimates, not measured throughput commitments.

Path-heavy graphics, repeated symbols, and nested references can dominate CPU or expand exponentially. Index IDs/dependencies once, retain instance graphs, bound expansion/segments/resources, and reuse forms. Measure cold and warm batches of small documents, PDF size, and peak memory; keep SVG-free documents on the existing fast path.

Preserve SPEC’s integer-only geometry: LU at boundaries, documented finer fixed-point precision for local paths, checked I64 intermediates, and half-away-from-zero rounding. Existing trig precision must be revalidated under extreme SVG transforms. Quantize late, bound approximation explicitly, and test overflow independently—identical overflow across four targets is still a bug.


## Slice 0 evidence (D1146)

The corpus now registers 36 documents. All original 24 Chrome references are
byte-for-byte equal as JSON values (page sizes, grayscale grids, words); the
new HTTP origin does not alter their print results. The twelve new documents
remain expected production failures, without comparator exceptions. The
self gate checks authored text/page contracts and determinism, not supported
SVG painting. `pending_slice` is tracking metadata, never an exclusion.

| Document | Nome/Chrome pages | Whole-page MAE | Ink difference | Failures |
|---|---:|---:|---:|---|
| `invoice-svg-logo` | 1/1 | 0.22710 | 0.9711 | raster, region colour/ink |
| `invoice-svg-sprites` | 1/1 | 0.13155 | 0.9395 | raster, region colour/ink |
| `invoice-inline-svg` | 1/1 | 0.22707 | 0.9718 | raster, region colour/ink |
| `svg-image-contexts` | 1/1 | 0.16577 | 0.9557 | raster, text, region colour/ink |
| `shipping-svg-code` | 1/1 | 0.14559 | 0.9428 | raster, region colour/ink |
| `report-svg-gradients` | 1/1 | 0.20730 | 0.9648 | raster, region colour/ink |
| `svg-compositing-tagged` | 1/1 | 0.08630 | 0.9120 | raster, region colour/ink |
| `report-svg-chart` | 1/1 | 0.01290 | 0.6792 | raster, text, region colour/ink |
| `svg-patterns-diagram` | 1/1 | 0.14474 | 0.9425 | raster, region colour/ink |
| `report-math-inline` | 1/1 | 0.00794 | 0.5074 | raster, text, region colour/ink |
| `report-math-formulas` | 1/1 | 0.01773 | 0.7674 | raster, text, region colour/ink |
| `report-math-matrices` | 1/1 | 0.01318 | 0.6403 | raster, text, region colour/ink |

Each new document also fails the 288-dpi RGB graphic-region comparison.
The fixtures are original authored shapes, not imported third-party test
fixtures. STIX Two Math 2.13 is pinned by source revision and SHA-256, unmodified,
with OFL/authors/trademark notices retained in `test/fonts`. The allowlist
checks font-family declarations, font sources and exact bytes. Nested SVG
assets are recursively fingerprinted. Namespace declarations are not fetches;
resource attributes and CSS URLs are checked as a local dependency closure,
with fragment stripping and embedded data-image support.

The live oracle uses one browser for the whole run and a fresh loopback HTTP
server exposing only inventoried files, including pinned fonts. CDP request
interception allows only that exact origin and data URLs. Nome receives the
same base origin and original bytes through the production driver's local
resolver. No rendering/resource logic was added to native engine hosts.

### Chrome clone investigation and mitigation

Acceptance already reused one browser. `chromebench` has both long-lived CDP
and intentionally cold per-document modes; `bench/path10x/smalldocs.sh` uses
CDP. The visual corpus scripts also directly launch the app binary. All those
launches now pass `--disable-features=MacAppCodeSignClone`. Chromium's
[CodeSignCloneManager implementation](https://chromium.googlesource.com/chromium/src/+/refs/tags/135.0.7049.7/chrome/browser/mac/code_sign_clone_manager.mm)
checks this feature before scheduling a copy-on-write app-bundle clone used
to preserve signatures across auto-updates. Direct binary execution alone
does not suppress it. This avoids creating a clone in the first place,
including the cold benchmark arm whose process model must remain intact.

After the full 36-document run, the current user's
`X/com.google.Chrome.code_sign_clone` container had **zero child directories**.
No existing clone directories or other sessions' processes were removed.
An empty container directory is harmless and is not a cloned app bundle.
The harness also removes its own stale DevToolsActivePort file before launch,
so an explicitly reused output directory cannot attach to yesterday's port.

Three restored comparator mutations turn assertions RED: suppressing RGB
comparison loses thin bars; replacing recursive fingerprinting with a shallow
glob loses the nested SVG; disabling checksum validation accepts a damaged
font pin. Original whole-page/page-count/text negative controls remain.

## Slice 1 contract and numerical method (D1147)

`vectorpath` owns the curve tape and checked arithmetic, control-hull/stroke
bounds, affine composition/error budgets and dash periods. `svgpath` owns the
complete command grammar and pen/control history. `svggeom` owns elliptical
geometry. `pdfdl` consumes the resolved commands directly; `vectorref` is an
explicit geometry-fixture producer, not an SVG/HTML rendering entry point.
No production SVG caller is activated by this slice, and the twelve missing
production documents must continue to fail. Native engine hosts are unchanged;
the test drivers only read a path Blob, call kin and print the returned bytes.

The path grammar covers absolute/relative M/L/H/V/C/S/Q/T/A/Z, implicit repeats,
moveto-to-lineto, sign/decimal compact separators, exponents, adjacent arc flags,
subpath closure and correct independent smooth-control histories. Number
conversion retains eighteen fractional decimal digits: half a unit at either
supported binary scale has at most seventeen decimal places, so discarded
later digits cannot change half-away rounding. This accepts long mantissas
without wide overflowing significands. Source input is bounded to 1 MiB and
32768 path cells; geometry/radii/control coordinates are bounded to +/-131072px
at 1/1024px. Angles use Q16 degrees within the decoder's admitted numeric range.
The helper reports malformed or unrepresentable paths transactionally. SVG's
production valid-prefix/error-reporting policy must be supplied when Slice 2
activates an element caller; this helper alone does not claim that policy.

### Arc construction and bounds

The method follows [SVG's endpoint/radius normalization](https://www.w3.org/TR/SVG11/implnote.html#ArcImplementationNotes),
with signed sweep selection and absolute radii. A zero radius becomes a line;
coincident endpoints add nothing. Radius correction preserves the midpoint
center and the direction pair. The half-chord stays in Q28 rather than first
rounding to a path unit: near a diameter, losing half a unit can shift a center
by the square root of the radius. A dedicated law pins that case.

Rotation is reduced to +/-90 degrees, then evaluated by a Q28 Taylor recurrence
through degree 19, with exact quadrant values. Intermediate products stay below
2^62; normalized coordinates, roots and division ranges are checked before any
narrowing. Interval bounds propagate the rotation/division uncertainty through
center normalization. In particular, a radius-correction decision whose input
interval crosses lambda=1 includes the possible uncorrected center offset.
Near-coincident, highly eccentric, extreme-scale or overflow cases that cannot
meet the supplied budget return refusal, never a fabricated passing bound.

Directions are bisected on the unit circle using integer square roots. For a
segment of at most 90 degrees, tangent-aligned cubic controls use
`k = 4/3 tan(theta/4)`. With `c=cos(theta/2)`, its exact squared radial excess is

```
16 (1-c)^3 / (1+c) * t^2 (1-t)^2 (t-1/2)^2.
```

Consequently `R*(1-c)^3` is a conservative absolute distance bound for that
segment. Products in this bound round upward. Add the propagated numerical
bound before testing the caller's tolerance. Splitting is deterministic and
bounded to depth 16 and the path-cell cap. The first primitive controls retain
tangents and the final endpoint is set to the authored fixed-point endpoint.
Quadratic conversion is exact algebraically, followed by one final half-away
rounding of each control coordinate. Local tolerance must be obtained from the
output tolerance and the transform's maximum absolute row sum, rounded down;
nonuniform scales and reflections are covered by laws. These approximation
bounds describe the parsed fixed-point input; source coordinate/angle
quantization is a separate admission error, not hidden inside the cubic bound.

The first native stroke contract is opaque sRGB. Width zero paints nothing;
invalid cap/join/miter/dash values and nonopaque strokes are refused. The SVG
producer will normalize zero-only dashes to solid; PDF receives real odd/even
arrays and a resolved native phase; producers use `vp-dash-phase` for signed
SVG offsets before building a command. Stroke alpha and paint servers remain part of their
planned paint slices. Control-hull bounds, expanded by cap/miter reach, are
conservative; they deliberately do not claim exact painted extents.

### Independent geometry reference

`bb vectorpath` renders `test/vectorpath/geometry.path` directly through kin in
all four test drivers, requires byte identity, checks the PDF with qpdf and
requires native curve/fill/stroke/clip/transform operators and no image XObject.
An independently authored SVG/HTML sheet contains the same authored path data,
with evenodd holes, rotated/radius-corrected arcs, smooth curves, zero-length
round-capped segments, odd dash arrays, nonuniform transforms and curved clips.
Chrome prints that sheet; nome does not parse its SVG. Compressed independent
whole-page and 288-dpi RGB observations are pinned in
`test/vectorpath/chrome-reference.json`; regeneration is explicit. The shared
CDP print helper permits zero declared fonts for this font-free sheet; the
acceptance corpus still requires and validates its pinned font faces.

Twenty new laws take the native suites from 899 to 919 each, covering grammar,
long-number half boundaries, exact quadratic controls, arc endpoints/tangents
and sampled radial error, rotated ellipse equations, fractional half-chords,
precision/range refusal, composition/reflection, transformed error budgets,
conservative stroke bounds, dash periodicity, display scopes and literal PDF
operators. Four compiled source mutants make Go assertions RED: an incorrect
quadratic control, reversed arc cross product, changed PDF line cap, and
implicit moveto operands staying moveto. All sources restore in finally; the
final source tree is re-emitted and the full unit/engine suites rerun.

The independent geometry comparison passes with unchanged fixed thresholds:
whole-page MAE 0.0009965278 / ink difference 0.013138867, RGB region MAE
0.0005205690 / ink difference 0.0077850062. All four native files are identical.
No original engine expectation or acceptance allowance changes. The published
fill-rule enum is `ra-nonzero=0`, `ra-evenodd=1`; the new semantic fixtures use
those values. The original SVG/MathML production references are not regenerated
by this primitive gate.

The RGB references also pin the complete region descriptors (page, position,
size, DPI and thresholds). Verification rejects a descriptor change before
rendering, even when dimensions or sampled pixels happen to match. A negative
control moves only a stored region's coordinate metadata and requires refusal;
a comparator source mutation disabling that check must turn the control RED.
This closes a stale-region hole discovered during the Slice 1 reference audit;
explicit regeneration adds the descriptors without changing reference pixels.

The stale-region comparator mutation is assertion RED and restored, in addition
to the four compiled geometry/parser/PDF mutants. The final re-emission is
current. The unchanged-PDF audit compares the frozen D1144 four-host drivers
to the final Slice 1 drivers for all 402 tracked HTML inputs (including all 36
acceptance documents), seven generated books (3/6/12/24/48/96/192 chapters) and
200 generated invoices/letters: **609 inputs in each of Go/Rust/Java/C#**,
zero before/after differences and zero cross-host differences. Sources and
resource roots are identical for each pair. Every acceptance metric, threshold
and raw text edit is exactly equal to Slice 0: 24 PASS / 12 expected FAIL.

A live refresh exposed a CDP cleanup race: closing a tab through that tab's own
WebSocket can destroy the reply before delivery, leaving a written PDF followed
by the timeout guard. The harness refused that incomplete reference. Cleanup
now uses the browser's independent `/json/close/<target>` HTTP endpoint; the
print readiness check also requires the expected document URL and complete
state. A repeated full live run captures all 36 references successfully, with
identical pixels/words/sizes/fingerprints; only pinned region descriptors are
added to the stored observations. No timeout or comparator tolerance is raised.

### SVG-free whole-document cost
The frozen D1144 and final Go library trees compile the same existing
`smalldocsgo.go` and `benchdoc.go` harness sources, same compiler/flags and
fonts. One warm-up precedes seven interleaved pairs, with AB/BA order alternating.
CPU is child user+system time, including GC and process startup. Book CPU also
includes the stage harness's common diagnostic extra Expand; this is a
paired process comparison, not isolated Emit timing. The machine is loaded.
| Workload | Before CPU min / median (s) | After CPU min / median (s) |
|---|---:|---:|
| 200 small invoices/letters, 7 pairs | 2.4073 / 2.4706 | 2.4211 / 2.4782 |
| 48-chapter book, 7 pairs | 4.2970 / 4.3753 | 4.3877 / 4.4699 |
| 48-chapter book, 11-pair repeat | 4.3562 / 4.5135 | 4.3147 / 4.4950 |

The initial small median is +0.3%; the initial book +2.2% prompted the
11-pair repeat, whose book median is -0.4%. Ranges overlap; the book slowdown
is not reproduced. Small runs produce the same 211 pages / 4412487 bytes,
and the book the same 18922 elements / 2901953 PDF bytes. This measures the
SVG-free path only. SVG cold/warm asset and symbol reuse costs require the
production input/cache slices and remain unclaimed.

The two embedded warm-CDP clients in `chromebench` use the same independent
HTTP target-close channel; `smalldocscdp.mjs` already used it. Process-model
benchmarks retain their cold/warm distinction and every browser launch retains
the clone-prevention feature flag.

The direct entrypoints also complete: `bb bench-doc 48 3` gives best total
4319.0 ms (18922 elements, 2901953 PDF bytes);
`bench/path10x/smalldocs.sh 200` completes both one-process arms and all 200
interleaved Chrome/Go/Rust jobs. Both native one-process arms produce 211 pages
and 4412487 bytes; Rust reports 1.2420 CPU-s, Go 4.6146 wall-s / 3.990 CPU-s.
These standalone numbers are informational under load (17.19 to 13.80), not
paired before/after evidence; the interleaved measurements above are the
comparison. Chrome reuses one browser and finishes without a clone cleanup step.

`chromebench "3" 2` completes both fresh-process and warm-CDP modes with the
new target-close path; all embedded Node clients pass syntax checking. The live corpus and geometry initially left zero clone children. A later
inspection finds one clone born at 18:19:49, before the 18:28 small-document
and 18:34 cold/warm benchmark runs; a separate default-profile Chrome is also
running. Neither benchmark leaves a newer clone. That existing directory and
all unrelated processes are preserved; no cleanup infers ownership merely
from a before/after directory difference.

Version queries also pass `MacAppCodeSignClone` explicitly disabled, including
acceptance and both benchmark entrypoints; the reported pinned version is
unchanged. Final comparator controls pass after the cleanup/version changes.

## Slice 2 implementation and evidence (D1148)

The production image route now retains immutable SVG source/style arenas in
kin. `xmlread` handles case-sensitive qualified names, namespace URI identity,
scoped bindings and duplicate expanded attributes, UTF-8, BOM UTF-16 (including
surrogates), XML declarations, comments, CDATA and bounded entity expansion.
It accepts external doctype identifiers without opening them. External and
parameter entities are refused; internal entities support literal text and
references, with bounded recursion and output. Markup-valued entity replacement
is explicitly outside this static reader's subset and is refused. Malformed
input leaves no partial tree. Limits are 1 MiB encoded input, 8192 nodes,
128 element nesting levels, 256 internal entities, 16 expansion levels and
2 Mi codepoints of expanded text.

`svgstyle` reuses the CSS tokenizer, declaration parser and selector matcher.
Presentation declarations have author origin, zero specificity and source order
before embedded sheets; style attributes and `!important` retain their cascade
order. Inheritance and `currentColor` remain instance-independent source facts.
The supported paint properties are color/fill/stroke, fill-rule, stroke width,
cap/join/miter/dashes/offset, display/visibility and viewport overflow. Solid
paints are opaque sRGB. Full inline HTML cascade, namespace-selector syntax,
custom properties, paint servers and compositing stay on their later slices.
Foreign type and unprefixed attribute matching now preserves case and attribute
namespace. Existing folded selector buckets remain conservative candidate
filters; they never establish a match.

`svgparse`, `svgpaint` and the Slice 1 path modules supply nested SVG viewports,
all nine preserve-aspect alignments with meet/slice/none, ordered affine
transforms, rectangles/rounded corners, circles/ellipses, lines, polylines,
polygons and the complete path grammar. SVG element paths retain their complete
valid prefix after a malformed suffix; the original transactional `sp-parse`
contract remains unchanged. Translation and rotation-center operands parse at
path precision; scale/angle/matrix coefficients retain Q16. Arc budgets are
pulled through the composed matrix before conversion. Used viewport extents
are checked before multiplying LU into path units. Form normalization uses
fifteen rounded decimal places rather than a low-precision binary reciprocal.

Natural width/height and ratio remain independent. Missing dimensions are -1;
percentage source dimensions are not natural sizes. Image tables keep their
existing layout on SVG-free documents and add a tagged metadata tail only for
SVG. A sparse model record carries SVG percentage-sizing dependencies without
growing every box. Shared replaced-size products use I64 while preserving the
existing quotient policy. Object fitting and SVG viewport fitting operate at
their separate boundaries. Resolve's suspended program includes SVG dependency
policy before advancement; image documents never fetch external references.

`ef-svg-project` resolves viewport-specific tapes during projection. PDF emission
has no SVG parsing, selector matching, URL resolution or fetching. `svgimage`
assigns equivalent asset/size variants document-local Forms; occurrence owners
stay outside those Forms. The encoded source and parsed arenas survive bundle
round trips. Native hosts only bind storage, arenas and requested I/O.

The initial 15 production assertions against the frozen Slice 1 Go library pass
3/15. The implementation also exposed a pre-existing layout gap: atomic inline
images inside positioned paragraphs had no placement because their owners were
placed later. A second placement pass restricted to newly placed owners repairs
that join without duplicating ordinary-flow images. A font-backed production
assertion pins the case. A PDF lexical assertion and the qpdf-backed SVG gate
pin valid Form stream dictionaries, alongside operator/no-raster/reuse checks.

Twelve new laws take the native suites from 919 to **931 laws each** in
Go/Rust/C#. The engine suite is **1445/1445**, including twenty new production
assertions. Five compiled mutants produce assertion RED: XML ampersand decoding,
viewBox ratio, default viewport alignment, positioned inline placement and Form
variant reuse. A first placement mutation was a compile failure and is excluded;
the corrected placement mutation fails its production assertion. Every mutant
restores in finally; the exact source tree is re-emitted and unit/engine rerun.

The fresh four-host SVG gate produces identical, qpdf-valid logo PDFs: **one
Form, one Do and zero Image XObjects**, with native m/l/c/f operators. The pinned
Chrome comparison passes unchanged thresholds: whole-page MAE 0.0026793301 /
ink difference 0.0113850477, RGB-region MAE 0.0018965183 / ink difference
0.0037795425, with identical text. The repeated-logo engine case independently
requires one Form and two invocations. Acceptance self is **36/36**; stored
verification is **26 PASS / 10 remaining FAIL**, retaining all original 24 passes
and adding `invoice-svg-logo` and `shipping-svg-code`. References, thresholds and
text allowances are unchanged.

The current committed inventory has 403 tracked HTML inputs (Slice 1's new
geometry HTML adds one to its earlier 402-input inventory), seven generated
books (3/6/12/24/48/96/192 chapters) and 200 small invoices/letters: **610 inputs
in each of four hosts**. Compared with frozen Slice 1 drivers, all **607
unaffected inputs are byte-identical**. Exactly three SVG-affected fixtures
change: invoice-svg-logo, shipping-svg-code and svg-image-contexts. No cross-host
difference occurs on any of the 610 inputs.

The bundle assertions cover retained encoded and parsed SVG arenas, and the
asset-level round trip repaints identical commands without XML parsing. A new
whole-Document replay probe exposed the pre-existing generic Unmarshal gap:
its cascade arenas are empty, so projecting an unmarshaled document panics
before reaching SVG. This slice does not claim generic Document replay.

The same Go harness sources compile against frozen Slice 1 and final Slice 2
libraries. After one warm-up per arm, seven interleaved AB/BA pairs measure
child user+system CPU, including process startup and GC. The book includes the
common diagnostic extra Expand; this is whole-process cost, not isolated Emit.

| SVG-free workload | Before CPU min / median (s) | After CPU min / median (s) |
|---|---:|---:|
| 200 small invoices/letters, 7 pairs | 2.4308 / 2.4620 | 2.4116 / 2.4554 |
| 48-chapter book, 7 pairs | 4.2783 / 4.3703 | 4.3910 / 4.4605 |
| 48-chapter book, 11-pair repeat | 4.2307 / 4.3103 | 4.2446 / 4.3025 |

Small-document median CPU is -0.3%. The first book median was +2.1%, prompting
the longer repeat; its median is -0.2%, with overlapping ranges. No repeatable
SVG-free regression is observed. Output totals remain 211 pages / 4412487 bytes
for the small batch and 18922 elements / 2901953 bytes for the book.
`bb bench-doc 48 3` also completes, best total 4125.9 ms.

A real `invoice-svg-logo` batch uses 100 independent documents per process,
identical fixture bytes and fixed clock/entropy. Seven interleaved pairs compare
new-engine-per-job (cold) with one engine per batch (warm). Median CPU is
0.7306 s cold / 0.7239 s warm; minima are 0.7103 / 0.7120 s. All 1400 measured
PDFs share SHA-256
`abfc4702cad117a833fe9d28e5ea7fa49a4c9eed44974d519e14e30f8356f494` and total
1652400 bytes per batch. These Slice 2 numbers are the baseline: warm here means
engine reuse, with no cross-document parsed-asset cache until Slice 3. The cold
arm includes engine construction; both arms resolve each document independently.

`bench/path10x/smalldocs.sh 200` completes its two one-process native arms and
all 200 interleaved browser/Go/Rust jobs. Both native batches produce 211 pages
and 4412487 bytes; Rust reports 1.2045 CPU-s and Go 2.390 child user+system CPU-s
(2.1635 s in-harness wall time). Standalone timings are informational, not the
paired regression comparison above. The browser retains the clone-prevention
flag and its independent HTTP target-close cleanup.

Forty-four distinct required/affected gates pass sequentially, exit zero and no
FAIL: unit, engine, limits, identity, driver, check, harnesses, vectorpath, paint,
pdfwrite, pdffont, pdfimage, pdfpage, transform, clip, background, roles, conform,
settings, embedders, hosts, values, ua, cascade, computed, linebox, positioned,
tables, objectfit, bidi, shape, script, floats, exclusion, pagecol, multicol,
fragmentainer, repeat, taskport, acceptance-check, svginput, boxtree, logical and
absolute. Post-commit drift is the forty-fifth gate, before push. Check and
positioned harness module lists now include newly reached dependencies. Final
unit/engine and harness checks run again after documentation and restoration.
Each native host shrinks overall (201 additions / 237 removals together); all
new runtime policy is kin. Disk remains above 60 GiB throughout.

## Slice 3 implementation and evidence (D1149)

Minimal inline SVG roots are atomic replaced elements. `svginline` normalizes
SVG nodes from the HTML foreign-content tree into the shared source arenas,
including local definitions in other SVG roots in the same document tree.
Templates outside that tree do not participate. This boundary deliberately
retains isolated SVG styling; full inheritance/cascade from HTML and geometry
CSS remain Slice 4. Local presentation attributes, embedded SVG styles and
style attributes already work through the shared style machinery.

`svgindex` stores source-order IDs with exact UTF-8 collision checks; fragment
percent escapes decode before lookup. `svgref` reads immutable closed graphs.
`svgresolve` resolves all reference URLs and target IDs in Stage 1, discovers
fragmentless canonical external URLs through D1125, and closes transitive
external references against each source's own base. Absolute references to the
current source remain local. Image mode never requests external references,
even when another inline use of the same URL enables those dependencies.
Missing/deferred resources preserve existing resolve outcomes and retry rules.
Ancestor references are rejected during linking; an active (source, element)
stack suppresses cyclic branches during geometry without suppressing valid
siblings. SVG 2 href takes precedence over XLink even when empty.

`svgstyle/ss-shadow` builds a selector topology view once per referenced source
root. It preserves source IDs/attributes while bounding parent and sibling
matching at that root. Inherited paint comes from the use instance, rather
than defs ancestors. Computed dash numbers cross source boundaries as values,
never as offsets into another source's arena. Symbol/SVG viewports use explicit
use dimensions or source defaults, x/y and target transforms; dimensions on an
ordinary referenced shape do not create a viewport. The implementation follows
[SVG 2 structure and use](https://www.w3.org/TR/SVG2/struct.html).

Projection resolves nested instance tapes and conservative paint bounds,
including transformed overflow and native stroke reach. Display-list opcode 15
carries used viewport, bounds and child commands. Emission registers children
before parents, rewrites these resolved instances to resource invocations and
shares equivalent symbol variants by commands, viewport and bounds. Equivalent
whole-image variants also share across URL aliases. Form resources name only
the children invoked there; no PDF object IDs enter the parsed cache.

`svgcache` is an engine-owned, synchronized, immutable parsed-asset FIFO with a
1048576-cell logical budget. Exact keys include canonical resource identity,
actual fetched bytes as version, originating base URL, processing mode and
parser revision. Oversize entries bypass it; unsuccessful XML parses never
enter it. Each document still fetches through its own registry before consulting
the parsed cache, so changed bytes and deferred responses remain observable.
Native hosts only bind storage/synchronization and requested I/O. The complete
image-header bundle codec moves into kin; native hosts shrink overall by 43
lines (97 added, 140 removed). Closed asset graph/header round trips repaint
identical commands without XML reparsing. The generic Document replay gap
recorded under Slice 2 remains outside this claim.

Bounds are explicit: 64 external sources, a 4194304-cell source catalog,
4194304-cell scoped-style variants, 262144 cells of bound reference edges and
64 active use references; source trees retain the XML/node/depth limits above.
Encoded closed assets admit at most 16777216 cells. Exhaustion refuses the
bounded operation instead of allowing unbounded graph growth.

Fourteen new unit laws take the suites from 931 to **945 each** in Go/Rust/C#.
The engine suite is **1470/1470**, including 25 new production assertions;
the initial 16 checks against the frozen Slice 2 library passed 4/16. New laws
cover every cache-key field, immutable hits and eviction, exact/escaped IDs,
href precedence, use inheritance, selector ancestry/sibling boundaries,
viewport defaults/overrides, zero dimensions, cycles, absolute self references,
closed-graph/header round trips, stroke/overflow bounds and cross-source dashes.
Five compiled mutants fail assertions: ignored cache processing mode, leaked
selector ancestors, admitted ancestor cycles, disabled symbol Form reuse and
disabled equivalent-image reuse across aliases. All restore in finally, then
exact-source unit/engine gates pass after re-emission.

The loopback-HTTP SVG gate produces identical qpdf-valid PDFs in all four hosts.
The sprite invoice has **two Forms and four Do operators** (outer SVG plus one
shared symbol, invoked three times); the logo remains **one Form and one Do**.
Neither has an Image XObject. Each driver repeats the document, renders another
SVG document in the same engine, then repeats the original, requiring exact
PDF equality. HTTP request recording verifies real resource fetches in those
jobs. A three-URL-alias case additionally requires one Form/three Do with
identical bytes across all four hosts in both serial and parallel Task modes.

Unchanged Chrome thresholds pass sprite whole-page MAE **0.0021411356** / ink
**0.0151973789**, and 288-dpi RGB-region MAE **0.0009350575** / ink
**0.0031849858**, with exact text. Logo scores and bytes remain exactly Slice 2.
References, thresholds and exact-edit allowances are unchanged.

Acceptance self is **36/36**. Full stored verification is **28 PASS / 8 remaining
FAIL**, retaining every Slice 2 pass and adding `invoice-svg-sprites` and
`invoice-inline-svg`. Passing the latter fixture does not complete Slice 4's
full HTML/SVG cascade and geometry-CSS scope. Remaining failures are visible:

| Document | Whole-page MAE / ink | Text diff | RGB-region MAE / ink |
|---|---:|---:|---:|
| svg-image-contexts | 0.25468709 / 1.46830357 | 0 | 0.45594723 / 1.93835487 |
| report-svg-gradients | 0.20954779 / 0.49750459 | 0 | 0.50962589 / 0.50962589 |
| svg-compositing-tagged | 0.14931250 / 0.61502648 | 0 | 0.31085766 / 0.66894727 |
| report-svg-chart | 0.00311949 / 0.16422934 | 0.14285714 | 0.00474694 / 0.20995451 |
| svg-patterns-diagram | 0.26416340 / 0.63411680 | 0 | 0.67899028 / 0.68979577 |
| report-math-inline | 0.00793811 / 0.50738260 | 0.21428571 | 0.01712339 / 1.14975075 |
| report-math-formulas | 0.01772917 / 0.76744618 | 0.35714286 | 0.04019318 / 1.16586315 |
| report-math-matrices | 0.01317729 / 0.64028741 | 0.53846154 | 0.02548911 / 1.00000000 |

All have one page in both engines. Later gradient/compositing/pattern/text/
MathML slices remain open; no unsupported-paint exclusion is added.

The full **610-input audit in each of four hosts** compares frozen Slice 2
against final Slice 3, including all 403 tracked HTML files, 200 generated small
documents and seven books through 192 chapters. All **603 unaffected inputs
are byte-identical**, including every SVG-free input. Exactly seven inputs
change: invoice-inline-svg, invoice-svg-sprites, report-svg-chart,
report-svg-gradients, svg-compositing-tagged, svg-patterns-diagram and the inline
vectorpath/geometry sheet. Every changed input contains inline SVG. **Zero
cross-host differences** occur across all 610 inputs. The Slice 2 audit above
independently compares its 610-input inventory against Slice 1.

Performance compiles the same existing Go harness sources against frozen Slice
2 and final Slice 3, with one warm-up per arm and seven interleaved AB/BA pairs.
Samples are whole-process child user+system CPU, including startup and GC. The
book retains the common diagnostic extra Expand. Every output total is stable:
small batch 211 pages / 4412487 bytes, book 18922 elements / 2901953 bytes.

| SVG-free workload | Slice 2 CPU min / median (s) | Slice 3 CPU min / median (s) |
|---|---:|---:|
| 200 small documents, 7 pairs | 2.4995 / 2.5637 | 2.5040 / 2.5681 |
| 48-chapter book, 7 pairs | 4.1772 / 4.3725 | 4.2332 / 4.4279 |

Small median CPU is +0.2%, within the observed noise. The initial book median
is +1.3%; this prompted the longer interleaved repeat below rather than
treating the loaded machine's first set as conclusive.

The reproducible cache benchmark is now `bench/path10x/svglogos.py`, using
`svglogos.go` against `--build /tmp/nome-svg-s3-final/build/go` (or any frozen
four-host driver build's Go directory), with `--output` selecting its JSON.
It checks free disk before building and sampling, uses fixed clock/entropy,
and verifies the SHA-256 of every cold/warm PDF. Each pair renders 100
independent invoices, cold with a new engine per job or warm with one engine
per batch. Each document still resolves/fetches independently; only parsed
assets persist. Successful immutable hits and actual-byte invalidation have
separate unit/engine assertions.

Seven interleaved pairs produce cold CPU min/median **0.7507 / 1.0450 s** and
warm **0.7458 / 0.9463 s**. Scheduling/load spread is substantial; these numbers
do not establish a precise isolated cache speedup. Every measured PDF retains
Slice 2 SHA-256 `abfc4702cad117a833fe9d28e5ea7fa49a4c9eed44974d519e14e30f8356f494`,
with 1652400 bytes per 100-invoice batch. The benchmark source hash is
`631404fa37700e5f722f6849d799ab79e39c7feb90b838fd102458ecc6427be3`.
`bb bench-doc 48 3` completes with best total **4821.1 ms**; its absolute wall
time is informational, separate from the paired CPU comparison.

`bench/path10x/smalldocs.sh 200` completes both one-process native batches and
all 200 interleaved browser/Go/Rust jobs. Both native batches retain 211 pages
and 4412487 bytes. Rust reports 1.2911 CPU-s; Go reports 3.130 user+system CPU-s
and 6.7445 in-harness wall seconds. System load averages start at 77.38 and end
at 34.77. These standalone absolute times are informational; they do not replace
the paired regression comparison. Chrome clone prevention and own-target cleanup
remain enabled.

The 11-pair book repeat gives Slice 2 CPU min/median **4.2500 / 4.4145 s**
and Slice 3 **4.3262 / 4.3942 s**, a **-0.5% median** change with overlapping
ranges. The initial +1.3% does not repeat; no repeatable SVG-free regression is
observed. Both the initial result and the longer repeat are retained here.

The same forty-four required/affected gates listed under Slice 2 pass
sequentially with exit zero and no FAIL, including fresh unit/engine after
mutation restoration, acceptance-check36/36, svginput and all layout/PDF/task
gates. All 129 harnesses compile. Documentation/roadmap checks run again after
the final evidence update. Post-commit drift is gate forty-five before push.
Each native host shrinks, all runtime policy remains kin, and free disk stays
well above the 10 GiB stop threshold (about 51 GiB at final validation).


## Slice 4: HTML cascade and inline viewports (D1150)

Inline SVG now consumes the HTML document's actual winning declarations,
including linked sheets, author layers, important declarations, custom
properties, inheritance across the HTML/SVG boundary and invalid-at-computed
value fallback. Valid presentation attributes enter an anonymous first author
layer with zero specificity. Main-cascade computed values replace isolated
fallback candidates, so an invalid var() cannot resurrect a losing attribute.
SVG `stroke` is corrected from the upstream shorthand classification to a
paint longhand with initial `none`; 508 property rows remain stable.

Namespace selectors resolve prefixes to URI identity. Default namespaces apply
to type/universal selectors and implicit universals, with the Selectors 4
`:is()`/`:where()` subject exception; attributes default to no namespace.
Explicit any/none/prefixed attributes, arbitrary XML namespaces, URI aliases,
exact SVG names and HTML case folding are covered. D1105 name verdicts, hashes,
and type buckets carry the same namespace/case distinction. Truncated namespace
and attribute syntax refuses without reading past token arenas.
[Selectors 4](https://www.w3.org/TR/selectors/),
[SVG presentation attributes](https://www.w3.org/TR/SVG/styling.html).

CSS geometry reaches supported SVG shapes. Inline roots reuse the existing
replaced sizing and baseline machinery with independent intrinsic dimensions
and viewBox ratios. The supplementary pinned Chrome 155 document covers
attribute/CSS sizing, auto ratio height, nested percentage viewports, baseline,
middle/top/bottom/text-top/text-bottom, pixel and percentage vertical-align,
and visible overflow. Nested SVG's viewport uses its width/height attributes:
Chrome reports computed CSS 48x24 but paints its authored 96x32 viewport in the
cross-check. The initial mismatch was corrected to browser behavior, without
changing thresholds. Image-document roots remain clipped; inline visible
canvas bounds reach the PDF Form BBox. Native lines/cubics remain representable
at scales for which arc subdivision has no admissible error budget.

Nineteen production assertions take engine **1470 -> 1489**; thirteen new laws
take unit **945 -> 958** in Go, Rust and C#. The first fourteen assertions ran
against Slice 3 and only four passed. Five compiled mutants turn assertions
RED: ignored namespace URI, folded foreign-name cache, disabled main cascade
transfer, ignored CSS geometry and swapped overflow processing modes. All are
restored in finally; emission and exact-tree engine/unit pass afterward.

`invoice-inline-svg` is one Form/one Do/zero Image XObjects, byte-identical
across four hosts. Logo and sprite proofs and warm/reordered/HTTP/Task checks
remain green. The supplementary layout is also four identical qpdf-valid vector
PDFs. Its page MAE/ink are **0.002314951 / 0.051205595**; the 288-dpi RGB layout
region is **0.002929790 / 0.063290669**, and the visible-overflow region is
**0.000519905 / 0.002309469**. Original 36-document references and allowances are
unchanged. acceptance-check is **36/36**; stored verification is **28 PASS /
8 remaining FAIL**, preserving all previous passes.

All **610** pre-existing tracked HTML/render/acceptance, seven books and 200
small-document inputs are byte-identical before/after in **each of four hosts**;
zero cross-host differences. Supplemental browser references live separately
under svginput and do not alter the original corpus fingerprints.

SVG-free performance uses frozen Slice 3 versus final Slice 4 Go libraries,
one warm-up per arm and eleven alternating-order CPU pairs, summing child user
and system time. Inputs/output totals are identical: 200 documents, 211 pages,
4,412,487 bytes; book48, 18,922 elements, 2,901,953 bytes. An initial unoptimized
measurement was +19.4% small / +12.8% book median. Namespace operands now compile
known URIs to integer comparisons, HTML-qualified type rules omit foreign
buckets, and the typed selector offset is reused rather than rescanned.

| Workload | Before CPU min / median (s) | After CPU min / median (s) | Median change |
|---|---:|---:|---:|
| small | 2.402924 / 2.468665 | 2.457343 / 2.504874 | +1.5% |
| book | 4.187035 / 4.311214 | 4.308298 / 4.386633 | +1.7% |

The final separate-process medians are +1.5% small and +1.7% book.
A 1200-document CPU profile attributes the larger residual to Go/macOS heap
page handling: madvise rises 6.53 -> 7.09 CPU-s, while main execution samples
fall 2.98 -> 2.76s. Exact allocation totals for 200 documents are
4,148,350,512 -> 4,148,408,768 bytes (0.0014%); allocation counts are
3,038,375 -> 3,038,595. No runtime settings are changed.

`bench/path10x/svgfree.py --before BUILD --after BUILD --output DIR`
is the reproducible same-process control. It compiles both frozen libraries under separate Go
package roots into one executable, with the same compiler flags and shared
allocator/OS process. One warm-up per library, then eleven alternating whole
batches include child user+system CPU through getrusage(RUSAGE_SELF). The small
batch has the same 211 pages / 4,412,487 bytes. The book control measures the
actual render once (385 pages / 2,901,953 bytes), without benchdoc's diagnostic
extra Expand. Every output count is checked.

| Shared-process control | Before min / median (s) | After min / median (s) |
|---|---:|---:|
| 200 small documents | 2.572124 / 2.688564 | 2.604638 / 2.701940 |
| 48-chapter book | 4.013504 / 4.107157 | 4.030662 / 4.069887 |

Control medians are +0.5% small and -0.9% book, with overlapping ranges and
paired differences in both directions. No repeatable SVG-free regression is
observed after eliminating per-selector URI arenas and decoding literal ASCII
keywords directly. Escaped keywords/URIs keep the decoded path and laws.
The initial and final standalone measurements are retained above; these controls
do not replace the standalone total CPU observations.

The committed utility also completes a fresh three-pair verification with the
same output totals. Small CPU min/median is 2.667419/2.680927 before and
2.643938/2.839508 after; book is 4.197090/4.206062 before and
4.247598/4.288805 after. Those short-run median changes (+5.9%/+2.0%) are
retained alongside the eleven-pair controls; the small ranges overlap and its
paired deltas have both signs. They illustrate the remaining measurement
variance, rather than establishing zero cost from host agreement.

Both required benchmark entrypoints complete: `bb bench-doc 48 3` and
`bench/path10x/smalldocs.sh 200`. Forty-seven required/affected gates pass
sequentially with exit zero and no FAIL: unit, engine, limits, identity, driver,
check, harnesses, vectorpath, paint, pdfwrite, pdffont, pdfimage, pdfpage,
transform, clip, background, roles, conform, settings, embedders, hosts, values,
ua, cascade, computed, linebox, positioned, tables, objectfit, bidi, shape,
script, floats, exclusion, pagecol, multicol, fragmentainer, repeat, taskport,
acceptance-check, boxtree, logical, absolute, selectors, cssparse, counters,
props. All 129 harnesses compile; selector corpus 393/393 and specificity 13/13.
The svginput proof and post-commit drift are additional checks. All runtime
logic is kin; hosts only pass existing cascade arenas, with zero line growth.
Disk stays above 10 GiB (42 GiB at final validation).


## Slice 5: vector image consumers and nested images (D1151)

All existing production image consumers now accept SVG. CSS backgrounds project
at the background lattice's used tile size and emit a reusable Form inside a
native tiling pattern. Independent natural width/height/ratio, including absent
values and density, live in sparse tails after the unchanged dense CSS and
background tables. List images, generated `content:url()` and ordinary images
share the same resolved source/variant contract. `<img>` contain/cover/none and
bottom/right object positioning use the existing object-fit arithmetic.
Border-image has grammar/shorthand/property metadata, but **no production
border-image paint consumer exists** in nome; this slice adds none.

The resolve state machine closes nested `<image>` references for inline sources
and embedded data images for secure-static SVG image documents. Source catalog
identity includes URL and processing mode, so an external `<use>` cannot broaden
a shared image source's permissions. Dependency rows never attach as HTML image
nodes. Final CSS-only reference linking also closes local symbols and embedded
data dependencies, and is requested only when vector sources exist. Parser
revision is four. Source and catalog expansion remain bounded to 64 sources and
4 MiCells; long data origins retain secure-static restrictions.

Projection fits raster and SVG image children, supports automatic dimensions,
and retains branch-local cycle refusal. Nested SVG remains a vector instance;
raster children carry resolved codec/encoded bytes, with no URLs, selectors or
fetching in emission. The PNG/JPEG image-row decoder is factored unchanged into
imagecodec. Document-local row comparison reuses identical encoded images,
palettes and masks, and equivalent vector geometry reuses Forms.

The referencing image owns aspect fitting; an embedded SVG root uses `none`,
as specified by [SVG 2 embedded content §12.3](https://www.w3.org/TR/SVG2/embedded.html).
Native engine assertions cover SVG meet/slice/none and natural/one-axis sizing.
Chrome 155 ignores slice on SVG image sources: its pixels stay at default meet,
while nome implements the cited SVG 2 rule. The browser supplement therefore
checks SVG meet/none and raster meet/none/slice; no comparator threshold is
changed to conceal that browser difference.

The real consumers exposed three pre-existing connection gaps. Atomic image
placement now uses the hanging glyph offset of an outside marker, and the
marker's private measuring paragraph cannot duplicate its occurrence. Positioned
paragraphs finish their inline-block placements for SVG consumers before placing
nested atomic images. Anonymous box grouping allocates parents after children,
so SVG consumers use an actual child-before-parent text order rather than reverse
allocation order. Native rectangular HTML overflow bounds for vector image
occurrences live in another sparse tail; SVG-free image tables retain their
dense representation and direct paint path. The overflow law checks independent
physical axes and exact LayoutUnit bounds. An additional law prevents an
extreme negative object-position percentage from impersonating a clip footer;
the clip marker occupies a field that is Boolean in the dense representation.

Forty-four new production assertions take engine **1489 -> 1533**. The first
41 corrected, font-backed checks run against frozen Slice 4 score **15/41**.
Eight laws take unit **958 -> 966**, green in Go, Rust and C#. Existing law
expectations are unchanged. Five compiled mutants are assertion RED: ignored
background projection, lost intrinsic absence, disabled nested image painting,
disabled ancestor clipping and removed one-pixel barcode bars. The last still
produces valid vector PDFs; the independent 288-dpi check rejects region
MAE **0.056936553** / ink **0.162995595**. All mutants restore in finally,
re-emission and exact-tree unit/engine pass afterward.

Four identical qpdf-valid `svg-image-contexts` PDFs contain **three Forms / four
Do / zero Image XObjects**, including the native background pattern. Whole-page
MAE/ink is **0.005080678 / 0.028972763**; its 288-dpi RGB region is
**0.007765162 / 0.032791699**, with exact text. `shipping-svg-code` is one Form /
one Do / zero Images: whole-page **0.001124796 / 0.007284054**, and its graphic
region is **pixel-exact** (both errors zero). Logo, sprite, inline invoice,
warm/reordered cache, HTTP, alias and serial/parallel Task proofs stay green.

The consumer supplement covers repeat/Form reuse, ratio-only/bare backgrounds,
list/generated images and all three object fits: page MAE/ink
**0.002445057 / 0.022378043**, RGB **0.002778030 / 0.022629219**, zero Images.
The nested supplement reuses SVG, PNG and JPEG children, checks href precedence,
SVG meet/none and raster aspect fitting: page **0.005366830 / 0.026472452**, RGB
**0.003501113 / 0.016299957**. It contains exactly **two original raster Image
XObjects**, with SVG content still vector. Each supplement is identical across
all four hosts. The three supplemental HTML documents now state their base URL;
resource inventory ignores base declarations as non-fetches and fingerprints
the actual closure. Recaptured Slice 4 supplemental pixels, words, page sizes,
Chrome pin, regions and settings are exactly unchanged; only source/resource
hash metadata moves. The original 36-document references/thresholds stay intact.

acceptance-check is **36/36**; stored `bb acceptance --verify` is **29 PASS /
7 remaining FAIL**, preserving every previous pass and adding image-contexts.
Remaining failures belong to gradients, compositing, text, patterns and the
three MathML slices. No pending-slice metadata excludes a comparison.

All **611** tracked HTML/render/acceptance/book/small inputs are compared in
each of four hosts against frozen final Slice 4. **610** unaffected inputs
are byte-identical; zero cross-host differences. Changed SVG inputs:

- `test/acceptance/svg-image-contexts.html`

SVG-free performance uses eleven alternating CPU pairs in one executable with
both frozen Go libraries, identical compiler flags and a shared allocator;
user+system time comes from getrusage. One warm-up per arm precedes whole
batches. Every small batch remains 200 documents / 211 pages / 4,412,487 bytes;
the actual book render is 385 pages / 2,901,953 bytes.

| Workload | Before CPU min / median (s) | After CPU min / median (s) | Median-arm change | Median paired change |
|---|---:|---:|---:|---:|
| small | 2.566723 / 2.692986 | 2.461930 / 2.597052 | -3.6% | -4.1% |
| book | 4.002174 / 4.222622 | 4.133714 / 4.196807 | -0.6% | -0.6% |

Both median-arm totals decrease in these eleven-pair runs (small -3.6%, book
-0.6%); no SVG-free throughput regression is observed under this control.

Both required benchmark entrypoints also complete: `bb bench-doc 48 3` and
`bench/path10x/smalldocs.sh 200`. Raw interleaved sample handling and the
separate-process/heap-page caveats are the same as Slice 4; the numbers above
retain whole-render costs rather than a parser microbenchmark.

Fifty-three required/affected gates pass sequentially with exit zero/no FAIL:
unit, engine, limits, identity, driver, check, harnesses, vectorpath, paint, pdfwrite, pdffont, pdfimage, pdfpage, transform, clip, background, roles, conform, settings, embedders, hosts, values, ua, cascade, computed, linebox, positioned, tables, objectfit, bidi, shape, script, floats, exclusion, pagecol, multicol, fragmentainer, repeat, taskport, acceptance-check, boxtree, logical, absolute, selectors, cssparse, counters, props, lines, marker, wspace, linefrag, breakprop, earlybreak. The vector proof and post-commit
drift are additional checks. Native hosts shrink **31 lines** overall; every
new loading, layout, painting, caching and codec decision stays in kin.
Disk remains above 10 GiB (33 GiB at final validation).


## Slice 6: SVG shadings and matching alpha (D1152)

`svggradient` resolves local paint servers during projection. Linear and radial
geometry, objectBoundingBox/userSpaceOnUse, gradientTransform, SVG 2/XLink href
precedence and inherited attributes/stops become a display-list resource record.
Offsets clamp monotonically, coincident stops retain hard transitions, and
explicit endpoint stops supply padding and single-stop constant functions.
`pdfgradient` emits native Type 2/3 shadings with Type 3 stitching functions and
Type 2 interpolation pieces. No source parsing, selectors, URLs or fetching
occur in the PDF writer. Definition chains are bounded to 64 and stop lists to
256 authored stops. The source cache revision is five.

Repeat and reflect use a finite integer function domain covering the inverse
transformed geometric bounding box. Axial domains cover both directions;
radial domains start at zero. Odd reflected periods reverse Encode. The
coverage calculation includes two extra periods for rounding and refuses more
than 128 periods in either direction or unrepresentable coordinates/matrices;
checked I64 intermediates precede narrowing. `/Extend [true true]` supplies pad
outside the admitted coverage, rather than pretending that Extend repeats a
function. Radial focal circles retain fx/fy/fr and are constrained inside the
ending circle. Curves, native strokes and their original CTMs remain vector.

Stop colors use sRGB interpolation; separate matching gray shadings supply
stop alpha, including stop-color alpha multiplied by stop-opacity. SVG uses
straight color interpolation, as specified by the
[SVG paint-server rules](https://www.w3.org/TR/SVG/latest/pservers.html).
A gray luminosity soft mask here carries that scalar alpha; this does not
implement general SVG luminance masks. Gradient strokes use a vector stroke
mask, with the native width, cap, join, miter and dash geometry, optionally
composed with the gradient alpha mask. Mask resources belong to the invoking
Form. PDF/A transparency inspection recognizes these vector masks and no
longer mistakes a vector Form's bounds for PNG alpha metadata.

The production CSS background path still has no gradient consumer. ROADMAP
P5.8's checked gradient entries are geometry/oracle APIs, not connected paint.
The new PDF backend is reusable, but CSS gradient stop-list/direction parsing,
background-layer integration and CSS's premultiplied interpolation require a
separate adapter. That consumer stays explicitly open. `linearRGB` also remains
open: calibrated color-space emission and its independent profile/color checks
are not added in this slice. The supported interpolation is sRGB.

Six font-backed production assertions initially pass only **1/6** against the
frozen D1151 library, then pass **6/6**. Engine is **1539/1539** (1533 + 6);
five new laws take unit **966 -> 971** in Go, Rust and C#. They cover spread
periodicity/reflection at negative positions, offsets/bounding boxes, template
inheritance/alpha, cyclic definitions and user-space focal geometry. Three
compiled source mutations are assertion RED: reflected spread mapping, stop
offsets and alpha-mask detection. All restore in finally; exact restored-tree
unit and engine gates pass after re-emission.

The main gradient report is one Form/one Do/zero Image XObjects, identical in
all four hosts and qpdf-valid. Unchanged Chrome thresholds pass whole-page
MAE/ink **0.002196078 / 0.010220416** and 288-dpi RGB region
**0.000005990 / 0.000012215**, with exact text. The new independent
`svginput/gradients` reference covers inherited multistops, pad, transformed
repeat/reflect, focal and repeating radial gradients, color/stop alpha and
solid/transparent gradient strokes. Its four identical native PDFs contain no
Image XObjects; whole-page MAE/ink is **0.002636029 / 0.008085114**, RGB region
**0.0020989995 / 0.0063189013**. Both axial and radial shadings, stitching,
soft masks and native stroke/path operators are required. Existing logo,
sprite, consumer/nested, HTTP/cache/reordered/Task and barcode proofs remain
green. Original corpus references, tolerances and text allowances are unchanged.

acceptance-check is **36/36**; stored verification is **30 PASS / 6 remaining
FAIL**, retaining all 29 Slice 5 passes and adding report-svg-gradients.
Compositing, chart text, patterns and the three MathML documents remain visible
failures. No pending-slice exclusion is introduced.

The audit now contains **613 pre-existing inputs in each of four hosts**:
406 tracked HTML documents, 200 generated small documents and seven books
through 192 chapters. This includes the two Slice 5 supplemental HTML files
that were new at that prior slice. All **611 unaffected inputs** are byte-identical;
zero cross-host differences. Exactly report-svg-gradients and
svg-patterns-diagram change, because both contain SVG gradients. The new
supplement has separate four-host/Chrome validation above.

SVG-free CPU compares the frozen D1151 and final libraries in one process with
one shared allocator, a warm-up and eleven alternating whole-render pairs.
Totals remain 200 small documents / 211 pages / 4,412,487 bytes, and book48 /
385 pages / 2,901,953 bytes.

| Workload | Before min / median CPU-s | After min / median CPU-s | Median change |
|---|---:|---:|---:|
| Small documents | 2.493958 / 2.535476 | 2.480129 / 2.515968 | -0.8% |
| Book48 | 4.095417 / 4.229818 | 4.160324 / 4.242027 | +0.3% |

Ranges overlap and no SVG-free small-document regression is measured. Both
standalone benchmark entrypoints also complete: `bb bench-doc 48 3` reports
best total **4205.5 ms** (18922 elements / 2901953 bytes).
`bench/path10x/smalldocs.sh 200` completes both native one-process batches and
all 200 interleaved Chrome/Go/Rust jobs. Native batches retain 211 pages /
4412487 bytes; Rust reports **1.3235 CPU-s**, Go **3.020 child user+system CPU-s**.
These standalone times are informational under load; the alternating controls
above establish the comparison. All runtime changes are kin, with no native
host changes. Free disk starts at 29 GiB and remains above 21 GiB through this
validation, above the 10 GiB stop threshold.

Forty-nine required/affected gates pass sequentially, exit zero/no FAIL: unit,
engine, limits, identity, driver, check, harnesses, vectorpath, paint, pdfwrite,
pdffont, pdfimage, pdfpage, transform, clip, background, roles, conform, settings,
embedders, hosts, values, ua, cascade, computed, linebox, positioned, tables,
objectfit, bidi, shape, script, floats, exclusion, pagecol, multicol,
fragmentainer, repeat, taskport, acceptance-check, boxtree, logical, absolute,
selectors, cssparse, counters, props, gradient, softmask. The compiler probe's
manual Rust/Java/C# copy lists include pdfgradient; all harnesses compile.
The vector proof is additional, as is post-commit drift before push. Disk is
checked throughout and stays above the 10 GiB stop threshold.

## Slice 7: vector compositing, clips and semantic occurrences (D1153)

`svgstyle` resolves fill/stroke opacity independently of non-inherited element
opacity. Intrinsic RGBA and currentColor alpha multiply the matching paint
opacity. Scoped `/ca` and `/CA` states apply to individual paint operations;
element/group opacity invokes an isolated RGB transparency Form after its
children have composited. The same scoped resource dictionary contains
shadings, gradient luminosity masks, alpha union masks and scalar alpha states.
No native host changes are involved. Parser revision 6 invalidates prior cached
style layouts.

`svgclip` retains each child's own clip-rule and paints its opaque silhouette
into an isolated vector alpha Form. Source-over opaque children implement union,
including overlapping opposite winding and mixed evenodd/nonzero children.
Nested masks intersect by masking the complete child occurrence; successive
PDF clips are never used to intersect siblings accidentally. All silhouettes
remain native paths and Forms, with no Image XObjects. This avoids a second
polygon Boolean implementation. Antialiased edge compositing follows the PDF
renderer; CSS Masking permits antialiasing of the ideal binary geometry.
Local clip references, clipPathUnits, clip transforms, inherited definition
styles, direct local use, root/nested viewports and clipPath's own nested clips
are covered. Text silhouettes remain part of the separately scheduled SVG-text
slice, and external-resource clipping is outside the local resource contract.
[CSS Masking 1 §6.1](https://www.w3.org/TR/css-masking-1/#ClipPathElement)

Object bounding boxes use cubic derivative extrema at Q24 parameter precision,
with eight fractional de Casteljau guard bits, then round to 1/1024px. These
geometric bounds exclude stroke, clip geometry and opacity. Transformed groups
combine child geometry; image hints preserve the image viewport rather than
its child's painted hull. Paint bounds retain the conservative overflow
contract. ClipPath transform acts in target user space, outside the bounding-box map;
a units transform does not establish a new percentage viewport. Percentages in
clip children still use the nearest SVG viewport, unlike the specially defined
gradient percentage vectors. A clipPath's own nested clip keeps the original
target reference box and target coordinate frame, independently of an outer
object-unit map or clip transform. Degenerate object boxes ignore the resource effect.
[SVG 2 §8.9 and §8.11](https://www.w3.org/TR/SVG/coords.html#ObjectBoundingBox)

Stage 2 resolves source alternatives into a sparse prepared metadata footer.
Stage 3 consumes that footer without revisiting SVG trees. Meaningful SVG is a
Figure: embedding aria/alt wins, then source aria-label, then source title.
Explicit decoration, presentation/none roles and aria-hidden become Artifact;
pruning a source-decorative owner reindexes the structure inventory before any
MCRs are allocated. Each shared Form occurrence is marked by its caller and
contains no cached MCIDs. The D1117–D1122 checker now follows shared Form and
Pattern occurrences, including `sh` painting and soft-mask graphs, in addition
to its existing ParentTree inverses and independent tagged-stream scopes.
PDF/A-1 transparency refusal remains named and distinct from its existing
CIDSet refusal. PDF/A-2 accepts these groups/masks subject to the same finite
profile and accessibility checks.

The supplementary nine-panel compositing source exercises overlap, per-paint
alpha, opposite winding, mixed rules, fractional/percentage object units,
nested intersections, local use, RGBA/currentColor and definition inheritance.
Chrome 155's live rendering unions the mixed-rule children, but its
printToPDF output incorrectly XORs their overlap. The independent print oracle
therefore normalizes that one clip: the outer rectangle minus the two residual
holes `(32,32)-(72,92)` and `(120,32)-(160,92)`. This is the exact union of the
source evenodd ring and its nonzero rectangle `(72,20)-(120,108)`.
`compositing-oracle.html` differs only by that explicit vector normalization;
both source and oracle are fingerprinted. No original acceptance reference,
threshold, or source is changed. The percentage probe remains outside the
visible target, and a fractional control remains visible, preventing a bogus
synthetic 1x1 percentage viewport from passing.

The first aggregate supplemental score passed while hiding a displaced bbox
panel. Per-panel analysis exposed an incorrect transform order in nome and in
its new unit expectation. The corrected derivation for target `(10,20,80,40)`,
clip rect `(.25,.25,.5,.5)` and clip translation `(.25,.25)` is
`(30.25,30.25)-(70.25,50.25)` target px: bounding-box map first, then local
translation in user pixels. Chrome's fractional panel independently confirms
this. The supplemental oracle now checks each of nine panels separately.
The same correction retains nested clipPath intersections in the original
target frame rather than scaling their reference boxes a second time.
[WebKit's independent transform-order correction and reference tests](https://github.com/WebKit/WebKit/commit/83bf26fdb1d12bdd474d9de61a35c63251a306b0)
Clip projection refuses depth above 64 or effect tapes above 1048576 cells,
bounding recursive use and clip expansion; source/path admission caps remain.


The new production checks initially passed **6/22** against the frozen D1152
library. The final suite has **23/23** SVG-compositing assertions and engine
**1562/1562**; unit is **986 laws in each Go/Rust/C#**. Three compiled mutants
are assertion RED: omitted group-alpha scope, forced nonzero child clip-rule,
and removed SVG Figure ownership. All mutants are restored, no mutation lock
remains, and re-emission plus exact-source unit/engine pass afterward.
The role probe changes only its SVG tag 146 folds: none(-1) to Figure(46)
changes the accumulator by `47*31+1=1458`, followed by 165 remaining multiply-31
folds. Wrapping `302900730 + 1458*31^165` yields **1835468680** in all four
hosts; no unexplained probe expectation is changed.

The corrected `svginput` proof passes in all four hosts, with qpdf-valid,
byte-identical output. `svg-compositing-tagged` has **4 Forms / 3 Do / zero
Image XObjects**, whole-page MAE/ink **0.0027395833 / 0.0286044533** and 288-dpi
RGB region **0.0034985648 / 0.0197942846**, with exact text. The supplemental
sheet has **zero Image XObjects**, whole-page **0.0040294118 / 0.0159912975**;
all nine independent panel regions pass. Worst panel RGB MAE is
**0.0039215686** (limit 0.012), worst ink difference **0.020464265** (limit 0.12).
The main gradient report and supplementary gradient sheet retain exactly their
D1152 scores. Earlier SVG/consumer/nested-image, barcode, HTTP alias, warm/cache,
reordered-engine and serial/parallel Task proofs remain green; existing tiling
patterns and shadings remain native PDF resources.

`svgprofile` checks **24 valid PDFs** across four hosts: compositing under UA,
PDF/A-2a, combined 2a+UA and 2b, plus shared-inline and embedding/source-alt
ownership fixtures. qpdf and the D1117–D1122 checker verify profile metadata,
structure, ParentTree inverses, shared-paint ownership and absence of cached
MCIDs. Shared and decorative occurrences reuse geometry without sharing
semantic ownership; title fallback includes a supplementary Unicode character.
Eight named refusal cases (four hosts each) distinguish PDF/A-1 transparency
from the separate opaque CIDSet limitation. These are the existing finite
profile checks, not a claim of external certification.

Acceptance self-checks stay **36/36**. Stored verification is **31 PASS / 5
remaining FAIL**, preserving all 30 D1152 passes and adding
`svg-compositing-tagged`. The remaining documents are SVG chart text, SVG
patterns, and the three MathML reports; no exclusion or original reference or
threshold change is introduced. Object-unit clip extents retain the affine
admission cap of **2048px** per axis; unsupported matrices are refused rather
than overflowing.


The complete pre-change audit compares **614 inputs per host** (407 tracked
HTML documents, 200 generated small documents, and seven books through 192
chapters). All **612 unaffected inputs** are byte-identical to D1152 in every
host, with **zero cross-host differences**. The two changes are
`svg-compositing-tagged.html` and `test/vectorpath/geometry.html`, both of which
now apply their SVG clips. The latter also passes a separate production-render
comparison against its unchanged pinned Chrome reference: before whole-page
MAE/ink **0.0119904003 / 0.1377285407**, after **0.0009950980 / 0.0131241515**;
288-dpi region improves **0.0105358697 / 0.1369833111** to
**0.0005484357 / 0.0082166110**, with zero Image XObjects and four identical
PDFs. No geometry reference or threshold is changed.


SVG-free performance compares frozen D1152 and final Go libraries in one
process with a shared allocator, a warm-up, and **eleven alternating AB/BA
whole-render pairs**. Page/byte totals remain **211 / 4412487** for 200 small
documents and **385 / 2901953** for book48.

| Workload | Before min / median CPU-s | After min / median CPU-s | Median change |
|---|---:|---:|---:|
| Small documents | 2.471040 / 2.581525 | 2.439216 / 2.583348 | +0.1% |
| Book48 | 4.060058 / 4.353736 | 4.209428 / 4.407896 | +1.2% |

Ranges overlap. No small-document regression is measured; the book result is
reported with its observed variation rather than rounded away.
The standalone `bb bench-doc 48 3` completes with best total **4159.6 ms**,
**18922 elements / 2901953 bytes**. The browser arm of the standalone
small-document benchmark disables macOS app-code-sign cloning, uses its own
`/tmp` profile, and otherwise runs the existing benchmark unchanged; no runtime
or benchmark source is modified for these measurements.


`bench/path10x/smalldocs.sh 200` completes both native batches and all **200
interleaved Chrome/Go/Rust full jobs**. Native totals remain **211 pages /
4412487 bytes**; Rust reports **1.2563 CPU-s**, Go **2.500 user+system CPU-s**
(2.2373 s harness wall time). These loaded-machine standalone times are
informational; the alternating same-process controls above establish the
before/after comparison.

The same **49 required/affected gates** enumerated under Slice 6 pass
sequentially with exit zero/no FAIL on the corrected source, including
acceptance-check. The SVG vector proof, SVG profile/ownership proof and the
production geometry oracle comparison are additional. All runtime policy and
geometry remain in kin; native host changes are **zero**. Documentation and
ROADMAP harness checks run again before commit, with post-commit drift before
push. Mutation restoration and exact-source unit/engine validation precede
this final proof sequence.

Disk monitoring stopped work at **9.6 GiB** as requested; no further validation
ran below the threshold. Work resumed after the user restored roughly **18
GiB**. Disk is checked before each long step. Only task-created obsolete builds
and inputs under `/tmp` are removed after use; frozen comparison builds are
retained until the byte audit and CPU comparison finish. Final validation stays
above the **10 GiB** stop threshold.


## Slice 8: positioned native text and font closure (D1154)

Horizontal SVG `<text>/<tspan>` now shares nome's existing font descriptors,
selection/fallback and unicode-range coverage, UAX9 bidi/script itemization,
shaping and the D1097 word cache. Font size, family, weight, style, stretch and
spacing arrive through the SVG cascade. Relative sizes resolve once at each
inheritance boundary. Optional ligatures are suppressed across text style
boundaries or nondefault letter spacing while required shaping remains enabled;
the cache's existing feature context distinguishes those plans. Scoped bidi
controls use a virtual stream and do not consume source positioning indices.

Legacy xml:space and CSS white-space-collapse expansion are distinct. CSS wins
when authored; preserved breaks use the basic 1.2em line progression and
preserved tabs use eight-space stops. Position lists count addressable Unicode
characters across descendant tspans; child values override their covered
indices, final rotation repeats, and x/y or a preserved break start a chunk.
dx/dy/rotate retain the chunk. Relative offsets on absorbed ligature characters
accumulate at the next typographic character. Direction-aware anchoring uses
chunk extents and preserves initial dx, including backward motion. Basic
baseline fallbacks use ascent, descent and x-height. These choices follow the
[SVG text model](https://www.w3.org/TR/SVG2/text.html).

The sparse SVG computed record grows to 45 slots, followed by counted dash data
and a resolved UTF-8 family tail. SVG-free dense style tables do not grow.
Text object boxes use full glyph cells, including hidden glyphs, and retain the
shaped advance without a second conversion through font units; display:none
and foreign-namespace subtrees do not consume positioning indices. Object
geometry stays separate from conservative paint reach for font overhang and
stroke joins, following [SVG bounding boxes](https://www.w3.org/TR/SVG2/coords.html#BoundingBoxes).
Text clip silhouettes ignore descendant fill/stroke properties. Text is bounded
to 16384 characters/list entries, 128 levels and the existing 1-Mi-cell tape
admission; unsupported/unrepresentable geometry follows the SVG refusal path.

Solid fill/stroke remain PDF text render modes 0/1. Gradient fill uses native
text masks; gradient stroke obtains curves from the existing TrueType/CFF
readers for the shading backend's vector stroke mask. Unsupported outline
forms retain the native font-mask route. Invisible native text preserves
extraction for paint effects; there is no raster fallback. Single-glyph command
29 carries a counted logical Unicode sequence. ActualText sits inside BT/ET,
after the font is selected and before graphics-state restore. Whole-scope
ActualText had produced zero-size extraction boxes and incorrect word grouping;
per-glyph scopes preserve font and geometry. Additional paint passes carry empty
ActualText. Forms, nested instances and masks contribute glyphs to subset closure
and name embedded fonts, including fonts used only inside SVG. Logical emission
order and Figure occurrence ownership remain separate from visual positions;
cached Forms carry no occurrence MCIDs.

All runtime policy remains kin. Native hosts only forward existing font tables,
with zero net host line growth. The vocabulary adds only an empty-Blobs
primitive; the separate kin compiler and other projects are unchanged. Parsed
SVG cache revision is seven. `textPath`, SVG fonts and SVG 2 flowed text remain
parked; this is a bounded static text slice, not complete SVG 2 text conformance.

### Correctness and independent proof

The first five production assertions scored **1/5** before implementation.
The final SVG text block is **39/39**, and the whole engine is **1601/1601**.
Unit laws grow from 986 to **1019 in Go/Rust/C#**. They cover list parsing and
inheritance, physical/relative units, rotation repetition, chunk boundaries,
anchor directions/extents, whitespace, font inheritance, bidi scopes,
semantic glyph payloads and exact quadratic contour conversion. Final review
confirmed two more assertion-RED production cases before fixing hidden-glyph
object bounds and foreign-namespace tspan exclusion.

Four compiled mutations are assertion RED under `.mutation-lock`: middle
anchor divisor, repeated rotation index, collapsed whitespace, and replacing
glyph quadratics with lines. Each source is restored in finally. No mutant
text/lock remains; emission and exact-tree unit/engine verification follow the
mutations. A runtime hash snapshot also verifies that the source/generated/host
tree stays unchanged throughout the final proof and comparison sequence.

`report-svg-chart` produces **four identical, qpdf-valid PDFs**, **one Form /
one Do / zero Image XObjects**, native text operators, embedded fonts and
ToUnicode. `pdftotext -layout` extracts **Jan, Jun and Dec**, with exact whole
page words. Pinned Chrome whole-page MAE/ink is
**0.0016603349673 / 0.08720138166**; the 288-dpi RGB region is
**0.00092700676885 / 0.04092825492**.

The nine-region supplementary sheet also produces four identical vector PDFs
and exact words. Whole-page MAE/ink is **0.0018133169935 / 0.05114821344**.
Worst panel MAE/ink is **0.009748073315 / 0.1067721193**, within the unchanged
0.012/0.12 allowances. Gradient stroke is **0.000668556775 / 0.01440449734**.
The existing SVG, consumer, nested-image, gradient, compositing, HTTP alias,
warm/reordered-engine and serial/parallel Task proofs remain green.

Chrome 155 print paints gradient-stroked text as a rectangle. The supplementary
oracle therefore normalizes only Paint's paint operation to equivalent vector
glyph paths, derived independently from the pinned font with **FontTools 4.55.3**
and **HarfBuzz at 2304 LU (36px)**. Its shared user-space gradient field uses
pinned Chrome getBBox **x=20, width=88.015625**. An earlier white text-mask
normalization itself rasterized at 300 dpi in Chrome and is replaced by these
vector paths. Words still come from a separate print of the original text
source, through `word_source`; the original fixture is not converted to paths.
The solid-stroke panel uses **1152 dpi**, retaining its original limits; native
TrueType text versus Chrome Type 3 contour sampling falls from 288-dpi ink
0.3199579623 to **0.004230345894** (MAE **0.000230964482**). The full layout
still has its 288-dpi check. Original 36-document references and thresholds are
unchanged; no exclusion, coordinate shift or comparator allowance is added.

`svgprofile` validates **40 PDFs** across four hosts under UA, PDF/A-2a,
combined 2a+UA and 2b, plus shared/decorative/embedding ownership. New text cases
check exact logical label extraction, native text/ToUnicode, ParentTree ownership
and absence of cached MCIDs. The existing eight named PDF/A-1 transparency and
opaque CIDSet refusals stay distinct. These use the existing D1117–D1122 checker.

Acceptance-check/self stays **36/36**. Stored `bb acceptance --verify` reports
**32 PASS / 4 remaining FAIL**, preserving all 31 D1153 passes and adding the
chart. SVG patterns and the three MathML reports remain visible failures.

### Unaffected bytes and performance

The frozen D1153 comparison uses **616 inputs per host**: **409 pre-existing
tracked HTML documents, 200 generated small documents and seven books through
192 chapters**. All **615 unaffected inputs are byte-identical in every host**;
only `test/acceptance/report-svg-chart.html` changes. There are **zero
cross-host differences**, both before and after. The new supplementary sources
have the separate four-host/Chrome proof above. Acceptance resources use their
own root/origin; other render documents and generated books/small documents use
the existing test resource root.

SVG-free CPU uses the existing `bench/path10x/svgfree.py` control: frozen Go
libraries in one process with a shared allocator, warm-up, and **eleven
alternating AB/BA whole-render pairs**. Every sample keeps **211 pages /
4412487 bytes** for 200 small documents and **385 pages / 2901953 bytes** for
book48.

| Workload | Before min / median CPU-s | After min / median CPU-s | Median change |
|---|---:|---:|---:|
| Small documents | 2.757624 / 2.974701 | 2.720592 / 2.852533 | -4.1% |
| Book48 | 4.221898 / 4.302771 | 4.203235 / 4.285864 | -0.4% |

Ranges overlap under machine load. No smalldocs regression is measured; these
samples are evidence for that conclusion rather than a claimed causal speedup.

Both standalone entrypoints complete. `bb bench-doc 48 3` reports best total
**4069.1 ms**, **18922 elements / 2901953 bytes**.
`bench/path10x/smalldocs.sh 200` completes both one-process native batches and
all **200 interleaved Chrome/Go/Rust full jobs**. Native totals stay **211 pages /
4412487 bytes**; Rust reports **1.2343 CPU-s**, Go **2.630 user+system CPU-s**
(**2.3380 s** harness wall time). These loaded-machine standalone results are
informational; the alternating controls above establish the before/after
comparison. Chrome runs with MacAppCodeSignClone disabled and an owned temporary
profile, which is removed with the benchmark's own trap.

All **61 required/affected gates** pass sequentially, exit zero/no FAIL: unit,
engine, limits, identity, driver, check, harnesses, vectorpath, paint, pdfwrite,
pdffont, pdfimage, pdfpage, transform, clip, background, roles, conform, settings,
embedders, hosts, values, ua, cascade, computed, linebox, positioned, tables,
objectfit, bidi, shape, script, floats, exclusion, pagecol, multicol,
fragmentainer, repeat, taskport, acceptance-check, boxtree, logical, absolute,
selectors, cssparse, counters, props, gradient, softmask, fontmatch, fontpick,
fontrun, metrics, wspace, lines, linebreak, outline, cff, glyphpath, fontsubset
and cffsubset. SVG vector/text and profile proofs are additional; post-commit
drift precedes push. The compiler probe and counters harness copy the new
text-style/font/shorthand dependencies. Java's tree diagnostic requires the
installed macOS `en_US.UTF-8` locale rather than unavailable `C.UTF-8`; expected
output is unchanged. Display-list contract laws run in unit; there is no
standalone displaylist task.

Disk checks precede long steps and each gate; work stays above the **10 GiB**
stop floor after the user restores capacity. Only task-owned temporary inputs,
proof PDFs, frozen drivers, comparison libraries and tool packages are removed
after use. The bounded nome Go cache is retained under its existing policy;
other projects' files/processes are untouched.

## Slice 9: vector tiling patterns and authored marker vertices (D1155)

`svgpattern` resolves local pattern templates in projection. SVG2 href wins
against XLink, including an explicitly empty href; bounded template cycles
produce no paint. Pattern units resolve the tile rectangle against geometric
object bounds or the enclosing viewport. Content units independently select
user coordinates or bounding-box scales; a viewBox overrides content units
and supplies preserveAspectRatio fitting and percentage bases. Without a
viewBox, content starts at the tile origin and percentages keep the enclosing
SVG viewport, including object-unit content. A dedicated side-by-side browser
control distinguishes fractional coordinates from percentage lengths.

Pattern transforms act after resolving the tile rectangle. This follows
[Blink's independent BuildPattern implementation](https://github.com/chromium/chromium/blob/main/third_party/blink/renderer/core/layout/svg/layout_svg_resource_pattern.cc)
and live Chrome pixels: rotating an object-unit tile rotates its physical
rectangle without introducing a bounding-box aspect-ratio shear. The original
conjugated matrix and tile-offset content-origin expectations were corrected
before acceptance, with explicit mapping laws. The content-origin rule is
also stated in [SVG2 patterns §14.3.2](https://www.w3.org/TR/SVG2/pservers.html#Patterns).

Resolved display command 30 contains path geometry, the cell map, its nominal
canvas and a nested cell tape. `svgimage` registers/reuses child Forms and
replaces the cell tape with a document-local resource ID in command 31.
`pdfpattern` writes colored Type 1 tiling patterns, native fills or dashed
strokes, and resource dictionaries that name the cell Form. Equivalent cell
commands share Forms; equivalent cell IDs, transforms and periods share pattern
objects. Nested patterns, gradient shadings/alpha, SVG and original raster image
children use their existing vector/resource paths. Patterned text fills and
strokes use the existing native text/outline masks; intermediate command 32
keeps the object box separate from the overhang paint box until the projection
walker supplies a resolved cell. Invisible native glyphs retain extraction.
No source tree, selector,
URL or fetching reaches the PDF writer.

Pattern-bearing Forms have a distinct internal image kind propagated through
nested instances and groups. Only those Forms round their fifteen-place
reciprocal normalization downward. Nearest rounding can make an exact 60-pixel
tile interval infinitesimally larger than 60 after normalization; Poppler then
uses 61 pixels under constant-spacing tiling, accumulating a visible phase
error. The corrected normalization removes that drift without changing existing
SVG or SVG-free PDF bytes. The vector kind participates in font closure and
transparency/profile inspection.

`svgmarker` keeps logical segment boundaries from the path parser separately
from the cubic tape. Arc subdivision introduces no extra mid markers. Cubic
and quadratic endpoint derivatives use the first/last noncoincident control,
zero-length segments search adjacent segments within their subpath, and closed
vertices bisect closing/outgoing directions. Direction normalization uses guard
precision; bisectors normalize each input independently at Q26 before returning
Q16 cosine/sine. The half-turn tie uses the positive half-angle. Start/end
properties apply only at the whole path's first/final vertices; intermediate
subpath endpoints use mid while retaining their own open/closed tangents.
These rules follow [SVG2 marker rendering](https://www.w3.org/TR/SVG2/painting.html#MarkerAlgorithm).

Marker instances apply vertex translation, orientation, strokeWidth/user-space
scale, reference-point alignment and viewBox fitting. Hidden overflow clips the
marker viewport; visible overflow retains conservative paint bounds. Ref points
accept lengths, percentages and SVG2 edge/center keywords. Orientation accepts
auto, auto-start-reverse and degree/radian/gradian/turn angles. Opaque solid
context-fill/context-stroke is supported for content; context paint-server
and context-alpha propagation are not added. Marker paint enlarges painted
bounds while an explicit geometric hint keeps it out of object bounding boxes.
Repeated geometry shares Forms without sharing occurrence MCIDs.

All policy stays in kin; native hosts are unchanged. The sparse SVG computed
record grows from 45 to 50 slots; SVG-free dense tables do not grow. Parser cache
revision is eight. Source/path numerical bounds remain Slice 1's admission
contract; singular pattern maps refuse paint. Reference stacks cap at 64 active
pairs, traversal at 128 levels, and effect/marker tapes at 1 MiCells. Patterns
retain the local paint-server reference contract of Slice 6. General external
paint-server templates, non-scaling-stroke,
context paint servers/alpha and visible pattern overflow remain further work.

### Independent pattern oracle

Chrome 155.0.8059.85's printToPDF rasterizes the original diagram pattern to a
432×165 RGB image plus alpha at 72 dpi, then repeats that image. The original
288-dpi observations have several-pixel blurred cell edges. Even a correctly
spaced vector result differs by RGB MAE about 0.036, beyond the unchanged 0.025
region allowance. The original reference, source and every allowance are kept.

`svgpattern-oracle.mjs` expands only the bounded authored pattern subset into
clipped vector cell instances using the browser's own getBBox and floating-point
DOMMatrix, independently of kin's fixed-point code. Before serialization, it
compares original and expanded live print-media screenshots at 3× scale, by
fixed graphic regions. The main diagram is pixel-exact; the supplemental worst
normalization difference is 0.006187, within the existing 0.012 check. This check
caught both the content origin and object-transform-order mistakes above, as
well as duplicate IDs in the initially authored supplemental source; each panel
now has unique IDs.

The expanded main source is `manual/svg-patterns-diagram.html`. Its pinned Chrome
print uses the existing explicit manual-reference route, with original renderer
metrics still reported. The supplement has its own expanded oracle and twelve
separate RGB regions. Source, oracle and normalizer hashes are verified;
original acceptance references and all earlier manual entries remain unchanged.
Regeneration is explicit: `kin/scripts/svgpattern-reference --regenerate` with
`NOME_CHROME` selecting renderer 155.0.8059.85. The installed browser updated to
156 during this session, so capture uses the official Chrome for Testing
155.0.8059.85 mac-arm64 archive, SHA-256
`b076e45ba9c98f9fb20a5bae06fd3d6954db012f4b51cc965c945e5bb9405afa`.
Its distinct product label is recorded; the renderer version matches the pin.
No browser installation or other session's files/processes are changed.


### Resource ellipse precision and PDF tile sampling

The new viewBox panels initially lost radius-four circles: the general
endpoint-arc converter correctly refused its twelve-unit numerical bound after
the cell transform pulled the sixteen-unit output budget down to six units.
Pattern/marker resources now retry refused circle/ellipse geometry through an
exact-center, axis-aligned converter. Existing admitted paths and all geometry
outside those new resources use their previous converter. Cardinal directions
are exact. Subdivision computes half-angle sine/cosine from the lengths of the
direction difference/sum, avoiding cancellation near zero. The analytic cubic
bound is unchanged; a conservative 4096 Q28-unit direction/control allowance
and less than 3/4 path unit final mapping error are added before admission.
Independent Bernstein samples test circle and anisotropic ellipse errors at
six- and two-unit budgets; impossible numerical budgets still refuse. A
four-to-three tangent coefficient mutation fails those samples.

Poppler renders a PDF tiling cell into a device-space bitmap before repetition.
The supplemental dense/skewed cells consequently have large RGB alias errors
at 288 dpi even against independently expanded vector cells. Changing PDF
TilingType does not remove this error. At 288/576/1152 dpi, the rotated panel's
RGB MAE was 0.07493/0.04480/0.01545, while its independent live-browser
normalization error was 0.006187. This new supplement therefore samples pattern
regions at 1152 dpi, the rotated/skewed region at 2304 dpi, and marker regions
at 288 dpi, retaining the fixed 0.012 RGB and 0.12 ink allowances. Whole-page
sampling uses a correspondingly denser grid with the same physical tile size.
The original main acceptance source, renderer samples and tolerances are
unchanged; its original Chrome scores remain separately reported.


### Slice 9 proof results

The main diagram is qpdf-valid and byte-identical across Go/Rust/Java/C#:
three Forms, three invocations, zero Images. Normalized RGB MAE is
0.002995415 (ink 0.009742216); whole-page MAE is 0.004924020. The original
Chrome RGB observation remains 0.035976162 (ink 0.117159705), explicitly
reported rather than discarded. Every earlier SVG proof retains its previous
scores.

All twelve supplemental regions pass, worst RGB 0.010996635 and worst ink
0.044590926. They cover fractional versus percentage content units, local href
inheritance, transformed user/object units, meet/slice/none viewBoxes, nested
patterns/gradients/vector and raster images, shorthand and authored path
vertices, curves/arcs, closed paths and explicit angles, marker units, clipping,
visible overflow and context paint. The only Image is the one original PNG;
native Type 1 Pattern, axial Shading and shared Cell Form resources are asserted.
The initial 288-dpi whole-page MAE was 0.012467320. Whole-page sampling at
576 dpi with 24-pixel tiles (same four CSS-pixel grid) gives 0.008118137,
ink 0.039886417, within the unchanged 0.012/0.15 allowances.

Fifty-six profile/ownership PDFs pass across all four hosts, with patterns,
translucent gradient cells, markers and patterned selectable text. Twelve named
PDF/A-1 transparency/CIDSet refusals are confirmed. Cells and Forms contain no
cached MCIDs; occurrence ownership and font closure remain valid.


Twenty-five new unit laws bring Go/Rust/C# to 1044 laws each; 23 new engine
assertions bring the full engine gate to 1624/1624. The initial eight production
probes scored 2/8 on the frozen D1154 engine, establishing the missing native
paint/resource behavior before implementation. Five compiled assertion RED
mutations alter normalized tangent bisectors, auto-start reversal, pattern cell
origin, marker emission and ellipse tangent controls. Sources were restored,
re-emitted and the complete unit and engine gates rerun on the final tree.

An initial identity run used this shell's unsupported C.UTF-8 locale and
reproduced the documented Java stdout replacement of non-ASCII characters. Explicit
LC_ALL/LANG=en_US.UTF-8 makes the unchanged serialization probes agree across
all four hosts. Subsequent broad gates, byte audits and measurements use that
locale.


All 59 broader required/affected gates pass sequentially, in addition to unit,
engine, svginput and svgprofile. Acceptance-check/self is 36/36;
`bb acceptance --verify` is 33 PASS / 3 later MathML FAIL. All 32 previous passes
are retained; only report-math-inline, report-math-formulas and
report-math-matrices remain failing. Original Chrome references, corpus sources,
thresholds and previous manual entries are unchanged. The four-arm `check`
harness now includes the new PDF pattern module in each explicit module list.


The full byte audit compares frozen D1154 (`46725e75`) with this slice on all
four hosts: 411 pre-existing tracked HTML inputs, 200 generated smalldocs and
seven books (3, 6, 12, 24, 48, 96 and 192 chapters), 618 inputs per host.
Exactly 617 unaffected PDFs are byte-identical. Only
`test/acceptance/svg-patterns-diagram.html` changes. Before/after SHA-256 maps
agree across Go/Rust/Java/C#, including the largest books: zero host differences.
Native host line growth is zero.


### Slice 9 SVG-free measurements

`bench/path10x/svgfree.py` compares frozen D1154 and Slice 9 Go libraries in one
process, sharing the runtime allocator and alternating execution order. Eleven
pairs per workload preserve identical totals: 200 smalldocs yield 211 pages /
4,412,487 bytes; the 48-chapter book yields 385 pages / 2,901,953 bytes.
CPU seconds, with min/median and full ranges:

| Workload/control | Before min / median (range) | After min / median (range) | Median delta |
|---|---|---|---|
| small, first 11 pairs | 2.356654 / 2.672465 (2.356654–3.150669) | 2.389278 / 3.004878 (2.389278–3.497597) | +12.44% |
| book, first 11 pairs | 4.063094 / 4.223873 (4.063094–4.289924) | 4.071098 / 4.240890 (4.071098–4.357221) | +0.40% |

| small, repeat 11 pairs | 2.473102 / 2.673578 (2.473102–3.424793) | 2.507562 / 2.758613 (2.507562–3.164353) | +3.18% |
| book, repeat 11 pairs | 4.129085 / 4.388098 (4.129085–4.476412) | 4.184258 / 4.372784 (4.184258–4.491763) | -0.35% |

The first small-document median rises 12.44%, although its minimum rises only
1.38% and ranges overlap. A single predeclared repeat follows the standalone
benchmarks to test that variance. It gives small-document median +3.18%
(minimum +1.39%) and book median -0.35% (minimum +1.34%), with overlapping
ranges. The first +12.44% small median does not repeat; both controls record
the measured costs on this loaded machine.

`bb bench-doc 48 3` completes: best total 4040.0 ms, Expand 190.0 ms,
Resolve 5.0 ms, Project 1785.6 ms and Emit 2045.2 ms. The 11.04 CPU-second
profile attributes 41.21% to Project and 42.39% to Emit.
`bench/path10x/smalldocs.sh 200` completes all arms on Chrome for Testing
155.0.8059.85. One-process Rust uses 1.2594 CPU seconds; Go uses 2.4769 wall
seconds (2.720 CPU seconds including startup), with the expected page/byte
totals. Interleaved full-job per-process CPU totals are Chrome 13.290 s,
Go 1.130 s and Rust 0.160 s; median/document is 60/10/0 ms respectively.
Those per-process timer values are quantized; zero Rust median is not zero work.
Observed load average falls from 9.23/10.21/12.19 to 6.60/9.24/11.66.


The 61 core/affected gates (unit, engine and the 59 broader gates) and both SVG
proof gates are green, each run in the foreground with the brief's 900-second
cap and no FAIL output. Post-commit drift precedes push. Disk checks remain
above the 10 GiB stop floor; task-owned frozen builds, browser package,
references-in-progress, proof outputs and comparison libraries are removed
after recording results. The bounded nome caches stay under their existing
policy, and other projects' files/processes are untouched.


## Slice 10: native MathML foundations (D1156)

All production layout remains in kin. `mathlayout.kin` builds mathematical
boxes directly from the retained MathML DOM: advance, ink ascent/descent,
baseline, italic correction, operator flags, spaces and coverage mode.
`mathpass.kin` adapts their glyphs to the existing native text/font/subset
pipeline. No MathML-to-SVG production serialization or host policy is added.
Inline math is an atomic inline formatting root with its own baseline; block
math has a flow root and centers in its available inline size. Anonymous and
positioned paragraph owners place the same native inline contents.

The admitted elements are `math`, inferred/explicit `mrow`, `mi`, `mn`, `mo`,
`mtext` and `mspace`. Identifier `math-auto` includes the historical italic h,
dotless i/j and Greek exceptions; `mathvariant=normal/italic` and local
`text-transform` overrides participate. Shaping uses existing script and face
fallback runs, including complete ligature cluster ToUnicode. Form inference
ignores space-like children and propagates through a grouped operator.
Explicit absent forms use Core defaults; inferred forms use dictionary
fallback. Operator flags retain largeop/movablelimits and stretch metadata
for subsequent slices. Spaces are eighteenth-em values; explicit signed
lengths override them, percentages use the dictionary space as basis, and
`ex` uses the selected face's x-height. Depth suppresses default operator
spaces. `math-style`, `math-depth` and absolute/relative `scriptlevel` supply
basic compact/display and script sizing, using one final LU rounding.

`usedtext` retains its existing 125 dense slots. Only MathML elements carry
sparse style/depth/transform records; the footer is discarded before dense
arena extension and rebuilt. `usedlen` counts only the dense prefix, so a large sparse footer cannot
invent extra DOM nodes. MathML-free documents avoid dense slot growth
and the late placement pass uses a one-cell MathML-presence marker. Java/C#
cache guards now call kin's dense node-count helper instead of dividing raw
arena length; each host shrinks one line. No host gains layout logic.

### Font, reader and generated dictionary provenance

The already vendored unmodified STIX Two Math was independently downloaded
again from the **official stipub/stixfonts v2.13b171 release archive**. That
release has no separately uploaded binary assets. Revision
`744a22a4dd626cd14d75728aef34fc8ad7c85db0`, font SHA-256
`49b22767985171bce579307b21d98f4d35012fa39e316acc4ffcab8644dfb69b`,
archive SHA-256
`d5efe232759b8f49e3feebbfd3514b5495f14023f697ef86e5c04732644cb1f3`.
The release font and OFL 1.1/AUTHORS/TRADEMARKS files are byte-identical to
the vendored files. `test/fonts/STIXTwoMath-SOURCE.md` records the release
URL and verification. No modified or renamed full font is distributed.

`otmath.kin` checks the sfnt directory and declared MATH 1.0 table boundaries.
It reads all 56 MathConstants (first four/last unsigned, intermediate signed
MathValueRecords), italic corrections, top accent attachment, extended shape
coverage, all four math kern corners and threshold values, both axes of
variants and assemblies, extender flags, connector lengths and minimum
overlap. Device references are retained; static layout uses design values.
Raw constants are font units or the original percentages; `ml-constant`
converts lengths to LU and dimensionless values to a 10000 basis. Stretching
is deliberately deferred to Slice 12.

The complete 27408-byte STIX MATH table is also represented in a generated
one-table sfnt test fixture, with the original licence provenance retained.
`python3 kin/scripts/mathfixture.py --verify` reproduces it from the pinned
font with no third-party dependency. Known independent FontTools values
include scale percentages 70/55, axis 258, fraction rule 68, radical kern
-335, italic x/y 10/15 and integral overhang 230.

`kin/scripts/mathoperators.py` extracts the 1177 rows from MathML Core B.2,
Candidate Recommendation Snapshot 24 June 2025. The source HTML checksum,
source URL, status, copyright and licence accompany `test/math/operators.json`;
`test/math/W3C-LICENSE.txt` includes the W3C Document License 2023 and required
derivative implementation notice. Generated `mathoperators.kin` uses sorted
binary lookup, supports two-codepoint operators, and records axis and flags.
Reproduce with `python3 kin/scripts/mathoperators.py SOURCE.html --verify`.

Font selection prefers an available MATH-table face; it never fetches or
chooses a platform font. Without MATH, Core section 5.1 fallback constants
and ordinary glyph fallback remain available. `mp-mode(texts, box)` exposes
bit 1 for no MATH, bit 2 for missing mapped glyphs, bit 4 for future unsupported
construction and bit 8 for admission refusal. No-font output has bits 1+8.
Admission limits are 128 levels, 16384 boxes/glyphs/codepoints per token and
4096px font size; exceeding a bound refuses the root atomically.

Tagged PDF assigns `/Formula` to `math`, with `aria-label` preferred over
MathML `alttext`. The original DOM remains available; richer child roles are
future work. The four-host proof checks native embedded font text, extraction,
qpdf validity and complete ParentTree/profile ownership for PDF/UA, PDF/A-2a
and their combination.

### Inline oracle: preserve Core font metrics and record the Chrome gap

The original `report-math-inline.html`, its stored Chrome reference and every
original tolerance remain unchanged. Chrome 155's MathML print geometry omits
the known STIX x/y italic corrections and places its math baseline about
0.484 CSS px away from the adjacent HTML baseline. Nome's native glyph
baseline equals the adjacent HTML glyph baseline. The unmodified original
comparison has exact text, whole-page RGB MAE 0.0032702206 / ink 0.20902089,
and region MAE 0.0063859249 / ink 0.42878315; its ink limits are 0.15/0.20.
This discrepancy remains recorded rather than changing thresholds.

A separate, explicit `mathml-glyph-metrics` manual oracle computes only this
fixed five-token report from independent FontTools 4.55.3, HarfBuzz 14.3.1,
the pinned font and the spec-derived dictionary. `mathml-oracle.py` imports
no kin module and reads no nome output. It creates positioned native SVG
text solely for the browser reference capture, with independently derived
advance/bounds/italic correction and baseline. Production still receives
the original MathML. Chrome for Testing 155.0.8059.85 (the existing pinned
archive SHA-256 `b076e45ba9c98f9fb20a5bae06fd3d6954db012f4b51cc965c945e5bb9405afa`)
captures it through the isolated acceptance harness. The generated source,
normalizer checksum, font/dictionary checksums, tool versions and per-token
proof are recorded in `manual-reference.json`; earlier manual entries are
preserved. `mathml-reference --regenerate` is the explicit regeneration path.

At 52px, the reference has advance 15054 LU, ascent 2143 and descent 732.
The x/+/y/=/12 glyph origins are 0/2633/5769/8440/11760 LU; x/y corrections
are 33/50 LU. The resulting report passes the unchanged thresholds: whole
MAE 0.0013925654, ink 0.08900551; region MAE 0.0004063098, ink 0.02728169;
text difference zero. A separate 32px engine law derives row width 4625 LU:
advances 1145+1475+1044, four spaces of 455 and x/y corrections 20+31;
ascent/descent 1143/451. Grouping the row preserves exactly these metrics.

Slices 11–12 still own fractions, radicals, actual script placement,
under/over limits and accents, vertical/horizontal stretch use, assemblies,
matrices and the remaining Core elements/error behavior. Unsupported
constructions currently produce a horizontal row with mode bit 4; no full
Core conformance claim is made. Full bidirectional token layout and broader
MathML-specific CSS interactions also need subsequent conformance coverage.

### Verification and performance

Final-tree engine: **1656/1656**. Unit: **1062 laws in each Go/Rust/C#**.
Three compiled assertion-RED mutations shift a MathValueRecord, remove dictionary
left spacing and offset the native baseline by one pixel. The first two fail
Go unit assertions; the third fails the surrounding-HTML baseline engine
assertion (30/31 MathML rows). All sources were restored in `finally`, the
mutation lock removed, output re-emitted, and full unit/engine rerun afterward.
The initial acceptance-check exposed sparse rows being counted as DOM nodes;
the corrected dense-prefix reader now has both a unit law and a thirty-token
production regression. Java/C# cache guards use the same kin count.

The 61 core/affected gates plus `svginput`, `svgprofile` and `mathml` are all
green, sequential foreground runs, each capped at 900 seconds and with no
FAIL output. They include unit, engine, limits, identity, driver, check,
harnesses, vectorpath, paint, pdfwrite, pdffont, pdfimage, pdfpage, transform,
clip, background, roles, conform, settings, embedders, hosts, values, ua,
cascade, computed, linebox, positioned, tables, objectfit, bidi, shape, script,
floats, exclusion, pagecol, multicol, fragmentainer, repeat, taskport,
acceptance-check, boxtree, logical, absolute, selectors, cssparse, counters,
props, gradient, softmask, fontmatch, fontpick, fontrun, metrics, wspace, lines,
linebreak, outline, cff, glyphpath, fontsubset and cffsubset. Post-commit drift
precedes push. Acceptance-check is **36/36**. Stored `bb acceptance --verify`
returns its expected exit 1 with **34 PASS / 2 later-slice FAIL**; all 33 prior
passes and original references/thresholds remain intact. Formula and matrix
whole-page RGB MAEs are 0.0221254085 and 0.0210185866; text differences are
0.4117647059 and 0.5384615385. Those pending cases remain compared.

Frozen D1155 and final Slice 10 drivers compare **621 inputs per host**:
414 pre-existing tracked HTML files, 200 generated smalldocs and seven books
(3/6/12/24/48/96/192 chapters). Exactly **618 unaffected PDFs are byte-identical**
in every host. Only the original inline/formula/matrix MathML reports change.
Every before and after SHA-256 map agrees across Go/Rust/Java/C#: zero host
differences. Go/Rust/C# use their frozen CLI drivers. After observing cold JVM
startup dominate the Java audit, a temporary batch harness invokes the frozen
production `Render.main` for every document, preserving its fresh Config/Engine,
resolver, medium and integer output. It independently parses/hashes those PDF
bytes and checks the complete maps against the CLI hosts. Completed host
checkpoints are retained during this audit; no production host or harness is
changed for batching. The temporary helper and frozen builds are removed after
recording results. Runtime policy remains kin; Java/C# shrink two lines total.

`bench/path10x/svgfree.py` compares frozen D1155 and final Go libraries in
one process with a shared allocator and alternating order. Eleven pairs each
retain identical totals: 200 smalldocs = 211 pages / 4,412,487 bytes; book48 =
385 pages / 2,901,953 bytes. CPU seconds:

| Workload | Before min / median (range) | After min / median (range) | Median delta |
|---|---|---|---|
| small, 11 pairs | 2.404477 / 2.555855 (2.404477–2.701224) | 2.442168 / 2.544808 (2.442168–2.689406) | -0.43% |
| book, 11 pairs | 4.163832 / 4.284332 (4.163832–4.629614) | 4.144817 / 4.308714 (4.144817–4.671115) | +0.57% |

The small-document median has no regression; both workloads' ranges overlap.
The predeclared repeat trigger (small median above +5%) is not reached.
`bb bench-doc 48 3` completes: best total 4115.4 ms, Expand 190.9 ms,
Resolve 5.4 ms, Project 1823.9 ms, Emit 2070.0 ms. The 11.32 CPU-second profile
attributes 42.14% to Project and 41.78% to Emit.

`bench/path10x/smalldocs.sh 200` completes all arms on Chrome for Testing
155.0.8059.85. One-process Rust uses 1.2337 CPU seconds; Go uses 2.2204 wall
seconds (2.490 CPU seconds including startup), with the expected identical
page/byte totals. Interleaved full-job per-process CPU totals: Chrome 15.830 s,
Go 1.690 s, Rust 0.220 s; median/document 80/10/0 ms. Per-process timers are
quantized; the zero Rust median does not represent zero work. Observed load
averages rise from 17.90/14.16/12.35 to 19.93/15.34/12.95.

Both generated-data reproduction checks pass: operator extraction against the
pinned spec HTML and the unmodified STIX MATH fixture. No full corpus reference
or earlier manual reference is regenerated. Disk remains above the 10 GiB
floor throughout. Task-owned downloads, browser package/profiles, frozen
builds, audit/benchmark outputs and temporary helper sources are removed after
recording evidence; bounded nome caches keep their existing policy. Other
projects' files and processes remain untouched.

## Slice 11: native fractions, radicals, scripts and limits (D1157)

`mathlayout` now composes fractions, square/indexed roots, sub/sup pairs and
under/over limits directly in kin. Mathematical boxes retain their glyph
interval, accent attachment, single-glyph identity, used size and cramped
shift. Resolved rules use the same translation intervals as glyphs, so nested
fractions and radicals move with their containing boxes. `mathpass` prepares
one atomic Formula paint record with each glyph's face, size and color;
`dlbuild` emits native embedded text and filled rules. Math roots receive an
atomic paint-content step, including empty square roots, without relying on a
descendant text box. Visibility and transparent colors suppress paint while
preserving layout. Native hosts are unchanged.

Fractions use the numerator/denominator shifts and minimum gaps for their
normal or compact style, with the rule centered on AxisHeight. Percentage
`linethickness` resolves against FractionRuleThickness; absolute and font
relative lengths resolve against the fraction, invalid values retain the
font default, and negative lengths become zero. Zero rules use the Stack
constants and divide any missing gap between the two shifts without losing an
odd LU. The Core 1px inline padding is retained. Core does not define
`numalign` or `denomalign`; both remain centered and the legacy attributes
have no effect. Fraction children become compact; their depth increases only
when the parent was already compact. Denominators and radical bases use
cramped superscript shifts, independently of compact/display style.
[MathML Core fractions](https://www.w3.org/TR/mathml-core/#fractions-mfrac).

Radicals choose the smallest sufficient real MATH vertical variant, falling
back to the largest available size. Target height includes the base's ink,
style-specific radical gap and rule thickness. Extra ascender, base alignment,
overbar position and surd baseline use the font constants and glyph bounds.
Indexed roots apply the clamped before/after degree kerns, an additional two
math depths and RadicalDegreeBottomRaisePercent. The containing box can grow
for a degree without moving the radical's overbar. An insufficient largest
variant retains the observable unsupported-construction bit; extender
assemblies remain Slice 12. Glyph outlines are never arbitrarily scaled.

Scripts use the sub/super shift, ink clearance, baseline drop, paired-script
gap and SpaceAfterScript constants. The two-stage paired-gap adjustment raises
the superscript to its permitted bottom before moving the subscript. Automatic
depth increases use STIX's 70% first and 55% second script scales; authored
`scriptlevel` and `math-depth` override the automatic increment. Math kerns
sample both contact heights in each participating glyph's own scale, then
use the smaller sum of the corresponding corners, as specified by
[OpenType MathKernInfo](https://learn.microsoft.com/en-us/typography/opentype/spec/math#mathkerninfo-table).
Compound expressions retain the permitted zero-kern fallback.

Compact movable limits use the same placement as sub/sup; display limits use
UpperLimit/LowerLimit constants and large-operator italic corrections. Operator
identity propagates through rows, fractions and scripted bases, including a
wrapped integral's correction. Display large operators select MATH size
variants. Non-operator under/over expressions use Underbar/Overbar gaps;
`accent` and `accentunder` preserve parent font size, and accents use the font's
top-accent attachments. Missing attachments use half the glyph advance with
one final LU rounding. Simple horizontal accents select actual variants;
compound horizontal stretch and assemblies remain Slice 12, with an observable
coverage bit when the largest simple variant cannot cover its target. Invalid
construction arities use row layout. Broader MathML CSS interactions and the
remaining Core elements retain Slice 10's explicit conformance limits.

### Independent construction oracle

The original formula source, Chrome observations and tolerances are preserved.
A live print-media DOM observation on pinned Chrome for Testing 155.0.8059.85
shows an `msqrt` width of **198.484375px**, containing a **135.46875px** base and
a **41.28125px** selected radical advance, leaving **21.734375px** unused on its
right. The font independently gives advance **794** for the selected radical
and **1212** for every assembly piece: `(1212 - 794) * 52 / 1000 = 21.736px`.
Chrome reserves the preferred assembly width while painting the base radical.
Core's used radical width is the selected glyph's advance; this distinction,
plus the already recorded identifier corrections and accent attachment,
accounts for the visible difference. Chrome still corroborates the display
operator, script scaling and large-limit vertical layout; its complete DOM
observations are retained in the new reference's proof metadata.

`mathml-formulas-oracle.py` independently combines FontTools 4.55.3 glyph
bounds/MATH data, HarfBuzz 14.3.1 token shaping, exact fractional arithmetic and
the pinned Core dictionary. It imports no kin and reads no nome output. Only
the fixed report vocabulary is admitted. Its positioned SVG is a browser
reference artifact; production continues to receive the original MathML.
The enlarged summation has no Unicode cmap entry, so its reference paint uses
an independently obtained font outline. A separate native-text source at the
same independently calculated origins provides the word-extraction reference.
Both sources, the normalizer, font, dictionary and optional Chrome metric
observer are fingerprinted. No text edit allowance is added.

Regeneration is explicit:
`kin/scripts/mathml-formulas-reference --regenerate`, with `NOME_CHROME` pointing
to renderer 155.0.8059.85 and the pinned FontTools package on Python's path.
Every earlier manual-reference JSON value and the complete original Chrome
reference remain unchanged. The reference formula has advance **22736 LU**,
ascent **5681 LU** and descent **3596 LU** at 52px. The new acceptance word-source
path is also used by self-checking, and rejects a changed source checksum.

### Slice 11 verification and measurements

The resumed implementation was reviewed before integration. The final native
engine is **1690/1690**, adding 34 production assertions; unit is **1079 laws
in each Go/Rust/C#**, adding 17 laws over D1156. The laws derive fraction,
radical, script, accent and limit dimensions from the pinned STIX constants.
Three targeted compiled mutations were rerun under `.mutation-lock`: doubling
the radical rule contribution, removing script math kerning, and disabling
automatic script depth. Each failed its intended assertions. Sources were
restored in `finally`, re-emitted, and complete unit and engine gates passed
on the restored tree. No mutation lock or mutant source remains.

All **64 core/affected/proof gates** pass, sequentially in the foreground under
the brief's 900-second cap, with exit zero and no FAIL output. These are the
same 64 gates listed for Slice 10, including the extended `mathml` proof.
It checks eight native report PDFs (inline and constructions across four
hosts) and twelve Formula profile PDFs (UA, PDF/A-2a, combined 2a+UA), with
qpdf validity, native embedded text/rules, extraction and complete ParentTree
ownership. Native hosts are unchanged. Post-commit drift precedes push.

Acceptance self-check is **36/36**. Stored `bb acceptance --verify` reports
**35 PASS / 1 remaining FAIL**, retaining every D1156 pass and adding
`report-math-formulas`. Its independent reference passes with whole-page MAE
**0.00245**, ink difference **0.1075**, and exact text. The original Chrome
reference, all earlier manual-reference JSON entries, sources and thresholds
are unchanged. Matrix output remains an explicit Slice 12 failure: whole-page
MAE **0.01962**, ink difference **0.9532**, text difference **0.4762**.

Frozen D1156 and final Slice 11 drivers compare **622 inputs per host**:
415 previously tracked HTML documents, 200 generated small documents and seven
books (3/6/12/24/48/96/192 chapters). All **620 unaffected PDFs are byte-identical
in every host**. Only the original formula and matrix reports change; there
are zero before/after cross-host differences. Java uses the same temporary
read-only batch adapter described in Slice 10, invoking the production CLI
entrypoint with a fresh Config/Engine per document. Go/Rust/C# use their frozen
CLI drivers. The frozen final drivers include the final signed-ink and accent
attachment fixes, rather than the earlier unfinished agent's stale build.

The existing shared-process `svgfree.py` control compares D1156 and Slice 11
Go libraries with one shared allocator, warm-up, and eleven alternating CPU
pairs. All samples retain 211 pages / 4,412,487 bytes for 200 small documents
and 385 pages / 2,901,953 bytes for book48.

| Workload | Before min / median CPU-s (range) | After min / median CPU-s (range) | Median delta |
|---|---|---|---|
| Small | 2.462281 / 3.165297 (2.462281–3.213128) | 2.618431 / 3.200857 (2.618431–3.272413) | +1.12% |
| Book48 | 4.127694 / 4.409481 (4.127694–4.678899) | 4.129711 / 4.289278 (4.129711–4.562250) | -2.73% |

The small median increases 1.12% with overlapping ranges; the predeclared
repeat trigger of +5% is not reached. These are loaded-machine observations,
not a claimed speedup or proof of exactly zero cost. `bb bench-doc 48 3`
completes with best total **4184.8 ms**, 18,922 elements / 2,901,953 bytes;
its 11.96 CPU-second profile attributes 40.97% to Project and 42.47% to Emit.

`bench/path10x/smalldocs.sh 200` also completes both native one-process arms
and all 200 interleaved Chrome/Go/Rust jobs on the pinned Chrome for Testing
155.0.8059.85. Native totals remain 211 pages / 4,412,487 bytes. Rust uses
1.3170 CPU-s; Go uses 3.6948 harness wall-s / 3.090 child user+system CPU-s.
Interleaved CPU totals are Chrome 14.570 s, Go 1.310 s, Rust 0.130 s;
median/document is 70/10/0 ms. These per-process counters are quantized; zero
Rust median does not mean zero work. Load averages fall from 12.24/11.18/9.68
to 9.23/10.44/9.53. Disk remains above the 10 GiB stop floor throughout.
Task-owned frozen drivers, measurements and supporting tools are retained only
until the dependent Slice 12 comparison and then cleaned up.

## Slice 12 constructions and Core boxes (D1158)

`mathstretch` selects the natural glyph, then MATH size variants in font order,
then a real glyph assembly. It never scales an outline to fabricate a fence.
For fixed advance sum F, extender advance sum E, fixed/extender counts n/m,
minimum overlap o and target T, the repetition count is
`max(0, ceil((T - F + o*(n-1))/(E-o*m)))`. Every extender gets that count.
The shared overlap is the smaller of the actual joined connectors and
`(F+r*E-T)/(n+r*m-1)`. Overlap rounds downward at 1/64 design-unit precision,
so the assembled extent covers the target; absolute part origins round once
into LU. Horizontal and vertical assemblies share this arithmetic. Vertical
parts align their ink bottoms, and their baselines include each part's actual
outline descent. Assembly metrics include all parts, including extenders with
zero repetitions. Radicals use this same path.

The block stretch target follows [MathML Core 3.2.4.3 and 3.3.1.1](https://w3c.github.io/mathml-core/#layout-of-operators):
non-stretchy row children establish the target, embellished children inherit
it, and all-stretchy rows start at (0,0). Symmetric targets use
`max(ascent-axis, descent+axis)` on each side of the MATH axis. `minsize` and
`maxsize` constrain that block target, including percentage bases from the
natural glyph's height and axis-preserving rescaling. Core's inline constraint
algorithm sizes under/over operators to their siblings. Targets, connector
validation, repetitions, glyph counts and traversal work have explicit bounds.

The STIX font has zero unused outer connectors. These do not take part in a
join, as permitted by [OpenType MATH](https://learn.microsoft.com/en-us/typography/opentype/spec/math#glyphassembly-table),
so the construction validator checks actual joins. In particular, the real
parentheses, radical and left-arrow assemblies pass. STIX's right-arrow head
has a zero connector at an actual join; that construction uses the observable
last-variant fallback rather than repairing the vendored font. The font and
operator dictionary bytes remain unchanged.

`mathmatrix` allocates a bounded occupied-column grid for `columnspan` and
`rowspan` (including rowspan=0). Shared `tableauto` resolves column widths;
row baselines and span deficits determine row heights. Cells honor CSS text
and vertical alignment, padding and two-axis border spacing, with the table
centered on the math axis. Core's table/cell/phantom/error defaults are actual
namespace-qualified kin UA rules, so author CSS wins. Solid CSS frames and
backgrounds become native rules; legacy MathML `frame`, `columnspacing` and
`rowspacing` attributes remain ignored, as required by Core. The 0.5ex cell
padding retains 1/16-LU guard precision before its final rounding. Rounding the
x-height to LU first incorrectly added one LU per cell edge at 40px.

`mmultiscripts` validates paired post/prescripts and the single `mprescripts`
marker, shares font-constant script shifts and scales, and falls back to a row
for invalid child lists. Core tensor placement uses advance and italic
corrections; the separate `msubsup` MathKern attachment is not applied to
tensors. `mpadded` declares independent width/ascent/descent and offsets the
inner row; unsupported percentages and legacy pseudo-units follow Core's
fallback. `mphantom` preserves geometry and uses inherited CSS visibility,
including visible descendants. `merror` uses overridable UA border/background
colors. `ms`, annotation elements, `maction`, `semantics`, unknown rows and
empty/invalid structures use the appropriate text/row behavior. UA rules hide
non-first action/semantic children and respect authored display overrides.

Admission remains atomic: depth 128, 16384 boxes/paint records, 65536 traversal
visits, 4096 selected assembly parts, 1024 font construction records, matrices
up to 256 rows/columns, and checked 1,200,000,000-LU target/aggregate bounds.
Span parsing is bounded by the grid. Record, target and traversal excesses
report mode 8. Signed operator advances remain valid; treating every
negative advance as an overflow regressed the existing negative-lspace law.
Every assembly glyph reaches native subset closure. Only the first part
contributes the operator's ActualText; subsequent parts contribute empty
ActualText, preserving logical text without repeated fence characters.

### Slice 12 independent oracle

The original Chrome matrix reference and all earlier manual JSON entries and
sources are preserved. The new matrix normalizer reads only the authored
report, FontTools 4.55.3 and the pinned STIX font. Its table/compact-fraction
arithmetic and real outlines supply a separate positioned SVG reference;
a separately pinned native text source supplies searchable fence text for
unencoded assembly glyphs. Neither source reads nome or kin output. The
regeneration command records live Chrome 155 descendant rectangles, style,
depth and sizes using the unchanged D1157 metric observer.

At 40px the independent oracle derives column widths of 3063 LU each, row
ascents 3257/3259/3259 and descents 2126 each. The axis-centered table plus
assembled parentheses produces width 11667, ascent 8738 and descent 7418 LU.
The production assertion pins that exact box. Chrome instead reserves a
25.3125px width for each fence, consistent with the largest variant's
633-unit advance. The assembly parts each have a 484-unit advance, giving
19.359375px after LU rounding. Chrome's cells are 47.875px wide versus the
independent 47.859375px. Its table is 252.265625px tall; the independently
calculated table height is 252.390625px, before the small assembly coverage
rounding. The stored original Chrome scores remain reported separately.

The first visual comparison also exposed degenerate zero-width border fills:
PDF rasterization painted their boundaries as faint hairlines. A newly failing
production assertion found eight such paths in a one-cell table. Paint
preparation now omits zero-area rules; this changes no admitted dimensions.

The matrix oracle keeps its SVG viewport at the authored 576px containing-block
origin and performs centering inside the vector coordinate system. Chrome
rounds the paint origin of a centered replaced SVG to whole CSS pixels;
centering the viewport itself had introduced an avoidable fractional shift.
The footer also exposes an unrelated font-baseline quantization: pinned
Liberation Sans Bold has hhea ascent 1854/UPEM 2048, so its 16px ascent is
14.484375px (927 LU); Chrome's ordinary HTML baseline uses 15px. The independent
oracle positions this original footer text using that font metric in SVG.
The source records the footer font checksum, containing width and center;
there are no fitted translations, changed thresholds or nome measurements.
Final matrix comparison: whole-page MAE 0.00276, ink difference 0.1322, exact text;
the 288dpi math region has MAE 0.00109025 and ink difference 0.0417564. The final
original Chrome comparison remains visible: MAE 0.0104477, ink difference 0.501082,
text difference 0.0689655.

The extended `mathml` proof checks all three reports in Go/Rust/Java/C#,
then twelve UA/PDF/A-2a/combined profile PDFs with eight Formula owners each.
It independently reads each embedded TrueType program and compares the real
selected parenthesis, left-arrow and radical assembly glyph records with the
pinned font. All eleven required part glyphs retain nonempty, unmodified
outlines. qpdf validates every PDF; no raster MathML is introduced. ActualText
metadata inherits its outer Formula MCID rather than inventing a second
structure owner. The tagged-PDF checker now accepts these nested replacement
text spans only under an existing owner, validates their UTF-16 and exact
properties, and rejects corrupt owner/encoding/property controls.

### Slice 12 laws, mutations and gates

The initial 28 production checks pass only 2/28 on D1157. The final expanded
suite adds 43 production assertions and passes 1733/1733 overall. Eleven new
assembly/target laws bring the unit count to 1090 in each Go/Rust/C#. They pin
minimal repetition, connector-limited overlap, zero extender repetitions,
real STIX parenthesis/arrow construction, axis symmetry, min/max clamping and
wide overflow refusal. Independent production arithmetic also pins tensor
advance 1470 LU and the matrix's exact dimensions and 0.4em cell origin 819 LU.

Three compiled mutations produce assertion failures: an extra extender,
displaced cell padding and an incorrect tensor rise. The padding mutant first
survived because box-size and relative-column checks missed a shared absolute
displacement; adding the independently calculated 819-LU first glyph origin
turns it RED. Mutations take `.mutation-lock`, restore source bytes in
`finally`, release the lock and re-emit. Full unit and engine checks pass on
the restored final tree. Rust arena-borrow bindings and a C# local-name
collision were corrected in kin before all-target verification.

All 64 required/affected/proof gates pass sequentially in the foreground,
using the same gate set listed for Slice 10, including `acceptance-check`,
`svginput`, `svgprofile` and the expanded `mathml` proof. The replacement-text
negative controls additionally verify that their byte edits actually change
the PDF stream; PDF hex strings use uppercase in the original stream, unlike
qpdf's normalized lowercase QDF output. All three corruptions are rejected.
Post-commit drift precedes push. Native engine hosts are unchanged.

### Slice 12 byte audit

Frozen final D1157 and Slice 12 drivers compare **624 inputs per host**:
417 previously tracked HTML documents, 200 generated small documents and
seven books (3/6/12/24/48/96/192 chapters). All **623 unaffected PDFs are
byte-identical in every host**, including the inline and formula reports.
Only the original matrix report changes. Before and after maps agree across
all four hosts, with zero cross-host differences. Java uses the temporary
read-only production-CLI batch adapter described in Slice 10, with a fresh
Config/Engine for each document; Go/Rust/C# use their frozen native CLI drivers.
The two new independent matrix reference HTML sources are outside this
pre-existing inventory and are checked by the acceptance and MathML proofs.

### Slice 12 performance controls

The shared-process `svgfree.py` control compares final D1157 and Slice 12
libraries with one allocator, warm-up and eleven alternating CPU pairs.
Every sample retains 211 pages / 4,412,487 bytes for 200 small documents and
385 pages / 2,901,953 bytes for book48.

| Workload | Before min / median CPU-s (range) | After min / median CPU-s (range) | Median delta |
|---|---|---|---|
| Small | 2.235689 / 3.091958 (2.235689–3.289529) | 2.265973 / 3.095726 (2.265973–3.263104) | +0.12% |
| Book48 | 4.149958 / 4.271955 (4.149958–4.678650) | 4.125774 / 4.206524 (4.125774–4.833021) | -1.53% |

Ranges overlap broadly; the small-document median changes by 0.003768 CPU-s,
with no measurable regression. The predeclared +5% small-median repeat trigger
is not reached. Loaded-machine variance limits the precision of these results.
`bb bench-doc 48 3` completes with best total **4019.7ms**, 18,922 elements and
2,901,953 bytes. Its 11.10 CPU-second profile attributes 39.91% to Project and
40.72% to Emit.

`bench/path10x/smalldocs.sh 200` completes both native one-process arms and all
200 interleaved Chrome/Go/Rust jobs on pinned Chrome for Testing 155.0.8059.85.
Native output remains 211 pages / 4,412,487 bytes. Rust uses 1.1755 CPU-s; Go uses
2.1166 harness wall-s and 2.300 child user+system CPU-s. Interleaved totals are
Chrome 12.880 CPU-s, Go 1.090 CPU-s and Rust 0.070 CPU-s, with median/document
60/10/0ms respectively. These counters are quantized; the zero Rust median
reflects their resolution. Load averages fall from 8.14/9.58/8.12 to 6.35/8.77/7.94.

### Slice 12 acceptance and completion

`acceptance-check` passes **36/36**. Stored `bb acceptance --verify` passes
**36/36**, retains all 35 D1157 passes and adds the matrix report. Every original
Chrome reference and threshold is unchanged, as are all earlier manual-reference
JSON entries and sources. The independent matrix font-metric oracle and its
Chrome observations are additive. The earlier inline/formula PDFs remain
byte-identical, with their existing scores unchanged.

The Slice 12 source, generated targets, tests and oracle artifacts are committed
together as D1158. All runtime changes stay in kin; native hosts have zero line
growth. Disk remains above 10 GiB throughout validation. Task-owned frozen drivers,
measurements, browser/tool installations and temporary logs are removed after
the final commit, drift check and push.


D1163 supplies the border-image painter explicitly absent in D1151: source
viewports remain complete reusable SVG Forms, with nine cropped vector
lattices. See [border-images.md](border-images.md) for geometry and evidence.


## Alpha and luminance masks (D1166)

The parked mask slice is implemented in kin. Independent units, mask-type and
mask-mode, CSS-weighted PDF luminosity, alpha groups, clip/opacity nesting,
Chrome reference discrepancies, admission bounds and the separate HTML path
are documented in [SVG masks](svg-masks.md). Advanced text/vector effects
remain parked.


## B20: MathML beyond Core and accessible math

Chrome renders only MathML Core; everything here is additive and changes
no Core construction. SPEC "MathML beyond Core (B20)" states the policy;
this records why and how it is checked.

**menclose** follows MathML 3 3.3.9 with Firefox-like geometry: rule
thickness t = FractionRuleThickness, gap p = 3t, a drawn side 4t. Straight
sides are the existing native rules (key -1); the ellipse, rounded box,
long-division arc and slanted lines are a new math paint record (key -4,
kind + 16*thickness) that `db-math` turns into a native `dl-stroke` path
(butt caps, circle kappa 36195/65536). Painting stays vector in every
backend that already draws SVG strokes. `radical` is the msqrt
construction. `updiagonalarrow` draws its line without a head (mode 4).

**mfenced** is laid out as its MathML 3 3.3.8 expansion without changing
the DOM: implied fences and separators are shaped from the operator
dictionary in the form their position gives them (inferred, as authored
siblings would be), and stretched against the children plus every
non-stretchy implied operator (each measured once and discarded), which is
what Core 3.3.1.1 gives an authored row. The engine pins equality of box
metrics and every glyph position against the authored expansion,
including a stretched fence and repeating separators.

**mlabeledtr** labels take no column; when the table is the whole display
they sit at the column edges with the table centred unless that would come
nearer a label than minlabelspacing (0.8em).

**Line breaking.** Only display formulas break (inline breaking interacts
with the paragraph's line breaker and is parked). The breakable row is the
display's inferred row or the one reached through single mrow/mstyle
children; opportunities are its operators (break before, after for , ;
U+2063 or linebreakstyle=after); greedy best-rank-last-fit lines;
continuation indent indentshift or 2em; 0.25em between lines; overflow of
an unbreakable segment is visible, never scaled or clipped.

**mglyph** sizes from width/height/valign; its `src` is not fetched (image
ids are box-keyed in the host's picture numbering, so a math-internal
picture needs resolve, picture-list and paint plumbing across emission),
so it draws its `alt` and reports mode 4. Parked.

**Accessible math.** `nome.mathspeak` writes a MathSpeak-like English
linearisation into the Formula's /Alt when neither aria-label nor alttext
exists (PDF/UA-1 7.7). Before B20 such a Formula had no /Alt at all, which
veraPDF's PDF/UA-1 profile reports. PDF 2.0 MathML associated files remain
an owner decision (SPEC).

**Evidence (D1384).** Forty-nine `bb engine` b20 rows plus a later guard;
40 were RED at e86624f7. Ten mutants are RED (one first survived and its
fixture was strengthened). 1230 inputs are byte-identical except the one
document that uses `mfenced`. A tagged report fails veraPDF PDF/UA-1 7.7 at
main and passes here. The record is in [data/d1384](data/d1384/).

## B17: content lost at large scales, and the SVG input gaps (D1388)

**Root cause of the vanishing arcs.** Path coordinates are 1/1024 user unit.
Projection pulls the 16-unit output budget back through the CTM
(`vp-local-tolerance`), so a 200-unit viewBox drawn at 300px (scale 1.5)
leaves 10 path units. `vg-rounding-bound` charges every endpoint arc a fixed
numeric floor of `8 + 4*ceil(radius*eq/2^28)` -- at least 12 path units for
any radius, from the center normalization -- and `vg-arc-core` refuses when
that floor exceeds the budget. Above a scale of 16/12 = 4/3 every arc was
refused, and `sh-shape` drops a refused shape whole (`sp-prefix` keeps the
path up to the arc). Circles and ellipses are two half arcs and rounded rects
four quarter arcs, so they vanished; a path made only of `C` never asks for a
budget. That is why the D1382 probe saw them at 100 and 200px and not at 300.
It was not an integer overflow, and the cubic construction was never wrong.

**Fix.** `vg-arc-fit` (kin/svggeom.kin) keeps the arc primitive's refusal and
its laws (`impossible precision is refused`, `legacy bound remains
conservative`) and retries a refused arc with a doubled budget, up to 65536
path units (64 user units); the SVG callers (`sp-core`'s `A`, `sh-shape`'s
circle, ellipse and rounded corners) use it. The output is as exact as the
fixed-point input admits; a shape is dropped only for an arc no budget admits.
Arcs that fitted before are unchanged: the first try is the old call.

**Measured on `bb resvg`** (67 cases): 45 matches before, 60 after. Fifteen
expected failures flip: the circle, ellipse, rounded-rect and pattern cases
(and `shapes/rect/mm-values` and `percentage-values-1`, whose rects have `rx`:
D1382 had triaged them as unit/percentage bugs), the hsl/hsla colours (a
colour function with a percentage or a remembered space answers the long
`ck-rgba` form; the SVG decoder tested the length, not the kind), the paint
fallback (`gr-find` read `#g) green` as the id), `paint-order`,
`context-fill` through `<use>`, `<switch>`, `systemLanguage` on the root,
`transform-origin` and the self-referencing clipPath (its inner reference is
now ignored; before, the cycle ran into the 64-deep bound and the whole image
failed, frame included). `rgba(0, 127, 0, 50%)`
stays a known difference: resvg paints it black, CSS Color 4 makes it a valid
half-transparent green, and nome now paints that. `stroke-dasharray="none"`
was already solid; its 1438 pixels are half-pixel edge antialiasing.

## `<foreignObject>`: size, plan and the first slice (D1461)

The owner decided on 2026-12-02: "yes to HTML foreignObject, but we can defer
it if it's a really big change". This section sizes the whole feature, records
the slice D1461 landed and lists what is left with an estimate for each part.

**What the feature is.** SVG 2 23.2: a `<foreignObject>` establishes a new CSS
formatting context for its HTML children in the SVG's user space. The children
are laid out by the CSS engine in a box of the element's x/y/width/height (user
units, under every transform above it). They are painted in SVG paint order,
under the SVG ancestors' group effects (opacity, clip-path, mask, filter), and
clipped per `overflow`. They stay part of the document for selectors, counters,
links and tagging. An SVG used as an image (secure static mode, SVG Integration
2.2) never lays it out, and browsers agree.

**How inline SVG worked before.** The pipeline had six facts that bear on this:

- `lo-display-one` marks an inline root `un-replaced`.
- `kids-of` skips a replaced element's subtree, so no SVG descendant is a box.
- `sl-copy` drops non-SVG elements from the SVG's own copy.
- The SVG is painted by `sg-root`/`sg-walk` into a vector picture placed by one `dl-image`.
- The HTML cascade already computes rows for HTML elements under a foreignObject, but nothing reads them.
- D1396's SVG links show the shape of carrying SVG-space geometry out to the page: a marker op, a walk over the page tape, and the emitter.

**Sizing.** Two designs were weighed.

1. **A separate nested layout** (`mg-pass`-style, as margin boxes lay out
   running elements). This means a second box tree, facts, model and paint
   inputs per foreignObject. The tape would go inside the SVG picture at the
   foreignObject's place in paint order, so SVG effects and order come free.
   The cost is that every page-level consumer has to learn about content
   inside a picture: text extraction, links, tags with MCIDs (which Forms may
   not carry), fonts, and font subsets. Estimate: 8–12 agent-days.
2. **The foreignObject as a box of the main tree** (D1461). It is an
   absolutely positioned child of the SVG root's replaced box, with the root
   as its containing block, and it is drawn through a per-placement matrix
   (the `hp-build` slot CSS transforms already use). Layout, text, fonts,
   links, tags, clipping and stacking are the HTML pipeline's unchanged. The
   new work is narrow: the cascade rules, which foreignObjects render, the
   containing block, and the matrix. Estimate: 1.5–2 agent-days. It does not
   give SVG paint order or SVG group effects.

D1461 implements design 2 as the slice that fits. The remainder is
design-2-compatible except paint order, which needs design 1's insertion
point or a picture split.

**What D1461 does.** Each part is a module or an edit:

- **Cascade** (`nome.svgforeign` `fo-sheet`, appended to `nome.svghints`'
  zero-specificity presentation layer, only when a foreignObject exists):
  - `:where(svghint|foreignObject){position:absolute;left:0;top:0;width:0;height:0;overflow:clip;display:block}`;
  - x/y/width/height become `left`/`top`/`width`/`height` as `calc(N px / 1024)` (or `%`).
  - Values are written as digits by nome and selectors escape the attribute, so attribute text never becomes CSS.
- **Display** (`fo-display`, after `lo-display`'s walk):
  - A foreignObject renders only as a descendant of an inline root through
    `<g>`, `<a>` and a `<switch>`'s picked child. Every element on the way must
    be displayed and pass `systemLanguage`/`requiredExtensions` (the SVG
    painter's `sg-conditions`/`sg-switch-pick`, moved to `nome.svgcondition`
    so the HTML side can ask).
  - Its width and height must be positive.
  - The root becomes `un-foreign-host` (3, still `>= un-replaced`).
- **Box tree** (`foreign-kids`): a foreign host's box keeps its
  foreignObjects' boxes (block-level flow roots with their HTML children).
- **Layout** (`nome.svgforeignbox` `fo-position`, after `tl-inline-cb`): the
  box's containing block is the root (`posn` `-2 - cb`). D1447's
  atomic-inline containing-block path places it on the root's page. It is
  never fragmented.
- **Paint** (`fo-matrix`, from `hp-build`):
  - The matrix is `sv-viewport-fit` at the root's used content size, then the
    root's `transform`, then each ancestor's (and the foreignObject's own)
    `transform`, as in `sg-root`/`sg-walk`.
  - It is turned about the padding-box corner, with the padding added.
  - It is composed with CSS transforms around the SVG through `db-overflow`'s ancestor chain.
- **Links** (`nome.svgforeignlink`): `hp-rows` carries drawn matrices to the
  emitter through the prepared table (`sl-matrix-tag` rows). A link inside a
  foreignObject is the axis-aligned box of its mapped rectangle. HTML links
  under CSS transforms elsewhere are untouched: they keep their untransformed
  rectangle, a pre-existing gap.
- **Tagging**: the content is structure under the SVG's `Figure` (`Figure` > `Div` > `Link`). veraPDF UA-1 passes.

**Left, with estimates (agent-days).**

| Part | Estimate | What it needs |
|---|---:|---|
| (1) SVG paint order: content between earlier and later SVG siblings (WPT `foreign-object-paints-before-rect`) | 2–3 | A marker op at the foreignObject's place in `sg-walk`, and the picture split there into a before and an after Form (or design 1's in-picture tape), with the HTML layer drawn between. |
| (2) SVG ancestor effects on the content: group opacity, clip-path, mask, filter | 2 | Replay the ancestors' `sg-effects` around the HTML layer, through the same matrix chain. |
| (3) Nested `<svg>` viewports, CSS `transform`/`transform-origin` on SVG elements, x/y/width/height as author CSS geometry properties, percentages of the viewBox | 1 | — |
| (4) `<use>` instances of a foreignObject; foreignObjects in patterns, markers and masks | 2–3 | A layout per instance. |
| (5) Vertical-writing-mode roots and orthogonal hosts | 0.5 | — |
| (6) Links under any CSS transform (the general HTML gap) and `/QuadPoints` for rotated ones | 1 | — |

The total left is about 8.5–10.5 agent-days. Fragmentation needs nothing (an inline SVG is monolithic). Standalone SVG images need nothing (inert by policy).

## Slice: text on a path (B28, D1711)

D1396 (B17) had placed glyphs on a `textPath`'s `href` path from
`startOffset`; D1711 completes SVG 2 11.8 and the layout algorithm's
steps 3 and 8 (SPEC "SVG text on a path"). What it adds:

- **The path.** SVG 2's `path` attribute first (its valid prefix), then
  `href`, then `xlink:href`; any basic shape through its equivalent path;
  the referenced element's own transform. A textPath naming nothing with
  geometry draws none of its content.
- **Positioning.** A textPath starts an anchored chunk at `startOffset`
  (percentage of the length, or a length scaled by the target's
  `pathLength`); `x` inside is a distance along the path, `y` is ignored,
  `dx`/`dy` move along and off it, `text-anchor` anchors each chunk on the
  straight line before it is mapped. Text after the textPath continues from
  the path's end point. Several textPaths in one `<text>` each start at their
  own path.
- **Hiding and wrapping.** A glyph whose midpoint is off an open path is not
  drawn; on one closed subpath the text wraps once round, inside the range
  text-anchor gives (step 8.9). `side="right"` reverses the path.
- **Arc length.** `nome.svgalong` replaces D1396's sixteen uniform chords a
  cubic (0.47 px short over the 405 px arch `M 20 200 C 60 20 240 20 280 200`,
  0.75 px over an S of 263 px, and each glyph turned to its chord's direction,
  in steps of up to eight degrees) with adaptive de Casteljau pieces (control
  points within 1/64 px of the chord, polygon within 16/1024 px of it),
  Gravesen's length a piece and the curve's own end tangents interpolated.
  The arch is now 10/1024 px from its 4,096-step reference and the S
  13/1024 px, a point within 1/64 px of the curve and its direction within
  0.15 degree (`svgalongtest`). Bound: (pieces before d) x 12/1024 px.
- **Extraction.** Each glyph on a path is turned on its own, so pdftotext
  read D1396's per-glyph ActualText rotated glyph by glyph (`Hello curved
  world` came out as `Hello c urv e d rld o w`). A run of glyphs drawn
  together now carries its characters as one ActualText on its first glyph
  (the rest an empty one): `Hello curved world` extracts as written. veraPDF
  PDF/UA-1 passes with the text in the SVG's Figure.

**Chrome comparison.** `kin/scripts/textpath-chrome` reads Chrome 159's
getStartPositionOfChar/getRotationOfChar for 18 cases (lines, a cubic, an
arc, a quadratic, two subpaths, every attribute above) in nome's bundled
Arimo into `test/engine/textpath-chrome.json`; `bb engine`'s "svg b28" rows
hold nome within 0.25 px and 0.5 degree of every drawn glyph (on the cubic
nome is within 0.02 px of the exact position where Chrome, whose path
measure flattens to half a pixel, is 0.1 px off). Where Chrome departs from
SVG 2 the rows use the spec's arithmetic instead: Chrome draws nothing on a
basic shape, stops at a closed path's end instead of wrapping, and turns a
`rotate`d glyph about its middle rather than its origin; Chrome also lays an
in-error textPath's content out invisibly and starts the text after it past
it, where nome goes on from the content's straight-line end (SVG 2 says only
that the content is not rendered).

**Not done.** `method="stretch"` (drawn as `align`, as Chrome and Firefox
do) and `spacing="auto"` (as `exact`): SVG 2 11.8.2 leaves both to the user
agent; stretch would warp each glyph's outline along the path and so lose
the native glyph. Vertical text on a path. **The resvg suite's
`text/textPath` cases are not vendored**: they are rendered in resvg's Noto
Sans test fonts, and the pinned subset's rule (test/resvg/README.md) is no
`<text>` and no upstream font files; comparing anti-aliased text pixels
under the suite's 400-pixel tolerance would also measure the rasterizer's
glyph edges rather than positions. Chrome's glyph positions in a face nome
bundles test the positions directly instead.
