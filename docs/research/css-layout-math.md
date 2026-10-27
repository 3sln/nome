# Percentage gaps and branching length math (D1179)

The frozen D1178 runtime passes 30 of 83 assertions over 60 authored scenes.
The exact input/harness hashes, original failures and acceptance-harness Chrome
observations are in [data/d1179](data/d1179). Earlier drafts and the corrected
indefinite-minimum arithmetic remain available there. One legacy D906 engine
row explicitly expected `min(50%,60px)` to remain auto. The full run exposed
that parked limitation: its 637.5px containing block supplies 318.75px to the
percentage branch, so Values4 requires 60px. The updated row compares against
an authored 60px width; the old failure and arithmetic are retained as
`legacy-row-failure.txt.gz` and `legacy-row-transition.json`. The final baseline uses explicit block flex children to isolate
length resolution from the older flex-item blockification limitation.

[Values4 §10](https://www.w3.org/TR/css-values-4/#calc-notation) requires
percentage branches to be evaluated with their actual basis. Three evaluations
at 0, 100px and 200px cannot prove that a function is affine: for example,
`min(1000px,50%)` looks linear at those samples but is 1000px in a 3000px
containing block. Likewise `max(150px,50%)` and the upper branch of a clamp
can change outside the sampled interval. Production retains the postfix
program and its declaring font/root/viewport context until layout supplies
the real percentage basis. The generic legacy split API remains available;
new consumers bypass its sampled result whenever a percentage branch exists.

The dense used-length prefix and 69-cell box model stay unchanged. Optional
used-length metadata stores closed programs and sorted keys; style sharing
aliases payloads, and incremental growth detaches/relocates the footer before
appending dense rows. Sparse model records wrap the existing tail pointer,
retaining table, grid and replaced metadata. A root wrapper records the exact
box count so appended programs cannot manufacture boxes. There is no host
policy or new host argument.

Width and inline constraints use the containing inline size. Block sizes and
constraints use the containing block's definite block size. Both axes of
margin and padding use the containing inline size. Relative/absolute/fixed
insets use the corresponding containing dimension; positioned sizing uses
the positioned padding box. Font-relative inputs retain the declaring font,
line-height percentages use that font, vertical-align uses line height, and
text-indent uses the paragraph's available inline size. Border-box dimensions
and constraints subtract the resolved edges once and can be rebased A/B/A
without accumulating subtraction.

[CSS Sizing3 §5.2.1](https://www.w3.org/TR/css-sizing-3/#cyclic-percentage-contribution)
distinguishes an indefinite preferred block size (auto), maximum (none) and
minimum (percentage operands resolve against zero). Thus
`min-height:max(100px,50%)` retains 100px, while
`height:min(100px,50%)` remains auto. The initial draft incorrectly expected
the former to collapse to content height; the preserved Chrome observation
and normative zero-percentage arithmetic corrected that draft before fixing.

[CSS Gaps1 §2.3](https://www.w3.org/TR/css-gaps-1/#gap-percent) now owns the gap
percentage rules (the current Align3 moved them there). Each gap resolves
against its own container's content dimension: column-gap against inline,
row-gap against block. Direction/reversal changes which is main or cross,
not the basis. A cyclic flex percentage resolves against zero, including at
used layout; absolute components survive, so both `calc(50% + 7px)` and
`max(7px,50%)` give 7px with an indefinite block basis. Measured auto content
height does not become a definite percentage basis. Ratio-derived and
stretched sizes are handled separately from measured auto height.

Flex allocations own the resulting width independently of the retained CSS
program. Descendants and gaps re-evaluate against that allocated size;
a subsequent flex pass still reads the original authored base. Explicit zero
minimum is distinguished from an automatic minimum for boxes carrying these
new inputs. Column flex-basis resolves against a definite main block size;
an indefinite basis retains content sizing.

The observer uses the acceptance harness's loopback server, pinned font,
CDP print mode and readiness checks. All 60 scenes match Chrome to 1/64px,
except an explicit normative/browser split: Chrome156 resolves a cyclic
inline-flex gap after finding the intrinsic width (120px then 12px gaps),
while Gaps1 requires zero cyclic flex percentages in all cases. Both the
normative offsets 0/40/80 and observed Chrome offsets 0/52/104 are retained;
no expected value or tolerance is weakened.

The additive `layout-math-register` acceptance document uses interoperable
cases: wrapping percentage gaps and three branching width functions. Three
fixed 288-dpi graphic regions separately exercise those behaviours. Its
reference is an original Chrome print. All prior 63 documents, contracts,
reference records and manual references remain fixed. `layoutmath-proof`
checks native PDFs, qpdf validity, four-host byte identity and an independently
failing frozen control.

The cross-language probe harness and positioned harness keep explicit module
closures. Their lists now include the new low-level program and model metadata
dependencies; the harness audit found and verified the latter closure. The
first declaring-font mutant left an unused Go local and was rejected as a
compile failure, retained separately. Its corrected replacement uses a doubled
font basis, compiles, and fails assertions. Only the four compiling mutants
count as RED evidence.

The final engine passes 2,566 assertions, including the 83 new assertions.
Fourteen new laws give 1,288 laws per Go, Rust and C#. Four final-source,
independently compiling mutants turn assertions RED. Restored-source hashes,
re-emission and exact-tree full unit/engine runs precede the remaining gates.
All 69 gates pass, including acceptance-check and acceptance verification at
64/64. No host source changed.

The primary document has one page, exact extracted words, whole-page MAE
0.00205729 and ink difference 0.0228006. Its three default-limit regions have
MAE 0.00081416/0.00196078/0.00104575 and ink difference
0.00463501/0.00541516/0.00206647. The frozen control fails whole-page raster
and all three regions (ink differences 0.577846/0.412513/0.490768).
Both new inputs produce native, qpdf-valid, byte-identical PDFs in Go, Rust,
Java and C#.

The complete first verification pass (69 gates, 792 four-host inputs and
benchmarks) is retained in `pre-ratio-audit.tar.gz`. A final combined audit then
found that a resolved percentage width still carried the automatic-inline
ratio flag. For a long unbreakable word, Flexbox §4.5 consequently omitted the
50px specified-size cap and widened the box to 266.5625px. The new 60th scene
and a direct minimum law cover that interaction; Chrome confirms 50×25px.
`ratio-auto-min-before.txt.gz` retains the pre-fix failure. Resolution now
marks the preferred width definite, and a dedicated compiling mutant restores
the stale flag to prove that regression turns RED. Final gates, PDF inventories
and measurements are rerun on the corrected tree.

The corrected-tree receipt also verifies all 1,592 generated/host source files
inside the four cached builds. A source guard rejected an earlier cache entry:
the driver fingerprints tracked files, and new generated modules had not yet
been staged. Explicitly staging those paths forced a fresh key; driver and both
acceptance gates were rerun. The 66 other gates copy current sources directly
and their exact-tree receipts remain valid. `stale-driver-audit.tar.gz` preserves
the rejected receipts. `driver-sources` now checks every cached input before
measurement or PDF proof. A long-lived C# compiler server then refused its new
output path (CS2012); disabling shared compilation for that invocation rebuilt
successfully without interrupting any shared process.

The final 21 alternating 100-document CPU pairs measure Go median
1.340877s → 1.359252s and Rust 0.654811s → 0.664704s. Paired median-delta
95% intervals are [0.004796, 0.054873] seconds and [0.003468, 0.023078]
seconds respectively. Both show a small measured cost: median ratios about
1.4% and 1.5%. Raw CPU/wall samples and minimum times are retained. The earlier
measurements stay inside their labelled audit archives.

All 792 prior inputs are byte-identical across Go, Rust, Java and C#: 3,168
comparisons, no host differences. The intended prior PDF change set is empty.
The standard three-chapter/three-run book benchmark completes at 1,197 elements
and 691,825 bytes (best total 436.8ms). The standard ten-document small-document
run produces 11 pages and 219,626 bytes: one-process Rust CPU 0.0642s, Go wall
0.1149s. Per-process median CPU is Chrome 105ms, Go 10ms, Rust below the timer's
resolution; those coarse medians are not a speedup claim. Full outputs remain
in the final benchmark receipts.
