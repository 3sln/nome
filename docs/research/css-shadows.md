# HTML box shadows (D1174)

The clean starting point is D1173 (`f691308c`). The read-only CSS gap survey
was read before implementation. The initial fifteen production assertions pass
five controls and fail ten paint cases. Frozen drivers were built from that
clean tree in all four hosts before editing sources. Later expanded rows are
also run against those frozen modules; no historical engine answer changes.

## Geometry, order and production ownership

[CSS Backgrounds 3 §6.1](https://www.w3.org/TR/css-backgrounds-3/#box-shadow)
orders shadows front to back. Production traverses the retained list backward.
Outer shadows use the opaque border-box silhouette and knock out the original
border box, including its rounded corners. They precede the background color.
Inset shadows use the complement of a shifted/spread padding-box hole, clipped
to the original rounded padding box. They follow background images and precede
borders. Color alpha and the containing opacity/clip/transform scopes compose
through the existing display list; no layout size or normal-flow advance changes.

A 100×40px border box with `10px 5px 0 3px` has cast bounds
`(7,2,106,46)`px: multiply by 64 for `(448,128,6784,2944)` LU.
A four-pixel inset spread instead contracts the hole to `(14,9,92,32)`px;
negative four-pixel inset spread grows it to `(6,1,108,48)`px. Border widths
step both padding geometry and its radii inward. Spread uses the existing
§6.1.1 cubic: radius 2px and outward spread 8px give
`2 + 8*(1 + (.25 - 1)^3) = 6.625px`, or 424 LU. That helper retains the
already documented Chrome negative-inset-spread corner divergence from D402.

Twenty-nine source styles are observed through the acceptance harness in
Chrome 156.0.8078.48. Twenty-one independent cast/hole bound calculations use
Chrome's computed lengths and element rectangles, with one-LU bounds; four additional calculations check the complete blur support. Colors,
relative and grouped math, none/invalid/hidden/transparent controls, blur
radii and rounded styles retain the original computed-style observations.
The additional production rows test native PDF resources and inline fragments.

Shadow-only ordinary spans need actual visual placements. The existing inline
placement fast path previously activated only for backgrounds, edges or opacity;
it now also recognizes an active shadow. Escaped/case-folded `none` remains
inactive. [CSS Break 3 §5.4](https://www.w3.org/TR/css-break-3/#break-decoration)
uses the joined hypothetical strip for slice, cutting only broken inline
edges; perpendicular shadow ink remains visible. Clone uses each fragment's
own complete shape. A positive spread can also paint a zero-height box.
Three additive boundary rows failed before these production connections were
repaired. A separate Chrome sheet checks slice, clone and a zero-height divider.

Optional records follow the dense radius table, preserving all existing dense
strides. Computed shadow values use a sparse used-text slot. All decoding,
placements, geometry, silhouettes, raster lowering, compression and PDF resource
binding are Kin; no native host source changes.

## Deterministic PDF approximation and bounds

Sharp shadows stay vector polygon paths. A blurred shadow retains its opaque
silhouette inside display-list opcodes 37/38, with six operands on the opener:
`blur, AARRGGBB, x, y, width, height`, all geometry in LU. Exterior clips apply
*after* filtering. At PDF emission a Kin display-list pass creates a constant
color image plus an eight-bit grayscale SMask, using existing native PDF image
resources. The rest of the document remains native text/vector.

The sampling pitch starts at 16 LU (one quarter CSS pixel). It increases to
`ceil(max(width,height)/1024)` LU when necessary, bounding both image dimensions
at 1024 and each surface at 1,048,576 pixels. The support is padded by twice the
blur radius plus a pixel around the displaced caster (four sigma), using
saturating LU arithmetic for both support and spread. The existing deterministic three fractional box blurs
use sigma = half the CSS blur radius, then apply the authored color alpha.
All arithmetic, source planes and compression are shared by the four hosts.
The resolution ceiling is a print-quality policy, not a universal CSS pixel
accuracy claim for arbitrarily large or subpixel effects. The pre-existing blur
gate also retains its documented one-pixel/narrow-sigma 5.8% exception.

An independently evaluated ideal Gaussian checks all 158,656 samples of the
536×296 rectangular mask: the maximum alpha error is **0.0174541**, below the
preselected 0.05 bound. This checks the actual encoded SMask at its authored
sample centers, not a translated or aligned raster comparison.

The original 96-dpi pixelwise Chrome assertion at 0.05 failed and is retained.
PDF sampling and clipping contribute additional differences: the three original
96-dpi crops have maximum channel errors **24/255, 32/255 and 38/255** (outer,
inset, ellipse), under the explicit **0.20** probe bound. Their mean errors are
0.00493, 0.00472 and 0.00416. The independent Gaussian bound stays 0.05.
A retained 384-dpi diagnostic has an inset-corner difference of 50/255 and
separate rounded clipping-edge differences; it is not relabeled as Gaussian
parity. Original full RGB references at both resolutions permit replay.
A separate displaced-caster control exposed an earlier support-window error:
a 60px-offset, 12px-blur shadow lost its far tail. Two final engine rows and a
Chrome pixel at (605,420) retain the counterexample; a pre-fix four-host driver
now fails the same proof. The final mask follows the caster, and the knockout
frame includes both the original box and that complete mask.

No source alignment, page translation, crop registration or earlier acceptance
allowance is changed to hide these observations.

The authored parcel-inspection report uses realistic translucent outer/inset,
multiple and asymmetric rounded shadows. Its whole-page/text and four 288-dpi
RGB regions use the existing default acceptance bounds. The initial report
accidentally overflowed its footer onto a second page in both engines; its HTML,
primary/supplemental reference and failed result are retained. Only this new
uncommitted report's page height was corrected before recording its final
one-page reference. All previous primary/manual references and contracts stay
unchanged.

## Validation records

`data/d1174/` retains the initial and expanded engine observations, original
failures, mutation campaigns, exact-tree gates, Gaussian/Chrome diagnostics,
four-host native resource proofs, complete prior-input PDF inventory and paired
CPU measurements. The first gate sweep's nonexistent `trig` task is an
administrative failure, not a passing gate; the final sweep uses the actual
required and affected task set. The original Rust `sh_shape` export collision
was fixed by adding the distinct production spelling `sh-box-shape`, without
changing the historical standalone geometry API or its probe answer.

The final frozen engine control passes six of the 34 new rows and fails 28.
The exact tree passes **2,276 engine assertions** and **1,245 laws** in each
of Go, Rust and C#. All 51 required/affected precommit commands pass sequentially,
including acceptance-check and acceptance verification **59/59**. The 58 earlier
measured acceptance result records are byte-for-byte equal as JSON values.

All **775 prior inputs** agree across four hosts (3,100 before/after PDF
comparisons). **774 inputs are byte-identical**. The entire intended changed
set is `test/flex/css-flexbox-1.html`: its existing visibility-collapse example
requests `3px 3px 10px canvas`. A four-host ablation changing only that declaration
to `none` restores the frozen original PDF bytes exactly. The inventory comprises
468 tracked HTML inputs, 200 small documents, 100 SVG invoice variants and seven
books; no host differences occur.


## Performance and admission lookup

The first 21 alternating CPU pairs detected a small Rust slowdown: median
0.573453→0.581315s per 100 documents, with a paired-median bootstrap 95% interval
[0.000654, 0.015816]s. These original measurements remain in `pre-dispatch/`.
Expanding the sparse optional-property chain should not make every absent
property more expensive, so the final decoder uses a balanced dispatch. An
additional bijection law checks all sparse property/field round trips, and a
sixth compiling production mutant deliberately misroutes `box-shadow`.
The first Java trial rejected an unreachable terminal return after exhaustive
returning branches; its original compiler output is retained and the final
four-host build succeeds.

The final 21 alternating 100-document CPU pairs measure Go min/median
1.089357/1.141726→1.102742/1.129302s and Rust
0.560986/0.587545→0.563017/0.576771s. Paired-median 95% intervals are
[-0.013330, 0.013385]s (Go) and [-0.014930, 0.004348]s (Rust), using 20,000
bootstrap resamples with seed 1174. Neither shows a statistically detected
regression or speedup. All batches retain 107 pages and 2,210,652 bytes, and
all 100 independent PDFs match the frozen driver in every host.

The final PDF inventory reuses the original, source-pinned D1173 four-host
hashes, re-renders every current PDF in all four hosts, and additionally
requires every result to equal the corresponding pre-dispatch PDF bytes.
Thus the admission refactor is byte-identical even for the one intentionally
changed baseline input. The complete original eight-render-per-input inventory
remains committed; reused records retain its file hashes and provenance.

One preliminary engine check started four seconds before the final mutation
restore emit returned. It is explicitly excluded from accepted evidence and
retained as `pre-dispatch/restore-overlap-engine.*`. Engine was rerun alone
after restoration and all remaining sequential gates. The final `gates.json`
contains only the 51 accepted commands on the exact final source tree.

Both required standard benchmark entrypoints complete on the final tree: `bb bench-doc 3 3` and `bench/path10x/smalldocs.sh 10`. The final four-host inventory confirms all 775 pre-dispatch PDF outputs byte-identical, including the sole intended D1173 difference.
