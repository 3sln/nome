# Preferred aspect ratios (D1177)

The contract is [CSS Sizing4 §4.1–4.4](https://www.w3.org/TR/css-sizing-4/#aspect-ratio).
The original runtime is D1176 (`efb7f783`). The initial 20-row engine run
reproduces missing CSS ratio transfer. The first expanded frozen run passes nine
controls and fails 22 of 31 assertions. No historical engine expectation changes.
The initial zero-height paint observation retained a degenerate background path;
its expected width was corrected from zero to the authored 120px before the
final frozen run. Original observations remain in `data/d1177/`.

The expected sizes in `test/acceptance/aspectinput/cases.json` are independent
spec arithmetic. For example, 120px at 3:2 gives 80px; a 50% width in 200px
at 2:1 gives 50px height. With 10px padding on every side, a 120px content
width at 2:1 gives a 140×80 border box, while a 120px border-box width gives
120×60 for a ratio-only value. The `auto && ratio` form always uses content
sizes even under border-box sizing: (120−20)/2+20 = 70px. The original
acceptance failure caught this distinction: its 384px-wide middle card needs
(384−32)/4+32 = 120px height, rather than the 96px ratio-only height. The
original Chrome reference and all default raster limits stay unchanged. Two
definite preferred sizes remain independent. A zero numerator or
denominator removes the preferred ratio. A 20×10 PNG independently supplies
natural sizes and a 2:1 natural ratio: authored 1:1 at width 120px gives
120×120, while `auto 1` gives 120×60. Its decoded bytes are embedded directly
in both production and browser fixtures. The final suite adds intrinsic-width
minimums and shrink-to-fit/float controls, plus a specified-width flex paragraph
that distinguishes transferred minimums from content minimums.

Automatic block minimums protect a 100px child against a 60px ratio height;
explicit zero minimum and scrollable overflow permit 60px. Non-scrollable `clip` retains the content minimum. Flex row automatic
minimums consume the transferred size suggestion, while explicit `min-width:0`
permits shrinkage. A definite percentage height transfers into width; an
indefinite percentage height behaves as auto and instead derives from width.
These expected dimensions are cross-checked through the acceptance harness's
isolated fixture server, print media, image readiness and CDP observer.
Chrome 156.0.8078.48's original rectangles and computed values are preserved in
`data/d1177/chrome.json`, with fixture and harness source hashes.

All sizing logic remains in Kin. Optional property slot 154 carries the computed
ratio without growing the 125-slot dense text table. Unitless grouped math uses
the existing CSS math evaluator. Model stride 69 adds the oriented ratio,
sizing flags and natural content dimensions; every native host continues to hand arenas through unchanged.
Layout resolves the percentage basis first, applies the content/border-box
ratio in the proper axis, and retains content-based automatic block minimums.
The stride identity law is intentionally updated from 64 to 69. Integer products
use I64 before division; division truncates to LayoutUnits and saturates at the
layout limit. No host floating point or layout policy is introduced.

Image presentational hints exposed an existing footnote copy problem: sparse
optional rows were copied ahead of a newly appended dense root row. The new
root now precedes the relocated sparse records/footer. The existing production
inline-footnote image assertion traverses this path. The original panic and
border-box double-subtraction observation are retained as diagnostic history.

The production acceptance document is a print-format register with three
colored cards whose heights depend on ratios. Its original Chrome print is
added to the compact reference; earlier records and limits remain intact.
`aspectratio-proof` checks identical PDFs in all four hosts, qpdf validity,
exact words/pages and native vector content, plus a failing frozen control.
`aspectratio-chrome` reproduces the independent sizing observations.

The final minimum-size audit extends the suite to 72 rows. Five initial
replaced-element expectations wrongly used the raw 20×10 natural dimensions
as the content suggestion. [Sizing3 §5.1](https://www.w3.org/TR/css-sizing-3/#intrinsic-sizes)
defines intrinsic size by float sizing with the preferred size automatic **in
that axis**, retaining the definite opposite preferred size. Thus height 60px
with a 1:1 preferred ratio has intrinsic inline size 60px; with the natural
2:1 ratio it has 120px. Conversely width 120px gives intrinsic block sizes
120px and 60px. [Flexbox §4.5](https://www.w3.org/TR/css-flexbox-1/#min-size-auto)
then compares these cross-constrained content suggestions with transferred
suggestions and caps by an independent specified main size. The original
arithmetic and raw Chrome observations are retained in
`minimum-audit-initial-arithmetic.json` and `chrome-audit-raw.json`.

One browser difference remains explicit: a non-replaced row item containing a
150px child, height 60px, max-height 40px and ratio 2:1 in 50px available
width has a Flexbox §4.5 content suggestion clamped to 40×2 = 80px, and
transferred suggestion 80px. The normative engine expectation is 80×40;
Chrome 156 reports 150×40. The browser check records that difference with a
separate `chrome_width`, without changing the normative engine expectation.
The production acceptance document does not exercise this discrepancy.
Column flex minimums and definite row/column stretch sizes are also covered.

Two final paragraph controls use 20px width and 20px line height: the pinned
A-space-A text wraps to two lines. Automatic block minimum gives 40px; an
explicit zero minimum permits the 10px ratio height and overflowing text.
These distinguish the text pass from child-block measurement.

The final 72-row frozen D1176 run passes 21 controls and fails 51. A later
paragraph/natural-size audit against the initially green implementation passes
69/72 and exposes three additional failures, retained in
`natural-and-paragraph-audit-before.txt.gz`. Text measurement had raised the
block size, but a subsequent width walk recomputed the ratio and erased it.
Model cell 68 now retains a non-replaced paragraph's measured content minimum
so later ratio transfers honor it; fresh measurements can reduce that minimum,
and explicit zero minimums bypass it. For replaced boxes the same cell stores
the natural block contribution after transferring the known natural inline
size through the preferred ratio. This is the Sizing3 intrinsic float size,
rather than the original image's pixel height. Nonuniform padding also tests
the pure-ratio border-box conversion. Natural automatic preferred sizes are
content sizes; they are wrapped before the shared border-box normalization,
while author constraints retain the normal border-box policy.

Six additive unit laws check ordered bounds, proportional transfer, wide-product
saturation, normalization order, intrinsic sizing-box transfer and retention of
measured paragraph minimums. Earlier green gate, inventory and performance
receipts are retained under `prior-natural-intrinsics/`; they are development
history, not substitutes for the final-tree runs. New source files are explicitly
marked for addition before final driver builds, so the driver's git-ls-files
fingerprint includes the new modules. Production hosts remain unchanged.

Final verification: all 2,435 engine assertions and 1,267 unit laws per
Go/Rust/C# pass on the restored source. Four compiling mutation runs are
assertion-RED. All 64 required/affected foreground capped commands pass, including
acceptance-check and verification 62/62. All 61 previous result rows, contracts,
Chrome records and limits remain exactly equal; the manual reference is byte
identical. The new one-page document has 29 exact Chrome words and passes
default MAE 0.0058090051 and ink difference 0.1070401049. Eight new PDF renders
agree across all four hosts and pass qpdf checks; primary cards/text are native.
The proof checks driver source freshness against the generated aspect module.

All 788 prior inputs (HTML, 200 small documents, 100 SVG variants and seven
books) remain byte-identical to D1176 across four hosts: 3,152 comparisons.
The entire intended prior-PDF change list is empty. Final inventory receipts
record the implementation hash; the earlier green inventory remains archived
under `prior-natural-intrinsics/`.

Twenty-one alternating 100-document CPU pairs retain 107 pages and 2,210,652
bytes in every batch. Go minimum/median: 1.175393/1.241954s before and
1.178251/1.248031s after; Rust: 0.607060/0.631988s before and
0.607798/0.629300s after. Paired median 95% intervals are
[-0.004246,+0.011547]s (Go), [-0.008912,+0.010345]s (Rust); both contain zero.
These measurements establish no detected regression or speedup claim.
`bb bench-doc 3 3` and the standard ten-document smalldocs entrypoint complete
without skips. Their original output and machine-load observations are archived
alongside the paired samples, not substituted for CPU measurements.
