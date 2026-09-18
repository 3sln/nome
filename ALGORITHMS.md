# nome — LAYOUT ALGORITHMS

What has to be implemented, where it comes from, what print lets us delete, and
what print forces us to add that Chromium does not have.

**Provenance warning.** This is written from knowledge of the specifications and
of Blink's architecture, not from reading them today. Every spec step number and
every Chromium class name here is a *pointer to verify*, not a citation. The
normative text wins; where this document and a spec disagree, this document is
wrong. WPT is the oracle.

---

## 0. The one big borrow: LayoutNG's model

Blink's layout rewrite (LayoutNG) settled on a shape that is **already what
nome specified**, arrived at from the other direction:

    layout(node, constraint_space, break_token) -> layout_result{ fragment }

* **`ConstraintSpace`** — everything the parent imposes: available inline and
  block size, percentage resolution size, writing mode, whether a new formatting
  context is established, and the fragmentation context (fragmentainer size, how
  far into it we are).
* **The output is an immutable fragment**, not a mutation of the node. A node
  laid out twice produces two fragments and is itself unchanged.
* **`BreakToken`** — an opaque "resume here" value. A node that did not finish
  in this fragmentainer returns one, and the next fragmentainer passes it back.
  Fragmentation is therefore *in the signature*, not bolted on.

Three consequences for nome, each load-bearing:

1. **The fragment tree IS the box model IR** (SPEC §2.2). We do not design a
   separate output structure; the thing layout naturally produces is the thing
   emission consumes.
2. **Immutability gives determinism and parallelism for free.** A subtree whose
   constraint space is known can be laid out with no shared mutable state — which
   is exactly the fork/join unit SPEC §6 asks for, and it means the parallel
   decomposition is a property of the architecture rather than something bolted
   on later.
3. **Layout is a pure function**, so it is kin-portable without argument.

Borrow the model wholesale. Do not borrow the class hierarchy.

---

## 1. Inventory

Ranked by implementation risk, which is not the same as size.

| Subsystem | Normative source | Risk | Why |
| --- | --- | --- | --- |
| Fragmentation | css-break-3 | **Highest** | Backtracking; interacts with everything; Chromium is weakest here |
| Grid track sizing | css-grid-1 §11 | **High** | Largest single algorithm; many interacting steps |
| Inline / line layout | css-text, css-inline, UAX 9/14/24/29 | **High** | Bidi + shaping + breaking + fallback, all coupled |
| Tables | css-tables-3 | High | Under-specified historically; border-collapse is its own algorithm |
| Flexbox | css-flexbox-1 §9 | Medium | Well specified; `min-*: auto` is the trap |
| Float / exclusions | CSS 2.1 §9.5 | Medium | Interacts with fragmentation badly |
| Multicol | css-multicol-1 | Medium | Balancing is iterative; nests inside pages |
| Block / margins | CSS 2.1 §8, §10 | Medium | Margin collapsing is fiddlier than it looks |
| Paged media | css-page-3 | Medium | Margin-box sizing is a small algorithm of its own |
| GCPM | css-gcpm-3 | Medium | Chromium barely implements it; we must |
| Counters / references | css-lists-3, css-gcpm-3 | **High** | Forces multi-pass layout — see §3 |
| Paint order | CSS 2.1 App. E | Low | Well understood, mechanical |

---

## 2. Per-subsystem notes

### 2.1 Block layout and margin collapsing

The algorithm is small; the corner cases are not. What actually costs time:

* **Margin collapsing.** Adjoining margins collapse through empty blocks, through
  parents with no border/padding, and self-collapsing blocks collapse their own
  top and bottom together. Carry a *margin strut* (the set of adjoining margins
  seen so far, positive and negative maxima) rather than a number.

  **The reason it cannot be a number** is that CSS 2.1 §8.3.1 defines the
  collapse over the whole *set* of adjoining margins, not as a binary rule
  applied repeatedly, and the two disagree. The smallest case is
  `{-320, +320, -320}`: over the set it is 0, and folded pairwise it is −320,
  because collapsing −320 with +320 to 0 destroys the fact that a positive of
  320 was ever seen. A single running total cannot hold a positive and a
  negative maximum at once, so there is nothing for the next margin to collapse
  *against*. Two numbers can, and the fold over the pair is associative and
  commutative because a max and a min separately are. `nome.strut`, `bb strut`.

  **A strut worth zero is not an empty strut** — three distinct states share
  the value 0 (nothing contributed, one margin of 0, `+10` with `−10`), and
  which of them holds is what decides whether a block's own position is still
  open. So the strut carries a contribution *count*, which also tells a
  self-collapsing block from one whose top and bottom collapsed together.
* **BFC block offset resolved late.** A block's own position may not be known
  until a child forces it (clearance, a float, a non-collapsing edge). LayoutNG's
  trick is to leave it unresolved and resolve on first need, re-laying-out the
  subtree if the guess was wrong. This is one of the few places a *speculative*
  layout is unavoidable.
* **Clearance** interacts with collapsing: clearance prevents collapse through.

### 2.2 Inline and line layout

The most coupled area in the engine, and the one where "port shaping into kin"
(SPEC §5.1) pays off or fails.

Pipeline:

1. **Segment** the text — UAX #29 grapheme clusters and word boundaries.
2. **Bidi** — UAX #9 resolution to levels, then reordering per line *after*
   breaking, not before.
3. **Itemize** by script (UAX #24), by font fallback, and by style run.
   UAX #24 defines the Script and Script_Extensions properties and then leaves
   the procedure to the implementation — "programs must resolve any of the
   special Script property values … based on the context of the surrounding
   characters" is the whole of the guidance, and there is no conformance file.
   So the script half is a port of Blink's `ScriptRunIterator`, and Chromium's
   tests for it are the corpus. The script *numbers* are ICU's for the same
   reason: the rule that picks between two candidates compares them as
   integers, so a numbering of our own would give different glyphs (D288).
4. **Shape** each run — GSUB/GPOS against the font tables. Cache aggressively;
   shaping the same run twice is the default performance bug here.
5. **Break** into lines — UAX #14 plus CSS tailoring (`line-break`,
   `word-break`, `overflow-wrap`, `hyphens`). Not a pair table: LB9 collapses
   a combining mark onto its base and half the remaining rules scan a run
   (`OP SP* ×`, `NU (SY | IS)* × PO`), so the rules are applied in order
   against the text rather than looked up by class pair. What it produces is
   break *opportunities*; choosing among them is this pipeline's last step,
   not this one.
6. **Position** — baseline alignment, `vertical-align`, atomic inlines,
   `text-align` including `justify` with expansion opportunities.

Specific traps:

* **Shaping must not be done per line.** Shape the paragraph, then slice; a
  ligature or a mark cluster spanning a break must be re-shaped only at that
  boundary. Getting this backwards is both slow and wrong.
* **`text-align: justify`** needs expansion opportunity classification, which is
  script-dependent (inter-word for Latin, inter-character for CJK, kashida for
  Arabic if we go that far).
* **Hyphenation** — Liang's pattern algorithm, TeX/Hunspell patterns. Not
  optional for print: narrow columns without hyphenation look broken.
* **Line breaking quality is a print differentiator.** Browsers use greedy
  first-fit. Print engines can afford **Knuth–Plass total-fit**, which produces
  visibly better paragraphs. These disagree, so it cannot be the default under a
  Chromium-parity goal — it is an opt-in mode. Recorded as a decision, not
  smuggled in.
* **Vertical writing modes** (`vertical-rl`, `text-orientation`, `text-combine-upright`)
  are not optional for CJK documents, and they touch every geometry computation.
  Logical/physical separation from day one, or retrofit everything later.

### 2.3 Floats and exclusions

Model as an **exclusion space**: a set of rectangles with a side, queried as
"given this block offset and this line height, what inline space is available?"
Positioning follows CSS 2.1 §9.5.1's nine rules; the subtle part is the
*shrinking* of available space as line height varies, and `clear` resolution.

Floats plus fragmentation is a known-bad interaction: a float may not fit in the
remaining fragmentainer and must be pushed, which changes what fits above it.

### 2.4 Flexbox

css-flexbox-1 §9 is one of the better-written layout specs; follow it literally.

1. Generate items; 2. base size and hypothetical main size; 3. container main
size; 4. collect into lines; 5. **resolve flexible lengths** (the freeze/unfreeze
loop); 6. cross sizes and baseline alignment; 7. alignment and distribution.

The traps are two:

* **`min-width: auto` / `min-height: auto`** — the automatic minimum size, which
  is content-based and is where most real-world flex bugs live. It interacts with
  `aspect-ratio` and with scroll containers (which we mostly do not have — a
  print simplification).
* **Percentage resolution against an indefinite main size** during step 2.

### 2.5 Grid

The single largest algorithm. Two halves:

**Placement** (§8.5): explicit placement, then the auto-placement cursor over
the implicit grid, in sparse or `dense` mode. Straightforward but detail-heavy.

**Track sizing** (§11), which is the hard one:

1. initialize each track's base size and growth limit;
2. resolve intrinsic track sizes — items that span one track, then items spanning
   N tracks in increasing span order, each distributing space across the tracks
   it crosses, and each of `min-content`/`max-content`/`auto` distributing
   differently;
3. maximize tracks;
4. **expand flexible tracks** — the "find the size of an `fr`" sub-algorithm,
   itself a loop that re-treats tracks as inflexible when they would be starved;
5. stretch `auto` tracks.

Then `subgrid` (css-grid-2) re-enters track sizing with the parent's tracks,
which is a second, non-obvious pass. **Masonry (css-grid-3) is out of scope** and
should be said so explicitly.

### 2.6 Tables

Not a legacy afterthought — documents are full of them.

* **Fixed layout** — first row and column widths only. Easy.
* **Auto layout** — the content-driven column distribution: min/max content
  widths per cell, spanning-cell distribution, then container-width distribution.
  Historically under-specified; css-tables-3 is the current best text.
* **`border-collapse`** — a conflict-resolution algorithm of its own (style, then
  width, then a fixed precedence order), plus half-border geometry that shifts
  the table box.
* **For print, repeating headers and footers across pages** — `<thead>`/`<tfoot>`
  re-emitted per fragment. Browsers do this in print only; we do it always.

### 2.7 Multi-column

Balancing is **iterative**: guess a column block size, lay out, measure the
overflow, adjust, repeat to a fixpoint or an iteration cap. Inside a paged
context a multicol can fragment across pages, so the fragmentainer nests — a
column is a fragmentainer inside a page which is a fragmentainer. Get the nesting
right in the model or this becomes intractable.

### 2.8 Fragmentation — the centre of gravity

css-break-3. This is where a print engine earns its keep and where Chromium is
weakest, so "borrow from Chromium" helps least here.

* **Break points** are classed (A/B/C) by where they sit relative to boxes and
  line boxes. Forced breaks (`break-before: page`) always win.
* **`break-inside: avoid`, orphans and widows are backtracking constraints.** You
  discover at the bottom of a page that the break you took is illegal and must
  retreat to an earlier one. This is the thing that makes fragmentation not a
  single forward pass. Chromium's answer is to track *early break candidates*
  during layout and re-run the fragmentainer with a forced earlier break when the
  natural one is rejected. Adopt that; the naive alternative is exponential.
* **Monolithic content** cannot be broken and must be pushed or overflow.
* **Break propagation**: a forced break discovered deep in a subtree propagates
  up to the fragmentation root.
* **Nested fragmentation contexts**: page ⊃ multicol ⊃ page, and in
  fragmented flex/grid, rows fragment but items may not.

**Flex and grid fragmentation is genuinely under-specified**, and the browsers
that implement it disagree. Every case needs a written decision recorded against
observed Chromium behaviour. This is SPEC §13.3 and it is the largest unknown in
the project.

### 2.9 Paged media and sheeting

css-page-3, plus the parts print engines add.

* **`@page` selectors**: `:first`, `:left`, `:right`, `:blank`, and **named
  pages** (`page: chapter`), which select different page geometry per element —
  meaning page size can change mid-document.
* **The 16 margin boxes** (`@top-left-corner` … `@bottom-right-corner`). Their
  sizing is a small distribution algorithm of its own (css-page §5.3.2): the
  three boxes along an edge share the available length, with rules for which
  grows. It reads like a one-dimensional flexbox with its own vocabulary.
* **`position: fixed` repeats on every page.** Not "stays on screen" — there is
  no screen. Page-relative, laid out once per page box.
* **Sheeting** is the step above pages and Chromium does not have it: page boxes
  are imposed onto *sheets*. Duplex (and what `:left`/`:right` mean under it),
  N-up, crop and registration marks, bleed and trim boxes, and the PDF boxes that
  express them (`/MediaBox`, `/CropBox`, `/BleedBox`, `/TrimBox`, `/ArtBox`).
  A page and a sheet are different nouns and the code should say so.

### 2.10 GCPM — what documents need and browsers lack

css-gcpm-3, implemented by print engines and essentially absent from Chromium.
This is where nome is not chasing parity but exceeding it.

* **Running elements** — `position: running(header)` removes an element from flow
  and `content: element(header)` places it in a margin box. Running headers that
  change per chapter.
* **`string-set` / `string()`** — capture text (a heading) and reproduce it in a
  margin box, with `first`/`last`/`start` resolution per page.
* **`target-counter()` / `target-text()`** — cross-references: "see page 42".
* **Footnotes** — `float: footnote`, the `@footnote` area, footnote counters and
  the call/marker split. Footnotes *change the available page height*, so they
  feed back into fragmentation. Genuinely hard.
* **Leaders** — `content: leader('.')` for tables of contents.

---

## 3. The finding that changes SPEC.md: layout is multi-pass

**`target-counter()` and page-number references force a fixpoint.**

You cannot know what page a cross-reference points to until the document has been
laid out. But the reference's rendered text ("42" vs "7") changes the width of
the line it sits in, which can change line breaking, which can change
pagination — which can change the page number. Print engines resolve this by
laying out repeatedly until page assignments stop changing, with an iteration cap
and a documented tie-break when it oscillates.

The same is true, more weakly, of `string-set` running headers and of any
counter whose value depends on pagination.

SPEC §2.2 currently reads as though Projection is a single pass. It is not: it is
**a loop to a fixpoint**, and that has consequences the spec must state —
determinism requires the iteration order and the cap be specified, the cap being
hit must be a named error rather than a silent stop, and the per-pass cost is the
real performance story rather than a single layout.

---

## 4. What print deletes

The reason this is tractable at all. Most of Blink's complexity is not layout.

| Deleted | Why it is safe |
| --- | --- |
| Incremental layout, invalidation, dirty bits | The document never changes. Lay out whole documents. |
| Style recalc diffing, transitions, animations | No timeline. Evaluate once at a defined instant. |
| Compositing, layerization, tiling, GPU raster | We emit vector PDF. |
| Scrolling, scrollports, scroll anchoring | No scrollport exists. |
| **Scrollbar gutters** | `overflow: auto` never reserves space — this *simplifies layout arithmetic*, not just painting. |
| Hit testing, selection, caret, editing, IME | No interaction. |
| Observers (Intersection/Resize/Mutation) | Nothing observes; nothing mutates. |
| `position: sticky` | Degenerate without a scrollport. |
| iframes, site isolation, cross-origin | Out of scope. |
| Media, canvas, WebGL | Out of scope. |
| Device pixel ratio, zoom, viewport meta | The medium defines the geometry. |
| `content-visibility`, lazy layout | Everything is laid out; nothing is skipped. |
| JS engine and all bindings | SPEC §4. |

Kept in reduced form: **form controls render statically** (no interaction, though
PDF form fields are a possible later feature), and an **accessibility tree is
still needed** — not for geometry, but because tagged PDF requires document
semantics.

---

## 5. What print adds that Chromium does not have

Read as the inverse of §4 — the places where borrowing stops.

1. Sheeting, imposition, bleed and marks (§2.9).
2. GCPM in full (§2.10): running elements, footnotes, leaders, cross-references.
3. Fragmentation as a first-class concern rather than a print-path afterthought.
4. Repeating table headers and footers as normal behaviour.
5. Multi-pass layout to a fixpoint (§3).
6. Named pages, and therefore page geometry that varies within one document.
7. PDF structure: tagged PDF, outlines, link annotations, conformance profiles.

---

## 6. What to prototype before committing to a roadmap

Ranked by how much a wrong answer would cost later.

1. **Fragmentation with backtracking**, on block layout alone. If the early-break
   mechanism does not work cleanly in a kin-portable form, every subsequent
   algorithm inherits the problem. Prototype before anything else.
2. **The multi-pass fixpoint** (§3) — cheap to prototype with a counter, and it
   settles the Projection signature before ten subsystems are written against it.
3. **Shaping in kin**, for one script with GSUB/GPOS, measured against HarfBuzz
   for correctness and against the "not worse than hand-written" rule for speed.
   This is the largest single bet in SPEC §5.1 and the one that would hurt most
   to reverse.
4. **The fragment tree serialization**, because it is the cross-target identity
   gate (SPEC §9.1) and nothing can be verified across four languages until it
   exists.
5. **Grid track sizing**, as a pure function with no layout around it. It is
   self-contained enough to write and test in isolation, and it is the best early
   measure of whether the kin vocabulary is expressive enough for real algorithms.

---

## 7. Prior art: the paged-media engines

Prince (YesLogic), Antenna House, PDFreactor, WeasyPrint and Vivliostyle have
been doing this for twenty years. Prince is the most feature-complete and the
most useful to study, because its documentation marks its own extensions with an
asterisk — so it is a readable map of *what documents need that CSS did not
have*, maintained by people who found out the hard way.

SPEC §12 is the policy for adopting any of it. This section is the inventory.

### 7.1 Subsystems this survey added that §1 was missing

Four, and they are not small:

* **Page floats.** `float-reference: page | column`, `float-defer-page`,
  `float-defer-column`, plus Prince-only `float-policy`, `float-placement`,
  `float-modifier`, `float-tail`. A figure that floats to the top of the page, or
  defers to the next one if it will not fit. Standards-track as css-page-floats-3
  for the core. **It interacts with fragmentation directly** — deferring a float
  changes what fits on the page, which changes where the break goes — so it
  belongs in the fragmentation design from the start, not after it.
* **Image resolution mapping.** `image-resolution`, and Prince's
  `background-image-resolution`. How a raster image's pixels become a physical
  length. On screen this is device-pixel-ratio and nobody thinks about it; in
  print it decides whether a 300 dpi photograph is placed at 300 dpi or blown up
  four times. Not optional, and it was absent from §1.
* **Binding-relative insets.** `inset-inside` / `inset-outside` — margins
  relative to the binding edge, so the gutter is wider on the bound side of both
  recto and verso. CSS logical properties resolve against *writing mode*, which
  is a different axis entirely; there is no standard way to say this.
* **Named flows.** `flow()` — route content to a named region elsewhere in the
  document. Adjacent to the moribund css-regions.

### 7.2 What Prince has that is now standards-track

Worth knowing, because it means we implement the *spec*, not Prince:

running elements; `string-set` / `string()`; footnotes including
`footnote-display` and `footnote-policy`; page groups and `:nth()` page
selection (css-gcpm-3). Leaders, `target-counter()` / `target-text()`, and
`bookmark-level` / `-label` / `-state` (**css-content-3**, not gcpm-3 — gcpm-3
explicitly says they moved). Page floats' core (css-page-floats-3). `marks`,
`bleed`, named pages (css-page-3). The `hyphenate-*` family (css-text-4).
`image-resolution` (css-images-4).

`bookmark-level` is the cautionary tale in SPEC §12: a Prince extension whose
name a working group later took.

### 7.3 What is Prince-only and worth having

`@prince-pdf`'s viewer preferences (page layout, page mode, duplex,
display-doc-title); `-prince-pdf-role-map` for tagged-PDF role mapping;
column-scoped footnotes; the page-float properties beyond the spec's core;
`caption-page`, controlling which page a table caption repeats on;
`hyphenate-patterns`, naming a pattern file. All of these land in SPEC §12.2 —
prefixed and flagged.

### 7.4 What to skip

* **`prince-opentype()`** — an alternative interface to OpenType features,
  predating and superseded by `font-feature-settings`. Implement the standard.
* **`line-stacking-strategy`** — from a line-layout draft that did not survive.
* **PDF JavaScript** (`-prince-pdf-script`, `-prince-pdf-event-scripts`) —
  refused on principle, SPEC §12.3.
* **Script in the input document** — Prince runs JavaScript; nome does not, and
  that is SPEC §4 rather than a gap.

### 7.5 The other engines, briefly

* **WeasyPrint** — open source, Python, deliberately standards-first rather than
  extension-first. The best reference for *what the specs actually say*, and its
  test suite is worth studying.
* **Vivliostyle / Paged.js** — implement css-page and gcpm as JavaScript
  polyfills on top of a browser. Useful as executable readings of the paged-media
  specs, and as a source of test documents.
* **Antenna House** — XSL-FO heritage, exceptional CJK and vertical-writing
  support. The reference to check vertical-writing behaviour against, given §2.2
  flags it as unavoidable and pervasive.

---

## 8. `display: contents`, in more detail

Promoted out of "box tree construction, and the usual cases" because nome's
component model depends on it (SPEC §2.2). A transparent wrapper or a
control-flow component — `<x-if>`, `<x-for>`, a layout passthrough — must
generate no box, or it interposes itself between a flex or grid container and
the items that container is supposed to see.

The element generates **no box of its own**, and its children are laid out as
though they were children of its parent. Everything else about it still happens,
and that is where the work is:

* **It still matches selectors and still inherits.** Styles set on it propagate
  to its children; only the box is gone. So it is not `display: none` and it is
  not unwrapping the element in the DOM.
* **In flex and grid it is a passthrough**: the *children* of a
  `display: contents` element become the flex items or grid items, not the
  element. This is precisely the behaviour the component model needs and the
  reason it cannot be approximated.
* **`::before` and `::after` still generate boxes**, parented as if to the
  element's parent.
* **Unusual elements ignore it.** css-display-3 lists the cases — replaced
  elements, `<img>`, form controls, and most table parts — where
  `display: contents` computes to something else or has no effect. Implement the
  list; guessing produces an engine that disagrees with every browser on
  `<img style="display: contents">`.
* **Fragmentation**: no box means no break opportunity of its own, and no
  `break-*` of its own to honour. Its children's break opportunities are what
  exist.
* **Tagged PDF**: an element with no box still has *semantics*. Browsers had a
  long-running class of accessibility bugs where `display: contents` dropped
  elements from the accessibility tree; nome must not repeat it, because the
  structure tree is generated from the same data (SPEC §2.3). The rule is that
  the box tree loses it and the structure tree does not.

The interaction worth designing for deliberately: a custom element expanded with
a shadow root, styled `display: contents`, whose shadow content is what actually
produces boxes. That is the common shape for a component, and it means
`display: contents` and shadow-root slotting have to compose correctly — the
host contributes no box, the shadow tree does, and slotted light children are
laid out in the shadow tree's boxes.
