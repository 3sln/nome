# Ordinary inline boxes (D1169)

The specification contracts are [CSS2.2 box dimensions and inline borders](https://www.w3.org/TR/CSS22/box.html#inline-formatting),
[CSS2.2 line height](https://www.w3.org/TR/CSS22/visudet.html#line-height),
[CSS Fragmentation3 §5.4](https://www.w3.org/TR/css-break-3/#break-decoration),
[Backgrounds3 corner shaping](https://www.w3.org/TR/css-backgrounds-3/#corner-shaping),
and [Color4 opacity](https://www.w3.org/TR/css-color-4/#transparency).

Horizontal padding, border and margins reserve room on the line. Vertical
padding and borders extend the painted box outside its font content area;
they do not increase the line-height strut. Empty edged inlines reserve room.
An inline's own font metrics and vertical alignment determine its painted
content height and baseline; a larger child does not enlarge its background.

Slice joins the visual pieces into one hypothetical unbroken decoration strip,
paints that strip, and clips each accepted line fragment. Only the strip's outer
corners and end borders remain. Clone paints each fragment as its own box, including both continuation
edges. Its line fit follows the Chrome156 policy described below. Line boundaries and page boundaries do
not introduce additional block-axis inline edges. Every page opens and closes
one opacity group for the inline, containing its backgrounds, borders, text and
nested groups. Hidden synthetic edge clusters reserve spacing without drawing
or contributing characters to PDF extraction.

## Original observations

The first production engine run on D1168 had **13 assertion failures out of
14 new rows**; only the hidden-decoration control passed. Ordinary backgrounds,
borders and rounded badges emitted no fills, all three horizontal spacing
observations returned zero, and all inline opacity groups were absent. The
complete output is `data/d1169/before-engine.txt`.

The acceptance harness captured Chrome **156.0.8078.48** from the same offline
sources and bundled Liberation Sans Bold font before implementation. Three
additive documents cover dispatch badges and nested highlights, a three-page
routing letter with slice and clone spans, and grouped/nested inline opacity.
All 51 earlier primary reference records and nine manual references are
preserved. `test/acceptance/inlineboxinput/reference.json` retains original
computed values and browser rectangles; printed PDF rasters and words are in
the primary reference. Browser DOM rectangles taken before print use the
browser's viewport; printed-page geometry is separately measured from its PDF.

The stronger intermediate checks exposed two integration defects before final
validation: letter spacing widened four synthetic edge clusters (the first text
origin moved 640 rather than 384 LayoutUnits), and an inline stacking context
painted its background in both its parent line step and its own unit. The latter
also let the opacity bracket enclose sibling text. The paint line-owner now
stops at positioned/stacking inline units, while paragraph layout ownership
remains unchanged. The regression fixture surrounds the badge with ordinary
sibling text and requires one background and one text run within alpha128.

The initial 60px `AA AA AA` probe also disproved the assumption that both
cloned edges constrain the break: Chrome has two clone fragments, with a
64.890625px first fragment that extends past the 60px line. Liberation Sans
Bold has A advance1479 and space569 at 2048 units/em, independently read
from its cmap/hmtx tables (`font-arithmetic.json`). The browser measurement
includes combined pair adjustments of -227 font units for this string.
Thus two `AA` words measure
`(4*1479+569-227)*16/2048 = 48.890625px`; the first slice adds8px, while
its cloned decoration adds16px. Slice also has two
fragments, at 56.890625px and 31.109375px. The clone continuation starts with
8px of padding, and its final source end retains another 8px. Four words
require three clone fragments because the continuation start and actual source
end then cannot fit together. `chrome-geometry-initial.json` retains the
original observation; the final supplemental source tests both cases. None
of the pre-existing engine expectations is changed by this correction.

The ordinary strip clip initially cut off border-image outsets. A production
row reproduced a left clip at0 rather than-192 LayoutUnits for a3px outset.
Image borders now retain their existing outset-aware joined-strip painter;
ordinary backgrounds and borders use the new fragment clip. Separate rows
also caught unpadded raised backgrounds using the paragraph baseline. Inline
geometry now finds its own metric row, including a direct text child's metric
alias and a nested descendant's ancestor row. The6px alignment checks derive
-384 LayoutUnits and are cross-checked with Chrome's42px distance between
48px-spaced paragraph origins.

## Runtime design

All runtime policy lives in kin. Ordinary non-atomic inline elements contribute
hidden start/end padding and margin clusters to their paragraph. The existing
shape, bidi and line-width paths carry their advances. Rectangle construction
walks only inline ancestors of the paragraph's characters, and uses the same
visual glyph order as text. A fragment carries its resolved physical edges and
two inline decoration-strip coordinates. Projection only admits rectangles for
accepted lines and translates them through the paragraph's actual page window.

Clone edge debts extend the paragraph width index at potential line boundaries.
The selected Chrome156 line-breaking policy reserves continuation starts while
a cloned end decoration may extend past the line's available room. Actual
source-end padding remains measured before the break. Break3 §5.4 supplies
the independent-fragment decoration rule; the exact greedy admission policy
is an explicit browser-matching choice rather than an assertion derived from
that paragraph alone. After fitting, owned hidden continuation clusters materialize
both decoration edges, outer-to-inner at the start and inner-to-outer at the end.
Text, background geometry, atomic placement, links and decorations then consume
the same final advances. The ordinary width-index layout remains unchanged for
paragraphs without cloned inline edges.

The fragment schema grows from seventeen to nineteen cells: nine original
geometry cells, eight physical padding/border cells, and strip offset/size.
Unknown/ordinary strip size is negative. Clone uses local fragment geometry;
slice uses the joined strip and a rectangular intersection. Native hosts do
not gain logic.

## Verification

The final engine harness has26 new assertions. Against the frozen D1168 modules,
22 fail and four controls pass; the restored implementation passes all1975
engine assertions without changing historical expectations. Go, Rust and C#
each pass1184 unit laws, up from1176. Five compiled mutants independently remove
edge advances, clone-start fit debt, strip coordinates, the inline metric alias,
and the paint ownership boundary. Every mutant produces an assertion failure;
the mutation runner restores exact source bytes in finally and re-emits. Full
unit and engine gates pass again after restoration.

Eleven final alternating100-document CPU rounds, after warmup, measure Go
median1.197328→1.199671s (+0.20%) and Rust0.609006→0.607409s (-0.26%). Minimum
CPU times are1.182233→1.181072s and0.598710→0.601993s respectively. Every batch
has107 pages and2,210,652 PDF bytes. These overlapping measurements show no
detected smalldocs regression; no speedup is claimed. The earlier Go+6.5%
measurement and the subsequent17-pair control (Go-0.83%, Rust-1.69%) remain in
the evidence, together with the one interrupted setup that removed an accidental
overlap with frozen-baseline compilation. Interrupted setup contributes no sample.

Sequential gate records, mutation failures, unchanged-PDF hashes, browser
controls and all raw performance samples live in `data/d1169/`.

The new badge document's ink allowance is0.28 (observed0.267542); the routing
letter's MAE allowance is0.014 (observed maximum0.0133972). All other new-document
whole-page bounds use the existing defaults. These additive bounds do not alter
any earlier contract. Original failures remain in `acceptance-initial.json`,
including the letter's overflow-induced Chrome print scaling and the first
badge border crop. The final letter contains its cloned end overflow inside the
page; its original source remains a supplemental browser reference. Four
text-free RGB regions independently check the new graphics. The frozen driver
fails all three final new-document contracts, including the opacity region
whose whole-page average alone passes. Printed word origins are separately
bounded by0.21pt horizontally and0.48pt vertically, with exact words and pages.

The frozen-baseline identity sweep covers755 prior inputs:448 tracked HTML
sources,200 small documents,100 SVG variants and seven benchmark books. Every
frozen Go witness matches the inherited D1168 four-host hash map, with the two
D1168 palette documents additionally frozen in all four hosts. All3020 current
host comparisons agree. The735 unaffected PDFs remain byte-identical; no PDF
normalization is applied. Hashing the driver's raw integer byte stream is
injective and therefore also establishes PDF byte identity.

The20 intended prior-PDF changes are:

- `book/3`, `book/6`, `book/12`, `book/24`, `book/48`, `book/96`, `book/192`:
  `benchbook.py` authors a background on ordinary inline `code` elements.
- `test/acceptance/svginput/consumer-layout.html`: the absolutely positioned
  bordered `#generated` span owns its paint boundary instead of also painting
  through its surrounding line.
- `test/driver/render/doc.html`: positioned-inline paint ownership removes a
  redundant zero-area pink background fill from the absolute-span example.
- Vendored specification pages with authored inline padding/highlights or
  positioned/opacity self-link painting: `test/background/css-images-3.html`,
  `test/bookmark/css-gcpm-3.html`, `test/breaks/css-break-3.html`,
  `test/clip/css-masking-1.html`, `test/clip/filter-effects-1.html`,
  `test/counters/css-counter-styles-3.html`, `test/counters/css-lists-3.html`,
  `test/pagebox/css-page-3.html`, `test/running/css-gcpm-3.html`,
  `test/transform/css-transforms-1.html`, `test/transform/css-transforms-2.html`.

These are the entire changed set, rather than exclusions from the sweep. Each
input's source SHA and each before/after host hash remain in `pdf-identity.json`.
`fixture-content-differences.json` also retains the two regression fixtures'
decoded page-content differences: consumer fills40→36, driver-doc fills237→236.

All64 required/affected precommit commands pass sequentially with900-second
caps: `gates.json` records the final green commands and exact Kin/host fingerprint.
This includes `acceptance-check`, `bb acceptance --verify` at54/54 and the
four-host inline vector/word proof. All51 earlier result records, primary
browser records, contracts and thresholds are byte-for-byte equivalent as JSON;
all nine manual references are retained. All45 native host files are unchanged.
The fragment probe's sole schema hash changes because seven records each gain
two cells; its independent arithmetic record explains the new expected token.
The history retains an invalid argument-free `driverdocs` invocation separately;
the final matrix runs both cascade (561/561) and computed (191/191), with every
Go/Rust answer byte-identical.

Both standard benchmark entry points complete: `bb bench-doc 3 3` measures1197
elements/185,679 PDF bytes, best total221.8ms; `bench/path10x/smalldocs.sh 20`
runs both native API batches and all20 interleaved Chrome/Go/Rust jobs without
skips. Both batches have22 pages/441,281 bytes. Their coarse per-process CPU
timer is not used to claim a speed ratio; the repeated paired CPU measurement
above governs the regression assessment. Drift runs after the explicit-path
commit and before the authorized push. Task-owned temporaries are removed.
