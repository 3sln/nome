# Moving the host layer into kin

*Research note. The original read-only spike (2026-10, recorded as D1033) was
a scratch file that did not survive; this is a reconstruction from what the
repo kept of it: ROADMAP track HK, decisions D1033-D1055 and SPEC §5.6. Where
a number below comes from a decision row it names the row. Track HK in
ROADMAP.md is the live plan; this note is the why.*

## What the survey found (D1033, at `9cc86eeb`)

- **The four hand-written hosts were about 42k lines**: Go 10.9k, Rust 11.0k,
  Java 10.4k, C# 10.2k.
- **They were function-for-function copies of each other.** 169 functions
  carried the same name in all four and covered 7.2k of Go's 9.5k function
  lines (`TextPass` 776/806/679/673 lines, `LayoutFacts` 342/283/257/255).
- **The copies were where the work went.** 91 of the last 150 commits touched
  the hosts: 15.0k host lines changed against 32.6k lines of `kin/*.kin`, so
  every two lines of kin cost one more line of four-way port.
- **Most host code did one job**: read a computed value as a host string
  (`Value(el, "prop")`: 112 sites in Go, 109 in Rust, 113 in Java, 147 in
  C#), trim it, switch on a keyword or hand its bytes to a kin parser, and
  push the answer into a kin arena. SPEC §5.1 already said that work is
  kin's; the copies were drift.
- **How much could move.** About 75% of the Go host was portable: 12%
  straight away, and about two-thirds (66%) once a few narrow primitives
  existed. About 20% is the host's by nature: the expansion loop, I/O, the
  embedder API, codecs.

## Why the old reasons no longer held

D190, D208 and D215 kept work in the host for reasons that were **gaps in
what kin could express, not principles**: `nome.lang` had no way to build a
`Blob` from an arena, and a cascade winner names a SHEET that kin had no way
to index into. `nome.test` already built blobs and arenas in all four
targets; keeping them test-only was a convention SPEC §5 never stated. What
still holds is D190's and D801's **stack argument**: the expansion loop, the
expander callbacks and the fetches stay the host's, because holding the loop
is holding the stack. A `StyleSource` callback port was considered and kept
only as a fallback: it would hold a closure, which SPEC §6 forbids.

## The enablers (SPEC §5.6)

Every primitive is **data handed in** by the host; kin still never calls out.

- **Keyword tables** (D1034): `nome.lang/keywords` lays a word list out as a
  flat table at generate time; `kw-index` answers which word a span is.
- **The computed-text table** (D1034, `writer-el` third cell D1038): the
  key enabler. `nome.usedtext` names slots, each a property row; each host
  fills a `Blob` of texts and a `Cells` of spans per node and slot from its
  own `Value` once per cascade. Every style read in kin goes through it.
- **`Blobs`** (D1054): a list of immutable blobs read by shared borrow, so
  Rust's E0499 does not arise. Faces are its first use; sheets and image
  bytes are next.
- **The face table** (D1054), **the image tables** (D1048), **the
  writing-mode table** (D1050), **the resolve-state table** (D1052).
- **Scratch arenas are kin's own** (D1054): `new-cells` is engine vocabulary.
- **`Bytes`** (D1106): an owned growable byte buffer viewable as a `Blob`.
- The computed-text table is measured at `NODES` by `bb bench table`
  (D1124); its full row and transient allocation costs are recorded below.

## Order and progress

Decoding first, because every later item goes through it; then the arena
builders, the text pass, projection, generated content, substitution and the
resolve phase. Each slice is one commit, all four hosts, engine rows
unchanged.

| Item | What | State |
|---|---|---|
| HK.0 | the enablers above | done (measurement D1124; `Bytes` D1106) |
| HK.1 | used-style decoding: keywords, lengths, colours, layer lists, radii | done (D1034-D1045) |
| HK.2 | layout and paint arena builders | done (D1047-D1052; `pageGeometry` D1107, through HK.6's loop) |
| HK.3 | the text pass | done (D1054, D1055: `tp-text-pass`) |
| HK.4 | `Project`, `Emit`, `DisplayList`, `Render` and the projection loop | `Project` done (D1070: `pj-project`); the page walk done (D1074: `nome.emitloop`); done (emission D1123, root forced-break suppression D1124) |
| HK.5 | generated content and markers | done (D1114–D1116) |
| HK.6 | substitution and the computed value: `Value`, `cascadeAs`, `pseudo*` | the cascade's loop (D1104: `nome.cascadeloop`, each sheet handed in by one call), and substitution, `Value`/`pseudo*` and the computed-text table's fill (D1106: `nome.substitute`, the declarations' texts kept at hand-in) done; `pageGeometry`'s `@page` cascade too (D1107); the `style` attributes' sheets left |
| HK.7 | the resolve phase as a kin state machine | open |

**Host lines** (the four main host files: `document.go`, `nome.rs`,
`Document.java`, `Document.cs`): **34143 at D1033, 22843 at D1055, 22355 at
D1070, 22224 at D1074, 20919 at D1104, 19834 at D1106, 19561 at D1107, 17523 at D1122, 16800 at D1123** (and D1106 deleted
`Resolver.java` and `Resolver.cs`, 767 lines, and moved Go's `substitute.go`
to the harnesses) (and Java's and C#'s `Engine` files, which held their loops, lost
~240 lines each).

### What remains

- **HK.4**: emission finished (D1123): kind/byte pairs in a `Blobs`,
  collision-checked stream deduplication and ID indexing in `Cells`. Root forced-break
  suppression is done (D1124), with printed numbering and physical parity
  kept separate.
- **HK.5**: `Generated`, `generate*`, `markerString`, `listItemValue`,
  `contentNode`, `imageNode`, `ChildTextOf`. Needs `Bytes`.
- **HK.6**: substitution and the cascade itself. The cascade's loop is kin's
  (D1104): the host hands each sheet in with one call (D208's "a winner names
  a sheet" answered by recording what the loop reads of a sheet when it is
  handed in), the writing-mode table is the pass's by-product, and the entry
  points are element ranges writing arenas kin owns (see
  [stylo-cascade.md](stylo-cascade.md)). Substitution, `Value`/`pseudo*`
  and the computed-text table's fill are kin's too (D1106), over `Bytes` and
  the declarations' texts kept at hand-in, and so is `@page`'s geometry
  (D1107). Left: the `style` attributes' sheets.
- **HK.7**: which URLs to fetch, srcset/`image-set` choice, `@import`
  splicing, `@font-face` source choice. The fetch stays the host's.
- **`pageGeometry`** (left from HK.2): done (D1107) -- each sheet's `@page`
  candidates collected as HK.6's loop takes it, the winners read from the
  kept declaration texts.
- **Stays in the host** (~2.2k Go lines): the expansion loop and
  `Context`/`Provider`, the resource registry and I/O, `Config`/`Engine`/the
  public API, image codecs, brotli, `Task`, the wasm/c/pod bindings.

## D1123: emission orchestration

`nome.emitfile` owns picture resource keys, encoded image rows and stream
deduplication, font embedding, links, bookmarks and the writer sequence.
Hosts supply immutable kind/byte pairs at the requested keys and the existing
SPEC §5.6 tables. The four main files shrink by 723 lines (Go 283, Rust 344,
Java 47, C# 49), from 17,523 to 16,800. Including the Engine and Projection
wrappers, the net host reduction is 1,193 lines.

All 568 plain corpus/render/book/small documents match pre-change `536ea781`
in all four hosts. Invoice, report, the tagged fixture and the 48-chapter
book also match that driver in PDF/UA, PDF/A-2/3 b/u/a and combined 2a+UA
(32 successful profile comparisons). The unannotated render document lacks
a language and is correctly refused under PDF/UA; named refusals are checked
by the driver gate. Engine remains 1,228 rows; unit grows 818 → 824 laws in
Go, Rust and C#. Three mutations fail named assertions: JPEG stream offset,
ignored URL base, and last duplicate ID replacing the first. The Go unit
failure report now shows failures instead of only the first 40 passing tests.

Timing uses the committed `benchdoc.go` and `smalldocsgo.go` harnesses compiled
against both revisions, child user+system CPU, one discarded warm-up and seven
alternating old/new samples per workload. The book has 48 chapters; the small
workload renders 200 distinct `smalldoc.py` documents in one process.

| Workload | Before CPU min / median (s) | After CPU min / median (s) | Median change |
|---|---:|---:|---:|
| book | 2.4758 / 2.5938 | 2.4927 / 2.6005 | +0.3% |
| small | 2.4399 / 3.0274 | 2.6717 / 3.2037 | +5.8% |

The book median is effectively unchanged. Small-document CPU has a +5.8%
median in this run, with broad overlapping ranges (before 2.440–3.441 s,
after 2.672–3.571 s); this is recorded rather than treated as a measured win.
The table grows from 118 to 121 slots for the three bookmark properties.
Both direct entrypoints (`bb bench-doc 48 3` and `smalldocs.sh 200`) also
complete. The root-break suppression fix and the resolve state machine remain separate
slices.


## D1124 — printed root pages and the table at NODES

CSS Break 3 §3.1.1 propagates breaks only until the matching fragmentation
context. CSS Paged Media 3 §3.3 suppresses the empty pages before the root's
first content, while retaining their physical side when choosing the first
printed page. A baseline engine row confirmed the old two-page result; the
same row now expects one. `rd-printed-break` omits that leading prefix before
numbering fragments. Its opaque progression carries direction in the low bit
and suppressed physical pages above it, so `:first:left/right`, interior
spread blanks, links, bookmarks and page counters all agree on printed page
zero. Kin selects first-page geometry after break propagation; the four
host preselection wrappers are removed.

Seventeen engine assertions take the suite to 1,245; three round laws take
unit to 827 in Go/Rust/C#. Three mutations fail assertions: restoring the
absolute page prefix, discarding its side, and ignoring it when selecting
first-page geometry. The restored tree passes all 59 precommit gates.
All 568 unaffected corpus/render/book/small documents match the frozen D1122
driver in all four hosts. The 81 root-value/profile combinations agree across
all four hosts: auto/column/avoid/avoid-page remain byte-identical, and only
forced roots change. Invoice/report/tagged/book profile comparisons also
remain identical. The new root fixture passes the independent driver checks
in plain, tagged and archival modes.

`bb bench table` measures the production computed-text fill at NODES =
1,000,000, with 121 slots and stride 3, against a real wide parent/sibling
DOM, no authored declarations, and natural arena growth. On Go 1.21.3,
darwin/arm64, 32 GiB RAM: 363,000,000 cells = 1,452,000,000 raw row bytes;
capacity 1,792,958,464 bytes; added live heap 1,805,749,568 bytes;
total allocated 9,047,791,104 bytes; max RSS 5,359,206,400 bytes;
peak footprint 6,406,992,896 bytes; zero swaps. Fill CPU/wall timing is
1.28 user + 1.13 system / 2.50 real seconds (inner elapsed 2.206 seconds).
Only 293 interned text bytes are needed by this fixture. It measures the
table, not a full million-node layout: authored values and other pipeline
arenas add memory. The fill succeeds without a callback fallback, but the
transient cost is material. `bb bench` still runs its default comparators.

Main hosts shrink another 83 lines (Go 37, Rust 28, Java 9, C# 9), from
16,800 to 16,717. Including Engine/Projection wrappers, the net reduction is
105 lines. HK.0 and HK.4 are complete; HK.6's style-attribute sheets and HK.7's
resolve state machine remain.
