# nome's heavy gates on spool

When this machine is busy, a heavy gate can run on spool (the remote task
runner) instead: submit `spool/<gate>.json`. Each Taskfile runs `bb <gate>`
on the current working tree, uncommitted and untracked files included, in a
Linux container with the network off.

| Taskfile        | runs                              | layers (see below)                          |
|-----------------|-----------------------------------|---------------------------------------------|
| `engine.json`   | `NOME_REQUIRE_TOOLS=1 bb engine` (a missing tool FAILs) | core, jdk, pdftools, tree |
| `driver.json`   | `bb driver`                       | core, rust, jdk, dotnet, pdftools, tree     |

A Taskfile for another gate is the same five lines: `extends` the bases the
gate needs (`tree.json` last) and a `command` of
`sh /workspace/nome/spool/remote/run-gate <gate> [args]`.

## Submitting

    spool/build-layers                    # once, and after a lock or recipe change (skips current layers)
    spool-mcp run spool/engine.json --profile spool-dev \
        --workspace "$PWD" --source-root ~/Projects/@3sln

`--source-root` (the directory holding both nome and kin) is needed because
the `tree` layer also uploads the sibling kin checkout's `src/` (bb.edn reads
`../kin/src`), which is outside the workspace; from a worktree that path goes
through the `.claude/worktrees/kin` symlink, and spool requires both the path
and its target inside one root. `spool-mcp run` uploads what the runner
lacks, waits, prints the final task JSON, and exits 1 unless the task
SUCCEEDED; the task fails exactly when the gate does (its exit code is the
gate's), and the outputs are collected either way. It prints the task id on
stderr (`Spool accepted task <id>`) for the artifact calls below. With the `mcp__spool__*` tools: `submit_template` (path
relative to the MCP workspace, e.g. `spool/engine.json`, or
`.claude/worktrees/<name>/spool/engine.json` from a worktree; the MCP server
needs the same `--source-root` in its args), then `wait_task` until terminal,
`task_events` for the live log, and `read_artifact` /
`download_artifact` for `/workspace/out/gate.txt` (the complete output; the
live log is capped at 128 KiB) and `/workspace/out/rc`. Green = rc 0 AND no
`FAIL` in gate.txt, as locally.

**Cost.** spool bills per container type while it is up. No Taskfile asks for
CPU or memory, so every task lands on the smallest profile, `standard-2`
(1 vCPU, 6 GB). `core.json` raises the disk budget to 9216 MiB, within
standard-2's 10420 MiB capacity, which does not change the type. Ask for more
(`requires.resources.cpu`) only with a measurement showing it pays. The runner
runs one task per tenant at a time, and the tenant is shared with other
projects, so several gates submitted at once run one after another, and a
task can sit in `QUEUED` for many minutes (up to 29 were measured) behind
someone else's.

Measured on standard-2 against the same gate run locally (a 10-core Mac under
load ~13), 2026-11-27, wall time of the gate itself, not counting upload and
queue (a few minutes; the layer cache keeps a layer for an hour):

| gate     | spool (standard-2) | local   | result                       |
|----------|--------------------|---------|------------------------------|
| engine   | 657 s              | 198 s   | 4415 of 4415, same as local  |
| driver   | 997 s              | 209 s   | same output as local         |

So spool is slower than an idle local run; it is for when the local machine is
too busy or must stay free, not for speed.

**`bb unit` and `bb identity` have no Taskfile; run them locally** (110 s and
81 s). Both reach .NET and both failed on standard-2:
- `unit`: `go` and `rust` pass (1559 laws each), then the xunit test host dies
  with `Test host process crashed : Out of memory` after about 12 minutes
  (the runner allows 64 processes/threads).
- `identity`: the go, java and rust arms pass, then `dotnet build` of the
  csharp arm is "refused" after 678 s with no `error` line. The same
  `dotnet build` of the same sources passes by itself in 125 s, so something
  in the surrounding gate (memory, the process limit) differs; not chased.

`spool/remote/run-gate` supplies a `ps` (from /proc) because the base image
has none and `kin/scripts/cap` needs it. `kin/scripts/driver` prints
`git: not found` and `shasum: not found` on spool; harmless, the gate is green.

## Layers

All toolchains live under `/workspace/opt` and come from `archive` layers that
`spool/build-layers` builds from pinned downloads:

| layer      | contents                                                                         | gzip    |
|------------|----------------------------------------------------------------------------------|---------|
| `go`       | Go 1.21.3                                                                        | 63 MiB  |
| `python`   | python-build-standalone CPython 3.12.16, stripped                                | 33 MiB  |
| `bb`       | babashka 1.3.190 static                                                          | 23 MiB  |
| `sys`      | Debian 12 gcc-12/binutils/libc6-dev (rustc's linker driver), libicu72 + libssl3 (.NET), compiled `en_US.utf8` / `tr_TR.iso88599` locales, `cc`/`gcc`/`locale -a` wrappers | 81 MiB |
| `rust`     | rustc + rust-std + cargo 1.92.0                                                  | 193 MiB |
| `jdk`      | Temurin JDK 21.0.13.1+2, veraPDF 1.30.4, Mustang-CLI 2.26.0                      | 145 MiB |
| `dotnet`   | .NET SDK 10.0.400 (no project templates)                                         | 213 MiB |
| `nuget`    | the 13 .nupkg files `bb unit`'s xunit project restores, as an offline feed       | 18 MiB  |
| `pdftools` | Ubuntu 24.04's Poppler 24.02.0 (the Linux pin in `test/reftests/rasterizer.edn`), qpdf 11.9.0 and hb-shape, with their whole closure, glibc included, run through its own `ld.so` | 43 MiB |
| `tree`     | `sources` layer: `bb.edn deps.edn version.edn kin gen host test bench tools spool sdk api` → `/workspace/nome`, `../kin/src` → `/workspace/kin/src` | ~190 MiB uncompressed the first time, KB patches after |

The bases in `spool/base/` group them: `core` (go, python, bb, sys, plus the
shared timeout, disk and outputs), `rust`, `jdk`, `dotnet` (dotnet + nuget),
`pdftools`, `tree`. The runner caches a layer for an hour after its last use;
after that the next submit uploads it again (all of them: ~810 MB, 2-3 min).

`spool/remote/run-gate` sets the environment `.github/workflows/gates.yml`
sets on GitHub's runner (toolchains on PATH, `NOME_JDK`,
`LANG=en_US.UTF-8`, `LOCPATH` for the compiled locales, an offline NuGet
config, `CGO_ENABLED=0`, fast-failing DNS) and runs the gate.

## Rebuilding layers

    spool/build-layers                  all of them (skips current ones)
    spool/build-layers go rust          some
    spool/relock [debs|nuget]           re-resolve the .deb and .nupkg pins (docker + network)

Archives land in `.cache/spool/layers/<layer>.tar.gz` of the checkout (the
path the bases name), with `<layer>.key` beside each: a hash of its lock lines
and `spool/layers/pack.sh`, so a moved pin or a changed recipe rebuilds that
layer and nothing else. Downloads are shared by all worktrees in the main
checkout's `.cache/spool/dl/`.

- `locks/toolchains.lock`: upstream tarballs, hand-maintained (`layer sha256 url`).
- `locks/debs-bookworm.lock`, `locks/debs-noble.lock`, `locks/nuget.lock`:
  generated by `spool/relock`, which resolves the package lists in that script
  with apt inside the pinned images (the bookworm one is the runner's own
  base), downloads each file, checks it against the archive index's hash and
  records its SHA-256.
- `build-layers` refuses any download whose SHA-256 is not the lock's, then
  runs `layers/pack.sh` in the pinned bookworm image with `--network none`.
  pack.sh writes ustar (the runner rejects GNU `@LongLink` and pax headers),
  sorted, mtime 0, root-owned, `gzip -n`, and turns absolute symlinks into
  relative ones.

Why a script and not spool `docker` recipes in the Taskfiles: a docker recipe
builds offline from one input directory, and these layers start from ~1 GB of
downloads that need the network and a checksum first. The script does the
downloading and checking, and the unpacking happens in the same pinned,
offline image a docker recipe would use.

Moving a pin: edit `toolchains.lock` (or run `relock`), run `build-layers`,
submit a Taskfile, commit the lock.

## gen/ and emit

Every gate starts with `kin/scripts/emit`. Its stamp includes `go version`,
which is `linux/amd64` there, so a remote run always re-emits gen/ from the
kin sources first. The result is the same gen/ a local gate would have
written (the drift gate is what checks that gen/ is committed), and it is
part of the remote time.
