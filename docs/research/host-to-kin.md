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
- Still to build: the **memory measurement of the computed-text table** at
  the `NODES` limit.

## Order and progress

Decoding first, because every later item goes through it; then the arena
builders, the text pass, projection, generated content, substitution and the
resolve phase. Each slice is one commit, all four hosts, engine rows
unchanged.

| Item | What | State |
|---|---|---|
| HK.0 | the enablers above | done but the table measurement (`Bytes`: D1106) |
| HK.1 | used-style decoding: keywords, lengths, colours, layer lists, radii | done (D1034-D1045) |
| HK.2 | layout and paint arena builders | done (D1047-D1052; `pageGeometry` D1107, through HK.6's loop) |
| HK.3 | the text pass | done (D1054, D1055: `tp-text-pass`) |
| HK.4 | `Project`, `Emit`, `DisplayList`, `Render` and the projection loop | `Project` done (D1070: `pj-project`); the page walk done (D1074: `nome.emitloop`); images, fonts, links and outline left |
| HK.5 | generated content and markers | open |
| HK.6 | substitution and the computed value: `Value`, `cascadeAs`, `pseudo*` | the cascade's loop (D1104: `nome.cascadeloop`, each sheet handed in by one call), and substitution, `Value`/`pseudo*` and the computed-text table's fill (D1106: `nome.substitute`, the declarations' texts kept at hand-in) done; `pageGeometry`'s `@page` cascade too (D1107); the `style` attributes' sheets left |
| HK.7 | the resolve phase as a kin state machine | open |

**Host lines** (the four main host files: `document.go`, `nome.rs`,
`Document.java`, `Document.cs`): **34143 at D1033, 22843 at D1055, 22355 at
D1070, 22224 at D1074, 20919 at D1104, 19834 at D1106, 19561 at D1107** (and D1106 deleted
`Resolver.java` and `Resolver.cs`, 767 lines, and moved Go's `substitute.go`
to the harnesses) (and Java's and C#'s `Engine` files, which held their loops, lost
~240 lines each).

### What remains

- **HK.4**: `Project`, `Emit`, `DisplayList`, `Render` and the projection
  loop. Needs `Blobs` for image bytes and a Cells-keyed dedupe for `seenRow`.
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
