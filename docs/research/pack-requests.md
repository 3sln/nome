# Pack requests: emon's pack SDK, for nome (B15, D1462)

Owner direction (2026-12-03): give nome's SDKs a pack request handler like
emon's -- requests, events for progress and status, download URLs with
fallbacks, caching where the platform has a cache, and a generic fallback
when the embedder refuses. The related licence decision: optional packs
whose licence nome will not redistribute (GPL/LGPL hyph-utf8 and LibreOffice
dictionaries, `fetch-only` in the catalogue) are the END USER'S choice --
nome offers them through this mechanism with their licence and URL shown,
and the user's handler fetches or refuses them.

## 1. What emon has

Read from `~/Projects/@3sln/emon` (read only).

- **Catalogue.** `release/packs/packs.edn`, generated into kin
  (`kin/packdata.kin`). A pack (`PackInfo`) has an id, a revision, an engine,
  a kind, an SPDX licence, a total size and files (`PackFile`: name, size,
  SHA-256).
- **Request.** `PackRequest` (C `emon_pack_request`): pack, rev, engine,
  kind, licence, bytes, reason, request engine and files, each file with
  `urls[]` best first. No "optional" flag: a pack only some pages need is
  `conditional` and not fetched ahead of time.
- **Hook.** One, `onPackNeeded`, asked only when the pack is missing, the
  mode is not `never`, `EMON_OFFLINE` is unset and a hook is set. Answers
  (`PackAction`): 0 none, 1 FETCH, 2 PROVIDE (bytes or a path), 3 DECLINE,
  4 SUBSTITUTE. The final action is kin's (`ad-pack-action`,
  `kin/adapters.kin`): present -> use; offline or `never` -> unread; no hook
  -> `auto` fetches, else unread; FETCH fetches only under `auto`; PROVIDE
  installs; anything else is unread. A hook that throws declines.
- **Events.** Two streams. Download events: START 1, PROGRESS 2, DONE 3,
  FAILED 4, CANCELLED 5 (kind, pack, done, total, initiator, message;
  answering true cancels). Status for UIs: MISSING 0, QUEUED 1, DOWNLOADING
  2, VERIFYING 3, READY 4, FAILED 5 (`PackStatus`: id, state, done, total,
  mirror, reason, will_retry), plus summaries and a JSON snapshot.
- **URLs.** A content-addressed primary (`<base>/sha256/<hex>`), GitHub
  release assets as the fallback, then the app's mirrors (a base, or a
  template with `{sha} {id} {rev} {file}`; `replace` drops the defaults).
  The default fetchers try them in order, HTTPS only (HTTP to loopback for
  tests), 20 s to connect, 64 KiB reads with progress, refused past the
  pinned size; a mismatch, 404 or error moves to the next URL.
- **Integrity.** Exact size, then SHA-256 as 64 lower-case hex digits,
  whatever the source.
- **Cache.** `<store>/<id>@<rev>/<file>` under the platform's user cache
  (`EMON_PACK_CACHE`, `~/Library/Caches/emon/packs`, `%LOCALAPPDATA%`,
  XDG), atomic writes (`.part` + rename), a bad file deleted, hits
  re-verified. JS: the cache is injected (`get`/`put`), detected as Cache
  Storage, IndexedDB, a Deno or node directory, else none.
- **Defaults.** A library registry is `never` (no network); the turnkey
  setups install the HTTP fetcher and `auto`; the CLI downloads. No licence
  prompt: the licence is a field the app shows.
- **Per language.** C, Rust (reference), Go, Java, C#, JS, Dart; each has
  `onPackNeeded`, a fetcher type, event and status callbacks or streams.

## 2. What nome had

- **The catalogue** (B15, D1366): `release/resources.tsv`, 151 rows from
  hyph-utf8 and LibreOffice at pinned commits, ICU's word lists and the nine
  font packs, each with an id, tags, format, exact size, SHA-256, SPDX
  licence, `ship` or `fetch-only`, version and one HTTPS URL; pack rows
  name their members. Licence decisions in [resource-catalogue.md](resource-catalogue.md).
- **The library never fetched.** A render reports what it lacked:
  `Projection.MissingHyphenation()`, `MissingSegmentation()` and the
  missing-glyph warning (`MissingGlyphText()`, `U+XXXX` code points).
  Embedders register bytes: `Config.Hyphenation`, `Segmentation`,
  `FontPack`, `Pack` (D1364, D1370, D1373; the C API, C++ and pod since
  D1387).
- **The CLI's store** (host/cli): catalogue lookup (RFC 4647, pack members
  first), a content-addressed cache `resources/sha256/<hex>`, curl as HTTPS
  transport, a lockfile, `nome resources list|fetch|verify|pin|prune`, and an
  auto-fetch after a render that reported missing dictionaries -- including
  copyleft-only ones, without asking.
- **Ports on the config** (D1415): an embedder capability (entropy) is a
  config field the engine reads when built, defaulting to the secure
  platform source; the same shape suits a pack handler.

## 3. The mapping

| emon | nome |
| --- | --- |
| `packdata.kin` catalogue | `kin/packcat.kin`, generated from `release/resources.tsv` by `kin/scripts/packcat.py` (`bb tables` diffs it) |
| `PackRequest` (pack, rev, engine, kind, licence, bytes, files[urls]) | `PackRequest`: reason, want, kind, pack (the catalogue id), tag, format, bytes, sha256, licence, redistributable (`ship`), version, urls, fallback -- one file a request, as every catalogue row is one file |
| `ad-pack-action` | `pq-action` (kin): the same table; SUBSTITUTE has no nome meaning |
| PackAction none/FETCH/PROVIDE/DECLINE | DEFER/FETCH/PROVIDE/DECLINE (DEFER is emon's none, asked again next render) |
| status MISSING..FAILED | the same numbers, plus DECLINED 6; `source` on READY (memory, cache, provided, download) says "cached" |
| events START..CANCELLED | the same numbers and meaning |
| R2 `/sha256/<hex>` + GitHub fallback + app mirrors | the catalogue's pinned URL + the same commit on jsDelivr (`cdn.jsdelivr.net/gh/OWNER/REPO@REF/PATH`) + the app's mirrors (`BASE/sha256/HEX` or `{sha}`, `{id}`, `{name}`); `pq-urls` |
| fetch policy | `pq-url-ok` (kin): HTTPS, or HTTP to 127.0.0.1, localhost, [::1] |
| SHA-256 + size | `pq-verify` (kin, `nome.digest`): size, then digest |
| `<store>/<id>@<rev>/<file>` | `ROOT/resources/sha256/<hex>`, the CLI's layout and root, so the library and the command share one cache |
| JS injected cache, detected | the same: Cache Storage, IndexedDB, a node directory (the CLI's layout), else none |
| library default `never` | `NewPacks()` is NEVER; a config without `Packs` asks nothing |
| turnkey `auto` + fetcher | `DefaultPacks()` / `Packs::defaults()` / `Packs.defaults()` |
| `takeNotes()` | `TakeNotes()`: `pack-WHAT:ID[: DETAIL]; fallback: ...` (`pq-note`) |

What happens during a render: the engine projects as always. With a
`Packs` that is not NEVER and a warning, `pq-requests` turns the warnings
into requests (`have` = font packs the config already registered); each is
answered (memory, verified cache file, hook, fetcher), every byte checked by
`pq-verify`, cached, then registered on a COPY of the config (as
`Hyphenation`, `Segmentation`, `FontPack` register), and a new engine from
the copy renders the document again (it has no `Packs`, so it asks nothing).
Nothing obtained: the first projection is emitted -- the fallback, which is
what nome printed before (no hyphenation for that language, UAX #14
breaking, the configured fonts and `.notdef`). Output is byte-identical for
a document that needs nothing, and for any document without `Packs`.

## 4. The API per language

- **Go** (`host/go/nome/packs.go`): `NewPacks()`, `DefaultPacks()`,
  `(*Packs).SetMode(PacksNever|PacksCache|PacksAuto)`, `OnPackNeeded(func(PackRequest) PackDecision)`,
  `SetFetcher(PackFetcher)`, `SetCacheDir`, `SetMirrors(list, replace)`,
  `SetCatalogue`, `OnPackEvent(func(PackEvent) bool)`, `OnPackStatus(func(PackStatus))`,
  `TakeNotes()`, `Requests(cfg, proj)`, `Answer(cfg, proj)`;
  `(*Config).Packs(p)`; `HTTPPackFetcher()`, `DefaultPackCacheDir()`,
  `ErrPackCancelled`.
- **Rust** (`nome::packs`): `Packs::new()`, `Packs::defaults()`, builder
  `.mode(Mode::Auto)`, `.on_pack_needed(|r| PackDecision::Fetch)`,
  `.fetcher(curl_fetcher())`, `.cache_dir(Option<PathBuf>)`,
  `.mirrors(&[..], replace)`, `.catalogue(bytes)`, `.on_pack_event`,
  `.on_pack_status`; `take_notes`, `requests`, `answer`;
  `Config::packs(Option<Rc<Packs>>)`, `Config::packs_of()`.
- **Java** (`nome.Packs`): `new Packs()`, `Packs.defaults()`, `mode(Packs.AUTO)`,
  `onPackNeeded(Function<PackRequest, PackDecision>)` with
  `PackDecision.fetch()/provide(byte[])/decline()/defer()`,
  `fetcher(Packs.Fetcher)`, `cacheDir(Path)`, `mirrors(List, boolean)`,
  `catalogue(byte[])`, `onPackEvent(Predicate)`, `onPackStatus(Consumer)`,
  `takeNotes()`; `Engine.Config.packs(Packs)`; `Packs.httpFetcher()`.
- **C#** (`nome.Packs`): the same in C#'s case: `Mode(Packs.Auto)`,
  `OnPackNeeded(Func<PackRequest, PackDecision>)`, `Fetcher(PackFetcher)`,
  `CacheDir`, `Mirrors`, `Catalogue`, `OnPackEvent(Func<PackEvent, bool>)`,
  `OnPackStatus(Action<PackStatus>)`, `TakeNotes()`; `Config.Packs(p)`;
  `Packs.HttpFetcher()`.
- **JS / Wasm** (`sdk/js/nome.mjs`): `new Packs()`, `Packs.defaults()`,
  `.mode("auto")`, `.onPackNeeded(async (r) => ({action: "fetch"}))`,
  `.fetcher(httpPackFetcher())`, `.cache(detectPackCache() | nodePackCache(dir)
  | cacheStoragePackCache() | indexedDBPackCache() | null)`, `.mirrors`,
  `.catalogue`, `.onPackEvent(fn)` / `.onPackStatus(fn)` (each answers an
  unsubscribe), `.takeNotes()`; `config.packs(p)`. The module's kin is
  reached through `nome_pack_requests`, `nome_pack_action`,
  `nome_pack_url_ok`, `nome_pack_verify`, `nome_pack_note` and
  `nome_config_clone`.
- **C** (`host/c/nome.h`): `nome_config_packs(cfg, mode, cache_dir, cache_len,
  mirrors, mirrors_len, replace, hook, status, event, user)` with
  `nome_pack_request`, `nome_pack_decision`, `nome_pack_status`,
  `nome_pack_event` and the `NOME_PACKS_*`, `NOME_PACK_*` constants;
  `nome_config_pack_notes(cfg)`. The curl fetcher is the library's.
- **C++** (`sdk/cpp/nome.hpp`): `Config::packs(mode, hook, status, event,
  cache_dir, mirrors, replace)` with `std::function`s and `PackDecision`;
  `Config::pack_notes()`.
- **pod**: `config-packs` (config, mode, a policy -- `fetch`, `decline`,
  `defer` or `ship`, since a pod cannot call back -- cache directory,
  mirrors, replace) and `config-pack-log` (the hook calls, statuses, events
  and notes since the last call).
- **CLI**: auto-fetch now goes through the library's `Packs` (cache mode
  with `--offline`); what nome may redistribute is fetched, a `fetch-only`
  resource is fetched only with `--accept-licences` or a yes at a terminal
  prompt (its licence and URL are shown either way), a font pack only with
  `--fetch-fonts` (a cached one is used); hints name what to do.

## 5. Decisions

- **Kin first.** What is needed (`pq-requests`, the RFC 4647 lookup with pack
  members first, the CJK class choice), the action table (`pq-action`),
  the URL list and mirror templates (`pq-urls`), the fetch policy
  (`pq-url-ok`), the integrity verdict (`pq-verify`) and the notes are kin's.
  The hosts keep the I/O: the hook call, the fetcher, the file cache, the
  callbacks and the re-render.
- **The catalogue is in the engine**, not only the CLI: a library request
  carries its URLs and licence without the embedder shipping the TSV. 44 KB,
  two six-bit units a byte in a units string (Java's constant pool limit).
- **Render again, not mid-render.** An engine reads its registrations once
  (SPEC 5.3 rule 4), so what a render obtained is registered on a copy of
  the config and a second engine renders; the first engine is unchanged and
  the next render asks again (answered from memory).
- **No defaults that reach the network.** NEVER is the library default; a
  fetch needs AUTO and a fetcher; the CLI's policy asks before a copyleft
  download.
- **Font requests** come from the missing-glyph warning's code points:
  Arabic, Hebrew, Devanagari, Bengali, Thai; CJK text wants `cjk-jp` when it
  has kana, `cjk-kr` for hangul and `cjk-sc` for han without kana. D1473
  replaced the CJK half: see section 7.

## 6. Left

- ~~A strict setting~~ (D1473, section 7).
- ~~`nome resources fetch` asks one URL~~ (D1473, section 7).
- ~~Status summaries and a JSON snapshot~~ (D1483, section 9).
- ~~Cache eviction and an mtime memo~~ (D1478, section 8); ~~a cap in the C
  API and `nome resources prune --max-bytes`~~ (D1483, section 9).

## 7. D1473: the language's pack, a required mode, the CLI's URLs

- **The CJK pack is the one the fallback would use.** The heuristic above
  asked for `cjk-sc` for any Han without kana and ignored `lang`, so a
  `zh-Hant` or `ja` document fetched a face the fallback would not have
  chosen first once the right one was registered (D1360's
  `bf-pack-rank`: kana JP, Hangul KR, Bopomofo TC, then the pack the content
  language names, then catalogue order). Now the projection writes the
  missing characters for the request with their element's region
  (`pj-missing-wants`: `U+6F22/3`, `ut-cjk-region`'s reading of the nearest
  `lang` -- the same function the fallback, emphasis marks and line breaking
  read, so `zh-HK`/`zh-TW`/`zh-MO`/`yue` are TC, `zh-Hans-*`/`zh-CN`/`SG`/`MY`
  SC, `ja` JP, `ko` KR) and `pq-font-packs` asks per character for the pack
  `bf-pack-script` and the rank give: kana JP, Hangul KR, Bopomofo TC, Han
  its region's. Han that no language places is drawn by the first CJK pack
  registered in catalogue order, so it asks for nothing when another CJK
  pack is asked for, and for `cjk-sc` (the old heuristic) only alone. The
  script ranges are now `bf-pack-script`'s, the fallback's own (Arabic
  Extended-B, CJK symbols and full-width forms were missed). A character is
  listed once (the projection lists DISTINCT characters, D1299), at its
  first element: the same Han in a `ja` and a `zh-Hant` paragraph asks for
  the first one's pack only. The warning text the hosts print is unchanged.
- **Required.** `SetRequired(true)` and its kin in every binding: a request
  that ends without its bytes fails the render with `pack-required: NOTE |
  NOTE` (`pq-required` words it from the failed requests' notes) instead of
  falling back; in mode NEVER a required `Packs` asks nothing and fails any
  render that needs a pack. Off by default. C and C++ or
  `NOME_PACKS_REQUIRED` (16) into the mode rather than growing
  `nome_config_packs`' signature; the pod takes a seventh argument; the CLI's
  `--require-packs` answers from its notes (its hints still print, nothing is
  written).
- **`nome resources fetch` asks the library's URLs.** The store builds the
  entry's catalogue row and asks kin's `pq-urls` for it -- the pinned URL,
  jsDelivr for a GitHub raw URL, then `--mirror` bases or templates -- and
  tries them in order (HTTPS only, as the store always was), a 404, transport
  error or wrong byte moving to the next.

## 8. D1478: the cache's memo and its limit

**The memo.** Section 6's trade-off, taken. Not a `HEX.ok` beside the file
but `ROOT/resources/memo/HEX`, so `resources/sha256/` still holds only cached
files (the CLI's `list`, `verify` and `prune` walk it). Its text is kin's
(`pq-memo`): `nome-pack-memo SIZE MTIME`, the modification time in
microseconds since 1970 -- the finest unit all five hosts read (Go
`UnixMicro`, Rust `as_micros`, Java `FileTime.to(MICROSECONDS)`, C# ticks / 10,
node's BigInt `mtimeNs / 1000n`), so a memo one host wrote another trusts.
`pq-memo-trusted` answers 1 only when the memo is exactly the one `pq-memo`
writes for the file's stat now and the size is the pinned one; anything else
-- a moved time, another size, a memo cut short, none -- is hashed again
(`pq-verify`) and, when it passes, the memo rewritten; a failure removes the
file and its memo. A trusted read emits no `verifying` status, which is how
`bb packs` sees the memo work. The residual risk is section 6's: bytes
changed under a kept size and time are used (the gate shows it, with a
comment byte changed); the cache is the user's own directory.

**The limit.** Off by default; set, it is checked after every write. A
file's last use is its memo's modification time, because each host rewrites
the memo on every use: atime is unreliable, and touching the cached file
itself would move the time the memo vouches for. The host lists
`USE SIZE HEX` a line; kin (`pq-evict`) names what goes: the oldest use
first, the lower digest on a tie, never the file just written, until the
rest fit. Sizes and times are 64-bit in kin.

## 9. D1483: a cap in the C API, `prune --max-bytes`, summaries and a snapshot

- **A new C call, not a longer one.** `nome_config_packs` has eleven
  arguments and a stable ABI, so the cap is `nome_config_pack_cache_limit(cfg,
  bytes)`, called after it: the Rust `Packs` the call installed keeps its cap in
  a `Cell`, so a `Packs` already on a config can be capped (`set_cache_limit`).
  -1 for a negative cap or a config with no Packs; C++ `Config::pack_cache_limit`
  throws on the same.
- **One eviction.** The stat-and-delete half of D1478's eviction is now a free
  function, `packs::evict_cache(root, limit, keep)`: the runtime cap calls it
  after a write with the file just written as `keep`, and `nome resources prune
  --max-bytes N` calls it once with no `keep`. Kin's `pq-evict` is the only
  chooser (least recently used first, a use being the memo's time, ties by
  digest), so the command and the runtime cannot disagree. The command takes no
  `--all` and no names and rejects 0 (a cap of 0 is no cap): a cap is a size,
  not a judgement of what is wanted, so a locked file goes if it is the least
  recently used and `nome resources fetch` restores it. It also empties `tmp`
  and drops memos whose file is gone, as `prune` does.
- **Status summaries and a snapshot (emon's `PackSummary` and `status_json`).**
  Emon's summary is a live aggregate over packs in flight, for a progress bar;
  nome's `Packs` is called at the end of a render and has no UI loop, so the
  question it can answer is what a run came to. Every host that has a `Packs`
  already funnels every status through one function; that function now also
  records it in a TABLE kin owns, one line a pack (`pq-status-record`: the line
  is replaced, so the table is as long as the distinct packs, never the number
  of renders; fields are cleaned of tabs and newlines). Kin reads it
  (`pq-status-report`) as a one-line summary (`packs: R requested, S served (C
  cached), D declined, F failed, U unanswered`) or a JSON snapshot with the
  counts and each pack's state name, source, bytes done and total, mirror and
  reason. Served is ready; cached a served pack from memory or the cache;
  refused is declined plus failed; unanswered anything that never reached one
  of those (missing, queued, downloading, verifying). A pack counts by its LAST
  status, so a pack that failed on one render and was served on the next is
  served. The hosts keep the table's text, a lock and the call; no counting,
  naming or escaping is in a host. Go `Summary()`/`StatusJSON()`, Rust
  `summary()`/`status_json()`, Java `summary()`/`statusJson()`, C#
  `Summary()`/`StatusJson()`, JS `summary()`/`statusJson()` (through two new
  hidden exports, `nome_pack_status_record` and `nome_pack_report`), C
  `nome_config_pack_summary`/`nome_config_pack_status_json`, C++
  `pack_summary()`/`pack_status_json()`, the pod's `config-pack-status`. The CLI
  keeps its stderr hints: it has one process per run and no embedder to read a
  table.

## 10. D1488: the press profile as a pack, and a byte source

Owner decisions 2026-12-03 (docs/research/press-profile-pack.md): FOGRA51
(PSO Coated v3) from the ICC registry's plain `.icc` is the default; ECI's
`pso-coated_v3.zip` is the fallback, read by a small zip reader in kin; the
other registered conditions are listed; nome ships and mirrors no profile.

**The request (kin).** Press profiles are catalogue rows like any other
(`release/press-profiles.tsv`, appended to `pq-cat` by `packcat.py`): kind
`icc`, `tags` the ICC characterisation registry's name (FOGRA51,
CGATS21-2-CRPC6, CGATS21-2-CRPC5, JCS2011), `version` the profile's `desc`;
kind `zip`, `tags` the profile's id and `format` `zip:ENTRY`, an archive that
carries the same bytes. `pq-press-requests` writes one request line (reason
`missing-output-intent`) IF AND ONLY IF the job converts (`color-conversion:
cmyk` or a PDF/X claim) and has no output intent (`pq-press-want`); the
condition is `output-condition`, and unset or `Custom` is FOGRA51. Its URLs:
the registry's, the app's mirrors, then the publisher's zip. A condition with
no row asks nothing. What is obtained is registered on the copy of the config
by `jb-intent-pack` (profile, condition, the profile's description), so the
writer adds `/RegistryName (http://www.color.org)` and `/Info (desc)`; an
embedder's intent is written as before. Nothing obtained: today's refusal,
`pdfx-needs-output-intent` / `color-conversion-needs-output-intent`, whose
text now names the pack (`pq-press-known`).

**What a source may be (kin).** `pq-unpack` takes whatever bytes a fetcher
or handler gave: not a ZIP, they are `pq-verify`d as always; a ZIP from one of
the pack's `zip` URLs (or of a `zip` row's exact size) must be that row's
bytes (size, SHA-256) and its pinned entry is read; any other ZIP (a
handler's: ECI, Idealliance, VIGC and JPMA all ship zips) is searched for a
`.icc`/`.icm` entry of the pinned size. The entry then passes the profile's
own pins. `nome.packzip` reads the central directory (an ECI zip's local
header has no sizes: flag bit 3), stored or deflated entries through
`nome.inflate` (raw, `iz-raw-limit`), and refuses by name encryption, ZIP64,
more than one disk, other methods, a missing or wrongly sized entry, a stream
that would inflate past the pinned size, and an archive cut short. A fetch of
a `zip` URL may answer the archive's pinned size (`pq-url-max`); a handler's
source may hold the larger of the pins and `NOME_LIMIT_RESOURCE`
(`pq-source-max`, 32 MiB by default), checked BEFORE the host reads it.

**The byte source (hosts).** A handler's PROVIDE still takes bytes. It may
instead hand nome a source: its size, then reads by offset, so nome checks the
size against `pq-source-max` before reading a byte and never needs a path or
a file handle. nome reads it whole (a ZIP's directory is at its end, so a
stream would be buffered anyway, and the cap bounds it), then `pq-unpack`s.

| Binding | A source | Bytes still |
| --- | --- | --- |
| Go | `PackSource` = `io.ReaderAt` + `Size() int64` (`*bytes.Reader`, `*io.SectionReader`): `PackDecision{Action: PackProvide, Source: s}` | `Data` |
| Rust | trait `PackSource { size(); read_at(offset, buf) }`, `PackDecision::ProvideSource(Box<dyn PackSource>)` | `Provide(Vec<u8>)` |
| Java | interface `Packs.PackSource { size(); read(offset, buf, off, len) }`, `PackSource.of(byte[])`, `PackSource.of(SeekableByteChannel)`; `PackDecision.provide(PackSource)` | `provide(byte[])` |
| C# | a `Stream`: `PackDecision.Provide(Stream)`; a seekable one's `Length` is checked first, another is read to the cap | `Provide(byte[])` |
| JS | `{action: "provide", data: Blob}` (size, then `slice().arrayBuffer()`), or a `ReadableStream` (read to the cap) | `Uint8Array`, `ArrayBuffer` |
| C | `nome_pack_decision` gains `size`, `read_at(source, offset, buf, len)` and `source` after its three fields; nome zeroes them before the hook, so a hook built before ignores them | `data`, `len` |
| C++ | `PackDecision::provide_source(size, std::function<int64_t(int64_t, uint8_t*, int64_t)>)` | `provide(bytes)` |
| pod, CLI | no callback: the pod's `fetch` and the CLI's downloads go through the same `pq-unpack`; the CLI's `--press-profile FILE` provides an `.icc`, `.icm` or `.zip` the user downloaded | |
