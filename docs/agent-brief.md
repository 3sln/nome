# Brief for implementer agents (Claude or Codex)

Repo: /Users/raystubbs/Projects/@3sln/nome. Kin sources `kin/*.kin` emit to `gen/{go,rust,java,csharp}` (`kin/scripts/emit`). Hosts: `host/go/nome/document.go` (reference), `host/rust/src/nome.rs`, `host/java/nome/*.java`, `host/csharp/Nome/*.cs`. SPEC.md governs (§1.3 positioning, §5.6 = what the host still owns). ROADMAP.md is the tracker; its decisions log ends the file (rows `| [x] | Dnnn | TITLE IN CAPS | prose … gates/counts |`, one line; next free D = last row + 1). Research notes live in `docs/research/`.

## Hard rules
- KEEP ALL LOGIC IN KIN: hosts may only shrink. Codegen-level changes go in ~/Projects/@3sln/kin (separate commits, its own tests).
- NEVER modify ~/Projects/@3sln/flint. Leave other projects' files and processes alone. Never run `go clean -cache`.
- Commit by explicit path only (never `git add -A`, `.`, or `-a`), including changed `gen/` files; never commit `.mutation-lock` or build dirs. Push to origin main after committing.
- Commit message ends with a `Co-Authored-By:` line naming your own model/tool (e.g. `Co-Authored-By: Claude Opus 5.5 <noreply@anthropic.com>` or `Co-Authored-By: Codex <noreply@openai.com>`).
- Other agents/sessions may touch this working tree. Commit only your own changes; if `git status` shows changes you didn't make, leave them and report.
- Don't spawn sub-agents that can write files.

## Gates (GitHub CI is suspended; everything runs locally)
- Run one gate: `kin/scripts/cap 900 bb <gate> > /tmp/nome-g-<gate>.txt 2>&1; echo $?`. Green = exit 0 AND no `FAIL` in the output.
- One gate at a time, in the foreground, never backgrounded.
- Never write wait loops like `until ! pgrep -f NAME`: the loop's own command line contains NAME, so it matches itself and never exits (D1218 cleanup found ~30 such loops, some 20 days old). Wait on a PID (`while kill -0 $pid`) or a sentinel file, and kill any watcher you started before you finish.
- Any `kin/*.kin` change reaches all gates. Usual set: engine, unit, limits, identity, driver, check, harnesses, plus the module gates the change touches (values, ua, cascade, computed, linebox, positioned, tables, drift, embedders, bidi, shape, script, floats, exclusion, pagecol, multicol, fragmentainer …; see bb.edn). `drift` passes only once the change is committed.
- The machine is always loaded and load will not drop: never wait for it. A failure that is only a timeout cap firing gets one rerun with a larger cap (`cap 1800`, or the gate's per-case timeout); note it in the D row.
- Known flake: a failure whose "got" text is the timeout wrapper's shell code (`kill -0 "$job"`) — rerun once.
- Verbose engine: `kin/scripts/cap 900 bb engine "" -v`.
- Gates use a bounded nome-owned Go cache (`.cache/go-build`, D1080); don't work around it. Stop and report if `df -h` shows < 10 GB free.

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
- Performance: `bb bench-doc [chapters] [runs]` and `bench/path10x/smalldocs.sh`; the machine is always loaded — use interleaved repeated runs, min/median, CPU time.

## Report
End with a short report (word limit given in your task): commits, gate results, surprises, what's left.
