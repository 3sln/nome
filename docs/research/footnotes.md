# Production footnotes: D1138 integration plan

The acceptance document leaves `float:footnote` bodies inline in both nome and
Chrome. Chrome is not a footnote oracle. The existing [`nome.footnote`](../../kin/footnote.kin) module
solves area arithmetic and monotone prefix fitting, but has no production
collector, call/marker generation, page-area integration or body paint caller.
The source audit finds no production import/caller of that module in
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
