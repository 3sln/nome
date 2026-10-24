# HTML overflow clipping and single-line ellipsis (D1172)

The read-only CSS gap survey traced `overflow` to layout and SVG image
occurrences, but found no general HTML descendant clip or ellipsis consumer.
The initial engine harness has eight controls passing and 21 assertion
failures. The subsequent fragment probe records two additional clipping
failures and an incorrect new prediction for a composed accented glyph:
Liberation Sans shapes A + acute as one glyph, so its correct visible count
is three, including the ellipsis. No historical expectation is changed.

## Specification and independent browser observations

[CSS 2.1 11.1.1](https://www.w3.org/TR/CSS21/visufx.html#overflow) defines
the padding edge and the containing-block exemption. An absolutely
positioned box and its descendants bypass overflow ancestors between that
box and its containing block. Fixed-position content uses the viewport.
Relative positioning retains the normal clipping chain. An element's own
background and border remain outside its own descendant clip.

[CSS Overflow 3 3.1](https://www.w3.org/TR/css-overflow-3/#overflow-properties)
defines the physical-axis coercions. `visible` and `clip` remain independent
when paired; either becomes `auto`/`hidden` beside a scrolling value.
[3.1.2](https://www.w3.org/TR/css-overflow-3/#corner-clipping) rounds both-axis
clips at the padding edge; one-axis clip/visible remains square.
Nome chooses clipped, non-scrollable print output for scroll/auto, as
requested; the standard permits additional print overflow behavior.

[CSS Break 3 5.4](https://www.w3.org/TR/css-break-3/#break-decoration)
distinguishes slice and clone. Each sliced fragment clips to its own
padding edges with no border at a removed break edge. A rounded slice
also intersects the unbroken outline, preserving a curve that extends
across a break. Clone uses the fragment's complete decoration. Geometry
is physical, including vertical block progression, and resolved fragment
edge snapshots supply the insets. A missing ancestor on a descendant's
page clips that paint to an empty area rather than leaking it.

[CSS Overflow 3 5.1](https://www.w3.org/TR/css-overflow-3/#text-overflow)
specifies paint-only ellipsis, visual end selection, grapheme boundaries,
atomic inline hiding, first-character retention, and the block's marker
style/baseline. At 16px in the bundled Liberation Sans Bold, A advances
740 LU and U+2026 advances 1024 LU. In a 40px (2560 LU) line, two As
plus the marker need 2504 LU; three need 3244 LU. Thus `AAAA` draws
`AA…`, without changing the line count or layout width. The 5px probe
retains its first character and clips the marker itself. RTL reserves the
left edge; combining and shaping clusters are kept whole.

`kin/scripts/overflow-chrome` uses the acceptance harness's isolated server,
offline CDP navigation, pinned font and print settings. It retains raw
computed CSS, box geometry, printed probe text, browser provenance and
source hashes in `test/acceptance/overflowinput/reference.json`. The 114×34px
border box and mixed-axis behavior are measured independently. Chrome 156
returns `clip/auto` for that mixed pair in print-mode computed style, while
the published computed-value rule requires hidden/auto; this discrepancy
is retained. Its printed ellipsis probe is `AA…`; clip retains `AAAA` in
PDF extraction. The original failing observer assertion is archived.

## Implementation boundaries

All behavior is kin. `overflowpaint` writes optional paint ancestry and a
per-box placement index after the dense image table. Ordinary inline boxes
do not establish overflow clips. Root/body propagation uses the physical
page viewport instead of clipping to a short body's border box. Paint
steps intersect all applicable clips independently, retaining stacking order
and containing-block exemptions even inside opacity groups. Replaced
content and descendant background/border phases take the same path.

`ellipsis` temporarily hides whole visual grapheme/shaping groups while
retaining advances, then restores every shaping flag. The text pass records
optional content-edge clips and a marker using the block's font, color,
size and baseline. Elided atomic inlines mark their whole painted subtree;
layout and link hit areas remain intact. Optional run offsets and atomic
paint rows participate in paragraph caching/replay. Native text commands
carry the marker's Unicode, and all hosts only consume resolved data.

The ellipsis production scope is one horizontal line, including a long
unbreakable word and mixed inline owners. Existing vertical glyph layout
is not expanded by this change. Multi-line `line-clamp` and legacy
`-webkit-line-clamp` need line selection, height/fragmentation and legacy
box-layout semantics; neither is cheaply implied by clipping. They remain
unimplemented. `overflow-clip-margin` also remains unimplemented: its
visual-box origin, resolved length and expanded rounded outline require
an additional used-value path. These declarations are recorded
rather than partially implemented.

## Reproduction and evidence

Run each command separately in the foreground with `kin/scripts/cap 900`:

```
bb engine 'HTML overflow' -v
bb unit
kin/scripts/overflow-chrome --output /tmp/overflow-observations.json
python3 kin/scripts/overflow-mutations.py
bb acceptance-check
bb acceptance --verify
```

The additive dispatch report uses cropped card bars, rounded clipping,
positioned descendants and three single-line route labels. Its Chrome
reference is added without rewriting any prior document reference or
contract. Browser provenance is stored per new document because the
historical corpus retains its original pin. `data/d1172/` records original
failures, exact-tree gates, compiled assertion-RED mutants, four-host
PDF hashes and interleaved CPU samples. The decision row records the final
counts, intended PDF change list and measured performance.

The first RGB probe prediction landed on an antialiased curved border and
above the child's top edge. Its raw observations remain in
`chrome-initial.json`; the final interior samples avoid both boundaries.
Native PDF color serialization differs by one channel unit for pure red;
RGB samples allow exactly one unit, with the LU/color-word engine checks
remaining exact. The initial new-document crop touched an otherwise empty
antialiased border edge: MAE below 0.00064 but normalized ink difference 1.
Moving that new-only crop four pixels into the white overflow area avoids
an empty-denominator edge artifact. Original primary rasters, words and
all 56 earlier references remain unchanged; the initial region/reference
and failure scores are retained. No acceptance threshold is loosened.
The standalone rounded slice/clone fixtures also print as two pages in
Chrome, with matching interior and excluded-overflow samples on both pages.

## Final measured results

The final frozen D1171 harness passes 12/46 controls and fails 34 assertions.
The restored current tree passes all 2,180 engine assertions, with no historical
expectation changes, and all 1,229 laws in Go/Rust/C#. Five compiled mutants
are assertion RED: missing clips, containing-block bypass, ellipsis reservation,
RTL marker placement and stale cached marker offsets. Fifty-five required/
affected gate commands are green, including acceptance-check and verify 57/57.
The isolated `check` harness needed the new modules and their usedtext/casemap/
casetable/valuelist closure in all four explicit module lists.

The new report uses the default acceptance limits: one page, 28 exact words,
MAE 0.00324023 and ink difference 0.0563569. Its frozen driver fails the same
unchanged contract on text (0.1379) and the excluded-overflow RGB regions.
No previous contract, threshold or primary reference record changes.
Four-host proofs include rounded corner intrusion (the child has negative
margins), independent axes, positioned containment/bypass, and both pages of
rounded slice and clone fixtures. PDFs stay vector and pass qpdf validation.

All 765 baseline inputs agree across Go/Rust/Java/C#: 458 prior tracked HTML
files, 200 small documents, 100 SVG invoice title variants and seven books.
There are 3,060 before/after comparisons, 761 byte-identical inputs and zero
host differences. The entire intended prior PDF change list is:

- `test/background/css-images-3.html`
- `test/flex/css-flexbox-1.html`
- `test/driver/render/doc.html`
- `test/gradient/css-images-4.html`

Each authors overflow clipping. The additional native display-list proof finds
identical page counts and identical paint commands after removing clip push/
pop commands. Clip counts are respectively 0→15, 0→111, 2→6 and 0→9.
Thus these four raw PDF changes contain only the intended clipping additions.

Twenty-one alternating 100-document CPU pairs retain exactly 107 pages and
2,210,652 bytes per batch. Go median CPU is 1.302816→1.290961s (-0.91%);
Rust is 0.640680→0.640998s (+0.05%). Paired-median bootstrap 95% intervals
are [-0.013320,+0.007390]s and [-0.005357,+0.003062]s. Both include zero;
no smalldocs regression or speedup is detected. Minimums and all raw samples
are retained, together with both standard benchmark entrypoint outputs.
The initial benchmark adapter missed stderr summaries and accepted no samples;
the final adapter captures both streams.
