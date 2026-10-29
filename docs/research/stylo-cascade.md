# Should nome adopt Stylo-style parallel style computation?

> **Superseded by D1056 and D1104–D1108** ([ROADMAP](../../ROADMAP.md)): the opening cascade-priority estimates and proposed S1–S4 sequence are historical. D1056 measured the cascade below the stopping threshold; later kin cascade sharing, grouped winners and selector buckets implemented the relevant work. See [scaling](scaling.md) and the later decision rows.

*Research note, kept from a read-only spike of 2026-10-12. The ROADMAP's
cascade-performance track (track CP) is the plan this note led to; measured
numbers land there and in the "Measurements" section at the end of this file.*

**Every figure about nome in sections 1-3 is an ESTIMATE made by reading the
code, not a measurement**, and is marked as such where it appears. Figures
about Stylo come from the cited sources. Line references are to the tree as of
`e0c2fa0e` and will drift.

**Short answer.** Don't adopt the parallel traversal yet. Do adopt Stylo's
single-threaded ideas, starting with a rule hash. nome's cascade has an
algorithmic problem that threads would only divide by the core count: every
element is matched against every rule of every sheet, with byte-level name
comparison. Fixing that first is a bigger win, works on wasm, and leaves
nothing to gate. The data model already suits parallelism (flat arenas, a
`Task` port, rule 3's submission-order merge). So design HK.6's cascade API
as "an element range in, arenas the range owns out" now, and turn on a
parallel runner later only if a profile on a named document still justifies it.

---

## 1. Where nome's style time likely goes

### What the code does (read, not measured)

The element pass is `cascadeAs`, still a host loop: Go `host/go/nome/document.go:2719`,
mirrored in the other three hosts. HK.6 is the item that moves it into kin.

- **Collect: every element × every sheet × every rule.** `cascade/cc-collect-as`
  (`kin/cascade.kin:212`) walks the whole rule tree of each sheet for each
  element. For each style rule, `best-spec` runs three checks on every member
  of the selector list:
  - `cc-member-pseudo`, a scan;
  - `sel-reach`, which calls `scan-compounds` and pushes into `bounds`;
  - `match-complex-as`, which calls `scan-compounds` again before matching
    starts from the rightmost compound.

  Nothing is bucketed: there is no rule hash, no rightmost-compound key, no
  ancestor filter. Selector matching is all `selectors.kin`. It has:
  - no interned atoms. `op-type` is a case-insensitive byte compare of the
    element's tag text against the selector token (`text-matches`).
    `op-class` scans the attributes for `class` byte by byte, then
    word-scans the value (`has-word`), on every test.
- **Sheet sizes.** The UA sheet alone is 10,192 bytes: 123 rules and about
  395 complex selectors (counted from `kin/uasheet.kin`'s bytes). The HTML
  hints sheet (`ua.HintsFill`), the list-attribute hints sheet (one rule per
  `<ol start>`/`<li value>`), and the author sheets all add to that.
  **Estimate: every element runs about 500+ selector tests before a single
  author rule.**
- **Winners: O(P × C) per element.** For each property `P` that any sheet
  declares, the host calls:
  - `cc-winner`, which scans all `C` candidates;
  - `cc-winner-in` three times (once per origin), each another full scan;
  - a loop over all candidates that calls `cc-winner-at` (another full scan)
    for each candidate of that property.

  The cost is roughly `P·C·4 + Σ_p c_p·C` cell reads per element. The UA
  sheet alone declares on the order of 100 properties.
- **The full cascade runs several times.** It runs:
  - after expansion (`document.go:502`);
  - again in the resolve phase whenever anything loaded (`:930`);
  - once per declared pseudo-element (`pseudoStyle` → `cascadeAs(d, code, …)`
    for `::before`, `::after` and `::marker`).

  Each pseudo pass **matches every rule against every element again**.
  Typical total: 3–5 full matching passes.
- Smaller things: Go allocates a new `port.NewCells()` per element per sheet
  (`bounds`) and per element (`cand`), and keeps `map[int32]int32` for
  wm/dir. The computed-value walk (`cv-specified`) is a hashed lookup plus an
  ancestor walk for inherited properties with no declaration. D1034's
  computed-text table already memoizes the hot inline reads.

### Back-of-envelope estimate (not measured; uncertainty roughly ±5×)

Assume a 100-page book with ~10k elements. Assume ~50–150 ns per rejected
selector test in generated code: three scans, ~20-argument calls, a bounds
check on every `cells-at`.

| Component | Work | Estimate |
|---|---|---|
| Collect | 500 tests × ~100 ns | ~50 µs per element per pass |
| Winners | ~100 props × ~25 candidates × ~5 scans ≈ 12k cell reads | ~10–30 µs per element per pass |
| Total per pass | ~60–80 µs × 10k elements | ~0.6–0.8 s |
| All passes | × 3–5 passes | **~2–4 s of style time** |

For comparison, a browser styles 10k elements in tens of milliseconds. So the
cascade is **plausibly a large share of total runtime**, probably the largest
single stage on element-heavy documents. Treat that as a hypothesis: no
end-to-end profile of a named document exists in the repo.
- `bench/` has only two micro-benchmarks: the cmap comparator and `throwcost`.
- `bb bench-tasks` measures images, not style.

The other candidates for "where the time goes" are text shaping and layout
fixpoint rounds. Neither has numbers either.

**The first deliverable is therefore a measurement**, not an optimisation.
SPEC §10 already requires "benchmarks … on named documents, checked into the
repo".

---

## 2. Stylo's techniques, separated and ranked for nome

What Stylo is, briefly. It is Servo's style system, shipped in Firefox 57
(Quantum CSS). Its parts:
- a parallel top-down DOM traversal on a rayon pool with work stealing;
- an adaptive start: it "start[s] out with simple sequential processing,
  until we arrive at a wide enough level in the DOM that the parallel
  traversal would parallelize it", processing nodes breadth-first "to keep
  similar traversal characteristics for the style sharing cache"
  (`style/driver.rs`);
- work units sized by the pref `layout.css.stylo-work-unit-size`;
- a thread-local LRU **style sharing cache** of 32 entries
  (`SHARING_CACHE_SIZE = 32`, `style/sharing/mod.rs`). A candidate must
  inherit the same parent style, match exactly the same rules (checked via
  "revalidation" selectors), and have the same inline style and hints;
- a **rule tree** (interned, ordered paths of matched rules);
- a thread-local **counting Bloom filter** of ancestor id/class/tag hashes:
  `KEY_SIZE = 12`, so 4096 counters. Its doc says "for a few hundred keys …
  false positive rates on the order of 0.25–4%" (`selectors/bloom.rs`);
- a **SelectorMap**: rules bucketed by id, class and local name;
- **invalidation** for restyles.

### Delivered speedups (cited)

- Bug 1366347, the parallel.rs rewrite (Bobby Holley): myspace styled in
  **17 ms sequential, 12 ms parallel before the rewrite, 3.5 ms after**. That
  is ~5×. Before the rewrite, coalescing cousins' children into one work unit
  meant "no meaningful parallelism until 64+ same-level cousins".
- Bug 1291355: per-thread jemalloc arenas took a Wikipedia case from
  **100 ms to 33 ms**, "on the order of the entire win expected from
  parallelism". Allocator contention alone ate the whole win.
- Bug 1431285: on an 18-core Xeon, gains "level off at around 6 threads", so
  the pool was capped at six.
- Mozilla's marketing says "up to 2 or 4 or even 18 times faster" and
  "linear speed-up". That is a ceiling, not a measurement.

**Lesson for nome:** the parallel win was ~3–5× on 4–6 cores, and only after
major engineering work on work units and allocators. Stylo's selector matching
was already hashed, Bloom-filtered and shared before any thread was added.

### Ranking: single-threaded wins first, by payoff ÷ cost

| # | Technique | Fit with arenas/kin | Payoff (est.) | Cost | Determinism risk |
|---|---|---|---|---|---|
| 1 | **Rule hash (SelectorMap)**: per sheet, bucket each complex selector by its rightmost compound's id / class / tag, or "universal/other". Collect only from the buckets the element's id, classes and tag hit, merged by **tree-order position** (D198: document order is the rule tree, not the arena index, so store a precomputed tree-order rank per rule and k-way merge sorted bucket lists). Includes `:where(x)`/`:is(x)` with one argument. | Excellent: build once per sheet into `Cells`, beside `rules`/`sels`. Pure kin. | **Very high**: turns E×R into E×(rules that could match). Expect ~5–20× less matching on UA-dominated documents. | Medium: ~400–700 kin lines plus tests, one extra arena argument in 4 hosts (or land inside HK.6). | Low: the candidate order must equal today's. `bb cascade`/`bb ua`/`bb identity` prove it. |
| 2 | **Integer name keys (cheap rejection)**: a per-document table of tag/id/class hashes per element, and a hash per selector token. Compare ints first, bytes only on a hit. | Excellent: hashing is integer arithmetic (four languages agree; `sv-bucket` already does this). | High; also a prerequisite for #1 and #4. | Low–medium. | Low: a hash only rejects, bytes still decide. |
| 3 | **Winners grouped by property**: one stable counting sort of candidates by property (stable, so row index = order of appearance survives). Answer overall / per-origin / per-layer in one pass per group, and skip properties with no candidates. | Excellent: kin, `cascade.kin`. | Medium–high. Removes the O(P·C·5) term. | Low: ~150 kin lines plus host loop. | **Medium**: style rows must come out in the same order as today, which is `props` order, or the bundle bytes change. Emit in `props` order by walking groups in that order. |
| 4 | **Match once, reuse across passes** (nome's own "rule tree"). (a) One collect computes per-element matches for *every* pseudo-element wanted, instead of a full re-match per `::before`/`::after`/`::marker`. (b) The resolve-phase re-cascade re-matches only sheets that are new. Match results are per sheet and independent, and candidates are already appended sheet by sheet. | Good: a per-element `(sheet, rule, spec, want)` match arena. | High for multi-pass documents (removes 2–4 of the 3–5 passes). | Medium. | Low–medium: appended order must match. |
| 5 | **Ancestor Bloom filter** for descendant/child combinators: a counting filter of 4096 cells pushed and popped during a document-order walk. Each selector precomputes up to 4 ancestor hashes and rejects before `match-from` climbs. | Good: a 4096-cell `Cells`, a depth stack, integer hashes. | Medium: depends on author sheets. The UA sheet is mostly simple selectors, so after #1 this matters only for descendant-heavy author CSS. | Medium. | Low: a filter only rejects. |
| 6 | **Style sharing cache**: reuse a sibling's candidate arena or match list when tag, classes, id-absence, attributes and inline style are equal and the parent shares too. Revalidate structural selectors (`:nth-*`, `:first-child`, sibling combinators, attribute selectors, `:has`) as Stylo does. | Workable. Style rows carry `el`, so sharing saves matching and winners but still copies rows. | Medium–high on prose (runs of `<p>`), and much smaller once #1–#4 land. | **High**: the correctness surface is the revalidation set, and a wrong hit is a silent wrong style. | Medium: needs mutation-tested fixtures that can tell a share from a match. |
| 7 | Stylo's rule tree as such (GC'd, shared nodes, restyle) | Poor: no restyle, no script, no GC'd graphs. | ~0 for one-shot documents. | High. | — |
| 8 | Invalidation / incremental restyle | N/A: SPEC §4, no script; the document doesn't change after the fixpoint. | 0. | — | — |

#1–#4 are all parallelism-independent, work identically on wasm, and need no
new gate.

---

## 3. What a parallel traversal would need

### nome's problem is easier than Stylo's

Stylo needs a *top-down* traversal because each element's computation needs
its parent's computed style. In nome:

- **Matching** (the expensive part) depends only on the immutable DOM and the
  sheets. It is a flat, embarrassingly parallel map over elements.
- The only top-down dependency in the element pass is the
  `writing-mode`/`direction` fold. It reads the parent's mode and runs between
  collect and winners. That is two properties, cheap to run as a sequential
  pass in document order.
- Inheritance happens later, in the computed-value walk, which is already
  separate.

So no work-stealing tree traversal is needed. The shape is:

1. **Parallel**: elements in contiguous document-order chunks (≈ cores × 2–4
   units, because the port spawns per unit and "grants no chunking", SPEC
   §6). Each chunk collects into its own candidate/match arenas.
2. **Serial**: the wm/dir fold in document order.
3. **Parallel**: winners per chunk into chunk-owned style rows.
4. **Merge** in submission order: concatenate the arenas, rebase indices,
   then `sv-index`.

This is exactly SPEC §6's rules 1–3, and serial and parallel produce the same
bytes by construction.

### What kin needs

Nothing in the language. `kin.lang` has no threads, atomics, closures or
shared mutable state (checked in `~/Projects/@3sln/kin/src/kin/lang.cljc`:
`ops`, `forms`, targets `:rust :java :csharp` plus `:go`), and SPEC §6 says
"the core never spawns … kin makes units NAMEABLE; the host submits them".
What kin must provide is a **range-shaped API**:
`cascade-range(lo, hi, …) → arenas that range owns`, plus a merge or rebase
function. HK.6 is moving `cascadeAs` into kin anyway, so designing its entry
point that way costs nothing now.

### Per-target cost

| Target | What it needs |
|---|---|
| Go | `port.TaskRun` (WaitGroup) exists. **No `recover`**: a `limit-breach` panic in a goroutine kills the process instead of unwinding to the caller. Must recover and rethrow the first breach by submission order. Package-level `installed` settings map: concurrent reads are safe only if nothing writes during a run. |
| Rust | `task_run` uses `std::thread::scope`, **one OS thread per unit**, which is fine for ~8–16 chunks. Settings are in a **`thread_local!` (`INSTALLED`, `port.rs:270`)**, so worker threads see no settings and would diverge silently. Must snapshot and install them per worker, or pass them explicitly. The `.expect("a task panicked")` replaces the breach message; it must resume the original panic payload. |
| Java / C# | `StructuredTaskScope` (still preview through recent JDKs) / TPL. Exceptions arrive wrapped (`ExecutionException`/`AggregateException`) and must be unwrapped so the breach text is identical across hosts. |
| wasm (`host/wasm`, Rust → wasm32) | D800 chose **no cargo, no wasm-bindgen**, one `rustc` call. Threads in wasm need atomics/bulk-memory target features, a rebuilt std (`-Zbuild-std`, nightly), shared memory, JS-spawned Web Workers (the wasm-bindgen-rayon pattern) and, in browsers, `SharedArrayBuffer` behind COOP/COEP cross-origin isolation. All of that contradicts D800. **So wasm uses the serial runner**, and the chunk/merge design makes that free and byte-identical. A later alternative: N wasm instances in N workers, each given a memcpy of the flat DOM and sheet arenas, cascading one chunk. That is feasible because the data is flat `Cells`, but it is heavy SDK work. |

### Determinism risks for the identity / driver gates

1. **Merge order.** If chunk outputs are merged in completion order, or index
   rebasing is wrong, bundle and PDF bytes differ. Rule 3 plus a
   `--serial` vs `--parallel` byte compare (SPEC §6's gate; not yet wired
   for the cascade) catches it.
2. **Hidden per-thread state.** The Rust thread-local settings are the
   concrete one found. Any future memo held in a host field (Go's
   `d.wmOf`/`d.utText` maps written inside the loop) becomes a data race.
3. **Breach reporting.** Which limit breach is reported, and with what text,
   must not depend on scheduling: take the first by submission order.
4. **Chunk-dependent caches.** A style sharing cache or Bloom filter scoped
   per chunk must be *exact*, so results cannot depend on chunk boundaries.
   A sharing bug would show up only in parallel mode and only on some
   machines. A chunk must also rebuild its Bloom filter from its first
   element's ancestor chain.
5. **Allocator contention** (Stylo's 100 → 33 ms jemalloc lesson). Go's GC
   and the JVM/CLR allocators may eat the win. This is measurable only on
   named documents.

### Cost estimate

Assuming HK.6 has already put the cascade in kin with a range API:

| Work | Size |
|---|---|
| kin merge/rebase | ~300 lines |
| Host submission plus panic/settings fixes | ~4 × 60–100 lines |
| A `--parallel` arm for `bb identity`/`bb driver` | — |
| Benchmark on named documents | — |

That is roughly 4–6 slices in this repo's cadence. The payoff is at most
~3–5× on the cascade's share of runtime (Stylo levelled off at ~6 threads),
zero on wasm, and less once #1–#4 shrink the cascade.

There is a related point for paged media. **Per-page emission is likely the
better parallel unit.** It is coarse, already a SPEC §6 candidate, and
independent of style.

---

## 4. Recommendation

- **Do now** (single-threaded, wasm-neutral):
  1. measure;
  2. rule hash plus integer name keys;
  3. property-grouped winners;
  4. one match pass shared by all pseudo-elements and by the resolve
     re-cascade.
- **Do with HK.6** (free enabler): shape the kin cascade as an element range
  writing arenas it owns, and keep all per-run state in passed `Cells`, not
  host fields.
- **Later, gated on numbers**: Bloom filter, style sharing cache, and the
  parallel element-range cascade through the existing `Task` port. Serial
  stays the default (SPEC §6) until a named-document benchmark records a win.
  wasm stays serial.
- **Never**: Stylo's top-down work-stealing traversal (nome's matching has no
  top-down dependency), its rule tree with GC and restyle, invalidation, or
  threads/atomics in kin itself.

### First step, sliced

- **S0 — Measure.** A Rust-only `bb bench-doc` like `bench-tasks`: library
  build, best of N, named documents checked in, for example a long prose book
  (~10k `<p>`) and a table- and list-heavy report. It prints per-stage time
  (expand cascade, resolve cascade, pseudo cascades, layout/fixpoint, text,
  emit) and, inside the cascade, collect vs winners. Record the numbers in
  ROADMAP. **Stop here if the cascade is under ~15%.**
- **S1 — Integer keys.** `selectors.kin` precomputes a hash per type, id and
  class token. A per-document element-key table holds the tag hash, id hash
  and class-hash list. `simple-matches` compares hashes before bytes. Gates:
  `bb cascade`, `bb ua`, `bb identity`, `bb limits`, plus mutation tests
  showing the hash path can reject.
- **S2 — Rule hash.**
  - Per sheet, a bucket arena built in `sheet/build`. Each member is keyed
    by its rightmost compound (id > class > tag > universal), with
    single-argument `:where`/`:is` unwrapped.
  - Store a tree-order rank per rule (D198) and keep buckets sorted by it.
  - `cc-collect-as` k-way merges the element's buckets, so the candidate row
    order equals today's.
  - Keep the old full walk as the fallback for anything unkeyable, and as a
    `sv-agree`-style law: the indexed collect equals the full collect on the
    whole `test/cascade` corpus.
- **S3 — Grouped winners**, emitting style rows in `props` order (byte-identical
  arena).
- **S4 — One match pass for all pseudo wants and for unchanged sheets.**
- **Re-measure after each slice and record the ratio.** Re-open the parallel
  question only after S4 + HK.6, and only with S0's numbers.

## Sources

- [Inside a super fast CSS engine: Quantum CSS (aka Stylo), Mozilla Hacks](https://hacks.mozilla.org/2017/08/inside-a-super-fast-css-engine-quantum-css-aka-stylo/)
- [Entering the Quantum Era, Mozilla Hacks](https://hacks.mozilla.org/2017/11/entering-the-quantum-era-how-firefox-got-fast-again-and-where-its-going-to-get-faster/)
- [Bug 1366347: stylo: Rewrite parallel.rs (17 / 12 / 3.5 ms)](https://bugzilla.mozilla.org/show_bug.cgi?id=1366347)
- [Bug 1291355: multiple jemalloc arenas (100 → 33 ms)](https://bugzilla.mozilla.org/show_bug.cgi?id=1291355)
- [Bug 1431285: cap stylo threads at six](https://bugzilla.mozilla.org/show_bug.cgi?id=1431285)
- [Bug 1331578: stylo slower than Gecko on TP5](https://bugzilla.mozilla.org/show_bug.cgi?id=1331578)
- [servo/stylo style/driver.rs](https://github.com/servo/stylo/blob/main/style/driver.rs), [style/parallel.rs](https://github.com/servo/stylo/blob/main/style/parallel.rs), [style/sharing/mod.rs](https://github.com/servo/stylo/blob/main/style/sharing/mod.rs), [selectors/bloom.rs](https://github.com/servo/stylo/blob/main/selectors/bloom.rs)
- nome: SPEC.md §6 (Concurrency), §7, §10; ROADMAP HK.6, D198, D800, D1034; `kin/cascade.kin`, `kin/selectors.kin`, `kin/computed.kin`, `host/go/nome/document.go:2695–2936`, `host/rust/src/port.rs:270–350`, `host/go/port/port.go:205–245`, `bench/README.md`.

## Measurements (track CP's S0, D1056)

`bb bench-doc [chapters] [runs]` measures a generated, deterministic book
(`kin/scripts/benchbook.py`: headings, paragraphs with inline markup, lists,
tables, quotes, figures; the UA sheet, a ~30-rule author sheet with classes,
descendant selectors, `::before`/`::after`/`::marker`, `:nth-child`; one
`@font-face`) through the Go host's public stages, with a CPU profile. Go
rather than the Rust-only harness section 4 proposed, because `go tool pprof`
gives the per-function attribution for free; the other three hosts were timed
end to end through `kin/scripts/driver build`'s binaries.

**Cumulative CPU share, Go host** (one run each, 2026-10-12, Apple silicon):

| Book | Elements | Total | Every cascade pass | of which collect | of which pseudo passes | Paint order (`pa-order`) |
|---|---|---|---|---|---|---|
| 3 chapters | 1197 | 4.5 s | 7.1% | 6.6% | 3.7% | 0.8 s |
| 6 chapters | 2380 | 21.4 s | 3.1% | 3.0% | 1.7% | 6.5 s |
| 12 chapters | 4740 | 127 s | 1.25% | 1.1% | 0.5% | 53 s |

**Wall-clock `--stage=render`, all four hosts:**

| Book | Go | Rust | C# | Java | Go `--stage=bundle` share | Rust `--stage=bundle` share |
|---|---|---|---|---|---|---|
| 3 chapters | 4406 ms | 2487 ms | 5183 ms | 3841 ms | 7.3% | 6.7% |
| 6 chapters | 21254 ms | 12056 ms | 17926 ms | 16507 ms | 3.0% | 2.6% |

(`--stage=bundle` is expand, resolve and marshal: an upper bound on the
element and resolve cascades, without the pseudo passes.)

**What it says.**

- The spike's per-element estimate was about right: ~250-300 µs an element
  over all passes, ~93% of it in the collect, about half of it in the three
  pseudo-element passes. Its *conclusion* was wrong: the cascade is linear
  and what follows it is not, so its share **falls** as the document grows.
- The time is in `Emit`'s paint order (`pa-order` via `pa-unit` and
  `pa-line-owner`) and display-list pages (`db-page`, `db-placement-of`), and
  in `Project`'s paragraph bands (`rd-para-bands`, `rd-box-parent`). The
  paint order grows ~8x per doubling of the document. A 30-chapter book
  (11.8k elements, no fonts) takes 173 s in the Go host.
- **So track CP stopped after S0.** S1-S4 stay the plan for the cascade once
  the later stages are linear; when that happens, S4 (one shared match pass,
  removing the pseudo passes' re-match) and S1 (rule buckets, shrinking the
  collect) are the two the profile says pay.

**After the super-linear stages were fixed** (D1057-D1061,
`docs/research/scaling.md`): the 12-chapter book went from 127 s to ~9 s, and
the cascade's share of it rose from 1.25% back to ~15% -- every pass together
is ~1.4 s of it, the text pass about half the rest. That is the share at which
S0 said S1-S4 pay, so they are worth revisiting next to the two causes
`scaling.md` still records (the projection loop's round count and the
break walk's per-page re-layout).
