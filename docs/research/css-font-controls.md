# CSS font controls in production (D1171)

The read-only CSS gap survey identified P3.9f: declarations parsed, but
`textpass` always selected default features. This slice connects HTML text to
CSS Fonts 3 sections 6–7 through kin, without adding host policy.

## Sources and independent expectations

* [CSS Fonts 3](https://www.w3.org/TR/css-fonts-3/), especially
  [position fallback](https://www.w3.org/TR/css-fonts-3/#font-variant-position-prop),
  [caps synthesis](https://www.w3.org/TR/css-fonts-3/#font-variant-caps-prop),
  [feature values](https://www.w3.org/TR/css-fonts-3/#font-feature-settings-prop)
  and [precedence](https://www.w3.org/TR/css-fonts-3/#feature-precedence).
* [OpenType recommendations](https://learn.microsoft.com/en-us/typography/opentype/spec/recom):
  resolved GPOS kern lookups take precedence over legacy kern; legacy kern
  precedes other GPOS adjustments.
* [OpenType kern](https://learn.microsoft.com/en-us/typography/opentype/spec/kern):
  Windows version-0 formats 0 and 2. Class left offsets include the array
  offset; a literal binary unit fixture protects this detail.

`fontfeature-cases.py` uses independent HarfBuzz glyph plans and reads units
per em from sfnt, then rounds each glyph's advance/offset into LayoutUnits.
At 16px, synthetic caps use 768 LU and positions 683 LU, with baseline
shifts +205/-341 LU. Combined caps/position scale composes before shaping.
These are explicit UA synthesis choices; source line metrics remain unchanged.
`invoicefont.py`, pinned fontTools 4.55.3, derives licensed fixtures with stable
names, hashes, recipes and notices (see test/fonts/README.md).

`test/acceptance/fontinput/reference.json` records raw Chrome 156 CDP range
rectangles and computed styles through the acceptance harness, including
inheritance, descriptors, reset shorthands and letter-spacing. Browser and HB
results are retained independently, including disagreements. Chrome does not
synthesize a whole mixed sub/sup run when native coverage is partial, whereas
Fonts 3 requires whole contiguous-run fallback. Chrome caps synthesis uses a
different scale, and shrinks some caseless digits in all-small-caps; nome
preserves their size. Chrome ignores the format-2 kern fixture; HarfBuzz and
the independently decoded table agree on its -128 font-unit adjustment.
The first class-table and tracking predictions and missing font-admission
failure are retained alongside corrected independent expectations.

## Runtime and compatibility

CSS Values 4 [integer calculations](https://www.w3.org/TR/css-values-4/#calc-type-checking)
and [range checking](https://www.w3.org/TR/css-values-4/#calc-range) also apply:
unitless math rounds to integers, while computed negative values clamp to zero;
literal negative integers and dimensional calculations are invalid. Three new
assertion failures covered math alternates/rounding and a combining accent
incorrectly separated from its synthesized base.

`featuretags` validates exact, case-sensitive four-printable-ASCII tags,
escaped strings, on/off/nonnegative integers and duplicate last-wins maps.
`fontfeatures` applies defaults, face descriptors, variants/kerning, tracking
suppression and finally low-level settings. The canonical map stores values,
including alternate indices; word-cache keys retain the full map. CSS Arabic
features retain joining-stage defaults while explicit values can override them.
Required LangSys features remain active independently of optional ligatures.

`cssshape` itemizes effective face/script/direction/size/style boundaries.
Actual GSUB feature availability controls native caps and fallback; unrelated
required features do not imply caps coverage. Native positional coverage is
checked against whole logical clusters; partial coverage triggers synthesis for
the whole contiguous run. Low-level overrides follow these fallback decisions.
Case expansion preserves source indices. Paragraph replay relocates optional
metadata, including across pages. Ordinary documents keep the previous shape
and display-list path; explicit feature documents retain logical source text.

Expanded characters need one ActualText span around all their glyphs. A sharp-s
probe originally copied as `straß e` despite correct glyph geometry; the new
engine row was assertion RED and the independent four-host PDF extractor
requires `straße`. Opcode 29 supports grouped clusters while retaining its old
single-glyph encoding, and all consumers use shared glyph accessors.

The production scope is HTML text. Named stylistic feature registries,
variable-font axes and Apple/AAT state-table kerning are separate work.

## Evidence

`data/d1171/` retains baseline failures, mutation and gate records, browser
observations, four-host PDF identities, independent printed-word checks and
raw CPU trials. The invoice uses lining/tabular figures for each monetary
column and proportional/oldstyle controls. Prior acceptance contracts and
Chrome references are preserved; only its new contract may carry a measured
font-raster allowance. Final counts, inventory changes and performance are
recorded in the D1171 decision row after the exact-tree checks finish.

Reproduction commands (sequential, each with `kin/scripts/cap 900`):

```
python3 kin/scripts/fontfeature-cases.py test/fonts /tmp/font-cases.json
kin/scripts/fontfeatures-chrome --output /tmp/font-observations.json
bb engine 'CSS font features' -v
bb fontfeatures-proof --drivers DRIVER_DIRECTORY --output /tmp/font-proof.json
python3 kin/scripts/fontfeatures-mutations.py
```

The isolated generated property-shape hash changes because `font-variant` was
previously mislabeled as a longhand in the MDN initial-value metadata. The
pinned Webref grammar and Fonts 3 identify its seven longhands (including
position). `schema-proof.json` folds both generated tables independently:
-1563775001 becomes -690477942; all other rows and historical engine
expectations remain unchanged.

The first cached-driver build hit a shared Roslyn compiler filesystem denial
for its repo cache output. A named temporary four-host build already passed.
The cached build succeeds with `UseSharedCompilation=false`; subsequent runs
use this environment setting without terminating shared processes or changing
runtime sources. The failed build is retained as an environment observation.

## Measured production checks

The new invoice passes default acceptance raster limits: MAE 0.00097,
ink difference 0.0284, exact 81 words and one page. No new raster allowance
is required. The frozen D1170 driver fails the same unchanged contract
(ink difference 0.2185, above 0.15). Every earlier primary reference,
contract and result record remains byte-for-byte equal as JSON data.
The independent proof measures maximum Chrome word-origin differences
0.029648pt horizontally and 0.292968pt vertically. Right edges of every
hours/rate/amount column are exactly equal, including the total.
All four hosts emit identical qpdf-valid vector invoice and source-copy PDFs.

Four compiled assertion-RED mutations disable tabular figures, collapse
alternate indices, omit whole-run position fallback and split an expanded
logical cluster. Sources restore byte-exactly in finally, re-emit, and then
all 1,220 laws pass in Go/Rust/C# and all 2,134 engine assertions pass.
The 114 added engine rows combine 92 independent shaping cases with 22
production integration assertions; historical engine expectations hold.

Twenty-one alternating 100-document CPU pairs retain identical 107-page,
2,210,652-byte outputs. Go median 1.217654→1.244884s (+2.24%); Rust
0.641870→0.641505s (-0.06%). Bootstrap paired-median 95% intervals are
[-0.008195,+0.029638]s and [-0.006400,+0.009062]s respectively. Neither
indicates a detected regression; no speedup is claimed. Raw samples,
minimums and the seeded interval calculation are retained.

## Final inventory and source cleanup

All 762 prior inputs (455 tracked HTML documents, 200 small documents,
100 SVG variants and seven books) agree across four hosts: 3,048 comparisons,
755 byte-identical inputs and no host differences. The complete intended
change set is `book/12`, `book/192`, `book/24`, `book/3`, `book/48`, `book/6`
and `book/96`: these author small caps, whose glyph widths/reflow and logical
text spans now take effect. No other prior PDF changes. The final 114-row
harness against frozen D1170 compiles and reports 30 controls passing and
84 assertion failures; its original output is retained.

The final whitespace check found one extra EOF newline in `para.kin`.
Removing it changes the raw source hash but leaves all 1,588 emitted files
unchanged. `source-cleanup-equivalence.json` links the original inventory/CPU
source hash to the final source and verifies exact rebuilt Go/Rust executables,
C# assembly and all Java classes. All sixty required/affected commands are
rerun against that final source; the byte-identical artifacts preserve the
inventory and performance evidence without rewriting their raw observations.
