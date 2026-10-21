# SVG input and MathML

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

Direct table-directory inspection found **no MATH table in any of the six `test/fonts` fonts**. Vendor an unmodified, version-pinned **STIX Two Math** fixture, with checksum and notices. It uses OFL 1.1; **Libertinus Math** also uses OFL 1.1. **Latin Modern Math** uses the distinct GUST Font License. Preserve applicable reserved-name requirements for modified distributions. [STIX licence](https://raw.githubusercontent.com/stipub/stixfonts/master/OFL.txt), [Libertinus licence](https://raw.githubusercontent.com/alerque/libertinus/master/OFL.txt), [Latin Modern Math](https://ctan.org/pkg/lm-math)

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
| Later | Alpha/luminance masks; advanced text/vector effects separately | 2–5 | `svg-masks` |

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
