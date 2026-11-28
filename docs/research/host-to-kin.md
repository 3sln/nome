# Moving the host layer into kin

> **Superseded by D1125 and D1161** ([ROADMAP](../../ROADMAP.md)), for the original host-ownership inventory: kin now owns the resolve state machine and Brotli/WOFF2 decoding. Hosts execute I/O; the early resolver/codec ownership inventory is historical. See [WOFF2](woff2.md) and the later progress sections below.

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
| HK.6 | substitution and the computed value: `Value`, `cascadeAs`, `pseudo*` | the cascade's loop (D1104: `nome.cascadeloop`, each sheet handed in by one call), and substitution, `Value`/`pseudo*` and the computed-text table's fill (D1106: `nome.substitute`, the declarations' texts kept at hand-in) done; `pageGeometry`'s `@page` cascade too (D1107); the `style` attributes' sheets too (D1387, `rb-style-attr`) |
| HK.7 | the resolve phase as a kin state machine | done (D1125: `rs-next`/`rs-apply`) |

**Host lines** (the four main host files: `document.go`, `nome.rs`,
`Document.java`, `Document.cs`): **34143 at D1033, 22843 at D1055, 22355 at
D1070, 22224 at D1074, 20919 at D1104, 19834 at D1106, 19561 at D1107, 17523 at D1122, 16800 at D1123, 16717 at D1124, 11301 at D1125** (and D1106 deleted
`Resolver.java` and `Resolver.cs`, 767 lines, and moved Go's `substitute.go`
to the harnesses) (and Java's and C#'s `Engine` files, which held their loops, lost
~240 lines each).

### What remains

Nothing of HK.0–HK.7: D1387 moved HK.6's last item, the `style` attribute
sheets (the attribute's bytes joined with the shorthand lexicon, built,
checked and expanded), into kin's `rb-style-attr`; the hosts keep only the
arenas, for `sheetAt` and the bundle.

Native work remains the expansion/Context/Provider stack, resource I/O and
handle storage, Config/Engine/public API, native codec/port bindings and Task
execution. Resolve policy, header readers and WOFF unwrapping are kin's;
the existing native resolver registry does the actual fetching.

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


## D1125 — resolve is a suspended kin program

`nome.resolveloop` owns the phase cursor and commands. Native code binds a
requested sheet/DOM/style arena, fetches bytes through the existing registry,
or performs a requested handle lookup/write, clone/splice, cascade or Task
operation. `rs-apply` feeds facts back into the state machine. There is no
native source-selection, import walk, font fallback or resource-plan loop.

The order remains sheets/import closure, re-cascade when sheets arrived,
IMG fetch/ordered decode/attachment, computed and generated-pseudo CSS
pictures, objects, then fonts. `nome.resolveplan` owns picture/srcset/sizes
and image-set choice, URL bases/escapes, supported MIME filtering, codec
selection and intrinsic density arithmetic; `nome.resolvefont` owns font
families/descriptors, supported format pruning and source preference groups.
An invalid cached face falls through; a successful candidate skips the rest
of its group. Deferred results stay retryable and preserve unresolved state.
Final counts include attachments and faces, as the existing API did.

Parsed-sheet cache indices are rebased by kin when imports are inserted.
Import positions keep their own ancestor chains even when they share parsed
arenas. An image batch keeps raw handles paired with submissions, interns in
submission order, and ends its text-offset lifetime before CSS reuses the
plan arena. The font transition clears object rows even in a document with
no sheets. Native maps retain their existing resource-handle lifetimes.

The parsed-sheet builder also became a kin pipeline (`rb-build`), so the
host build command only binds arenas. Tokenization precedes lexicon append;
registration precedes pruning, custom keying, shorthand expansion,
condition marking and layer scanning. Imported media marks rules rather than
pruning them. Dead declaration-text and inner-base helpers leave all four
hosts. Resource charging and cache eligibility are shared kin decisions;
the next I64 total is stored before checking the total bound, retaining
accounting on a named breach. Native fetching and resolver dispatch remain
unchanged.

Fourteen laws take unit from 827 to 841 in three targets. They cover source
preference and densities, MIME/Unicode trimming and malformed byte retention,
CSS escapes, unsupported image positions, font hints/descriptor order,
deferral, parsed-handle rebasing, decode pairing and plan lifetimes,
re-cascade ordering, object success preservation and an empty font phase,
and sheet registration/lexicon/pruning/media order. Mutation and full-gate
results follow below.

The standalone resource gate exposed its three hand-kept dependency lists:
they did not include the new policy. Charging and cache eligibility now live
in the small `nome.resourcepolicy`, independent of planners/codecs/PDF code;
the Go/Java/C# resource harnesses explicitly include it, as their Rust peer
already includes every generated module. All four registry scenarios agree
again. The deferred-cache mutation is repeated against that final module.

Repeatability found a binding regression before commit: imported placeholders
were initialized with null sources in Java/C#, whereas their old builders used
empty arrays. Failed-import bundle serialization exposed it. Both bindings
again use empty arrays. All four repeat arms now produce dump -1382438887 on
180 cases, across forward/reversed runs, separate processes and parallel
Task execution. The affected cross-host gates are rerun on the repaired tree.

Initial interleaved CPU sampling showed a small-document median of 2.139 s
before and 2.355 s after (+10.1%), while book CPU was unchanged. The first
port copied an already-unwrapped sfnt into a byte arena, where Go/Java/C#
had kept the fetched program. Kin now returns a raw-program discriminator;
the native storage binding reuses that input, and only WOFF writes decoded
program bytes. A law requires an empty output arena for a raw sfnt, and
adding the duplicate copy back fails its assertion. Final timings follow.

Final CPU sampling uses the frozen D1124 Go harness, one discarded warm-up
and seven alternating old/new child user+system CPU samples per workload.
The book is 48 chapters; the small run renders 200 distinct documents in one process.

| Workload | Before CPU min / median (s) | After CPU min / median (s) | Median change |
|---|---:|---:|---:|
| book | 2.299612 / 2.323652 | 2.250847 / 2.332160 | +0.4% |
| small | 2.009571 / 2.137670 | 2.028645 / 2.078982 | -2.7% |

The book is effectively unchanged; the small-document regression from the
duplicate raw-font copy is gone. These are samples on a loaded machine,
not a claim of a statistically established speedup.

Final validation: all 71 precommit gates are green on the raw-program tree,
including repeatability and the four-language Task port. Engine is 1,245/1,245;
unit is 841 laws in Go/Rust/C#. Six distinct mutations fail named assertions:
missing IMG fallback, incorrect parsed-sheet rebasing, cached deferral,
unsupported font hints attempted, skipped custom-property registration and
copied raw sfnt bytes. The deferral predicate was rechecked after splitting
resourcepolicy. Every mutation is restored; final engine/unit are rerun.

All 569 corpus/render/book/small cases match the frozen D1124 Go driver in
both render and bundle stages in Go, Rust, Java and C# (4,552 comparisons).
Invoice, report, the tagged fixture and the 48-chapter book also match in
PDF/UA, PDF/A-2/3 b/u/a and combined 2a+UA (32 profile cases, all four hosts).
The driver independently validates the profiles, structure and named refusals.
Both direct entrypoints, `bb bench-doc 48 3` and `smalldocs.sh 200`, complete.

The four main hosts shrink 5,416 net lines (Go 1,223, Rust 1,475, Java 1,358,
C# 1,360), from 16,717 to 11,301. Including resource-registry wrappers, the
net host reduction is 5,470 lines. This task's three commits remove 6,222
main-host lines; the four files are 8,258 lines smaller than D1109's 19,559.
Only HK.6's style-attribute sheet construction remains in track HK.

The staged whitespace check removed trailing blank lines from three new kin
files. All 1,132 generated files remain byte-identical after re-emission;
the full gate sweep is rerun on that exact source tree. The compared drivers
and benchmark programs therefore contain the same generated code and host
bindings.
