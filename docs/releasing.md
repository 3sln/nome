# Releasing nome

Slice F is implemented through local builds and dry runs only (D1197).
No workflow, upload, name reservation, release, public-repository change or
registry publication is authorized by this runbook. The first planned release
is 0.1.0; making the repository public and releasing it require the user's
go-ahead. Workflows are prepared and have not been exercised on GitHub.

The design adapts emon's version, package, verification and idempotent publishing
tools. Nome has no native OCR/PDFium dependencies, external corpus credentials,
website deployment or native.yml. All verification jobs use Ubuntu. Native
release jobs use Linux for Linux and Windows (MinGW); macOS jobs exist only in
the release workflow. An ARM Linux link uses Zig cc 0.14.1 with rustup's target.
The release-only Intel label follows the [upstream runner announcement](https://github.com/actions/runner-images/issues/13045); actionlint 1.7.7
requires that newer label in .github/actionlint.yaml.

## Versions and the 0.x contract

`version.edn` is the source of truth. `bb version` prints it; `bb version set
0.2.0`, `bb version bump minor` and `bb version --check v0.1.0` operate on an
explicit inventory. `bb version --paths` lists that inventory. It includes the
packaged Cargo manifest, assembled unit Cargo manifest, CLI manifest and
`--version`, Maven/NuGet manifests, both npm manifests, the optional fonts peer
range, C's `nome_version()` and pod `capabilities`' `:version`. No release
version reaches the PDF writer or is added to PDF metadata.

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
bb package --host c
bb package --host pod
bb package --host cli
bb package-check --no-build
bb docs --check
bb publish rust --dry-run
bb publish go --dry-run
bb publish java --dry-run
bb publish csharp --dry-run
bb publish js --dry-run
bb publish fonts --dry-run
bb publish c --dry-run
bb publish pod --dry-run
bb publish cli --dry-run
bb release-notes --out /tmp/nome-notes.md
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
| csharp | NuGet `Nome`, nupkg and symbols package, embedded fonts |
| js | npm `@3sln/nome`, wasm, JS and TypeScript declarations |
| fonts | npm `@3sln/nome-fonts`, fourteen unmodified pinned fonts and licences |
| c | `libnome.a`, `nome.h`, `nome.hpp`, licences/notices |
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
validation: cargo publish --dry-run, npm publish --dry-run for both tarballs,
dotnet pack, and mvn verify. Maven and NuGet have no remote dry-run upload;
none is attempted. Archive dry runs hash local files only. Real publishers
first query exact versions and skip already-published versions. Maven key
material is never used for dry runs. Go dry runs inspect the remote tag and
never create a commit, tag or push. Failed HTTP queries must be investigated;
a missing credential is not proof of future publish permission.

## Organization and repository setup the user must create

Do this only when the user authorizes release setup. Nothing below was created
by this implementation. Grant any existing organization secrets/variables
repository access to **3sln/nome**; emon's permissions do not imply nome access.

| Secret or variable | Required scope/use |
|---|---|
| `CARGO_REGISTRY_TOKEN` | crates.io publish-new for the initial `nome` upload, publish-update for later versions; a new-package token cannot be restricted to a nonexistent crate |
| `NPM_TOKEN` | granular read/write access to packages in npm scope `@3sln`, automation permissions; covers nome and nome-fonts |
| `MAVEN_CENTRAL_USERNAME`, `MAVEN_CENTRAL_PASSWORD` | Central Portal user-token pair; verified namespace `com.3sln` |
| `MAVEN_GPG_PRIVATE_KEY` | armored or base64 private signing key; its public half must be available to Central |
| `MAVEN_GPG_PASSPHRASE` | optional signing-key passphrase |
| organization variable `NUGET_USER` | nuget.org profile name; selected-repository access must include nome |
| repository variable `NOME_VERIFY_ON_PUSH` | set to exactly `true` to opt into paid/automatic push verification; leave unset during the current suspension |

Create environment **release**, required reviewer **@raystubbs**. With one
maintainer allow self-review. Permit branch main and tag v* for deployments.
Place registry secrets there, or grant repository-level access inherited by
approved jobs. NuGet uses Trusted Publishing: create the nuget.org policy with
owner **3sln**, repository **nome**, workflow **publish.yml**, environment
**release**. The job grants `id-token: write`; NuGet/login mints a short-lived
key only for a real release event. There is no stored NuGet API key.

Allow GitHub Actions to write repository contents for an authorized bump and Go
publication. If main requires PRs, configure the appropriate Actions bypass
for bump.yml. A **go/v*** tag ruleset needs the Actions bypass for the tag-only
Go module commit. A v* rule must allow the maintainer to publish the reviewed
draft. The Go publisher keeps the verified release commit as its parent and
adds the assembled module under go/ through an isolated index; main is not
changed. Registry names are provisional until the user's first authorized
publish; no reservation is performed here.

## Workflows and the future go-ahead

- verify.yml: push (only when NOME_VERIFY_ON_PUSH=true), explicit dispatch or
  workflow call; Linux gates, a conservative complete ci/gate-map.edn, source
  API/audit/version/patch checks and acceptance verification. Unknown paths
  request all runnable gates; current-driver proofs get explicit arguments and
  repeat runs complete host shards plus comparison. Three frozen-baseline/Chrome
  recorders remain manual research utilities. It posts nome/verified on the exact main-ancestor commit
  only after every job succeeds. No archive uploads occur in verification.
- bump.yml: explicit dispatch on main; choose a version part, update explicit
  version paths, append the next ROADMAP decision row, commit and push main,
  then call verify and draft. GITHUB_TOKEN pushes do not start other workflows.
- draft.yml: explicit dispatch or call, with **no push trigger** in this dry-run
  stage. Generate notes from ROADMAP D-rows since the previous reachable v* tag,
  pin a main-ancestor SHA and create/update one draft. A published version or
  conflicting tag fails. First-release notes include the complete decision log.
- publish.yml: release:published is the real path; an explicit manual dispatch
  is **always a dry run**, including binaries (nothing is uploaded/attached).
  The verifier rechecks manifests, immutable commit/tag/release target and the
  newest green nome/verified status. Independent crates/npm/NuGet/Maven/Go jobs
  and archive jobs wait for the release reviewer. Linux cross-builds Windows
  and ARM Linux; macOS jobs run only in this release workflow. Assets include
  every native archive and SHA256SUMS. The summary fails on partial publication.

Do not dispatch these as part of slice F. After an explicit go-ahead: enable
verification, verify main, inspect local and remote dry-run receipts, make the
repository public at 0.1.0, generate/review the draft, publish it, then approve
the release environment. Each is an external action requiring that go-ahead.
The native target matrix is prepared; only the locally recorded target was
executed during this slice. Local success does not claim those CI builds ran.

A rerun skips registry versions already present and identical release assets;
a conflicting Go tag or asset checksum fails. Registry versions are permanent:
if a code correction is needed after a partial release, use a new minor or
patch version according to the contract above. Never overwrite an existing
version, replace a moved tag or hide a failed registry in the summary.
