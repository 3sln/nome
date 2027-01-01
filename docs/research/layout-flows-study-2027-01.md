# The two layout flows: keep the probes, or change the design? (2027-01)

A design study. No engine code changed. The question: fuzz hunts keep
finding documents where flow 0 (the sequential page path) and flow 1 (the
frame path, `fl-run`) settle on different fixpoints of the round map, and
each has been fixed by a frame-path probe that steers flow 1 to flow 0's
answer (D1967, D1994, D2001, D2041/D2042, D2067, D2075, D2076; (ao) open).
Is that sustainable?

Sources: SPEC 2.2.1 and the windows paragraphs of 2.0.4; the eager-windows
plan note §§15, 20, 22, 25, 32.4, 36.4, 59, 61, 63, 67, 70, 72, 73;
break-in-layout.md §§8.7-8.9 (D1471-D1490); stress-financial-2026-12.md
§§22-24; `kin/projloop.kin` (`pj-flow`, `pj-page-local`, the round loop),
`kin/round.kin` (the probes, `rd-bands-step-pages`, the page stepper),
`kin/footflow.kin` (`fl-run`), `kin/pull.kin` (the window cursor),
`kin/scripts/fuzz-known.txt`, `kin/scripts/flows-known.txt`. Measurements
in §3 are new, taken for this note (the Go arm, main 0d1dda046).

## 0. Summary and recommendation

**The divergence is the iteration order, nothing else.** Both flows iterate
one round map (text broken against the bands its layout gives back). Flow 0
iterates it in order: inside a round, page by page, it re-breaks the first
paragraph whose bands changed and lays the pages again from the page before
it (`pj-page-local`, D1471/D1676). That is Gauss-Seidel. Flow 1 re-breaks
every changed paragraph against the previous round's bands, a whole round
late. That is Jacobi. Where the map has two fixpoints, the two orders reach
different ones. Flow 0 with `pj-page-local-on` answering 0 gives flow 1's
bytes on (ao)'s cut, and the same rounds and text-pass counts as flow 1 on
the books (§3). D2037 found the same for (ad). Each probe is a hand-written
local Gauss-Seidel step for one configuration.

**Recommendation: (b′).** Give the frame path flow 0's page step by making
`pj-page-local` one driver over two page steppers: flow 0's
`rd-pages-open/step/close` + `rd-page-mark/unwind`, and a new
`fl-open/step/close` + `fl-mark/unwind` cut out of `fl-run`. Then the fit
order is shared code, and the flows agree by construction on which fixpoint
they pick. Agreement comes down to a per-page property: the two steppers lay
out a page alike. `bb eagerwin --flows` already checks that, and only 4
tracked inputs are listed as known differences (`flows-known.txt`, none
about floats). When it lands, the
probes are retired one at a time (about 560 lines of `round.kin`). (ao) and
every later find in its class are expected to pass without a probe.

Effort: **L overall** (five slices: M, M, M-L, M, S-M), with XL risk in the
frame path's refit (§4.2). **Interim, taken now as an engineering call:** no
new probe classes. A new flow-fixpoint find becomes a `repro` row tagged
"(b′)". (ao) stays a repro. Because the plan is L and reorders the
eager-windows work, it goes to the owner before B1 starts (§7).

If the owner declines (b′), the cheap fallback is (d4): take the page-local
fit off flow 0 and run the probes on both flows. The two flows then share
one iteration by construction, at about +0.2-3% instructions on the books.
The cost is flow 0's sequential answer in the classes no probe covers
(§4.4).

## 1. The two flows

| | Flow 0, the page path | Flow 1, the frame path |
|---|---|---|
| Entry | `rd-printed-break` (`nome.round`) | `fl-run` (`nome.footflow`, one 608-line function) |
| Chosen by | `pj-flow` = 0: no footnote, no declared `page`, no `:nth()`/`:blank` that needs page-by-page selection | `pj-flow` = 1; also **every block window** (`pl-named`) |
| Page geometry | one geometry, plus `:first`/`:left`/`:right` room (`pj-varying-block`, D1968) | a frame model per page geometry (`fg-layout-model`, D1654 slots, D1734 delta) |
| Footnotes, margin-box page kinds, page groups, named strings per page | no | yes (GCPM 2 parallel flow with per-page trials) |
| Inside a round | **page-local fit**: step a page, band its finished paragraphs, re-fit the first changed one (at most 4 a round), unwind to the page before it (`rd-page-unwind`, undo log D1490) | the whole page tree in one pass. No page step, no unwind. Bands derived after the round (`fg-bands`) |
| Across rounds | section reuse (`rd-segment-plan`: unchanged sections replayed) | every round a full `fl-run` |
| Cycles | `rd-bands-step-x`: D1069 pin, D1916 relax, D1975/D1993/D2067/D2075 waits (shared) | the same, plus the fixpoint probes (frame path only, `widths` non-empty) |
| Window machinery | none | page base `pbase` (D1918), page-end records, portable break token (`pl-token-push`, floats, page floats, notes, ahead), predecessor floats, page groups, split/folded pages (D1813), final text pass (D1743), pin naming (D2029), float-run reach (D2074) |

Why two exist: flow 0 is the original round loop. It got the page-local fit
(BA10c′, D1471-D1490) because it was cheap there. Flow 1 came in for GCPM
footnotes (page trials) and named pages (per-page geometry), which flow 0
cannot express. D1490 measured the page-local fit for flow 1 and left it
out. On realistic books, page references drive its rounds (rounds 1-3 each
change hundreds of them), so the fit could save only the fifth round (about
6%). That did not pay for cutting `fl-run` into steps (§8.9 there). Block
windows then went on flow 1 because D1818's machinery was that flow's
(§15.1 of the plan), and EW7 added page names, groups and tokens there.

So the production route (EW5 windows, which are flow 1) and a whole render
of a plain document (flow 0) use two flows. Windowed must equal whole byte
for byte, so the flows must agree: `bb eagerwin --flows` (D1917) and the
fuzz's whole-versus-window comparison check it.

Who runs what on the bench inputs:

- **Stock books** (`benchbook.py N`, `.aside` floats, no declared page): whole
  renders on flow 0, windows on flow 1. **This is the only bench class the
  divergence can touch.**
- **Realistic books** (`--realistic`, named pages, footnotes): flow 1 whole
  and windowed.
- **Ledgers** (`financial.py`, the cover's `page: cover`): flow 1 whole and
  windowed, or the EW2 byte route. They are tables with no floats: one
  layout, no band rounds, so no fixpoint choice. The 10k-75k-page figures
  (stress-financial §§22-24: 10,000 pages windowed Rust 266 MiB live / 129 s,
  whole 3,671 MiB; 75,758 pages EW2 Rust 1,461 MiB RSS / 905 s) are
  untouched by every option below except (c1).

## 2. Why probes do not converge

A probe (D1967 onward) notices, at a flow-1 fixpoint, a paragraph in a
configuration where the sequential pass would have put it elsewhere. It
hands the next round the rows the paragraph would have had there, and lets
the round map confirm or refuse. Each is **sound**: the loop still ends on a
fixpoint of the map, and if the guess is wrong the paragraph moves back.
None is **complete**: each names one configuration.

The classes so far, by what pushes the paragraph and which float makes the
late rows wrong:

| Probe | Push | Float relation |
|---|---|---|
| D1967 | widow refused | the next page's rows (split paragraph) |
| D1994 | pushed whole by widows | floats it left on the page before |
| D2001 | `break-inside: avoid` box pushed whole | its own float |
| D2042 | pushed whole by widows | its own float, anonymous block |
| D2067 (probe) | pushed whole by widows | an earlier sibling's deferred float |
| D2076 | pushed whole by widows | the rest of a float broken over the page before's end |
| (ao), open | pushed whole by widows | its own float **and** a broken float's rest |
| D1975, D1993, D2067 (wait), D2075 | cycle tie-breaks | relax/pin order within one step |

The space still open is at least the product of three lists:

- **Push causes:** widows, orphans, `break-inside: avoid`, `break-before/after:
  avoid`, monolithic atomics, table rows.
- **Float relations:** own, earlier sibling, deferred, broken rest, page float,
  ancestor's, nested, left and right together, `shape-outside`, `clear`.
- **Page context:** a geometry change at the page boundary, margin boxes.

(ao) is already a combination of two existing probes' conditions, and
combinations are what the hunts now find. Seed 131083 alone gave three
classes (D2075, D2076, (ao)). The hunts have not thinned out: 10717 and 48
(D1948's hunt), 106802 and 108527 (the 100k hunt), 120463 (two causes),
131083 (three). That is about one new class per 1,000-seed hunt on
float-plus-widows mixes, and one D-number each.

Probes also cost rounds. On the repros, flow 1 takes 6-9 rounds where flow 0
takes 3 (§3). A probe restarts the rounds count (D1967's `probe-base`), and
the 130k/131k hunts hit the rounds limit on 27 whole renders.

**Can the probes be folded into one rule?** The general rule is the one
flow 0 applies: for the first paragraph in order whose placement a
sequential pass would change, lay out from the start of the page before,
with that paragraph re-broken against the rows it meets there. Stating it
as a probe needs a trial layout of a page from a kept start: "what would
this page hold if P started here". That is a page stepper with a mark and
an unwind, (b′)'s first two slices. So the principled generalisation of (a)
*is* (b′). Without it, each probe approximates a one-page trial by a
geometric estimate (`rd-push-probe-y`, `rd-rows-saving`, `rd-widow-pushed`).
Those estimates are where the new classes slip through.

## 3. Measurements (new)

Go arm built from main 0d1dda046's `gen/go` (the `bb eagerwin` layout), one
render a process, `Expand/Resolve/Project/Emit`, US Letter as the gates'
medium. `/usr/bin/time -l` instructions retired and max RSS. Load 18-20 on
10 cores, so the wall times are noise and the instruction counts are the
measure. Flow 1 is forced with D1917's sheet (`@page nome-flows {} :root {
page: nome-flows }`). "flow 0, no fit" is the same build with
`PjPageLocalOn` answering 0 in a scratch copy of the generated Go. Probe:
`/private/tmp/claude-501/s/268018980778/scratchpad/flows-study/main.go`.

| Input | Run | Rounds | Text broken / replayed | Instr G | Max RSS MiB | PDF |
|---|---|---:|---:|---:|---:|---|
| book12 (96 pp) | flow 0 | 4 | 3,130 / 8,254 | 9.13 | 133.5 | `da7b8bd3` |
| book12 | flow 1 | 8 | 3,134 / 23,110 | 12.90 (+41%) | 142.9 | `da7b8bd3` |
| book12 | flow 0, no fit | 8 | 3,134 / 23,110 | 9.15 (+0.2%) | — | `da7b8bd3` |
| book48 (384 pp) | flow 0 | 4 | 12,448 / 32,960 | 34.02 | 300.0 | `24e6569b` |
| book48 | flow 1 | 10 | 12,462 / 115,970 | 54.81 (+61%) | 306.4 | `24e6569b` |
| book48 | flow 0, no fit | 10 | 12,462 / 115,970 | 35.04 (+3.0%) | — | `24e6569b` |
| realistic12 (101 pp) | flow 1 (its own) | 6 | 3,991 / 17,400 | 17.98 | 154.5 | — |

The repros (first 10 hex digits of the PDF's SHA-256):

| Input | flow 0 | flow 1 | flow 0, no fit |
|---|---|---|---|
| d2076/own-float-rest-131083 ((ao)) | 3 rounds `72277c7bda` | 4 `9385876052` | 4 `9385876052` |
| d2076/push-rest-131083 (D2076) | 3 `c34555f6d0` | 6 `c34555f6d0` | 4 `6b2bd5e184` |
| d2073/pin-flows-131083 (D2075) | 3 `57625f7d3e` | 8 `57625f7d3e` | 7 `57625f7d3e` |
| d2067/pin-then-relax-120463 | 3 `78c4398295` | 9 `78c4398295` | 6 `78c4398295` |
| d2067/push-past-deferred-120463 | 3 `0a1299ecea` | 6 `0a1299ecea` | 5 `bf945c4d23` |

What they show:

1. Without the fit, flow 0 *is* flow 1's iteration. It takes the same rounds
   and the same text-pass counts on both books, and gives flow 1's bytes on
   (ao). Where a probe exists (push-rest, push-past-deferred), flow 1 reaches
   flow 0's answer and flow 0 without the fit does not, because the probes
   are frame-path only.
2. Flow 1's extra cost is per round, not the number of rounds. Flow 0 with
   no fit runs as many rounds for +0.2-3% instructions, because
   `rd-segment-plan` replays unchanged sections. Flow 1 pays a full `fl-run`
   a round: +41% and +61% on the books.
3. Memory differs little (+2-7% RSS for flow 1 on the books). Memory is what
   the windows buy, not the flow.

## 4. The options

### 4.1 (a) Keep the probes

- **Guarantee:** checked, never by construction. Each probe is sound and
  specific. Agreement rests on `--flows` (tracked inputs) and the fuzz
  (generated inputs), and the fuzz keeps finding classes (§2).
- **Performance/memory:** today's. Flow 1 on float books costs +41-61%
  instructions against flow 0. Probes add rounds and rounds-limit hits.
  Ledgers are unaffected.
- **Effort:** S a class, open-ended. Seven classes in about a week of
  D-numbers. Each adds 30-120 lines to `round.kin` (about 560 so far), an
  engine row, a `fixed` fuzz row and mutants. Later probes are combinations
  of earlier ones' conditions, so their interactions grow too (D1967's one
  probe a run, `probe-base`).
- **Migration risk:** none per probe (frame path only, 0 inventory changes
  each time). The risk is cumulative: more rounds, and probe interplay that
  no gate enumerates.
- **Verdict:** fine as a stopgap. It is not a design, and its principled
  form is (b′).

### 4.2 (b′) One page-local driver over two page steppers (recommended)

What changes:

1. **`fl-run` into steps.** `fl-open` / `fl-step` (one page, footnote trials
   and all) / `fl-close`. Its loop state goes into a state arena, as
   `rd-pages-open` keeps `pst`. D1490 counted about 25 scalars and 30
   arenas: per node (`cursor`, `fstate`), per box (`tokens`,
   `current-tokens`, `ntokens`, the progress extents, the track
   continuations), per page (`pages`, `pframes`, `pbudget`, `palt`,
   `pnames`, `pused`, `pgroups`, the notes' arenas). This is a pure
   refactor: every flow-1 byte unchanged.
2. **`fl-mark` / `fl-unwind`.** Per-page arenas are truncated to the mark. The
   per-node and per-box cells go through an undo log, as `rd-tok-put` does
   for flow 0 (D1490). The geometry slot in use and the lent frame
   (`fg-frame-lend`) go into the mark. A debug build compares a full copy
   with every unwind, as D1490's check did.
3. **Per-page bands and the refit on the frame.** `fg-bands` over one page's
   placements, in the frame model's coordinates. `tp-refit-in` on flow 1:
   flow 1's text pass runs in mode 1 because `fl-bind` reads the packed
   `texts`/`runs` every round, so a refit paragraph must be re-packed in
   place, or the fit must read unpacked rows. This is the slice with XL
   risk. `tp-refit-can` stays the gate: a paragraph the refit cannot serve
   falls back to the whole-round rules, as on flow 0.
4. **One driver.** `pj-page-local` takes a stepper (flow 0's or flow 1's),
   behind a flag `pj-page-local-frame-on`. Pins page by page, the D1764
   relaxation, one paragraph at a time, at most four a round, unwind to the
   page before: all one copy of the code. The whole-round cycle rules
   (`rd-bands-step-x` and its waits) are already shared.
5. **Retire the probes.** Turn them off one at a time with the flag on. Each
   `fixed` fuzz row and engine row must stay green. Then delete them: about
   560 lines (`rd-widow-probes`/`-apply`, `rd-push-probe-y`/`-rows`,
   `rd-avoid-probe-drops`, `rd-widow-probe-bands`, `rd-push-owner`,
   `rd-widow-pushed`, `rd-deferred-past`, `rd-floats-continued-*`,
   `rd-rows-saving`, `rd-holds-float-on`, and their call sites in the
   round loop). Probes that still fire with the fit on are a finding: a
   case the fit does not serve on either flow.

- **Guarantee:** by construction for the fixpoint *choice*: one driver, one
  order, fed the same placements. What is left is checked, and it is
  per-page and local. The two steppers must lay out a page alike given the
  same start and the same rows. `--flows` checks that today: every tracked
  input, ledger and book equal but the 4 in `flows-known.txt` (3 line
  clamps' font subsets and the root margin page, nothing about floats). A per-page property can be fuzzed directly:
  compare the two steppers page by page, with no global dynamics. Windows
  run flow 1, now with the fit, so windowed and whole of a plain document
  share the iteration. The window-only classes (cuts, tokens, pins across a
  cut) stay as they are, checked by `--loop`.
- **Performance:** flow 1's rounds on float books drop to flow 0's (book48:
  10 to about 4). Each round is still a full `fl-run`, plus the fit's page
  re-lays. Estimate: up to about half of flow 1's projection time on
  declared-page stock books, and the D1490 ceiling (about 6%) on realistic
  books, whose rounds page references drive. Block windows with floats get
  the same per window. Ledgers are unchanged: one layout, and the fit only
  runs from round 1 where the refit can serve. **Memory:** one undo log and
  one mark per kept page start. D1490 made that small on flow 0. No change
  to the windows' peaks.
- **Effort:** B1 M, B2 M, B3 M-L, B4 M, B5 S-M. L in all, in four hosts at
  the byte bar.
- **Migration risk:**
  - B1-B3 change no bytes (unwired). B4 changes flow-1 documents whose Jacobi
    fixpoint differs from the fit's. D1475 turned the fit on for flow 0 with
    0 of the inventory changed. D1916 changed 1 (driver/render/doc.html's
    cycling paragraph). **Expect 0-3 of 1,916 changed.**
  - The realistic books' rounds may fall with their bytes unchanged. Fuzz
    `fixed` rows stay green, and (ao) should turn green.
  - Gates: engine, unit (three languages), identity, limits (a `kin` change),
    floats, footnote, fragassert, driver, harnesses, every `eagerwin --loop`
    group, `--flows`, `--fuzz`, bg-stream, bglazy, tables, the inventory.
  - Hazards:
    - footnote trials (`fl-policy-trial`) unwound across pages must restore
      the note queue and `cursor`/`fstate`;
    - a geometry-slot swap (`fl-geo-slots`) between the mark and the
      unwind;
    - the lent source (`fg-frame-lend`) while a refit writes lines;
    - a window's replay start (`pbase`): never unwind before the anchor's
      page;
    - the folded/split flow (D1813) is one-layout only and so never meets
      the fit, but a law should pin that.

### 4.3 (c) Drop one flow

**(c1) Everything on flow 0.** Flow 0 would need footnotes with page trials,
per-page geometry, `:nth()`/`:blank` selection, page groups and named
strings per page, and all of the window machinery in §1's table. That is
(b′) from the other side with more to move: XL+. Guarantee by construction.
The ledgers' and realistic books' whole route is rebuilt, so the migration
risk is the highest of all options, over every footnote and named-page
input.

**(c2) Everything on flow 1** (`pj-flow` answers 1):

- **Guarantee:** by construction for windowed equal to whole. One flow, so
  `--flows` has nothing to compare.
- **What it loses:** the sequential answer wherever no probe covers the
  case. That includes (ao) and every later class, now silently on every
  document. D2041 ruled the sequential answer right (CSS 2.1 9.5.1,
  css-break-3 4.4), so this downgrades compliance, against the project's
  rule.
- **Also lost:** `rd-margin-page` (root-margin-001-print truncates its
  margin), and line clamps' font subsets change.
- **Performance:** +41% and +61% instructions on book12 and book48 (§3),
  +2-7% RSS. Ledgers are unchanged (flow 1 already).
- **Effort:** S to switch, M to delete flow 0's page path. The probes stay.
- **Migration risk:** at least the 4 flows-known inputs change. The whole
  inventory moves onto `fl-run`'s per-round cost. The eager windows gain
  nothing they lack today.

Neither is recommended. (c1) is the most work for the same end state as
(b′). (c2) buys identity by giving up correctness and speed.

**Could windows and production run on flow 0 alone, or on flow 1 alone with
flow 0's semantics?**

- *Flow 0 alone:* only by building the window machinery into the page path,
  and footnote or named-page documents would still need flow 1 (§4.4, d1).
- *Flow 1 alone with flow 0's semantics:* that is exactly (b′).

### 4.4 (d) Other options

**(d1) A window takes its document's flow.** Build block windows on flow 0
too (tokens, float state, page base, predecessor floats, pin naming,
float-run reach, the final text pass and folding), so a plain document is
flow 0 whole and windowed.

- **Guarantee:** by construction for production against whole. But a no-op
  `@page` declaration still changes a float layout on flow 1 (realistic
  books), a flow-1 correctness bug left open.
- **Effort:** M-L.
- **Risk:** it doubles the window machinery, the area the fuzz finds the
  most bugs in, across two steppers. Rejected.

**(d2) Decline the windows where the flows could differ.** A census or loop
reason for a flow-0 document with floats and rule 3 > 1 (undoing D1908's
lift for flow 0), or a window decline when a probe, pin or relaxation fires.

- **Guarantee:** the first form is by construction (such documents render
  whole, on flow 0). The second is heuristic: (ao) settles with no pin and
  no probe.
- **Cost:** stock books lose windows (book96 whole 231 MiB live against 56.5
  windowed on Rust, plan §22.3). `--loop` requires book/192 to window.
- **Effort:** S. Rejected as a policy. It is a valid emergency brake if a
  production document is ever hit.

**(d3) One stepper.** After (b′), make `fl-step` serve plain documents too and
retire `rd-printed-break`. That needs section reuse (`rd-segment-plan`)
ported to the frame path first, or plain books keep the +41-61% of §3.

- **Guarantee:** full by construction (one layout path).
- **Effort:** L after (b′).
- **Verdict:** a possible B6, judged on the numbers after B4. Not part of
  the plan.

**(d4) Take the fit off flow 0 and run the probes on both flows.** The two
flows then share the Jacobi iteration, the probes and the cycle rules.

- **Guarantee:** by construction for the choice, as (b′).
- **Cost:** +0.2% and +3.0% instructions on book12 and book48 (§3), rounds 4
  to 8-10. D1475's gains on colbook12 and gridbook12 (−17%, −31% then) are
  to be re-measured.
- **Correctness:** flow 0 loses its sequential answer wherever no probe
  covers the case, as (c2) but without the speed loss.
- **Effort:** S-M. The probes are gated on `widths` non-empty and read frame
  budgets, so they need flow-0 inputs.
- **Migration risk:** expect 0-few of the inventory changed (D1475 had 0 in
  the other direction, before any probe existed). The rounds limit is
  reached more often.
- **Verdict:** the fallback if (b′) is declined. It stops the byte-identity
  failures cheaply. It does not stop the probe treadmill: a new class then
  shows as a non-sequential answer, not a failed gate.

### 4.5 Side by side

| Option | Fixpoint choice agrees | Sequential answer | Perf on float books | Ledgers | Effort | Inventory change |
|---|---|---|---|---|---|---|
| (a) probes | checked (fuzz finds more) | where a probe covers | today's (flow 1 +41-61%) | = | S each, open-ended | 0 each |
| **(b′) shared driver** | **by construction** | **both flows** | flow 1 rounds 10 to about 4 | = | **L** | 0-3 |
| (c1) flow 0 only | by construction | yes | flow 0's | rebuilt | XL+ | high |
| (c2) flow 1 only | by construction (one flow) | where a probe covers | +41-61% | = | S-M | at least 4 |
| (d1) window follows document | by construction for production | flow 0 only | = | = | M-L | 0 |
| (d2) decline | by construction (no windows there) | flow 0 only | = | = | S | 0 (windows lost) |
| (d4) no fit, probes on both | by construction | where a probe covers | +0.2-3% | = | S-M | 0-few |

## 5. The staged plan

| Stage | Content | Size | Bytes | Gates |
|---|---|---|---|---|
| S0 (now) | Freeze: no new probe classes. Flow-fixpoint finds become `repro` rows tagged "(b′)", and (ao) stays one. A probe is still taken only if a tracked input or a realistic book hits its class. | S | 0 | — |
| B1 | `fl-run` as `fl-open`/`fl-step`/`fl-close` over a state arena. `fl-run` becomes the loop over them. | M | 0 (refactor) | engine, unit ×3, identity, limits, footnote, floats, driver, harnesses, `--loop` ×8, `--flows`, bg-stream, bglazy, inventory 0 |
| B2 | `fl-mark`/`fl-unwind`: truncation plus the undo log (reusing `rd-tok-put`'s). A debug-build oracle: full copy against unwind on every tracked input and the books. | M | 0 (unwired) | as B1, plus the oracle run |
| B3 | Per-page `fg-bands`. `tp-refit-in` on flow 1 (re-pack in place, or unpacked rows for the refit paragraph). Laws for both. | M-L | 0 (unwired) | unit, limits, engine |
| B4 | `pj-page-local` over a stepper. `pj-page-local-frame-on` on. Measure the rounds and instructions on book/realistic/declared-page books. | M | 0-3 of 1,916 expected | all of B1, `--fuzz` (every `fixed` row), fragassert, tables; the inventory rebaselined once if it changes |
| B5 | Probes off one at a time, each through `--flows`, `--fuzz` and the engine rows. Then delete them and rewrite SPEC 2.2.1's probe paragraphs as one sentence: both flows fit page by page. | S-M | 0 | as B4 |
| (B6) | Optional, judged after B4: one stepper (d3), needing section reuse on the frame path first. | L | — | — |

Mutants for B4/B5, by the project's norm:

- the frame stepper's fit off: the (ao) row and the D1916 row must go red;
- refit against stale rows: two paragraphs at once, D1676's bug;
- unwind one page short.

## 6. Risks

- **B3's refit on the frame.** Flow 1 packs `texts`/`runs` for `fl-bind`, and
  the frame model breaks lines at page geometries that `fg-adjust`/
  `fg-windows` re-window. If a refit cannot be made exact there, B4 is
  limited to pages of the nominal geometry (no named-page width change
  between the mark and the page), with the whole-round rules elsewhere.
  That is still by construction for every document `--flows` compares,
  since the declared-page copy has one geometry.
- **Footnote trials and unwind.** The note queue, `cursor` and `fstate` are
  per-node state that the trials write on every page. B2's oracle is the
  check.
- **Windows.** The fit must not unwind past the page a window's anchor
  replays from. `--loop` and the fuzz at 1- and 2-page windows cover it.
- **Cost on realistic books.** The fit's page re-lays on `fl-run` cost more
  than on flow 0. If B4 measures a loss on realistic books (rounds driven by
  page references, D1490), gate the fit on band-driven rounds only (as
  `tp-refit-can` gates it now). Identity must not depend on that gate, so it
  has to be a function of the document, as `pj-flow` is.
- **Schedule.** (b′) competes with the eager-windows plan's remaining slices
  for sessions. S0's freeze means the fuzz's flow-fixpoint finds wait as
  repro rows. Meanwhile a plain float document above the window threshold
  can get flow 1's fixpoint on the production route: a valid but
  non-sequential line choice, and a breach of windowed = whole for that
  document.

## 7. Decision record

By the owner's rule ("engineering calls are mine": the agent decides
technical trade-offs, logs them and reports; it asks on scope and product):

- **S0 (the probe freeze) is taken as an engineering call.** It changes no
  bytes and no scope.
- **(b′) is an L-sized redesign of the frame path.** It reorders the plan's
  work and accepts a temporary identity gap for fuzz-only documents, so it
  **goes to the owner before B1.** If they prefer not to, the fallback is
  (d4) (S-M), with the compliance cost stated in §4.4.
- No ROADMAP row is added by this note. The coordinator logs the decision
  row when the owner answers.

## 8. Reproduce

```
W=/private/tmp/.../flows-study/build   # gen/go + host/go as kin/scripts/eagerwin lays them out
cp main.go $W && (cd $W && go build -o ../flowprobe .)
python3 kin/scripts/benchbook.py 48 > book48.html
/usr/bin/time -l ./flowprobe book48.html test flow0   # or flow1 (D1917's sheet)
# "no fit": a copy of the build with projloop.PjPageLocalOn returning 0
```

The probe (`main.go`, about 60 lines of Go over the public `Expand`/
`Resolve`/`Project`/`Emit` API, printing rounds, pins, relaxations, text
counts and the PDF's SHA-256) is in the session's scratch directory. It is
throwaway, and this section is enough to rebuild it.
