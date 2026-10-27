# SVG masks (D1166)

Date confirmed: **2026-10-23 UTC**. This implements the mask slice parked in
[svg-mathml.md](svg-mathml.md). Runtime decisions, geometry, conversion and PDF
resources stay in kin. Native hosts are unchanged.

The specification sources checked today are [CSS Masking 1, published CRD,
§§7.1, 7.2, 7.10 and 9](https://www.w3.org/TR/css-masking-1/), its
[18 August 2026 editor draft](https://drafts.csswg.org/css-masking-1/),
[Filter Effects luminanceToAlpha](https://drafts.csswg.org/filter-effects-1/#feColorMatrixElement),
and ISO 32000-1 §§11.5.2–11.5.3; Adobe’s freely available
[PDF Reference §7.4.2](https://opensource.adobe.com/dc-acrobat-sdk-docs/pdfstandards/pdfreference1.6.pdf)
also gives the DeviceRGB luminosity formula. PDF/A-2 permits transparency; PDF/A-1's
existing transparency refusal remains. The published mask rectangle defaults
are x/y=-10%, width/height=120%; the newer draft's no-rectangle-attributes
clipping change is not adopted in this published-spec slice.

## Geometry and composition

The sparse SVG cascade adds mask-image, mask-type, mask-mode and
color-interpolation. The SVG mask presentation attribute enters the actual
HTML cascade through its shorthand, so CSS declarations and CSS-wide values
retain their usual precedence. Source styles inherit from the definition's
ancestors, never from the masked object. mask-type initially means luminance;
mask-mode initially means match-source, and explicit alpha/luminance overrides
the resource. Parsed-asset cache version 9 identifies the expanded style schema.

maskUnits and maskContentUnits are independent. The former defaults to
objectBoundingBox and maps the region through the target's geometric bounds;
the latter defaults to userSpaceOnUse and maps only the content. The normalized
content map is `(width,0,0,height,left,top)` in target user space. Region clipping
occurs outside that map. Geometric bounds precede clipping, masking, stroke
reach and opacity. The existing geometry hints keep text/image object bounds
separate from painted reach.

Projection renders ordinary supported SVG paint into the mask, including
paths, strokes, groups, use, gradients, patterns, markers, images and native
text. A branch-local reference stack prevents recursion. Mask definitions do
not paint directly, including when outside defs. Referenced mask display does
not suppress its children. Empty, missing, wrong-kind or zero-area mask sources and cyclic
references produce transparent black, as CSS Masking §7.1 specifies.

The existing clip wrapper runs first, the mask applies to that whole result,
and the existing element opacity group composites last. Nesting creates
independent content/mask Forms rather than overwriting a graphics-state mask.
Shared Forms retain no occurrence MCIDs; mask glyphs join font subset closure.

Intermediate command 33 carries width/height, interpretation, counted mask and
content tapes. svgimage consumes it into the existing masked-image command 21,
with an optional fifth mode operand; legacy clip command 20 and four-operand
command 21 remain unchanged. New raster intermediates 34/35 request sRGB or
linearRGB luminance conversion before image registration. PDF emission sees
resolved commands and document-local object IDs only.

The existing depth/cell/coordinate bounds remain: at most 64 resource nesting
levels, 1,048,576 aggregate command cells at a mask boundary, and the checked
vector coordinate and affine limits. Object-unit content retains 1/1024-unit
input quantization. At large object-unit scales, a minimum two-unit stable
ellipse budget admits small circles; its additional user-space error is at
most two normalized path units times the transform norm. This is separate from
the ordinary 16/1024px output budget. No existing geometry path changes.
[SVG2 §8.11](https://www.w3.org/TR/SVG/coords.html#ObjectBoundingBox) requires
objectBoundingBox effects to be ignored when geometry has zero width or height,
even for a visibly thick stroked line. A separate resolution code preserves the
already-clipped content for that case; an empty/invalid mask region remains
transparent black. The new horizontal-line production row was assertion RED
before this correction and GREEN after it; a law covers both region and content
units and retained stroke paint.

PNG/WebP luminance conversion admits at most 262,144 source pixels and checks
dimensions before allocating the conversion surface.

## PDF color semantics and approximations

An alpha mask emits `/SMask << /S /Alpha /G ... >>`: color channels do not
contribute. A luminance mask emits `/S /Luminosity` with an explicit black
`/BC [0 0 0]`. Its isolated group uses DeviceRGB, but its painted RGB channels
are first converted to equal CSS-weighted gray. **Original colored RGB is never
handed directly to PDF's luminosity conversion.**

CSS uses `L=.2126 R+.7152 G+.0722 B`. PDF's DeviceRGB conversion uses
`.30 R+.59 G+.11 B`. They disagree for colored paint. Equal gray channels make
the PDF coefficients sum to one, yielding the already-computed CSS scalar.
This also multiplies luminance by coverage: compositing over the black mask
backdrop gives alpha*L. For default sRGB and normal source-over, this linear
map commutes with compositing, including overlapping translucent paint and
isolated opacity groups. Gradients convert stop colors while retaining their
independent stop alpha; pattern/instance color content is converted recursively.
Nested masks preserve their own interpretations.

The conversion rounds to an eight-bit gray channel. Native solid/text paint
retains nome's existing channel/256 PDF convention, while native gradient stop
components use channel/255. Thus a solid primary green becomes 182/256 rather
than exactly .7152; white is 255/256. Quantization and this existing encoding are
explicit approximations, not a claim of exact sRGB colorimetry. DeviceRGB plus
the existing sRGB PDF/A output intent is retained; no new ICC transform is
invented. Raster RGB samples are treated as sRGB; arbitrary embedded-profile
or non-sRGB gamma conversion is not implemented here. PNG/WebP children decode
to gray with their original alpha, then use
the existing PNG/Image pipeline. Premultiply/unpremultiply can introduce an
additional eight-bit rounding residual for translucent raster samples.

linearRGB converts individual paint colors through the existing sRGB transfer
function before weighting. This is a paint-level approximation for nonlinear
conversion after overlapping sRGB paint and for gradients interpolated between
converted stops. Full post-composite linearRGB evaluation is deferred. Existing
rasterization policy is unchanged: vector masks remain vector; only original
raster children produce Image XObjects. JPEG has no kin pixel decoder and is
not admitted as luminance mask content; that child contributes no mask paint.
JPEG remains admitted in alpha masks.

## Scope retained for later work

This slice accepts a single local SVG mask reference on supported SVG graphic,
container, image, text-root and use occurrences, including an SVG root. It does
not add a separate tspan/textPath effect boundary. External mask-source URLs,
multiple CSS mask layers, mask-position/size/repeat/composite, CSS filters and
blend modes remain outside this admission. Those properties' existing arithmetic
is not production integration. A reference to an external document must not
be mistaken for a same-ID local resource.

**HTML mask-image is deferred.** SVG assets own closed resource trees and a
resolved vector tape. HTML masking would need an occurrence-wide display-list
scope around arbitrary HTML descendants, CSS image/layer resolution and
layout-box mask-origin/clip/size/repeat. The SVG resource wrapper alone cannot
supply those inputs. No host-side masking policy is added.

## Independent browser reference

`svg-masks` adds twelve 288dpi RGB regions covering black alpha, colored and
translucent luminance, independent units, normalized circles, clip/opacity,
nested masks, gradients, stylesheet properties, use, native text and invalid
references. The degenerate-geometry supplement independently expands SVG2’s
ignore rule by removing only three inapplicable mask attributes, keeping a
real user-space mask control and preserving the original Chrome record. The original source is printed by **Chrome156.0.8078.48**.
`svgmaskinput/raster.html` adds original PNG/WebP child-image comparisons.
It explicitly requests pixelated image rendering, matching the existing native
nearest-neighbor sampling policy; this removes a sampling-policy discrepancy
without changing mask geometry or comparison thresholds.
The explicit regeneration command is `kin/scripts/svgmask-reference --regenerate`.

Chrome156 leaves nonexistent, zero-width and cyclic SVG mask references
unmasked. CSS Masking §7.1 instead requires transparent black. The original
Chrome record remains stored and its scores remain reported. An additive
independent reference changes only those three mask applications to reference
an explicitly empty mask, with resource paths adjusted for the manual directory.
It imports no nome output, changes no coordinates and changes no thresholds.
All other panels still use the original mask machinery in Chrome. All earlier
48 primary references, seven manual references and their contracts remain intact.

## Laws and mutation controls

Eighteen production assertions exercise default/explicit modes, CSS precedence,
mask-mode overrides, root and group bounds, vector output, nesting, CSS-weighted
green and actual gray PNG/WebP PDF planes. Their expectations follow Masking
§§7.1/7.2/7.10/9 rather than a stored nome result. The initial production fixture
was corrected to a block SVG because its inline descent did not fit the page;
the frozen old implementation is checked with that corrected fixture.
No historical engine expectation changes.

Fifteen new laws bring the suite from 1150 to **1165 laws per Go/Rust/C#**.
They pin primary coefficients (red54, green182, blue18), white/black, preserved
intrinsic alpha, defaults/overrides, independent units with a nonzero object
origin, missing/cyclic/external references, normalized circles on a container,
linearRGB midpoint and straight PNG sample/alpha conversion. Group bounds must
come from children when the group has no shape of its own.

Four compiled mutants fail their intended assertions under `.mutation-lock`:
forced alpha interpretation; a discarded object-content x origin; swapped red
and green luminance inputs; and suppressing the degenerate-object ignore code. All are restored in `finally`. The lock is removed,
source hashes match their original bytes, no mutant text remains, and re-emitted
full unit and engine gates pass on the restored tree: **1881/1881 engine**.
The reference generator rejects an HTTP-error page by checking the expected
word inventory; supplementary resources are explicitly allowlisted.

Final gates, identity and performance evidence is retained under `data/d1166/`.


## Final verification

All **69 precommit core/affected/proof checks** are green, sequentially in the
foreground, capped at 900 seconds each, with exit zero and no FAIL text. The
complete command list, timings and final output tails are in `data/d1166/gates.json`.
Post-commit drift precedes push.

`acceptance-check` and `bb acceptance --verify` both pass **49/49**. All 48
prior acceptance result records are exactly unchanged, as are their contracts,
primary references, original thresholds and seven prior manual records. The
new mask sheet passes default whole-page bounds: MAE **0.00423020**, ink
**0.0218010**, exact words/pages. Its original unnormalized Chrome result is
still reported: MAE **0.0229310**, ink **0.108711**, exact words/pages.
The corrected frozen pre-feature engine passes only **6/18** new rows; the
other twelve are assertion RED. Its final new-document acceptance control
also fails under the final, unchanged bounds.

The new mask proof checks **32 four-host PDFs**: normal/UA/PDF-A-2a/combined
2a+UA/2b vector sheets, normal/combined 2a+UA raster supplements and four
degenerate-geometry controls. Every
corresponding PDF is byte-identical across hosts and passes qpdf; selected
profiles pass the existing metadata/ICC/font/ownership checker. All twenty
primary vector sheets and four degenerate controls have zero Image XObjects;
the primary sheets' shared Forms have no cached
MCIDs. There are **68 RGB region comparisons**, with worst vector MAE
**0.01063595**; PNG/WebP normal-region MAE is **0.00447527 / 0.00794321**.
Four hosts retain the named PDF/A-1 transparency refusal. These checks cover
the existing implemented profile obligations, not external full certification.

The small-document performance control uses the unchanged native Go/Rust API
batch harnesses against frozen before/after builds: one warm-up and eleven
alternating forward/reverse 100-document rounds. CPU min/median and complete
ranges are retained, with output totals and load averages. A median increase
above 5% in either host triggers a second eleven-round control. Build time is
outside every sample. Both standard benchmark entrypoints also run.


All **744 pre-existing inputs** remain byte-identical across all four hosts: 437 tracked HTML documents, 200 small documents, 100 SVG invoices and seven books (3–192 chapters). There are **2,976 before/after host comparisons**, zero changed PDFs and zero host differences. The initial pass actually rendered both builds in all four hosts; the final pass repeated the frozen Go witness and source hashes against that baseline map, then rendered the final build in all four hosts. Full per-input hashes are retained in `pdf-identity.json`. The final two capped cohorts took 678.4s total.

The first paired control measured CPU seconds per 100 documents (107 pages):

| Host | Build | CPU min | CPU median | CPU max |
|---|---|---:|---:|---:|
| go | before | 1.096686 | 1.128242 | 1.208152 |
| go | after | 1.118534 | 1.126222 | 1.217442 |
| rust | before | 0.573318 | 0.598647 | 0.653366 |
| rust | after | 0.578555 | 0.591169 | 0.616647 |

Final paired median differences are Go -0.18% and Rust -1.25%. Neither crosses the predeclared 5% repeat threshold. Raw CPU/wall samples, min/median/ranges, load averages, identical byte totals and configuration remain in the measurement JSON. Both standard benchmark entrypoints completed successfully. The standard entrypoint's per-process CPU clock is coarse enough to record some Rust samples as zero; the repeated native batches above supply the CPU comparison. These loaded-machine measurements establish the recorded cost range; no speedup is claimed.


D1182 adds the production HTML mask consumer in
[css-html-masks.md](css-html-masks.md). It reuses these native soft masks and
CSS-weighted PNG/WebP conversion while keeping text in the ordinary page stream.
The JPEG luminance decoder exclusion remains explicit; failed conversion cannot
silently drop an admitted layer. Historical D1166 receipts above are unchanged.
