# HTML text shadows (D1175)

The clean baseline is D1174 (`67bd369d`). The first 25 production assertions
pass eight controls and fail 17 painting cases before implementation. Expanded
rows add clipping and preservation of native text; the original failures remain
in `data/d1175/`. No historical engine answer or earlier acceptance contract is
changed.

## Values, geometry and paint ownership

[CSS Text Decoration 3 §4–5.1](https://www.w3.org/TR/css-text-decor-3/#text-shadow-property)
defines inherited lists with two offsets, optional nonnegative blur and current
color defaults. The first listed shadow is on top; shadows precede the ordinary
decorations and foreground and do not change line layout. Source glyph/decorations
are flattened for blur; sharp copies retain their native draw ordering.

The sparse used-text extension adds slot 149 without growing the dense table.
Seven-cell optional records share the radius arena footer with box shadows:
`[box,2,dx,dy,blur,0,ARGB]`. Grouped math and colors reuse the same decoder;
text mode rejects inset and spread atomically. Length context belongs to the
declaring writer: an inherited `1em` from a 20px parent remains 20px when a child
uses 10px glyphs. Twenty-one original computed-style observations independently
cross-check CSS pixels × 64 against the new engine answers in Chrome156.

The painter captures the existing glyph/decorations output using a local copy
of its text row, then copies complete native glyph records and paths at the
authored offset. Font, glyph IDs, size synthesis, fallback faces and original
logical clusters remain intact. A binary upper-bound lookup finds each box's
contiguous records, avoiding repeated whole-document scans when many text
boxes carry shadows. Box-shadow output remains unchanged.

A transparent paragraph previously discarded paint rows before shadows could
use its glyphs. Only documents with the optional text-shadow field retain that
geometry; ordinary foreground painting still skips its transparent row. The
active painter emits the foreground as nonpainting native text instead.

## Bounded blur and native text

Sharp glyph copies remain text. Blurred glyph masks reuse D1174's deterministic
three-box approximation, sigma equal to half the CSS blur radius, quarter-pixel
pitch increasing to bound both axes at 1024. TrueType/CFF outlines are decoded
and flattened by existing Kin modules. Font-unit-scale edges use I64 arithmetic
for their one conversion into raster subpixels. The actual displaced ink, not
the advance box, supplies four-sigma-plus-pixel support. Glyph row work is
restricted to conservative edge bounds. Decoration fills use the existing
box-shadow raster path unchanged.

Two ellipsis rows exposed integer wrap in the large native clip plane when
converted to quarter-pixel raster coordinates. Source clips now clamp to a
finite ±268,435,455-subpixel plane; every raster sample is inside
`[0,1024)*256`. Native clip commands retain their original values. Both original
blank-mask failures and the nonwrapping/monotonicity law are recorded.

Chrome prints nonpainting native text alongside filtered appearance and keeps
transparent foreground text. Native shadow copies can appear in plain text
extraction, with overlap-dependent duplicate suppression. The original 28px
memo yielded 43 words; the final 24px template yields 41, exactly matched by
Nome. The three-paragraph native fixture yields six `AB` words, including the
transparent foreground and its visible copy. The initial assumption of five
was rejected by Chrome and is retained as an original failed observation.

Display-list text-state scopes 25/26 select PDF rendering mode 3 for retained
nonpainting glyphs. Blurred shadow copies and the filtered appearance are
artifacts. Main glyphs, including transparent originals, keep their structure
ownership. No source is converted into outlined foreground text or a page image;
all decoding, painting, filtering and PDF state remains in Kin. Hosts are unchanged.

## Independent browser and PDF evidence

The real dispatch memo uses sharp, multiple and blurred shadows. The first
28px/36px authoring preset failed tight image regions; all four foreground bounds
were identical to frozen D1174, proving its baseline difference predates the
feature. The original HTML, Chrome reference, contract and result are retained.
Only this new uncommitted memo moved to the existing 24px/32px template preset.
Its required-text assertions use unchanged unshadowed prose because raw native
shadow copies duplicate some heading words in both renderers. No threshold or
old contract is relaxed.

The final memo passes default limits with one page, 41 exact Chrome words,
MAE 0.00474 and ink difference 0.1487; all four 288-dpi RGB regions pass.
The frozen driver fails text, whole-page ink and every region. A native-only
TrueType/CFF sheet has no images, six exact browser words and passing default
raster scores. Eleven visual probes include transparent/currentcolor, reverse
stacking, underline, RTL, CFF and two ellipsis contexts.

The fixed, authored blur crops have maximum RGB channel differences **21/255**
for both TrueType and CFF, below the preselected **0.20** bound; means are
0.005439 and 0.005450. No translation, registration or crop fitting occurs.
Both ellipsis crops have positive shadow ink: Chrome 17,008 versus Nome 16,621
summed red-channel units. The shared ideal-Gaussian bounds and print-resolution
ceiling remain those of [D1174](css-shadows.md), not a universal pixel-parity
claim at arbitrary font scales.

The CFF supplemental asset is an exact copy of the existing converted
`SubsetLatinCFF.otf`; its recipe and licence provenance are linked beside it.
All earlier references remain original; no manual-reference normalization is
introduced for text copies. Detailed source hashes, original errors and final
validation measurements are retained in `data/d1175/`.

## Profiles and controls

All four hosts produce identical, qpdf-valid PDF/A-2b native sheets and
PDF/A-2a plus PDF/UA native/memo documents. Complete tagged validation passes;
main-content MCID counts match controls with shadows removed (three native
paragraphs), while shadow copies remain artifacts. PDF/A-1 rejects the blurred
memo by its named transparency rule. The sharp native sheet encounters the
existing CIDSet-inventory barrier in both frozen D1174 and current engines,
confirmed in all four hosts; no unrelated profile requirement is bypassed.
The original profile attempt also caught a missing supplemental title; that
new fixture now supplies its title and language, and its browser reference was
re-recorded without changing any earlier acceptance reference.

## Performance

Twenty-one alternating 100-document CPU pairs preserve 107-page,
2,210,652-byte batches. Go CPU minima/medians are
1.101755/1.169620s before and 1.083011/1.146083s after; Rust
0.558589/0.597019s before and 0.561314/0.581996s after. Paired-median
95% bootstrap intervals (20,000 resamples, seed 1175) are
[-0.030178,0.009663]s Go and [-0.005756,0.009029]s Rust, both including
zero: no detected regression or speedup claim. All 100 small-document PDFs
match frozen D1174 byte-for-byte in all four current hosts.

## Exact-tree gates

Six compiling production mutations fail assertions: horizontal offset,
TrueType silhouette scale, retained native blur packets, finite clip Y plane,
transparent original and declaring-writer font context. Each restores exact
source bytes in `finally`; the final regeneration finishes before the accepted
full engine and unit runs. Engine 2276→2306 and unit 1245→1254 laws per Go,
Rust and C#. All 61 required/affected foreground capped commands pass,
including acceptance-check and verify **60/60**. Every earlier 59 acceptance
contract, Chrome reference and measured result row and the complete manual
reference remain unchanged. No host source or historical engine expectation
changes.

All 779 prior inputs are byte-identical in all four current hosts: 3,116
comparisons, zero host differences and an explicitly empty intended prior-PDF
change set. Source-pinned D1174 receipts supply baseline hashes; all current
hosts render every input afresh. The inventory includes tracked HTML, 200
small documents, seven books through 192 chapters and 100 SVG invoice variants.

Both standard benchmark entrypoints complete (`bb bench-doc 3 3` and
`bench/path10x/smalldocs.sh 10`), with their raw measurements retained.
