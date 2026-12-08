# Per-page parallelism: where the time goes, the executor seam, Wasm threads (D1465)

*Design spike, 2026-12-02, on main `32e9ca2d` (D1460). The owner decided on
2026-12-03: "Yes to per-page parallelism. To make it work in kin the host
probably needs to supply a thread pool. And we need to design a system/seam
that could feasibly work with the Wasm threads system, with shared memory and
each thread a separate worker." The goal is to compete with Chromium's print
pipeline on wall-clock time. No code landed: a prototype ran on a scratch copy
of the generated Go (§6). Raw numbers and the prototype diff are in
[data/d1465/](data/d1465/).*

**Verdict.** Per-page parallelism after pagination is worth building, but on
its own it cannot win on wall-clock time. Paint plus PDF emission is only
14–15% of a stock book's CPU, and 8% of a realistic one's. Even with
unlimited threads, parallelizing every page job after pagination makes a
book at most **1.17x** faster (Amdahl). The time is in the projection: the
text pass (31–33%), the style and box-tree tables (about 25%) and layout
(8–15%). The seam below therefore runs **any** independent kin job, not only
page jobs. The slices start with the page jobs because they are the easiest
to prove byte-identical. The step that changes the result is the text pass
per paragraph (PP4), and then speculative layout per chapter (PP6), which
BA10's page-local loop (D1460) makes possible. With PP1–PP4, a book reaches
about **1.9x at 8 threads**. Against Rust's ~1.9 s for book48 that is about
1.0 s, below Chrome's ~1.2 s full job. PP6 raises the ceiling again.

---

## 1. Where the time goes

**Method.** A Go harness, `scratchpad`-built from main's `gen/go` and
`host/go`, ran each workload through the public stages
(`Expand`/`Resolve`/`Project`/`Emit`). It took the process CPU time of each
stage with `getrusage` and a `pprof` CPU profile over the run. The shares are
cumulative pprof samples (inclusive time) of all samples, so the collector's
background workers are in the denominator. The machine's load was 26–32 on 10
cores throughout, so wall times are not usable, and only CPU and sample
shares are reported. The harness is
[data/d1465/stagesgo.go](data/d1465/stagesgo.go) and the profiles' `-top`
output is in [data/d1465/profiles.txt](data/d1465/profiles.txt).

Stage CPU (Go, seconds, median of the reps):

| Workload | Pages | Expand | Resolve | Project | Emit | Total |
|---|---:|---:|---:|---:|---:|---:|
| book48 | 384 | 0.15 | 0.02 | 2.06–2.28 | 0.67–0.87 | 2.9–3.1 |
| book192 | 1536 | 0.82 | 0.07 | 10.55 | 3.88 | 15.3 |
| realistic48 | 394 | 0.16 | 0.03 | 6.56 | 1.03 | 7.77 |

Phases as shares of all samples:

| Phase | Where | book48 | book192 | realistic48 | Per page after pagination? |
|---|---|---:|---:|---:|---|
| Parse and expansion | `Expand` | 4.6% | 4.6% | 1.2% | no: whole document, before style |
| Cascade | `cascade` (all passes) | 2.7% | 3.1% | 0.5% | no: per element |
| Style tables, box tree, generated content, layout facts | `used`, `BoxTree`, `Generated`, `LayoutFacts` (overlapping) | ~25% | ~27% | ~16% | no: per element and per box, element ranges are independent |
| Text pass, every round | `tp-text-pass-inc-changes` | 31.6% | 33.2% | 31.9% | no: per paragraph, before breaks, so independent of pagination |
| Layout and pagination, every round | `rd-printed-frags-reusing` (8.0/6.6), `bl-layout` (7.5/6.1), `fl-run` (realistic 18.3) | ~15% | ~13% | ~23% | **no**: page *n+1* starts at page *n*'s break |
| Paint inputs | `paintInputs` (`ep-table-paint-inputs`) | 7.0% | 7.9% | 3.7% | no: per box, ranges are independent |
| Page tapes (display lists) | `ep-tagged-page-tape` | 7.8% | 7.0% | 3.0% | **yes** |
| Content-stream operators | `pd-colour-ops` | 0.7% | 0.6% | <0.5% | **yes**, except resource names (§4, H1) |
| Page deflate | `ep-page-stream` → `dz-zlib` | 5.8% | 5.2% | 4.3% | **yes**, purely |
| The rest of the page loop (alphas, glyph sets, SVG lowering) | `ep-pages-colour` remainder | ~0.3% | ~0.9% | ~0.3% | ordered merge |
| Fonts, annotations, outline, writer | `ef-file-sheeted` | 2.1% | 2.0% | 1.1% | per face: font subsetting is independent per face |

Three things stand out:

1. **The page loop is small.** All of `ep-pages-colour` is 14.6% (book48),
   13.7% (book192) and 7.6% (realistic48). Producing the operators is under
   1%. The loop's cost is building the display list (the tape) and deflating
   it.
2. **The biggest independent unit is the paragraph, not the page.** The text
   pass shapes and breaks each paragraph at a known width. It runs before
   pagination, and nothing in it depends on another paragraph's result,
   apart from the exceptions in §4 H2. It is a third of every workload.
3. **Layout is the truly serial part**, and it is smaller than it looks:
   13–23% across all of its rounds, and BA10 removes most of the extra
   rounds (D1460: −15% books, −20 to −28% realistic).

### 1.1 Amdahl per workload

`S(N) = 1 / ((1 − p) + p/N)`. Each tier includes the ones above it.

| Tier | What runs in parallel | p book48 | 2 | 4 | 8 | 16 | ∞ |
|---|---|---:|---:|---:|---:|---:|---:|
| T1 | page deflate | 5.8% | 1.03 | 1.05 | 1.05 | 1.06 | 1.06 |
| T2 | the whole page job (tape, ops, deflate) | 14.6% | 1.08 | 1.12 | 1.15 | 1.16 | 1.17 |
| T3 | + paint inputs by box range | 21.6% | 1.12 | 1.19 | 1.23 | 1.25 | 1.28 |
| T4 | + text pass by paragraph | 53.2% | 1.36 | 1.66 | 1.87 | 2.00 | 2.14 |
| T5 | + style and box tables by element range (~25%) | ~78% | 1.64 | 2.40 | 3.15 | 3.71 | 4.5 |
| T6 | + layout by chapter (speculative, PP6; ~70% of layout after BA10) | ~85% | 1.74 | 2.76 | 3.90 | 4.92 | 6.7 |

| Tier | p book192 | 2 | 4 | 8 | 16 | p realistic48 | 2 | 4 | 8 | 16 |
|---|---:|---:|---:|---:|---:|---:|---:|---:|---:|---:|
| T1 | 5.2% | 1.03 | 1.04 | 1.05 | 1.05 | 4.3% | 1.02 | 1.03 | 1.04 | 1.04 |
| T2 | 13.7% | 1.07 | 1.11 | 1.14 | 1.15 | 7.6% | 1.04 | 1.06 | 1.07 | 1.08 |
| T3 | 21.6% | 1.12 | 1.19 | 1.23 | 1.25 | 11.3% | 1.06 | 1.09 | 1.11 | 1.12 |
| T4 | 54.7% | 1.38 | 1.70 | 1.92 | 2.05 | 43.2% | 1.28 | 1.48 | 1.61 | 1.68 |

T5 and T6 are estimates. Their shares come from the same profiles, but
nothing has been built to measure them. Realistic books gain less: `fl-run`
(the frame path for named pages and footnotes, 18%) is serial today, and
only BA10c′'s page-local loop on that path opens it to speculation.
(D1504, §13: after BA10 and PP4, T6's page-path layout measured at most
8.5% of book48's and 9.8% of book192's wall time at 8 threads, before any
cost of its own, so it was not built.)

**Small documents** (invoices, letters, mixed-200) are 1–3 pages long. They
have nothing to split, and a fork/join costs more than a page of work (SPEC
§6 "a unit must be coarser than the port's own cost"). For them the answer
is already shipped. D1200 lets independent engines render concurrently with
no global lock, so a service runs N documents on N threads. Per-page
parallelism is for long documents. The executor must stay serial below a
size threshold that kin decides from the units' sizes, never from the thread
count (§3.2).

### 1.2 What this means against Chromium

Chrome's print job for book48 is about 1.13–1.22 CPU-s for the whole job
(path-to-10x §0 correction 1). Its layout and paint run on one renderer main
thread. nome's Rust host is about 1.9 CPU-s on book48 (checkpoint 6: 18.9 G
instructions, 204 pages/s) and Go is about 3.0 CPU-s. At 8 threads, T4
brings Rust to about 1.0 s of wall-clock time and T5 to about 0.6 s. Both
need BA10 and checkpoint 6's single-thread work to hold, because Amdahl
multiplies whatever serial time remains.

---

## 2. The seam: a host-supplied executor on the config

### 2.1 The shape: a fixed parallel-for, not submit and join

```
executor.run(n, job)    // calls job(i) exactly once for every i in [0, n),
                        // on any threads, in any order, and returns when
                        // all have returned. A failure is re-raised after
                        // all have finished: the failure with the LOWEST i.
```

Why a parallel-for over `n` and not a general submit/join:

- **SPEC §6's rule 3 becomes structural.** Every unit writes only its own
  output slot `i`, and the merge reads slots in index order. The executor
  cannot see the results, so it cannot reorder them.
- **It is the only shape a Wasm worker pool can run without closures
  crossing threads.** A unit is `(job, i)`, where `job` is an address in
  shared memory. Workers claim `i` with one atomic add. No closure,
  continuation or message crosses the thread boundary.
- **It is the only shape C can state in one function pointer.**
- **Nested parallelism is not needed.** Every candidate unit in §1 is one
  level: pages, paragraphs, boxes, faces, chapters. A job that calls `run`
  again is run serially inside the worker, which is always correct.

Today's `Task` port (`TaskRun`/`task_run`/`taskRun`, one image-decoding
caller, selected by `NOME_TASKS=parallel`) has the same contract, but it
starts **one goroutine or OS thread per unit**, unbounded. 1,536 pages would
mean 1,536 OS threads, because each Go unit also locks its thread to enter
D1200's execution frame. The executor replaces this: a fixed number of
workers, each pulling indices from an atomic counter. Each worker enters its
execution frame **once per `run`**, not once per unit. `TaskRun` stays as
the serial/parallel reference over the executor, so `bb repeat` and
`bb bench-tasks` keep working.

### 2.2 Per language

| Host | Port on the config | Serial default | Stock parallel executor | Embedder adapters |
|---|---|---|---|---|
| Go | `type Executor func(n int, job func(i int))`; `cfg.Executor(e)` | a `for` loop | `nome.Workers(k)`: k goroutines, `atomic.Int32` counter, `sync.WaitGroup`; each worker `LockOSThread`s and `Enter`s the engine's snapshot once | any pool: wrap `errgroup.SetLimit` |
| Rust (and C, C++, pod, CLI) | `pub trait Executor: Send + Sync { fn run(&self, n: usize, job: &(dyn Fn(usize) + Sync)); }`; `cfg.executor(Arc<dyn Executor>)` | `SerialExecutor` | `ThreadsExecutor { threads }`: `std::thread::scope`, k workers, `AtomicUsize`. No crate | three lines for rayon in the embedder's code: `pool.install(\|\| (0..n).into_par_iter().for_each(job))`. nome does not depend on rayon |
| Java | `interface Executor { void run(int n, IntConsumer job); }`; `config.executor(e)` | a loop | `Executors.workers(k)` over a `ForkJoinPool(k)`: k tasks pulling from an `AtomicInteger` | `Executor.of(ExecutorService)` |
| C# | `public delegate void Executor(int n, Action<int> job)`; `config.Executor(e)` | a loop | `Parallel.For(0, n, new ParallelOptions { MaxDegreeOfParallelism = k }, job)` | any `TaskScheduler` through `ParallelOptions` |
| C | `typedef void (*nome_job)(void *job_ctx, int32_t i);` `typedef void (*nome_executor)(void *user, int32_t n, nome_job job, void *job_ctx);` `nome_config_executor(cfg, fn, user)` | `NULL`, a loop | `nome_config_threads(cfg, k)` (the Rust stock executor) | the embedder's pool calls `job(job_ctx, i)` for each `i`; nome catches a Rust panic per unit before it crosses the FFI and re-raises it after the join |
| C++ | `nome::Config::executor(std::function<void(int, const std::function<void(int)>&)>)` | | `threads(k)` | e.g. TBB `parallel_for` |
| CLI / pod | `--threads N` (0 = serial, the default) | | stock executor | |
| JS / Wasm | `load(url, { threads: k })` | the import-free serial module | §3.3 | |

**A worker inherits its caller's configuration.** In Rust, Java and C# the
settings and limits are thread-local installs (SPEC §5.5). In Go they live in
D1200's frames. Before its first unit, a stock worker copies the caller's
install, as `task_run` and `TaskRun` already do. An embedder's own executor
gets the same treatment, because nome wraps `job` before handing it over: the
wrapper installs the caller's snapshot on whatever thread runs it, then
restores. The embedder never sees settings.

**The serial default is the reference.** As SPEC §6 requires, the default
stays serial until a benchmark on a real document says otherwise. The gate is
the existing serial/parallel comparison (`bb repeat`'s `NOME_TASKS=parallel`
arm), extended to the inventory (§5).

### 2.3 How kin says "these N jobs are independent"

Kin never spawns and holds no closures (SPEC §6), so it needs three things:

1. **A named job function**: a top-level `defn` whose parameters are the unit
   index, read-only inputs (no `^:mut`) and one owned output arena.
2. **A call that names it**: `(par-each n job-fn ro-arg… outs)`. Here `outs`
   is a fresh per-unit output set (a `Blobs`-like array of arenas), so a
   unit can write only its own slot.
3. **A merge, written as ordinary kin after the call**, that reads `outs` in
   index order. Renumbering, offset rebasing and first-seen de-duplication
   are all done here, serially and deterministically.

**Until kin has `par-each`**, nome can write each job's trampoline as a host
port form. For example, `(zlib-each raw spans outs)` runs `dz-zlib` over N
ranges, and its body in each host is `executor.run(n, i -> DzZlib(...))`.
That costs four host functions per job kind, but it needs no kin change and
proves the seam. §7 has the proposal for `par-each` as a kin form. It would
generate exactly these trampolines and check the purity rules at compile
time.

---

## 3. Memory model

### 3.1 What a job reads and writes

| Job | Reads (shared, immutable during the run) | Writes (its own) | Merge (serial, index order) |
|---|---|---|---|
| page deflate (PP1) | the page's raw operator bytes | its zlib stream | append to `streams`; push the `pindex` entries |
| page job (PP2) | the paint inputs (`steps`, `colours`, `borders`, `radii`, `images`, `lattice`, `index`), the projection (`placed`, `windows`, `frags`, `texts`, `runs`), `geo`, the face table, the prepared SVG, the job's `xform` (read-only once built) | the page's tape, its operators with **page-local** resource numbers, its alpha list, its glyph list (first-drawn order), its pattern and form rows, its tag rows, its budget charges | rebase pattern and form numbers, merge alphas and glyphs as ordered first-seen unions, append tags, sum budgets in page order, deflate (in parallel again) |
| paint inputs by box range (PP3) | box tree, computed-style table | rows for its box range | concatenate |
| paragraph fit (PP4) | box tree, style table, faces, widths, bands | its lines, runs, uni, atomics, links and rects arenas, with **paragraph-relative** offsets, and its per-box rows | concatenate, add the arena's running length to each offset (one rebase pass), write the model rows |
| font subset (PP5) | the face blob, its kept glyphs | its subset and its `/W` | append in face order |
| chapter layout (PP6) | everything layout reads, and the speculated page-start state | its pages' fragments, from its own page 0 | check the speculation and renumber pages, or re-run serially |

The shared inputs are **immutable for the duration of `run`** because kin's
model has no global mutable state. Every memo, cache and table is an arena
that a function receives as a parameter. The 285 `defdata` tables are
constants (package-level `var`s in Go, written only at init). The one mutable
global in generated code is Rust's `systemfontcache` (`OnceLock<Mutex>`),
which is thread-safe and outside these jobs. This is the property that makes
the design feasible. It also means that whatever was shared and mutable is
visible in a function's signature as a `^:mut` parameter, which is what §4
lists.

### 3.2 Determinism (mandatory: the same bytes at any thread count)

1. **The partition is a function of the document, never of the thread
   count.** The units (pages, paragraphs, box ranges of a fixed size, faces,
   chapters at forced breaks) and any window of them come from kin. The
   executor decides only where a unit runs. The prototype's 64-page window is
   a constant.
2. **Outputs are slot-addressed, and merges read slots in index order.**
3. **A job may keep a private cache only if a hit and a miss give the same
   bytes.** That holds for the word-shape cache, the font fallback memo and
   the CMS memo, which are keyed exactly. A cache shared across jobs is
   forbidden. A per-job cache costs some hit rate.
4. **Anything sequential is in the merge.** Resource numbering, first-seen
   orders and limit budgets belong there. A job whose behaviour depends on a
   running budget (the raster budget in SVG lowering, §4 H1) is either given
   a prefix it can be checked against, or kept in the serial part.
5. **Errors.** Every unit runs. The executor re-raises the failure with the
   lowest index, which is the one the serial loop would have hit first,
   provided units do not depend on each other.
6. **No floats** (SPEC §7) and no map-order reads. Go's randomized map order
   already acts as a fuzzer in every run, and `cssImageTable` documents that
   kin does not depend on its order.

### 3.3 Wasm threads

**Today.** The module is the Rust host compiled for
`wasm32-unknown-unknown` with one plain `rustc` call. It has no
`wasm-bindgen` and no Cargo, and it imports nothing (D800, `kin/scripts/wasm`).
`sdk/js/nome.mjs` is hand-written glue over its C ABI. Every handle registry
in `host/wasm/src/lib.rs` is a `thread_local!`, which on a single-threaded
module is simply a static. Go cannot build a threaded Wasm module: neither
`GOOS=js` nor `wasip1` has threads, goroutines multiplex onto one, and TinyGo
is the same. **So Wasm threading is the Rust host's job, and through it the
C/C++/pod/CLI path's.**

**The model the owner described**, as it maps onto the platform:

- **One linear memory, backed by a `SharedArrayBuffer`.** It is created by
  JS (`new WebAssembly.Memory({ initial, maximum, shared: true })`) and
  imported by every instance. A shared memory must declare a maximum. Growth
  is visible to every agent, and JS must re-create its typed-array views
  after a grow, as the SDK already does after a call.
- **Each thread is a Worker running its own instance of the same module**
  (one compiled `WebAssembly.Module`, posted to each Worker, then
  `instantiate`d against the shared memory). Globals are per instance, so the
  stack pointer and the TLS base are per thread. Memory is shared.
- **Per-thread stacks and TLS.** Each thread needs its own stack region and
  TLS block, allocated from the shared heap. The new instance's
  `__stack_pointer` is set to the top of that region and
  `__wasm_init_tls(block)` is called before any Rust code runs. The data
  segments are passive, and `__wasm_init_memory` copies them exactly once,
  behind an atomic flag that the linker generates. After that, the Rust
  `thread_local!`s (the `Cells` pool, the settings installs) are genuinely
  per thread.
- **The job queue uses atomics in linear memory.** Rust's stock executor is
  unchanged: workers park on `memory.atomic.wait32` (via a futex in std) and
  claim `i` with `fetch_add`. JS never touches the queue.
- **Two ways to build it:**
  - **W1, `wasm32-wasip1-threads` (recommended).** Stable Rust ships this
    target's `std` prebuilt with `+atomics,+bulk-memory`. `std::thread`
    works: a spawn calls the `wasi:thread-spawn` import, and the new thread
    enters through the exported `wasi_thread_start`. So `ThreadsExecutor`
    (and today's `task_run`) compiles unchanged. The JS side implements
    `thread-spawn` by posting `(module, memory, tid, arg)` to a fresh Worker,
    plus about eight WASI imports (`fd_write` for panics, `random_get`,
    `clock_time_get`, `environ_*` answering empty, `proc_exit`,
    `sched_yield`). The pool's workers are spawned **once**, at
    `nome_threads_init(k)`, and stay parked between renders, so Worker
    start-up (milliseconds) is not paid per render. The cost: it is a second
    artifact with imports, where today's module is import-free.
  - **W2, `wasm32-unknown-unknown` with `-Z build-std` (nightly).** Build
    with `-C target-feature=+atomics,+bulk-memory,+mutable-globals` and the
    link arguments `--shared-memory --import-memory --max-memory=…
    --export=__wasm_init_tls,__tls_size,__tls_align,__tls_base`, plus the
    stack-pointer global. `std::thread::spawn` panics on this target, so the
    executor is JS-driven, as in `wasm-bindgen-rayon`: JS starts k Workers,
    each instance sets its stack and TLS and calls an exported
    `nome_worker_loop()` that parks on the shared queue. The module stays
    import-free, but the build needs nightly, which every other arm avoids.
- **Browsers require cross-origin isolation for `SharedArrayBuffer`.** The
  embedding page must be served with `Cross-Origin-Opener-Policy:
  same-origin` and `Cross-Origin-Embedder-Policy: require-corp` (or
  `credentialless`), so that `crossOriginIsolated === true`. Node needs
  nothing and uses `worker_threads`.
- **The browser's main thread cannot `Atomics.wait`.** The thread that
  calls `render` must itself be a Worker. With `threads`, the SDK's `load`
  moves the leader instance into a dedicated Worker and proxies the
  (already async) API to it with `postMessage`. Without `threads`, nothing
  changes.
- **The fallback is the serial module.** If `typeof SharedArrayBuffer ===
  'undefined'`, or `!crossOriginIsolated` in a browser, or `threads` is 0,
  `load` instantiates today's import-free module. Its bytes are identical by
  §3.2, so the fallback is a speed difference, never a correctness one.
- **Allocator.** Rust's `wasm32` allocator (dlmalloc) takes a global spin
  lock under `+atomics`. The thread-local `Cells` pool (`port.rs`, K4)
  absorbs most arena churn. If profiles show contention, the fix is a
  per-thread arena allocator, which is host-only code.
- **Resolve stays on the leader.** Stages 0 and 1 are async state machines
  over JS callbacks (SPEC §2.0.3). Parallel jobs exist only in stages 2–3,
  which are synchronous (SPEC §2.0's "Where asynchrony stops"), so a worker
  never needs to call back into JS.
- **Handle registries** (`DOCS`, `ENGINES`, `PROJECTIONS`…) become
  per-thread under real threads. Only the leader may touch them, and jobs
  never do, because a job receives arenas, not handles.

**Landed (D1498), W1, with four departures from the sketch above.**

1. **The pool is Rust's, not `std::thread::scope` per run.** A scope spawns
   on every parallel-for, and a render makes dozens (PP1–PP3's 64-page
   windows); a spawn here is a Worker plus a module instantiation. So
   `host/wasm/src/threads.rs` starts `k - 1` std threads once
   (`nome_threads_start`, the only caller of `wasi:thread-spawn`), parks
   them on a `Condvar`, and `PoolExecutor::run` publishes the job, pulls
   units on the leader too, and returns when every unit has ended and no
   worker holds the job. The executor contract stays `port::par_for`'s.
2. **The leader is the caller's thread, which must be allowed to block.**
   Proxying the API to a dedicated Worker would make the synchronous
   document queries (`doc.elements()`, `doc.value(...)`) asynchronous, an API
   change. Instead the embedder loads nome in a Worker in a browser; on the
   main thread `load` falls back to the serial module and says so. Node's
   main thread may block.
3. **A panic is an abort, so the pool does what `catch_unwind` cannot.** The
   module's panic hook asks the pool first: a worker's unit records its
   index and message, counts itself finished and parks for good; a leader's
   unit waits for the rest. The error raised is the lowest-index unit's, as
   the serial module's first failing unit would have raised it, and the
   instance is finished either way. A worker that traps otherwise reports
   through `nome_threads_stopped` (`threads-stopped`).
4. **The leader needs wasi-libc's reactor start.** A `cdylib` for this
   target exports no `_initialize`, and without it the leader's TLS is never
   set up: the first `thread_local!` read spins forever. The build links the
   target's `self-contained/crt1-reactor.o` and exports `_initialize`; the
   memory's maximum is 4 GiB (`--max-memory`), what the serial module may
   grow to.

The module imports 21 things: the shared memory, `thread-spawn`, and 19
WASI calls std links. Most are filesystem calls (`std::fs` is linked by
paths a wasm build never takes), and the SDK's shim answers every one of
those with EBADF, so there are no preopens, no files and no network; the
rest are random bytes, an empty environment, the clocks, stderr and
`sched_yield`. `bb wasm` pins the list.

**Measured (Node 24, this machine at load 17–22; data/d1498/bench.txt).**
Wall time of one render, minimum of runs: book48 2.28 s serial, 1.89 /
1.81 / 1.79 s at 2 / 4 / 8 threads (1.27x); book192 9.45 s, 7.74 / 7.47 /
7.41 s (1.28x). Against a serial module built by the same rustc (the
shipped one is built by an older nightly) the gain is about 1.16x on
book48. That is what PP1–PP3's units are worth -- about a fifth of a book
-- and it flattens past 2 threads for the same reason. With PP4 (D1496)
rebased in, its paragraph jobs reach the pool unchanged: book48 2.33 s ->
1.57 / 1.30 / 1.22 s (1.9x), book192 9.69 s -> 6.59 / 5.62 / 5.03 s
(1.93x), the same bytes. A headless Chrome check (data/d1498/browser/)
renders the same bytes in a Worker of a cross-origin isolated page at 4
threads, and reports the main thread's and a non-isolated page's fallback
reasons.

---

## 4. Concurrency hazards in today's code

| # | Where | Hazard | What parallelism needs |
|---|---|---|---|
| H1 | `ep-pages-colour` (`kin/emitloop.kin`) | One loop carries document-global mutable state across pages: `alphas`/`aseen` (the `/ExtGState` alphas in first-seen order), `kseen`/`pairs` (each face's glyphs in first-drawn order, plus their `/W` widths read by `pd-colour-ops`), `patterns`/`gforms`/`gbytes` (**document-wide numbering that appears in the content bytes**: `pd-pattern-name` writes `/P<k>` with `k` = patterns so far), `tags` (structure rows), `xform` (colour-transform memo), `imgrows`/`imgbytes`/`svg`/`live` (`ep-lower-page` appends lowered SVG pictures), `limit-budget` (the raster budget, charged in page order), `fields` (form widgets take their page's paint), `psheet` | PP1 (deflate) needs none of it. PP2 needs a per-page output record, plus a merge: ordered first-seen unions for alphas and glyphs (identical by construction), a prefix sum over each page's pattern and form counts, and either page-local names rewritten before deflate or a second, cheap pass. Widths are a pure function of `(face, glyph)`, so a job can compute its own. SVG lowering and the raster budget stay serial (they are per-page only on SVG-heavy documents) |
| H2 | `tp-paragraph` and the text pass (`kin/textpass.kin`) | Each paragraph **appends** into document-global arenas (`lns`, `heights`, `texts`, `runs`, `uni`, `atomics`, `links`, `rects`), and per-box rows store absolute offsets into them. The shared memos `memo` (font fallback) and `wc` (word cache) are mutated. A `line-clamp` container is one unit across several paragraphs (`tp-clamp-run`, D1428/D1435). Inline-blocks are laid out by the text pass in post-order (`rd-ib-layout`, D1252) | Per-unit output arenas with relative offsets, plus one rebase pass in the merge. Per-worker caches (allowed by §3.2 rule 3). Units are "a clamp run or a paragraph", and an inline-block's own paragraph precedes its holder, so a unit is a subtree in post-order. This is the same unit BA10a′'s `tp-refit` needs (D1460 §8.2 3), so PP4 and BA10a′ should share the entry point |
| H3 | Go `port.TaskRun`, D1200 frames | One goroutine per unit, each `LockOSThread`ed (an unbounded number of OS threads). `Enter` copies the whole frame map under `executionFramesMu` (copy-on-write) for every unit. Settings reads find the frame by OS thread id, a 222 ns syscall on Darwin (D1444) | Fixed workers that `Enter` once per `run`. A worker's settings reads cost what the leader's do |
| H4 | `FacePending` counters (Go `faceWants`/`faceWantAt`, C# and the others alike) | Process-global atomics: concurrent renders already cross-signal (a spurious extra fill, which is harmless). Inside a stage, a job that asks for a pending face would race with the stage-level retry in `withFaces` | Every job's wants are collected, and the retry stays whole-stage (as today). A job never fills a face |
| H5 | Rust `thread_local!`s (`POOL`, `INSTALLED*`, hyphenation installs), the Wasm registries | Per-thread by design. A worker must be seeded (as `task_run` does) | The executor wrapper seeds them once per worker per `run` (§2.2) |
| H6 | `Cells` `Drop` returns its buffer to the *dropping* thread's pool | A buffer allocated on a worker and dropped on the leader migrates pools, which is benign (the pools are bounded) | none |
| H7 | Rust `task_run` on `wasm32-unknown-unknown` | `std::thread::spawn` panics. Today it is safe only because `NOME_TASKS` cannot be read there | the executor replaces it, and the serial module never has a parallel executor |
| H8 | Memory (D1230) | A book's peak memory is bounded by deflating each page as it is made. Parallel pages hold a window of raw operator arenas plus one set of deflate scratch arenas per worker | A fixed window (64 pages is ~25 MB of raw cells at book192's ~390 KB a page). Scratch arenas belong to the worker, not the unit |
| H9 | Go collector | Per-unit `new-cells` raises allocation rate. The collector's workers already use other cores, so a Go wall-clock figure includes concurrent GC | Per-worker scratch reuse. Measure Rust for the headline |
| H10 | Determinism of `withFaces` re-runs and `stage-ms` | The stage clock is read at stage boundaries only (SPEC §5.5), so it is unaffected | none |

Not hazards: kin's generated code has no mutable globals besides
`systemfontcache` (§3.1), no floats, and no map iteration. The host's map
iterations either sort (`sortedKeys`, `filterAssets`) or feed lookups that
kin documents as order-free.

---

## 5. The slices

Each slice is byte-identical. Its proof is the **serial/parallel compare**:
the remote inventory (`kin/scripts/remote-gates --inventory --base main
--expect-identical`) with the parallel executor on the *after* side (an
environment poke, `NOME_THREADS=8`, read by the drivers), plus `bb repeat`'s
parallel arm. Gains are book48 Go at 8 threads, from §1.1.

| Slice | What | Kin / host | Proof | Expected gain (8 threads) |
|---|---|---|---|---|
| **PP0** | The executor port on all configs (§2.2): serial default, stock `Workers(k)`/`ThreadsExecutor`, the C ABI, the CLI's `--threads`. `TaskRun`/`task_run`/`taskRun` re-expressed over it (bounded workers, one `Enter` per worker). `NOME_THREADS` as the drivers' poke | host only, plus `api-diff --write` and docs | `bb repeat`, `bb tasks`, `go-context` (frames), `settings`/`capi`/`wasm`/`embedders` | 0 (seam). Fixes H3 |
| **PP1** | Page deflate in parallel: `ep-page-stream` buffers a fixed 64-page window of raw operators, and a `zlib-each` port form deflates the window through the executor, appended in page order (the §6 prototype) | kin `emitloop` + one port form ×4 | inventory serial vs 8 threads, identical; prototype already identical on book48/192 | 1.05x book, ~1.04x realistic |
| **PP2** | The page job: tape, lowering-free pages, operators with page-local pattern and form numbers, alphas and glyphs as per-page lists. The merge rebases and de-duplicates. Pages with SVG lowering or form widgets fall back to the serial loop | kin `emitloop`/`pdfdl`, via `zlib-each`-style forms or K-PAR | inventory identical **if** the names are rebased before deflate. If page-local names are chosen instead (every page's `/Resources` is its own), the bytes change once: one rebaseline, with raster equality | 1.15x book |
| **PP3** | Paint inputs and font subsetting: fixed-size box ranges (`ep-table-paint-inputs`), and per face (`pd-font`) | kin `emitloop`/`emitfile` | inventory identical | 1.23x book (with PP2) |
| **PP4** | **The text pass per unit** (H2): per-unit output arenas with relative offsets, a rebase merge, per-worker word and fallback caches. This is the first slice that changes the picture. It shares `tp-refit`'s unit and entry point with BA10a′ and should land after BA10a′ | kin `textpass` (large) | inventory identical; `bb drift`, `fragassert` | **1.87x book, 1.61x realistic** |
| **PP5** | Element-range style tables: `used`, `BoxTree`, `Generated`, `LayoutFacts` over fixed element ranges, where the rows are per element (the counter tree and generated content's tree-order pass stay serial) | kin `layoutfill`/`boxtree`/`computed` | inventory identical | ~3x book (T5, estimate) |
| **PP6** | **Speculative chapter layout**, after BA10c′. Forced breaks (`break-before: page` with no carried float and no running state) split the flow into chapters. Each chapter is laid out from a *speculated* page-start state: the page token, left/right parity, the named page and the counters. The merge checks each chapter's actual incoming state against the speculation, renumbers its pages, and re-runs any chapter whose speculation missed, serially | kin `projloop`/`round`/`footflow` | inventory identical, plus a mutant that forces every speculation to miss (serial path) and one that forces a wrong state to be "accepted" (must go red) | ~3.9x book (T6, estimate) |

**Interaction with BA10 (D1460/D1463).** BA10c′'s page-local loop is what
makes PP6 possible. Today's rounds re-run the whole document, which is serial
by construction. A page-local loop makes each page's layout a function of
(the page-start state, the content). The request to that work is to keep the
**page-start state a value**: one arena holding the token, the carried
floats, the counters and the named page, comparable with one call. That is
exactly what PP6 speculates on and checks. PP4 and BA10a′ want the same unit
(the paragraph or clamp run) and the same O(changed) re-fit entry, so PP4
should land after BA10a′ and reuse it. PP1–PP3 are independent of BA10 and
can go first.

---

## 6. Prototype: parallel page deflate (PP1) on a scratch copy

**What was built** (scratch only, not landed;
[data/d1465/prototype.diff](data/d1465/prototype.diff)). The copy of the
generated Go `emitloop.go` was changed so that `EpPageStream` appends the
page's `shift`+`ops` bytes to a window when `NOME_D1465_WINDOW` > 0. A full
window (64 pages), and the rest after the loop, is deflated with
`port.TaskRun`. Each unit runs `deflate.DzZlib` with its own scratch arenas,
and the results are appended to `streams`/`pindex` in page order. Thread
count is `GOMAXPROCS`.

**Bytes.** `cmp` finds book48 (384 pages) identical across the original
build, the window off, and the window on in parallel (default `GOMAXPROCS`).
It finds book192 (1,536 pages) identical between the original build and the
window at 8 threads. Every timed run at 1, 2, 4 and 8 threads wrote the same
byte count (3,355,911 and 13,204,158). That is expected, because `dz-zlib`
is a pure function of a page's bytes. The inventory-wide serial/parallel
compare belongs to PP1, once the form exists in all four hosts.

**Wall-clock** (book48: 4 interleaved rounds; book192: 2 rounds; emit-stage
wall and whole-run CPU, medians; load average 24–32 on 10 cores):

| Book | Run | Emit wall, median [min] | Whole run wall, median | Emit CPU | Whole run CPU |
|---|---|---:|---:|---:|---:|
| book48 | serial (window off) | 2.08 [0.90] | 8.91 | 0.81 | 3.32 |
| book48 | window, 1 thread | 2.13 [0.99] | 9.66 | 0.87 | 3.55 |
| book48 | window, 2 threads | 1.11 [0.70] | 7.73 | 0.80 | 3.31 |
| book48 | window, 4 threads | 0.97 [0.65] | 6.90 | 0.77 | 3.08 |
| book48 | window, 8 threads | 1.04 [0.65] | 6.16 | 0.77 | 3.24 |
| book192 | serial (window off) | 8.48 [7.72] | 44.97 | 3.72 | 16.49 |
| book192 | window, 1 thread | 9.15 [8.09] | 44.90 | 3.99 | 16.10 |
| book192 | window, 2 threads | 6.43 [6.27] | 37.75 | 4.32 | 16.78 |
| book192 | window, 4 threads | 7.15 [6.98] | 34.16 | 4.03 | 15.47 |
| book192 | window, 8 threads | 8.76 [6.71] | 48.94 | 4.77 | 16.97 |

Seconds. Raw lines are in [data/d1465/prototype-bench.txt](data/d1465/prototype-bench.txt).

**Reading it.** At this load each runnable thread gets about a third of a
core. A serial run's wall time is 2–4x its CPU time and varies that much from
round to round. book48's emit wall halves at 2–8 threads (2.08 → ~1.0 s).
That is more than deflate's share of emit (~40%) can explain, so most of it
is the oversubscribed scheduler giving a multi-threaded process a larger
slice of the machine, not the design. book192's emit improves at 2 threads
(8.48 → 6.43 s) and loses it again at 8, where the CPU also rises
(3.72 → 4.77 s): eight workers each allocate deflate scratch arenas, and the
collector competes with them. These wall figures cannot resolve the
prototype's real ceiling of 5–6% (§1.1, T1). The CPU column shows that 1–4
workers add no work beyond the spread, and that per-worker scratch reuse
(H8, H9) matters at 8. An unloaded
machine, or Rust's thread CPU per stage (`bench/path10x/stages.rs`), is
needed for a scaling curve. The prototype has done its job: the seam works,
and the bytes hold at every thread count. It was not landed because PP1
alone (≤1.06x) does not pay for a kin change plus four host forms before PP0
exists.

---

## 7. Kin-side proposal (not a change): `par-each`

For `~/Projects/@3sln/kin`, as an issue. Nothing in the kin repository was
modified.

> **K-PAR: a parallel-for form whose units are named top-level functions.**
>
> `(par-each n job-fn arg… outs)`. Here `job-fn` is a top-level `defn`
> with the signature `[^I32 i <ro params…> ^:mut ^Cells out]`.
>
> - **Checks, at compile time.** No parameter of `job-fn` except `out` is
>   `^:mut`, and nothing `job-fn` reaches through its call graph writes a
>   parameter other than `out` or a local. Generated code already has no
>   mutable globals besides declared caches, and those would be rejected
>   inside a job.
> - **`outs`** is a new arena array type (`Cellses`, the `Cells` analogue of
>   `Blobs`), created with `n` empty arenas by the form, so unit `i` can only
>   reach `outs[i]`.
> - **Emission.** A call to the host's executor port with a per-target
>   closure: Go `port.ParEach(n, func(i int) { job(int32(i), a, b, outs.At(i)) })`,
>   Rust `port::par_each(n, &|i| job(i as i32, &a, &b, &mut *outs.slot(i)))`
>   (the slot handed out once per index, so the borrow checker accepts it),
>   Java `Port.parEach(n, i -> job(i, a, b, outs.at(i)))`, C# likewise.
>   Shared read-only arenas are `&Cells` in Rust, which is `Sync` because it
>   is a `Vec<i32>`.
> - **Serial semantics are the definition.** `par-each` means "for i from 0
>   to n". The executor may run units concurrently only because of the
>   checks. A kin test harness runs it serially.
>
> Until K-PAR exists, nome writes the trampolines by hand as port forms
> (`zlib-each`), one per job kind and four hosts each. That is acceptable
> for PP1–PP3 and becomes too costly at PP4.

---

## 8. Method and reproduction

- `scratchpad/d1465/gomod`: `gen/go/*` plus `host/go/*` plus
  `go.mod` (`module nome`), as `kin/scripts/driver` assembles it, with
  [stagesgo.go](data/d1465/stagesgo.go) as `main.go`. Workloads come from
  `bench/path10x/workloads.py <dir> book48 book192 realistic48`.
- Profiles: `stagesgo doc root reps out.pprof`, then `go tool pprof -top
  -cum`. Shares are of all samples.
- Prototype: apply [prototype.diff](data/d1465/prototype.diff) to the
  copy's `emitloop/emitloop.go`. Run `NOME_TASKS=parallel
  NOME_D1465_WINDOW=64 GOMAXPROCS=N`, with `STAGES_OUT` to write the PDF
  for `cmp`.

---

## 9. PP3: font preparation by face (D1481)

*Landed on main after D1480. Raw numbers: [data/d1481/](data/d1481/).*

**The split.** `pd-font` wrote a face's five objects straight into the file,
so the object numbers depended on the faces before it. It is now two steps
beside it (`kin/pdfdl.kin`). `pd-font-prepare` does everything before the
first object: the PDF/A checks, the kept-glyph flags, the subset (or the
whole program) and the zlib streams of the program and of the ToUnicode
CMap. It writes them into one record and touches nothing shared.
`pd-font-write` writes the objects from the record, in the caller's order.
A refusal the checks find (issues 11 and 13) is recorded, not raised, and
the write raises it in face order, so a later face's job cannot pre-empt the
error the serial loop would have raised first. `ef-file-sheeted` prepares
every face's record as an independent job (`ep-font-job` through the
`font-each` port form, `ep-font-records`), then writes the objects serially.
A host with no font job registered answers 0 and kin makes the records one
after another.

**The law.** `test-a-face-prepared-then-written-is-the-face-embedded`
(`kin/varfonttest.kin`, whose 1,640-byte TrueType fixture is the only real
face a law can reach) embeds a face with `pd-font` and with prepare-then-write
into two files, deflated and not, and for a derived instance. The files and
their cross-reference tables are the same cell for cell.

**What it is worth.** Less than the design expected. A Rust timer around
the two steps (scratch instrumentation of the generated code, nothing
landed) puts the preparation at 3–4 ms of book48's 1.69 CPU-s and
realistic48's 2.83 CPU-s, about 0.2%. The writes are 0.3 ms. D1465's 2% was
Go's whole `ef-file-sheeted`, which also holds the links, the bookmarks and
the document body. The bundled faces subset quickly. So the slice is in
the wall-clock spread, and it lands because the split is the shape a
CJK-heavy document needs (a face of 10,000 kept glyphs subsets for tens of
milliseconds) and because it costs nothing at one thread.

## 10. PP3: the paint inputs by box range (D1487)

*Landed after D1481. Raw numbers: [data/d1487/](data/d1487/).*

**Measured first.** Rust thread-CPU timers around each builder in
`ep-table-paint-inputs` (scratch instrumentation of the generated code,
nothing landed; one repetition after two warm ones, the render's total from
`bench/path10x/stages.rs`):

| Builder | book48 | book192 | realistic48 |
|---|---:|---:|---:|
| `pf-paint-boxes` + `pa-order` (tree order) | 0.017 | 0.064 | 0.018 |
| `pf-backgrounds` | 0.013 | 0.054 | 0.016 |
| `pf-borders` | 0.021 | 0.087 | 0.025 |
| `pf-radii` | 0.012 | 0.050 | 0.018 |
| the rest of `ep-tagged-paint-inputs` (groups, images, lattices, `db-index`) | 0.008 | 0.040 | 0.006 |
| `tp-paint-inputs` (tables) | 0.018 | 0.088 | 0.022 |
| `ov-build`, `hp`/`hm`/`hc-build` | 0.002 | 0.007 | 0.002 |
| **all paint inputs** | **0.091 (5.9%)** | **0.389 (6.3%)** | **0.108 (3.7%)** |
| render | 1.54 | 6.19 | 2.93 |

CPU seconds. Together they are over 5% of a stock book, so the slice was
built. Half of it is three builders that need no rebase at all:
`pf-backgrounds`, `pf-borders` and `pf-radii` write FIXED-STRIDE rows, one a
box (8, 20 and 16 cells), and a box's row reads only the box, its element
and the read-only tables. No row names another by index. They are 3.0–3.1%
of the stock books and 2.0% of realistic48. The cross-referencing builders
the D1480 report named (`tp-paint-inputs`, `ov-build`, `hp`/`hm`/`hc-build`)
are 1.3–1.5% of the books and 0.8% of realistic48, and the tree-order pair
(`pf-paint-boxes`, `pa-order`) about 1%. Per-range arenas and a rebase
across them would buy at most about 2% at unlimited threads, so the rebase
pass was not built. The measurement is the reason; it is recorded here so
the question is not re-opened without a new profile.

**The split.** Each of the three builders has a `-range` form that appends
the rows of boxes `b0` to `b1` with its own memos (`pf-backgrounds-range`,
`pf-borders-range`, `pf-radii-range`; the whole-pass names are wrappers over
them). `pf-rows-job` is one unit: the three row sets of `pf-row-boxes`
(2,048) boxes as one record. `pf-box-rows` runs the units through the
`rows-each` port form (or kin's own loop when no host registered the job),
joins the records in box order into the three arenas, and then propagates
the body's background to the canvas, which reads two rows at once and so
runs after the join. `ep-tagged-paint-inputs` calls it where it called
`pf-backgrounds`; the border and radii rows move up past the opacity-group
loop, which reads neither. The partition is the box count's, never the
thread count's.

**The law.** `test-box-rows-by-range-are-the-whole-pass`
(`kin/paintfilltest.kin`): over the paint fixture's four boxes, three ranges
appended give each builder's whole pass cell for cell, and `pf-box-rows`
gives all three arenas.

**What it is worth** (Rust, `bench/path10x/threads.rs`, D1481 and this both
at 1/2/4/8 threads, six interleaved rounds, medians [min]): the emit stage's
wall time at 8 threads goes from 0.290 [0.255] to 0.248 [0.204] s on book48
and from 1.126 [0.918] to 0.939 [0.734] s on book192, and from 0.585 [0.328]
to 0.422 [0.377] s on realistic48 (whose spread is larger than the gain).
At one thread the emit CPU is unchanged (0.406 → 0.393 s book48, 1.626 →
1.534 s book192). That is the 3% the three builders were, run on the
workers; the whole render moves by about that much, inside the load's
spread.

## 11. PP4: the text pass by paragraph (D1496)

*Designed before any code, on main `087bb036` (D1490). Raw numbers:
[data/d1496/](data/d1496/).*

### 11.1 Measured first

Rust thread-CPU timers around the text pass and its parts (scratch
instrumentation of the generated code, nothing landed:
[instrument.py](data/d1496/instrument.py) wraps named functions with an
inclusive, recursion-safe timer; [profile-*.txt](data/d1496/)):

| | book48 | book192 | realistic48 |
|---|---:|---:|---:|
| render (CPU s) | 1.72 | 7.41 | 3.46 |
| every full text pass (`tp-text-pass-inc-changes`) | 0.667 (39%) | 2.865 (39%) | 1.404 (41%) |
| of which breaking paragraphs (`tp-paragraph`) | 0.439 (26%) | 1.913 (26%) | 0.889 (26%) |
| page-local re-fits (`tp-refit-in`) | 0.012 | 0.077 | 0 (frame path) |
| full passes, paragraphs broken in each | 11,872 / 2,359 / 303 | 47,412 / 9,401 / 1,158 | 12,497 / 2,359 / 1,382 / 1,191 / 959 / 3 |
| the first pass | 0.48 s | 2.05 s | 0.54 s |

So after BA10 the text pass is still two fifths of a render, but only the
breaking is per paragraph: a quarter of the render on all three. The rest is
the pass's per-box floor -- `pa-context` over every box (0.27 s of book192),
the inline-block metrics after every box (0.14 s), the line metrics, the
content widths, the bidi rows, the record copies and the replays -- which is
per box, not per paragraph, and stays serial here (it is PP5's kind of unit).
Amdahl with p = 0.26: 1.15x at 2 threads, 1.24x at 4, 1.29x at 8. That is
below D1465's 1.87x, which counted the whole pass and the rounds it no
longer has, but above the 10% that justifies the slice.

What is shared, from the pass's own cache contract (§ "the incremental
pass" in `kin/textpass.kin`): a paragraph reads its own rows, its ancestors'
(its width) and its descendants' (atomics, floats, inline-blocks, the
inlines down to its text), and nothing else, except what a paragraph inside
one of its atomics wrote this pass. The caches it writes -- the font
fallback memo `memo`, the positioning digests `pd`, the word-shape cache
`wc` -- are exact: a hit and a miss give the same cells (§3.2 rule 3).

### 11.2 The unit and the merge

**Lifted paragraphs.** Before the walk, the pass lists, in the walk's own
order, the paragraphs it is about to break (a paragraph context with no
record it may replay: invalid, tainted, other bands, other rectangle mode)
that are LEAVES of the walk's dependencies: no box below them is a
paragraph, an atomic inline (an inline box whose inner display is not
`flow`), a float, an absolutely positioned box or a ruby column, and the
paragraph is not math and not in a line-clamp run. Nothing the walk writes
before such a paragraph is read by it, and no other paragraph reads what it
writes before the walk reaches it, so whether it is broken, and what it
writes, are known before the walk. (A taint goes up from a broken
paragraph to its ancestors; a leaf has no paragraph below it, so nothing
taints it during the walk.) A pass with the cursor, or with fewer than
`tp-lift-least` lifted paragraphs, lifts none.

**Units.** The lifted list cut every `tp-unit-paras` (32) paragraphs. The
partition is the document's and the pass's, never the thread count's.

**The job** (`tp-lift-job`, one unit): each paragraph broken by the same
`tp-paragraph` call the walk makes, with its own empty `heights`, `runs`,
`uni`, `atomics`, `links` and `rects` arenas (the rectangle marker first
where the pass keeps rectangles) and its own scratch rows, and with the
worker's copies of the three caches (`memo` copied from the pass's, `pd` and
`wc` started empty; a worker keeps them unit after unit within one call).
Its per-box rows -- the model and `auto` cells of its own box, its `lines`,
`intr` and last-baseline cells, its text boxes' `texts` rows, its `bface`,
`seen` and `owidths` cells -- it writes in place: they are rows only this
paragraph writes and only it reads before the walk reaches it. Its record,
appended to the unit's output: the box, the answer, whether it wrote its
`lines` row, the six segments and its `wrote` list. The offsets it wrote
are relative to its own arenas.

**The merge** is the walk itself. Where the walk would break a lifted
paragraph, it adopts the record instead (`tp-lift-adopt`): the segments
appended to the pass's arenas, the `lines` row's heights offset and every
written `texts` row's run and stroke offsets moved by where they landed --
the same moves `tc-replay` makes (cells 0, 7, 9, 10, 11) -- and then
everything after the break exactly as before (the glyph table cut against
the table before it, the record kept, the taint). The arenas are therefore
the serial pass's cell for cell, the record it keeps is the record the
serial break keeps, and the rounds after it see the same state.

**Determinism.** Units are slot-addressed outputs; the walk reads them in
its own order; the shared per-box rows are written by exactly one unit and
read by none of the others; the caches are per worker and exact. No byte
depends on the thread count.

**The host form.** A unit takes about forty arenas and a link form takes ten
(kin issue #5), so the inputs are handed over first: `text-inputs` three
times (ten each, kept on the calling thread in order, as D1480's
`tape-inputs`), then `text-each` with the rest, the unit count and the
outputs. A host with no job registered, or whose executor is serial,
answers 0 and the walk breaks every paragraph itself: the serial pass is
the reference and pays nothing. Generated Rust takes every arena as `&mut`,
so each unit gets `shared_view` headers (kin issue #6), here over arenas it
WRITES as well as reads: sound because the rows it writes are its own,
which Go's race detector checks on the same jobs (kin issue #8: `^:mut` is
not enforced, so this is the check). The jobs never grow a shared arena:
the pass sizes every per-box row before the walk.

**Not lifted, and why.** The pass's per-box floor (above); `tp-refit-in`'s
re-fits (a page's handful of paragraphs, under 1% of a render); inline-block
holders and their kin (they read rows the walk writes); clamp runs (one unit
across several paragraphs, in tree order); math.

**What landed beyond the design.** The host is asked first whether it would
run jobs at all (`text-each` with `units` -1): a render with no executor
configured does not even plan them, so the serial default is the walk it
was, cell for cell and instruction for instruction (within the spread:
book48 1.365 -> 1.346 CPU-s, 200 small documents 0.992 -> 1.012, medians of
six interleaved rounds, [serial-bench.txt](data/d1496/serial-bench.txt)).
The merge finds each record by its box (`lat`), not by its unit's place, so
an executor's order cannot reach it -- a mutant appending the units in
reverse order survived for that reason, and is equivalent.

### 11.3 Measured

Rust, `bench/path10x/threads.rs`'s render at 1/2/4/8 threads, main
`eb3865e7` against this tree, interleaved (book48 10 rounds, realistic48 8,
book192 6; load 15-30 on 10 cores; medians [min], seconds,
[threads-summary.txt](data/d1496/threads-summary.txt)). Every PDF's hash
is the same across both builds and all counts.

| Workload | threads | wall before | wall after | change | CPU change |
|---|---:|---:|---:|---:|---:|
| book48 | 1 | 1.406 [1.348] | 1.397 [1.347] | -0.6% | -0.2% |
| book48 | 2 | 1.253 [1.214] | 1.142 [1.076] | -8.9% | +3.6% |
| book48 | 4 | 1.235 [1.165] | 0.980 [0.927] | -20.6% | +1.1% |
| book48 | 8 | 1.251 [1.154] | 0.965 [0.889] | -22.9% | +5.6% |
| book192 | 8 | 4.991 [4.803] | 4.048 [3.750] | -18.9% | +5.2% |
| realistic48 | 4 | 2.523 [2.490] | 2.109 [2.061] | -16.4% | +2.5% |
| realistic48 | 8 | 2.519 [2.451] | 2.112 [1.932] | -16.1% | +7.7% |

So 1.20-1.30x of the whole render at 8 threads, against Amdahl's 1.29x for
the breaks alone: most of what was lifted runs on the workers. The CPU that
grows at 8 threads is the workers' cold caches (each starts its word shapes
and digests empty) and the copies the adoption makes. On a loaded machine
the scaling flattens after 4 threads.

**Inventory.** The four-host inventory with the after side at
`NOME_THREADS=8` against serial main: 1,799 of 1,799 byte-identical
([inventory-summary-threads8.json](data/d1496/inventory-summary-threads8.json)).

**Mutants** ([mutations.txt](data/d1496/mutations.txt)): adoption never
moving a text row's run offset (`unit`, red); the plan lifting non-leaves
(`go-context`, the PDF changed); adoption writing a `lines` row the break
never wrote (`unit`, red); Go workers sharing one cache set (`go-context`,
DATA RACE); the units appended in reverse (survived: equivalent, above).

**Left.** The per-box floor of a pass (`pa-context` over every box, the
inline-block metrics after every box, the line metrics, the bidi rows) is
now the largest serial piece of the text stage; it is per box, so it
belongs with PP5's element ranges. Inline-block holders and clamp runs stay
in the walk. A worker's word-shape cache starts empty every pass; seeding it
from the pass's would cost a copy per worker and was not measured.

## 12. PP5: the style and box tables (D1500, D1501)

*Designed before any code, on main `d3c922cc` (D1496). Raw numbers:
[data/d1500/](data/d1500/).*

### 12.1 Measured first

Rust thread-CPU timers around the stage's kin functions (D1496's
instrumentation, extended to `pub(crate)` functions and to one function of a
named module: [instrument.py](data/d1500/instrument.py); one timer was put by
hand around `su-fill`'s sparse block). Coarse timers only for the shares
below -- a timer on a function called half a million times (`su-value`)
inflates its caller by a fifth, so those runs
([profile-fine-*.txt](data/d1500/)) were used for call counts, not shares.
CPU seconds of the third repetition ([profile-*.txt](data/d1500/)), serial
(no executor), main `d3c922cc`:

| | book48 | book192 | realistic48 |
|---|---:|---:|---:|
| render (CPU s) | 1.546 | 6.590 | 2.932 |
| `su-fill` (the computed-text table, 8 calls a render) | 0.251 (16.2%) | 1.013 (15.4%) | 0.330 (11.3%) |
| of which the sparse block (8 rebuilds) | 0.194 (12.5%) | 0.801 (12.2%) | 0.208 (7.1%) |
| of which `sy-fill` (style-sharing classes, copies) | 0.048 (3.1%) | 0.203 (3.1%) | 0.103 (3.5%) |
| `lo-layout-facts` | 0.094 (6.1%) | 0.406 (6.2%) | 0.119 (4.1%) |
| of which `lo-facts-row`, one a box | 0.081 (5.2%) | 0.351 (5.3%) | 0.102 (3.5%) |
| `gn-generate` (generated content) | 0.076 (4.9%) | 0.301 (4.6%) | 0.152 (5.2%) |
| the cascade (`cw-sheet`, `cw-cascade`) | 0.029 (1.9%) | 0.203 (3.1%) | 0.031 (1.1%) |
| `uf-viewport-settle` | 0.025 (1.6%) | 0.123 (1.9%) | 0.026 (0.9%) |
| `lo-display` | 0.010 (0.6%) | 0.043 (0.7%) | 0.013 (0.4%) |
| `bt-build` | 0.002 | 0.008 | 0.003 |
| **the stage** | **~0.49 (31%)** | **~2.10 (32%)** | **~0.67 (23%)** |

D1465's "~25%, ~3x for the stage" holds for the size of the stage, not for
what in it is independent. Piece by piece:

- **The cascade** appends style rows in element order and interns
  declaration texts: order-dependent, and 1-3%. Serial.
- **`sy-fill`** classifies each node as (its parent's class, its own key),
  with class numbers given in first-seen order through hash buckets, and
  copies a class's rows to its later nodes: a chain down the tree. 3%.
  Serial.
- **The dense rows** are resolved once a class (book48 resolves 361 nodes
  of 56,000): small.
- **The sparse block** (D1156/D1228: the MathML fields, `border-image-*`
  and the optional properties, five cells a row, one row a node and field
  that is not the default) is per node: each row reads only the style
  arena, the DOM and the declarations, and only the interning of its text
  (`su-intern`, first-seen offsets) is ordered. **But it is rebuilt on every
  call.** `su-fill` runs on every `used()` -- eight a render -- and drops
  and rebuilds the footer each time, though the dense rows grew in only two
  of them. Keeping the footer when the dense rows did not grow gives the same
  PDF on all three workloads and removes six of the eight rebuilds:
  [footer-experiment.txt](data/d1500/footer-experiment.txt), book48 CPU
  1.577 -> 1.419 s, book192 6.590 -> 5.995 s, realistic48 3.347 -> 2.867 s
  (one run each, timers on). That is a serial fix, which pays at every
  thread count, so it comes first (D1500). (The timers overstated it: a
  timer on each of the block's half-million `su-value` calls is most of
  what they saw. Without them the six rebuilds were 3% of book48, which is
  what D1500 measured, §12.4.) The two rebuilds left are 0.016 s of book48
  (wall, no timers inside): far below the bar for a job of their own.
  Recorded, not built.
- **`gn-generate`** keeps counter scopes and quote depth in document order
  and grows the DOM (wrappers, markers, first letters, footnote calls) and
  the style arena: order-dependent through and through. 5%. Serial.
- **`lo-display`** and **`bt-build`** are under 1% together (the box tree
  numbers boxes in preorder). Serial.
- **`lo-layout-facts`'s rows** -- `nome.adjoin`'s facts (13 cells) and
  `nome.blocklayout`'s model (69 cells), one row each a box -- are 5-6% of a
  book and 3.5% of realistic48. A box's rows read the box, its element, its
  parent box and the read-only tables (the computed-text table, the used
  lengths, the images, the writing modes); no row names another by index.
  One exception: a non-blank `grid-row-*`/`grid-column-*` interns its line
  names into the document's pair (`lo-grid-line`, `names`/`text`), in box
  order. This is the one piece built as a job (D1501).

The text pass's per-box floor that D1496 named is the same kind of small:
`pa-context` 0.06 / 0.26 / 0.18 s, the inline-block metrics 0.03 / 0.14 /
0.08 s, the line metrics 0.03 / 0.15 / 0.05 s (book48 / book192 /
realistic48, timers on, so smaller still). Each is under the bar, and each
sits inside the walk, between paragraphs whose records it reads. Recorded,
not built.

### 12.2 D1500: the sparse footer kept when nothing it reads has changed

`su-fill` takes one more arena, `key`: what the footer was built from --
the lengths of the arenas it reads (the node count, the style arena's rows,
its index, the declaration texts and their two tables, the custom-property
names, the profiles, the intern table's chains) and the footer's own cells,
copied. A call whose rows end in a footer, whose dense rows are complete
(one row a slot a node, so `sy-fill` would resolve nothing) and whose key
is the same answers 0 at once, leaving the rows as they are. Every other
call is the call it was, and writes the key at its end. The serial call
it skips would have dropped the footer, classified nothing new, resolved
nothing and rebuilt the same footer, so the rows are the same cell for cell.

The footer is copied into the key, not hashed, so a footer something else
rewrote in place (`ul-settle` settles D1451's suffixed rows) is rebuilt as
before. Content that changes without a length changing is the one thing the
key does not see; nothing between two `used()` calls does that (a cascade
empties the rows, generated content grows the DOM), and the inventory
checks it on every input. The hosts keep `key` beside the four
style-sharing arenas (thin plumbing).

### 12.3 D1501: the layout facts by box range

**The unit.** A fixed run of `lo-fact-boxes` (2,048) boxes in box order.
The partition is the box count's, never the thread count's.

**The job** (`lo-facts-job`, one unit): for each of its boxes, the anonymous
box's rows or `lo-facts-row`, as the loop makes them, into a record of its
own: `[model cells..][facts cells..][deferred boxes..]`, each part prefixed
by its length. It reads `boxes`, `kids`, `nodes`, `source`, the
computed-text table, `sizes`, `lens`, the images, the writing modes,
`present` and `parents` (both built before the loop, as now), shared and
only read. Its grid-name pair and token scratch are its own and thrown
away. The pair is emptied before each box, so a box named a grid line
exactly when the pair is not empty after it (`tg-intern` on an empty pair
always appends); such a box is computed into the record anyway and listed
as DEFERRED. (The first cut listed every box whose grid-line slots were not
blank, and `auto` is not blank: every element was made twice and the join
cost more than the jobs saved.)

**The merge** (serial, unit order): append each record's model and facts
rows -- concatenation, the strides are fixed and no cell is a box or row
index -- then, for each deferred box in box order, make its rows again with
the document's `names`/`text` into a one-row scratch and copy them over its
place. Interning happens only there, so the names are interned in box order,
as the loop interned them. Then everything after the loop (`lo-orthogonal`,
the table directions, the cell percentages, the spanners, the deferred
pictures) as before.

**Determinism.** Fixed partition, slot-addressed records, a merge in unit
order, the only ordered side effect done serially in box order, no caches.
The bytes cannot depend on the thread count.

**The host form.** Twelve arenas plus the blob and the counts are more than
a form's ten arguments (kin issue #5), so `facts-inputs` hands ten over
first (kept on the calling thread, as `tape-inputs`), then `facts-each`
takes the rest, the unit count and the outputs. As D1496 does, `facts-each`
with `units` -1 first asks whether the host would run jobs at all: with the
serial default it answers 0 and the loop is the loop it was. Rust gets
`shared_view`s of the inputs (kin #6); nothing shared is written (kin #8,
checked by Go's race detector on the same jobs).

**Expected.** At 8 threads, at most the rows' 5% of a book (3.5% of
realistic48). Built because the books clear the bar; the measurement below
says whether it held.

### 12.4 Measured

Rust, `bench/path10x/threads.rs` at 1/2/4/8 threads and `stages.rs` with no
executor, interleaved round by round: main `c41e5bc0` (base), this tree
with the facts jobs switched off in the generated Rust (mid: D1500 alone)
and this tree (after). book48 12 rounds, realistic48 6, book192 4; load
7-20 on 10 cores; medians [min], seconds
([threads-summary.txt](data/d1500/threads-summary.txt), raw lines in
[threads-bench.txt](data/d1500/threads-bench.txt)). Every PDF's hash is the
same across the three builds and all four counts.

| Workload | threads | base | mid (D1500) | after (D1500+D1501) | mid | after | D1501 alone |
|---|---:|---:|---:|---:|---:|---:|---:|
| book48 | 1 | 1.385 [1.340] | 1.347 [1.284] | 1.327 [1.292] | -2.7% | -4.2% | -1.5% |
| book48 | 4 | 0.966 [0.936] | 0.912 [0.874] | 0.865 [0.817] | -5.6% | -10.5% | -5.2% |
| book48 | 8 | 0.914 [0.874] | 0.859 [0.811] | 0.804 [0.764] | -6.1% | -12.0% | -6.4% |
| book192 | 4 | 4.104 [3.972] | 3.887 [3.766] | 3.668 [3.579] | -5.3% | -10.6% | -5.6% |
| book192 | 8 | 3.974 [3.810] | 3.609 [3.573] | 3.448 [3.300] | -9.2% | -13.2% | -4.5% |
| realistic48 | 4 | 2.051 [1.985] | 2.034 [1.951] | 1.950 [1.918] | -0.8% | -4.9% | -4.1% |
| realistic48 | 8 | 1.948 [1.909] | 2.110 [1.886] | 1.883 [1.792] | (+8.3%, one slow round) | -3.3% | -10.8% |

With no executor (the serial default, CPU s): book48 1.378 -> 1.332
(-3.4%), book192 5.769 -> 5.486 (-4.9%), realistic48 2.669 -> 2.638 (-1.2%):
D1500's footer kept, the facts loop unchanged. 200 small documents
(`smalldocs.rs`, six interleaved rounds, CPU s): 1.028 -> 1.009 (-1.8%;
min 0.988 -> 0.964), within the spread ([smalldocs-bench.txt](data/d1500/smalldocs-bench.txt)).

So PP5 is worth 12-13% of a book's wall time at 8 threads, half of it the
serial fix and half the jobs, and 3-5% of realistic48's -- not D1465's ~3x
for the stage, because the stage's order-dependent pieces (the cascade,
the style-sharing classes, generated content) are most of what is left of
it. The first cut of the jobs, which listed every element as deferred
(above), was 3% SLOWER at 8 threads than D1500 alone (8 rounds against
`d3c922cc`, [bench-first-cut.txt](data/d1500/bench-first-cut.txt)): a
wall-clock timer put the jobs at 0.015 s and the join at 0.075 s of the
stage's 0.1 s, remaking 51,000 boxes' rows serially. An 8-round series of
the fixed tree under heavier load was bimodal (four of eight after-renders
at 1.3-1.9 s) and was repeated; the 12-round series above is stable.

**Inventory.** The four-host inventory with the after side at
`NOME_THREADS=8` against serial main `5e06cffd`: 1,799 of 1,799
byte-identical, hosts agree
([inventory-summary-threads8.json](data/d1500/inventory-summary-threads8.json),
run 48004668418; before the last rebase, against `a0b584f2`, and the first
cut, against `c41e5bc0`, likewise).

**Mutants** ([mutations.txt](data/d1500/mutations.txt)): the kept footer
not compared with the key (`unit`, red); the key without the input arenas'
lengths (`unit`, red: a moved style arena kept); the join not making the
listed boxes again (`unit`, red); an anonymous item's cells written at its
box number instead of its row in the unit (`unit`, red, out of range -- the
bug `TestFactsJobsGiveKinsBytes` found in the first cut, which the law then
grew an anonymous flex item to catch); Go appending the records in reverse
(`go-context`, red). Dropping the dense-rows-complete test survived and is
equivalent: the key's node count and rows length already imply it.

**Left.** The two footer builds a render still makes (0.016 s of book48),
`sy-fill`'s classes, `gn-generate` and the cascade stay serial and are
order-dependent; `pa-context`, the inline-block metrics and the line
metrics inside the text walk are each under 5% and stay there. After PP5
the serial remainder of a book at 8 threads is the layout rounds (PP6, measured and not built, §13) and
the stage pieces above.

## 13. PP6: speculative chapter layout, measured and not built (D1504)

*Measured before any design work was coded, on main `c41e5bc0` (D1499), with
PP1-PP4 landed. Raw numbers: [data/d1504/](data/d1504/). Nothing landed but
this section and the data.*

**Verdict.** At 8 threads, laying out a stock book's chapters in parallel
could save at most **8.5% of book48's wall time and 9.8% of book192's**, if
the parallelism were perfect, free and never missed. Both figures are under
the 10% bar this slice was given. On the realistic books it saves nothing,
because they take the frame path (`fl-run`), which the page-path speculation
does not reach. PP6 as D1465 §5 described it is therefore not built. The
only piece above the bar is the frame path's `fl-run`, at most about 14% of
realistic48, and it depends on prerequisites D1490 measured and declined
(below).

### 13.1 Measured first

Rust thread-CPU timers wrapped around named generated functions (D1496's
`instrument.py`, now also matching `pub(crate) fn`:
[instrument.py](data/d1504/instrument.py)). They were inside
`bench/path10x/threads.rs`'s render, interleaved at 8 and 1 threads (book48
5 rounds, book192 3, realistic48 2; load 11-23 on 10 cores;
[profile-*.txt](data/d1504/), [ceiling.py](data/d1504/ceiling.py),
[ceiling.txt](data/d1504/ceiling.txt)). Timers are inclusive and per
thread. The layout functions run on the calling thread, so their time is
time the wall clock waits for. The median render wall time is the
denominator.

| | book48 | book192 | realistic48 |
|---|---:|---:|---:|
| render wall, 1 thread (s) | 1.404 | 5.811 | 3.759 |
| render wall, 8 threads (s) | 0.954 | 3.954 | 3.139 |
| round 0's whole layout (`rd-printed-frags-reusing`) | 0.030 | 0.127 | 0 |
| round 1's page-local loop (`pj-page-local`) | 0.061 | 0.300 | 0 |
| of which re-fits (`tp-refit-in`) | 0.011 (71) | 0.062 (281) | 0 |
| page steps (`rd-pages-step`, all rounds) | 0.069 (926) | 0.285 (3,695) | 0 |
| page-path layout and band derivation, total | 0.093 | 0.445 | 0.002 |
| frame-path layout (`fl-run`, 5 rounds) | 0 | 0 | 0.49-0.53 |
| frame-path bands (`fg-bands`, 5 rounds) | 0 | 0 | 0.17 |
| page-path layout's share of the 8-thread wall | 9.7% | 11.3% | 0.1% |
| **Amdahl ceiling at 8 threads, page path** | **8.5%** | **9.8%** | **0.1%** |

A page step costs 74-77 µs in both books, so layout is linear in pages.
BA10 cut a book's 7-8 rounds to 2 (D1475), so layout is now two passes over
the pages (round 0's and round 1's) plus about one page laid out again per
re-fit. That is 6.6-7.8% of a serial render. D1465's T6 tier assumed ~15%
of book48 was layout, before BA10, and that 70% of it could be speculated.
PP4 shrank the rest of the render, so layout's share of the 8-thread wall
rose to 10-11%, but an 8-way split saves only 7/8 of that.

The ceiling above is optimistic. Below it:

- **The re-fits are serial.** `tp-refit-in` writes the shared text arenas
  (`texts`, `runs`, `uni`, the `lines` and `heights` rows). In a chapter job
  it would need PP4's per-unit arenas and adoption. Otherwise it stays in
  the merge: 12-14% of the page loop.
- **A re-fit goes back to the page before the paragraph's first page**
  (D1471). Where a chapter's first paragraph is re-fitted, that page is the
  previous chapter's last page, so the two chapters are no longer
  independent. That boundary is serial.
- **The merge copies every fragment once more**: frags, links, results,
  struts and the kid buffer, appended with fragment, link and page offsets
  rebased. It is a cheap pass, but a serial one.
- **Load balance.** 48 chapters on 8 workers balance well. A book with
  fewer, uneven chapters does not.

A realistic net is about two thirds of the ceiling: about 6% for book48,
7% for book192 and nothing for realistic books. That is less than PP4 gave
and less than the PP5 tier should give.

### 13.2 The design, recorded for when the frame path is split

This design was written before any code and kept so the next attempt
starts from it.

- **The unit is BA5's segment.** `rd-segment-plan` already cuts the root
  flow at forced page breaks into chapters (`starts`, `owner`).
  `rd-segment-entry` recognises a page that starts one from the tokens.
  `rd-segment-carry-free` and `rd-segment-same-start` already state when a
  chapter's layout does not depend on where it starts. The conditions are:
  only the break's ancestors are unfinished, nothing is consumed or banded
  across the break, and the start has the same parity and the same
  first-page-ness. PP6's partition is these segments: a function of the
  document, never of the thread count.
- **The speculated state** of chapter *k* is the page-start value
  `rd-page-start-state` keeps: the path's tokens pointing at slot
  `starts⁻¹(k)` with every earlier child complete, the loop's variables
  reset, and a page index. The page index is speculated as *odd/even
  unknown, not first*. A chapter is laid out at a provisional index, and
  its pages are renumbered in the merge. That is valid only where no input
  reads the index: `psizes` alike past page 0, no spread break
  (`pj-spread`), no root-margin page (D1385).
- **The job** lays out its chapter with `rd-pages-step` from its speculated
  start into its own arenas, starting from fragment 0. It stops when the
  token enters chapter *k*+1, and it ends with its actual outgoing start.
- **The check**, in chapter order in the merge, compares chapter *k*−1's
  actual outgoing start with chapter *k*'s speculated start, using
  `rd-page-starts-same` (the same page relative to the chapter, still
  going, the same tokens), plus `rd-segment-carry-free` over *k*−1's last
  page and the parity rule. On a hit, it appends with offsets rebased and
  renumbers the pages. On a miss, it discards the job's output and lays the
  chapter out serially from the real start: the serial loop is the
  reference, so a miss costs time and never bytes.
- **Page-number-dependent content** is not read inside a round's layout.
  Page references (`target-counter`, D1113) are applied between rounds by
  `xp-apply-plan` from the previous round's page assignments (SPEC §2.2.1).
  So a chapter's later page numbers shifting is the next round's text
  change, exactly as in the serial loop, and the round sequence and its
  fixpoint are unchanged. On the frame path, counters, the named page,
  `string-set` values and deferred footnotes are part of the start, so a
  chapter after a page-count change or a carried note misses.
- **Bytes stay independent of the thread count** because the merge reads
  the jobs in chapter order and accepts only an exactly equal start. An
  accepted chapter's output is then the serial loop's from that start,
  since a page's layout is a function of the start and the content (D1469).
  The forced-miss mutant (every check fails, all serial) must stay green,
  and the accept-anything mutant must go red.

### 13.3 The frame path, the only piece above the bar

On realistic48, `fl-run` takes 0.49-0.53 s of thread CPU over its five
rounds, 16-17% of the 8-thread wall. Its ceiling at 8 threads is about 14%.
(`fg-bands`, 0.17 s, derives bands from placements and needs no
speculation: it is an ordinary per-placement job, closer to PP3 or PP5.)
To speculate there, the frame path needs what D1490 §8.9 listed and
declined for a 2-3% gain:

- `fl-run` as open, step and close, with its ~25 scalars and ~30 arenas
  (per-node `cursor` and `fstate`, per-box tokens, progress extents) in a
  start value with an undo log;
- the start value extended with the page counter, counter resets, the
  named page, running strings and carried footnotes.

Its rounds 2-4 are page-reference rounds (D1490), so they offer a cheaper
speculation: the previous round's chapter start pages. The work is the
prerequisite plus PP6 together, for at most about 14% of a realistic book
and less after the misses those carried values cause. That is an owner
decision, not a slice. The larger serial remainders at 8 threads are the
style and box tables (PP5) and the text pass's per-box floor (§11.3
"Left").
