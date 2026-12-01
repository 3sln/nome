# Brief for implementer agents (Claude or Codex)

Repo: /Users/raystubbs/Projects/@3sln/nome. Kin sources `kin/*.kin` emit to `gen/{go,rust,java,csharp}` (`kin/scripts/emit`). Hosts: `host/go/nome/document.go` (reference), `host/rust/src/nome.rs`, `host/java/nome/*.java`, `host/csharp/Nome/*.cs`. SPEC.md governs (§1.3 positioning, §5.6 = what the host still owns). ROADMAP.md is the tracker; its decisions log ends the file (rows `| [x] | Dnnn | TITLE IN CAPS | prose … gates/counts |`, one line; next free D = last row + 1). Research notes live in `docs/research/`.

## Hard rules
- KIN FIRST, NOT KIN ONLY: put as much logic in kin as can cleanly go there, especially pure logic. Platform-dependent code, or code that is much faster or better done host-specifically and isn't huge or complex, may live in the host; thin plumbing in hosts is fine. Justify host additions in the D row. Codegen-level changes go in ~/Projects/@3sln/kin (separate commits, its own tests).
- NEVER modify ~/Projects/@3sln/flint. Leave other projects' files and processes alone. Never run `go clean -cache`.
- Commit by explicit path only (never `git add -A`, `.`, or `-a`), including changed `gen/` files; never commit `.mutation-lock` or build dirs. Push to origin main after committing.
- Commit message ends with a `Co-Authored-By:` line naming your own model/tool (e.g. `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>` or `Co-Authored-By: Codex <noreply@openai.com>`).
- Other agents/sessions may touch this working tree. Commit only your own changes; if `git status` shows changes you didn't make, leave them and report.
- Don't spawn sub-agents that can write files.

## Gates
- Run one gate locally: `kin/scripts/cap 900 bb <gate> > /tmp/nome-g-<gate>.txt 2>&1; echo $?`. Green = exit 0 AND no `FAIL` in the output.
- Heavy or slow gates should run remotely instead of on the always-busy local machine: `kin/scripts/remote-gates gate... [--keep]` snapshots your current working tree (uncommitted/untracked included, without touching HEAD/index/worktree), pushes it to a transient `ci-tmp/<sha>-<random>` branch that `.github/workflows/gates.yml`'s `push` trigger picks up, waits on the run, downloads artifacts to `.cache/remote-gates/<run-id>/`, prints a PASS/FAIL+duration summary (same green rule), and always deletes the branch unless `--keep`. Several agents can run it concurrently; branch names are unique.
  - Confirmed remote-safe on Linux: `engine`, `unit`, `limits`, `driver`, `check`, `harnesses`, `wpt`, `identity`, `repeat`, `reftest`, `fuzz-replay`, `acceptance-check`.
  - `wpt`/`reftest` are rasterizer-based: the Linux runner uses the Linux-pinned Poppler (`test/reftests/rasterizer.edn`, 24.02.0, matches ubuntu-24.04's apt package) — that pin is the *canonical* environment; a local macOS run checks the separate Darwin pin (26.08.0) and is the dev-loop convenience check, not the authoritative one.
  - Mutation runs can push one snapshot per mutant (bake the mutant into the tree, then `remote-gates <gate>`) to run many mutants in parallel across GH runners instead of serializing them locally under `.mutation-lock`.
  - Must stay local: `bb acceptance` (live/offline differential against a real pinned Chrome install only this machine has; already excluded from gates, doc says "Not in gates"); `system-fonts --smoke` (reads this machine's real installed font catalog — the hermetic default `bb system-fonts`, no flag, *is* remote-safe); perf measurements (`bench`, `bench-doc`, `bench-tasks`, `throwcost`, `arena-bench`) — these compare against this machine's own history/targets (see perf-targets note), and a shared GH runner is a different, noisier host, not a substitute baseline.
  - Two Linux-only portability fixes already landed in the gate scripts (not kin/gen) so the above list is actually green: `kin/scripts/locale-bytes` takes `NOME_LOCALE_C_UNICODE=1` to swap the "C" locale slot for glibc's `C.UTF-8` (same collation, UTF-8 codeset) where a managed runtime's native path decoding needs it — set for `identity`'s java/csharp calls only, since Linux Java's `sun.jnu.encoding` follows the POSIX locale where Darwin's does not; `kin/scripts/repeat` had a `$((cmd) || fallback)` construct bash parses leniently but Ubuntu's real `/bin/sh` (dash) does not -- fixed with the standard `$( (cmd) || fallback)` space-disambiguation. `gates.yml` also frees ~20GB of preinstalled, unused toolchains (Android SDK, GHC, the image's own .NET) so `fuzz-replay`/`acceptance-check`'s 10GB-free-floor guard doesn't trip, and gives `driver build`'s cold-cache compile a 600s ceiling instead of 180s.
- External tools (qpdf, poppler, veraPDF, Mustang): `bb engine` rows SKIP (`  SKIP <row>: <tool> not on PATH`) when a tool is missing; `NOME_REQUIRE_TOOLS=1` turns each skip into a FAIL so the full gate can insist they ran. Local macOS has all the tools, and spool runs the engine with a tools layer.
- One gate at a time locally, in the foreground, never backgrounded.
- Always-cheap sweep gates (~40 s together), run on EVERY commit besides the reachable set, because nothing else reaches them and they drifted red unseen (D1291): `bb api-diff`, `bb seams`, `bb release-check`, `bb docs --lint`, `bb gen kin/hello.kin`, `bb tables` (D1299 hand-edited the generated `kin/props.kin` instead of its generator, `kin/scripts/properties.py`, and `tables` stayed red through D1300: a file that says it is generated is changed only through its generator). A host public-API change is recorded with `bb api-diff --write` and described in docs/; a PDF byte change also needs `bb docs --check` (example PDFs, slow) after `bb docs`, and `bb settings` (D1199's imposition oracle pins the one-up page programs by digest; D1408 changed them unseen until D1416 — after showing the content change is the intended one, `kin/scripts/imposition-proof --rebaseline <driver dir>` rewrites only the digests); a new bb.edn task that is a report, not a gate, goes in the skip lists of `kin/scripts/gates` and `tools/ci.clj`, else in `ci/gate-map.edn`. `bb scores` reads the first `N of M` within 80 characters after a `` `bb X` `` in ROADMAP.md as gate X's score; write other counts so they don't match (e.g. "5 faces out of 14").
- Gate health (D1423, docs/research/gate-health-2026-12.md): a targeted list misses gates nobody's change obviously reaches, and `bb gates` is the only whole sweep. Add `go-context` for anything in `host/go/port`, `fuzz-replay` (re-record with `--record` only after proving each moved hash is an intended change) for fonts, shaping or CFF, `svgprofile`/`svgmask`/`conform` for PDF profile work, `settings` (builds wasm) for any setting or binding change. `package-check` and `docs --check` need `.cache/release-tools` (link the main checkout's into a worktree). Don't run two driver-building gates at once (`mathml` failed in `kin/scripts/driver build` beside another gate).
- Kill only processes you started, by the PID you recorded; never by name or pattern. Other sessions run `bb`, `cargo` and `go` on this machine (D1299 killed another session's `cargo test`).
- Never write wait loops like `until ! pgrep -f NAME`: the loop's own command line contains NAME, so it matches itself and never exits (the 2026-11-04 cleanup found ~30 such loops, some 20 days old). Wait on a PID (`while kill -0 $pid`) or a sentinel file, and kill any watcher you started before you finish.
- Any `kin/*.kin` change reaches all gates. Usual set: engine, unit, limits, identity, driver, check, harnesses, plus the module gates the change touches (values, ua, cascade, computed, linebox, positioned, tables, drift, embedders, bidi, shape, script, floats, exclusion, pagecol, multicol, fragmentainer …; see bb.edn). `drift` passes only once the change is committed.
- The machine is always loaded and load will not drop: never wait for it. A failure that is only a timeout cap firing gets one rerun with a larger cap (`cap 1800`, or the gate's per-case timeout); note it in the D row.
- Known flake: a failure whose "got" text is the timeout wrapper's shell code (`kill -0 "$job"`) — rerun once.
- Verbose engine: `kin/scripts/cap 900 bb engine "" -v`.
- Worktrees grow 15-20 GB of build caches. Remove your worktree (or at least its `.cache/`) as soon as your work has landed.
- Gates use a bounded nome-owned Go cache (`.cache/go-build`, D1080); don't work around it. Stop and report if `df -h` shows < 10 GB free.

## Remote gates on spool
- If the machine is busy (load above the CPU count), you may submit `spool/<gate>.json` (engine, driver) with the spool tools (or `spool-mcp run`, see the README) instead of running the gate locally; it runs your working tree as it is. Green = rc 0 AND no `FAIL` in `/workspace/out/gate.txt`, as locally.
- Use the standard-2 profile (the Taskfiles' default, the smallest) unless a measurement shows a bigger one pays. Poll `wait_task` with `wait_s` <= 100 and cancel a task after 45 minutes. A task can queue behind others for many minutes.
- How to submit, layers and timings: `spool/README.md`.

## Kin pitfalls
- `let` doesn't open a Go block: names unique across sibling lets in a function.
- Rust rejects `f(model, g(model))` and one arena passed twice in a call — bind locals first / use from-to-width forms.
- A `comment` between `if` arms counts as an arm; an `if` test must be a comparison; definitions precede use; `quot`/`bit-and` must be referred.
- Paren balance: `bb -e '(clojure.edn/read-string {:readers {}} (str "[" (slurp "kin/X.kin") "]"))'`.
- Hard-coded arena strides / slot counts in tests or hosts break when grown — grep.

## Testing norms
- Confirm today's behaviour with an engine row before fixing; derive expected values (cite rows/spec arithmetic). Investigate before changing an existing expectation; record the spec reason.
- Refactors and perf work must be byte-identical (corpus, render docs, bench books, smalldocs vs a pre-change driver; all four hosts agree).
- Mutation testing: 2–3+ targeted mutants per commit must turn a gate RED (take `.mutation-lock`, restore in `finally`). A survivor usually means a weak fixture — strengthen it.
- After any mutation run and before committing: confirm no mutant text remains, re-emit, re-run unit and engine on the exact tree you commit.
- Perf regressions went unseen for D1169–D1195 (small docs 12x -> 2x Chrome, books 1x -> 0.25x; D1285) because only small docs were measured. Any change to fonts/resolve, the text pass, shaping, layout rounds or emit must compare HEAD against the pre-change build on BOTH `bench/path10x/smalldocs.sh` and a bench book (interleaved, CPU time) and report it in the D row.
- Performance: `bb bench-doc [chapters] [runs]` and `bench/path10x/smalldocs.sh`; the machine is always loaded — use interleaved repeated runs, min/median, CPU time.

## Report
End with a short report (word limit given in your task): commits, gate results, surprises, what's left.
