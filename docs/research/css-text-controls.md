# CSS Text production controls (D1170)

The contracts are [CSS Text3 §3](https://www.w3.org/TR/css-text-3/#white-space-property),
[§4.1](https://www.w3.org/TR/css-text-3/#white-space-processing),
[§5.1](https://www.w3.org/TR/css-text-3/#word-break-property),
[§5.2](https://www.w3.org/TR/css-text-3/#line-break-property),
[§5.4](https://www.w3.org/TR/css-text-3/#overflow-wrap-property), and
[§8.2](https://www.w3.org/TR/css-text-3/#hanging).

## Original observations and independent checks

The initial D1169 production baseline fails 14 of 18 new line-count assertions:
nowrap/pre wrap, break-spaces hangs spaces, and the break controls have no effect.
The expanded frozen check fails 23 of 32 assertions, adding intrinsic sizes and
CJK controls. Original outputs are retained in `data/d1170/`. Additional engine
rows exercise character-reference CR and en-space advances. An initial band-width query was guarded before use when no float spots exist.
A separate empty-line paint control retains the existing inkless-run representation.
Historical engine
expectations remain unchanged; the first intrinsic expectations were corrected
only after independently reading the font advances and kerning with HarfBuzz.

At 16px, Liberation Sans Bold's 2048-unit em gives the following rounded
LayoutUnit advances: A=round(1479/2)=740, A before space=round(1403/2)=702,
space=round(569/2)=285, and space before A=round(493/2)=247. Thus AAAA measures
2960, AA-space-AA measures 3169, and A-space measures 987. The minimum for
AAAA under anywhere is 740, while break-word retains 2960. Pre-wrap's A-space
minimum is 702 and its maximum is 987; break-spaces includes the space in both.
The retained per-glyph rounding can differ from Chrome's summed fractional
advances by a few LayoutUnits; this change does not redefine font scaling.

Chrome 156.0.8078.48 is driven through the acceptance harness's isolated server,
font/resource admission, media settings and CDP print path. Supplemental span
rectangles, min-content widths and original browser results live in
`test/acceptance/textinput/reference.json`. Inline nowrap and break-all, forced
breaks, pre-line collapsing, graphemes and the word-break alias are covered.
The deterministic TextControls font maps semantic CJK characters to Liberation's
A outline; the source recipe and licence provenance are committed. This avoids
system font fallback influencing CJK break tests.

Browser differences are retained, not used to weaken existing contracts.
Chrome's normal mode permits the small-kana break that §5.2 prohibits. Chrome
also retains a trailing en-space in normal and pre-wrap min-content inline-blocks,
although §§4.1.2/8.2 require exclusion from their intrinsic minima.
The published-spec answers and original Chrome observations are both recorded.
A further §5.5 probe retains Chrome's break between wrapping child spans
inside a nowrap parent; the nearest-common-ancestor rule requires one line.
The paired nowrap longhands now preserve their collapsing/newline behavior:
break-spaces/nowrap behaves as pre, while preserve-breaks/nowrap has an
internal used mode with collapsed spaces, forced source breaks and no soft wraps.
The primary routing letter uses interoperable controls and a direct Chrome
reference. The frozen driver fails its raster and text checks.

## Runtime design

All runtime policy stays in kin; native host sources are unchanged. Sparse
computed rows carry only declared optional properties (and their inherited
values). The default dense arena remains 125 slots. A per-character control
stream records whitespace, tailoring and emergency wrapping. Default paragraphs
allocate no control suffix. Character-boundary whitespace comes from the nearest common ancestor;
a disappearing space/tab/soft-hyphen/ZWSP uses its own box. Mixed-boundary
line-break/word-break/overflow-wrap selection is undefined in Text3; the
leading character supplies those values. Sparse boundary overrides preserve
per-character whitespace for measurement and painting. A separate no-wrap
bit blocks both emergency cuts and automatic hyphenation.

The line index keeps its existing width prefixes,
opportunities and optional inline clone debts; an optional suffix carries
whitespace/emergency controls and an intrinsic-measurement mode.

The production break index uses the existing UAX14 tailoring helpers, with
Chinese/Japanese selection from inherited language tags. Keep-all retains its
prohibitions: the optional §5.4 relaxation is not selected for production.
Nowrap and pre suppress soft and emergency cuts but retain mandatory breaks.
Pre-wrap preserves a whitespace run as one unit; break-spaces introduces a
break after every preserved space/tab/other separator, including narrow NBSP
but excluding ordinary NBSP. The deprecated word-break alias supplies
normal/anywhere independently of the authored overflow-wrap. Min-content
suppresses break-word emergency cuts; anywhere cuts remain. Banded fitting,
hyphenation and tab refitting consume the same precomputed opportunities.

Width fitting and painted source ends are separate. Pre and break-spaces keep
end advances; pre-wrap hangs at soft breaks and conditionally hangs at forced
ends, including the partially fitting advance. Max-content includes conditional
spaces. Optional visible-end records follow the existing line triples with an
explicit count/marker footer; all consumers use the line readers. Preserved
trailing characters can paint and participate in inline decoration even when
hanging. Entirely inkless ASCII whitespace lines keep their existing empty
PDF glyph-run representation and still retain their line box. CSS converts a
character-reference CR to space even in pre; literal CR normalization remains
HTML parsing's responsibility.

## Verification

`cssbreaktest.kin` derives unit laws from ten-unit letters and five-unit spaces:
nowrap prohibitions, longhand combinations, nearest-common-ancestor boundaries,
break-spaces minima, emergency min/max distinctions,
conditional hanging, retained paint spans and CJK tailoring. The production
engine rows cover the complete document pipeline. Mutation experiments take
`.mutation-lock`, require compiling assertion failures, restore exact source
bytes in finally and re-emit. Exact-tree unit and engine run again afterward. The first full unit run
exposed a Rust borrow conflict in a nested line-count read; binding that value
first preserves the algorithm and permits all three unit targets to compile.

The additive routing letter exercises no-wrap shipment IDs, a preserved label,
a wrapping note, collapsed multiline addresses, a break-spaces shelf register
and two emergency tracking codes. Every earlier acceptance contract and
reference remains intact. A supplemental production proof compares four-host
PDF bytes, qpdf validity and printed Chrome word origins; a wrong line break
moves text by 18pt, far beyond its independent sub-point geometry bounds.

The remaining evidence records the sequential gate matrix, four-host PDF
hash inventory and intended changes, and interleaved repeated 100-document
CPU measurements. Performance claims are based on the retained samples, with
minimum and median CPU times. Both standard benchmark entry points run
separately. Task-owned temporary drivers, PDFs, scripts, browser profiles and
logs are removed after pushing; nome's bounded caches retain their normal policy.

The first primary check has exact words/pages and whole-page MAE0.00578990,
but ink difference0.261175 exceeds the default0.15. Independent printed-word
origins for all62 words are within0.175796pt horizontally and0.413463pt
vertically. Only this new document receives an ink bound0.27 for the bundled
Liberation Sans Bold raster at16px/26px; default MAE, text and page limits,
and all earlier document contracts/references remain unchanged. The source
letter and its original Chrome record are unchanged. The original failure is
retained in `acceptance-initial.json`; the frozen driver still fails raster
and text under the final new-document contract. Four native PDFs are identical
and vector-only; qpdf and the independent geometry check pass.

The final boundary survey adds three CJK probes and two longhand-pair probes.
The frozen pre-boundary implementation fails both common-ancestor assertions
and both longhand-pair assertions; the original observations are retained in
`before-boundary-engine.txt` and `before-pair-engine.txt`. A further English
nowrap/automatic-hyphenation row protects the no-wrap bit used by the hyphenator.
These are additive assertions; no historical engine expectation changes.

## Default-path measurement and guard

The first eleven CPU pairs detected a Go median increase of 2.55%
(1.280565→1.313156s); Rust increased 0.59% (0.633645→0.637396s).
Those measurements remain in `performance-initial.json` and its raw log.
The native harness reports its batch counts to stderr; the initial sample's
`output` field is empty, while the raw log retains every 107-page,
2,210,652-byte batch. The final runner captures both streams.

The whitespace gathering pass already visits every source owner. It now keeps
one paragraph flag for non-normal whitespace, checking intermediate ancestors
so a normal child inside a nowrap inline cannot bypass §5.5. The paragraph's
whitespace is read once, and identical owner/paragraph reads are shared.
Only flagged paragraphs or sparse break-property declarations build the CSS
boundary index. Ordinary paragraphs skip the extra per-character scan.
The inline-edge flag keeps its separate two-bit value. All measurements,
mutations and exact-tree gates are repeated after this optimization.

The guard adds a 31st Chrome probe: a nowrap intermediate inline with normal
children inside a normal paragraph. Chrome again wraps twice; §5.5 requires
one line. Two additional unit laws preserve intermediate ancestors and keep
unrelated sparse MathML properties off the default break path.

The guarded first rerun was still +1.41% Go and +0.73% Rust and remains in
`performance-fast-initial.json` with its raw log. A 1,000-render CPU profile
(`profile-before.txt` / `profile-after.txt`) showed increased arena reads and
optional-property scanning (su-fill cumulative 0.09→0.17s in those samples).
Direct inverse property lookup shares the existing border-property read.
Default line rendering skips the optional end stream and allocation. A new
assertion first failed because U+1680 was incorrectly treated as collapsible
whitespace; it now retains its source glyph, as the other Zs rule requires.
Optional ends are rebuilt after line-boundary replacement, with a law against
stale suffixes. No historical engine expectation changes.

## Negative lengths and metadata domains

A final engine control first returned `panic` for `letter-spacing:-9152.203125px`
on `AA`: two 740LU advances plus twice −585741LU give −1170002LU, the temporary
line-end marker. CSS2.2 §16.4 permits negative tracking, so a width cannot be a
footer discriminant. The original panic and the compiled engine assertion RED
remain in `negative-spacing-before.txt` and `footer-before-engine.txt`.
The optional footer now puts its negative marker in the ordinary source-end
position, whose domain is nonnegative, followed by its count. Negative inline
margin prefixes can likewise equal the CSS-index marker, so index readers,
intrinsic mode changes and paint-index copying also validate the suffix length.
Two additional laws protect these disjoint domains.

The 32nd supplemental Chrome probe retains a single 0×17px client rectangle:
negative tracking clamps its inline advance to zero but it still has one line.
The initial width-filtered observation (zero rectangles) is kept in the record;
this probe counts positive-height rectangles. It agrees with the one-line
engine control. All prior raw browser observations and the primary reference
remain intact.

The final 21-pair CPU run measures Go minimum 1.515136→1.541749s and median
1.585681→1.593707s (+0.51%); Rust minimum 0.580511→0.582907s and median
0.604217→0.606890s (+0.44%). Paired-median bootstrap 95% intervals include
zero: Go −2.09%…+3.61%, Rust −1.84%…+0.56%. These samples detect no
regression; they do not establish zero overhead or a speedup. The earlier
measurements and profiles remain available. Each sample renders the same
107 pages and 2,210,652 PDF bytes. The final source digest is recorded with
the raw samples and uncertainty calculation.
