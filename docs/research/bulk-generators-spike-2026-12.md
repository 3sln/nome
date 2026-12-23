# Bulk generator elements: bounded memory at any length (BG0 spike, D1622, 2026-12)

The owner (2026-12-10): "bulk generator elements (database query -> table
rows) are gonna be a common pattern. This can be our next major set of
roadmap items." The workload is a 20,000-50,000-page financial report that is
mostly one table of numbers. Today nome holds about 6 MB a page (Rust
footprint, D1613), so 20,000 pages need ~120 GB and 50,000 ~300 GB. The goal
is memory that does not grow with the output, and, once expanders are
data-driven, does not grow with the input either.

This spike measures where the memory goes, prototypes the end state on the
financial report, rules on every feature that crosses a shadow boundary,
sketches the SDK on every host, lists the SPEC deltas and replaces the
BG1-BG3 placeholders with sized slices. It changes no engine code. The
throwaway prototype is on the local branch `spike/bg0` in the D1622 worktree
(not pushed, not merged); its harness is a scratch copy of the Go host.

## 0. Result

- **The memory is input-shaped, not output-shaped.** At 251 pages (split
  variant, 60-row tables, Go live heap after the projection, 1,157 MB =
  4.6 MB a page), the per-node and per-box tables hold 94% (4.35 MB a page:
  the computed-text table 2.25, cascaded rows 0.73 + 0.12 + 0.19, used
  lengths 0.70) and the projection's fragments, lines and runs 5.5%
  (0.25 MB a page). The PEAK is inside the projection rounds (7.1 MB a
  page live), not in emission (6.3 MB a page). So BG1 alone -- streaming
  emission and freeing fragments -- removes the output-shaped 0.25 MB a page
  and the 1.7 MB a page emission transient, but it does not lower today's
  peak at all, because the peak is the rounds' per-box scratch over per-node
  tables that BG1 does not touch. After ST4/ST14 (per-node tables to ~1 MB a
  page) BG1 matters more, and memory still grows ~1 MB a page.
- **Flat memory needs the per-host unit freed, and the prototype shows it
  works.** Rendering the same report as a sequence of independent
  documents of 25 tables each (~45 pages), each expanded, cascaded,
  projected, emitted, written and dropped -- the memory shape a lazily
  expanded generator host emitted and freed would have -- holds a flat
  ~0.5 GB footprint from 102 to 1,007 pages, where the whole-document render
  grows ~10 MB a page (Go, GOGC=25: 956 MB at 101 pages, 3,935 MB at 400).
  CPU is 13-21% LOWER chunked (less heap to scan).
- **Laziness can be unobservable.** With a forced page break at each chunk
  boundary and the two cross-chunk sequential values (page counter, running
  string) taken out, every page's decoded content stream of the chunked
  render equals the one-document render's, page for page (section 2.3).
  The two values taken out are exactly what a host's entry-state record
  must carry; the forced break is what a host's entry state (block offset
  on its first page) must carry instead.
- **Byte-identity of the FILE is kept by spilling, not by reordering.**
  Content streams never name object numbers or subset glyph ids (Identity-H,
  `/CIDToGIDMap /Identity`, faces by `/Fn` index), so a page's deflated
  stream can be written the moment its round is known final, to a spill
  sink, and copied after the fonts at the end -- today's object order, today's
  bytes.
- **The final round is not known before it runs**, so streaming emission is
  speculative: emit each round into the spill, keep it when the round
  settles (`rd-bands-same` and `xchanged == 0`), drop it otherwise. A round
  is a pure function of the document, the medium and the previous round's
  state (SPEC 2.2.1), so this is exact, and it costs emission CPU on
  discarded rounds (about 13% of a render each, measured), never an extra layout round.
- **Feature verdicts (section 3):** nothing blocks. Five features are
  compatible, twelve compatible with a condition; the conditions that bind are
  auto table layout over generated rows (a measure pass or `table-layout:
  fixed`), flex/grid/intrinsic-size parents (eager), `display: contents`
  hosts (only in a sequential parent), forward `ctx.*` queries (force eager
  expansion of what they reach), and replayability (memoise answers to the
  spill, or the expander declares itself replayable).
- **Async does not reach stage 2 today and must not.** A JS generator is
  pulled in PAGE-sized prefetch windows between page steps that the host
  drives; a page that underflows its window is re-run after the host
  refills it (deterministic, since the round is pure).
- **Plan (section 6):** BG1 is four slices (M, L, M, S), BG2 four (M, L, L,
  M), BG3 three (M, M, S-M), after ST4 and ST5's gas. Projected peak at
  20,000 / 50,000 pages: today ~120 / ~300 GB; after ST4+ST14 ~20 / ~50 GB;
  after BG1 ~16 / ~40 GB (output side flat, input side not); after BG2 with
  input in shadow content ~1-2 GB, flat; after BG3 (rows from a cursor, not
  the source) the same, independent of input size.

## 1. Where the memory goes today

### 1.1 Method

A scratch copy of the Go host (`spike/bg0`, `bg0/harness/`) runs Expand,
Resolve, Project and Emit with a forced GC after each and a 20 ms poller of
`/memory/classes/heap/objects:bytes` within each; with `GOGC=5` the poller's
peak is within ~5% of the live peak. A reflection walker sizes every arena
(`cap * elem size`, each backing array once) held by the `Document` and the
`Projection` after the projection, the paint inputs emission builds, and
the projection's own `facts`/`model` locals. Input: `financial.py --variant
split --table-rows 60` (D1607's bounded-table floor; the single table is
still quadratic until ST2). Rust's `Cells` is the same records as a
`Vec<i32>`, so the Go attribution carries over (D1613 section 5).

### 1.2 By phase (Go, GOGC=5, live MB)

| pages | after expand | expand peak | after project | project peak | emit peak | PDF |
| ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| 101 | 123 | 212 | 475 | 740 | 640 | 2.5 MB |
| 251 | 283 | 516 | 1,157 | 1,776 | 1,587 | 6.2 MB |
| slope / page | 1.07 | 2.0 | 4.5 | 6.9 | 6.3 | 0.025 |

Two rounds in both. The project peak is the run's peak.

### 1.3 By arena (251 pages, held after the projection)

| arena | MB | MB/page | shaped by | read by emission |
| --- | ---: | ---: | --- | --- |
| `utRows` (computed-text table, `su-fill`) | 564 | 2.25 | nodes | yes (`t`, `r`) |
| `style` (cascaded rows, `sv-add`) | 184 | 0.73 | nodes | no |
| `utLens` (used lengths, `ul-fill`) | 176 | 0.70 | nodes | via `lens` |
| `cw` (cascade walk tables) | 47 | 0.19 | nodes | `cw[8]` |
| `utShare`, `styleIndex` | 63 | 0.25 | nodes | no |
| `pgen`, `disp`, `boxes`, `boxKids` | 34 | 0.13 | boxes | yes |
| DOM (`Nodes`, `Text`, `Attrs`, `SlotOf`) | 21 | 0.08 | input | yes |
| **Document total** | **1,093** | **4.35** | | |
| `runs` (glyph runs) | 26.5 | 0.11 | output | yes |
| `frags` | 14.2 | 0.06 | output | yes |
| `texts` (lines) | 10.8 | 0.04 | output | yes |
| `windows`, `placed`, `state`, `geo` | 12.0 | 0.05 | output (`state`: boxes) | yes |
| **Projection total** | **63.6** | **0.25** | | |

Transients:

- **Inside the projection, ~2.5 MB a page above what it keeps** (1,776 -
  1,157 at 251 pages). The layout model and facts are 113 MB of it (0.45 a
  page, per box); the rest is round scratch and the text cache over every
  paragraph, both per box or per paragraph (D1613's allocation profile:
  `tc-copy`, `fg-copy`, `pf-box-rows`, `bm-push-bounded`).
- **Emission, ~1.7 MB a page above the held set** (1,587 - 1,157 + the
  freed projection locals). The whole-document paint inputs are 94 MB
  (0.37 a page: borders, lattice, radii, colours, images, steps, index); the
  PDF is held as one `int32` cell a byte in `out` and then copied to a
  `[]byte` (5 bytes a PDF byte, 0.12 MB a page); the rest is emission
  scratch. Deflated content streams are held for every page until the end
  (0.025 MB a page) and display lists only for one 64-page window.

### 1.4 What is held to the end, and why

- **The whole projection** (`frags`, `placed`, `windows`, `texts`, `runs`,
  `uni`, `geo`): the post-loop passes (`rd-placements-in`, `rd-line-windows`,
  `rd-fixed`, `rd-absolute`/`rd-abs-pages`, `rd-table-repeat-windows`,
  `mg-pass` for margin boxes, `string-set` and `running()`) run once over the
  winner, then emission re-reads it for links (`ef-links`), bookmarks
  (`ef-bookmarks`) and forms (`fd-build`).
- **Every per-node table**: the paint inputs (`ep-table-paint-inputs`), the
  labels and bookmarks read the computed text of every element.
- **Every page's deflated stream** (`streams`, `pindex`), its sizes, the tag
  marks (5 cells an MCID), pattern and form rows: the file is assembled
  in one `out` arena in object order fonts -> links/bookmarks -> metadata,
  ICC, images, patterns, forms -> content streams -> annotations -> page
  tree -> pages -> structure tree -> outline -> catalog -> xref. Fonts go
  first and need every page's glyphs; every page's `/Resources` names every
  face, alpha and XObject of the document (`pd-resources-reg`); object
  numbers of streams, annotations and pages are computed from the totals
  (`first-stream + n + an`).
- **What BG1 removes**: the projection's output-shaped arenas (0.25 MB a
  page), the emission transient beyond one window (1.7 MB a page), the held
  deflated streams and the `out` cells (0.15 MB a page, onto a spill
  sink); it keeps per-page records (offset, length, sizes, resource bits,
  annotation and tag rows: tens of bytes to a few KB a page). **What it does
  not remove**: the per-node tables (4.35 MB a page today) and the rounds'
  per-box scratch (2.5 MB a page) -- the peak. ST4/ST14 shrink the first to
  ~1 MB a page (D1613 section 5); only BG2 frees it per host.
  (Update, D1624/D1625: the cascade's arena is packed, the text cache's
  snapshot hashed and the raw model packed; the Rust peak is ~2.0-2.1 MB a
  page, ~41 GB at 20,000 pages and ~103 GB at 50,000; stress-profile §9.)

## 2. The prototype

### 2.1 What it is

BG1's core idea is "emit and free a page once its final round places it,
keeping only per-page records". Building that inside `ef-emit-job` and the
round loop is BG1 itself (section 6). The spike instead measures the END
STATE BG1+BG2 aim at, on the real engine: the report is cut into chunk
documents of 25 tables (~45 pages; `bg0/chunk.py`), and one engine renders
each in turn -- expand, resolve, project, emit, write the PDF, drop every
reference, GC -- keeping one record a chunk. That is precisely the memory
shape of a generator host that is expanded when layout reaches it,
laid out, emitted to a spill and freed. It is not a design to ship (page
numbers restart and running strings reset, which is section 2.3's point).

### 2.2 Memory

Go, `GOGC=25` for both (comparable footprints; Go's default holds ~2x the
live set), `/usr/bin/time -l` peak footprint, CPU user+sys:

| pages | whole document: footprint MB | MB/page | CPU s | chunked (25 tables): footprint MB | CPU s |
| ---: | ---: | ---: | ---: | ---: | ---: |
| ~100 | 956 | 9.5 | 6.81 | 489 | 5.94 |
| ~250 | 2,258 | 9.0 | 17.52 | 496 | 13.90 |
| ~400 / 500 | 3,935 (400) | 9.8 | 30.48 | 516 (505) | 26.10 |
| ~1,000 | ~9,900 projected (not run: over this loaded machine's 6 GB budget) | | | 505 (1,007) | 52.85 |

The whole-document footprint grows ~10 MB a page in Go (Rust: 6.0 MB a
page, D1613); the chunked one is flat at about one chunk's worth (~45
pages, ~0.5 GB) from 102 to 1,007 pages (489, 496, 516, 505 MB; the Go
heap's own peak 404-410 MB throughout). Chunked CPU is linear (52.85 s at
1,007 pages, 0.052 s a page) and 13-21% below the whole document at equal
size, from the smaller heap. Per-chunk memory is set by the chunk, i.e. by the host:
a generator host must itself be windowed (BG2's rows streamed by page
window), or the unit is one host's whole content.

### 2.3 Byte-identity of the pages

`bg0/chunk.py --ident` writes the 101-page report twice: as one document
in which every 25th table starts a page (`break-before: page` on a
wrapper `div`), and as three chunks cut there; in both, `counter(page)`/
`counter(pages)` and `string(statement)` are replaced by literals.
`bg0/pagestreams.py` decodes every page's content stream (qpdf) and
compares page i with page i.

Result: **103 of 103 pages identical** (whole document 103 pages, chunks
48 + 45 + 10 = 103). The comparer discriminates: the first attempt, with
`break-before: page` on the `<table>` itself, matched only the first 47
pages, which is how it found the defect below.

**A finding on the way (logged as ST18):** nome applies a table's own
`break-before: page` between its caption and its grid, not before the
caption: `<p>before</p><table style="break-before: page"><caption>CAP
</caption><tr><td>CELL</td></tr></table>` renders "before CAP" on page 1
and "CELL" on page 2. The break properties of a table element apply to
its table wrapper box, which holds the caption (CSS 2.1 17.4: the wrapper
is the box in the flow; css-break-3 3.1 breaks between block-level boxes,
and the caption and the grid are both inside the wrapper), so the caption
belongs on page 2 with its table.

The literals stand for the entry state a lazy host must be handed: the
page number and page total (from the previous round, settled by the same
rule that settles them today), the running strings and counters in force,
and the block offset on the host's first page (here forced to 0 by the
break). With those carried, a host's pages are a function of the host and
its entry state, which is what makes laziness unobservable.

## 3. BG2: where a host can stay a placeholder

### 3.1 Stage by stage

- **Expansion (stage 0).** Today the fixpoint expands everything before
  stage 1 (`kin/expand.kin` `xd-next`/`xd-apply`; SPEC 2.0.3: expansion
  finishes before resolve). A lazy host is expanded to its registration
  only: annotated, its recorded `state` (small, opaque) kept so
  `ctx.state` still answers, its answer NOT parsed in. Forced eager: a host
  whose answer replaces its light `children` (outer DOM, seen by outer
  selectors); a host reached by another expander's `ctx.expand`/`ctx.state`
  whose state is not yet recorded (expand for the state, keep the state,
  free the subtree); a host under an eager ancestor's query.
- **Resolve.** The resolve phase must know every URL before stage 2 (SPEC
  2.0.3, "a resource discovered after that point is a named error"). A lazy
  host's resources are unknown until it expands. Condition: the generator
  declares its resources (`ctx.resource` at open, or none -- the financial
  report has none), or expansion runs once eagerly in a measure-and-forget
  pass whose only output is the URL set.
- **Cascade.** Outer selectors do not reach a shadow tree (only `:host`,
  `::slotted`, `::part` cross, all evaluated ON the host or its light
  children, which are outer nodes). So the outer cascade needs the host
  element only. The shadow content needs its own sheets, the host's
  computed style (inheritance) and `:host` rules -- all known when the
  host is reached. Forced eager: `::part()` rules from outside need the
  part's element, which is inside -- they are evaluated at materialisation
  from the outer sheet set (kept; sheets are input-sized, not row-sized).
- **Box tree.** `kids-of` -> `flat-children` (kin/boxtree.kin, kin/flat.kin)
  walks shadow roots and slot assignment. A lazy host is one box with a
  deferred subtree; its boxes are appended when layout reaches it and
  truncated after its last page is emitted. Arenas only push, so freeing is
  truncation to a mark: it needs hosts finished in LIFO order, which a
  sequential block flow gives.
- **Layout.** Block flow places children in order; a host in block flow with
  a definite inline size is laid out when reached, page window by page
  window (ST1's table window is the model). Intrinsic sizing of the host or
  of an ancestor that sizes from its content (shrink-to-fit, floats,
  inline-block, flex/grid items, auto tables, `width: max-content`) needs the
  content's min/max-content contributions first: a measure pass over the
  content (expand, measure, free) or eager.
- **Projection rounds.** The round state is one page a box plus a band
  digest a box (SPEC 2.2.1). A host's boxes in block flow have monotonic
  page assignments, so a host contributes a run-length vector (page, count)
  -- O(its pages), not O(its boxes) -- that compares and orders
  lexicographically exactly as the expanded vector would (the cycle
  tie-break needs that order). A host whose entry state (page, block offset,
  inline size, counters, strings, footnote area, float bands reaching in)
  equals last round's reuses last round's summary (exit state, run-length
  vector, ids/bookmarks/targets on which page) and is NOT materialised in
  that round. In the round that settles it is materialised again to emit.

### 3.2 Boundary-crossing features

| feature | verdict | mechanism |
| --- | --- | --- |
| CSS counters across the host | compatible with condition | The host's summary carries its exit counter set; its content reads the entry set. Condition: one defined order. Today `gn-generate`/`gn-li-values` walk DOM order through `nf-parent`/`nf-prev` (inferred, not the flat tree); CSS Scoping makes boxes from the flat tree, so counters should follow it. Settle the flat-tree order first (BG2a). |
| `string-set` / `string()` | compatible with condition | Today `mg-pass` resolves strings after the loop over the winner (kin/margin.kin, kin/stringset.kin). Make it page-incremental: the value in force at a page's start is carried; `first`/`last`/`first-except` are page-local once the page closes. The host summary carries its last assignment per name. |
| `running()` / `element()` | compatible with condition | The running element is cut from flow at box-tree build (`lo-running`) and cloned into margin boxes after the loop (`rn-of`). Page-incremental like strings; a running element inside a host is recorded in its summary (its node, small) and must stay materialisable for the margin pass of its pages. |
| footnotes | compatible | Laid out in the frame path (`fl-run`) on the page of their call; a host whose content has calls is materialised in each round that places it, like any content; its summary carries its footnote area use for the entry state of what follows. |
| bookmarks / outline | compatible | Per heading a small record (level, label, page, position) collected when the heading is placed in the emitting round; the outline is written at the end from records (O(headings), tiny). |
| tagged PDF (structure tree, ParentTree) | compatible with condition | Structure is O(elements) (`st-write`, kin/tagged.kin; the walk descends shadow roots, tagged.kin:750) and marks are O(MCIDs). Keep compact per-element/per-MCID records (~20-40 bytes) or spill StructElem objects as their subtrees close (object numbers reserved). A 50,000-page table tagged is ~10^7 cells: spill. `st-write`'s per-page scan of all marks is O(pages x marks) and must be indexed first. |
| IDs, links, `target-counter`/`target-text` | compatible with condition | Links resolve by an index over every box's `id` (`ef-anchor-index`, kin/emitfile.kin:238), shadow content included -- nome's link scope is the flat document, not the DOM's tree scope. A lazy host contributes its ids to its summary (id -> page, position) when it is laid out; a forward reference reads the previous round's value, exactly as `xp-apply-plan` does today. Condition: the summary keeps every id inside (O(ids), not O(nodes)); a generator that names none keeps none. |
| Page X of Y, other forward refs | compatible | `counter(pages)` and forward `target-counter` already read the previous round (`xp-*`, `mg-page-counters`); the settle rule (`xchanged == 0`) guarantees the emitting round's values are final. Speculative emission keeps the round only if it settles. |
| auto table layout, rows inside generators | compatible with condition | Auto layout sizes columns from every row's cells (CSS 2.1 17.5.2.2), so all rows must be measured before the first is placed: a measure pass over the generated rows (BG3 cursors restart, or the spill replays them) or `table-layout: fixed` / declared widths (first row decides). Collapsed borders need only the neighbouring row (ST2's index). Repeated `thead`/`tfoot` are per table. |
| a table whose `tbody` is a generator | compatible with condition | The HTML parser foster-parents an unknown element out of a `<table>`, so `<table><x-rows>` does not nest. Two working shapes: the generator is the whole table (`<x-ledger>` whose shadow is `<table>...<tbody>` + streamed `<tr>`s), or CSS tables on custom elements (`display: table-row-group` on the host inside a `display: table` element). The first is the recommended BG3 shape. |
| `display: contents` hosts | compatible with condition | The host makes no box; its content joins the parent's formatting context. Lazy only when that context consumes children in order (block flow; table row groups under fixed layout); a flex/grid parent needs every item (auto-placement, intrinsic sizing): eager. |
| intrinsic sizing of hosts | compatible with condition | Block-level hosts in block flow with a definite inline size need nothing. A host that is (or is inside) shrink-to-fit, a float, an inline-block, a flex/grid item or an auto-table cell needs its min/max-content first: a measure pass (expand, measure, free), or eager. |
| `ctx.*` queries that look forward | compatible with condition | `ctx.query` answers in document order over the outer document (present: placeholders are elements). `ctx.state(X)`/`ctx.expand(X)` of a later lazy host expands X for its state (recorded, kept) and frees its subtree. A query INTO a lazy host's shadow tree (the kin walk includes shadow roots) forces that host eager. Expanders that only read attributes and recorded state stay lazy. |
| parallel emission (PP1-PP3) | compatible | Pages are already painted and deflated in 64-page windows; streaming emits window by window. Fonts (PP3) stay at the end over the glyph sets each window records. |
| determinism | compatible with condition | SPEC 2.0's expander is "a function of what it reads" but "need not be replayable" (2.0.3 resumes rather than re-runs). Lazy mode may need a host's content more than once (each non-skipped round, the measure pass, the emitting round). Either nome memoises the answer (to the spill, compressed, read back by window: memory bounded, disk ~input-sized) or the registration declares the expander replayable. Lazy output must equal the eager output byte for byte (the gate below). |
| caching / the expansion annotations | compatible | `nome:registry` tokens and `nome:expanded` state are per tag and per host, unchanged. An eager dump writes the expanded HTML as today; a lazy render of a document expanded earlier finds annotated hosts with shadow roots present and renders them eagerly (they are already input). |
| limits (`nodes`, `expansions`, `bytes`, `stage-ms`) | compatible with condition | `nodes` today counts the whole DOM (1,000,000 is ~1,100 pages of this table). Lazily, it bounds LIVE nodes (outer DOM + materialised hosts); the total work is bounded by ST5's gas, charged per generated row/chunk, and a new `generated-bytes` limit for what generators answer. |

Nothing blocks. The conditions are of two kinds: eager fallbacks that are
correct but cost memory (intrinsic sizing, contents in flex/grid, queries
into shadow trees, children replacement) and engine work that moves a
post-loop pass to page-incremental (strings, running, abs/fixed, table
repeat windows) or makes a whole-document record compact (structure tree,
ids).

## 4. BG3: the SDK

### 4.1 The shape, common to every host

A **generator** is an expander whose answer is a FRAME plus a stream of
CHUNKS, all markup, parsed as one fragment in the host's shadow root:

    open(ctx)  -> { head: markup, tail: markup, state?: text } | error
    next(n)    -> chunk markup (one or more complete rows) | end | error
    close()    -> void   (always called, even after an error)

- `head` is everything up to the insertion point (`<style>...</style><table>
  <thead>...</thead><tbody>`), `tail` closes it (`</tbody><tfoot>...
  </tfoot></table>`). Chunks are parsed in the insertion mode the head left
  (in table body), so a chunk of `<tr>`s needs no wrapper. A chunk must be
  balanced (each element it opens it closes): it is checked, and an
  unbalanced chunk is the named error `generator-chunk`.
- **Rows go in the shadow tree**, so outer selectors cannot see them and
  the outer cascade never holds them; the generator ships its own sheet in
  `head` (or the host's `::part()` hooks). That is the authoring cost: the
  report's zebra and number styles move into the generator's sheet.
- **Pull, with a size hint**: nome calls `next(n)` with the number of rows
  it wants (a page's worth and a margin, from the rows-per-block-size it
  measured so far). That is the backpressure: nothing is produced faster
  than layout consumes it, and one window is live.
- **Determinism and restart**: by default nome memoises every chunk to its
  spill (compressed) on first pull and replays from there in later rounds
  and passes: one `open` a render, any cursor. A registration may say
  `replayable: true` instead (nome calls `open` again for a new pass and
  expects the same chunks); no spill then. Either way the chunks of one
  render must not depend on when they were pulled.
- **Errors return, never panic**: `open`/`next` failing is the named error
  `generator-failed` naming the tag, the host's position and the chunk index;
  the render stops, `close` and every provider acquisition are released in
  reverse order, as SPEC 2.0.2's rule.
- **Limits**: chunks count against `generated-bytes` and ST5's gas (charged
  per chunk); live nodes against `nodes`; a chunk bigger than the window
  is refused by name.
- **Eager dump**: `Engine.expand(..., eager)` drains every generator into
  ordinary expanded HTML (a declarative shadow root with every row) -- the
  "expanded HTML is still just HTML" artefact, and the oracle a lazy render
  must equal.

### 4.2 Per host

Go (`host/go/nome`), errors as values:

    type Generator interface {
        Open(ctx *Context) (Frame, error)
        Next(want int) (chunk string, ok bool, err error) // ok=false: end
        Close() error
    }
    type Frame struct{ Head, Tail, State string }
    func (c *Config) Generator(tag string, open func(*Context) (Generator, error), opts GenOptions) *Config
    type GenOptions struct{ Token string; Replayable bool }

Rust (`host/rust`), `Result`, iterator-shaped:

    pub trait Rows { fn next(&mut self, want: usize) -> Result<Option<String>, GenError>; }
    pub struct Frame { pub head: String, pub tail: String, pub state: Option<String> }
    cfg.generator("x-ledger", |ctx: &mut Context| -> Result<(Frame, Box<dyn Rows>), GenError> {..}, GenOptions::default());
    // Drop of the Box<dyn Rows> is close.

Java / C# (iterator + AutoCloseable / IDisposable; exceptions caught at the
boundary and returned as `NomeException` / `NomeError` kinds):

    public interface Generator extends AutoCloseable { Frame open(Context ctx) throws Exception; String next(int want) throws Exception; } // null = end
    engineConfig.generator("x-ledger", GenOptions.of().token("v1"), ctx -> new LedgerRows(cursor));

    public interface IGenerator : IDisposable { Frame Open(Context ctx); string? Next(int want); }
    config.Generator("x-ledger", ctx => new LedgerRows(cmd.ExecuteReader()), new GenOptions { Replayable = false });

C (`host/c/nome.h`), status codes, the existing `nome_ctx_fail` for the message:

    typedef int  (*nome_gen_open_fn)(nome_context *, nome_answer *frame /* shadow=head, children=tail */, void **cursor, void *user);
    typedef int  (*nome_gen_next_fn)(void *cursor, int32_t want, nome_buf *out, void *user); /* 1 chunk, 0 end, -1 error */
    typedef void (*nome_gen_close_fn)(void *cursor, void *user);
    int nome_config_generator(nome_config *, const char *tag, size_t tag_len, nome_gen_open_fn, nome_gen_next_fn,
                              nome_gen_close_fn, void *user, const char *token, size_t token_len, int replayable);

C++ (`sdk/cpp/nome.hpp`) wraps it: `cfg.generator("x-ledger", [&](Context &c) { return Rows{...}; })` with
`std::optional<std::string> next(int want)`.

JS / Wasm (`sdk/js`), async iterators:

    config.generator('x-ledger', async (ctx) => ({
      head: HEAD, tail: TAIL,
      rows: (async function* () { for await (const r of db.query(sql)) yield rowHtml(r); })(),
    }), { token: 'v1' });

Stage 2 is synchronous and must stay so (SPEC 2.0.3, "where asynchrony
stops"): the JS host owns a PAGE loop the way it owns the expansion loop.
Before kin lays out a page, the host makes sure every generator the page can
reach has a prefetch window buffered (`want` rows), awaiting the iterator;
kin lays the page out from buffers; if a buffer runs dry mid-page, kin
answers "underflow, host H" instead of a page, the host awaits more and the
page is laid out again (a page is a pure function of its entry state, so the
retry is exact). Rounds already step page by page (`rd-pages-open`/`step`/
`close`); the frame path (`fl-run`) needs the same open/step/close shape
(PP6's frame-path note names the same work).

Dart: expanders are not bound yet (docs/guide/dart.md); generators come
with them, on the C API. CLI: no closures, so a generator is a process or a
file: `--generator x-ledger=exec:./rows --frame head.html,tail.html` reads
chunks as NUL-separated markup from the process's stdout (or `csv:rows.csv
--template row.html`), errors are the process's non-zero exit and stderr.
Pod: the client already owns the expansion loop (`driver-next`/`driver-
apply`); add `generator-open`/`generator-next`/`generator-close` messages.

### 4.3 Example: the financial report from a row cursor (Go)

    cfg.Generator("x-ledger", func(ctx *nome.Context) (nome.Generator, error) {
        rows, err := db.Query(`SELECT code, name, entity, q1, q2, q3, q4, fy, py, budget
                                FROM ledger WHERE year = $1 ORDER BY grp, code`, ctx.Attr("year"))
        if err != nil {
            return nil, err
        }
        return &ledger{rows: rows}, nil
    }, nome.GenOptions{Token: "ledger@3"})

    func (l *ledger) Open(ctx *nome.Context) (nome.Frame, error) {
        return nome.Frame{Head: `<style>` + ledgerCSS + `</style><table><thead>` + header + `</thead><tbody>`,
                          Tail: `</tbody></table>`}, nil
    }
    func (l *ledger) Next(want int) (string, bool, error) {
        var b strings.Builder
        for i := 0; i < want && l.rows.Next(); i++ {
            var r Row
            if err := l.rows.Scan(&r.Code, ...); err != nil {
                return "", false, err
            }
            writeRow(&b, r) // <tr><td class=l>..</td>...<td class=n>(1,234)</td></tr>, html-escaped
        }
        return b.String(), b.Len() > 0, l.rows.Err()
    }
    func (l *ledger) Close() error { return l.rows.Close() }

    // document: <x-ledger year="2026"></x-ledger> under the cover and headings.

The query runs once; the chunks are memoised to the spill and replayed by
round. Subtotal rows are rows the generator writes (or a second generator
per group).

## 5. SPEC deltas

1. **2.0, property 1 ("the output is ordinary HTML")** stays true as a
   statement about what expansion MEANS: a new paragraph says lazy
   expansion is an execution strategy whose PDF equals the eager one byte for
   byte, and `expand(eager)` writes the HTML. The gate (`bb bg-eager`)
   renders every input with expanders both ways and compares the files.
2. **2.0, property 4 / 2.0.3 "need not be replayable"**: add "except that a
   lazily expanded element's answer may be needed more than once; nome
   memoises it unless the registration declares the expander replayable".
3. **2.0.2**: a fifth answer part is not needed; add the generator
   registration (frame + chunks), its pull/`want` contract, chunk balance,
   `generated-bytes`, and that rows land in the shadow root only.
4. **2.0.3, "where asynchrony stops"**: stages 2-3 stay synchronous in kin;
   add the host-owned page loop with prefetch windows and the underflow
   retry, as the third host-owned loop beside expansion and resolve.
5. **2.0.2 order / 2.1 resolve**: a lazy host's resources are declared at
   open or found by an eager measure pass; "a resource discovered after the
   resolve phase is a named error" stays.
6. **2.2.1, the round state**: a host contributes a run-length (page, count)
   vector and its band digest; equal to the expanded vector under the
   lexicographic order, so the settle and cycle rules are unchanged. A round
   may reuse a host's summary when its entry state is unchanged.
7. **2.2, the post-loop passes** (`mg-pass` strings/running, fixed/absolute,
   table repeat windows, line windows) are specified per page with the
   state carried from page to page, so a page can be final when its round
   is.
8. **2.3, emission**: pages are emitted speculatively per window into a spill
   (host port: file, memory, or the embedder's sink); a settled round's spill
   is kept, others dropped; the file is assembled in today's object order.
   Per-page records only are kept.
9. **Counters follow the flat tree** (2.1 generated content), stated, if
   the inferred DOM-order walk is confirmed.
10. **5.5 limits**: `nodes` bounds live nodes in lazy mode; add
    `generated-bytes`; ST5's gas charges generators per chunk.
11. **8 public API**: `Config.generator`, `GenOptions`, the spill port
    (`Config.spill(dir | sink)`), `Engine.expand(..., eager)`, and a
    `Render` to a `Writer`/stream so the PDF itself need not be held.

## 6. Plan

Sizes as the ROADMAP uses them (S < 1 week of an agent, M 1-2, L 3+).
Memory projections use the Rust footprint (6.0 MB a page today, D1613) and
this note's split: per-node 4.35/4.6 of the live set, projection 0.25,
round transient 2.5, emission transient 1.7 (Go, live).

| slice | what | size | after | peak at 20k / 50k pages |
| --- | --- | --- | --- | --- |
| (today) | | | | ~120 / ~300 GB |
| ST4 + ST14 | per-node tables one row per style class, edges windowed, no whole-model copies | M-L + M | ST1 | ~20 / ~50 GB |
| BG1a | emission to a sink: the PDF written to a host `Writer`/spill, not `out` cells + copy; deflated streams spilled at each window flush; the file assembled in today's order | M | ST4 | -0.15 MB/page |
| BG1b | page-incremental post-loop passes: `mg-pass` (margin boxes, `string-set`, `running()`), `rd-fixed`/`rd-absolute` (a lag window for boxes painting back), `rd-table-repeat-windows` (ST3's index), line windows; per-page carried state | L | BG1a, ST3 | (enables c) |
| BG1c | speculative emission per round: paint inputs built per page window (`ep-table-paint-inputs` over the window's boxes), pages emitted to the spill and their fragments truncated; the spill kept when the round settles; links, bookmarks, tags, resources from per-page records; `st-write`'s ParentTree indexed | M | BG1b | -0.25 output, emission transient bounded: ~16 / ~40 GB |
| BG1d | `bb bg-stream`: streaming render byte-identical to today's on the inventory and the stress inputs (four hosts) | S | BG1c | |
| BG2a | flat-tree order for counters and the structure tree confirmed or fixed; the lazy-eligibility rule (block-level host in a sequential parent, no intrinsic sizing, no query into it, no children replacement) and the eager fallback; `expand(eager)`; the lazy==eager gate scaffold | M | BG1 | |
| BG2b | placeholder hosts: expansion records state only; cascade/box tree/layout materialise the host's shadow tree when reached (host style as inheritance parent, own sheets, `::part` from the outer sheets), page window by window; arenas truncated to the host's mark after its last page is emitted; answers memoised to the spill | L | BG2a | input in shadow content: ~1-2 GB flat |
| BG2c | host summaries across rounds: entry state -> exit state, run-length page vector, ids, bookmarks, strings, counters; a host with an unchanged entry state is not materialised in that round | L | BG2b | CPU: non-final rounds skip hosts |
| BG2d | measure pass for intrinsic contributions (auto tables over generated rows, shrink-to-fit hosts): expand, measure, free | M | BG2b | |
| BG3a | `Config.generator` on Go, Rust, Java, C# (frame + chunks, `want`, memoised or replayable, errors as values, `generated-bytes`, gas per chunk) | M | BG2b, ST5 | rows never in the input: flat in input too |
| BG3b | C/C++, pod messages, CLI `exec:`/`csv:` generators; JS/Wasm async iterators with the host-owned page loop, prefetch and underflow retry (needs `fl-run` open/step/close) | M | BG3a | |
| BG3c | the financial report from a row cursor as `examples/` + docs/guide; `bench/stress` generator variant measured at 20k and 50k | S-M | BG3b, ST7 | the 50k-page run |

Dependencies outside BG: ST2 (collapsed borders indexed) before the single
table can be measured at scale; ST3 before BG1b's table repeat windows;
ST5's gas before BG3a (generators are where runaway work enters); ST8's text
cache reuse across rounds is the per-paragraph analogue of BG2c's host
summaries and should share the key design.

Risks:

- **Byte-identity of speculative emission** rests on "a round is a pure
  function" (SPEC 2.2.1). Anything a round reads that is not in its inputs
  (an arena not truncated between rounds) shows up as a diff in BG1d's gate,
  which is the point of the gate.
- **The cycle tie-break** compares full state vectors; the run-length form
  must order identically. Proven by construction for monotonic block flow;
  a host with out-of-flow content (floats deferred, absolute boxes)
  contributes its boxes individually.
- **Authoring cost**: rows in shadow content do not see the document's
  sheet. A report written as one HTML table with an outer stylesheet needs
  its rows moved into a generator (or BG2 gives it nothing: light children
  are outer nodes). The doc must say so plainly.
- **Disk**: the spill holds the deflated PDF (~25 KB a page) and memoised
  answers (~input size, compressed). Wasm without a filesystem spills to
  memory or to an embedder sink (OPFS).
- **JS underflow retries** cost a page re-layout each; the `want` heuristic
  (a page and a half of rows) makes them rare.
- **Measure passes** (auto tables, intrinsic sizing) double generator work
  and are the first thing to watch in BG2d's numbers.

Open owner questions:

1. Is moving a bulk table's styling into the generator's shadow sheet
   acceptable as the authoring model (the price of laziness), or should
   nome also offer a "light rows, still lazy" mode that styles generated
   rows with a restricted outer selector set (no `:has`, no
   `:nth-last-child`, no IDs) -- more engine, less author burden?
2. Spill location and default: a temp directory by default on native
   hosts (disk ~ PDF + answers), memory for Wasm unless the embedder gives a
   sink -- or never touch disk unless configured?
3. Memoise generator chunks by default (one query a render, disk), or
   require `replayable` (no disk, the query runs once a pass)?
4. Should lazy be automatic when every condition holds, or opt-in per
   registration (`lazy: true`)? Automatic is invisible but harder to
   predict for memory.
5. CLI generators: is `exec:` (a child process) acceptable for the CLI, or
   only file-backed (`csv:` + a row template)?

## 7. Reproduce

The prototype is on `spike/bg0` (local to the D1622 worktree) under
`bg0/`: `harness/` (a Go `main` + reflection sizer + `-chunks` mode, built
against a copy of `host/go` with a two-function shim), `chunk.py`,
`pagestreams.py`, `runs.sh`.

    python3 bench/stress/financial.py --pages 250 --variant split --table-rows 60 -o split250.html
    python3 bg0/chunk.py split250.html 25 ch250
    sh bg0/build.sh W     # W/nome-go-base
    GOGC=5 SIZER=1 ./nome-go-base split250.html out.pdf     # phases + arenas
    GOGC=25 /usr/bin/time -l ./nome-go-base split250.html out.pdf
    GOGC=25 /usr/bin/time -l ./nome-go-base -chunks ch250 out-ch250
    python3 bg0/chunk.py split100.html 25 id100 --ident id100whole.html
    ./nome-go-base id100whole.html whole.pdf; ./nome-go-base -chunks id100 out-id100
    python3 bg0/pagestreams.py whole.pdf -- out-id100/c*.pdf

## 8. BG1c and BG1d measured (D1638, D1645)

**What landed (D1638).** The margin boxes are laid out one synthetic
document a 64-page window (`mg-pass-run`, `mg-pass-window`), its arenas
the call's own, instead of one synthetic document for the whole output;
the windows' ToUnicode tables are put together from the last window back
(the text pass walks the boxes from the last number down, so that is the
whole pass's first-appearance order), the margin pictures' keys carry over,
and an oracle build lays the whole document out as well and panics on any
difference. The structure tree's ParentTree buckets the marks by key once
(`st-parent-nums`, O(keys + marks); it scanned every mark for every page
and form). Byte-identical (remote four-host inventory; Rust and Go
`cmp` on the stress inputs below).

**What did not, and why: speculative emission per round.** Go live heap
(GOGC=5, a 20 ms poller, forced GC between phases), split report 250 pages:

| phase | live MB | MB/page |
| --- | ---: | ---: |
| projection peak | 625-640 | 2.5 |
| held after the projection (document + projection) | 225.6 | 0.90 |
| emission peak | 605-609 | 2.4 |
| of it, the whole document's paint inputs (`ep-table-paint-inputs`) | 266 | 1.06 |

The emission's transient is now nearly the projection's peak (the spike
measured 1.7 MB a page of it before ST4/ST14), and its largest holder is
the paint inputs, built for every box before the first page is painted
(the tables' paint rows 175 MB, with a whole-model copy in `tp-page-begin`
of 75 MB; the box rows 89 MB). Speculative emission would paint inside the
rounds, adding that transient to the rounds' own peak, and the arenas only
push, so the first pages' fragments -- at the start of `frags` -- cannot be
given back while later pages are laid out (BG2's per-host marks are what
make truncation possible). So: **BG1c's remaining parts lower the run's
peak by 0% today.** Paint inputs built a window at a time would bring the
emission peak to about 410 MB at 250 pages, under the projection's; the
run's peak stays the projection's until the per-node tables and the rounds'
per-box scratch shrink (BG2, ST).

**Peak footprint, Rust CLI** (one thread, `/usr/bin/time -l`, interleaved,
loaded machine): split 250 455-539 MB (main) / 507-530 (D1638), 500
925-1,079 / 923-959, 1,000 1,808-1,815 / 1,876-1,935 -- about 1.9 MB a
page at every length, linear, not flat: the remaining growth is the
input-shaped tables (BG2). Instructions retired equal (81.0, 162.1, 324.6
G either way). The margin windows save CPU where margin boxes are many:
`bgpages.py --kind running` at 877 pages 26.6 -> 25.8 G instructions (-3%;
Go projection 2.35-2.67 -> 2.28 s); book 24 and 40 small documents (no
margin boxes) unchanged.

**Time to first byte.** Go, split 250: the first byte reaches the writer at
8.3 of 9.1 s CPU, 1.07-1.13 s after the projection ends (the paint inputs,
0.58 s, then the first window painted and deflated); Rust CLI, the output
file's first byte at 5.2-5.5 of 5.8-6.0 s wall (90%). Unchanged by D1638:
what precedes the first byte is the whole projection and the whole
document's paint inputs.

**The gate (D1645).** `bb bg-stream` (kin/scripts/bg-stream): an oracle Go
build (`rn-bg-oracle` 1: every BG1b page form and the margin windows checked
against their whole-document forms) renders the stress inputs (five
`bgpages.py` shapes at 24 and 150 pages, the split report at 100 pages,
two documents with margin boxes on some windows only, the driver's report
documents) to a writer and to bytes, which must be equal, a document past
64 pages reaching the writer in more than one piece; the Go driver built
the same way must print each input's file as the Go, Rust, Java and C#
drivers do; and the split report at 64, 128 and 256 pages must keep its
footprint a page within 1.25x and its CPU within 2.6x of linear (Rust
driver), with MB a page and the CPU to the first byte printed.

## 9. BG2b, first part: the node mark, the oracle on four hosts, the box finding (D1660)

**Why BG2b is not one slice.** Reading the projection against section 6's
plan: every pass of `pj-run` before the rounds (`tp-text-pass-*`,
`in-fill-c`, the shrink/flex/grid width passes, `tl-prepare`,
`rd-segment-plan`, `pj-page-geometry`, `xp-*`) and every pass of a round
(`rd-printed-break`, `rd-placements-in`, `rd-line-windows`,
`rd-para-bands`) walks every box of the document, and emission runs after the
loop over all of them. A host's tree can only be given back once those passes
take it a window at a time AND its pages are emitted inside the settling
round (BG1c's speculative emission) or replayed at emission from the memo.
Everything short of that keeps the memory it has now, so "placeholder +
materialise without truncation" is a byte-identical restructuring with no
memory to show; its value is being the right shape for the windows.

**Push-only arenas need marks, and marks need numbering that carries no
order.** Two experiments (scratch builds of the Go host; the 13 `bb bglazy`
fixtures plus a `<details>`-before-hosts and a nested-hosts document, each
rendered plain and PDF/UA, 30 renders):

| moved to the end of its arena | renders whose PDF changed |
| --- | --- |
| every expanded host's shadow-tree NODES (after the fixpoint, before slots and cascade) | 0 of 30 |
| every expanded host's descendant BOXES (after `bt-build`) | 16 of 30 |

Node numbers carry no document order anything reads (the cascade walks the
tree, the box tree the flat tree). Box numbers do: an element box is numbered
before its children and anonymous boxes after their contents, and (decoded
with qpdf) the moved boxes changed the content stream's paint order, the
ToUnicode CMap's pair order (the text pass walks from the last box number
down) and, for `ledger-in-a-lone-table-cell`, the layout (2 pages became 4).
~300 loops walk box numbers in 43 modules (round 48, blocklayout 31,
paintfill 19, footflow 19, textpass 14, layoutfill 13, flowpage 13, ...).

**What landed (D1660).** The node mark: `Engine.Render`/`RenderTo` (Go,
Rust, Java, C#) call `lz-mark` after the fixpoint, which moves every
candidate host's shadow tree to the end of the node arena (`lz-candidate`:
shadow answer, children not replaced, not reached into, no resource -- the
cascade-free reasons), and keeps the marks on the `Document`. `Engine.Expand`
stays the eager form. Laws in kin/lazytest.kin; `bb bglazy` now compares
`Render` (lazy) with the staged path (eager) in the Go arm and, through the
four drivers (`NOME_EXPANDERS`, `NOME_RENDER_LAZY`), on Go, Rust, Java and C#,
over the fixtures (15 now) and three generated ledgers
(`financial.py --shadow expander`: split 30 pages, one 240-row table,
sections with `string-set` headings inside the host). The mark is taken
before generated content, whose nodes come after it; the truncatable suffix
is the host's tree only when materialising appends it after them.

**Memory today, the baseline BG2b must flatten** (one host holding every
table, split 60-row tables; Rust driver on the `dsd` input, Go harness with
the `x-ledger` expander and GOGC=25; `/usr/bin/time -l` peak footprint, CPU
user+sys, loaded machine):

| pages | Rust MB (MB/page) | Rust CPU s | Go MB (MB/page) | Go CPU s |
| ---: | ---: | ---: | ---: | ---: |
| 250 | 501 (2.0) | 3.56 | 831 (3.3) | 10.8 |
| 500 | 1,056 (2.1) | 7.08 | 1,732 (3.5) | 21.6 |
| 1,000 | 2,191 (2.2) | 14.2 | 3,271 (3.3) | 44.3 |

Linear, as section 1 says it must be until the windows exist; the lazy
render's numbers are the same within noise (Go 872 / 1,721 / 3,324 MB against 882 / 1,647 / 3,268 eager, instructions +0.2-0.4%, identical PDFs; Rust with the expander 392 / 1,016 / 1,687 against 430 / 829 / 1,673 MB, instructions equal). The expander form costs Rust 75 G instructions at 250 pages against the declarative form's 44 G -- applying one 2.6 MB answer, linear, to profile under BG3.

**What is left, in order** (ROADMAP BG2b):

1. Box numbers without document order (M-L): a document-order rank the box
   tree writes, read by every walk that means tree order (paint, the text
   pass's walk, table anonymous boxes, ...), the box-renumbering experiment
   kept as a `bb bglazy` mode that must not move a byte. The alternative --
   numbering a host's boxes in place by reserving their range -- needs every
   per-box arena (facts, model, lines, heights, state, ...) windowed with a
   base offset, which is larger.
2. Placeholder boxes and materialisation (L): `bt-build` leaves an eligible
   host childless and answers it; the host's loop (as expansion's) appends its
   tree above the node mark from the memoised answer, extends the cascade's
   element list (`cel`'s position table is sized at `cw-begin` today), matches
   the new range against every sheet, fills the used tables, display and
   generated content for it, and builds its boxes above the box mark.
3. Windows and truncation (L+): `pj-run`'s passes and the round take a host's
   boxes a window at a time; after a window's pages are emitted (needs
   BG1c's emission inside the settling round) every arena is cut to the
   marks; a later round and emission re-materialise from the memo (BG2c
   skips unchanged hosts). This is where memory goes flat.
4. `ctx.document()` (S): reads during expansion see the eager tree, which
   expansion keeps; nothing to record until (3) drops trees.

## 10. BG2b-2: box numbers without document order (D1667)

**The rank.** Each box row grows two cells (`box-stride` 7 -> 9): `bf-rank`,
the box's place in document order, and `bf-order`, positional, the box at
rank R in row R. Both are deltas from the row's number, so a freshly
allocated box, a zero-filled hand-built arena and any arena nobody renumbered
read rank = number; the order is the one `bt-build` has always allocated in
(an element's box before its children's, an anonymous box after what it
wraps), so on every real render the rank IS the number and nothing moves.
`bx-rank`/`bx-ranked` read them (a box past the arena -- a caller's own
table -- is ranked by its number). `bt-permute` renumbers the arena by any
permutation, mapping `bf-split` and the child arena and keeping the ranks;
`bt-descendants-last` is the renumbering BG2b-3's box mark needs (every
flagged box's descendants last, everything else in place). A box allocated
after a renumbering takes rank = its number, past every other, as it would
have without one.

**The audit** (`data/d1667/box-loops.tsv`, a line per site): about 390 places
in 48 modules loop over box numbers or compare them. 91 depended on the order
and now read the rank; ~300 do not (a per-box fill of a box-indexed table, a
count, an any/all test, a unique match, a walk down the child lists, a loop
over fragments or placements in their own order). The order-dependent ones,
by what they decide:

| what | where | now |
| --- | --- | --- |
| the text pass's walk (glyph first use, so subsets; ToUnicode pairs; arena order; inline-block metrics) | `tp-text-pass` cursor, `tp-box-postorder`, `tp-needs-postorder`, `tp-lift-plan`, `tp-refit-in`, `tp-pack-text`, `tp-fln-twin-of` | the cursor is a rank |
| paint order and its root | `pa-order-ranked` (root was box 0), `lo-order-ranks` (ranks start as `bx-rank`) | rank |
| picture, image and layer ids (embed order) | `pf-bg-pictures`, `pf-images`, `pf-lattices-base`, `gn-picture-list` | ids in rank order; rows a box a row |
| a table's source order (border conflicts' first-of-equals, the anonymous parts' writing mode, part painting, a page's parts) | `te-grid-index`, `te-objects`, `te-insert`, `tp-group-at`, `tp-sorted-push`, `tp-page-model`, `tl-widths` | rank |
| float bands (paragraph order; floats before a paragraph) | `rd-band-index`, `rd-para-bands-of` (each page's floats sorted by rank), `rd-precedes`, `rd-frame-bands`, `rd-bands-merge`, `rd-bands-step`, `pj-rows-for`, `pj-bands-put`, `pj-run-at`, `pj-bands-replace`, `pj-sort-cells` | the band table's paragraph order is rank order |
| ancestors-first passes | `rd-inline-state`, `rd-settle-shrunk`, `rd-flex-widths`, `rd-grid-widths`, `rd-stretch-pcts`, `rd-stretch-tables`, `np-resolve`, `fg-item-flags`, `fp-states`, `fd-members`, `lo-wrap-multicol` | rank order |
| "first box of an element", "previous sibling", "before/after" | `rd-anchor-places`, `rd-static-in`/`-edge`/`rd-sl-kid`, `rd-oof-source`, `xp-begin-indexed`, `xp-page-index`, `mg-assign-index`, `mg-assigned-scan`, `mg-pseudo-box`, `fp-layout`, `tl-inline-cb`, `ht-element` (b+1) | least / next rank |
| document-order output | `ef-bookmarks`, `ef-anchor-index`, `fl-init`/`fl-bind` (footnote numbers), `fp-anchors`, `fd-build` (widgets, radio groups), `bl-pf-plan` (page floats), `lo-positioned-rows-in` / `tl-sort-abs` (absolute boxes) | rank |
| structure tree | `st-build` (root was box 0; a Lbl's and an alt wrapper's ids were 2N + box) | 2N + rank |

**The guard** is the experiment made permanent. `bb bglazy`'s Go arm now
also renders every fixture and generated ledger, plain and PDF/UA, with every
expanded host's descendant boxes moved to the end of the box arena (D1660's
16-of-30 experiment), and every tenth tracked test input with three random
subtrees' boxes moved last and with every box renumbered at random; each must
be the unmoved render's bytes (a gate-only file in the Go `nome` package sets
`boxOrderProbe`, which `Document.BoxTree` calls on the finished tree; no
release build has it). Before the fixes the hosts mode changed 16 of 30
renders and a full random renumbering 116 of 152 sampled inputs; after them,
0 of 30, and a full random renumbering of EVERY tracked test input (1,526,
plain with three seeds -- the last on the final rebased tree -- and PDF/UA with one) changes no byte.

**What it costs.** Two cells a box, and an indirection per box on the walks
that now go by rank. Rust driver, main 637f375bb against this, interleaved,
five rounds, every PDF `cmp`-equal: book 24 (`benchbook.py`) 2.83 G
instructions either way (2.83-2.86 / 2.83-2.84), CPU 0.17-0.24 / 0.18-0.20 s;
the financial report split 120 pages 20.80-20.85 / 20.82-20.89 G (+0.1-0.2%),
CPU 1.48-1.56 / 1.49-1.61 s; 20 small documents 0.85-0.86 / 0.85-0.87 G.

**What BG2b-3 can now do.** Number a placeholder host's materialised boxes
after every other box -- above a box mark -- and give them the ranks they
would have had: the rank space is dense, so materialising inserts ranks
(renumbering the ranks after the host's, one pass) rather than box numbers,
which nothing reads for order any more.

## 11. BG2b-3: placeholder boxes and the cascade's element list (D1678, D1679)

**The box mark (D1678).** The lazy render's box tree holds every eligible host
that makes a block box of its own (`lz-holds`): the box walk (`kids-of`) makes
the host's box in its place and calls nothing for its children, noting the host,
its box and how many boxes the walk had made by then -- its INSERTION point.
After the walk, the host loop (`bt-build-held`) calls `gather` on each noted
host in walk order, so its boxes and child runs are appended after every other
box and run: above the box mark. `bt-rank-held` then gives every box the rank
the whole walk would have: an outer box moves up by the boxes of every host
whose insertion point it is at or past, and a host's box n ranks at its
insertion point plus the boxes inserted before it plus n. This is exact because
the whole walk makes a host's children in one uninterrupted `gather` right after
its box (and any `::footnote-call` box), so a held host's boxes are one run of
the walk's allocation order. Not held, though eligible: `display: contents`
or `none` hosts (no box of their own), a host inside another held host (built
with it: one mark a tree), a host inside a list item (an outside marker hangs
in the first line of its item's first block, `marker-target`, which reads the
first child's children while the walk is still in the item -- the one place
the walk reads a sibling's subtree; held, the marker moves, measured: the
mutant that holds such a host changes `placeholder-list-items`' PDF).

**The cascade's element list (D1679).** `cw-begin-at` with the node mark lists a
candidate host's own element in place and its flat descendants (shadow tree,
then light children, nested hosts with them) after every outer element, so the
style rows (`cw-styles` writes in position order) are one block a host after
every outer element's. A slotted light child stays after its slot, which
`cw-modes`' top-down fold needs (the mutant that leaves light children out of
the block changes three fixtures' PDFs).

**What the arenas hold per host** (`bb bglazy`, Go arm; nodes = the host's
shadow tree as `lz-mark` numbered it, elements = its block of the element
list, style rows = its block of the style arena, boxes = its box-mark block;
"in its tree" = reachable from the host box, the rest are boxes its walk made
and dropped, white space a table fix-up left out):

| case | nodes | elements | style rows | boxes (in its tree) | child cells |
| --- | ---: | ---: | ---: | ---: | ---: |
| generated-ledger-split (30 pages) | 28,434 of 28,463 | 14,338 of 14,352 | 200,274 of 200,369 | 28,448 of 28,464 (27,447) | 27,447 of 27,462 |
| generated-ledger-single (240 rows) | 6,752 of 6,781 | 3,393 of 3,407 | 46,520 of 46,615 | 6,750 of 6,766 (6,509) | 6,509 of 6,524 |
| generated-ledger-sections (12 pages) | 13,795 of 13,820 | 7,113 of 7,125 | 111,722 of 111,795 | 13,840 of 13,852 (13,398) | 13,398 of 13,409 |

The box and child arenas are suffixes (the last host's block ends them, checked);
the element list's and style arena's host blocks follow every outer one, the
style rows of generated content (made later, for every element at once) after
them; the node block is `lz-mark`'s, followed by the generated nodes.

**What BG2b-4 still needs before a cut frees anything.** (1) Generated content
per host: `gn-generate` makes every element's `::before`/`::after`/`::marker`
nodes, wrappers and their style rows in one pass after the cascade, and its
counters, quote depth and list values run in flat-tree order ACROSS hosts --
outer content after a host reads the host's counters (`hosts-after-details`:
`O1`, `S2`, `O3`) -- so a host's generated nodes cannot be made after the outer
ones without the host's exit counter state (BG2c's summary). (2) The node-indexed
tables (computed text rows, display, `pgen`, writing modes) are blocks where
the host's tree is, which `lz-mark` puts after every outer node but before the
generated nodes. (3) The fix-ups after the box walk (`lo-wrap-multicol`'s
anonymous blocks and `order` runs) run once after the host loop. (4) The memo:
the host's tree stays in the node arena (it IS the memo); a cut needs it moved
out (a spill or a re-parse of the answer). With those, materialising a window is
`gather` over a slice of the host's children -- the host loop's call, per window.

## 12. BG2c, first part: host summaries for what generation runs across a host (D1683)

**The blocker D1678 found.** `gn-generate` made every element's generated
content in one pass after the cascade, its counters, quote depth and list
values running in flat-tree order across hosts, so the outer content after a
host read the host's rows and a host's generated nodes could not be made after
the outer ones. A host's generated records can follow the outer ones only if
what the outer content needs of the host is a SUMMARY of it: its exit state as
a function of its entry state and its own content.

**What crosses a host, and where.** For the counters (every name: `list-item`,
`footnote`, the author's), css-lists-3 4.4's three inheritances -- the
parent's set, the preceding sibling's for a name the parent lacks, the values
from the element before in tree order -- cross a host's rows (its `::before`,
its flat descendants, its `::after`: one run right after its own row) at two
edges only. In: every row inside takes its sets from inside or from the host's
row, and the first row's values from the host's row -- the run is a function of
the host row's set, the ENTRY STATE. Out: no row after the run has a parent or
a sibling inside it; the next row takes its values from the run's last row for
the counters it has, and those are all the host row's (a counter inside the run
can replace an inherited one only if a preceding sibling inside made it). So
the EXIT STATE is the host row's counters with the values the last row holds.
A reversed counter without a start (4.4.2) counts every element that steps the
same counter in the same scope: through a run, those whose innermost counter is
the host row's innermost -- a fold of the sum of the steps, the last non-zero
one and the `counter-set` that ends the count, which the run gives once. The
quote depth (css-content-3 2.4.2): what a run of slots does to it is
`max(d - qa, 0) + qb` for any depth d it enters at -- an opener adds to qb, a
closer takes from qb, or from the entry (qa) when the run has opened nothing,
and never goes below nought -- so a host's quote summary is entry-independent
and read off its slots' `content` without making them.

**What landed.** kin/counters.kin `ct-resolve-runs`: the rows outside every run
resolved in order (`ct-row`, the old loop body, now also reading its values
from a run's exit), each run from its entry alone as a tree of its own (one row
a counter of the host row's set, each nested in the one before and resetting
it to its value -- reversed where it was -- then the run's rows), its reversed
starts written back, the rows after it from its summary, the outer reversed
starts counted through each run by its fold; a run that does not have the shape
(a row outside reading one inside, or the reverse) is resolved in place.
kin/generated.kin `gn-generate-at` (the lazy render; `gn-generate`, the eager
form, unchanged in what it does): the host blocks of the element list
(`gn-blocks`: each host whose shadow root is above the node mark, the D1679
blocks), every slot planned for every element first (`gn-base-walk` with
`making` 0: which slots wait for the counters, the counter names interned in
the eager walk's order, no node), the names `string-set`, bookmarks and notes
read, the counters resolved with every host's rows summarised, each host's
quote runs folded; then block by block, outer first, every step the eager walk
takes for every element at once -- slots made, deferred slots built in tree
order (the outer pass moving the depth on by each host's summary where its rows
would be, each host's runs built from the depth they entered at), form values,
wrappers, marker wrappers, placeholders, first letters and lines, footnote
pseudo-elements. A host's own `::before` and `::after` are outer content (made
with its element, its wrapper made by the outer walk). The summaries are kept
on the Go document (`hostSums`; `hsum` records: kind, block, rows, entry, exit).

**Checked.** kin/hostsumtest.kin: 400 random trees (rows without a box,
resets, reversed with and without a start, increments, sets, list items, both
implicit modes) with random subtrees as runs give `ct-resolve`'s answer cell for
cell, their summaries the whole walk's sets at the run's edges; the fixtures
reach runs whose exit moves (over 100) and reversed starts counted through a run
(over 20). `bb bglazy`: with the gate's check on, `gn-generate-at` compares
every summary with the whole walk -- every row's counter sets, the entry against
the host row's set, the exit against the last row's, the quote depth at each
run's first row (the whole walk's depth, row by row from nought) and after its
last, and the depth a host's built runs actually leave -- and the Go arm reads
the owners of every generated node and generated style row off the tree (up its
parents to a node the document had, or the `pgen` slot naming a detached
chain's head) and requires the outer ones first and each host's a block, in
order; a new fixture, `summaries-across-hosts`, crosses hosts with a named
counter, the list-item counter (a reversed list's start counted through a
host's items), unbalanced quotes and footnote numbers.

**What a summary does not carry yet.** The sequential state layout and the
rounds make: `string-set` values and running elements (`mg-pass`, over the
winner), bookmark and outline entries, the ids links and `target-*` resolve
against (`ef-bookmarks`, `ef-anchor-index`, every box), the footnote area a
host's pages use, the run-length (page, count) vector a host gives a round's
state. Those become summaries when BG2b-4 lays a host out a window at a time
and BG2c lets a round skip a host whose entry state did not change. A
`target-counter()` outside a host naming an element inside reads that element's
counter row, which the resolution still has.

**What it costs.** Rust driver, main 7a33a5d66 against this, interleaved, three
rounds, instructions retired, every PDF `cmp`-equal: non-shadow documents equal
(book 24 2.84-2.87 / 2.84 G; financial split 120 pages 20.88-20.93 / 20.87-20.92
G; ten small documents 0.030-0.065 G each, equal); the 120-page one-host ledger,
lazy, 36.37-36.42 / 36.38-36.42 G (equal: the planning walk skips, when making,
every element it found nothing to make for); 400 hosts each with numbered,
quoted headings, styled markers and first letters, lazy, 9.36-9.38 / 9.50-9.51
G (+1.5%; the eager form 9.34-9.36 / 9.33-9.35 G). Two costs a host block would
have multiplied by the blocks were found on that document and removed: the style
index rebuilt after each phase of each block (`sv-index-more` now extends the
chains, appending each new row at its chain's end -- the same answers), and the
marker wrappers' per-node table (`gn-marker-wrap-block` keeps one table across
the blocks and finds a block's list items from the `::marker` rows); first
measured at +37% on that document before them.

## 13. BG2b-4a: every arena in unit order, the memo, the cut (D1694, D1695)

**What a unit is.** The units are the held hosts (D1678's box mark), in
box-mark order: each host's shadow tree and every host nested in it, the
generated content its block made (D1683), its light children's style rows and
boxes. A unit's light children keep their numbers (parsed with the document,
below the node mark); only their rows and boxes are the unit's.

**The block order (D1694).** `gn-generate-at` now records where each block's
generated nodes and style rows begin (`hsum`'s kind-4 record).
`nome.lazyorder`'s `lz-block-order` runs at the start of the lazy box tree,
after generated content and the display table exist, and renumbers so that the
node arena is

    [outer nodes][outer generated nodes][unit 1: tree, generated][unit 2: ...]

and the style arena's rows likewise (a unit's cascade rows, then its generated
rows), moving every arena that holds a node number with them: the DOM's links
(`lz-renumber-nodes`, split out of `lz-mark`), the expansion record, the node
marks, the slot table, the element list (`cel`: its elements and its node
table, the key sections after it shifted), the writing-mode table, `pgen` (its
rows and the nodes it names), the generated image nodes, the resolved counters
(`gcx`'s per-node rows and a counter-style registry's two node vectors and
sheet scopes), the display table, and the host's maps by element (images,
densities, objects, CSS images). The packed style arena is rewritten, not
repacked: the index in the new row order and each shared block copied at its
first use in it, so blocks come in unit order too; the index is built again.
The computed-text table and the pseudo-elements' arenas are dropped and
refilled in the new order. Not reordered: a unit holding an SVG element, a
document whose container queries were measured. `lz-box-block-order` then puts
the box-walk fix-ups' boxes (`lo-wrap-multicol`'s anonymous blocks and column
sets) back in their owners' blocks through `bt-permute` (ranks kept) and every
child run with its cells, and rewrites the box mark. The BLOCK MARKS (five
cells a unit: host, first node, past, first style row, past) say where each
unit starts.

**Suffix status, arena by arena** (`bb bglazy`'s Go arm reads each off its
contents -- a parsed node's unit off the tree, a generated record's off its
origin element -- and compares the block marks with it):

| arena | in unit order | one suffix | cut today |
| --- | --- | --- | --- |
| node arena (incl. generated nodes) | yes: outer, outer generated, then each unit's tree and generated nodes | yes | no: emission reads it to the last byte |
| style arena (packed) | rows yes; shared blocks first used in unit order | two: the index's tail and the blocks' tail | yes, at emission's start (the outer rows and blocks kept, the rest given back) |
| style index | built again over the rows | (a row a link) | yes, built again over the outer rows |
| display, writing-mode, slot tables, font sizes | a row a node | yes | yes, at emission's start |
| `pgen` | a row a node, the nodes it names renumbered | yes | no: emission reads it |
| resolved counters (`gcx`) | its per-node section a row a node | no (sections after it) | no |
| computed-text table (indexed) | index a node; blocks first used in node order | two, plus the sparse footer (whole document) | no: emission reads it |
| used lengths (indexed) | refilled in node order | two (index, blocks) | not cut (not read by emission; its format's cut is BG2b-4b's) |
| box and child arenas | yes, the fix-ups' boxes in their owners' blocks | yes | no: emission reads them |
| element list, matches, kept matches (`cel`, `cmt`, `cor`, `kn`) | `cel`'s positions in unit order (D1679); `cmt` sheet-major | no | no: dead after generated content (below) |
| text and attribute arenas | parse order, generated text appended | no | no |
| the memo | a host a record | -- | kept |
| projection arenas (fragments, placements, runs, D1691's edge records) | page/box order | no | no |

**The memo (D1694).** `lz-memo-put`, right after the node mark, copies each
candidate host's tree into a store of its own -- node rows with links
relative to the tree, attribute records with the chain relative, every text
span copied after them -- and `lz-memo-get` materialises it at the end of any
three arenas. `bb bglazy` materialises every host's tree from its memo into
arenas that already hold records and compares it with the tree (34 trees, 0
cells differ). Its cost is a copy of every candidate tree:
for the one-host ledger 20.9 MB at 250 pages and 83.5 MB at 1,000 (0.08 MB a page, Go cells: the node rows, the attribute records and every span's text, which is more than the tree's own 53 MB of node rows because each span is copied whole); in the footprint it is inside the noise below.

**The cut (D1695).** What can be cut, and when, read off the code: the projection rounds hold
every box and node until they settle, and emission reads the nodes, boxes,
child runs, computed text and `pgen` through its last pass -- `ef-file-early`
walks every box for the outline's bookmarks and the link targets after the
last page stream is written -- so with units as suffixes the one cut that is
both safe and frees anything while the render still runs is of the arenas
emission never reads, at emission's start, after the paint inputs, the
pictures and every computed-value read: `lz-cut-dead` cuts every unit from
the style arena (its index and its shared blocks; the outer rows and blocks
copied into a right-sized arena) and its index (built again), and from the
display, writing-mode and slot tables and the font sizes, giving the storage
back (`cells-swap`, `cells-release`). Only on an attempt that is the last: no
face pending, or nothing emission draws that could ask for one (an SVG
picture's text, the one layout emission does), since a second attempt
re-reads those arenas. `bb bglazy` renders every case with it (12 renders
cut, 2.1 M cells given back, every PDF the eager one's bytes); a mutant that
moves the cut style arena's blocks without their pointers is red in the laws.
What it frees on the one-host ledger (Go): 38.8 MB at 250 pages, 129.8 MB at
1,000 (0.13 MB a page) -- at emission's start, after the projection's peak, so
the peak footprint does not move. What a cut after emission would free if
nothing read it -- the units' share of the arenas emission does read -- is, at
1,000 pages: nodes 53 MB, `pgen` 79.5, boxes 34.1 and child runs 3.7, the
computed-text table 26.7, used lengths 3.8 (and the text and attribute arenas,
not suffixes, 30.5): about 200 MB, 0.2 MB a page, available only once
bookmarks, anchors and the structure tree come from per-host summaries
(BG2c) and paint inputs are built per window (BG1c).

FOUND on the way: the cascade's working arenas -- the element list, the
matches, the matches by position and the kept matches (`cw` 0, 1, 7, 10) --
are 181 MB at 1,000 pages (0.18 MB a page) and dead in a render once
generated content is made (nothing but a later cascade and an embedder's
pseudo-element query reads them), yet held through the projection rounds.
Releasing them in `Render` before the projection would lower the PEAK by
about that much (~5% of Go's, ~10% of Rust's footprint a page), on every
document, shadow or not; it is not BG2b's and not done here (sized below).

**Memory per page and CPU.** `/usr/bin/time -l` peak footprint and instructions retired, the one-host
ledger (`financial.py --variant split --table-rows 60 --shadow expander`),
the four-host drivers' `--stage=render` (lazy: `NOME_RENDER_LAZY=1`, eager:
the staged path), Go with GOGC=25, main 45f1161de against this, interleaved,
two rounds, every PDF the same bytes (md5) across modes and trees:

| pages | Rust MB a page, eager / lazy (main lazy) | Rust G instr., lazy (main) | Go MB a page, eager / lazy (main lazy) | Go G instr., lazy (main) |
| ---: | --- | --- | --- | --- |
| 250 | 1.73-1.80 / 1.67-2.14 (1.67-1.69) | 79.1-79.2 (75.6) | 3.35-3.37 / 3.31-3.46 (3.31-3.33) | 153.8-153.9 (146.5-146.6) |
| 500 | 1.74-1.79 / 1.70-1.77 (1.77-1.87) | 158.3-158.4 (150.9-151.1) | 3.42 / 3.48-3.73 (3.42-3.61) | 307.5-307.6 (292.7) |
| 1,000 | 1.73-2.08 / 1.81-1.82 (1.74-2.18) | 316.8-317.0 (302.4-302.7) | 3.43-3.51 / 3.52-3.72 (3.48) | 615.4 (585.1-585.2) |

Memory a page is unchanged, eager or lazy, before or after: linear, as it must
be until windows exist (the peak is the projection rounds', which hold every
unit). The eager form's instructions are main's (75.2-75.4, 150.4-150.5,
300.9-301.3 G Rust). The lazy render costs +4.8% (Rust) and +5.1% (Go) on a
shadow document: the computed-text table and the used lengths filled a second
time in the new order (~3% of the render, `SuFill` and its style-share
classification), the block order itself (1.2%, the style arena rewritten in
place of a repack: the first version, which unpacked and repacked it, cost
1.4% more and held two dense copies of every row), the memo (<0.5%).
Permuting the computed-text, used-length and style-share tables instead of
refilling them removes the larger part (BG2b-4b's first item). Non-shadow
documents do not reorder: book 24 8.46-8.50 G either way, ten small documents
1.254 / 1.250 G, PDFs `cmp`-equal.

**BG2b-4b, sized.** What remains before a host's memory is given back while the render runs --
windows -- read off the passes that today take every box:

1. **Windowed materialisation (M-L).** `lz-memo-get` for a slice of a host's
   top-level children (the memo keeps whole trees: a child-range directory, S);
   the window's elements appended to the element list and cascaded against
   every sheet (`cw-sheet` takes `lo hi`; `cw-modes` folds from the host's
   writing mode; `cw-styles` writes a block), its generated content from the
   unit's entry state (`gn-generate-at` per block already; per window the
   entry is the last window's exit), the computed text, used lengths and
   display extended (`su-fill` already fills only new nodes), its boxes by
   `gather` over the slice above the box mark with ranks inserted
   (`bt-rank-held` per window) and the fix-ups per window.
2. **Packed formats cut at a mark (S-M).** The style arena (D1624), the
   computed-text table (D1616) and the used lengths (D1617) are an index and
   shared blocks: a cut is two truncations plus moving the outer blocks down
   (what `lz-cut-dead` does for the style arena) or a segmented layout (a
   directory of (first row, base) a unit, one more read a lookup); and the
   tables refilled today are permuted instead (removes most of the +5%).
3. **The projection over windows (L).** Every pass of `pj-run` before the
   rounds (`tp-text-pass-*`, `in-fill-c`, the shrink/flex/grid width passes,
   `tl-prepare` -- now with D1691's edge-record arena, another per-box arena to
   window and cut -- `rd-segment-plan`, `pj-page-geometry`, `xp-*`) and of a
   round (`rd-printed-break`, `rd-placements-in`, `rd-line-windows`,
   `rd-para-bands`) takes the outer boxes plus one window's, laid out from the
   unit's entry state (page, block offset, float bands, counters, strings);
   the round's settle and cycle tests compare a unit's run-length page vector
   (BG2c's), not its boxes'.
4. **Emission a window at a time (M).** Paint inputs per page window (BG1c's
   remaining part, incl. `tp-page-begin`'s whole-model copy), pages emitted in
   the settling round, and the outline, anchors, links and structure tree from
   per-unit records (BG2c: bookmarks, ids and `target-*`, string-set and
   running elements, the footnote area) -- so `ef-file-early` no longer walks
   every box and a window's records can be cut after its last page.
5. **Not BG2b's, but the larger win today (S):** release the cascade's
   working arenas in `Render` once generated content is made (0.18 MB a page
   off the peak, above), and `pgen`'s 21 cells a node for every node (79.5 MB
   at 1,000 pages for a document whose generated content is a few rows) as a
   sparse table.

With 1-4 the units' share of every arena (~0.2 MB a page in the arenas
emission reads, the style rows' 0.13 MB, the projection's per-box rows) is
given back a window at a time and the footprint is the outer document plus a
window; memory flat. Size of BG2b-4b: L+ (1 M-L, 2 S-M, 3 L, 4 M).

## 14. BG2b-4b widened: the window plan, its oracle, two whole copies given back, and speculative emission revisited (D1715, D1716, D1717)

**The ask** (owner, 2026-12-15): the windowed projection for ALL documents,
not only shadow hosts -- after the cascade, layout and paint need only
sequential state across a page boundary -- so that an eager light-DOM table
holds the DOM, the shared styles and one page window. This section is where
that stands: the plan and its oracle (D1715), two whole-document holdings
given back (D1716), and why speculative emission still does not lower the
peak (D1717). Memory is LOWER, not yet FLAT; 14.6 is the ordered rest.

### 14.1 What a render holds, phase by phase

A Go harness (`data/d1715/heapmain.go`, `marks.py`, `buildheap.sh`,
`fold.py`: `port.Mark` at `pj-run`'s entry, the loop's entry and end,
`pj-run`'s end, emission's entry and end; a 20 ms poller of the live heap; a
heap profile at each phase's 5% growth steps; GOGC=10), `Engine.Render` of
the financial single table at 919 pages (`financial.py --pages 1000`), the
most live heap in each phase (MB; garbage up to GOGC's 10% included):

| phase | main | D1716 |
| --- | ---: | ---: |
| before `pj-run` (expansion, cascade, box tree, facts and model) | 617 | 659 |
| `pj-run`'s prelude (text passes, widths) | 1,193 | 1,137 |
| the rounds | 1,354 | 1,137 |
| after the loop (placements, windows, margin boxes) | 1,073 | 994 |
| held after `pj-run` | 503 | 505 |
| emission | 1,524 | 1,167 |

TWO PEAKS OF A HEIGHT, not one: the rounds' and emission's. Emission's own
transient is ~0.7 MB a page on top of what the projection hands it (0.55 MB
a page), so lowering either alone moves the run's peak only to the other.
What each held (live at the phase's profile, by the allocating kin function):
at the rounds' peak the layout model (`td-new` growing it: 206 MB), the
named-page flow's model for the page geometry (`fg-restore`'s copy: 198), the
text cache's records (`tc-record`: 202), the line runs (75), the line metrics
and texts (~70), the facts and the flow's copy of them (36 + 36), and the input
(DOM 58, packed styles 63, used lengths 32, display 20, style sharing 25, boxes
25: ~0.25 MB a page in Go); at emission's, the table painter's own model
(`tg-build` over a zero box row a box: 230), its copy of that model for each
page's view (`tp-page-begin`: 198), the paint rows (`pf-box-rows`: 120),
lattices (48), images (31), and the projection's line runs and fragments.

### 14.2 D1715: the plan, the reasons, the oracle

`nome.pjwindow` (SPEC 2.2, "The windowed projection"): from the settled
placements, each box's pages -- its own, widened by its descendants', a box
with no placement, an inline-level box and a list marker taking their
block's -- and for each window of 64 pages (`pj-lag-window`) the boxes it
CARRIES in (straddling its start) and its OWN (first page inside it);
`pw-reasons` names what keeps a window from being projected on its own
(1 lag beyond the window, the one hard fallback; 2 page references; 4 more
than one layout round; 8 a table, flex or grid container crossing a window --
needs a measure pass; 16 too much carried; 32 windows out of rank order).
The ORACLE (BG gate build): every emission window's tapes are built again from
paint rows in which every released box's background and border rows are
poisoned, and must be the same tapes.

**The sweep** (the oracle Go driver over all 1,526 tracked test inputs,
`Render`): one failure, `test/clip/filter-effects-1.html` (146 pages) --
bisected to the text box of an outside `::marker` placed on page 63 and read
by the window from page 64: a marker hangs in its item's first line, and the
paint walk of a block's every page visits its inline boxes. With markers and
inline boxes given their block's pages, 0 failures; the stress input
`list-markers` (900 items, 471 pages, now in `bb bg-stream`) fails without
it. Reasons over the 1,526: 1,476 none; 37 `4`; 4 `6`; 7 `32`; 2 `40`. Only 9
inputs span more than one window (the corpus is small documents); the most
any window carries is 444 boxes (filter-effects-1).

**The financial report's plan**: reasons `8` alone -- its one auto-layout
table crosses every window, so its column widths need every cell's intrinsic
widths before the first window is laid out -- and at most 59 boxes carried
into any window (the path, the repeated thead and tfoot rows, the row
straddling the cut); at 202 pages 4 windows, 52,581 boxes the most own of
340,694; at 919 pages 15 windows, 42,843 of 1,253,998. A window's boxes are
1/24 of the document's at 919 pages and fall as 1/pages.

### 14.3 D1716: two whole copies given back

(1) The text cache, before a loop that can lay out only one round
(`pj-one-layout`: no float, float shape, page reference, footnote or page
float, no varying geometry on the named-page flow) -- the cache had been
held through the round only to be given back after it (D1633). (2) The table
painter's per-page model is the model itself, changed in place from the
table's saved record region and put back after its last page, its pointers
where the copy put them; a cut between rows reads the whole grid's edges from
an arena of their own. Phase peaks after: the rounds 1,354 -> 1,137 MB,
emission 1,524 -> 1,167 (the table above).

### 14.4 D1717: speculative emission, paint inputs a window, per-page records -- revisited

D1638 found speculative emission (pages emitted inside the settling round)
RAISED the peak: the emission transient added to the rounds', and the arenas
only pushed. Read again against 14.1 after D1716:

* **Speculative emission inside the round still raises the peak.** A document
  that settles in one round would emit during it: the round's arenas (1,137 MB
  at their peak) plus emission's transient. With today's whole-document paint
  inputs (~660 MB at 919 pages) that is ~1.8 GB against today's 1,167 (+57%).
  Even with paint inputs a window at a time (1/15 of them here, ~45 MB) it is
  ~1,180 -- today's peak, not lower -- because the round itself still holds
  the whole model, the flow's model copy, every fragment and every line
  record. Speculative emission lowers the peak only once the round holds a
  window (14.6 (1)); it is not built.
* **Paint inputs a window at a time** need window-local box numbers: every
  paint arena (`pf-box-rows`' 8 + 20 cells a box, lattices, images, the table
  painter's model) is a dense table indexed by box number, so filling only a
  window's rows still allocates the document's. The plan's carried and own
  sets are the box map such numbering needs; without it a per-window fill
  saves nothing. Not built.
* **Outline, anchors, links and the structure tree from per-page records.**
  `ef-file-early` walks every box after the last page (`ef-bookmarks`,
  `ef-anchor-index`, `ef-links`), but what it reads -- the box rows, the
  nodes, the computed styles, the placements -- is the input floor a windowed
  projection keeps anyway, and the placements a page are 5 cells a fragment.
  Per-page records free nothing until the box arena itself goes by windows
  (a lazy host's, BG2b-4b (1)); the plan's own boxes a window are the record
  set when they do. Not built.

### 14.5 Memory a page and CPU, before and after

Rust and Go drivers, `--stage=render` with `NOME_RENDER_LAZY=1`, `/usr/bin/time
-l` peak footprint, two interleaved rounds against main ed38ca285 (load 6-70;
data/d1716/mem-r1.txt; the 4,639-page points one run each, data/d1716/big.txt), every PDF the same bytes base and new:

| input | pages | Rust MB (a page) main -> D1716 | Go MB main -> D1716 | instructions (Rust) |
| --- | ---: | --- | --- | --- |
| single table | 919 | 1,044-1,084 (1.14-1.18) -> 900-930 (0.98-1.01) | 1,761-1,811 -> 1,598-1,651 | 196.76 -> 196.64 G |
| single table | 1,977 | 1,942-2,113 (0.98-1.07) -> 1,705-1,764 (0.86-0.89) | 3,535-3,540 -> 3,213-3,264 | 398.03 -> 397.72 G |
| single table | 4,639 | 4,688 (1.01) -> 4,330 (0.93), one run each | -- | 1,011.94 -> 1,014.98 G (+0.3%) |
| one-host DSD ledger | 4,639 | -> 4,419 (0.95), one run | -- | 1,026.02 G |
| split60 | 999 | 1,546-1,764 -> 1,465-1,666 | 2,903-3,203 -> 2,532-2,811 | 280.57 = 280.57 G |
| one-host DSD ledger | 919 | 1,000-1,113 -> 927-953 | 1,779-1,872 -> 1,637-1,643 | 199.14 = 199.14 G |
| book 24 | 170 | 80-85 -> 80-83 | 113-115 -> 115-117 | 8.50 -> 8.48 G |
| book 96 | 675 | 267-272 -> 234-273 | 409 -> 409 | 33.35 -> 33.30 G |

CPU (user+sys, min) within noise everywhere; instructions within -0.2% to
+0.2%. **The 50,000-page projection** (Rust, the single table, linear from
the 1,977- and 4,639-page points: 0.97 MB a page marginal, D1716; main 1.00): eager ~48 GB (main ~50) at 50,000 pages, the lazy DSD
ledger the same within noise (its tree is in the node arena until windows
cut it, 14.6 (1)) -- not under 16 GB, and not on a 32 GB machine. What is
per page now: about 0.25 MB the input (DOM, styles, boxes, display, used
lengths, facts), 0.2 the layout model, 0.2 emission's table model and paint
rows, the rest line records, fragments and placements (Go proportions, 14.1).

### 14.6 What is left before memory is flat

In order, each byte-identical and gated by the D1715 oracle:

1. **Window-local box numbering (L+)**: a window's carried and own boxes (the
   plan's sets) renumbered into window arenas -- the layout model's rows and
   table records, facts, line records, paint rows -- with a map to document
   numbers, materialised per window from the box tree (and, for a lazy host,
   from the memo, BG2b-4a); every per-box reader indexes the window arena.
   This is what makes the per-box arenas window-sized; nothing else does,
   since every one of them is a dense table indexed by box number.
2. **The measure pass for reason 8 (M)**: the auto table's column widths from
   a pass over its cells that keeps only each column's minimum and maximum
   (BG2d), so the text pass's line records are made a window at a time.
3. **Rounds over windows (L)**: each round lays out window after window from
   the carried state, settles and detects cycles on per-page digests (BG2c's
   run-length page vector), and holds page references (reason 2) until the
   settle; then speculative emission lowers the peak (14.4).
4. **Emission a window at a time (M)**: paint inputs over the window's boxes
   (the table painter's model a window's rows), page streams handed over as
   now, `ef-file-early`'s walks over the windows' per-page records.

With 1-4 the footprint is the input (~0.25 MB a page in Go, ~0.1 in Rust for
the financial table) plus one window; eager 50,000 pages would then project to
a few GB. Until then the ceiling is memory: ~48 GB at 50,000 pages (Rust).

## 15. BG2d: the measure pass -- an automatic table's columns from a summary its rows fold into (D1723)

**The ask**: reason `8` of the window plan (14.2) -- a table, flex or grid
container crossing a window -- is the financial report's only reason. Its one
automatic-layout table's column widths read every cell's intrinsic widths, so
before D1723 the projection had to hold every row's layout to size it. BG2d is
a pass that computes what such a container needs from all its rows WITHOUT
holding them: each row's cells measured, folded into a summary, the row given
back; the widths then resolved from the summary alone, byte-identical.

### 15.1 The table's summary

`nome.tablemeasure` (SPEC 2.2, "The windowed projection", *the measure
pass*). What `ta-browser` (css-tables-3 3.8-3.9 as this engine decided them;
CSS 2.2 17.5.2.2 disowns its own algorithm) reads of the cells is, per column:

| field | fold | from |
| --- | --- | --- |
| minimum | max of `ta-cell-min` over cells spanning only it | 3.8.2 |
| maximum | max of the cell's max (its width or minimum if it has a length `width`) | 3.8.2 (D1442) |
| seen | or | -- |
| origin | or over cells starting in it | 3.9.3.2 |
| percentage | max over single-column cells | `tl-auto-hints` |
| constrained | or: a single-column cell with a length `width` | `tl-auto-hints` |

and every cell spanning two columns or more as four cells -- first column,
span, minimum and maximum less the spacing it crosses -- in the order the rows
come. The spanning cells are KEPT, not folded: 3.8.3 distributes each one over
the columns as the narrower spans left them, by `ta-distribute`, and that
distribution is not monotone in the cell's width once the shares round, so the
widest of two cells over the same columns is not what both give. Every column
fold is a maximum or an or, so the summary does not depend on the order or
grouping of the rows (the law folds every generated table last row first too).
SIZE: 4 + 6 cells a column + 4 a spanning cell. The financial table (13
columns, no spanning cell) is 82 cells at any length; the every-cell solve
built 5 cells a CELL (`tl-constraints`: 13 x 5,000 rows x 5 = 325,000 cells
at 200 pages) on top of the rows' whole layout, which is what a window would
otherwise have to hold.

The API a windowed projection calls per table: `tm-begin` (columns, spacing),
`tm-fold-rows sum boxes kids model intr grid basis from to` (rows `from`..`to`
of the table's row list -- the rows one window materialised; it reads those
rows' cells' table records, edges and `intr` sizes only), `tm-hints`, and
`tm-resolve sum cols pcts kinds want capmin room out` (the column widths and
the used width). `tm-measure` is the pass over rows already built, which is
what `tl-one-width` now runs for every automatic table: production sizes its
columns FROM THE SUMMARY, and the old every-cell solve (`tl-constraints`,
`tl-auto-hints`, `ta-browser`) is kept as the BG oracle's reference
(`tl-measure-oracle`). A FIXED-layout table needs no pass: its columns read the
column elements and the first row (17.5.2.1), so `tl-first-row` replaces the
every-row walk whose cells the fixed solve never read.

### 15.2 The guards

* **The law** (`nome.tablemeasuretest`, three hosts): 2,400 generated tables at
  the cell level -- one to eight columns, column floors, percentage and
  constrained hints, cells spanning one column, several, more than the table
  has, none, starting outside it, minimums above maximums, lengths, spacing, a
  table width or none, a caption minimum, rooms from 0 to 1,100 px -- each
  solved by `ta-browser` from every cell and by `tm-resolve` from the summary
  folded first-to-last and last-to-first: equal used width and every column;
  1,208 of them kept a spanning cell, in 767 a spanning cell moved the columns.
* **The oracle** (`rn-bg-oracle` 1): every table `tl-widths` sizes is solved
  again the old way and the used width, every column and each column's
  percentage and constrained bit must match, else a panic. THE SWEEP (oracle
  Go driver, `--stage=render`, every tracked test input -- 1,527, 155 with a
  table -- plus six `bench/stress/measuretables.py` documents of 40 generated
  tables each (automatic and fixed, spans and rowspans, column lengths and
  percentages, a column group width, cell lengths, percentages and
  `min-width`, captions with a `min-width`, table widths, collapsed borders,
  nested tables), the financial single table at 200 pages and the split report
  at 100): 1,535 inputs, 0 panics (data/d1723/sweep.txt). `bb bg-stream` gains
  `measure-tables` (seed 1, 40 tables), so the oracle is in a gate.
* **Byte-identity**: the four-host inventory, expect identical (the D row).

### 15.3 Flex and grid: sized, not built

* **Flex.** A ROW flex container crossing windows needs no measure pass:
  line breaking (`fx-collect`, css-flexbox-1 9.3) is greedy and sequential --
  the state across a cut is the open line -- and a line's flexible lengths
  (9.7) and cross size read that line's items only; a single line cannot cross
  a window except as one carried box. A COLUMN flex container crossing pages
  is single-line or breaks lines by the available block size (sequential
  again); what it needs from all its items is (a) its own inline size when it
  is shrink-to-fit (inline-flex, a float, absolute; else the containing block
  gives it): a maximum fold of the items' max-content contributions, one cell;
  and (b) with a DEFINITE main size and flexible items, 9.7's freeze loop over
  the whole line: six cells an item (base, hypothetical size, grow, shrink,
  min, max) -- the loop is iterative (min/max violations freeze items and the
  rest are re-shared), so it is a list, not a fold, but a few cells an item
  instead of its layout. Size: S (a) + S-M (b), production code in
  `round.kin`/`blocklayout.kin` (`fx-resolve-at`).
* **Grid.** Column tracks (12.5's intrinsic sizes, `nome.gridtrack`
  `gt-intrinsic-sizes` over five-cell items: track, span, minimum, min- and
  max-content contributions) have exactly the table's shape: a three-way
  maximum fold a track for single-span items plus the spanning items kept for
  12.5.4's span-ordered distribution. Row tracks are the production
  `bl-grid-row-*`/`bl-grid-fr-*` code in `blocklayout.kin`: an auto row reads
  only the items in it, a row-spanning item the rows it spans (a window
  boundary inside it carries it), but `fr` rows under an indefinite height
  need 12.7.1's flex fraction, a maximum over every row and fr item, and
  auto-placement (dense packing) reads earlier rows' occupancy. Size: M --
  the summary is mechanical, the work is threading it through the row
  sizing in `blocklayout.kin`, which today reads every item's candidates at
  once.

Reason `8` is unchanged: it still names every table, flex or grid container
that crosses a window, since the windowed projection that would call the pass
does not exist yet (BG2b-4b (1), D1724); for an automatic table the pass is
now there, for a fixed one only its first row is needed.
## 16. BG2b-4b: two more whole-document copies given back, and why window-local numbering waits for rounds over windows (D1724, D1725, D1726)

**Where the peak is now** (the D1715 harness, `Engine.Render`, single table
at 500 pages, GOGC=10, most live heap a phase, MB; data/d1724/phases-*.txt,
phase-folds.txt):

| phase | main 4baa97b9d | D1725 |
| --- | ---: | ---: |
| `pj-run`'s prelude | 619.5 | 607.2 |
| the rounds | 610.0 | 593.7 |
| after the loop | 520.6 | 523.0 |
| emission | 630.2 | 485.9 |

THREE PEAKS OF A HEIGHT (14.1 found two): the prelude's (the text cache's
records, 90 MB, live through the text passes before the one-round guess gives
them back), the rounds' (the layout model 106 and the named-page flow's frame
model, `fg-restore`'s copy, 102) and emission's. What each held that was a
whole-document COPY, not state: emission's table painter built a model of a
zero layout row (69 cells) for every box only to keep each box's table-record
pointer (94 MB of 457); the prelude's intrinsic pass over the named-page
flow's raw model densified the packed raw model whole (`fg-raw-dense` under
`pj-raw-intrinsic`, 145 MB of 517).

**D1724: the painter's model a cell a box.** `td-new-slotted`: a header (the
magic, the box count, the zero row's two authored-width cells), one record
pointer a box, then the records; `td-base`, `td-new` and `td-authored` read
both forms, so every record field is the dense model's. Emission's phase
peak 630 -> 486 MB.

**D1725: the raw model swapped in, not copied.** `in-fill-c` only reads the
model, so `fg-raw-swap-in` sets the live model's cells to the raw ones where
they differ (logging address and live value), gives it the raw length, and
`fg-raw-swap-out` restores it; between them the live model is the dense copy
cell for cell. The dense copy is gone from the prelude; the prelude's peak
moves only 619 -> 607 because the text cache now binds it.

**Memory a page and CPU** (four-host drivers, `--stage=render`, lazy path,
`/usr/bin/time -l`, two interleaved rounds, base = main 4baa97b9d; every PDF
the same bytes; data/d1724/mem-r1.txt):

| input | pages | Rust MB base -> new | Go MB base -> new | Rust instr. |
| --- | ---: | --- | --- | --- |
| single table | 919 | 892-904 -> 847-938 | 1,509-1,630 -> 1,580-1,583 | 193.11 -> 194.38 G (+0.7%) |
| single table | 1,977 | 1,786-1,829 -> 1,738-1,826 | 3,126-3,342 -> 2,900-3,032 (-8%) | 391.65 -> 394.14 G (+0.6%) |
| split60 | 999 | 1,273-1,528 -> 1,245-1,368 (-7%) | 2,277-2,439 -> 2,069-2,072 (-12%) | 274.77 -> 276.93 G (+0.8%) |
| DSD ledger (lazy) | 919 | 935-964 -> 864-957 (-4%) | 1,616-1,645 -> 1,483-1,566 (-6%) | 195.73 -> 197.14 G (+0.7%) |
| book 24 | 170 | 77-84 -> 70-84 | 111-115 -> 114-118 | 8.47 = 8.47 G |
| book 96 | 675 | 268-284 -> 275-279 | 409-412 -> 420-432 | 33.30 -> 33.26 G |

CPU (user+sys, min) within noise everywhere (single 1,977 Rust 29.20 ->
28.41 s, Go 52.87 -> 49.39). The Rust instructions' +0.7% on the financial
documents is the swap's compare of every raw row cell (the dense copy wrote
them; the swap reads both sides) plus `td-base`'s one more test. Go moves
more than Rust because Go's footprint carries the transients' garbage
(GOGC=25) where Rust gives a copy back when it drops. The expander input
(`--shadow expander` with the split variant) rendered 2 pages here and is
left out.

**The 50,000-page projection** (Rust, single table, linear through the 919-
and 1,977-page medians: marginal 0.84 MB a page, main 0.86): eager ~42 GB
(main ~43); the lazy DSD ledger the same within noise. Go ~1.31 MB a page
marginal (main ~1.57). Still not on a 32 GB machine: the binding peaks are
the prelude's text cache and the rounds' layout model and frame model, all
per box.

**D1726: why window-local numbering is not this slice.** The plan's carried
and own sets (D1715) are made FROM THE SETTLED PLACEMENTS, after the rounds.
So the only arenas a window-local numbering can number today are emission's,
and every emission arena that is a dense table by box (`pf-box-rows`' 8 + 20
cells, lattices, images, the paint order) is read by box number at about 230
sites in `nome.dlbuild` alone; a window materialised as a renumbered
sub-document (D1667: numbering is order-free) also needs the placements,
fragments, line windows and runs remapped, and the tape's owners mapped
back before `ep-structure-owners` reads `tags` by document box. That buys
emission only -- which after D1724 no longer binds the peak (486 against the
prelude's 607). The arenas that bind (the text cache's records, the layout
model's rows, the flow's frame model, line runs) are filled by the prelude
and the rounds, before any plan exists: numbering them by window needs the
rounds to run window by window from carried state. The measure pass for
reason 8 landed for tables as this was written (BG2d, D1723, section 15:
`tm-fold-rows` folds one window's rows into a summary of 4 + 6 a column + 4
a spanning cell, 82 cells for the financial table at any length, and
`tm-hints`/`tm-resolve` give the columns and the used width), so the
financial table's auto layout no longer needs every row at once; flex and
grid summaries are sized there but not built, so reason 8 stays a FALLBACK
for flex and grid containers crossing a window.
Fallbacks: the two slices here have none (both forms answer every cell alike
on every document); for the windowed rounds D1715's reason 1 (lag beyond the
window) stays the one hard fallback, and no windowed path was built here to
find another.

**What is left, in order** (each byte-identical): (1) the rounds over windows
from carried state, settling on per-page digests, a table's columns from
D1723's per-window fold (L); (2) the
arenas those rounds fill numbered by window -- the layout model's rows and
table records, facts, line records, the text cache's records -- the plan's
carried and own sets their map (L); (3) the flow's frame model as a delta of
the source model (ST42: `fg-restore`'s whole copy, 102 MB at 500 pages, the
rounds' second-largest item) (M); (4) emission's paint inputs a window at a
time once the box arena itself is windowed (M).

## 17. BG2d: the measure pass for flex and grid containers (D1732, D1733)

**The ask**: the rest of 15.3 -- what a flex or grid container crossing
windows needs from all its items, as a summary folded a window of items at a
time, resolved exactly as today's every-item code; production sizes from the
summaries, the BG oracle re-solves from every item.

### 17.1 Flex (D1732, `nome.flexmeasure`)

* **Row containers need no pass** (SPEC 2.2, *the measure pass, flex*):
  `fx-collect` is greedy and sequential, 9.7 and the cross size read one
  line's items. Their intrinsic width (`in-flex`) is already a one-pass sum.
* **A column container's shrink-to-fit widths** (`in-fill-fold` when the box
  is a flex container): the WIDTH SUMMARY, six cells -- items counted, the
  min- and max-content sums, the widest min- and max-content contribution and
  the open float run `in-fill-fold` keeps. `in-fill-flex` sizes every column
  flex container from it; `in-fold-flex-kids sum ... box from to` folds a
  window of its children.
* **A column line's freeze loop**: six cells an item (base, hypothetical,
  grow, shrink, min, max) in order and ONE cell for the line's extras. 9.7
  reads an item's margins, borders and padding only inside sums
  (`fx-growing`: sum of outer hypothetical sizes against the line;
  `fx-free-space`: the line less every outer size), so the loop over
  extra-free items against `inner - E` is the loop as it was, integer for
  integer. `fm-resolve` rebuilds the seven-cell rows with extra 0 and calls
  `fx-resolve-at`; `bl-col-line` resolves every line so
  (`bl-col-fold-items sum ... from to`, `bl-col-item` push mode 3).
  The summary is a list, not a fold -- 6n + 2 cells against the line's
  fragments.

### 17.2 Grid (D1733)

* **Columns** (`nome.gridmeasure`): an item of span <= 1 in a track in range
  whose maximum is not flexible is read only by 12.5 step 2, so it folds into
  the track (seen; the largest minimum, min-content, max-content
  contribution, from nought as `gt-intrinsic-sizes` starts); every other item
  is kept (five cells, in order) for steps 3-4 and 12.7. `gm-size` gives the
  summary back as items -- one per seen track, then the kept ones -- to
  `gt-size`. Summary 3 + 4 a track + 5 a kept item. `rd-grid-widths` folds
  each item as it reads it (its row pushed, folded, given back).
* **Rows** (`blocklayout.kin`): the D1537/D1539 row sizing read every item's
  fragment pass by pass. Restated over six-cell ENTRIES (first row, span,
  outer, floor, minimum contribution, kind: item / row subgrid's item /
  subgrid's own span) as `bl-grid-rows-every`; an item of span one is read by
  pass 0 (three maximums) and by the indefinite height's flex fraction, where
  `bl-grid-fr-item` for one row is f(outer) = outer*1000/max(fr,1000) when the
  row's base is at most that share times its factor, else 0 -- never falling
  as outer grows -- so the row's largest outer size gives the largest
  fraction. Per row: seen, largest outer, largest floor; spanning items and
  subgrids' items kept in order; an item of span <= 0 dropped (it reads
  nothing). `bl-gr-resolve` hands `bl-grid-rows-every` one entry a seen row,
  the kept ones and the longest span. `bl-grid-fold-items sum ... from to` is
  the window call. `cands`' fourth run is each item's scratch (cleared by the
  next `bl-grid-fr-item`/`bl-grid-span-give` before it is read), so the
  oracle and the law compare the other four runs and the flex fraction.

### 17.3 The guards

* **Laws** (three hosts): `nome.flexmeasuretest` -- 3,000 generated column
  lines (1-12 items, factors 0, 0.25-3, clamps, extras): `fm-resolve` equals
  `fx-resolve-at`'s three runs (422 clamped an item, 2,318 grew, 2,910 carried
  extras); 2,000 width folds against `in-fill-fold`'s loop and `in-flex`'s
  sums (1,585 opened a float run). `nome.gridmeasuretest` -- 3,000 column
  track lists (lengths, intrinsic, `fit-content`, flexible; items of span
  0..n, all three constraints, stretch, rooms) equal to `gt-size` from every
  item, folded first-to-last and last-to-first (2,099 kept an item, 1,528 had
  a flexible track); 3,000 row tables and entry lists (explicit/implicit rows,
  length/intrinsic/flexible maximums, several span-one items a row, spans
  past the grid, subgrid entries, gaps, definite and indefinite heights)
  equal to `bl-grid-rows-every`, both fold orders (2,476 shared a row, 2,233
  spanned, 168 asked a flex fraction).
* **The oracle** (`rn-bg-oracle` 1): `bl-col-line-oracle`, `in-fill-flex`,
  `rd-grid-cols-oracle`, `bl-grid-rows-oracle`. THE SWEEP (oracle Go driver,
  `--stage=render`): every tracked test input (1,527; 163 with a flex or grid
  container) and 35 `bench/stress/measureflexgrid.py` documents (seeds 1-40,
  20 containers each, the 35 main renders): 0 panics (data/d1732/sweep*.txt).
  Five seeds (3 and 37: an integer divide by zero; 9, 21, 30: the rounds
  limit of 8) fail on MAIN's driver too -- pre-existing, not this change's,
  listed in data/d1732/main-fails.txt. `bb bg-stream` gains
  `measure-flexgrid` (seed 1, 20 containers).

## 18. BG2b-4b: the frame model as a delta, the windowed round's oracle, and where 50,000 pages stands (D1734, D1735, D1736)

### 18.0 The size of the ask, said first

The ask (2026-12-15): build the core step -- (a) the named-page flow's frame
model as a delta (ST42, M); (b) ROUNDS OVER WINDOWS: a round that lays the
document out a window of pages at a time from carried state, records
per-page results, gives back the window's layout arenas (layout-model rows,
line runs, text-cache records) for boxes whose pages are all behind, settles
on per-page digests, with named fallbacks; (c) measure, and project 50,000
pages eager and lazy, against a target of ~0.1 MB a page marginal.

Honestly sized before starting, (b) is not one slice. Every arena that binds
the peak is a DENSE TABLE BY DOCUMENT BOX NUMBER (the layout model, 69 cells
a box; facts, 15; the line index, 2, and the heights and runs it points
into; the text cache's records; emission's paint rows, 28) and is filled by
whole-document passes before the first page exists: the text pass and the
intrinsic, shrink and table passes of `pj-run`'s prelude, whose output every
round and emission read. "Giving back a window's rows" frees nothing while
the table stays indexed by document box: the storage goes back only when the
arenas are numbered by window (D1726: ~230 readers in `nome.dlbuild` alone,
every reader in `nome.blocklayout`), or the passes that fill them run a
window at a time (the text pass per window, the measure fold D1723 already
gives the auto table), AND emission runs inside the round (speculative
emission, SPEC 2.2.1's rules), because emission reads every page's line runs
and paint rows. Each of those is L; together they are BG2b-4b's remaining
three parts (14.6, 16), several sessions of work at the byte-identity bar
this engine holds (four hosts, every tracked input). So this round builds
(a) whole, builds of (b) the piece every later slice stands on -- an oracle
proving a window's layout reads nothing of a released box, the fallbacks
named -- and measures (c) without pretending the arenas are windowed.

### 18.1 D1734: the frame model a delta of the source

What the flow held (16): the source model (pj-run's) and the frame model
`fl-run` lays its pages out on (`fg-layout-model`: the source with its style
inputs restored from the raw model and resolved again at the page geometry),
a whole copy each -- and `fg-bands` and `fg-windows` built the same frame a
THIRD time (`fg-adjust`), only to read three cells a box of it. A probe at
`fl-run`'s build (data/d1734/probe.py, 500-page single table): the frame
and the source are 26,639,070 cells each and differ in 149,101 -- the
border-box flags (`bm-border-box`) of 149,099 boxes and two cells of one
box, nothing in the tail. (Packing the source's distinct rows, D1625's trick
for the raw model, does not pay here: 225,408 distinct rows of 386,073.)

* `fg-frame-lend`: once the flow has built its frame, the source's cells that
  differ go into a log (address, source cell) and the source's storage is
  given back; `fg-frame-return` makes the source again from the frame's
  storage (a swap) and the log when the flow ends. What the flow reads of the
  source while it is lent -- `fg-pending`/`fg-nth-name` (a flex column's
  direction, a table's record pointer and row records in the tail) and
  `rd-table-blank-before` (the same) -- it reads of the frame, so the lend is
  taken only where none of those cells differ; never with a footnote (its
  costs read the source's margins), never for a log above an eighth of the
  model; a second page geometry takes the source back dense first
  (`fg-frame-unlend`).
* `fg-frame-keep`: each frame the flow builds hands its three cells a box
  (`fg-geo-keep`'s keys and values) to `fg-adjust`, which builds only the
  geometries the flow did not. `fg-adjust` reads the frame AFTER a second
  content walk the flow does not lay out on, so `fg-frame-keep` runs that walk
  on the frame, keeps its answer, and lays the frame out again unless the
  walk wrote nothing (`fg-delta-holds`: the frame is exactly the source plus
  the first log, before and after).
* The flow's facts: with no track to size and no footnote nothing writes
  them, so `fl-run` moves pj-run's facts in and back (`cells-swap`) where it
  copied them (`flCopy < FlRun`, 18.5 MB at 500 pages).

Guards: the BG oracle builds every handed geometry again in `fg-adjust`
(`fg-handed-oracle`) and keeps a dense source beside every lend
(`fl-lend-oracle`); either panics on any difference. Mutants
(data/d1734/mutants.txt, Go oracle driver on the split report, the single
table and `test/driver/render/page-groups.html`): the source made again
without the log -> "D1734 oracle: the source made again from the frame
differs" (2 of 3 inputs; page-groups takes no lend); the kept geometry
without the second content walk -> panics on all three; the facts not moved
back -> SURVIVED on those three and on four named-page documents with floats
(css-gcpm-3, css-page-3, css-writing-modes-4, css-logical-1): nothing after
the flow on them reads the projection's facts differently, so the swap back
is not observable there -- it is kept because a second round's flow reads
them. Byte-identity: the four-host inventory of D1734's commit, 1,834 inputs,
expect identical, VERDICT PASS (data/d1734/inventory-summary.json).

Memory (data/d1734/mem-1000.txt; Rust and Go drivers, lazy path, two
interleaved rounds, `/usr/bin/time -l`, load 25-47; every PDF the same):

| input | pages | Rust MB base -> D1734 | Go MB base -> D1734 | Rust instr. |
| --- | ---: | --- | --- | --- |
| single table | 919 | 833-996 -> 898-978 | 1,473-1,575 -> 1,379-1,385 (-9%) | 194.82 -> 194.35 G |
| split report | 947 | 1,397-1,407 -> 1,284-1,359 (-6%) | 2,164-2,327 -> 2,330-2,388 | 272.77 -> 270.00 G (-1.0%) |
| DSD ledger (lazy) | 919 | 980 -> 881-906 (-9%) | 1,486-1,553 -> 1,507-1,582 | 197.30 -> 196.67 G |
| book 96 | 675 | 263-328 -> 261-271 | 410-417 -> 409 | 33.38 -> 33.33 G |
| small doc | 1 | 7-8 -> 8 | 14 -> 14-15 | 0.14 = 0.14 G |

The Go phase harness (data/d1734/phases-*.txt, 500 pages, GOGC=10): the
rounds-done phase 536 -> 437 MB (the third frame build gone), the rounds'
own maximum unchanged (594 -> 599, within the harness's garbage: its sample
sits at the rounds' start, where the prelude's given-back text cache is still
counted), the run's peak the PRELUDE's (612 -> 589). That is the finding:
with the frame a delta, the binding peak is the prelude's -- the text cache's
records (`tcCopy`/`TcRecord`, 90 MB at 500 pages), the line runs and the model
-- which no change to the rounds can lower. CPU within noise; instructions
-0.2% to -1.0% (the third frame build gone).

### 18.2 D1735: the windowed round's oracle and its fallbacks

What a round laid out a window at a time needs is that a window's layout
reads, of the per-box layout arenas, only the rows of the boxes it carries in
and owns (D1715's sets). D1735 makes that a checked property of the
production flow on every document the windowed round would claim:

* `fl-poison-window`: from each window's first page (64 pages,
  `pw-pages`), and again after any frame build inside a window, every box the
  window plan releases before the page AHEAD of the window (`pw-released` at
  the window's first page less one) has its frame-model row, its facts row
  and its lines' heights overwritten with `pw-poison-cell`. The page of
  look-back is the oracle's first finding: with release at the window's first
  page, `bb bg-stream`'s `margins-late` and `margins-early-late` (170
  one-page sections, each `break-after: page`, named pages switching at 130)
  laid out otherwise -- a window's first page reads the box the forced break
  before it followed, whose last page is the page before the window. So a
  window carries one page of boxes behind it as well as D1715's straddling
  set (one page's boxes, ~1/64 of a window).
* `pj-flow-replay` (the BG oracle build, `rn-bg-oracle` 1): on the named-page
  flow over more than one window, with no footnote and one layout, the flow
  is laid out twice more from the settled round's inputs (the mutable ones
  copied): once as it is, once poisoned; their fragments, page fragments,
  page sizes and per-box page state must be equal, else a panic. So the
  rounds over windows have their oracle: a windowed round that gives those
  rows back computes what the whole-document round computed.
* `pw-reasons` names what the windowed round does not claim, each a fallback
  to today's whole-document round: 64 a footnote; 128 a document not on the
  named-page flow (`rd-printed-break`'s path, the general block flow); 256 a
  loop that may lay out more than one round (`pj-one-layout` 0: a float, a
  float shape, a page reference, a page float, varying geometry). Reason 8
  (a table, flex or grid crossing a window) is no fallback: an automatic
  table is sized from D1723's fold and a flex or grid container from
  D1732/D1733's (section 17); it only names where a windowed round calls a
  fold.

The oracle's own mutant: poisoning the boxes released 80 pages AHEAD of each
window (boxes the window still lays out) panics on the 500-page single table
(a poisoned height reached an index); the real plan's poison passes it and
the split report (data/d1734/mutants.txt). THE SWEEP (oracle Go driver, every
tracked test input, `docs/research/data/d1715/sweep.sh`, run before the claim
was narrowed to the class above, so the replay ran on every named-page
document over a window, footnotes and extra rounds included): 1,527 inputs,
0 panics (data/d1734/sweep.txt) -- the corpus is small documents (D1715: 9 of
1,526 span more than one window), which is why the stress inputs of
`bb bg-stream`, not the corpus, found the look-back.

### 18.3 D1736: memory a page, CPU, and 50,000 pages

Base = main ec7f210c3, new = the three slices (D1735 changes no production
byte, so new is D1734's memory); Rust and Go drivers, `--stage=render`, lazy
path (`NOME_RENDER_LAZY=1`), `/usr/bin/time -l` peak footprint and CPU
(user+sys), ONE run each base and new at 1,977 pages and above, interleaved
(data/d1734/mem-d1736.txt; the 919-page points are 18.1's two rounds); load
25-47 throughout, so CPU differences under ~5% are noise. Every PDF the same
bytes base and new.

| input | pages | Rust MB base -> new (a page) | Go MB base -> new | Rust CPU s | Rust instr. |
| --- | ---: | --- | --- | --- | --- |
| single table (eager) | 919 | 833-996 -> 898-978 | 1,473-1,575 -> 1,379-1,385 | 14.49 -> 14.56 | 194.82 -> 194.35 G |
| single table | 1,977 | 1,758 -> 1,759 (0.89) | 2,879 -> 2,675 | 30.45 -> 29.44 | 394.90 -> 393.32 G |
| single table | 4,639 | 4,057 -> 3,697 (0.80) | 6,880 -> 6,888 | 72.49 -> 76.32 | 1,002.33 -> 1,001.85 G |
| single table (`--pages 10000`) | 10,724 | 8,392 -> 6,739 (0.63) | -- (above the 12 GB run cap) | 186.53 -> 182.32 | 2,474.03 -> 2,464.67 G |
| split report (eager) | 947 | 1,397-1,407 -> 1,284-1,359 | 2,164-2,327 -> 2,330-2,388 | 22.13 -> 19.60 | 272.77 -> 270.00 G |
| split report | 1,892 | 2,501 -> 2,396 (1.27) | 4,243 -> 4,166 | 38.27 -> 38.21 | 542.20 -> 539.64 G |
| split report | 4,727 | 6,118 -> 5,729 (1.21) | -- | 97.00 -> 103.27 | 1,366.51 -> 1,358.66 G |
| DSD ledger (lazy) | 919 | 980 -> 881-906 | 1,486-1,553 -> 1,507-1,582 | 14.38 -> 14.51 | 197.30 -> 196.67 G |
| DSD ledger | 1,977 | 1,737 -> 1,650 (0.83) | 2,879 -> 2,905 | 30.71 -> 29.55 | 399.15 -> 397.03 G |
| DSD ledger | 4,639 | 4,056 -> 3,556 (0.77) | 6,728 -> 6,743 | 73.58 -> 73.74 | 1,015.05 -> 1,011.23 G |
| book 24 | 170 | 88 -> 82 | 114 -> 115 | 0.66 -> 0.61 | 8.49 -> 8.46 G |
| book 96 | 675 | 263-328 -> 261-271 | 410-417 -> 409 | 2.71 -> 2.54 | 33.38 -> 33.33 G |
| small docs (3) | 1 | 7-8 -> 7-8 | 14-15 -> 14-15 | 0.01-0.02 | 0.10-0.14 G, equal |

The lazy GENERATOR (`--shadow expander`) still renders 2 pages through the
driver (16) and is left out; the DSD ledger is the lazy input.

**Marginal memory a page** (Rust): single table between 1,977 and 4,639
pages 0.864 -> 0.728 MB a page, between 4,639 and 10,724 pages 0.712 ->
0.500; DSD ledger (1,977-4,639) 0.871 -> 0.716; split report (1,892-4,727)
1.320 -> 1.175. At 10,724 pages the run is 20% lower (8.4 -> 6.7 GB). The drop
grows with the document because what D1734 gives back -- a frame model and a
third frame build -- is per box, while the binding peak at the small end is
the prelude's (18.1). Go's marginal moves within its noise (one run, GOGC 25:
its footprint carries the transients' garbage). TARGET ~0.1 MB a page: NOT
MET -- 0.50 at the large end, 5x above it. CPU within noise; Rust instructions -0.05% to -0.5%, Go
-0.6% to -1.1%.

**The 50,000-page projection** (Rust, the single table). Linear from the two
LARGEST points (4,639 and 10,724 pages, the ones nearest 50,000): eager ~26 GB
(6,739 + 0.500 x 39,276 MB; base ~36 GB) -- UNDER a 32 GB machine, with ~6 GB
to spare, for the first time. Linear from 1,977 and 4,639 pages (16's method):
~37 GB (base ~43). The marginal falls as the document grows on both builds
(base 0.864 -> 0.712, new 0.728 -> 0.500), so the second is the pessimistic
bound; a 20,000-page run (est. ~11 GB) would settle it and was not made here
(one Rust run at 10,724 pages is ~3 CPU minutes and 6.7 GB; two builds of
20,000 pages were outside this round's machine budget). The lazy DSD ledger
tracked the single table within 2% at every measured size (0.716 against
0.728 marginal at 1,977-4,639; not run at 10,000), so ~26-36 GB too: it is not
lower than eager because its tree is in the node arena until windows cut it.
Go: ~1.5 MB a page at 4,639 pages, ~75 GB at 50,000 -- Go's footprint carries
the transients' garbage (GOGC 25). What binds,
per page, now (Go proportions at 500 pages, 18.1's profiles): the input
(DOM, packed styles, boxes, facts, used lengths: ~0.25 MB in Go, the floor),
the layout model (~0.2), the prelude's text cache records (~0.18, live only
through the prelude) and line runs (~0.08-0.14), emission's paint rows and
table model (~0.2); none of them is windowed (18.0).

### 18.4 What is left, in order (each byte-identical, each under 18.2's oracle)

1. **The text pass a window at a time** (L): the prelude's second pass (after
   the column widths) breaking only the paragraphs the window lays out, its
   cache records given back behind it -- the prelude is now the run's peak
   (18.1), and the text cache's records are its largest item.
2. **Window-local numbering of the layout model, facts and line records** (L+):
   the plan's carried and own sets as the map, every per-box reader of the
   layout indexing the window's arena; 18.2's oracle is its check.
3. **Speculative emission inside the round** (M-L, SPEC 2.2.1's rules: a
   window's pages emitted once the round's state for them is final, held when
   reason 2 or 4 applies), then **paint inputs a window** (M): emission's paint
   rows, lattices and the table painter's model by window.
4. **The general block flow** (reason 128): the same for `rd-printed-break`.

## 19. BG2b-4b: the text pass a window at a time -- the prelude's last pass keeps no record, the cache's rows slotted, and 30,312 pages measured (D1743, D1744)

### 19.0 What "a window at a time" came to, said first

The ask (18.4's step 1): text-cache records produced for a window's boxes
just before the window is laid out and released once its pages are behind,
instead of all filled in the prelude; every whole-document prelude reader of
the cache enumerated and either moved to per-window, replaced by a
per-document summary, or named as a fallback.

Enumerating the readers first settled what the window needs. A RECORD (the
paragraph's bands, heights, runs, glyph table, atomics, links, text rows and
rectangles, copied into `tdata` behind its `tc` row) has exactly one reader:
the NEXT text pass, which replays a paragraph whose key holds instead of
breaking it (`tc-replay`, `tc-reuse-geometry`, the refit's replay). Nothing
in the round, after it or in emission reads a record. And in the class the
windowed round claims (the named-page flow, no footnote, one layout), the
cache is already given back before the round (D1716) -- so the set of records
a window needs is EMPTY. What made the records the prelude's largest item
(`tc-record`, ~0.2 MB a page, 18.1) was the prelude's own last pass: the one
after the column widths broke every cell of the table (D1643) and recorded
each for a next pass that, in this class, never comes; and the cache's `tc`
table, a row of 26 cells for EVERY box up to the highest one recorded, so one
record of a box numbered near the end held a row for each box of the
document. Neither needs windowing: the last pass need not record, and the
table need not be dense.

What the text pass hands the rounds is not its cache but its ARENAS -- every
box's line index (`lines`), line heights, text row (`texts`), runs, glyph
table, atomics and intrinsic sizes -- and those are whole-document for
readers that are not the text pass's to change: the prelude's folds (the
intrinsic sizes up the tree, `in-fill-c`; the table pass, `tl-widths`;
`rd-stretch-tables`), the round (heights, line index and intrinsic sizes of
the boxes it lays out), `fg-bands` after the loop, and EMISSION, which draws
every page's runs once the loop is done. Producing those a window at a time
needs a window's pages emitted inside the round (18.4 (3), speculative
emission, SPEC 2.2.1's rules) -- that is the prerequisite, and the round's
half of it is now checked: the windowed round's oracle poisons a released
box's line index, text row and intrinsic sizes too (19.1), and the round lays
out every page alike.

| reader of the text cache | where | the windowed class | handled |
| --- | --- | --- | --- |
| the first pass (`tp-text-pass-defer`) | prelude, with a table | records the paragraphs outside cells; reads the snapshot | kept: its records are the last pass's replay inputs; rows slotted |
| the orthogonal pass (`rd-ortho-widths` > 0) | prelude, before the tables | records; the last pass replays | kept |
| the pass after the column widths (`moved` loop, first pass) | prelude | the LAST pass | `tp-text-pass-final`: replays, records nothing, forgets an old record, gives the cache back when it ends |
| the shrink loop's later passes, the settled-shrink and stretched-atomic passes | prelude | only with an atomic inline, an absolutely positioned, fixed or floating box | named: `pj-text-final-ok` does not take the guess there |
| a round's pass (bands or page references moved) | rounds | only past one layout (a float, float shape, page float, page reference, footnote, varying geometry) | named: `pw-reasons` 256 / 64; D1716's `pj-one-layout` |
| `tp-refit`, the page-local fit, `tp-pack-text`, the mode 2/3 passes | rounds, flow 0 | not the named-page flow | named: `pw-reasons` 128 |
| the snapshot (`tsnap`, 6 cells a box) | each pass's end, read by the next | the last pass's had no reader | not taken by the last pass; given back |
| the job plan (`tp-lift-plan`, PP4) | each pass | reads which paragraphs replay | per pass, unchanged |
| the counters (`tstat`) | `pj-info` | broken, replayed, forgotten | a per-document summary already: kept, `tc-unrecord` counts a paragraph broken as `tc-record` did |

### 19.1 D1743: the last pass keeps nothing, the rows are slotted

* `pj-text-final-ok` (projloop): the named-page flow; no float shape, page
  reference, footnote or varying geometry (what `pj-one-layout` asks before
  the passes); no float (`bm-float`), no atomic inline (outer inline, inner
  not flow: the boxes `rd-shrink-inline-blocks`, `rd-settle-shrunk` and
  `rd-stretch-atomic` act on), no absolutely positioned or fixed box
  (`pj-abs-widths`' lists), no page float (`us-float-reference` unused) --
  every pass the prelude runs after the column widths is run for one of
  those, so then the first pass of the `moved` loop is the prelude's last, and
  the loop lays out one round with the cache given back.
* `tp-text-pass-final` (textpass): `tp-text-pass-inc` with the cache kept
  (`reuse` 1) and `record` 0 through `tp-text-pass-lift` to
  `tp-paragraph-kept`: a paragraph whose key holds is replayed, every other
  broken -- the same walk, the same glyph-table cut -- and no record made; an
  old record of it is forgotten and the paragraph counted broken
  (`tc-unrecord`). At its end the cache (records, index, taint, snapshot) is
  released, where it waited for `pj-one-layout`. Its arenas are the
  recording pass's cell for cell.
* THE ROWS ARE SLOTTED: `tc` is `[n][n index cells][rows]`, a row only for a
  box ever recorded (`tc-row-at`, `tc-row`, `tc-put`; the index grows to
  twice its size at least when a box past it is recorded, the rows moved
  behind it). Every cell `tc-at` answers is the dense table's. Every
  document, every flow.
* A GUESS THAT MISSES costs time, never bytes: a pass after a foreseen last
  one finds no snapshot, forgets the cache and breaks again what it would have
  replayed. `pj-info` counts such passes (`pj-text-final-missed`, and
  `pj-text-final` whether the guess was taken); the BG oracle panics on one
  ("D1743 oracle: a text pass ran after the one foreseen as the prelude's
  last"), and `bb bg-stream` holds two new inputs to it: `final-plain` (named
  pages over a 400-row table; the guess must be taken, `text-final=1`) and
  `final-atomic` (the same rows, each description in an inline-block, whose
  shrink-to-fit width moves once the columns are solved, so a shrink pass
  follows; the guess must not be taken).
* THE ORACLE EXTENDED (`fl-poison-window`, `pj-flow-replay`): a released box's
  line index (both cells), text row (12 cells) and intrinsic sizes (2) are
  poisoned beside its frame-model row, facts and line heights; the heights go
  first, while the index still says where they are, and a box already
  poisoned is passed by. The replay copies `lines`, `intr` and `texts` (the
  flow's `lines`, `intr` and `texts` are now mutable parameters).

Guards (data/d1743/mutants.txt, the Go oracle driver, lazy path): the guess
taken with an atomic inline (`pj-text-final-ok`'s atomic test dropped) ->
"D1743 oracle: a text pass ran after the one foreseen as the prelude's last"
on `final-atomic`, `final-plain` unchanged; the oracle's "missed" test asked
of "taken" instead -> panics on `final-plain` and the 449-page single table,
passes `final-atomic` (the guess is taken exactly where it should be);
poisoning ONLY the new rows of the boxes released 80 pages AHEAD of each
window (boxes the window still lays out): the line index alone panics on the
split report ("D1735 oracle: a window laid out with its released boxes
poisoned places otherwise") and runs the 449-page single table past the
300 s cap (a live box's poisoned line count); the intrinsic sizes alone and
the text row alone SURVIVE on both -- the flow reads neither of a box it lays
out on these documents (the tables are sized in the prelude, the runs drawn
by emission), so those two poisons guard against a future reader only, and
say so. Unit mutants (`mutunit.sh`): the index growth dropping the old index
cells -> `test-compacting-keeps-what-a-replay-writes` fails; `tc-unrecord`
forgetting and counting nothing -> the slotted rows' law fails.
The slotted rows' law (`textcachetest`): boxes 2, 900 and 5000 recorded in
that order grow the index twice, each answers its own cells after, a box
never recorded answers nought, a row made before two growths replays its own
heights, `tc-unrecord` forgets and counts, and the arena is an index and four
rows, not 5,001 rows.

Byte-identity: every PDF base and new the same bytes in every measured run
(19.2); the four-host inventory (every tracked test input, 200 small
documents, books, SVG invoices) on D1743's tree against main 672abbf2f: 1,834
inputs byte-identical, the four hosts agreeing on every PDF, VERDICT PASS
(data/d1743/inventory-summary.json), and again on the tree rebased on
ad9cd5f89 (run 49717046707: 1,834 identical, VERDICT PASS,
data/d1743/inventory-summary-rebased.json) and on the final tree rebased
on b50245010 (run 49727879377, inventory-summary-final.json); the oracle sweep over every tracked test input
(data/d1743/sweep.txt, the D1715 script, the Go oracle driver: the
extended poison, the D1743 refusal, D1735's replay): 1,527 inputs, 0 panics.

### 19.2 D1744: memory a page, CPU, and 50,000 pages

Base = main 801a5e638 (D1736), new = D1743 on it; Rust and Go drivers,
`--stage=render`, lazy path, `/usr/bin/time -l` peak footprint and CPU
(user+sys), base and new interleaved, one run each unless a range is given
(data/d1743/mem.txt; load 6-26). Every PDF base and new the same bytes. Two
more numbers, because the footprint alone misled here: the RUST LIVE-HEAP
PEAK (the Rust driver rebuilt with a counting global allocator,
data/d1743/peakalloc.rs: the most bytes ever allocated and not freed --
deterministic, run to run the same to the byte) and the GO PHASE MAXIMA (18.1's
harness, live heap, GOGC=10).

| input | pages | Rust footprint MB base -> new | Rust live-heap peak MB | Go footprint MB | Rust CPU s | Rust instr. |
| --- | ---: | --- | --- | --- | --- | --- |
| single table | 449 | 454 -> 419 | 635 -> 600 (-5%) | 1,222 -> 1,013 (-17%) | 6.59 -> 6.61 | 95.53 -> 95.45 G |
| single table | 1,977 | 1,586-1,806 -> 1,690-2,014 (3 runs each) | 2,322 -> 2,196 (-5%) | 3,815 -> 3,571 (-6%) | 24.41 -> 24.07 | 360.05 -> 357.54 G |
| single table | 4,639 | 3,590-4,029 -> 3,980-4,324 (3 runs each) | 5,218 -> 4,733 (-9%) | 9,670 -> 8,169 (-16%) | 57.92 -> 57.91 | 824.53 -> 820.30 G |
| single table | 10,724 | 7,327 -> 7,754 | 10,429 -> 9,439 (-9.5%) | -- (above the run cap) | 138.07 -> 136.41 | 1,674.77 -> 1,658.28 G |
| single table (`--pages 20000`) | 30,312 | -- -> 15,129 (base not run: above the run cap) | -- -> 18,877 | -- | -- -> 316.67 | -- -> 3,566.19 G |
| DSD ledger (lazy) | 4,639 | 3,623 -> 4,192 | (the single table's) | 9,670 -> 7,905 (-18%) | 57.57 -> 59.42 | 834.18 -> 830.19 G |
| DSD ledger (lazy) | 10,724 | 7,310 -> 7,271 | 10,429 -> 9,439 (-9.5%) | -- | 142.85 -> 130.61 | 1,701.14 -> 1,680.92 G |
| split report | 449 | 626 -> 551 | -- | 1,453 -> 1,388 | 9.12 -> 9.03 | 134.40 -> 134.13 G |
| split report | 4,727 | 5,881-6,180 -> 6,082-6,341 (2 runs) | 8,566 -> 7,801 (-9%) | -- | 95.37 -> 97.26 | 1,360.23 -> 1,347.43 G |
| book 24 | 170 | 77 -> 84 | -- | 182 -> 208 | 0.60 -> 0.60 | 8.49 = 8.49 G |
| book 96 | 675 | 274 -> 263 | -- | 588 -> 617 | 2.41 -> 2.37 (3 rounds: 2.33-2.47 both) | 33.27 -> 33.23 G |
| small docs (3; 40 more for CPU) | 1 | 6-7 -> 6-7 | -- | 21-24 -> 21-24 | 0.40 s for 40, equal (3 rounds) | 0.12-0.15 G, equal |

The Go phase maxima (MB; GOGC=10, live heap incl. at most 10% garbage):

| phase | 449 pp base -> new | 1,977 pp base -> new |
| --- | --- | --- |
| `pj-run`'s prelude | 607 -> 486 (-20%) | 2,154 -> 1,791 (-17%) |
| the rounds | 594 -> 508 | 2,170 -> 1,874 (-14%) |
| emission | 486 -> 486 | 1,804 -> 1,716 |
| the run | 607 -> 508 (-16%) | 2,170 -> 1,874 (-14%) |

**What moved.** The records and the dense `tc` table are gone from the
prelude: Go's prelude -17% to -20%, the Rust live-heap peak -5% to -9.5%
(-990 MB at 10,724 pages), and the run's peak is now set AFTER the prelude
-- in Go by the rounds (1,874 MB at 1,977 pages, the prelude 1,791,
emission 1,716), in Rust by the same stretch (the counting allocator's log of
large allocations, data/d1743/rust-large-5k.txt: base's peak is reached
during the last prelude pass as the records' arena doubles to 456 MB; new's
at the round and emission, ~4,420 MB live plus a 256 MB arena doubling, the
same in both builds). **What did not.** Rust's FOOTPRINT on macOS moved within
-2% to +15% either way at the same live heap -- the DSD ledger at 10,724 pages
(the single table's PDF and memory, byte for byte) 7,310 -> 7,271 where the
single table 7,327 -> 7,754, three runs of one binary at 1,977 pages
1,586-1,806 -- because macOS's footprint counts touched pages and the
allocator's placement of a late doubling arena (copied or grown in place,
the log's `moved` flag differs run to run) changes it by a few hundred MB;
with `MallocLargeCache=0` the 4,639-page gap is 3,485 -> 3,656. The
footprint is not the gain's measure on this machine; the live heap and Go's
phases are, and say the change gave back what it was built to.

CPU within noise (load 6-26): Rust instructions -0.0% to -1.0%, Go -0.4% to
-1.1% (no record copied in the last pass); small documents and books equal.

**The 50,000-page projection** (Rust, the single table; new only at
30,312 pages: base's run there would be above the run cap, ~16 GB). `--pages
20000` lays out 30,312 pages (`financial.py`'s calibration stops at 9,587
pages and undercounts past it); the run took 316.7 s of CPU (10.4 ms, 0.118 G
instructions a page) and 15,129 MB at its peak. Linear from the two largest
points (10,724 and 30,312 pages): footprint marginal 0.377 MB a page (0.401
from the DSD ledger's 10,724-page point), so EAGER 50,000 PAGES ~22.5-23 GB;
the live heap's marginal 0.482 MB a page (18,877 MB at 30,312), ~28.4 GB of
allocation, of which the footprint touches less. The marginal falls as the
document grows (footprint 0.51-0.62 between 4,639 and 10,724 pages, 0.38-0.40
between 10,724 and 30,312; the live heap 0.773 -> 0.482) -- D1736's question
answered: its pessimistic ~37 GB bound does not hold, its ~26 GB from the
two largest points was the right side, and the projection is now ~23 GB on a
32 GB machine. The lazy DSD ledger tracks the single table within the
footprint's noise at every size (the same PDF and the same live heap), so the
lazy form projects the same. TARGET ~0.1 MB a page: NOT MET (0.38 at the
large end).

**What sets the peak now** (Go's profiles at 1,977 pages, MB at the rounds'
peak): the layout model (`td-new`, ~395, 0.20 MB a page), the input (DOM,
packed styles, used lengths, display, style sharing, boxes, facts: ~450,
0.23 a page, the floor), the text pass's arenas (line runs `tp-para-runs`
~150-260, texts ~55, line metrics ~50-90: ~0.15 a page), and the flow's own
fragments and frame cells. None of them is windowed; the text pass's arenas are
read whole by emission after the loop (19.0).

### 19.3 What is left, in order

1. **Speculative emission inside the round** (18.4 (3); M-L): a window's
   pages emitted once the round's state for them is final, so the text pass's
   arenas (lines, heights, texts, runs, glyph table) can be made a window at a
   time and given back behind it -- the round side is checked (19.1's poison);
   emission's side is the step. Then paint inputs a window.
2. **Window-local numbering of the layout model, facts and line records**
   (18.4 (2); L+): the model is the largest single arena at the rounds' peak.
3. **Reserve the arenas that grow in the round** where their size is known
   from the plan, so a doubling copy of a ~1 GB arena (the Rust footprint's
   run-to-run swing, 19.2) is not a transient as large as a step's gain.
4. **The general block flow** (reason 128) and the guess's fallbacks (an
   atomic inline, an absolutely positioned or floating box after the column
   widths: the shrink passes there could keep records for the boxes they will
   break again only).

## 20. BG2b-4b: why speculative emission inside the round would raise the peak today, and the three whole-document transients it would have sat on, given back (D1750, D1751)

### 20.0 What the ask came to, said first

The ask (19.3 (1)): emit each window's pages inside the round, for the
windowed class (named-page flow, one layout, no footnote), as soon as the
window is laid out, and give back the window's text-pass arenas and paint
inputs behind it. Measured first, with the D1744 counting allocator given
PHASE MARKS (data/d1750/peakphase.rs, rmarks.py: the most bytes live between
two marks at `pj-run`'s entry, the rounds, the flow's first frame, the loop's
end, every post-loop pass, emission's entry and each paint-input builder),
the run's highest point was not where an in-round emission could lower it:

| phase (Rust live heap, single table, 1,977 pages, main 86b60058a; data/d1750/rust-phases-single2000-base.txt) | most live, MB |
| --- | ---: |
| before `pj-run` | 1,576 |
| the prelude (text passes) | 1,975 |
| **the flow's first frame (`fg-frame-keep` .. `fg-frame-lend`)** | **2,209** |
| the rest of the flow | 1,859 |
| after the loop (placements, windows, margin boxes) | 2,031 |
| emission, `tp-paint-inputs` (the table painter) | 2,112 |
| emission, `pf-box-rows` and the group loop | 1,948 |
| emission, the pages and the file | 1,876 |

THE PEAK WAS SET BEFORE THE FIRST PAGE EXISTED: the flow's first frame was a
whole copy of the source model (69 cells a box, 468 MB here) made while the
source -- with its own growth slack, 578 MB of allocation -- was still held,
until the lend gave the source back. No page can be emitted before the frame
it is laid out on exists, so no amount of in-round emission lowers a peak
set there. And the next two (emission's 2,112 and 1,948) were transients of
whole-document paint-input builders -- the very work an in-round emission
would put ON TOP of the round's live set (1,631-1,859 MB through the flow).
Speculative emission built today would raise the run's peak (D1638's and
D1717's finding, now with its owners named). So this round builds the
prerequisite -- those three transients given back, byte-identical -- and
names, from every post-loop reader of the text pass's arenas, what else stands
between a window and its emission inside the round (20.2).

### 20.1 D1750: three whole-document transients given back

* **The frame built in place of the source** (`nome.flowpage`). Where the
  flow lends the source (its first frame: `lendable`, no footnote, no window
  plan), the source is kept as a SNAPSHOT (`fg-snap`): each `bm-stride` row
  as the fields that differ from the row before it -- a mask of 30 fields a
  cell, then their values -- the cells past the last row as they are, sized
  by one pass and written exactly by a second. On the financial table it is
  112 MB for a 468 MB model (24%). The source's storage is given back, the
  source made dense again from the snapshot into the frame's own exact
  arena (`fg-snap-dense`), and the frame built over it: `fg-restore-self`
  (`fg-restore` without its copy -- it reads of the source only box b's own
  row while writing box b's row, so the box's seven source cells, its sizes,
  edges and border-box flags, are read before any of the row is written)
  then `fg-layout-restored` (the rest of `fg-layout-model`, which reads no
  source). Every question the copy answered is answered from the snapshot:
  the keep's delta and hold test (`fg-snap-delta`, `fg-snap-holds`), the
  lend's log of the source's cells -- taken in the keep's own delta pass
  (`which` 2) where the frame held -- and the source dense again where the
  lend is refused (`fg-frame-lend-snap`) or a frame must be laid out once
  more. The BG oracle keeps a dense copy of the source taken BEFORE the
  snapshot and compares the source made again with it, lent (at the flow's
  end, D1734's `fl-lend-oracle`) or refused (at once).
* **The table painter without a copy of the border arena**
  (`nome.tablepaint`). `tp-paint-inputs` copied the whole border arena (20
  cells a box) before its walk, for `tp-page-edges` to read a winning
  box's side space and colour as they were. The walk writes only WIDTH cells
  (field 0: a silenced box's four sides, a collapsed table's rule pointer)
  and appends past the arena's end, so a space or colour cell below the
  length the walk began with is the one it began with; `tp-orig-side` reads
  `bs-cell` bounded by that length. 331 MB of transient at 1,977 pages.
* **`pf-box-rows` without the arena of every unit's rows** (`nome.paintfill`).
  Run here (no executor registered: the CLI drivers), each unit's
  background, border and radii rows are appended to the three arenas as the
  unit is made (`pf-rows-take`), the same concatenation `recs` gave; with an
  executor the jobs' `recs` are read as before.

Guards. Laws (`flowpagetest`): the snapshot made dense is the source, rows
and tail; its delta (both directions and both at once), count and pairs, and
its hold test equal `fg-delta`/`fg-delta-holds` over the dense source on four
frames (a row's cells, every mask edge of a row -- fields 0, 29, 30, 59, 60
and the last -- a tail cell, none), past an eighth of the cells, and at a
length that differs; the frame built in place is the copy-built frame cell
for cell, with the same kept geometry, for a box whose `auto` border-box
width the source assigned and whose source start edge (8) differs from the
raw one (5): 70 inside 8 and 5 is an 83 border box, 73 inside the frame's 5
and 5; the lend from the snapshot answers `fg-frame-lend`'s answer, log and
source left, with the keep's log and with its own. Mutants (data/d1750/
mutants.txt): ten on the laws, all RED but one equivalent (the mask index
`(f+1)/30` at a reload, which happens only where `f` is a multiple of 30);
three on the driver over the 449-page single table and four table
documents: the border colour read from the wrong box -> RED (bytes, two
inputs), the box rows' border and radii appends swapped -> RED (panic, all
five), the frame built over nothing -> RED (panic on the named-page
document; the others take no lend). One survivor explained: the edge's
SPACE read from the width cell gives the same bytes on those inputs (a
nonzero space that is not `bg-none` paints as sRGB).

### 20.2 Every post-loop reader of the text pass's arenas, and what an in-round emission needs of each

The arenas: `lines` (2 cells a box), `heights`, `texts` (12 cells a box),
`runs` (glyph runs, decorations, upright flags, math), `atomics`, `intr`.

| reader | where | reads | a window at a time needs |
| --- | --- | --- | --- |
| `fg-windows` / `rd-line-windows` | post-loop | lines, heights | the page-incremental form exists (BG1b, `rd-line-windows-whole` the oracle): run per window |
| `rd-place-atomics-wm`, `rd-inline-blocks` | post-loop | atomics, lines, intr, heights, windows | per window over the window's placements (their order is placement order) |
| `rd-statics`, `rd-fixed`, `rd-absolute-paged` | post-loop | lines, intr, heights | not in the windowed class (`pj-text-final-ok` refuses an absolute or fixed box) |
| `ir-image-place` | post-loop | windows | per window |
| `mg-pass` (margin boxes) | post-loop | its own text pass; `uni` | needs the FINAL PAGE COUNT where a margin box names `counter(pages)` -- the financial report's "Page X of Y" -- so a page's content stream (margin boxes are drawn after the page's own commands, D1110) is final only after the last page is laid out |
| `tp-plain-clusters` | post-loop | texts, runs -> `uni` | a fold in BOX order over every box (the ToUnicode clusters); per window it must keep box order, or be a set ordered at the end |
| `ep-table-paint-inputs` (`ep-ellipsis-steps`, `db-index`) | emission | texts | whole-document paint arenas, dense by box (D1726): window-local numbering or slotted rows first |
| `ep-tape-window` | emission, a 64-page window at a time already | texts, runs, windows, placed, frags | nothing more: it is already a window's |
| `ef-raster-pages`, `ef-svg-pages` | emission (PNG, SVG output) | texts, runs | as `ep-tape-window` |
| `ef-file-early` | emission, after the pages | none of them (fonts from the tapes' `keeps`, `uni`) | none |
| `Engine.Project` / `Projection` (every host) | API | texts, runs held in the projection | `Emit` may emit a projection any number of times (SPEC 8), so only `Render` (project and emit in one call) can give them back during the round |
| `pj-flow-replay` | BG oracle only | lines, intr, texts | the oracle's own copies |

So, for the class this was meant to serve, an in-round emission can finish
no page before the last one is laid out wherever a margin box counts pages;
what it could do there is paint each window into a held, compact form and
finish the streams at the end -- which holds tapes or operator bytes in
place of the arenas they were made of, and is only a gain once paint inputs
are a window's too (D1726's numbering). That is the design the next slice
must start from; this one makes sure it would not sit on a whole-document
spike.

### 20.3 D1751: memory a page, CPU, and 50,000 pages

Base = main 86b60058a, new = D1750 on it; the Rust driver with the counting
allocator and phase marks (its live-heap peak is deterministic, run to run the
same to the byte; footprint and CPU from `/usr/bin/time -l`), the Go driver for
footprint and CPU, the D1715 Go phase harness (GOGC=10) at 1,977 pages; base
and new interleaved, one run each, load 5-19 (data/d1750/mem.txt). Every PDF
base and new the same bytes, Rust and Go.

| input | pages | Rust live peak MB base -> new | new peak's phase | Rust footprint MB | Rust CPU s | Rust instr. |
| --- | ---: | --- | --- | --- | --- | --- |
| single table | 1,977 | 2,209 -> 2,031 (-8.0%) | after the loop (margin boxes) | 1,690 -> 1,420 | 25.43 -> 25.89 | 359.32 -> 367.12 G (+2.2%) |
| DSD ledger (lazy) | 1,977 | 2,209 -> 2,032 (-8.0%) | after the loop | 1,604 -> 1,461 | 26.64 -> 27.21 | 364.06 -> 372.43 G |
| split report | 1,892 | 3,329 -> 2,938 (-11.7%) | the prelude | 2,465 -> 2,140 | 37.99 -> 39.46 | 537.71 -> 550.13 G (+2.3%) |
| single table | 4,639 | 4,765 -> 4,469 (-6.2%) | after the loop | 4,011 -> 3,632 | 62.12 -> 60.48 | 821.41 -> 839.51 G (+2.2%) |
| DSD ledger (lazy) | 4,639 | 4,765 -> 4,470 (-6.2%) | after the loop | 4,194 -> 3,463 | 59.94 -> 59.55 | 833.92 -> 853.68 G |
| split report | 4,727 | 7,853 -> 6,995 (-10.9%) | after the loop | 6,173 -> 5,618 | 97.32 -> 99.31 | 1,354.58 -> 1,385.01 G (+2.2%) |
| single table | 10,724 | 9,501 -> 8,883 (-6.5%) | after the loop | 7,612 -> 7,345 | 127.21 -> 122.86 | 1,645.20 -> 1,682.21 G (+2.2%) |
| DSD ledger (lazy) | 10,724 | 9,501 -> 8,885 (-6.5%) | after the loop | 7,270 -> 6,973 | 124.52 -> 128.07 | 1,669.48 -> 1,706.13 G |
| single table (`--pages 20000`) | 30,312 | (D1744: 18,877) -> 17,574 (-6.9%) | after the loop | (15,129) -> 14,133 | (316.7) -> 274.33 | (3,566.19) -> 3,536.23 G |
| book 24 | 170 | 89.5 = 89.5 | the loop's end | 82 -> 72 | 0.63 -> 0.62 | 8.55 -> 8.50 G |
| book 96 | 675 | 368.4 = 368.4 | the loop's end | 276 -> 267 | 2.59 -> 2.83 (load) | 33.36 -> 33.37 G |
| small documents (40) | 1 | -- | -- | -- | 0.67-0.80 -> 0.66-0.79 (3 rounds) | -- |

Go: the single table at 1,977 pages 3,753 -> 3,548 MB footprint, 45.20 ->
47.41 s, 682.71 -> 692.67 G instructions (+1.5%); its phase maxima (live, MB)
pj-run's prelude 1,829 -> 1,794, the rounds 1,854 -> 1,806, emission 1,836 ->
1,710, the run 1,854 -> 1,806 (-2.6%: Go's 20 ms sampler sees the frame
copy's moment less than the counting allocator does, and its emission falls
7%); books equal within GC noise (book 24 178 -> 185, book 96 620 -> 634),
instructions equal. The split report at `--pages 10000` (about 9,500 pages)
was not run: its base projects to ~15.5 GB live, at this round's ~16 GB run
budget. The 30,312-page base is D1744's run of the same code (its new arm,
main 32a100fa2; D1746/D1747 changed no byte of the financial documents at the
sizes measured here), not rerun.

**What sets the peak now.** On the financial documents the run's highest
point moved from the flow's first frame to the passes after the loop -- the
placements, line windows, inline blocks, images and the margin-box pass grow
the live set by ~0.09 MB a page over the loop's end (1,843 -> 2,031 MB at
1,977 pages) -- and the split report's to its prelude's text passes. And
FOUR PEAKS ARE NOW OF A HEIGHT at 1,977 pages: after the loop 2,031, the
table painter 1,984, the prelude 1,975, `pf-box-rows` and the group loop
1,948 -- within 4% of each other; lowering any one alone moves the run's
peak a few percent at most. The marginal: Rust live heap 0.444 MB a page
between 10,724 and 30,312 pages (D1744: 0.482), footprint 0.347 (0.38-0.40).

**The 50,000-page projection** (Rust, the single table, linear through the
two largest points): live heap 17,574 + 0.444 x 19,688 = **~26.3 GB** (D1744
~28.4), footprint 14,133 + 0.347 x 19,688 = **~21.0 GB** (D1744 ~22.5-23) --
on a 32 GB machine with ~11 GB to spare. The lazy DSD ledger has the single
table's live heap within 3 MB at every size measured, so the lazy form
projects the same. TARGET ~0.1 MB a page: NOT MET (0.35-0.44).

### 20.4 What is left, in order

1. **The four peaks of a height together** (M): the passes after the loop
   (line windows, inline blocks, images, margin boxes: their arenas pushed
   whole), the table painter's remaining 204 MB (its slotted model and
   `tg-build`), the prelude's text passes, and the paint rows' own doubling
   (`pf-box-rows`' three arenas grown unit by unit; reserve them from the box
   count, 19.3 (3)). Each is a few percent alone; together ~12-15%.
2. **Speculative emission inside the round** (L), from 20.2: paint each
   window into a compact held form (tapes or operator bytes) and finish the
   streams once the page count is known; `tp-plain-clusters` as an
   order-keeping fold; only through `Render`. It lowers the peak only with
   (3).
3. **Paint inputs and the layout model numbered by window** (L+, D1726,
   19.3 (2)).
4. **The general block flow** (reason 128) and the guess's fallbacks (19.3
   (4)).

## 21. BG2b-4b: the compact held-page form -- a page's stream deflated as far as no later byte can change it, finished once `counter(pages)` is known (D1761, design spike)

### 21.0 The answer, said first

The ask (D1760's first step, 20.4 (2)): each page's emission produced as soon
as its window is laid out in the final round and held compactly until the
streams can be finished, so that the window's text-pass arenas and paint
inputs can be given back behind it. A spike: probes in a scratch copy of the
Go driver (data/d1761: `emitprobe.go`, `heldprefix.go`, `arenaprobe.go`,
`patch.py`, README.txt), the single-table financial report at 1,977 pages
(`financial.py --pages 2000`) and 167 pages (`--pages 200`), main 53e7cc4ab;
no product code. The probed driver's PDF is the same bytes with and without
the per-page probe.

* **A page's content stream waits on exactly one thing in the windowed class:
  its margin boxes**, which are a SUFFIX of the page's tape (D1110: drawn after
  the page's own commands, off `geo`'s tail; the page background, canvas and
  border are PREPENDED, from the page's geometry). Measured on every page of
  both documents: the page's operators are the body's operators followed by
  the margin's, each lowered alone from a fresh state (`ops(body ++ margin) =
  ops(body) ++ ops(margin)`, 1,977 of 1,977 pages and 167 of 167). Nothing
  else in a stream names a forward fact: faces and pictures by resource name,
  glyph ids the face's own (Identity-H), alphas by value (`/A128`); a page
  reference in content is reason 2, outside the class.
* **The recommended held form is (c), THE SETTLED DEFLATE PREFIX**: the page's
  body (the shift and the body's operators) deflated by `dz-zlib`'s own
  strategy as far as no later byte can change a token, the rest finished once
  the margin boxes exist. 16,958 bytes a page held (the finished stream is
  18,238), 7.5x smaller than the body's operator bytes and 4.4x smaller than
  its tape as cells -- and THE STITCHED STREAM IS `dz-zlib`'S, BYTE FOR BYTE,
  on all 1,977 pages (and 167 of 167). The arenas it lets go are 229 KB a
  page of paint inputs and 157 KB of the projection's text and fragment
  arenas (cells, exact): 23x the held form.
* **By itself it lowers the run's peak only ~3%**, because the four peaks are
  of a height (20.3): it removes the after-loop and emission peaks (2,031 and
  1,984 MB live at 1,977 pages) and leaves the prelude's (1,975), which holds
  the text pass's arenas whole. Its worth is what it unblocks: the text pass
  a window at a time (-0.10 to -0.14 MB a page) and then the layout model by
  window (-0.24), which together bring eager 50,000 pages from ~26 GB live to
  ~8-12 GB -- the input's own size (0.13 MB a page of cells, ~0.24 in Go's
  heap), still above 0.1 MB a page (21.4).

### 21.1 What a page's emission depends on that its window does not know

| dependency | where it is read | in the windowed class (named-page flow, one layout, no footnote) | the held form's answer |
| --- | --- | --- | --- |
| `counter(pages)` in a margin box (the report's "Page X of Y") | `mg-pass` after the loop; its tape on `geo`'s tail, appended after the page's own commands | final only after the last page; never moves the page area (the page box less `@page`'s margins, D1110), so no round depends on it | the margin boxes stay where they are -- laid out after the loop, a window at a time -- and are the stream's SUFFIX (21.3) |
| `counter(pages)`/`target-counter()` in content | a box's text in the flow | reason 2 (page references): not in the class | held mode refused; today's path |
| font subsets, widths, ToUnicode | `ef-file-early` at the end (D1630: fonts last) | glyph ids are the face's own: no stream names a subset index | nothing in the stream. The first-seen order of `pairs` (so `keeps`) is replayed at the end: each held page keeps the body glyphs no earlier BODY drew -- 118 for the whole 1,977-page document (64 on page 2, at most 58 on any later page) -- and the end folds, page by page, that list then the margin's glyphs, deduplicating: today's order exactly (a glyph new to the bodies but drawn by an earlier margin falls out of the fold as it falls out of today's scan) |
| alphas (`/ExtGState`) | the tape scan in `ep-pages-file` | named by value | the same first-seen replay |
| resource names, per-page dictionaries (D1756) | `pd-pics-name` (first use on the page), page objects at the end | local to the page | a held record of a few cells a page (faces, alphas, pictures drawn), which the page object is written from |
| outline, named destinations, links | `ef-bookmarks` (`rd-first-placement`), `ef-anchor-index`, `ef-links` (`rd-place-link-rows` over frags, placed, windows; clipped by paint's overflow rows and borders) | the boxes are the window's | per-window records keyed by today's order (box rank, then fragment), sorted at the end: a row a bookmark, a destination an id, a link row a fragment. The financial report has no links (`linkRows` empty) |
| structure tree (MCIDs, ParentTree) | `st-begin`/`st-mark` while lowering; the tree at the end | marks are made in lowering order; margin boxes are artifacts (`st-artifact`) | none beyond lowering bodies in page order |
| `tp-plain-clusters` | after the margin pass; marks a feature cluster plain (`code` -1) from the map of EVERY ToUnicode pair, the text pass's and the margin boxes' (`mg-pass` appends to `uni`) | the text pass's pairs are complete in the prelude (its last pass is the prelude's, D1743); the margin boxes' are not | decide with the prelude's map in the round; at the end compare it with the final map on the keys any held page's feature cluster used (a per-document set, bounded by the faces' glyph counts). A key that changed is a MISS: counted, refused by the BG oracle, the document projected again with held mode off (time, never bytes; D1743's rule). A margin pair changes a key only when one glyph of the margin's face is reached from two characters, which nothing in the financial documents does |
| `Engine.Project` -> `Emit` | a `Projection` may be emitted any number of times, with any job (PDF, PNG, SVG, profiles, imposition) | -- | held mode only inside `Render`, whose job is known before the projection: PDF, one-up (`pd-early-file`), no interactive form (`fd-build` reads every box's placements); every other job takes today's path. Held pages belong to the round that made them and are dropped if it is not the winner (SPEC 2.2.1); in the class the first layout is the winner by construction (`pj-one-layout`) |
| page geometry (`geo`'s head: flip, area, page background, canvas, border) | built after the loop (`fpd-frame-view`) | each page's row is known when the flow lays the page out | the window's rows made in the round; only the margin tape after the loop |

### 21.2 Candidate forms and their size (1,977 pages; data/d1761/pages-single2000.txt)

| form | bytes held a page (mean) | finishing a page at the end | byte identity |
| --- | ---: | --- | --- |
| (a) the page's tape, body part | 74,500 as cells (18,631 cells; the whole page 19,534, the margin 903) | lower (0.99 ms a page mean, Go) and deflate (2.10 ms median): emission's whole work moved to the end | by construction |
| (b) the body's operator bytes, packed (kin's Cells hold four bytes a byte) | 127,736 (the margin's 7,400) | deflate the whole stream | by construction (21.3) |
| (b') (b) deflated, inflated at the end | ~16,961 | inflate (2.12 ms median) and deflate again (2.10) | by construction; deflates twice |
| **(c) the settled deflate prefix** | **16,958** (max 22,052; the finished stream 18,238) | finish 0.37 ms median, plus the 32 KiB window behind the cut: inflate the prefix (2.12 ms median by today's `iz-zlib`) or hold the window raw (+32,768 bytes a page) | **proved on every page**: `D1761Finish(D1761Hold(body), body, margin)` = `dz-zlib(body ++ margin)`, 1,977 of 1,977 and 167 of 167 |
| (d) a split `/Contents [body margin]` | 0 (the body stream final in the round, the margin's written at the end) | the margin's own deflate | NOT identical: every page object and the object graph change (an owner's call, as D1630 was) |

What they replace, a page (cells x 4 bytes / 1,977 pages;
data/d1761/arenas-single2000.txt): paint inputs 229 KB (`steps` 9.6,
`colours` 31.8, `borders` 59.6, `radii` 38.8, `images` 29.1, `lattice` 48.5,
`index` 11.5), plus the table painter's model while they are built (its
transient, 20.1); the projection's `runs` 69.4, `texts` 29.1, `frags` 37.9,
`windows` 13.6, `placed` 6.8 (157 KB). For scale, the input (boxes, nodes,
attributes, text, packed styles, display) is 128 KB. Go's live heap after a
GC: 903 MB at emission's entry, 1,418 MB once the paint inputs are built
(0.46 and 0.72 MB a page); its heap profile at the entry
(data/d1761/heap-emit-entry.txt): expansion and cascade 257 MB, box tree,
display and used values 218, `pj-run`'s holdings 351 (the text pass's
arenas 268, fragments 81, line windows 26); the paint inputs 492 more
(heap-paint-inputs.txt).

**Why (c).** It is the smallest form that keeps the bytes -- a page's held
prefix is smaller than its finished stream, ~0.85 GB for 50,000 pages -- and
it can go to the spill (D1623's `spill-put`: memory by default, the
embedder's store when it gave one), so with a file spill it is off the heap.
(a) and (b) hold 4-8x more, and (a) moves all of emission's CPU to the end;
(b') deflates every page twice; (d) holds nothing but changes the file. (c)
does the body's deflate in the round, where emission did it after the loop,
so its CPU is today's plus the finish and the window's recovery.

### 21.3 How the stream is finished with no patch slot, and why the bytes are today's

There are NO patch slots. `nome.deflate`'s strategy makes a prefix final:
FIXED Huffman codes (a token's bits are the token's alone), GREEDY matching
(no lazy look-ahead), blocks of 65,535 bytes counted from position 0, and
`dz-find` reading at most 258 bytes ahead and the hash chains only behind.
So, of a body of N bytes with at least one margin byte to come:

1. every block ending at or before N is final -- its tokens stop at its own
   `stop`, it is priced (fixed or stored) on its own bytes, and it is not the
   last block (BFINAL 0);
2. in the open block every token starting before N - 261 is final (its match,
   its test of `stop`, its rolled hash and its insert read nothing at or past
   N). The held form is those blocks' bytes, the open block's token bits from
   bit 0 (no header), their running fixed-block price, the bit state, the
   open block's start and the CUT (the first position not tokenized: 244
   bytes before the body's end on average, at most 261);
3. at the end the 32 KiB behind the cut is recovered (inflated, or held), the
   hash chains rebuilt from it -- every position of the window inserted in
   order wherever `q + 2 < stop` of its block; `dz-find` gives up at a
   candidate more than the window back, and the chain slot of an in-window
   position is only ever its own, so the rebuilt chains answer every find
   the original ones did -- the tokens continued from the cut over the
   margin's bytes, the open block priced, its three header bits (BFINAL,
   BTYPE) written ahead of the held bits (or the block written stored from
   the recovered bytes, as the price decides today), the later blocks as
   `dz-deflate` writes them, and the Adler-32 over the whole.

The streams then go to the file in page order, as `ep-flush-window-file`
writes them today after the header (D1630): the same objects in the same
order, so every `/Length` and cross-reference offset is computed from the
bytes as they are written. Nothing is patched after deflation, and nothing
before it but the margin suffix, produced exactly as today. The prototype
(data/d1761/heldprefix.go, in package `deflate` over the generated code's
own `dzFind`/`dzInsert`/`dzTokens`/`dzFixed`) is that, run on every page
beside the real `dz-zlib`; every page has three blocks or more (the body's
operators are 128 KB), so the complete-block, open-block and later-block
paths all ran.

**`counter(pages)` and layout.** The margin boxes' sizes depend on the page
count's digits (css-page-3 5.3's widths from max-content: "Page 1 of 1977"
against "of 999"), but margin boxes are not part of a round (D1110): the
page area is the page box less `@page`'s margins, which no content decides.
So the count reaches the margin pass, which runs after the loop as today,
never the rounds; held pages wait for the loop's end, never for a round. A
page reference in CONTENT (reason 2) can move layout and is outside the
class.

### 21.4 What each step lets go, by phase, and the projection

Rust live heap at 1,977 pages (D1751's marks on 219dc4f89, which main's
layout and emission still are; MB): before `pj-run` 1,576 (the cascade's
peak), the prelude 1,975, the flow 1,853-1,855, after the loop 1,994-2,031,
the table painter 1,984, `pf-box-rows` 1,948. Marginal 0.444 MB a page
(10,724-30,312 pages); eager 50,000 pages ~26.3 GB live, the lazy ledger the
same. Per-page shares are cells (exact, host-independent) unless said.

| step | phases it changes | lets go (MB a page) | binding peak after (1,977 pages) | 50,000 pages, live (projected) |
| --- | --- | --- | --- | --- |
| today | -- | -- | after the loop, 2,031 | ~26.3 GB |
| H: in-round emission into form (c), paint inputs and the projection's arenas released behind each window (slices 3-5) | after the loop, emission | paint inputs 0.229; `runs`/`texts` 0.098; fragments, placements, windows 0.058. Adds 0.017 held (0 with a file spill) and one window's paint inputs (~15 MB) | the prelude, 1,975 (-2.8%) | ~25.5 GB (-3%) |
| T: the text pass a window at a time (slice 6) | the prelude, the flow | the text pass's arenas: 0.098 of cells for `runs`/`texts`, ~0.136 in Go's heap with line indexes, heights and metrics | the prelude or the flow, ~1,700 | ~19-21 GB |
| M: the layout model and facts numbered by window (slice 7, D1726) | the prelude, the flow | the model, 0.237 (468 MB at 1,977 pages) | the cascade's 1,576, then the input | ~8-12 GB |

THE FLOOR AFTER M IS THE INPUT: 0.128 MB a page of cells for boxes, nodes,
attributes, text, packed styles and display (0.24 in Go's heap with the used
values, the style index and slack), ~6-12 GB at 50,000 pages -- above D1760's
0.1 MB a page. Reaching 0.1 needs the input smaller as well: the cascade's
transient (1,576 MB live before `pj-run` at 1,977 pages), and the DOM and
packed styles cut by window, which is BG2b-4b (1)/(2)'s materialisation for a
lazy host and has no eager counterpart yet. H alone is ~3%; it is the step
that makes T and M possible, because emission is what reads every page's
runs and paint rows after the loop (20.2).

CPU (Go medians, a shared machine): today a page is lowered (0.99 ms mean)
and deflated (2.10 ms) after the loop; with (c) the body's deflate (1.82 ms)
moves into the round, the finish adds 0.37 ms, and recovering the window adds
2.12 ms by today's inflate -- ~+10% of the Go render's 24 ms a page (47.4 s
of CPU for 1,977 pages without the per-page probe) -- or nothing more by
holding the window raw (+32 KB a page; then +0.4%). Each page's finish is
independent, so it runs as `zlib-each`'s jobs do (PP1, D1479), the same bytes
on any thread count.

### 21.5 Slice plan (ordered; each byte-identical against its oracle)

1. **`dz-hold`/`dz-finish` in `nome.deflate` (M).** The held prefix as a kin
   record (finished blocks, the open block's bits and price, the bit state,
   its start, the cut) and its finish, on every host. Oracle: laws that
   `dz-finish(dz-hold(B), B, M)` equals `dz-zlib(B ++ M)` over splits of
   structured and incompressible inputs -- a body under 261 bytes, exactly a
   block, a stored-winning open block, a match ending at the cut, a margin of
   one byte and of several blocks; mutants on the cut (261 -> 258), the chain
   rebuild's bound and `stop`, the header bits. No production byte moves.
2. **The window behind the cut (S).** `iz-zlib` is as slow here as the
   deflate (2.12 ms against 2.10): a table-driven decode, or the window held
   raw in the spill, decided by measurement. Law: equal to `iz-zlib`.
3. **The page lowered in two parts (S-M).** `ep-pages-file` lowers the body
   and the margin suffix as two `pd-colour-ops` calls with the lowering state
   carried (the transform stack, the owner and pagination marks, a form's
   open mark), and scans glyphs and alphas in the same two parts; the BG
   oracle compares the two-part operators with the one-call operators on
   every page (21.0's measurement made a gate). Inventory identical.
4. **In-round emission through `Render` (L).** For the windowed class and a
   PDF one-up job without forms: as the flow finishes a window, its paint
   inputs filled, its pages taped, the bodies lowered and held as (c) in the
   spill, their per-page records kept (names, first-seen glyphs and alphas,
   bookmark, destination and link rows); after the loop the margin pass as
   today, each page finished and written in page order, then `ef-file-early`
   from the records. `tp-plain-clusters` from the prelude's map with 21.1's
   end check (a miss projects again: `pj-held-missed`, refused by the BG
   oracle). Oracle: the BG build renders the class both ways and compares
   the files; the four-host inventory, bench books and small documents
   unchanged; `bb bg-stream` gains a margin-pages input and a conflict input
   (a glyph two characters reach, in a margin box only) that must take the
   miss.
5. **The arenas released behind (M-L).** The paint arenas and `texts`,
   `runs`, `frags`, `placed`, `windows` as storage a window owns -- D1726's
   numbering, or segmented arenas whose leading segments are given back once
   every box in them is released (the plan's carried boxes -- the table, its
   head and foot -- pinned); D1715's poison oracle run on emission's readers.
   Here the after-loop and emission peaks go (H).
6. **The text pass a window at a time (L)**: its arenas made for the window
   the flow lays out and given back after its emission (T); D1735's replay
   oracle.
7. **The layout model and facts numbered by window (L+)** (M).

### 21.6 Risks

* **The four peaks are of a height**: H alone moves the run's peak ~3%; the
  memory goal needs slices 5-7, and the 0.1 MB target the input cut too.
* **`tp-plain-clusters`' map can change at the end** (a margin box's pair
  reaching a glyph the body reached from another character): a miss costs a
  second projection (time, never bytes), which a one-shot generator can give
  only from its memo -- the BG3 SDK's replay must be checked before held mode
  is on for one.
* **CPU**: inflating each page's window at the end is ~2 ms a page today;
  slice 2 lands before slice 4 is measured, or slice 4 holds the window raw.
* **The lowering state across the margin boundary** is empty on every page
  of the financial documents but not proved empty in general (a body ending
  inside an owner mark, a tagged page's open marked content, a widget split by
  `ep-form-split`); slice 3 carries it and gates it.
* **Concurrent work**: D1756/D1757 (per-page resource dictionaries) change
  `pd-pics`, the page objects and `ep-pages-file` -- slices 3 and 4 rebase on
  them; D1758/D1759 change the paint arenas and the table painter that slice
  5 windows.
* **The class is narrow**: the named-page flow, one layout, no footnote, PDF
  one-up without forms; reasons 64, 128 and 256 and every other job keep
  today's path, so the general block flow and documents with floats or page
  references see none of it.
* **Form (d)** is simpler and holds nothing, but it changes the file (every
  page a `/Contents` array): an owner decision, not a refactor.

## 22. BG2b-4b slices 1 and 2: `dz-hold`/`dz-finish` in `nome.deflate`, and the window behind the cut recovered from the record's own bits (D1762, D1763)

### 22.0 The answer, said first

* **Slice 1 is built (D1762), no caller yet.** `dz-hold(src, held, ...,
  policy)` writes a body's SETTLED PREFIX as a record of cells;
  `dz-finish(held, suffix, out, ...)` writes the zlib stream of the body
  followed by `suffix`, and it is `dz-zlib(body ++ suffix)` BYTE FOR BYTE:
  laws over eight input shapes (a run, every byte value, prose-like words, a
  scramble, random content-stream words and numbers, random bytes, a
  compressible half then a random one, 32,768 random bytes repeated) at every
  split class -- no prefix, no suffix, a body shorter than the lookahead,
  every split of 600-byte bodies, the lookahead's edge (259-262), each block
  boundary and either side of it, a cut 258-261 past a boundary, mid-window,
  a suffix longer than the window and than a block, two whole blocks with
  nothing after -- in both window policies, on Go, Rust and C# (`bb unit`),
  and four held splits a policy folded into `deflate.Probe` (`bb check`, all
  four hosts, Java included). No production byte moves: nothing calls it.
* **Slice 2 (D1763): the window is UNWOUND, not held raw.** The record can
  carry the 32 KiB behind the cut raw (`dz-held-raw`) or carry none and
  decode it back out of its own bits at the finish (`dz-held-unwind`), with a
  decoder that reads only what this module writes (fixed codes, stored
  blocks): one 573-cell table answers a literal/length code from the next
  nine bits, a distance code from five, each code's base and extra bits, so a
  token is a table read and a shift where `iz-zlib`, which must read any
  stream, walks a code a bit at a time. Measured on 38 content streams of a
  financial report (330 KB of operators a page, Go, min of 5, medians;
  data/d1762): raw costs +32,768 bytes a page (the held record 47,010 ->
  79,778); `iz-zlib` over the held prefix 3.68 ms a page (72% of the page's
  whole `dz-zlib`, 5.14 ms); `dz-unhold` 1.64 ms (2.2x faster than
  `iz-zlib`, 32% of the deflate), the finish with it 1.83 ms against 0.29 ms
  raw. Scaled to section 21's 1,977-page document (128 KB of body a page,
  24 ms of Go CPU a page): unwinding ~0.63 ms a page (~+2.6% of the render,
  and every page's finish independent, so parallel as `zlib-each`), raw
  +32,768 bytes on a 16,958-byte record (2.9x, ~1.6 GB more at 50,000 pages
  on a heap without a file spill). The goal is flat memory (D1760), so
  slice 4 uses `dz-held-unwind`; `dz-held-raw` stays for a caller with a
  file spill and CPU to save, and as the law's second arm.

### 22.1 The API (kin, `nome.deflate`)

| form | what |
| --- | --- |
| `dz-hold src held tmp bits st head prev best toks res policy` | the settled prefix of `src` into `held`; answers the record's length |
| `dz-finish held suffix out win st head prev best toks res tab` | `dz-zlib(body ++ suffix)` into `out`; 0, or -1 for a record that does not hold what it needs |
| `dz-unhold held out tab` | the body's bytes before the cut, decoded from the record (policy 1's recovery) |
| `dz-held-raw` / `dz-held-unwind` | the two window policies (0, 1) |
| `dz-lookahead` | 260: how far past a token's start the tokenizer reads |
| `dz-held-fixed-sure cost from cut` | 1 when the open block is written fixed whatever follows |
| `dz-adler-run src from to sums` | Adler-32's walk, carried from `sums` |
| `dz-held-head` | 15, the record's header cells |
| `dz-held-fill`, `dz-held-check` | the laws' inputs and their check (public for the probe) |

The record (cells): the body's length, the open block's start, the cut, the
two bit states (after the finished blocks; of the open block's bits), the open
block's fixed price so far, Adler-32's s1 and s2 over the body, the finished
blocks' and the open block's byte counts, the first raw byte held and the raw
count, the policy; then the finished blocks' bytes, the open block's token
bits from bit 0 (no header), and the raw bytes.

### 22.2 The invariants, each with its mutant

* **The lookahead is 260, not 261.** A token at `at` reads at most
  `src[at + 260]` (`dz-same` to `at + 257`, the hash rolled past a match of
  258 with `src[at + 260]`), and every test of the block's `stop` answers
  alike for any stop at or past the body's end; so a token is final when
  `at + 260 < n` -- section 21's prototype kept one byte more than it needed.
* **A block ending exactly at the body's end stays open** (`from + 65535 <
  n`, strictly): with no suffix it is the last block and its BFINAL is not
  known yet.
* **The chains are rebuilt** from every position of the window behind the
  cut, in order, inserted wherever its own block inserted it (`q + 2` before
  the stop of the block holding `q`, blocks from 0). A find gives up at a
  candidate more than the window back, and a slot of an in-window position
  is only ever its own, so the rebuilt chains answer every find the stream's
  did. The finish works in a window that starts at the first raw byte, every
  position shifted by it: a distance is a difference, and a chain slot (a
  position modulo the window) is distinct over any window either way.
* **A block that may yet go stored keeps its bytes from its start.** A
  token costs at most nine bits a byte it covers (a match of three at most
  7 + 5 + 13 = 25 bits), so with the rest of the block still to come the
  fixed price is at most `cost + 9r` against the stored `8(cut - from + r) +
  47`; when `cost + rmax <= 8(cut - from) + 47` the block is fixed whatever
  comes and only the window is held raw, else the raw bytes start at the
  open block (random bytes: from 65,535, past the window). Unwound, those
  bytes come back with the rest.
* **Adler-32 is carried**: s1 and s2 over the body in the record, the walk
  continued over the suffix (the remainder every 3,800 bytes is the same sum
  mod 65,521 wherever the walk restarts).

Mutants (docs/research/data/d1762/mutants.py, each emitted, confirmed in
`gen/go`, `kin/scripts/unit go`): 10 of 10 RED (data/d1762/mutants.txt) -- the lookahead 260 -> 259 (a token reads past the body), the block counter (every rebuilt position priced on the open block's stop), the rebuild starting one past the window (the repeated 32 KiB input's match exactly the window back is lost), the rebuild's insert test `q + 1`, Adler-32 restarted at the finish, the open block's BFINAL always 0, the fixed-sure bound crediting the rest of the block (a stored open block's bytes not held: refused), the hold finishing a block that ends at the body's end (two whole blocks and nothing after), the unwinder dropping a distance's extra bits, and its table leaving out every other completion of a short code. Two first versions (`cost` alone for the bound, a table step of one) left a local unused, a Go compile error, which does not count; they were rewritten to keep it read.

### 22.3 What is next

Slice 3 (the page lowered in two parts) and slice 4 (in-round emission
through `Render`, holding each page's body with `dz-held-unwind` and
finishing it after the margin pass) are section 21.5's, unchanged. The
finish's CPU (0.29 ms raw, ~1.8 ms unwound on 330 KB pages) runs a page at
a time and in parallel; the hold is the deflate the page does today, moved
into the round.

## 23. BG2b-4b: the four peaks lowered together -- every arena held at the size it reaches and given back where it is last read (D1758, D1759)

### 23.0 What the four peaks were made of, said first

Section 20.3 left four peaks of a height (after the loop 2,031, the table
painter 1,984, the prelude 1,975, the paint rows 1,948 MB of Rust live heap on
the single table at 1,977 pages): lowering one alone would have moved the run
a few percent. An INVENTORY of every arena live at each peak (data/d1758:
`rinv.py` patches the Rust driver to print, at points of `pj-run`, of
`ep-tagged-paint-inputs`/`ep-table-paint-inputs` and of the host's
`project_once`/`emit_stage`, each function-scope arena's capacity AND length;
`peakphase.rs` adds every allocation of 16 MB or more with the live heap
beside it) found two things common to all four:

* **A third of every peak was capacity no cell used.** Every arena grew by
  doubling (Rust's `arena_reserve`, Java's and C#'s `arenaCapacity`), and
  `cells-reserve` -- which kin already wrote where it knew a size (the layout
  model and its facts in `lo-layout-facts`, a text pass's records, the line
  breaker's memo) -- was Go's alone: it emitted nothing on the other three.
  At `pj-run`'s entry the arenas in scope held 1,114 MB for 710 MB of cells
  (the model 512 for 316, the nodes 128 for 64, the facts 128 for 82); at the
  margin boxes 1,837 for 1,355; at emission's start the document and the
  projection held 1,127 for 728 (the glyph runs 227 for 131, the fragments
  137 for 71). Go was spared most of it: its `append` grows a quarter past
  256 elements and its `CellsReserve` was real.
* **The passes after the loop ran over every arena the rounds had used.** A
  kin `let` is no Rust block, so `pj-run`'s ~100 arenas lived to its return:
  the states and bands, the page-local fit's and the sections' records, the
  text pass's per-round caches (`history` 32 MB, `rwindows` 26, `rplaced` 16,
  `state` 16, `hvals` 16 ...), the positioned rows (`relpct`, nine cells a
  box: 62 MB in a document with no positioned box), and the layout model (378
  MB), its facts (128) and the line arenas -- all under the margin-box pass,
  whose own arenas rose to the run's highest point.

And two transients: `rows-each`'s concatenation of every unit's paint rows
(`recs`, grown a unit at a time to 352 MB for 201 MB of rows) held beside the
three arenas made of it as they doubled (the paint-rows peak), and the host's
layout facts filling a doubled model (the host's own peak, 1,576 MB, a fifth
of nearly the same height).

### 23.1 D1758: what changed

* `nome.lang` (kin/src/nome/lang.cljc): `cells-reserve` emits on every target
  (Rust binds the size first, since it is often read off the same arena --
  the E0502 pitfall -- Java `Port.cellsReserveTo`, C# `Port.CellsReserveTo`);
  a new form `cells-trim` cuts an arena to its length (Rust `shrink_to_fit`,
  in place; Go, Java and C# copy, so they trim only where an eighth or more,
  and at least 1,024 cells, are unused). No cell changes either way. Law:
  `celltest`'s `test-a-reserved-or-trimmed-arena-holds-what-it-held` (a
  reserve adds and moves no cell, one below the length is nothing; a trim
  past 2^20 cells keeps every cell in order, and the arena grows again behind
  them).
* The ports (host plumbing; the four hosts' one number): an arena of 2^20
  cells or more grows by a QUARTER, not double, in Rust, Java and C# -- what
  Go's runtime already does -- and `rows-each` (with Rust's and C#'s two
  other unit concatenations) reserves the units' rows summed, at once.
* `pj-project` trims the document's arenas it is handed (boxes, nodes,
  attributes, text, style rows and index, used lengths, writing modes,
  images, facts); `pj-run` gives back the rounds' own arenas when the loop
  ends and trims the text pass's outputs (texts, runs, glyph table,
  fragments); gives back the positioned rows where `rd-place-shift` last
  reads them; gives back the layout model, its facts, the line arenas and the
  placement scratch after the last placement reader
  (`rd-table-repeat-windows`), before the margin boxes; and trims what it
  hands emission at its return. Read off every reader to the function's end
  (data/d1758/uses.py): the missing-glyph list (`tmemo`), the layout-work
  counts and the pins are read at the very end and stay; in the BG gate build
  (`rn-bg-oracle`) the model, facts, line arenas, cuts and the raw model stay
  too, because D1735's window-plan oracle lays the flow out again from them
  after the margin boxes.
* `lo-positioned-rows-in` reserves its one, three and nine cells a box;
  `pf-box-rows` reserves the three paint arenas from the units' counts (the
  executor's path, every host's) and gives `recs` back once taken;
  `ep-table-paint-inputs` trims every paint arena once built.

Before building it, the harness measured the same changes patched into the
generated Rust (data/d1758/exp1.py, experiments.txt): the releases and trims
alone 2,031 -> 1,758 MB; trimming the model before the prelude WITHOUT the
quarter growth raised the prelude to 1,832 (the model's tail rows doubled it
to 632 MB again); with the quarter growth 1,513.

### 23.2 D1759: the peaks, phase by phase

Rust live heap (the counting allocator, data/d1758/peakphase.rs, D1751's phase
marks; deterministic), single table, 1,977 pages, base = main 219dc4f89, new =
D1758 on it, the same bytes (data/d1758/inv-*-single2000.txt):

| phase | base MB | new MB | what is left (new inventory) |
| --- | ---: | ---: | --- |
| the host's box tree and facts (before `pj-run`) | 1,576 | 1,059 | the cascade's rows, the box tree, the model and facts at their sizes |
| **the prelude (text passes)** | 1,975 | **1,458** | the model (395 cap / 378 used), the runs growing, facts, the document's arenas: THE NEW PEAK |
| the flow's first frame | 1,853 | 1,454 | the model and its snapshot |
| the rest of the flow | 1,867 | 1,418 | the model, runs, fragments, the rounds' states |
| after the loop (placements .. margin boxes) | **2,031** | 1,421 | the model, facts, runs, texts, fragments until the margin boxes |
| emission, `pf-box-rows` and the groups | 1,948 | 1,324 | the paint rows at their length |
| emission, the table painter | 1,984 | 1,422 | its slotted model and grid beside the paint arenas |
| emission, the pages and the file | 1,876 | 1,274 | the paint arenas, texts, runs |

Every phase fell 25-35%; the run's peak 2,031 -> 1,458 MB (-28.2%), now the
prelude's, with the next three (the first frame 1,454, the table painter
1,422, after the loop 1,421) within 3% of it. What sets them is no longer
slack or a dead arena: at the prelude's end the arenas in scope hold 1,122 MB
for 1,064 MB of cells (5%), and the largest are live data -- the layout model
(378 MB, 69 cells a box and its tail rows), the glyph runs (131), the facts
(82), the nodes (64), the style rows (62), the texts (55).

Go (D1715's phase harness, GOGC=10, live-heap maxima): `pj-run`'s prelude
1,815 -> 1,731, the rounds 1,806 -> 1,752, after the loop 1,487 -> 943
(-37%), emission 1,710 -> 1,668, emission's end 1,533 -> 839; the run 1,815
-> 1,752 (-3.5%). Go grew a quarter and reserved already, so it gains only
the releases, and its peak is the rounds' live set.

### 23.3 Memory a page, CPU, 50,000 pages

Base and new interleaved, one run each, load 8-17 (data/d1758/mem.txt; the
Rust harness driver for the live heap, footprint and CPU from `/usr/bin/time
-l`). Every PDF base and new the same bytes, Rust and Go.

| input | pages | Rust live peak MB base -> new | Rust footprint MB | Rust CPU s | Rust instr. |
| --- | ---: | --- | --- | --- | --- |
| single table | 1,977 | 2,030.5 -> 1,458.5 (-28.2%) | 1,765 -> 1,548 | 25.78 -> 24.67 | 367.67 -> 366.36 G |
| DSD ledger (lazy) | 1,977 | 2,031.1 -> 1,458.5 (-28.2%) | 1,617 -> 1,538 | 24.76 -> 25.65 | 371.88 -> 372.02 G |
| split report | 1,892 | 2,938.4 -> 2,220.5 (-24.4%) | 2,245 -> 2,379 | 38.37 -> 37.91 | 551.24 -> 549.80 G |
| single table | 4,639 | 4,468.9 -> 3,285.1 (-26.5%) | 3,583 -> 2,874 | 59.61 -> 58.47 | 841.27 -> 839.47 G |
| DSD ledger (lazy) | 4,639 | 4,470.0 -> 3,285.1 (-26.5%) | 3,353 -> 2,791 | 60.96 -> 59.07 | 850.30 -> 851.65 G |
| split report | 4,727 | 6,994.7 -> 5,502.8 (-21.3%) | 5,389 -> 4,743 | 100.62 -> 98.17 | 1,386.94 -> 1,384.47 G |
| single table | 10,724 | 8,882.6 -> 6,470.5 (-27.2%) | 7,003 -> 6,373 | 123.79 -> 121.77 | 1,690.67 -> 1,683.15 G |
| DSD ledger (lazy) | 10,724 | 8,885.1 -> 6,470.5 (-27.2%) | 6,876 -> 6,215 | 121.84 -> 125.55 | 1,705.71 -> 1,707.17 G |
| split report (`--pages 10000`) | 9,454 | (~13,800 projected) -> 10,930.7 | -- -> 10,544 | -- -> 216.36 | -- -> 2,805.70 G |
| single table (`--pages 20000`) | 30,312 | (D1751: 17,574) -> 12,854.5 (-26.9%) | (14,133) -> 12,374 | (274.33) -> 277.59 | 3,536.23 = 3,536.23 G |
| book 24 | 170 | 89.5 -> 68.0 (-24%) | 75 -> 73 | 0.58 -> 0.59 | 8.56 -> 8.55 G |
| book 96 | 675 | 368.4 -> 268.7 (-27%) | 262 -> 216 | 2.33 -> 2.32 | 33.37 = 33.37 G |
| small documents (40) | 1 | -- | -- | 0.71/0.72/0.72 -> 0.72/0.76/0.71 (3 rounds) | 0 of 40 differ |

Go: the single table at 1,977 pages 3,494 -> 3,457 MB footprint, 46.70 ->
48.39 s (load), 692.12 -> 692.29 G instructions; books equal (15.96 G and
62.39 G; footprint within GC noise, 162 -> 165 and 634 -> 665 MB). The split
report at 9,454 pages now fits (10.9 GB live; its base projects to ~13.8 GB
at 1.43 MB a page between 1,892 and 4,727 pages, not run), and the
30,312-page base is D1751's run of this code's parent (the same bytes,
`1cb7328ff967`). Instructions are flat: the quarter growth's extra copies are
`realloc`s the allocator mostly makes in place, and the Rust trims are in
place. The footprint falls less than the live heap (-9% to -20% on the
tables, -12% at 30,312 pages; the split report at 1,892 pages within its
noise): capacity Rust never touched was never resident, so what the slack cost
the footprint was the pages a doubling's copy touched; the releases are real
in both.

**The marginal and 50,000 pages** (the single table, linear through the two
largest points): Rust live heap (12,854.5 - 6,470.5) / 19,588 = **0.326 MB a
page** (D1751 0.444), footprint (12,374 - 6,373) / 19,588 = **0.306** (D1751
0.347 at its own 10,724-page point; 0.364 against this run's base). Eager
50,000 pages: live 12,854.5 + 0.326 x 19,688 = **~19.3 GB** (D1751 ~26.3),
footprint 12,374 + 0.306 x 19,688 = **~18.4 GB** (D1751 ~21.0). The lazy DSD
ledger's live heap equals the single table's at every size (to 0.6 MB at
1,977, 4,639 and 10,724 pages), so the lazy form projects the same. TARGET
~0.1 MB a page: NOT MET.

**The new peak and its owner**: the prelude's text passes (`pj-run` before
`rd-bands-begin`: `tp-text-pass-final` over the layout model, the glyph runs
growing), 1,458 MB at 1,977 pages and 12,854 MB at 30,312 (every size's peak
is the prelude's now, the split report's too). It is live data, not slack:
the layout model, the text pass's whole-document outputs (runs, texts, line
arenas) and the document's cascade rows. The first frame, the table painter
and the passes after the loop are within 3% of it.

### 23.4 What is left, in order

1. **The model and the text pass's outputs a window at a time** -- the only
   way below the four now: they are about 60% of every peak. Section 20.4's
   steps 2 and 3 (D1760's order): emission into a held compact form inside
   the round (`counter(pages)` finished at the end; D1761's design, section
   21), then window-local numbering of the layout model, facts and paint
   inputs.
2. **The layout model's cold fields packed** (ST42): 69 cells a box, most of
   them constant on a table row; a lever on the prelude's peak on its own.
3. **Go's rounds** (1,752 MB at 1,977 pages against Rust's 1,418): its live
   set through the loop, not slack -- measured here, not yet inventoried.
4. **The general block flow** (reason 128) and the guess's fallbacks.
## 24. BG2b-4b slice 3: the page lowered in two parts, the lowering state enumerated, and the held body wired behind a test switch (D1768, D1769)

### 24.0 The answer, said first

* **Every page is now lowered in two parts (D1768)**: its body -- the page
  background, canvas and border prepended, its own commands, a footnote
  payload's -- lowered from a COPY OF THE BODY ALONE, then its margin boxes
  (the suffix `ep-append-page-tape` copies off `geo`'s tail, D1110) from the
  whole tape at their own positions, with the lowering state carried
  explicitly across the cut (24.1). Nothing after the cut can reach the
  body's bytes, and where no opacity group is open at the cut they are
  final: the property slice 4 holds each body's deflate prefix on. Section
  21's measurement (`ops(body ++ margin) = ops(body) ++ ops(margin)` from
  fresh states, 1,977 pages of one document) is now a construction and an
  oracle, not an observation.
* **THE ORACLE** (the BG build, `rn-bg-oracle`): every page is lowered at
  once and in two parts, from copies of every arena lowering writes, at the
  margin boxes' start AND at command starts through the page (every one of a
  page of at most 12 commands, else about six spread by count), and the
  operators, the count and all six arenas must be equal -- else a panic
  naming the piece. The page's lowering-stage rewrites (`ep-lower-page`:
  SVG islands, masks, filters, image rendering) are checked the same way:
  where they leave the margin boxes untouched, the body rewritten ALONE
  must be the body part of the page rewritten at once, with the same
  pictures, budget and indexes after it.
* **D1769: `dz-hold` wired behind a test-only switch** (`ep-hold-pages`, on
  in the oracle build): each body is held as `dz-hold`'s settled prefix
  (`dz-held-unwind`) right after its part is lowered -- head (the shift, or a
  sheet's opening and the shift, now made before the page is lowered) then
  the body's operators -- and `dz-finish`ed with the margin boxes' operators
  and a sheet's close, and the result must be `dz-zlib` of the page's stream,
  the bytes the window writes. At every interior oracle split with no group
  open the same is checked. Production is unchanged: the window still
  deflates the raw page; slice 4 makes the held stream the written one.
* **Results**: every tracked test input (1,527) through the main driver,
  the new driver and the new driver built with the oracle on: 0 panics, all
  three files the same bytes; under `pdf-ua=yes` (tagged: owners, pagination
  artifacts, MCIDs) 238 inputs render, 0 panics, oracle file = plain file
  (the other 1,289 refuse PDF/UA without a language, both ways alike). Of
  4,052 pages (3,843 tagged), 119 have margin boxes; NO page had its margin
  boxes rewritten by `ep-lower-page` or the form split (the refused class,
  `ep-margin-split` -1) and NO page had a group open at the margin cut, so
  every page's body was held and finished to its stream. The 200-page
  financial report with a real face (`financial.py --pages 200`, every
  `sans-serif` set to Liberation Sans Bold through `@font-face`; 182 pages,
  margin boxes on every one) and the same at `--pages 2000` (2,124 pages,
  124 MB): every page split at its margin boxes, every body held and
  finished to its stream, 0 panics, the oracle build's file the main
  driver's byte for byte (192.9 s of CPU under the oracle). Mutants 9 of 9
  RED (24.3).

### 24.1 The lowering state, every piece, and how each crosses the cut

`pd-colour-ops` was one loop; it is now `pd-lower-begin`, `pd-lower-run`
(a range of commands; any number of calls) and `pd-lower-end`, and
`pd-colour-ops` is the three in a row (byte-identical by construction for
every other caller: forms' widgets, SVG pictures). The pieces:

| piece | what reads it | how it crosses |
| --- | --- | --- |
| the tape position | the walk | part 2 starts at the cut, which `ep-margin-split` proves is a command start; positions are the whole tape's, so an op-21 picture's id (`ps-open out 1 at`) is the same |
| operators counted (`wrote`) | the caller's answer | `st[pd-lower-wrote]` |
| the owner of the last `dl-owner` | a drawing command's marked content (`st-begin` for an owned glyph run or image, else `st-artifact`) | `st[pd-lower-owner]` |
| its pagination artifact kind | `st-artifact`'s attributes | `st[pd-lower-pagination]` |
| the transform stack (`ctm`, seven cells a frame, the page's own at the bottom) | the tiles' pattern matrix (`pd-tile`) | its own arena, begun once (`pd-lower-begin`) |
| the open groups (`forms` rows with no length) | `pd-open-form` (MCIDs' form), every group close | the arena; NOT closed at the cut -- `pd-lower-end` closes what the tape never closed, after the last part. A group open at the cut makes the body's bytes not final (its close cuts them out of `out` into `gbytes`), recorded in `st` |
| `out` | a group close cuts from a place in it | appended to, never emptied between the parts |
| `gbytes`, `patterns` | forms' and tiles' bytes and rows | the arenas |
| `tags` | MCIDs (`st-mark`), the structure tree | the arena |
| `xform` | colour spaces and conversions written | the arena |
| `pics` | the page's picture names, first use (`pd-pics-name`) | the arena |
| a command's own marked content (`mark-open`) | -- | opened and closed inside the command: nothing crosses |

Outside `pd-colour-ops`, in the page loop: the alpha and glyph scan is now
`ep-scan-page` over a range, called for the body then the margin boxes
(its state is its arenas, first-seen order kept: `alphas`, `aseen`,
`kseen`, `pairs`); `si-picture-refs` likewise. The form split
(`ep-form-split`, owner and scope stack across commands) runs on the whole
tape before lowering, as today; a widget taking a margin command would
change the suffix, and `ep-margin-split` would refuse the page (none did;
slice 4's class excludes forms anyway). The page's head moved ahead of the
lowering (the shift and `psheet` read only geometry); its bytes and the
order they reach the window are today's.

### 24.2 Why the margin boxes are found by their length and checked by their cells

The tape is built as jobs (`tape-each`) and rewritten afterwards
(`ep-page-bg-images` inserts after the first command; SVG islands, masks
and filters expand commands; the form split removes widget commands), so a
cut recorded at build time would move. `ep-margin-cells` reads the margin
section's length off `geo` (the footnote payload's section first when there
is one), the loop keeps the suffix's cells as built, and `ep-margin-split`
answers the length less that many only when the tape still ends with
exactly those cells and the place is a command start -- else -1 and the page
is lowered in one part (counted by the probe: 0 pages of 4,052).

### 24.3 Mutants (data/d1768/mutants.py, runmut.sh, mutants.txt)

Each applied to kin, emitted with the stamp deleted, confirmed in `gen/go`,
the oracle Go driver built, kin and gen restored by `git checkout`; then
the split-parts input (the one `bb bg-stream` now carries: tiles under
transforms, opacity groups, a translucent and a tiled margin box, a face,
an image) plain and tagged, then a sample of tracked inputs: 9 of 9 RED,
each on the split-parts input.

| mutant | the oracle's panic |
| --- | --- |
| owner not carried (-1 at part 2) | tagged: other group forms (an owned glyph's MCID inside a form) |
| pagination not carried | tagged: the operators differ (artifact attributes) |
| operator count not carried | the count differs |
| transform stack begun again at part 2 | other patterns (a tile's matrix) |
| open groups closed at the cut | the operators differ |
| half of `out` dropped at the cut | the operators differ |
| D1769: the finish's suffix one byte late | the held body finished is not the page's stream |
| D1769: the head left out of the held body | the same |
| D1769: a body held with a group open at the cut | the same (its bytes moved into the form after it was held) |

### 24.4 What slice 4 inherits

The body's bytes are final at the cut whenever no group is open there and
`ep-margin-split` found the margin boxes untouched; both held on every page
measured. What slice 4 still owns: the margin boxes' own lowering-stage
rewrites, which run today on the whole tape before lowering -- in the round
the margin boxes do not exist yet, so a page whose margin boxes carry an
SVG island, a mask or a filter must take the miss path (or the rewrite be
made a fold over parts, which this oracle's body check already states for
the body); and the held record's place in the spill.


## 25. ST42: the layout model's cold fields packed -- 69 cells a box to 28, the rest a record for the few boxes that use them (D1774, D1775)

### 25.0 What was measured first

Section 23 left the prelude's text passes as the run's peak, and the layout
model (69 cells a box and its tail: 395 MB at 1,977 pages of the single table)
as its largest single item. A CENSUS of every model field (data/d1774:
`census.py` patches the Rust driver to count, per field, the boxes whose cell
differs from what `bm-push-bounded` writes, at `pj-run`'s entry, the
prelude's end and the loop's end, and every read and write of each field after
`pj-run`'s entry; `cenall.sh` runs it over every input, `cenagg.py` sums) over
the financial single table (1,977 pages, 1,199,305 boxes), the split report
(1,892 pages, 1,837,691 boxes), the 96-chapter book (112,726 boxes) and all
1,527 tracked test inputs (1,644 projections, 1,113,147 boxes):

| old cell | field | single 1,977 pp | split 1,892 pp | book 96 | 1,527 tracked (boxes, %, projections) | now |
| ---: | --- | ---: | ---: | ---: | ---: | --- |
| 0 | `margin-block-start` | 3 | 3 | 1825 (1.6%) | 32336 (2.90%, 1173 docs) | row 0 |
| 1 | `margin-block-end` | 6 | 6 | 2017 (1.8%) | 33014 (2.97%, 1178 docs) | row 1 |
| 2 | `margin-inline-start` | 0 | 0 | 577 (0.5%) | 9176 (0.82%, 1025 docs) | row 2 |
| 3 | `margin-inline-end` | 0 | 0 | 192 (0.2%) | 3063 (0.28%, 1005 docs) | row 3 |
| 4 | `edges-block-start` | 558923 (46.6%) | 856365 (46.6%) | 4608 (4.1%) | 30954 (2.78%, 491 docs) | row 4 |
| 5 | `edges-block-end` | 558923 (46.6%) | 856496 (46.6%) | 4608 (4.1%) | 31961 (2.87%, 483 docs) | row 5 |
| 6 | `edges-inline-start` | 558922 (46.6%) | 856232 (46.6%) | 5634 (5.0%) | 35724 (3.21%, 556 docs) | row 6 |
| 7 | `edges-inline-end` | 558922 (46.6%) | 856232 (46.6%) | 4608 (4.1%) | 31072 (2.79%, 535 docs) | row 7 |
| 8 | `block-size` | 1199305 (100.0%) | 1837691 (100.0%) | 112726 (100.0%) | 1113030 (99.99%, 1644 docs) | row 8 |
| 9 | `inline-size` | 1199305 (100.0%) | 1837691 (100.0%) | 112726 (100.0%) | 1112919 (99.98%, 1644 docs) | row 9 |
| 10 | `border-block-start` | 558909 (46.6%) | 854516 (46.5%) | 4608 (4.1%) | 5128 (0.46%, 418 docs) | row 10 |
| 11 | `border-block-end` | 558923 (46.6%) | 856364 (46.6%) | 4608 (4.1%) | 6307 (0.57%, 416 docs) | row 11 |
| 12 | `border-inline-start` | 0 | 0 | 5154 (4.6%) | 4601 (0.41%, 405 docs) | row 12 |
| 13 | `border-inline-end` | 0 | 0 | 4608 (4.1%) | 4361 (0.39%, 401 docs) | row 13 |
| 14 | `min-inline-size` | 0 | 0 | 0 | 30 (0.00%, 13 docs) | row 14 |
| 15 | `max-inline-size` | 1 | 1 | 0 | 102 (0.01%, 18 docs) | row 15 |
| 16 | `inline-pct` | 0 | 0 | 385 (0.3%) | 133 (0.01%, 38 docs) | cold |
| 17 | `edge-pct+0` | 0 | 0 | 0 | 0 (0.00%, 0 docs) | cold |
| 18 | `edge-pct+1` | 0 | 0 | 0 | 0 (0.00%, 0 docs) | cold |
| 19 | `edge-pct+2` | 0 | 0 | 0 | 0 (0.00%, 0 docs) | cold |
| 20 | `edge-pct+3` | 0 | 0 | 0 | 0 (0.00%, 0 docs) | cold |
| 21 | `edge-pct+4` | 0 | 0 | 0 | 0 (0.00%, 0 docs) | cold |
| 22 | `edge-pct+5` | 0 | 0 | 0 | 0 (0.00%, 0 docs) | cold |
| 23 | `edge-pct+6` | 0 | 0 | 0 | 0 (0.00%, 0 docs) | cold |
| 24 | `edge-pct+7` | 0 | 0 | 0 | 0 (0.00%, 0 docs) | cold |
| 25 | `bound-pct` | 0 | 0 | 0 | 0 (0.00%, 0 docs) | cold |
| 26 | `bound-pct+1` | 0 | 0 | 0 | 0 (0.00%, 0 docs) | cold |
| 27 | `block-pct` | 0 | 0 | 0 | 0 (0.00%, 0 docs) | cold |
| 28 | `min-block` | 0 | 0 | 0 | 183 (0.02%, 67 docs) | row 16 |
| 29 | `max-block` | 0 | 0 | 0 | 47 (0.00%, 43 docs) | row 17 |
| 30 | `block-bound-pct` | 0 | 0 | 0 | 0 (0.00%, 0 docs) | cold |
| 31 | `block-bound-pct+1` | 0 | 0 | 0 | 0 (0.00%, 0 docs) | cold |
| 32 | `border-box` | 554380 (46.2%) | 849060 (46.2%) | 13346 (11.8%) | 116924 (10.50%, 1190 docs) | row 18 |
| 33 | `inline-pct-add` | 0 | 0 | 288 (0.3%) | 144 (0.01%, 46 docs) | cold |
| 34 | `block-pct-add` | 0 | 0 | 0 | 0 (0.00%, 0 docs) | cold |
| 35 | `flex-grow` | 0 | 0 | 0 | 216 (0.02%, 38 docs) | cold |
| 36 | `flex-shrink` | 0 | 0 | 0 | 104 (0.01%, 11 docs) | cold |
| 37 | `flex-basis` | 0 | 0 | 0 | 29 (0.00%, 8 docs) | cold |
| 38 | `align-self` | 0 | 0 | 0 | 1080 (0.10%, 42 docs) | cold |
| 39 | `flex-dir` | 0 | 0 | 0 | 104 (0.01%, 32 docs) | cold |
| 40 | `justify` | 1199303 (100.0%) | 1837558 (100.0%) | 102068 (90.5%) | 1020715 (91.70%, 1644 docs) | row 19 |
| 41 | `col-gap` | 0 | 0 | 0 | 166 (0.01%, 58 docs) | cold |
| 42 | `flex-line` | 0 | 0 | 0 | 64 (0.01%, 17 docs) | cold |
| 43 | `flex-wrap` | 0 | 0 | 0 | 45 (0.00%, 21 docs) | cold |
| 44 | `cross-gap` | 0 | 0 | 0 | 112 (0.01%, 46 docs) | cold |
| 45 | `grid-x` | 515928 (43.0%) | 790368 (43.0%) | 2880 (2.5%) | 37131 (3.34%, 223 docs) | row 20 |
| 46 | `grid-row` | 0 | 0 | 0 | 14562 (1.31%, 42 docs) | row 21 |
| 47 | `grid-rows` | 0 | 0 | 0 | 15526 (1.39%, 78 docs) | row 22 |
| 48 | `grid-w` | 558922 (46.6%) | 856232 (46.6%) | 4320 (3.8%) | 43874 (3.94%, 247 docs) | row 23 |
| 49 | `align-content` | 0 | 0 | 0 | 18 (0.00%, 10 docs) | cold |
| 50 | `basis-pct` | 0 | 0 | 0 | 210 (0.02%, 36 docs) | cold |
| 51 | `justify-self` | 0 | 0 | 0 | 24 (0.00%, 5 docs) | cold |
| 52 | `shrunk` | 0 | 0 | 385 (0.3%) | 1535 (0.14%, 481 docs) | cold |
| 53 | `base-first` | 554380 (46.2%) | 849060 (46.2%) | 13346 (11.8%) | 123149 (11.06%, 1189 docs) | row 24 |
| 54 | `base-last` | 554380 (46.2%) | 849060 (46.2%) | 13346 (11.8%) | 123149 (11.06%, 1189 docs) | row 25 |
| 55 | `grid-flow` | 0 | 0 | 0 | 366 (0.03%, 78 docs) | cold |
| 56 | `float` | 0 | 0 | 385 (0.3%) | 474 (0.04%, 72 docs) | cold |
| 57 | `slot (table/grid/replaced/plan)` | 601920 (50.2%) | 922624 (50.2%) | 6336 (5.6%) | 40638 (3.65%, 263 docs) | row 26 |
| 58 | `anchor-line` | 0 | 0 | 0 | 6777 (0.61%, 98 docs) | cold |
| 59 | `anchor-before` | 0 | 0 | 0 | 6139 (0.55%, 72 docs) | cold |
| 60 | `mc-width` | 0 | 0 | 0 | 12 (0.00%, 9 docs) | cold |
| 61 | `mc-count` | 0 | 0 | 0 | 81 (0.01%, 32 docs) | cold |
| 62 | `mc-gap` | 0 | 0 | 0 | 84 (0.01%, 29 docs) | cold |
| 63 | `mc-fill` | 0 | 0 | 0 | 98 (0.01%, 29 docs) | cold |
| 64 | `ratio-w` | 0 | 0 | 0 | 648 (0.06%, 153 docs) | cold |
| 65 | `ratio-h` | 0 | 0 | 0 | 648 (0.06%, 153 docs) | cold |
| 66 | `ratio-flags` | 0 | 0 | 0 | 670 (0.06%, 161 docs) | cold |
| 67 | `natural-inline+1` | 0 | 0 | 0 | 346 (0.03%, 127 docs) | cold |
| 68 | `natural-block+1` | 0 | 0 | 0 | 352 (0.03%, 130 docs) | cold |

Three things in it decided the layout:

* **42 fields are non-default on at most 0.14% of boxes anywhere** (the
  percentages and their `calc()` additions, the flex, multicol, anchor and
  ratio cells, `float`, `shrunk`, `grid-auto-flow`) and on NO box of the
  financial documents; the book's 385 margin-note floats are its whole share.
* **The other 27 are hot or structural**: the sixteen sizes and edges, the
  block clamps (read 13-23 times a box), `border-box` (86 reads a box),
  `justify` (91.7% of boxes hold 6, not the pushed 0, so as a cold field every
  box would have a record), the four grid cells and the two baselines that
  table cells fill (43-47% of the financial boxes), and the slot.
* **Reads are where they were**: ~7 reads a box of every field are whole-row
  walks (snapshots, deltas, hashes, the packed raw copy), which get cheaper
  with a shorter row; of the per-field reads, the cold fields with many --
  the edge percentages (18-23 a box), the ratio flags (49-84), the multicol
  pair (19-29), `float` (12-34) -- are read on boxes with no record, which is
  one load of the box's own row and a compare, not D1644's dependent load.

The facts (18 cells) and the text rows (`texts`, 12 cells) have cold columns
too (section 25.4); the glyph runs (three cells a glyph) have none.

### 25.1 D1774: the row and the record

* `nome.tabledata` (the module every model vocabulary already shares):
  `td-model-stride` 69 -> **28**; the slot moves to cell 26 and cell 27,
  `td-cold`, names the box's COLD RECORD in the model's tail, -1 for none. A
  record is `td-cold-tag` (-1774001), its row's address and 42 fields (44
  cells); a cold field's id is
  `td-cold-base` (2^20) plus its place, so a direct `(+ row id)` is far out
  of bounds rather than a wrong cell (it is what found the last direct uses),
  and its default follows from its place (0-15 `sz-auto`, 16-34 nought, 35-37
  -1, 38 1000, 39-41 `ca-stretch`) -- what `bm-push-bounded` always wrote.
  `td-cold-at` answers a record only where the pointer names a tag with a
  whole record after it: `bm-count` without a plan head counts the tail's
  cells as rows, and walks over every box read those pseudo-rows (a garbage
  "pointer" there reads as no record, never as an address). `td-cold-owned`
  tells a record from tail cells that hold the tag's value: the tag, then a
  real row's address whose pointer is the tag's. `td-cold-get`
  reads a field (the default where there is no record), `td-cold-put` writes
  one and appends the record the first time a value other than the default is
  written (a default written makes none); `td-field-get`/`td-field-put`
  dispatch hot and cold, `td-old-field` maps the 69-cell vocabulary that the
  plan records (`nome.layoutplans`, `nome.lengthattach`) still use as keys.
* `nome.blocklayout`: the hot fields renumbered, the cold ones `td-cold-base`
  ids; `bm-at` dispatches, `bm-put` is its writer; `bm-push-bounded` pushes 28
  cells. Every direct read and write of a cold field -- 100 sites in
  `blocklayout`, `round`, `aspectratio`, `flowpage`, `footflow`, `footpara`,
  `layoutfill`, `margin`, `tablelayout`, `layoutplans`, `lengthattach` -- goes
  through the accessors (an s-expression rewriter did the mechanical ones,
  data/d1774/coldrw.py; numeric cells by hand: `nome.aspectratio`'s 64-68 are
  `ar-cell-*`, a `(mm-row-count model 57)` in `pj-run`).
* `nome.layoutfill`: a record may only be appended once every row is in, so
  a box is filled into a one-row scratch model (`lo-facts-box` with `first` =
  the box), its 28 cells appended to the model with no record named, its
  record kept in a stash (`lo-facts-commit`), and the stash appended past the
  last row in box order (`lo-facts-cold`); the units path (D1501) carries
  each unit's stash in its record and merges them in box order, a listed box's
  own made again in place of its unit's.
* `nome.flowpage`: the packed raw model reads a cold field through the row's
  pointer into the tail it keeps (`fg-raw-field`, `fg-row-field`); the
  frame's lend (`fg-frame-lend`, `-lend-snap`) refused any differing cell in
  the tail and a box's flex direction -- a cold record's cells are now row
  cells it may lend, the flex direction still not (`fg-lend-cell-ok`). Without
  that, the financial table's one record (a box with a percentage width,
  whose raw cell the frame build writes back) made the first frame refuse its
  lend and hold the source dense beside it. `nome.footflow`'s window poison poisons a released box's record
  too.
* `nome.textpass`: the text cache's snapshots compared every cell past the
  rows as nobody's -- any change there forgets the whole cache -- and the
  records are in the tail, so a book whose 385 margin-note floats each have a
  record forgot its cache every pass: +24% instructions on book 24 and book 96
  (Rust and Go) in the first build. A record's fields are its box's now: the
  hashed snapshot folds them into the box's hash (`tc-hash-box`) and the tail
  hash passes records by (`tc-hash-tail`, `td-cold-owned`); the exact one
  compares them with the box's row and passes them by in the tail
  (`tc-tail-differs`), and a box whose record moved is not "only its block
  pending".
* The cold reads that are most of the overhead are taken on their fast path:
  `bm-at` keeps one compare for every field below the slot, `td-cold-get`
  tests the pointer cell before anything else, and `bm-resolve-edges` skips
  its ten percentage reads for a box with no record.
* The node ceiling (`lk-node-ceiling`) is the widest row a box can have, 28
  + 44 = 72 cells: 31,122,950 -> 29,826,160 nodes (`docs/limits.md`, from
  `kin/scripts/limits-table`; `api/surface.json` records the constant).

Laws: `modelmetatest`'s `test-a-cold-field-reads-what-was-last-written`
(random writes through both writers against a reference of every box's 42
cells: every field reads the last value or its default, a record exactly for
each box ever written a non-default, past the last row, no hot cell moved);
`layoutfilltest`'s units-vs-loop law with the loop committing as production
does; the fixtures that pushed a row, set a cold field and pushed another (a
record between rows) set their cold fields once every row is pushed.

### 25.2 D1775: the peaks, phase by phase

Rust live heap (D1751's counting allocator and phase marks, data/d1758's
`peakphase.rs`/`rmarks.py`/`rinv.py`, rebuilt for both trees), single table,
1,977 pages, base = main 259801891 (its driver code that of 345ec3e7f), new =
D1774 on it, the same bytes:

| phase | base MB | new MB |
| --- | ---: | ---: |
| the host's box tree and facts (before `pj-run`) | 1,059 | 947 |
| the prelude (text passes) | 1,458 | 1,264 |
| the flow's first frame | 1,454 | 1,246 |
| the rest of the flow | 1,418 | 1,230 |
| after the loop (placements .. margin boxes) | 1,421 | 1,234 |
| emission, `pf-box-rows` and the groups | 1,375 | 1,325 |
| emission, the table painter | 1,422 | 1,423 |
| emission, the pages and the file | 1,274 | 1,274 |
| **the run** | 1,458.5 | 1,423.1 |

Every phase up to the margin boxes fell 12-14% (the model is 134 MB of rows
where it was 331, and the first frame's lend holds again); emission did not
move, because the model, its facts and the line arenas are given back before
the margin boxes (D1758). **The run's peak is now emission's table painter**
(`ep-table-paint-inputs` up to `db-resolved-edges`, 1,423 MB), 13% above the
prelude's 1,264. What it holds (inventory at `ep-tp-after`): the paint
arenas -- borders 114 MB, lattice 114 (92 used), radii 73, colours 72, images
58 -- the fragments 71, the glyph runs 131, the texts 55, the nodes 64, the
boxes 41. The split report (1,892 pages) the same: every phase before
emission 2,220 -> 1,922 at the prelude (-13%), the run 2,220.5 -> 2,041.2
(-8.1%), emission's table painter (2,041) the peak. Book 96: 268.7 -> 246.7
MB (-8.2%), its peak still the rounds' end (the book has no table painter).

Go (D1715's phase harness, GOGC=10, live-heap maxima, single table 1,977
pages, data/d1774/go-phases-*.txt): the prelude 1,775 -> 1,492 (-16%), the
rounds 1,755 -> 1,365 (-22%), the rounds' end 1,527 -> 1,319, `pj-run`'s end
897 -> 966, emission 1,667 -> 1,672, emission's end 835 -> 838; the run
1,775 -> 1,672 (-5.8%), now emission's too.

### 25.3 Memory a page, CPU, instructions, 50,000 pages

Base and new interleaved, one run each (data/d1774/q-all.txt, q-tail.txt;
D1759's `mem2.sh`/`queue2.sh`, the lazy path, `/usr/bin/time -l`), load
40-140 (CPU is noisy; instructions are not). Every PDF base and new the same
bytes, Rust and Go; 40 small documents too. The four-host inventory of the
final tree: 1,834 inputs, 0 changed (run 49946479535,
data/d1774/inventory-summary.json).

| input | host | pages | live peak MB base -> new | footprint MB | CPU s | instructions |
| --- | --- | ---: | --- | --- | --- | --- |
| single table | rust | 1977 | 1458.5 -> 1423.1 (-2.4%) | 1727 -> 1563 | 31.31 -> 27.10 | 377.30 -> 365.05 G (-3.2%) |
| single table | go | 1977 | -- | 3433 -> 3205 | 54.15 -> 51.73 | 712.98 -> 702.90 G (-1.4%) |
| DSD ledger (lazy) | rust | 1977 | 1458.5 -> 1423.5 (-2.4%) | 1668 -> 1483 | 28.64 -> 25.77 | 378.19 -> 367.88 G (-2.7%) |
| split report | rust | 1892 | 2220.5 -> 2041.2 (-8.1%) | 2694 -> 2078 | 41.26 -> 38.50 | 557.83 -> 543.38 G (-2.6%) |
| book 24 | rust | 170 | 68.0 -> 64.7 (-4.9%) | 67 -> 63 | 0.72 -> 0.69 | 8.72 -> 8.65 G (-0.8%) |
| book 24 | go | 170 | -- | 157 -> 171 | 1.29 -> 1.30 | 16.32 -> 16.43 G (+0.7%) |
| book 96 | rust | 675 | 268.7 -> 246.7 (-8.2%) | 223 -> 208 | 2.73 -> 2.62 | 34.02 -> 33.82 G (-0.6%) |
| book 96 | go | 675 | -- | 665 -> 547 | 5.01 -> 4.81 | 64.45 -> 63.85 G (-0.9%) |
| single table | rust | 4639 | 3285.1 -> 3226.0 (-1.8%) | 3186 -> 3149 | 79.56 -> 61.79 | 874.12 -> 833.72 G (-4.6%) |
| DSD ledger (lazy) | rust | 4639 | 3285.1 -> 3226.7 (-1.8%) | 3170 -> 3310 | 67.84 -> 69.00 | 866.89 -> 853.27 G (-1.6%) |
| split report | rust | 4727 | 5502.8 -> 5144.2 (-6.5%) | 5305 -> 4904 | 111.27 -> 104.49 | 1412.98 -> 1373.19 G (-2.8%) |
| single table | rust | 10724 | 6470.5 -> 6373.7 (-1.5%) | 6218 -> 6114 | 153.15 -> 144.65 | 1741.33 -> 1693.15 G (-2.8%) |
| DSD ledger (lazy) | rust | 10724 | 6470.5 -> 6375.3 (-1.5%) | 6453 -> 6274 | 149.33 -> 135.68 | 1755.39 -> 1706.89 G (-2.8%) |
| split report (`--pages 10000`) | rust | 9454 | -- -> 10218.7 | -- -> 9631 | -- -> 268.86 | -- -> 2838.70 G |
| single table (`--pages 20000`) | rust | 30312 | 12854.5 -> 12794.4 (-0.5%) | 12410 -> 11672 | 369.55 -> 340.44 | 3707.75 -> 3588.35 G (-3.2%) |

Small documents (40, Rust, three interleaved rounds, CPU s): base
0.85/0.85/0.81, new 0.89/0.81/0.82; 0 of 40 differ.

Instructions fall 0.6-4.6% on every financial document and both books in
Rust and Go but book 24 in Go (+0.7%, 16.32 -> 16.43 G; book 96 in Go -0.9%):
the whole-row walks are 41 cells shorter and the cold reads take the
one-compare path. The first build was +24% on the books -- the text cache
forgetting every pass because a record is in the tail -- which section 25.1's
text-cache change removed; at 30,312 pages 3,707.75 -> 3,588.35 G (-3.2%) and 369.55 -> 340.44 s, the same bytes (`1cb7328ff967`, D1751's). The split report at 9,454 pages was run new only (D1759 measured 10,930.7 MB live on D1758's code).

**The marginal and 50,000 pages** (the single table, linear through 10,724
and 30,312 pages): live (12,794.4 - 6,373.7) / 19,588 = **0.328 MB a page** (D1759 0.326), footprint (11,672 - 6,114) / 19,588 = **0.284** (0.306); eager 50,000 pages: live 12,794.4 + 0.328 x 19,688 = **~19.2 GB** (D1759 ~19.3), footprint **~17.3 GB** (~18.4). The lazy DSD ledger's live heap equals the single table's (6,375.3 against 6,373.7 MB at 10,724 pages), so the lazy form projects the same. The marginal does not fall because the binding phase is emission's at every size, which the packing does not touch. TARGET ~0.1 MB A PAGE: NOT MET -- and the cold
fields were never the binding term at large sizes: the model is given back
before emission, and emission's paint arenas, runs and fragments (dense by
box or by glyph, whole-document) now set every size's peak.

### 25.4 What is left, in order

1. **Emission's arenas**, the new peak at every size: the paint arenas are
   dense by box -- `radii` (73 MB at 1,977 pages) on tables that draw no rounded
   corner -- so the
   same census and packing as the model's applies to them (cold columns or a
   record a box), then the paint inputs and the runs a window at a time
   (D1761's held compact page form, section 21).
2. **The facts** (18 cells, 82 MB at 1,977 pages): 12 fields constant on the
   financial documents and at most 1.04% non-default in the tracked set
   (`agg-*.txt`, facts columns 0, 5-8, 10-17) -- a prelude/flow lever, not a
   peak one while emission binds. **The text rows** (`texts`, 12 cells, 55 MB
   and live through emission): columns 7-9 and 11 (decorations, the upright
   flags) are 0 on the financial documents, 13% of boxes in the tracked set
   -- about 18 MB at 1,977 pages. The glyph runs (three cells a glyph) have no
   cold column.
3. **The table records in the model's tail** (27 cells for every table part,
   65 MB at 1,977 pages): a cell's record carries thirteen grid-only fields.
4. The window work of section 23.4 (the model and the text pass's outputs by
   window), Go's rounds, the general block flow.
## 26. BG2b-4b slice 4 prerequisite (D1783, D1784)

`spill-put` stores one byte per cell. Passing it the output of `dz-hold`
directly would truncate the header. That header contains the body length,
cut position, block lengths, and Adler-32 sums, among other fields. The
body of the record already consists of bytes. `ep-held-spill` encodes just
the header as little-endian 32-bit words and appends the payload. The
spill representation has a 60-byte header and one byte per payload cell.
The spill offset and original cell count locate each record, including
when records for adjacent pages have different lengths.

The D1769 test path lowers the body and holds its DEFLATE prefix at the
margin cut as before. It exercises the transport at verification time,
after the margin operators have been lowered. With a spill, it releases
the original prefix arena before reading the record back. With no spill,
verification consumes the original cells. The oracle compares the
reconstructed record's finished stream with `dz-zlib` of the complete
page. The normal writer still takes its stream from the ordinary deflate
window. The test path leaves projection, paint, and PDF object order
unchanged.

### 26.1 The production window boundary

`pj-one-layout` predicts that layout can finish in one pass. The round
still has to satisfy the convergence test in SPEC 2.2.1. While `fl-run`
walks the pages, its current frame may own the lent model and facts. The
flow builds the page fragment roots and frames, then restores the lent
inputs and derives the token pages and box state. The production
placement, line-window adjustment, fragment edge and page geometry
passes still run after the winner is known. The table painter and paint
index then consume document-wide placements. `pw-plan` also derives its
last-use bounds from settled placements.

The current paint-input builder visits every box. Calling it once per
64-page window would visit every box 31 times on the 1,977-page report.
The next step is to expose settled placements, line windows, and
geometry for the current window and let the table painter and
display-list index consume that range. The held body can then be parked
across windows. Before
discarding the source rows, capture each page's resource and document
records in the order the current writer uses and validate any
`tp-plain-clusters` decisions against the final map. Keep both the sink
and the document reusable until the winning round, the final glyph map,
and the margin rewrites have been checked. The miss reruns projection
over the same input and generator memo.

At this checkpoint every production render uses the existing
after-projection path, including named-page one-layout jobs. Window
release and its poison checks remain pending with production integration.

### 26.2 Transport verification

On the 182-page financial report with Liberation Sans Bold resolved, the
Go driver on main and the Go driver with the BG oracle produced PDF
SHA-256 `0ea69cbd0033ad83d39f88808a9863c95de38684d7d085cb0d0728820afbdec1`.
Both used `Engine.Render`. The oracle repeatedly used the same spill for
adjacent pages and checked each finished stream.

The local Go BG-oracle inventory reproduced all 1,834 baseline PDFs,
including all 1,527 tracked HTML inputs, 200 small documents, seven books,
and 100 SVG invoices. It found zero unbalanced content streams. The
baseline hashes came from the four-host run 49906224016. Its archived
after arm has the same runtime digest, host and generated sources, input
hashes, and resolver roots as the local baseline. The local after arm
ran the Go oracle against those hashes. See
`data/d1783/go-oracle-summary.json`.

Three Go mutants compiled and failed at render time on a 75-page-target
financial fixture. They corrupted the second byte of each header field,
reused offset zero on a later page, and moved the payload start one byte
earlier. Each reached the generated module and tripped the
finished-stream comparison.

### 26.3 Production baseline spot checks (D1784)

With the oracle off, the 1,977-page single-table report gave the same PDF
on main and D1783. The Go driver sampled the heap-objects metric every
5 ms with `GOGC=10`. These are per-phase maxima in MiB.

| Phase | Main | D1783 |
| --- | ---: | ---: |
| Before the projection prelude | 1,278.8 | 1,278.8 |
| Prelude | 1,775.0 | 1,775.0 |
| Rounds | 1,752.1 | 1,752.1 |
| After the rounds | 1,529.6 | 1,529.6 |
| Paint rows before the table painter | 1,394.7 | 1,394.7 |
| Table painter and remaining paint inputs | 1,663.2 | 1,663.2 |
| Page streams | 1,436.9 | 1,439.2 |
| File objects and return | 1,352.5 | 1,433.9 |

The sampled peak was 0.898 MiB per page in both runs. CPU (user plus
system time) was 56.68 s on main and 56.24 s on D1783. The prelude
remains the largest phase in this run.

The Rust counting allocator and D1751 phase marks agreed on both arms,
also at 1,977 pages. MiB live peaked at 1,058.8 before the prelude,
1,458.5 in the prelude, 1,454.4 building the first frame, 1,417.8 through
the rest of the flow, 1,421.0 after the round, 1,324.0 building the paint
rows, 1,422.4 in the table painter, and 1,273.8 writing streams and file
objects. The prelude peak is 0.738 MiB per page. The arena inventory at
the end of the prelude showed 377.8 MiB of model cells, 130.9 MiB of runs,
and 82.3 MiB of layout facts in use. CPU was 26.70 s on main and 27.10 s
on D1783. Both Rust PDFs matched the Go pair.

| Workload | Go median CPU, main / D1783 | Rust median CPU, main / D1783 |
| --- | ---: | ---: |
| Book, 24 chapters | 1.364 / 1.343 s | 0.666 / 0.673 s |
| Book, 96 chapters | 5.191 / 5.203 s | 2.508 / 2.534 s |
| Small docs, 40 | 1.322 / 1.305 s | 0.681 / 0.675 s |

Each median uses three interleaved runs. The PDF hashes agreed for every
pair.

The large Rust drivers use the D1751 counting allocator and phase marks
with D1758's arena inventory. Each pair ran one arm at a time, with the
starting arm alternated between workloads. CPU is user plus system time.
The split inputs use 60 body rows per table.

| Workload | Pages | Live peak MiB, main / D1783 | Live MiB/page | CPU s, main / D1783 |
| --- | ---: | ---: | ---: | ---: |
| Single table, target 2,000 | 1,977 | 1,458.5 / 1,458.5 | 0.738 | 26.70 / 27.10 |
| Split report, target 2,000 | 1,996 | 2,299.0 / 2,299.0 | 1.152 | 43.42 / 41.06 |
| Single table, target 5,000 | 4,639 | 3,285.1 / 3,285.1 | 0.708 | 74.13 / 64.79 |

Until the body emission and arena release move into the round, the
production peak remains the prelude's text work over the whole-document
model. The D1759 projection through its two largest points remains the
reference for 50,000 pages (about 19,300 MiB live and 18,400 MiB footprint
for eager and lazy alike). The 50,000-page inputs exceed the local run
budget on that projection.

## 27. Window-local paint inputs from settled placements (D1789, D1790)

### 27.1 Ownership and work

The first production cut is between page tapes. The round still finishes
before emission starts. A PDF with more than 64 pages can now give back
its paint rows after each batch of tape jobs. Operator generation for
the eligible path reads those tapes. No job can still be reading a freed
row. Text, fragments, step ownership and the table grid keep their source
ids. The display-list index has a directory at its tail mapping those ids
to the active paint slots. The existing whole-document painter needs no
directory.

D1715's first and last page give the lifetime of each box. Bucket it
once by first window in paint input rank order. Merge that list with
the previous list, dropping expired entries and clearing their slots.
This keeps root and body propagation in rank order even if fragments
arrive in another order. A box with a gap between uses stays carried.
More than 4,096 carried boxes takes the fallback. Work is linear in
boxes, placements and carried appearances. The oracle's whole-row
poison pass is confined to test builds.

For tables, index placements once by page, by box in stable page order
and by grid in original order. The last order is needed for column
positions. Keep the page model, original grid records, cut winners and
cursor of a spanning collapsed grid across the boundary. Build its
segments and donor clips only through this window's last page. A border
winner outside the active slots needs one side resolved from its source
style. Per-grid page origins start at the first relevant page, avoiding
a zero-filled prefix for every later table. Runs, fragments, grid
records, paint order and the indexes themselves still span the document.

The fast path builds box copies, backgrounds, radii and borders for
active slots. Without pictures the empty image and lattice arenas give
the same absent ids as the old dense rows. Pictures, layers and frames
still use the original painter. Other named exits cover direct display
lists, SVG preparation and other formats, a single window, tags and
controls, effects and groups, clip data (including masks, transforms
and collapsed tracks), column rules, interleaved grids, excessive carry
and incompatible placement or canvas lifetimes. The BG oracle admits
one-window PDFs too. Every tape cell and page span must agree with the
whole painter and with its released colour and border rows poisoned.

The work law places boxes in reverse order and carries another from the
first to the last page. It checks page lookup and expiry against those
placements. At 4,096 and 16,384 pages the index and merge inspect
12,289 and 49,345 candidates (4.02×, bound 8×). Reintroducing a full box
scan per window gives 274,497 and 4,243,905 (15.46×). Expiring boxes on
their last page also fails the law. Disabling suppression of the ordinary
borders in a collapsed grid breaks the tape comparison. All three
mutants compiled and reached the Go output.

### 27.2 Measuring the cut

The paired drivers compare the paint change to 11fe4dc6a, including
D1793 deflater reuse and D1795 table storage. Rust uses the D1750 counting
allocator and phase marks with D1758's arena inventory. The file mark
uses the extra seven deflater arguments at the same call site. Go uses the
[D1789 sampler](data/d1789/gomarks.sh) over D1715's marks. Its peaks
include garbage awaiting collection. It samples heap object bytes every
5 ms and at phase boundaries. The last collection's live bytes and the
heap goal are separate counters. Neither series measures resident pages.
Peak process footprint comes from macOS time -l.

One large render ran at a time. Inputs came from financial.py with the
indicated page targets, split tables of 60 body rows or --shadow dsd.
The 30,312-page input uses --pages 20000. The lazy driver switch
NOME_RENDER_LAZY=1 uses the engine render entry point for both eager
HTML and declarative shadow DOM. This DSD case differs from the CSV
cursor in D1786. The engine still needs the complete layout. The driver
stream was hashed and discarded. CPU is user plus system seconds.
Large pairs are single observations, interleaved across hosts and cases.
Books and 40 smalldoc.py inputs use three interleaved comparisons of
the per-process arm. Small changes in individual large runs are noisy.

Each pair below is before / after. Peak and MiB/page are live Rust
allocations or sampled Go heap objects. Footprint is the OS peak in MiB.
For 40 separate small jobs, peak is the largest individual peak and
MiB/page divides the sum of individual peaks by total pages over three
runs. Their footprint was not collected. Book memory is the last pair.
The main comparison uses GOGC=20 on both Go arms with a 12,500 MiB soft
target and a 3,600 s stage limit. Two Go baselines in the earlier series
exhausted the default 300 s timer before repeating. All completed
before/after streams agreed across Rust and Go for each input.

| Input and target | Host | Actual pages | Peak MiB | MiB/page | Footprint MiB | CPU s |
| --- | --- | ---: | ---: | ---: | ---: | ---: |
| Single 2000 | Rust | 1977 | 1426.1 / 1224.0 | 0.721 / 0.619 | 1066.0 / 945.8 | 24.18 / 24.21 |
| Single 2000 | Go | 1977 | 1713.9 / 1558.6 | 0.867 / 0.788 | 2014.4 / 1748.3 | 47.16 / 46.15 |
| Single 5000 | Rust | 4639 | 3232.8 / 2752.2 | 0.697 / 0.593 | 2792.0 / 2262.6 | 59.12 / 57.13 |
| Single 5000 | Go | 4639 | 4021.8 / 3764.6 | 0.867 / 0.812 | 4597.8 / 4136.5 | 109.41 / 105.09 |
| Single 10000 | Rust | 10724 | 6387.7 / 5417.3 | 0.596 / 0.505 | 5130.2 / 5119.5 | 119.84 / 119.89 |
| Single 10000 | Go | 10724 | 8140.0 / 7477.3 | 0.759 / 0.697 | 9804.9 / 8287.8 | 224.3 / 219.08 |
| Single 20000 | Rust | 30312 | 12825.4 / 10895.7 | 0.423 / 0.359 | 11439.1 / 10285.2 | 275.66 / 265.76 |
| Single 20000 | Go | 30312 | 13704.7 / 13023.2 | 0.452 / 0.43 | 14227.2 / 13345.1 | 553.62 / 528.07 |
| Split 2000 | Rust | 1996 | 2133.2 / 1926.6 | 1.069 / 0.965 | 1647.6 / 1534.7 | 38.53 / 37.32 |
| Split 2000 | Go | 1996 | 2620.1 / 2619.3 | 1.313 / 1.312 | 2892.8 / 2898.5 | 74.53 / 71.81 |
| Split 5000 | Rust | 4986 | 5322.3 / 4802.5 | 1.067 / 0.963 | 4474.9 / 4172.1 | 101.71 / 100.2 |
| Split 5000 | Go | 4986 | 6720.4 / 6213.0 | 1.348 / 1.246 | 7551.1 / 7141.8 | 178.66 / 181.95 |
| Split 10000 | Rust | 9971 | 10623.3 / 9570.9 | 1.065 / 0.96 | 9939.0 / 9011.4 | 214.96 / 211.43 |
| Split 10000 | Go | 9971 | 12533.6 / 11876.2 | 1.257 / 1.191 | 12945.0 / 12503.9 | 411.65 / 395.04 |
| DSD 5000 | Rust | 4639 | 3233.5 / 2752.2 | 0.697 / 0.593 | 2426.2 / 2237.9 | 57.11 / 57.35 |
| DSD 5000 | Go | 4639 | 4006.8 / 3764.3 | 0.864 / 0.811 | 4628.8 / 4137.2 | 106.93 / 106.43 |
| DSD 10000 | Rust | 10724 | 6389.3 / 5419.1 | 0.596 / 0.505 | 6283.1 / 4549.6 | 125.76 / 118.27 |
| DSD 10000 | Go | 10724 | 8140.7 / 7477.4 | 0.759 / 0.697 | 9673.6 / 8256.2 | 224.83 / 222.61 |
| Book 24 | Rust | 170 | 65.2 / 65.2 | 0.384 / 0.384 | 63.6 / 59.7 | 0.66 / 0.66 |
| Book 24 | Go | 170 | 86.2 / 86.2 | 0.507 / 0.507 | 96.8 / 96.6 | 1.21 / 1.2 |
| Book 96 | Rust | 675 | 248.7 / 248.7 | 0.368 / 0.368 | 196.4 / 196.9 | 2.59 / 2.55 |
| Book 96 | Go | 675 | 337.6 / 339.6 | 0.5 / 0.503 | 355.2 / 358.5 | 4.54 / 4.51 |
| Small × 40 | Rust | 42 | 5.8 / 5.8 | 4.836 / 4.855 | - / - | 0.71 / 0.7 |
| Small × 40 | Go | 42 | 10.4 / 8.8 | 6.481 / 6.437 | - / - | 1.36 / 1.4 |

[Measurements and per-phase maxima](data/d1789/measurements.txt) include
the SHA-1 of each driver's integer stream. The phase columns run from
input through prelude, rounds, post-round projection, paint preparation,
table painting, file setup, pages and return. Rust includes file setup
in the preceding phase. A dash in the table phase means the window
painter runs inside the pages phase. Go counts common setup separately
under file. The execution path matters when comparing these columns.

The 1,977-page Rust peak moves from 1,426.1 MiB in the table painter to
1,224.0 in the prelude. The pages phase, including window painting,
takes 1,120.9. At 10,724 pages post-round work overtakes the prelude
by 1.5 MiB. At 30,312 pages the Rust run again peaks **after the
rounds**, between the image and fragment-edge marks, at 10,895.7 MiB.
The prelude is close at 10,745.1. The end-of-loop inventory includes
1,422.5 MiB of model, 1,201.7 of runs, 835.5 of fragments and 740.9 of
facts by capacity. Go peaks in the prelude at 13,023.2 MiB. All page
work fits under the projection peak. The 30,312-page CPU observations
are 3.6% lower for Rust and 4.6% lower for Go. The earlier series had
higher Rust CPU at this size, so these timings support no general
speedup claim.

### 27.3 Go heap and the 50,000-page estimate

In the earlier series against e88ea396e, the default Go collector allowed the heap to approach twice the previous
collection's live bytes. With the old painter at 1,977 pages, the largest
live reading was 1,450.3 MiB, the largest goal 2,900.9 and the sampled
peak 2,891.6. At GOGC=20 the same code reached 1,438.9 live, 1,728.8 goal
and 1,728.4 sampled, costing 45.33 s against 44.92 s. The large excess
here is GC headroom. A second copy of every live arena would have shown
up in the live reading.

D1786 used staged Expand, Resolve, Project and EmitTo, GOGC=50 and a
12 GiB soft target. It also extrapolated Go from a shorter, steeper
interval because the large Go jobs hit its guard. For a separate check,
the financial Go command ran against the before/after sources on
334b33223 with that same soft target. At 1,977 pages the original
painter took 2,731.3 MiB footprint and 47.33 s at 50. The new painter
took 2,611.1 MiB and 49.34 s at 50, then 2,174.3 MiB and 51.81 s with
GOGC unset and the command's new default of 20. The original painter
at 20 took 2,328.4 MiB and 50.97 s. At 10,724 pages the new command at
20 reached 9,132.7 MiB and 229.79 s. The PDFs matched D1786's SHA-256
digests. This setting belongs to the standalone financial command.
An explicit GOGC wins and the library leaves the process policy alone.

Use the two largest completed eager points, 10,724 and 30,312 actual
pages. Add 19,688 times their per-page slope to the last point. For
lazy DSD carry over its measured difference at 10,724 pages. These are
extrapolations of the render drivers. The staged command and the CSV
cursor have different retention. GC soft limits, allocator size classes,
row density and a change of peak phase can all move the answer.

| Host | Marginal heap / footprint MiB per page | Eager heap / footprint MiB | DSD heap / footprint MiB | Eager / DSD CPU s |
| --- | ---: | ---: | ---: | ---: |
| Rust | 0.280 / 0.264 | 16,402 / 15,477 | 16,404 / 14,907 | 412 / 411 |
| Go | 0.283 / 0.258 | 18,597 / 18,428 | 18,598 / 18,397 | 839 / 842 |

That is about 16.2 / 15.6 decimal GB of footprint for Rust and
19.3 / 19.3 GB for Go. The difference between Rust footprints reflects
noise in the OS peak at 10,724 pages. The live projections differ by
less than 2 MiB. At 30,312 pages Go's soft target already constrains
collection. Its estimated slope is especially uncertain. Both projected
heaps exceed this run's budget. ST7 remains open. The next cut needs
the round's placements, runs and fragment state to become window-owned
too, so the tape producer can operate inside the round without retaining
the whole projection alongside it.

## 28. The post-round projection by window (D1805, D1806)

### 28.1 Which rows have a last reader

The split between the last round and paint is still real. Layout needs
the round's page and band digests before it can declare a winner. The
table painter asks for the last position of each column line, potentially
from a later window. Margin content can change the final ToUnicode map.
The implementation keeps three pieces across this interval.

* The last round still builds fragments, links and scratch placements.
  Borrow the latter for the lifetime check and joined strips and release
  them. Walk the page roots again, at most 64 at a time. Each walk starts
  at its first root. The geometry lookup is restricted to those pages and
  must hit the frame cache. Keep a paragraph's next line and the first
  values for each repeating box and break token. A repeat copies five
  fields and retains its own geometry adjustment.
* Each placement becomes a page, source box and shape number. The shape
  owns its two coordinates, paint geometry and line window. A bounded
  search compares the retained fields before sharing a record. A miss
  adds a record. The number of distinct shapes can still be linear, and
  a split report shares fewer records than a single ledger. The grid,
  bookmark and paint indexes read this representation. For the tape jobs
  the sorted placement lists still contain global ordinals. Subtract the
  batch start in the binary search and never read a page outside the
  expanded interval.
* The final text pass still writes dense runs. When it predicts just one
  layout with no footnotes, the flow cannot bind a call from these runs.
  Above a million cells, encode them before the round. Smaller eligible
  jobs encode at handoff. A nonnegative x below 65,536 and y below 32,768
  fit in one word. A one-character source cluster and its plain bit do too.
  Escapes keep full coordinates and complex source records. On reflow or
  fallback, restore all text rows with relocated offsets. After margin
  layout, build the plain-cluster lookup once and mark just the active
  runs before painting each batch.

Only the host knows that a document belongs to a render. Its one extra
argument protects reusable projections. D1789's painter exclusions still
apply, as do the single-window limit and D1743's final-pass restriction.
The public projection and direct display lists remain whole.
The first applicable reason in `pj-batch-reason` chooses the ordinary
projection. A job can still use the D1789 painter when that painter's
own conditions hold.

| Reason | What prevents the cut |
| --- | --- |
| `pj-why-reusable` | The caller retains the projection or the job fits in one window. |
| `pj-why-round` | The final text or single-layout prediction is absent, or another layout ran. |
| `pj-why-extra-placements` | Inline atomics, inline rectangles, text links or CSS picture data need other rows. |
| `pj-why-text-record` | Math, decorations, clipping, upright flags or a variable-length tail need another run format. |
| `pj-why-frame` | At least one page lacks a cached geometry. |
| `pj-why-position`, `pj-why-multicol` | Positioned or multicolumn descendants have their own placement pass. |
| D1789 `ep-why-*` | Direct output, structure or forms, effects, clips, pictures, column rules, interleaved grids, excessive carry or incompatible page coverage. |

The BG build checks placement order, coordinates, fragment paint fields
and line windows against the whole post-round stage. It also runs the
tape comparison after poisoning earlier occurrences, the shapes and line
windows with no further use, and the glyph segments of expired boxes.
The table painter can still use its separate reference. The four-host
split report compares the single-use PDF to the staged Go oracle.
The initial comparison caught the block strip's missing axis, which made
the first ledger page draw additional clips.

### 28.2 Work and measurements

The expansion law checks every page and box id with source order reversed
and all pages sharing one shape. The loop visits 4,096 and 16,384 rows.
An additional full directory walk per batch gives 266,240 and 4,210,688
visits, a ratio of 15.82 against the bound of 8. The production loop
has a ratio of 4.

A change from strict to inclusive comparison at the strip-axis field
and a modulus of 65,535 in the glyph decoder each compiled and tripped
the whole-tape comparison on a 131-page ledger. The clean render and
the BG build both produced stream SHA-1
`259241e5547620b6f1a87c90e420c637b5e9b7dc`.

The before driver is 09a42538c. Both builds use §27's instrumentation.
For Rust, add the D1758 counting allocator, insert the D1750 marks
with the extended deflater call and run D1758's arena inventory.
For Go use the [phase sampler](data/d1789/gomarks.sh). The Rust build also marks the
boundaries of packing and the post-round walk. The live counter includes outstanding
allocations at their requested size. The arena inventory lists reserved
and used space at selected marks. Go samples heap object bytes every
5 ms and at stage boundaries with GOGC=20 and GOMEMLIMIT=12500MiB.
The sampled maximum includes garbage. The OS footprint can be lower
than either heap reading.

One large render ran at a time. The reporting unit is an actual page.
The three single tables use financial.py targets 2000, 10000 and
20000. Split uses targets 2000 and 10000 with 60 rows per table.
The shadow ledger uses --shadow dsd. NOME_RENDER_LAZY=1 invokes the
render entry point for both eager HTML and lazy DSD. A staged projection
or the CSV cursor would have different ownership. Hash and discard
the driver stream. CPU is user plus system seconds from macOS time -l.
Large cases are individual observations interleaved across cases,
hosts and builds. CPU and footprint can move with system load.
Books and the per-process arm of bench/path10x/smalldocs.sh use
three interleaved trials, alternating the build order. Report medians.
For the 40 small documents, CPU is summed, peak is the largest
per-process peak and memory per page divides summed peaks by total
pages. The measurements include startup.

[Measurements](data/d1805/measurements.txt) include all phase maxima,
footprints, instruction counts, stream hashes and projection sizes.
[Phase marks and arena inventory](data/d1805/arenas.txt) retain the
breakdown around the large peaks. Each pair below is before / after.

| Workload | Pages | Heap MiB | MiB/page | MB/page | Footprint MiB | CPU s |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Ledger 2k Rust | 1977 | 1237.4 / 1224.0 | 0.626 / 0.619 | 0.656 / 0.649 | 898.4 / 972.7 | 25.49 / 25.59 |
| Ledger 2k Go | 1977 | 1562.7 / 1591.1 | 0.790 / 0.805 | 0.829 / 0.844 | 1770.1 / 1767.7 | 46.67 / 46.48 |
| Ledger 10k Rust | 10724 | 5461.7 / 5415.8 | 0.509 / 0.505 | 0.534 / 0.530 | 4596.2 / 4849.5 | 117.68 / 123.82 |
| Ledger 10k Go | 10724 | 7477.5 / 7187.0 | 0.697 / 0.670 | 0.731 / 0.703 | 8259.3 / 7614.4 | 276.11 / 316.05 |
| Ledger 30k Rust | 30312 | 10972.2 / 10745.1 | 0.362 / 0.354 | 0.380 / 0.372 | 10147.2 / 10269.0 | 411.04 / 371.11 |
| Ledger 30k Go | 30312 | 12993.2 / 13006.5 | 0.429 / 0.429 | 0.449 / 0.450 | 13324.8 / 13326.3 | 741.22 / 723.08 |
| Split 2k Rust | 1996 | 1939.2 / 1926.6 | 0.972 / 0.965 | 1.019 / 1.012 | 1692.4 / 1499.9 | 40.97 / 40.67 |
| Split 2k Go | 1996 | 2619.3 / 2522.3 | 1.312 / 1.264 | 1.376 / 1.325 | 2826.5 / 2789.7 | 71.31 / 73.26 |
| Split 10k Rust | 9971 | 9589.4 / 9570.9 | 0.962 / 0.960 | 1.008 / 1.007 | 8976.3 / 9084.3 | 294.44 / 315.51 |
| Split 10k Go | 9971 | 11876.6 / 11876.9 | 1.191 / 1.191 | 1.249 / 1.249 | 12500.6 / 12507.7 | 597.12 / 697.66 |
| DSD 10k Rust | 10724 | 5462.9 / 5415.8 | 0.509 / 0.505 | 0.534 / 0.530 | 4604.4 / 4383.7 | 145.62 / 159.52 |
| DSD 10k Go | 10724 | 7477.5 / 7199.7 | 0.697 / 0.671 | 0.731 / 0.704 | 8281.4 / 7694.5 | 314.43 / 321.97 |
| Book 24 Rust | 170 | 66.4 / 66.4 | 0.391 / 0.391 | 0.410 / 0.410 | 64.3 / 62.4 | 1.00 / 1.01 |
| Book 24 Go | 170 | 73.2 / 73.2 | 0.431 / 0.431 | 0.452 / 0.452 | 90.1 / 94.6 | 1.93 / 1.97 |
| Book 96 Rust | 675 | 250.0 / 250.0 | 0.370 / 0.370 | 0.388 / 0.388 | 191.4 / 201.9 | 3.78 / 3.92 |
| Book 96 Go | 675 | 340.2 / 339.3 | 0.504 / 0.503 | 0.528 / 0.527 | 355.5 / 388.7 | 8.40 / 8.04 |
| Small ×40 Rust | 42 | 7.2 / 7.2 | 6.179 / 6.181 | 6.479 / 6.481 | 10.4 / 10.1 | 0.69 / 0.70 |
| Small ×40 Go | 42 | 8.6 / 8.9 | 7.040 / 7.114 | 7.382 / 7.460 | 15.9 / 16.0 | 1.79 / 1.79 |

### 28.3 Where the peak moved

Phase maxima are in MiB. Host ends on entry to the projection loop.
Post covers settlement through entry to emission. Setup covers the
start of emission through the first page batch. Finish includes the
final file operations for Rust and the sample after emission for Go.

| Workload | Count | Host | Prelude | Rounds | Post | Setup | Pages | Finish |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Ledger 2k Rust | 1977 | 947.0 / 947.0 | 1224.0 / 1224.0 | 1237.4 / 1139.1 | 1204.6 / 1109.8 | 790.4 / 628.0 | 1120.9 / 968.0 | 809.7 / 646.5 |
| Ledger 2k Go | 1977 | 1125.6 / 1125.6 | 1517.5 / 1591.1 | 1562.7 / 1401.3 | 1408.3 / 1312.4 | 1105.9 / 882.3 | 1340.8 / 1137.6 | 1277.3 / 965.3 |
| Ledger 10k Rust | 10724 | 4186.6 / 4186.6 | 5415.8 / 5415.8 | 5461.7 / 5128.7 | 5417.3 / 4998.4 | 3575.3 / 2808.9 | 4948.2 / 4189.9 | 3781.5 / 3015.1 |
| Ledger 10k Go | 10724 | 4755.8 / 4755.8 | 6764.8 / 7095.3 | 7477.5 / 7187.0 | 6501.1 / 6056.4 | 5186.0 / 4108.1 | 5924.1 / 4857.7 | 4052.9 / 3279.3 |
| Ledger 30k Rust | 30312 | 8650.4 / 8650.4 | 10745.1 / 10745.1 | 10972.2 / 10334.3 | 10895.7 / 10108.0 | 7244.4 / 5618.0 | 9855.9 / 8236.7 | 7605.1 / 5978.3 |
| Ledger 30k Go | 30312 | 9483.5 / 9483.5 | 12993.2 / 13006.5 | 12333.1 / 12311.8 | 12798.5 / 11868.6 | 10093.0 / 8542.8 | 12031.4 / 10023.7 | 11668.1 / 9303.0 |
| Split 2k Rust | 1996 | 1481.1 / 1481.1 | 1926.6 / 1926.6 | 1939.2 / 1796.9 | 1884.5 / 1737.8 | 1233.2 / 1032.7 | 1645.4 / 1460.8 | 1280.5 / 1080.6 |
| Split 2k Go | 1996 | 1649.9 / 1736.8 | 2375.7 / 2493.7 | 2619.3 / 2522.3 | 2479.2 / 2125.7 | 1714.8 / 1498.7 | 1996.3 / 1749.3 | 1852.5 / 1701.2 |
| Split 10k Rust | 9971 | 7202.1 / 7202.1 | 9570.9 / 9570.9 | 9589.4 / 8895.4 | 9412.7 / 8851.1 | 6205.9 / 5368.1 | 7766.2 / 6938.1 | 6333.5 / 5495.9 |
| Split 10k Go | 9971 | 8456.3 / 8456.3 | 11876.6 / 11876.9 | 11859.2 / 10881.1 | 11480.4 / 10866.8 | 9261.8 / 8234.0 | 9686.4 / 8762.0 | 9521.7 / 5765.7 |
| DSD 10k Rust | 10724 | 4186.6 / 4186.6 | 5415.8 / 5415.8 | 5462.9 / 5129.9 | 5419.1 / 5000.2 | 3577.0 / 2810.5 | 4949.8 / 4191.5 | 3783.1 / 3016.8 |
| DSD 10k Go | 10724 | 4755.8 / 4755.8 | 6764.9 / 7095.2 | 7477.5 / 7199.7 | 6547.0 / 6048.7 | 5186.6 / 4100.6 | 5905.3 / 4846.2 | 4051.2 / 3282.7 |
| Book 24 Rust | 170 | 25.1 / 25.1 | 57.1 / 57.1 | 66.4 / 66.4 | 63.9 / 63.9 | 26.9 / 26.9 | 56.2 / 56.2 | 33.3 / 33.3 |
| Book 24 Go | 170 | 26.6 / 26.8 | 73.2 / 73.2 | 68.0 / 67.8 | 67.7 / 68.4 | 39.1 / 40.8 | 67.7 / 65.4 | 36.2 / 35.5 |
| Book 96 Rust | 675 | 83.2 / 83.2 | 201.8 / 201.8 | 250.0 / 250.0 | 239.4 / 239.4 | 98.9 / 98.9 | 143.3 / 143.3 | 111.5 / 111.5 |
| Book 96 Go | 675 | 97.1 / 96.3 | 306.0 / 305.6 | 340.2 / 339.3 | 309.8 / 309.9 | 152.8 / 151.0 | 163.3 / 164.2 | 108.7 / 118.5 |
| Small ×40 Rust | 42 | 2.3 / 2.3 | 2.5 / 2.5 | 2.4 / 2.4 | 2.4 / 2.4 | 2.3 / 2.3 | 7.2 / 7.2 | 3.6 / 3.6 |
| Small ×40 Go | 42 | 3.5 / 3.6 | 4.0 / 3.9 | 3.8 / 3.7 | 3.9 / 3.7 | 7.3 / 7.3 | 8.6 / 8.9 | 5.6 / 4.8 |

Rust peaks at 10,745.1 MiB before packing on the 30,312-page ledger.
The two builds reach the same prelude high. The repeat of the baseline
puts the round peak at 10,972.2 MiB, above §27's 10,744.4. The later
10,895.7 MiB peak reproduces exactly. The figures above use this
paired baseline throughout. At prelude exit the layout model still
reserves 1,440.6 MiB, facts 740.9, nodes 576.2 and style 561.4. By
the end of the flow, fragment storage reserves 835.5, round line
windows 250.9 and round placements 154.8. The post-round producer
itself peaks at 9,643.0 after the eligibility check and strip walk.

At emit entry, the projection shrinks from 3,044.6 to 1,418.2 MiB.
These are the reserved MiB of its main arenas.

| Input | Glyphs | Fragments | Placements | Line windows | Text records |
| --- | ---: | ---: | ---: | ---: | ---: |
| Ledger 30k | 1,170.5 / 596.5 | 774.0 / 15.3 | 125.4 / 76.5 | 250.9 / 6.1 | 493.9 / 493.9 |
| Split 10k | 1,052.4 / 534.5 | 542.8 / 308.6 | 97.4 / 83.1 | 194.8 / 123.4 | 433.6 / 433.6 |

The large ledger has 6,575,943 occurrences and 160,436 stored shapes.
The large split report has 5,105,974 occurrences and 3,235,570 shapes.
Its projection goes from 2,464.0 to 1,626.4 MiB. Duplicate geometry is
a useful saving on ledgers. It cannot be relied on for an asymptotic
bound. The table grids, per-box text records, encoded glyphs and the
input to the last round also grow with the document.

Go peaks in the prelude at 30,312 pages. Its sampled heap rises by
13.3 MiB even though the post-round peak falls by 929.9 MiB and the
page-writing peak by 2,007.7 MiB. At 10,724 pages the high is still
in the round, both on eager and DSD input. Packing can temporarily
put the new stream beside garbage from the previous pass. The split
report also peaks in the prelude at 9,971 pages. All six large cases
took the directory path. The two books retained the ordinary projection
and small jobs fit one window.

Treat the CPU column with care. At 30,312 pages retired instructions
rose from 3.514 to 3.537 trillion on Rust and from 6.853 to 6.901
trillion on Go, despite lower CPU seconds on both. The 10,724-page Go
ledger took 14% more CPU seconds and the large Go split report 17%
more, with instruction increases below 1% and slightly fewer cycles on
both. The paired readings give no consistent speedup. The short tests
also include the per-process timer's rounding to hundredths of a second.

### 28.4 Estimating 50,000 pages

Use the slope between 10,724 and 30,312 actual ledger pages and extend
by 19,688 pages. For lazy DSD add the measured difference at 10,724
pages. The GC soft target, system load and any change in row density
or in the limiting phase can move these estimates.

| Host | Marginal heap / footprint MiB per page | Eager heap / footprint MiB | Lazy heap / footprint MiB | Eager / lazy CPU s | Eager / lazy footprint GB |
| --- | ---: | ---: | ---: | ---: | ---: |
| Rust before | 0.281 / 0.283 | 16,511 / 15,727 | 16,512 / 15,735 | 706 / 734 | 16.5 / 16.5 |
| Rust after | 0.272 / 0.277 | 16,102 / 15,716 | 16,102 / 15,250 | 620 / 655 | 16.5 / 16.0 |
| Go before | 0.282 / 0.259 | 18,537 / 18,416 | 18,537 / 18,438 | 1209 / 1247 | 19.3 / 19.3 |
| Go after | 0.297 / 0.292 | 18,856 / 19,067 | 18,868 / 19,148 | 1132 / 1138 | 20.0 / 20.1 |

The estimated Go heap rises because the measured 10,724-page peak
fell and the 30,312-page peak barely moved. Extending the resulting
steeper slope through a change of peak phase is especially uncertain.
The footprint differences between eager and lazy reflect the single
DSD comparison. The largest measured OS footprint was 13,326.3 MiB.
Neither 50,000-page projection fits the budget for a direct run.

D1760's target of roughly 0.1 MB per page remains open for both forms.
The next large allocation to tackle is the prelude's overlap of model,
facts and dense text before the final pass gives back its scratch.
Encoding at the producer would also avoid allocating the packed copy
beside all the dense glyphs. Moving these costs alone would expose the
round peak. Production layout still needs a way to retire fragments,
line bands and page geometry before the last round has ended. The
staged cursor and a measured 50,000-page render remain separate work.

[Inventory run 51116352720](https://github.com/3sln/nome/actions/runs/51116352720)
compared the working snapshot to 09a42538c with --expect-identical.
[All 1,834 inputs](data/d1805/inventory-summary.json) were unchanged
across Go, Rust, Java and C#. The large paired driver streams and
short comparisons provide a separate check of the render entry point.

## 29. The projection prelude and the last reader of a trial fragment (D1809, D1810)

### 29.1 Which rows coexist

At the start of the final pass we know column widths. We do not yet
know where a page ends. Cutting this pass at physical page numbers
would require solving the page breaks first. We can instead use the
existing postorder traversal and cut at paragraph boundaries. Each
paragraph reports the text boxes it wrote. Replayed paragraphs get
their list from the cache record. The serial pass encodes those boxes
after 65,536 dense run cells or 1,024 text rows, whichever comes first,
and flushes the remainder at the end. One large paragraph can exceed
the budget. The pass still assigns glyphs in the original order.

The per-box index remains dense. Offsets now name the packed stream,
which can be in a different order from the box numbers. On a late
complex row, decode earlier batches after the current dense runs.
Only the earlier boxes need their offsets changed. One temporary list
of retired text box IDs allows this recovery in one walk. The final
pass also releases the previous snapshot once it has computed taint.
The next pass, if needed, must rebuild. The BG oracle saves the dense
rows, poisons each used run buffer and compares every decoded cell,
including the relocated pointers, before the ordinary projection and
tape comparisons. The latter use their own box-order encoding.

Facts are compacted immediately before entering the projection loop
on the render path. The first fifteen fields range over at most four
values each. Pack them in thirty bits and keep the out-of-flow flags
and both insets at full width. A count at the end distinguishes the
four-cell form by its odd length. The parallel fill, merges and viewport
refill still build eighteen cells per box. Snapshot comparison reads
the physical stride. The oracle compares every decoded fact with the
fill after poisoning the discarded cells. The round replay poisons
released boxes at the new stride.

A predicted single layout excludes floats. Frame feedback requires a
difference between a paragraph's nominal and actual widths. Check
coverage once per page and compare the nominal widths to the at most
sixteen cached geometries. On a match, the round needs neither the
placement-sized line windows nor the band index. The BG build computes
the full feedback, checks emptiness and poisons those windows.

The page map already marks every reached fragment. It becomes a
forwarding table after the state, tokens, edge completion, joined strips
and slice count have consumed the original numbering. Slide reached
fragments down once and relocate each child link and page root once.
This also handles shared link ranges. The oracle poisons the vacated
tail and compares the resulting batch directory against the saved
unpruned tree. This cut reduces what the post-round producer holds.
The trial allocations still contribute to the peak during flow.

| Condition | Path retained |
| --- | --- |
| Reusable projection or out-of-domain fact | Dense facts. |
| D1743 prediction fails, line clamp retries, math tail, parallel paragraph output or non-caching pass | Ordinary text pass. |
| Decoration, clipping or upright data found in a batch | Restore the prefix, finish dense. |
| Later layout or §28 paint exclusion | Restore dense runs as needed. The smaller facts remain usable. |
| Floats, varying geometry, absent frame cache entry or differing paragraph width | Full feedback. |
| No eligible page batches or incomplete fragment page map | Original fragment numbering. |

### 29.2 Checks and measurements

The work law writes text in reverse box order and decodes in source
order, checking each glyph and x coordinate. It counts visits to the
new rows at validation and encoding. No batch scans the earlier rows
unless a late escape ends streaming. The facts pass, frame comparison
and fragment relocation run outside the batch loops.

At 4,096 and 16,384 rows the encoder visits 8,192 and 32,768 rows
respectively. A mutant that reads each retired ID again before every
flush and validates line count, glyph offset and source pointer adds
four reads per previous row. For batches of 64 one-glyph rows and
B batches that is 4 × 64 × B(B−1)/2 extra reads. Totals of 524,288
and 8,388,608 give 16× against a bound of 8×. Even scanning the IDs
alone gives 137,216 and 2,121,728. Both mutants compiled and failed
the scaling law. A separate law forces a late decoration and checks
both glyphs, the source code point and the decoration by their current
offsets.

Three more compiled mutants failed on the BG Go driver with the
100-page target split report. Changing the flags radix from four to
three failed the full fact comparison. Overwriting the last cell of
each packed segment failed dense reconstruction. Forwarding every
other page root addressed a discarded fragment. Each mutant was
verified in emitted Go after removing the stamp. The clean re-emission
matched the saved generated tree.

[Inventory run 51174960654](https://github.com/3sln/nome/actions/runs/51174960654)
compared the rebased candidate against d2d317c0e. All
[1,834 inputs](data/d1809/inventory-summary.json) were unchanged
across four hosts. The [earlier run](https://github.com/3sln/nome/actions/runs/51156562482)
against 7d9d1238e also passed.

### 29.3 Cost of a render

Use §28's render drivers with the D1758 counting allocator, D1750
phase marks and D1758 arena inventory on Rust and §27's Go sampler
at 5 ms intervals and phase boundaries. GOGC=20 and GOMEMLIMIT=12500MiB.
Rust counts outstanding requested bytes. Go samples heap object bytes
including garbage. Footprint is the separate macOS time -l peak.
CPU adds user and system seconds. All runs use NOME_RENDER_LAZY=1,
including the eager HTML, to give the projection to a render. The
lazy input uses financial.py --shadow dsd. Split has 60 rows per
table. Single 30k is a target of 20,000. Use the actual output page
count for every denominator.

The performance pair isolates D1809 on 7d9d1238e, before rebasing
onto D1807/D1808's column balancing change.
One large render at a time, hashing and discarding the integer stream.
Large observations are single trials per build, interleaved across
cases and hosts, with some single-table baselines taken while the
candidate was building. For benchbook.py and the one-process-per-file
arm of bench/path10x/smalldocs.sh, use the test resource root and
three alternating trials. Take medians, summing CPU and instructions
over the 40 small documents and taking the largest process peak.
Divide the sum of their process peaks by the 42 pages for MB/page.
The small digest hashes the ordered concatenation of driver SHA-1s.

[Measurements](data/d1809/measurements.txt) give every trial and
[arena inventories](data/d1809/arenas.txt) give the underlying phase
marks and per-arena reserved and used MiB. Pairs are before / after.

| Workload | Pages | Heap MiB | MB/page | Footprint MiB | CPU s |
| --- | ---: | ---: | ---: | ---: | ---: |
| Ledger 2k Rust | 1,977 | 1,224.0 / 1,075.1 | 0.649 / 0.570 | 877.4 / 790.8 | 31.21 / 31.16 |
| Ledger 2k Go | 1,977 | 1,591.0 / 1,281.2 | 0.844 / 0.680 | 1,805.4 / 1,462.0 | 60.46 / 60.33 |
| Ledger 10k Rust | 10,724 | 5,415.8 / 4,840.6 | 0.530 / 0.473 | 4,139.7 / 3,687.2 | 156.22 / 142.48 |
| Ledger 10k Go | 10,724 | 7,199.7 / 6,096.7 | 0.704 / 0.596 | 7,616.7 / 6,542.0 | 292.97 / 292.99 |
| Ledger 30k Rust | 30,312 | 10,745.1 / 9,758.1 | 0.372 / 0.338 | 10,331.9 / 9,130.8 | 337.27 / 334.76 |
| Ledger 30k Go | 30,312 | 12,999.1 / 11,952.8 | 0.450 / 0.413 | 13,329.7 / 12,566.8 | 667.34 / 656.46 |
| Split 2k Rust | 1,996 | 1,926.6 / 1,695.7 | 1.012 / 0.891 | 1,411.7 / 1,299.5 | 48.92 / 46.62 |
| Split 2k Go | 1,996 | 2,508.4 / 1,983.5 | 1.318 / 1.042 | 2,609.0 / 2,359.0 | 80.64 / 86.66 |
| Split 10k Rust | 9,971 | 9,570.9 / 8,389.5 | 1.007 / 0.882 | 9,073.4 / 7,772.8 | 313.03 / 298.02 |
| Split 10k Go | 9,971 | 11,876.3 / 10,669.8 | 1.249 / 1.122 | 12,501.2 / 12,116.7 | 552.59 / 651.38 |
| DSD 10k Rust | 10,724 | 5,415.8 / 4,841.8 | 0.530 / 0.473 | 4,441.3 / 4,385.4 | 155.50 / 157.84 |
| DSD 10k Go | 10,724 | 7,186.9 / 6,111.0 | 0.703 / 0.598 | 7,653.7 / 6,652.1 | 321.37 / 307.45 |
| Book 24 Rust | 170 | 66.4 / 64.9 | 0.410 / 0.400 | 65.7 / 62.5 | 0.94 / 0.92 |
| Book 24 Go | 170 | 76.9 / 75.3 | 0.474 / 0.464 | 95.9 / 90.4 | 2.05 / 2.19 |
| Book 96 Rust | 675 | 250.0 / 244.0 | 0.388 / 0.379 | 196.2 / 189.1 | 3.62 / 3.35 |
| Book 96 Go | 675 | 337.9 / 332.1 | 0.525 / 0.516 | 399.8 / 350.2 | 6.10 / 6.17 |
| Small ×40 Rust | 42 | 7.2 / 7.1 | 6.481 / 6.464 | 10.0 / 10.2 | 0.57 / 0.57 |
| Small ×40 Go | 42 | 9.7 / 9.0 | 7.677 / 7.470 | 16.0 / 15.8 | 1.64 / 1.70 |

Phase maxima in MiB. Input ends at the projection loop, prelude at
round entry, and post covers settlement through emission entry.
Setup runs to the page writer. The last column includes file finish,
which the Rust baseline did not mark separately. The Rust input
interval ends before the fact fold. Go includes that fold in input.

| Workload | Pages | Input | Prelude | Rounds | Post | Setup | Write and finish |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Ledger 2k Rust | 1,977 | 947.0 / 947.0 | 1,224.0 / 1,038.0 | 1,139.1 / 1,075.1 | 1,109.8 / 1,020.2 | 628.0 / 630.2 | 968.0 / 966.8 |
| Ledger 2k Go | 1,977 | 1,125.6 / 1,125.6 | 1,591.0 / 1,275.7 | 1,401.3 / 1,281.2 | 1,306.5 / 1,221.4 | 898.8 / 901.3 | 1,138.0 / 1,140.5 |
| Ledger 10k Rust | 10,724 | 4,186.6 / 4,186.6 | 5,415.8 / 4,697.8 | 5,128.7 / 4,840.6 | 4,998.4 / 4,592.7 | 2,808.9 / 2,810.3 | 4,189.9 / 4,191.4 |
| Ledger 10k Go | 10,724 | 4,755.8 / 4,755.8 | 7,095.2 / 5,564.1 | 7,199.7 / 6,096.7 | 6,059.9 / 5,435.5 | 4,108.2 / 4,215.9 | 4,911.8 / 4,944.6 |
| Ledger 30k Rust | 30,312 | 8,650.4 / 8,650.4 | 10,745.1 / 9,322.0 | 10,334.3 / 9,758.1 | 10,108.0 / 9,280.9 | 5,618.0 / 5,621.8 | 8,236.7 / 8,240.7 |
| Ledger 30k Go | 30,312 | 9,483.4 / 9,643.2 | 12,999.1 / 11,047.2 | 12,323.4 / 11,566.6 | 11,806.7 / 11,952.8 | 8,543.0 / 8,121.0 | 10,025.1 / 10,295.0 |
| Split 2k Rust | 1,996 | 1,481.1 / 1,481.1 | 1,926.6 / 1,640.4 | 1,796.9 / 1,695.7 | 1,737.8 / 1,619.6 | 1,032.7 / 1,040.2 | 1,460.8 / 1,467.9 |
| Split 2k Go | 1,996 | 1,649.9 / 1,736.8 | 2,493.9 / 1,924.9 | 2,508.4 / 1,983.5 | 2,138.1 / 1,965.7 | 1,498.2 / 1,502.8 | 1,725.6 / 1,756.2 |
| Split 10k Rust | 9,971 | 7,202.1 / 7,202.1 | 9,570.9 / 8,170.2 | 8,895.4 / 8,389.5 | 8,851.1 / 8,289.4 | 5,368.1 / 5,406.6 | 6,938.1 / 6,973.7 |
| Split 10k Go | 9,971 | 8,456.3 / 8,456.3 | 11,876.3 / 10,018.9 | 10,881.1 / 10,669.8 | 11,405.9 / 10,582.9 | 8,233.9 / 8,252.3 | 8,771.1 / 8,793.5 |
| DSD 10k Rust | 10,724 | 4,186.6 / 4,186.6 | 5,415.8 / 4,697.8 | 5,129.9 / 4,841.8 | 5,000.2 / 4,594.1 | 2,810.5 / 2,810.9 | 4,191.5 / 4,192.1 |
| DSD 10k Go | 10,724 | 4,755.9 / 4,755.8 | 7,095.3 / 5,563.8 | 7,186.9 / 6,111.0 | 6,060.3 / 5,435.7 | 4,100.6 / 4,216.3 | 4,840.6 / 4,941.2 |
| Book 24 Rust | 170 | 25.1 / 25.1 | 57.1 / 55.6 | 66.4 / 64.9 | 63.9 / 62.4 | 26.9 / 27.6 | 56.2 / 56.9 |
| Book 24 Go | 170 | 27.3 / 28.0 | 76.9 / 75.3 | 68.0 / 65.7 | 68.1 / 67.6 | 39.9 / 40.8 | 71.7 / 71.5 |
| Book 96 Rust | 675 | 83.2 / 83.2 | 201.8 / 195.8 | 250.0 / 244.0 | 239.4 / 233.4 | 98.9 / 101.5 | 143.3 / 146.0 |
| Book 96 Go | 675 | 96.3 / 96.4 | 305.8 / 299.7 | 337.9 / 332.1 | 310.2 / 304.6 | 148.2 / 141.8 | 164.7 / 162.3 |
| Small ×40 Rust | 42 | 2.3 / 2.3 | 2.5 / 2.5 | 2.4 / 2.4 | 2.4 / 2.4 | 2.3 / 2.3 | 7.2 / 7.1 |
| Small ×40 Go | 42 | 3.5 / 3.5 | 4.0 / 4.1 | 3.9 / 3.8 | 4.0 / 3.8 | 7.5 / 7.3 | 9.7 / 9.0 |

### 29.4 Extending the ledger slope

Extend the change from 10,724 to 30,312 pages by another 19,688
pages. Add the observed DSD difference at 10,724 pages for lazy input.
These estimates are sensitive to changing row density, heap growth
and GC pacing. The CPU projections are especially sensitive to system
load. No 50,000-page job was run.

| Host | Marginal heap MiB/page | Eager / lazy heap MiB | Eager / lazy MB/page | Eager / lazy footprint GB | Eager / lazy CPU s |
| --- | ---: | ---: | ---: | ---: | ---: |
| Rust before | 0.272 | 16,102 / 16,102 | 0.338 / 0.338 | 17.4 / 17.7 | 519 / 519 |
| Rust after | 0.251 | 14,701 / 14,702 | 0.308 / 0.308 | 15.3 / 16.0 | 528 / 543 |
| Go before | 0.296 | 18,828 / 18,815 | 0.395 / 0.395 | 20.0 / 20.0 | 1,044 / 1,072 |
| Go after | 0.299 | 17,839 / 17,853 | 0.374 / 0.374 | 19.5 / 19.6 | 1,022 / 1,036 |

### 29.5 What sets the peak now

At 30,312 pages the Rust prelude saves 1,423.1 MiB. Facts shrink
from 740.9 to 164.6 MiB. The 288.1 MiB snapshot goes after taint,
and the dense glyphs live for a batch. The model still reserves
1,440.6 MiB at round entry, followed by the encoded runs at 596.5,
nodes at 576.2, style at 561.4 and text rows at 493.9. During the
round the frame preparation peaks at 9,013.5 MiB, then flow at
9,674.3 and the rest of the round at 9,758.1. The latter is the new
peak. At round end the 250.9 MiB line windows are gone. Fragments
still reserve 835.5 MiB and scratch placements 154.8. After slice
counting, dropping 1,539,772 unreachable fragments saves 146.8 MiB
of used rows before the batch walk. On the large split report the
corresponding cuts are 194.8 MiB of windows and 585,273 fragments.

Go saves 1,951.9 MiB in the prelude on the large ledger. The sampled
peak is now between settlement and emission. That phase rose by
146.1 MiB even as the overall peak fell by 1,046.3 MiB. Object bytes
include garbage, including storage copied during trimming. Rust's
live counter does not show this increase. The round sets both hosts'
peaks for the other five large documents.

The Go split report at 9,971 pages took 17.9% more CPU with 1.1%
more instructions. The candidate's first attempt hit the 300-second
stage deadline. Both Go arms for this report and the remaining large
ledger runs used NOME_LIMIT_STAGE_MS=1800000. The successful candidate
took 1,274 seconds of wall time. The CPU change warrants another
paired measurement before drawing conclusions about throughput.
At 30,312 pages Rust instructions changed from 3.524 to 3.529 trillion
and Go from 6.903 to 6.871 trillion. Every measured stream digest
agreed across builds and hosts.

D1760's roughly 0.1 MB/page target remains open. The Rust estimate
alone approaches the memory budget before allowing for variation
between runs. The next savings need to reach into the flow itself.
Retire page subtrees once the last token, state and strip readers
have advanced, instead of holding every trial until settlement.
The frame model, source text index, occurrence directory, glyph stream
and table grids still scale with the document. A direct 50,000-page
run and the staged cursor are separate milestones.

## 30. Retiring accepted page trees during flow (D1813, D1814)

### 30.1 Ownership

§29 found the Rust ledger at its high point just after the flow
and Go between settlement and emission. Pruning a complete tree
could only save space after the flow. D1813 changes the last reader
of a trial fragment.

For an owned named-page render with a predicted single layout and
final text pass and no tracks to regroup, keep the first 64 pages.
If another page is needed, visit the accepted roots in page order,
including any parity blank. Repeat for successive windows and the
tail. A forced blank can take a window one page over the threshold.
Save the earliest reached page per box, excluding deferred markers.
Count slices *before* dropping unreachable trials. At the boundary,
the next token reset needs the previous page's box ids. A geometry
change can also need the original extent for consumed progress.
Keep that list in place of the per-box extent array. Use the
accepted token arena directly until a geometry change requires
a transformed copy. With no footnotes, omit the call index,
node cursors and line scratch. With neither notes nor tracks
the reservation pass needs no trial placements.

Each reached occurrence keeps page, box, shape and origin, with
a full coordinate pair when the packed origin cannot represent it.
Share geometry only after comparing every field except the box
and child range. This includes baselines and grid reach. Bound the
hash search to eight probes. Drop the fragment and link rows,
their roots and the local placements. Reuse the window capacity.
The carried sets in §20 still govern later reads of boxes and table
groups. This change releases the tree, not the source box model.

After the source model returns, require §28 eligibility and §29's
cached-width proof of empty feedback. Compute joined decoration
strips in occurrence order once. Apply sparse offsets and extents
to the local fragments on expansion, since two occurrences sharing
a shape can have different strips. Monotone cursors consume the
directory, coordinates and edits in 64-page batches. Line windows,
repeats and the paint directory use §28's projection.

**Fallbacks.** Reusable layouts, one window, unnamed flow, tracks,
a changed root offset on loan and failed pass predictions retain
the ordinary flow tree. Predictions exclude footnotes, page
references, floats, varying geometry, positioned out-of-flow boxes
and atomic inlines. A late refusal discards the provisional directory
and replays once before publishing state. Reasons include missing
frame or width proofs, extra placements or text records, positioning,
multicolumn layout and the existing paint exclusions. These cover
direct output, structure or forms, effects, clipping or visibility,
pictures, column rules, invalid page or canvas coverage, more than
4,096 carried boxes and interleaved grids. The existing settled
batch path remains available when only the earlier cut is refused.

**Model and glyphs.** The largest reserved arena entering the round
in §29 was the model. At the end of each layout cell's construction
replace a 13-word record by seven words if both spans are one,
inline sizes are automatic and visibility fields have their defaults.
Grid, row, column, group, alignment and writable percentage height
remain. Restore a full part on a changed implicit field. Grids, rows,
other cells and the slotted paint model keep their forms. This touches
only the tail, so earlier indices and track pointers stay valid.

The second large arena was the encoded glyph stream. For a single
line of at least two glyphs with common y and glyph bank, store a
negative count, bank and y, then one positive-range word per glyph.
Its fields are 15 bits of x, eight of glyph id, seven of ASCII source
and one plain flag. A different bank or y, wider or negative x,
non-ASCII or complex source falls back for the whole line. General
runs, late decoration escapes and the dense host interface are
unchanged.

### 30.2 Independent checks

The BG build poisons retired rows, reruns the whole flow, compares
page state, slice count and feedback, and checks the expanded
projection against the whole tree. It compares every shortened cell
with its original fields and decodes each text batch after poisoning
the dense runs. The table law also writes a later span and checks
against separately constructed full records.

Each scaling law grows its input fourfold and requires less than
eightfold work. For these fixtures the counts follow from two
occurrences per page, six omitted fields per cell, or two visits per
text row in 64-row batches. Each compiled mutant adds a prefix walk.
The first reads each earlier occurrence. The second checks each
prior cell. The third visits four fields per retired text row.

| Work counted | Inputs | Clean | Mutant | Growth clean / mutant |
| --- | ---: | ---: | ---: | ---: |
| Fold placements | 1,024 / 4,096 | 2,048 / 8,192 | 1,049,600 / 16,781,312 | 4 / 15.99 |
| Close cell | 512 / 2,048 | 3,072 / 12,288 | 133,888 / 2,108,416 | 4 / 15.75 |
| Flush short lines | 4,096 / 16,384 | 8,192 / 32,768 | 524,288 / 8,388,608 | 4 / 16 |

Three more compiled mutations failed on the Go BG driver with
the 101-page split input. Altering the packed origin failed the
whole projection comparison, changing the glyph divisor failed
the dense text comparison, and changing the retained group failed
the original cell comparison. All six were confirmed in emitted Go
after removing the stamp. The clean re-emission matched the index.

[Run 51238720986](https://github.com/3sln/nome/actions/runs/51238720986)
compared the rebased implementation against fc92a8a50. All
[1,834 inputs](data/d1813/inventory-summary.json) were byte-identical
and all four hosts agreed on every PDF. WPT, reftest and fuzz replay
also passed. The measured streams agree across builds and hosts and
with §29, including the books and the ordered small-document digest.

### 30.3 Measurements

Use §29's driver method with the D1758 Rust live allocation counter
and arena inventory, D1750 phase marks and D1789 Go sampler at 5 ms
and phase boundaries. Mark the second file-early call in the current
emitter. Rust counts outstanding requested bytes. Go samples heap
objects including garbage with GOGC=20 and GOMEMLIMIT=12500MiB.
Footprint is the separate macOS process peak. CPU sums user and
system seconds. Use NOME_RENDER_LAZY=1 to transfer ownership for
all renders, including eager HTML. DSD uses `financial.py --shadow dsd`.
Split uses 60 rows per table. The large ledger target of 20,000
produces 30,312 pages. Hash the integer stream and discard it.

Pairs isolate D1813 on fcc16cbd0 before rebasing onto the D1811/D1812
flex changes. One large run at a time. The tables give the first
observation per build and host per large case with alternating build
order. A second Go 30k pair is reported separately.
For benchbook.py use seven interleaved trials. For the per-process
arm of bench/path10x/smalldocs.sh use three trials of 40 inputs.
Use the test resource root. Report medians, summing small CPU and
instructions, taking maximum process peaks and dividing the sum of
small process peaks by 42 pages for MB/page. The small digest hashes
the concatenation of the 40 ordered SHA-1s. Heap and footprint use
MiB. MB/page uses decimal megabytes per actual page.

[Trials and digests](data/d1813/measurements.txt) and
[Rust marks and arena inventories](data/d1813/arenas.txt) give
the underlying observations. For repeated paint marks the inventory
keeps the highest interval peak per mark. Each pair shows the
baseline followed by D1813.

| Workload | Pages | Heap MiB | MB/page | Footprint MiB | CPU s | G instructions |
| --- | ---: | ---: | ---: | ---: | ---: | ---: |
| Ledger 2k Rust | 1,977 | 1075.1 / 1013.9 | 0.570 / 0.538 | 879.5 / 838.8 | 30.57 / 30.66 | 366.2 / 365.9 |
| Ledger 2k Go | 1,977 | 1291.5 / 1221.0 | 0.685 / 0.648 | 1472.5 / 1386.5 | 56.72 / 54.71 | 701.6 / 701.8 |
| Ledger 10k Rust | 10,724 | 4840.6 / 4582.8 | 0.473 / 0.448 | 3763.3 / 3646.0 | 147.23 / 136.30 | 1677.9 / 1677.8 |
| Ledger 10k Go | 10,724 | 6096.7 / 5441.6 | 0.596 / 0.532 | 6713.8 / 6302.1 | 269.01 / 263.71 | 3240.6 / 3234.9 |
| Ledger 30k Rust | 30,312 | 9758.1 / 9097.5 | 0.338 / 0.315 | 8970.5 / 8457.1 | 334.76 / 342.51 | 3529.5 / 3529.1 |
| Ledger 30k Go | 30,312 | 11952.9 / 11150.6 | 0.413 / 0.386 | 12497.2 / 12497.7 | 633.04 / 733.82 | 6893.4 / 6943.5 |
| Split 2k Rust | 1,996 | 1695.7 / 1573.2 | 0.891 / 0.826 | 1306.1 / 1373.2 | 46.20 / 46.88 | 563.0 / 563.2 |
| Split 2k Go | 1,996 | 1977.4 / 1858.3 | 1.039 / 0.976 | 2341.5 / 2175.8 | 86.59 / 84.11 | 1079.6 / 1079.5 |
| Split 10k Rust | 9,971 | 8389.5 / 7905.6 | 0.882 / 0.831 | 7964.2 / 7348.3 | 276.60 / 278.29 | 2885.7 / 2878.8 |
| Split 10k Go | 9,971 | 10670.0 / 10006.1 | 1.122 / 1.052 | 12485.3 / 11414.8 | 606.95 / 529.73 | 5665.8 / 5606.7 |
| DSD 10k Rust | 10,724 | 4841.8 / 4582.9 | 0.473 / 0.448 | 4389.5 / 4146.4 | 149.84 / 145.48 | 1702.8 / 1701.7 |
| DSD 10k Go | 10,724 | 6080.1 / 5441.8 | 0.595 / 0.532 | 6931.3 / 6211.2 | 269.86 / 267.78 | 3291.8 / 3294.1 |
| CSV 10k Rust | 10,724 | 5456.4 / 5456.4 | 0.534 / 0.534 | 4839.8 / 4835.1 | 175.98 / 168.34 | 1820.0 / 1817.2 |
| CSV 10k Go | 10,724 | 6871.1 / 6138.7 | 0.672 / 0.600 | 7504.2 / 6967.9 | 349.29 / 358.72 | 3538.1 / 3549.4 |
| Book 24 Rust | 170 | 64.9 / 64.9 | 0.400 / 0.400 | 65.7 / 64.2 | 0.92 / 0.93 | 8.5 / 8.5 |
| Book 24 Go | 170 | 75.4 / 75.4 | 0.465 / 0.465 | 90.5 / 91.2 | 1.91 / 1.92 | 16.6 / 16.6 |
| Book 96 Rust | 675 | 244.0 / 244.0 | 0.379 / 0.379 | 193.5 / 209.7 | 3.55 / 3.57 | 33.7 / 33.7 |
| Book 96 Go | 675 | 332.7 / 331.5 | 0.517 / 0.515 | 387.1 / 356.8 | 6.98 / 7.04 | 64.7 / 64.8 |
| Small ×40 Rust | 42 | 7.1 / 7.1 | 6.464 / 6.464 | 10.7 / 10.4 | 0.49 / 0.49 | 5.1 / 5.1 |
| Small ×40 Go | 42 | 9.8 / 10.2 | 7.829 / 7.737 | 16.1 / 16.4 | 1.50 / 1.50 | 9.6 / 9.6 |

Phase maxima in MiB. Input ends on entry to projection, prelude
on entry to the round and post covers settlement through emission
entry. Setup runs to the page writer. The last interval includes
file finish. Go includes the fact fold in input.

| Workload | Pages | Input | Prelude | Rounds | Post | Setup | Write and finish |
| --- | ---: | ---: | ---: | ---: | ---: | ---: | ---: |
| Ledger 2k Rust | 1,977 | 947.0 / 947.0 | 1038.0 / 1013.9 | 1075.1 / 918.7 | 1020.2 / 897.3 | 630.2 / 599.0 | 966.8 / 937.0 |
| Ledger 2k Go | 1,977 | 1125.6 / 1125.6 | 1275.9 / 1221.0 | 1291.5 / 1152.6 | 1224.1 / 1064.0 | 901.3 / 882.1 | 1146.0 / 1097.1 |
| Ledger 10k Rust | 10,724 | 4186.6 / 4186.6 | 4697.8 / 4582.8 | 4840.6 / 4133.5 | 4592.7 / 4005.4 | 2810.3 / 2682.0 | 4191.4 / 4063.2 |
| Ledger 10k Go | 10,724 | 4755.8 / 4755.8 | 5563.9 / 5330.0 | 6096.7 / 5441.6 | 5455.2 / 4838.7 | 4155.8 / 3963.0 | 4944.2 / 4931.8 |
| Ledger 30k Rust | 30,312 | 8650.4 / 8650.4 | 9322.0 / 9097.5 | 9758.1 / 8239.6 | 9280.9 / 7975.8 | 5621.8 / 5365.3 | 8240.7 / 7984.1 |
| Ledger 30k Go | 30,312 | 9643.2 / 9643.4 | 11047.0 / 11150.6 | 11566.6 / 10367.9 | 11952.9 / 9658.8 | 8121.1 / 8243.3 | 10295.6 / 9661.9 |
| Split 2k Rust | 1,996 | 1481.1 / 1481.1 | 1640.4 / 1573.2 | 1695.7 / 1432.6 | 1619.6 / 1453.1 | 1040.2 / 977.4 | 1467.9 / 1406.0 |
| Split 2k Go | 1,996 | 1736.8 / 1736.8 | 1924.7 / 1858.3 | 1977.4 / 1840.9 | 1965.7 / 1721.8 | 1502.8 / 1473.0 | 1752.3 / 1687.5 |
| Split 10k Rust | 9,971 | 7202.1 / 7202.1 | 8170.2 / 7905.6 | 8389.5 / 7181.3 | 8289.4 / 7453.0 | 5406.6 / 5094.6 | 6973.7 / 6664.4 |
| Split 10k Go | 9,971 | 8456.4 / 8456.3 | 10020.6 / 9472.3 | 10670.0 / 10006.1 | 10582.9 / 9130.5 | 8252.4 / 7549.5 | 8791.7 / 8245.8 |
| DSD 10k Rust | 10,724 | 4186.6 / 4186.6 | 4697.8 / 4582.9 | 4841.8 / 4133.5 | 4594.1 / 4005.9 | 2810.9 / 2682.6 | 4192.1 / 4063.8 |
| DSD 10k Go | 10,724 | 4755.8 / 4755.8 | 5554.6 / 5368.7 | 6080.1 / 5441.8 | 5455.4 / 4794.3 | 4216.2 / 3963.4 | 4934.8 / 4918.7 |
| CSV 10k Rust | 10,724 | 5456.4 / 5456.4 | 5229.1 / 5114.2 | 5398.8 / 4690.6 | 5151.1 / 4562.9 | 3367.9 / 3239.6 | 4106.2 / 3975.6 |
| CSV 10k Go | 10,724 | 5496.9 / 5496.9 | 6374.0 / 6056.6 | 6871.1 / 6138.7 | 6525.7 / 5499.4 | 4424.8 / 4310.8 | 4840.8 / 4723.2 |
| Book 24 Rust | 170 | 25.1 / 25.1 | 55.6 / 55.6 | 64.9 / 64.9 | 62.4 / 62.4 | 27.6 / 27.6 | 56.9 / 56.9 |
| Book 24 Go | 170 | 27.8 / 27.8 | 75.4 / 75.4 | 65.7 / 66.3 | 67.6 / 69.0 | 40.4 / 40.7 | 71.7 / 71.7 |
| Book 96 Rust | 675 | 83.2 / 83.2 | 195.8 / 195.8 | 244.0 / 244.0 | 233.4 / 233.4 | 101.5 / 101.5 | 146.0 / 146.0 |
| Book 96 Go | 675 | 97.4 / 96.4 | 299.7 / 299.7 | 332.7 / 331.5 | 304.8 / 304.8 | 145.9 / 146.5 | 162.1 / 165.2 |
| Small ×40 Rust | 42 | 2.3 / 2.3 | 2.5 / 2.5 | 2.4 / 2.4 | 2.4 / 2.4 | 2.3 / 2.3 | 7.1 / 7.1 |
| Small ×40 Go | 42 | 3.6 / 3.5 | 4.1 / 4.3 | 3.9 / 4.2 | 3.9 / 3.9 | 7.5 / 7.3 | 9.8 / 10.2 |

### 30.4 The Go split CPU observation

[Five pairs in execution order](data/d1813/pairs.txt) compare
d2d317c0e (old) and fcc16cbd0 (base) on 9,971 pages. This isolates
D1809 on top of D1807/D1808. The same marked driver, GC settings,
1,800,000 ms stage allowance and input were used throughout. All
ten stream digests agree.

| Pair | First | Old CPU s | D1809 CPU s | CPU change | Instruction change |
| ---: | --- | ---: | ---: | ---: | ---: |
| 1 | old | 536.94 | 555.42 | +3.44% | −0.24% |
| 2 | D1809 | 593.36 | 609.85 | +2.78% | −0.07% |
| 3 | old | 509.49 | 518.49 | +1.77% | −0.19% |
| 4 | D1809 | 612.67 | 630.31 | +2.88% | +0.15% |
| 5 | old | 602.09 | 495.87 | −17.64% | −0.49% |

The +17.9% in §29 did not repeat. Four pairs suggest a smaller
cost, with a median paired change of +2.78%. The fifth ran much
faster. Over all five the CPU total fell 1.56% and median paired
instructions fell 0.19%. The best times were 509.49 and 495.87 s,
and arm medians were 593.36 and 555.42 s. The samples do not
establish a stable throughput penalty. D1813 also removes the
redundant placement and line-window pass on pages without notes
or tracks. The single new pair above measures all D1813 changes
together.

**Large Go ledger cross-check.** The first pair at 30,312 pages
showed +15.9% CPU with +0.73% instructions. Page reclaims rose
from 6.65 to 10.96 million. Reversing order gave 678.51 / 634.60 s
(−6.5%), 6,905.5 / 6,873.0 billion instructions and 7.78 / 4.51
million reclaims. The smaller CPU times were 633.04 / 634.60 s.
Summing both pairs gives +4.3% CPU and +0.13% instructions.
The CPU effect remains uncertain. The heap reduction reproduced
at 11,953.1 / 11,150.0 MiB with the same stream hash.

### 30.5 What now sets the peak

For the 30,312-page Rust ledger the round falls from 9,758.1 to
8,239.6 MiB. The flow interval falls from 9,674.3 to 8,006.6.
At round end the previous 835.5 MiB of fragments and 154.8 MiB
of placements give way to 87.3 MiB of occurrences, 46.6 MiB of
coordinates and 3.1 MiB of shared geometry. Frame preparation
now sets the round peak. The interval between positioned rows
and round entry in the prelude sets the overall peak at 9,097.5
MiB. The phase marks do not isolate the exact allocation within
that interval.

At round entry the model uses 1,307.4 MiB instead of 1,422.5,
though both reserve 1,440.6. After the loan the model has its
exact size. Encoded glyphs fall from 596.5 to 340.0 MiB. The
model still leads, followed by nodes at 576.2 MiB, style at 561.4,
the text index at 493.9 and boxes at 370.4. Neither the text index
nor the per-box state, accepted token array or occurrence directory
is bounded by the window. Inputs through projection entry alone
reach 8,650.4 MiB.

Go's post interval falls from 11,952.9 to 9,658.8 MiB. The
prelude rises from 11,047.0 to 11,150.6 and now sets the peak.
The process footprint barely changes. On both hosts the tables
show maximum heap in each phase, which need not coincide with
maximum resident memory. The 10,724-page ledger still peaks in
the Go round and the 9,971-page split report does too.

For D1817 the generator is the same ledger exported by
`financial.py --pages 10000 --generator-dir DIR`. The marked
drivers accept `--generator x-ledger=file:rows.csv --frame frame.html
--row-template row.html` with paths into that directory and render
report.html. Rust uses the CLI's host/cli/src/rows.rs parser and
registration. Go uses the replayable file cursor and registration
from bench/stress/financial-go.go. Both use the same single render
call as the other inputs. [§14 of the financial stress note](stress-financial-2026-12.md) used
the staged API. The generator avoids the table in the input HTML.
Expansion still consumes the rows before the windowed flow.
Rust's input interval already reaches 5,456.4 MiB, including
a 542.1 MiB memo reservation at the project-doc mark. Its overall
peak stays there even as rounds fall by 708.2 MiB. DSD includes
every row in the HTML. All three forms produce the same digest.

### 30.6 Projection to 50,000 pages

As in §29, add 19,688 / 19,588 times the change from 10,724 to
30,312 pages to the large eager ledger observation. Add the
observed difference at 10,724 pages for the DSD and CSV estimates.
Each triple is eager / DSD / CSV. The effective after slopes are
0.230 MiB/page Rust and 0.291 Go. These estimates assume a constant
input-form difference, especially uncertain for the generator
whose memo and expansion cost can grow with row count. The page
density, allocator and GC change over this range. The CPU
estimates use the first large pair, sensitive to load.

| Host | Heap MiB | MB/page | Footprint GB | CPU s |
| --- | ---: | ---: | ---: | ---: |
| Rust before | 14,701 / 14,702 / 15,317 | 0.308 / 0.308 / 0.321 | 14.89 / 15.55 / 16.02 | 523 / 526 / 552 |
| Rust after | 13,635 / 13,635 / 14,509 | 0.286 / 0.286 / 0.304 | 13.94 / 14.46 / 15.19 | 550 / 559 / 582 |
| Go before | 17,839 / 17,822 / 18,613 | 0.374 / 0.374 / 0.390 | 19.20 / 19.43 / 20.03 | 999 / 1,000 / 1,079 |
| Go after | 16,889 / 16,889 / 17,586 | 0.354 / 0.354 / 0.369 | 19.63 / 19.54 / 20.33 | 1,206 / 1,210 / 1,301 |

No 50,000-page render was attempted. The 0.1 MB/page target
remains open. The next cuts need to reduce overlapping prelude
storage and the input retained through projection, including the
model, nodes, styles, text rows and generator memo. A cursor
that fetches rows by window and retries underflow remains separate.

## 31. Pulling the ledger into the projection (D1818, D1819)

### 31.1 What crosses a window

Section 30's CSV peak happened before the projection could release
anything. The owned render now opens the source through the ordinary
expander context, initially with only its frame in the shadow. Each
step rebuilds the small outer document and lazy block with just the
current row buffer. Rebuilding the prefix costs CPU. It reuses the
ordinary cascade, host marks, table solver and flow, and the host can
release a whole projection on return from the step. No suspension
inside the recursive layout walk is required.

1. The first open stops each projection at the table measurement.
   Fold D1723's per-column extrema over all body rows. Repeating the
   header and footer contributions is idempotent. The rectangular
   grid check rules out spans and cell width hints. A late wide cell
   therefore affects even the first window. The summary survives,
   the measured markup does not.
2. The second open supplies the maxima through the header cells'
   intrinsic contributions, subtracting the edges the solver adds.
   Count accepted pages for `counter(pages)`. With more input possible,
   stop before the last page or after 64 accepted pages, whichever
   comes first. Start again at the first unaccepted row, carrying one
   or two predecessors for collapsed borders and alternating styles.
   A forced break separates this prefix from the page retried with
   more rows. A split cell carries information that the row number
   alone loses. Before retiring the fragments, `fl-run` records each
   page boundary at which the watched table has a split token. Back
   up across those boundaries to a whole row. Decline if no such cut
   is possible. The first such mistake in the large ledger surfaced
   at row 8,220 and shortened the document by six pages.
3. The third open repeats these cuts and emits the accepted pages.
   Carry page numbers, object offsets, sizes, picture references and
   glyph use. The reverse character map must respect the whole
   document's order, including body and margin text. Matching page
   streams alone missed a ToUnicode difference during development.

The initial 64 × 32 target gives a first hint of 48. Later layout
windows aim at 65 times the estimated rows per page and ask for about
one and a half pages per call. A chunk can overshoot the target. A
producer returning the whole table in one chunk defeats the bound.
The host can have several copies of a window during parsing. The
summary is proportional to columns, and the file index still grows
with pages. The byte-returning APIs also retain the result.

### 31.2 Admission and limits

Only a single-use render with one registration,
one empty host and named flow attempts the optimization. An explicit
expansion, extra expanders, settings, resource retries and the original
pod messages use ordinary expansion. The CLI tries the
owned path for a file without an inspection report. The lexical
screen excludes many otherwise harmless styles. The frame must open
a plain table with a repeated header and footer and end inside the
body. Body rows are complete `tr` elements with text `td` cells and
optional classes. The projection checks block marks, grid structure,
cell constraints, layout feedback and progress before accepting a
trial. Each opened cursor closes once, including early declines and
failed pulls.

| Reason for full expansion | What requires it |
|---|---|
| Ownership or source | Explicit stages expose the tree. Multiple expanders, extra sheets, settings or a host outside named flow lack a single isolated render. |
| Frame or chunk | The lexical screen cannot establish a supported frame, or the chunk contains something other than complete plain rows. |
| `pl-table-shape` | There is no unique rectangular automatic grid with the expected row and column counts. |
| `pl-cell-constraints` | A span or width constraint needs more than the two column maxima. |
| `pl-layout-feedback` | Block or projection checks cannot establish an independent layout. |
| `pl-no-progress` | The trial cannot commit a safe page and retain the predecessor rows. |

For automatic widths a late row can move every earlier column.
A width summary cannot recover earlier cell text. For non-replayable
native generators `pl-values` extracts field boundaries, classes, text
and separating whitespace, dropping the tag syntax. This is linear in
the data. Count and write each rebuild one buffer from the fields. A
late failure of admission restores the consumed prefix and drains only
the rest of that cursor. On a stable snapshot reopening avoids this
memo altogether. JS can await replayable iterators and resource supply
between the same Rust steps. The pod adds explicit window messages
for a replayable client. Its original expansion protocol, one-shot
JS iterators and the CLI stdin/exec tee still hold full answers.

### 31.3 Checking the cut

The BG oracle in `bb bglazy` renders the reference through explicit
expansion, resolution, projection and emission. It compares complete
PDFs with owned renders of the same ledger. The last row changes a
column minimum. Alternating paint, a repeated total, page counters and
non-ASCII text exercise the join. A late unsupported attribute forces
a one-shot decline after rows have been consumed. Failures reading a
later chunk and closing a cursor must surface as `generator-failed`.
The test counts opens and closes on the producer.

At the host cut, count the actual row tags still in the byte buffer.
For chunks capped at 37 rows the initial target plus overshoot is at
most 64 × 32 + 37. Both 3,000 and 12,000 rows peaked at 2,072 rows,
below twice this allowance (4,170). Changing the measure pass to keep
appending rows reached 12,000 and failed the law. Corrupting a field
during replay and shifting page numbering each broke byte equality.
Suppressing the backoff at a split token changed the 2,380-row
mixed-height example from 620,559 to 621,371 bytes.

### 31.4 Financial report

Use `bench/stress/financial.py --pages` with 2000, 10000 and 20000 as
in §30. The generator uses `--generator-dir`, the DSD ledger uses
`--shadow dsd` and the plain HTML is the default. Render once per
combination with the engine's owned writer, a 794 × 1123 CSS pixel
medium and a buffered sink. Hash every output byte. Go uses
`bench/stress/financial-go.go` and Rust the CLI file registration.
The inputs are made outside the timed process. CPU is user plus system
time from `/usr/bin/time -lp`. These single runs describe the space
tradeoff. The interleaved controls below check unrelated workloads.

Rust measures peak live requested allocation with the allocator
in [D1758](data/d1758/peakphase.rs). Go samples heap objects every
5 ms and at marks with [D1789's monitor](data/d1789/gomarks.sh),
`GOGC=20` and `GOMEMLIMIT=12500MiB`. The long runs allow a two-hour
stage after Go hit its default time limit on the middle eager size.
Go includes uncollected objects and sampling can miss brief spikes.

Each phase column is the maximum MiB over all visits. Input starts at
expansion and includes resolution. Prelude starts at projection and
includes intrinsic measurement. Flow starts at the layout rounds,
post covers the rest of projection, setup begins at emission, and
write covers the PDF step including page paint. A shortened measurement
step returns from the prelude straight to the next input. Input also
includes startup. MB/page uses the largest phase in decimal MB
divided by the actual number of pages. The [measurements](data/d1818/measurements.txt)
include process footprint, retired instructions and full PDF digests.

| Pages | Host | Form | Input | Prelude | Flow | Post | Setup | Write | MB/page | CPU s |
|---:|---|---|---:|---:|---:|---:|---:|---:|---:|---:|
| 1,977 | Go | generator | 134.6 | 82.4 | 82.1 | 77.1 | 62.9 | 163.2 | 0.0866 | 181.22 |
| 1,977 | Rust | generator | 74.2 | 63.7 | 63.5 | 63.6 | 60.3 | 116.0 | 0.0615 | 75.78 |
| 1,977 | Go | eager | 1126.6 | 1232.8 | 1153.7 | 1068.7 | 779.7 | 1051.0 | 0.6539 | 67.67 |
| 1,977 | Rust | eager | 948.0 | 1014.9 | 919.7 | 898.3 | 599.1 | 902.1 | 0.5383 | 33.38 |
| 1,977 | Go | DSD | 1126.6 | 1232.8 | 1153.6 | 1046.5 | 786.9 | 1050.5 | 0.6539 | 67.63 |
| 1,977 | Rust | DSD | 948.0 | 1014.9 | 919.7 | 898.4 | 599.3 | 902.2 | 0.5383 | 33.24 |
| 10,724 | Go | generator | 133.9 | 105.7 | 77.5 | 78.6 | 61.5 | 141.5 | 0.0138 | 868.89 |
| 10,724 | Rust | generator | 74.2 | 63.7 | 60.9 | 64.2 | 44.1 | 113.1 | 0.0111 | 353.67 |
| 10,724 | Go | eager | 4757.2 | 5369.6 | 5442.7 | 4839.7 | 3493.2 | 4475.0 | 0.5322 | 330.04 |
| 10,724 | Rust | eager | 4187.6 | 4583.8 | 4134.5 | 4006.4 | 2683.0 | 3746.8 | 0.4482 | 157.07 |
| 10,724 | Go | DSD | 4756.9 | 5372.4 | 5442.9 | 4795.1 | 3504.7 | 4475.7 | 0.5322 | 324.56 |
| 10,724 | Rust | DSD | 4187.6 | 4583.9 | 4134.5 | 4006.9 | 2683.6 | 3747.4 | 0.4482 | 153.04 |
| 30,312 | Go | generator | 92.4 | 84.0 | 77.2 | 74.5 | 62.4 | 118.7 | 0.0041 | 1696.88 |
| 30,312 | Rust | generator | 74.2 | 63.7 | 62.0 | 62.7 | 44.3 | 98.8 | 0.0034 | 710.65 |
| 30,312 | Go | eager | 9644.2 | 11151.0 | 10368.4 | 9659.6 | 7294.1 | 8939.5 | 0.3857 | 670.67 |
| 30,312 | Rust | eager | 8651.4 | 9098.5 | 8240.6 | 7976.8 | 5366.3 | 7400.0 | 0.3147 | 360.02 |
| 30,312 | Go | DSD | 9644.3 | 11151.2 | 10368.5 | 9616.1 | 7195.1 | 8946.7 | 0.3858 | 715.38 |
| 30,312 | Rust | DSD | 8651.4 | 9098.5 | 8240.6 | 7979.8 | 5368.0 | 7401.8 | 0.3147 | 359.26 |

Each group of six has one PDF digest. Two independent controls match
it at every size. Run the unchanged CSV and frame against the Rust
engine from 46c8cabb4, then give the empty host an unused ID to force
ordinary expansion in the new engine. Both drain and peak at
1,270.2 / 5,457.4 / 11,280.5 MiB in input. Hash the raw PDF bytes here.
Section 30 hashed the driver’s integer stream.

The three generator inputs each
reached 2,064 resident rows. In the 30,312-page run, the largest
allocation peak on both hosts is in the first **write** window.
It starts with 2,064 rows, then the projection adapts down to about
850 rows. Rust live allocations after that first window are 7.5 MiB,
rising to 9.3 MiB just before the last window. The write peak of
98.8 MiB is about 92 times smaller than the eager prelude peak.
Go's 118.7 MiB sampled peak is about 94 times smaller. A document
whose caller buffers the whole PDF will pay for that buffer as well.

The repeated work is substantial. The largest generator costs 1.97×
eager CPU on Rust and 2.53× on Go. Retired instructions rise from
3.43 to 8.16 trillion and from 6.81 to 16.56 trillion respectively.
An open flow continuation that resumes the ordinary layout walk and
reuses the frame could avoid much of that work. The DSD ledger
still carries its source and tree through the prelude.

The eager and DSD controls ran during development before the split
cut fix. They do not use that cut. The corrected generator timings
include the split fix and D1815–16. The later D1821–22 rebase changes
PNG rendering outside this PDF workload. The inventory and interleaved
controls below use the final rebase.

### 31.5 Projecting 50,000 actual pages

Use a straight line through the two largest actual page counts for CPU
and the eager and DSD heaps. The generator peak falls with row density
in these examples. Extrapolating that slope would predict continued
savings as the report grows. Use the largest observed window peak
across the three workloads instead. This assumes similar chunks,
row widths, fonts and write buffering. Page indices still grow and
this estimate cannot bound them. ST7's direct 50,000-page run remains
open.

| Host | Form | Heap MiB | MB/page | CPU s |
|---|---|---:|---:|---:|
| Rust | generator | 116.0 | 0.0024 | 1,069 |
| Rust | eager | 13,636.2 | 0.2860 | 564 |
| Rust | DSD | 13,636.1 | 0.2860 | 567 |
| Go | generator | 163.2 | 0.0034 | 2,529 |
| Go | eager | 16,888.4 | 0.3542 | 1,013 |
| Go | DSD | 16,888.6 | 0.3542 | 1,108 |

### 31.6 Unrelated render work

[CPU pairs](data/d1818/pairs.txt) compare pre-change drivers (7b738f60e)
with the rebased implementation. Three trials alternate the two binaries
per document and reverse the order on the next trial. Each uses the
process arm of the small-doc benchmark (seeds 0–39) and a 24-chapter
bench book, with lazy render enabled. Every paired output matched.
Minimum and median CPU seconds include process startup.

| Host | Work | Before min | Before median | After min | After median |
|---|---|---:|---:|---:|---:|
| Go | book | 1.674 | 1.690 | 1.634 | 1.661 |
| Go | 40 small | 1.400 | 1.458 | 1.436 | 1.497 |
| Rust | book | 0.855 | 0.878 | 0.869 | 0.875 |
| Rust | 40 small | 0.885 | 0.888 | 0.872 | 0.873 |

The [four-host inventory](data/d1818/inventory-summary.json) for run
[51295921200](https://github.com/3sln/nome/actions/runs/51295921200)
found 1,834 unchanged inputs against 46c8cabb4 and full agreement on
the output.

## 32. Where the generator's second eager goes (D1828)

§31.4 put the windowed ledger at 1.97× (Rust) and 2.53× (Go) eager
CPU at 30,312 pages and suggested that rebuilding the prefix each
window was the cost. Profiling says it is not. The three reads of the
document cost about what three partial eager renders cost, and the
write pass alone is already at the ~1.2× target.

### 32.1 Method

Use `financial.py --pages 2000` (42,993 body rows, 1,977 pages) on
main 34afd6c61, unchanged. Go runs `bench/stress/financial-go.go`
with a CPU profile. A scratch copy of the host labels each window
step with its phase (`pprof.SetGoroutineLabels`) and times expansion,
resolution, projection and emission. Rust runs the packaged CLI with a
scratch copy timing each `window_step`. Every PDF has D1819's 2,000
digest. These are single runs on the loaded machine. The ratios are
for attribution, not new headline numbers.
[Raw numbers](data/d1828/phases.txt).

### 32.2 Cost by pass

| Host | Measure | Count | Write | Generator | Eager |
|---|---:|---:|---:|---:|---:|
| Go, profile s | 23.3 | 39.7 | 54.2 | 127.6 | 47.7 |
| Go, × eager | 0.49 | 0.83 | 1.14 | 2.68 | 1 |
| Rust, s | 14.1 | 21.6 | 31.5 | 67.1 | 26.4 |
| Rust, × eager | 0.53 | 0.82 | 1.19 | 2.54 | 1 |

Go's columns are profile samples by label. About 11 s more is not
labelled, mostly collector workers. Rust's pass columns are wall time
inside the window steps and the totals are user plus system CPU.
Retired instructions on Go are 1,745 G against 696 G (2.51×).

Inside each pass the profile looks like the eager one: the text pass,
shaping, the box tree, cascade, the flow and, in the write pass, the
PDF. No pass does work that its result does not need. Measure stops at
the table measurement, and count stops after the flow.

### 32.3 What the prefix costs

The count and write passes each make 31 windows. They lay out 45,235
rows for 42,993 body rows (+5.2%). Those extra rows are the 46 carried
predecessors and the rows of each speculative last page, which are
retried with the next fetch. Each pass lays out about 2,067 pages for
1,977 accepted: 60 skipped pages (the cover and the carried-row page
of every window) and about 30 speculative last pages. Each window also
parses and cascades the small outer document again. A small eager
document of three pages costs 0.09 s in total on Go, so this is
under 3 s of a pass.

A continuation that kept the outer document and the flow state would
remove the skipped pages and the per-window setup. It would keep the
retried page unless the layout walk could also suspend inside a page.
The upper bound is about 5% of the count and write passes, about
0.1× eager of the 2.5×.

### 32.4 Why each read is needed

1. **Measure.** An automatic table's column widths need every row's
   contribution before the first row is laid out. In this ledger only
   the description column has min < max (4,556 / 14,873 in 1/64 px).
   The maxima sum to 72,555, which exceeds the page width, so the
   description takes what the other columns leave. The `Var %`
   maximum grew from 3,275 to 3,631 after measure window 4 and to
   3,987 after window 9 of 21. That is rows near 8,000 and 18,000.
   Each change narrows the description column on every page, and that
   can rewrap rows that were already counted. Folding measure into
   count with the running maxima therefore fails on this very input.
   A recount from the first page until the boundaries converge would
   repeat about 45% of the rows here and save only 4–6%.
2. **Count.** `@bottom-right` reads `counter(pages)`. Count is also
   where every window's declines (`pl-layout-feedback`,
   `pl-no-progress`, the split backoff) are decided before the first
   byte reaches the writer. B37 (D1827) relies on that. Skipping count
   when nothing reads the total would turn a deterministic late
   decline into a spliced or failed stream.
3. **Write.** This pass streams the file.

So with flat memory and nothing written before the result is known, a
render costs measure + count + write. That is the 1.97–2.68× D1819
measured, less at most 0.1× from §32.3. The ~1.2× target equals the write pass alone. Reaching
it needs both other reads to go:

- **Count folded into write** with D1761/D1762's held pages. No byte
  is written until the total is known, which also settles B37 by
  construction. The cost is measure + write, about 1.63× (Go) and
  1.72× (Rust). Memory then grows with the held streams, about the
  size of the PDF: 18.5 KB a page here, roughly 560 MB at 30,312 pages
  against today's 98.8 MiB peak and eager's 9 GB. Margin boxes,
  first-seen glyph order and the other end-only readers of §21 have
  to move to the end (BG2b-4b, multi-slice, all four hosts).
- **Measure dropped** where widths are known before the first row:
  `table-layout: fixed`, or every column given a width.
  `pl-prepare` declines fixed tables today
  (`pl-table-shape`). The financial ledger is automatic, so this
  needs a document change, or a declared width summary, which would
  be an API addition.

### 32.5 Go host costs

`runtime.madvise` takes 18.6 s of the generator's 127.6 s profile and
1.6 s of eager's. Every window allocates fresh arenas. At `GOGC=20`
the scavenger returns them between windows, and macOS charges
`MADV_FREE_REUSE` when the memory is reused. One run with
`GODEBUG=madvdontneed=1` fell from 148.2 to 136.6 s CPU with the same
PDF, a diagnostic and not a setting for an SDK. On Linux
`sysUsedOS` makes no call by default, so the CI runners should not see it.
Reusing arenas across windows would remove most of it on macOS.

The thread-identity syscall behind every limit and setting read
(`port.currentFrame` from `dom.NewNode`, `limits.LkBound` and
`settings.SkOf`) costs 10.5 s of the generator and 5.4 s, or 11%, of
eager. Caching those reads per call would speed up every Go render,
not just this ratio.

### 32.6 Decision needed

The owner has to choose one of these:

- keep about 2–2.7× with flat memory, and take the ≤5% continuation;
- hold pages so a document's memory grows with its PDF, for about
  1.6–1.7×;
- support fixed or declared widths for documents that can supply them,
  bringing the write pass alone to about 1.15–1.2×.

D1828 measures only. No engine bytes, gates or limits change.

### 32.7 The thread-identity syscall is gone (D1829)

The syscall was in the Go host's `port.currentFrame`
(`host/go/port/port.go`), not in kin or its generated code: every read
of a limit or setting (`configuredInput`, from `dom.NewNode` through
`limits.LkBound`, `settings.SkOf`, `HyphenationPack`, `ParallelFor`)
looked the execution frame up in a map keyed by OS thread, and got the
key with `SYS_THREAD_SELFID` on macOS (`gettid` on Linux,
`GetCurrentThreadId` on Windows) inside `LockOSThread`/`UnlockOSThread`.

The key is now the goroutine's runtime `g` pointer, read in two lines of
assembly (`goid_amd64.s`, `goid_arm64.s`; darwin, linux, windows). Other
platforms keep the thread id and the pin (`goid_fallback.go`). A frame
exists only between `Enter` and its restoration on the goroutine that
holds the `g`, so the runtime's reuse of a `g` after the goroutine exits
cannot hand a frame to another goroutine; `Enter` still pins the thread.
The reads no longer call the kernel or pin the thread. Per-render
limits and settings keep their scope: `TestConcurrentFramesNeverShareAThread`,
`TestConcurrentEngineExecutionContexts` (two engines, different limits
and settings, rendered concurrently) and the new
`TestRecycledGoroutinesNeverInheritAFrame` (waves of short goroutines
that enter, leave by return or panic, or read unscoped) pass under
`-race`. A constant key fails the first and third, and a leave that keeps
its frame fails the third.

CPU, user plus system, minimum of 5 interleaved runs, main 19e8e4e54
against the change, the same PDF digests:

| Input | Before | After | Change |
| --- | ---: | ---: | ---: |
| 40 small documents | 0.392 s | 0.375 s | -4.3% |
| 40-chapter book | 1.905 s | 1.896 s | -0.5% |
| 2,000-page financial, eager | 48.31 s | 47.21 s | -2.3% |

A CPU profile of the book before the change put 15.8% in
`currentFrame`'s syscall, but the profile after it totals 1.66 s
against 1.77 s, 6%. The profiler charges signal-delivery time to the
syscall, so the 10.5 s and 11% of §32.5 overstated what the kernel call
cost; the measured saving is 0.5 to 4%, and the generator's 127.6 s has
not been re-measured.

## 33. Known column widths skip the measure pass (D1832, D1833)

The owner kept the flat windowed form (§32.6). The one CPU item left
was the measure pass for tables whose widths are known before the first
row. This section describes the mechanism and its cost.

### 33.1 When the widths are known

`pl-prepare` decides on the first window of the measure pass, when the
host's column summary is still empty. One of two things must hold.

1. **A fixed table with a definite width.** The table has
   `table-layout: fixed` and a length or percentage `width`
   (`pl-fixed`). Its columns read the column elements and the first
   row. That row is the repeated header (CSS 2.2 17.5.2.1,
   `tl-first-row`), so no body row can move a column. A fixed table
   with an automatic width is automatic layout, and it still declines
   as `pl-table-shape`.
2. **Every column has a declared width that the body rows do not
   outgrow** (`pl-declared`). Fold the header and footer rows into one
   summary and the whole window into another. Every column of the
   first summary must have a length `width` (field 5, constrained),
   and the two summaries must be equal. D1723's fold is a maximum and
   an or. So when the frame rows dominate every window, each window's
   summary is the whole table's, and the width solve reads only that
   (§31.1). A window with a cell whose content outgrows its width
   breaks the equality and declines as `pl-cell-constraints`.

When either holds, cell 20 of the cursor state records it (1 fixed,
2 declared), and the phase moves from 0 to 1 inside the first
projection. That window carries on as the count pass's first window.
The count pass is then the read that opens the source.
`pl-replays` (phase above the first read) tells a one-shot source when
to answer from the fields it kept. Go and Rust used to test `phase > 0`,
and both now ask kin. Java and C# fix the flag at the start of each
pass, so their result was already right. `pl-end` stores the reference
digest on the first read and compares later reads with it (B37). With
known widths the comparison is therefore write against count.

Cell width hints are allowed when the widths are known. Spans still
decline. The intrinsic override on the first row (§31.1, item 2) runs
only for measured tables. An automatic table without declared widths
takes exactly the D1818 path. A document that the measure path accepted
before had no width hints and no fixed layout, so this change accepts
documents and never declines one that was accepted.

### 33.2 What it changes for a source

A replayable source is opened twice instead of three times. One
consequence is the B37 case. A source that changes between its first
and second read changes between count and write. Once the write pass
has committed a window, `RenderTo` refuses it as `generator-failed`
(`generator content changed on replay`). With a measure pass, a change
on the count pass fell back before any byte. A row that outgrows its
declared width declines in the count pass, before any byte, and the
render falls back to ordinary expansion.

### 33.3 Rows and mutants

`bb bglazy` runs its window oracle (§31.3) over three frames:
automatic, fixed (`th style="width:120px"`), and declared
(`th,td{width:150px}.v{width:200px}`, with a `v` class on the header,
footer and body cells of the first column). Each frame runs at 3,000,
12,000 and 2,380 rows, and each run checks byte equality with the
drained render and peak residency (2,072 rows, bound 4,170). The
measure-window count must stay at or below a quarter of the windows a
measure pass takes (`measures × 4 × 64 × 32 ≤ n`). The fixed and
declared frames lay out 0 measure windows and open a replayable
source twice. The automatic frame lays out 2 and 6, and an automatic
frame that skipped measuring would also fail. The `outgrow` run puts a
60-character unbreakable word in the last row of the declared frame.
It must write nothing and still give the drained bytes.

The Go arm also renders the owner's ledger as
`financial.py --rows 4000 --widths fixed|declared --generator-dir`:
windowed, drained and as plain HTML. The three files must be equal,
with 2 opens, 0 measure windows and 3 write windows. They were, at
3,324,702 bytes for fixed and 3,379,026 bytes for declared.

`bb limits widths` runs the same check on all four hosts, which must
print the same words.

```
fixed:same:opens=2 fixed-count:refused:generator-failed:changed:files=1:opens=2
fixed-write:refused:generator-failed:changed:files=1:opens=2 fixed-bytes:same:opens=3
fixed-once:same:opens=1 declared:same:opens=2 declared-wide:same:opens=2
```

| Mutant | Result |
|---|---|
| Measure runs anyway: the decision recorded, the phase left at 0 and `pl-first` 0 (kin, emitted) | RED: fixed 3,000 rows, 2 measure windows against the bound 3,000 / 8,192 |
| The per-window `pl-declared` recheck off (emitted Go) | RED: the outgrown declared frame wrote 3 windows |
| Go `replaying()` back to `phase > 0` | RED: fixed one-shot, 2 writes and 301,196 bytes against 424,027 (a silently wrong file) |
| `pl-end` storing the reference only in phase 0 | RED: fixed, 0 writes (every render fell back) |

The third mutant shows that the host change is needed. Without it a
one-shot source replays a field list that is still being filled, and
the result is a short file with no error.

### 33.4 CPU and memory (D1833)

The fixed ledger is `financial.py --widths fixed`: 14 mm account code,
20 mm entity, 17 mm amount columns, and the description takes the
rest. The automatic calibration's `--pages 2000/10000/20000` gives
1,946, 8,752 and 17,499 pages, and `--rows 663100` gives 29,999.
Fixed layout fits more rows on a page than the automatic layout.
Go is `financial-go.go` with `GOGC=20` and `GOMEMLIMIT=12500MiB`,
sampling live heap objects every 5 ms. Rust is the packaged CLI
(`--generator x-ledger=file:rows.csv --frame --row-template`) with
D1758's counting allocator. Each value is the peak live heap of the
whole run, not a per-phase maximum as in §31.4. CPU is user plus system
time from `/usr/bin/time -lp`. Each figure is a single run on the loaded
machine, on main 16fbc88a9 (after D1829) plus this change. Within each
size the generator and eager PDFs have one SHA-256.
[Raw lines](data/d1833/measurements.txt).

| Pages | Host | Generator CPU s | Eager CPU s | Ratio | Generator heap MiB | Eager heap MiB | Generator MB/page | Eager MB/page |
|---:|---|---:|---:|---:|---:|---:|---:|---:|
| 1,977 (auto) | Go | 170.68 | 61.42 | 2.78× | 163.2 | 1232.9 | 0.0866 | 0.6539 |
| 1,977 (auto) | Rust | 67.48 | 31.81 | 2.12× | 116.1 | 1453.2 | 0.0616 | 0.7708 |
| 1,946 | Go | 116.60 | 56.38 | 2.07× | 166.0 | 1234.5 | 0.0894 | 0.6652 |
| 1,946 | Rust | 46.71 | 24.79 | 1.88× | 116.0 | 1453.3 | 0.0625 | 0.7831 |
| 8,752 | Go | 560.97 | 288.06 | 1.95× | 166.3 | 5442.6 | 0.0199 | 0.6521 |
| 8,752 | Rust | 271.18 | 141.18 | 1.92× | 116.1 | 6319.7 | 0.0139 | 0.7572 |
| 17,499 | Go | 1379.76 | 662.76 | 2.08× | 168.6 | 10813.2 | 0.0101 | 0.6479 |
| 17,499 | Rust | 536.05 | 328.43 | 1.63× | 116.1 | 12993.2 | 0.0070 | 0.7786 |
| 29,999 | Go | 2033.60 | 1198.23* | 1.70× | 168.6 | 18488.1* | 0.0059 | 0.6462* |
| 29,999 | Rust | 1102.81 | 596.02* | 1.85× | 116.1 | 22530.0* | 0.0041 | 0.7875* |

\* The eager render at 29,999 pages was not run: its live heap would be
about 22 GB on a 32 GB machine. The starred values extend the straight
line through 8,752 and 17,499 pages. Both hosts' generator files at
29,999 pages have one SHA-256. Go eager at 17,499 pages reached
the 300 s stage limit on its first run (the machine was loaded) and was
rerun with `NOME_LIMIT_STAGE_MS=7200000`. Heap is MiB, and MB/page is
decimal MB.

Skipping measure takes the generator's ratio on the 2k ledger from
2.78× to 2.07× on Go and from 2.12× to 1.88× on Rust. Across every size
the ratio is 1.6-2.1×, not the ~1.2× that the (4a) row hoped for. The
remaining cost is count plus write. Each of them lays out the rows once,
and D1828 measured them at 0.83× and 1.14× eager, so two reads stay
above ~2× minus the eager render's own collection cost. Count cannot go
for this document while `@bottom-right` reads `counter(pages)` (§32.2).
The generator's live heap does not depend on the page count: 116 MiB
on Rust and 166-169 MiB on Go. Its MB/page therefore falls as the
document grows, while eager stays at 0.65-0.79 MB a page.

D1832 changes engine behaviour only by accepting more documents.
D1833 is measurement only.
