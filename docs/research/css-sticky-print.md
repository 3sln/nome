# Sticky positioning in print (D1185)

The frozen D1184 engine fails the first sticky-top row: normal y0 remains0,
where Position3's top20 constraint requires y20. The relative control correctly
adds20 to its normal position. A later sticky at y60 stays60, while a later
relative box becomes80. The survey's parsed-but-unpainted sticky entry is real.

[CSS Positioned Layout3 §3.1](https://drafts.csswg.org/css-position-3/#insets)
resolves percentages against the relevant scrollport.
[§3.4](https://drafts.csswg.org/css-position-3/#sticky-pos) constrains the
position box inside its containing block and expands an undersized sticky view
rectangle by reducing the logical end inset. Sticky is a positioned containing
block and always forms a stacking context. It retains normal-flow allocation;
it does not enter the fixed-position per-page repeat list.

`kin/scripts/stickyprint-chrome` uses the acceptance harness's isolated Chrome
and actual printed PDF pixels, rather than screen DOM coordinates. Thirty-two
independent scenes cover both axes, initial and later normal positions, auto
and negative insets, containing-block limits, logical weak ends in LTR/RTL,
authored and auto margins, percentages, clamp(), nested sticky and relative
ancestors, scroll containers and non-scroll overflow:clip. Its page-sized
240×180 viewport is explicit. The initial uncontrolled viewport trial is also
retained: Chrome's top10% becomes87px for an870px viewport. Print's page size
does not automatically set Chrome's screen scrollport. Nome's print medium
supplies the initial scrollport; it cannot reproduce unspecified caller screen
geometry. No per-page scroll reset or fixed repetition is invented.

The border/padding trial also records a deliberate Chrome print compatibility
choice: a nested scrollport uses the content box on both edges. The
original padding-edge calculation expected x25,y65; Chrome prints x35,y75.
The original trial and expectation are retained. This difference is described
explicitly rather than attributed to normative padding-edge arithmetic. Two
additional25% probes distinguish content160×80 from padding180×100. Chrome
computes left40/top20/bottom20; it prints x55,y75 and bottom-constrained y95.
The padding-box expectations x60,y80/y100 fail and are retained. Before the
correction, the new engine rows fail47/49: the asymmetric original end edge
incorrectly supplied170×90. Both ends now use content-box extents for this
explicit print compatibility choice.

All production behavior is in `stickyposition.kin`, called after flow placement
and percentage resolution, before the existing visual-position shift. The pass
returns immediately when no sticky element exists. It collects the unshifted
border extents, resolves ancestor movements first, finds the containing block
and nearest scroll container, evaluates physical inset math against that
scrollport, and caps the requested visual movement by the position box. Auto
margins contribute zero, following the observed Chrome constraint behavior.
The existing physical/logical edge mapper supplies writing-mode directions.
Paint's existing stacking-context mechanism consumes sticky even with auto
z-index. Hosts and dense arena contracts do not change.

Three multipage probes establish: a second-page sticky header stays at normal
y0; a first-page bottom constraint moves150 to140; a later-page bottom
constraint can move within its own containing block but never enters an earlier
one. The independent primary acceptance document uses explicit nested
scrollports so its Chrome reference is independent of launch viewport defaults.

An oversized authored fixed-height220px block exposes an existing general
fragmentation gap: Chrome fragments it into160px/60px visible paint after its
20px visual offset; Nome defers the oversized block to the next page. The failed
engine comparison and original Chrome observation are retained. A proposed
fragment-copy workaround was removed because it could duplicate semantic
owners and could not repair allocation. This gap remains parked; this change
does not claim general fixed-height fragmentation support. Uniform initial
page-scrollport extents are used for document-space constraint calculations;
varying named-page sizes and fragmented vertical scrollports need further
coverage before broader compatibility claims.

Validation and measured performance receipts are in `data/d1185/`. Intended
changes to prior-document PDFs: none.

The restored implementation passes all3,105 engine assertions (49 added) and
1,360 laws in each of Go/Rust/C# (eight added). Frozen D1184 passes24/49 new
assertions. Four compiling assertion-RED mutants remove start constraints,
containing-block caps, nearest-scrollport recognition and sticky stacking.
The first cap mutation failed compilation due to unused variables and does
not count; the corrected mutation compiles and fails laws. Exact source
restoration, emission and full unit/engine checks precede the final gate sweep.

All51 required/affected gates pass. An unnecessary selective-check module-list
addition initially pulled in a projector dependency outside that harness;
restoring the original list repairs the harness without changing production
Kin. The production four-host build and native proof directly cover the new
module. Both acceptance-check and reference verify pass70/70 documents. All69
earlier contracts, Chrome rows, fingerprints, limits and the complete manual
reference remain unchanged. The new primary has exact text, MAE0.00368863 and
ink difference0.040383 under unchanged global limits, with no exception.
All36 supported primary/supplement fixtures produce identical, qpdf-valid
PDFs in Go/Rust/Java/C#. The oversized-block trial remains a retained failure.

The complete prior-input inventory has907 inputs: all earlier HTML fixtures,
200 small documents,100 SVG invoice variants and seven books. All907 PDFs
remain byte-identical across all four hosts:3,628 unchanged comparisons.
Intended and observed prior-document changes are both empty.

Twenty-one alternating frozen/current100-document CPU pairs preserve107 pages
and2,210,652 bytes in every batch:

| Host | Minimum CPU before → after | Median CPU before → after | Paired median delta | Paired95% interval |
|---|---:|---:|---:|---:|
| Go |1.125451 →1.121868 s |1.206832 →1.207521 s |+0.008266 s |[-0.029722,0.039158] s |
| Rust |0.582518 →0.581943 s |0.624693 →0.631828 s |+0.000581 s |[-0.011182,0.008108] s |

Both paired intervals include zero; no detected regression or speedup is
claimed. The standard three-chapter/three-run book benchmark and20-document
small-documents entrypoint complete without skips. Raw timings, paired
measurements, source hashes, original trial failures and capped gate outputs
are retained beside the structured receipts.
