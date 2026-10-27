# CSS last-line alignment and justification (D1178)

The previous production paragraph policy consumed `text-align` alone, even
though the validator accepted both requested longhands. The frozen D1177
engine run, exact harness/input hashes and assertion failures are retained in
[data/d1178](data/d1178). Existing engine expectations stay unchanged.

The normative source is [CSS Text3 sections 6.3–6.4](https://www.w3.org/TR/2026/CRD-css-text-3-20260814/#text-align-last-property).
A terminal line and a line immediately before a preserved LF/forced `br` use
`text-align-last`. Auto retains ordinary alignment, except justified paragraphs
use start on those lines. Logical start/end and physical left/right remain
independent of paragraph direction. Match-parent resolves the declaring
parent's direction, including inherited values; it does not reinterpret a
parent's start against the child's direction.

`text-justify:none` supplies no opportunities; inter-word stretches separators;
inter-character stretches between shaped typographic units. Distribute is a
required legacy alias, added to the grammar generator because the formal
syntax omits this prose requirement. Auto retains word preference and uses
character opportunities when a line has no separators. Integer slack is
divided by the opportunity count, with the remainder assigned to the first
visual opportunities. Thus the last positioned glyph plus its advance reaches
the available edge exactly, including fractional CSS widths. Decorations,
link pieces and glyphs consume the same pen walk. A line with no opportunities
uses its last-line policy, with justify falling back to center (6.4.3).

Character opportunities intersect grapheme boundaries with shaped cluster
boundaries. Combining marks, required/explicit ligatures and cursive joins
remain intact. Optional Latin ligatures are disabled for explicit character
justification; low-level font-feature-settings are reapplied afterwards.
Joining scripts retain their shaping features. Font controls distinguish
optional `fi`, explicitly requested `fi`, and required `qu` substitutions.

Inline overrides follow 6.4.1: units use their parent's method and boundaries
between units use their nearest common ancestor. Only paragraphs with distinct
inline methods compile post-shape layout flags. Those flags occupy upper bits
beside the hidden bit, preserving the visibility API, feature mask, font ID,
advances, attachment metadata and break-safety field. The unit law verifies
visibility updates preserve flags and flags cannot change break safety.

The original three-argument `ut-text-align` remains available to MathML.
Production paragraphs use a separate packed policy. Two optional computed
slots retain the dense 125-cell table; hosts contain no new policy.

`alignment-chrome` uses the acceptance harness's isolated loopback server,
pinned fonts, CDP print mode and font readiness. It records computed values,
every source character's range, independent left-aligned clone ranges, and
actual printed ink. Selection ranges alone are insufficient: Chrome reports
full-width ligature selection while its PDF prints the ligature at start.

Chrome156.0.8078.48 rejects match-parent on text-align-last and does not expose
text-align-all. Its unexpandable justify fallback stays at start, unlike 6.4.3.
Its cross-inline boundary opportunities follow the preceding text run rather
than the nearest common ancestor: all original positions and separate
`chrome_gaps` remain recorded beside normative engine gaps. Adjacent none spans
receive no Chrome expansion even under an inter-character ancestor. Required
and explicitly requested ligatures stay intact in both implementations;
Chrome also retains the optional Latin ligature. Native printed ink confirms
the start alignment independently of its expanded selection rectangles.
These discrepancies do not alter the normative assertions or reference limits.

The additive primary `type-alignment-register` uses only interoperable cases:
center/end final lines, character distribution and a wrapped none paragraph.
Four fixed 288-dpi regions separately sample the behaviours. Its reference is
an original Chrome print, using existing limits. The old 62 contracts and
Chrome records (including the original 61) and the complete manual reference
must remain unchanged. `alignment-proof` checks native, qpdf-valid PDFs across
all four hosts and a failing frozen control.

The final suite contains 48 assertions over 44 authored cases. Frozen D1177
passes 14 controls and fails 34; final engine passes 2,483 assertions. Seven new
unit laws give 1,274 per Go/Rust/C#. The initial unit pass caught a stale keyword
count; the full Rust build caught a reserved `self` local and nested arena
borrows, corrected by naming the owner method and hoisting line opportunity
counts once per walk. All five final-source compiling mutants turn assertions
RED and restore exact source hashes. The final overflow audit agrees with
Chrome: overflowing explicit last-line center/end/justify use start. Existing
legacy main-only physical overflow alignment remains outside this change.

The first 16px acceptance typography failed the tight text-only regions.
Its result, source and reference remain in `initial-acceptance.json.gz` and
companion files. The 20px trial passes the whole-page limits and three regions;
the sparse single-letter crop is sensitive to a one-pixel raster phase.
`alignment-font-audit.py` records both PDF word boxes and actual ink for 105
font sizes; the bbox-only precursor and original failures are retained. Word
boxes alone are not a reliable ink oracle. `alignment-document-font-audit.py`
checks candidate sizes in the actual authored layout, using distinct query
URLs to prevent mutable-source HTTP caching; the original cache-contaminated
trial is separately retained as diagnostic history, not a valid oracle.

Final type is 20px and value fields have a very pale blue backdrop. This gives
the sparse crop sufficient stable ink to tolerate the existing raster phase,
while the frozen runtime must still fail every individual region. All default
limits and all prior contracts remain unchanged. Engine probes retain their
original 16px type and exact glyph-position assertions. No runtime font metrics
were changed to accommodate the document. Final primary words remain 38.


All 65 required/affected foreground capped commands pass, including
acceptance-check and `bb acceptance --verify`: 63/63. The 62 earlier result
rows, contracts, limits, Chrome records and fingerprint entries compare exactly
with D1177 (`preservation.json`). The complete manual reference is unchanged.
The new primary has one page and 38 exact Chrome words, whole-page MAE
0.00308977 / ink 0.0568, and all four regions pass their original limits.

Eight new PDFs (primary and supplemental sheet in Go/Rust/Java/C#) are
byte-identical within each input and qpdf-valid, with native text and no images.
The frozen primary fails text/raster and every region individually: whole-page
MAE 0.01335662 / ink 0.24581138; region ink differences 1.15993, 0.89328,
0.55105, 0.85517. `fontfeatures-proof` also passes unchanged tabular columns,
logical source copying and browser word-origin limits in four hosts.

Twenty-one alternating 100-document CPU pairs produce identical 107-page,
2,210,652-byte batches. Go minimum 1.276296→1.249063s and median
1.504495→1.519910s; Rust minimum 0.625161→0.624111s and median
0.658555→0.663300s. Paired-median 95% intervals are [-0.023388,0.004521]s
and [-0.005300,0.005246]s, both including zero. The loaded-machine results do
not distinguish a regression or support a speedup claim.

All prior HTML/corpus, 200 small-document, seven book-size and 100 SVG
variant inputs (790 total) are byte-identical against
the frozen D1177 driver across four hosts: 3,160 comparisons, no host differences.
Entire intended prior PDF change set: empty. The four inventory receipts reuse
only authenticated D1177 before hashes and render every after PDF. Both
`bb bench-doc 3 3` and `bench/path10x/smalldocs.sh 10` complete without skips.
All final receipt source hashes match the restored implementation. Disk remained
above the 10GB floor. Postcommit drift and push complete the decision.
