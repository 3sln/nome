# Release readiness for 0.1.0 (D1533)

A review of what a first user and the registries meet, made while the release
waits on the owner's registry setup (PR.F, D1486). Each finding is fixed here,
listed as a follow-up, or listed as an owner decision. Nothing was published,
tagged, dispatched or pushed.

## 1. Public API across the SDKs

The six error kinds (D1484) were the first thing checked, because they are the
promise every SDK makes in its guide.

| SDK | Kind | Name of the diagnostic | Before D1533 |
|---|---|---|---|
| Go | `*nome.Error` `Kind`, `errors.Is` sentinels | `Name` | consistent |
| Rust | `nome::Error::kind()` (`ErrorKind`) | `name()` | consistent |
| Java, C# | `NomeException` `kind()`/`Kind` | `name()`/`Name` | consistent |
| Pod | `ex-data` `:kind` | `:name` | consistent |
| C | `nome_last_error_kind()` | none (the sentence starts with it) | three setters left a **stale kind** |
| C++ | `nome::Error::kind()` | none | `Config::pack_cache_limit` threw kind `config` whatever happened |
| Dart | `NomeException.kind` | none | consistent with C |
| JS/Wasm | **none** | **none** | every error was a bare `Error` with `fatal` |

FIXED:

- **JS errors carry `kind` and `code`.** The Wasm panic hook writes `KIND NAME`
  beside the message before the trap (`nome_panic_info_ptr`,
  `nome_panic_info_len_ptr`); an engine `Err` raised by the binding keeps its own
  kind, any other panic is classified by kin's `nome.diag` as the native hosts
  classify a caught panic. The SDK sets `err.kind` (the six words) and `err.code`
  (the diagnostic's name: JavaScript's `name` is the constructor's and prints in
  front of every stack trace, so the field is Node's `code`). `nome.d.ts`
  declares both; `bb wasm` checks `refused:registry-comments` and an unknown
  setting's `config`.
- **C's stale kind.** `nome_config_threads`, the pack-mode setter and
  `nome_config_pack_cache_limit` wrote the message alone, so
  `nome_last_error_kind` answered the previous failure's kind (or "" after a
  success). They now record a `config` error like every other setter, and the C++
  wrapper's `pack_cache_limit` throws `detail::last_failure()`.
- **Stale thread-installation prose.** D1495 made an engine's settings and limits
  in force for its own calls only; the C# guide, `nome.d.ts` and two SPEC
  paragraphs (§5.5, §8.2) still said construction installs them on the thread
  until replaced.

INTENTIONAL DIFFERENCES (kept, each idiomatic or recorded already):

- Constructors: Go `nome.NewConfig`/`nome.New`, Rust `Config::new`/`Engine::new`,
  Java/C# `Engine.newConfig()`/`Engine.NewConfig()`, JS `nome.config().build()`,
  Dart's declarative `NomeConfig` (host/api-differences.txt `new_config`).
- Errors: Go returns `error` and its chained setters keep the first refusal for
  `Err()`; Rust returns `Result`; Java/C#/Dart/C++/JS throw; C answers a status and
  `nome_last_error*`; the pod throws `ex-info` (api-differences `err`).
- JS `code` for the diagnostic name (above); C, C++ and Dart have no separate
  name (D1494: the sentence starts with it).
- Rust-only `parse`/`settle`/`driver`/`step`/`expander_rc`/`packs_of`/
  `migrate_prince`, Go's exported sheets (api-differences).
- Spelling: C# `Resources.Resolution` (C# reserves the method name `Resolver`),
  `baseUrl` (Dart, JS) against `BaseURL`/`base_url`, expander argument order
  (Java/C# `(tag, token, fn)`, Go/Rust `(name, fn, token)`), `resolve` on the
  document (Go/Rust/Java/C#) or on the engine (C++/JS).
- Smaller surfaces by design: Dart is render-only; C/C++/Dart have no staged
  project/emit; JS sets threads at `load`, not on the config (D1498).

FOLLOW-UPS (accidental, worth a D-row before or soon after 0.1.0; not owner
decisions). ALL SEVEN DONE in D1534-D1536 (2026-12-08), before the release;
the one spelling each language now uses is in `host/api-differences.txt`
("one vocabulary a language"):

1. **The XHTML compiler outside an engine (D1499's gap in four bindings).** C
   `nome_compile_xhtml(src, len)`, the Wasm export and JS `Nome.compileXhtml`, and
   C++ `TreeBuilder::from_xhtml` compile with no engine, so a config's `entities`
   limit (and any other bound a compile reaches) is never the config's. Go, Rust,
   Java and C# have `Engine.compile`. The fix takes an engine in each (a C ABI
   change: cheap now, a break later). DONE (D1534): `nome_compile_xhtml(eng,
   src, len)`, the Wasm export `nome_compile_xhtml(eng, p, n)` and
   `engine.compileXhtml` (moved from the module object), C++
   `Engine::compile_xhtml` (replacing `TreeBuilder::from_xhtml`), each through
   `Engine::compile`; `bb capi` (C and C++) and `bb wasm` read 20 code points
   of entity text under `entities: 20` and refuse them under 19, kind
   `limit`.
2. **Go setter shapes.** `Config.Hyphenation`, `Segmentation` and `Pack` return
   `error` and `Resolver` returns nothing, where every other Go setter chains
   `*Config` and keeps the first refusal for `Err()` (D1484). DONE (D1534):
   all four chain; a refused registration is the config's `Err` and `New`
   returns it (the engine rows say so).
3. **Pack-hook naming.** Go `Packs.SetMode/SetRequired/...` against bare
   `mode`/`required` everywhere else; Rust's `get_mode`/`get_required`/
   `get_cache_limit` and `set_cache_limit` against Java/C#'s overloads; the HTTP
   fetcher is `HTTPPackFetcher`, `httpFetcher`, `HttpFetcher`, `httpPackFetcher`
   and `curl_fetcher`. DONE (D1534): Go's setters are the bare names; the
   fetcher is `httpFetcher` on `Packs` (Java, C#, JS `Packs.httpFetcher()`),
   Rust `packs::http_fetcher`, Go `HTTPPackFetcher` (no statics); Rust keeps
   `get_*` readers, `std::process::Command`'s idiom where the builder holds
   the bare name.
4. Rust `ErrorKind::name()` is the kind's word while `Error::name()` is the
   diagnostic's name (rename the first `as_str()`, add `Display`); Rust
   `Error::diagnosed`/`config`/`tree` are `pub` where Java/C# keep the
   constructors internal (`pub(crate)` works: the C, pod and Wasm facades compile
   into the same crate). DONE (D1534): `ErrorKind::as_str()` and `Display`;
   the constructors are `pub(crate)`.
5. JS-side validation in `nome.mjs` still throws plain `Error`s without a kind
   (about twenty, all argument checks before the module is called). DONE
   (D1535): every error the SDK throws carries `kind` and `code` -- its own
   checks `config`, a tree `tree`, a registration kin refuses `config` with
   kin's name (a new export, `nome_diag`, classifies a sentence by
   `nome.diag`), an expansion cycle `refused`/`expansion-cycle` as the native
   hosts word it. Left bare: the internal errors a resolver or a fetcher
   throws and its caller turns into an outcome or a note.
6. The pod's `emit` op projects and emits in one; the CLI accepts both
   `--accept-licence`/`--accept-licences` and `--offline`/`--no-fetch`. DONE
   (D1534): the pod has `project` (a projection handle), `emit (engine
   projection doc)` and `projection-drop`; the CLI keeps `--offline` and
   `--accept-licences` (no doc or script used the other two, so no hidden
   alias).
7. No version accessor in Go, Rust, Java, C#, C++ or JS (C has `nome_version()`,
   Dart `Nome.version`, the pod `capabilities`, the CLI `--version`); the packagers
   already stamp `0.0.0-dev`, so a constant per SDK is small. DONE (D1536):
   Go `nome.Version()`, Rust `nome::version()`, Java `Engine.version()`, C#
   `Engine.Version`, JS `version`, C++ `nome::version()`; each placeholder is
   in `bb version`'s inventory and stamped by the packagers, and every
   `bb package-check` consumer checks it against the stamped version.

## 2. Exported internals (owner decision)

Every native SDK exports far more than its guide documents, and most of it is
outside the no-panic promise (D1484 wraps the documented entry points):

| What | Where | Hiding it |
|---|---|---|
| Rust `pub mod port`, `pub mod nome { every kin module }` | the crate root `tools/package.py` writes | structural: the CLI uses `nome::port` and `nome::nome::{packreq,digest}`; `#[doc(hidden)]` is the cheap step |
| `port::install_limit/install_setting/install_executor`, `limit_of`, `assert_*` | Rust, Java `Port` (public class), C# `Port` (public static, with `Assert*`) | `install_*` lets a caller undo D1495's isolation; C# `InternalsVisibleTo` is small, Java's gates call `nome.Port` from outside the package |
| Go `github.com/3sln/nome/go/port` (with `assert.go`, `PublishDefaults`) | the Go module zip (`tools/package.py` moves every generated package to `internal/` except `port` and `resources`) | structural: exported API takes `*port.Cells` (`Document.Nodes/Attrs/Text`, `Projection.DisplayList`, ...) |
| 442 generated kin classes public | Java `gen/java/nome`, C# `gen/csharp/Nome` | a codegen change |
| Layout inspection (`BoxAt`, `BoxTree`, `Display`, `Backgrounds`, `LayoutFacts`, `TextPass`, `Marshal`, `Projection.DisplayList/LayoutWork/TextCache/Rounds`, `Config.SettingOf(kind int32)`) | Go, Rust, Java, C# | the gates use them; unexport or doc-hide |
| `QuirksSheet`/`HintsSheet`/`EncodingSheet` | Go, Java, C# | small: only `bb ua` reads them |
| `nome_threads_check`, `nome_threads_units`, JS `_threadsCheck`/`_threadsUnits` | the production threaded Wasm module (D1498) | gate-only; a test-build cfg, or accept as undocumented |

The choice for 0.1.0 is between (a) documenting that only what the guides name is
the supported API, everything else may change in any 0.x minor (cheapest; nothing
breaks), (b) `#[doc(hidden)]`/`[EditorBrowsable(Never)]`/package-private where it
is one word, or (c) the structural moves above. Two naming questions belong with
it: the C# namespace is `nome` (lower case; .NET convention is `Nome`, the
package id) and the Java package is `nome` (Maven Central accepts it under
`com.3sln`, but a top-level `nome` package is unusual and is the
Automatic-Module-Name).

DONE (owner decisions 2026-12-09: "hide where cheap", "rename now"; D1571,
D1572). Java's package is `com._3sln.nome` (JLS 6.1's spelling of the group
`com.3sln`; emon's Java package is still a top-level `emon`, so there was no
form to mirror) with Automatic-Module-Name `com._3sln.nome`; C#'s namespace is
`Nome`. Both come from a `:unit` override in `kin/src/nome/targets.cljc` (kin's
`module-unit` `:root`/`:pascal-parents?`); the generated code names `Port` bare
(same package). The source trees keep their directories (`gen/java/nome/`,
`host/java/nome/`); the Maven stage writes `com/_3sln/nome/`. Hidden: Java's
442 generated classes and `Port` package-private, C#'s `internal` (kin writes
`public final class`/`public static class` with no option, so
`kin/scripts/emit` rewrites that one line per file after emitting -- a kin
issue; xunit tests stay public); the layout-inspection accessors and the
quirks/hints/encoding sheets package-private/`internal` in Java and C#,
`#[doc(hidden)]` in Rust, `Internal:` in their Go doc comments (Go's gates
are in other packages, so they stay exported); Rust's crate root marks `port`,
`nome_api` and `nome` `#[doc(hidden)]` (the CLI and the C, pod and Wasm
facades reach into them, so `pub(crate)` is not one word); Go's `port` is
`internal/port` in the published module; `nome_threads_check`/`_units` are
built only with `--cfg nome_threads_test` (the `bb wasm` module). Every
in-repo Java harness compiles into the package; the C# harnesses are in the
same assembly (binding-render's through `InternalsVisibleTo`). `bb
package-check` proves the hiding: a Java, C# and Go consumer that names `Port`
and a generated class must fail to build, and the packaged threaded module must
not carry the hooks. Each guide ends with "Supported API".

## 3. Docs a first user meets

- **README**: accurate; the install table now names `Nome.Slim`, and links the
  new CHANGELOG, CONTRIBUTING and SECURITY. Every coordinate is still marked
  unpublished, which is right until the release; the release commit should drop
  "provisional name" and the not-published paragraph (owner checklist).
- **Quickstarts**: the nine snippets (Rust, Go, Java, C#, JS, C, C++, pod, CLI)
  are compiled and run against freshly packaged artifacts by `bb docs --check`;
  the Dart quickstart (`docs/guide/dart.md`, unverified fence) was run by hand as
  written against `bb package --host c` (§5).
- **CHANGELOG.md** (new) holds a hand-written 0.1.0 section. `bb release-notes`
  printed 549 upper-case D-row titles in ROADMAP order for the first release (the
  `[x]` rows only: the ~970 older `[ ]` decision rows were missing, so the list was
  an arbitrary part of the history). Notes now lead with the version's CHANGELOG
  section; a first release lists no rows, a later one lists the new rows in number
  order (release-check laws).
- **SECURITY.md** (new): what counts as a vulnerability for this engine, private
  reporting through GitHub's advisory form (turned on by the owner 2026-12-10), supported
  versions. **CONTRIBUTING.md** (new): the kin-first layout, gates, api-diff.
- **Notices.** Compiled into every engine but not in THIRD_PARTY_NOTICES.md: the
  sRGB2014 ICC profile, the Brotli dictionary (MIT), the MathML Core operator
  dictionary (W3C), the Unicode data tables (Unicode V3) and the WHATWG/W3C
  tables. Added, with the three licence texts copied into `release/licenses/`
  (every package carries `licenses/`); the Noto Sans Symbols 2 notice file is now
  linked. `@3sln/nome` did not ship `licenses/` although its notices link into
  it; it does now.

## 4. Package metadata

| Package | Fixed here | Left |
|---|---|---|
| crates.io `nome` | one description for every registry ("Deterministic HTML and CSS to paged PDF, without a browser"), `homepage`, `documentation`, keywords `paged-media`, `typesetting` | |
| Maven `com.3sln:nome` | description; developer id/name `3sln`, url `https://github.com/3sln` (D1595 copied emon's personal handle; owner 2026-12-10: use the organisation everywhere), no email | |
| NuGet `Nome`, `Nome.Slim` | description; tags were `ocr;scraping;semantic-html;tables` (another project's), now `pdf;html;css;paged-media;print;typesetting`; `Nome.Slim` says it leaves the dictionaries out; D1595: fields as emon's `Emon.csproj` (Authors and Company `3sln` — owner 2026-12-10 — no Owners element) | no `PackageIcon`: there is no icon yet (owner, 2026-12-10), and emon has none either; a follow-up once one exists |
| npm `@3sln/nome` | description, keywords, homepage, bugs, `licenses/`; D1595: emon's `author`, `homepage` `#readme`, `repository` `git+https` with `directory`, `publishConfig.access` | |
| npm `@3sln/nome-fonts`, `-hyphenation` | keywords, homepage; hyphenation ships nome's LICENSE for its `index.mjs`; D1595: SPDX expressions (below) instead of `SEE LICENSE IN`, each its own README, emon's npm fields | |
| npm `@3sln/nome-fonts-*` ×9 | **`repository` added**: npm provenance refuses a package whose repository is not the workflow's, so every automated release after the hand-made first one would have failed for all nine; keywords, homepage; D1595: a generated README, nome's LICENSE, `MIT AND OFL-1.1`, emon's npm fields | |
| Go module | nothing: LICENSE, README, notices and `licenses/` at the module root | |
| pub.dev `nome` | `topics`; D1595: `repository` is the package's tree, as emon's Dart packages give it | no THIRD_PARTY_NOTICES in the package, as in emon's `emon_core` (D1595): its LICENSE is MIT and the C bundle its hook fetches carries LICENSE, THIRD_PARTY_NOTICES.md and `licenses/`, which the README's Licence section names |
| all | `release/pkg/README.md`, the README every registry shows, now says what nome is and links each language's quickstart instead of "docs/releasing.md in the source" | per-registry READMEs: no, as emon (one shared README for the crate, Maven, NuGet, `@3sln/nome`, Go, C, pod and CLI; its own README for each package whose contents differ: the eleven npm peers here, D1595) |

D1595 resolved the (owner) items above by the owner's decision of 2026-12-10 ("derive
the package details from ../emon, use the same patterns; we have no icon yet"). The
SPDX expressions follow emon's `@3sln/pdfium-wasm` (an `AND` of every licence the
package's contents carry, SPDX ids, never `SEE LICENSE IN`); the engine packages stay
`MIT` with THIRD_PARTY_NOTICES, as emon's do:

| Package | `license` | Source |
|---|---|---|
| `@3sln/nome-fonts` | `MIT AND Apache-2.0 AND OFL-1.1` | `index.mjs` nome's (MIT); Arimo, Tinos, Cousine Apache-2.0 and STIX Two Math, Noto Sans Symbols 2 OFL-1.1 (`release/fonts.edn` `:license`, `release/licenses/`) |
| `@3sln/nome-hyphenation` | `MIT AND BSD-3-Clause AND LPPL-1.2+ AND LPPL-1.0+ AND MPL-1.1` | `index.mjs` and Danish, Dutch, French, German, Italian, Spanish MIT (Danish and Italian are `LPPL-1.3c+ OR MIT`, taken under MIT); Portuguese BSD-3-Clause; Swedish "LPPL version 1.2 or any later version" and Turkish "version 1.0 or any later" (`release/hyphenation/Hyphenation-{Swedish,Turkish}.txt`); Hungarian `MPL-1.1 OR GPL-2.0-only OR LGPL-2.1-only` taken under MPL 1.1 (`Hyphenation-Hungarian.txt`, `release/resources.tsv`) |
| `@3sln/nome-fonts-*` ×9 | `MIT AND OFL-1.1` | `index.mjs`, `font.css` nome's; the Noto faces' pinned `LICENSE` (noto-fonts, noto-cjk) is OFL 1.1 |

npm's own validator (`validate-npm-package-license`) accepts all three, and
`npm publish --dry-run` on each tarball warns of nothing. `bb release-check` holds the
fields (POM, csproj, Cargo.toml, pubspec, all twelve npm manifests, the expressions
and the READMEs).

Sizes from `bb package-check` (aarch64-apple-darwin): crate 6.9 MB (crates.io's
default cap is 10 MB), Go zip 7.0 MB, Maven bundle 32.9 MB, `Nome` 5.7 MB,
`Nome.Slim` 5.2 MB, `@3sln/nome` 5.9 MB, `@3sln/nome-fonts` 3.6 MB,
`@3sln/nome-hyphenation` 0.4 MB, C bundle 19.1 MB, CLI 8.3 MB, pod 8.1 MB; every
clean consumer printed the same invoice PDF.

## 5. Dry run

Local, on aarch64-apple-darwin, nothing uploaded, tagged or pushed:

- `bb version --check v0.1.0`: version.edn is 0.1.0 and every tracked field
  `0.0.0-dev`; every staged copy carries 0.1.0.
- `bb release-check` (75 laws), `bb release-audit`, `bb api-diff`.
- `bb package-check`: every host built and installed in a clean consumer, each
  printing the invoice as `575b08cb...c85a` (= examples/invoice/output.pdf).
- `bb package --host font-packs`: the nine Noto packages, fetched and checked
  against their pins.
- `bb docs --check`: the nine snippets against the packaged artifacts, example
  PDFs on four hosts.
- `bb publish crates|go|npm|nuget|maven|c|pod|cli --dry-run`: all
  `outcome=dry-run` (cargo publish --dry-run; twelve `npm publish --dry-run`;
  NuGet `Nome`, `Nome.Slim` absent from the index; `mvn verify` unsigned; the Go
  tag inspected; archives hashed). Locally only `CARGO_REGISTRY_TOKEN` is reported
  missing; in Actions every missing secret fails the dry run.
- `bb dart --stamp DIR --publishable`, then `dart pub publish --dry-run` in the
  stamped package: 0 warnings, 14 KB.
- The Dart quickstart as written: `dart run` failed (it looks for
  `bin/<package>.dart`) and, run as `dart run bin/main.dart`, its `pdf-ua: yes`
  made a different PDF from the one the guide said it matches. Now
  `dart run bin/main.dart` and `renderPdf(html)`: the invoice's bytes.
- `bb release-notes`: CHANGELOG's 0.1.0 section (2.8 KB, was 73 KB of titles).
- `bb release-ops summary --tag v0.1.0 --results verify=success --dry-run`, and
  `bb site --check` (24 pages).
- Names, 2026-12-08: crates.io `nome`, npm `@3sln/nome`, NuGet `Nome` and
  `Nome.Slim`, pub.dev `nome` answer 404 (free); Maven Central has no
  `com.3sln:nome`.

Not run here: the workflows on GitHub (they need main pushed), the other four
native targets (native.yml), and the 21 resource packs with every member
(packs.yml).

## 6. What the owner must do, in order

The checklist of [releasing](../releasing.md#registry-and-repository-setup-the-owner-must-do),
with what this review adds:

1. Decide the owner list in §2 and the items marked (owner) in §4; anything that
   changes API goes in before the tag (a 0.x minor may break, but 0.1.0 is the
   cheapest). §2's two (exported internals, namespaces) are DONE (D1571,
   D1572); §4's (owner) items are DONE (D1595, mirroring emon), except the
   NuGet icon, a follow-up once nome has one.
2. Push main (the release workflows exist only on local main).
3. GitHub: grant 3sln/nome the organization secrets `CARGO_REGISTRY_TOKEN`,
   `MAVEN_CENTRAL_USERNAME`, `MAVEN_CENTRAL_PASSWORD`, `MAVEN_GPG_PRIVATE_KEY`
   (`MAVEN_GPG_PASSPHRASE`) and the variable `NUGET_USER`; workflow permissions
   read and write; allow Actions to create `v*` and `go/v*` tags; Pages source
   GitHub Actions; private vulnerability reporting (Settings > Code security),
   which SECURITY.md points at, is DONE (owner, 2026-12-10, verified enabled).
4. crates.io token with `publish-new` and `publish-update`.
5. Maven Central: emon's `com.3sln` namespace and signing key.
6. nuget.org Trusted Publishing policy (owner `3sln`, repo `nome`, workflow
   `release-run.yml`), covering `Nome` and `Nome.Slim`.
7. npm: publish each of the twelve first versions by hand (peers first) or with a
   one-off `NPM_TOKEN`, then add each package's trusted publisher (workflow
   `release.yml`) and delete the token.
8. Dry-run the release on GitHub: `gh workflow run release.yml --ref main -f
   version=0.1.0`, and read its summary (a dry run fails on any missing secret).
9. Drop the README's "not published" paragraph and "provisional name" (and the
   guides' matching sentence) in the release commit, or right after the release.
10. Release: `gh workflow run release.yml --ref main -f version=0.1.0 -f
    dry_run=false`.
11. pub.dev: `python3 tools/release/pub_first.py --version 0.1.0`, then enable
    automated publishing and move the package to `3sln.com`.
12. Set `NOME_RELEASE_ON_PUSH`, `NOME_VERIFY_ON_PUSH`, `NOME_PAGES_ON_PUSH` when
    pushes should release, verify and deploy; optionally require `pr / verdict`.
