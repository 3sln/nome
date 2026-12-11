# Gate health sweep, 2026-12 (D1423)

Why: three gates sat silently red on main in one week (`bb settings` since D1408, `bb research-index`, `bb tableends` since D1353) because no worker's targeted gate list reached them. This is the whole-registry run on tree 1e684055.

Method. All 212 `:task`s in bb.edn were classified. Skipped as meta or generators or reports (not checks): `gates`, `scores` (meta, runs every gate), `emit`, `version`, `package`, `publish`, `release-notes`, `release-ops`, `release-verify`, `release-policy`, `ci` (writers or release actions), `bench`, `throwcost`, `bench-tasks`, `bench-doc`, `fuzz-native`, `chromediff` (measure, exit 0 whatever the number), `acceptance` (live Chrome differential, not in gates), and seven research recorders that need frozen `--drivers`/`--output` (listed in the table, exit 2 without them). Everything else (176 local invocations, `driverdocs` twice, 12 remote) ran once with `NOME_REQUIRE_TOOLS=1`: local at 2-way parallelism under `kin/scripts/cap 1200`, the twelve heavy gates (`engine unit limits driver check harnesses wpt identity repeat reftest fuzz-replay acceptance-check`) on GitHub Linux via `kin/scripts/remote-gates` (run 46732419296). Green = exit 0 and no `FAIL` line; every rc-0 output was also grepped for `FAIL`.

## Result

Gates run: 188 (176 local + 12 remote; `engine` and `fuzz-replay` also local). First-pass red: 7. After this commit all are green.

| cause | gates |
|---|---|
| stale oracle/pin, fixed | `fuzz-replay` (D1358 and D1383 changed probe answers), `svgprofile` (D1300 wrote PDF/A-1) |
| gate-infrastructure break, fixed | `go-context` (test used `sync.Map.Range` on a map D1393 made an atomic pointer) |
| environment gap on a fresh worktree | `package-check`, `docs --check` (need the gitignored `.cache/release-tools` Maven; green once linked) |
| harness race from 2-way parallelism, green alone (`settings`'s wasm leg since fixed by D1422) | `mathml`, `settings` |
| real engine bug | none found |

`bb settings`, `bb research-index` and `bb tableends` were already green on 1e684055.

## What was wrong and what changed

1. `go-context` (broken for the whole life of D1393): `test/contexts/context_test.go` called `executionFrames.Range`, but D1393 (B21) replaced the `sync.Map` with `atomic.Pointer[map[uint64]*executionFrame]` for speed (comment at host/go/port/port.go:375). The package failed to compile. Fix: the test now ranges over the loaded map. Same assertion (no retained thread frame).
2. `svgprofile`: the `opaque` row expected PDF/A-1 to be refused with `CIDSet inventory`. D1300 ("PDF/A-1 IS WRITTEN") made that render succeed. Evidence: `git log -S"CIDSet inventory"` lands on bb9b6819 (D1300). The row now asserts what is true: four hosts render identical bytes under part 1 with rc 0. The transparency and pattern refusals are unchanged.
3. `fuzz-replay`: oracle in test/fuzz/corpus.json re-recorded with the gate's own `--record` (host agreement across Go, Rust, Java and C# asserted by the recorder). Ten answers moved. Provenance by Go-only probe bisect: CFF empty and valid seeds, D1383 (94fc8ea2: `cz-open` grew three Font DICT slots, and the probe digests the state cells); GPOS arabic seed, first changed by D1358 (1afdbccd, Indic shaper and flag-matching lookups). GSUB/GPOS nested-seq crashers, the SVG seed and the three Render crashers were re-recorded on host agreement without individual attribution; D1425 bisected them (see below).

Why nothing saw it: none of these three gates is reached by a kin change in the usual set (engine, unit, limits, identity, driver, check, harnesses); `fuzz-replay` and `go-context` are only reached by a fonts/shaping/port change, and the D1358, D1383 and D1393 workers did not run them.

## Fuzz-replay attributions and the driver lock (D1425)

Method: for each moved hash, Go-only replay of the gate's own `test/fuzz/drivers/main.go` against `gen/go` + `host/go` taken with `git archive` at each commit of the 123-commit range 91137a0e (the corpus's last recording; all seven probed seeds reproduce their old hashes there) to 09bf5596's parent (all seven reproduce the D1423 hashes), binary search per seed, probe results memoised (about 25 builds). The same seven are first changed by exactly these commits; the CFF pair and GPOS arabic were attributed in D1423.

| seed | kind | first changing commit | stated intent | verdict |
|---|---|---|---|---|
| `seeds/CFF/empty.bin`, `seeds/CFF/valid.bin` | CFF | D1383 94fc8ea2 (D1423) | `cz-open` grew three Font DICT slots; the probe digests state cells | intended |
| `seeds/GPOS/arabic.bin` | GPOS | D1358 1afdbccd (D1423) | Indic shaper, lookups match through flags | intended |
| `seeds/GPOS/joining.bin` | GPOS | D1358 1afdbccd | "makes every contextual lookup format match through its flags, mark filtering sets and (GPOS) default ignorables" | intended (same cause as arabic; not listed before) |
| `crashers/GSUB-nested-seq.bin` | GSUB | D1358 1afdbccd | same: nested sequence indexes now count flag-matched positions | intended; digest 41095 -> 21888 |
| `crashers/GPOS-nested-seq.bin` | GPOS | D1358 1afdbccd | same | intended; digest 12658 -> 28101 |
| `seeds/SVG/svg.bin` | SVG | D1388 b5bf5f1d | "Circles, ellipses and rounded rects no longer vanish in large SVGs, and SVG paint reads CSS Color 4, fallbacks, context paint ..." | intended (shape and paint output of the seed) |
| `crashers/Render-svg-use-big.bin` | Render | D1396 e56d072f | "An inline SVG's `<a>` is a link annotation and a tagged Link, SVG text takes baseline-shift ... SVG filters convolve and light" | intended (PDF gains link and tag structure) |
| `crashers/Render-svg-hints.bin`, `crashers/Render-first-letter-universal.bin` | Render | D1408 18527edf | "A colour byte is written over 255 -- white is `1 1 1 rg`" | intended (every PDF colour operand text changed) |

Ten hashes moved; D1423 attributed three (CFF x2, GPOS arabic) and the other seven are the rows above, `joining` included. No change looks unintended: each commit's stated purpose covers the seed's output, and the gate still asserts rc 0, bounded CPU/RSS and four-host agreement for the nested-seq crashers (the bounds fix they exist for is not what moved). Honest limits: the digest of a shaping crasher is one integer, so "same bounds safety, different matching" and "bounds safety lost" are only separated by the rc 0 and no-overread assertion, not by the hash. Monotonicity of each seed's answer across the range was assumed by the binary search, not scanned.

Driver lock. `kin/scripts/driver build` into the default cache builds in `.cache/driver/<stamp>/build`, wiping `$work/go` etc. first; two gates asking for the same stamp from one worktree (`bb mathml` beside `bb driver`) raced inside that tree. Fix: a `mkdir` lock at `.cache/driver/<stamp>.lock` (pid inside, stale owner taken over, `NOME_DRIVER_LOCK_SECS` wait cap, default 1800) held from before the hit test until exit, so waiters find the builder's finished binaries and pay only the wait; a named output directory is the caller's and is not locked. The cache layout, stamp and binary paths are unchanged, so nothing downstream moves. `kin/scripts/acceptance`'s `driver build` ceiling went from 600 to 1800 s, since a waiter's wait counts against it (the first demonstration run timed out at 600 s behind a cold build on the loaded machine). Demonstration: `bb mathml` and `bb driver` started together on an empty `.cache/driver`; mathml printed `waiting for the driver build ...` then `ok cached go rust csharp java`, both exit 0 with no FAIL.

## Environment notes

- A worktree has no `.cache/release-tools` (Maven for `bb package`); link or copy the main checkout's. `package-check` and `docs --check` fail with a FileNotFoundError until then.
- Under `NOME_REQUIRE_TOOLS=1` the following still print SKIP and pass: `cli` (catalogue regeneration needs `.cache/resources-catalogue`; `tools/resources_catalogue.py` fills it) and `hyphen` (the regional packs are not built; `tools/resource_packs.py build` fetches them). Not failures, but they are unexercised legs on a clean tree.
- Remote engine prints 11 SKIP (no veraPDF/Mustang on the runner); local engine has 0.
- `bb settings` (wasm leg) lost `$TMPDIR/nome-wasm` to a concurrent `bb wasm`; D1422 (landed on main while this sweep ran) gives each capi/wasm/pod run its own build directory, so that one is fixed. `bb mathml`'s `kin/scripts/driver build` failure under 2-way parallelism (shared `.cache/driver`) is fixed by D1425: a per-stamp `mkdir` lock in `kin/scripts/driver` (see "Fuzz-replay attributions and the driver lock (D1425)").
- Timing: local sweeps are slow on the always-loaded machine; slowest local: docs --check 733 s, settings 436 s, hyphen 414 s, mathml 381 s, embedders 366 s, fuzz 339 s, fuzz-replay 779 s, package-check 618 s.

## Which gate covers what (for briefs)

- Fonts and shaping (kin/cff, cffsubset, gpos, gsub, shaping, bidi): add `fuzz-replay`, `cff`, `cffsubset`, `shape`, `shaping`, `fonts`, `fontsubset`, `pdffont`.
- Execution context or limits in `host/go/port`: `go-context`.
- PDF profile (PDF/A, UA, transparency, tagging): `svgprofile`, `svgmask`, `conform`, `conformsweep`, `softmask`.
- Settings or CLI/binding surface: `settings` (slow, builds wasm), `cli`, `wasm`, `capi`, `pod`, `embedders`.
- Packaging and docs: `package-check`, `docs --check` (need the Maven cache), `release-check`, `api-diff`.
- Heavy and remote-safe: engine unit limits driver check harnesses wpt identity repeat reftest fuzz-replay acceptance-check.

## Second sweep (D1448), tree 587fd9cc

Same method, 31 commits after the first: every registry gate once with `NOME_REQUIRE_TOOLS=1`, 176 locally at 2-way parallelism under `kin/scripts/cap 1200`, the twelve heavy ones in one `kin/scripts/remote-gates` batch (run 46951126977, GitHub Linux), `bb engine` also once locally with tools. The set of tasks is unchanged since D1423 (the 19 tasks not in the first table are the skipped meta, release, bench and recorder ones plus `formprint-chrome`, a Chrome recorder). `.cache/release-tools` was linked in from the main checkout before the sweep, so `package-check` and `docs --check` ran.

Result: 188 gates run (176 local + 12 remote), 188 green, 0 red. Green = exit 0 and no `FAIL` line in the output (checked mechanically for every run). Local serial time 7936 s; remote 312-906 s each (wpt slowest). Nothing needed fixing, so the tree is unchanged apart from these notes.

| gate | result | time | cause | action |
|---|---|---|---|---|
| 176 local gates (every "Every gate" row below that is not heavy or a recorder) | green | 0-676 s | - | none |
| `engine` | green | 506 s remote; local 5592 of 5592, 0 SKIP, about 420 s | - | none |
| `unit` | green | 312 s remote | - | none |
| `limits` | green | 326 s remote | - | none |
| `driver` | green | 494 s remote | - | none |
| `check` | green | 331 s remote | - | none |
| `harnesses` | green | 387 s remote | - | none |
| `wpt` | green | 906 s remote | - | none |
| `identity` | green | 396 s remote | - | none |
| `repeat` | green | 527 s remote | - | none |
| `reftest` | green | 413 s remote | - | none |
| `fuzz-replay` | green | 762 s remote | - | none |
| `acceptance-check` | green | 469 s remote | - | none |

Slowest local: fuzz 676 s, package-check 514 s, settings, hyphen, embedders and docs --check each several hundred seconds on the loaded machine (the machine was at load about 20 the whole run). Under `NOME_REQUIRE_TOOLS=1` only `cli` and `hyphen` printed SKIP (the same two unexercised legs as D1423: `.cache/resources-catalogue` and the regional hyphenation packs are not built on a clean tree); remote engine still has no veraPDF/Mustang.

What the all-green result says. D1440 (textcomplete), D1445 (fragassert) and the settings red were all fixed between the sweeps, and no new silent red appeared in the 31 commits since. Every red the two sweeps and the three silent ones found came from one of three patterns: (1) a change that adds inputs a gate enumerates (new vendored WPT directories, new `test/paint` documents, new corpus seeds) without running the gate that lists or scans them (`fragassert`, `textcomplete`); (2) a change to a behaviour with a pinned oracle in a gate outside the usual set (`fuzz-replay`, `svgprofile`); (3) a change to a type or API that a test file in another directory uses (`go-context`, `settings`). The brief's "which gates a change of kind X reaches" table (docs/agent-brief.md) is organised by those kinds.

## The inventory goes remote (D1453)

The four-host byte-identity inventory (kin/scripts/overflow-inventory, D1172: every tracked test/ HTML, 200 small documents, books 3-192, 100 SVG invoices; 1,792 inputs, 14,336 renders) was the largest thing every engine worker still ran locally: two driver builds (708 s and 497 s on this machine at load ~31 in D1453's measurement) and four cohorts of about 20 minutes each in parallel, 20-60 minutes in all. It now runs on GitHub: `kin/scripts/remote-gates --inventory --base <ref> [--after <ref>] [--expect-identical] [--pdfs] [--jobs N]`.

- Shape: `.github/workflows/gates.yml` reads `inventory-base:` (and `inventory-after:`, `inventory-jobs:`, `inventory-expect-identical:`) from the snapshot's `.ci-gates`. `inventory-build` builds the before and after driver sets in parallel (about 5.5 minutes) and ships them as tarballs; `inventory-render` runs N runners (default 8) x 4 processes = 4N shards (`--shards 4N --shard k`, inputs `i % 4N == k` of the same ordered list, so the books spread out), each `--keep-going --save-changed`; `inventory-merge` runs `kin/scripts/inventory-summary` over the shard files (PASS = every shard complete, hosts agree on every PDF, and no change under `--expect-identical`) and uploads `inventory-summary` and `inventory-pdfs` (before/after PDFs of each changed input, per host when they disagree). `--cohort K` still works locally and is `--shards 4 --shard K`; the same `inventory-summary` merges a local four-cohort run.
- Carrying the base: local main is not pushed, so the base and `--after` commits, when they are not ancestors of HEAD, become extra parents of the snapshot commit; the one `ci-tmp/*` push carries their objects and the jobs fetch them by sha. Nothing else is pushed; deleting the branch drops them.
- Polling: one `gh run list` after 20 s and then every 45 s for up to 20 minutes (D1442/D1449's runs appeared after the old 120 s cap), then one `gh run view` a minute (the old `gh run watch` polled every 3 s, which is what the shared rate limit felt). Failed calls are misses, not errors. Gate artifacts are downloaded by pattern, so an inventory's shards never come down with a gate run.
- Proof 2, base 7b6f3807 (D1439) vs after 0bd21def (D1449), run 47007041313: VERDICT PASS, 1,792 inputs, 1,791 byte-identical, changed only `test/driver/render/doc.html` (d4c50348 -> eb4931d1, hosts agree) -- exactly what the D-rows between predict (D1444 and D1446 byte-identical by their own inventories, D1448/D1450/477aaa93 docs only, D1449 one change with these two hashes in data/d1449). 884 s from push to verdict (build 336 s, render 470 s, merge 25 s). A local run of the same pair's shard 31 of 32 (56 inputs, 148 s after 1,205 s of driver builds) matched the remote shard row for row.
- Proof 1, base HEAD~1 (main 0bd21def) vs the D1453 commit (scripts and docs only), `--expect-identical`, run 47010604072: VERDICT PASS, 1,792 of 1,792 byte-identical, hosts agree; 882 s push to verdict (build 349 s, render 444 s, merge 15 s). data/d1453/proof1.txt.
- Platform: Linux and macOS give the same bytes. Proof 2's before arm equals D1446's local macOS inventory (same driver sources) on all 1,792 inputs, its after arm on all but D1449's one changed input, whose Linux hash is the one D1449 recorded on macOS (data/d1453/platform.txt). No input is platform-dependent.

## Every gate

| gate | class | result | wall | note |
|---|---|---|---|---|
| `bb absolute` | gate | green | 25 s |  |
| `bb acceptance-check` | gate | green | 404 s (GitHub Linux) | remote run 46732419296 |
| `bb annot` | gate | green | 4 s |  |
| `bb api-diff` | gate | green | 0 s |  |
| `bb arena-check` | gate | green | 194 s |  |
| `bb automin` | gate | green | 1 s |  |
| `bb background` | gate | green | 1 s |  |
| `bb bidi` | gate | green | 8 s |  |
| `bb blend` | gate | green | 3 s |  |
| `bb blur` | gate | green | 1 s |  |
| `bb border` | gate | green | 2 s |  |
| `bb borderimage` | gate | green | 18 s |  |
| `bb boxtree` | gate | green | 24 s |  |
| `bb breakprop` | gate | green | 2 s |  |
| `bb brotli` | gate | green | 2 s |  |
| `bb capi` | gate | green | 132 s |  |
| `bb cascade` | gate | green | 19 s |  |
| `bb cff` | gate | green | 2 s |  |
| `bb cffsubset` | gate | green | 2 s |  |
| `bb check` | gate | green | 377 s (GitHub Linux) | remote run 46732419296 |
| `bb cjknum` | gate | green | 2 s |  |
| `bb cli` | gate | green | 111 s |  |
| `bb clip` | gate | green | 2 s |  |
| `bb cms` | gate | green | 2 s |  |
| `bb color` | gate | green | 2 s |  |
| `bb computed` | gate | green | 13 s |  |
| `bb conform` | gate | green | 1 s |  |
| `bb conformsweep` | gate | green | 93 s |  |
| `bb contentlist` | gate | green | 1 s |  |
| `bb convert` | gate | green | 3 s |  |
| `bb counters` | gate | green | 3 s |  |
| `bb counterstyle` | gate | green | 3 s |  |
| `bb csdefs` | gate | green | 1 s |  |
| `bb cssbreak-proof` | recorder | not run | - | exits 2: requires `--drivers`/`--output` (frozen drivers); excluded from `bb gates` and `ci/gate-map.edn` manual-research |
| `bb cssgradient` | gate | green | 16 s |  |
| `bb cssparse` | gate | green | 2 s |  |
| `bb csstokens` | gate | green | 2 s |  |
| `bb cxtable` | gate | green | 1 s |  |
| `bb dataurl` | gate | green | 1 s |  |
| `bb deflate` | gate | green | 3 s |  |
| `bb dest` | gate | green | 2 s |  |
| `bb docs --check` | gate | red then green | 733 s | first run: its `bb package` leg hit the same missing Maven cache; green 733 s with it |
| `bb drift` | gate | green | 148 s |  |
| `bb driver` | gate | green | 493 s (GitHub Linux) | remote run 46732419296 |
| `bb driverboxtree` | gate | green | 102 s |  |
| `bb driverdocs cascade` | gate | green | 21 s |  |
| `bb driverdocs computed` | gate | green | 11 s |  |
| `bb driverrows` | gate | green | 180 s |  |
| `bb driverua` | gate | green | 4 s |  |
| `bb earlybreak` | gate | green | 2 s |  |
| `bb embedders` | gate | green | 366 s |  |
| `bb engine` | gate | green | 388 s (GitHub Linux) | remote run 46732419296; engine also green locally with NOME_REQUIRE_TOOLS=1 (269 s, 0 SKIP) |
| `bb ethiopic` | gate | green | 2 s |  |
| `bb exclusion` | gate | green | 40 s |  |
| `bb extension` | gate | green | 1 s |  |
| `bb filter` | gate | green | 2 s |  |
| `bb firstletter` | gate | green | 2 s |  |
| `bb flexcross` | gate | green | 2 s |  |
| `bb flexline` | gate | green | 2 s |  |
| `bb flexmain` | gate | green | 2 s |  |
| `bb floats` | gate | green | 2 s |  |
| `bb fontface` | gate | green | 5 s |  |
| `bb fontfeatures-proof` | recorder | not run | - | exits 2: requires `--drivers`/`--output` (frozen drivers); excluded from `bb gates` and `ci/gate-map.edn` manual-research |
| `bb fontmatch` | gate | green | 10 s |  |
| `bb fontpick` | gate | green | 9 s |  |
| `bb fontrun` | gate | green | 8 s |  |
| `bb fonts` | gate | green | 28 s |  |
| `bb fontsubset` | gate | green | 1 s |  |
| `bb footnote` | gate | green | 2 s |  |
| `bb formprint-baseline` | recorder | not run | - | exits 2: requires `--drivers`/`--output` (frozen drivers); excluded from `bb gates` and `ci/gate-map.edn` manual-research |
| `bb formprint-proof` | recorder | not run | - | exits 2: requires `--drivers`/`--output` (frozen drivers); excluded from `bb gates` and `ci/gate-map.edn` manual-research |
| `bb fragassert` | gate | green | 40 s |  |
| `bb fragmentainer` | gate | green | 1 s |  |
| `bb fuzz` | gate | green | 339 s |  |
| `bb fuzz-replay` | gate | red then green after fix | 558 s remote (red), 198 s local (red) | STALE ORACLE, re-recorded (see below) |
| `bb gamut` | gate | green | 10 s |  |
| `bb gen kin/hello.kin` | gate | green | 1 s |  |
| `bb gif` | gate | green | 2 s |  |
| `bb glyphpath` | gate | green | 2 s |  |
| `bb go-context` | gate | red then green | 95 s | GATE INFRA, fixed (see below) |
| `bb gradient` | gate | green | 1 s |  |
| `bb gridgap` | gate | green | 1 s |  |
| `bb gridline` | gate | green | 3 s |  |
| `bb gridplace` | gate | green | 2 s |  |
| `bb gridtrack` | gate | green | 2 s |  |
| `bb harnesses` | gate | green | 477 s (GitHub Linux) | remote run 46732419296 |
| `bb hosts` | gate | green | 4 s |  |
| `bb hyphen` | gate | green | 414 s |  |
| `bb icc` | gate | green | 2 s |  |
| `bb identity` | gate | green | 473 s (GitHub Linux) | remote run 46732419296 |
| `bb idna` | gate | green | 1 s |  |
| `bb imagerender-proof` | recorder | not run | - | exits 2: requires `--drivers`/`--output` (frozen drivers); excluded from `bb gates` and `ci/gate-map.edn` manual-research |
| `bb imageset` | gate | green | 9 s |  |
| `bb impose` | gate | green | 4 s |  |
| `bb inflate` | gate | green | 1 s |  |
| `bb inlinebox` | gate | green | 9 s |  |
| `bb jp2` | gate | green | 3 s |  |
| `bb jpeg` | gate | green | 1 s |  |
| `bb leader` | gate | green | 2 s |  |
| `bb lengths` | gate | green | 3 s |  |
| `bb limits` | gate | green | 581 s (GitHub Linux) | remote run 46732419296 |
| `bb limits-table --check` | gate | green | 0 s |  |
| `bb linebox` | gate | green | 3 s |  |
| `bb linebreak` | gate | green | 3 s |  |
| `bb linefrag` | gate | green | 1 s |  |
| `bb lines` | gate | green | 24 s |  |
| `bb link` | gate | green | 2 s |  |
| `bb logical` | gate | green | 20 s |  |
| `bb marker` | gate | green | 1 s |  |
| `bb mask` | gate | green | 2 s |  |
| `bb mathfn` | gate | green | 1 s |  |
| `bb mathml` | gate | red then green | 17 s | first run: `kin/scripts/driver build` failed while another gate was building (two gates at 2-way parallelism share one temp tree); green alone, 17 s |
| `bb media` | gate | green | 3 s |  |
| `bb metrics` | gate | green | 4 s |  |
| `bb mix` | gate | green | 2 s |  |
| `bb multicol` | gate | green | 1 s |  |
| `bb namedpage` | gate | green | 8 s |  |
| `bb normalize` | gate | green | 4 s |  |
| `bb objectfit` | gate | green | 1 s |  |
| `bb outline` | gate | green | 4 s |  |
| `bb overflow-proof` | recorder | not run | - | exits 2: requires `--drivers`/`--output` (frozen drivers); excluded from `bb gates` and `ci/gate-map.edn` manual-research |
| `bb package-check` | gate | red then green | 618 s | first run: worktree lacked .cache/release-tools (gitignored Maven); green 618 s once the main checkout's cache was linked in |
| `bb pagebox` | gate | green | 1 s |  |
| `bb pagecol` | gate | green | 2 s |  |
| `bb pagefloat` | gate | green | 2 s |  |
| `bb pagesel` | gate | green | 1 s |  |
| `bb pagesize` | gate | green | 0 s |  |
| `bb paint` | gate | green | 4 s |  |
| `bb pdffont` | gate | green | 2 s |  |
| `bb pdfimage` | gate | green | 10 s |  |
| `bb pdfpage` | gate | green | 2 s |  |
| `bb pdfwrite` | gate | green | 1 s |  |
| `bb png` | gate | green | 4 s |  |
| `bb pngread` | gate | green | 2 s |  |
| `bb pod` | gate | green | 121 s |  |
| `bb positioned` | gate | green | 2 s |  |
| `bb pow` | gate | green | 2 s |  |
| `bb props` | gate | green | 2 s |  |
| `bb punycode` | gate | green | 2 s |  |
| `bb quotes` | gate | green | 2 s |  |
| `bb radius` | gate | green | 1 s |  |
| `bb raster` | gate | green | 2 s |  |
| `bb reftest` | gate | green | 520 s (GitHub Linux) | remote run 46732419296 |
| `bb release-audit` | gate | green | 0 s |  |
| `bb release-check` | gate | green | 4 s |  |
| `bb repeat` | gate | green | 1044 s (GitHub Linux) | remote run 46732419296 |
| `bb research-index` | gate | green | 0 s |  |
| `bb resolver-policy` | gate | green | 232 s |  |
| `bb resources` | gate | green | 106 s |  |
| `bb resvg` | gate | green | 305 s |  |
| `bb roles` | gate | green | 2 s |  |
| `bb running` | gate | green | 1 s |  |
| `bb script` | gate | green | 2 s |  |
| `bb seams` | gate | green | 1 s |  |
| `bb selectors` | gate | green | 3 s |  |
| `bb settings` | gate | red then green | 436 s | first run: its wasm leg lost /var/folders/.../nome-wasm to a concurrently running `bb wasm`; green alone, 436 s |
| `bb shadow` | gate | green | 1 s |  |
| `bb shape` | gate | green | 32 s |  |
| `bb shaping` | gate | green | 12 s |  |
| `bb sheetcache` | gate | green | 5 s |  |
| `bb softmask` | gate | green | 1 s |  |
| `bb srcset` | gate | green | 1 s |  |
| `bb stringset` | gate | green | 2 s |  |
| `bb subgrid` | gate | green | 2 s |  |
| `bb subline` | gate | green | 2 s |  |
| `bb supports` | gate | green | 3 s |  |
| `bb surface` | gate | green | 5 s |  |
| `bb svginput` | gate | green | 160 s |  |
| `bb svgmask` | gate | green | 33 s |  |
| `bb svgout` | gate | green | 257 s |  |
| `bb svgprofile` | gate | red then green | 25 s | STALE PIN, fixed (see below) |
| `bb system-fonts` | gate | green | 42 s |  |
| `bb tableauto` | gate | green | 2 s |  |
| `bb tableborder` | gate | green | 2 s |  |
| `bb tableends` | gate | green | 10 s |  |
| `bb tablefix` | gate | green | 2 s |  |
| `bb tablepage` | gate | green | 1 s |  |
| `bb tables` | gate | green | 22 s |  |
| `bb taskport` | gate | green | 80 s |  |
| `bb textcomplete` | gate | green | 140 s |  |
| `bb transform` | gate | green | 2 s |  |
| `bb transforms-proof` | recorder | not run | - | exits 2: requires `--drivers`/`--output` (frozen drivers); excluded from `bb gates` and `ci/gate-map.edn` manual-research |
| `bb ua` | gate | green | 29 s |  |
| `bb unit` | gate | green | 457 s (GitHub Linux) | remote run 46732419296 |
| `bb urange` | gate | green | 2 s |  |
| `bb values` | gate | green | 5 s |  |
| `bb vectorpath` | gate | green | 5 s |  |
| `bb wasm` | gate | green | 240 s |  |
| `bb webp` | gate | green | 7 s |  |
| `bb webp-proof` | gate | green | 9 s |  |
| `bb woff` | gate | green | 6 s |  |
| `bb woff2` | gate | green | 24 s |  |
| `bb wpt` | gate | green | 589 s (GitHub Linux) | remote run 46732419296 |
| `bb wspace` | gate | green | 1 s |  |
| `bb xref` | gate | green | 3 s |  |

## textcomplete differs by poppler version (D1482)

`bb textcomplete` passed on macOS (1,694 inputs, 0 failing) and failed on GitHub Linux (run 47069457937, rerun 47086240472) on two inputs: `test/driver/render/doc.html` (15 of 925 words missing, allowed 12) and `test/wpt/css/css-writing-modes/text-combine-upright-letter-spacing-001.html` (`this` missing, allowed 0). Main was the same on both; the platforms differ in the extractor, not in nome.

- The PDFs are byte-identical across platforms. A debug run on the runner (run 47087584728, 47088929482; the debug lines were not committed) printed each PDF's sha256: `42ed39c4...` for the text-combine-upright page and `eb4931d1...` (119,922 bytes) for doc.html, both equal to this Mac's. (A local run by file name uses the file's own directory as `--root`, so doc.html loses its `fonts/` and renders differently; only the inventory mode, root `test`, is comparable.)
- The extractor is not the same: ubuntu-24.04's apt `poppler-utils` is `pdftotext` 24.02.0 (the `.github/workflows/gates.yml` install, the same pin as `test/reftests/rasterizer.edn`'s Linux entry), this Mac has 26.08.0. On the very same PDF, 26.08 extracts `this` where 24.02 extracts `t hi s` (a text-combine-upright run), and the two versions join the words of doc.html's `position: fixed` box into the lines beneath it at different places (24.02 prints `onlypair`, `atemplate`, `repeatx`, `gridsowith`; 26.08 prints `repeat-x`, `fixed, asocalc`), so 15 words fail to match on 24.02 and 12 on 26.08, the known list having been tightened to the Mac's 12 (D1464).
- Fix, in `kin/scripts/textcomplete` (the comparison normalises what is the extractor's, not nome's): up to three neighbours on one line are credited as one word (`t hi s`), and a missing source word that is one half of a token the extractor itself printed whose other half is also a source word is credited. The second rule reads the extractor's raw tokens, not the bag's own neighbour joins (which exist for every adjacent pair and would excuse any lost word); a lost duplicate (`the cat` printed once for `the cat cat`) and a plain loss still fail. With both rules the same two texts give the same 6 misses for doc.html (`grid istanbul paragraph percentage spacing with`) on both versions.
- known.json was re-counted with `--write` (the fix only credits; no reason was added, 11 inputs whose only reason was an extractor join or split, such as footnote calls joined to words and letter-spacing one letter a word, now miss nothing, and 22 counts fall: doc.html 12 to 6, `png-3.html` 35 to 10, `ua/rendering.html` 98 to 85). Total missing on the inventory: 836 before on macOS (840 on Linux), 724 after on both.
- Gate results: macOS 0 failing; GitHub Linux (poppler 24.02): run 47091054520, PASS, 1,694 inputs, 724 missing, 0 failing, the same totals as macOS.

## The WPT gate drew every page in Ahem (D1576)

D1575's inventory caught a real D1574 regression (WPT multi-line-row-flex-fragmentation-082a-d drew items 5 and 6 on page one despite `break-before: page`) while `bb wpt` reported PASS before and after the fix. Reproduced by turning D1574's forced-break guards (`bl-flex-line-forced`, `bl-grid-row-forced`) off in a scratch driver build: `bb wpt --suite css-break` PASS, 082a-d at 0 pixels.

- The comparator was not the hole. `kin/scripts/reftest` already required equal page counts and compared page i with page i (D1205). Rendering 082a itself with the mutant driver put 5 and 6 on page one; rendering it the way the gate did put them on page two.
- The transport was. Each test and reference was rendered from a temporary copy that added `<link rel="stylesheet" href="/fonts/ahem.css">` to EVERY document, and nome draws text whose `font-family` matches nothing in the document's first `@font-face` face (`fp-selected`'s face nought). So every WPT page that names no font was drawn in Ahem, not in the default font (Tinos): 082a's 0.25in text was Ahem's 1em squares, its rows fell where the unguarded path never runs, and the regression was invisible. Only 15 of the 323 rows name Ahem.
- Fix (`kin/scripts/reftest`): `uses_ahem` -- the stylesheet is added only to a document that names Ahem, itself or through a stylesheet it loads (`<link>`, `url()`, `@import`), which is what WPT's runners give (Ahem installed, never the default font). And `:tolerance` bounds each page on its own, as WPT's meta fuzzy bounds one screenshot comparison (it was summed over the pages; only angle-units-001 and the local gradient case declare one). New comparator controls: content moved to another page fails exactly and under fuzz, fuzz bounds each page, a document naming no Ahem gets none, Ahem named through an imported sheet does.
- Mutation proof: with the guards off (scratch drivers, data/d1576/), the gate is RED on exactly 082a, 082b, 082c and 082d. Comparator mutants RED: pages compared sorted (a page move hidden), the per-page bound ignored, `uses_ahem` always true.
- Reclassified on the full run (rows that changed: three pass to fail, eleven fail to pass). Newly failing: word-break-keep-all-005 (font environment, not a bug: no Han font in the default font and no CJK pack registered, so the ideographs are 0.75em `.notdef`s and fit the 4em line), ch-units-vrl-004 (real: `ch` under upright vertical text is the horizontal advance, ROADMAP B25 leftovers (42)), contain-paint-022 (real: its unstyled `<p>` draws in Ahem because the test links ahem.css, B25 leftovers (41)). Newly passing: eleven rows whose differences were Ahem glyph edges or Ahem rows Poppler floors past a covering box (contain-paint-014/019/020/021/025, contain-layout-stacking-context-001, contain-paint-stacking-context-001a/b, will-change-fixedpos-cb-002/005, dimensions-001).
- `acceptance --verify`: page counts must agree and every page's ink is compared, but the text check reads the document as one word sequence, so a line moved to another page is caught by the raster only. A new comparator control (`--test-comparator`) moves letter-multipage's last page-one line to the top of page two and requires `raster`; the same move on all six multipage references, one to four lines, fails by page two's shift (ink difference 1.0 to 2.0 against 0.15). A mutant comparing only page one is RED.
- `reftest` (local fixtures) never added Ahem; its comparison is the same code.

## Third sweep (D1659), main d405e6333

Why: D1646's worker found `bb cascade` (277 FAIL lines) and `bb computed` (122) red on main, unrun since the change that broke them. Method: every gate in `ci/gate-map.edn` `:gates` (197) once against d405e6333 plus this commit's gate-script changes (no kin or gen change): the 13 remote-safe heavy gates in one `kin/scripts/remote-gates` batch (run 48806754353; `identity` hit an apt `packages.microsoft.com` 403 in setup and passed on the rerun, run 48809394059), the other 184 locally one at a time with `NOME_REQUIRE_TOOLS=1` under `kin/scripts/cap 1800`, the five `-proof` recorders against one `bb driver build` as verify.yml runs them, `driverdocs` with both kinds, `docs --check`. Green = exit 0 and no `FAIL`.

Result: 197 run; besides the two already known, three red (one of them this worker's own doing); all fixed here.

| gate | first red at | cause | fix |
|---|---|---|---|
| `cascade`, `computed` | D1616 b152900fe (253 FAIL; 277 after D1624 7d233dc37) | the GATE'S REFERENCE, not the engine. D1616 writes a property's per-origin and per-layer rows only when its overall winner is `revert`/`revert-layer` (the one case `cv-specified` reads them) and updated `kin/cascadelooptest.kin`'s reference but not `kin/scripts/cascadewalk.go`'s full walk, so the loop's arena was a third of the walk's ("8 cells, not 24"); D1624 then packs the element arena (`sv-pack`) and the walk compared raw cells ("13 cells, not 24", an empty arena "4 cells, not 0"). Bisect: green at 83fb1ca15, red at b152900fe | the full walk writes the origin/rank rows on the same rule, deciding `revert` from the winning declaration's own tokens (`decl-wide`), and the loop's arena is read back row by row through `sv-unpack`/`sv-at` and held to the walk's dense rows field for field. 0 FAIL in both. Mutants: `cw-reverts` always 1 RED (cascade 253, computed 110), always 0 RED (computed 17: only `test/computed` has revert cases), a packed row pointing at its block's first row RED (cascade 134); `sv-pk-same` ignoring its last field, or all but `prop`, survive because a 16-bucket hash over all seven fields already separates every run in these small documents (equivalent under this corpus, not a weak fixture of what the gate claims) |
| `arena-check` | D1475 a0302f7b2 (the D1448 sweep was green before it; a remote run of this tree with `pj-page-local-on` 0 and the old script PASSES, run 48832055899) | the page-local fit (`pj-page-local`, on by default since D1475) opens its own page loop for every round past the first and never calls `rd-printed-break`, the only function `kin/scripts/arena-bench` hooked, so retain mode retained nothing (`lifetime control inactive`) | `arena-bench` also hooks `pj-page-local` (Go/Rust/Java/C#); remote PASS (run 48809394059), the PDF equal across hosts and modes as `validate` requires |
| `scores` | D1371 0fd27164a (neither earlier sweep ran it: both skipped it as meta) | `scores` reads the first `N of M` within 80 characters of a gate's name as that gate's claim, and three rows put a mutant count there: D1371 ("`bb check` probe) ... MUTANTS 12 of 12"), D1373 912094327 ("`bb wasm`'s packs.mjs ... MUTANTS 12 of 12") and D1392 087398325 ("`bb unit` 1,614). MUTANTS 5 of 5"); none of the three gates prints a total, so each read as "printed no score". And since D1394 a8470c0c4 gave `bb wpt` a claim, every run ENDED at wpt with no line saying so: scores runs each gate as `kin/scripts/<gate> ""`, `kin/scripts/wpt` (a reftest wrapper since D1205) handed the "" to argparse, which exits 2, and under `set -e` that exit was the whole run's, so every gate after wpt in bb.edn went unchecked | the three rows now say "MUTANTS: all twelve/five RED", as the brief asks of counts that are not scores; scores now runs each gate through its bb task (`bb <gate>`, the arguments the script takes; `bb resvg`, unchecked behind wpt, refused the "" too); a gate that exits non-zero is a reported `FAIL <gate> exited N` and the run goes on; D1394's and D1464's wpt prose counts (wpt prints `N/M`, not a total in `N of M`) say "out of" |
| `cff` (seen by `scores`, which now reaches it: 2 of 3 runs green) | D1383 94fc8ea2e | FLAKY BY CONSTRUCTION, AND A REAL REFUSAL BUG BEHIND IT. The refusal checks (glyph past the INDEX, glyph -1, no `CFF `, header sizes, truncation) took the first font of a Go map and `break`, so each run asked one random font; D1383 added the CID-keyed `NotoSansCJKjpEmphasis.otf`, and for it `cz-glyph` read FDSelect before finding the glyph past the CharStrings INDEX and answered `cz-truncated` (2), not `cz-bad-glyph` (3). A probe calling `cz-open`/`cz-glyph` directly gives 2 every time for that font | the harness asks every font in name order (486 checks, was 474 of one font); `cz-glyph` refuses a glyph the INDEX does not have before it reads the Font DICT (kin/cff.kin). With the harness alone the gate is RED every run (484 of 486), with the kin fix 486 of 486 |
| `resvg` (seen by `scores` once it ran past wpt) | the claim's first row | ROADMAP records `bb resvg` N of M, and the gate printed only per-area `N/M match` lines, so scores could not read it | the gate also prints `resvg: <matches> of <cases>`, summed from the run (190 of 202, the recorded claim) |
| `fonts` | this sweep only | its binding receipts hash every `kin/**/*.go`, and this worker edited `kin/scripts/cascadewalk.go` while it ran | green on a rerun with the tree still |

Under `NOME_REQUIRE_TOOLS=1` three legs printed SKIP, all environmental: `cli` (no `.cache/resources-catalogue`), `hyphen` (regional packs not built), `cms` (`NOME_PRESS_PROFILES` unset). `package-check` and `docs --check` ran with the main checkout's `.cache/release-tools` linked in.

The recurrence guard: `bb ci reach` (tools/ci.clj) names the module gates a kin change reaches -- a gate reaches module m when m is in the import closure (through gen/go's own imports) of the Go files its bb.edn task's script names; a harness that imports the host (`nome/nome`, unless it brings its own `package nome`, as `bb computed` does) renders through every module and is listed apart. For `kin/cascadeloop.kin` it answers `cascade computed`, for `kin/styleshare.kin` the same through gen/go, so D1616 and D1624 would have been told. `bb ci --self-test` (run by `bb release-check`, in the cheap sweep) holds those two answers and that the two harnesses are not taken for host renders; three mutants of the derivation (no own-package rule, no closure, one harness file read) turn it red. docs/agent-brief.md's change-kind rows now name it and the cascade/style row.
