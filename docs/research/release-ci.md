# Release and CI parity with emon (D1459, D1486)

The owner asked for nome's versioning, publication and CI to mirror emon's.
D1191/D1197 had copied emon's earlier shape (bump/draft/publish workflows, a
`release` environment, an npm token). emon has since moved to a single release
input: a change to `version.edn` on `main` verifies that commit in full and
publishes everything from one pipeline (emon D886, D882, D905, D936-D941). This
note compares the two systems piece by piece as read on 2026-12-02 (emon at
3e1ed229, "Release 0.3.0-preview.3"; nome at 8bbb90dd) and records what D1459
did about each. emon was only read.

## Gap table

| emon piece | nome before D1459 | D1459 action |
|---|---|---|
| `version.edn` single source; `bb version set\|bump\|--check` | same, with an explicit inventory of 14 version fields in 9 manifests that `set` rewrites | **kept**. emon's later scheme (tracked manifests hold `0.0.0-dev`, packaging stamps copies) is not adopted: nome's gates (`unit`, `package-check`, `cli`, `capi`, `pod`) build the tracked manifests directly, and a stamped copy would have to be threaded through each. A bump commit touches the inventory as well as `version.edn`, which is what starts a release either way. |
| Bump = edit `version.edn` on `main` (no bot pushes `main`) | `bump.yml`: dispatch, the bot commits the bump and a ROADMAP row and pushes `main` | **replaced**: `bump.yml` removed; bump locally with `bb version bump`, record the D-row, push or merge. |
| `release.yml`: push on `version.edn` + dispatch (`version`, `only`, `dry_run` default true); `bb release-ops prepare` | none (`draft.yml` drafted a release for the owner to publish) | **added**, with one nome-only guard: a push releases only when the repository variable `NOME_RELEASE_ON_PUSH` is `true` (the owner's go-ahead; 0.1.0 is already in `version.edn`, so the first release is a dispatch). `draft.yml` removed. |
| `release-run.yml`: verify (full) → assets (tag + published release + archives) → crates/npm/nuget/maven/go/pub → summary | `publish.yml`: on `release: published`, environment `release` with a reviewer, binaries cross-built, `jq` summary | **replaced** by `release-run.yml`: verify full → `native` + `packs` → `assets` (`bb release-ops archive`, `release-notes`, `release`) → five registry jobs → `bb release-ops summary`. Every mutation passes `--dry-run` from one `DRY_FLAG`. |
| No deployment environment (emon D882) | environment `release`, required reviewer | **dropped**, as emon; the go-ahead is `NOME_RELEASE_ON_PUSH` or `dry_run=false`. |
| `verify.yml`: `scoped` (base = newest verified first-parent ancestor, `bb ci verify-plan`) and `full`; `paths-ignore: version.edn`; posts `emon/verified` | full gate map on every run; posts `nome/verified`; its `! grep -q FAIL` checks were not on the last line of their scripts, so under `set -e` a FAIL in the core log, a repeat arm or a driverdocs kind did not fail the job | **adapted**: `mode` input, `bb ci verify-plan` (scoped: a diff of `:pr :none` paths alone plans no gate, anything else plans the whole map), version-only pushes left to the release; the FAIL checks are now `if grep -q FAIL ...; then exit 1; fi`. |
| Archives built by verify when affected, `emon/archives` status, `fetch-archives` from the verified run | binaries built inside `publish.yml` | **adapted**: the release run builds them (`native.yml`) after its own full verification, so there is no archives status to trust; `nome/archives` stays unused. |
| `native.yml`: native deps (Tesseract, pdfium) per triple, CLI, mobile, platform adapters | `publish.yml` matrix: Linux arm64 via Zig, Windows via MinGW, macOS 14/15-intel | **added** `native.yml` (dispatch + call): Linux x86_64 and arm64 (`ubuntu-24.04-arm`, no Zig), Windows MinGW cross, macOS 15 arm64 and 15-intel; c, pod, cli archives. Native deps, mobile and platform OCR adapters do not apply. |
| `packs.yml`: model packs to R2 + a GitHub `packs` release mirror, verified | `bb package --host packs` built the resource packs; nothing shipped them | **added** `packs.yml`: fetch every pinned member, build all 21 packs against their `release/resources.tsv` pins (`NOME_PACKS_REQUIRE_ALL=1`), attach them to the versioned release. No R2 bucket or `EMON_S3_*` secrets: nome has no mirror. |
| `pages.yml`: the site from `main` (`bb site --out _site --check`), deploy to Pages | none | **added** `pages.yml` and `bb site` (tools/site.py): README, adopter docs, guides, examples, rendered by GitHub's Jekyll action; builds on every push, deploys on dispatch or when `NOME_PAGES_ON_PUSH` is `true`. |
| `pr.yml`: plan from `ci/gate-map.edn`, fast core, planned gates (`--fast`), verdict | none | **added** `pr.yml`: `bb ci pr-plan` over `ci/gate-map.edn` `:pr :rules`, the always-cheap sweep (`bb ci cheap`), the heavy remote-safe gates through `gates.yml` (now also `workflow_call`), verdict. nome gates have no `--fast` variants; an unmapped path requests every heavy gate instead of failing. |
| `ci/gate-map.edn` path → shard map | every path → every gate | **extended** with `:pr` (`:cheap`, `:heavy`, `:none`, `:rules`); `:gates` and `bb ci plan` unchanged. |
| `gates.yml`-like remote runs | `gates.yml` + `kin/scripts/remote-gates` (ci-tmp pushes, the inventory) | **kept**; only a `workflow_call` trigger was added (`inputs.gates || github.event.inputs.gates`), so push and dispatch behave as before. |
| crates job (`CARGO_REGISTRY_TOKEN`) | same | **kept** (no environment). |
| npm: Trusted Publishing (OIDC), npm ≥ 11.5.1, provenance; three packages | `NPM_TOKEN`; two packages (`@3sln/nome`, `@3sln/nome-fonts`) although `@3sln/nome`'s `peerDependencies` name ten more | **adapted**: OIDC (token only if `NPM_TOKEN` is set), twelve packages, peers first; new package hosts `hyphenation` and `font-packs` build `@3sln/nome-hyphenation` and the nine `@3sln/nome-fonts-*`. |
| NuGet: Trusted Publishing via `NuGet/login`, policy on `release-run.yml`, `NUGET_USER` var or secret | same login, policy on `publish.yml`; only `Nome` pushed although `Nome.Slim` is built | **adapted**: policy workflow `release-run.yml`, `vars.NUGET_USER \|\| secrets.NUGET_USER`, `Nome` and `Nome.Slim`. |
| Maven Central (`MAVEN_CENTRAL_*`, `MAVEN_GPG_*`) | same | **kept**. |
| Go: tag-only commit + `go/vX.Y.Z` | same | **kept**. |
| `pub.yml` (Dart, pub.dev), `multishot.yml` (OCR qualification), `pub_first.clj` | — | **not applicable** (no Dart package, no OCR). |
| `.github/actions/babashka` (Maven/git deps cache) | `DeLaGuardo/setup-clojure` directly | **not needed**: nome's `bb.edn` has no `:deps`. |
| `gpg_key.clj` (make and publish a signing key) | — | **not needed**: the organization's `MAVEN_GPG_*` secrets are emon's key. |
| Release notes from DEVLOG and commits | `bb release-notes` from ROADMAP D-rows | **kept**: ROADMAP's decision log is nome's DEVLOG. |
| Summary with partial-publish guidance | `jq` over `needs` | **replaced** by `bb release-ops summary` (emon's table and recovery steps). |
| Organization-level secrets | same names, `release` environment | **same names**, no environment; `NPM_TOKEN` no longer required. |

## What was checked locally (no upload)

The workflows were not run on GitHub: they need the repository's Actions, and
every publishing path is the owner's. `actionlint` 1.7.12 is clean over all
nine workflows (`gates.yml`'s two pre-existing shellcheck notes are ignored by
path in `.github/actionlint.yaml`). `bb release-check` holds 56 laws, including
the workflow guards above and `release_ops`'s decisions. The package builds and
registry dry runs are listed in the D1459 row of ROADMAP.md.

## The remaining differences (D1486, 2026-12-03)

The owner asked again (2026-12-03, release on hold) for nome's release CI to
MIRROR emon's: versions stamped from `version.edn`, the same workflow set and
guards, the same publishing flow, and a Dart distribution if it is easy. emon was
read at the same commit as above (only read). The table lists every difference
D1459 left, and what D1486 did. "Kept" rows are nome-specific on purpose.

| Area | emon | nome after D1459 | D1486 |
|---|---|---|---|
| Version stamping | tracked manifests, the C/pod strings and the unit manifest hold `0.0.0-dev`; `bb version set\|bump` writes `version.edn` alone; packagers stamp staged copies; `--check` refuses a hard-coded version and checks `dist/stage` | 14 version fields in 9 files rewritten by `bb version set`; a bump commit touched all of them | **mirrored**: every tracked field is `0.0.0-dev` (plus the Dart pubspec and hook table: 16 targets in 14 files); `tools/package.py` `put`/`rust_tree`, `sdk/hyphenation/prepare.py`, `sdk/font-packs/prepare.py` and `bb dart --stamp` stamp copies; `bb version --check TAG [--source-only]`, `--stamp`, `--stamp-copy`; `kin/scripts/font-catalog` writes the placeholder; release-check holds that the stamped set is the inventory's. Guides write `<version>`, the site shows the real one. |
| Workflow set | release, release-run, verify, native, packs, pages, pr, pub, multishot | the same less pub and multishot | **pub.yml added**; multishot stays n/a (OCR qualification) |
| Action pins | commit SHAs in the release path | tags (`@v4`, `@13.4`, `NuGet/login@v1`) | **mirrored**: emon's SHAs in release, release-run, pub, native, packs, verify and the setup action (dtolnay/rust-toolchain stays on its version tag, as in emon); a release-check law |
| `only` / registries | `assets,crates,npm,nuget,maven,go,pub` | no `pub` | **mirrored** |
| Pipeline permissions | `actions: write` (the pub dispatch) | `actions: read` | **mirrored** |
| Registry job conditions | `verify` success, or skipped on a retry, AND `assets` success | `assets` success only (equivalent through `assets`) | **mirrored** literally |
| Dart tree asset | `bb release-ops dart`: stamped publishable tree + the C bundles' SHA-256 table, `emon-dart-V.tar.gz`, SHA256SUMS rewritten | none | **mirrored**: `nome-dart-V.tar.gz` |
| pub job / pub.yml / pub-guard / pub-dispatch / `bb publish pub` / pub_first | yes | none | **mirrored** (one package, so no dependency polling; no Flutter) |
| C bundle format and content | `.tar.gz` on every OS with the shared core library; `bundle-problems` opens every bundle | `.zip` on Windows; static library only; names checked, contents not | **mirrored**: always `.tar.gz`, `libnome.a` + `libnome.so`/`.dylib`/`nome.dll` from one rustc call; `release-ops archive` refuses a bundle without its headers, libraries or licence |
| Packed CLI smoke | `bb cli --check` on the archive | build only | **mirrored**: native.yml unpacks the CLI and C bundle, `--version`, renders the invoice against `examples/invoice/output.pdf`, loads the shared library (not on the cross-built Windows target) |
| verify.yml guard and verdict | separate on-main guard step; verdict on `always() && on_main`; `bb release-ops verdict` writes `NOT verified: ...` on failure; plan/verdict timeouts | ancestry check inside the plan step; no status when the plan failed; failure described `verified: ...` | **mirrored**: guard step, `release-ops verdict`, 15/10-minute timeouts |
| Dry-run credential check | a missing secret fails the dry run too | reported only | **mirrored in Actions** (`CI=true`); a local dry run still only reports, since the secrets live in GitHub alone |
| release-verify draft rule | an unpublished (draft) release fails | not checked; messages named draft.yml | **mirrored** |
| `NOME_RELEASE_ON_PUSH` | no such switch | the owner's go-ahead for a push release | **kept**: it is the hold the owner asked for; deleting the `if:` makes release.yml emon's exactly |
| Where archives are built | in verify.yml, `emon/archives` status, `fetch-archives` | native.yml inside the release run, after full verification | **kept**: the archives are built from the verified commit in the same run; there is no second status to trust |
| packs.yml | a mirror sync after `assets` (R2 + `packs` release) | release assets, before `assets` | **kept** (nome has no mirror) |
| Release notes | DEVLOG + commits + install table, capped | ROADMAP D-rows | **kept** (ROADMAP is nome's DEVLOG) |
| Windows | MSVC on windows-2022 | MinGW cross on Linux | **kept** (`x86_64-pc-windows-gnu`; the Dart hook maps Windows x64 to it) |
| Mobile C bundles, Flutter packages | 5 mobile triples, `emon_flutter` | none | **not done**: the hook refuses Android/iOS by name. Adding them is emon's `mobile` job (NDK, Xcode) and a `nome_flutter` package: a follow-up |
| pr.yml core `needs: plan`, emon's unmapped-path failure | yes | independent cheap job; unmapped path runs every heavy gate | kept (documented in D1459) |

**Dart.** The owner's note (2026-12-03) that emon's Dart distribution just wraps
the per-platform C library held: nome's C API is already the shape `dart:ffi`
wants (opaque handles, `int32` lengths, by-value `nome_str`/`nome_medium`, a NULL
or -1 plus `nome_last_error`). host/dart/nome is emon_core's pattern cut to one
library: `hook/build.dart` + `lib/hook.dart` (local `native_dir` / `NOME_NATIVE_DIR`,
else the release's archive verified against the generated table), hand-written
`@Native` bindings that `bb dart --check` compares with `nome.h` (no ffigen), and a
small API (`renderPdf`, `Nome`, `NomeConfig`, `Medium`, `NomeException`). The only
native change is the shared library in the C bundle. `bb dart`'s tests render the
invoice and report byte-identical to `examples/*/output.pdf`.
