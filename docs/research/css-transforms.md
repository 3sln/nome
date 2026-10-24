# HTML affine transforms (D1173)

The read-only CSS gap survey identified a parsed value with no HTML painter.
The first additive production run passes the `none` control and fails the
other 31 assertions. Frozen four-host drivers are built from the clean
D1172 checkout before implementation. The final expanded harness is also
run against those frozen modules; no historical engine expectation changes.

## Rules and arithmetic

[CSS Transforms1 §2](https://www.w3.org/TR/css-transforms-1/#terminology)
excludes ordinary non-replaced inline boxes, table columns and column groups.
Rows, row groups, cells, inline-blocks, images and outer SVG layout boxes
are transformable. [§3](https://www.w3.org/TR/css-transforms-1/#transform-rendering)
requires any non-none value, including identity and singular transforms, to
establish a stacking context and containing block. Static elements paint at
stack level zero; positioned elements retain their z-index. Fixed descendants
use the nearest transformed padding box, skip intermediate relative boxes,
and print once rather than repeating at the viewport. Absolute descendants
use the nearest positioned or transformed padding box.

[§§5–6](https://www.w3.org/TR/css-transforms-1/#transform-origin-property)
define the origin sandwich and reference rectangles. HTML view-box and
stroke-box use the border box; fill-box uses the content box. Content
reference offsets include resolved padding and borders. Table transforms
belong to the anonymous wrapper, including captions, and always reference
its border box. No layout size or normal-flow advance changes.

Ratios use Q16; translations use LayoutUnits (64 per CSS pixel).
`translate(10px,20px) scale(2)` has coefficients `(2,0,0,2,640,1280)`;
reversing the list scales its translation to `(1280,2560)`. `scale(2)` around
50% of a 100×40px border box translates by `(-3200,-1280)` LU. At a
content-box origin with 10px padding, `scale(2)` around `0 0` translates
by `(-640,-640)`. Percent translations use the selected reference dimensions.
The shared CSS math evaluator supplies relative lengths, calc and angles;
CSS identifier escapes and ASCII case folding use the tokenizer's decoder.

The native display-list contract uses Q16 ratios and **1/1024px** vector
translations. Conversion multiplies only the final two cells by sixteen.
The existing PDF writer conjugates every scoped CTM by the page-axis flip.
Text remains PDF text, vector paths remain paths, and clipping and opacity
nest around the same content. Singular matrices clip the subtree to empty
without emitting an invalid singular PDF CTM. Tagged ownership stays on the
original content; transforms do not add structure owners or raster images.

## Explicit print policy

Three-dimensional functions compose as full 4×4 matrices within an authored
list, then project the z=0 plane orthographically onto x/y. Thus two opposite
X rotations cancel before projection. Perspective functions and the matrix3d
perspective column are ignored. A constant homogeneous w is normalized;
a zero w is hidden. The third transform-origin length offsets the projected
x/y translation using the z cross terms. preserve-3d scenes, perspective
properties, backface culling and projective text are outside this affine
print policy. These are deliberate flattening choices, not Chrome parity.

The requested pagination policy makes transformed boxes monolithic:
they defer whole if they fit a fresh page and overflow once if taller than
one page. Descendant forced breaks are ignored inside that monolith.
[CSS Break3 §5.5](https://www.w3.org/TR/css-break-3/#transforms)
also describes per-fragment transforms; monolithic pagination here is the
explicit task policy, not a claim that the specification requires all
transformed boxes to avoid fragmentation. Browser pagination observations
are retained separately from the main acceptance report.

## Independent observations and controls

`kin/scripts/transforms-chrome` reuses the acceptance harness's isolated
server, bundled font, offline CDP, print media and printToPDF settings.
It preserves computed matrices/origins/reference-box keywords, DOM bounds,
source hashes, Chrome provenance, containment/caption/row geometry, native
RGB samples and the authored report reference. The original 26 non-none,
non-perspective box predictions match Chrome exactly, including rotated
and skewed bounds. The initial observer's font URL/load failure is retained.

Three new geometry predictions were corrected after investigation:
inline-block baseline alignment adds the existing font half-leading unless
explicitly top aligned; ordinary inline padding paints 2px above its content
edge; and the existing table painter emits the grid background before its
caption. These are fixture corrections, not historical expectation changes.
The first z-origin probe was an edge-on 90° X rotation: its 2D determinant is
zero, so it must paint nothing. The final 60° probe preserves a visible plane
and independently expects sin(60°)×10px = 554 LU after quantization.

## Reproduction

Run one foreground command at a time, using `kin/scripts/cap 900`:

```
bb engine 'HTML transforms' -v
bb unit
kin/scripts/transforms-chrome --output /tmp/transforms-reference.json
bb acceptance-check
bb acceptance --verify
```

The additive dispatch report uses translated routing information, a rotated
approval stamp, a scaled content-box panel and a matrix-skewed vector mark.
Earlier acceptance contracts, primary/manual references and thresholds must
remain unchanged. Data in `data/d1173/` records original failures, exact-tree
gates, mutation RED results, four-host PDF hashes, intended prior PDF changes
and interleaved CPU samples. The decision row carries final counts.

The first acceptance comparison was genuinely RED (MAE 0.01316, ink 0.4369).
It exposed a paragraph sizing error in the new monolithic path, rather than
raster noise: an unbounded auto-height paragraph model had border-box padding
subtracted after text measurement, leaving only 24px of edges instead of
20px of text plus 24px of edges. Two production rows reproduce the 1536 LU
result and require 2816 LU, for a transformed paragraph and an inherited
monolithic descendant. The kept monolith now sums its actual line heights;
normal documents keep their existing path. Transformed stacking order also
means the following in-flow red block paints before the transformed red block.

The original replacement-content sheet combined table transforms with an
absolutely positioned table. Both table layout and caption placement are an
existing separate gap in that case. Its original HTML is retained in the data
archive. The final sheet positions an enclosing block and transforms a normal
captioned table, with unchanged independently specified sample coordinates.
The main report's rotated stamp extracts as `D APPROVE` in both Chrome and
nome; its new required-text contract therefore uses unrotated complete lines,
while the full exact-word comparison still includes the original stamp tokens.
No prior acceptance contract or raster threshold changes.

The first line-height repair also applied auto text height to an explicitly
10px caption. The expanded fixture caught that change (1144 LU instead of
640 LU). Break metadata now distinguishes an auto-sized monolith from one
with a specified physical block size, including vertical writing modes.
Only auto-sized paragraphs sum their actual lines; explicit caption heights
retain their authored size. Both new sizing assertions and the original
caption geometry pass together.

Final review added nested math groups in both translation and origin. The
original function scanner counted function parentheses but missed bare math
groups. The new translation assertion failed and the origin probe exposed an
empty evaluator-stack read. Shared group-depth recognition now includes both
kinds of opener, and invalid evaluation refuses before reading its value;
origin refusal retains a complete initial-value fallback. A sixth compiled
mutation removes bare-parenthesis recognition and must turn the two additive
assertions RED. A new law covers grouped arithmetic and malformed-group refusal.
The original failures and the first five-mutant campaign remain archived.

The first cached four-host driver gate also met the documented D1171 Roslyn
shared-compiler filesystem denial. The subsequent foreground run uses
`UseSharedCompilation=false`, without stopping any shared process or modifying
host/runtime code for the environment issue. Its original failed log is kept.

An additional frozen/current tagged control caught a sparse-schema boundary:
`ff-style-active` treated every sparse slot at or above 136 as a font control.
New transform slots 145–147 therefore selected per-glyph logical shaping even
without an active transform. Three production rows confirm that `transform:none`,
origin alone and reference-box alone incorrectly changed tagged bytes. The
reader now bounds activation before the transform extension. Slot 144 retains
its pre-extension path so existing overflow documents remain byte-identical;
this change does not silently revise D1172 behavior. A unit law gates the old
and new boundary slots, and a seventh mutation reopens the upper boundary.
The stronger four-host proof requires the entire untransformed tagged control
PDF to match the frozen baseline, in addition to unchanged logical ownership
when transforms are active. Original QDF differences are archived.

The public display-list check found that PDF-equivalent `Q` operations still
need distinct tape opcodes: transform push/restore is 13/14; clip push/pop is
4/5 (or 12/5 for a curved clip). The original producer closed transformed
scopes with opcode 5, yielding `dl-clips = -1` although PDF pixels were correct.
The producer now records effect kinds and restores them in reverse order.
Two production assertions and an eight-pattern mixed-scope law gate typed
nesting. An eighth compiled mutation replaces transform restores with clip
pops and must fail the production assertions. PDF serialization remains the
same `Q`; no host implementation changes are involved.

## Final verified behavior

The final frozen D1172 engine passes 11/62 controls and fails 51 additive
assertions. The restored current tree passes 2,242 engine assertions and
1,237 laws in each of Go, Rust and C#. No historical engine expectation changes.
All eight compiled assertion-RED mutations are restored; every mutated source
file matches its recorded original hash. Sixty-one required/affected core and
module gates pass sequentially on the same runtime hash, including the font
gates after the sparse-boundary fix. The isolated check harness has the new
dependency closure in all four language lists.

Acceptance-check and verify both pass 58/58. All 57 previous measured result
records are exactly unchanged, in addition to their original contracts,
references and thresholds. The new report needs no raster allowance: one page,
28 exact words, MAE 0.00251 and ink difference 0.0816. The frozen driver fails
raster and text under the same limits. The original failed observations remain
archived. All 28 projected matrix-bound predictions match Chrome exactly;
`none` and the deliberate perspective-ignore policy complete the 30 cases.

Twenty-eight current/frozen native PDF outputs pass qpdf. Six current document/
profile groups agree across all four hosts; each inactive tagged control is
also byte-identical to its frozen D1172 counterpart. Active transforms retain
source ownership. The object sheet carries exactly one original Image XObject;
SVG, text, borders and marks remain vector content.

The original two-angle skew fixture also needed an invertibility distinction:
`skew(45deg,45deg)` has determinant `1 - 1 = 0` and must be hidden. The final
two-angle arithmetic fixture uses `(45deg,-45deg)`, whose determinant is two;
the separate `scale(0)` assertion checks singular invisibility. This corrects
an additive fixture prediction, not a historical engine expectation.

All 769 prior inputs (462 tracked HTML files, 200 small documents, 100 SVG
invoice variants and seven books) agree across four hosts: 3,076 before/after
comparisons, 769 byte-identical inputs and zero host differences.
The entire intended prior PDF change set is **empty**.

Twenty-one alternating 100-document CPU pairs retain the same 107 pages and
2,210,652 output bytes. The min/median/max CPU seconds are:

| Host | Before | After | Paired-median 95% interval (s) |
| --- | --- | --- | --- |
| go | 1.283914 / 1.307323 / 1.490489 | 1.270649 / 1.310253 / 1.814043 | -0.033480 to 0.015039 |
| rust | 0.636234 / 0.647222 / 0.696147 | 0.628240 / 0.642559 / 0.703053 | -0.011559 to -0.000130 |

The paired intervals do not show a CPU regression; no speedup is claimed.
Both standard benchmark entrypoints complete. Raw samples, source/driver
hashes, gate histories and original failures are retained in `data/d1173/`.
All 45 tracked files under `host/` are byte-unchanged.
