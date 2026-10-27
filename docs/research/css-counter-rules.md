# Named counter styles (D1180)

The frozen D1179 engine passes 44 of 213 assertions in 107 authored scenes.
The baseline, source hashes, original failures and acceptance-harness Chrome
observations are in [data/d1180](data/d1180). The first observation also exposed
an existing signed-minimum panic in the predefined formatter; the engine
observer now records a panic per scene so it can finish the remaining rows.

[Counter Styles3 §2](https://www.w3.org/TR/css-counter-styles-3/#counter-styles)
and [§3](https://www.w3.org/TR/css-counter-styles-3/#the-counter-style-rule)
supply the algorithms and descriptor rules. Kin implements cyclic, numeric,
alphabetic, symbolic, additive, fixed and extends systems. Cyclic uses floor
modulus over signed values; fixed indexes its declared first value. Numeric
and alphabetic differ at their radix boundaries. Additive follows descending
greedy terms and falls back when a residue cannot be represented, including
4 with weights 3 and 2. Signed magnitudes use I64, including I32's minimum.

Range selection precedes representation. Padding counts grapheme clusters
and both negative signs, repeats the entire padding symbol once per missing
cluster, and precedes negative wrapping. Empty representations succeed.
Marker prefix and suffix come from the requested style after any fallback;
`counter()` and `counters()` omit them. The production representation ceiling
is 4,096 code points, above the required 60; larger results use fallback.
Empty symbols and empty padding take constant work even with large counts.

Each valid rule replaces the previous rule atomically. Only the last valid
occurrence of a descriptor takes effect. Missing symbol sets, too few numeric
or alphabetic symbols, and extends with a valid symbols/additive-symbols
descriptor invalidate the rule. Invalid descriptors retain earlier values.
Names decode CSS escapes, preserve custom-name case and canonicalize only
predefined names. The six protected names cannot be redefined. Active media,
cascade layers, source order and tree scope select definitions.

An extends rule inherits each unspecified descriptor separately; explicit
empty strings, zero padding and `range:auto` stop that inheritance. Missing
references use decimal. Every member of an extends cycle independently
extends decimal, preserving only its own descriptors. Fallback cycles are
checked for the particular value, so a mutually referring pair can still
represent a value through its second member. There is no four-style cutoff.
The predefined aliases and fallback relationships remain named edges in the
same registry, so author overrides and mixed predefined/author cycles apply
to them as required by the normative style definitions.

The registry is an optional relocatable footer of the resolved-counter arena,
with 34-cell rows, node/tree and declaring-sheet contexts, and pool-relative
symbol spans. The eight-cell dense counter header stays unchanged. Active
named-rule facts are appended beside ordinary cascade facts without changing
any declaration ID. One Kin registry reaches implicit list markers, explicit
counter functions, nested `counters()`, named-string counters, page-margin
counters and projected page references. Deferred resolution preserves the
registry while replacing the dense counter sections. All host interfaces and
host sources remain unchanged.

A tree-scoped reference binds in its declaration's tree. An inherited list
style retains that binding across a shadow boundary; a shadow stylesheet's
`:host` declaration binds in the shadow tree even though the host element
stands outside it. The two explicit scenes distinguish those cases. The
registry also stores parent scopes for nearest-tree lookup.

The parser consumes the tokenizer's additional integer facts, validates
literal integer syntax, and uses the existing Values4 math evaluator for
calculated integers. Rounding is toward positive infinity at half values;
calculated nonnegative descriptor values clamp at zero. Unknown descriptors
and `speak-as` are ignored. String and identifier symbols are native text;
the specification's at-risk image-symbol alternative remains unsupported.

The observer reuses acceptance's restricted loopback server, pinned font,
CDP print media and readiness checks. Generated accessibility nodes expose
resolved strings, with extracted PDF words retained as a second observation.
Each scene has a unique URL and its own stylesheet, including declarative
shadow trees. Original Chrome156 observations remain separate from normative
expectations. Chrome falls back for a huge repetition count even when its
symbol is empty. It also keeps predefined aliases and fallback relationships
bound to built-in implementations despite author overrides; §6.2 and §7.1's
normative named relationships give different results. Both results and their
reasons remain explicit; no tolerance or normative expected string is relaxed.

The first extreme-marker draft used HTML `start`, whose existing input policy
saturates at a billion. Its four failures and the original observations remain
retained. Those formatter scenes now use CSS `counter-set` to supply the full
I32 value independently, and were rechecked in Chrome and against the frozen
runtime. This does not change the existing HTML input conversion policy.

The initial integration failures are preserved: a reserved Go identifier,
a test-local collision with Go's generated `testing.T`, quoted-reference
versus identifier decoding, integer-token traversal, Rust arena borrows,
C# local scope, an empty stylesheet, a legacy footnote context and a grapheme
boundary offset. The latter uses the existing `gr-count` law-tested primitive.
The first 2,769-assertion green engine receipt precedes the additional
predefined-relationship audit; its ten normative failures are retained too.

`counter-style-register` is an additive original Chrome print with three
288-dpi regions. `counterinput/values.html` independently exercises scoped
rules and a named page-counter footer. `counterrules-proof` requires native,
qpdf-valid, byte-identical four-host PDFs and a failing frozen control.

The initial region coordinates omitted the page's 32px top margin. The
corrected contracts cover the three intended output rows at y=212/364/592px,
with the same default limits and dimensions. `chrome-regions-initial.json.gz`
retains the initial coordinates and reference. Re-recording regions requires
all whole-page reference fields to remain exactly equal; earlier documents
and their contracts are untouched.

The first identity invocation inherited `LC_ALL=C`, making Java's console
replace non-ASCII output with question marks. The raw failure is retained as
`identity-ascii-console.txt.gz`. Repeating the same source with
`LC_ALL=en_US.UTF-8`, also used by the previous feature checks, keeps the
console transport comparable without changing host or runtime logic.

The restored final tree passes 2,779 engine assertions and 1,317 laws per Go,
Rust and C#. Four independently compiling mutants make assertions RED:
ignoring active named rules, dropping the requested marker prefix, counting
code points instead of graphemes, and leaving one extends-cycle member.
All four source hashes restore exactly, re-emission succeeds, and the full
engine/unit gates run again on that exact tree. All 79 required/affected
capped foreground gates pass, including acceptance-check and verification at
65/65. All 64 earlier contracts, Chrome records, fingerprints, measured rows
and the entire manual reference remain exact.

The new primary print has one page and exact extracted words. Whole-page MAE
is 0.00284056 and ink difference 0.056159. The three default-limit regions have
MAE 0.00595606/0.00572661/0.00689829 and ink difference
0.0472837/0.0548413/0.0407034. The frozen control fails every region, with ink
differences 0.353359/0.243070/0.496043. Both new inputs produce native,
qpdf-valid, byte-identical PDFs in Go, Rust, Java and C#; the supplement prints
its named page-counter footer once on every page. The prior font-feature
proof passes. A preflight compares all 1,618 cached generated/host sources
before measuring or rendering.

Twenty-one alternating 100-document CPU pairs measure Go median
1.257150s → 1.258916s and Rust 0.635639s → 0.635725s. Paired median-delta
95% intervals are [-0.009589, 0.009487] seconds and [-0.002188, 0.003909]
seconds, respectively. Both include zero: no detected regression or speedup
claim. Minimum times are Go 1.235940s → 1.237181s and Rust
0.624200s → 0.617224s. All batches retain 107 pages and 2,210,652 bytes.
Raw CPU/wall samples and the deterministic bootstrap summary are retained.

All 794 prior inputs are byte-identical across the four hosts: 3,176
comparisons and no host differences. The entire intended prior PDF change
set is empty. The standard three-chapter/three-run book benchmark completes
at 1,197 elements and 691,825 bytes (best total 424.5ms). The standard
ten-document run produces 11 pages and 219,626 bytes: one-process Rust CPU
0.0642s and Go wall 0.1095s. Per-process median CPU is Chrome 95ms, Go 10ms
and Rust below timer resolution; those coarse medians are not a speedup
claim. Both standard entrypoints complete without skips.
