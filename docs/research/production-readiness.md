# Production readiness

> **Superseded by D1459** ([release-ci.md](release-ci.md)), for the "emon model" paragraph and slice F's workflows: emon's release now starts from a `version.edn` change on main, with no `release` environment and npm Trusted Publishing; nome's bump/draft/publish workflows were replaced by release.yml and release-run.yml to match. The plan and decisions below remain the record of D1191.

Plan recorded 2026-10-28 (Opus planning spike; user decisions retained), adopted
as ROADMAP track PR at D1191. This is a staged plan, not a claim that the
remaining slices have shipped. All engine policy and algorithms stay in kin;
hosts perform I/O and expose bindings. Run local gates one at a time in the
foreground. Registry publishing requires the user’s go-ahead; this plan does
not authorize workflow dispatch, publishing, or making the repository public.

## User decisions
- Licence: MIT (like emon) — add root LICENSE.
- CLI: YES — a thin Rust `nome` CLI (e.g. `nome input.html -o out.pdf` plus settings/limits/resolver flags) shipped as a GitHub Release asset; amend SPEC §1 ("ships no executable").
- Bundled fonts: Croscore — Arimo (sans), Tinos (serif), Cousine (mono), 4 styles each where available (Apache-2.0, metric-compatible with Arial/Times New Roman/Courier New) + STIX Two Math (already vendored) + a symbols fallback (e.g. Noto Sans Symbols 2, OFL). Ship unmodified, pinned by SHA-256.
- Repo goes public at the first release (0.1.0). Publishing to any registry waits for the user's go-ahead.

## State found at planning time

Historical inventory before step 1; the completed setup work is recorded below.
- Only the four main hosts can render. C API (host/c/nome.h), wasm/JS SDK (sdk/js/nome.d.ts), C++ SDK (sdk/cpp/nome.hpp) and pod (host/pod) lack render, Medium, setting and limits.
- Limits only via env NOME_LIMIT_* (host/rust/src/port.rs:283); no Config.limit; wasm has no env. Settings have Config.setting → port::install_setting.
- No root LICENSE/README; no package manifests (rustc direct; Go `module nome` over ~485 packages; Java bare package `nome`).
- .github/workflows/gates.yml runs on macos-14 (move to ubuntu-24.04; needs locale-gen Turkish legacy locale for the locale gate, poppler-utils, qpdf, node, python3, JDK).
- The research index was incomplete (the supplied spike estimated 14 of 43;
  step 1 counted 41 top-level notes before adding this plan, plus 21 nested
  Markdown evidence notes).
- No FontSource in any host; a paragraph with no font isn't measured. test/fonts has LiberationSansBold (OFL) and STIX Two Math.
- kin/limits.kin has rounds, depth, nodes, bytes, pages, resource, expansions. Missing vs SPEC §5.5: per-stage wall-clock budget, decoded-pixel budget, resource-count limit, DOM/recursion depth (Rust stack overflow risk), import depth. Existing decompression caps: Brotli 64 MiB, WOFF2 64 MiB/4095 tables/4096 TTC members, GIF 4096 codes.
- Settings: sk-claim reaches the writer; imposition/n-up/duplex unused (rd-sheets kin/round.kin:432 has no caller); sk-extensions-on has no caller.

## emon model (~/Projects/@3sln/emon, read-only)
version.edn single source + tools/version.clj (`bb version set|bump|--check TAG`); `bb api-diff` vs api/surface.edn (patch may not change API); workflows (ubuntu-latest): verify.yml (gate plan ci/gate-map.edn; statuses), bump.yml, draft.yml (draft Release; notes via `bb release-notes`), publish.yml (on draft published; manual = dry run; env `release` reviewer @raystubbs; jobs assets|crates|npm|nuget|maven|go; `bb package --host H` then `bb publish H [--dry-run]`; idempotent; summary job). Go: imports rewritten to github.com/3sln/emon/go, tag go/vX.Y.Z. Maven com.3sln, GPG-signed, Central Portal. NuGet Trusted Publishing (OIDC). npm with provenance. Release archives + SHA256SUMS. `bb release-audit` → THIRD_PARTY_NOTICES.md from release/third-party.edn. Runbook emon/docs/releasing.md.
Secrets: CARGO_REGISTRY_TOKEN (needs publish-new for nome), NPM_TOKEN (@3sln), MAVEN_CENTRAL_USERNAME, MAVEN_CENTRAL_PASSWORD, MAVEN_GPG_PRIVATE_KEY, MAVEN_GPG_PASSPHRASE (opt); org var NUGET_USER. Per repo: environment `release`, NuGet trusted-publishing policy (3sln/nome, publish.yml, release), go/v* tag rule bypass, NOME_VERIFY_ON_PUSH.
Reuse (rename): bump/draft/publish workflows, tools/release/{lib,ops,verify,publish}.clj, release/pkg templates, docs/releasing.md. Adapt: version.clj targets; package.clj (Cargo crate from gen/rust+host/rust; Go import rewrite; Java jar for package nome (consider Automatic-Module-Name); multi-file C#); notes.clj from ROADMAP D-rows; release_audit.clj (fonts inventory); verify.yml + ci/gate-map.edn (~150 gates). Drop native.yml, pdfium, Tesseract, ImageMagick, EMON_S3_*.

## Slices
### A0 — binding surface

 render(source, medium), Medium constructor, setting(name,value), limit(name,value) on C API, wasm/JS, C++, pod; Config.limit in all four hosts (config wins over env). [blocks most else]
### A — remaining settings

 extensions flag gates -nome- properties/descriptors and @-nome-pdf (default off, SPEC §12.2); imposition/n-up/duplex — wrap pages as Form XObjects, place via im-order/im-slots, /Duplex + /ViewerPreferences from sk-duplex (decide tagged + n-up: maybe refuse; n-up=1 must stay byte-identical); conformance spelling `PDF/A-2a` everywhere; refused profiles fail identically. Gates: `bb settings` "moves the bytes" across all bindings; engine rows 2-up/4-up/fold/duplex; qpdf; bb wasm/capi/pod/embedders (+host/api-differences.txt).
### B1 — bundled font suite (Croscore + STIX Math + symbols)

 UA-origin @font-face sheet in kin naming `nome-font:` URLs; hosts serve embedded bytes (Rust include_bytes!, Go go:embed, Java jar resources, C# EmbeddedResource, C lib/pod linked); wasm: separate npm package @3sln/nome-fonts fetched lazily via the resolve loop; size budget measured. Generic map: serif→Tinos, sans-serif→Arimo, monospace→Cousine, system-ui→Arimo, ui-monospace→Cousine, cursive/fantasy→Arimo, math→STIX Two Math; aliases Arial/Helvetica→Arimo, Times/Times New Roman→Tinos, Courier/Courier New→Cousine; last per-char fallback = symbols. Pins: release/fonts.edn SHA-256 (gate) + runtime length+CRC32. Setting `font-sources`: bundled (default, deterministic) | bundled+system | system+bundled; local() only with system on. Licences: release/licenses/ + THIRD_PARTY_NOTICES.md. Add-on packs later: arabic/indic/cjk/emoji. Gate `bb fonts`.
### B2 — system FontSource

 hosts enumerate platform font dirs, read bytes via Blob; kin parses name/OS2, matches with nome.fontmatch; per-process index keyed on dir mtimes; wasm none. Update SPEC §5.2.
### C1 — resolver policy

 stock resolvers per host — files(root,{extensions}) with canonical-root confinement and symlink-escape denial; http({allowHosts,maxBytes,timeout,maxRedirects,denyPrivateAddrs}) SSRF-safe, no cross-host redirects; JS fetch equivalent; timeouts = named cached failed outcome.
### C2 — limits

 PIXELS per image (~64 Mpx) checked from headers before allocation (PNG, WebP, GIF, JPEG/JP2), PIXELS_TOTAL, FETCHES (rr-charge), TREE_DEPTH (dom.kin:211), IMPORT_DEPTH, per-stage wall-clock (host at stage boundaries); audit inflate output bounds (PNG IDAT vs IHDR, WOFF1 origLength), SVG use recursion; limits table generated from kin. Gates: bb limits per new kind; resolver-policy gate (traversal, symlink, private IP, oversize, timeout).
### C3 — RSS on 50k pages (P8.8)

 bench-doc; /usr/bin/time; per host with/without cells-drop resets; docs/research/arena-lifetime.md; name arena boundary in SPEC §2.2.
### C4 — fuzzing

 go test -fuzz over gen/go (HTML/CSS tokenizers & parsers, sfnt/CFF/GSUB/GPOS, WOFF/WOFF2, Brotli, inflate, PNG/GIF/WebP/JPEG/JP2, SVG, data URLs, full render with low limits); crashers → fixtures replayed by `bb fuzz-replay` across hosts.
### D — docs

 root README, docs/guide/{rust,go,java,csharp,js,c,cpp,pod,cli}.md, docs/{determinism,security,fonts,settings}.md, generated docs/css-support.md via `bb docs` (property tables + curated docs/support.edn status), examples/invoice and examples/report checked by a gate, research index fix (+ "Superseded by" banners; gate that every note is indexed), `bb docs --check` (snippets compiled against packaged artefacts).
### E — conformance

 test/reftests/<feature>/ with rel=match, rasterised with pinned pdftoppm on Linux; vendored WPT subset test/wpt/ (pinned commit, BSD-3 LICENSE, MANIFEST.edn, reftests only, expectations pass/fail/skip ratchet), Ahem font (CC0); gates bb reftest, bb wpt (sharded).
### F — release

 version.edn + bb version; 0.x policy (minor may change API/bytes; patch byte-identical + no API change via identity corpus + adapted bb api-diff); keep version out of PDF bytes. Artefacts: crate `nome` (or nome-pdf if taken), Go github.com/3sln/nome/go tag go/vX.Y.Z, Maven com.3sln:nome, NuGet Nome, npm @3sln/nome + @3sln/nome-fonts, GitHub Release (libnome + headers, pod, CLI, SHA256SUMS). CI Linux-only; macOS binaries at release time only (or zig cc cross). Release notes from ROADMAP D-rows. Pre-publish: release-audit, package-check (clean consumer renders examples/invoice byte-identically), version --check, api-diff, docs --check; dry runs only until the user says go.

## Order
1. Setup (D1191): commit this plan and track PR; LICENSE (MIT); read-only name availability checks (cargo search, npm view, NuGet, Maven); gates.yml → Linux; research index, supersession banners and index gate. Local gates run sequentially.
2. A0.
3. C1+C2.
4. B1, then B2.
5. F through dry runs.
6. Remaining A.
7. E.
8. C3+C4.
9. Remaining D, including `bb docs --check`.
10. 0.1.0 after go-ahead; make the repository public then.


## Step 1 results (D1191)

- Root `LICENSE` matches emon’s MIT wording exactly: copyright (c) 2026 3sln.
- ROADMAP track PR names every slice below; only this setup step is complete.
- The research index links every Markdown note recursively, including evidence
  READMEs and original-failure notes. `bb research-index` checks coverage,
  descriptions, duplicate entries and stale paths; `bb gates` discovers it as
  an ordinary gate. Scoped “Superseded by” banners point to later D-rows
  without rewriting historical measurements.
- The dispatch-only gates workflow uses `ubuntu-24.04` for both jobs. Its
  setup explicitly installs locales (en_US UTF-8 and Turkish ISO-8859-9),
  Poppler, qpdf, Node, Python 3, a JDK, .NET, Go, Rust and Babashka. The Go
  cache follows D1080’s repo-local cache. The locale helper accepts Linux and
  macOS locale spellings. No workflow is dispatched as part of this step.

Local validation: `research-index` (63 notes), `unit` (1,404 laws per
Go/Rust/C# target), `engine` (3,347 assertions), `identity`, `driver`, `check`
and `harnesses` (133 harnesses plus nine shared files) all exit 0 with no
`FAIL` in the final output. Three index mutations (missing top-level note,
missing nested evidence and empty description) each exit 1; the index is
restored byte-for-byte before emission and full unit/engine runs. Locale
helper probes cover Linux/macOS spellings, fallback priority, missing locales
and differing bytes; identity/driver exercise all four actual hosts under
UTF-8, C and Turkish ISO-8859-9. The first harnesses run correctly rejected
references to future task names in track PR; those are now labelled as future
gates, and the rerun passes. YAML parsing and Bash syntax checks pass locally;
the Ubuntu workflow itself remains unrun. No engine or host sources changed.
Post-commit drift must pass before push.

### Package-name queries

Checked **2026-10-28 America/Merida (2026-10-29 UTC)** using only read-only
queries. These observations mean no exact public package was found; they do
not reserve a name, prove permission to publish it, or rule out private,
reserved, unlisted or recently indexed packages. Recheck before release.

| Registry / intended name | Read-only query and result | Planning consequence |
|---|---|---|
| Cargo `nome` | `cargo search nome --limit 10` succeeded and returned related crates, with no exact `nome` row; the [exact crates.io API](https://crates.io/api/v1/crates/nome) returned HTTP 404. | Keep `nome` provisionally; `nome-pdf` remains the fallback if unavailable at release. |
| npm `@3sln/nome` | `npm view @3sln/nome --json` returned E404 (exit 1); a [public registry GET](https://registry.npmjs.org/@3sln%2fnome) also returned HTTP 404. | No public package found; verify scope rights before publishing. |
| NuGet `Nome` | [Public search API](https://azuresearch-usnc.nuget.org/query?q=packageid%3ANome&prerelease=true&take=20), including prereleases: `totalHits: 0`, `data: []`. | Keep `Nome` provisionally; verify identifier eligibility before publishing. |
| Maven `com.3sln:nome` | [search.maven.org exact group/artifact query](https://search.maven.org/solrsearch/select?q=g%3A%22com.3sln%22%20AND%20a%3A%22nome%22&rows=20&wt=json): `response.numFound: 0`, `docs: []`. | Keep the coordinates provisionally; namespace authorization is separate. |

No package upload, name reservation, release, or registry mutation was performed.
`@3sln/nome-fonts` is a future B1/F artifact, outside these four requested checks.

## A0 binding implementation (D1192)

C exposes `nome_medium_new`, `nome_render`, `nome_config_setting` and
`nome_config_limit`; C++ forwards them with owned PDF vectors and exceptions.
The wasm ABI adds the corresponding configuration and rendering exports, plus a
staged emitter. JS/TS exports `Medium` and `Engine.render`, awaits the existing
expansion/resource protocols, copies PDF bytes out of linear memory and releases
its temporary document/medium. The pod exposes `medium`, `render`, `emit`,
`config-setting` and `config-limit`; PDF bytes use its existing hex transport.
Client-controlled external resource resolution ends with `emit`.

All four main hosts accept configured limits using the seven existing lowercase
names. Building an engine installs them through the port; config wins over the
environment, and wasm needs no environment. Java and C# settings were actually
process-global despite SPEC §5.5; both settings and limits now use thread-local
storage, like Rust. **Go remains an explicit open part of A0:** its existing
settings installation is process-global, and limits currently follow it. Go has
no supported goroutine-local storage API; independent concurrent configurations
need an explicit execution-context design. An asynchronous clarification was
raised during implementation; no user decision has been assumed. Separate Go
processes retain isolation in the meantime.

The first wasm gate found a pre-existing discrepancy on the existing
`a-gradient-does-not-consume-an-image-index` corpus row: native resolve returned
2, while JS accumulated 3 over its deferred-resource rounds. Running the original
HEAD SDK against the module reproduced exactly that one discrepancy. Kin now
asks storage for a cached CSS slot's image identity and density, counts only
changed attachments, and still discovers SVG dependencies on an unchanged slot.
The new law covers unchanged slots, changed density and changed image handles.
Hosts add only the map reads for that command. No PDF/layout change is intended.
JS also forwards panic text without adding a `nome:` prefix, so a configured
limit breach has exactly the native Rust sentence; fatal-instance behavior is
unchanged.

`kin/scripts/binding-render` is shared test infrastructure called from the four
binding/embedder gates. It adapts the tracked acceptance invoice and audit report
with the tracked Latin subset font and logo embedded as data URLs, then compares
plain/tagged outputs and two fallback-medium geometries against Rust (six PDFs
per arm). The bounded subset avoids embedding a 397KiB font URL token; the first
unoptimized full-font experiment was stopped before any result was accepted.
Contradictory environment pokes prove native config precedence. Node/page breaches
are compared byte-for-byte as error text; all seven native limit spellings and
replacement are read back through the actual port. Java/C# thread isolation,
owned JS output, the raw wasm render export, awaited JS expander/resource calls,
and pod client-controlled resolve/emit have independent checks. C and pod render
probe builds use optimization so this is a practical real-document gate.

Final gate and mutation evidence is recorded under `data/d1192/`.

Final validation: 23 sequential foreground gates exit 0 with no `FAIL`, including
all four binding/embedder gates, unit (1405 per Go/Rust/C#), engine (3347/3347),
limits/settings, identity with the four-host locale matrix, driver/check/harnesses,
resources/cascade/computed/values/gradients, repeat/taskport, research-index and
acceptance-check (72/72). Seven comparison arms produce 42 PDFs identical to Rust;
14 configured node/page refusal sentences agree exactly. Four plain/tagged
invoice/report PDFs are unchanged from before the resolve-count correction.
Geometry controls use 106px blocks to distinguish first/subsequent rooms, and
distinct mode/direction values to expose swapped arguments. Four compiled
assertion-RED mutants (C setting, wasm limit, pod medium, kin retry accounting)
restore in `finally`; re-emission and full unit/engine follow restoration. The
original sources and removed mutation lock were verified before the final sweep.
No acceptance fixture, contract, reference or threshold was changed. Postcommit
drift runs before push. At D1192, Go execution-thread isolation remained open and PR.A0 was partial.
That scoped exception is superseded by the D1200 execution-context record below.

## C1 resolver policy (D1193)

All four native hosts and the JS SDK now expose opt-in `files` and `http`
resolvers. Configuration never registers either implicitly. The pure
`kin/resolverpolicy.kin` state machine owns URL admission, canonical component
confinement, extensions, every DNS address, redirect policy, byte ceilings and
outcome classification. Hosts perform canonicalization, DNS, pinned connections,
stream reads and monotonic clock I/O. Native URL/data adapters also use kin.

A file resolver pins its canonical root on first use. Traversal, sibling-prefix
matches, escaped symlinks and dangling symlink escapes produce Denied rather
than Absent. HTTP defaults to a 32 MiB response, 30 seconds, five redirects and
public addresses only. Each hop checks all answers and connects to an approved
address; transport automatic redirects and proxies are disabled. Cross-host
redirects require explicit allow-list membership. Timeouts become the cached
Failed outcome `resolver-timeout`. Browser JS fails closed when DNS inspection
and pinning are unavailable; an explicit `denyPrivateAddrs: false` opts into
browser fetch. The C/C++ and pod configuration APIs expose the same stock
factories; wasm exports the policy state machine for the SDK. Rust and Java use
the local curl executable for HTTP transport, with user curl configuration
disabled. Missing transport is a cached failure. See [security](../security.md).

The local-only `bb resolver-policy` gate exercises 26 cases in every native
host and JS: unregistered schemes, valid/missing files, root pinning, extension
refusals, traversal, static/dangling symlink escapes, private IPv4/IPv6, bounded
and unbounded-length oversized replies, timeout, same/cross-host redirects,
allow-list admission, redirect cycles, zero redirects and empty grants. Unit
laws supply mixed DNS answers and a redirect that changes to a private answer,
without relying on external DNS. The gate also checks cached failures, no
payload on refusal, browser fail-closed behavior, callback exceptions, secure
transport temporary directories and hostile curl configuration.

Four compiling mutations produce assertion-RED results: ignoring later DNS
answers, trusting an escaped canonical path, classifying timeout as absence,
and disabling the native default private-address denial. Sources restore in
`finally`; re-emission and full unit/engine run after restoration. Evidence,
including the preserved pre-change source hashes and four-host PDF inventory,
is in `data/d1193/`. No acceptance reference or threshold changes. C2 limits
remain the next separate slice; A0's Go configuration isolation issue remains
open.

Final C1 validation: 19 sequential foreground gates pass with exit 0 and no
`FAIL`, including all bindings/embedders, resolver-policy, acceptance-check and
acceptance verification (72/72), unit (1411 per Go/Rust/C#) and engine (3351).
The preserved D1192 drivers and final C1 drivers produce identical PDFs for all
1088 tracked HTML, small-document, book and SVG inputs in all four hosts.

## C2 production limits (D1194)

The kin catalog now includes `pixels` (64 Mpx), `pixels-total` (256 Mpx),
`fetches` (1024 completed external attempts), `tree-depth` (128),
`import-depth` (32) and `stage-ms` (300000). All native configurations and
bindings accept the same names. `bb limits-table` generates
[the limits table](../limits.md) from kin; its check runs in `bb limits`.

PNG, WebP, GIF, JPEG and JP2 headers are checked before allocation or image
passthrough; SVG/filter/mask raster planes check actual allocation dimensions.
Image admission occurs in serial resource order before parallel decoding.
Document-owned Cells carry fetch and source-pixel counters across registries;
Go/Java/C# also retain the registry across context access and resolve rounds,
matching Rust and preventing cached failures from becoming new fetches. Each
emission clones its source-pixel budget, so temporary raster planes cannot
accumulate across repeated identical emissions. Blur scratch buffers retain
individual allocation guards; emitted/nested raster planes consume the total.

DOM links check parent depth and the complete subtree on reparenting, including
shadow/template edges. Only container kinds supply child links: doctype, PI and
comment payloads reuse those arena fields and must never be followed as indices. Open-element checks close the inert-template parent-edge
bypass. The local gate parses 100k-deep ordinary and template sources in all four
hosts, including Rust. Configured tree grants above 256 are clamped in kin, and
that oversized-grant case also refuses cleanly. A 128 Mpx representation ceiling
keeps channel/scanline allocation arithmetic bounded even if pixels is raised.
CSS import checks run after cycle omission; SVG use cycles still omit, while
acyclic use/mask/pattern traversal checks depth. Secondary SVG composition keeps
its existing 64-level guard.

PNG IDAT inflation uses the exact IHDR filtered scanline bound, summing nonempty
Adam7 passes. Bit counts and sample cursors use 64-bit arithmetic before byte
division; a 50Mpx RGBA16 row otherwise overflowed a 32-bit bit count into a
negative, disabled inflate limit. A tiny-stream/wide-header fixture verifies
the positive 400000001-byte bound without allocating that image. ICC profile
inflation is resource-bounded. WOFF1 zlib output is
bounded by each table's origLength; the validated reconstructed font size is
checked before reconstruction. Existing inflater/GIF/WOFF2 caps remain in force.

Native hosts supply monotonic time at stage boundaries. Kin decides whether it
breached and normalizes error actual to the threshold plus one, making refusal
text identical despite different clock speeds. Wasm has no clock imports; the
raw ABI accepts elapsed nanoseconds. JS measures awaited expansion/resolution,
then uses separate projection/emission handles and releases the projection.
Raw fused render/emit callers remain responsible for supplied clock samples.
The check is at stage completion and does not preempt an in-progress call.

The parallel Task ports now propagate configured limits/settings into workers
and preserve the first failed submission's original error after joining all
workers. Previously Rust discarded panic payloads, Java lost worker exceptions,
C# wrapped them, and Go worker panics escaped the caller; that would defeat named
limit errors. `bb taskport` checks context visibility, caller preservation,
reversed completion order and exact named failures in serial and parallel.

Validation records and mutations are retained in `data/d1194/`; no acceptance
reference, fixture contract or threshold is changed.

Final C2 validation: 42 sequential foreground gates exit 0 with no `FAIL`.
All four native defaults agree with the thirteen-kind kin catalog. Low/default
probes cover every new kind, five bitmap headers and an actual SVG raster;
100k-deep ordinary/template documents and an oversized depth grant refuse cleanly
in every host. All bindings compare nine exact refusal sentences, including the
six new bounds and a 100k-deep source. Independent fixtures explicitly replace
persistent installed limits before lowering one; the reference also checks the
expected bound name, preventing shared stale limits from passing by agreement.

Seven compiling mutations produce targeted assertion-RED results: dropping
aggregate pixels, excluding failed fetches, removing the depth safety ceiling,
zeroing Go host clock facts, unbounding WOFF1/PNG inflation, and narrowing wide
PNG bit arithmetic. Sources restore in `finally`, with disk backups and hashes;
re-emission and exact-source unit (1418 per Go/Rust/C#) and engine (3363) follow.
The expanded PNG gate is 382/382 and WOFF is 109/109. All 72 acceptance documents
pass both checks and committed-metric verification. Full final inventory: 1088
tracked HTML, small-document, book and SVG inputs produce identical PDFs to the
frozen D1193 drivers in all four hosts. Reused baseline hashes are validated
against the D1193 kin source hash; every final output is rendered afresh.


## B1 bundled fonts (D1195)

The fourteen-file suite is unmodified and pinned in `release/fonts.edn`:
Apache-2.0 Croscore archive release 1.23 (Arimo/Tinos version 1.23,
Cousine version 1.21), STIX Two Math 2.13 and Noto Sans Symbols 2 version
2.003. Later Noto archive copies of Croscore have different licences; the
selected Apache release is intentional. Full licences and attribution notices
are in `release/licenses/` and `THIRD_PARTY_NOTICES.md`.

Kin owns the UA-origin `@font-face` sheet, exact `nome-font:` identities,
length/CRC32 admission, generic and compatible-alias mapping, style matching
and final per-character symbols fallback. Internal `nome-bundled …` family
names preserve author-name priority. Authored faces retain their old indices;
bundled loads do not change public external-resource resolve counts. An unused
font's legacy kern table no longer selects the feature-enabled text path for
an unrelated authored face. Engine rows and unit laws cover these distinctions.
The ordinary generic mapping now selects its named family rather than the old
first-face stand-in. `font-sources` defaults to `bundled`; both system priority
spellings are recognized and refused until B2, including native environment
selection. Configuration overrides the environment before resolve validates it.

Native hosts only transport embedded bytes: Go `go:embed`, Rust
`include_bytes!`, Java classpath/jar resources and C# `EmbeddedResource`.
The C library and pod link the Rust resources. Wasm includes metadata and
policy but no font bytes. The prepared, private `sdk/fonts` package layout
is `@3sln/nome-fonts`; the SDK loads it only when the existing deferred resolve
loop requests bundled font URLs. A document currently requests the whole UA
suite. No package is published. See [fonts](../fonts.md) for coverage and use.

`bb fonts` verifies SHA-256 pins, generated catalogues, length/CRC refusals,
all generic/alias mappings, 1,140 independent advance metrics against the
metric-compatible originals in twelve styles, four-host no-author-font text
and symbols PDFs, source-keyed public binding PDF receipts, embedded artifact
contents and wasm font exclusion. It measures native artifacts, wasm and a
local-only npm tarball. Original-font programs are not redistributed; the
metric oracle records their file hashes and integer advance/em ratios.

Four targeted mutants are assertion-RED: generic names treated as literals,
CRC comparison bypassed, one changed vendored byte and a disabled wasm pinned-asset
cache. Sources restore
byte-exactly in `finally`; re-emission and restored unit/engine follow.
Raw gate logs, source hashes and mutations are retained in `data/d1195/`.

The combined `repeat` gate exceeded its 900-second cap after Go and Rust
passed. Host shards retain every case and every repeat/reversal/process/task
runner check; `bb repeat --compare` requires all four complete shard counts
and hashes to agree. Each shard runs alone under its own 900-second cap.
Rust and C# probes are optimized, and Go serializes once per answer like
the other three harnesses. The capped diagnostic is retained beside the final logs.

The wasm binding probe found that raw synchronous rendering could not reuse
font bytes fetched for an earlier document. A module-owned cache now retains
only pinned font identities after kin validates length and CRC32. External
supplies remain document-scoped. A cold synchronous call refuses with
`bundled-fonts-require-resolve`; staged raw clients and the asynchronous SDK
resolve first. Warm raw invoice and no-author-font PDFs match Rust. The cache
mutant fails the explicit warm-render assertion; cleanup respects the dead
module after a fatal trap.

The MathML gate also found a pre-existing provenance guard mismatch: optional
CSS observation had been added after the original math capture. Removing only
that argument and independent branch reproduces every byte of the pinned D1157
observer. The guard now makes that comparison; no acceptance reference, metric
or threshold is edited. Hash evidence is in `data/d1195/math-observer.json`.

Final B1 corpus: all 1,088 inputs agree across Go/Rust/Java/C#. The 706
unaffected PDFs remain byte-identical to D1194; 375 previously painted no
embedded font program and now get bundled text/metrics. Seven books intentionally
remap explicit monospace code to Cousine. Every changed baseline Go PDF was
re-rendered and its SHA-256 checked against the preserved four-host evidence;
the complete list and resource counts are in `data/d1195/output-changes.json`.
The last cohort resumed from 249 saved comparisons after its 900-second cap;
no input or host was dropped. Native artifact, wasm and local-only fonts package
sizes and toolchains are recorded in `data/d1195/sizes.json` and [fonts](../fonts.md).
Wasm core: 8,451,605 bytes, no font payload; font files: 6,920,476 bytes;
fonts tarball: 3,782,027 bytes. The jar is executed from packaged resources.
No package is published and no GitHub workflow is dispatched.

Final restored-source verification: unit1,424 laws per Go/Rust/C# target,
engine3,366/3,366, fonts, all binding/embedder gates, acceptance-check and
acceptance verification72/72, touched font/text module gates, linebox264,
linebreak1,152,912, harnesses134+10 and research-index all pass with exit0 and
no `FAIL`. All final receipts name the same kin source hash; mutation backups
match the restored sources and `.mutation-lock` is absent. No historical
acceptance reference or threshold was changed. Postcommit drift runs before push.

## B2 system FontSource (D1196)

System lookup is opt-in through `bundled+system` or `system+bundled`; the
bundled default performs no directory enumeration. Authored families remain
first, and source priority applies within each requested family before moving
to the next family in its CSS list. Native hosts enumerate platform roots and
return directory/file facts and bounded file `Blob`s. `NOME_FONT_PATH` replaces
those roots for hermetic tests; empty means none. Wasm/browser return an empty
system inventory, including in either system-enabled mode.

Kin reads Unicode `name` records (typographic family preferred, full and
PostScript local names), OS/2 weight/width/italic/oblique fields and all TTC/OTC
members. TTC extraction rebases table offsets, pads tables and recomputes the
standalone head checksum adjustment. Directory and name offsets, collection
counts, names and file reads are bounded; malformed directory records and
partial UTF-16 names cannot enter the index. Existing `nome.fontpick`,
`nome.fontmatch` and `nome.textfaces` do the matching and text work.

A generated `kin.memo/arena-cache` retains immutable metadata snapshots under
a 1,048,576-cell bound. Its byte key includes sorted directory mtimes, missing
root identities and file path/mtime/size facts, including nested directories.
It copies on insertion/lookup and does not retain font programs. Computed
normal/pseudo font-family requests are deduplicated in the resolver state;
only their matching families' programs and explicit local candidates are read
into the document's ordinary resource/face tables. `local()` follows CSS source
order and accepts quoted names, identifier sequences and CSS escapes only with
system lookup enabled. Unknown or invalid local candidates continue to URLs.
Installed fonts and updates may change layout/PDF bytes; see [fonts](../fonts.md).

The hermetic `bb system-fonts` proof constructs renamed fonts and a two-member
TTC in a temporary directory using an independent standard-library sfnt writer.
All four native hosts must produce identical PDF bytes and pass qpdf, including
warm and reordered rendering. Explicit author-font oracles also compare exact
font programs, character maps, descriptors and geometry through qpdf JSON;
only existing face-index resource/synthetic font names differ (`F0` for an
author face versus `F14` after the bundled suite) and are normalized in that
oracle. This normalization is never used for four-host or regression inventory
comparisons. The optional `--smoke` additionally uses installed fonts and is
never a fixture oracle.

Engine rows exercise source priority, local aliases, URL fallback and real
same-process addition/removal invalidation. Native unit laws cover name/OS2
arithmetic, second TTC member offsets/extraction, malformed directories and
UTF-16, generic-vs-quoted requests, and cache key/copy behavior. Evidence and
restoration receipts are retained under `data/d1196/`.

Final review preserves B1's authored generic and compatible-alias mappings:
exact authored names have their own earlier sift, then mapped authored faces
precede either source. Four additional engine rows and four-host proof cases
cover Arial/sans-serif requests in both modes. The fourth mutation disables
that sift and fails the independent author-font oracle.

The initial name-parser mutation survived a length-only assertion; indexed
name-byte assertions now catch it. A later driver-cache audit found that lazy
emission could build a mutant under the previous generated-source key. Only
this task's contaminated entry was removed. B2's proof and mutation harnesses
now emit before cache lookup; all 1,789 current native driver source files
match the repository byte-for-byte. The frozen D1195 font-matching sources
match Git in all four hosts. Earlier passes and the interrupted pre-review
inventory remain separate under `data/d1196/pre-author-mapping/`.

Final validation: four compiling assertion-RED mutants restore exactly before
emission, unit 1,430 per Go/Rust/C# and engine 3,380/3,380. All 42 required/affected
foreground gates pass with exit0 and no `FAIL`, including all bindings,
fonts, hermetic system-font proofs, separate installed-font smoke, both
acceptance modes 72/72 and research-index 63. No acceptance reference, metric,
contract or threshold changes.

The complete D1195 inventory is 1,089 inputs: its earlier 1,088 plus the
B1-added bundled-font fixture. The latter had no cached inventory receipt;
source-verified preserved D1195 drivers render its baseline directly in all
four hosts. The inventory helper now applies the same strict before/after
byte contract to cached and freshly rendered baselines. Every final PDF is
rendered afresh: all 1,089 inputs remain byte-identical in Go/Rust/Java/C#,
4,356 unchanged comparisons. Source hashes, artifact provenance, mutation
receipts and all final logs are in `data/d1196/`. No workflow was dispatched,
package published, name reserved, tag pushed or GitHub release created.
Postcommit drift runs before pushing main.


## F release tooling (D1197)

The release slice is bounded to local package builds, installed consumers and
dry runs. The single version source, conservative API snapshot and tagged
patch policy, font audit/inventory, ROADMAP release notes, native CLI, registry
manifests and four prepared workflows are described in
[releasing](../releasing.md). The CLI uses Config and the stock resolvers;
argument/file transport is its only host work. SPEC §1 now includes it.

The Maven artifact is built by maven-compiler-plugin (not merely a parallel
javac path) and carries Automatic-Module-Name `nome`. Go assembly rewrites every
`nome/...` import and puts generated packages under internal/. All native
packages carry pinned font payloads/licences; wasm and the separate fonts
package install together in the npm consumer. Package consumers compile/link
C and C++, load the pod, execute the CLI, and render the example invoice.

Verification is conservative: every path requests the complete gate map;
NOME_VERIFY_ON_PUSH is opt-in. Drafting has no push trigger at this stage.
Manual publish workflow runs always pass --dry-run and upload nothing.
Linux builds Linux/Windows/ARM Linux; macOS jobs exist only in the release
workflow. That matrix is prepared, not a claim of executed cross-platform CI.
Registry publish paths are adapted from emon, with exact-version skips and
conflict refusal, while local Maven/NuGet dry runs perform only verify/pack.
Missing local credentials are reported without preventing credential-free
build verification. No registry mutation is attempted.

Local validation evidence is retained under `data/d1197/`. The final decision
row records completed gates, mutation restoration and four-host byte proofs.
No acceptance contract, threshold or reference is changed; no workflow,
publication, upload, name reservation, tag push or GitHub release is performed.


F local results: all nine package hosts build. Every clean installed invoice
consumer (Rust crate, isolated Go proxy, Maven jar/POM, NuGet feed, both npm
payloads, C/C++, pod and CLI) emits SHA-256
`66d1dab184771998b253f7b13eab4be3ef373e5e814f6fcb97e9faf6526929f2`.
Maven compiler 3.13.0 compiles all 386 shipped Java files with release 21;
the jar has Automatic-Module-Name `nome` and fourteen exact font resources.
Cargo and both npm tarballs pass their native publish --dry-run commands.
Maven/NuGet dry runs rebuild using verify/pack without signing or uploading.
All nine host dry-run entry points exit 0. Missing registry credentials are
reported; these local runs do not prove future permission to publish.
A stale Maven-version sentinel is removed before bundling the current version.

Five assertion-RED mutants cover patch arithmetic, ignored C types, a changed
font pin, first-page-only draft lookup and ignored CLI limits. The last mutant
compiles and fails the actual packaged CLI refusal assertion. Each target is
restored byte-for-byte in finally; the mutation lock is removed and emission
and full unit/engine verification follow restoration. Tool laws cover malformed
version refusal before any write, source API declarations and callback types,
release transition rules, draft pagination and workflow dry-run boundaries.

All 1,089 prior inputs remain byte-identical in Go/Rust/Java/C#: 4,356 unchanged
comparisons, zero exceptions. D1196 hashes are reused only after their runtime
hash matches; every final PDF is rendered afresh, cached driver sources are
verified, and the four native implementation trees match D1196 exactly. The
1.6 MB Filter Effects specification is retained in the final cohort; every
cohort finishes under its ordinary 900-second cap. Both acceptance modes pass
72/72 without any fixture/reference/threshold edit. Full raw gate receipts,
mutation logs, inventory hashes, source hashes and package sizes are under
`data/d1197/`. The prepared cross-target workflow matrix remains unexecuted.

## A extension admission (D1198)

The default-off setting now governs registered `-nome-` property resolution,
prefixed descriptor preparation, and `@-nome-pdf` emission in kin. Five property
metadata rows follow the existing standard table, preserving every old property
ID and canonical stylesheet cache. Both metadata/grammar generators use the
same vocabulary; candidate layout semantics remain P6.8 work rather than being
implied by admission. Standard and custom properties keep their existing paths.

Applicable document sheets retain typed PDF preferences in seven-cell cascade
metadata rows with a distinct negative marker. They travel through the existing
host-owned arena into kin emission; hosts only bind that table. Fetched/imported
sheets use the same preparation. Invalid/unknown/important descriptors and
shadow-scoped preferences cannot enter the catalog. The writer keeps catalog
keys separate from viewer keys, preserves explicit false values, bounds positive
copy counts before multiplication, and merges PDF/UA's required title preference
without duplicate dictionary keys. Hiding that title refuses with the named
error `extensions-pdf-ua-title-hidden`. Details are in [settings](../settings.md).

The new engine rows first reproduce unresolved on-state properties and absent
PDF preferences. Pure laws cover default-off lookup and stale metadata, descriptor
preparation, CSS escapes/case folding, descriptor-local name domains, booleans,
complete values and copy-count overflow. Real binding controls render the same
source with extensions off/on, require changed bytes, and compare both outputs
through every binding; `bb settings` checks only source-current receipts and
qpdf-validated controls.

Review found that a polynomial hash was insufficient for booleans: the decoded
identifier `s\91 ue` collides exactly with `true`. Exact ASCII-folded code-point
comparison replaces it; a new law and independent arithmetic proof retain that
case. Four final compiling assertion-RED mutants cover the flag, boolean value,
descriptor pruning and positive integer range. They restore byte-exactly before
re-emission and final unit1435 per Go/Rust/C# and engine3397/3397 verification.

All35 final required/affected foreground gates exit0 with no FAIL, including all
bindings, settings, fonts, both acceptance modes72/72, and local package-check.
Seven binding arms produce63 PDFs identical to Rust; the extension controls move
the bytes and pass qpdf. All nine clean package consumers preserve the invoice
SHA66d1dab1…6929f2. The attempted nonexistent bookmark task is retained as a
separate diagnostic; the actual destination gate passes, and bookmark laws and
engine cases pass. No acceptance reference, metric, contract or threshold changes.

All1089 prior HTML/small-document/book/SVG inputs remain byte-identical in all
four hosts:4356 unchanged comparisons. Every final PDF is rendered afresh;
baseline receipts are reused only after their runtime/input hashes match D1197.
All1837 copied source/font files in the current drivers match the repository,
including the new generated modules. Evidence is in data/d1198. Imposition and
Go execution contexts remain separate commits. Postcommit drift precedes push;
no workflow, publication, upload, tag push or release is performed.

## A imposition and duplex (D1199)

Kin now wraps each logical page in a Form XObject for n-up emission and places
it onto physical sheet sides using im-order/im-slots (the same sheet-count
arithmetic underlying rd-sheets). Original programs, resource dictionaries and
clipping boxes stay with the logical page. Cells use maximum page dimensions,
no scaling and top-left alignment. Folio mode supports two-up with blank padding;
other fold grids refuse imposition-unsupported-fold. Short-edge verso rotation
also transforms annotation rectangles and destination points. Links target
physical sides; outlines retain logical hierarchy and order.

Nondefault configured duplex writes the single viewer-preference dictionary
with extensions off as well as on, and overrides stylesheet duplex. Default
simplex alone retains the old bytes. Tagged n-up refuses imposition-tagged-pdf,
including tagged PDF/A and PDF/UA. This follows ISO 32000 logical structure:
moving marked content into Forms needs MCR/Stm/StructParents remapping to retain
a valid structure tree. We refuse until that mapping is implemented; we never
silently discard the accessibility structure. See [settings](../settings.md)
and [ISO 32000-2 §14](https://pdf-issues.pdfa.org/32000-2-2020/clause14.html).

Before implementation, engine checks reproduced missing Forms, physical sides,
duplex and named refusals (10/28). The independent five-page oracle uses original
D1198 decoded programs/resources plus fixed PDF-point slot matrices, not the
production planner, to check all four hosts. It checks Form identity, exact
placement/order, page-local resources, URI rectangles, internal destinations,
outline hierarchy/order, duplex and qpdf. One-up is pinned to the four-host
pre-change SHA a60956e16a99cef8ad91124800badb11ccfc0cfcd5743c16071aa14cc5a02619.
Binding scenarios include the same settings and a resource-rich invoice.

Four compiling assertion-RED mutants cover slot selection, short-edge sign,
actual Form emission and duplex. They restore byte-exactly before re-emission,
unit1441 in each of Go/Rust/C#, and engine3425/3425. All28 required/affected
foreground gates pass, including the source-current settings oracle, all bindings,
fonts, both acceptance modes72/72 and all nine clean package consumers. The119
binding PDFs match Rust and all11 refusals agree per arm. Invoice consumers keep
SHA66d1dab1…6929f2. The API snapshot refresh records behavior-note text only.

All1089 prior inputs remain byte-identical in four hosts (4356 comparisons),
plus the new five-page default control in all four (1090 inputs/4360 comparisons
in the complete receipts). Baseline reuse validates runtime/input hashes; every
current PDF is rendered afresh. All1843 copied driver source/font files match the
final tree. The independent placement oracle verifies28 PDFs across four hosts;
qpdf checks both oracle and binding controls. Raw gates, mutations, source hashes,
original logical-page oracle and corpus receipts are in data/d1199. No acceptance
contract, reference or threshold changes. Postcommit drift precedes the push;
Go execution-context isolation remains the separate A0 task.

## A0 Go execution contexts (D1200)

Go engines now freeze their own configured settings/limits in an immutable port
context. SDK entries bind a private native thread frame and restore the previous
frame on return or panic. A goroutine is pinned only for that structured scope;
OS thread identity is native I/O (Darwin/Linux/Windows), with a named refusal on
other Go platforms. The current-frame read also pins briefly so an unscoped
caller cannot migrate between identifying and reading a thread. Nested calls on
the same engine retain the frame; other engines and task workers receive copies.
Task contexts propagate in serial and parallel modes and preserve original
first-submission failures. Independent renders overlap without a global render
lock. All setting/limit policy stays in kin; the host owns storage and scheduling.

Unmarshaled documents start with a default query context. Config.SettingOf
also resolves unspecified inputs from environment/defaults rather than another
engine. Documents retain their originating engine context for queries without an engine
argument. Staged calls may enter from different goroutines; a mutable Document
still needs exclusive access during stages/lazy queries. Unspecified inputs use
environment/defaults rather than the last constructor. Legacy unscoped port
probes keep process defaults behind a mutex solely for diagnostic compatibility;
constructing an engine never changes an active execution, including nested ones.
Every subset harness now copies platform port files along with port.go. The
unreleased API snapshot records the port context plumbing and private Config
field; main embedder method signatures remain unchanged.

The race-enabled go-context gate checks simultaneously blocked expander callbacks
with distinct settings/limits while another engine constructs/renders; repeated
shared-engine renders, concurrent constructors, immutable Config snapshots,
node-limit refusal identity, nested/panic restoration, staged calls across
goroutines, document property lookup, defaults/environment precedence and worker
inheritance/isolation. The overlap barrier also prevents accidental serialization.

Both constructor-interference engine regressions first fail (0/2) on D1199.
The restored final tree passes unit1441 per Go/Rust/C# and engine3427/3427.
Five compiling assertion-RED mutants cover native thread-key collision, aliased
context inputs, nested restoration, worker inheritance and thread-frame cleanup.
Every mutant restores in finally before re-emission and exact-source unit/engine
verification. The native race gate passes all five tests, and its complete test
program cross-compiles for Linux and Windows; this machine executes Darwin.

Required/affected gates, complete repeatability proofs, all bindings, the settings
oracle, fonts/system fonts, both acceptance modes72/72 and all nine clean package
consumers pass. The119 binding PDFs match Rust and all11 refusals agree per arm;
clean consumers retain invoice SHA66d1dab1…6929f2. All1090 prior HTML/small-doc/
book/SVG inputs remain byte-identical in all four hosts:4360 fresh comparisons.
Every1847 copied driver source/font file matches the final tree. The API snapshot
records the new port context plumbing and private Config field; main SDK method
signatures stay the same. No acceptance contract, reference or threshold changes.

Raw gate/host-proof logs, mutations, native runtime provenance, source hashes and
complete corpus receipts are in data/d1200. Postcommit drift precedes push; task
temporaries are cleaned after successful verification.

The combined repeat run reaches its900-second cap after complete Go/Rust/Java
proofs. Those successful arms are retained with their original capped-log hash;
the complete C# host shard and repeat --compare finish the same proof. All183
cases and all within-process, reverse-order, separate-process and parallel passes
remain. Every host has dump -1722382953. This changes the scheduling envelope,
not the test cases, comparisons or thresholds.

## C3 arena lifetime (D1201)

The existing round-entry resets are now named in SPEC §2.2.
[The arena lifetime report](arena-lifetime.md) records three alternating
reset/retention pairs in every host for a deterministic 50,000-page document,
including full rendering and a separate projection transcript. All 24 PDFs
(16,137,475 bytes each) agree, as do all 24 complete winning transcripts.
The recorder uses macOS `/usr/bin/time -l` (Linux `-v`) and counts arena
creation/backing-buffer growth through the end of projection, rather than
mislabel GC counts or page faults as object allocation counts.

Retaining old round buffers preserves logical indices but keeps 3,803,056
additional cells live and increases buffer allocations in every host. No
new pool abstraction is justified. NODES stays 1,000,000; this fragment-focused
workload never breaches it and cannot determine the DOM cost of an arbitrary
50,000-page book. The document uses 500 paragraphs of 100 pages. Separate
single-paragraph diagnostics expose line-span and emitter scanning costs;
those timings are retained separately, not pooled with the final workload.

`bb arena-check` checks eight small PDF arms, actual page counts, allocation
measurements, retention, replacement allocations and an 8 GiB RSS ceiling.
Three compiled experiment mutations are assertion-RED and restore byte-exactly
before emission and the final full unit/engine runs. All production kin,
generated and host sources remain unchanged from D1200. Evidence is retained
in `data/d1201/`; no acceptance fixture, reference, contract or threshold changes.

Final C3 verification: all required/affected gates pass, including all four
binding/embedder gates, fonts, both acceptance modes72/72, package-check,
unit1441 per Go/Rust/C# and engine3427/3427. All1090 prior inputs remain
byte-identical across Go/Rust/Java/C#:4360 fresh comparisons. Copied driver
sources match the repository. All23 precommit bounded checks/cohorts exit0
without FAIL; postcommit drift precedes push. No workflow, upload, publication,
tag push or release creation is performed.


## E conformance (D1205)

`bb reftest` and `bb wpt` share an offline static-match runner. Every test and
reference renders through Go/Rust/Java/C#, must agree in PDF bytes, and is
compared page by page with version-pinned pdftoppm. The local corpus seeds all
15 requested feature families. WPT is pinned to
`7a1a52c0470d69eb825d5f07808fc36118563a48`, retains BSD-3-Clause and CC0 Ahem
licenses and hashes every dependency. The 26 selected cases include two explicit
installed-font skips; 9/24 executed tests match (37.5%). All 14 requested suite
names are accounted for: css-gcpm has only 20 manual tests at this pin and is
excluded with a suite-level reason, rather than converted into nome-authored WPT
references. Local margin-box/counter/generated-content seeds cover that domain.

[Conformance documentation](../conformance.md) records each suite's rate,
expectations, resource/base transport, tolerances, sharding, mutation controls
and platform limits. Linux Poppler 24.02.0 is configured but unexecuted here;
local measurements use macOS Poppler 26.08.0. This subset is smoke coverage, not
full CSS conformance. Expected differences remain work for future engine fixes.
No production kin, generated or host source changes are required. General
fragment assertions remain P8.1. Evidence is retained under `data/d1205/`.

Final E verification: 30 final sequential foreground checks/cohorts exit 0
without `FAIL`, plus eight separately bounded large-document host jobs. Unit
passes 1,455 laws per Go/Rust/C# target, engine 3,451/3,451, and repeat retains
all 183 cases per host with dump 141878200 under its 1,800-second cap. Both
acceptance modes pass 72/72 without reference or tolerance edits. Bindings compare
119 PDFs to Rust and 11 refusal cases per arm; all nine installed package
consumers retain invoice SHA 66d1dab1…6929f2. The WPT shard union reproduces the
full results, PDF hashes and pixel metrics exactly.

All 1,090 prior HTML/small-document/book/SVG inputs remain byte-identical across
four hosts: 4,360 unchanged host comparisons, 8,720 PDFs in completed proofs.
All 2,472 production/generated/host/driver source files are unchanged from D1204,
so the baseline and final renderers are the same source-identical binaries;
both arms render afresh. Source fingerprints and full input/output receipts are
retained, with inventory JSON compressed to `.json.gz`.

The original inventory attempts include two 900-second cohort caps and a
180-second Go transport timeout, retained in `gate-diagnostics.json`. Source
hashes validate resumed checkpoints. The complete Filter Effects specification
took nearly 900 seconds for eight successful host jobs together in this run, leaving no
room for a whole cohort. Its eight foreground host jobs therefore run separately,
each preserving the ordinary 180-second render timeout and 900-second outer cap.
Every before/after host emits the identical 3,284,751-byte PDF, SHA
43fca3f11f4b47d220a3f73ca5bb7df50b3be9b32912ee8e8c9a5faf2f38d0d0.
`large-input-shards/receipts.json` records all eight exact command arrays,
timings, source hashes and PDF hashes; the verified result is linked from the
inventory checkpoint before the remaining cases resume. No case, comparison,
engine limit or raster threshold is removed or relaxed. Capped task-owned
scratch directories are identified and cleaned after their child processes end.

Five targeted mutations are assertion-RED and restore exact final source hashes
before emission and full unit/engine verification. No mutation lock remains.
Postcommit drift precedes the push; no workflow, registry publication, artifact
upload, tag push or release creation is performed.

## D adopter documentation (D1206)

The root README positions nome for SPEC §1.3's small/medium document workload,
lists intended registry coordinates as unpublished, and links all nine SDK/CLI
quickstarts. The guides consume local release artifacts and share exact source
files under `docs/snippets/`. Determinism, resolver security, font sources,
settings and the generated limits table now form the adopter policy reference.
Historical research remains evidence rather than install instructions.

`bb docs` generates `docs/css-support.md` from kin property metadata and named
computed-keyword decoder tables, plus curated `docs/support.edn` statuses. The
reference distinguishes recognition from rendering, leaves unclassified
properties unverified, and links bounded implementations and remaining work
to decisions, research and the parking lot. Its measured baseline is explicit:
72 acceptance documents, 9/24 selected WPT matches, 15 known differences, two
case skips and the manual-only gcpm suite skip at D1205. It makes no claim of
full CSS or cross-platform raster conformance.

`bb docs --check` checks generated tables, local links and every fenced block in
the root README and non-research docs. Verified fences must equal registered
snippet source; other fences explicitly say unverified with a reason. Clean
consumers compile/execute all nine quickstarts against freshly rebuilt
`bb package` artifacts and compare the resulting invoice PDF. C and C++ are
compiled independently; JS consumes both npm artifacts; pod and shell execute
through their runtimes. Research commands remain outside this adopter contract.

Both self-contained examples retain source and PDF: a one-page invoice and a
two-page report. Every docs generation/check renders both in all four native
hosts, requires exact host and checked-in byte agreement, and checks qpdf,
page counts and extracted content. The invoice retains its D1197 consumer SHA
`66d1dab184771998b253f7b13eab4be3ef373e5e814f6fcb97e9faf6526929f2`.
The CI gate map carries docs' `--check` arguments into its plan; both prepared
workflow runners and the sequential local gate runner execute verification.
No workflow is dispatched.

Eight targeted RED controls cover generated-property loss, source/display
drift, unclassified fences, stale example bytes, a compiling snippet rendering
the wrong document, missing check arguments and lost CI argument forwarding.
They restore byte-for-byte in `finally` and remove `.mutation-lock` before
re-emission and full unit/engine verification. Raw logs, restoration hashes,
packaged snippet/example receipts and final gate results are in `data/d1206/`.
No engine, generated host source, font pin, acceptance reference, threshold or
contract changes. Publication remains the separately authorized PR.F work.

Final D validation: all required foreground gates pass, including unit 1,455 per
Go/Rust/C# target, engine 3,451, both acceptance modes 72/72, every binding, fonts,
fuzz-replay 86/344, clean package consumers and the exact displayed quickstarts.
Repeat retains 183 cases per host with dump141878200 in 1,071 seconds under its
1,800-second cap. Both invoice and report also match through all nine packaged
quickstarts. All 1,090 established regression inputs remain byte-identical across
four hosts: 4,360 fresh after-PDF comparisons against source-verified D1205 hashes.

The newly vendored conformance inputs retain their existing transport: UTF-8-sig,
directory base and pinned Ahem. Complete current WPT/reftest receipts are identical
to D1205, including every test/reference PDF hash, pixel metric, outcome and skip.
The initial attempt to feed raw WPT files to the generic inventory is retained
as a diagnostic: C# file I/O consumes a BOM that other generic drivers preserve.
A separate decoded-input control proves four-host equality; no product engine or
host code changes. The old 1,090-input inventory and canonical conformance coverage
together keep every intended case and all original renderer/raster bounds. The
BOM caveat is documented for adopters and parked for generic driver alignment.
The large Filter Effects document hit the recorder’s 180-second transport timeout;
original failures remain diagnostic. Four isolated host jobs use the brief’s 900-second
foreground gate cap, with Java constrained to a 1 GiB heap. Every complete PDF is
3,284,751 bytes with SHA 43fca3f1…38d0d0. Their source-verified receipts link into
the resumed checkpoint; ordinary inventory renders retain their 180-second timeout.
No engine setting, renderer limit, raster tolerance or input is weakened.

All 2,652 selected tracked source/font files remain byte-identical to the
starting tree. No production engine, generated library, host or binding source,
font pin, acceptance contract/reference or threshold changes. Final receipts and
the original diagnostic are in data/d1206; postcommit drift precedes pushing main.
