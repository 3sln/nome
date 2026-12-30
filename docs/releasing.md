# Releasing nome

The release system mirrors emon's (D1459, D1486; emon D886): `version.edn` is
the one release input and the only place a version is written, a change to it on
`main` releases that verified commit end to end, and every publishing step is
idempotent and dry-runnable. **Release is on hold** (owner, 2026-12-03) until the
owner has set up the package registries ([below](#registry-and-repository-setup-the-owner-must-do));
nothing has been published. A push releases only after the owner sets the
repository variable `NOME_RELEASE_ON_PUSH` to `true` (the hold switch, nome's one
addition to emon's guards), and a manual dispatch is a dry run unless it says
`dry_run=false` ([ROADMAP PR.F](../ROADMAP.md)). The comparison with emon, piece
by piece, is [research/release-ci.md](research/release-ci.md).

## Versions and the 0.x contract

`version.edn` is the source of truth, and since D1486 the only file a version is
written in (emon D886). `bb version` prints it; `bb version set 0.2.0` and
`bb version bump minor` (also `patch`, `major`) rewrite `version.edn` and nothing
else. Every tracked release field holds the placeholder `0.0.0-dev`: the packaged
Cargo manifest, the CLI's manifest and `--version` string, the assembled unit
Cargo manifest, the Maven POM, the NuGet project, the three npm manifests and the
eleven `@3sln/nome-*` peer ranges, C's `nome_version()`, the pod's `capabilities`
`:version`, the Dart `pubspec.yaml` and the Dart build hook's release table
(`bb version --paths` lists them). The packagers stamp the copies they stage:
`tools/package.py`'s `put` and `rust_tree`, `sdk/hyphenation/prepare.py`,
`sdk/font-packs/prepare.py` and `bb dart --stamp`; `bb version --stamp FILE` and
`--stamp-copy SRC DST` do the same for a script. Go's version is its tag
`go/vX.Y.Z` and the module zip's prefix.

`bb version --check vX.Y.Z` is the version gate: it fails when `version.edn`
differs from the tag, when any tracked field holds anything but the placeholder
(a hard-coded version, or a field its pattern no longer finds), and when a staged
copy under `dist/stage` carries another version (`--source-only` skips the staged
copies). `bb package`, `bb ci core` and the release's `prepare` run it;
`bb release-check` holds that `tools/package.py` stamps exactly the inventory's
packaged templates. Tracked documentation writes `<version>`; the website (`bb deck`)
shows `version.edn`'s. No release version reaches the PDF writer or is added to
PDF metadata.

During 0.x, a **minor** version may change public API and PDF bytes. A **patch**
must preserve both. `bb api-diff` freezes the source declarations in
`api/surface.json`, including the explicit exceptions in
`host/api-differences.txt`, C/C++ and TypeScript bindings, pod vars, settings
and limits. It conservatively freezes the whole inline C++ header, public
struct declarations and option catalogues. Review additions/removals before
`bb api-diff --write`; this is a recorded minor-release change, never a patch
waiver. `bb api-diff --base vX.Y.Z` compares actual tag sources.

`bb release-policy [--base TAG]` checks the version increase since the previous
reachable version tag. For a patch it compares the previous tag's API sources,
then builds a disposable sibling baseline and current four-host drivers and
runs the complete HTML/smalldocs/books/SVG inventory byte-for-byte. Every gate
runs serially locally; allow sufficient time for the full inventory. First
releases have no predecessor. System-font opt-ins require a stable system font
inventory; ordinary release checks use bundled fonts.

## Local builds and consumers

Requirements: Babashka, Python 3.12+, Rust/Cargo, a rustup toolchain (stable or nightly) with
`wasm32-unknown-unknown`, Go 1.21+, JDK 21+, Maven 3.9+, .NET 8 reference packs
with a current SDK, Node 24, npm, C/C++ compilers, qpdf and the normal gate tools.
`NOME_JDK` overrides Java discovery; stale JAVA_HOME candidates are skipped.
`NOME_MAVEN` may point at a local Maven executable. D1197 used a SHA-512-checked
Maven 3.9.9 distribution in nome's cache because Maven was absent from PATH.
No package build resolves third-party runtime libraries.

Run each command separately in the foreground, following docs/agent-brief.md's
cap, exit-status and no-FAIL rule:

```sh unverified: illustrative CSS or maintainer command; outside packaged quickstarts
bb version --check v0.1.0
bb release-check
bb api-diff
bb release-audit
bb release-policy
bb package --host rust
bb package --host go
bb package --host java
bb package --host csharp
bb package --host fonts
bb package --host js
bb package --host hyphenation
bb package --host font-packs
bb package --host packs
bb package --host c
bb package --host pod
bb package --host cli
bb dart
bb package-check --no-build
bb docs --check
bb publish crates --dry-run
bb publish go --dry-run
bb publish maven --dry-run
bb publish nuget --dry-run
bb publish npm --dry-run
bb publish c --dry-run
bb publish pod --dry-run
bb publish cli --dry-run
bb dart --stamp /tmp/nome-dart --publishable
bb release-notes --out /tmp/nome-notes.md
bb release-ops summary --tag v0.1.0 --results verify=success --dry-run
bb deck --check
```

`bb package --host H --out DIR` assembles source and builds the artifact.
Missing toolchains fail explicitly. `--target TRIPLE` applies to native archives;
install the rustup std target and its linker first. `NOME_LINKER` passes a
non-default linker to direct rustc invocations; Cargo uses its normal
`CARGO_TARGET_<TRIPLE>_LINKER`. The CLI is a release executable over the same
library. See [guide/cli.md](guide/cli.md).

| Host | Artifact |
|---|---|
| rust | crates.io `nome`, from gen/rust + host/rust, verified cargo package |
| go | `github.com/3sln/nome/go`, canonical module zip; every `nome/...` import rewritten, generated packages internal |
| java | `com.3sln:nome`, Maven-built jar, sources, javadoc, POM, checksums and unsigned Central bundle; Automatic-Module-Name `nome` |
| csharp | NuGet `Nome` and `Nome.Slim` (without the bundled dictionaries), each a nupkg and symbols package, embedded fonts |
| js | npm `@3sln/nome`, wasm, JS and TypeScript declarations |
| fonts | npm `@3sln/nome-fonts`, fourteen unmodified pinned fonts and licences |
| hyphenation | npm `@3sln/nome-hyphenation`, the bundled dictionaries' registry blob for wasm |
| font-packs | npm `@3sln/nome-fonts-{arabic,hebrew,devanagari,bengali,thai,cjk-jp,cjk-kr,cjk-sc,cjk-tc}`, each one pinned Noto face (downloaded once into `.cache/font-packs-src`; not built unless named) |
| packs | `nome-pack-NAME-V.nomepack`, every resource pack of release/packs.json (members vendored, cached or, through `tools/resource_packs.py build`, fetched); release assets |
| c | the C bundle, a `.tar.gz` on every target: `libnome.a` and the shared library (`libnome.so`, `libnome.dylib`, `nome.dll`) from one rustc invocation, `nome.h`, `nome.hpp`, licences/notices |
| dart | pub.dev `nome` (host/dart/nome): `bb dart --stamp DIR --publishable` writes the stamped package; the release packs it as `nome-dart-<version>.tar.gz` with the C bundles' SHA-256 table (below) |
| pod | `nome-pod`, licences/notices |
| cli | `nome`, licences/notices |

`dist/artifacts.json` inventories builds; `dist/SHA256SUMS` hashes every artifact.
`bb package-check` builds and installs every artifact in clean consumers;
`--no-build` consumes the listed local artifacts. Rust extracts the actual
crate; Go uses an isolated file module proxy and cache; Java installs the actual
POM/jar in an isolated Maven repository and compiles a consumer through Maven;
NuGet uses an isolated local feed; npm installs both tarballs offline. C/C++
compile and link the archive, and the pod and CLI run from their archives.
Every consumer renders examples/invoice/index.html and all PDF bytes must
agree; CLI settings/limits/root controls, default private-address refusal and a
hermetic curl I/O substitute for the public-address HTTP path are also checked; qpdf also checks each result. Both npm artifacts participate in the
render. Test/probe source modules are excluded from distribution.

`bb docs --check` independently compiles the exact displayed adopter quickstarts
from [docs/snippets](snippets/README.md) against freshly packaged artifacts.
It checks the generated CSS/limits tables, links and fence classifications, and
the checked-in invoice/report PDFs across all four hosts. Root README and the
language guides explicitly identify package coordinates as unpublished.

`bb release-audit` checks the MIT engine, fourteen SHA-256 font pins, licences,
notices and absence of unreviewed runtime dependency manifests. Intentional
inventory updates use `bb release-audit --write`, then `kin/scripts/font-catalog`
and review both notices copies. An unsigned local Maven bundle is expected;
only an authorized real publication imports the GPG key and signs it.

`bb publish` accepts registry names crates/npm/maven/nuget/go as well as host
aliases. A dry run reports missing credentials but proceeds with local
validation: cargo publish --dry-run, npm publish --dry-run for all twelve
tarballs (the optional peers before `@3sln/nome`), the NuGet index query for
`Nome` and `Nome.Slim`, and mvn verify. Maven and NuGet have no remote dry-run upload;
none is attempted. Archive dry runs hash local files only. Real publishers
first query exact versions and skip already-published versions. Maven key
material is never used for dry runs. Go dry runs inspect the remote tag and
never create a commit, tag or push. Failed HTTP queries must be investigated;
a missing credential is not proof of future publish permission.

## Release a version

Run `bb version bump minor` (or `patch`, `major`, `bb version set X.Y.Z`),
record the D-row, commit, and push or merge to `main`. `release.yml` starts on
that push once `NOME_RELEASE_ON_PUSH` is `true`; a push that does not touch
`version.edn` cannot start a release. An existing tag at the same commit plans
nothing; at another commit the run fails, and a tag is never moved. The first
release, 0.1.0, is already the version in `version.edn`, so it is started by a
dispatch instead (below).

`release.yml`'s `prepare` checks the commit is on `main`, that `version.edn`
equals the input and that `bb version --check` passes, then calls
`release-run.yml` (one run per version at a time, never cancelled):

1. `verify` calls `verify.yml` with `mode=full`: the whole gate map, the release
   core and `acceptance --verify`; `bb release-ops verdict` posts `nome/verified`
   (red, described `NOT verified: ...`, whenever anything failed, including the
   plan).
2. `native` (`native.yml`) builds the C library, pod and CLI archives on one
   runner per target: Linux x86_64 and arm64, Windows (MinGW, cross-built on
   Linux), macOS arm64 and x86_64, and runs the packed CLI and the C bundle's
   shared library where the runner can. `packs` (`packs.yml`) fetches every pinned
   resource-pack member and builds every pack against its pin.
3. `assets` collects the 15 archives and 21 packs, opens every C bundle and
   refuses one that lacks a header, a library or the licence, writes `SHA256SUMS`
   (`bb release-ops archive`), makes `nome-dart-<version>.tar.gz` and adds it to
   `SHA256SUMS` (`bb release-ops dart`), generates notes from the ROADMAP D-rows since the
   previous tag (`bb release-notes`), and creates the tag `v<version>` and a
   **published** release with every asset (`bb release-ops release`, which
   requires a green `nome/verified` status and reuses a release at the same
   commit).
4. `crates`, `npm`, `nuget`, `maven` and `go` run independently: each
   `bb package --host H` then `bb publish REGISTRY`, which skips a version the
   registry already has. `pub` dispatches `pub.yml` on the tag
   (`bb release-ops pub-dispatch`; see "Dart: pub.dev").
5. `summary` writes the table and fails when any selected job failed.

## Retry or dry run

```sh unverified: operator commands, need repository permissions and Actions
# A dry run (the default): verification, builds and registry checks, nothing published.
gh workflow run release.yml --ref main -f version=0.1.0
# The first release (version.edn already says 0.1.0), after the checklist below:
gh workflow run release.yml --ref main -f version=0.1.0 -f dry_run=false
# Retry registries of an existing release from main's workflows:
gh workflow run release.yml --ref main -f version=0.1.0 -f only=npm,nuget -f dry_run=false
```

`only` is a comma list of `assets,crates,npm,nuget,maven,go,pub`; blank selects
all (`pub` dispatches `pub.yml` on the release tag).
Registries without `assets` need the published release and tag, and the tagged
commit's green `nome/verified` status; full verification is then skipped.
**Re-run failed jobs** also works. Never move a released tag: a code defect is
fixed on `main` and released as the next patch. Prereleases (`X.Y.Z-rc.N`) get
GitHub's prerelease flag and npm's `next` tag.

## Other workflows

- `pr.yml`: every pull request runs `bb ci cheap` (the always-cheap sweep of
  [agent-brief.md](agent-brief.md)) and the heavy gates `bb ci pr-plan` maps
  its changed paths to through `ci/gate-map.edn` `:pr`, by calling `gates.yml`;
  `verdict` is the check to require.
- `verify.yml`: on a push to `main` when `NOME_VERIFY_ON_PUSH` is `true`, scoped
  to the diff since the newest verified ancestor (notes and workflows alone plan
  no gate); `mode=full` for a release. Version-only pushes are the release's.
- `gates.yml`: unchanged for `kin/scripts/remote-gates` (`ci-tmp/**` pushes,
  the inventory) and dispatch; it is also callable, for `pr.yml`.
- `pages.yml`: every push to `main` builds the website, the deck in `deck/`
  (D2002: `bb deck --check --smoke`: the documentation cards, the reference cards
  made from `docs/`, and the demos around the serial `nome.wasm`, checked in
  headless Chrome, with redirects from the old Jekyll site's URLs); it deploys on
  a dispatch, or on a push once `NOME_PAGES_ON_PUSH` is `true`. Settings > Pages
  needs Source "GitHub Actions" and Custom domain `nome.3sln.com`.
- `native.yml` and `packs.yml` can be dispatched alone; they upload workflow
  artifacts only.
- `pub.yml`: publishes the Dart package to pub.dev from a run on a `v*` tag
  (below).

## Dart: pub.dev (D1486; emon K5, D885, D905, D938)

One package, `nome` (host/dart/nome, [guide](guide/dart.md)): a Dart API over the
C library through `dart:ffi`, whose build hook bundles the C bundle's shared
library for the target. A published version downloads
`nome-c-<version>-<triple>.tar.gz` from the GitHub release and checks it against
the SHA-256 table the release writes into the package; a checkout names a local
directory (`hooks: user_defines: nome: native_dir:`, or `NOME_NATIVE_DIR`). `bb dart`
is the gate (bindings against `nome.h`, `dart analyze`, `dart test` against a fresh
`bb package --host c`: the examples' PDFs byte for byte); it SKIPs locally without
a Dart 3.10+ SDK and FAILs under CI without one.

**How a release reaches pub.dev.** pub.dev accepts automated publishing only from a
workflow run that a tag push started, or a `workflow_dispatch` run on a tag,
authenticated by GitHub's OIDC token, and only for a package that already exists.
A push made with `GITHUB_TOKEN` starts no workflow, but a dispatch does, so:

1. `release-run.yml`'s `assets` job adds `nome-dart-<version>.tar.gz` to the
   release (the package stamped, made publishable, with the C bundles' table) and
   creates the tag `v<version>` once verification has passed.
2. Its `pub` job dispatches `pub.yml` on that tag (`gh workflow run pub.yml --ref
   v<version>`); `release.yml -f only=pub` dispatches it again.
3. `pub.yml` first runs `bb release-ops pub-guard`: the ref must be a tag
   `vX.Y.Z` (a branch dispatch is refused), `version.edn` at the tagged commit must
   agree, the commit must carry a green `nome/verified` status, and the published
   release must carry the Dart asset (polled up to 30 minutes, for a tag push that
   starts the run before the assets exist). It then runs `bb publish pub`: download
   the asset, check it against `SHA256SUMS`, skip when pub.dev has the version, else
   `dart pub publish --force`.
4. **Retry.** *Re-run failed jobs* on the pub run, or `gh workflow run pub.yml --ref
   v<version>`: nothing is published twice. A run uses `pub.yml` as it is at the
   tag, so a fix to the workflow reaches only the next release.

**First publish (once).** After the release exists:
`python3 tools/release/pub_first.py --version X.Y.Z[-pre]` downloads the asset,
checks it against `SHA256SUMS`, dry-runs and, after confirmation, publishes with
the owner's own pub.dev login.

## Package metadata

Every registry's fields follow emon's published packages (owner decision
2026-12-10, D1595):

- **Who.** The organisation, never a person and never an email (owner,
  2026-12-10: the personal handle copied from emon was a mistake): crate
  `authors = ["3sln"]`; the POM's developer id and name `3sln`, url
  `https://github.com/3sln`, organization `3sln`, with scm and issueManagement;
  NuGet `Authors` and `Company` `3sln`; npm `author` `3sln
  (https://github.com/3sln)` on all twelve packages. Ownership on each registry
  is the org too: the `com.3sln` namespace, the `@3sln` npm scope, a nuget.org
  organisation, a crates.io GitHub team owner, and trusted publishing from CI.
- **Where.** crates.io `documentation` is docs.rs; npm `homepage` is the README
  (`#readme`), `repository` `git+https://github.com/3sln/nome.git` with the
  package's `directory`, `bugs` the issues, `publishConfig.access` public; the
  pubspec's `repository` is the package's tree (`.../tree/main/host/dart/nome`).
- **Licences.** The engine packages are `MIT` and carry THIRD_PARTY_NOTICES.md and
  `licenses/`. A package that is mostly third-party content carries an SPDX `AND`
  of what it holds (emon's `@3sln/pdfium-wasm`): `@3sln/nome-fonts` `MIT AND
  Apache-2.0 AND OFL-1.1`, `@3sln/nome-hyphenation` `MIT AND BSD-3-Clause AND
  LPPL-1.2+ AND LPPL-1.0+ AND MPL-1.1`, each font pack `MIT AND OFL-1.1` (sources
  in [release-readiness-0.1.0](research/release-readiness-0.1.0.md) §4).
- **READMEs.** One, `release/pkg/README.md`, for the crate, Maven, NuGet,
  `@3sln/nome`, Go, C, pod and CLI; its own for each npm peer
  (`sdk/fonts/README.md`, `sdk/hyphenation/README.md`, and the font packs' from
  `sdk/font-packs/prepare.py`); the Dart package its own.
- **Dart notices.** As emon's `emon_core`, the Dart package carries its MIT
  LICENSE only; the C bundle its hook fetches carries THIRD_PARTY_NOTICES.md and
  `licenses/`, and the README's Licence section says so.
- **Icon.** None yet (emon has none): no `PackageIcon`. A follow-up once nome has
  one: `<PackageIcon>icon.png</PackageIcon>` and the file packed at the root.

## Registry and repository setup the owner must do

Nothing below was created by D1459 or D1486: the owner sets up the registries
(2026-12-03). The secrets are the organization-level ones emon uses; an
organization secret or variable reaches nome only once its *Repository access*
includes **3sln/nome**. There is no deployment environment (emon D882); the
go-ahead is the two switches above. In Actions, a dry run fails on a missing
secret too, so a dry-run release shows what is still missing before a real one
does (a local dry run only reports it).

**The checklist, in order:**

1. **GitHub.** Grant **3sln/nome** access to the organization secrets
   `CARGO_REGISTRY_TOKEN`, `MAVEN_CENTRAL_USERNAME`, `MAVEN_CENTRAL_PASSWORD`,
   `MAVEN_GPG_PRIVATE_KEY` (and `MAVEN_GPG_PASSPHRASE` if the key has one) and the
   organization variable `NUGET_USER`. Settings > Actions > General: workflow
   permissions read and write. Allow GitHub Actions to create `v*` and `go/v*` tags
   in any tag ruleset. Settings > Pages > Source: GitHub Actions. Private
   vulnerability reporting (Settings > Code security), which SECURITY.md points
   at: DONE (2026-12-10).
2. **crates.io.** The crate `nome` is new: the token needs `publish-new` and
   `publish-update` (narrow it to the crate after the first publish).
3. **Maven Central.** Namespace `com.3sln` verified (emon's); the user-token pair
   and the signing key are emon's.
4. **NuGet.** A Trusted Publishing policy on nuget.org: owner `3sln`, repository
   `nome`, workflow file `release-run.yml`, environment blank (covers `Nome` and
   `Nome.Slim`).
5. **npm.** All twelve packages are new and a trusted publisher can be added only
   to a package that exists: publish each first version once by hand (or with an
   `NPM_TOKEN` secret for that one run), then add the trusted publisher to each
   (organization `3sln`, repository `nome`, workflow `release.yml`, environment
   blank) and delete any token. Details below.
6. **pub.dev.** The verified publisher `3sln.com` exists (emon's). After the first
   release: `python3 tools/release/pub_first.py --version X.Y.Z` (the first publish
   of `nome`, by hand), then on `https://pub.dev/packages/nome/admin`: *Automated
   publishing* > enable publishing from GitHub Actions with **push** and
   **workflow_dispatch** events, repository `3sln/nome`, tag pattern
   `v{{version}}`, no environment, no service account; and move the package to the
   publisher `3sln.com`. Until then the dispatched `pub.yml` fails at the publish
   and is retried with `gh workflow run pub.yml --ref v<version>`.
7. **Go.** Nothing to set up: the module is `github.com/3sln/nome/go`, its version
   the tag `go/vX.Y.Z` (the repository is public).
8. **Lift the hold.** Dry-run first (`gh workflow run release.yml --ref main -f
   version=0.1.0`), read the summary, then `-f dry_run=false` for 0.1.0 (already
   in `version.edn`); set `NOME_RELEASE_ON_PUSH`, `NOME_VERIFY_ON_PUSH` and
   `NOME_PAGES_ON_PUSH` to `true` when pushes should release, verify and deploy.

| Secret or variable | Use |
|---|---|
| `CARGO_REGISTRY_TOKEN` | crates.io token with `publish-new` (the crate `nome` does not exist yet) and `publish-update` |
| `MAVEN_CENTRAL_USERNAME`, `MAVEN_CENTRAL_PASSWORD` | Central Portal user-token pair; namespace `com.3sln` verified |
| `MAVEN_GPG_PRIVATE_KEY`, `MAVEN_GPG_PASSPHRASE` (optional) | the signing key emon uses; its public half is on the keyservers |
| variable `NUGET_USER` | nuget.org profile name for NuGet/login |
| repository variables `NOME_RELEASE_ON_PUSH`, `NOME_VERIFY_ON_PUSH`, `NOME_PAGES_ON_PUSH` | exactly `true` to turn on push releases, push verification and push deploys |

npm and NuGet use Trusted Publishing (OIDC), with no stored token:

- **NuGet**: a nuget.org Trusted Publishing policy, owner `3sln`, repository
  `nome`, workflow file `release-run.yml` (NuGet checks the called workflow),
  environment blank. It covers `Nome` and `Nome.Slim`.
- **npm**: a trusted publisher can only be added to a package that exists, and
  all twelve are new: `@3sln/nome`, `@3sln/nome-fonts`,
  `@3sln/nome-hyphenation` and the nine `@3sln/nome-fonts-*`. Publish each first
  version once by hand from the release's build (`bb package --host js --host
  fonts --host hyphenation --host font-packs`, then `npm publish TGZ --access
  public` as an owner of `@3sln`, peers first), or set an `NPM_TOKEN` secret for
  that one run (`bb publish npm` uses it when set); then add the trusted
  publisher to each package: organization `3sln`, repository `nome`, workflow
  `release.yml` (npm checks the calling workflow), environment blank, and
  delete any token.

Also: allow GitHub Actions to create `v*` and `go/v*` tags in any tag ruleset
(the Go publisher pushes a tag-only commit holding `go/`; `main` is never
changed); give `GITHUB_TOKEN` read and write permission (Settings > Actions >
General); set Settings > Pages > Source to "GitHub Actions"; and require the
`pr / verdict` check on `main` if pull requests are to be gated.
