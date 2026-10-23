# Resolved percentage padding in paint (D1164)

Checked on 2026-10-23 against clean D1163. The five production engine rows
preceded the fix: four failed, the zero-percentage control passed. The full
original assertion output is in data/d1164/before-engine.txt.

[CSS2.2 §8.4](https://www.w3.org/TR/CSS22/box.html#padding-properties)
uses the containing block's inline width for all percentage padding sides.
[Backgrounds3 §2.7–2.8](https://www.w3.org/TR/css-backgrounds-3/#background-origin)
uses the resulting content/padding/border edges for image positioning and
clipping. This is layout data; rereading a computed percentage as a length
loses its percentage term.

In a 400px containing block, 10% is 40px on every side. A 5px border gives
45px=2880 LU content offsets. An automatic box has 310px=19840 LU content
width; a specified 120px content width remains 7680 LU. Asymmetric
5%/10%/15%/20% padding is 20/40/60/80px, irrespective of the child's own
height or specified width. `calc(10% + 3px)` is 43px=2752 LU. The RTL control
retains physical left/right sides rather than mirroring them twice.

Layout now snapshots four physical padding widths and four physical border
widths on each production block/flex/grid/table fragment. The row grows from
nine to seventeen cells. Synthetic constructors initialize unknown edges to
-1; hand-built probe/law fixtures use the constructor. Geometry fields and
PDF bytes for unaffected documents keep their previous meaning. Paint marks
its inputs once when a snapshot differs from the computed-length inputs;
only those pages copy the colour arena before updating per-placement padding.
Repeated painting does not change shared projection data. No host changes. A supplementary production fixture uses a font-backed
inline image and requires a real painted background before comparing 10%
with 40px. It was RED after the initial block fix: inline atomics receive
synthetic fragments after block layout. Projection now completes only unknown
edge snapshots from their already-resolved box models. Existing snapshots,
including fragmentainer-local percentage bases, are never overwritten.
The added law and fourth mutation independently pin that distinction.

The laws independently cover horizontal LTR/RTL, vertical-rl rotation,
border subtraction, different percentage bases on successive fragments, and
painting pages in either order without changing their common inputs.

Percentage border radii already resolve from each painted fragment's physical
border-box dimensions (`rd-used`), then subtract the same insets for the
inner outline. The new rounded card exercises that path with percentage
padding. Box-shadow has independent geometry/blur solvers but no production
paint caller; this change does not claim to add it.

The new dispatch-card acceptance sheet checks solid content clipping,
content-relative image placement, percentage inner rounding and nested
`calc()`/RTL padding in four fixed 288dpi RGB regions. Its reference is
Chrome 156.0.8078.48, captured offline from the identical HTML and bundled
font. Every earlier Chrome reference, threshold and contract is preserved;
the shared historical version field is unchanged. Reference provenance is in
data/d1164/reference.json.

The four-language check intentionally updates only `fragment.Probe` from
-1171882252 to -1199071628. It hashes all seventeen fields of each of seven
rows: eight new unknown (-1) edge cells per row are folded as +1. All nine
original geometry fields and every other probe expectation are unchanged.
This is a record-schema change, not a revised layout expectation.

## Final validation

The final engine is **1854/1854** (six new rows, no changed historical engine
expectations); unit is **1145 laws per Go/Rust/C#** (five new laws).
Four exclusive-lock source mutations compiled and failed their intended
assertions: omitted synthetic-inline handoff, omitted paint handoff, physical
direction ignored, and padding including its border. All sources were restored
in finally, emitted, and full engine/unit rerun on the exact kin tree.

All **51 required/affected gates**, including acceptance-check and stored
Chrome verification, pass sequentially with exit zero and no FAIL in their
final output. Initial schema-probe and fixture/borrow corrections remain in
the gate history. Acceptance is **47/47**: all 46 prior references, thresholds,
contracts and measured result records are unchanged. The new document passes
default whole-page limits (MAE 0.00174961, ink 0.0402519), exact text/pages,
and all four RGB regions (MAE <=0.002582, ink <=0.020753). The frozen old
implementation fails every new RGB region without any allowance change;
its worst region ink error is 0.7660. The control is stored with the results.

All **741 prior inputs / 2964 four-host comparisons** are byte-identical to
the frozen D1163 driver: every tracked HTML, 200 small documents, 100 SVG
invoices and seven books (3 through 192 chapters). There are zero changed
PDFs and zero host differences. The new sheet is also deterministic and
four-host identical in acceptance-check. Native host sources are unchanged.

Eleven alternating measured pairs of 100-document API batches follow one
warm-up; child user+system CPU, wall time and machine load are retained.
All runs produce 107 pages / 2,210,652 PDF bytes. CPU seconds, min / median:

| Host | Frozen D1163 | D1164 |
| --- | --- | --- |
| go | 1.116394 / 1.156756 | 1.105158 / 1.130927 |
| rust | 0.582487 / 0.603834 | 0.579258 / 0.587642 |

Ranges overlap; these samples establish no reproduced cost increase and do
not support a speedup claim. Reproduce with frozen `bb driver build` trees,
`bench/path10x/native.sh`, then `bench/path10x/compare.py` with the commands
and repetition count recorded in data/d1164/smalldocs.json. The PDF audit
separately checks every small-document seed rather than only byte totals.
Standard `bench/path10x/smalldocs.sh 100` (including Chrome156) and
`bb bench-doc 48 3` both complete; their outputs are recorded alongside these samples.
Post-commit generated-code drift is checked before pushing.

