# Production footnotes: D1138 integration plan

At D1138, the acceptance document left `float:footnote` bodies inline in both nome and
Chrome. Chrome is not a footnote oracle. The existing [`nome.footnote`](../../kin/footnote.kin) module
solved area arithmetic and monotone prefix fitting, but had no production
collector, call/marker generation, page-area integration or body paint caller.
The D1138 source audit found no production import/caller of that module in
`kin/*.kin` or the host trees; only its gate/probe use the arithmetic. The
acceptance HTML requests both pseudo-elements, yet the extracted PDF contains
the note bodies between the surrounding sentence words, with no call numbers.
This crosses generated content, line layout and pagination; activating only a
float enum would silently lose or misplace notes. Keep the gap explicit.

Land independently reviewable kin slices; hosts may only shrink. If wiring
needs additional orchestration, move that orchestration into kin first:

1. Collect footnote bodies from computed float values before ordinary flow;
   retain stable document indices, source ownership and call anchors. Extend
   generated content for `::footnote-call`, `::footnote-marker` and the shared
   `footnote` counter, preserving the same number when a body is deferred.
2. Measure each body as its own block context and associate calls with actual
   shaped line indices. Feed body heights, separator and policy into the
   existing monotone prefix fitter. Keep oversized bodies making progress;
   exercise note-only final pages and overflow rather than dropping content.
3. Connect page-specific footnote areas to the projection/fragmentation loop:
   body plus footnote cost determines the consumed prefix. Respect line/block
   policies and widow/orphan constraints. Keep area reservation separate from
   page margin boxes and support named-page/first-page size changes.
4. Place and paint the selected bodies at the page-area foot, with their
   generated markers, backgrounds, images, links and logical tagged ownership.
   Add supported `@footnote` page-context styling and explicit area limits;
   keep all four hosts using the same kin-produced display list.
5. Validate against a separately authored, manually positioned reference
   rendered by Chrome and nome, plus engine assertions for calls/body geometry,
   stable numbering, continuation, forced breaks, overflow, multiple calls on
   one line, policy differences and note-only pages. The existing acceptance
   self-contract is content stability, not proof of footnote support.

The first slice should expose a kin-owned record with document index,
originating node, call anchor, body root, policy, display mode and generated
number. Bind the anchor to a shaped line after generated content is measured;
keep it stable when page fitting retreats. Keep candidate-page reservations
separate from DOM state so retries cannot collect or renumber a note twice.
Body measurements are keyed by available area width; named-page width changes
must remeasure. Remove a collected body from ordinary flow exactly once, and
paint it only when its reservation is accepted. Preserve source ownership for
links and tagged reading order even when visual order changes.

The bounded first production milestone is block footnotes under auto policy
with one call per line and a definite page area. It must include real call and
marker generation, separate body layout, reservation and painting together;
those are required for a useful vertical slice. Keep collection inactive in
production until every collected body can be placed and painted. Even this
milestone must make progress on an oversized note without silently dropping
it. Keep line/block policy, compact layout, dedicated note-only pages and
named-page variation visible as later work; do not advertise those values as
integrated before their own assertions.

Use [CSS GCPM 3 §2](https://www.w3.org/TR/css-gcpm-3/#footnotes)
(including its open algorithm/grammar issues), CSS Break 3
and the existing D674 arithmetic decisions as the scope. Each production
slice needs before-fix engine rows, at least three assertion-RED mutations,
engine/unit plus affected page/generated-content gates, acceptance-check,
verification against the stored Chrome corpus, and a pre-change byte sweep.
Do not remove the acceptance oracle-gap label until a real independent
footnote-specific reference exists; matching Chrome's inline fallback proves
nothing about footnote placement.

## D1139: source records and selector preparation

`nome.footnote` now exposes a nine-cell record: source index, owner, call
anchor, body root, policy, display, number, shaped paragraph and shaped line.
The last two begin at -1. Rebinding those two fields leaves source identity,
numbering and collection count unchanged. Production collection stays inactive.

The call and marker selectors now have distinct kin cascade slots. Six
embedder rows derive from GCPM §2.6/§2.7 and selector specificity: each keeps
its own content and colour, the ID call rule beats its class rule, the source
colour remains green, and the call can specify superscript alignment. Five
rows were assertion-RED before the implementation. Four unit laws cover
record identity, retry rebinding, cascade-slot round trips and exact names.
This validates preparation, not generated or painted footnotes.

The independent authorities for subsequent geometry assertions are
[CSS GCPM 3 §2](https://www.w3.org/TR/css-gcpm-3/#footnotes),
[CSS Break 3](https://www.w3.org/TR/css-break-3/), and
[WeasyPrint's documented GCPM support](https://doc.courtbouillon.org/weasyprint/stable/api_reference.html#css-generated-content-for-paged-media-module).
The latter documents block/inline footnotes and auto/line/block policy;
compact is not supported there. A separately authored manual reference must
use ordinary positioned boxes and literal call/marker numbers. Chrome can
validate that reference's geometry, but its rendering of `float:footnote`
cannot validate production footnotes, policies, deferral or counter semantics.
No licensed renderer is installed or used.

## D1140: complete block/auto production milestone

Production generation now owns its pseudo cascades in kin; each host only
binds the cascade arenas and shrinks. The call and marker are detached styled
span nodes whose parent remains the originating note. Their immutable metadata
retains the generated counter number, policy and display. The original body
keeps its source node and box index. A parallel-flow fact excludes it exactly
once from ordinary text/layout; text nodes sharing their parent's computed
float value are never collected.

`nome.footflow` measures independent body contexts and binds each visible call
to its shaped paragraph/line. Candidate page reservations use the existing
monotone fitter. A reservation suffix removed by widow/orphan backtracking is
dropped without mutating the document or renumbering notes. Accepted fragments
are painted through the same display-list path as ordinary content. Deferred
bodies and independently tokenized auto-height continuations can produce
note-only final pages. Definite boxes retain their authored height, including
visible overflow. The default area limit is D674's half page; page-margin
footers do not consume that area.

Sixteen engine assertions derive from GCPM §2.2/§2.4.1/§2.5.2 and CSS Break 3.
For a 200×100px area and a 20px note, the note is 200×20 at y=80px: in LU,
12800×1280 at y=5120. Two notes stack at y=60px/80px. Reserving that area moves
following content to the next page. A 40px first page places the same note at
y=20px. Two 30px notes exceed the default 50px cap: the second body goes to a
note-only page, keeping its number. Twelve 10px lines split 5+7 over a regular
and a note-only page; the marker occurs only with the first fragment. Other
assertions cover multiple calls on one line, forced breaks, explicit counter
reset/increment, and unchanged ordinary counter scopes in a document with no
footnotes. The initial eight assertions were 1/8 before integration. The
no-footnote counter-scope assertion independently caught and prevented an
unintended ordinary-document change.

### Independent report reference

[`test/acceptance/manual/report-footnotes.html`](../../test/acceptance/manual/report-footnotes.html)
is separately authored with literal call/marker numbers and ordinary fixed
positioning. It contains no footnote floats or pseudo-elements. The page area
is 536×696px; the two one-line 14px bodies begin at y=696−28=668px. Both Chrome
and nome render this manual input. The Chrome reference is stored separately
in `manual-reference.json`; its source hash and pinned raster/version settings
are verified. `kin/scripts/manual-reference --regenerate` explicitly regenerates
only this reference, leaving the original Chrome corpus unchanged.

Production report geometry and content pass against the manual Chrome result:
MAE 0.00538, ink 0.2582, exact pages and text. The former allowance of 0.35 ink
is tightened to 0.28, with MAE limited to 0.0065. Verification retains the
original Chrome inline fallback's scores and edits as diagnostics, not an
oracle for correct placement. The self gate additionally compares nome's
production and manually positioned renders and compares all four hosts.

The manual reference validates this report's geometry/content only. It cannot
validate the general fitting algorithm, policies, continuations, note-only
pages, arbitrary `@footnote` styles or named-page width changes. Those need
spec-derived engine rows and independent geometry references of their own.
The GCPM oracle-gap label remains. Inline/compact display, line/block policy,
page-context styling/limits, per-page counter resets and named-page width
variation remain later production slices. Collection stays inactive inside
nested notes and atomic inline, positioned or running subtrees; their content
remains visible fallback rather than entering an unplaceable reservation.

### D1140 validation and ordinary-document cost

All 43 required/affected gates passed sequentially. The exact restored tree
passes engine 1347/1347 and 862 unit laws on each of Go, Rust and C#.
Four targeted mutations fail assertions: keeping the body in ordinary flow,
omitting its reservation cost, shifting its accepted position by 1px, and
doubling the implicit counter increment. The boxtree probe needed two empty
pseudo slots for its larger record stride; its established checksum is unchanged.
Acceptance self and stored verification each pass 24/24. The original Chrome
reference file and production acceptance HTML are unchanged.

The pre-change driver is from `ea50a377`. Of 597 inputs, exactly the existing
acceptance footnote report and the new twelve-note driver report change.
All 595 documents without footnotes are byte-identical, including the manually
positioned reference, seven benchmark books (3–192 chapters) and 200 small docs.
The new report agrees in all four hosts, including tagged output.

Seven alternating/interleaved CPU pairs give min/median seconds:

| Workload | Before | D1140 |
| --- | ---: | ---: |
| 200 small documents, Go | 2.1378 / 2.1538 | 2.1125 / 2.1248 |
| 48-chapter book, Go | 4.2158 / 4.2780 | 4.2327 / 4.2692 |

There is no measurable regression. The requested wrappers also ran:
`bb bench-doc 48 3` reports 3977.8ms best total (3941.8ms before);
`bench/path10x/smalldocs.sh 200` reports Rust 1.0672 CPU-s (1.0746 before)
and Go 1.9794 wall-s / 2.150 CPU-s (1.9922 / 2.170 before).
Disk checks remained at 17GiB free. These are ordinary-document measurements;
this milestone makes no footnote-heavy throughput claim.

## D1141: policy retreats use actual shaped windows

GCPM 3 §2.8 distinguishes auto, line and block policy. The engine fixture uses
100px pages, a 30px preceding block, a three-line paragraph (20px per line)
and a 40px note called on its second line. Auto can keep the paragraph on the
first page and defer the note; line keeps the first legal line on page 0 and
moves the last two plus the note to page 1; block moves the whole paragraph.
The following 20px block therefore begins at page 1 y=40px for line, but page
2 y=0 for block. The call and marker occur on page 1 together for both strict
policies. An orphans value of 2 or widows value of 3 makes line retreat before
the whole paragraph. A fitting body forces no policy break.

The initial seven assertions were 2/7 before wiring. An eighth independently
caught a retry interaction: with the call on the first line and orphans=2,
reservation reduces the available paragraph room, orphan backtracking removes
the call, and dropping the reservation must not bring that call back without
the body. Candidate-page reservation count and policy room now both decrease;
neither collection nor counters change on a retry. A pure unit law checks
visibility, page identity, already-called queues, accepted reservations,
widow/orphan retreats, preserving an earlier cut, and empty-page progress.
The twelve-note four-host driver now includes both line and block policies.

These expected geometries are derived from GCPM 3 §2.8 and CSS Break 3,
consistent with the policies documented by WeasyPrint. Chrome's footnote
fallback cannot check them, and the report's independent manual reference
checks only the report's fixed geometry/content, not these general policies.
No licensed renderer or new rendering software was installed.

D1141 validation: eight additional engine assertions pass (full engine
1355/1355), and 863 unit laws pass on all three native test hosts. All 43
required/affected gates are green sequentially; acceptance self and stored
verification each pass 24/24 with unchanged report metrics and allowances.
The pre-change byte sweep again finds 595 identical ordinary-document PDFs
and exactly the two intended footnote report changes out of 597 inputs.
Five targeted mutants are assertion-RED: ignored policy, block treated as
line, ignored widow limit, ignored orphan limit, and an expanding retry.
The first, second and last fail rendered engine geometry. The helper-only
widow mutation leaves rendered output green because native paragraph layout
also enforces widows; the direct spec-derived policy law fails it, and likewise
checks the orphan helper contract. All mutations were restored before the
exact-source full engine/unit rerun. No host code changed in this slice.

An initial seven-pair small-document measurement showed a 1.6% median
increase, so generation's ordinary-document path was audited before committing.
Its base pass already found whether any footnote was active. Reusing that
answer avoids a second source scan and allocation of unused call/marker
arenas for ordinary documents. A sixth targeted mutant forces the activation
answer to zero and fails 13 of 16 production assertions. The subsequent
11-pair small-document check gives min/median CPU seconds 2.1038/2.1804 before
and 2.1125/2.1783 after, within measurement variance. All gates, byte comparison
and acceptance verification were rerun on the optimized, restored sources.

Final optimized D1141 measurements, seven alternating/interleaved CPU pairs:

| Workload | Before min / median CPU-s | D1141 min / median CPU-s |
| --- | ---: | ---: |
| 200 small documents, Go | 2.1128 / 2.1777 | 2.1125 / 2.1684 |
| 48-chapter book, Go | 4.2140 / 4.2559 | 4.1955 / 4.2445 |

The requested wrappers also completed: `bb bench-doc 48 3` total 3941.3ms
best (3941.8ms baseline), `bench/path10x/smalldocs.sh 200` Rust 1.0797 CPU-s,
Go 1.9652 wall-s / 2.120 CPU-s. Results are flat within measurement variance.
Disk checks stayed at 16–17GiB. The final optimized tree again passes all 43
gates, acceptance self24/24, stored verify24/24 and the 595-input ordinary
PDF byte comparison. The report's independent reference and allowances remain
unchanged; arbitrary area styling and named-width reflow are still outside it.

## D1142: styled page areas and note-only page budgets

`@footnote` is a direct page-child context with identity 16. The margin-box
count remains sixteen (identities 0–15); the four physical page selectors give
the area codes 68–71, separate from page/margin codes 0–67. Names are exact,
case folded and escape decoded. Origin, layers, conditions and page-selector
specificity use the existing page cascade. A sheet without this child does not
collect empty footnote contexts.

A tiny ordinary styled box supplies the area's used dimensions and decoration.
The supported production scope is horizontal, definite, uniform area width:
width, margins, borders, padding, background colour and explicit `max-height`,
including percentages, `calc()`, `none` and `box-sizing`. Relative units use
the normal page/root inheritance and length machinery. The body retains its
own authored width and margins inside that context. Source bodies keep the
existing image, link and tagged-owner path. Area decoration is an artifact
painted before the source content; page-margin tapes retain their after-content
position. An explicit projection-tail marker separates these tapes. Ordinary
documents retain the direct paint path, with no area or separator.

For a 100px page, a 20px body, area margin-top 7px, top border 2px, padding-top
3px and padding-bottom 5px, the reservation is 37px. The margin box begins at
63px, its border box at 70px and the body at 75px; the border box is 30px high.
These costs are charged once, not once per note. A 40px content-box cap permits
40px of bodies plus its edges; a 40px border-box cap subtracts those edges
before fitting. The existing half-page default is replaced by authored none.
No selected notes means no area, even when its declarations include decoration.

The first sixteen assertions were 1/16 before wiring. They also caught two
independent defects: a negative-position call was confused with an absent
anchor and could queue forever; a continuing first body could reserve ghost
space for a later body that could not yet start. Located negative anchors now
belong at the candidate start, while absent placements remain -1. Reservations
end at the first continuing body. The 80px-cap fixture takes seven 10px lines
before a two-line widow and defers a later 10px note: the first body begins at
30px, not at 20px with a phantom reservation below it.

Five additional assertions were 16/21 before their fixes. Two auto bodies are
called together under a one-body cap, followed by a strict third call. The
second queued body can advance on a note-only middle page while the main token
waits; the third call and its body then appear together on page 2. Both line
and block policy obey this constraint. Long queued bodies use the full physical
area on those middle pages, and an initially empty main fragment receives the
same max-height exception. The one-way note-only planning mode never re-enters
main fitting on the same physical page. It can only place the already-called
prefix; canonical numbers and DOM state do not change.

The independent authority is GCPM3 §2.4.1/§2.4.2/§2.8, CSS2.1 box arithmetic
and CSS Break3. The report's separately authored Chrome/nome reference remains
unchanged. It cannot validate arbitrary area styling, policy combinations or
width-dependent reflow. Inline/compact flow, named/page-varying widths,
per-page footnote counter resets and the previously excluded call contexts
remain explicit later work. General area effects outside the supported list,
such as opacity/transform of the whole footnote subtree and URL backgrounds,
are not claimed by this milestone.

Two more assertions independently check first/later page-context cascades and
the area/background paint order before source note content (23 area checks
in total). Seven new unit laws cover area limits and identity, exact escaped
context names, body width, partial reservation prefixes, negative anchors and
queued-body policy progress. The heavy four-host report now uses a 25% area
cap, separator, padding and background, exercising pending bodies and strict
calls under the same accepted-area path.

D1142 validation: the exact restored/emitted sources pass engine 1378/1378
and 870 unit laws in each of Go, Rust and C#. All 45 required/affected gates
pass sequentially, including paint, PDF writing and acceptance-check. Stored
verification and self acceptance each remain 24/24. Five targeted mutations
fail rendered assertions: ignoring authored caps, omitting area edge costs,
painting decoration after content, reserving beyond a partial body and keeping
the regular cap on note-only pages. The first mutation draft used an operator
not imported by its module and did not compile; that attempt is not counted.
The replacement compiles and fails twelve area assertions.

The pre-change driver again produces byte-identical PDFs for all 595 ordinary
inputs (corpus, render and acceptance documents, seven books and 200 small
documents). Only the two footnote reports differ out of 597. The fixed manual
report reference, original Chrome corpus and production acceptance input are
unchanged. Its MAE 0.00538246 and ink 0.258169 are unchanged, so the existing
0.0065/0.28 allowances are retained. No additional reference coverage is
inferred for the new area features. No host source changes in this slice.

Seven alternating/interleaved CPU pairs give min/median seconds:

| Workload | Before | D1142 |
| --- | ---: | ---: |
| 200 small documents, Go | 2.1252 / 2.1598 | 2.1825 / 2.1898 |
| 48-chapter book, Go | 4.2006 / 4.2424 | 4.2037 / 4.2294 |

The first small-document median increased 1.4%, so an additional eleven
interleaved pairs were measured before committing. Their min/median values
are 2.1186 / 2.1630 before and 2.1529 / 2.1624 after: the increase is not
reproduced, and the requested wrapper is likewise flat. `bb bench-doc 48 3`
reports 3983.2ms best total (3941.8ms baseline); small200 reports Rust 1.0738
CPU-s (1.0746 baseline), Go 1.9926 wall-s / 2.170 CPU-s (1.9922 / 2.170).
There is no reproducible ordinary-document regression. Disk stayed at 17GiB.
Post-commit drift is required before pushing this slice.

## D1143: shared inline/compact footer paragraphs

Inline footnotes now participate in one ordinary footer paragraph. Block notes
in a mixed area interrupt that paragraph; compact uses the same inline choice
and ordinary line breaking decides which bodies fit together. Prefix costs are
H(k)-H(k-1) from that shared formatting context, so two short 10px bodies reserve
one 10px line rather than two. Strict policies use those actual combined costs.
The compact choice is UA-defined by GCPM3 §2.3; WeasyPrint documents inline
footnotes but does not implement compact.

Continuation stores accepted processed-character counts by stable source-node
identity, after whitespace/case processing and full-paragraph bidi resolution.
The next width filters those accepted characters and rebreaks the remaining
logical suffix; it never reconstructs source from painted glyphs or reuses a
line number at a different width. Candidate measurements cannot advance the
cursor. Discarded break whitespace advances with its accepted line. Empty bidi
levels keep the LTR fast path. Source-node begin/complete flags retain box-edge
slicing and consume a forced-break element only when its own character is
accepted, including childless `br`/`wbr` objects.

Ordinary shaped visual pieces supply inline backgrounds/borders, including
bidi-separated pieces. Accepted footer tapes keep source owners; synthetic
area decoration remains an artifact. Images, link rectangles and resolved URLs
survive local formatting-tree renumbering. Exact first accepted source anchors
override the ordinary node-order page lookup for destinations and page
references: detached generated spans must never stand in for a source target.
The shared area and its text paint after the main document canvas, then page
margin boxes follow. A full-height body background cannot cover the footer.

The engine adds 21 spec-derived assertions. The complete set is 11/21 against
the immutable D1142 driver; the original eight were 4/8 before implementation.
With a 10px area strut, short N/M notes share a baseline. Font advances derive
1174/1245 LU inline backgrounds (digits 356, dot/space 178, N 462, M 533).
Twelve forced 10px lines under a 20px cap split 2+10 onto a note-only page,
where the next body shares the last line. A 100px first-area width and 200px
later width rebreak 24 groups of `NNNN ` as 2+3 lines, preserving 96 N glyphs.
Other rows check compact flow, recovered main room, policy, image/link/target
ownership and canvas layering. These are independently derived from GCPM3,
Break3 and the vendored font's metrics, consistent with documented WeasyPrint
inline/policy behavior. No licensed software was installed.

The ordinary text pass keeps its direct public entry point. Cursor-only calls
carry input/output in a marked private tail after its four cache statistics;
ordinary statistics cannot activate this path. This removes an extra argument-
forwarding stack frame introduced by the first implementation, while keeping
host APIs unchanged. Two additional unit laws check inactive ordinary tails
and cursor/trace/rectangle round trips without aliasing.

The fixed manual report remains unchanged and cannot check inline/compact,
width-dependent continuation, policy or arbitrary area styling. The Chrome
footnote fallback remains diagnostic. Exact report text/pages, MAE 0.00538246
and ink 0.258169 retain the existing 0.0065/0.28 allowances; this slice does not
improve that block-only report further. The twelve-note four-host
report now mixes block/inline/compact with policies, images, source links and
styled capped areas. Physical named-page width selection remains the next
production slice; page-local @footnote width changes are exercised here.


D1143 validation: the optimized restored/emitted sources pass engine
**1399/1399** and **885 unit laws** in each native test host (15 added laws).
All **49** required/affected gates pass sequentially, including the driver,
harness audit, generated-content/layout/page gates, paint, PDF writing,
links, destinations, roles, cross-references and acceptance-check. Self
acceptance and stored verification each remain **24/24**. All **595** ordinary
PDFs again match the pre-change `ea50a377` driver byte for byte across the
corpus, render/acceptance inputs, seven books and 200 small docs. Only the two
intended footnote reports differ out of 597 inputs. The mixed report agrees in
all four hosts, including tagged output. No host source changed.

Ten compiled mutations fail targeted assertions: compact rendered as blocks,
repeated accepted text, premature completion of forced breaks, missing inline
paint, missing footer link rows, wrong candidate width, missing inline markers,
local box IDs used as source keys, erased cursor payload, and footer paint
before the canvas. The two source/cursor mutations fail their typed unit laws;
the other eight fail rendered engine rows. An initial metadata mutation broke
the private protocol and panicked before assertions, so it is not counted.
The unit mutants were repeated with the default page limit to remove an
unrelated low-limit failure from their logs. All sources were restored,
re-emitted and passed full engine/unit again after those runs.

The first implementation's seven-pair small-doc median increased 3.2%, and an
eleven-pair repeat still increased 2.1%. Profiles over 2,000 documents showed
additional stack-growth work. The extra ordinary argument-forwarding wrapper
was removed; optional cursor data now travels through the marked private
statistics tail, leaving the ordinary public entry point direct. Nine
interleaved three-way runs give min/median CPU-s: original baseline
2.0968/2.1382, D1142 2.0982/2.1816, optimized D1143 2.1063/2.1344.

The final seven alternating/interleaved CPU pairs on the fully validated
sources give:

| Workload | Before min / median CPU-s | D1143 min / median CPU-s |
| --- | ---: | ---: |
| 200 small documents, Go | 2.1685 / 2.1919 | 2.1760 / 2.1936 |
| 48-chapter book, Go | 4.0071 / 4.2379 | 4.1898 / 4.2472 |

Medians are flat within measurement variation. The requested wrappers also
completed: `bb bench-doc 48 3` best total **3804.6ms** (3941.8ms baseline);
`bench/path10x/smalldocs.sh 200` Rust **1.0695 CPU-s** (1.0746 baseline), Go
**2.0080 wall-s / 2.170 CPU-s** (1.9922 / 2.170 baseline). No ordinary-document
regression is reproduced after the direct-entry change. Disk stayed at
15–16GiB. Post-commit drift precedes pushing the slice. Named physical page
widths remain the next D1138 integration slice; page-counter resets and the
previously excluded call contexts remain explicit limits.


## D1144: named physical widths and main-text feedback

The horizontal footnote projection now resolves `page` values through the flow
tree and forces the boundaries required by CSS Page 3 §8.1. Names are decoded,
case-sensitive CSS identifiers, including escaped spellings. Existing seven-cell
page candidates retain their origin/layer/condition/specificity facts in separate
72-context banks (four physical selectors times page, sixteen margins and
footnote). The accepted physical frame carries its name and six geometry cells.
Named/first/later page sizes, area styling, page margins and page-counter contexts
read that accepted frame. Note-only middle pages follow the pending main type;
final note-only pages keep the last accepted type.

Each actual area width is a footer measurement key. Block continuation also
uses the source-character path when widths vary, retaining the original display
mode. For 24 `NNNN ` groups in the vendored font, N advances 462LU and a space
178LU: a 100px area fits three groups, a 200px area six. A first-page 20px cap
accepts six groups in two lines; the remaining eighteen groups take three wider
lines on the note-only page. A queued note crossing a named boundary consumes
two narrow, two wide, then one final wide line, with all 96 N glyphs exactly once.

Main paragraphs rebreak through hard page-width bands. A page boundary is not a
float: an unbreakable word cannot escape it by dropping below its bottom. The
band covers available main room rather than only the current occupied prefix.
The latter initially settled at four narrow plus two wide lines because widow
protection left a usable line empty; the expected five narrow plus two wide
lines now passes without changing the fixture. Percentage edges retain their
unresolved source values and resolve once at each physical width. A 10% padding
therefore starts at 640LU on the 100px page and 1280LU on the 200px page; the
shaped baseline moves from 1501 to 2141LU. RTL bands mirror their hard-boundary
identity and retain each page's actual right edge. Line-window stride is unchanged.

Kin now fills all six break values, removing the hosts' duplicate decoding loops.
All four hosts shrink; their only additions bind the existing style arenas.
The heavy ordinary/tagged driver report changes from 420px to 480px named pages
for its second half and exercises a different named area style and limit.

Eighteen independent spec/font-derived engine rows pass only 2/18 against the
frozen D1143 driver. Their authorities are GCPM3 §2, CSS Page3 §8.1, CSS Break3,
CSS2.1 percentage-edge arithmetic and WeasyPrint's documented footnote semantics;
Chrome's GCPM fallback supplies no expectations. The report's separate fixed
manual reference cannot validate named-page reflow, variable widths, policy or
continuation. No licensed renderer is installed. This milestone does not claim
varying-width multicolumn/table track sizing, page-scoped footnote counter resets
or collection in nested/atomic/positioned/running call contexts.


Three additional assertions cover the legacy block-area paint boundary. A
full-height white body previously produced `area canvas note`, allowing the
canvas to cover the area; it now produces `canvas area note`. The area remains
at full opacity outside a note's own 50% opacity group, while its blue source
body remains at y=80px. A box-ancestry membership mask excludes the detached
main-flow call even though its originating DOM node is the note. Temporary paint
owners locate the boundary and disappear from ordinary untagged output. Two
additional control rows confirm that a deferred block source destination already
points to its actual second page; no destination behavior was changed.


The independent behavior cross-check is also stated in the
[WeasyPrint maintainers' footnote examples](https://www.courtbouillon.org/blog/00020-footnotes/):
auto can defer a body, line/block policies move its source line/paragraph, and
block/inline display differ. Compact remains unsupported there; nome's inline
choice follows GCPM's UA discretion. The numeric width/edge expectations above
are hand-derived, not borrowed from a Chrome fallback or claimed as a live
WeasyPrint comparison.


A final targeted control found another consumed-style dependency: a paragraph
with `width:100%; height:60px; box-sizing:border-box; padding:10%` retained its
nominal 200px-page dimensions on the first 100px page. Its green box was
180×40px instead of 100×60px. Private frame models now restore the authored
box-sizing dimensions, percentages and clamps before resolving their edges.
The same box is 200×60px on the second page. Block-axis resolution uses copied
facts so a candidate cannot alter the source model/facts. Two laws independently
check actual content sizes, both percentage clamp axes and source immutability.

Three supplemental width controls pass 20/21 together with the initial width
rows before this correction; only the border-box geometry is RED. Definite
20px note bodies retain all 96 glyphs through visible overflow at varying widths,
and a 96-character unbreakable main word overflows at its original baseline
without clearing the physical boundary. These two already-correct behaviors
remain explicit controls.


D1144's final restored/emitted runtime passes **1425/1425 engine assertions**
(26 additional rows) and **899 typed laws** on Go, Rust and C# (14 added laws).
All **52** required/affected gates pass sequentially, with full engine/unit first
after the last mutation restoration. Nine compiled mutations fail assertions:
pending name ignored, nominal page width reused, hard boundary cleared as a
float, consumed percentage edge reused, area before canvas, source membership
omitted, and stale border-box width, height or percentage clamp. No compile
failure or panic is counted. All four hosts agree on the ordinary/tagged report;
this slice removes a net **324 host lines** across the four arms.


Final D1144 acceptance self and stored verification each pass **24/24**. The
report remains exact in pages/text with MAE **0.00538246**, ink
**0.258169** and unchanged tightened **0.0065 / 0.28**
allowances. Its fixed reference cannot check general reflow/policy/continuation;
the oracle-gap label is retained. All **595** ordinary PDFs match the pre-change
`ea50a377` driver across the corpus, render/acceptance documents, seven books and
200 small documents. Only the two intended footnote reports change out of 597.

Seven alternating/interleaved CPU pairs on the final runtime give:

| Workload | Before min / median CPU-s | D1144 min / median CPU-s |
| --- | ---: | ---: |
| 200 small documents, Go | 2.4129 / 2.5576 | 2.3991 / 2.5697 |
| 48-chapter book, Go | 4.2360 / 4.4108 | 4.2193 / 4.3499 |
| 200 small documents, Rust thread CPU | 1.0744 / 1.1243 | 1.0846 / 1.1211 |

The Rust pair uses independently compiled pre-change `ea50a377` sources and the
final driver sources with identical release flags; every run retains 211 pages
and 4,412,487 PDF bytes. Requested wrappers also complete: `bb bench-doc 48 3`
best total **3939.0ms** (3941.8ms initial baseline), small200 Rust **1.1972 CPU-s**,
Go **2.1389 wall-s / 2.350 CPU-s**. Historical absolute times are load-sensitive;
the paired measurements above control for that drift. Disk checks remained
12–16GiB, with obsolete Nome driver build caches pruned before long runs.
Post-commit drift precedes pushing this slice.


The final paired medians change by +0.5% (Go small), -1.4% (Go book) and -0.3%
(Rust small), with overlapping sample ranges. No measurable ordinary-document
regression is reproduced. The small-document wrapper ran at load averages
19.30→38.24; its historical absolute timing difference is retained above rather
than presented as an isolated implementation regression.
