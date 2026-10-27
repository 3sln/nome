# HTML outlines (D1176)

Baseline D1175 is `fff141fc`. The first 40 engine assertions pass seven
controls and fail 33 painting cases. Original failures and later diagnostic
rows are retained in `data/d1176/`; no passing browser contract is relaxed.

## Values and native paint

[CSS UI 3 §4](https://www.w3.org/TR/css-ui-3/#outline) defines non-layout
outlines, matching line styles, independent offsets and a minimum outside size
of twice the outline width when negative offsets collapse either dimension.
The print policy follows the border box, adds the offset and line width to
nonzero paired corner radii and keeps a complete connected ring per placed
fragment. Each physical axis clamps independently around its original center.
Dash/dot marks retain the existing clipped side-run construction and relief
styles retain side shading; this does not claim identical platform dash phase
at curved corners. Exact focus-region union and overlap appearance are implementation choices;
per-fragment rings do not cut open edges as sliced inline borders do.

Kin's optional used-text extension adds four slots (150–153), without changing
the dense table. Balanced admission remains a bijection over all optional
properties. Shared optional radius-footer records use kind 3 and carry
`[box,3,width,offset,style,0,ARGB]`, sorted alongside box/text shadows by box.
Only active, visible outlines produce records. Width keywords are 1/3/5 CSS
pixels; lengths and grouped math use the declaring writer's font context.
Inherited width and offset are resolved separately before the child paints.
Color uses the existing Kin sRGB conversion; currentcolor/auto use the current
text color for this PDF policy.

Widths and signed offsets snap in CSS pixels: truncate magnitude and preserve
a nonzero subpixel hairline as one pixel. Independent Chrome observations
confirmed `2.5→2`, `-2.5→-2`, `.5→1`, `-.5→-1`; the original fractional
expectations and failed observations are retained. CSS UI 4 defines the offset's
computed value with the same line-width snapping. No floating point is used.

The painter consumes the existing outline phase. It builds a temporary border
row with uniform width/style/color and uses the established native band, dash,
dot, double and relief painters. Rounded rings expand normalized corner radii;
uniform solid/double bands join into one nonzero native fill, preventing shared
edge antialias seams and repeated translucent alpha. The original four-band
corner failure is retained. No PDF image, mask or outlined foreground text is introduced. Main native text
and existing ancestor clips, transforms and opacity scopes retain ownership.
Outline-only ordinary spans receive visual placements. Inactive outline steps
are pruned once before placement/page indexing (and after table paint rebuilds
that order), preventing new empty clip/owner commands in unaffected PDFs.

`auto` is a solid ring, as requested and explicitly permitted by UI 3. Chrome's
platform focus appearance remains in the original reference. A separately
authored solid browser probe supplies the comparison for this policy; Nome's
auto and solid crops must be byte-identical after their fixed authored
200-pixel placement difference, with no image registration or fitting.

## Shorthand and stacking observations

The original grammar allowed `auto` in both outline-style and outline-color,
so the generic ambiguity refusal lost `outline:auto`. [CSS UI 4 §3.1](https://drafts.csswg.org/css-ui-4/#outline)
explicitly sets both longhands in the ambiguous form. The existing shorthand
precedence gate plus shared-run fill implements that sentence, including a
width beside auto and explicit style/color forms. CSS-wide outline shorthands
now use the existing border-wide expansion route; original inherited-style
and inherited-width failures are retained. Offset stays independent of the
shorthand, as the specification requires.

UI 3 leaves outline stacking to implementations. Chrome paints an overlapping
positioned child over the parent's ring in one original probe. Nome paints the
ring in Appendix E's outline phase, after that child, as the task requires.
The observer records the original blue browser pixel and the separate red
Nome policy prediction explicitly; it does not relabel this as browser parity.

One existing index law explicitly assumed outlines were never drawn. Its
background/border/outline fixture now expects three steps on its first page
and two on its other page, each once despite duplicate placements, and checks
that outline is the final step. This is the intentional new phase, rather than
an unrelated expectation change. The first full unit run also caught Rust's
single-borrow requirement in in-place step compaction; saved locals fix it.
An initial hidden-parent inheritance probe was replaced with independent
parent-blue/child-red filtering; the new diagnostic then identified the actual
missing CSS-wide expansion. Original observations are retained.

## Browser evidence

The new release-review document uses rounded solid, offset double, dashed and
inward rings as document-control frames. Its original Chrome reference has one
page and 39 words. Twenty-nine computed-style observations independently derive
26.6-LU geometry. Twelve visual probes cover gaps, holes, rounded corners,
double bands, clamped centers, alpha and the two explicit stacking/auto policies.
Additional native fixtures cover two-page ordinary inline fragments, own versus
ancestor clipping, transforms, opacity and table cells. Chrome source hashes,
computed values, samples and raw RGB are retained in `outlineinput/reference.json`.

## Measured native/browser proof

The exact final frozen D1175 control passes 14 of 57 assertions and fails 43;
current Kin passes 57. The report passes the existing default acceptance limits
with one page, 39 exact Chrome words, whole-page MAE 0.00680690 and ink
0.10742833, and all four original 288-dpi RGB regions. The frozen report fails
whole-page ink and each of those four regions.

All sixteen new PDFs are identical in four hosts and qpdf-valid, with zero
images. Original interior/exterior samples agree within one color serialization
unit, except the separately predicted stacking policy. Two-page fragments
retain twelve native AB words; clip/transform/opacity/table contexts retain
four. Tagged PDF/A-2a plus PDF/UA documents and no-outline controls validate
completely, preserve the same main MCIDs and native words, and stay vector.
The committed D1174 box-shadow and D1175 text-shadow proof JSON records are
exactly unchanged under the new four-host drivers.

## Performance

Twenty-one alternating 100-document CPU pairs preserve identical 107-page,
2,210,652-byte batches and all 100 small PDFs in all four hosts. Go minima/
medians are 1.092836/1.134096s before and 1.084519/1.115546s after; Rust
0.556324/0.576108s before and 0.557242/0.583304s after. Paired-median 95%
bootstrap intervals (20,000 resamples, seed 1176) are [-0.039675,0.005101]s
Go and [-0.009512,0.024545]s Rust. Both include zero: no detected regression
or speedup claim. Raw CPU/wall samples and load observations are retained.

## Mutation and gate discipline

Seven compiling production mutations fail assertions: lost offset, lost
short-axis clamp, missing auto ring, lost original corner radii, ambiguous
auto shorthand, separate native alpha applications and missing outline-phase
ownership. Each source restores byte-exactly in `finally`; final regeneration
finishes before the accepted full engine/unit runs. The restored engine passes
2363/2363 (2306 plus 57 additive rows), and unit passes 1261 laws per Go, Rust
and C# (1254 plus seven). The two intentional index-count updates are explained
above; no historical engine answer changes.

All 61 required/affected foreground capped gate commands pass, including
acceptance-check and verify **61/61**. All 60 earlier acceptance contracts,
original Chrome records and measured result rows, plus the complete manual
reference, remain unchanged. Native host sources are unchanged.

The complete prior-input inventory covers 783 documents across all four hosts
(3,132 comparisons). Every PDF is byte-identical to D1175, with zero host
differences. The complete intended prior-PDF change set is empty. Receipts
reuse source-pinned baseline hashes and render every current host afresh. The
runner survived the reconnect through the third cohort; the last cohort was
completed directly with a fresh capped foreground invocation.

Both standard entrypoints complete without skips: `bb bench-doc 3 3` and
`bench/path10x/smalldocs.sh 10`. The latter retains both one-process hosts and
all ten interleaved per-process Go/Rust/Chrome measurements. These loaded-machine
entrypoint timings are descriptive; the paired CPU intervals above govern the
regression conclusion.
