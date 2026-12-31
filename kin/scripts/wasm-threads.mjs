// `bb wasm`'s THREADED arm (B21 PP, D1498): the `wasm32-wasip1-threads`
// module beside the serial one.
//
//   node kin/scripts/wasm-threads.mjs <repo> <nome.wasm> <nome-threads.wasm> <work dir>
//
// Prints `  ok   ...` / `  FAIL ...` lines, as kin/scripts/wasm does; exits 1 on
// any FAIL. What it holds the threaded module to:
//   1. its imports are the audited shim's, exactly, and the serial module imports the raster callbacks;
//   2. the pool keeps the executor contract: units spread over the threads, a
//      nested loop runs, and of two failing units the LOWEST index is the error
//      even when the higher one fails first; the instance is then finished;
//   3. `load` falls back to the serial module, and says why, where threads
//      cannot run;
//   4. byte identity: a corpus subset and the books, threaded vs serial, at
//      several thread counts, with units reaching the pool's workers;
//   5. a stress: renders interleaved on one threaded instance and threaded
//      instances in concurrent worker_threads, every one its serial bytes;
//   6. the race probe (D1685): the pool's threads spun at the timings of a
//      worker taking a job its run had finished with -- runs back to back
//      through the pool, and books rendered again and again -- every unit run
//      once by its own run and every render its serial bytes;
//   7. the growth probe (D1773): units allocating and copying while the
//      shared memory grows under them, on every thread, never trapping.
import { readFileSync, readdirSync, statSync, writeFileSync } from "node:fs";
import { execFileSync } from "node:child_process";
import { createHash } from "node:crypto";
import { Worker } from "node:worker_threads";

const [repo, serialPath, threadsPath, work] = process.argv.slice(2);
const { load, loadFrom, Medium } = await import(`${repo}/sdk/js/nome.mjs`);
const serial = readFileSync(serialPath), threaded = readFileSync(threadsPath);
let bad = false;
const ok = s => console.log(`  ok   ${s}`);
const fail = s => { console.log(`  FAIL ${s}`); bad = true; };
const digest = b => createHash("sha256").update(b).digest("hex").slice(0, 16);

// --- 1. the imports ---------------------------------------------------------
const RASTER_IMPORTS = ["close", "define", "draw", "notice", "open"].map(n => `nome_raster.${n}:function`).sort();
const AUDITED = [
  ...RASTER_IMPORTS,
  "env.memory:memory",
  "wasi.thread-spawn:function",
  ...["clock_time_get", "environ_get", "environ_sizes_get", "fd_close", "fd_fdstat_get",
      "fd_filestat_get", "fd_prestat_dir_name", "fd_prestat_get", "fd_read", "fd_readdir",
      "fd_write", "path_create_directory", "path_filestat_get", "path_open", "path_rename",
      "path_unlink_file", "proc_exit", "random_get", "sched_yield"]
    .map(n => `wasi_snapshot_preview1.${n}:function`),
].sort();
const tm = new WebAssembly.Module(threaded);
const got = WebAssembly.Module.imports(tm).map(i => `${i.module}.${i.name}:${i.kind}`).sort();
const extra = got.filter(i => !AUDITED.includes(i)), missing = AUDITED.filter(i => !got.includes(i));
if (extra.length === 0) ok(`the threaded module imports only the audited shim -- ${got.length} imports, no file or network call the shim does not refuse`);
else fail(`the threaded module imports what the shim does not audit: ${extra.join(" ")}`);
if (missing.length) console.log(`       (${missing.length} audited imports it no longer needs: ${missing.join(" ")})`);
const exportsOf = m => WebAssembly.Module.exports(m).map(e => e.name);
const need = ["_initialize", "wasi_thread_start", "nome_threads_start", "nome_threads_stopped", "nome_threads_check", "nome_threads_units"];
const lacking = need.filter(n => !exportsOf(tm).includes(n));
const sm = new WebAssembly.Module(serial);
if (lacking.length) fail(`the threaded module lacks ${lacking.join(" ")}`);
else if (WebAssembly.Module.imports(sm).map(i => `${i.module}.${i.name}:${i.kind}`).sort().join() !== RASTER_IMPORTS.join()
         || exportsOf(sm).some(n => n.startsWith("nome_threads_")))
  fail("the serial module has imports beyond the raster callbacks or carries the pool");
else ok("the serial module imports the raster callbacks; the threaded one exports the pool");

// --- 2. the pool's contract ---------------------------------------------------
// The spread does not race the scheduler (D1718): `nome_threads_check` holds
// every unit until a second thread has begun one (30 s at most), so on a
// loaded machine the leader no longer runs all 64 units before a pool Worker
// gets a core (`spread=1`, 3 of 60 loops at load 50), and a pool whose
// workers never take a unit still answers 1.
const tried = f => { try { return f(); } catch (e) { return e; } };
{
  const n = await loadFrom(serial, { threads: 4, threadsModule: threaded });
  const spread = tried(() => n._threadsCheck(64, -1, -1, 5));
  const again = tried(() => n._threadsCheck(3, -1, -1, -1));
  // Units 1 (twenty times the work) and 2 fail: 2 fails first, 1 is raised.
  const err = tried(() => n._threadsCheck(64, 1, 2, -1));
  const n8 = await loadFrom(serial, { threads: 8, threadsModule: threaded });
  const err8 = tried(() => n8._threadsCheck(64, 3, 9, 4));
  if (n.threads === 4 && spread >= 2 && spread <= 4 && again >= 1 && err instanceof Error
      && err.message === "threads-check: unit 1 failed" && err.fatal && n.dead
      && err8 instanceof Error && err8.message === "threads-check: unit 3 failed" && n8.dead)
    ok(`the pool keeps the executor contract -- 64 units on ${spread} of 4 threads, a nested loop, and of two failing units the lowest index raised although the higher failed first ("${err.message}"), the instance then finished`);
  else fail(`the pool's contract: threads=${n.threads} spread=${spread} again=${again} err=${err?.message ?? err} fatal=${err?.fatal} dead=${n.dead} err8=${err8?.message ?? err8}`);
}

// --- 3. the fallback ----------------------------------------------------------
{
  const none = await loadFrom(serial, { threads: 4 });
  const one = await loadFrom(serial, { threads: 1, threadsModule: threaded });
  const sibling = await load(serialPath, { threads: 3 });
  const lonely = `${work}/alone/nome.wasm`;
  execFileSync("mkdir", ["-p", `${work}/alone`]);
  writeFileSync(lonely, serial);
  const alone = await load(lonely, { threads: 3 });
  const notShared = await loadFrom(serial, { threads: 2, threadsModule: serial });
  const html = "<p>fallback</p>", m = new Medium(12800, 12800, 12800);
  const same = digest(await none.engine().render(html, m)) === digest(await sibling.engine().render(html, m));
  if (none.threads === 1 && /no threaded module was given/.test(none.threadsFallback)
      && one.threads === 1 && one.threadsFallback === null
      && sibling.threads === 3 && sibling.threadsFallback === null
      && alone.threads === 1 && alone.threadsFallback === `no threaded module at ${work}/alone/nome-threads.wasm`
      && notShared.threads === 1 && /imports no shared memory/.test(notShared.threadsFallback) && same)
    ok(`load falls back to the serial module and says why -- "${alone.threadsFallback}"; load finds nome-threads.wasm beside nome.wasm`);
  else fail(`the fallback: none=${none.threads}/${none.threadsFallback} one=${one.threads}/${one.threadsFallback} sibling=${sibling.threads}/${sibling.threadsFallback} alone=${alone.threads}/${alone.threadsFallback} notShared=${notShared.threads}/${notShared.threadsFallback} same=${same}`);
  sibling.terminate();
}

// --- 4. byte identity -----------------------------------------------------------
const A4 = new Medium(50816, 71872, 71872);
async function renderAll(nome, docs) {
  const out = [];
  for (const [name, html] of docs) {
    try { out.push(`${name} ${digest(await nome.engine().render(html, A4))}`); }
    catch (e) {
      out.push(`${name} refused ${e.message.split("\n")[0]}`);
      // A refusal is fatal to an instance: carry on in a fresh one.
      if (e.fatal) nome = await loadFrom(serial, { threads: nome.threads, threadsModule: nome.threads > 1 ? threaded : undefined });
    }
  }
  return out;
}
const tracked = execFileSync("git", ["ls-files", "test/*.html", "test/**/*.html"], { cwd: repo, encoding: "utf8" })
  .split("\n").filter(Boolean).sort();
const subset = [
  ...readdirSync(`${repo}/examples`).map(d => `examples/${d}/index.html`),
  ...tracked.filter((_, i) => i % 40 === 0),
].filter(p => statSync(`${repo}/${p}`).size < 400_000);
const docs = subset.map(p => [p, readFileSync(`${repo}/${p}`, "utf8")]);
docs.push(["threads-doc", execFileSync("python3", [`${repo}/kin/scripts/threads-doc.py`], { encoding: "utf8" })]);
docs.push(["pages-200", execFileSync("python3", [`${repo}/kin/scripts/threads-doc.py`, "--pages", "200"], { encoding: "utf8" })]);
{
  const base = await renderAll(await loadFrom(serial), docs);
  const t4 = await loadFrom(serial, { threads: 4, threadsModule: threaded });
  const four = await renderAll(t4, docs);
  const units = t4._threadsUnits();
  const diff = base.filter((l, i) => l !== four[i]);
  if (diff.length === 0 && units > 0)
    ok(`a corpus subset is the same bytes threaded as serial -- ${docs.length} documents at 4 threads, ${base.filter(l => l.includes(" refused ")).length} refused alike, ${units} units on the pool's workers`);
  else fail(`threaded and serial differ over the subset (${units} worker units): ${diff.slice(0, 5).join("; ")} vs ${four.filter((l, i) => l !== base[i]).slice(0, 5).join("; ")}`);
  t4.terminate();
}
{
  const books = [48, 192].map(c => [`book${c}`, execFileSync("python3", [`${repo}/kin/scripts/benchbook.py`, String(c)], { encoding: "utf8", maxBuffer: 1 << 26 })]);
  const lines = [];
  let same = true, units = 0;
  for (const [name, html] of books) {
    const want = digest(await (await loadFrom(serial)).engine().render(html, A4));
    const seen = [];
    for (const t of name === "book48" ? [2, 4, 8] : [8]) {
      const nome = await loadFrom(serial, { threads: t, threadsModule: threaded });
      const got = digest(await nome.engine().render(html, A4));
      units += nome._threadsUnits();
      seen.push(`${t}:${got === want ? "same" : got}`);
      if (got !== want) same = false;
      nome.terminate();
    }
    lines.push(`${name} ${seen.join(" ")}`);
  }
  if (same && units > 0) ok(`the books are their serial bytes at every thread count -- ${lines.join(", ")}; ${units} units on workers`);
  else fail(`the books moved with the thread count: ${lines.join(", ")} (${units} worker units)`);
}

// --- 4b. each unit runs under ITS engine's scope (D1495, D1499) -------------------
// Two engines in one threaded instance, one tagged (pdf-ua) and one plain,
// alternating over a book: a pool worker that kept the last engine's settings
// (leaked thread state) would put one engine's choices into the other's units.
{
  const book = execFileSync("python3", [`${repo}/kin/scripts/benchbook.py`, "12"], { encoding: "utf8", maxBuffer: 1 << 26 });
  const pair = nome => [nome.engine(), (() => { const c = nome.config(); c.setting("pdf-ua", "yes"); return c.build(); })()];
  const run = async nome => {
    const [plain, tagged] = pair(nome), out = [];
    for (const e of [plain, tagged, plain, tagged]) out.push(digest(await e.render(book, A4)));
    return out;
  };
  const want = await run(await loadFrom(serial));
  const t4 = await loadFrom(serial, { threads: 4, threadsModule: threaded });
  const got = await run(t4);
  const units = t4._threadsUnits();
  t4.terminate();
  if (want[0] !== want[1] && got.join() === want.join() && units > 0)
    ok(`each unit runs under its own engine's scope -- a plain and a pdf-ua engine alternating on one 4-thread instance give their serial bytes, ${units} units on workers`);
  else fail(`engine scope on the pool's workers: serial ${want.join(" ")} threaded ${got.join(" ")} (${units} worker units)`);
}

// --- 5. the stress ----------------------------------------------------------------
{
  const stressDocs = [docs.find(d => d[0] === "threads-doc"), docs.find(d => d[0] === "pages-200"),
                      ...docs.filter(d => d[0].startsWith("examples/"))];
  // NO WARM-UP (D1506): a document's bytes do not depend on what its instance
  // rendered before, so the serial answer is each document on a FRESH instance
  // and every instance below starts cold.
  const want = [];
  for (const d of stressDocs) want.push(...await renderAll(await loadFrom(serial), [d]));
  // Interleaved on one instance: every render's resolve awaits, so they overlap.
  const one = await loadFrom(serial, { threads: 4, threadsModule: threaded });
  const mixed = await Promise.all([0, 1].flatMap(() => stressDocs.map(async ([name, html]) => `${name} ${digest(await one.engine().render(html, A4))}`)));
  const wantTwice = [...want, ...want];
  const interleaved = mixed.every((l, i) => l === wantTwice[i]);
  one.terminate();
  // Three threaded instances at once, each in its own worker_thread.
  const job = `
    const { parentPort, workerData } = require("node:worker_threads");
    (async () => {
      const { loadFrom, Medium } = await import(workerData.sdk);
      const { readFileSync } = require("node:fs");
      const { createHash } = require("node:crypto");
      const nome = await loadFrom(readFileSync(workerData.serial), { threads: workerData.threads, threadsModule: readFileSync(workerData.threadsPath) });
      const out = [];
      for (let r = 0; r < 2; r++)
        for (const [name, html] of workerData.docs)
          out.push(name + " " + createHash("sha256").update(await nome.engine().render(html, new Medium(50816, 71872, 71872))).digest("hex").slice(0, 16));
      nome.terminate();
      parentPort.postMessage({ threads: nome.threads, out });
    })().catch(e => parentPort.postMessage({ error: String(e && e.stack || e) }));`;
  const runs = await Promise.all([2, 3, 4].map(threads => new Promise(resolve => {
    const w = new Worker(job, { eval: true, workerData: { sdk: `${repo}/sdk/js/nome.mjs`, serial: serialPath, threadsPath, threads, docs: stressDocs } });
    w.once("message", m => { resolve(m); w.terminate(); });
    w.once("error", e => resolve({ error: String(e) }));
  })));
  const concurrent = runs.every(r => !r.error && r.out.every((l, i) => l === wantTwice[i]) && r.threads > 1);
  if (interleaved && concurrent)
    ok(`the stress is its serial bytes -- ${mixed.length} renders interleaved on one 4-thread instance, and 2-, 3- and 4-thread instances rendering ${wantTwice.length} documents each at once in worker_threads`);
  else fail(`the stress: interleaved=${interleaved} concurrent=${JSON.stringify(runs.map(r => r.error ?? r.out.filter((l, i) => l !== wantTwice[i]).slice(0, 3)))}`);
}

// --- 6. the race probe (D1685) -------------------------------------------------------
// CI run 49467468503 trapped `memory access out of bounds` in `lo-facts-job` on
// the leader, once in many runs: a worker woke late, took a run's job after the
// leader had settled it and before it unpublished it, and claimed the NEXT
// run's unit with the old closure, writing through its dead stack frame. The
// probe (`_threadsProbe`, a gate-build hook) spins the threads at the race's
// three timings -- a worker kept out of a run's start, a leader slow to return
// after settling, a worker slow between taking a job and claiming -- so the
// interleaving comes in most churns and some renders rather than in one CI run
// of many.
{
  // Measured (D1685), 20 churns each: the unfixed order fails 16 (`pull`'s
  // check), and the pool as it was, without that check, 15 (`par_for`'s
  // executor-contract: the old closure read `n` 0 from the frame now where its
  // own had been). Six are run, so either passes them all about once in
  // 10,000 gate runs.
  const PROBE = 500_000, RUNS = 100, TRIES = 3;
  const churn = [];
  let units = 0;
  for (let k = 0; k < TRIES; k++)
    for (const t of [4, 8]) {
      const n = await loadFrom(serial, { threads: t, threadsModule: threaded });
      if (!n._threadsProbe(PROBE)) { churn.push(`${t} threads: the module has no race probe`); continue; }
      const got = tried(() => n._threadsChurn(RUNS, 8, 250_000));
      if (got instanceof Error) churn.push(`${t} threads: ${got.message.split("\n")[0]}`);
      else units += got;
      n.terminate();
    }
  if (churn.length === 0 && units > 0)
    ok(`under the race probe, ${TRIES * 2} churns of ${RUNS} runs back to back at 4 and 8 threads each ran every unit once, by its own run -- ${units} units on workers`);
  else fail(`under the race probe, runs back to back: ${churn.join("; ")} (${units} worker units)`);
  // Renders again and again under a longer probe: the unfixed order without
  // `pull`'s check trapped or broke 2 of 34 such renders (D1685).
  const RENDER_PROBE = 2_000_000;
  const probeDocs = [docs.find(d => d[0] === "threads-doc"),
                     ["book12", execFileSync("python3", [`${repo}/kin/scripts/benchbook.py`, "12"], { encoding: "utf8", maxBuffer: 1 << 26 })]];
  const want = new Map();
  for (const [name, html] of probeDocs) want.set(name, digest(await (await loadFrom(serial)).engine().render(html, A4)));
  const wrong = [];
  let renders = 0;
  for (let r = 0; r < 6; r++)
    for (const t of [2, 4, 8]) {
      let nome = await loadFrom(serial, { threads: t, threadsModule: threaded });
      nome._threadsProbe(RENDER_PROBE);
      for (const [name, html] of probeDocs) {
        try {
          const got = digest(await nome.engine().render(html, A4));
          renders++;
          if (got !== want.get(name)) wrong.push(`${name} at ${t} threads: ${got}, serial ${want.get(name)}`);
        } catch (e) {
          if (e.workerTrap) console.error(e.workerTrap);
          wrong.push(`${name} at ${t} threads: ${e.message.split("\n")[0]}${e.cause ? ` (${e.cause.message})` : ""}`);
          nome = await loadFrom(serial, { threads: t, threadsModule: threaded });
          nome._threadsProbe(RENDER_PROBE);
        }
      }
      nome.terminate();
    }
  if (wrong.length === 0)
    ok(`under the race probe, ${renders} renders of threads-doc and book12 at 2, 4 and 8 threads are their serial bytes`);
  else fail(`under the race probe, renders: ${wrong.slice(0, 4).join("; ")}`);
}

// --- 7. the growth probe (D1773) ---------------------------------------------------
// CI runs failed `threads-stopped` in 5 of 88 looped threaded arms (book48 and
// book12 at 8 threads on 4-core runners): a pool Worker trapped `memory
// access out of bounds` on a `memory.copy` into its record, its inputs
// intact. Each thread's instance keeps its own idea of the shared memory's
// size, brought up to date only at its next interrupt check, and V8
// bounds-checks `memory.copy`/`memory.fill` against it -- so a block the
// one heap carved from memory ANOTHER thread had just grown trapped. The
// probe makes that the common case: every unit allocates (the memory grows
// through the whole run, about 75 MB), then copies into small blocks, grows
// one push by push and zeroes others, and the leader copies every unit's
// blocks out after the run. Before the fix (the first version of this probe)
// it trapped, on a Worker or on the leader, in 3, 9 and 8 of 10 instances at
// 2, 4 and 8 threads (macOS arm64); with each thread's view refreshed before
// it writes a block it is handed (threads.rs `ViewAlloc`), in none of 60.
// D1773's mutants, 30 instances each: the refresh dropped 22 trap, the
// refresh by `memory.size` instead of `memory.grow(0)` 28, the system's
// `realloc` 2 and `calloc` 7 (each copies or fills inside the call, before a
// refresh). Twelve run here.
{
  const failed = [];
  let pages = 0, runs = 0;
  for (const t of [2, 4, 8])
    for (let k = 0; k < 4; k++) {
      const n = await loadFrom(serial, { threads: t, threadsModule: threaded });
      const got = tried(() => n._threadsGrowth(32, 16, 64));
      if (got instanceof Error) failed.push(`${t} threads: ${got.message.split("\n")[0]}`);
      else { pages += got; runs++; }
      n.terminate();
    }
  if (failed.length === 0 && pages > 0)
    ok(`memory one thread grew is memory every thread can copy into -- ${runs} growth probes at 2, 4 and 8 threads, the memory growing ${pages} pages under them`);
  else fail(`the growth probe: ${failed.slice(0, 3).join("; ")} (${pages} pages grown)`);
}

process.exit(bad ? 1 : 0);
