# HTML clip paths (D1181)

CSS Masking 1 §§5.1, 6 and CSS Shapes 1 §3.1 supply the geometry and stacking
rules. The vendored specifications are `test/clip/css-masking-1.html` and
`test/clip/css-shapes-1.html`. The CSS gap survey correctly identified the
missing production HTML consumer; the pre-change driver and initial engine rows
confirm that shapes were parsed but never clipped HTML paint.

The implementation retains the 125-cell dense computed-text table and adds an
optional sparse clip-path slot. A specified clip creates a zero-level atomic
painting context, retaining an authored positioned z-index. That context clips
its complete paint range, including its background, borders, descendants and
outlines. Clipping does not change layout or establish a containing block.
Opacity remains one operation over the complete context. Opaque native shape
clipping needs no PDF transparency group.

`htmlclip.kin` reuses the exclusion parser's length/percentage pairs and shape
argument admission, `clip.kin`'s reference-box/inset/circle arithmetic, the
existing gradient radial geometry and radius overlap reduction. Paths use the
SVG path decoder; circle and ellipse use the exact-center SVG ellipse routine.
Native paths retain move/line/cubic/close commands with Q10 CSS-pixel coordinates.
Curves use a 64-path-unit (1/16 CSS pixel) local error budget. Geometry starts in
26.6 LayoutUnits; absolute length components are converted once to Q10, while
percentages use each shape's resolved Q10 reference dimensions. Circle percentage
radii use the direction-agnostic diagonal divided by sqrt(2).

Border-box is the default. Padding/content/margin boxes subtract or add resolved
physical edges; fill-box maps to content-box and stroke/view-box to border-box
for HTML layout boxes. A geometry box alone uses the corresponding corner
radii. Rounded insets resolve their own radius lists and share the existing
all-corners overlap reduction. Polygon/path winding belongs to their optional
argument, defaults to nonzero and never consumes an HTML clip-rule property.
Overlapping insets still apply a real, empty clipping area.

Local `url(#id)` references delegate union, per-child winding, use expansion,
objectBoundingBox mapping and nested intersections to `svgclip.kin`. Source
styles/attributes stay in the existing SVG cascade. The resolved alpha clip tape
is translated to the HTML target and its ancestors' transforms, then applied
through the existing native SVG clip/mask machinery. Invalid references follow
its existing no-clip policy. No runtime policy moves into native hosts.

Page effects lower to scopes 41/42: a page-space SVG mask Form id and alpha/
luminance mode. Only the mask becomes an SVG resource. Content retains ordinary
native glyph/owner commands, then the existing PDF group cutter gives it its
normal StructParents/MCID handling. The mask applies when the complete content
group is invoked, so nested HTML masks intersect rather than replacing the
outer soft-mask state. Negative state-inventory entries encode
`-(2 * maskFormId + mode + 1)`; ordinary alpha bytes keep their old encoding.
A mask Form's internal marker -3 suppresses image unit-square normalization.
Documents without HTML clips avoid the new lowering scan.

Normalized clip resources use the existing exact-center ellipse fallback and a
minimum two-Q10-unit source budget, following the normalized SVG mask policy.
This retains the SVG source grid's precision limits: at a 224px target one source
Q10 unit is 0.21875px. The 64-unit local budget is not an unscaled output guarantee
through arbitrary transforms. Actual native/Chrome RGB errors are retained.

Each page unions the box's placed clip fragments before applying the clip to
its atomic context. Placement metadata has explicit independent sentinels; an
explicit transform-section marker prevents optional clip metadata from being
mistaken for an affine transform. The low-level application module depends only
on display-list/placement data, avoiding a cycle through SVG text shaping and
the paint producer.

The polygon winding fixture exposed an older grammar matcher error. The current
published polygon grammar has adjacent optional winding/round clauses before a
comma. Values 4 §2.4 removes that comma only when the entire optional prefix is
absent. The generic matcher now handles the whole prefix, retaining the comma
when either clause consumes input. The explicit missing-comma law is invalid;
omitted-prefix, nonzero and evenodd laws are valid. No grammar table or historical
expectation is silently rewritten.

The twenty initial engine rows have nineteen assertion failures on the frozen
D1180 runtime and a passing none control. `htmlclips-chrome` uses the acceptance
harness's isolated CDP/print environment and retained Chrome156 source/version
hashes. Independent arithmetic predicts each clip's red painted bounds on a
400px sheet. Large test surfaces are contained at the sheet edge so they cannot
trigger Chrome's shrink-to-fit; the original shrink observation is summarized in
`data/d1181/investigation.json`. Three further probes cover length ellipses and four-part edge-offset positions, reusing the background position decoder. User-space and normalized SVG references, empty/missing/wrong-type sources and opaque/opacity group controls have separate engine rows. The separate production cut sheet has six graphic regions, one
page and nineteen exact browser words. All preceding acceptance contracts and
reference records remain unchanged.

Validation receipts, mutation results, PDF inventories and performance results
are recorded in `data/d1181/`. The raw initial missing-path behavior and the summarized curve-budget,
dependency-cycle/compiler and optional-comma trials are retained separately in
the baseline log and investigation.json. Trial summaries are not raw log captures.

The first cut-sheet SVG reference used unquoted self-closing geometry attributes;
the HTML tokenizer included the slash in the numeric values and Chrome saw an
empty clip. The page writer also initially skipped top-level mask packets. This
combination produced a misleading passing empty region. The original source,
reference and proof are retained as `empty-svg-fixture*`, not counted as final
proof. The corrected source quotes every SVG attribute. Its valid colored union
failed the native region bound before the resource-ellipse fallback (MAE 0.24123
against 0.025); whole-page MAE 0.01196 alone would not catch that failure. New
end-to-end engine rows require actual PDF SMask emission for every valid SVG
reference. Nested rectangle intersections and native clipped text are independent
supplementary browser fixtures.


## Final validation

The final engine passes 2,818/2,818 (39 added assertions); frozen D1180 passes
six of those 39 and fails 33. Unit laws increase from 1,317 to 1,326 in each of
Go, Rust and C#. All six final-source compiling mutants are assertion RED and
restore byte-exactly, followed by emission and the full unit/engine gates.
Seventy-three distinct capped foreground gate commands pass, including
acceptance-check and acceptance verification at 66/66. The recorded argument
error on the first overflow proof invocation is corrected and rerun green.

All 65 earlier manifest contracts, Chrome records and measured results remain
exact, along with the complete manual reference. The new one-page, 19-word
production cut sheet passes the default comparison and all six 288-dpi regions;
the frozen driver fails every region. Twenty-three independent geometry probes
are cross-checked with printed Chrome pixels, with nested clip intersections and
native text checked independently. Four-host output is byte-identical for all
new proofs, including PDF/A-2b and tagged PDF/A-2a plus PDF/UA controls. No clip
geometry becomes a raster image. Clipped and unclipped tagged text both retain
two semantic MCIDs. PDF/A-1 rejects URL clip transparency and preserves the
frozen native control's existing CIDSet refusal.

The complete prior inventory is 796 inputs: existing HTML corpus and render
fixtures, 200 small documents, 100 SVG invoice variants and seven benchmark
books. Every input is byte-identical to frozen D1180 across all four hosts:
3,184 comparisons. The intended and observed prior-PDF change sets are both
empty. Intended new output comprises the cut sheet and the supplementary
shape/reference-box, nested-reference and clipped-text fixtures. Host sources
are unchanged. Receipts and exact binary/source hashes are in `data/d1181/`.


Twenty-one alternating frozen/current 100-document CPU pairs give Go minima
1.215786→1.218173s and medians 1.583716→1.615260s; Rust minima
0.599348→0.603982s and medians 0.678326→0.679547s. The paired median-delta
95% intervals are [-0.020426, 0.050045]s and [-0.003534, 0.020689]s,
respectively. Both include zero: these measurements detect neither a regression
nor a speedup. Every batch preserves 107 pages and 2,210,652 bytes. Raw CPU,
wall and output samples, the paired bootstrap and standard benchmark logs are
retained alongside the inventory.

The standard `bb bench-doc 6 3` and 100-document small-doc entrypoint both
complete without skips. The latter includes the Chrome156 CDP full-job arm.
