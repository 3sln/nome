# nome — SPECIFICATION

An HTML/CSS document engine that produces PDFs, written once and compiled into
four languages. No browser, no JavaScript engine, no headless anything.

Status: **working engine in all four targets**, with projection, pagination
and PDF emission; §1.3 states the measured goals. This file is normative.
`ROADMAP.md` tracks implementation and remaining work.

---

## 1. What nome is

A **library**, in Rust, Go, Java and C#, that turns a document plus a medium
into a paginated file. The deliverable also includes a thin Rust `nome`
executable: `nome input.html -o out.pdf`. Repeated `--setting NAME=VALUE`,
`--limit NAME=INTEGER`, `--root DIR` and `--allow-host HOST` flags forward to
Config and the stock resolvers (§5.3); the executable performs argument/file
I/O and adds no rendering or resource-admission policy. No file/HTTP resolver
is installed without its corresponding explicit flag. Its fallback medium is
794×1123 CSS pixels, horizontal LTR, and author @page rules can replace it.
`--version` prints package metadata; engine failures exit nonzero.

The four implementations are not ports maintained in parallel. **One source
generates all four**, through `kin` (`../kin`), and the generated code is
checked in and reviewed like any other code. Where a language genuinely
differs, it differs in a small, named, hand-written layer — never by letting
the four drift.

Distribution beyond the four:

| Consumer | How |
| --- | --- |
| JavaScript / TypeScript | Rust → WASM |
| C, C++ | Rust, `extern "C"` |
| Babashka / Clojure | a pod over Rust |

Those three are **bindings, not targets**. They add no kin arm and no
vocabulary; they wrap a build of the Rust library. A bug fixed in kin reaches
them for free.

Package versions follow `version.edn` and agree across every binding and
manifest. During 0.x, minor releases may change API or PDF bytes; patch
releases preserve both. API declarations and explicit host differences are
checked against the preceding tag, and a patch must render the complete
regression inventory byte-identically across all four hosts. The release
version is never an input to PDF generation or metadata. Distribution and
release procedures are in [docs/releasing.md](docs/releasing.md).

Adopter entry points are the [README](README.md), [SDK and CLI guides](README.md#install),
[determinism contract](docs/determinism.md) and generated
[CSS support reference](docs/css-support.md). Packages remain unpublished.
`bb docs --check` verifies displayed quickstarts against locally packaged
artifacts, checks generated catalogs and links, and compares the checked-in
invoice/report PDFs across all four hosts. Catalog recognition is distinct from
the curated rendering status and measured acceptance/WPT scope.

### 1.1 What nome is not

* Not a browser. No script execution, of any kind, ever. This is a capability
  boundary, not a deferral — see §4.
* Not a renderer of live documents. The document is read once; nothing mutates
  it afterwards.
* Not a layout engine with its own opinions. Where the CSS specifications and
  Chromium disagree, **Chromium wins**, and the divergence is recorded as a
  test with a comment saying which spec text it contradicts.

### 1.2 The goal, stated so it can be measured

Parity with Chromium's print path, for the subset of the platform that does not
require script. "Parity" means: for a corpus of real documents, nome's output
and Chromium's `Page.printToPDF` output agree within a stated perceptual
threshold, page for page. The corpus, the threshold and the exceptions are
artefacts this project maintains, not aspirations — see §9.

### 1.3 Goals — what nome is for

nome's case is throughput on the common job: **many small and medium
documents** — invoices, receipts, reports, labels, letters — rendered one
after another, in a service whose CPU goes almost entirely to exactly that.
On documents of that shape nome is already **about 10x Chrome's CPU-seconds
per document** (`docs/research/path-to-10x.md` §0), because a browser's fixed
per-job cost (a renderer process, IPC, a paint-ready compositor) dominates a
short job the way it never dominates a 400-page book. No browser process, no
script engine to sandbox or patch; **deterministic** — byte-identical output
across all four targets (Rust, Go, Java, C#), every run; and **embeddable**
down to wasm, C and a Babashka pod (§1), nowhere a browser can follow.

Accessibility belongs to this workload: invoices, reports and letters often
require tagged PDF or PDF/UA. Emission preserves document reading order and
natural language independently of visual positioning and bidi order.

On long, text-dense documents — books, the case hardest on a hand-written
layout engine against a decade of browser engineering — the honest target is
**2x Chrome per CPU-second today, with a staged plan toward 4x**
(`docs/research/path-to-10x.md` §6), not the 10x this project once asked of
every document alike. ROADMAP.md's track CP carries that plan forward one
measured, byte-identical step at a time.

---

## 2. The layers

Four stages. Each has a **serializable value** as its output, which is what
makes the boundaries real: every stage can be tested alone, cached, diffed
across the four languages, and diffed across versions of nome.

    source bytes
        │
        ├─ 0. EXPANSION ────────► expanded HTML (still just HTML)
        │
        ├─ 1. DOCUMENT ─────────► Document      (DOM + stylesheets + cascade)
        │
        ├─ 2. PROJECTION ───────► Projection    (the static box model IR)
        │
        └─ 3. EMISSION ─────────► PDF bytes

The stage names are the layer names, and the value each produces carries the
same name. "A Projection" is a noun in this codebase.

### 2.0 Stage 0 — Expansion (custom elements, without script)

Custom elements are resolved **before parsing finishes mattering** and without
a scripting engine, by a preprocessing pass that rewrites the document into
one containing only declarative shadow roots.

An **expander** is supplied by the embedder against a tag name. It receives the
element's attributes and its light-DOM children, and answers HTML. nome
installs that HTML as
`<template shadowrootmode="open">…</template>` inside the element, then walks
the result looking for further custom elements, and repeats.

    <x-card title="Hi"><p>body</p></x-card>

    ──expand──►

    <x-card title="Hi">
      <template shadowrootmode="open">
        <div class="card"><h2>Hi</h2><slot></slot></div>
      </template>
      <p>body</p>
    </x-card>

Four properties this shape buys, each load-bearing:

1. **The output is ordinary HTML.** It can be written to disk, inspected,
   diffed, cached and fed back in. A bug in expansion is a bug you can look at.
2. **Shadow DOM is the real thing, not a simulation.** Slotting, `:host`,
   `::slotted()`, `::part()`, inheritance across the boundary and scoped
   styles all behave as they do in a browser, because the structure is the same
   structure. Declarative shadow roots in the *input* are supported by the same
   code path — an embedder that wants no expanders at all still gets Shadow DOM.
3. **Expansion is a fixpoint, and it terminates.** Iteration proceeds until no
   unexpanded custom element remains, bounded by a depth limit and a total
   expansion budget, both configurable, both reported as an error rather than
   a truncation when hit.
4. **It is pure**, in the sense that matters: an expander is a function of what
   it reads — its attributes, its children, and whatever it asks the expansion
   context for (§2.0.2). It performs no I/O of its own; anything it needs comes
   through the context (§5.3, §2.0.3) so that caching and determinism hold. It is
   *not* a function of its element alone, and §2.0.2 is what that costs. It need
   not be *replayable* — §2.0.3 resumes it rather than re-running it.

**An expander's answer has three independent parts**, each optional:

    { shadow:   markup or absent    — what to attach as a shadow root
      children: markup or absent    — a replacement for the light children
      state:    opaque text or absent — recorded for other elements to read }

`shadow` distinguishes three outcomes, and **declining is not the same as
rendering nothing**:

| `shadow` is | Shadow root | The element renders |
| --- | --- | --- |
| markup | that markup | the markup |
| the empty string | an empty one | **nothing** — no `<slot>` to project into |
| **absent** | none attached | its light children, unchanged |

The third row is why it is an option rather than a string. An expander that
inspects its attributes and decides this instance needs no shadow DOM says so by
answering nothing, and the element is left as it was — while still being
recorded as expanded, so a second pass does not ask again. Forcing that case
through `<slot></slot>` would work and would be a lie: the element would carry a
shadow root it never wanted, and `:host` rules would start applying to it.

`children` is what makes an expander able to **normalise its own content** —
rewriting a loose authored form into a canonical one. It is also the only
mutation an expander can perform outside itself, and §2.0.2 turns on that fact.

`state` is **opaque to nome**, which escapes it, stores it in the expansion
annotation, and hands it back on request. nome never parses it, never validates
it and has no view on its format — the expander that wrote it and the expander
that reads it are both the embedder's, and they agree without nome's help. This
is the same line kin draws around a tag.

**Open:** whether an expander may answer a *built subtree* rather than markup
text, to skip a parse. Markup-only is specified now because it keeps property
(1); the alternative is recorded in `ROADMAP.md`.

#### 2.0.2 The expansion context, and contextual custom elements

A `<x-tab>` needs to know what its enclosing `<x-tabs>` decided. A `<x-figref>`
needs the number the `<x-figure>` it points at was given. These are **contextual
custom elements**, they are most of what makes a component vocabulary useful,
and they cannot be served by an expander that sees only its own element.

So an expander is handed a **context**, and the context can reach the rest of
the document:

    ctx.attr(name)              this element's attributes
    ctx.children()              its light children
    ctx.ancestors()             enclosing elements, nearest first
    ctx.closest(selector)       the nearest matching ancestor
    ctx.query(selector)         matching elements, in DOCUMENT ORDER
    ctx.state(node, k)          a node's recorded state, expanding it if needed
    ctx.expand(node, k)         force a node's expansion
    ctx.live()                  am I still in the tree?
    ctx.resource(url, k)        resolve a URL (§5.3)
    ctx.acquire(key, opts, k)   obtain something from the provider
    ctx.release(thing)          give it back early

The ones taking a `k` may need to wait, so they are continuation-passing and
§2.0.3 says why. In the Rust, Go, Java and C# bindings `k` is invoked inline and
they read as ordinary calls.

**`acquire` / `release` is dependency injection for expanders**, and it is what
lets a component expand itself from something it could not otherwise reach — a
data source, a configuration value, a template store, a translation catalogue, a
pricing service. The **`Provider`** is the embedder's:

    { acquire(key, options) → thing
      release(thing)        → void }

Called `Provider` rather than anything narrower because what it hands back is
not always a service — configuration and static data are the obvious cases — and
not `ResourceProvider`, because `Resource` already means URL resolution two
lines above (§5.3), and two adjacent things called resource would be a reading
hazard rather than a naming quibble.

`key` is a string, `options` and the returned thing are **opaque to nome**,
which carries them and never looks inside — the same line drawn around recorded
state and around a kin tag.

Two rules make the lifecycle safe rather than a leak waiting to happen:

* **Every acquisition is released, in reverse order, when the run ends** —
  including when it ends in an error. An expander that forgets does not leak, and
  one that wants to release early may, with a second release being a no-op
  rather than an error.

  **An `acquire` that answered NOTHING is still an acquisition, and is still
  released.** A provider asked for a key it does not have gives back its
  empty answer — null, nil, `None`, whatever the language spells it — and nome
  records that and hands it to `release` at the end of the run like any other.
  This is deliberate and it is the only rule here that costs the embedder
  something: a `release` must tolerate the empty value. The alternative is worse,
  because it makes the pairing conditional — a provider could no longer count its
  own calls to know what is outstanding, and "every acquisition is released" would
  become "every acquisition that returned something", which is a rule about the
  ANSWER where every other rule here is about the CALL.

  It is also, for a provider that hands out a sentinel rather than a null, the
  only way to learn the run is done with it.
* **Reproducibility across runs is the embedder's**, exactly as for custom URL
  schemes (§5.3 rule 6). nome guarantees identical output for identical inputs;
  whether a data source answers the same thing twice is not something it can
  promise, and saying so is better than implying otherwise.

**Expansion is therefore demand-driven within a top-down order.** Reaching an
unexpanded element and needing its state forces it wherever it sits in the
document — outermost-first, as the next subsection requires, so that forcing a
deep element expands the chain above it rather than reaching under it. That is
the capability, and the next four subsections are what it costs.

##### Order, so that the result is a function of the document

The base traversal is **document order, depth-first, pre-order**; `ctx.query`
answers in document order; a forced expansion runs to completion before its
requester resumes. Nothing about the result may depend on which element happened
to be visited first, and specifying the order is how that is guaranteed rather
than hoped for — §7 depends on it.

**AN ELEMENT IS NEVER EXPANDED BEFORE ITS ANCESTORS ARE.** Pre-order gives that
for the base walk, and `ctx.expand(X)` is held to it too: forcing `X` first
forces every unexpanded custom element above `X`, outermost first, and then
`X`. So an expansion never lands inside a parent that has not run yet, and no
expander is handed children that a later expansion is about to replace.

The alternative — force `X` where it sits and let its ancestors catch up — is
what makes the disconnection case below common rather than exotic, because the
only mutation an expander can make outside itself is to replace its own
children. Expanding outermost-first means that by the time an element runs, the
tree above it is settled.

An element whose expander **declined a shadow root** (§2.0) is expanded, and
counts as expanded here. The optional shadow root is what lets a component be
a pure content normaliser, and top-down would stall on one if declining did not
count.

##### Cycles are an error, named

`ctx.expand(X)` while X's own expansion is already on the stack is a **cycle**,
and it is refused with an error naming every element on the path. It is not
broken arbitrarily, and X does not quietly answer "absent": either of those makes
the output depend on which element the traversal reached first, which is the one
thing §7 cannot allow.

##### Disconnection, and why the hazard is bounded

An expander may replace its own light children, and that is the only mutation
any expander can make outside itself. It follows — and this is worth stating as
a bound rather than a warning — that **a requester can be disconnected only by
expanding one of its own ancestors.** Nothing else can orphan it.

**Outermost-first makes that nearly unreachable**, which is most of why the
order is specified: `<x-tab>` asking its `<x-tabs>` ancestor to expand finds it
already expanded, so the rewrite that would have orphaned the tab happened
before the tab was ever reached. What is left is the case where an ancestor is
reachable but was skipped — nothing is registered for it, so it was never a
candidate — and an expander then registers nothing and forces it anyway. The
rule below covers that rather than being the common path.

So `ctx.expand`'s continuation is handed a result, not a value:

    ctx.expand(node, k)   →   k(ctx', { outcome, state, live })

      outcome:  expanded | already-expanded | no-expander | not-custom
      state:    the callee's recorded state, if any
      live:     WHETHER THE CALLER IS STILL IN THE TREE

`live: false` means: stop. Anything you compute now is discarded. And that is
not a courtesy but a rule, stated so the behaviour is defined rather than
emergent — **an answer returned by a disconnected expander is discarded, in
full.** `ctx.live()` lets an expander check at any point rather than only after a
call.

Discarding rather than applying is the only coherent choice: the element the
answer describes is no longer in the document, so applying it would write into a
tree nothing can reach, and silently keeping it would make the output depend on
the traversal order that orphaned it.

##### What this does to the fixpoint

§2.0's fixpoint survives, with re-entrancy inside each step: walk in document
order, expand each unexpanded custom element that has a registered expander —
which may recursively force others — and repeat until no unexpanded custom
element remains, since an expansion can introduce new ones. The depth and budget
limits cover the recursive case too, and a cycle is caught by the rule above
rather than by exhausting the budget.

An expansion that is waiting on a continuation (§2.0.3) is **in progress, not
finished**: it does not count as expanded, it still holds its place in the cycle
check, and the fixpoint is not reached while any continuation is outstanding.

#### 2.0.3 Asynchrony, by continuation

`acquire` fetches from a data source. `ctx.resource` reads a file. Both are
asynchronous in every language an embedder is likely to use — and the kin core
is **pure and synchronous** (§6), because four languages' async models do not
port and never will.

On Rust, Go, Java and C# this is not a problem: the host blocks on its own future
and the core never knows. **In WASM it is**, because JavaScript cannot block on a
promise, and the JS binding is one nome committed to (§1).

**So a context operation that may not answer immediately is
continuation-passing** *in the binding an expander is written against*:

    ctx.resource(url, k)          k is invoked with a NEW context
    ctx.acquire(key, options, k)  that has the answer in it
    ctx.state(node, k)
    ctx.expand(node, k)

The context is a **value, and an immutable one**. A continuation is not resumed
with a mutated context; it is called with an extended one. So "what this expander
has learned" is a thing you can point at rather than an accumulation in a bag.

**But the CORE INTERFACE is a state machine, not a continuation**, and that is
a correction: §2.0.2's driver was written as though kin ran the loop and called
out to each expander, which is what would have needed kin to hold a
continuation. It does not. An expander's answer is HTML, the parser reads a
`Blob`, and `nome.lang` has no way to build one from an arena — so the answer
is passed *in*, and the loop belongs to the host:

    init the driver
    loop: ask which element is next, or which set of them
          run whatever it named — awaiting, if the host is one that must
          apply the answer

kin owns the ORDER, the cycle check and the two counters, because §7 depends on
the first and four loops would be four chances to get it wrong. The host owns
the loop, which is how it holds the stack — and holding the stack is the whole
of what let the four blocking targets off in the first place. **A host that
cannot block awaits between naming an element and applying its answer, and kin
is not on the stack while it does.**

Three consequences, and the first is why this shape rather than the obvious one:

* **Nothing is re-run.** The alternative — suspend, discard, and run the pass
  again once the host has answered — is simpler in the core and throws away every
  expansion that had already completed. It also forces every expander to be
  *replayable*, which is a much stronger demand than being a function of what it
  reads. Continuations ask for neither.
* **A host that can block never sees a continuation.** Its SDK invokes `k`
  inline, immediately, and an expander written against the Rust, Go, Java or C#
  binding reads as ordinary straight-line code. Only WASM pays, and JavaScript
  has `async`/`await`, so it reads as straight-line code there too. The
  continuation is the *portable core interface*, not the ergonomics.
* **The core holds no closures, and that is a choice rather than a limit.**
  Neither kin nor `nome.lang` forbids one. A tag names a HOST TYPE per target —
  `Cells` is `*port.Cells` in Go and `&mut crate::port::Cells` in Rust — and
  `@kin:link:form:` annotations in the host source make that type's operations
  kin forms. An `Expander` tag over a Go `func`, a Rust `Box<dyn Fn>`, a Java
  interface and a C# delegate is the same mechanism, and it would work: the
  type lives in the target and the algorithm stays in kin.

  What nome does instead is name the embedder's thing **by a key** and reach it
  through the port — a resource by its URL, an expander by its tag name, the
  host owning the table in both cases. One pattern rather than two, and the
  core never holds a LIFETIME. Lifetime is the whole subject of `acquire` and
  `release` above, and it is the thing four targets disagree about most: a
  calling convention is a template, and who may keep a reference to what, for
  how long, is not.

  So a continuation is host code: kin stores an opaque handle and calls back
  out through the port, exactly as it does for recorded state and for whatever
  the `Provider` hands back.

**EXPANSION IS NOT THE ONLY PLACE THIS HAPPENS**, and it took writing the WASM
binding to notice. The RESOLVE PHASE (§2.1 stage 2) fetches: a `<link>` is a
reserved place until then, and what fills it comes through a resolver that
§5.3 dispatches by scheme. That resolver is called *synchronously, from inside
the phase* — which is fine for a host that can block and impossible for one that
cannot. So the resolve phase gets the same treatment and for the same reason:
the host owns that loop too, a resolver may answer **not yet**, and §5.3 rule 8
says what that outcome is and what makes it different from the five ways a fetch
can fail. A host that can block never produces it.

The two loops are not one loop, and that is deliberate. Expansion reaches a
fixpoint over the ELEMENTS of a document and resolution fills the POSITIONS of
its cascade; stage 1 opens nothing and reads nothing (§2.1), so the first has
finished before the second begins. A single machine spanning both would have to
say what it means for an expander to be waiting while a stylesheet is also
waiting, and nothing needs that.

**Resumption order is specified**: answers are applied in the document order of
the elements they belong to, so two runs that resolve at different speeds still
produce the same document. Several things needed at once are requested as a set
and applied once, so a slow data source is not serialised behind a slow file —
and the set is not the host's to choose. The driver names it: **every element
waiting that has no waiting ancestor.**

That condition is what makes a set safe rather than merely convenient. An
element whose ancestor is waiting is not in it, because the ancestor goes first
(§2.0.2) — so no two members are related, and since an expander can only
replace its own children, expanding one member cannot disconnect another. The
answers may therefore be prepared in any order and are applied in document
order.

##### Where asynchrony stops

**Async exists in stages 0 and 1 only.** Stage 1 closes with a **resolve phase**
that fetches everything the document references — every image, every font, every
`@import` — and **stages 2 and 3 are fully synchronous.**

This is not tidiness, it is what makes the design possible. Continuation-passing
works where the *host* holds the stack; layout is a deep recursion inside
kin-generated code, and putting that engine into continuation-passing style is
not something to attempt in four generated languages. Fixing the boundary here
means the bulk of nome — layout, fragmentation, paint, the PDF writer — never
suspends, and that the `Task` fork/join of §6 never has to compose with
asynchrony.

It is also achievable rather than aspirational: after cascade, every URL the
document references is known, so the resolve phase has a finite set to fetch and
can fetch it concurrently. A resource discovered *after* that point — which
should not happen, and would mean the resolve phase has a gap — is a named error
rather than a silent synchronous fetch.

#### 2.0.4 Lazy expansion: which hosts may be laid out as they are reached (BG2a, D1642)

**Lazy expansion is an execution strategy, not a second meaning.** Property 1
above stays true as a statement about what expansion MEANS: the expanded
document is ordinary HTML, and `Engine.expand` produces it whole, exactly as
before -- the eager form, the one to inspect, diff and cache. BG2 (ROADMAP)
lets a render lay a shadow host's tree out when layout reaches it, window by
window, and free it after its last page -- so a document mostly made of one
generated table needs memory that does not grow with its length. A lazy render
must produce the eager render's PDF byte for byte; `bb bglazy` renders every
fixture both ways and compares the files.

**Lazy is automatic wherever it is eligible, and eager otherwise** (owner,
2026-12-10), with a diagnostic naming why a host went eager. Eligibility is a
pure function of the expanded document -- its tree, its cascade and the run's
EXPANSION RECORD -- in `nome.lazy` (`lz-reason`). A shadow host the run expanded
is eligible when, asked in this order, none of these names it:

| reason | the host ... |
| --- | --- |
| `replaces-children` | had its light children replaced by its expander: they are outer nodes, matched by outer selectors |
| `queried` | was reached into: a `ctx.expand` or `ctx.state` from outside its shadow tree named a node inside it |
| `not-block-level` | has an inline (or table-internal) box: `display` is not `block`, `list-item`, `flow-root`, `contents` or `none` |
| `not-block-container` | is a flex, grid, table or ruby container, whose content is laid out as a whole |
| `out-of-flow` | is a float or absolutely positioned: shrink-to-fit, sized from its content |
| `parent-not-in-order` | has a nearest box ancestor (through `display: contents`) that is not a block container -- a flex, grid or table container places its items together |
| `intrinsic-ancestor` | has an ancestor that sizes from its content: a float, an absolute box, an atomic inline, a table cell (auto layout) or a flex or grid item -- each needs the content's min- and max-content first (BG2d) |
| `undeclared-resources` | has a shadow tree that references a resource (`src`, `srcset`, `poster`, `data`, a `link`'s or SVG `href`, a `url(` or `@import`; not a `data:` URL): the resolve phase must know every URL before layout (§2.0.3), and nothing can declare one yet (BG3) |

A host with no box (`display: none`) is eligible: there is nothing to lay out.
**The ancestors are the flat tree's** (§2.1's box tree, D1641): a slotted host's
parent is its slot. **The record is the one fact the tree cannot keep** --
which answer parts each element got and which shadow trees were reached into
-- so each host's expansion loop writes it (`lz-note`, `lz-reach`) and a
document read back from a bundle, or expanded by an earlier engine, has none:
its shadow roots are input, rendered eagerly. Reading the document through
`ctx.document()` is not a `ctx.*` query and is not recorded; BG2b, which makes
a lazy host's shadow tree absent until it is reached, decides what such a read
sees. (Recording the call itself was tried and refused, D1647: `ctx.document()`
is how every expander finds the node it passes to `ctx.expand`, so it would
make every other host of every such run `queried`. What a read can count as
reaching in is the nodes it touches, which is BG2b's.)

**The diagnostic** is `Document.LazyEligibility(engine)` (Go; Rust
`lazy_eligibility`, Java `lazyEligibility`, C# `LazyEligibility`, C
`nome_lazy_eligibility(doc, eng)`, C++ `Engine::lazy_eligibility(doc)`, JS
`engine.lazyEligibility(doc)`, the pod's `lazy-eligibility`, the CLI's
`--lazy-report`), asked after the resolve phase: a line per shadow host the
engine expanded, in the order it expanded them -- its tag name, its node number
and `lazy`, or `eager` and the reason (`x-ledger 12 eager intrinsic-ancestor`).
Empty when the engine expanded no host. Dart has no expansion API yet (BG3b).
Today every render is eager whatever the line says; BG2b acts on it.

**Placeholder hosts and arena marks (BG2b, in parts).** `Engine.Render` (and
`RenderTo`) is the LAZY render -- automatic, no switch -- and the staged path
(`expand`, `resolve`, `project`, `emit`) is the EAGER form; `bb bglazy` renders
every fixture both ways on the Go, Rust, Java and C# hosts and requires the same
bytes. Every arena nome keeps only pushes, so a lazy host's memory can be given
back only by TRUNCATING each arena to the host's MARK: everything the host's
tree made must be numbered after everything that outlives it.

* **The node mark (D1660).** Expansion appends each answer's nodes as it parses
  them, so a host's tree is a block in the middle of the arena (a `<details>`'
  user-agent tree, a light-children replacement, a later host come after it).
  The lazy render renumbers the arena after the fixpoint and before slot
  assignment and the cascade (`nome.lazy`'s `lz-mark`): every CANDIDATE host's
  shadow tree -- a shadow answer, light children not replaced, not reached
  into, no resource, the reasons above that need no cascade -- moves to the
  end, hosts in the order the expansion record first names them, each tree's
  nodes and every other node keeping their order. Node numbers carry no
  document order any reader depends on (the cascade walks the tree, the box
  tree the flat tree), so nothing can observe it. The mark is taken before
  generated content: `::before`/`::after`/`::marker` nodes are made after it,
  so the truncatable suffix is the host's tree only once materialising it
  appends it after them (below).
* **Box order is a rank, not a number (D1667).** Box numbers used to carry
  document order -- an element's box numbered before its children's, an
  anonymous box after the contents it wraps -- and readers relied on it: the
  paint order, the text pass's walk from the last box down (the ToUnicode
  table's order, the glyphs' first use), a table's source order (border
  conflicts, its anonymous parts), the float bands' paragraph order, bookmark,
  picture and structure-element order. Moving a host's descendant boxes to the
  end of the box arena changed 16 of 30 renders (D1660). Now every box carries
  its RANK -- its place in that order, the allocation order `bt-build` has
  always had -- and the arena the inverse (`bf-rank`, `bf-order`, both deltas
  so an arena nobody renumbered reads rank = number; `bx-rank`, `bx-ranked`);
  every walk that means document order walks the ranks, every comparison that
  means "before" compares them, and every table kept "in box order" (band
  rows, a grid's parts, the paint lists) is in rank order. A box made after a
  renumbering gets rank = its number, after every other. `bt-permute`
  renumbers the boxes and keeps the ranks, so nothing can observe a box's
  number: `bb bglazy` renders every case with every expanded host's descendant
  boxes moved to the end (`bt-descendants-last`, the box mark BG2b-3 will
  take), and every tenth tracked test input with three random subtrees moved
  last and with every box renumbered at random, and requires the same bytes.
* **Placeholder boxes and the host loop (D1678).** The lazy render's box tree
  HOLDS every eligible host that makes a block box of its own (`nome.lazy`'s
  `lz-holds`): the box walk makes the host's box, in its place, and no
  children; then a host loop builds each held host's children -- the same
  walk (`gather`) -- after every other box and child run, above the BOX MARK
  (`bt-build-held`), and sets every box's rank to the one the whole walk
  would have given it: a held host's boxes rank right after the boxes made
  before its children would have been, and every box made after that point
  ranks past them (`bt-rank-held`). Not held, though eligible: a host with
  `display: contents` or `none` (no box of its own), a host inside another
  held host (built with it: one mark a tree), and a host inside a list item
  (an outside marker hangs in the first line of its item's first block, which
  may be the host's). `bb bglazy` reads the mark off the arenas -- each held
  host's subtree walked, its boxes and runs one block above the mark, the
  blocks back to back to the arenas' ends -- and compares the arena with the
  whole walk's, each held host's allocation run moved last: box for box, rank
  for rank, child list for child list.
* **The cascade's element list (D1679).** `cw-begin-at` with the node mark lists
  each candidate host's own element in its place and its flat descendants (its
  shadow tree, then its light children) after every other element, host by
  host, so its style rows are one block after every outer element's. Nothing
  reads positions as document order; `cw-modes` still meets each element's
  flat parent first.
* **Generated content a block a host, through host summaries (BG2c, D1683).**
  The lazy render makes generated content (`nome.generated`'s
  `gn-generate-at`, given the node mark) one BLOCK a candidate host, in the
  element list's order: first every slot is PLANNED for every element (which
  `content` waits for the counters, which counter names it reads -- interned
  in the eager walk's order -- with no node made), then, the outer elements
  first and each host after them, every step the eager walk takes for every
  element at once: the `::before`/`::after`/`::marker` and own-`content` slots
  made, the deferred slots built in tree order, the form values, the wrappers,
  the marker wrappers, the placeholders, the first letters and first lines,
  the footnote pseudo-elements. A host's own `::before` and `::after` are
  outer content, made with its element; its flat descendants' are its block's.
  So the generated nodes and generated style rows are blocks: the outer ones,
  then each host's (`bb bglazy` reads the owners off the tree and checks it).
  What runs in tree order across a host is read through its SUMMARY:
  - *counters* (every name, `list-item` and `footnote` included): a host's
    counter rows -- its `::before`, its flat descendants, its `::after` -- are
    one RUN right after its own row, and css-lists-3 4.4's inheritance crosses
    a run's edges only so: every row inside takes its sets from inside or from
    the host's row, and no row after it reads a row inside but the next row,
    which takes its values from the run's last row for counters that are all
    the host's. So a host's ENTRY STATE is its own row's counter set, its EXIT
    STATE that set with the values its last row holds, and a reversed
    counter's start counts through it by a fold (the sum of the steps, the
    last non-zero one, the `counter-set` that ends it). `nome.counters`'
    `ct-resolve-runs` resolves the rows outside every run in order and each run
    from its entry state alone, as a tree of its own, and continues from its
    summary; the answer is `ct-resolve`'s cell for cell;
  - *quote depth*: what a run of deferred slots does to the depth is
    max(d - qa, 0) + qb whatever d is (a closer at nought is ignored,
    css-content-3 2.4.2), read off the slots' `content` without making them
    (`gn-qt-fold`); the outer pass moves the depth on by it where the host's
    rows would be, and the host's slots are built from the depth it entered
    at.
  The summaries are kept on the document (`hsum`: per run the block, its rows,
  the entry and exit state). `bb bglazy` compares every one with the whole
  walk's state at the host's edges -- every row's counter sets cell for cell,
  the entry against the host row's set, the exit against the last row's, the
  quote depth at each run's first row and after its last -- and requires the
  lazy PDF to be the eager one's bytes.
* **What a summary does not yet carry (BG2b-4, BG2c).** The sequential state
  layout and the rounds make, not generation: `string-set` values and running
  elements (resolved after the loop over the winner, `mg-pass`), bookmark and
  outline entries and the ids `target-*` and links resolve against
  (`ef-bookmarks`, `ef-anchor-index`, read over every box), the footnote area a
  host's pages use, and the run-length (page, count) vector a host
  contributes to a round's state (§2.2.1; it orders as the expanded vector).
  Those become a host's summary when its pages are laid out a window at a
  time (BG2b-4) and a round may skip a host whose entry state is unchanged
  (BG2c). A `target-counter()` outside a host naming an element inside it
  reads that element's counter row, which today's resolution still has.
* **Every arena in unit order (BG2b-4a, D1694).** A UNIT is a held host (the
  box mark's): its shadow tree and every host nested in it, the generated
  content of its block, its light children's style rows and boxes. Once the
  box tree's inputs are made the lazy render renumbers (`nome.lazyorder`'s
  `lz-block-order`) so that each unit's records are one block after every
  outer record and every earlier unit's, units in order, in every
  node-numbered arena: the node arena -- [outer nodes][outer generated
  nodes][unit 1's tree, unit 1's generated nodes][unit 2's ...] -- the style
  arena's rows (a unit's cascade rows, then its generated rows), and every
  table that names a node: the expansion record, the node marks, the slot
  table, the element list's node table, the writing-mode table, `pgen`, the
  generated image nodes, the resolved counters' per-node rows and
  counter-style scopes, the display table, the host's own maps by element;
  the computed-text table and the pseudo-elements' arenas are refilled in the
  new order. A unit's light children keep their numbers (they are parsed with
  the document; only their rows and boxes are the unit's). The fix-ups after
  the box walk (a multi-column container's anonymous block and column sets)
  are put back in their owners' blocks (`lz-box-block-order`, through
  `bt-permute`, which keeps every rank), so the box and child arenas are in
  unit order too. The BLOCK MARKS (five cells a unit: host, nodes, style rows)
  say where each block starts. Three tables are packed -- an index a row or a
  node, then shared blocks (the style arena, D1624; the computed-text and
  used-length tables, D1616/D1617) -- so there a unit is a suffix of the
  index and a suffix of the blocks, each block first used in unit order, not
  one suffix of the arena. Not reordered, and so not cuttable: a unit holding
  an SVG element (its inline pictures were built over node numbers), a
  document whose container queries were measured (the measurements are by
  node). Numbers carry no order (D1660, D1667), so the bytes cannot change;
  `bb bglazy` reads every arena's unit blocks off its contents -- each
  parsed node's unit off the tree, each generated record's off its origin
  element -- and checks the block marks against them.
* **The memo (BG2b-4a, D1694).** The expansion answer is no longer only the
  tree in the node arena: each candidate host's shadow tree, as the node mark
  left it, is copied into a store of its own (`lz-memo-put`: node rows with
  every link relative to the tree, then its attribute records, then the text
  every span names), from which `lz-memo-get` materialises it anywhere,
  numbered from where it lands. One arena of cells, kept in memory (the
  owner's default, 2026-12-10) and spillable as bytes through the embedder's
  spill port; a cut does not touch it. `bb bglazy` materialises every host's
  tree from its memo and compares it with the tree, node for node.
* **The cut (BG2b-4a, D1695).** Unit k and every unit after it are given back
  by cutting each arena at unit k's mark. The rounds hold every box until they
  settle, and emission reads the nodes, boxes, child runs, computed text and
  `pgen` through its last pass (the outline's bookmarks and the link targets
  walk every box, `ef-file-early`), so the cut made today is of the arenas
  emission never reads, at emission's start, after the paint inputs and every
  computed-value read (`lz-cut-dead`: the style arena and its index, the
  display, writing-mode and slot tables, each node's font size), and only
  when the attempt is the last -- no face pending, or nothing emission draws
  that could ask for one. The PDF is unchanged (`bb bglazy` renders every case
  with the cut). It lowers no peak: the peak is the projection rounds'.
* **Generator windows (D1818).** In the restricted class in §2.0.5
  the host rebuilds the frame with its resident rows at each step.
  The table measure fold retains column maxima across steps. A subsequent
  step supplies those maxima to the normal width solver before flow.
  Until end of input, the final page is provisional. Accept at most 64
  complete pages, retain the remaining rows and one or two predecessors
  for border collapse and row parity, fetch and retry from the unaccepted
  page. When a cell spans the proposed cut, back up to the last page
  boundary without a cell continuation. If no safe cut exists the
  count trial declines the optimization.
  Count and write use identical cuts. The write pass carries page numbering,
  PDF object offsets and font use across steps, discarding the replayed
  prefix. The window bounds the number of resident rows for a bounded
  row density and chunk size. It places no absolute bound on bytes.
* **Eager windows from the document's own bytes (EW2, D1876).** `Render` and
  `RenderTo` on the four native engines (and the SDKs over them) take the
  generator windows' route for an EAGER document whose bytes are a generator
  frame and plain rows, decided on the bytes before any parse (`pl-document`,
  `nome.pull`, which matches its tags in the bytes' ASCII lowering read in
  place, with no lowered copy of the document, D1910): exactly one `<tbody`, at which the document splits; the head
  before it passes `pl-frame` (a `<table>`, `<thead>` and `<tfoot>`, and nothing
  `pl-safe` refuses but, since D1962, one declarative shadow root's start tag
  written exactly `<template shadowrootmode="open">` or `"closed">` as the
  first child of a custom element's bare start tag -- every window then
  parses the same shadow root and its rows are the shadow tree's, as a
  generator's are, §2.0.5; since D2013, the shadow root may instead be one
  bare default slot closing it, `<slot></slot></template>` in any ASCII case,
  whose light table the slot projects into the host), the bytes between it and the last `</tbody></table>` pass
  `pl-chunk` (plain `tr`/`td` rows of text), and the rest after it passes
  `pl-safe`. The engine must have no expander or generator, no `Packs`, at most
  one user sheet, no setting but `eager-window-pages`, and a job of inputs the
  windows' writer carries (`jb-windowed`, `nome.pdfjob`, D1884): object
  streams, encryption with its passwords and permissions, attachments, the
  rendering intent and black point compensation, and nothing else (no
  imposition, colour conversion, PDF/X, output intent or Factur-X). A HELD
  FILE (`pd-streams-file` 0: object streams, encryption) stays in the
  window's `out` from one write window to the next, the host carrying it as
  it carries the writer's arenas, and is repacked or rewritten whole at the
  last; an encrypting render draws its entropy once, at its first write
  window. The rule guards the generator's windows too. The document is
  windowed only when its rows exceed `eager-window-pages` pages (§5.5's
  settings, default 128 = two windows of `pw-pages`, 0 = every admitted
  document) at `gr-rows-guess` rows a page (`pl-over`; owner, 2026-12-24: only
  above a size threshold). Each window is the document's head, the rows the
  cursor holds (one byte range of the source's rows, its carried prefix
  included) and its tail, expanded as a document of its own; the cursor, its
  passes, its cuts and its declines are D1818's, `counter(pages)` in a margin
  box comes from the held pages (D1902, below) or, where they refuse, the
  count pass (`pl-total`), and the PDF is the whole render's
  byte for byte (`bb bglazy`). A decline before the write pass's first byte
  renders the document whole; one after it under `RenderTo` is
  `emit-incomplete`. The staged stages (`Expand`, `Project`, `Emit`) are
  unchanged and always whole. THE CLI (D1885) takes the route for an HTML
  input with no generator: the Rust engine's `try_render_eager` answers the
  write windows' missing-glyph list joined (`pj-missing-join`, `nome.projloop`:
  each window's characters with their `font-family` text, worded by the
  whole render's own `pj-pairs-text`), and declines -- the CLI then renders
  the staged way -- where that cannot be the whole render's warning: a
  missing-hyphenation or -segmentation warning, a missing glyph while a
  `Packs` could answer it, a window whose list was full, a join past the cap,
  or one character met in two windows in different families. The staged
  render it falls back to marks its document as `render`'s own
  (`own_as_render`, D1911): it reads nothing of the document after the emit,
  so the cascade's working arenas go back and the pages are written in
  batches as under `RenderTo`, and it peaks where `RenderTo` does (`bb cli`).
* **Eager windows over a resident document (EW5, D1897, D1898).** `Render`
  and `RenderTo` on the Go and Rust engines (and the SDKs over them), for an
  eager document the routes above decline, under the same engine conditions
  as EW2 and with a source longer than `eager-window-pages` pages of census
  weight (`ew-over`, `nome.eagerwin`: `ew-page-weight` a page, decided on the
  source's length before any parse): the document is expanded, resolved and
  cascaded once, its generated content and display arena made, and the
  census (`nome.eagerwin`) cuts its flow into units. The census walks the
  FLAT tree (D1962; CSS Scoping 1 §2.2, `nome.flat`): a shadow host's
  children are its shadow root's, a slot's its assigned nodes or its
  fallback, so units may live in a shadow tree (a window copies the shadow
  root, the slot table and the flat parents with the nodes it keeps). The
  spine and its units are found among BOX children (D2011): a `display:
  contents` element -- a slot by HTML's UA sheet, or any element so styled
  -- is looked through, its children taking its place, and stays in the
  skeleton, so the light content a `<slot>` projects is the units. A block
  window declines before its layout where its units are not in node order
  (93, a named slot's or a shadow paragraph after the slot's flat order:
  the whole render reads named strings in node order) or where a box of no
  unit with ink in it lies between two units' boxes (92, loose text or an
  inline element straight in the spine; D2012), and a `target-text()` of a
  looked-through element declines as one of the spine's ancestors does
  (17). Every refusal before the first window names a reason
  (`pl-units-why`, `nome.pull`: 48 refused, 49 units under the threshold),
  as every decline in a loop does (`pl-reason`); the render goes on whole. It is windowed when the
  census admits it (`ew-admits`: no reason in a unit or the document, none in
  the skeleton but a running element or named page -- a `string-set` and a
  bookmark are no reason anywhere since EW7, D1899/D1900, nor a named page,
  a spread break or a page selector since EW7 (b), D1918; `er-flow`
  refuses a line clamp, a fieldset or legend and a root block-start margin,
  which the named-page flow lays out otherwise), its spine is a row group of
  rows or a block container, and its units' weight is over the threshold.
  Each window is EW4's window document over units [lo, hi) (`nome.ewslice`:
  the skeleton, the window's units, renumbered, the cascade output copied by
  class), projected with D1818's cursor (`nome.pull`) and, in the write pass,
  emitted; then dropped. Table rows are cut as D1818's rows. A block window
  takes the named-page flow. Each page end's PORTABLE BREAK TOKEN (EW6,
  D1904, `pl-token-push`, `nome.pull`) is the flow's break token in the terms
  every window shares: the spine's child it stops in (a unit), the break
  kind (inside a unit, unforced or forced before one), and the path below
  that child, one (child or line index, consumed block size) pair a level.
  A block window ends (D1905), in order, at the latest page within its pages
  that a unit starts whole, whatever its start margins; else at its last
  page within them before its speculative last, inside a unit; else at the
  first page after them a unit starts whole; with none it grows, doubling
  its weight target up to twice a production window's, and then declines.
  The next window anchors at the unit of the latest page at or before the
  cut that a unit starts whole, lays that unit out after one carried
  predecessor with a break before it that forces the page and is of the
  whole render's kind there -- `page` where that break was forced, else the
  resume break `bk-resume` (`nome.breaks`), which truncates the unit's start
  margins as the unforced break did (css-break-3 5.2) -- skips the
  predecessor's pages and those it lays out again up to the cut (at most
  twice `pw-pages`), and must start the first page it commits at the token
  it carries, field for field; a window that does not declines
  (`pl-token-mismatch`; the internal `EwLoopRender` reports it as an
  error, a fault for the oracle). A document with a resolved picture or CSS
  image is not windowed (a window numbers its pictures by its own document,
  D1905), nor one whose spine, or a box above it, clips its overflow
  (`eb-clip`, `er-flow`). FLOATS ACROSS A CUT (EW7 (c), D1908, D1920): an
  in-flow float in a unit is no reason, whatever the document declares
  (D1908 lifted it only under a declared page, while a block window's
  named-page flow and a whole render's flow 0 broke a paragraph beside a
  float differently; D1916 and D1921 made them agree); a float in the
  skeleton stays `er-float`, and one beside a page reference is no reason
  (D2029 lifted D1956's `er-float` for the two). A
  window with floats lays out its own rounds (`pj-window-ok`,
  `nome.projloop`). A PINNED PARAGRAPH (D1991, D2029) -- one a window's
  settled round laid out against rows its placements do not give, a D1069
  pin, the round loop's tie-break and a function of the rounds before it --
  makes the pages it is placed on no cut (`pl-token-unsettled`), and the
  window that commits a page it is placed on must pin it too: a window
  that pins one it does not commit names it to the next (its unit and its
  box's rank past the unit's, `pl-pin-name`, `nome.pull`), and a window
  that commits it unpinned, or finds its unit cut past, declines
  (`pl-pin-lost`), as does one that pins a second while one is named
  (`pl-pins-two`). A BROKEN FLOAT'S LAST PAGE (D2074): a float broken
  over pages is drawn on each as its whole box cut there (css-break-3
  5.4.1), so a committed page's bytes read the size of its last fragment,
  sized by the page it is on; a page after the last page a window's unit
  starts on is laid out under the last page name the window knows, where
  the whole render may start its next unit. A window (not the last) that
  commits a page of a float placed on a page past every resident unit's
  start asks for more units, as a window with no cut does (`pl-grow`,
  `pj-float-run-reach`, `nome.projloop`), and declines past the growth
  limit. Each page's token also records the float state
  (`pl-token-floats`): the floats live beside the token's path -- deferred
  whole or broken and resuming -- counted and digested by their unit
  relative to the token's, their pre-order place in it and their consumed
  size; one live outside the spine's units makes the page no cut. A page
  that a unit starts whole with a float live is no edge: a cut there is a
  cut inside, replayed from an edge where none is, so a window never starts
  with a float it did not lay out, and the next window must reach the
  carried float state with the rest of the token. Nor is a page whose unit
  follows a floated unit (D2081): the next window lays its units out from
  its carried predecessor, and a float is no in-flow sibling before the
  unit, so a forced break there (a `page` change) would not break and the
  unit would land on the float's page, short of the token (fuzz seed
  132295). PAGE SELECTION ACROSS A
  CUT (EW7 (b), D1918, D1919): a unit's `page` and its spread breaks
  (`left`, `right`, `recto`, `verso`) and the document's `:left`, `:right`,
  `:blank` and `:nth()` page rules are no reason. A resumed block window
  numbers its pages as the window's up to the page its anchored unit
  starts on, found in the flow by the page end record naming that unit
  begun whole (`pl-base-anchor`, `nome.pull`), and as the document's from
  there (`fl-run`'s `pbase`, `nome.footflow`): that page is the document's
  pages committed before less the replay, every `@page` selection, `:nth()`
  index and spread break's blank page there reads the document's page and
  the document's page progression (its first window's: a carried
  predecessor's spread break reaching the window document's root would
  suppress a leading page the document does not have), and the passes
  after layout read the side by `pl-prog` (the document's progression
  shifted by the window's page offset). `:first` stays the document's
  first page: a resumed window's committed pages are past its predecessor's.
  The page end record before a spread break's blank page names the page
  after the blank, so the unit there is an edge and the blank the earlier
  window's. A page group the skeleton opens (the spine or a box above it,
  with a `page` and a forced `break-before`) keeps the document's page it
  opened on: each window leaves the root-to-spine path's group starts
  (`pl-groups-out`) and the next takes them at its anchor
  (`pl-groups-anchor`). A window that does not find its anchor's page, or
  whose pages take page insets by side (`nome-inset-inside`/`-outside`),
  declines (`pl-base-missed`, `pl-insets-refused`). FOOTNOTES ACROSS A CUT
  (EW7 (e), D1924, D1925): a footnote (`float: footnote`) in a unit is no
  reason (`er-footnote`, apart from the page floats' `er-page-float` since
  D1924); one in the skeleton is. Each page's token also records the
  footnote queue the page starts with (`pl-token-notes`, `nome.pull`): the
  called notes not yet placed whole -- deferred because the area is full or
  a policy moved them, or split with their rest to come -- and a digest of
  where the first of them resumes (split or not, its body's token cell and
  consumed size). A page that a unit starts whole with a note waiting is no
  edge: a cut there is a cut inside, replayed from an edge where the queue
  is empty, and the next window must reach the carried queue with the rest
  of the token. A window drops its carried predecessor's notes
  (`pj-notes-from`, `nome.projloop`), lays out its own rounds
  (`pj-window-ok`), and numbers its notes from the footnote counter's state
  the window before it carried to its anchor (`xp-footnote-carry`,
  `xp-footnote-values-from`, `nome.pageref`: the running value, the previous
  note's document value, and a page-context reset of css-gcpm-3 2.5.2
  between the last call and the anchor), its own pages from the anchor on.
  An inline or compact note (the area's shared paragraph) keeps the
  document whole (`pj-window-ok` -5). `counter(pages)`
  comes from the held pages (D1902, below) or, where they refuse, the count
  pass; the held pages take footnotes. PAGE FLOATS ACROSS A CUT (EW7 (d),
  D1934): a page float (`float: top`/`bottom`/`snap-block()`, a page or
  column `float-reference`) in a unit is no reason; one in the skeleton is
  (`er-page-float`), and so is an authored `float-defer` anywhere (`eb-flow`:
  N past a window's last page is that page, not the document's). Each
  page's token also records the page floats waiting at its start
  (`pl-token-pfloats`): deferred for want of room or held back, or placed
  in a unit the page has not begun, counted, and a digest of the first's
  unit, place and marker. A page that a unit starts whole with one waiting
  is no edge, and the next window must reach the carried floats with the
  rest of the token. A window lays the page floats of its carried
  predecessor out as absent (`pj-pfloats-from`) and lays out its own
  rounds. NAMED STRINGS ACROSS A CUT (EW7 (a), D1899):
  every pass carries one entry a name -- the whole document's exit value at
  the window's last committed page (`mg-carry-out`, `nome.margin`) -- into
  the next window, whose assignment table is that entry at page -1 and its
  own assignments on its committed pages and after (`mg-string-carried`), so
  each of css-gcpm-3 1.1.2's keywords answers in a margin box or a bookmark
  label as in the whole document. Running elements are not carried: one in
  a unit keeps the document whole (`er-strings`). THE OUTLINE BY WINDOW (EW7
  (f), D1900): each write window adds the bookmark records of the headings
  whose first box is on one of its committed pages, numbered in the file's
  pages, to the render's (`ef-bookmarks-window`, `nome.emitfile`), and the
  file's end builds the outline from them as the whole render does; no open
  level crosses a cut. THE PLAIN GLYPHS ARE THE WHOLE DOCUMENT'S (D1898,
  D1920): a cluster is drawn without ActualText only where every pair of the
  whole document's map names its glyph as its one character, and a window's
  own pairs can name a glyph otherwise (the bench book's bold `C`, from `C`
  and a small-caps `c`). The count pass merges its windows' body glyph pairs
  as the writer will (`ef-plain-body-last`, `nome.emitfile`) and that merge,
  the whole's body map, is what every write window's verdict reads, then its
  own margin pairs (`tp-plain-index-of`, `nome.textpass`); its last window is
  projected once more for the document's first margin pair, whose glyph the
  write pass forces where the body and margin pairs meet (`tp-plain-index`'s
  `cut` and `force`). Each write window notes the entry its verdict read for
  every glyph its pairs name (`ef-plain-note`); two windows reading two for
  one glyph, or a note the whole document's map (the writer's merge at the
  last window) does not give (`ef-plain-check`), or the D1898 glyph's
  collision (`ef-plain-collision`), refuse the held pages before a byte
  (below) or decline a counted render. A HYPHEN THE LINE BREAK INSERTS has
  a pair of its own in its paragraph's table (D2081, `tp-hyphen-pair`): the
  shaped text holds no glyph for it, so it had none, and a whole render drew
  it plain where only a margin box's `-` named its glyph while a window
  whose margin boxes are held drew it under ActualText, a glyph no note
  names (fuzz seed 132970). So the map names an inserted hyphen's glyph
  as `-` (or U+2010, `pa-hyphen-source`) and it is drawn plain unless
  another pair names that glyph otherwise. The PDF is the whole
  render's byte for byte (`bb eagerwin --loop`). A document the census
  refuses is projected from the document the route prepared (no second
  expansion); a decline inside the loop renders it whole from its source;
  one after the write pass's first byte under `RenderTo` is
  `emit-incomplete`. Java and C# keep the whole path (no window builder
  there), and so do the staged stages and the CLI's staged render.
* **Held pages for `counter(pages)` (D1902, D1903).** EW2's byte route (four
  engines) and EW5's loop (Go, Rust) take no count pass: the cursor is held
  (`pl-hold`, `nome.pull`), so it goes from the measure pass (automatic
  widths) to the write pass, or starts there. A window that is not the last
  lays out no margin box (the total moves nothing in the page area, D1110);
  it lowers its pages' bodies (`pd-lower-run`, D1768) and holds each page as
  its settled deflate prefix (`dz-hold`) with the lowering state, the ctm
  stack and the body's resource uses (`ep-held-store`, `nome.emitloop`, a
  ninth writer arena), writing no content stream. The last window lays out
  every page's margin boxes with the total known, numbered from the first
  page (`mg-held-pass`, `nome.margin`), and its emission finishes the held
  pages first, in page order (`ep-held-finish`: the margin boxes lowered from
  the body's state, `dz-finish`, the stream objects), so object numbers,
  glyph order, ToUnicode, object streams and encryption are the whole
  render's. Nothing reaches the writer before the last window. The held
  pages refuse (`pl-refuse-held`, reason 8) where a window's page context
  differs from the first's (`pl-held-context`: geometry rows, `@page`
  candidates, writing mode, root font size, viewport, page frames, the
  running elements and named strings), where a window after the first
  assigns a named string or running element on a page it writes, a margin
  box has a background image, an assignment reaches back, the flow has
  footnotes, the file is imposed, or the D1898 glyph collides or a window's
  plain-glyph verdict is not the whole document's (D1920: the held windows
  read their own pairs; the count pass gives the write pass the whole's
  body map); the host then
  renders the document again through the count pass. The generator windows
  keep the count pass. `bb bglazy` checks the held route takes no count
  pass and holds at most 8,192 cells a page (D1903).
* **The held pages' store (D1914, D1915).** The held records are the
  render's, not a window arena's: kin hands each to the host (`held-put`,
  `held-get`, `nome.port`) and keeps only an index (a record number and a
  glyph range a page) in the ninth arena. The host keeps them for the render
  -- one store on the window loop's state, put on each window's emission --
  in pieces of 2^20 cells that never move, so the store grows by its records
  alone (one arena that grew by a quarter copied every record at each step,
  the old and the new storage live at once: twice the records at the peak).
  WITH A SPILL OPENER ON THE CONFIG (BG1a's, below) the records go to ONE
  spill the opener answers for the render, opened at its first held page and
  closed (dropped, disposed) when the render ends, four little-endian bytes
  a cell, and only their offsets (12-16 bytes a page) stay in memory; each is
  read back once, at the last window. With none they stay in memory: the
  library still never writes to disk unprompted. The bytes are the same
  either way; a spill that fails is `spill-failed`. A host with no held
  store refuses the held pages (the count pass renders).
* **Links by window (EW9, D1906, D1907).** In every windowed render (the
  generator windows, EW2's and EW5's), link annotations are end-only
  records: the annotations, the page tree and the pages naming them are
  written when the file ends, and a GoTo's `/Dest` names its target page's
  object by the page's index in the file (`[page /XYZ null top null]`, no
  `/Dests` name tree). Each write window adds, for its committed pages
  numbered in the file's pages, its links' rows -- a URI resolved, a `#name`
  by its name (`ef-link-to`'s `deferred`) -- and the place (page, top) of
  every id whose element it lays out first there (`ef-links-window`,
  `nome.emitfile`); the last window's file resolves each `#name` to the first
  window's place of that id (a GoTo to none is dropped, as one render drops
  it) and writes the rows in one render's order, the boxes' links a window
  at a time from the last window to the first (the text pass walks the boxes
  in reverse rank order) and then the inline SVGs' by page
  (`ef-links-held`). That order is one render's only while no box writes
  links on both sides of a cut, so a page inside a unit is no cut where the
  box the token resumes inside holds a link, or where a float is live and a
  float of the window holds one (`pl-link-split`, `nome.pull`, D1909). A
  link's target may be in a later window or an earlier one. The census no longer counts an HTML `<a>`'s `#` link; any other `#`
  reference (an SVG `<use>`'s, an SVG `<a>`'s) is still `er-link`.
* **General shadow windows (planned, BG2b-4b).** Layout reaching a held host materialises its
  shadow tree a page window at a time (its top-level children
  that fill the window): the nodes appended above the node mark, cascaded with
  the host's computed style as their inheritance parent, its own sheets and the
  outer `::part` rules, their boxes above the box mark, the per-box passes run
  for them, laid out from the entry state; after the window's last page is
  emitted, every arena is truncated to the marks. The answer is memoised (in
  memory, or the spill) so a later round and emission replay it.

#### 2.0.5 Generators: data-driven expanders (BG3a, D1698)

A **generator** is an expander whose answer is data, pulled: the embedder
registers it against a tag (`Config.generator` in Go, Rust, Java and C#, BG3a;
`nome_config_generator` in C and C++, the JavaScript SDK's `config.generator`
over iterators and async iterators, Dart's `NomeConfig.generators`, the pod's
`generator-*` messages and the CLI's `--generator TAG=SOURCE`, BG3b, D1706),
and when the element is expanded
its open function is called with the element's context (§2.0.2) and answers a
**frame** and a **row source**:

    open(ctx)   -> { head, tail, state } and rows      | error
    rows.next(want) -> a chunk of rows | end           | error
    rows.close()    -> ()                              | error   (always called)

* **What it means.** The element's answer is the shadow root
  `head + chunk_0 + chunk_1 + ... + tail`, and `state` its recorded state;
  the light children are not replaced. A generator is therefore exactly the
  same document with the rows written as a declarative shadow root, and its PDF
  is that document's byte for byte (`bb limits`, every host). Rows go into the
  shadow root ONLY: outer selectors do not see them and the generator ships its
  own sheet in `head` (or the host's `::part()` hooks), which is what lets a
  single-use render lay a host out a window at a time (§2.0.4) without the outer
  cascade ever holding its rows. A chunk is one or more COMPLETE rows -- markup
  balanced at the insertion point the head leaves (inside a `<tbody>`, a run of
  `<tr>`s) -- so a window can start at a chunk boundary.
* **Pull, with a hint.** `want` is the rows nome would like next: about one and
  a half pages (`gr-want`, kin's `nome.bulkgen`: the rows a page measured, times
  1.5, rounded up; 32 a page before one is measured, so 48 today). It is a hint,
  not a contract: a chunk may hold fewer or more rows, and an empty chunk is a
  chunk. `end` (Go `ok == false`, Rust `None`, Java and C# `null`) says the rows
  have ended.
* **When the rows are read (D1818).** Explicit expansion and inspection
  consume the complete answer in order. An owned render on the four native
  engines can instead leave an empty framed shadow at expansion and ask for
  chunks as it projects each window. The current class is a single
  host in a named-page flow with one layout, a rectangular
  table (automatic, or `table-layout: fixed` with a length or percentage
  width), repeated one-row header and footer, text cells, and
  no cross-window layout feedback. The source and frame screen, grid
  check and projection checks in `nome.pull` and `nome.projloop` can
  reject a candidate. A rejected trial returns to ordinary expansion.
* **Replay and lifetime.** The default registration memoises chunks in
  memory for the render, including retries for resources. A `replayable`
  source must give the same frame and ordered row content on each open,
  including when the hint changes. The engine may close a trial early.
  The window path measures all rows once into a column summary (§2.0.4),
  counts pages on a second open and emits on a third. It retains no
  previous chunk list. All three passes use the same snapshot. Each
  pass charges its frame and chunks cumulatively, including empty chunks.
  On the native path an eligible one-shot source opens just once. Its
  measurement pass records the class and text fields and their boundaries
  (`pl-values`). Count and write reconstruct only the current window.
  A late decline reconstitutes the prefix for the ordinary memo and
  finishes draining the same cursor.
* **Known column widths (BG3b 4a, D1832).** There is no measure pass,
  and the source is opened twice, when the first window shows that no body
  row can move a column (`pl-prepare`, cell 20 of the `nome.pull` state).
  This holds for a fixed table with a definite width, whose columns read
  the column elements and the repeated header row (CSS 2.2 17.5.2.1).
  It also holds for an automatic table whose every column has a length
  `width` on a header or footer cell (`pl-declared`), when folding the
  window's body rows leaves the header and footer rows' column summary
  unchanged. The summary is a maximum and an or, so it is then the whole
  table's. Body cell widths are allowed in both cases. The first window
  becomes the count pass's first window, and the count pass is the first
  read. A one-shot source records its fields there (`pl-replays`).
  Declared widths are checked again in every window. A row that outgrows
  its column declines in the count pass, before any byte. A fixed table
  with an automatic width still declines (`pl-table-shape`). Spans still
  decline. An automatic table without declared widths is measured as
  before.
* **A source that changes on replay (D1827, D1839).** A `replayable`
  source must answer identical rows on every open. `nome.pull` folds every
  pass's row bytes into a digest and length (`pl-chunk`); at the end of
  the stream `pl-end` compares the count and write passes with the
  measure pass (with known widths, the write pass with the count
  pass). A difference is an error, never remedied (owner, B38): in any
  pass, on every host and for `Render` and `RenderTo` alike, the render
  stops with `generator-failed`, cause `generator content changed on
  replay` (`gr-changed`), at the chunk of the pass that showed it, and
  writes nothing further. `Render` answers no file; `RenderTo`'s writer
  holds nothing when the count pass showed it, and otherwise at most a
  prefix of one file, never a spliced one. A layout decline (the window
  grammar, `pl-table-shape`, `pl-cell-constraints`, `pl-layout-feedback`,
  `pl-no-progress`, spans) is not a change: while no window of the
  write pass has been committed (`pl-written`) it returns to ordinary
  expansion as above, and once a write window has gone to an embedder's
  writer (`RenderTo`/`render_to`, the C `nome_render_to`) it is the same
  `generator-failed`, since a fallback would put a second file after
  that prefix. A render to bytes, the CLI's part file
  (`try_render_windows`) and the JS and pod clients hold the file until
  the end, so a late layout decline falls back there. A client step
  answers −4 for a change: the pod's `generator-window-feed` is then
  refused with the sentence, and the Wasm module's `nome_window_failed`
  gives the JS SDK the sentence to throw, without trapping.
* **Client steps.** The JS SDK drives a replayable iterator between steps.
  A pod client with a stable snapshot can call `generator-window-open`
  with engine, document, pending element, medium, source, head, tail and
  state. A positive return is the next hint. Send a chunk or nil at EOF
  via `generator-window-feed` with engine and document. Close and reopen
  at zero. At −2 close and read the PDF as hex with
  `generator-window-take` on the document. At −1 close and use standard
  expansion from the start. A feed that ends a pass whose rows changed
  is refused with `generator-failed` (above); close the source and stop.
  Each source is the client's to close even after an error. The Wasm host can also suspend for deferred resources
  and retry the step without consuming more input.
* **Close always runs.** `close` is called exactly once for every row source
  `open` answered: after the end, after an error from `next`, after a refusal
  (a limit breach) and after a failure elsewhere in the expansion. A source
  whose `open` failed has nothing to close. Provider acquisitions made through
  the context are released as every expander's are (§2.0.2).
* **Errors are values.** An error from `open`, `next` or `close` stops the
  render with the refused diagnostic `generator-failed`, worded by kin
  (`gr-failed`): `generator-failed: the generator for <x-ledger> failed at
  chunk 3: CAUSE` (or `failed opening`, `failed closing`), the chunk being the
  index, from 0, of the one asked for; the embedder's error is kept as the
  failure's cause (Go `errors.Unwrap`/`errors.Is`, Rust `Error::source`, Java
  `getCause`, C# `InnerException`). A `close` error while another failure is in
  flight is dropped; that failure is the render's. No SDK panics or throws
  anything but its error type at its caller.
* **Limits.** Every byte of a frame and of every chunk counts against
  `generated-bytes` (kind 15, default 1 GiB, configurable like every limit,
  §5.5), summed over the document's generators as each arrives; every chunk is
  one unit of ST5's `work` gas, a document taking at most `work` x (4,096 + the
  KiB its generators answered) chunks, so a source that answers empty chunks
  forever is refused after 32,769 pulls at the default. Both are charged per
  document as the markup reaches it, a replayed chunk as a pulled one, so the
  same document is refused alike memoised or replayable. Live nodes still count
  against `nodes`, and the element against `expansions`.
* **A generator is an expander** to everything else: it is in the registry
  comment with its token (§2.0.1), a later registration of its tag replaces it,
  `ctx.expand` forces it, and the lazy-eligibility rule (§2.0.4) treats its host
  as any expanded host.
* **Hosts that own the loop (BG3b).** Where the embedder steps expansion
  (§2.0.3: the pod, the WebAssembly module), the embedder's row source is
  drained by the embedder and handed over a chunk at a time: the host takes
  the frame (`generator-open`, `nome_gen_open`) and each chunk
  (`generator-chunk`, `nome_gen_chunk`), charging each by the rules above and
  answering the next `want`, then applies `head + chunks + tail`
  (`generator-apply`, `nome_gen_apply`); a source's failure is named by the
  host in kin's words (`generator-failed`, `nome_gen_failed`), the place being
  the chunk index or `opening`/`closing`. Closing the source on every path is
  the embedder's (the JavaScript SDK does it); the rows still live in the
  host, not twice. A C callback cannot raise, so the C API answers status
  codes, a callback's words given with `nome_gen_fail` (§2.0.2's
  `nome_ctx_fail` in `open`). The CLI's generators read a file, standard input
  or a program's standard output (argv, no shell) as CSV, JSON lines or an
  Arrow IPC stream; a program's non-zero exit is the source's failure, its
  stderr's tail the cause.

#### 2.0.1 Two annotations, both comments

Expansion records what it did **in the document**, so that expanded HTML is a
self-describing artefact rather than one that only means something to the
engine that produced it. Two facts have to survive, and they are different in
kind:

| Fact | Scope | Annotation | Answers |
| --- | --- | --- | --- |
| which tag names are defined | document | `<!--nome:registry …-->` | `:defined` |
| this element has been expanded | element | `<!--nome:expanded-->` | idempotence |

Conflating them is a real hole rather than a tidiness question: a tag name can
be registered while a particular instance was never expanded, so a document
annotated only with the registry can be expanded twice, and an expander that is
not itself idempotent then produces different output on the second pass.

**Comments, not elements or attributes, for one reason: metadata describing a
document must not be able to change it.** A `<meta>` is an element — matchable
(`meta[name^="nome"]`), styleable, and counted by `:nth-child()` within
`<head>`. A `nome-expanded` attribute is matchable too, and leaks a hook into
author CSS. A comment is inert to the selector engine by construction: it is
not an element, not slottable, produces no box, and is explicitly ignored by
`:empty`. The cost is a scan of the comment stream, done once.

`nome:`-prefixed comments are **reserved**. nome does not defend against a
document that forges one — the worst a forged `nome:expanded` achieves is to
suppress expansion of its own element, and there is no script and so no
privilege to escalate (§4).

##### The registry comment

    <!--nome:registry x-card@v3 x-tabs x-icon@2024-11-->

Emitted as the first node of the document, before `<html>`. **Defined means: a
known HTML, SVG or MathML element, or a tag name this list holds.** Absence is
therefore meaningful — a dash-containing tag that is not listed is *undefined*,
and `x-card:not(:defined) { visibility: hidden }` matches it, which is the
whole point of that idiom.

The list is document-global because the fact is: in a browser `:defined` reads
the window's registry, not anything about an element. On reading, the list is
**unioned with whatever the reading engine has registered**, so a second pass
carrying new expanders can still expand what the first could not. Two registry
comments in one document is an error naming both, rather than a silent
first-wins.

**`@token` is the optional version token from registration**, and it is what
makes a stale expansion detectable. nome cannot compute it: an expander is a
function it holds, and may be a closure, a service, or an external
pre-processor that ran before nome was involved at all. So the embedder
supplies it, opaquely, and nome only ever compares it for equality — it is
never parsed, ordered or interpreted. `x-tabs` above was registered without
one.

It sits here rather than on each element because one expander expands every
instance of its tag in a pass, so the token is uniform per tag; repeating it
per element would be bulk with no extra information, and a document may hold
thousands of custom elements.

**The staleness rule is one sentence: the token recorded must equal the token
registered, or the element is re-expanded — and *no token* is itself a token
value.** So adding a token to an expander that previously had none correctly
invalidates earlier expansions, and there is no third state to reason about.
Where nothing is registered for a tag there is nothing to compare against, so
the element is skipped and the document is trusted; that is the one case where
a stale expansion can survive, and it is the case where nome has no way to
refresh it anyway.

##### The expansion comment

    <x-card title="Hi">
      <!--nome:expanded {"figure":3}-->
      <template shadowrootmode="open">…</template>
      <p>body</p>
    </x-card>

The first child of the host element, carrying the **recorded state** from
§2.0.2 when the expander answered one. That is what makes contextual expansion
survive serialization: a document read back has the same answers to
`ctx.state(node)` as it did when it was written, without re-running a single
expander.

The state is opaque text and nome escapes rather than interprets it. An HTML
comment may not contain `--`, so: the payload is written **verbatim when it
legally can be**, and otherwise **base64**-encoded behind a `b64:` marker. The
choice is forced by the payload, never free, so two runs agree — readable in the
common case, correct in all of them.

**The standard alphabet, not base64url**, and the reason is the hazard being
escaped. base64url spends `-` and `_` to buy back `+` and `/`, because a URL
and a filename are what it is made safe for; what this has to be safe in is a
comment, where `+` and `/` are unremarkable and `-` is the whole problem. A
base64url payload can contain `--`, so the escape could produce exactly the
sequence it exists to avoid. The standard alphabet has no `-` in it, so a run
of it can never contain `--`, never begin `->` and never end `-` — met by
construction rather than by checking.

**What forces the encoding is the full list**, because a rule with a gap in it
is a rule two runs can disagree about: the payload contains `--`, or it ends
with `-`, or it begins with `>` or `->`, or **it begins with `b64:`** — that
last one because a payload that says `b64:` verbatim would be decoded by a
reader, and a round trip that changes the payload is not one.

A **version token** in the registry comment is escaped by the same rule and one
addition: it may not contain ASCII whitespace either, because it sits in a
space-separated list. That is a fact about the container and not a second rule
about payloads. **An element bearing it is never expanded
again**, and that is the whole of the idempotence rule — shadow-root presence
has nothing to do with it, which is what lets an expander decline (§2.0) and
what keeps the annotation honest when one declines.

So the three cases are decided by the annotation alone:

* **annotated, and the registry token matches** — skip. Already done,
  whatever it did.
* **annotated, and the registry token differs** — stale. Re-expand, replacing
  what is there.
* **not annotated, expander registered** — run it. Its answer *replaces* any
  shadow root already present, because the expander is the authority on what
  this element's shadow should be. An author-supplied declarative shadow root
  here is either pre-rendered output from an earlier run, which a deterministic
  expander reproduces exactly, or a root for an element nothing has registered,
  which the next case leaves alone.
* **not annotated, nothing registered** — untouched. An author's declarative
  shadow root survives, and the element is undefined.

That last point is worth stating plainly: **a declarative shadow root does not
define an element.** It is structure, not registration, and a browser agrees.

##### Expansion output must be parsed with declarative shadow roots allowed

"Allow declarative shadow roots" is a flag on a *parse*, not a property of the
markup: a document parse has it set and `innerHTML` does not, which is why
`innerHTML` leaves a `<template shadowrootmode>` as a template with its content
in `.content` while the same markup in a document attaches a shadow root.
`setHTMLUnsafe` is the DOM's opt-in.

An expander answers HTML that is then parsed as a **fragment**, so nome must
opt in on its behalf — otherwise every shadow root an expander writes would
come back as an inert `<template>`, and §1's promise that Shadow DOM is the
real thing here would be false for the one path that produces it. The host API
therefore parses expansion output with the flag set, and says so where an
embedder can see it.

The registration API therefore takes the token alongside the expander:

    config.expander("x-card", expander)          ; no token, never stale
    config.expander("x-card", expander, "v3")    ; token, staleness detected

### 2.1 Stage 1 — Document

Input: expanded HTML, plus stylesheets. Output: a `Document`.

**Input formats: the built DOM is the input (D1467).** What stage 0 and
stage 1 consume is a *built DOM*: `nome.dom`'s arenas, made through
`nome.dombuild` and each host's `TreeBuilder` (element and attribute names
with namespace URIs, text, comments, processing instructions, a doctype)
plus one bit: the document is an XML document or an HTML document. A front
end -- a *compiler* -- turns bytes into that tree: the WHATWG HTML parser
below is one, `Expand(source)` is it composed with `ExpandTree` (byte for
byte what it always was), and a parser an embedder brings builds the same
tree through the same calls. The XML bit changes exactly what the specs
say it does: selectors-4 6.1's case folding of type selectors and attribute
names applies only to HTML elements in an HTML document, and an XML document
is never in quirks mode (a built HTML document is not either; quirks mode is
the HTML parser's decision). In either, `xml:lang` takes precedence over
`lang` (HTML 3.2.6.2). A built tree's `<template>` children become its inert
contents, adjacent text is one node, and the `nodes` and `tree-depth` limits
(§5.5) bind it as they bind a parsed one. Declarative shadow roots stay an
HTML-parser feature, and expanders answer HTML fragments whatever the
document's kind. See [Bring your own parser](docs/guide/dom-input.md).

**The XHTML compiler (D1468), optional at build time.** `xr-document` reads
XML 1.0 + Namespaces into the built DOM as an XML document: UTF-8 or
BOM-marked UTF-16, the declaration checked, namespaces bound as XML binds
them, comments and processing instructions kept, CDATA as text. It is the
reader D1148 wrote for SVG images, in a document mode; an SVG image is read
exactly as before. The first well-formedness or namespace error is fatal (XML
1.0 2.8) and is reported with its line and column; nothing is recovered and
nothing falls back to the HTML parser. As untrusted input: no DTD is loaded
and no external entity is fetched (one is refused); entity replacement is
bounded by the `entities` limit (§5.5; 1,048,576 code points read per
document by default, D1478), 16 levels and 256 declarations, so a
billion-laughs document is a named breach; the `nodes` and `tree-depth`
limits bind it too. Its error is worded once, by kin (`xr-error-text`): every
host reports `nome: tree: not well-formed XML at line L, column C: REASON`. Each host can leave it out
(Go tag `nome_noxhtml`, Cargo feature `noxhtml` for the crate, CLI, C library
and Wasm module, Maven profile `noxhtml`, `NOME_NOXHTML` for C#); then
`CompilerFor("application/xhtml+xml")` answers nothing. The CLI reads
`.xhtml`/`.xht` (or `--input-format xhtml`) through it.

* **HTML parsing** to the WHATWG specification, tree construction and error
  recovery included. Real documents are not well-formed, and the recovery rules
  *are* the compatibility story — an engine that only parses valid HTML is an
  engine that fails on the corpus.
* **CSS parsing** to Syntax Level 3: tokenizer, at-rules, selectors, declaration
  blocks, and a value parser per property grammar.
* **Selectors** to Selectors Level 4 (`kin/selectors.kin`), compiled to a flat
  program and matched right to left. `:has()` takes a `<relative-selector-list>`
  with the child, next-sibling, subsequent-sibling and descendant combinators
  (D1922); it may not hold another `:has()` or a pseudo-element, at any depth,
  and is not forgiving. `:is()` and `:where()` take a forgiving list (§16.1,
  D1923): a member that fails is dropped with no specificity, and an empty list
  matches nothing; `:not()` forgives nothing and refuses a pseudo-element, and
  `@supports selector()` parses with nothing forgiven. `:nth-child()` and
  `:nth-last-child()` take `An+B of S` (§13.3.1, D1929): only the siblings that
  match S, an unforgiving list with no pseudo-element, are counted, and the
  pseudo-class is one class plus its most specific member. Not supported,
  and so refused rather than half-read: the column combinator `||`. The pseudo-classes about interaction or navigation
  (`:hover`, `:visited`, `:target`, …) parse and are never true in print.
* **The DOM is immutable and arena-allocated.** Nodes are indices into typed
  arenas, not pointers. This is what lets four languages hold the same shape
  without four memory models arguing, and it makes a `Document` trivially
  serializable.
* **Cascade**: all six steps of CSS Cascading 5 §6.1 — origin and importance,
  encapsulation context, element-attached styles (the `style` attribute),
  cascade layers, specificity, and order of appearance — plus
  `@media` / `@supports` / `@container` evaluation, custom properties and
  substitution, inheritance, and computed-value resolution.

  **`@container` is evaluated per element, against the last layout (D1323).**
  A rule under one is marked deferred (`nome.conds`, mark 2) and asked, for
  each element its selector matched, about that element's nearest ancestor
  query container -- `container-type: inline-size | size`, and a
  `container-name` listing the query's name if it gives one -- whose content
  box (`nome.cq`'s table, the container's first fragment) the condition's
  `width`, `height`, `aspect-ratio` and `orientation` are tested against
  (css-conditional-5 9). The first cascade has no containers, so every
  container query is false there; the hosts then measure the projection's
  containers and, while that table moves, cascade and project again, at most
  `cq-rounds` (four) more times -- a loop one level out from §2.2.1's, held by
  the host for §2.2.1's reason. Inline-size containment (css-contain-3 3.2)
  sizes a container's inline axis as if it were empty (`nome.intrinsic`), which
  is what keeps a query from moving the width it read; B24 (D1394) adds
  block-size containment for a `size` container, the `inline-size` and
  `block-size` features and the `cq*` units (§12.1).

  **A `style()` query reads the last cascade (B24, D1400).** A style feature
  (css-conditional-5 9.3) asks a property's computed value on the query
  container: for a condition of style features alone that is the element's
  parent -- every element is a style container -- or, with a name, the nearest
  ancestor whose `container-name` lists it; a condition that also holds a size
  feature asks the nearest size container (9.2's "valid query container for
  all the features"). Matching runs before the cascade's winners exist, so,
  as a size query reads the last layout, a style query reads the last
  cascade's values (`nome.cqstyle`, a section of `nome.cq`'s table), and the
  hosts cascade again while those move, at most `cq-rounds` more times. `name:
  value` holds when the computed value, as text with white space runs made
  one space and trimmed (a standard property's ASCII-folded), is the query's
  value so normalised; a lone `name` holds when the value is not the
  property's initial one (unregistered custom: set at all). Standard
  properties are queried too (Chrome ships custom properties only), but their
  values are compared as computed TEXT, not as computed values -- `width:
  1em` is not `16px` here -- and a query value holding `var()` is unknown.
  `and`, `or`, `not` and `<general-enclosed>` follow 9.1's three values.
  **`scroll-state()` never holds**: a printed page has no scroll state, so a
  condition holding a `scroll-state()` query is false whatever surrounds it,
  `not` included.

  Transitions and animations are origins in §6.1 and nome has neither, because
  §4 has no script. They are **absent rather than unimplemented**: there is no
  code path that could produce such a declaration.
* **A user-agent stylesheet, supplied by default.** HTML's rendering section,
  at the user-agent origin, carried by the default config — because
  `display`'s initial value is `inline`, so a document cascaded without one
  has no blocks in it: `<head>` renders and `<li>` is not a list item. An
  embedder replacing it builds a config without it; an embedder adding to it
  supplies a sheet at the same origin, which follows and so wins the ties.

  It includes the one default HTML's rendering section states in prose
  rather than CSS (D1464): the body element's **8px margin** (15.3.2,
  "a default value of 8px is expected to be used"), written as `body {
  margin: 8px }` right after 15.3.2's `html, body { display: block }`, as
  every browser writes it. So an unstyled document is inset 8px inside the
  page area, exactly as it prints from a browser; `@page` margins are
  separate and unchanged, and an author's `body { margin: 0 }` (or `*`)
  removes it. Margin collapsing is CSS 2.1's in every mode: the body's
  block-start margin collapses with its first child's (an `h1`'s 0.67em
  wins over 8px), never with the root's, and nome has no quirks-mode
  margin rule. The table's attributes are presentational hints: the
  first of `marginheight`, `topmargin` that exists sets `margin-top` and
  `margin-bottom`, the first of `marginwidth`, `leftmargin` sets
  `margin-left` and `margin-right`, each a non-negative integer in pixels;
  a value that does not parse leaves 8px (the next attribute is not
  tried), and the container frame's attributes never apply because nome
  has no frames.

  It gets **no privilege beyond its origin**. It is parsed by the same parser
  as an author's sheet, so a selector nome cannot compile invalidates its rule
  exactly as it would anywhere, and the count of rules that happens to is
  published rather than assumed.

  **Static print controls (D1187).** Kin projects input values (text, number,
  email and date), single-select selected option labels, and button values into
  the ordinary native text pipeline. Textarea uses its initial child text;
  labels remain document text. Boolean `checked`/`selected` attributes determine
  the initial printed state. Number/email sanitization and Gregorian dates are
  deterministic; date display uses the fixed en-US print order. The UA
  supplement supplies bordered boxes, padding, minimum line sizes and
  disabled/readonly styles; author rules retain normal cascade precedence.
  An empty text `input` (text and the types read as text, number, email,
  password) or `textarea` with a non-empty `placeholder` prints that text,
  line breaks stripped (HTML 4.10.5.1.18, 4.10.11), in a `::placeholder` box
  (css-pseudo-4 4.3; D1452) that takes the control's place as its content
  and is styled by `::placeholder` rules -- the supplement's is Chrome's
  `color: #757575`. A drop-down `select` has Chrome's computed padding, 0,
  inside the widget's own 4px value inset (D1452) and 12px arrow room at its
  end, where the arrow is drawn; an author's padding adds to them, and
  `appearance: none` drops both, as Chrome's does (D1457; it was 18px of end
  padding, kept with `appearance: none`).
  Checkboxes, radio marks, select arrows and basic progress/meter fractions are
  native paths. Progress/meter fallback text is suppressed. Ordinary horizontal
  fieldsets place their first rendered legend across the block-start border,
  preserving the backdrop through the caption gap. Hosts perform no widget
  decisions. These are static page appearances, with no widget annotations or
  AcroForm dictionary. Fillable PDF forms remain parked.

  Tagged controls use `Form` structure elements and ISO 32000-1 Table 348
  `PrintField` attributes (`tv`, `cb`, `rb`, `pb`, `checked`, `Desc`). HTML
  labels supply descriptions when no authored alternative exists. Decorative controls explicitly marked `aria-hidden`/presentation paint as artifacts.
  This follows the PDF Association guidance for non-interactive forms; it
  does not change the existing limits on conformance certification.

  The section's conditional and scoped sheets are **not** supplied: the
  quirks-mode rules, the presentational hints, the ISO-8859-8 rules and the
  user-agent shadow trees each need a thing nome does not have, and each is
  named in the roadmap with which thing. (The presentational hints have since
  been supplied as an author-origin `:where()` sheet; HTML 15.3.8's PROSE
  `align` hints on table groups, rows and cells are transcribed beside the
  extracted ones, D1250; a table's `cellspacing` is mapped to
  `border-spacing` in the per-document attribute sheet, HTML 15.3.10,
  D1273, and its `cellpadding` to the padding of its own rows' `td` and `th`
  there, D1282.)

A `Document` holds computed values. It does *not* know the page size, because
it does not yet know the medium.

**And it carries its resources, resolved.** A `Document` is the DOM, the
stylesheets, the computed values **and a resource table** — and the table holds
**parsed objects, not blobs**, keyed by resolved URL:

    url → Font    a PARSED face: tables, cmap, metrics, shaping data
        | Image   intrinsic size, resolution, colour model, encoded bytes
        | Blob    anything else, bytes and content type

Bytes alone would be a false economy. Parsing a font — `sfnt` tables, `cmap`,
`GSUB`/`GPOS` — is among the more expensive things nome does, and projecting one
`Document` onto two media, or re-emitting after a change of medium, would redo
all of it. The table exists so that work happens **once per document, not once
per projection**.

This is what §2.0.3's resolve phase produces, and it is why stages 2 and 3 can be
synchronous. It is not a cache sitting beside the document — it is **part of the
value**, because a `Document` with fetching or parsing still to do would drag
asynchrony into layout, which is the one thing the staging exists to prevent.

##### What survives serialization, and what is re-derived

A resolved object is not uniformly portable, and the line is the one §5 already
draws:

* **`Font` is portable.** Font parsing is ported into kin (§5.1), so a parsed
  face is an ordinary immutable data structure in the arena. It serializes with
  the document and is read back without touching `FontSource` — which is what
  makes a serialized `Document` render identically on a machine that does not
  have the font installed.
* **Native image handles do not travel.** What serializes is the **encoded
  bytes and intrinsic metadata**; hosts rebuild their storage and attachments
  from those bytes. The implemented pixel decoders are kin's (§2.3, §5.1),
  and their scratch pixel/palette arenas are re-derived when needed. JPEG
  pass-through needs no pixel surface, and neither does packaged JPEG 2000,
  which passes through whole as `JPXDecode` (§2.3, B6).

The rule generalises and is worth stating once: **what kin owns travels with the
document; what a host port owns is re-derived from what does.** Any resolved
object has to say which of its parts is which.

Because these objects are immutable, an engine may back the table with a
content-addressed cache so that two `Document`s referencing the same font share
one parsed face. That is an implementation freedom rather than a requirement,
and immutability is what makes it safe.

Three things follow, and the third pays for it:

* **A `Document` is self-contained and offline.** `project(doc, medium)` opens
  nothing, reads nothing, and can fail for no I/O reason. The property a
  single-file web archive has, for the same reason.
* **Serializing a `Document` means serializing parsed resources**, not just
  markup. Stage 0's artefact is ordinary HTML text (§2.0); stage 1's is a bundle
  carrying parsed faces and encoded images. Different kinds of thing, so
  different formats.
* **The cross-target identity gate gets much cleaner** (§9.1). Ship one
  serialized `Document` to all four targets and compare the IR and the PDF. No
  four resolvers have to agree, no filesystem or network takes part, and a
  difference can only be a difference in nome.

##### The font set closure

Fonts are where this nearly fails, and it is worth naming because a naive design
finds out halfway through layout. Font **fallback** happens during itemization,
in stage 2, when a character turns out not to be covered by any face its
`font-family` list selected — which looks exactly like a font lookup in the
middle of synchronous layout.

It is not, because the input is finite and already known. After cascade, every
character in the document and the computed `font-family` list applying to it are
both determined. So the resolve phase computes the **closure**: every face any
character in this document could need, fallback included, resolved up front and
parked in the resource table.

The closure is computed at the face table's granularity, not the fetch's
(D1286): every face keeps its place in the table, but a bundled face no used
`font-family` list reaches is left *pending*, with no bytes. Layout that would
need one -- a fallback for an uncovered character -- says so; the host fills the
pending faces and runs the stage again from its start, so no answer ever depends
on whether a face was fetched early or late, and layout itself never waits.

**And a face may be DERIVED** (D1299). A variable face drawn at an instance
(css-fonts-4 7.2: `font-weight`, `font-stretch`, `font-style`,
`font-optical-sizing` and `font-variation-settings` mapped to `fvar` axes within
the `@font-face` ranges) and a synthetic bold or oblique (`font-synthesis`) are
faces of their own, appended after the document's: before a face-reading
stage the host asks kin which the text needs (`tf-derive-plan`, the text pass's
own choices), kin writes each one's program prefix (`vi-derive`: the tables the
instance changes and a private key table) and the host appends the base's
bytes. Text reaches a derived face through its base and key; the subsetter
moves the outlines of the glyphs it keeps (`vi-glyph-encode`). Derived faces
are not bundled and do not count as `@font-face` rules. A character no face
draws is reported by the projection (`pj-info-missing`, `MissingGlyphs` and
`MissingGlyphText` in every binding) and drawn as a visible `.notdef`.

**A face has two origins, and both are in the closure.**

* **`@font-face src: url(…)` resolves through `Resource`** (§5.3), like every
  other URL in the document — which means a webfont may use **any registered
  scheme**. `src: url(org://fonts/acme-sans.woff2)` works because fonts are not a
  special case in resolution; they go through the same registry as images and
  stylesheets. `data:` URLs, which is how fonts are most often embedded, work for
  the same reason.
* **Bundled families resolve deterministically (D1195).** The default
  `font-sources: bundled` uses an ordinary UA-origin `@font-face` sheet in kin
  with exact `nome-font:` identities. Native hosts serve embedded, unmodified
  bytes; wasm resolves them lazily from the separate `@3sln/nome-fonts` layout.
  `release/fonts.edn` pins upstream versions, commits, SHA-256, length and CRC32;
  the fonts gate checks SHA-256 and admission checks length plus CRC32 in kin.
  Wasm may retain validated pinned assets across documents. A cold raw
  synchronous render refuses `bundled-fonts-require-resolve`; staged clients
  resolve before emitting. External resource supplies remain document-scoped.
* **System `FontSource` is opt-in (D1196).** `bundled+system` and
  `system+bundled` select source priority after authored faces. Hosts enumerate
  platform font directories and supply bounded file `Blob`s; kin reads Unicode
  name records, OS/2 weight/width/style and every TTC member, then uses the
  ordinary `nome.fontmatch`/`nome.textfaces` path. A bounded process index is
  keyed on directory mtimes plus file path/mtime/size facts, including nested
  directories and missing roots. Font programs are read on demand and remain
  document-owned. `local()` matches installed full or PostScript names in source
  order only when system sources are enabled. The default stays `bundled` and
  performs no font-directory I/O. Wasm/browser have no system font source.
  Installed fonts and updates can change metrics and PDF bytes in system modes;
  cross-machine byte determinism requires the same inventory. `NOME_FONT_PATH`
  replaces platform roots with a path-separator-delimited fixture inventory;
  an empty value supplies none. See [font documentation](docs/fonts.md).

Serif maps to Tinos; sans-serif, system-ui, cursive and fantasy to Arimo;
monospace and ui-monospace to Cousine; math to STIX Two Math. Arial/Helvetica,
Times/Times New Roman and Courier/Courier New alias those respective Croscore
families after authored names. Quoted generics remain literal. Author face
indices and family-list priority are retained, and an unused bundled font's
feature table cannot change another paragraph's shaping path. Noto Sans Symbols
2 is the last per-character fallback. See [fonts](docs/fonts.md) for the full
mapping, packaging and licence inventory.

**The default font is `serif` (D1579).** css-fonts-4 5.2: when no family in an
element's list has a face -- no `font-family` at all, an undeclared name -- the
element is drawn in the user agent's default font, matched as if it had
written `serif` (Tinos, or a system serif first under `system+bundled`) at its
own weight, style and stretch, never in the document's first `@font-face`
face. A list with no bare generic in it therefore also requests the `serif`
faces at resolve. Per character (5.3, D1580) a character neither the named
families nor the default font has goes, where a registered script pack is
made for its script, to a declared or system face that has it and then to the
pack (D1360); otherwise to the bundled and system faces (Noto Sans Symbols 2
last), and only then to a face the document declared but the element did not
name, which keeps a declared CJK or Arabic face drawing what no bundled face
has.

A `src` descriptor is a **list with fallbacks**, so the closure walks it in
order, sending each supported `url()` to `Resource` (and, once B2 exists,
each enabled `local()` to `FontSource`), and takes the first that answers with a face it can parse. `format()` and `tech()`
hints prune the list before anything is fetched, which is what stops nome
downloading a font it cannot use.

Webfont containers are unwrapped here too. **WOFF** is zlib-compressed and
**WOFF2** is Brotli-compressed with a reversible transform applied to `glyf` and
`loca`, with an optional `hmtx` transform. Both containers and codecs are
kin's: `nome.inflate`, `nome.brotli`, `nome.woff` and `nome.woff2` (D1161).
WOFF2 collection directories reconstruct TTC; the existing one-face-per-source
font pipeline selects the first member as a standalone sfnt. Selecting other
collection members by URL fragment remains outside this interface.

Stage 2 then resolves fallback by lookup in a set it already holds — already
parsed, because the table holds faces rather than bytes. A face wanted after the
resolve phase means the closure has a gap — a named error, rather than a
synchronous fetch smuggled into layout.

### 2.2 Stage 2 — Projection

The document **projected onto a medium**. The medium carries page geometry,
resolution, colour space and the available font set. The same `Document`
projected onto two media is two `Projection`s, and neither is privileged.

**The medium's page geometry is the DEFAULT, and the document's `@page` rules
are applied over it.** css-page-3 §7.1's `size: auto` is "a size chosen by the
UA", and the UA's choice is the medium's page; a `size` the document declares
replaces it, and the page-context margins place the page area inside it. So a
medium says what a page is when the document does not, and a slide deck's
`@page { size: 1280px 720px }` is a 16:9 page on any medium (D959).

This stage owns:

* **Box tree construction** — outer/inner display, anonymous box generation,
  `display: contents`, run of text into inline boxes.

  **`display: contents` is not optional here, and it is not a minor case.** A
  custom element is a real element with a real box, and the UA default for an
  unknown element is `display: inline` — so a wrapper component, or a control-flow
  component like an `<x-if>` or an `<x-for>`, would otherwise interpose a box
  between a flex or grid container and the items it is meant to lay out, and
  break the layout it was supposed to be invisible to. `display: contents` is
  what makes a component transparent, which is what makes a component *vocabulary*
  (§2.0) usable at all. It is a first-class requirement of this design rather
  than a CSS feature we happen to support. `ALGORITHMS.md` §2.1 has the
  implementation notes. The element is replaced by its contents, its own
  `::before` and `::after` among them (css-display-3 §2.5): they are boxes of
  its parent's run at the start and end of its children, styled and counted
  as the element's (D2017); it has no `::marker`, not being a list item. What
  reads an element's position reads a contents element's from its contents
  (D2018, D2019; outlines and page references below).

  **Paint's tree order is a preorder of the box tree** (CSS 2.1 Appendix E). An
  anonymous block is made after its siblings, so where a child run is not in
  box order (loose words between two blocks, an anonymous flex item) or a flex
  or grid item has an `order`, paint takes every box's place from one preorder
  walk of the child runs (`lo-order-ranks`, D1555, D2019): loose words between
  two blocks are drawn, and read by a text extractor, between them. A
  ToUnicode map lists a face's glyphs in the text pass's first use, which is
  not a reading order.

  **A float inside inline content stays where it is in the box tree** — an
  outer-inline atomic among its paragraph's inline children, its inner display
  `flow-root` — though CSS 2.1 §9.7 blockifies it. That is an implementation
  device and not a claim about its display: it keeps §9.2.1's invariant that a
  block container's in-flow children are all block-level or all inline-level
  (no anonymous block is split around the float), and it puts a placeholder in
  the paragraph's text, which advances nothing and whose position is the
  float's ANCHOR. Layout places the float from that anchor and paints it as the
  block it is (P3.13 inline floats, D983–D985).

  **A flex or grid container's children are its items** (css-flexbox-1 §4,
  css-grid-2 §6, D1224). The box tree blockifies each in-flow child's outer
  display (css-display-3 §2.7) and wraps each contiguous run of child text in
  one anonymous block item; a run that is only white space generates nothing.
  A still-inline `<br>` or `<wbr>` belongs to that run (HTML 15.3.4's
  `display-outside: newline`/`break-opportunity`), not an item of its own
  (D1251).
  So such a container never holds lines of its own.

  **A grid's implicit tracks may come before its explicit grid (D1320,
  css-grid-2 §8.3.1/§8.4)**: placement counts lines from a base
  (`tg-before-base`, a thousand), so a negative line past the explicit start, a
  span back from a line or a named span searching startward is still a line;
  `rd-grid-widths` then moves the grid by how far its items reach and puts that
  many implicit tracks in front, `grid-auto-*` cycled backwards from its last
  track (§7.6), and after the explicit grid cycled forwards. Rows before or
  after it are rows of the row table, flagged implicit (they do not flex).
  **A grid's rows (D1537)** are sized from its laid-out items: an item of span
  one sets its row's base size, then the spanning items by span, shortest
  first, spread what they still need over the rows they span (css-grid-2
  12.5 step 3, 12.5.1) -- first equally to the rows with an intrinsic minimum
  up to their growth limits (a length maximum, or the row's own items; an
  empty row's is unbounded), then equally to those with an intrinsic maximum.
  An item crossing a flexible row gives its flexible rows with an intrinsic
  minimum its minimum contribution by factor (12.5 step 4, against those
  rows' own starts; D1540) -- nothing for an `auto` height without a
  `min-height` (its automatic minimum is 0 there, 6.6); an `auto`-height
  grid's flexible rows are then each their factor's share of the flex
  fraction, the largest of each flexible row's base over its factor and each
  crossing item's `find the size of an fr` (12.7, indefinite free space), so
  `grid-auto-rows: 1fr` makes rows of equal height, and that fraction is
  found again for the grid's `min-height` or `max-height` where it would
  pass them (D1540). A definite height's flexible rows -- implicit ones too
  (D1540) -- take 12.7.1's `find the size of an fr` over every row: a row
  whose base passes its share is inflexible and the share is found again
  without it. A length maximum caps a row, but not below its items' minimum
  contributions (D1540, 12.5 step 2): an item with a definite height counts
  whole, one with a `min-height` that, a `min-content`/`max-content` minimum
  its content; an `auto` item's automatic minimum is clamped to the maximum
  (6.6). A definite height's slack goes to its `auto` rows alone, equally
  (12.8; D1540). Under a definite height (D1846) a row whose minimum is
  `auto` and whose maximum is `auto`, `max-content` or flexible takes as base
  its items' minimum contributions -- an authored `min-height`, `0` too, makes
  an `auto`-height item's that outer size, else its content -- and as growth
  limit their outer sizes, and 12.6 shares the room the height leaves equally
  among the non-flexible such rows up to their limits before the flexible rows
  and the stretch take the rest -- and (D2060) among the rows whose maximum is
  a length, up to that length (12.4: a fixed maximum is the growth limit), so
  a `minmax(10px, 30px)` or `minmax(auto, 30px)` row is 30px and not its
  item's 12px where the height leaves room; without a definite height the
  free space is infinite (12.6: the grid is sized under a max-content
  constraint) and every row is its limit, a length maximum's too -- unless the grid's
  `max-height` is definite and the limits pass it, where 12.6 is redone
  against that maximum (D1857: `redo this step, treating the available grid
  space as equal to the grid container's inner size when it's sized to its
  max-width/height`; Chrome does not redo it).

  **A grid item's percentage block sizes are of its area (D1846, css-grid-2
  11.1)**: where the area is definite before the rows are sized (every row it
  spans a fixed length; or, in a definite-height grid whose rows all have an
  `auto` or flexible maximum and `align-content: normal`/`stretch`, an item
  spanning every row, the height less the gaps) they resolve against it as
  any definite containing block's do. Otherwise they are kept for the area
  (`bm-grid-pct`): cyclic in the rows' sizing (css-sizing-3 5.2.1c: `height`
  `auto`, `min-height` against nought, `max-height` `none`), then resolved
  against the sized area when the item is placed; a `calc()` maximum keeps its
  length (D1856). A table item's own percentage height is of its area too
  (D1856). An item STRETCHED to an area definite before the rows are sized
  (`auto` height, `align-self` `normal`/`stretch`, neither block margin
  `auto`) is of a definite height for its children's percentages: the area
  less its margins and edges, within its `min-height` and `max-height`
  (css-sizing-3 4.2, css-align-3 6.1; D2032). Once the area is sized the item's size is definite (11.1) where
  its percentage height was kept or it is stretched (`bm-grid-waits`), so its
  children's percentage heights are kept (D1457's mechanism), resolved
  against its first fragment after an unpaginated layout
  (`rd-stretch-pcts`), and the rows sized again from the item's FROZEN
  contribution (`bm-grid-frozen`: its content size with those percentages
  `auto`), so they are what they were (D1856). A stretched item's size keeps
  its `min-height` and `max-height` (css-align-3 6.1; D1847).

  **A column subgrid (D1322, §9)** -- `grid-template-columns: subgrid` on a grid
  item that is a grid -- has no tracks of its own: its items are placed in the
  columns it spans and contribute to the parent's column sizing through
  `nome.subgrid`'s translation (its edges and gutter difference a margin on the
  items at them), the subgrid itself contributing nothing; its columns are then
  the parent's sized tracks over its span. Names declared on the subgrid's
  own lines (`subgrid [a] [b]`, §9.1's `<line-name-list>`, B24 D1400) name
  its lines from line 1 for its own items' placement; a `repeat()` of names
  and the parent's names carried into the subgrid (§9.4) are not
  implemented. **A row subgrid (D1407)** -- `grid-template-rows: subgrid` --
  is laid out with its items in its own rows, and then its parent takes each
  of those items as one of its own in the subgrid's row plus the item's (the
  subgrid's block-axis margin, border and padding an extra margin on the
  items at either end) when it sizes its rows, the subgrid contributing
  nothing itself, and moves each item onto the sized rows, aligned and
  stretched in its area there (an item's content does not depend on its
  row's height, so it is not laid out again). Its gaps are the parent's. A
  grid fragmented across pages keeps the subgrid's own placement inside it.

  **`visibility: collapse` on a flex item (css-flexbox-1 4.4, B24 D1394 and
  D1400)** makes it a strut: in a row it has no main size, edges or flex
  factors and its own cross size still holds its line; in a column it has no
  height, block margins or share of the free space and its width still
  counts across. §9.4 step 10's RESTART (D1407): the lines are collected once
  with every collapsed item visible, then again with the struts. In a row
  the strut is laid out at the width the first layout gave it, so its cross
  size is its own there; the other items' cross sizes are the second
  layout's, which differs from the specification only where one of them in
  the strut's first line was taller than it in the first layout and shorter
  in the second. In a wrapping column the strut is as wide as the line it
  was on in the first layout (its widest outer width).

  An anonymous item is
  `flex: 0 1 auto` and resolves `align-self`/`justify-self: auto` against its
  container's `align-items`/`justify-items`. A flexed or stretched item that
  is itself a flex container with an `auto` height is laid out again at its
  final size, which is definite (css-flexbox-1 §9.8, D1255), in a wrapping
  row's page window as in a whole container (D1264). **A stretched item of a
  single-line row with a definite block size is definite too (§9.8 item 1,
  D1414)**: its content box -- the container's inner block size less its
  margins and edges, clamped -- is what its children's percentage heights
  resolve against (the item's own size cell stays `auto`; layout stretches
  it as before). **A stretched item of a row whose block size is `auto`,
  or of a wrapping row, is laid out again at its used size (§9.4 step 11,
  D1457)**: a child's percentage height under it is kept, not spent, when
  percentages resolve, and a bare percentage `min-height` or `max-height`
  (D2046; nought and `none` meanwhile) or a `calc()` one (D2057: what it
  adds stashed meanwhile, `calc(50% + 2px)` is the percentage plus 2px once it
  resolves), a
  `border-box` one's block edges taken off when it resolves; the document is laid out once, unpaginated, and the
  item's first fragment's size (less its edges) is what such children
  resolve against, a percentage of one of them too. The item keeps that
  size (it becomes its `max-height`): the line was sized with the
  percentages `auto`, so what they add overflows the item. A document with
  no such percentage is not laid out the extra time. **An item of a COLUMN
  whose main size is definite is of its flexed height (§9.8: `a flex item's
  post-flexing main size is treated as definite`, D2038)**, the column's
  height a length, a resolved percentage or clamped, or itself such an item
  or kept percentage: its children's percentage heights are kept the same
  way and resolve against its laid-out size, whatever its `height` (an
  orthogonal item excepted), and it keeps that size as its `min-height` and
  `max-height` both, so what they add neither flexes it again nor raises its
  automatic minimum; a column with no definite height leaves them `auto`.
  **A kept percentage under a box that layout sizes from a percentage just
  resolved is resolved after another such layout (D2039)**: a box below one
  resolved in a pass waits for the next, at most four. **A grid that is such
  an item (stretched in a row, flexed in a column) is held at its laid-out
  size (D2052)**: laid out once at its content size and grown, its `auto`
  rows and stretched items stayed at their content, so an item's kept
  percentage child read that; where an item of it has one, the grid takes its
  size as its `min-height` and `max-height` and the item waits for the next
  layout, in which the rows stretch to it (css-grid-2 12.8). **And a grid
  that is a flexed or stretched item with an `auto` height is laid out again
  at its final size (D2056)**, as a flex container is, that size definite as
  its `height` would be (css-flexbox-1 9.8, css-grid-2 11 and 6.6): its
  `auto` rows stretch to it under `align-content: normal`/`stretch` (12.8),
  its `fr` rows share it (12.7), `align-content` aligns the rows in it, and a
  grid or flex item stretched to those rows is laid out again in turn. Only
  where its final size differs from its content size, and not on a flex
  row's line split across pages (laid out there at its content size) nor
  where the grid itself breaks or continues across pages; not a row subgrid,
  whose rows are its parent's. **A `display: table`
  item is stretched (D1627, css-flexbox-1 4):** its wrapper is the item and
  takes the table's `align-self` and, in a flex container, its `flex-grow`,
  `flex-shrink` and `flex-basis` (D1838: `the flex longhands apply to the
  table box`; the anonymous wrapper's initial `flex: 0 1 auto` left a
  `flex: 1` table at its rows' height); where a wrapper of an `auto`-height table
  is a flex or grid item, the document is laid out once, unpaginated, and a
  wrapper fragment taller than its captions and table gives the table that
  much more `height` (clamped by its `max-height`), which its rows share
  (CSS 2.1 17.5.3). An item inside an atomic inline (an `inline-flex` or
  `inline-grid` container's) is reached by laying out its nearest atomic
  inline ancestor on its own (D1631). Across the INLINE axis (D1631,
  `tl-stretch-want`): a wrapper stretched in a column flex container (not a
  wrapping one) or a grid area (`justify-self` `normal`/`stretch`), with no
  `auto` inline margin, gives its table its width as a specified one (CSS
  2.1 17.5.2: still at least the columns' minimum), no wider than the
  table's `max-width`; a wrapper in a ROW flex container (D1845), with no
  `auto` inline margin, gives its table its flexed main size the same way,
  over any `width` of the table's own (D1852). There the wrapper is flexed
  as its table box (css-flexbox-1 4, `tl-flex-item`): the table's `width`
  is its base where `flex-basis` is `auto`, its `min-width` and
  `max-width` its clamps (border boxes; the wrapper has no edges), and its
  automatic minimum (4.5) the table's min-content width -- its columns'
  minima, its cells' content and `min-width` (D1931: a cell's `width` no
  longer raises its column's, css-tables-3 3.8.2) -- capped by that `width`, not the wrapper's contribution (the `width`
  itself). A table's `width` follows `box-sizing` (D1861): under
  `content-box`, a `display: table` box's initial value, it is the table
  grid box's content width, its border and padding added
  (`tg-one`, separated borders only; HTML's UA sheet makes a `<table>`
  element `border-box`). A content-box table item's shrink is still scaled
  by its border box, not its inner base (css-flexbox-1 9.7; Chrome scales by
  the inner base, tedge in data/d1860). A cell is narrowed below its `width` there as local
  headless Chrome does (D1931; D1852 kept CSS 2.1's minimum, a recorded difference until then). An ATOMIC INLINE child
  (an inline-block, an inline flex or grid container) is such a child too
  (D1584): a size the text pass wrote for a box holding lines is its
  content's, not a definite one, so a percentage under it stays kept; once
  the stretch resolves an atomic inline's height, its lines are measured
  again at that height. A percentage height skips an ANONYMOUS BLOCK box
  (CSS 2.1 §9.2.1.1, D1588): one around a run of inlines after a block
  sibling hands its children the containing block it was given, so an
  inline-block's `height: 50%` there is of the closest element's height (it
  was the anonymous block's `auto`, and an empty one was not drawn). **In a wrapping column only an item whose width is
  `auto` is widened to its line (§9.4 step 11, D1414)**: one with a definite
  or percentage width keeps it (the line's start, `stretch` acting as
  `flex-start`). **A wrapping column's lines take `align-content` (§9.4 step
  15, §9.6 step 4, D1449)**: its content box's width is definite, so
  `stretch` -- and `normal`, which is `stretch` in a flex container -- widens
  every line by an equal share of what the lines and gaps leave (the
  remainder to the first lines, as a row's), its stretched items with it, and
  the other values move the lines as they move a row's. A column split into
  stacks of lines across pages (css-flexbox-1 §10's "may", D1349: its lines
  are collected against the room each page leaves) aligns each fragment's
  own stack the same way: only the lines that fragment keeps share its
  content box's width (§10.1: each fragment is finished from Main-Axis
  Alignment, D1844). Lines are not collected against the column's whole
  height as an unfragmented column's would be (Chrome's behaviour; owner,
  2026-12-23: keep per-page collection, items stay whole). **A
  `wrap-reverse` container mirrors its lines across its content box
  (§5.2's swapped cross-start and cross-end, D1452)**: a row's from its
  foot, a wrapping column's from its inline end (each fragment of a split
  one within its own box), each item's MARGIN box mirrored, so an item sits
  at its line's new cross-start by its own margin on that side. **A grid item's `auto` margins (css-grid-2 §11.2, D1414)**
  take its area's room before `justify-self`/`align-self` do, in both axes:
  an item with one is not stretched (its `auto` width is fit-content), two
  centre it, one alone pushes it from that side, and where the area is too
  small they are nought.
* **The viewport is the first page's page area, and the three viewport-unit
  families are one.** `vw` and friends resolve against the page area of the
  first page of the projection (css-values-4 §6.1.2, css-page-3 §3: its edges
  are the initial containing block), after `@page` has chosen that page's
  size and margins, and keep that value on every page (D1225). The viewport is
  kin's arena (`vp-set`, D1226): a host carries it, guesses it once per
  projection and passes it on. `@page`'s own
  `size` and margins resolve theirs against the medium's box, the UA default
  page. **Media queries ask the default page** (mediaqueries-4 §4,
  css-page-3's page-size cascading, D1227): `width`, `height`,
  `aspect-ratio`, `orientation` and the `device-` sizes are the projection's
  medium box, whatever `@page` then makes of it, so `@page` never depends on a
  query about itself; Chrome answers the printer's paper the same way. A
  projection marks every sheet's conditions again against its medium
  (`rb-mark`) and cascades again when one moved. The embedder's configured
  viewport answers them before any projection, and the resource stage
  (`srcset` `sizes`, `image-set()`, `<picture>` `media`), which runs before a
  medium is known. CSS Values 4 separates the *small*, *large* and *dynamic*
  viewports — `svw`, `lvw`, `dvw` — to describe a browser whose chrome
  retracts as you scroll. A page has no retractable chrome, so all three
  resolve identically to `v*`, and a print engine that answered them
  differently would be answering a question nothing asked. `vi` and `vb` stay
  distinct from `vw` and `vh`, because which axis they name depends on
  `writing-mode`, which is a computed value.
* **Text** — normalization (UAX #15), segmentation, bidi resolution (UAX #9),
  line breaking (UAX #14), script and font itemization, shaping (GSUB/GPOS),
  and line layout. `line-height: normal` uses the selected face's measured
  ascent plus descent, scaled to the element's font size; the paragraph pass
  consumes the per-box line metrics already built by `textfaces` (D1130).
  This also applies to generated page-margin text after a `font` shorthand
  resets its line height. No usable face metrics still means no measured text.

  **Vertical text (B9, D1353, D1355, D1357, D1359):** in a `vertical-rl`, `sideways-rl`,
  `vertical-lr` or `sideways-lr` flow -- the root element's writing mode, or
  an orthogonal flow root's (below), which is the mode layout lays that
  flow's lines out in -- `nome.vertical` sets each character upright or
  sideways by css-writing-modes-4 §5.1. `text-orientation: mixed` reads UAX
  #50's Vertical_Orientation (`kin/votable.kin`, generated from the vendored
  Unicode 18.0.0 `VerticalOrientation.txt`): `U` and `Tu` upright, `R`
  sideways, `Tr` upright where the font's `vert` substitutes it and sideways
  where it does not. `upright` and `sideways` set every character, and
  `sideways-rl` and `sideways-lr` set every character sideways whatever
  `text-orientation` says; a combining mark, a ZWJ or a variation selector takes its base's
  orientation. Lines are laid out in their own frame (inline along x, block
  along y) exactly as horizontal lines are, from the same ascent, descent
  and `line-height` -- `vhea`'s line metrics are not read, as Blink and
  HarfBuzz do not -- and painted a quarter turn clockwise about the
  fragment's top-right corner, so a sideways glyph lies on its alphabetic
  baseline. css-writing-modes-4 2.1: a `vertical-lr` line keeps its over
  side on the right while the lines stack left to right, so each line is
  turned clockwise about its own pivot, the x that lands its frame band [T,
  T + H] at [x + T, x + T + H] (x + 2T + H, plus twice the fragment's
  shift); a `sideways-lr` fragment's over side is on the left and its
  inline axis runs up, so it is turned a quarter counter-clockwise about its
  bottom-left corner -- its atomic inlines with it (D2071, `rd-atomic-y`: a
  row at line-left offset i, s along the line, has its top at the
  fragment's bottom less i + s; they had been placed from its top, down the
  page, as `vertical-lr`'s). Decoration strokes turn with their own line (the text
  pass records how many each line drew). An upright glyph is rewritten after shaping: its `vert`
  alternate (the shaper's own GSUB plan over the run), its `vmtx` advance
  height (ascender minus descender for a font without `vmtx`), its vertical
  origin as its inline offset (`VORG`; else a TrueType glyph's `yMax` plus its
  `vmtx` top side bearing; else the ascender -- HarfBuzz's order) and its
  horizontal advance centred on the central baseline, (ascent - descent) / 2
  above the alphabetic one, and it is drawn unturned. A picture whose own
  mode is vertical keeps its physical sides on a vertical line (its row's
  inline size is its height) and centres its margin box on that central
  baseline (css-inline-3 4.2), and so does an inline-block with no line box
  of its own -- empty or holding only blocks -- that is not a scroll
  container (D1449; its bottom margin edge sat on the alphabetic baseline);
  a `vertical-lr` line's atomic rows and
  baselines are mirrored within its band, its over side being its right
  (D1402). Each stretch of one
  face and orientation is one display-list command in run order, so a PDF
  text extractor reads the logical order. `text-combine-upright` (§9.1):
  under `all` each text box's characters, under `digits N` (2 to 4; `digits`
  alone is 2) each run of at most N ASCII digits -- a longer run is not
  combined -- are set horizontally inside one em of the line, on the
  alphabetic baseline under the em's centre and centred on the central
  baseline; a composition wider than the em is compressed to it by a
  horizontal scale of its glyphs (§9.1.1), not by width variants. THE PAGE
  GEOMETRY ROWS ARE PHYSICAL in every writing mode (`pcx-geo-*`): a vertical
  medium's inline size is its page box's height and its room the width, so
  the `/MediaBox` is the page as it sits, and `@page { size }` is width then
  height (css-page-3 7.1) whatever the mode; layout reads the area's logical
  extents through `pcx-geo-inline-field` / `pcx-geo-room-field`.
  ORTHOGONAL FLOWS (D1357, D1359, css-writing-modes-4 7.3): an in-flow or
  floating block container, or a table cell, whose writing mode is
  perpendicular to its parent's is an orthogonal flow root (`lo-orthogonal`).
  It establishes a formatting context; its content, sizes, borders and
  padding are in its own mode and its margins in its parent's mode and
  direction (7.3's positioning phase), so they collapse with the parent's
  flow. An `auto` inline size is 7.3.2's `min(max-content, max(min-content,
  constraint))`, the constraint 7.3.1's fallback -- the parent's block size
  where it is fixed, else the initial containing block's extent along the
  root's inline axis (the first page area) -- less its own margins and edges
  on that axis (`rd-ortho-widths`); a percentage one is of the parent's block
  size where that is fixed and otherwise `auto` (7.3.1: it cannot be
  resolved). It is laid out in its own mode, whole (it is not fragmented:
  monolithic in its parent), and its fragment is then turned to the parent's
  axes (`bl-ortho`): `ff-mode` and the two sizes are the parent's, so the
  parent's flow sees a block of its physical size with no baseline, while
  `ff-flow` keeps its own mode -- the mode its children's links and its lines
  are placed and painted in. So its text is set and turned as a document of
  its mode would be, about its own edges. `auto` margins on its parent's
  inline axis are solved once it is laid out, against its turned size
  (`bl-placed-offset`), so they centre it; a float is placed by its turned
  size. A FLOAT BANDS THE LINES BESIDE IT IN THEIR PARAGRAPH'S OWN MODE
  (D2068, CSS 2.1 9.5): the paragraph's and the float's placements are
  physical rectangles, read back into the paragraph's flow mode (`ff-flow`)
  from its line-left and block-start sides (`rd-para-bands-on`), so a float
  inside a `vertical-rl` or `vertical-lr` root on a horizontal page, or in
  any paragraph of a vertical page, shortens the lines its margin box meets
  along their inline axis, down the page. The rows had been the float's x
  and y read as inline and block, transposed: the lines ran over the float
  (and in fuzz 121720 changed between rounds, a pinned two-state cycle). A
  `shape-outside` in a vertical paragraph (D2072, css-shapes-1 1.3) is
  resolved physically -- its reference box, `at` positions, inset sides,
  radii, path points and image rows are physical -- and turned into the
  paragraph's frame (`ex-rec-turn`: a point's y is its inline offset from
  line-left, down the page or up it in `sideways-lr`, its x its block offset,
  rightward in the `-lr` modes and leftward in the `-rl` ones, a box's corner
  radii swapped across and down), where the same spans cut its one-pixel
  strips along the block axis (`ex-turned-span`); it had been its margin
  box there. 7.3's DEPENDENCY INVERSION: before any shrink-to-fit box or table is
  sized, each root's lines are broken to its inline size and it is laid out
  (`rd-ortho-turn`), and its border-box block size becomes both of its
  intrinsic contributions to its parent (`in-turn`), so a float, an
  inline-block or a table cell holding it shrinks to that size. AN ORTHOGONAL
  TABLE CELL's column contribution is that block size (`tl-cell-edges`), its
  row contribution its turned inline size; in the row its box fills the slot
  (column width by row height), and `vertical-align` places its content on
  its turned size in the table's block axis -- moved along the cell's own
  inline axis, links and lines alike (`ff-turned-shift`). Its lines are not
  broken again at the row height (they could change only in a row taller than
  the fallback), so `text-align` does not see the stretched length. It spans
  rows as any cell does and a row split across pages keeps it whole on the
  first. AN ABSOLUTELY POSITIONED OR FIXED ROOT (D1379, whatever its parent;
  D1424: perpendicular to the ROOT's mode, the page axes `rd-absolute` and
  `rd-fixed` solve every out-of-flow box on, not to its parent's -- a
  vertical box in a vertical containing block under a horizontal root is one,
  and a horizontal box there is not) is laid out first, turned, and CSS 2.1
  10.3.7/10.6.4 are then solved on its turned border box, its offsets read
  in the containing block's mode (`rd-fx-ortho`). Insets are physical
  (css-position-3 3.1) and so are their percentages (`top` of the containing
  block's height); the solved margin-start is added to the solved offset in
  both axes (D1424; the placement had dropped it, so `left: 0; margin-left:
  9px` drew at 0 and `auto` margins did not centre). THE STATIC POSITION in a
  vertical static-position containing block under a horizontal root (both in
  one orthogonal root's flow, D1424) is turned: its block offset is the
  page's inline one, measured from the right for `vertical-rl` and
  `sideways-rl` (the ladder then reads that axis `rtl`, which also drops the
  `left` inset of an over-constrained box, the block-end one), and its inline
  offset, from the top, the page's block one. And every perpendicular pair
  (D1430): a horizontal static-position block under a vertical root turns
  the same way, and a frame whose inline axis starts on the side the page's
  block axis ends (`sideways-lr`, a vertical `rtl` block under a horizontal
  root, an `ltr` horizontal one under `vertical-rl`) measures from that far
  edge: the static offset is where the box's margin box ends, and its
  laid-out size and margins come off it. A box whose parent is in an
  orthogonal flow but whose containing block is outside it (D1615, D1719) is
  placed in that flow's root frame from its line-left side (an `rtl`
  parent's start offset mirrored in its physical extent), carried to the
  containing block's padding box -- the page area's, or a positioned box's
  in the page's flow -- and turned onto its axes the same way: an `rtl`
  `vertical-rl` frame's box (drawn nowhere until D1719), one under a
  positioned horizontal ancestor, and a horizontal frame's on a vertical
  page, as local headless Chrome places each.
  PARALLEL FLOW ROOTS (D1864, css-writing-modes-4 3.1): a block container
  whose writing mode is another than its parent's but parallel to it
  (`vertical-lr` in `vertical-rl`, the reverse, or a `sideways-*` mode beside
  a `vertical-*` one) establishes an independent formatting context in its
  own block flow direction (`lo-flip-roots`, `bm-set-flip`): an in-flow or
  floating block, a flex or grid container or item, a table (on its
  wrapper) and a table cell. Layout lays its content out in its own mode and
  direction and gives its fragments its parent's `ff-mode` (the two sizes
  being parallel) with its own `ff-flow`, so its children's links and its
  lines run its way; the text pass sets its lines in its mode (`tp-flow-el`,
  `vt-active`); its margins are read in its parent's mode, as an orthogonal
  root's are. Unlike an orthogonal root it is not monolithic: it breaks
  across pages in its own block direction, its first fragment holding its
  content from its own block-start side (local headless Chrome treats one
  wider than its page as monolithic and slices it from its physical right
  instead; nothing is lost either way, data/d1864/left-*). Until D1864 such
  a box was laid out in its parent's mode: a `vertical-lr` block's children
  ran right to left and its text was set horizontally. AN ABSOLUTELY
  POSITIONED OR FIXED BOX whose own mode is parallel to the page's but
  another (D1865) is solved and laid out in its own mode over the page area
  (`rd-fx-one`): its insets, margins and edges are that mode's, so `left` is
  a `vertical-lr` box's block-start inset and an over-constrained pair gives
  up its block-end one. Its containing block's padding box origin is read in
  that frame from where the block is, physical (its first flow row, or an
  out-of-flow block's placement, its borders on the frame's start sides:
  `rd-flip-origin`), as is a page-mode box's whose containing block is in a
  parallel root; an inline containing block's rectangle is measured from
  the far side. Its static position is the parent's frame's where that frame
  holds the containing block too, read from the containing block's far side
  where the frame is not the solve's (`rd-fx-dir` bit 64); where the
  containing block is outside the root, the root's inner offsets are turned
  onto the page's block axis first (its place plus its extent less the inner
  start: where the margin box ends). It walks a parallel multicol's columns
  in its own mode.
  AN ATOMIC INLINE
  IN AN ORTHOGONAL FLOW (D1430, css-writing-modes-3 7) is laid out in its own
  mode where that is parallel to its line's (the flow mode, `ff-flow`, of the
  fragment holding the line), as the text pass measures it, and placed along
  that line: an inline-block in a `vertical-rl` div under a horizontal root is
  drawn at its own width and height, down the page. One perpendicular to its
  line, AN ORTHOGONAL INLINE-BLOCK (D1585, 7.3), is an orthogonal flow root
  too: its inline size 7.3.2's (its containing block the nearest block
  container, whose block size counts only where fixed -- not one the text
  pass wrote from its lines), laid out in its own mode, and its turned border
  box on its line -- its block size the advance along the line, its inline
  size the line's extent across, its margins its parent's, its baseline
  synthesized from its margin box's line-under edge (css-inline-3 4.2). A
  FLEX OR GRID ITEM ROOT: its main-size (row) or column
  contribution is its turned block size (or its definite block size and block
  edges), its clamps its block ones; the used main size of a row item, and
  the `stretch` size of a grid item or a column item across the line, is set
  on its turned fragment along its own block axis (its lines stack along it
  and do not depend on it), while its inline size stays 7.3.2's -- a column
  item's main size (its inline size) grows or shrinks as a fragment size, its
  lines not broken again. A CAPTION is a root in its table's wrapper. A
  MULTICOL ROOT takes 7.3.2's multi-column case: its used column width is
  `or-column-width` over the constraint and, where its content does not wrap
  at it, its inline size is its max-content one, one column -- both of its
  CONTENT's min-content and max-content sizes (D2080: its own-frame row is
  not a multicol's N columns, `in-mc-min`/`in-mc-max`). A REPLACED
  ELEMENT, an inline SVG root or a `<math>` root in a perpendicular parent is
  no root: its row is read in its parent's mode (its `width`/`height` are
  physical and it has no flow of its own). NOT YET: a multicol root whose
  content wraps at its column width is one column at 7.3.2's plain fit (the
  column fill does not fragment an orthogonal root's content between
  columns); one taller than a page (sliced in the parent's axis only: 7.3.4
  lets breaks fall only between its lines, which run across the page's block
  axis, so its own block axis cannot carry page breaks).
  THE PRINCIPAL WRITING MODE (D1399, css-writing-modes-4 8, css-page-3 3):
  when the root `html` element has a `body` child, the root's USED
  `writing-mode` and `direction` are the first such child's computed ones
  (`cw-principal`, in the cascade's writing-mode table, so the root's logical
  properties fold with them and its box is laid out in them; the computed
  values are untouched). THE PAGE TAKES THE ROOT'S USED MODE AND DIRECTION
  (`pj-page-medium`): its block axis, its inline axis and its progression,
  so a `vertical-rl` document paginates right to left and an `rtl` one's
  first page is a left page. The `Medium` stays the embedder's page as it
  sits: a medium of mode and direction 0/0 (horizontal-tb, ltr -- every
  `Medium` that names neither) is turned to the document's mode, its
  physical page unchanged (inline size and room swap when the axes do).
  EMBEDDER OVERRIDE: any other mode or direction in the `Medium` is the
  page's whatever the document says, and its root is then an orthogonal
  root where the axes differ, as before. So is a medium whose first page's
  room differs from the later pages': turned, its pages would differ in
  inline size, which a `Medium` cannot say. On a page whose blocks run right
  to left the page fragment (the root's) is placed against the page area's
  right edge, its block size being what its content filled
  (`rd-place-descend`); its children were already measured from there.
  VERTICAL `text-overflow` (D1379): a one-line vertical paragraph clips its
  inline overflow on `overflow-y` (its inline axis is the page's vertical),
  and its marker is shaped alone in the line's frame (`vt-marker`): U+2026 is
  UAX #50 `R`, so under `mixed` it is the horizontal glyph drawn sideways on
  the baseline, and upright (`text-orientation: upright`) it is its `vert`
  alternate with its `vmtx` advance as the mark's width and its vertical
  origin. The cut is a page clip along the line's inline extent and the
  marker is drawn as the line's glyphs are, turned with the frame
  (`db-vertical-text`).

  **HTML transforms (D1173):** Kin resolves translate/scale/rotate/skew/matrix
  lists, transform-origin and transform-box against placed physical reference
  boxes. Native PDF CTMs wrap vector and text paint with ordered ancestor clips;
  singular transforms hide their subtree. Non-none transforms establish stacking
  contexts and absolute/fixed padding-box containing blocks, including identity
  values. Ordinary non-replaced inline boxes and table columns are excluded;
  table wrappers include captions. Tagged ownership remains on source content.
  Transformed boxes are monolithic for pagination. Three-dimensional lists
  compose before orthographic x/y projection; perspective is ignored and
  constant homogeneous w is normalized. See `docs/research/css-transforms.md`
  for the explicit flattening/pagination policy and independent Chrome evidence.

  **Inline containing blocks and relative inlines (D1447):** an absolutely
  positioned (or contained fixed) box whose nearest containing-block ancestor
  is a non-atomic inline takes css-position-3 2.1's rectangle, in the line's
  writing mode and the inline's direction: the start-most CONTENT edges of
  its first fragment (the start-most on the first line) and, per axis, the
  end-most content edges of its fragments (the WG's 2023 resolution of
  csswg-drafts 8284; CSS 2.1 10.1's padding boxes and browsers' padding edges
  differ, and nome follows the pinned text). A fragment's block edges are on
  every fragment, its inline-start edge on the first, its inline-end on the
  last (every one with `box-decoration-break: clone`). The fragments are the
  text pass's line pieces (`ir-cb-rects`); an inline kept only as a containing
  block makes rows that paint nothing. The box is drawn on the page of the
  inline's first fragment, against that page's fragments only (the box is not
  fragmented, P8.2; the specification is silent on an inline broken across
  pages). An out-of-flow block inside an inline, which the box tree breaks
  the inline around, still takes the inline as its containing block (the
  DOM's nearest establishing ancestor, `tl-inline-cb`); its static position
  is the box tree's. An ATOMIC inline (an inline-block) is solved against its
  flow placement, and so is a containing block laid out inside one (a
  `position: relative` block in an inline-block, D2045): its own flow
  placement gives its page and padding box, where it had been carried to the
  atomic's origin and the first page. A box whose STATIC POSITION is in an
  atomic its containing block is outside (an inline-block's line, an inline
  flex container's sole item) is carried through the atomic's flow placement
  on its line (D2051), on horizontal and (D2058) `vertical-rl`/`vertical-lr`
  pages, the placement's physical corner read back to logical offsets (the
  block axis of a `vertical-rl` page from its area's right edge); not on a
  `sideways-*` page or where the parent's mode is not the page's: it was
  drawn at its offset inside the atomic from the containing block's corner. A relatively positioned inline's glyphs, decorations and
  background move in every writing mode (`left` across the line, `top` along
  it), and a percentage offset -- negative too, on any box -- is of the
  nearest block container's physical width or height, `auto` where that is
  indefinite (CSS 2.1 9.3.2: an `auto` height, including one the text pass
  measured); a `calc()` mixing a percentage on an inline is still read as
  `auto`. A formatting-context root narrowed beside floats is laid out again
  at its own fragmentainer's width on a later page (css-break-3 5.1: each
  fragmentainer `recalculat[es] sizes ... using its own size`; browsers keep
  the first width), and its border box never lies over a float's margin box
  even with a negative margin (CSS 2.1 9.5 says the border box, which no
  margin moves past).

  **HTML overflow and ellipsis (D1172):** `hidden`, `clip`, `scroll` and
  `auto` clip descendant paint to resolved padding edges. Both-axis clips
  follow border-radius; independent clip/visible axes remain square.
  Paint ancestry follows CSS2.1 containing blocks for absolute/fixed
  descendants. Root/body overflow propagates to the page viewport.
  Each fragment uses its own clip; slice also intersects the joined rounded
  outline, while clone repeats its full decoration. One line
  supports `text-overflow:clip` (cut at the padding edge by the overflow clip,
  D1247; a form control's value keeps its content-area cut) and visual-end
  `ellipsis` (cut at the line edge), preserving layout,
  whole grapheme/shaping clusters and the first character or atomic inline.
  Elided atomic subtrees do not paint. Markers use the block's font/color/
  baseline and are clipped when space is insufficient; a vertical line's is
  shaped in its own frame (Text, vertical `text-overflow`). `overflow-clip-margin`
  remains outside this production path.

  **`line-clamp` (D1321)**, css-overflow-4 13: `line-clamp: N` stops a block's
  own lines at the Nth (`max-lines`, `continue: discard`) -- the lines after it
  are not laid out, so the box is N lines tall and their text is not drawn --
  and the Nth line ends in an ellipsis after its content (`block-ellipsis:
  auto`), hiding the clusters it then overflows, but only when lines were cut.
  `-webkit-line-clamp` is the same on a `display: -webkit-box` (or
  `-webkit-inline-box`, the Compatibility Standard's values, laid out as a
  `flow-root`) whose `-webkit-box-orient` is `vertical` (13.2's
  `-webkit-legacy`), the `line-clamp-N` utility's idiom; the two legacy
  properties are rows after the extensions in `nome.props`, looked up only
  for a `-webkit-` name.
  **Across descendant blocks (D1428)**, css-overflow-4 5.2/5.3.1: a
  line-clamp container -- the element's own block container (never an
  anonymous box's inherited clamp), not multicol -- establishes an
  independent formatting context and counts the in-flow line boxes of its own
  block formatting context in tree order, through nested paragraphs, list
  items and divs, skipping descendants that establish independent formatting
  contexts (flow-roots, `overflow` other than visible/clip, tables, flex,
  grid, fieldsets, nested clamp containers), whose lines show whole. The Nth
  line overall is the last shown: lines after it in its paragraph are not laid
  out, and every later in-flow or floating box of the container, with its
  descendants, is visually suppressed -- not drawn and laid out as absent (no
  room, no margins), so neither the container nor the boxes holding the Nth
  line are taller for it and nothing after it takes a page. The Nth line takes
  the U+2026 ellipsis when lines were cut or a clamp opportunity follows it (a
  later in-flow block-level box, or a paragraph with a line in it -- a
  paragraph of white space and empty inlines makes only phantom lines);
  exactly N lines with nothing after is no clamp point. An inline float on a
  cut line is suppressed; an absolutely positioned box is drawn unless it is
  inside a suppressed box (5.3.1 says: unless a suppressed box is in its
  containing block chain -- nome suppresses it with its static parent instead,
  css-overflow-4 issue 2971) -- or its containing block is an inline box of
  the clamped paragraph that starts on a cut line, which is wholly after the
  clamp point (D1435). Floats before the clamp point do not make the
  container taller and are clipped at its unshaped block-end content edge
  (D1435: the half-plane before that edge, `db-clamp-clip`). A
  clamped container fragments like any other: its kept lines break across
  pages and the suppressed content takes none. Implementation: the text pass
  breaks a container's paragraphs together, in tree order, when its walk
  reaches the container (`nome.lineclamp`'s plan; the walk runs from the last
  box up, D944), each with what is left of N, and marks the boxes after the
  clamp point (`bm-clamped`); `bl-layout-body`, the inline-float walk and
  `rd-absolute` skip them. WHERE NOME DIFFERS FROM THE DRAFT: its
  `line-clamp: N` is `continue: collapse` (suppressed content stays in the
  accessibility tree and focus order), which nome renders as `discard` would
  -- a PDF has no focus or scrolling, and a suppressed box has no fragment, so
  no tagged structure either. The pinned WPT css-overflow cases are
  the draft's, `-webkit-line-clamp`'s idiom included.
  **The longhands (D1435)**, css-overflow-4 5.1/5.1.1: `line-clamp` and
  `-webkit-line-clamp` are both SHORTHANDS of `max-lines`, `block-ellipsis`
  and `continue`, so the later of the two in the cascade wins.
  `line-clamp: none` sets the three to their initial values; `line-clamp: N
  || <block-ellipsis>` sets `max-lines` (`none` when omitted),
  `block-ellipsis` (`auto` when omitted) and `continue: collapse` (or
  `-webkit-legacy` when that keyword is written); `-webkit-line-clamp: N`
  sets `max-lines: N`, `block-ellipsis: auto` and `continue: -webkit-legacy`,
  which acts only on a `-webkit-box`/`-webkit-inline-box` whose
  `-webkit-box-orient` is `vertical`. A block container is a line-clamp
  container when its `continue` is `collapse` (or an effective
  `-webkit-legacy`); `max-lines` alone does nothing. The grammars are the
  vendored webref snapshot's (`max-lines: none | <integer>`, `block-ellipsis:
  no-ellipsis | auto | <string>`, `continue: auto | discard | collapse |
  -webkit-legacy`); the draft at the WPT pin renames `none` to `auto`,
  `auto` to `ellipsis` and `auto` to `normal`, and nome reads `ellipsis` and
  `normal` as those where a value reaches it. `continue: discard` is not
  implemented. **`block-ellipsis`** (4.2, inherited) is what the last line
  before a clamp point ends in: nothing (`no-ellipsis`, or an empty string),
  U+2026 (`auto`), or the `<string>` (its forced breaks collapsed, at most 64
  code points) shaped in the paragraph's face, one glyph per code point (no
  kerning, ligatures or bidi isolation; a vertical line keeps U+2026). It is
  FITTED by displacing content from the end of the line as if wrapping: back to
  the last soft wrap opportunity (after white space) that leaves room for it,
  dropping the white space that would have hung there; with none -- or under
  `text-wrap-mode: nowrap` -- the whole line is displaced and the ellipsis
  starts it. Right-to-left lines still hide whole clusters.
  **Auto clamp points (D1435)**, 5.2's `max-lines: auto` (here `none`): a
  line-clamp container with no count and a definite `height` or a
  `max-height` (the smaller when both) clamps after the last line whose end
  is within that block size. The text pass lays the container's paragraphs
  down in order -- the block-start and block-end border, padding and margins
  of the boxes between them, adjoining margins collapsed to the largest
  (positive margins only) -- and the first line that would end past the limit
  is the cut: its paragraph keeps the lines before it, or, when none fit, the
  paragraph before it takes the ellipsis (a clamp point between blocks), or,
  with none before, nothing shows. A container that is itself one paragraph is
  its own plan. In-flow boxes between paragraphs that hold no line (a
  fixed-height `div`) are not counted, and a count (`line-clamp: N`) ignores the
  block size, whose lines then overflow it (WPT line-clamp-011).
  See `docs/research/css-overflow.md` for spec/browser differences and proofs.


  **CSS Text controls are per inline (D1170).** Kin reads inherited
  `white-space`, `word-break`, `line-break` and `overflow-wrap` from computed
  arenas. The production index suppresses all soft/emergency cuts in `pre`
  and `nowrap`; forced breaks remain. Preserved pre-wrap runs hang, while
  break-spaces offers a break after every preserved space/tab/other separator
  and includes their advances. Character-reference CR becomes U+0020.
  `overflow-wrap:anywhere` affects min-content; `break-word` does not. The
  deprecated word-break alias forces normal/anywhere. Language tags select
  Chinese/Japanese tailoring. Production keep-all retains its prohibitions;
  the specification's optional emergency relaxation is not used. Float bands,
  tabs and hyphenation consume the same index. Character-boundary whitespace
  comes from the nearest common ancestor; disappearing break characters use
  their own box. Mixed-boundary break-property selection is undefined in Text3
  and uses the leading character's values. Parsed nowrap longhand pairs also
  preserve their specified collapse and newline behavior. Hanging text's visible source
  end is separate from fitting width; pre-wrap forced-end spaces conditionally
  hang, including partial advances. Native hosts gain no policy.
  **An out-of-flow box's placeholder is transparent to white-space processing
  (D1599).** A float's or an absolutely or fixed positioned box's anchor
  (U+FFFC, `pa-walk-floats`) is not line content (CSS 2.1 9.5, 9.6), so
  css-text-3 4.1.1's collapsing and 4.1.2's trimming see past it, as they see
  past an inline's private edge characters (D1169): the collapsible space
  after one at a line's start, before one at the paragraph's end or a `<br>`,
  and the second of two spaces round one are removed (`<p><img
  style="float:left"> Text` starts at the line's start, as in Chrome). **Nor
  is one part of a line's end (D1605):** the line index carries a transparency
  column (`ln-mark-transparent`, the text pass's `tp-mark-transparent`), so the
  measured end (`ln-visible-end-x`) and the drawn end (`ln-render-transparent`)
  pass over a placeholder with a space that hangs before it at a soft wrap
  (css-text-3 4.1.3): such a line is aligned and justified without the space.
  **An absolutely positioned box's static position is where its line draws its
  placeholder (D1606, CSS 2.1 10.3.7):** after the line's `text-align` offset,
  a float's band and a justified line's stretch, in visual order, from the
  content box's start edge (`tp-abs-anchors-drawn`); past the line's drawn
  end, at that end. Horizontal paragraphs only (a vertical one's static
  advance is read on the x axis, B25 leftovers (58)). **A box inside an inline
  element is read in the block whose line it is on (D1615):** an inline has no
  fragment, so its static position is taken in the nearest ancestor that has
  one (`rd-static-parent`), unless a positioned inline on the way is its
  containing block.
  The Chinese/Japanese writing system is the CJK region `lang` names (D1360's
  rule: `ja`, and Chinese however tagged, `zh`, `cmn`, `yue`), not Korean.
  `keep-all`'s letter units include Hangul (UAX #14's H2, H3, JL, JV, JT), so
  Korean set with `keep-all` breaks only at spaces and punctuation (D1365).

  **CJK spacing is advances on the shaped paragraph (B14, D1365).** Kin
  (`nome.cjkspace`) applies css-text-4 8.4's `text-autospace` and 8.5's
  `text-spacing-trim` to horizontal text with any character at or above
  U+2E80; every other paragraph is untouched. Position-independent work is
  done before the line index reads the advances: 8.5.1's collapsing of
  adjacent fullwidth punctuation (each mark judged against its neighbours'
  classes), `trim-all`, and the autospace gap -- one eighth of the
  ideograph's used font size, between an ideograph and a non-ideographic
  letter or numeral that touch, under the value of the innermost element
  holding the boundary, placed on the NON-ideograph side (a leading offset
  after an ideograph, a trailing advance before one) so a line of ideographs
  measures exactly its ideographs. After the break each line's edges are
  corrected: no gap at a line's start or end; an opening mark at a line start
  is trimmed for `trim-start`, `trim-both`, `trim-all`, and `space-first`
  except on the first line and after a forced break, and set full again
  otherwise; a closing mark at a line end is trimmed for `trim-both` and
  `trim-all`, and for the other values only when the line would not fit
  full. A trim is the font's `halt` positioning for that glyph (which also
  decides whether a stop or colon is closing or centred); with no `halt`, a
  fullwidth glyph loses half its advance on its class's side (stops and
  colons by language: Simplified Chinese closing, Traditional Chinese
  centred, Japanese and Korean stops closing and colons centred), and a
  proportional glyph is never trimmed. `auto` is `normal` for both
  properties. THE BREAKER MEASURES THE SAME EDGES (D1367): each line-start
  and line-end change in width is a column of the line index (END[x] for a
  line whose measured part ends at x, START[x] for one starting at x), so a
  line that fits only with its closing mark trimmed, its opening mark
  trimmed, or without an edge gap is the line chosen -- 8.5's `only if it
  does not otherwise fit` asked of the fit, not after it -- and an opening
  mark collapsed by the previous line's closing one is measured full where
  the line-start rule sets it full. Intrinsic sizes measure the paragraph
  unbroken, as before. Not done: vertical text, `punctuation`, `replace`.

  **CJK justification (D1367, css-text-3 6.4, JLREQ 3.8).** `text-justify:
  auto` on a line with a CJK unit (Han, kana, bopomofo, the fullwidth
  punctuation of U+3000-303F and U+FF01-FF60; not Hangul) stretches at its
  word separators and at every typographic character unit boundary beside a
  CJK unit -- 6.4's `inter-word + inter-ideograph` compromise -- and never
  between two non-CJK units; a line with no CJK unit keeps D702's rule
  (separators, else every cluster boundary). Under `auto` and
  `inter-character` alike nothing is distributed after a fullwidth opening
  bracket or curly opening quote, before a fullwidth closing bracket, curly
  closing quote, ideographic or fullwidth stop or comma, or between two of
  U+2014, U+2015, U+2025, U+2026 (JLREQ cl-08), so the half a
  `text-spacing-trim` took is never handed back inside the bracket.
  Justification here only expands, so the autospace and trim spacing are
  never compressed (css-text-4's compression applies to a shrinking line).

  **Ruby is a column of stacked lines (B14, D1369, css-ruby-1).** `display`
  parses `ruby`, `ruby-base`, `ruby-text`, `ruby-base-container` and
  `ruby-text-container` (`ruby` alone is `inline ruby`, the internal types
  inline-level); the box tree lays each of them out as `flow` and rewrites a
  ruby container's children (`nome.boxtree`'s ruby fixup, 2.2/2.3): a run of
  base-level boxes (each `ruby-base` box one base, any other run one
  anonymous base) and the annotation levels after it (consecutive
  `ruby-text` boxes one level, each `ruby-text-container` one more) are a
  SEGMENT; white space between levels, between bases and between segments
  is dropped. Where every level has as many annotations as the segment has
  bases, each base with its annotations is a COLUMN (mono ruby); otherwise
  the whole segment is one column (group ruby; a spanning annotation). A
  column is an anonymous atomic inline (`it-ruby-segment`) laid out as a
  flow-root holding the annotation blocks over the base (outermost level
  first), the base block (its one anonymous `flow` child) and those under
  it, so: it never breaks inside (its min-content width is its max-content
  width, 3.5); its base line has no leading -- the base container holds its
  bases' content areas (3.1.2), so an annotation sits on the base's glyphs
  -- and the column takes the base container's half-leading under the
  ruby's `line-height` as its own block margins, less the annotations on
  that side (D1593, 3.6): an annotation grows its line only by what
  exceeds its side's half-leading, as in Blink and Gecko, and a
  `vertical-align: top` box stays at the grown line box's top (CSS 2.1
  10.8; Chrome sets it below the annotation); its baseline is its base
  line's wherever its annotations are; it is laid out in its ruby's
  writing mode (D1593; it took the page's); and in a vertical line its
  over side is the right, block-start. An in-flow child of a ruby
  container, base, annotation or their containers is inlinified (D1594,
  2.2 step 1, css-display-3 2.7): `block` computes to `inline-block`,
  `flex` to `inline-flex`, so a `div` in an `rb` sits on the base's line. `ruby-position`
  `over`, `under` and `alternate` (levels alternate from the first;
  `inter-character` is drawn `over`) is read off each annotation element.
  Each line of a column is aligned by `ruby-align` instead of `text-align`:
  `start`, `center`, `space-between` (character-wise justification, a lone
  character centred) and `space-around` (the same with half a gap at each
  end, JIS X 4051's 1:2:1). The paragraph a column sits in reads its object
  character as an ideograph (class ID) for line breaking, so a closing
  bracket after a column stays with it -- written after the per-element
  `word-break`/`line-break` controls, and where there are any only beside
  each column, under that character's own tailoring and never where its white
  space does not wrap. `ruby-overhang: auto` gives a column
  whose annotations are wider than its base negative inline margins onto an
  adjacent kana, ideographic or fullwidth punctuation or space -- half the
  excess on that side and at most half the annotation's font size (Chrome's
  cap) -- and `spaces` onto white space only; never onto another column. An
  annotation's glyphs are drawn with an empty ActualText, so extracted text
  is the bases in order; in a tagged PDF the `RT` element and its text's
  `Span` carry the annotation. The UA sheet adds css-ruby-1's sample rules
  (`rb`, `rtc` display; annotations at 50%, `nowrap`, no emphasis marks,
  Chinese ones centred) and sets an annotation's `line-height` to 1.
  Not done: `ruby-merge` (jukugo), `inter-character`, an `RB` tag for an
  anonymous base, overhang suppressed at a line's edge.

  **Emphasis marks are glyphs set like a centred ruby (B14, css-text-decor-4
  3).** `text-emphasis-style` names the mark: dot U+2022/U+25E6, circle
  U+25CF/U+25CB, double-circle U+25C9/U+25CE, triangle U+25B2/U+25B3,
  sesame U+FE45/U+FE46 (filled/open; a shape alone filled; a fill alone a
  circle in horizontal and a sesame in vertical writing modes), or a
  `<string>`'s first character. It is drawn as a glyph of the text's face --
  the face fallback picks when that face lacks it; a mark no face has is not
  drawn (3.1 allows a synthesized shape; nome draws none) -- at half the
  element's font size, in `text-emphasis-color` (`currentcolor` the text's
  colour), once per cluster (`nome.emphasis`): not on separators (a space
  carrying a combining mark is marked), Cc, Cf, Cn, an object (U+FFFC), nor
  punctuation other than what NFKD-normalizes to `# % ‰ ‱ ٪ ؉ ؊ & ⁊ @ § ¶ ⁋
  ⁓ 〽`. It is centred over the cluster's advance (a justified line's
  expansion not counted); in horizontal text its baseline is the text's
  ascent plus the mark line's half-size descent above the text's (over) or
  the descent plus its ascent below (under); in vertical text it stands
  upright, centred on the character, beside the character's em box about the
  central baseline. `text-emphasis-position`: `over`/`under` horizontally,
  `right`/`left` vertically (right the line's over side but in
  `sideways-lr`); nome's initial `auto` is `over right`, and `under right`
  for content in Chinese (the draft's UA sheet). A run with marks grows its
  line as ruby does (3.5): a line-box row of its own hangs from the run's row
  on its baseline, reaching the mark line's top (or bottom), so a line grows
  only where nothing else reaches as far (its half-leading included). The
  marks carry an empty ActualText, so extracted text has none; annotations
  have none (the UA sheet's `rt { text-emphasis: none }`). Not done: marks
  outside a ruby annotation on the same side (a base's marks sit between it
  and its annotation), the font's `ruby` feature, `text-emphasis-skip`, the
  marks of a sideways vertical mode drawn upright.

  **Hanging punctuation (B14, css-text-3 9.2).** `hanging-punctuation`, each
  character by its own element's value: `first` an opening bracket or quote
  (Ps, Pi, Pf, U+0022, U+0027) or U+3000 that starts the paragraph's first
  line, `last` a closing one (Pe, Pi, Pf, U+0022, U+0027) that ends its last
  line, `force-end` a stop or comma (U+002C, U+002E, U+060C, U+06D4, U+3001,
  U+3002, U+FF0C, U+FF0E, U+FE50-U+FE52, U+FF61, U+FF64) at any line end,
  `allow-end` the same only where the line does not fit without hanging it,
  before justification. At most the one character at each edge hangs. The
  line breaker does not measure a hangable mark at a line's edge (the line
  index's edge columns, which take the mark's whole advance in place of the
  `text-spacing-trim` change there); after the break a mark that hangs keeps
  its glyph and loses its advance -- drawn outside the line's visual left or
  right edge, into the indent, padding or margin -- and the line is aligned
  and justified without it. `text-spacing-trim` trims first, so a trimmed
  mark hangs trimmed. Not done: inline padding or borders between the mark
  and the edge do not stop it hanging; intrinsic sizes still measure it.

  **Thai, Lao, Khmer and Myanmar break between dictionary words (B14, UAX
  #14 SA, css-text-3 5.1).** A run is a maximal sequence of one script's
  UAX #14 SA characters (Thai U+0E01-U+0E3A, U+0E40-U+0E4E; Lao
  U+0E81-U+0ECF, U+0EDC-U+0EDF; Khmer U+1780-U+17D3, U+17D7, U+17DC,
  U+17DD; Myanmar U+1000-U+103F, U+1050-U+108F, U+109A-U+109F,
  U+A9E0-U+A9EF, U+A9FA-U+A9FE, U+AA60-U+AA7F). It is split as ICU's
  dictionary break engines split it (dictbe.cpp, release 76, ported as it is,
  so a run breaks where `Intl.Segmenter` does): at each position the words
  that start there, the longest one two more words follow, else the shortest
  one another follows, else the longest; a word under three characters
  followed by text no word starts, or text no word covers, runs on to a
  plausible word start (an end letter, then a begin letter a word starts at);
  a word never stops before a combining mark; a run of four characters or
  fewer (Thai) or under four (the others) is not divided; Thai's PAIYANNOI
  and MAIYAMOK join the word before. THEN NO BOUNDARY SPLITS AN ORTHOGRAPHIC
  SYLLABLE (css-text-3 5.5), where ICU's would: none before a combining mark;
  in Thai and Lao none before a following vowel (ะ า ำ ๅ, ະ າ ຳ) or the
  repetition mark (ๆ, ໆ) or after a leading vowel (เ-ไ, ເ-ໄ); in Khmer none
  after the coeng; in Myanmar none after the virama nor before a consonant
  an asat or the virama follows (ICU breaks `မြ|န်မာ` and `ကမ္|ဘာ`). Each
  boundary is a break opportunity where UAX #14 had none, kept under
  `word-break: keep-all` (5.2) and never where the character's white space
  does not wrap. Thai's word list is BUILT IN (ICU's `thaidict.txt`,
  `nome.segthai`, in every build, slim and WebAssembly included); Lao,
  Khmer and Myanmar are segmented by a REGISTERED word list (5.3
  "Segmentation dictionaries"), and without one their runs break only where
  UAX #14 or `overflow-wrap` lets them. Where the fit relaxes `keep-all`
  (5.4, for a line index built under `keep-all`; the production text pass
  builds none, its `keep-all` keeping its prohibitions as D1170 says), the
  rescan reads the same index, so the dictionary's and a ruby column's
  opportunities and the per-element controls survive it.

  **CSS font controls select shaping plans (D1171).** Kin applies face
  feature descriptors, inherited `font-variant-*`/`font-kerning`, tracking
  suppression, then `font-feature-settings`. Four-ASCII tags are case-sensitive;
  repeated tags use the last value and alternate indices remain integers.
  Canonical effective maps, synthesis decisions and explicit low-level controls
  participate in run/cache boundaries. Numeric, caps, ligature, position and
  East Asian controls select GSUB/GPOS features; the `font` and `font-variant`
  shorthands reset their specified subproperties. A font with only legacy
  version-0 kern format 0/2 uses it when the resolved GPOS kern plan is empty.
  Native caps availability precedes full case-mapping synthesis; caseless
  characters retain size and combining graphemes stay together. A positional
  feature lacking coverage for a contiguous run triggers whole-run synthesis.
  Synthetic caps use three quarters of the em, positions two thirds with
  subscript +one fifth/superscript -one third em baseline shifts, composed
  when needed; source line metrics are retained. Expanded glyph clusters carry
  one logical ActualText span. Optional metadata relocates with paragraph
  replay; default text keeps its existing path. Named stylistic registries,
  variable axes and Apple/AAT kerning remain outside this slice. Native hosts
  perform I/O only. See `docs/research/css-font-controls.md`.

  **Shaping is per PARAGRAPH, not per line.** A line breaker that reshaped
  each candidate line would shape the same text once per break it tried, which
  is the single most expensive thing a text engine can do; and it would be
  wrong as well as slow, because a shaped run is not the concatenation of its
  halves -- a kern, a ligature or a joining form spans the boundary. So the
  paragraph is shaped once and a line takes a SLICE of the result. The
  boundaries where that is not allowed are marked: HarfBuzz calls them
  `unsafe-to-break`, nome carries the same flag per glyph, and a line breaker
  that lands on one reshapes that stretch rather than slicing it. See
  `test/shape/README.md`.

  **Bidi resolves per paragraph too, and reorders per line.** UAX #9 runs over
  each P1 paragraph of an inline formatting context's gathered text -- LF, and
  so `<br>`, is class B, an atomic inline's U+FFFC is ON -- BEFORE it is shaped
  or broken. The higher-level protocol (HL1) is CSS's: the paragraph's level
  is its `direction`, `unicode-bidi: plaintext` on the paragraph asks P2/P3
  per paragraph instead, and `bidi-override` (or `isolate-override`) on it
  forces every character outside an inline's own controls to that
  direction. An INLINE's `unicode-bidi` enters as the explicit controls of
  css-writing-modes-3 §2.4.2 (LRE/RLE, LRI/RLI, LRO/RLO, both for
  `isolate-override`, FSI for `plaintext`, closed by PDF/PDI; `normal`, and
  so `direction` alone, adds nothing), inserted where a character's chain of
  inlines differs from the one before into a VIRTUAL copy of the text whose
  levels are mapped back -- the text and its clusters are never edited. A
  paragraph separator closes every open control and the next character
  reopens it. Isolate controls are not removed by X9, so their level stands
  between the characters either side when a line is reordered. Lines break in
  LOGICAL order. A run at an odd level is shaped right to left, which its
  GSUB and GPOS expect, and stored back in logical order, so the paragraph
  still slices by character. Each line is then reordered (L2) over the glyphs
  it DRAWS -- `[start, visible end)`, each glyph at its cluster's level -- so
  L1's line-end clause holds without a pass of its own and a ligature moves
  as one. L4 mirrors paired brackets only (`Bidi_Paired_Bracket` is
  `Bidi_Mirroring_Glyph` for every one of them); other mirrored characters
  wait on `BidiMirroring.txt`. Justification numbers a line's separators, and
  a box's extent and an atomic inline's place are measured, in VISUAL order;
  a stretched line is as wide as it is stretched to, from either edge. A
  reorder can put a character that is not a box's own between two that are,
  in visual order, without moving it out of the box's own logical run -- so a
  text decoration's stroke and a link's rectangle are drawn once PER
  VISUALLY CONTIGUOUS PIECE of the box's glyphs, not once across the gap.

  **A shaping run is one face, one direction and one SCRIPT.** Script runs are
  itemized once per paragraph, after `text-transform`, by Blink's
  ScriptRunIterator (Common and Inherited take their neighbour's script,
  paired brackets their opener's), and a run the shaper sees ends at the
  first of a face, a level-parity or a script boundary. Each run is shaped
  with ITS script's OpenType tag (`sc-ot-tag`: the ISO 15924 name lower-cased,
  `DFLT` for Common), so Arabic reaches the joining shaper as `arab` and
  Common digits in a Hebrew run are shaped as `hebr`. Joining sees only its
  own run: a joiner whose level or face differs from its neighbour's ends the
  run, and context across a run's edge is not carried (parked).

  **Indic syllables.** The nine Indic scripts (Devanagari, Bengali,
  Gurmukhi, Gujarati, Oriya, Tamil, Telugu, Kannada, Malayalam) take
  HarfBuzz's Indic shaper when the face's GSUB names the script's `*2` tag
  (`dev2`, `gjr2`, `mlm2`...) or its older tag (then old-specification
  rules: the first post-base halant moves after the last consonant, and
  would-substitute probes may use context), or names nothing at all; a face
  with only `DFLT` or `latn` shapes the run with the default shaper. Each
  character has a category and a position generated from Unicode's
  Indic_Syllabic_Category and Indic_Positional_Category, with HarfBuzz's
  overrides and per-script matra positions, by HarfBuzz's rules
  (`kin/intable.kin`, `bb tables`); the categories divide the run into
  syllables by HarfBuzz's grammar, longest match first. Before any of the
  basic features runs, the face is asked which consonants take below-base,
  post-base and pre-base forms (would `blwf`, `vatu`, `pstf` or `pref`
  substitute the consonant and the virama, in either order) and whether a
  syllable forms a reph (Ra + halant, Ra + halant + ZWJ in Telugu, an
  encoded repha in Malayalam); a broken syllable takes the face's dotted
  circle; the syllable's base is chosen and its glyphs sorted by position,
  merging the clusters of what moved after the base. Then `nukt`, `akhn`,
  `rphf`, `rkrf`, `pref`, `blwf`, `abvf`, `half`, `pstf`, `vatu` and `cjct`
  apply in separate stages, each per syllable, with the masks the
  reordering gave. Final reordering moves a pre-base matra after the last
  standalone halant, the reph to its script's position (after the main
  consonant in Oriya and Malayalam, after the subjoined forms in Bengali,
  before them in Gurmukhi, before the post-base forms in Devanagari and
  Gujarati, at the end in Tamil, Telugu and Kannada) and a formed pre-base
  consonant before the base, and gives a left matra at the start of a word
  `init`. Then `init pres abvs blws psts haln` apply per syllable, in
  lookup order with the common features over the run. A feature HarfBuzz
  applies per syllable matches forward only inside the syllable and sees
  the syllables before it as backtrack. A split vowel sign decomposes
  whenever the face has both pieces. The paragraph keeps source
  clusters and unsafe line boundaries. PDF `ActualText` carries the logical
  source when the glyph run needs a cluster-level mapping.
  [Devanagari](https://learn.microsoft.com/en-us/typography/script-development/devanagari),
  [Bengali](https://learn.microsoft.com/en-us/typography/script-development/bengali),
  [Tamil](https://learn.microsoft.com/en-us/typography/script-development/tamil).

  **Khmer, Myanmar, Thai and Lao** take HarfBuzz's shapers for them. Khmer
  (always): syllables by HarfBuzz's Khmer grammar, the five split vowels
  split, a Coeng+Ro moved before the base as `pref` (what follows it
  `cfar`), a left vowel piece to the syllable's start, then `locl ccmp pref
  blwf abvf pstf cfar` together per syllable and `pres abvs blws psts clig`
  over the run; `liga` is off. Myanmar (when the face names `mym2`; a face
  with only `mymr` gets the default shaper): a kinzi after the base, medial
  Ra and left vowels before it, below marks in their place, sorted with the
  clusters of each move merged, then `rphf`, `pref`, `blwf`, `pstf` per
  syllable and the presentation features over the run, marks zeroed before
  GPOS. Thai and Lao (always): SARA AM becomes NIKHAHIT and SARA AA, the
  NIKHAHIT moved back over the above-base marks before it, and what it
  crossed shares one cluster with the grapheme before; the PUA fallback
  for a face with no Thai GSUB is not done.
  [Khmer](https://learn.microsoft.com/en-us/typography/script-development/khmer),
  [Myanmar](https://learn.microsoft.com/en-us/typography/script-development/myanmar).

  **Vowel constraints.** In the Indic and USE shapers an independent vowel
  followed by a sign that together spell another vowel (Microsoft's
  `IndicShapingInvalidCluster.txt`, HarfBuzz's `gen-vowel-constraints.py`
  rules) gets the dotted circle before its last character.

  **Lookups match through their flags** in every format: a contextual or
  chaining rule (glyph, class or coverage) walks past the glyphs its flags
  ignore -- base glyphs, ligatures, marks, marks of another attachment class,
  marks outside its mark filtering set -- and positioning also walks past
  default-ignorable characters, as HarfBuzz's matchers do.

  **The Universal Shaping Engine** takes the scripts HarfBuzz gives it
  (`hb_ot_shaper_categorize`: Javanese, Balinese, Sinhala, Tibetan, Cham and
  the other Brahmic, Southeast Asian and joining scripts without a shaper of
  their own, and an Indic script whose face names the `dev3`-style tag), when
  the face's GSUB names the script itself -- a face with only `DFLT` or
  `latn` shapes it with the default shaper, as HarfBuzz does. Each character
  has a USE category, generated from Unicode's Indic_Syllabic_Category and
  Indic_Positional_Category with Microsoft's override files by HarfBuzz's
  rules (`kin/ustable.kin`, `bb tables`). Normalization decomposes without
  short-circuiting and recomposes only a mark onto a non-mark, so a split
  vowel sign stays split. The categories divide the run into clusters by the
  specification's grammar, longest match first. Each cluster is shaped
  alone: `locl ccmp nukt akhn`, `rphf` on its first glyphs (a substituted one
  becomes a repha), `pref` (a substituted one reorders as a pre-base vowel),
  then `rkrf abvf blwf half pstf vatu cjct`. A broken cluster then takes the
  face's dotted circle after any repha, a repha moves before the first
  post-base glyph, and pre-base vowels and modifiers move to the cluster's
  start or after its last halant. Over the whole run the topographical forms
  follow -- clusters joined in sequence, or the joining machine for a script
  that joins like Arabic -- and then `abvs blws haln pres psts` with the
  common and requested features. Mark advances are zeroed before GPOS.
  Inside a cluster every boundary is unsafe to break.
  [USE](https://learn.microsoft.com/en-us/typography/script-development/use).

  **A run forced right to left keeps its shaper.** A left-to-right script at
  an odd level (`bidi-override`, `<bdo>`) is shaped left to right with its
  graphemes reversed (HarfBuzz's `hb_ensure_native_direction`), and the Indic,
  USE, Khmer and Myanmar shapers receive that reversed text rather than
  giving way to the default shaper.

  **`lang` selects the OpenType language system.** A run also ends where the
  content language of its characters changes (each inline's nearest HTML
  `lang`), in HTML and in SVG text alike (an inline SVG root inherits its
  HTML ancestors' `lang`). The tag is read as HarfBuzz's
  `hb_ot_tags_from_script_and_language` reads it (`ut-language-key`): a
  private-use `-x-hbotXXXX` or `-x-hbot-` plus eight hex digits names the
  language system itself; else HarfBuzz's multi-subtag rules, generated from
  its tag table in its order (`zh-HK` selects `ZHH `, `zh-MO` `ZHTM ` then
  `ZHH `, `el-polyton` `PGR `, `art-lojban` `JBO `); else the primary subtag
  -- or a three-letter extended language subtag -- through the same table
  (`kin/lttable.kin`, `bb tables`). The tags are tried in order, at most
  three, before the script's default language system: `mr` selects `MAR `,
  `ur` `URD `, and a three-letter subtag the table does not name its own
  letters upper-cased unless the table blocks it. `bb shape` holds 37,419
  tags against HarfBuzz's own answers. Not read: `-x-hbsc` (the script
  comes from the text), and a `-hbot` tag or first subtag whose first byte
  is a lower-case letter or not printable ASCII (no registered tag is one),
  which selects the default.

  **Normalization comes first and it is not optional.** HarfBuzz normalizes a
  buffer before it applies a single lookup, so `e` followed by U+0301 shapes as
  the one glyph `eacute`; a shaper that skipped it would disagree with every
  other engine on any text with a combining mark. The same operation is what
  CSS means by matching an identifier or a `font-family` name, and what a
  search over the document tree needs to compare strings a reader considers
  equal. See D293 — it was found by starting the shaper, not by reading a
  specification.
* **Layout** — block and inline flow, floats, absolute and fixed positioning,
  flexbox, grid, tables, multi-column. The model is LayoutNG's: a pure
  `layout(node, constraint-space, break-token) → fragment`, whose immutability
  is what makes the IR, the determinism and the fork/join decomposition of §6
  the same fact rather than three. `ALGORITHMS.md` §0.

  **Tables have their own grid layout (D1127).** The repaired box tree supplies
  the wrapper, captions and anonymous table objects (CSS 2.1 §17.2.1 and
  CSS Tables 3's box model). An anonymous cell is a block container like any
  other: its children are grouped by CSS 2.1 §9.2.1.1, so a misparented run
  of an inline and a block (the white space before a `display: grid` row in
  a row group) holds the inline in an anonymous block (D2065). Captions take their `caption-side`; the wrapper's
  width is the grid's border-box width and its margins surround both.
  Production column sizing calls the fixed and automatic algorithms of
  §17.5.2 (D322/D323), from intrinsic cell widths, spans and column widths.
  FIXED MODE (D2080, css-tables-3 §3.5.1) is `table-layout: fixed` with a
  specified width that is not `auto` or `max-content` -- a length, a
  percentage, `min-content`, `fit-content` (the table as wide as its
  `auto` width, its columns laid out fixed in it) or `fit-content()`; any
  other table is laid out automatically, an `auto` one whose width a flex
  line or a grid area gives it and one with only a `min-width` among them
  (CSS 2.1 §17.5.2.1 lets a UA lay an `auto` block-level table out fixed;
  css-tables-3 does not; `tl-fixed-mode`).
  Percentage columns use the assignable inner width after border spacing;
  integer remainders follow those modules. Row minima, rowspans and cell
  top/middle/bottom/baseline alignment follow §17.5.3. Separate borders retain
  spacing at both ends; collapsed edges share §17.6.2.1's winning width,
  style and colour, including hidden suppression and direction ties. Painting
  orders table, column groups, columns, row groups, rows, cells, then borders
  (§17.5.1); row/column backgrounds are clipped to cells. Empty separate cells
  honour `empty-cells`. An authored table height is a minimum; surplus is
  shared equally between rows with start-side integer remainders (D1129;
  §17.5.3 leaves its distribution unspecified) -- the body rows where there
  are any, a header or footer row keeping its content's height (D1639) --
  and among them the AUTO-HEIGHT rows where there are any, a row with a
  height of its own (its `height`, or a cell it alone holds with one) keeping
  it (D1648, css-tables-3 §3.10.5's second case; with none, every row takes
  an equal share, its third). A cell's `height` is a minimum: its row is at
  least what the cell's lines and children need (§17.5.3). A row's percentage
  `height` is resolved against the table's height less its two outer
  spacings (D1662, css-tables-3 §3.10.5; its row group has no height): no
  part of its minimum (§3.10.1), it is the row's reference size and makes it
  a row with a height of its own; where the reference sizes outgrow the
  table each such row takes its base and its part of the gap (§3.10.5's
  weighted mean). A table's own percentage `height` resolves against its
  wrapper's containing block (D1663, §2.2.1, CSS 2.1 §9.2.1.1), its
  captions' against the wrapper's. The height a table is laid out to is its
  `height` lowered to its `max-height` and then raised to its `min-height`
  (D1673, css-tables-3 §3.10.1, CSS 2.1 §10.7's order; an `auto` one is its
  rows', which a maximum does not cut). A collapsed row is removed
  (D1394). `docs/research/tables.md` records bounds and comparisons.

  **A cell's measures (D1930, D1931; css-tables-3 3.8.2; owner decision
  2026-12-28).** In automatic layout a cell's outer min-content width is
  `max(min-width, min-content width)` adjusted by the cell intrinsic
  offsets -- its content and its `min-width`, NOT its `width`: CSS 2.1
  17.5.2.2's "W is the minimum cell width" is dropped, so a table narrower
  than its cells' widths squeezes them to it (as local headless Chrome
  does). Its outer max-content width is, in a constrained column (a length
  `width`), `max(min-width, width, min-content width)`, and otherwise
  `max(min-width, width, min-content width, min(max-width, max-content
  width))` (a percentage `width` is 0 there, a percentage `max-width`
  infinite, a percentage `min-width` nought). A cell's intrinsic row is its
  content's: its own definite `width` is not written as it (`in-fill-pre`).
  Every length is taken as an outer width by `box-sizing` (the
  offsets-adjusted value): a `content-box` one plus the cell's horizontal
  padding and border (in the collapsing model its used, half, borders), a
  `border-box` one as it is, never below those edges; in fixed layout too.
  A percentage cell width ignores the edges (3.5.1), and a column's or
  column group's `width` is its own whatever its `box-sizing`. The boxes'
  `box-sizing: border-box` mark is bit 65536 of the box-sizing cell, never
  cleared (`bm-is-border-box`). CSS 2.1's reading stays only in
  `ta-columns`/`ta-layout`, which MathML's `mtable` uses. A table with no
  definite `width` contributes its columns' sums to its ancestors' intrinsic
  sizes (css-tables-3 3.9.1: min-content the columns' minima, max-content
  their maxima, with spacing and the table's edges; `tl-intrinsic`), not
  its widest cell, which left a float around two 150px cells 150px wide.
  A page window holding some rows of a table whose every column has a
  declared length `width` (`pl-declared`) compares the frame rows'
  summary with its own but for the columns' minima, which body content
  raises now; the minima reach the column widths only for a SQUEEZED table
  (laid out below its max-content width, `tl-squeezed`), and such a window
  declines after its layout.

  **A spanning cell's width (D1442; css-tables-3 3.8.3, 3.9.3, 3.9.3.2).**
  In automatic layout a cell spanning N columns is taken after every cell
  spanning fewer, against the columns as those left them, and each column
  keeps the largest of what the cells spanning N give it. 3.8.3's formulas
  for that share are disowned by the draft's own EDITORIAL note ("wrong ...
  it should refer to the rules for distributing excess width to columns for
  intrinsic width calculation"), so nome follows the note: the cell's outer
  min-content (and, separately, max-content) width, less the
  `border-spacing` between the columns it spans, is distributed over them
  exactly as the table's assignable width is distributed over all its
  columns -- 3.9.3's min-content, min-content-percentage,
  min-content-specified and max-content guesses with the cell's width as
  the assignable width (a percent column's guess is its percentage of that
  width), linear between the two guesses that bound it, and past the
  max-content guess 3.9.3.2's priorities: unconstrained columns with an
  originating cell, 0% and non-zero max-content first (in proportion to
  max-content), then those with zero max-content (equally), then
  constrained ones (by max-content), then percent ones (by percentage),
  then every column with an originating cell, then every column. The
  result raises the columns' min-content (or max-content) widths; a
  width-specified column takes a spanning cell's excess only when no auto
  column can. Where 3.9.3.2 says the two invocations differ "slightly"
  without saying how, nome makes them the same. The table's own excess
  takes the same priorities, an originating cell included. A cell whose
  `width` is a length (its column is constrained) contributes
  `max(width, min-content width)` to its column's max-content width, not its
  content's longest line (3.8.2); its min-content contribution keeps CSS
  2.1's `max(width, MCW)`, where 3.8.2 leaves `width` out (parked).

  **A collapsed column (D1438; css-tables-3 3.11 and 5.4, CSS 2.1 17.5.5).**
  A column is not a visible track when its `<col>` or the `<colgroup>` it is
  in is `visibility: collapse` -- a `visible` column in a collapsed group
  included (3.11 asks the track and its group). The columns are sized with
  every track visible ("the suppression ... does not otherwise affect the
  layout of the table"; rows and their heights too); then each collapsed
  column and one horizontal `border-spacing` leave the table's width (3.11
  counts spacing by visible tracks), the boxes after it move up, a cell
  spanning only collapsed columns is not drawn (it still sized its row), and a
  cell spanning a collapsed column and a visible one is as wide as its
  visible columns and their spacing, its content laid out as wide as all of
  them and clipped to its box along the table's inline axis (5.4.1; the
  clip is the padding box, the overflow clip nome has, where 5.4.1 names the
  border box -- content never reaches the border). A collapsed column's own
  box is zero wide, so its background is not drawn. Where css-tables-3 is
  silent nome keeps CSS 2.1: a table whose `width` is a length still loses
  the collapsed columns (the width is recomputed without them, as for an
  automatic one), and in the collapsing border model (D1442) a collapsed
  column's two grid lines are one line, whose edge is resolved from the
  parts on either side of it as though the column were not there -- a part
  wholly in collapsed columns takes no part and a row boundary across one is
  no edge. A cell spanning a collapsed ROW (B24) and a visible one is clipped
  to its box along the block axis the same way (5.4.1, D1442).

  **A table in a vertical writing mode (D1434)** is laid out in its own mode
  (css-tables-3 lays out the grid in the table's writing mode). The grid's
  lines are taken in the table's logical frame from the physical
  placements and every painted segment is turned back, so row, column and
  group backgrounds are clipped to the cells' turned boxes and a collapsed
  edge's candidates are read from the physical side the table's mode and
  direction name (`te-physical`: in `vertical-rl` a row's block-start border
  is its `border-right`, and an `rtl` vertical table's inline start is its
  bottom). The same-style tie-break of §17.6.2.1 is applied in that logical
  frame -- the block-start and inline-start candidate wins, which is CSS 2.1's
  `top` and `left` (`right` in `rtl`) in a horizontal table. A table whose
  mode is perpendicular to its parent's is an orthogonal flow root whose root
  box is its anonymous wrapper (css-tables-3 2.2.1; css-writing-modes-4 7.3).
  `direction` does not apply to rows, row groups, columns and column groups
  (css-writing-modes-4 2.1): they take the table's used direction, which is
  `ltr` under a vertical `text-orientation: upright`.

  **Percentage heights in cells (D1434, css-tables-3 3.10.2/3.10.3).** A
  cell's in-flow child with a percentage height, in a cell whose height is
  not a length, is `auto` when it is replaced or its `overflow` is
  `visible`, `clip` or `hidden`, and 0px (so its `min-height`) when it is a
  scroll container; against a cell whose height is a length it resolves. Appended
  model metadata is not a box row: pagination bounds margin-safety checks by
  the actual box-tree count, preserving the existing bounded measurement path.
  Column fragments walk their own table; collapsed edges collect candidate
  objects once per grid, preserving source indices and order (D1129).

  **The break token is both an argument and a field of the answer**, which is
  how this stays a function rather than a coroutine: a fragment carries the
  *outgoing* token, and producing the next fragment of the same node means
  calling `layout` again with it. Nothing resumes; the second call is as pure
  as the first.

  **And the token is a path and not one index.** A fragment that stopped inside
  its third child has two things to say — that it stopped at the third, and
  where inside the third to carry on — so *every* fragment carries its own
  outgoing token and a caller resuming a subtree passes all of them at once,
  one per box. One index would confine breaks to the children of the box layout
  was asked about, and css-break-3 §3.1.1's `breaks are only allowed between
  siblings` does not say that: it says which *boundaries* are class A breaks,
  not how deep in the tree one may be taken. A box that may not be cut says so
  with `break-inside`, which is a property and not a depth.
  **What a box's cell indexes is the box's own algorithm's**: a block
  container's is a child index (a paragraph's a line index), and a grid's is a
  **row index** — the first row of the next fragment's window — not a child
  index, since a grid breaks between rows and an item is not a row. A table's
  is likewise the first row of its next window in header/body/footer grid
  order (D1128); it is never a child index, since one row group can hold many
  rows. Rowspans connect their crossed rows into one band (D1128); a single
  row no page holds is split (D1296), and so is a grid row or a one-line flex
  row -- since D1574 also one a fresh page holds whose items break inside the
  room (§2.2.1, owner decision 2026-12-09), and since D1577 a table row or
  band too (D1128 had kept a table row a fresh page holds atomic), and since
  D1581 a table row whose height is its own -- its `height`, or a cell's
  definite `height` outlasting its content -- breaks in that slack on a page,
  the table's consumed cell carrying the row's rest to the continuation, whose
  row is at least that tall and does not take its `height` again, and a band of
  spanned grid rows a fresh page holds whose items break, and since D1587 a
  one-line flex row or a grid row whose height is its own -- the row's
  `height` or `min-height`, a length track, or what a definite grid height
  stretches it to -- or a band of spanned grid rows whose items all fit, where
  every item fits or breaks legally, breaks in that slack too (the
  continuation carrying its progress into the row. A grid carries the row
  offset separately from the box's consumed block size (D1787).
  Earlier fragments' content-box sizes count toward the grid's specified
  height or minimum height (CSS Grid 2 §13, CSS Break 3 §5.3). The grid
  continues through any remaining space after its rows, then finishes
  with its block-end edge (D1787, D1788). Its items are
  parallel flows (css-break-3 §2.1), each resumed from its own token, and the
  container's token is `bl-split-base` plus the row (or line) it stopped
  inside. An item that finished on an earlier page continues past its end,
  empty, stretched to the row; a cell whose lines are its own draws on each
  fragment only the lines that fragment holds (D1351). A table's own block-start border, padding and outer `border-spacing` are on its first fragment and its block-end ones on its last (`box-decoration-break: slice`, the initial value, css-break-3 5.4; `clone` repeats them on every fragment, as before D1402); a fragment that does not finish the table keeps no room back for them -- except that a repeated header keeps the block-start edges and spacing on every fragment, and a repeated footer the block-end ones (css-tables-3 6.2: "user agents must leave room and if needed render the table top border"; D1420). A repeated frame that itself takes the entire page is laid out once in source row order, so the body and footer can continue on later fragments (D1788, CSS Break 3 §4.4 and CSS Tables 3 §6.2). A collapsed-border table's borders are sliced at each cut too (D1582): the table's own block-start border is drawn on its first fragment only and its block-end one on its last (a repeated header or footer keeps it), and a row broken at the cut draws no cell border there; a cut between rows is one edge of the whole grid, resolved once (CSS 2.1 17.6.2.1 over the earlier row's cells and the later row's), each fragment drawing its own half -- the start half at the foot of the earlier, the end half at the head of the later (D1592, `tp-whole-at`; local headless Chrome the same). A spanned band no page holds is split the same
  way (D1350, css-tables-3/css-grid-2 §12 fragmentation): the row the room
  ends in fills it and is the fragment's last, the rows wholly below it are
  left unstarted, every cell or item placed in a row up to it is laid out
  against what is left below its row's top, and the token is `bl-split-base`
  plus that row; on the continuation a cell or item that starts above its
  first row but spans into it is placed in that row with what is left of its
  span, and it and that row's own cells resume from their tokens and size the
  band's rows again (a table shares a spanning cell's excess equally). A
  grid's band keeps its unfragmented rows instead (css-grid-2 13; D1539):
  the split records in the grid's consumed cell (below nought) how far into
  the cut row's unfragmented size the fragments reached, and the
  continuation sizes the rows unfragmented and takes what is left of the cut
  row and the band's later rows from them, as Chrome. A band a fresh page holds stays
  atomic. A line of a multi-line flex row no page holds splits the same way
  inside the line window, at the window's top or below the lines that fit,
  the lines after it following its part (D1350). The first header/footer groups reserve their complete frame on
  every page and repeat; additional groups remain ordinary rows (D1129,
  CSS 2.1 §17.2 and D325). Header/footer-only tables complete once. Captions
  occur once before/after the whole grid, unless `-nome-caption-page`
  repeats them (§12.2). Collapsed-border conflicts are
  resolved between the rows actually adjacent in each printed fragment.
  Repeated nested text reuses its first-copy paragraph window; later copies
  are layout artifacts and do not duplicate logical content or link OBJRs.
  Effective cell spans and TH scope are emitted as Table structure attributes.
  Row-level orphans/widows do not apply. A grid may
  have more rows than items, so nothing may read a grid's cell as a child
  count (D1000). A wrapping flex row's is a **line index** the same way —
  the first flex line of the next fragment's window (D1002). A **multicol
  container's** is a child index like a block container's (D1004, D1005): the
  child its next fragment starts at, with that child's own cell (a paragraph's
  line) where its last column stopped inside it (D1014). Within one call the
  container's columns hand each other the same path through a **token
  overlay** -- the arena is written and every write undone before the call
  returns (D1013) -- so the token stays an argument and an answer.

  **Immutability is affordable because layout is bottom-up.** A parent's size
  depends on its children's, so every child is complete before its parent
  exists — which means a fragment's fields can all be final at the moment it
  is made, and no part of the engine needs to reach back into one. It is a
  property of the evaluation order, not a discipline imposed on top of it.
**Footnote preparation (D1139).** GCPM 3 §2.6–2.7's
`::footnote-call` and `::footnote-marker` have distinct selector identities,
cascade slots and originating-element inheritance. A kin footnote record holds
the source index, source owner, call anchor, body root, policy, display mode,
generated number and the paragraph/line assigned after shaping. Rebinding a
line during a pagination retry cannot allocate or renumber a record. These
records and selector cascades prepare production integration; they do not yet
remove a body from flow. Collection must stay inactive until separate body
layout, reservation and painting are connected together (D1138).

**Production block/auto footnotes (D1140).** In ordinary main flow, computed
`float: footnote` generates a styled call in the source position and an inside
marker at the beginning of a separate body context. The implicit counter has
document scope only when footnotes are active; authored document resets and
increments apply to both call and marker. Source indices and numbers are
assigned once, before pagination. Shaping binds calls to actual line indices;
retrying page reservations cannot recollect or renumber a body.

The body uses the page-area width. Its measured cost participates in the
monotone prefix fitter alongside the main flow's shaped line ends. The default
area limit is half the page height (D674); a deferred body remains queued in
source order. Auto-height bodies fragment with their own break-token path.
Pending bodies can create note-only final pages, where the default area cap is
removed but the physical page still bounds each fragment. Every accepted page
consumes ordinary content or note content. Definite-height note boxes retain
their authored height and can overflow; they are never silently omitted.

Accepted bodies become ordinary kin fragment placements, using the existing
painting, image, link and tagged-ownership paths. They retain the source owner
while their visual order changes. Page-margin boxes remain outside the
footnote reservation. Documents without footnotes retain the ordinary
projection and pagination path.

This milestone integrates block display and auto policy at a definite area
width, including a different first-page height. D1141 adds the policies below;
D1143 adds inline/compact display below.
D1142 adds the area styles and explicit limits below. D1144 adds named-page
and physical first/later width variation below.

**Where a call can be (D1419).** GCPM 3 §2.2 says only that the footnote
element `is removed from the flow`; it names no context, so this is nome's
policy. A call inside an atomic inline (inline-block, inline-table,
inline-flex, inline-grid, however deeply nested) is a note: its page is the
page of the main-flow line the outermost atomic sits on, and that line is
what the fitter, `line` and `block` see. Calls in table cells and flex or
grid items were already notes (their lines are main-flow lines). Three
contexts stay in place, visible where they stand: an element inside another
note (the inner one is part of the outer body), one inside an absolutely or
fixed positioned box (that box is not in the paginated flow, so no page owns
the call; the element keeps the independent inline context every
`float: footnote` element gets), and one inside a running element
(css-gcpm-3 §1.2: the element is copied into every page's margin box, and a
note per copy would repeat; the copy's `float` is its initial value, so it
is ordinary inline content there). An element left in place is not a
footnote: it generates no call or marker and does not increment the
`footnote` counter.

**Page-scoped footnote numbers (D1419).** When a page context's
`counter-reset` names `footnote` (§2.5.2, `the footnote counter may be reset
on each page`), the number a note's `::footnote-call` and
`::footnote-marker` show for `counter(footnote)` or `counters(footnote, …)`
is written by the projection, as a page reference is (SPEC 2.2.1): the
generated-content pass leaves a placeholder for those items, and each round
writes them from the previous round's pages. §2.5.2 also says the value
`should depend on the position of the footnote element in the document
tree, not where it is eventually placed`, so the page that decides a number
is the page its CALL was accepted on; a body deferred to a later page keeps
its call's number. Walking the notes in document order, a call on a later
page whose pages since the previous call include a reset starts again at the
last such reset's value; otherwise the count continues (an element's own
reset or set of `footnote` between two notes still takes effect); then the
note's own increment (`counter-increment: footnote N`, else 1) is added.
Round 0 has no pages and numbers through the document, which is what a
document whose notes are all on its first page reads from the start. Other
uses of `counter(footnote)` keep the document's value. nome's UA sheet does
not carry Appendix B's `@page { counter-reset: footnote }`: numbering
through the document is the default, and an author asks for pages.

**Footnote policy (D1141).** A fitting body forces no break. If an unaccepted
body's call is on the candidate page, `line` retreats to the start of its call
line, earlier where the containing paragraph's widows/orphans require it;
`block` retreats before the paragraph. A continued paragraph considers the
unprinted suffix and its actual line window. Auto may defer the body while
leaving its call on the current page. Already-called queued bodies do not
force a new policy break on a later page.

Both the reservation count and the policy room can only decrease during a
candidate-page retry. In particular, removing a reservation because orphan
backtracking removed its call cannot subsequently restore that call without
the body. Policy never expands an earlier cut. An impossible retreat before
all content on an empty page relaxes for progress; oversized content remains
visible under the fragmentation overflow rules.

**Footnote area context (D1142).** `@footnote` is a direct child of `@page`,
with its own identity and physical page-selector cascade; it does not consume
one of the sixteen margin-box slots. The horizontal production scope supports
a definite uniform width, margins, padding, borders, background colour and
`max-height` (including percentage/calc, none and border-box sizing). Its bottom
margin edge touches the page-area foot. The area's edges are charged once,
only when bodies are selected, and source bodies retain their own CSS widths
and margins. Area decoration precedes source painting and is a tagged artifact;
margin boxes still follow source painting. No selected body generates no area.

A continuing body ends the accepted reservation prefix. An anchor located
above the area still belongs to its physical page; it is distinct from an
absent anchor. When a pending strict paragraph cannot share the current cap
with already-called queued bodies, a note-only middle page can advance that
queue while preserving the main token. All note-only pages, including an empty
first main fragment, ignore the author/UA cap and use the physical page bound.
This is a one-way page-plan change, not an expanding main-flow retry. No body
can precede its call. D1144 adds named physical page widths below. General
subtree effects outside the supported area styles remain later work.
D1143 adds page-local area widths below.

**Shared footer paragraphs (D1143).** Inline bodies share an ordinary area
paragraph; a block body interrupts it. Compact uses inline formatting, with
ordinary line breaking supplying the UA's fitting choice. Prefix costs come
from the combined paragraph rather than summing independent body heights.
Each candidate uses its actual page-local `@footnote` content width.

Continuation carries accepted processed-character counts by stable source
node, after whitespace/case processing and bidi classification; a later width
rebreaks the logical suffix. Candidate measurements never advance the cursor.
Discarded break whitespace and childless forced-break objects advance only
with accepted lines. Begin/complete source flags retain sliced box edges.
These are pagination-local values, rebuilt in each projection round.

Source inline backgrounds and borders follow shaped visual pieces. Accepted
footer tapes retain original tagged owners, resolved images and link geometry;
area decoration remains an artifact. The shared footer paints after the main
document canvas and before page-margin boxes. Exact first accepted source
anchors supply destinations and page-reference overrides; detached generated
nodes cannot stand in for a source target by numeric node order. The ordinary
text-pass entry points and documents without footnotes retain their path.

**Footnote page frames (D1144).** In the horizontal production footnote path,
`page` values resolve through ordinary flow ancestors. Different start/end
page names force class-A boundaries while preserving stricter authored breaks.
Names use decoded, case-sensitive CSS identifiers. Each accepted physical page
retains its type and six geometry cells; first/left/right selectors, named
`@footnote` styles, margin boxes and page-counter contexts read that frame.
A note-only middle page uses the pending main flow's name, while final note-only
pages retain the last accepted type.

Body measurement uses each actual area content width. A width change rebreaks
the unaccepted source-character suffix, including block bodies, rather than
resuming a line index measured at another width. Main paragraphs use physical
width constraints in text feedback. These boundaries cannot be cleared like
floats; oversized words still overflow and make progress. The constraint covers
the accepted main-area budget, including unused room left by widow protection.
Percentage main-flow edges, border-box dimensions and percentage clamps resolve
from private unresolved style inputs for each physical frame. Height resolution
uses temporary facts; candidate layout cannot mutate the source facts. Text and
links retain the corresponding inline/baseline translation.
Main line-window records retain their existing size.

Flex and grid sizing take the accepted frame's inline size. A frame at a
different width restores each item's authored width and grid lines before
sizing the tracks. Item contributions come from the intrinsic measurement
before track sizing so an earlier used width cannot become a new minimum.
Text wraps to the resulting item width, which can grow when a narrower page
fits fewer tracks. If a width change moves items to different flex lines or
grid rows, the continuation uses the source items already placed on earlier
pages to identify the remaining content. See CSS Fragmentation 3 §5.1.

Fixed and automatic table layout resolve their tracks against the containing
width in each frame, including tables placed inside a multicol column. The
table solver uses the authored widths on the table and its parts, and the
resulting cell widths also constrain text. Multicol layout derives the column
count and width from the fragment's content width. Column rules use the same
geometry, including the fragment's resolved padding and borders.

When a main-flow box continues into a fragmentainer where its resolved block
size changes, its token carries the fraction of that size already consumed.
The next frame converts the fraction to its own block extent before resuming
at the recorded source position. Page layout and explicitly bounded multicol
layout assume at least one CSS pixel of block room for fragmentation. The
physical page and column geometry still comes from the authored dimensions.
Forced spread breaks can insert a blank page.

Legacy block-body area paint also follows the main canvas, immediately before
the source body and its own opacity group. A private source-box membership mask
and temporary paint owners locate that boundary; ordinary untagged output drops
the temporary owner commands. Shared footer tapes keep their existing order.

Named page candidates retain the seven-cell cascade schema in separate banks
of 72 page/margin/footnote contexts. Accepted frames ride the private projection
geometry tail; hosts read Kin's geometry and logical area dimensions. A
horizontal projection takes this path when it has a footnote, a declared
`page` (D1244, css-page-3 §8.1), or a different `:first`, `:left` or `:right`
page-area width.

When a page context declares a `background-color`, the projection geometry
carries a page-background section right after the three geometry rows (marker,
page count, six cells a page: colour space and word, and the whole page box in
page-area coordinates); every later section starts at `pcx-geo-base`. Emission
prepends each page's fill beneath the document canvas (css-page-3 3.1, D1246).
A page context's `background-image` (D1265) is resolved for the root at
`pcx-page-item` keys (`rs-page-plan`: a page box has no element); the
projection lays each layer out against the page box's padding box (B23:
background-origin's initial `padding-box`; the page area grown by each side's
padding, since the page box may now have padding) with the context's own
size, repetition and position, into a second section (`pcx-page-bgi-start`,
thirteen cells a layer), and emission asks for those pictures after every
other and puts each layer's tile over the whole page box, above the colour and
below the document canvas. A layer may be a raster picture, an SVG or a
gradient (B6): vector layers are prepared at their tiles like an element's
(`ef-svg-project` sees the page layers), and the layers' picture ids are fixed
before the first page, since a vector picture's variants append rows. A
`background-attachment: fixed` layer is positioned in the whole page box,
margins included (css-page-3 3.1: "the background positioning area is the
page's margin box"). A MARGIN BOX'S BACKGROUND IMAGES (B23) are fetched as the
page's are -- the root's pictures at the declaration's `pcx-page-item` keys,
`rs-page-plan` reading margin contexts too -- re-keyed to the margin tree's
nodes (`mg-margin-cimg`) and laid out by the ordinary lattice; their keys go
FIRST in the page image section as rows of no page (-1), so their picture ids
follow the document's own background pictures and precede the page's, one
picture a declaration however many pages repeat the box (`mg-margin-ids`). The
host `DisplayList` API draws a page's own background images too, numbered as
emission numbers them (the hosts pass the document's background picture
count, `pf-bg-pictures`). Not painted: a margin box's border or mask images
(no resolve keys yet). Page-scoped
footnote counter resets and the call contexts are described above (D1419).
THE PAGE BOX HAS A BORDER AND PADDING (B23, css-page-3 3): the page area is
inset from the margin edge by the page context's border widths (`thin`,
`medium` -- also what a shorthand that leaves the width out gives -- and
`thick` are 1, 3 and 5px; nought for `none` or `hidden`) and its padding
(percentages of the side's own axis, as the margins'), `cw-page-inset`. The
page-margin boxes stay in the margins (`mg-margin` takes the inset back off).
MARGIN-BOX SIZES (D1399, css-page-3 5.3.1-5.3.2): a box that is not generated
has width nought, not `auto`, so a lone `auto` box on an edge takes the whole
of it, and the imaginary AC box that centres B has double the larger of A's
and C's widths unless one of them is `auto`. A percentage `width` or `height`
is of the box's containing block: along its edge the available size between
the corners, across it the used page margin (both margins for a corner),
resolved once (`mg-spec`) and cleared from the model (`mg-sized`).
The border is painted from a geometry section of its own
(`pcx-page-border-marker`, twenty cells a page: four sides of width, style,
colour space and word, then the border box) by the element border painter,
over the document canvas -- which then covers the border box -- and under the
contents, css-page-3 3.1's order. Page background images are still positioned
in the page area rather than the padding area. An omitted longhand's empty
text is `initial` in a margin box too (`mg-wide`), so `border: solid` there is
a medium `currentcolor` border.

* **Fragmentation** — the part a browser treats as an afterthought and a
  document engine cannot: page breaks, `break-before` / `-after` / `-inside`,
  orphans and widows, repeated table headers, `@page` and its margin boxes,
  running headers and footers, and what `position: fixed` means when there are
  N pages. `break-inside: avoid`, orphans and widows are **backtracking**
  constraints — a break can be discovered illegal only after it is taken — so
  fragmentation is not a forward pass and needs early-break candidates.
* **Sheeting** — page boxes imposed onto sheets: duplex, N-up, crop and
  registration marks, bleed and trim. A page and a sheet are different nouns.
  Chromium has no equivalent.

  **Its inputs come from two places, and the split is not arbitrary.** `marks`
  and `bleed` are `@page` descriptors because they describe *the page* — a
  bleed is the page's own rendering extending past its own edge, and a crop
  mark indicates that edge. **Imposition, N-up and duplex are job settings on
  the config**, because the same document imposed two-up or one-up is the same
  document: nothing about it changed, the press did. No CSS specification
  expresses them and none should, which is the same reason conformance
  profiles are selected on the medium rather than patched on afterwards.

  **Emission distinguishes logical pages from physical sheet sides.** N-up
  greater than one wraps original page programs/resources in Form XObjects and
  places them through `im-order`/`im-slots`; cells use the maximum logical page
  dimensions without scaling, with smaller pages aligned top left. Fold mode
  supports the two-up folio, the four-up (2x2) quarto and the eight-up (4x2)
  octavo, padded to a multiple of the pages one sheet holds (four, eight,
  sixteen); other fold grids refuse `imposition-unsupported-fold`. A quarto
  folds its head and then its spine, an octavo its middle, its head and its
  spine, each time the left or upper half going under; so the top row of a
  two-row side is printed upside down (a half-turned placement), and a
  sheet's pages are its two halves, the first at the front of its gathering
  and the second at the back (B13, `im-local`, checked against a paper-folding
  simulation in `bb impose`). Links and outline destinations map to the
  physical side and transformed coordinates; outline hierarchy/order stays
  logical. Projection counts stay logical. Tagged n-up refuses
  `imposition-tagged-pdf`: Form marked-content/structure-parent remapping is
  required to retain a valid PDF/UA structure tree (ISO 32000-2 §14.7–14.8).
  One-up/default simplex stays byte-identical. Nondefault configured duplex
  writes the catalog viewer preference independently of extensions and overrides
  a stylesheet duplex preference; default simplex allows an enabled descriptor.
  See [settings](docs/settings.md) for the supported values and tests.

  **`marks` and `bleed` are emitted (P6.6, D1379).** Each page reads the two
  descriptors from its own page context (named, `:first`, left/right), and a
  page with marks or a non-zero used bleed is a sheet of its own: the page
  box sits in past its bleed and a 6pt mark band (`im-band`), its content is
  clipped to the bleed area (§7.3), the page background's painting area is
  the bleed area (§3.1), and crop marks (every page-box edge extended, from
  the bleed edge outward) and registration crosses (one outside each side's
  midpoint of the trim block) are stroked in the band as `/Artifact` marked
  content. The page writes ISO 32000-1 §14.11.2's `BleedBox` (the sheet less
  the band) and `TrimBox` (the page box) where they differ from the
  `MediaBox`; `CropBox` and `ArtBox` are not written (§14.11.2.1's default
  chain). One-up keeps the page's own content stream — a prefix and suffix
  around it, links and destinations moved with it — so tagged output stays
  valid. Under n-up the sheet has one bleed (the largest used) and every mark
  any page asks for; each logical page's Form BBox is its bleed area, and a
  folded page bleeds only past the block's outside edges. A document without
  marks and bleed is byte-identical. The marks are stroked in REGISTRATION
  COLOUR (B13): ISO 32000-1 §8.6.6.4's `/Separation /All`, which `shall apply
  tint values to all available colorants at once` -- a mark on every plate --
  with DeviceGray as the alternate space (a full tint is black on a screen or
  a composite proof) and one array, named `/All` in the side's
  `/ColorSpace` resources, wherever marks are drawn. They stay content
  strokes: §14.11.3's `PrinterMark` annotations are an alternative a
  workflow may strip, no conformance profile nome writes asks for them, and
  PDF/X admits both, so nome does not write them.

  **Folded jobs take signatures and creep, and a sheet may be chosen.** The
  job settings `signature` (sheets nested into one gathering; unset, the
  whole job is one saddle-stitched gathering), `creep` (a length each nested
  sheet's pages move toward the fold, per bifolium outside them at the spine
  -- a sheet nested inside others, and in a quarto or octavo the sheet's own
  outer leaves; the trim block and its marks stay) and `sheet-size` (`WIDTH
  HEIGHT`, or a name -- css-page-3 §7.1's `A5` to `ledger`, and `A2`, `A1`,
  `A0` -- optionally followed by `landscape` or `portrait`, portrait by
  default) are job inputs like imposition itself. The CLI's `--impose booklet|nup=N|none` spells the
  common cases.

  **The sheet is computed from the page unless one is chosen.** css-page-3
  §7.4 lists five things a user agent should do when a page box does not fit
  the target sheet, in order of preference. By default nothing picks a target
  sheet, so none arises: the sheet is exactly as large as the pages, their
  bleed and their marks require. §7.2's own note says what that costs —
  `crop marks and registration marks are only visible if the page box is
  smaller than the printable area` — so an operator who feeds A4 to an
  A4-plus-marks sheet loses the marks. That is the note's statement, not a
  bug. An imposition given a `sheet-size` is centred on it (§7.5's first
  choice) and its boxes say where; a computed sheet larger than the chosen
  one refuses `imposition-sheet-too-small` rather than taking §7.4's scaling
  or cropping, because a press sheet that cannot hold the job is a job
  error. One-up pages ignore `sheet-size` (left: SPEC/ROADMAP P6.6).

  **`page-orientation` turns the page on its sheet (D1438, css-page-3
  7.1.2).** The descriptor cascades per page context like `marks` and
  `bleed` and changes nothing in layout: the page is "displayed rotated a
  quarter turn" after it is laid out. One-up, that is the page object's
  `/Rotate` (ISO 32000-1 Table 30, degrees clockwise when shown):
  `rotate-left` 270 and `rotate-right` 90, the `MediaBox` (and a sheeted
  page's boxes) unturned -- the viewer turns the whole sheet, marks
  included. Under n-up and folding the page's Form is placed turned (`0 1 -1
  0` for `rotate-left`, `0 -1 1 0` for `rotate-right`, composed with a
  verso's or a turned row's half turn), and its cell, alignment and marks
  take its size as placed: the cell is the largest page as placed, so a job
  mixing turned and upright pages of one size has square cells. Links and
  destinations follow the turn. An invalid value is `upright`. PNG and SVG
  pages are the page box, unturned.

Output is the **box model IR**: a fragment tree of absolutely positioned,
absolutely sized boxes, with resolved colours, resolved fonts, resolved glyph
runs and no unresolved references. It is *static* — every question a painter
could ask has already been answered.

**`content-visibility: auto` skips nothing.** css-contain-2 lets `auto` skip
an element that is not *relevant to the user*, a notion about what is on
screen; a printed document is rendered whole, so nome treats every element as
relevant and only `hidden` skips its contents.

**A system colour is resolved there too, to a fixed print palette.**
css-color-4 §6.2 leaves the values of `Canvas`, `CanvasText`, `LinkText` and
the rest to the UA, and a computed value keeps the keyword (`color` computes to
`canvastext` when nothing sets it). The USED value is nome's: the light
scheme, fixed, black text on white — nome prints on paper and has no desktop
theme to consult. The palette is generated with the named colours in
`kin/colornames.kin`, and §6.3's deprecated names map as §6.3 maps them.

**Projection is a loop, not a pass.** `target-counter()` and page references
cannot be resolved before layout — a page number is only known once pagination
is — but the rendered text of a reference changes the width of the line holding
it, which can change line breaking, which can change pagination, which can
change the page number. The same feedback exists for `string-set` running
headers and for any counter whose value depends on pagination. So projection
iterates until page assignments stop changing.

That has three consequences which are requirements, not notes:

* the iteration order is **specified**, because determinism (§7) depends on it,
  and §2.2.1 below is that specification;
* the iteration cap is configurable and **hitting it is a named error**, never a
  silent stop at a half-converged document;
* an oscillation that never converges has a **documented tie-break**, so two
  targets cannot settle differently.

`ALGORITHMS.md` §3 has the reasoning.

**The arena boundary is round entry (P8.8, D1201).** Before pagination
rebuilds a round, its fragment, link, layout-result, strut, child-buffer,
page-fragment, continuation-token, fragment-page and box-state arenas reset
their logical lengths with `cells-drop`. Capacity may be reused. Previous
round indices into these arenas expire at that boundary. Document DOM,
resources and computed styles remain document-owned; band pins, settling
history and incremental text caches survive for this projection and keep
copied values rather than borrowed indices into discarded round data. The
winning fragment/text/placement arenas transfer to the resulting `Projection`
and survive emission. Temporary page-local scratch may reset sooner. No
document arena may alias an arena whose logical contents a round resets.
The measured page sweep and the distinction between arena allocation counts
and process RSS are recorded in [arena lifetime](docs/research/arena-lifetime.md).

**The text cache's change test is a 128-bit hash a box (D1625, owner
decision 2026-12-10).** Between two text passes the cache decides which
paragraphs to break again by comparing each box's layout-model row, facts
row and `auto` cell with the last pass's. It keeps, per box, two 64-bit
lanes of a fixed integer hash (wrapping multiplies and logical shifts on
fixed constants, the same number in every host) over the model row with its
block-pending bit cleared and the facts row, plus the border-box cell and the
`auto` cell exactly; the cells past the last box's rows are one more hash. A
row that changed but hashes alike would be replayed from the record broken
against the old row instead of broken again: an accepted risk of about
2^-64 a comparison, in exchange for six cells a box instead of a whole copy
of three arenas. `tc-snap-exact`/`tc-snap-taint-exact` remain the reference,
and textcachetest holds the hashed test to it, taint for taint.

##### 2.2.1 The iteration order, and the state a round is compared on

This section exists because the list above promised a specification and the
document did not contain one. A loop whose order is unstated is a loop two
targets may run differently, which is the one thing §7 does not allow.

**A round is the five bullets above, in the order they are written**, each run
to completion before the next begins: box tree, text, layout, fragmentation,
sheeting. A round never revisits an earlier stage — the feedback that makes
this a loop is between ROUNDS, not within one.

**Rounds are numbered from zero and run sequentially.** Round *n* reads the page
assignments round *n−1* produced; round 0 has none to read. **Two things are
carried between rounds and nothing else: those assignments, and each
paragraph's FLOAT BANDS** (P3.13, D880) — the floats beside it, derived after
layout from where they landed (`rd-para-bands`). Round *n*'s TEXT stage breaks
each paragraph against round *n−1*'s bands, round 0 against none, and the text
is broken again only when the bands changed -- and then ONLY THE PARAGRAPHS
WHOSE READS CHANGED (D1071): a paragraph whose own bands, model rows and
atomics' metrics are the ones it was last broken against is replayed from the
text pass's cache (`tp-text-pass-inc`), cell for cell what a full pass writes. That is feedback BETWEEN rounds,
like the page assignments, and not a stage revisited inside one: a paragraph's
lines cannot know a float's band before layout has placed the float, so the
first round lays out unbanded lines and the next one corrects them.

**On the page path a round fits its paragraphs page by page** (BA10c′,
D1471, D1475). From round 1 on, where the text stage's re-fit can serve
(`tp-refit-can` excludes a line-clamp run, the cursor and math), the
layout and text stages of a round interleave at page granularity
(`pj-page-local`): each page is laid out; the paragraphs whole by its end are
banded by the floats of the pages they are on, in the form the round carries
(a pinned paragraph's pin first, `rd-bands-merge`); THE FIRST of them, in
paragraph order, whose rows differ from the ones it was broken with is broken
again against them (at most four times a round), and the pages are laid out
again from the start of the page before that paragraph's first, because where
that page breaks depends on the paragraph after it. ONE PARAGRAPH AT A TIME
(D1676): breaking it again moves every line after it, so the paragraphs
after it are banded again from the pages laid out after it, never broken
against rows an earlier re-break made stale -- breaking a page's every
changed paragraph at once spent the later ones' re-breaks on stale rows, so
a float document took a band round more each time it grew four- to
eightfold (3 rounds at 100 shape-outside floats, 6 at 4,000) and the
cycle-breaker below pinned about a fifth of its paragraphs to unions of
stale rows, rows no float gave them, which drew text around floats that
were not there. A paragraph whose new rows it was broken with earlier in the
round is pinned to the union of its rows since (D1069's rule, inside one
round); with one paragraph at a time it is left to the self-break class
(fixpoint.md §3) -- `scalegen.py --kind floats` settles in the same rounds
from 25 to 8,000 floats, with at most 4 of 8,000 paragraphs pinned (1,951
before). **Rule 3 goes before the pin** (D1764, css-break-3 4.4: where the
rules do not leave a break that keeps the content in the fragmentainer,
`orphans` and `widows` are dropped first): a paragraph that comes back to
rows it was broken with while its `orphans` or `widows` is above one -- beside
a float that broke, which of its lines falls on which page sets their widths,
and a break its widows allow is then one its own layout does not give back
-- has both set to one for the rest of the projection, its history
forgotten and its four re-breaks given back once, and is broken again
against the rows its page gave it; it is pinned only if it comes back
again. So the answer is a fixpoint of the round map, text broken against
bands its layout gives back, where a pin narrows lines to a union of rows
no one layout gives (D1753's broken floats pinned 6 of 400 paragraphs of
that document and 35 of 4,000; none and 2 since). A cycle whose union is
the rows of one of its own members -- a paragraph pushed a page further
past a float taller than a page each time it meets the next fragment --
is pinned at once, rule 3 kept: that pin is a layout's rows. When a paragraph broken again has an ancestor outside
normal block flow (a flex or grid container, a table, a column set, a
float), the round lays the document out once more from its first page. The
round then derives every paragraph's bands from its placements and compares
them with the ones its text was broken against, exactly as below, so the
loop's answer is still a fixpoint of the round map: text broken against
bands that the layout of that text gives back. A round stays a pure function
of the `Document`, the medium and the previous round's state; the order is
the pages' order, so every target runs it the same way. It reaches in two
rounds the fixpoint the round-at-a-time loop reached in up to eight (the
four-host inventory is byte-identical, D1471). The frame path (named pages,
footnotes, margin boxes) still corrects a paragraph's lines a whole round
later, and **drops rule 3 before the pin there too** (D1916): where the
round's bands repeat an earlier round's and a paragraph's float rows differ
across the cycle, its `orphans` and `widows` are set to one (if either was
above one and the cycle's union is not one round's own rows) instead of
pinning it, and it is pinned only if it comes back again -- so the two
paths paginate a paragraph beside a float alike (D1908 found the frame path
pinning the bench book's 4|1 to 3|2; `bb eagerwin --flows`, D1917, renders
every input as it is and with a page declared on its root, and compares).
A step that relaxed a paragraph pins none after it (D1975). And it relaxes
a LATER paragraph only where some page after the last relaxed paragraph's
last page and before the later one's first page is laid out the same in
every round of the cycle (D1993): the layout after such a page follows from
that page's end, so the earlier relaxation cannot have moved the later
paragraph. A paragraph with no such page is neither relaxed nor pinned in
that step, and is judged again if its cycle comes back. The same holds for
a paragraph after one the step PINNED (D2067): a pin moves the paragraphs
after it as a relaxation does, so one the pin may have moved, with no such
page between, is neither relaxed nor pinned in that step (fuzz 120463: the
frame path relaxed a paragraph whose cycle was an earlier pinned one's, and
settled where flow 0, which pins the first and lays the rest again after
it, does not) -- whether or not its cycle's union is one member's rows, which
would pin it in the same step (D2075; fuzz 131083: flow 0 pins u1364 and
u1366, laid out after it, settles unpinned, where the frame path pinned
both). A paragraph whose rule 3 is already one is pinned as before. Flow 0's page-local
fit relaxes the first changed paragraph and reads the rest again after its
refit (D1676), and this is the same answer without a cycle a relaxation.
At a fixpoint the frame path also PROBES A PARAGRAPH PUSHED WHOLE
BY ITS WIDOWS (D1994): one whose first placement starts its page, whose
earlier siblings' last placements are complete on the page before, and
whose present lines meet `orphans` there but leave fewer than `widows`, is
given the float rows it would have where it would have started there: the
last earlier in-flow box with a border box, past empty boxes whose margins
collapse through them, plus every margin adjoining between (CSS 2.1 8.3.1;
D2000), or, for a container's first child, the same of a container pushed
with it (no formatting context; its start border and padding between). The
next round breaks it against them, so lines narrowed beside the float it
left can meet `widows` there (css-break-3 4.4 takes the later break). If
they do not, it moves whole again, its rows are none again, and the loop
settles where it was. A paragraph whose only rows on its page are those of
floats broken over the page before's end -- each float there placed first
on an earlier page, the rest of a float that runs to the page before's
foot (css-break-3 5.4.1) -- is probed too (D2076): its rows are those of
the page before at that place, then its own moved down by the lines that
fit there and its start edge, which its next piece, after a break, does not
have; they replace its own (fuzz 131083: flow 0 laid u1382 at the foot
beside the float, 4|6; the frame path kept it whole beside the float's
rest, 4|4 refused). And it PROBES AN AVOID BOX PUSHED WHOLE (D2001): a
paragraph with float rows whose nearest `break-inside: avoid` ancestor starts
its page at the top, is placed there once and complete, carries a float of
its own on that page and could have started on the page before, where the
paragraph has no rows, has its rows dropped; the next round lays it out at
the earlier page's width, and if the box still does not fit it moves again
and its float's rows come back. So does A PARAGRAPH ITS WIDOWS PUSH WHOLE
BESIDE A FLOAT (D2042, D2067): where no `break-inside: avoid` ancestor holds
it, the box pushed is the paragraph with each container it starts at its
page's top, nothing in flow before it there (the anonymous block of a `div`
whose float comes first is the `div`'s, and the float the `div`'s), and the
probe is taken only where its present lines, at the place it would have
started on the page before, meet `orphans` and leave fewer than `widows`.
Beside its own float its lines are narrowed and more; at that page's width
they may fit, with the float, which does not, deferred to the next page --
what a single sequential pass gives and flow 0's page-local fit finds (fuzz
108527, D2041: the two flows settled on these two fixpoints). The float
need not be the paragraph's own (D2067): an earlier sibling's float that
did not fit the page before is deferred to this one, and the place the
paragraph would have started steps over a float whose first placement is
past the page before (it takes no room there); any other float still ends
the walk (fuzz 120463: u38 after u37's deferred right float). The probes
share D1967's widow probe's one run.
A frame restores each box's style inputs from the raw model, but not what
the passes after that model own: a table cell's inline size is the table's
(css-tables-3 3.10.2: forced to the columns it spans; D1926, a `border-box`
cell kept its column's width on the frame too), a flex or grid item's inline
size is the flex or grid pass's on a frame that does not size the tracks
again (css-flexbox-1 9.7; D1926), a percentage gap is of the
content box even before a `border-box` height is converted (css-align-3
8.1; D1926), the text pass's line-clamp marks are kept (css-overflow-4
5.3.1; D1927), and so are a rendered legend's block margins, which
straddle its fieldset's block-start border (HTML rendering 15.3.12; D1999).
A round whose cycle ADDS A PIN starts the state history again, as a
relaxation does (D1921): a cycle whose union is one member's rows pins the
paragraph to that member's bands at once, so the round's state was that
member's again and the loop stopped on the round that read the other
member's -- a paragraph laid out at full width beside the float its pin
keeps; the round after a pin reads it.

D1792 preserves a post-order text walk and its inverse in the kept pass so
each refit measures changed boxes and their ancestors in that same order.
A sliced paragraph stays open until its final slice. When a rectangular float
blocks the whole first line through the page end, the fit follows the float
through actual later page layouts while it still fills the same measure from
the top. It includes those fragments in the proposed bands, rewinds, and
checks the proposal against the paragraph's new placements. A slice holding
every line's midpoint contributes bands even when it needs no line filter.

**A float inside inline content adds nothing to what is carried** (P3.13 inline
floats, D985), nor to its line's height: its placeholder's line metrics are
nought once its own lines are broken (D1260, CSS 2.1 10.8), as an absolutely
positioned box's are. Its ANCHOR — the line its placeholder fell on and the advance
before it there — is produced by the SAME round's text stage and read by that
round's layout, which places the float from it; the paragraph's own floats then
band it in the next round exactly as any other float does. A banded break can
move the placeholder to another line, and the float follows it a round later:
that movement is part of the fixpoint and is seen through the band digests, so
the state vector below is unchanged.

**Nor does a float deferred to the next page** (P3.13 b-lite, D986). When
a float cannot legally split in the remaining room and fits a fresh page,
it moves to the next page's top. The deferral travels from page to page inside
one round's fragmentation stage, in the break token -- the float's own cell
marked `fr-deferred`, the box that deferred it resumed past its end, and the
page's own room one cell past the last box -- never from round to round. A
round is
still a pure function of the `Document`, the medium and the previous round's
state, which is what makes the loop replayable from any round and what lets a
cache key be the round number.

**Page and column edge floats reserve block space** (CSS Page Floats 3
§§3, 5 and 8, D1330). A horizontal block-flow anchor selects its page or
column through `float-reference`. `top` and `bottom` select opposite block
edges, also named by `block-start` and `block-end`. `snap-block()` measures
from the natural border box to the requested edge, with the end edge
winning when both distances qualify for `near`. `snap-block` and `snap`
use a two-em threshold. The resulting margin boxes stack against their
edges and leave the intervening room for normal fragmentation.

Page reservations precede column reservations. A float that needs more
room carries its chosen edge in the break token and is considered again
on the next fragmentainer. A float is placed in its anchor's fragmentainer
or a later one, never an earlier (8; D1935): the frame plans the floats
whose anchors a first layout of its flow places, and where the flow laid
out beside their reservations does not reach an anchor, the latest such
float is taken out of the plan and the frame planned again; one the flow
then reaches after all waits for the next fragmentainer. Pending floats can extend pagination after
in-flow content has ended. The production path covers horizontal
block-flow anchors and automatic space-based deferral. An authored
`float-defer` (5.1, B12) makes a positive N wait N fragmentainers past the
anchor's: the float leaves a waiting marker in each break token, counting
down, and is placed by the solver in the Nth. A fragmentainer in which the
flow ends is the last one, so a float still waiting there -- N past the
end, `last`, or -1, which names the last container -- is placed in it: the
frame is laid out again with those floats its own (if they then push the
flow on, the frame is no longer the last, and that is accepted). Other
negative integers count back from a last container that layout does not
know while it runs and are read as nought, the anchor's container.
`float-offset` (7, D1419) keeps the distance §8.2 names between a float's
margin edge and its reference's edge, and between it and the last float on
the same edge: a length, or a percentage of `(containing-block-height -
float-height)` -- the reference's room less the float's outer size -- with
`calc()` adding the two. §9 keeps page floats from `moving beyond the edges
of the float reference`, so an offset is clamped to the room the float
leaves (nought for a float that does not fit), which also keeps a fresh
fragmentainer able to host it. Inline-axis placement (`inline-start`,
`inline-end`, `left` and `right` with a page or column reference) and
`wrap-flow` (6) remain open: both need line boxes in every formatting
context of a page to avoid a page-level exclusion, which the per-paragraph
float bands do not express.

**Nor does the block-size a box has consumed** (css-break-3 §5.3, D1214,
D1215). A box with a definite block-size or a `min-height` is not given its
whole size again on every page: a fragment that stops writes the content
extent it and every earlier fragment took (`ff-consumed`, a fragment row's
twentieth cell), and the page loop copies it beside the box's token into the
token arena's consumed region -- one cell per box after the page's room, the
multicol marker and the measure-cap switch. A resumed box takes only the rest
of its size, and a fragment that breaks fills the room up to that rest. Like a
deferred float it travels from page to page inside one round's fragmentation
stage and never from round to round.
A box holding line boxes is such a box too (D1385) when its author's
`height` holds all its lines, or it has a `min-height`: it is sized by its box
model less what was consumed, never by the lines one fragment took (an `auto`
height the text pass wrote as the line total, `bm-content-block`, stays
`auto`). A paragraph whose lines overflow its definite height keeps the line
measure; that overflow is not yet the parallel flow below.
A box sized by its content fills the rest of its fragmentainer too when its
content breaks (css-break-3 §5.3, D1542: `its content box extends to fill any
remaining fragmentainer extent`): a block fragment that stopped at a break
inside it, in a page or column with a bounded room, takes the room
(`bl-break-fill`), so its background and a `clone` end edge reach the page's
or column's end; a flex row, a flex column and a grid with an `auto` height
and no minimum do the same (`bl-container-fill`). Not a box that carries a
size (above), one finished with only a float pending, one cut only inside its
items' overflow (the parallel flow below), a `wrap-reverse` row. A footnote
body that broke fills the footnote area to its cap, the room it was laid out
against (D1548; a box inside one did already). A table that broke fills too
(`bl-table-fill`, D1544), and so does one that keeps its end edge on every
fragment -- a cloned one, and one repeating its footer (D1548), the edge at
the fragmentainer's end and the footer right after the last row
(css-tables-3 6.1). A child an INSIDE upto retreats into is laid out against
a room cut short to force its break, so one that filled it is lengthened to
the room really left, and each box inside it that broke and ended at its
content's end with it (`bl-fill-deeper`, D1547).
And a box does not FINISH where its block-end edge would pass the room
(D1543, `bl-end-refused`): a walk that took every child, its content ending
at or above the room and its block-end border and padding below it, breaks
inside its last child that took room at that child's last legal point where
the edge still fits (an END upto: the child gets the room less the edge), or
before it, as long as a child before it took room on this fragment; a
paragraph's own lines take the last legal count that leaves the edge room. A
continuation with no earlier point ends past its last child and its end edge
goes alone to the next fragmentainer; otherwise the box finishes too tall and
its parent moves it whole, as before. Only an `auto` height with no minimum
-- or one whose content has reached its minimum (D1545) -- not a cloned box.
B1 slices no block or flex continuation (its slice would be laid out again
from its first child): only a table's or a grid's. A FLEX OR GRID CONTAINER
refuses the same finish in its own algorithm (D1545): a column breaks inside
its last item that took room at its last legal point where the edge fits
(`bl-col-end`), else before it where an item before it took room; a grid's
window ends inside its last row where each item there that passes the room
left can break legally (a D1296 split, its items laid out again against the
room less the edge), else at the last legal row line where the edge fits; a
wrapping row's window ends at the last such line. A continuation with no
earlier point ends past its last item, row or line (`bl-end-only-token`) and
its next fragment holds its end edge alone (`bl-end-only`); a fresh one is its
parent's to move whole or slice -- but a fresh one-line flex ROW no page holds
with its end edge is split as D1296's row, its items laid out again against
the room less the edge (D1547, `bl-row-edge-cut`) -- only where its items fit
the room (D1708, as a grid's rows must): items that pass it break at it as a
row a fresh page holds (D1574), the end edge on the last fragment (§4.3); kept
clear of the edge too, a 380px item with lines 350px down a 400px page under
a 30px `padding-bottom` had 20px, too few lines for its orphans, and the row
moved whole (Chrome breaks it at the page end). Inside an END retreat (and
such a row's items) a box with a definite size and no content left that
crosses the cut room is not broken inside its slack (D1216) but moves whole,
a class A break before it (`bl-end-pass`, D1547).

**A formatting context root's last margin truncates at the room** (D1708,
css-break-3 §5.2). A box whose last child's block-end margin stays inside it
(a `flow-root`, an `overflow` other than `visible`: CSS 2.2 §8.3.1) and that
finishes with that child's border box inside the room but its margin past it
ends at the room (`bl-bfc-end-truncated`): the margin adjoins the break after
the box. Only an `auto` height with no minimum, no lines and no block-end
padding or border of its own (with one, local headless Chrome moves the box
whole too). A `flow-root` whose 40px child had a 30px margin in a 50px room
was 70px and moved whole; now 50px, the block after it on the next page's
top, as a plain block's (whose margin escapes and truncates) and Chrome's.
Under `break-inside: avoid` too (D1720): a block its parent measured past the
room that fits it once the margins ending it are truncated (`bl-trunc-end`:
an `auto`, unminimised block container with no lines and no end edge ends
where its children, so truncated, do) is laid out again against the room
(`bl-avoid-truncates`); one that breaks there all the same is refused by its
avoid and moves whole. **And a box at a fragmentainer's top whose end edge
refuses its finish ends after its last child** (D1720, `bl-end-at-top`), that
child's margin truncated and the edge alone on the next fragment, as a
continuation's (D1543); B1 sliced it whole, carrying the rest of the margin
above the edge. A continuation shorter than the start edge it does not repeat
is not lifted to that edge by `bl-block-size`'s minimum (a `padding-top`
parent resumed with only its child's end edge was as tall as its padding).
**And so does a finish with a float pending** (D1730): a box whose float went
to the next fragmentainer and whose end edge passes the room has not finished
either; it ends after its last child, the margin truncated, past its end, and
the next fragment places the float and then the edge (css-break-3 §5.3 fills
the first to the room). It stopped AT its end as a finished box, its edge drawn
past the page's foot and none below the float, and below other content its
parent moved it whole. A cloned box (`box-decoration-break: clone`) draws its
end edge on a pending float's continuation too.
**A minimum is consumed across fragments** (D1746, css-break-3 §5.3: the extent
a broken box fills "contributes progress towards any specified limits on the
box's block size"). An `auto` box with a `min-height` (and no maximum) whose
content broke fills the fragmentainer; one that finished with a float pending
writes what it consumed, and ends past its end where what is left of its
minimum or its content, with its end edge, passes the room. Its continuation
takes what is left of the minimum, at least its own content and the floats it
places (a formatting context's root), and its end edge -- not the whole
minimum again.
**A float is fragmentable** (D1747, css-break-3 §2.1, §5.1). A float taller
than a page that does not clip (`overflow: visible`, a block container) carries
its definite size on as a block does, its rest at the next fragmentainer's top
(D1298's split, which an empty sized float did not take: laid out whole, its
rest was lost), and a formatting context's root holding a float that broke ends
past its end, its end edge after the float's rest. **A float a fresh page holds breaks
too** (D1753, D1792): where its margin box passes the page's end it is laid out
against the room left and its rest goes on at the next page's top. It still
moves whole where its own or its parent box's `break-inside` avoids the break,
where it comes back unbroken (monolithic: a clipping or replaced float) and
where its only break is one its orphans or widows refuse or one before its
first child (the break before the float is the better one, D1017's rule for a
block). A float's band rows are read at its placement on each
page (D1752): a paragraph's lines beside the float's rest on the next page are
banded by the rest, as those beside its first part are by that part. This
includes flex, grid and table floats (D1792). For a table the wrapper floats
and its grid stays in flow inside it (CSS 2.1 §17.4). A break inside the
first child leaves a child fragment and may resume that same child.

**An inline anchor determines where the float starts** (D1801). Measure the
float to find the first line where it can start beside the preceding content.
Try the same break as for a block float in the room below that point. Resume
at the top of the next page or column, even when the paragraph has no more
lines. A paragraph that ended carries its end token without drawing again.
An earlier deferred float still holds later floats in its context.

**A broken float has one outside shape** (D1802, css-shapes-1 §3.1 and
css-break-3 §§5.2–5.4). Resolve the reference box on the unbroken float,
by default its margin box. Retain the measured border-box extent and the
distance through it in each continuation. Truncate adjoining block margins
at unforced breaks. A line reads only the intersection of the shape with
its float fragment and line window. The page-local fit and the full round
therefore need the same placement information, even for an auto height.

**A sliced line's inline-block is drawn on every page** (D1747, css-break-3 §4.1,
§4.4). A paragraph whose line no page holds is sliced (B1); each page's
placement lays the line's inline-blocks out again and places them through its
band, as it does a picture on the line, so content past the first page is not
lost.

**And the root's margins apply inside the page area** (css-page-3 §3.3, CSS
2.1 §8.3, D1385). The page fragment is the root's: it is placed at its
line-left inline offset (its `auto` margins solved as any block's), and on the
first page below its block-start margin, which that page's room leaves out. A
margin the first page cannot hold with room to spare is a page of its own,
and the root starts the next one; the footnote flow truncates such a margin
instead. The block-end margin ends the flow and adds nothing.

**And overflow is a parallel flow** (css-break-3 §2.1, D1218). Content that
overflows a box with a definite block-size breaks at the fragmentainer's end
and continues at the next one's top, while the box ends where its size does
and what follows it keeps its place. The box's fragment stops at a child with
its whole size consumed, so its parent carries on past it as for a deferred
float (`pending`) and lays it out again at the next fragmentainer's top, where
a spent box takes no extent. A parent finds such overflow through each
fragment's reach (`br-reach`, a fourth result cell). A formatting-context
root whose `overflow` is `visible` spills as a block does (D1523,
`bl-flows`; the used value is the facts' fourteenth cell, `af-overflow`): an
in-flow `flow-root`, or a flex or grid item that is a block container, carries
its definite size and breaks its overflow; a single-line (`nowrap`) flex
container records how far its items reach (`bl-col-reach`), and laid out
against the room it breaks the first item whose content passes it (a column,
`bl-col-split`'s `keep`) or every item as parallel flows (a row), keeps and
consumes its own height so its parent carries on past it (`bl-overflows`), and
its continuation is the items' rest over no extent of its own (`bl-col-spent`;
the items after a column's cut item that fit the room stay on its page, each
cut too where its own overflow passes the room, and the continuation lays out
only the items that stopped, D1531, `bl-col-cut-token`; D1777: as block flow
does, css-flexbox-1 12 -- each stopped item's rest at the continuation's top,
overlapping, with no extent or background of its own (its box ended on the
page it stopped on; a cut item's fragment is its flexed box, its content past
it in its reach, `bl-col-box-size`), and a later item that does not fit is
placed as a block would be, breaking inside or in its slack or going on whole,
the items after it following it (`bl-col-rest-cross`, the column's token
`bl-col-mixed-token` of the index its in-flow walk resumes at, in a column
whose height the cut keeps or an `auto` one; `bl-col-rests-top`)) -- the flex app shell
`html, body { height: 100% } body { display: flex; flex-direction: column }
main { flex: 1 }` printed one page and lost the rest. A grid too (D1527,
`bl-grid-flows`): a definite one whose rows fit the room lays every item out as
a parallel flow cut at the room (`gocut`, its token `bl-grid-cut-token`), keeps
and consumes its height, and its continuation (`bl-grid-spent`) is the stopped
items' rests at its top over no extent; one whose rows pass the room breaks
them as D1296 does but keeps its definite height on its first page, its
continuations having spent it (`gkeep`, `bl-grid-kept`) -- so the grid app
shell `body { display: grid; grid-template-rows: auto 1fr }` paginates. In such
a cut grid or flex row an item no page holds that cannot break (its own
`height: 350px`) is sliced at the room and shown from the slice's end on the
next page (`bl-row-item-cut`), and so is a stretched `auto`-height item the
stretch takes past the room, stretched again on the continuation to the
furthest a sibling sharing its rows reaches there (D1530, `bl-stretch-cut`).
So is such an item in a row no page holds that D1296 splits (D1531): where the
row breaks with it -- another item stopped, a row follows it
(`bl-grid-wantcut`), or it continues -- it is sliced at its room and shown from
the slice's end, its rest sizing the row there; a last row of items that
cannot break can be sliced whole with its container on the grid's first
fragment. Once the grid has a break token, its continuation keeps that
progress and carries any remaining sliced block-end edge to the next
fragment (D1788).
Where such a row (or a split band of spanned rows) stops at the room, an item
that cannot break and passes the room is sliced there even when a page would
hold it, and shown from the slice's end on the next page (D1538,
`bl-row-item-cut`'s `held`; a flex row's `bl-stretch-cut`): an image beside a
long text in a grid or flex row was drawn whole past the page's foot.
An `auto`-height flex or grid container whose
item overflows past the page keeps the height its layout gave it (D1528,
`bl-auto-cut`; a consumed cell above nought marks its spent continuation).
Floats, absolutely positioned and inline-level boxes, the root,
and a root that clips keep their overflow whole as before. `overflow: clip`
with a definite height is monolithic and never spills.
So is a box whose `overflow-y` is anything but `visible` (`hidden`, `scroll`,
`auto`, `clip`) with a definite height (css-break-3 §4.1: scrollable elements
are, and `overflow: hidden` with a non-auto height may be; D1513), a
percentage of an `auto` height not counting as one (CSS 2.1 §10.5, D1524,
`lb-pct-auto`: it behaves as `auto` unless the box is absolutely positioned, a
flex or grid item, or the root's child of a percentage chain ending at the
page), and an in-flow grid item that clips, stretched to an area that is
definite before the rows are sized (its rows fixed lengths, or every row of a
definite-height grid; D1863, `bl-grid-monoliths`, marked once the items are
placed: its used block size is its area's, css-grid-2 11.1, and its content
broke at the page's foot and printed what it clips on the next page): its content
does not break and a forced break inside it is not taken; taller than its
page it is sliced (below). The root's `overflow` is the viewport's, the
page's (css-overflow-3 §3.3), and its content breaks as before. So is a
`body`'s that goes to the viewport (the root's is `visible`), whose own used
value is then `visible` (D1518, `ut-overflow-moved`): it establishes no
formatting context (its children's margins collapse through it), is not
monolithic, and clips nothing, so the app shell `html, body { height: 100% }
body { overflow: hidden }` breaks its content over pages as with no
`overflow` (it printed one page and lost the rest); a body whose `overflow`
the root's keeps (`html { overflow: hidden }`) is an ordinary clipping box.
Until D1513 such a box's content broke at the page AND the box was sliced,
drawing the part past the page's foot twice. And so is one with a definite
`max-height` (`max-width` in a vertical mode; D1567, `lb-max-sized`; `none`
and a percentage of an `auto` height are not): its used height is its
content's clamped by the maximum (CSS 2.1 §10.7), and with no size carried
across a break each fragment was clamped by the whole maximum afresh, so a
broken one grew past it and showed what it clips. It is laid out whole at
its clamped size, moved to a page that holds it or sliced where none does,
also where its content is shorter than the maximum (Chrome breaks such a
box; nome keeps the one rule a definite height has). A `visible` box with a
`max-height` still breaks; since D1632 an `auto` one carries what its
stopped fragments consumed (`bl-max-carried`, its own channel: for a box
with no minimum `bl-size-carried` stays 0, so nothing reads it as a definite
size's or a minimum's) and the fragment its content finishes in is clamped
by what is left of the maximum (`bl-max-left`), where a page holds that
content and the maximum is not already spent. Since D1639 content that goes
on past the maximum makes the box as tall as its maximum (§10.7), its
overflow a parallel flow as a definite size's (css-break-3 §2.1, D1218;
`bl-max-over`): the box ends where what is left of its maximum ends, what
follows it comes after it on that page (`bl-max-past` tells its parent the
fragment stopped only inside its overflow), and its content breaks at the
page's foot and goes on at the next page's top (its reach counts the content
the maximum clamps, so a page breaks it, `bl-spills`). Local headless Chrome
the same.

**And monolithic content taller than its page is sliced, never lost**
(css-break-3 §4.4, D1296). A block child that no rule may break and that
passes the room is laid out whole, placed where it starts, and the walk stops
at it with its fragment ending at the room; the child and every descendant
carry the visible band of their own block axis the page shows
(`ff-band-start`/`ff-band-size`), which paint clips each placement to. Its row
stays complete; `rd-tokens` carries the band's end in the child's consumed
cell, and the next page lays the child out whole again, placed that far up.
Only on a page (a column's overflow is css-multicol's), and every page takes a
band, so it ends -- and in a multicol column that ends at the page's foot
(D1848, `bl-slice-column`): the full room the page gives the container, not
a balancing probe, whether the page or what is left of the author's `height`
bounds it there. A monolithic child no fresh column holds would
overflow past the page and be lost (a definite-height `overflow: hidden` box
showed its first column's band only), so it is sliced as on a page and the
next column, on this page or the next, shows the next band. A container below
other content is not sliced: one whose first column such a child overflows
moves whole to the next page (D999), and a later column that would begin with
one is not begun, the columns going on at the next page's top (D1561's rule,
now also for a child no fresh page holds). A balanced column, and one the
author's `height` bounds on a page that holds the whole container, keep
css-multicol-1 §8.1's visible overflow (WPT overflow-unsplittable-001). A sliced paragraph's placement draws only the lines whose
line box meets its band (D1519, `rd-band-lines`): one the band's edge cuts on
both pages, structure on the page whose band holds its middle and an artifact
on the other (`rd-lw-home`, `db-line-owner`), including turned and upright
glyphs in vertical writing modes (D1824), so clipped text is in no
content stream and a tagged reader meets each line once. The projection reports how many fragments show a slice
(`pj-info-sliced`, Go `Projection.Sliced`). `bb textcomplete` asserts that
every source word reaches the PDF over the inventory.

**And a replaced element is monolithic** (css-break-3 §4.1, D1561). Layout
knows a replaced box (`af-replaced`: a picture -- an `img`, an `object` or
`input type=image` showing one, a `content: url()` element, and since D1564
an `object`'s image `data`, an `embed`'s `src` and a `video`'s `poster`, and
since D1565 an image `input`'s `src`, which the resolve phase fetches as an
`img`'s `src` --, an inline
`<svg>` root, an `iframe`, `embed` or `video`; not a `canvas`, whose fallback
children render since nome runs no script, nor a form control). An image
`input` whose picture did not arrive is a button showing its `alt` text (HTML
15.4.2), tagged as the push button it is (a `Form`, `/Role /pb`, its `alt` its
description). An `iframe` (nome loads no nested document) and a `video` whose
poster did not arrive are replaced boxes with no natural size: 300px by 150px
(CSS 2.1 10.3.2, 10.6.2), their `width`/`height` attributes mapped (HTML
15.4.3; D1565, `pf-frame`). D1216's size
split never applies to it, so one a fresh page holds moves there whole (it was
sliced across the page end as an empty sized `flow-root`), and one no page
holds is moved, then sliced (above). In a multicol column a later column that
overflows a page-bound height with such a box (or a clipping one) at its top is
not begun, and the columns go on on the next page (`bl-mc-run`; it overflowed
the page and was lost). A flex row or table row no page holds, below other
content on its page, whose item or cell begins with a picture a fresh page
holds (`bl-first-mono`) moves whole rather than splitting through the picture. In a table row that
is split, a cell's first child that cannot break is sliced at the room even
where a fresh page would hold it (the cell cannot move: it is laid out against
a room only there), its rest shown on the next page from the slice's end and
the cell's later content below it (D1565, `bl-layout-body`).
A single-line column's item and a row-no-page-holds' item that is not
monolithic and whose content ends inside the room break in the slack below
that content as block flow's sized box does (`bl-slack-item`; css-flexbox-1
§12): a column's is sliced at the room (in a column whose height is its
items', or in a single-line one with a definite or clamped height whose
continuations show its unfragmented layout, D1569, D1811 and D1812),
and a row's stops the row there, so
the row breaks where it starts instead of moving to the next page first; since
D1574 a grid row's does the same (`bl-grid-split`). Since D1674 an item holding
LINES OF ITS OWN inside a definite `height` (not an `auto` one its `min-height`
sizes) does too where every line ends inside the room (`bl-item-para`): on its first fragment it is sized by its box model,
not by its lines (`bl-para-whole`), and sliced in the slack below them; it was
sized by its lines and finished there, its size below them lost. Since D1686
such an item whose CONTENT BREAKS inside it (lines past the room, or a child
that breaks) and whose size crosses the room carries its definite size as a
block does (not a size-contained one, which is monolithic; `bl-item-carries`:
`bl-size-broken`, and on its continuations `bl-para-whole` and
`bl-size-splits`): it fills the room, consumes it, and its continuation is the
rest of its size (a `height: 200px` item broken 60px down is 140px there; it
showed its whole height again, or its lines' rest, and one whose only child
broke moved whole), a grid's row on the continuation sized by that rest.
Since D1778 one whose size (or what is left of it) ENDS inside the room while
its content breaks past it ends there, at that size and its whole end edge
(`bl-item-box-ends`, as a block's `bl-size-ends`), consuming it, and a
continuation with it all consumed has zero content height (`bl-item-spent`): its
content past its box is a parallel flow (css-break-3 2.1), where it filled the
room (`bl-break-fill`) and was laid out content-sized again on every later
page -- a `height: 20px` item's background round its child's three pages.
D1791 applies this on resumption even when the remaining height fits.
The whole trial of an auto-height flex row or grid reports the reach of
its items' overflow so the parent can break that overflow at the page end.
A spent fragment with `box-decoration-break: clone` retains both cloned
edges around its zero content height (css-break-3 §5.4). Its block-start
edge starts at the fragment's origin and the child follows that edge.
Since D1696 one whose LINES break there is sized by its box model on that
first fragment too (`bl-item-broke-whole`), so it fills the room rather than
its lines' height (40px of a 50px room, its continuation 160px; a block's and
Chrome's 50px and 150px). And an item that STARTED on an earlier fragment --
it broke inside, or was sliced in its slack -- starts the row's continuation
at its top, its block-start margin spent there and truncated at the break
(css-break-3 §5.2): a one-line row's (`bl-row-resumed-y`), a wrapping row's
first line, a grid's first row (`bl-grid-top`) and a flex column's first item
(`bl-col-margin-spent`). The continuation laid the item out with its margin
again, so a `margin-top: 150px` item drew 50px of itself 150px down every
page (four pages for a 200px item where Chrome takes two).
Since D1704 its BLOCK-END margin does not shorten it either: a flex-row or
grid item is laid out against the room its own top leaves, not that room
less its `margin-bottom` (`bl-room-less` took both), since a break inside
it truncates the margin (§5.2), which goes with the item's last fragment.
Where its box ends inside the room but its margin passes it, its margin box
ends at the room (`bl-end-truncated`); on a continuation it finished
before, it has none (`bl-end-spent`; one sliced in its slack keeps its own,
which ends with the slice's rest); and a stretched grid item that broke
fills its area without it (`bl-end-margin-here`). A 200px item with a 30px
margin 350px down a 400px page drew 20px there (a grid's 20px again on the
next page, four pages for Chrome's two), and an `auto`-height item whose two
lines filled the room less the margin was moved whole: now 50px, then its
150px rest and the margin, as a block's and Chrome's. An item that fits whose
margin passes the room: a grid's row goes on with its rest, a flex row's
moves whole (Chrome both).

**A row a fresh page holds breaks at the page end too** (D1574; owner
decision 2026-12-09, "break like Chrome", replacing D1128's rule for flex and
grid rows). css-break-3 §2.1 makes a flex line's and a grid row's items
parallel flows and §4.4 breaks at the last legal point, so a one-line flex
row, the window's first line or a later line of a wrapping row, and a grid
row of its own (the window's first, or one below the rows that fit and
not after a forced break, `bl-flex-line-forced`, `bl-grid-row-forced`) that
passes the room left but that a fresh page would hold is split as D1296's
row no page holds -- its items parallel flows against the room below their
tops, the row filling the room, each item resumed from its own token --
where every item that crosses the room breaks legally inside it and at least
one does (`bl-row-breaks`, `bl-item-breaks`): it stops, what it placed
fitting the room, or (a one-line flex row, a grid row whose height is its
rows', `bl-grid-plain`) it breaks in its slack (`bl-slack-item`). The row
still moves whole to the next page where the row (or a box around it) says
`break-inside: avoid`, where an item that crosses the room says it, is
monolithic (a picture, D1561 -- also one at the top of an item, which the
item's walk would take whole past the page; a clipping box -- css-break-3
§4.1's "may", Chrome slices it) or cannot break before its first content
(`orphans`, a first child that does not fit), and where an item of a
wrapping line starts below the room. Since D1591 an item of a one-line row
that starts at or below the room is PUSHED whole to the row's next fragment
(`bl-row-item-pushed`: nothing of it here, its break `bl-frame-unstarted`),
a continuation of a row breaking in its own slack showing each item at its
unfragmented offset less what earlier fragments consumed (`bl-row-carry-y`);
since D1686 a pushed item of any flex row carries how far below the room it
started in its consumed cell (`rd-tokens` and the column overlay copy it), and
starts that far down the continuation -- its unfragmented offset less what the
row took above it (`bl-row-pushed-y`; pushed again where it still starts below
the room), and a grid item of a split row that starts at
or below the room is pushed the same way (`bl-grid-pushes`) and starts at its
row's top on the continuation, its margin truncated at the break
(`bl-grid-top`, css-break-3 §5.2);
a wrapping line whose crossing item breaks only in its slack is split, that
item sliced at the room and shown on the continuation from the slice's end
(`bl-flex-line-split`, `bl-row-item-cut` held); and a grid's (its
`height` or `min-height` stretching its rows) continuation inside a row of its own takes the cut row's rest and every later
row from the unfragmented grid (`bl-grid-band-rows`, as D1539's band). Local
headless Chrome breaks the same rows at the same points (data/d1574/chrome.txt,
data/d1591/chrome.txt). Since D1603 a flex container item stretched (or
flexed) to another size than its content's -- CD11's relayout, CD44's in a
grid -- that starts on a fragment of a split row (one-line, a wrapping line,
a grid row) is laid out at that size where its content ends inside the room
(`bl-row-item-at`, `bl-flex-fits`), no taller than the room, so its justified
content sits where the stretched box puts it and its continuation is its
past-end part. Since D1871 one whose content passes the room but breaks in
its slack there at that size (`bl-flex-slices`: its content starts below the
room, or what crosses it breaks in its own slack) is laid out whole at it and
sliced at the room, its content keeping its offsets in the stretched box
(css-break-3 §4.4), and its continuation is laid out at the stretched size
again -- the slice's whole size travels beside the band's end in the token
arena (`bl-slice-whole-cell`) -- and shown from the band's end: a centred
paragraph 65px down a 160px item whose line starts 50px above the page's
foot is drawn 15px down the next page, as local headless Chrome draws it (it
moved whole, D1591's guard). Since D1886 such an item that is a single-line
`flex-direction: column` whose items do not grow (`bl-row-col-breaks`) is
not sliced but laid out at that size against the room and kept where it
breaks (D1881's class C break in its leading alignment space, below, its
progress kept); its whole size travels in the same cell (`fr-whole`, the
band start of a fragment that is not a slice), and its continuation is laid
out at its rest -- that size less its edges and its progress -- against the
room (`bl-row-item-rest`), so it continues from its unfragmented layout and
breaks again where that crosses the room: in a row line taller than two
pages a centred paragraph crossing the second page's foot goes whole to the
third, where sliced on every page it was cut across the break (local
headless Chrome draws it whole there too, above it an empty 15px fragment
of the paragraph's background, which nome does not: no break point lies
between a box's top and its first line, css-break-3 §4.1). Any other keeps
the content-sized layout (and a wrapping line moves whole). And a flex row continued past its last line (a finished
item of a split row laid out from past its end, its token the child count)
answers its end edge alone (`bl-end-frag`): it read its line table past the
end, an index panic. Since D1608 an item the split row stretches past its
content to the room (or `bl-row-item-at` cuts at it) has NOT finished there:
its fragment resumes past its end (`bl-stretch-goes-on`, `bl-item-goes-on`: a
block container past its last child or line, D1214's size continuation, what
it took consumed; a flex or grid container with its end edge alone,
`bl-end-only-token`; not a table or a replaced box), so its continuation
walks none of its content and the two fragments are one box sliced
(css-break-3 5.4, `ir-block-strips`): its block-end border once, on the last
page, its block-start border not again (local headless Chrome the same; both
fragments drew a whole box).
**And so does a table row** (D1577, the same decision carried to tables;
D1128 had kept them atomic): a table row, or a band of spanned rows, that
passes the room left -- the window's first, or one below the rows that fit
(also after a continued row that finished on this page) and not after a
forced break -- but that a fresh page would hold is split as D1296's row
(D1350's band) no page holds where every cell crossing the room breaks
legally inside it and at least one does (`bl-table-fresh-wants`,
`bl-table-breaks`, `bl-item-breaks`); a repeated header and footer frame each
part. It still moves whole where a row of it, or the table, says
`break-inside: avoid` (`avoid-page`; `avoid-column` lets a page break
through), where a crossing cell says it, begins with a picture a fresh page
holds (`bl-first-mono`) or cannot break before its first content (orphans);
a row whose height is its own or a cell's definite `height` breaks in its
slack (D1581), and since D1632 so does a row of a table with a height of its
own (a `height`, or a flex or grid item's stretch): the rows' shares of it
(CSS 2.1 17.5.3, `bl-table-height`'s extra) make each row's used height its
own (`bl-table-own`), so a `height: 145px` table crossing a page, alone or
as a flex item, breaks in its slack rather than moving whole (local
headless Chrome the same). Since D1639 a continuation inside such a row
counts the row at its unfragmented measure for its later rows' shares
(`bl-table-row-whole`; it counted the row's rest, the last row short), and
a row breaks in its slack in a multicol column as on a page (it moved whole
to the next column: a table `column-span: all`'s anonymous wrapper had been
made a multicol box of its own, so its sized row was split over its own
columns, now fixed in `nome.layoutfill`). A band whose LOWER row the room ends in and cannot break there
(its cell could place one line, orphans, or says `break-inside: avoid`)
breaks BETWEEN its rows (D1591, `bl-table-room-row`): the rows above that row
stay, the cells crossing the cut break against the whole room and reach its
end, and the next fragment starts with that row, the crossing cells carried
into it (D1350's continuation inside a band); the cells below the cut are
marked unstarted (`bl-table-unstart`). Local headless Chrome the same, but
for its shorter spanning-cell continuation (D1577's tspan). A GRID band the
trial refuses (a lower row's item that cannot break) breaks between its rows
the same way (D1603, `bl-grid-band-between`): the rows above the row the room
ends in stay, the items spanning past the cut break against the whole room
(the cut row filling it, D1350's split), and the next fragment starts inside
the band with that row whole at its top. An item that breaks only by
`bl-lines-take`'s last resort, at a line its `orphans` or `widows` refuse
(`bl-illegal-within`), is one that cannot break there (D1609): the band trial
took it as breaking and the band then moved whole. A cell's first child that
cannot break is sliced at the room as D1565 slices it (Chrome the same), and a
cell that could break only where its `orphans`, `widows` or `break-inside`
refuse (its last resort, `bl-illegal-within`) cannot. Local headless Chrome the
same colour runs on 34 of 45 fixtures, main 11 (data/d1577/chrome.txt).

**And the flows fragment rather than overflow** (D1298, css-break-3 §4.4,
CSS 2.1 §9.5, css-flexbox-1 §10). A child that broke but whose fragment still
ends past the room -- a first box taller than the room taken whole one level
down -- is deferred whole when something precedes it, as an unbroken child
is. A fragmentable float whose margin box would pass the room is laid out
again against it. One that breaks is placed and pending, and the next page
places its continuation at the top before the walk resumes. A
single-line, unreversed column flex container laid out whole and passing the
room stops at the first item that crosses it -- broken inside against the
room left, or the break taken before it -- with its fragment filling the room
and its token that item's child index; the continuation lays out the items
from there, sized to its content unless it keeps the resolved flex sizes
as described below. One whose first item cannot break moves whole, and
where no page holds that item either, the item alone is sliced (css-break-3
§4.4), the column's token its index, the next page showing it from the band's
end and the items after it fragmenting as usual (D1351). On pages a
single-line column with a definite height (D1569), including
`column-reverse` (D1811), or an automatic height clamped by its minimum
or maximum (D1812), resolves flex sizes against the whole column
(css-flexbox-1 §§9.3, 9.7). A reversed column resumes at the last item
of the remaining prefix and keeps order-modified document order for
paint. A clamped column carries the content height consumed in the token
slot grids use for row progress. Its ordinary consumed field still identifies a cut in
parallel overflow. An inactive maximum allows a break in an item's slack.
Every continuation shows the slice of the unfragmented layout from
what the earlier fragments consumed
(css-flexbox-1 §12, as a grid band keeps its unfragmented rows, D1539): its
items keep their sizes and places from the item it resumes at (from that
item's top where it starts there or an earlier page sliced it, from what was
consumed where it broke inside), so a `flex: 1` item's rest and the column's
height go on over any number of pages. When the content ends before
the flexed size does, a resumed block item continues past its last
child or line (D1214). A resumed flex or grid item uses the end-only
token to create an empty fragment. The outer column supplies the
remaining size, so the completed lines or tracks never repeat (D1815).
A table item's flexed size is its table's own `height` (D1838, above), so
its rows share it and break in their slack as any table's do. When the column's
own height outlasts all its items, it breaks after the last item
and resumes without laying out any item again.

An item the column's content-sized trial lays out whole breaks in its
slack where every in-flow child of its flexed layout ends inside the
room, starts at or below it, or crosses it and itself breaks in its own
slack, asked the same way one level down (D1837, css-break-3 §§4.1, 4.4):
a flexed column whose `flex: 1` item crosses the room is sliced there, as
its innermost item would be, instead of moving whole to the next page.
Such a column item -- resumed and able to go on past its end, or one its
slack lets be sliced -- is laid out again at its flexed rest against the
room, and where it breaks there the column breaks with it (D1853); in a
continuation from the unfragmented layout only where what crosses the room
is itself a flex container (one level goes on past its end, its pushed
content carried, as local headless Chrome draws it). A definite column that
flexes its items again on a continuation (not from the unfragmented layout)
shows a resumed sliced item that grows whole, its share of the rest, not
from the slice's end: a nested column's `flex: 1` item's rest is drawn on
the next page (it was not drawn at all). Where such a continuation resumes at a sliced item it does
show from the slice's end (one that does not grow), its items are flexed
against the rest PLUS what the slice consumed, since its rows then move up by
it (D1870, `bl-col-reflex-pre`): flexed against the rest alone, a `flex: 1`
item after the slice was short by it (a nested 230px column 190px, its own
`flex: 1` item's last 40px never drawn). In a continuation from the
unfragmented layout a resumed column item is also laid out again at its
flexed rest where one of its children starts at or below the room
(`bl-col-child-past`), so that child goes to the next page rather than the
item going on past its end without it.
Since D1880 it is laid out so too where it resumes at a sliced child, or
has a flexed column's progress (D1881, below), and one of its children
crosses the room (`bl-col-child-cross`): its own `flex: 1` item, flexed
against the rest plus the slice, runs past the room and breaks there,
its last 40px drawn on the next page (going on past its end, they were
never drawn). A resumed item's flexed rest (`bl-flex-relay`) takes off
only the block-start edge its continuation carries (none, D1414): a
bordered item's `flex: 1` child lost the border's 6px.

A fresh column flex item whose items do not grow, laid out at its flexed
or stretched size (`bl-flex-col-run`'s `clead`), breaks as that size lays
it out (D1881, css-flexbox-1 §§9.5, 9.8, css-break-3 §4.4): where its
content-sized trial breaks against the room, its parent lays it out again
at its flexed size against the room (`bl-col-flexed-cut`) and keeps that
where it breaks -- content-sized, its centred items sat at its top and
the first was sliced there, drawn where it is not. A first item at or
below the room is a class C break in its leading alignment space, as for
a column with a height of its own (D1816, below). Where it breaks it
keeps what its content box consumed as its progress (the grid-reach
cell, as D1812's clamped column), and its continuation -- laid out again
at its rest -- is laid out from its unfragmented layout at its rest plus
that progress (`bl-col-whole`'s `wforced`), so its items keep their
offsets on every later page: a centred yellow item 75px down a 280px
item that starts 40px above the foot is drawn 35px down the next page,
as local headless Chrome draws it (also over three pages, with
`space-around`, nested, with a block-start border). A column whose items
grow flexes them again over its rest, as before (D1569, D1853).

Leading alignment space can itself span pages (D1816, css-flexbox-1
§10 and css-break-3 §4.1, class C; D1881: in a fresh flexed column too). If that space fills the room,
the column consumes its available content height and resumes before
the first item in visual order. This item's offset and those of its
siblings are reduced by the space already consumed. An item pushed
whole after earlier items still starts at the next page's top. Since D1886
a first item that crosses the room below leading space and cannot break
there is a class C break before it too, in a column laid out from its
unfragmented layout or at a flexed size: the item goes whole to the next
page where the column's offsets put it. Coming back complete, a 500px
centred column's continuation drew its paragraph cut at the page's foot
and lost the paragraph's rest and the column's last page.
A forced break between two items -- the later one's `break-before` or the earlier
one's `break-after`, as its line reads them (a nested flex container's
first or last items' included) -- cuts it there whether it fits or not
(css-flexbox-1 §10, D1414): the fragment ends at the last item kept, its
block-end edge only under `box-decoration-break: clone`, and items before
the break that pass the room are cut at the room as above; a continuation
carries no block-start edge unless cloned (css-break-3 §5.4, as a block
does). A ROW'S ITEM THAT FITS BUT HOLDS A FORCED BREAK INSIDE (between two of
its in-flow descendants at any depth: a nested wrapping row's lines, a
nested column's items, a block's children; D1449) splits its row there: a
single-line row, or the line of a wrapping row that holds it, is laid out
as the parallel flows a row no page holds is (css-break-3 §2.1), every item
against the room below its own top, and the line's part on this page ends
at its tallest item's part rather than filling the room. AN ITEM (OR GRID
ITEM) THAT FINISHED ON AN EARLIER PAGE of a split row is nought tall on the
row's later fragments (css-break-3 §4.4: its specified height was the first
fragment's to consume, D1452), so it neither repaints its height nor makes
the row's part taller; a stretched `auto` one is stretched to the part as
before. A band of spanned grid rows split again on a continuation below its
first row starts that row's items fresh: only the first row's were started
before, and an untouched token reads as finished (D1457). BREAK PROPAGATION INTO A FLEX CONTAINER (§10, D1414): an unreversed
column's first item's `break-before` and last item's `break-after`, every
item's of a single-line row (all are on its first and last line), and a
wrapping row's first item's `break-before` and last item's `break-after`
are its own (css-break-3 §3.1.1's propagation), so they break before or
after it; a `column-reverse` and a `wrap-reverse` row stay exempt. A GRID
ITEM THAT FITS BUT HOLDS A FORCED BREAK INSIDE splits its row as a flex
row's does (D1549): the first row of the window of its own (no item spans
into or out of it) whose item holds one is laid out as the parallel flows of
a row no page holds (D1296), every item against the room below the row's
top, the row filling the room and the rows after it the next fragment's. A
BAND OF SPANNED ROWS whose spanning item holds one (D1551) is split as a band
no page holds (D1350), the row the room ends in filling it; its continuation
is sized by the carried item's rest (a forced break grows the item's
content, css-grid-2 §13), not the unfragmented rows, and splits again where
that rest stops at another forced break. A TABLE ROW OR BAND whose cell
holds a forced break inside it is split the same way (D1551; D1296's row,
D1350's band). BREAK PROPAGATION INTO A GRID
(css-grid-2 §13, D1550): an item's `break-before` is its row's and its
`break-after` its last row's, read in row order, not document order (the
parent looks for them in any item, `bl-forced-within`); the first row's
items' `break-before` and the last row's `break-after` are the grid's own
(the last row counting the explicit rows, an empty one included, D1552),
carried on outwards (§3.1.1) -- grids are placed only in the round, so the
propagation runs again once they are (`rd-grid-breaks`). Where that moves
the progression (a spread value carried to the root says which side the
first page is on), the projection stops and runs again from its prelude with
the root's value carried (D1709, `pj-carry-root`): the first page's geometry,
the page sizes and the viewport are fixed there, before any grid is placed,
so page one took `:left`'s paint but `:right`'s margins (a block's `left`
gave it `:left`'s). A second projection, for such a document only. A FORCED ROW LINE A
SPANNING ITEM CROSSES is taken (D1604, decided; D1001 had ignored it): css-grid-2
§13 propagates the value to the row and makes every line between rows a class
A break opportunity, and css-break-3 §4 requires a forced break to be taken,
so the fragment ends at that line (`bl-grid-forced-blocked`), the rows above
it at their sizes, the items spanning past it broken against the room down to
it, the rows from it the next fragment's (D1350's band split). Local headless
Chrome keeps the spanning item whole and pushes only the items after the
forced one in their column (parallel flows); that reads the value as the
item's own, which §13 does not. NAMED PAGES
THROUGH A GRID OR FLEX CONTAINER (D1553, css-page-3 §8.1 read with
css-grid-2 §13 and css-flexbox-1 §10): `page` applies to boxes that make
class A break points, and a grid's are between its rows, so as its forced
breaks do, the first row's items give the grid its start page value and the
last row's its end page value -- the first item in box order on the first
row whose start value is not the grid's own used value, and the last on the
last row whose end value is not; a single-line flex row's items are all on
its first and last line, a column's or a wrapping row's first and last item
are its first and last, and a reversed one is exempt. A flex column's items
are class A break points themselves, so a change of name between two forces
a page break and the next page takes the second's name. A page a grid or
flex container begins afresh is named by its start item. Rows are known
only after placement, so the round forces the named-page breaks again from
the authored values once grids are placed (`fg-item-flags`). TABLE ROWS
AND ROW GROUPS (D1554) make class A break points (css-break-3 §4.1), so
`page` applies to them: a change of name between two rows or two body
groups forces a page break, a header group gives the table its start value
only and a footer group its end value only (they repeat on every page), and
a page a table resumes on is named by the row it resumes at. A body group's
own forced `break-before`/`break-after` is its first row's/last row's
(combined, §4.3), since the table walk breaks between rows. A TABLE'S OWN
`break-before`, `break-after`, `break-inside` and `page` are its wrapper's
(D1626, CSS 2.2 17.4: the wrapper holds the captions), so a forced break,
a named page or an `avoid` takes the captions with the rows; the values
its first and last rows propagate stay the table box's, breaks between a
caption and the rows. One before a
later body group was never taken. A page a grid or flex row RESUMES on is
named on from the item it resumed inside (D1697, `fg-row-resumed`: the first
in box order with a token of its own that applies `page`), so a named box
inside an item broken across pages names each of its pages (it was the
container's, unnamed, from the second; Chrome names it); and such an item
with a `page` and a forced `break-before` starts a page group (css-gcpm-3
§3.2) that holds its pages (`fg-groups-init` reads its waiting `page`,
`fg-group-item` walks into it), so `wide:nth(2)` is the group's second page,
as a block's (it was the document's). A group a table ROW or row group
starts holds its pages too (D1705): the group walk goes on into a table
resumed on a page at the row it resumed at, through that row's group
(`fg-table-row`, `fg-row-group`), as the page's name is read (D1554). Not
done: a name on a table cell (page applies to rows, not cells; Chrome
breaks). A name between two grid
rows forces nothing (as Chrome; Chrome names the grid's page from any
item, D1553). A
`column-reverse` container is cut the same way in visual order -- the
unfragmented picture cut where the page ends, its continuation laying out
the children up to the cut one, its visually first item (its last child)
sliced alone where no page holds it and shown from the band's end on the
next page (B16) -- and a wrapping column with no height to
wrap in is one line and breaks as one; a wrapping column whose height no page
holds is collected into lines against the room left, as many lines as fit
across go on the page, and the next fragment starts at the first item of the
first line that did not, its lines what is left of the height wrapped again
(css-flexbox-1 §10.1's multi-line column). An item taller than the room,
which §10.1's sample algorithm does not paginate, is a line of its own at its
own size (not shrunk to the room the lines are collected against), breaks
against the room or, unable to, is sliced, and the lines after it start the
next page; a continuation is no shorter than its tallest item, since an
item's rest outlasting the column's height is overflow, which fragments too
(D1351). A reversed column split into stacks of lines is cut the same way, in
box order, each line stacked from its foot, and its continuation resumes at the
first item left, not at the children up to it (B16; only this split consumes
height, which is how a continuation tells the two apart). A `wrap-reverse` row breaks between its lines in
box order, as `wrap` does, each fragment stacking its own lines from its foot,
and one `wrap-reverse` line no page holds splits its items as a `nowrap` one
does (D1349). An absolutely positioned box of the initial
containing block is positioned as if the pages were one flow
(css-position-3): one below page one moves to the page it reaches, one
passing its page's end is laid out again for each page it reaches, moved up
by the rooms before it and shown through that page's band, and the pages it
reaches are made, blank, after the flow's, with the fixed boxes on them. On
the named-page path (a named page, `:nth()`, `:blank`, a footnote) too
(D1430): such a page takes the name of the page before it and the `:nth()`
conditions its index meets, opens no page group and is not `:blank`. One
flow only. In every writing mode (D1430): the offsets are the placement's
logical block ones, so under a `vertical-rl` root a box past the flow goes on
along the pages leftward; the same holds for an absolute box whose containing
block fragments over pages (D1215). An absolute box whose containing block is
itself an absolute box is placed on the same unbroken run of pages from its
containing block's first page, so it too goes to the page it reaches and is
laid out again for each page it passes, against its containing block's
padding box (D1491). On a vertical page (D1798), invert the containing
block's physical placement in the page frame used to place it before
adding the border and solving its child's insets. Turn the resulting
logical offset in the destination page's own width. A containing block split across a multicol's columns
takes the box to the column its offset falls in, the fragment's inline
offset with it (D1491). A static position (`auto` insets) is read in the
parent fragment it falls in -- the one holding the previous in-flow
sibling's last fragment, or the line the box is anchored on -- not the
parent's first: past a block that broke it is on the page that block ends
on, on a paragraph's line it is that line's page, and in a multicol parent
it is the start of the column the sibling ends in (D1491), in every writing
mode and direction (D1493: on vertical pages along their block axis, in an
`rtl` parent or containing block with the first fragment's inline offset,
moved by the column where one moves it, and below a `box-decoration-break:
clone` continuation's repeated border and padding on a later line; an
orthogonal flow's root is sliced whole, so nothing in it is past a first
fragment; a fixed box's is the page's). The parent's FIRST fragment is read
again too where it is on a later page than the containing block's first
(D1626): a paragraph its `orphans`/`widows` move whole, a block starting on
page two, a first child below its parent's padding there -- the box was
drawn on the containing block's first page at its offset in the parent. A FLEX OR GRID CONTAINER'S child
is not in that walk (D1557, css-flexbox-1 4.1, css-grid-2 9.2): it is placed
as the container's sole item -- at the content edge of its first fragment in
both axes, on that fragment's page where it is a later one than the
containing block's first (D2045: such a box was drawn on page one), moved by half or all of the content box less its margin box where
that item would be centred or end-aligned (`justify-content` on a flex
container's main axis, a distributed value at its fallback; the box's own
resolved `align-self` on the cross axis, `wrap-reverse` and a reverse
direction swapping start and end; a grid's `justify-self`/`align-self`):
`rd-statics` writes the edge plus the content part and marks the row
(`rd-fx-dir` bits 4/8, 16/32), and the ladder takes the margin-box part off
once the box is sized (`rd-fx-hypo-inline`, `rd-fx-hypo-block`). An absolute box whose containing
block is in the flow goes on the same way (D1493): positioned on the
unbroken run of pages from the page its containing block's fragment (the
one its offset falls in, where the block broke) is on, it goes to the page
it reaches and is laid out again for each page it passes, against the
containing block's padding box over all its fragments -- no further than
the last page of a box from its parent up to the root that clips overflow,
whose fragment on each page the copy there shows through (D1503; the root's
and a propagated `body`'s `overflow` is the viewport's, which is the page,
and clips nothing; css-overflow-3 3.3), and not where the block is inside
a multicol container, whose columns are its fragmentainers. One placed
ABOVE its page goes up the same way to the foot of the page before, whole
rooms up (D1546: a W3C spec's closed `details`, zero tall at a page's top,
its summary `bottom: 0` in a top margin the break truncated), shown through
a clipping ancestor's fragment on that page as below, and no further up than
every clipping ancestor's first page (`rd-abs-clip-first`; before it the
ancestor shows nothing); above the first page there is none. A
containing block inside a sliced box (an `overflow: hidden` box or a `nowrap` flex row
taller than its page) is laid out whole once a page the slice crosses; those
copies are one box, not fragments, so the box is positioned against the
first and walked on from there (D1514; the copies were summed and walked as
continuations, and the box landed on the slice's last page). Content wider than the page area is
clipped by the page (CSS 2.1 §13.2.3, "content outside the page box"): a
`white-space: pre` line or a `nowrap` table wider than the page is laid out
as Chrome lays it out, and its excess is not printed.

**And the page assignments are what a PAGE REFERENCE reads** (D1113). A
`target-counter(url, page)` -- a table of contents' page number -- is written
by round *n*'s TEXT stage from round *n−1*'s page assignments: the generated
content leaves a placeholder text node where the item stands
(`xr-placeholder`), and `nome.pageref` points it at the number's characters
before each text stage, tainting the paragraph that holds it so the
incremental pass breaks it afresh. Nothing new is carried -- the text is a
function of the assignments -- but the settling shortcut below needs it said:
a round whose bands repeat is the same round only if the page references it
would write are the ones it read. **An ABSENT page assignment is the first
page** (round 0's; §13's question 9, decided): round 0 is a round like any
other, run in the same stage order, and the loop's CORRECTNESS does not depend
on the choice -- only its starting point does. The projection gives the
document back as it found it: the placeholders are pointed back and the text
arena cut back when the loop is done (`xp-end`).

**AND THE LOOP IS KIN'S (HK.4, D1070), which this section once denied.** It
said the loop was the host's because "a reader who tried to put the loop in kin
would get as far as TEXT and stop": the text stage shaped with host fonts and
read host strings. Since D1055 TEXT is kin's too (`tp-text-pass`, over §5.6's
face table), so every stage of a round is kin vocabulary over arenas, and
`nome.projloop`'s `pj-project` runs the whole sequence -- the text and the
shrink passes, the rounds, the bands and their pins, the settle check, the chase
to the winner, and every placement after the loop -- once, for four targets.
**The host builds the inputs and reads the answer** (§5.6's last table): what it
still holds is the cascade and what only the cascade can answer -- the page
geometry `@page` makes and the break values -- and the stack, which the loop
over rounds never needed: a round calls nothing back. The floats'
`shape-outside` records and the viewport are kin's (D1226).

**A float's shape is answered OUTWARD, never inward, and these are the bounds
(D1410).** css-shapes-1 §1.3 shortens a line box `as necessary to avoid
intersections`, so `nome.exclusion` may overstate a float area and never
understate it. A rectangle, a circle and a straight edge are exact to one
ceiling. A `shape-margin` (§6.3) is the shape SWEPT by a disc: a circle's is a
circle and a square-cornered box's has corners of exactly the margin
(exact); a polygon's and a flattened path's are every edge's capsule (exact to
a LayoutUnit); a rounded corner's -- and so an ellipse's, which is a box whose
four quarters meet -- is the peak of a concave function found by bisection
and read over the unit rows either side, wider by at most what the curve
and the disc move in one LayoutUnit -- a unit or two along a side, more where
the sweep's own edge is near-horizontal (`bb exclusion` holds every answer
inside 32 units, half a pixel, of a dense floating-point sweep; the worst it
measures is 28). A `path()` is flattened to chords within a LayoutUnit of the
curve and its band is read `s` rows wider and outset by `s`, the slack (a few
units; none for a path of whole-unit lines, which is its polygon exactly). Rows
read wider overstate most near a horizontal tangent, by up to `sqrt(2 r s)`
for a curve of radius `r` (the gate holds its path within 120 units, two
pixels; it measures 104). The fill rule never moves a band: every edge
borders the filled area under either rule. A capsule's long side is
`m len / dy` from its edge at a row, so `m len` is ceiled once (not `m`
times a ceiled length) and, on an edge wider than it is tall, the long side
answers only where its foot is on the edge (D1413: a flattened arc's
near-horizontal chords answered hundreds of units past their own ends; the
curved path's worst fell from 104 to 43).

**`shape()`, `polygon() round` and images (D1413).** `shape()` is read by
ONE reader for `clip-path` and `shape-outside` (`ex-shape-args`, the tape of
unresolved pairs a record keeps; `ex-shape-ops`, the tape against a
reference box as `nome.vectorpath` ops) and flattened as a `path()` is.
Its grammar is css-shapes-1's editor's draft as vendored, with A COMMA after
`from <position>` -- every example in the draft writes one -- and SVG's
semantics where the draft says `identical to that of an SVG Path`: a
`smooth` cubic reflects only a cubic's second control point, a smooth
quadratic only a quadratic's, and the starting point otherwise. One arc
radius takes a percentage of the box's direction-agnostic size, two of its
width and height; a tape SVG's arc arithmetic refuses takes the reference box
(never narrower). `polygon(round r, ...)` rounds each vertex with §3.1's
circle, its tangent distance clamped to half the shorter side, as a path's
arcs. A `<position>` of four values (two edges and their offsets) is read;
three values are `background-position`'s alone and the cascade refuses them.
An `<image>` (§4) is the picture the resolve phase fetched for the value like
any computed value's `url()` -- the resolver's outcome is the policy, and
Absent or Denied is `none` (§4: `as if the value none had been specified`)
-- bound by the host into `pj-project` as emission binds pictures (§5.6) and
decoded by kin's own codecs (`ic-image-row`, `fr-decode`: EXIF orientation
applied, a GIF's first frame; an SVG picture, a JPEG 2000 with opacity and
one past `fr-decode`'s four megapixels are not read and wrap the margin box).
A pixel counts when its alpha is GREATER than `shape-image-threshold`; the
record keeps each pixel row's first and one-past-last such pixel, which is
all a band needs (§2: a float takes everything to its shape's extreme), and
the picture is stretched over the content box. A pixel is an AREA: a band
meets a row only through its open interior, and its sweep is the points
nearer than the margin (`bb exclusion` holds images exactly without a margin
and to a unit with one). A gradient `<image>` is not read yet.

**The state a round is compared on is the page assignment of every BOX, in box
order, followed by one BAND DIGEST per box** (`rd-bands-digest`: nought for a
box with no bands). The digest is what keeps a round whose bands moved — and
whose text is therefore stale — from looking settled because no page did. The
page assignments are not hashed: the tie-break below needs a total order, and the
order it uses is lexicographic over this vector.

**It is indexed by box and not by fragment, and the difference is not
cosmetic.** A round's fragments are its own — breaking differently makes a
different number of them — so a vector indexed by fragment changes LENGTH
between rounds, and two states of different lengths cannot be compared cell
for cell. The box tree does not change: it is built from the `Document` and
the computed `display` values, neither of which a page number can move, so a
round that repaginates has the same boxes in the same order as the round
before it. A box that produced no fragment in a round has no page, and that
is a value in the vector like any other — a box appearing or disappearing
from the page IS a change of state and must not be invisible to the
comparison.

**A box's page is the page its FIRST fragment landed on.** A box that
fragments across pages is on several; the first is what a cross-reference to
it renders, which is what the loop is iterating to settle. FIRST means the
earliest page any fragment of the box is PLACED on (D1385): a table cell, a
flex item or a broken table's anonymous box is also laid out once to be
measured, and that fragment is in no page tree, so it is not the answer.

Box order is deterministic without further rules because the box arena is
append-only and built in tree order, and layout is bottom-up — a child is
complete before its parent exists, so nothing reaches back to renumber.

**Convergence compares the exact inputs to the next round.** Call the bands
read by round *n* `T(n)` and the bands it derives `B(n)`. The bands for each
paragraph contain its float restrictions and the inline edges of its physical
frames, in paragraph order. A page reference can also change the text read
by the next round.

* **`T(n+1) = T(n)` with stable page references settles the loop.** The same
  inputs reproduce the layout, so the projection can record the matching
  state without executing another round (D1069, D1113). `T(n)` is what round
  *n* READ: the page-local fit rewrites the bands a paragraph is broken
  against inside the round, so the loop also settles when `T(n+1)` equals
  round *n*'s bands as its text stage got them, not only as the fit left them
  (D1742: a paragraph banded mid-round by a float whose final place gives it
  none kept that band, every round read the same input and repeated the last
  exactly, and the loop ran to the rounds limit).
* **An exact repeat of `T(j)` for an earlier `j < n` identifies a band cycle.**
  A paragraph's changing float restrictions are pinned to their union
  over the cycle. Later rounds keep those restrictions and add any newly
  encountered float restrictions. Every line then avoids all of the float
  positions the cycle visited.
* **Frame edges always come from the current layout.** If a complete
  in-flow paragraph with preceding content moved to a later page, a repeated
  frame cycle can retain that unforced page break. The earlier page keeps its
  observed cutoff, and text on the later page rebreaks against its actual
  inline size. Each such cutoff can only reduce the earlier page's available
  main-flow room within that projection. A frame cycle that sets or lowers
  a cutoff starts the state history again, as a new pin or relaxation does;
  one that retains none changes nothing the next round reads, so its round
  is kept on the history like any other and its repeat is a cycle the
  tie-break below settles (D1960: dropping the history at every frame cycle
  hid a two-state cycle -- a paragraph split across a right and a left page
  of different widths, its widows moving the split -- until the rounds
  limit).

The state's band digest summarizes `T(n+1)`. If another kind of feedback
cycles, the loop can replay it to obtain the lexicographically smallest
state and that state's own fragment arenas. If one cycle's worth of replay
fails to reproduce the winner, the projection resumes comparing the states
it actually lays out. The same configured rounds budget covers ordinary
passes, frame corrections and winner replay. Exhausting it while the
layout is still moving reports the named rounds limit. That refusal is the
SDK's `limit` error named `rounds` (§8, *A library never panics*), never a
panic and never a half-converged document. A loop that drifts -- whose states
neither settle nor repeat -- reaches it too; D1742 found one that was a bug
and not a document: a line whose first unit fits no band (an inline-block
wider than the column) was shifted past a float BELOW it, where CSS 2.1 9.5
shifts a line only past the floats beside it, `until either some content fits
or there are no more floats present` (`fl-next-bottom-beside`); the float,
anchored after that full line, then followed it down two pages a round.

**Every page makes progress, or the page loop refuses** (D1754). Within a
round the page loop lays one page out from the break token and reads the
next token off it; on that path the token arena (every box's resume point
and consumed size, and the path summary) is the whole of what a page starts
from. css-break-3 4.4 requires progress -- content that cannot break
overflows rather than being deferred again -- and the engine guarantees it
in two ways. Each fragmentation rule takes at least its first unit, which is
the argument that the loop ends; and because that argument has been wrong
(B30: a column flex container whose continuation laid out an item it had
already finished, two pages a cycle, until the pages limit a hundred
thousand pages on), the loop also CHECKS it: if a page ends in the token
state an earlier page ended in, and every page from there on has the same
inline size and room, every later page repeats, so the loop stops at once
with the named refusal `pagination-stuck` -- the SDK's `refused` error
(§8), never a hang and never a hundred thousand blank pages. (Brent's
cycle check: the state after pages 1, 2, 4, 8 ... is kept as two hashes and
the page's rows, and a later page whose rows repeat that page's is hashed
and compared; a cycle of `l` pages begun by page `m` is refused by page
`2 max(m, l) + l`.) A pagination that progresses without ending -- a token
that changes every page but never finishes -- is not a repeat; it is
bounded by the `pages` limit (§5.5), a `limit` error. Both are faults in
nome's fragmentation, not in the document; `pagination-stuck` names one so
it can be found, reduced and fixed.

**The page-margin boxes are not part of a round** (D1110). Nothing a margin box
holds can move a box of the page AREA -- the area is the page box less its
margins, which `@page` decides and no content does -- so the sixteen boxes of
every page are laid out ONCE, after the loop has its winner, on arenas of their
own (`nome.margin`'s `mg-pass`): each generated box an element of a small
synthetic document with its own computed-text rows, box tree, text pass and
block layout, its `content` resolved for its page (`counter(page)`,
`counter(pages)`), its rectangle css-page-3 5.3's, and its glyphs painted after
the page's own contents (3.1). **One synthetic document a window of 64 pages**
(`mg-window-pages`, BG1c, D1638), not one for the whole document: a window's
margin boxes are built, laid out, painted into the tape and dropped before the
next window's, so what the pass holds is bounded by the window and its walks
over the boxes are the window's. Nothing a margin box holds reads another
page's, the paint order is node order (page order), the margin pictures' keys
are numbered across windows in the same order, and the ToUnicode pairs are the
windows' tables from the last window back -- the text pass walks the boxes from
the last number down -- each glyph at its first appearance, so the tape, the
picture keys and the pairs are the whole document's (an oracle build compares
them on every render). The state vector does not see them; a running
head that grew could not change a page's area, so it cannot make a round
differ either. **A running element** (css-gcpm-3 1.2, D1111) is the same
argument from the other side: `position: running(<name>)` is a computed value,
so the box tree leaves the element out of the page area whatever the
pagination (`lo-running`, read as `disp` is built), and the margin box that
names it with `element()` draws a CLONE of its subtree with the computed
values and lengths it had where it stood (every one: D1558 copies the
sparse extension's rows too, `mg-clone-sparse`, which the clone's arena
lacked, so `order`, `transform`, shadows, `outline`, `clip-path`, `filter`
and masks were dropped; its flex and grid containers' items are put in
order-modified order, `lo-order-items`, as an inline footnote's are) -- an assignment on the page of the
first box after it, chosen among a page's assignments by `nome.running`'s four
keywords. **A named string** (css-gcpm-3 1.1, D1112) is assigned the same way
-- `string-set` is a slot of the computed-text table, its value the strings and
`content()` of the element where it stands -- and `string()` in a margin box
picks one by the same keywords. **`start`'s "first element on the page"**
(css-gcpm-3 1.1.2; D2047): an assignment leads its page when no element's box
is on that page before it but its ancestors', and a box is on every page from
its first to its last -- so a block continued onto the page from the one
before (its fragment heads the page) is an element on it before a later
assignment it does not contain, which then does not lead, and `start` reads
the entry value there. The specification does not say how a continued
fragment counts; that is nome's reading. A continued ancestor of the
assigning element does not stop it leading, and neither does text before it
on its line. Each box's last page rides beside its first (`fr-box-last`)
into the running and string tables (`mg-on-page`; the index lists each
page's continued boxes, so the cost is what the boxes span), a window's
held and carried tables alike, and an outline title's `string()` reads its
placements' last pages (`ef-box-last`).

**A running element's positioned boxes** (D1987). css-gcpm-3 and css-page-3
are silent on them; nome reads css-page-3 4.2 (a margin box is a block
container whose content is laid out normally) as making the margin box the
running element's formatting world. Only the running element's own
`position` -- its `running()` -- is taken back to `static` in the clone; every
descendant's stands. An absolutely positioned box's containing block is its
nearest positioned ancestor inside the running element (CSS 2.1 10.1, an
inline one's rectangle as in the flow), and where there is none, THE MARGIN
BOX's padding box, not the initial containing block: the page area belongs to
the flow's box tree, and a box drawn there from a margin box would land over
the page's content. A `position: fixed` box's containing block is its margin
box too, whatever is positioned between (each margin box is its copy's
viewport: the copy is already repeated on every page that names it). A
relative box is shifted (9.4.3). The margin pass runs the flow's own steps
for them (`mg-position`: `rd-statics`, `rd-absolute-range`, the shift; the
widths first, `rd-abs-widths`), each margin box solved in its own frame.
The clone also keeps the writing mode and direction the cascade gave it where
it stood (`wmd`, D1989), orthogonal boxes sized as in the flow's prelude
(css-writing-modes-4 7.3, the page area as the initial containing block), and
a `box-sizing: border-box` block size is taken to its content box as the
flow's prelude does (`bm-resolve-blocks`, D1988). **A percentage height**
(D2008) in a running element -- `height`, `min-height`, `max-height`, and a
relative box's `top`/`bottom` -- resolves against the margin box's content
height where that is definite before its content is laid out (CSS 2.1 10.5,
10.7): always for a top or bottom box and a corner, whose height is the fixed
dimension (css-page-3 5.3.3), and for a side box whose `height` is not `auto`
(its specified height, clamped by its own `min-height`/`max-height`, which
5.3.2.3's ladder keeps). An `auto`-height side box shares the side by its
content's max-content height, so its height depends on content height and the
percentage behaves as `auto`. A relative box whose containing block is the
margin box ITSELF (in an inline running element) takes its percentage
`top`/`bottom` of the margin box's laid-out content height, in every margin
box (D2016): an offset is applied after layout and sizes nothing, so it closes
no cycle. `vertical-align: middle` or `bottom` (5.1) does not change that
containing block: the space the alignment puts above the content is carried
as padding, and the percentage is of the box's height with it. **A sticky box** (D2009) in a running
element is offset as the flow's (`sp-resolve`, css-position-3 3.4, the D1185
reading), against its nearest scrollport: a scroll container inside the running
element, else the MARGIN BOX's padding box -- the copy's viewport, the same
rectangle a fixed box there takes as its containing block, as the page area is
both for the flow.

**The passes after the loop are per page, the state carried from page to
page** (BG1b, D1637; the bulk-generator spike's §5 delta 7). Each pass the
winner's placements go through -- the placements themselves (`rd-place-page-in`,
a page at a time since D832), the line windows (`rd-line-windows`: the line each
paragraph resumes at), the repeated table groups' windows
(`rd-table-repeat-windows`: each box's first page and its chain of placements
on its group's first page), the fixed boxes (`rd-fixed-page`: none), the
absolute ones (`rd-absolute-paged`) and the margin boxes' running elements and
named strings (`rn-of-cursor`: where the page's assignments start and end) --
takes the state at a page's start and leaves the state at its end, and the
whole-document pass is a loop over pages. `placed` is in page order section by
section (the flow's, the footnote areas', the fixed boxes', the absolute
boxes'), so a page's placements are visited in row order (`rd-page-order`); a
list in which some box's pages fall along its rows is visited in row order
instead, the same answer. **What paints back is bounded, or the document is not
streamed.** An absolute box is placed when its inputs are final -- the flow at
its place in tree order and every fragment of its containing block (its
DEPENDENCY page) -- and paints on its containing block's page; a fixed box that
uses its static position paints on the first page with what the flow decided
where it stands; an assignment of a running element or named string may be on
a page before one an earlier assignment is on. The worst of these, dependency
less paint page, is the document's LAG (`pj-layout-lag`), and a streaming
emitter holds `pj-lag-window` pages (64, one emission window; the inventory
needs at most the number D1637 records) behind the flow. A document whose lag
is beyond the window is not streamed: its pages are held to the end, the same
bytes either way, decided from the winner's own layout and so the same on
every host. Today every document's projection is held to the end and then
emitted (BG1c's speculative emission is not built; D1638 records why and what
it waits for); the lag is the rule a streaming emitter will read. An oracle build
(`rn-bg-oracle` 1) checks each page form against its whole-document form
(`rd-line-windows-whole`, `rd-table-repeat-windows-whole`, `rd-absolute`,
`rn-of-sorted`) on every document it renders.

**The windowed projection: one page window of boxes, the rest summaries**
(BG2b-4b, D1715-D1717; owner 2026-12-15: for every document, not only shadow
hosts). After the cascade, which is done up front (its working arenas given
back once the box tree is built, D1702), what layout and paint carry from one
page to the next is sequential state -- the break token, counters, running
strings and named strings, float bands, pending table headers and footers,
footnotes, each paragraph's resume line -- which the passes after the loop
already carry page to page (above) and which BG2c summarises per host for
generation. The target is a projection that holds one WINDOW of `pw-pages`
pages (64, `pj-lag-window`: the look-back a streaming emitter already holds)
of layout-model rows, fragments, line records and paint inputs, emits it, and
gives those arenas back, so that its footprint is the input (the DOM and the
shared styles) plus a window.

*The plan* (`nome.pjwindow`, `pw-plan`) says, from the settled placements,
which boxes a window reads. A box is read on the pages its own placements are
on, widened by every descendant's (an ancestor is read while anything inside
it is); a box with no placement of its own, an inline-level box and a list
item's marker take their parent's pages too (a block's line boxes, its markers
among them, are painted on every page the block is on). For window `w` a box
is RELEASED when its last page is before the window's first (nothing the
window lays out or paints reads it), CARRIED when its pages straddle the
window's start (the ancestors' path, a table's repeated header and footer
groups, a running element), and OWN when its first page is in the window. The
plan records each window's carried and own boxes, so "a window's footprint" is
measured per document. *The oracle* (`rn-bg-oracle` 1, the BG gate build): for
every emission window, the window's page tapes are built a second time from
paint rows (backgrounds, borders) in which every released box's row is
poisoned (`pw-poison`), and must be the same tapes; over every tracked test
input this holds once markers and inline boxes take their block's pages (the
oracle found both).

*What keeps a window from being its own* (`pw-reasons`, a bit a feature, in
the projection's `info`, reported by `bb bg-stream`): `1` lag -- out-of-flow
boxes, running elements or named strings painting back further than a window
(`pj-layout-lag`): a HARD fallback, the whole-document path, decided from the
winner's own layout and so the same on every host; `2` page references
(`target-counter()` and its kin, SPEC 13 question 9): round *n* reads round
*n−1*'s pages, so a window's emission waits for the settle; `4` the loop laid
out more than one round (bands or references moved the text): windows are laid
out again each round, the settle and cycle tests comparing per-page digests;
`8` a table, flex or grid container whose pages cross a window: its used sizes
read every item's intrinsic ones, so its content is measured first (BG2d's
measure pass) -- the financial report's one auto-layout table is this case;
`16` a window would carry more than `pw-carried-most` boxes; `32` some window's
own boxes do not follow the window before's in rank order. None but `1` is a
fallback: each is work the windowed projection does differently. A
`counter(pages)` in a page-margin box is not a reason: margin boxes are laid
out after the loop from the final page count (D1110), and a window's page
streams wait for it or for the settle, which a streaming emitter holds anyway.

*The measure pass* (BG2d, D1723; `nome.tablemeasure`): an automatic-layout
table's column widths read, of its cells, only a SUMMARY its rows fold into a
row at a time -- per column the largest minimum and maximum of the cells
spanning only it, whether a cell originates in it, the largest percentage and
whether a length `width` names it (each a maximum or an or, so the order and
grouping of the rows do not matter), and every cell spanning two columns or
more (first column, span, minimum and maximum less the spacing crossed), kept
in row order because css-tables-3 3.8.3 distributes each over the columns as
the narrower spans left them. The widths are resolved from the summary
(`tm-resolve`) exactly as from every cell at once; production sizes every
automatic table this way (`tm-measure` over its built rows), and a windowed
projection folds the rows a window holds (`tm-fold-rows`) and gives their
layout back. A fixed-layout table reads its first row only (CSS 2.2
17.5.2.1). The BG oracle solves every table again from every cell and panics
on any difference.

*The measure pass, flex* (D1732; `nome.flexmeasure`). A ROW flex container
needs no pass: css-flexbox-1 9.3's line breaking is greedy and sequential (the
only state across a window's cut is the open line), and 9.7's flexible lengths
and 9.4's cross size read one line's items, so a line crosses no window except
as one carried box. A COLUMN container needs, from all its items, (a) its
shrink-to-fit inline size when it has one: the WIDTH SUMMARY, six cells -- the
largest outer min-content and max-content contribution and the run of floats
`in-fill-fold` keeps, and the sums `in-flex` takes -- which every column flex
container's intrinsic widths now come from (`in-fold-flex-kids` folds a window
of children); and (b) with a definite main size and flexible items, 9.7's
freeze loop over the line: a LIST, not a fold (a violation freezes items and
the rest are shared the space again), of six cells an item -- base,
hypothetical size, grow and shrink factors, used min and max -- in item order,
plus the line's main-axis margins, borders and padding summed in one cell,
which 9.7 reads only inside sums, so the loop over the items with none against
the line less that total is the loop as it was, in integers (`fm-resolve`,
`fx-resolve-at` exactly). Every column line resolves from it
(`bl-col-fold-items` folds a window of a line's items).

*The measure pass, grid* (D1733). COLUMN tracks (`nome.gridmeasure`) have the
table's shape: an item of span one in a track whose maximum is not flexible is
read by css-grid-2 12.5 step 2 alone, so it folds into its track's three
maximums (minimum, min-content and max-content contributions) and a seen bit;
every other item -- spanning, in or across a flexible track -- is kept, five
cells, in order, for 12.5 steps 3 and 4 and 12.7. `gm-size` gives the summary
back as items (one a track that saw any, then the kept ones) to `gt-size`, so
the tracks are what every item gives. ROWS (`blocklayout.kin`, `bl-gr-*`): the
row sizing of D1537/D1539 reads each item as six cells (first row, span, outer
size, floor, minimum contribution, kind: an item, a row subgrid's item, a
subgrid's own span), pass by pass (`bl-grid-rows-every`); an item of span one
is read only by the first pass (three maximums into its row) and by an
indefinite height's flex fraction, which for one row never falls as the outer
size grows, so per row the largest outer size, the largest floor and a seen
bit are its whole contribution, and the spanning items and subgrids' items are
kept in order. Every grid's columns and rows are sized from their summaries;
`gm-fold-items` and `bl-grid-fold-items` fold a window's items. The BG oracle
sizes every column line, column flex container, grid's columns and grid's
rows again from every item and panics on any difference. Reason `8` still
names every table, flex or grid container crossing a window: the windowed
projection that calls the folds is BG2b-4b (1).

*Given back now* (D1716): the text cache, before a loop that can lay out only
one round (`pj-one-layout`: no float, float shape, page reference or footnote,
and no varying page geometry on the named-page flow -- nothing then makes a
band or moves a reference, so round one settles and no pass after it reads the
cache; a guess that misses costs time, never bytes, and `bb bg-stream` fails on
one), and the table painter's copy of the whole model: a page's model of a
collapsed table is the model itself, changed in place from the table's saved
records and put back after its last page (`tp-orig-at`, `tp-page-end`), and a
cut between rows reads the whole grid's edge records from an arena of their
own.

*And since D1724-D1726*: the table painter's own model is a cell a box (a
SLOTTED model: a header, one record pointer a box, then the records;
`td-new-slotted`, read through `td-base` like the dense one) where it was a
zero layout-model row a box, and the intrinsic pass over the named-page
flow's raw model runs over the live model with the raw cells swapped in and
back (`fg-raw-swap-in`/`fg-raw-swap-out`, a log of the cells that differ)
where it took a dense copy of the whole raw model. Both answer cell for cell
what the copies answered. What a window-local numbering of the projection's
own arenas needs first is in D1726: the plan is made from the settled
placements, so the arenas the rounds fill can be numbered by window only once
the rounds themselves run over windows.

*And since D1734-D1736*: the named-page flow's frame model is a DELTA of the
source model. The flow (`fl-run`) lays its pages out on the frame and, where
the frame stands for the source in everything the flow reads of the source
(a flex column's direction, a table's record pointer and the model's tail:
none of those cells differ), with no footnote and a log of at most an eighth
of the model, holds the source only as the log of its cells that differ
(`fg-frame-lend`), the source's storage given back, and makes the source
again from the frame's storage and the log when it ends (`fg-frame-return`;
a second page geometry takes it back dense first, `fg-frame-unlend`). Each
frame the flow builds hands its three cells a box to `fg-adjust`
(`fg-frame-keep`, taken after the second content walk `fg-adjust` reads, the
frame laid out again where that walk wrote anything), so `fg-bands` and
`fg-windows` build only a geometry the flow did not; with no track to size and
no footnote the flow's facts are the projection's own, moved in and back.
Every answer is the copies' cell for cell; the BG oracle builds each handed
geometry again and compares every lent source with a dense one. *The windowed
round's oracle* (D1735): on the named-page flow over more than one window,
with no footnote and one layout, the flow is laid out twice more from the
settled round's inputs, once as it is and once with every box the window plan
released poisoned from each window's first page on (`fl-poison-window`: its
frame-model row, its facts and its lines' heights; released means its last
page is before the page ahead of the window, since a window's first page reads
the box the forced break before it followed), and the two must place
every fragment, page and page size alike -- so a round laid out a window at a
time from the carried state needs no released box's layout rows. What keeps
the windowed round from a document is named in `pw-reasons`: 64 a footnote,
128 a document not on the named-page flow, 256 a loop that may lay out more
than one round (floats, float shapes, page references, page floats, varying
geometry); each is today's whole-document round. The windowed round itself --
arenas numbered by window and given back behind it -- is not built (D1736).

*And since D1743*: the text cache is given back by the prelude's LAST pass,
not after it. A record has one reader -- the next text pass, which replays
a paragraph whose key holds -- and where the loop lays out one round the
cache goes before the round (D1716), so the records the prelude's last pass
made were never read. On the named-page flow with nothing a later prelude
pass is run for (no atomic inline, absolutely positioned, fixed or floating
box, page float, float shape, page reference, footnote or varying geometry:
`pj-text-final-ok`), the pass after the column widths is that last pass
(`tp-text-pass-final`): it replays what the passes before it recorded, breaks
the rest, records nothing (an old record is forgotten, `tc-unrecord`) and
gives the cache back when it ends -- records, index, taint and snapshot. Its
arenas are the recording pass's cell for cell; a pass after it that was not
foreseen breaks again what it would have replayed (time, never bytes), is
counted (`pj-text-final-missed`) and refused by the BG oracle. The cache's
rows are SLOTTED: one index cell a box and a `tc-stride` row only for a box
ever recorded (`tc-row-at`), where a record of a box numbered near the end
held a row for every box. So, in the windowed class, a window needs no
text-cache record at all: what the text pass hands the rounds is its arenas
-- every box's line index, line heights, text row, runs and intrinsic sizes
-- and the windowed round's oracle poisons a released box's line index, text
row and intrinsic sizes too. Those arenas stay whole-document while emission
reads every page's runs after the loop: producing them a window at a time
waits for speculative emission inside the round (BG2b-4b (3)).

*And since D1750*: what speculative emission would sit on is no longer a
whole-document copy. The run's highest point had been set BEFORE THE FIRST
PAGE: the flow's first frame (`fg-frame-keep`) was a whole copy of the source
model made while the source was held, two models live at once until
`fg-frame-lend` gave the source back. Where the flow lends the source (its
first frame), the source is now kept as a SNAPSHOT (`fg-snap`: each row as
the fields that differ from the row before it, a mask of 30 fields a cell
and their values, the cells past the last row as they are -- a quarter of
the model on the financial table), its storage given back, the source made
dense again from the snapshot as the frame's own exact arena
(`fg-snap-dense`) and the frame built over it (`fg-restore-self`, which
reads each box's seven source cells before it writes the box's row, then
`fg-layout-restored`, the rest of `fg-layout-model`, which reads no source).
Every question the copy answered is answered from the snapshot -- the delta
and the hold test (`fg-snap-delta`, `fg-snap-holds`), the lend's log of the
source's cells (`fg-frame-lend-snap`), the source dense again where the lend
is refused -- cell for cell; the BG oracle keeps the dense source taken
before the snapshot and compares the source made again with it, lent or
refused. And emission's two largest transients, which an emission inside the
round would add to the round's live set, are gone: the table painter's whole
copy of the border arena (`tp-page-edges` reads a side's space and colour,
which its walk never writes, bounded by the arena's length before the walk,
`tp-orig-side`), and `pf-box-rows`' arena of every unit's rows beside the
three arenas made of them (each unit's rows appended as they are made where
no executor runs the units). What still keeps a window's pages from being
emitted inside the round, read off every post-loop reader of the text pass's
arenas, is in the research note's section 20: a document's page streams name
`counter(pages)` (the financial report's "Page X of Y"), which no window
knows until the last page is laid out; `tp-plain-clusters` and the paint
inputs are whole-document walks in box order; and `Engine.Project` answers a
projection `Emit` may emit any number of times.

*And since D1758*: an arena is held at the size it reaches, and given back
where it is last read. Every peak of the run -- the host's box tree and
facts, the prelude's text passes, the flow's first frame, the passes after
the loop, the paint rows, the table painter, the pages -- had sat on a third
or more of capacity no cell used, because every arena grew by doubling, and
on arenas held to the projection's end that nothing after the loop reads. So:
`cells-reserve` (room for a length, held at once) is every target's, not Go's
alone -- the layout model and its facts, a text pass's records and the paint
rows reserve what kin already knows; an arena of 2^20 cells or more grows by a
quarter, not double (Go's own `append`), in all four ports; `cells-trim` cuts
an arena whose growth is over to its length (a projection's inputs at
`pj-project`, its outputs at the loop's end and at its return, the paint
arenas once built); and `pj-run` gives back the rounds' own arenas (states,
bands, pins, the page-local fit's and the sections' records, the text pass's
per-round caches) when the loop ends, the positioned rows where they are last
read, and the layout model, its facts and the text pass's line arenas before
the margin boxes (kept in the BG gate build, whose window-plan oracle lays the
flow out again from them). No cell of any arena changes, so the output is the
same bytes; what is left of each peak is in the research note's section 23.

*Windowed paint inputs (D1789).* PDF emission can use the settled
placements to build paint rows in 64-page windows. The projection remains
reusable. A source id still identifies the text, owner, placement and
paint step. Only the paint rows use the active window's slots. Bucket a
box once by the first window of its D1715 interval. Merge each bucket
with the previous window's survivors in rank order. Clear expired slots
before filling the next window. Canvas propagation sees the original
root and body. Keep the font sizes through the last row fill, including
for a lazy host whose other dead inputs were released.

A table keeps its grid, column lines, cut winners and page-model cursor
across windows. Resolve a winning side outside the window from its source
style. Build only the current placement interval's donor clips and edge
segments. A window without pictures uses the empty image and lattice
arenas, whose absent ids mean no picture. Once the window's tapes have
consumed the rows, its box subset, backgrounds, borders and radii may be
released. Later PDF lowering on this path needs no effect records.

Use the whole-document painter for direct display lists, SVG preparation,
non-PDF output, single-window jobs outside the oracle, effects and groups,
pictures, tags and controls, overflow and collapsed track clips, column
rules, grids out of window order, excessive carry or incompatible
placements. The BG oracle also tests eligible single-window jobs. For
each window it compares every tape and span with the whole painter and
with the whole painter after poisoning released colour and border rows.

*Single-use projection (D1805).* The public projection remains reusable.
For a document owned by a PDF render, the last round's band walk can also
supply the placement order for the lifetime test and the joined decoration
strips. After settlement, visit page roots in order in batches of at most
64 pages. Carry the next line of each paragraph, the first page of each
repeating group and the first five line-window values for each original
box and outgoing break. A repeated header or footer must use the matching
original values even when its first page belongs to an earlier batch.

Keep a directory in page order. An occurrence names a page, a source
box and a shared record of coordinates, fragment paint geometry and line
window. Sharing requires equality of every retained field. Keep the
block-strip axis along with the strip extent and offset. The table grid
and bookmark passes can read the directory directly. The glyph stream
retains source clusters and exact offsets. After margin layout, build the
ToUnicode lookup once. Expand dense placement, fragment, line and glyph
rows only for this batch, with text owners still in source numbering.
Mark plain clusters against the final lookup. Once the tape jobs join,
the tapes own all inputs needed by operator lowering and these dense
rows may be released. The directory and encoded streams still span the
document.

Require D1743's final text pass, one layout, a recorded frame geometry
for every page and D1789's paint eligibility. Extra placements, inline
paint rectangles, links, CSS pictures, positioned boxes, multicolumn
layout, math, decoration runs, clipping records and upright flags use
the ordinary projection. A large predicted final text pass may encode
its runs before the round. Restore dense rows on reflow or fallback.
The BG build compares the directory to the ordinary projection and
checks tapes with expired occurrences, shapes, line windows and glyph
segments poisoned.

*Projection prelude and round storage (D1809).* Once the viewport has
settled, a render may compact the layout facts. Preserve all fifteen
two-bit values and three full-width positioning fields. Values outside
that domain keep dense rows. Snapshot comparison, mutation, frame loans
and released-box poisoning must use the actual row width.

For a predicted final serial text pass without math or line clamping,
keep the same paragraph walk and glyph assignment order. Encode the
text boxes each batch wrote, including replayed paragraphs, and reuse
the dense run buffer. Close a batch at a paragraph boundary after
65,536 run cells or 1,024 text rows, or at the end. An individual
paragraph can exceed either threshold. Keep the per-box text index,
line geometry and intrinsic sizes for layout. A complex record must
recover the earlier runs without moving the current batch's offsets.
Parallel job output, math and clamp retries keep the ordinary pass.
The page batches used for paint are independent of this traversal.

A float-free single layout needs no band feedback if every page has a
cached frame and every cached width for each paragraph with lines
matches its nominal width. Otherwise compute all bands. When the flow
retains page trees, preserve trial fragments through state, break and
strip calculations. On the batch path, after counting slices, discard
fragments unreachable from page roots and relocate the roots and child
links together. The BG build checks the folded facts, dense run
reconstruction, full band result and the unpruned projection after
poisoning discarded storage.

*Retirement during named-page flow (D1813).* A render that predicts one
layout and the final text pass, with no flex or grid track regrouping,
can retire accepted page trees before settlement. A loan of the source
model must preserve the root offsets. Keep the first window until the
flow needs another page. Then fold each completed window, including
blank pages, in tree order. Accumulate each box's earliest reached
page and count slices over all accepted trial rows, including rows
unreachable from the page root. Keep only the previous page's box ids
and progress bases for token reset and geometry changes. Without a
reservation retry the layout may borrow the accepted tokens until a
geometry change needs a separate transformed copy.

The intermediate directory keeps physical origins per occurrence and
shares fragment geometry including baselines, progress and repeat
flags. Discard links and child ranges. After restoring the source
model, require D1805 eligibility and D1809's proof of empty feedback.
On failure, discard the directory and replay with the ordinary tree
before settlement. Joined strip offsets and extents are occurrence
properties. Apply them when expanding the current batch, never to a
shared shape. The BG build poisons retired rows, repeats the flow with
the whole tree and compares page state, slice count, feedback and the
final projection.

A completed layout table cell can omit unit spans, automatic inline
sizes and default visibility fields. Keep its block percentage writable.
Other parts and slotted paint records keep their previous forms. A
later change to an implicit field restores the full part. A single
text line with a shared baseline, a single bank of 256 glyph ids,
15-bit nonnegative x positions and one ASCII character per glyph
can combine the glyph, x and source with the plain bit. Any exception
uses the general run encoding. The BG checks compare both forms to
their dense inputs after poisoning the discarded rows.

**Counters, list numbering and quote depth follow the FLAT tree** (D1641).
css-lists-3 4.4 resolves counters over the element tree in tree order (an
element's counters from its parent and preceding sibling, their values from the
element before it), and css-content-3 2.4.2 runs quote depth in the same order;
the tree is the one boxes are built from (CSS Scoping 1 2.2): a shadow host's
children are its shadow tree's, a slot's are what it took, and a host's child no
slot took is in no tree and counts nothing. So a light `<li>` slotted between two
of a shadow `<ol>`'s own items is numbered between them, and `target-counter()`,
`::marker` numbers, `counter()` in generated content and the footnote counter all
read that order (`gn-plan`, over `fl-walk`). Chrome numbers the same (D1641's
fixtures). Before D1641 the rows walked the DOM, a host's shadow tree before its
light children.

**Inheritance follows the flat tree too** (D1646; CSS Scoping 1 2.2, CSS
Cascade 4 7.2): a slotted element inherits from the slot that took it, a slot
from its own shadow-tree ancestors and so up to the host, and a shadow root's
own child from the host. Every reader of an inherited or parent-relative value
climbs `dom/flat-parent` -- the specified-value walk (`cv-specified`: no
declaration, `inherit`, `unset`, `revert` past every origin), `var()` and
custom properties, `em`/`%` font sizes and the used lengths, relative font
weights, `match-parent`, writing mode and direction, container-query
containers, style sharing's classes (D1616/D1624: a class is keyed by its flat
parent's), and the text pass's climbs from a text node to the elements whose
decoration, link, relative offset and white space it takes. The flat parent is
a node field, `nf-flat-parent`, which `slots/assign` writes (-1 where it is
the DOM parent, so a document with no shadow root reads exactly as before).
Selector matching and `lang` stay on the DOM tree. Chrome computes the same
values (D1646's fixtures: a slotted `<li>` in a shadow `<ol>` is `decimal`; a
slotted span takes the colour, font size, `em` base, custom properties,
`currentcolor`, direction and writing mode of the shadow element around its
slot).

**Named counter styles are resolved in Kin** (D1180, Counter Styles3). Active
`@counter-style` definitions form one tree-scoped registry shared by list
markers, `counter()`/`counters()`, named strings, page margins and page references.
Cyclic, numeric, alphabetic, symbolic, additive, fixed and extends systems use
their declared negative, prefix/suffix, range, padding and fallback policies.
Only markers add the requested style's affixes. Extends inherits unspecified
descriptors; all cycle members independently extend decimal. Fallback cycles
are checked per value. Predefined aliases and fallback edges resolve active
names too. Inherited list-style references retain their declaring tree.
Representation output is bounded at 4,096 code points with fallback, supporting
the required 60; empty symbols remain valid without work linear in the count.
`speak-as` is ignored; string and identifier symbols are supported. Hosts
continue to carry arenas and perform I/O. See
[the algorithm and browser observations](docs/research/css-counter-rules.md).

**The tie-break is the smallest state in the cycle, lexicographically.** Its
one required property is that the answer must not depend on where the cycle was
noticed, which is why it is a property of the SET of states in the cycle rather
than of the round the engine happened to be holding when it saw the repeat.

`nome.settle` owns state comparison and the tie-break. `nome.round` owns band
history and float pinning. `nome.projloop` runs the rounds, applies frame
corrections and enforces their shared budget.

The IR is the single most important artefact in this project, because it is the
**cross-language equality gate**: the same document, projected on four
languages, must produce byte-identical serialized IR. §7 is about what that
costs.

### 2.3 Stage 3 — Emission

`Projection` → bytes. PDF first; the stage is defined so that other backends
are additions rather than rewrites.

* **Paint order** per CSS stacking rules: stacking contexts, `z-index`,
  floats, inlines, the lot. An inline-level box that is positioned or makes a
  stacking context (`opacity`, a transform, …) is its own painting unit at
  Appendix E's step 8, an inline picture's background, border and picture
  together, never part of its line at step 7 (D1169, D1374); so an opacity
  group holds exactly that element and its descendants. One in its line
  paints its background, border and then its picture there, in tree order
  (Appendix E 7.2.1.4.1, D1563). A flex or grid item
  that is a block box paints as an inline-block (css-flexbox-1 5.4, css-grid-2
  9.5; D1531): atomically, in its container's content phase, after every
  in-flow block's background -- a block after a cut grid paints under its
  items' overflow. So does an inline-block, `inline-flex`, `inline-grid` or
  `inline-table` (Appendix E 7.2.1.4.1, D1590): in its line, its own
  background and border first, then its block descendants' backgrounds,
  then its content; it was transparent to paint, and a block child's
  background went under it to the enclosing context's step 4.
  ORDER-MODIFIED DOCUMENT ORDER (D1555, css-flexbox-1 5.4, css-grid-2
  8.5): a flex or grid container's items are laid out, fragmented and
  painted in ascending `order`, document order among equals. The box tree's
  child run of each such container is sorted once, stably, before layout
  (`lo-order-items`, in the hosts' existing box-tree fix-up call), so line
  collection, auto-placement, break and page-value propagation (D1414,
  D1550, D1553's first and last items) follow it; an absolutely positioned
  child sorts as `order: 0` and a legacy `-webkit-box` reads none: its
  items sort by `-webkit-box-ordinal-group` instead (D1841, the
  Compatibility Standard's mapping to `order`; a positive integer, initial
  1, the key the group less one, so a group-1 item sorts with an anonymous
  one), which a flex or grid container's items do not read. A vertical
  `-webkit-box` is the line-clamp flow-root (D1321) and is not reordered. Paint reads `tree order` as box
  index order, and indices are fixed in document order, so the paint order
  takes a RANK a box (`lo-order-ranks`, `pa-order-ranked`): the ranks each
  reordered container's item subtrees held are dealt out again in the sorted
  order. IT IS NOT THE READING ORDER (5.4.1): the structure tree stays in
  TREE order -- the FLAT tree's, a slotted node at its slot (D1641) -- (built
  by the node walk; `st-logical-order` repairs captions), so a tagged PDF, speech and text
  extraction by structure keep the source order; the content stream follows
  the paint order.
  The stacking-context triggers are CSS 2.1's two (the root; a positioned box
  whose `z-index` is not `auto`) and every later one, each fed to Appendix E
  as a positioned box with `z-index: 0` where `z-index` was `auto` (D761):
  `opacity` below one, `transform`, `perspective`, `transform-style:
  preserve-3d`, `filter`, `backdrop-filter`, `clip-path`, `mask`,
  `mix-blend-mode` other than `normal`, `isolation: isolate`, `position:
  fixed` and `sticky`, layout or paint containment (`contain: layout`,
  `paint`, `strict`, `content`, and `container-type: size`/`inline-size`,
  which applies layout containment), and `will-change` naming a property
  any non-initial value of which would make one on that element (so
  `will-change: z-index` only where `z-index` applies, `transform` only on a
  transformable element). `z-index` applies to positioned boxes and to flex
  and grid items, which it makes positioned `as if position were relative`;
  on any other box a declared value is dropped. Layout and paint containment,
  `perspective`, `preserve-3d`, a non-root `backdrop-filter` and the
  `will-change` names that would do the same contain fixed and absolute
  descendants (`will-change: position` only absolute ones); layout and paint
  containment make a block container a flow root; paint containment clips
  each `visible` axis as `clip`, the root's too. Containment does nothing on
  a non-atomic inline, an internal table box other than a cell, or an
  internal ruby box (css-contain-2 3.2, 3.4; `nome.stacking`, D1436).
* **PDF writer**: object graph, cross-reference table, content streams, page
  tree, resource dictionaries. A background tile is a tiling pattern whose
  `/Matrix` is the tile's CTM relative to its parent stream's default space
  (ISO 32000-1 §8.7.3.1): on the page, the page area's left shift and every
  enclosing transform; inside a group's form XObject, only the transforms
  opened inside the form, the form's space being the CTM at its `Do` (D1374).
  A colour byte -- an `rg`/`RG` channel, a `/ca` or `/CA` alpha, a shading
  function's stop colour, a form field's `/DA` colour -- is written as the
  byte OVER 255: nought is `0`, 255 is `1` exactly, and every byte between
  is rounded half up to four decimal places by integer arithmetic, trailing
  zeroes dropped (`0.502` for 128). That is within 0.00005 of b/255, so a
  reader that multiplies by 255 and rounds gets every one of the 256 bytes
  back, and a solid fill rasterises to the same pixel as an image of its
  colour (D1408; before it a byte was over 256 and white was `0.99609375`).
  A CMYK ink or an ICC colour component is its thousandth (`0.25`, `1`).
  EVERY CONTENT STREAM SAVES AND RESTORES IN BALANCE (ISO 32000-1 §8.4.2,
  §9.4; D1508): a page's contents, each form XObject (a group cut from the
  page at its ungroup), tiling pattern and Type 3 glyph pairs its `q` with a
  `Q` in that same stream, never restores below its own first state, and
  keeps both out of text objects. A clip or transform scope that spans a
  group's two ends opens before the group's form and closes after its `Do`
  (a sliced fragment's band, D1296); a scope whose opener the writer
  refuses (a malformed transform or path) still writes its `q`, so the
  paired `Q` restores what it saved. A transform matrix is written as the
  display list holds it, an entry clamped to PDF/A-1's real bound (32,767)
  and a translation to `vp-limit`, never refused for its size (D1514; until
  then an entry past 2048 drew the box at scale 1); a `clip-path: polygon()`
  vertex past `vp-limit` cuts the polygon to the square 65,536px either side
  of the origin (exact for straight edges, either fill rule) rather than
  making the whole path an error and the content unclipped. If the usual
  ellipse builder cannot represent a positive-radius CSS circle or ellipse,
  sample its quadrants in wide arithmetic and cut the resulting polygon to
  the same square (D1824, CSS Masking §5). Any other CSS clip path still
  past `vp-limit` before the box's transform (`path()`, `shape()`,
  `inset()`, `xywh()`, `rect()`) has its cubics flattened and each subpath
  cut to that square; a `path()` whose numbers pass the limit at 1,024
  units a pixel is read again in LayoutUnits, past 2,097,152px in whole
  pixels (D1834). A path holding `vp-error` is still refused. A clip path
  whose image through the box's transform passes the limit (a cut path
  under `scale(3)`) is taken through it in 64 bits and cut in the page,
  and a far `path()` is cut there rather than before it, so a transform
  that shrinks (`scale(.001)`) no longer draws the square's edge on the
  page (D1836). An SVG `<clipPath>` named by `clip-path: url()` is cut the
  same way: a child whose lengths pass the limit at 1,024 a user unit is
  read in LayoutUnits (or whole units past 2,097,152) under a transform
  scaling it back, and each child curve whose image in the page (through
  its own, the clipPath's, `objectBoundingBox` and the box's transforms)
  passes the limit is written cut in the page, the transforms round it
  popped and pushed again; one inside the clipPath's own clip-path is cut
  in that mask's frame, offset back when the frames between only
  translate (D1836). An SVG element's own clip -- `clip-path` on a shape,
  a `<g>` or the `<svg>` root of an inline SVG or an SVG image -- is read
  the same way, and the painted picture's clip masks are cut once painted,
  each in the frame the picture draws it in (every transform round it; the
  picture's own frame stands for the page's), a cut offset back into a
  frame that translates it cut again to the limit's own square there; an
  inline SVG's geometry attribute past the limit (`<rect width=300000>`)
  is a presentation hint read in whole units (D1850; until then the child
  drew nothing and the clip took all the content). The cut code is
  `nome.farclip`, below both clip writers. A point past 2^40 path units
  (1,073,741,824px) on the way is not cut. A clip or mask whose geometry the page still cannot
  hold (it does not resolve into the page, or its paint has no bounds
  there) is drawn under the empty clip, so its content is not shown --
  CSS Masking §5.1 (a child that cannot be rendered adds nothing) and
  §7.1 (a mask image that cannot be displayed is transparent black) --
  and is not a render error (D1835; until then "HTML mask lowering
  failed"); an image a mask cannot convert still refuses the output
  (D1166). A PICTURE (a gradient, an SVG image, a mask's raster) whose
  tile or box passes `vp-limit` (`mask-size: 300000px 30px`, a background
  or `<img>` that large) is painted 16 times smaller (1,024 past
  2,097,152px) under a transform that scales it back, a gradient's
  lengths, stops and box still resolved at its own size, an SVG with a
  viewBox scaled onto the smaller box, one without drawn unscaled in a box
  cut to the limit; a picture that still cannot be prepared (an SVG drawn
  more than 2,048 times its size, D1514's bound) is not drawn, and in a
  mask its layer is transparent black (CSS Masking 1 §7.1), never an index
  into the image rows (D1842; until then "index out of range [-7]" failed
  the render).
  `kin/scripts/qbalance.py`
  checks it in `bb conformsweep` and on every after-arm PDF of the
  inventory; `bb engine`'s D1508 rows on the shapes that broke it.
  A COMMAND THAT DRAWS NOTHING IS NOT WRITTEN (D1559): a fill or curve fill
  whose every subpath lies on one horizontal or one vertical line (a 0px-wide
  or 0px-tall box's background, a border band of no width, an SVG `<line>`'s
  fill) and a background tile with no area are skipped whole, artifact marks
  included, since ISO 32000-1 §8.5.3.3 paints no pixel for them and Poppler
  drew each as a one-pixel hairline; a clip whose path encloses nothing (a
  0px-wide `overflow: hidden` box or `clip-path`) is written
  `0 0 0 0 re W n`, the same empty region in the form Poppler keeps empty,
  so its scope stays balanced and tagged (`pd-draws-nothing`,
  `dl-encloses-nothing`, `vp-encloses-nothing`, `pg-empty-path`). An image
  into an empty rectangle is written as before (Poppler draws nothing), and
  a gradient over no area never reaches the writer (`nome.dlbuild` and
  `nome.svgpaint` drop it).
* **Fonts**: embedding and subsetting, `CIDFontType2` / `CIDFontType0`, `ToUnicode`
  for extractable text. A CFF face is embedded as the bare CFF
  (`FontFile3` `/CIDFontType0C`). A name-keyed CFF keeps its glyph ids, a
  dropped glyph emptied to `endchar`. A CID-keyed CFF (the CJK packs, D1360)
  is renumbered over the kept glyphs and its charset maps each new glyph id
  to its ORIGINAL GLYPH ID AS ITS CID, so the codes, `/W`, ToUnicode and
  CIDSet written in glyph ids stay right (ISO 32000 §9.7.4.2 reads a
  CID-keyed program's CIDs through its charset); the Font DICTs no kept glyph
  uses are dropped and the FDSelect renumbered, and every global or local
  subroutine no kept charstring reaches is emptied to `return`, keeping the
  counts and so every call's bias. A program the subsetter cannot read
  (Type 2 arithmetic operators, `seac`, an unknown FDSelect format) is
  embedded whole.
* **Images**: JPEG and JPEG 2000 pass through as `DCTDecode` / `JPXDecode`
  **without re-encoding**. **So does a PNG that has no alpha channel**:
  §7.4.4.4's `/Predictor 15` *is* PNG's filtering, so a non-interlaced PNG's
  `IDAT` is already a `FlateDecode` stream a reader reconstructs byte for
  byte — there is nothing to decode and nothing to re-encode. A PNG whose
  alpha is a *channel* is taken apart, because PDF keeps the alpha in a
  separate `/SMask` image and PNG interleaves it with the colour; a PNG
  whose transparency is a `tRNS` chunk still passes through, with the mask
  written beside it. Other supported raster formats are decoded and
  re-encoded as `FlateDecode`. A re-encoded JPEG is both slower and
  worse-looking, and a document engine that does it will be noticed.
  Current integration: PNG, JPEG, JPEG 2000, GIF, WebP and the static SVG image subset reach pages through resource resolution
  and emission (`rp-image`, `ic-image-row`). PNG, GIF and WebP have pixel decoders
  (`nome.pngread`, `nome.gif`, `nome.webp`); JPEG and packaged JPEG 2000 have header readers
  for pass-through (`nome.jpeg`, `nome.jp2`). A GIF prints its FIRST FRAME on
  its logical screen (the natural size): one palette index a pixel under an
  `[/Indexed /DeviceRGB hival lookup]` space, and an 8-bit `/SMask` where §23's
  transparent index or uncovered canvas shows through; later frames, delays and
  disposal are not played (B6). A JP2 file goes in whole as `JPXDecode` with no
  `ColorSpace` and `SMaskInData` when its `cdef` box names opacity; a bare
  `.j2k` codestream is refused by `jx-status` and paints nothing, and a PDF/A-1
  claim refuses `JPXDecode` by name (`PDF/A-1 forbids JPXDecode`; ISO 19005-1 is
  PDF 1.4). A JPEG's EXIF Orientation (APP1, TIFF tag 274) is honoured as
  css-images-3's initial `image-orientation: from-image`: 5-8 swap the natural
  size, and the picture is drawn through a Form XObject whose matrix turns or
  flips it in the unit square, so every occurrence (an `img`, a background tile,
  a border image) is turned while the JPEG still passes through whole. B23: a
  PNG's `eXIf` chunk and a WebP's RIFF `EXIF` chunk (with or without APP1's
  `Exif\0\0` prefix) carry the same TIFF Orientation (`nome.exif`); those
  pictures are decoded anyway, so the orientation is applied to the SAMPLES
  (`ic-orient-samples`: 8-bit RGB and an 8-bit mask where any pixel is not
  opaque) and PDF, PNG and SVG output need nothing more; a picture past
  `fr-decode`'s pixel cap keeps its stored orientation. `image-orientation:
  none` (css-images-3: "oriented as encoded"; inherited; content and decorative
  images alike) is a sparse computed slot (`ut-image-plain`): the element's
  natural size is the stored one (`rp-oriented`, from the raster info's stored
  size, cells 4-5) and its picture rows are built plain (`ef-plain-pictures`
  reads the paint arenas' ids back to their elements; plainness is part of a
  row's identity) -- a JPEG's cell 12 is 0, drawn with no Form, and an SVG page
  leaves its EXIF APP1 segment out. `<angle>` and `flip` are read as
  `from-image` (deprecated, optional outside CSS-PRINT). WebP implements RIFF/VP8X, VP8L transforms/cache/backreferences,
  VP8 key frames and ALPH filtering/compression in kin; decoded RGB uses
  `FlateDecode` and nonopaque alpha uses an eight-bit `SMask`. Animated WebP
  prints its first frame on a transparent canvas at the ANMF offset; the ANIM
  background is a hint and later frames/timing/disposal are not played.
  VP8 selects nearest 4:2:0 chroma and libwebp's fixed-point BT.601 rounding
  (pixel-exact against `dwebp -nofancy`). Decode admission limits and independent
  Chrome/libwebp evidence are in `docs/research/webp.md` (D1162).
  BMP and TIFF image decoding remain unimplemented. SVG stays vector through document-local Form XObjects; it has no raster decoder.
  `image-rendering` (D1184) is inherited through HTML and SVG image occurrences.
  `pixelated`, `crisp-edges` and legacy SVG `optimizeSpeed` select explicit PDF
  `/Interpolate false`; `smooth` and `optimizeQuality` select true. `auto` keeps
  the default entry absent. This is the PDF reader's reconstruction hint; PDF
  does not encode the intermediate integer enlargement specified for pixelated.
  Display-list scopes 45/46 carry the preference until native resources resolve;
  those scopes disappear before PDF operators and font/resource scanning.
  One encoded asset may have independent sharp/smooth XObjects. Native SVG paths
  and text stay native; the hint reaches its raster image descendants. Sampling
  keeps encoded bytes, palettes, alpha masks and JPEG inversion intact. Under a
  PDF/A claim `smooth` is written as the default (the `/Interpolate` entry
  absent) rather than refused (D1385): the hint asks the reader to resample,
  which ISO 19005 forbids, and dropping it leaves the samples unchanged. See [image sampling evidence](docs/research/css-image-rendering.md).
* **Colour**: device and ICC-based spaces, transparency groups, blend modes,
  soft masks; device CMYK, conversion to an output intent and PDF/X (below).
* **Structure**: link annotations from `<a href>`, outlines from headings,
  tagged PDF from the box tree's semantics. A link's annotation is one
  rectangle a fragment of it, written where the fragment shows (D1502): cut
  to the band a fragment shows on its page (a slice, a copy of an absolute
  box on a page it reaches) and to the page box -- to its bleed area on a
  one-up PDF page with a bleed, its own sheet (D1586) -- and not written where
  nothing is left -- as paint clips the run and as Chrome's PDF writer does
  (Skia intersects the rectangle with the clip and drops an empty one).
  And cut by the clips paint draws its text through (D1529,
  `db-link-clip`): the padding box of every box up its paint chain whose
  `overflow` clips (or `contain: paint`), on the axes it clips, and the
  bounds of a `clip-path` shape -- of an SVG `<clipPath>` named by
  `clip-path: url()` too, the union of its children's bounds through their
  transforms (D1851, `kb-bounds`: a bounding box, not the outline; a
  clipPath's own clip-path does not narrow it, and a clipPath of text
  alone, which the HTML clip path draws without fonts (so nothing of the
  box shows), gives no bounds: the link is not cut).
  Under a CSS transform the rectangle is its
  bounds through the box's matrix (D1531, `db-link-map`): the clips of and
  below the transformed box cut it in that box's space, those above it and a
  `clip-path`'s (recorded in the page's space) after; /QuadPoints are not
  written. In a document with an inline SVG `<foreignObject>` the walk still
  stops at a transformed box (the emitter maps those links itself). An empty
  basic shape (`inset()` past its box, `circle(0)`) is an empty clip: nothing
  of the box is drawn and no link is written (D1531).
  Outlines come from css-content-3's
  `bookmark-level`, and "from headings" is nome's user-agent sheet giving
  `h1`–`h6` levels 1–6 after HTML's own rules — so an author's `bookmark-level`
  on any element, or `none` on a heading, decides as it would anywhere.
  The outline title comes from `bookmark-label` (CSS Content 3 §8.2).
  Literal strings, `contents`, `content()` with text, before, after,
  first-letter or marker, element counters, and attributes concatenate in
  declaration order. `string()` uses the named-string assignments of the
  destination page. Quote controls use the originating element's inherited
  `quotes` with depth local to the bookmark title. A leader contributes
  its pattern once, with line-break characters removed. A same-document
  `target-text()` uses the target's text, generated before or after content,
  or first letter. Generated before or after content is its pseudo-element's
  box's text wherever that box is (D2035): an element with a block child
  holds its inline run, the `::before` box among it, in an anonymous block
  (CSS 2.1 9.2.1.1), and a content list's `target-text(url, before)` and an
  eager window's forward table (D1944) read it there, as the outline reads
  the generated node. Text sources include the authored alternative of HTML
  images and generated content groups, including empty alternatives
  (D1334). An in-document `target-counter()` or `target-counters()` is the
  named counter at the target element, formatted as in generated content
  (D1362). A target's `page` counter is that counter's value on the page
  the target's first box lands on (the reading generated content's page
  references take), after the page contexts' resets and increments, and
  `pages` is the total; a projection carries the per-page values in its
  geometry only when a page context sets the counter (B12). An element with
  no box of its own -- `display: contents` (a slot), whose contents take its
  place -- has its outline entry at the first placed box of its flat
  descendants (its `::before`'s, a child's), before theirs, the outermost
  first (D2018). A page reference to a node with no placed box of its own
  reads the first placed box at or after it in tree order: a contents
  element's is its contents' first, an empty one's or a `display: none`
  one's the next box, as a named string's assignment reads (css-gcpm-3
  1.1.1, `would have been created`). Nodes made after the tree (a
  pseudo-element's span, `<details>`' shadow tree) count at their nearest
  ancestor made in it, not at their ids (D2019), and so they do where a
  named string or a running element with no box of its own is assigned
  (D2036: a boxless `<span>` after a `<details>` was assigned on the
  details' page). A target inside inline
  content -- an inline element with an `id` or a `bookmark-level` -- is on
  the page of the LINE holding its first character (the first whose owner is
  the element or inside it, or a node after it in the tree), so an empty
  `<a id>` is on the line of what follows it, or its paragraph's last line
  (D2023): the text pass writes that line where it breaks the paragraph, and
  each round reads the page of the paragraph's fragment holding the line (a
  fragment holds the lines from where the one before stopped). A link to it,
  and its outline entry, land at the top of that line on that page, unless a
  placement of its own (an inline box something paints) is there to land on
  (D2024); the places ride in the geometry (`pcx-inline-anchor-marker`). A
  target inside an in-flow atomic inline (an inline-block, inline flex, grid
  or table container, whose own lines are laid out after the loop), of any
  kind -- an inline element, a flex item, a block -- and such an atomic
  itself, is on the page of the line of its parent's paragraph holding its
  outermost atomic ancestor-or-self (D2033): an atomic is monolithic, so that
  line's page is the target's. A link to an inline target there, and its
  outline entry, land on the target's own line inside the atomic, which is
  placed by the time links are written. A target at or in an ABSOLUTELY
  POSITIONED or FIXED box laid out on its own -- in no in-flow atomic, or one
  whose containing block (its nearest positioned ancestor) is outside that
  atomic, which then does not hold it -- is on the page the box is placed on,
  which the rounds read from CSS 2.1 10.6.4 (D2040): with `top` and `bottom`
  both `auto`, its static position, the line holding the atomic around it or
  its own placeholder's line; with `top` set, the first page of its
  containing block (that block's line, for an inline one); with only
  `bottom` set, the block's last page; a fixed box, or one of the initial
  containing block, the first page. An offset that carries the box past its
  containing block's first page -- `top: 900px`, a percentage inset, a
  `bottom` box taller than the room above its block's end -- is followed
  after placement (D2050): once the projection is done, where a page
  reference's target is at or in such a box and the box's first placed page
  is not the page the references named, the projection is run again with the
  placed page as the target's (each pair's, in `xp-inline-anchors`), until
  the placed pages are the named ones; overrides that repeat are a cycle and
  the least of them stands (SPEC 2.2.1's smallest state), and the runs are
  bounded by the rounds limit (`lk-rounds`). Only a document with a page
  reference to a target in a self-placed out-of-flow box whose placement
  differs runs again; a window declines (`pl-abs-feedback`, 128; a window
  with such a box already declines 56). Its link and outline entry are its
  placement's.

  Tagging is opt in through the existing output settings: `pdf-ua: yes`
  (`NOME_SETTING_PROFILE_UA=1` at the port), or a PDF/A level `a`, requests
  the structure required by that profile. The default writes the same
  untagged bytes. Selecting a profile applies the implemented profile checks
  below; it does not by itself certify full conformance. P6.7 tracks the
  remaining rules and external validation. The structure
  walks the box tree in document order, retaining semantic ancestors through
  anonymous boxes, `display: contents` and split inline boxes. Each content
  run has a logical owner and a per-page MCID; opacity forms have their own
  ParentTree scopes and MCR `/Stm` references. The ParentTree's number tree
  is written from the marks bucketed once by their key -- the page, or the
  form after the pages -- each key's marks in tree order (`st-parent-nums`,
  BG1c, D1638): O(keys + marks), where it scanned every mark for every page
  and form. TJ segmentation stays inside
  each owner's marked-content sequence. Tagged output packs the structure
  dictionaries into deterministic Flate-compressed PDF 1.5 object streams,
  at most 200 dictionaries per stream, and uses a cross-reference stream.
  Object numbers and logical references are preserved. This storage choice
  does not change the default untagged output.
  Document and element `lang` become
  `/Lang`, and standard roles need no custom `/RoleMap` dictionary.
  Page-margin boxes, running elements and page numbers are pagination
  artifacts, with Header/Footer subtypes for top/bottom contexts. Backgrounds,
  rules, borders, text decorations and leaders are artifacts without MCIDs.
  Images and figures use nonempty `aria-label` before `alt` for `/Alt`;
  an explicitly empty image alternative makes the image an artifact.
  Generated-content alternatives after `/` label the whole resolved content
  list, including image lists, without contributing visible characters.
  Strings, `attr()` and counters can supply that alternative. Logical source
  text becomes UTF-16BE `/ActualText` on text elements, preserving bidi,
  ligatures and supplementary characters independently of visual TJ order.
  Definition lists group terms and definitions into `LI` elements containing
  `Lbl` and `LBody`, including multiple terms or definitions in a group.
  The group is made of FLAT siblings (D1647), a slot seen through: a `dd`
  slotted after a shadow `dt` is that term's definition.
  Formatting whitespace between list items and table groups, rows or cells
  creates no semantic child; any such paint is an artifact.
  Grouping elements hold only what PDF/UA-1 7.2 lets them (D1416): an `L`
  holds `L`, `LI` and `Caption`, an `LI` holds `Lbl` and `LBody`. Content
  in a list that is not an item -- text, a `p`, the content of a custom
  element (which has no type of its own and passes its content through),
  a pseudo-element's content -- is wrapped in an `LI` and `LBody` of its
  own; an element of no type laid out as a list item (a custom element
  with `display: list-item`) is itself the `LI`, its marker the `Lbl`. A
  `div` in a `dl` is its name-value group, one `LI`. `menu` is an `L`; an
  `li` outside any list is a list of one; a `dt` or `dd` outside a `dl` is
  a `Div`. A `Table` whose only row groups are a head or a foot writes them
  as its `TBody`. Ruby base text is an `RB`.
  URI and internal links have `/Link` structure elements; every painted
  annotation rectangle has an `/OBJR` in that element, a source `/Pg`, and
  an annotation `/StructParent` whose ParentTree entry points back to it.
  Wrapped and multi-page annotations share the link's logical owner.
* **Fillable forms** (D1294): a job setting, `forms: static | interactive`,
  for the same reason sheeting is one -- the same document made fillable is the
  same document. `static`, the default, prints D1187's control marks and writes
  no interactive form. `interactive` makes each placed control an ISO 32000-1
  §12.7 field with a widget annotation and one `/AcroForm` dictionary with
  `/NeedAppearances false`. **The appearance is the static paint, moved, not
  redrawn**: emission takes the commands the control's boxes drew on its page
  (the value glyphs of a text, choice or push-button control; the whole native
  mark of a checkbox or radio) off the page's content stream and writes them as
  the widget's `/AP /N` Form, repeating the clips and transforms they were drawn
  under; a button's other state is its native mark with the checkedness
  flipped. So the printed page is the static page and an edited field has no
  stale value under it. Names follow `name` as the §12.7.3.2 dotted hierarchy,
  coinciding names split one level down. All of it is kin (`nome.formfield`,
  `nome.acroform`, `nome.emitloop`, `nome.pdfdl`); hosts only spell the
  setting. Tagged output with a control refuses `forms-tagged-pdf` until widget
  annotations can be nested in `Form` structure elements (PDF/UA 7.18.4), and
  n-up refuses `forms-imposition`. See [settings](docs/settings.md#fillable-forms).
* **The job's files, keys and packing** (D1300): what a job carries that is
  not a number -- files to embed, passwords, a permission list, a Factur-X
  profile, object streams -- is a table the host builds on its config ONLY
  through kin (`nome.pdfjob`'s `jb-set` and `jb-attach`, which check every
  value) and hands to emission; a host never reads its layout. Attachments
  are embedded files (ISO 32000-1 §7.11.4, MD5 `/CheckSum`, `/ModDate`) and
  associated files (ISO 32000-2 §14.13 `/AF`, `/AFRelationship`); with
  `factur-x` under PDF/A-3 the XMP declares the Factur-X extension schema and
  its `fx:` properties. **Encryption is a pass over the finished file**:
  `encryption: aes-256` writes the file in the clear, then `nome.pdfcrypt`
  rewrites each top-level object -- every string and stream sealed with
  AES-256-CBC under a fresh IV (revision 6 has no per-object key), each
  stream's `/Length` made the sealed length -- and appends the `/Encrypt`
  dictionary (ISO 32000-2 §7.6.4, Algorithms 2.B, 8, 9, 10) and the
  cross-reference stream in the clear. SHA-2, MD5 and AES are kin
  (`nome.digest`, `nome.aes`), so four hosts agree byte for byte. The
  randomness is the one thing a host answers, and it answers it as an INPUT
  (D1415): at an encrypting emission the host reads 32 bytes from the engine
  config's Entropy port (§8; the platform's CSPRNG by default) and puts them
  in the emission job, and kin mixes them with the file identifier into an
  AES counter-mode generator. No link form reads a process-wide source. A
  config's fixed source (a seed's eight bytes, repeated) is for tests and is
  not refused -- it makes the file a pure function of document and seed,
  which is what the gates compare -- so a production embedder keeps the
  default; the CLI and the test drivers set it from `NOME_FIXED_ENTROPY`.
  `wasm32-unknown-unknown` has no CSPRNG, so its embedder supplies one (B22):
  the module's configs read random bytes it was given through `nome_entropy`
  (the JavaScript SDK passes `crypto.getRandomValues` bytes before every
  emission) or a fixed seed through `nome_entropy_fixed` (the SDK's
  `fixedEntropy` load option, tests only); with neither, or a source that
  fails, encryption refuses `entropy-unavailable`. **A password
  is prepared by SASLprep** (RFC 4013, `nome.saslprep`) before it is hashed,
  as ISO 32000-2 7.6.4.3.3 asks, then encoded as UTF-8 and cut to 127 bytes:
  non-ASCII spaces become SPACE, B.1 characters go, NFKC, and a prohibited
  character (C.1.2, C.2 to C.9, or bytes that are not UTF-8) or a broken bidi
  rule is refused by name (`password-saslprep`). NFKC and the bidi classes are
  nome's current Unicode tables, not stringprep's Unicode 3.2, and an
  unassigned code point is allowed, as a reader's query string allows it. `object-streams: on` packs
  every dictionary of an untagged file as tagged files already pack their
  structure (§7.5.7). Every default is byte-identical to the writer without
  them. See [settings](docs/settings.md#encryption).
* **Conformance profiles**: PDF/A-{1,2,3}, PDF/UA. These constrain what the
  writer may emit and are selected on the medium, not patched on afterwards.

  **A violation is a named error and never a silent repair.** A writer that
  quietly dropped a transparency group to satisfy PDF/A-1 would change how the
  document *looks* in the one workflow whose whole point is that it will look
  the same in fifty years. So the writer asks before it emits — which feature
  of this document the claim forbids, and which obligation is unmet — and
  reports the offending feature by name, the same discipline §5.5 applies to
  limits. The embedder that would rather have the file than the guarantee can
  drop the claim; nome will not drop it on their behalf.

  The document writer supplies the implemented obligations for PDF/A-1b, 1a,
  2b, 2u, 2a, 3b, 3u and 3a, and PDF/UA-1, separately or together. Kin collects
  the first HTML `title`, the first `meta name="author"`, and `html lang` as
  `dc:title`, `dc:creator` and `dc:language`. The same values supply Info
  `/Title` and `/Author` and catalogue `/Lang`. XMP carries `pdfaid:part`
  and uppercase conformance, and/or `pdfuaid:part`; a combined claim declares
  the PDF/UA identification extension schema. PDF/UA also writes
  `DisplayDocTitle true` and structure-based annotation tab order (`/Tabs /S`).

  Optional `meta name="dcterms.created"` and `dcterms.modified` values supply
  XMP CreateDate/ModifyDate and the corresponding Info CreationDate/ModDate.
  The accepted form is a calendar-valid UTC `YYYY-MM-DDTHH:mm:ssZ`, with
  seconds 00–59. An unsupported or invalid supplied date is a named error.
  Missing dates are omitted in both dictionaries; the writer never reads a
  clock. File identifiers are deterministic content fingerprints, not random
  numbers or signatures. The metadata stream is uncompressed XML.

  PDF/A output embeds the unmodified ICC sRGB2014 v2 profile in an
  OutputIntent; its redistribution terms and hash are recorded under
  `test/icc/`. DeviceCMYK input cannot be characterized by this RGB intent
  and is refused. Every emitted font embeds its program. Unicode-requiring
  profiles refuse a drawn glyph without a scalar-value mapping. PDF/A-2 and
  PDF/A-3 refuse a drawn `.notdef` at every level (`pdfa-notdef`, ISO
  19005-2/3 6.2.11.8, D1385): the text pass has already tried every face, so
  no fallback is left. Under PDF/A-1 a number whose magnitude passes 32767 is
  written as the nearest integer (ISO 19005-1 6.1.12, PDF 1.4 Annex C's real
  limit; integers may reach 2^31 - 1), which moves nothing on a page. The writer
  has no external-stream, LZW, JavaScript or optional-content emitter;
  encryption under any PDF/A claim is refused (`encryption-pdfa`), and
  embedded files under PDF/A-1 and PDF/A-2 (`attachments-pdfa-part`). Missing
  document language, PDF/UA title or Figure alternative is a named refusal
  rather than invented author metadata. The Figure refusal,
  `pdf-ua-figure-alt` (PDF/UA-1 7.3, D1474), names the element that has no
  alternative -- an inline `svg` (none of `aria-label` or `title`), an `img`
  (no `alt`, and an SVG source naming none) or a CSS `content` image (no text
  after its slash) -- and how to give it one. A decorative picture
  (`aria-hidden="true"`, `role="none"` or `"presentation"`, `alt=""`, an
  empty `content` alternative) is an Artifact and is never refused. Like
  every refusal it is the host's error, not a crash (D1484, "A library never
  panics" in §8): a `*nome.Error` in Go and a `nome::Error` in Rust, of kind
  `refused` and named `pdf-ua-figure-alt`, a `NomeException` in Java and C#,
  an error message from the CLI and C (§8, docs/guide). Every conformance
  refusal has a name now: `pm-refuse`'s older sentences gained theirs
  (`pdfa-1-level-u`, `pdfa-1-transparency`, `pdfa-srgb-cmyk`,
  `pdf-profile-lang`, `pdf-ua-title`, `pdf-metadata-date`,
  `pdf-metadata-char`, `pdf-profile-structure`, `pdf-profile-fonts`,
  `pdf-profile-unicode`, `pdfa-1-cidset`, and `pdfa-1-jpx` for a JPX image),
  each in front of its unchanged sentence. An HTML `figure` is a GROUP, not a picture (B6): HTML-AAM maps it to ARIA `figure`, whose content keeps its
  own roles, so a `figure` with no alternative of its own is tagged `Div`
  around its picture's `Figure` (with the `img`'s `Alt`) and its
  `figcaption`'s `Caption`; only a `figure` with a non-empty `aria-label` is a
  `Figure` (PDF/UA-1 7.3 asks every `Figure` for `Alt`). A JPX image under a
  PDF/A-1 claim is refused by name. PDF/A-1 transparency is refused; an
  opaque PDF/A-1 file carries a `/CIDSet` for every embedded CID font (6.3.5,
  the kept glyphs and `.notdef`, D1300) and PDF 1.4's file structure -- a
  cross-reference table, no object or cross-reference stream (6.1.4), and
  tagged output role-maps PDF 1.5's THead/TBody/TFoot to Div (6.8.3.4).
  PDF/A-2/3 make the CIDSet optional and it is not written there. A selected profile is
  checked against this implemented rule set; full certification, the rest of
  the standard's rules and human accessibility checks remain P6.7 work.

  **The part is a capability and the level is an obligation.** PDF/A's parts
  form a chain — Part 1 is bounded by PDF 1.4, Part 2 by ISO 32000-1, Part 3
  is Part 2 with the embedded-file restriction lifted — while `b`, `u` and `a`
  say what the file owes and forbid nothing. PDF/UA is orthogonal to both and
  also only adds obligations, which is why a file is commonly PDF/UA-1 and
  PDF/A-2a at once.

* **CMYK and PDF/X** (B13). css-color-5's `device-cmyk()` (both the legacy
  comma form and the modern one with `/ alpha`) is a DEVICE colour: what ink,
  not what it looks like. It parses to the `ck-rgba` of §6.2's naive
  conversion -- which every consumer that paints sRGB (PNG and SVG pages,
  filters, shadows, alpha) reads unchanged -- and carries the ink beside it.
  In the display list a colour is a space and a word (`nome.displaylist`), and
  the ink is the space: `nome.cmyk` packs c, m, y and k in two-hundredths into
  one positive space id, so a whole per cent is exact, and the PDF writer
  paints it `c m y k k`/`K` whatever the job. Text, backgrounds, borders and
  their `currentcolor` decorations carry it; a decoration, shadow or other
  repaint in ANOTHER colour does not take the ink (`cy-keep`), and a pass that
  rewrites a command without knowing the space keeps the naive sRGB. A
  decoration given its own `device-cmyk()` is
  that ink (B13). A gradient stop is the naive sRGB by css-images-4: stops
  are interpolated in the gradient's interpolation colour space, which
  `device-cmyk()` is not, so the shading is sRGB (converted under an output
  intent like any other).

  **A colour in a profile's own space** (css-color-5 `@color-profile` and
  `color(--name c1 ... cn [/ alpha])`, D1405). An `@color-profile` rule
  names a profile (a `<dashed-ident>`), says where its bytes are (`src`,
  required) and may choose its `rendering-intent`; a later rule of a name
  replaces an earlier one, and `components` is read for nothing (relative
  colour syntax over a profile is not implemented). The profile is a
  resource: it is fetched through the embedder's resolver like a font,
  under the same rules (`data:` included), and only when some declaration
  names it. Colour parsing has no document, so the profile's colour is
  made context-free in the COMPUTED VALUE: each `color(--name ...)` there
  becomes the document's colour row and the colour's sRGB through the
  profile -- the display list's word, so PNG and SVG pages, shadows,
  filters, gradient stops and alpha read the sRGB a screen shows -- and
  text, backgrounds, borders, outlines and `currentcolor` decorations carry
  the row in the command's colour space, as `device-cmyk()` carries its
  ink. A name no rule defines, a profile that failed to load or is not a
  grey, RGB or CMYK profile `nome.cms` reads, a channel count that is not
  the profile's, and a `calc()` channel make the colour INVALID AT
  COMPUTED-VALUE TIME: the declaration is `unset`. The sRGB is ICC.1's
  input direction, the profile's A2B table for the intent (A2B1 for
  relative and absolute colorimetric, A2B0 perceptual, A2B2 saturation,
  each else A2B0) or its matrix/TRC (`kTRC` for grey), then the pinned
  sRGB2014 profile's inverted colorants and REVERSED curves, evaluated as
  Little CMS does (a sampled curve in sixteen bits, its reversal
  `cmsReverseToneCurveEx`'s 4096-sample table, absolute colorimetry the two
  media white points' ratio) and checked against `transicc` in `bb cms`;
  the intent is the rule's, else the profile header's. In the PDF the
  colour is written in its own space: `/ICCn cs c1 ... cn scn` (`CS`/`SCN`
  stroking), every page and form naming `/ICCn [/ICCBased k 0 R]`, the
  profile's bytes once a file with `/N` its channels and `/Alternate` the
  device space of as many -- unless the job converts (`color-conversion:
  cmyk`, or any PDF/X claim, so PDF/X-1a, which admits no `/ICCBased`,
  never sees one), when it is the output intent's CMYK through the
  profile, with the black point compensation Little CMS forces for a v4
  intent's perceptual and saturation tables, and a CMYK colour whose
  profile IS the intent (the same bytes) passes through untouched. PDF/A-1
  is PDF 1.4, whose ICC-based spaces are ICC.1:1998-09 profiles: a version
  4 profile's colour there is refused by name (`pdfa-1-icc-v4`). A command
  that repaints a shape in another colour (a shadow, a decoration in its
  own colour) is that colour's sRGB, as with an ink. In an inline SVG
  (D1432) `fill`, `stroke` and `stop-color` -- presentation attributes, the
  `style` attribute and the SVG's own cascade, which the SVG style record
  reads outside the computed table -- keep such a colour as written until the
  document's profiles are loaded, when it becomes the same context-free
  colour (an unknown name or wrong channel count `unset`); a profile an SVG
  attribute names is fetched as one a declaration names. Fill and stroke
  carry the row as their ink; a stop is its sRGB, as CSS gradient stops are.
  An image's SVG is a document of its own and reads no `@color-profile`.
  Not implemented: `@color-profile device-cmyk`, which would redefine
  `device-cmyk()`'s conversion, and a document style sheet's `stop-color:
  color(--name ...)` on an inline SVG's stop (the computed value there has
  no profile yet when the inline SVG is copied, so the stop is black).

  **An output intent is the embedder's, by bytes**: `Config.OutputIntent`
  (`output_intent`, `outputIntent`, `nome_config_output_intent`, CLI
  `--output-intent`) takes a CMYK output ICC profile; `output-condition`
  names it (default `Custom`). nome ships no press profile: FOGRA, GRACoL and
  vendor profiles each have their owner's terms, and the fixtures under
  `test/icc` are built (`kin/scripts/cmykprofiles.py`). **A press profile is
  an optional pack** (D1488, docs/research/pack-requests.md section 10): a
  job that converts and has no output intent -- and only such a job -- asks
  the config's `Packs` for the profile of its `output-condition`, unset or
  `Custom` being FOGRA51 (PSO Coated v3), and CGATS21-2-CRPC6,
  CGATS21-2-CRPC5 and JCS2011 listed beside it (`release/press-profiles.tsv`:
  the ICC registry's file, its size and SHA-256, the publisher's ZIP as a
  fallback; nome records where it lives and what it hashes to, and ships and
  mirrors none). The handler fetches it, provides it (bytes, or a source read
  by offset -- the plain `.icc`/`.icm` or a publisher's `.zip`, whose entry
  kin reads, `nome.packzip`) or refuses; what it gets passes the pins and is
  the output intent, written with the registered condition, `/RegistryName
  (http://www.color.org)` and the profile's description as `/Info`. Refused,
  failed or offline, the job is refused as below, and the refusal names the
  pack. With
  `color-conversion: cmyk`, or any PDF/X claim, every sRGB colour WORD -- a
  fill, a stroke, a glyph run, an axial, radial or mesh gradient's stops, an
  isolated group's blending space -- is converted to the intent's CMYK by
  `nome.cms`: by default ICC.1:2010 relative colorimetric with no black point
  compensation, from the pinned sRGB2014 profile's matrix and curves through
  the intent's B2A1 (else B2A0) table; the job setting `rendering-intent:
  perceptual | relative-colorimetric | saturation` chooses B2A0 or B2A2 (else
  B2A0) instead, and for a v4 output profile's perceptual and saturation
  intents applies the black point compensation Little CMS forces there (the
  ICC's fixed perceptual black, joined to sRGB's black by lcms2's per-axis
  scaling in the PCS); `mft1`, `mft2` or `mBA `, in fixed point at 2^24,
  interpolated as Little CMS does (trilinear for a Lab-indexed output table,
  tetrahedral otherwise) and checked against it in `bb cms`. A converted
  component is written in thousandths. **Black point compensation is asked
  for by the job** (`black-point-compensation: on | off`, default `off`; D1454):
  CSS has no surface for it -- css-color-5's `rendering-intent` descriptor
  names an intent and nothing else -- and like `rendering-intent` it is the
  conversion's, so a job setting and not a property. Under every intent but
  absolute colorimetric it moves the source's black onto the destination's
  by that same per-axis scaling, Little CMS 2.19's `transicc -b`: the
  destination's black is the fixed one for a v4 perceptual or saturation
  table, the source black of a profile with no B2A table for the intent,
  and otherwise Adobe's detection (`cmsDetectDestinationBlackPoint`): a
  round trip of L* 0..100 through the intent's B2A and back through A2B1,
  made monotonic; under relative colorimetry a trip straight in its mid
  range keeps the first guess (the profile's perceptual black: Lab nought
  through B2A0 and back, L* at most 50, neutral), and otherwise a quadratic
  is fitted by least squares to the shadows (normalised L* 0.1..0.5, or
  0.03..0.25 for perceptual and saturation) and its crossing of nought, in
  0..50, is the black's L*. The fit is integer arithmetic, exact up to its
  last division. The source black is sRGB's (nought) or an `@color-profile`
  profile's (`cmsDetectBlackPoint`, a CMYK output-class profile's perceptual
  black under relative colorimetry). The display list's sRGB word is not
  compensated: the setting is the press conversion's. Absolute colorimetric
  and named-colour tables are not implemented. **A profile's
  multiProcessElements tables (`D2Bx`, `B2Dx`, ICC.1:2010's float tags) are
  not read, by decision** (D1454): support for them is optional for a CMM
  (ICC White Paper 28), and a profile that carries them must carry the
  integer `A2Bx`/`B2Ax` tables (or matrix and curves) as well, which nome
  reads -- so such a profile converts through those, where Little CMS,
  which prefers the float tags, may differ; a profile with only float
  tables has no table nome reads and is refused as any such profile is. An
  image is never converted -- it keeps its own space, and a
  CMYK JPEG (Adobe's inverted ones included) passes through as it is. A job
  that converts without a profile (and with no pack answered for it), or with
  one that is not a CMYK output profile nome can read, is refused by name
  (`*-needs-output-intent`, naming the press profile pack when the condition
  has one,
  `output-intent-not-icc`, `-not-cmyk`, `-no-b2a`, `-unsupported`). Without
  conversion or a claim, an intent changes nothing: the default bytes are
  the bytes.

  **`pdf-x: PDF/X-1a | PDF/X-3 | PDF/X-4`** claims PDF/X-1a:2003, PDF/X-3:2003
  (ISO 15930-4, -6; PDF 1.4 files with a cross-reference table, `%PDF-1.4`)
  or PDF/X-4 (ISO 15930-7; `%PDF-1.6`). The writer converts as above, writes
  the job's profile as a `/GTS_PDFX` OutputIntent with the condition as
  `OutputConditionIdentifier` and `Info`, Info's `GTS_PDFXVersion` (and X-1a's
  `GTS_PDFXConformance`) and `/Trapped /False`, the XMP `pdfx:` (X-1a, X-3) or
  `pdfxid:` (X-4) identification with `pdf:Trapped` and, for X-4, xmpMM's
  document identity -- a fingerprint of the metadata, since nome reads no
  clock and no random source -- and every page's `TrimBox` (the page box).
  Fonts are always embedded. Under X-1a an image's ICC profile is not carried
  (device CMYK and grey are what its intent characterises); under X-3 and X-4
  a DeviceRGB image is written as ICC-based sRGB. A link annotation is not
  written under PDF/X -- a press follows no link, and ISO 15930 forbids
  annotations within the trim box -- while the outline is kept; nothing that
  prints is dropped. Refused by name: no output intent, no
  `dcterms.created`/`dcterms.modified` dates (`pdfx-needs-dates`; Info's
  CreationDate and ModDate are required), transparency or JPEG 2000 under
  X-1a and X-3, an RGB image under X-1a, interpolated images, encryption,
  embedded files, interactive forms, object streams under
  X-1a and X-3, and -- for now -- a PDF/X claim combined with PDF/A or PDF/UA.
  And the finished file is ASKED before it is returned: `nome.pdfxcheck`
  reads every byte outside a stream and the inflated content of every
  content, form and object stream, and a `/DeviceRGB` or `/CalRGB` (but an
  ICC stream's `/Alternate`), an `rg`/`RG` operator, or under X-1a any
  `/ICCBased`, refuses the file (`pdfx-device-rgb`, `pdfx-1a-icc`), so a
  writer path nobody taught about colour cannot put RGB into a file that
  claims PDF/X. An imposed job may claim PDF/X (B13): a folded sheet's
  `TrimBox` is its block, and a cut sheet of several pages, which has several
  finished pages and so no trim box, writes an `ArtBox` round its page boxes
  instead -- ISO 15930 asks for `a TrimBox or an ArtBox`. veraPDF has no PDF/X profile; `kin/scripts/pdfxcheck.py` (qpdf
  and a checklist of the rules above) is what `bb engine` runs, and a claim is
  still not a certification. Overprint is not written: no CSS specification
  has a property for it (css-color-5 and css-print are silent) and this
  specification has not added one, so nothing could ask for `/OP` or `/OPM`.
  **Nor is a transfer function, by decision (D1454)**: an ExtGState's `/TR`
  and `/TR2` adjust a device's output -- ISO 32000-1 10.5, device-dependent
  and applied after colour conversion -- and ISO 32000-2 8.4.5 deprecates
  both; PDF/A (ISO 19005-1 6.2.8, ISO 19005-2/-3 6.2.5) forbids `/TR` and
  admits `/TR2` only as `/Default`, ISO 15930 restricts them likewise, and no
  CSS property describes a press's tone curve (css-color-5's colour
  management is profiles, which nome converts through itself). So nome
  writes neither, needs no PDF function evaluator for them, and a press
  curve belongs in the output intent's profile.

##### The display list is the backend contract

Paint-order resolution produces a **display list** — an ordered sequence of
drawing commands with everything resolved — and that, not the fragment tree, is
what a format writer consumes. It is called out as an artefact rather than left
implicit inside the PDF writer because it is what makes a second backend cheap:

    Projection ─paint─► display list ─► PDF
                                     └► raster
                                     └► SVG
                                     └► XPS …

The kin raster backend walks a prepared tape into a transparent, premultiplied
8-bit sRGB surface. Device coordinates use a Q16 scale of the output DPI
divided by 96. Polygon and curve coverage is the EXACT AREA of the outline
inside each pixel (D1689): the scan converter takes 1/256-pixel coordinates,
cuts each pixel row into clusters where no edge passes and each cluster into
bands at every edge end and crossing, and adds, for every edge the fill rule
(nonzero or evenodd) finds with the inside on one side only, the closed-form
area right of it in each column -- in integers, edge ends interpolated to
1/1024 pixel, the area rounded to 0..255. Overlapping subpaths cover their
union. Curves are cut into chords a quarter pixel of control polygon long (at
most 128 a curve). Vector points round to the subpixel grid after the
transform. `bb rasteraa` (D1680, D1689) measures the result: PNG edges at 96,
150 and 300 dpi against the exact area of each authored outline, held to the
integer pipeline's slack alone (rounding, the subpixel grid, chord sag). Axial shadings retain fractional gradient-space
coordinates when projecting the pixel center onto the axis. Glyph paint reads
the positioned TrueType or CFF outlines. A resampled image takes its color from decoded
samples and alpha at the device pixel center. The path and clip coverage
scale that alpha. Gradient paint samples the resolved shading at the same
center. Opacity groups composite their children into an isolated surface,
then apply inherited clips, group opacity and the blend mode when the group
lands on its parent. Identical overflow clips that surround every step of a
group also apply at its boundary. SVG output (below) consumes the same tape;
XPS remains a possible consumer.

**Bounded work (D1713).** An op's coverage and compositing are confined to
its device box cut to the surface and the active clip's box, so a page costs
the area its ops draw, not ops times the surface. A clip is a record, not a
surface-sized plane: an axis-aligned rectangle is never converted (its exact
area coverage is the column's share times the row's, which a law holds equal
to the converter's), and any other clip path's rows are converted when an op
first asks for them -- across the path's own box, the window the plane always
had, since the converter's clusters depend on the window's columns -- and kept
until the clip is popped (a path of more than 512 edges, a text clip, is
converted whole at its push). An op skips the rows outside its cut and
composites only its columns. Group, mask and pattern surfaces track the box
their content touched and are joined over it alone (a transparent source
pixel under source-over keeps the backdrop); a walk frame keeps its group and
mask surfaces and clears only the last dirty box before reusing one. The
bytes are the full-plane walk's: every PNG page of the tracked test inputs
and every PDF raster island of the four-host inventory are unchanged.

**Pages are raster units (D1714).** PNG output rasterises its pages a window
of 16 at a time (a constant, never the thread count): the serial loop builds,
lowers and shifts each page's tape in page order, then every page of the
window is drawn and encoded as an independent job through the executor (the
`raster-each` port form; `ef-raster-job`), each under a `pixels-total` budget
of its own, and the PNG streams are appended in page order. A host with no
raster job, and the serial executor, draw the same pages one after another
with the same bytes; any thread count gives the serial bytes.

**The raster port (D1727–D1729, D1781–D1782).** PNG pages and raster
islands of PDF or SVG pages go through `rr-render`. A backend gets a unit
when it declares every capability the unit uses. Tape v1 carries the
command list, font bytes or glyph outlines, decoded images, and device
geometry. Tape v2 adds source colours and individual filter primitive
units. ICC colour references name a channel tuple and a profile whose bytes
are shared across the unit. Device CMYK travels with its sRGB fallback.
A primitive carries resolved, premultiplied RGBA inputs in the authored
filter space. nome handles the graph dependencies, subregions and island
DPI. See [raster tape](docs/raster-backend.md) for exact operand layouts.

The backend receives its routing notices per unit. A unit with a missing
capability goes to the built-in and the notice names the capability.
A backend failure refuses the render with `raster-backend-failed`. The
reference backend `builtin-tape` draws the same pixels through the
stream. JavaScript and Dart callbacks are synchronous within emission.
The pod returns each raster request to the client and resumes the same
emission when its answer arrives. Trial draws for island cost estimation
use the built-in.

Native and Wasm configurations accept `output-format=png` and
`raster-dpi`. PNG is an 8-bit sRGB RGBA image for each logical page,
with the transparent page canvas and the authored margins. Its dimensions
round the page width and height in CSS pixels times DPI divided by 96 up
to whole pixels. The DPI defaults to 96 and may be set from 1 to 2400.
The byte emitter returns complete PNG datastreams in page order. The CLI
splits the streams into one file per page. PDF is the default output; the CLI
infers `png` or `svg` from the `-o` extension when neither `--format` nor
`--setting output-format=` is given, and an explicit choice wins (D2007). Engine
configuration retains both raster choices across other engines' emit calls.

**SVG output (P5.15, D1372).** `output-format=svg` writes one standalone SVG
1.1 document for each logical page from the prepared page tape the raster
backend walks. The byte emitter returns the documents in page order; each
begins with its own `<?xml` declaration, which no element content or data
URL in a document can contain, so a reader splits the stream there. The CLI
writes one file per page as it does for PNG (`--format svg` is shorthand for
the setting). Each document is a function of its page alone: four hosts and
Wasm write identical bytes.

* **Units.** The root `width` and `height` are the page box in points and
  `viewBox` the same box in CSS pixels, so user units are CSS pixels. Every
  coordinate is the tape's fixed-point value written exactly in decimal
  (1/1024 px paths and translations, Q16 linear matrix parts, layout units for
  glyph origins, images and polygon rings). Only alpha rounds, to three
  decimals of a/255.
* **Structure.** Transforms, clips, masks and opacity groups are nested `<g>`
  scopes, as the tape's balanced commands nest; a tape whose scopes do not
  balance refuses the page. A clip is a `<clipPath>` in its push's user space;
  a group is `isolation:isolate` with its opacity and blend mode; the alpha and
  blend scopes apply to each drawing inside them. All sixteen blend modes are
  CSS `mix-blend-mode` names.
* **Paint.** Fills and strokes are `<path>`s with SVG's own stroke properties.
  Axial and radial shadings are `userSpaceOnUse` gradients with their matrix
  and spread (`repeat`, `reflect`); SVG tiling patterns are `<pattern>`s. A
  mesh shading (CSS conic gradients) has no SVG form and is the one raster
  island: that command alone, rendered by the kin raster backend at the
  island dpi (`filter-dpi`, below; an island pixel a whole number of 1/1024
  px path units, 98304/dpi rounded, so the image lands exactly) over its
  path's bounds and placed as an `<image>`.
* **Images** are defined once a page at their pixel size and drawn through
  nested `<svg>` viewports (a crop tile's viewBox is its sample rectangle); a
  tile lattice is the raster backend's lattice inside a clip of its painting
  area. JPEG passes through as its file (EXIF orientation 5 to 8 swaps the
  defined size, since renderers apply it); decoded samples are re-encoded as
  straight-alpha RGBA PNG from the same decoded rows, palettes, alpha planes
  and tint programs the PDF and raster writers read. `image-rendering` crisp
  and smooth occurrences carry `pixelated` and `optimizeQuality`. JPEG 2000
  and an unprojected SVG source are skipped; a JPEG's separate alpha plane and
  tint program are not applied.
* **Text.** With `svg-text=text` (the default) each embeddable face's glyphs
  are `<text>` in a subset web font embedded as a `data:` URL (`nome.webfont`:
  the PDF subset's tables plus a format 4 `cmap`, `OS/2`, a written `name` and
  `post` 3.0; no layout tables, glyph ids unchanged). Every glyph has its own
  x and y and `unicode-bidi: bidi-override`, so no browser shaping can move
  it. A glyph's character is its single ToUnicode or ActualText character when
  that character is one no renderer reorders, combines or collapses (Latin,
  Greek, Cyrillic, symbols, CJK, kana, Hangul syllables) and no other glyph of
  the face on the page took it; otherwise a Private Use character from
  U+E000 (6,400 a face a page). The `@font-face` family is `n` and the CRC-32
  of the font bytes. A face that cannot be embedded, a glyph past the Private
  Use range, and every glyph under `svg-text=outline` are outline `<path>`s
  defined once a page per face, glyph and size and drawn with `<use>`.
  Invisible text (rendering mode 3) is a transparent `<text>`.
* **Links.** URI links are transparent `<a>` rectangles over the page, after
  its paint. Same-document links have no target in a one-page document and
  are not written.

The public `DisplayList` result counts the outer commands in the published
tape, including native control marks, clips and ownership records (D1187).
Walking `dl-next` defines those command boundaries; an embedded counted tape
remains an operand of its enclosing command. The count is derived after all
page content and decorations have been appended.

**The document canvas (D1210).** Each page tape starts with one fill of the
page area — css-page-3 §3.1's page box border box, as nome's page box has no
padding or border — in the root's colour when it has one. Where the HTML root's
background is transparent with no image, css-backgrounds-3 §2.11.2 moves the
first `body` child's colour there and the body paints none (`pf-canvas-propagate`).
**Canvas images (B6).** The root's background images are painted over the
canvas -- each page's page area -- at Appendix E's step 1 (`pa-canvas-bg-image`,
which `db-answers` now draws), and so are the body's when it gives the canvas
its background (its colour moves to the root's row as before, with or without
images). `pf-canvas-fixed` marks those lattice layers canvas ones: a scrolling
one is positioned in its box's fragment (CSS 2.1 14.2: "anchored ... at the same
point as it would be if it was painted only for the root element itself") and
painted over the page area. **`background-attachment: fixed`** (B6, a sparse
computed slot read by `ut-bg-fixed`) positions a layer in the page area of the
page being painted -- CSS 2.1 14.2.1: "In paged media, where there is no
viewport, a 'fixed' background is fixed with respect to the page box and is
therefore replicated on every page"; css-backgrounds-3 gives the initial
containing block as its positioning area -- so a fixed root or body layer is a
watermark on every page; an element's fixed layer is still painted only in its
own box. `local` is `scroll` on a page. Emission passes the page area to
`db-page-area`; callers with none (`db-page-ix`: margin boxes, footnote areas)
paint fixed layers as padding-box ones. The area is the one layout used: the first page's row, then the
following pages', or the page's footnote frame.

A transform that a backend needs — flattening something a weaker imaging model
cannot express — is a **display-list-to-display-list pass**, not something
tangled into a writer. That keeps writers thin and makes such a pass testable on
its own.

**Resolved vector extension (D1147–D1149).**
Existing polygon/glyph/image commands retain their operand layouts and bytes.
The additional outer opcodes are 10 curve fill, 11 stroke, 12 curved clip,
13 scoped affine transform, 14 restore transform and 15 resolved SVG instance.
An instance carries used LU width/height, four conservative paint-bound
coordinates and an embedded resolved command tape. The PDF resource pass
registers child Forms before parents and replaces instances with image commands;
no SVG source interpretation happens there. Like every command, each
carries its operand count after the opcode. Curve fill carries rule/space/ARGB
and a path; curved clip carries rule/path and uses the existing clip pop.
Stroke carries space/ARGB, width, cap, join, Q16 miter limit, resolved dash phase,
counted dash lengths and path. Fill rules remain the existing nonzero=0 and
evenodd=1. Stroke caps are butt=0/round=1/square=2, joins miter=0/round=1/bevel=2.
The first native stroke slice admits opaque sRGB, suppresses width zero, and
refuses invalid/negative or all-zero explicit dash lists. Producers normalize
an all-zero list to undashed and resolve signed SVG offsets with
`vp-dash-phase` before building a stroke command. Stroke alpha/paint servers join the later paint
integration; silently treating a translucent stroke as opaque is forbidden.

Resolved SVG text also carries scoped native text/stroke state (25/26),
and single-glyph command 29: the existing font/size/space/color header,
`gid,x,y`, then a counted logical Unicode sequence. The sequence becomes
ActualText inside the glyph text object. Font closure includes these commands
inside resolved Forms and masks; shared Forms carry no occurrence MCIDs.
The geometry scope (23/24) accepts optional paint reach after its four rectangle
operands; clip geometry uses the rectangle, while overflow bounds include reach.

**HTML clip paths (D1181).** A sparse computed clip-path creates an atomic
paint context without changing layout. Inset/circle/ellipse/polygon/path shapes
and HTML reference boxes resolve against each placed fragment. Native curve
clips include the element's own background, borders, descendants and outline;
polygon/path own their winding rule. Existing SVG clip machinery resolves local
clipPath references, union, nested intersections and normalized units. Ancestor
transforms affect clip and contents together; clipping precedes the final
opacity operation. Opaque basic shapes retain native clipping without a PDF
transparency group. SVG references use page mask scopes 41/42 and page-space
Forms, while masked content retains native group ownership. Geometry, precision and browser/identity evidence are in
[HTML clipping research](docs/research/css-html-clips.md).

**CSS filter functions (D1186).** HTML and SVG apply ordered drop-shadow,
opacity, grayscale, sepia, saturate, hue-rotate, invert, brightness and contrast
functions in nonlinear sRGB. Consecutive RGB functions retain Q16 channels through
each clamp and round only at final paint serialization. Native solids, strokes, glyphs, gradient subdivisions
and source-preserving image tint functions retain vector structure. Opacity and
zero-sigma shadows use native isolated groups/alpha masks. Positive-sigma shadows
reuse D1174 bounded alpha sampling; nonlinear translucent composites require a
bounded sampled source before color mapping. Limits and explicit admission gaps
are in [filter evidence](docs/research/css-filters.md).

**Island resolution (B27 RQ1, D1681).** A raster island -- paint the output
format has no operator for, drawn by the kin raster backend and placed as an
image: a positive `blur()`, `backdrop-filter`, an SVG filter graph evaluated
on pixels, SVG output's conic mesh -- is sampled at the job's island dpi:
the `filter-dpi` setting (1 to 2400, default 300) for PDF and SVG output,
`raster-dpi` for PNG output, whose islands are then the page's own pixels.
`filter-dpi` is a setting and not `raster-dpi` because PDF has no output
resolution: one number would make every PDF's islands as coarse as a
screen's PNG or every PNG as large as a print one. The dpi is a TARGET
bounded by the limits (`nome.island`): an island whose planes (MEASURED:
its tape drawn at 12 and 24 dpi against a budget of its own, the two totals
fitted to planes times area plus a constant, since a pattern's every cell
and a group's every surface is a plane of the island's size) would exceed
`pixels`, the raster backend's
16,777,216-pixel, 32,768-a-side surface, or what is left of `pixels-total`
after its PAGE's earlier allocations (D1714: each page charges a budget of its
own) is sampled at nine tenths of the
dpi, repeatedly. Above the resolution it had before (96 dpi of its space;
192 for the conic mesh) an island may spend only the first half of
`pixels-total`, so a document whose paint at the old resolution fits in half
the limit always renders; a step lands on that old resolution rather than
passing it, and below it the island takes what it needs. The steps stop at
24 dpi (or a lower target; an SVG graph keeps its own 12 dpi cut-off, below
which it keeps the unfiltered paint), where the limit breaches as before.
The steps depend only on the document, the limits and the order of
allocation, so every host chooses the same dpi. At 96 dpi an island is
placed in layout units as before (`filter-dpi=96` writes the earlier PDF
bytes); at any other dpi it is drawn under a 96/dpi scale, as an SVG graph's
island always was, inset one layout unit a side. Drop shadows and nonlinear
colour composites sample on their own bounded pitch (`fc-pitch`, up to four
samples a CSS pixel) and box shadows on theirs; neither reads the setting.

A positive `blur()` samples the filtered subtree at the island dpi in local
CSS coordinates before its outer transform. The offscreen surface includes four standard
deviations plus one CSS pixel around the ink bounds. PDF embeds the image
with a soft mask and retains the corresponding invisible text.
A zero standard deviation keeps the source paint.

`backdrop-filter` samples earlier paint on the same island grid; its
functions work on the island's pixels, with a blur's deviation and a drop
shadow's radius and offsets scaled to them. Capture
honors backdrop roots formed by ancestor filters, backdrop filters, opacity,
blend modes and normalized masks. A clip path still clips paint, with
clip-path backdrop isolation remaining open. Blur reflects samples at the
edges of the border-box region. The raster result is clipped to the rounded border box before the
element paints. The default PDF route uses native operators for documents
whose paint needs no raster fallback. `url()` in `backdrop-filter` is ignored
(the backdrop declaration is dropped).

**SVG filter graphs (B19).** `filter: url(#id)` on HTML and SVG elements and
the SVG `filter` attribute name a local `<filter>` element (Filter Effects 1
§7-§15); a reference to anything else, or to another document, ignores the whole
filter chain (§5) and a filter with no primitive child, or an empty filter
region, does not render the element. `kin/svgfilter.kin` compiles the element
(filterUnits, primitiveUnits, x/y/width/height, `in`/`in2`/`result`, §9.4's
default subregions, color-interpolation-filters, flood-color/flood-opacity) and
resolves it against the element's bounding box in its user space: the geometry
bounds of an SVG element, the border box of an HTML fragment, whose user space
has its origin at that box's top left. `<filter>` has no `href` in Filter
Effects 1, so none is followed. A graph that only floods, offsets, stacks
(feMerge, feComposite `over`) and clips, or whose primitives are pass-throughs
(zero blur or radius, identity matrix or transfer), is emitted as vector paint
(`fq-native`); a stack in linearRGB is admitted only when every layer above the
lowest is opaque, where the two spaces agree. Every other graph is evaluated on
a raster island (`kin/filtergraph.kin`): premultiplied RGBA8 in integer
arithmetic over the filter region, sampled at the island dpi of the space the
island is placed in times the square root of the CTM's determinant (at most
2400 dpi and 4,194,304 pixels; the dpi steps down by tenths past that, and
past the limits to the floor above; an island below 12 dpi keeps the
unfiltered paint). The island is drawn under a 96/dpi scale so
its pixels land on device pixels, inset by one layout unit a side so a
rasterizer that rounds an image's far edge outward still maps it one to one.
Implemented: feFlood, feOffset (a fractional island-pixel offset sampled
bilinearly, D1396), feGaussianBlur (the
three-box blur, each axis its own deviation), feComposite (all operators,
arithmetic clamped per channel), feMerge, feColorMatrix (all types),
feBlend (the sixteen modes of `nome.blend`), feDropShadow, feComponentTransfer
(all five types), feMorphology, feTile, feTurbulence (§9.21's reference
generator in Q16), feDisplacementMap and (D1396) feConvolveMatrix (§9.9: the
kernel turned half a turn about targetX/targetY, divisor and bias, all three
edge modes, preserveAlpha; island pixels are the kernel unit, kernelUnitLength
is not read; an order, kernel length or target that is in error makes the
primitive a pass-through) and feDiffuseLighting/feSpecularLighting with
feDistantLight, fePointLight and feSpotLight (§9.12-§9.20: §9.12's Sobel
normals with the one-sided kernels at the edges, Q16 vectors and integer
square roots, the first light child used, light positions in primitiveUnits --
under objectBoundingBox x and y of the box and z of its normalised diagonal --
taken to island pixels, lighting-color in the primitive's colour space). A
pattern fill (`dl-pattern-form`) is rasterised on the island like any other
paint (D1401): its path, or its stroke outline, clips the pattern's Form drawn
at every cell its device box reaches. feImage (§9.15, D1401) draws its href in
the SVG painter and carries the result in the graph as a tape the island
renders: an element reference (`#id`, in the same document) is drawn as a
`<use>` would draw it, in the filtered element's user space moved to the
primitive subregion's x and y, inheriting from the feImage; any other href is
fetched and bound as an `<image>`'s href is (`nome.svgresolve`: through the
resolver for an inline SVG, data: URLs only for an image's SVG, which is
secure static) and fills the subregion under the feImage's
preserveAspectRatio. Either is sampled bilinearly (§9.15's recommendation)
unless the feImage's image-rendering asks for pixels. An href that does not
resolve or cannot be drawn is transparent black. Filter Effects 1 does not say
what a reference loop is (Chrome draws nothing); nome cuts one as resvg does
(D1409, `sg-loops`): the filter references (an element's and its content's
`filter`, a filter's feImage hrefs) are walked depth first from each resource
in document order, and a reference that reaches back to one still being walked
is ignored -- usually an element's `filter`, so the element is drawn
unfiltered wherever it appears, or else a feImage's href, which then draws
nothing. On an HTML element's graph (D1409, `nome.htmlfilter`) no SVG painter
runs, so a feImage is drawn from the document's own tree and SVG cascade, as
an HTML local mask is, with the document's fonts (D1432; the island draws the
glyphs): an element reference at the subregion's x and y in the box's user
space, and a `data:` PNG or JPEG href fitted to the subregion by its
preserveAspectRatio. Another URL is the raster the resolve phase fetched for
the inline SVG that holds the `<filter>` (its feImage hrefs are wanted as its
`<image>` hrefs are, through the embedder's resolver and its policy), drawn
the same way (D1432); one not fetched, or an SVG, is transparent black.
FillPaint and StrokePaint (§9.2) are the element's
fill and stroke over the filter region: a colour as a flood, a gradient or
pattern drawn over the region with the filtered element's bounding box as its
objectBoundingBox (a tape like feImage's). BackgroundImage and
BackgroundAlpha (D1409) are what Filter Effects 1 §9.2 says, `the back drop
defined by the current isolation group behind the filter region at the time
that the filter element was invoked`, and its alpha: the paint before the
filtered element in its tape, from the innermost open group that isolates
(opacity below one, a blend mode, `isolation: isolate` or, in HTML, a stacking
context) or open mask, else from the tape's start -- each SVG group is a Form
of its own, so its tape starts at the group, and an SVG document's backdrop
never reaches the HTML page behind it. The filtered element's own group
(written just before its filter scope) is not one, and an SVG filter's
alpha-255 wrapper is not made a Form when its graph reads the backdrop, so the
scope stays in its parent's tape (`si-backdrop-scope`). An SVG element's own
opacity, blend or mask group around its filter is a Form (D1432): it
composites the filter's result (filter, then clipping, masking and opacity),
so its filter reads the parent's backdrop -- that picture is lowered with the
parent's paint before it and its placement as the prefix (`fc-own-backdrop`;
a parent `<g>`'s group is not the element's own and still isolates). The backdrop is drawn in the filtered element's user space on the
island's grid (`bt-group-capture`). Chrome treats both inputs as transparent
black and resvg as SourceGraphic; nome follows Filter Effects 1, and resvg's `in=BackgroundImage` agrees only because its backdrop and
SourceGraphic are the same square. `enable-background` (Appendix A, deprecated)
is not read (D1432 kept that decision: Filter Effects 1 defines BackgroundImage
by isolation groups, and SVG 2 dropped the property). `backdrop-filter: url(#f)` (D1401) runs the
graph over the backdrop the other backdrop functions read, its user space the
border box's (as for `filter`), at the backdrop island's dpi; a graph that disables rendering
leaves the backdrop unfiltered. The Forms only a filter scope reaches -- the
unfiltered picture beside its lowered variant, and the SourceGraphic group the
island reads -- are not written to the PDF (`si-drop-unused`). SVG output
draws the lowered result (vector paint or the island image), not a `<filter>`.

**Sticky print constraints (D1185).** `position: sticky` retains normal-flow
allocation and receives a visual inset constraint against the unscrolled initial
print scrollport or nearest nested scroll container. Percentages and inset math
use that scrollport, containing-block position-box limits cap movement, and the
logical end inset weakens for an undersized view rectangle. Sticky always forms
a stacking context and never joins fixed-position page repetition. Explicit
nested scrollports match Chrome print's content-origin behavior. The initial
print medium supplies viewport dimensions; Chrome's unrelated launch viewport
is not inferred. Oversized authored fixed-height block fragmentation and
varying named-page/vertical fragmented scrollports remain bounded compatibility
gaps documented in `docs/research/css-sticky-print.md`.

**HTML masks (D1182).** Sparse mask-image/mode/size/position/repeat/origin/clip/
composite lists apply to complete atomic HTML paint contexts. All-none lists
have no effect; unavailable non-none images and none layers within an active
list are transparent black. Every authored layer retains its list index.
Mask normalization canvases and no-clip tiles resolve after pagination against
the actual physical page, using the inverse current transform including margins.
Deferred opcode45 gray fills never reach the PDF writer.
Temporary Kin aliases share background sizing, positioning and repetition while
preserving declaration writers and the separate mask box mappings. The longhand
coord-box grammar excludes margin-box. Gradients, SVG images and original
raster images use the existing image pipeline; SVG images without a viewBox
paint at their natural viewport before CSS concrete-size scaling. Local SVG mask
references share D1166's units, interpretation and geometry. Clipping, masking
and group opacity retain native content and semantic ownership.

Each layer becomes gray over black through a native alpha or CSS-weighted
luminance mask. Add/intersect/exclude use Screen/Multiply/Exclusion on isolated
gray Forms; subtract multiplies the source by the inverse destination. The last
layer's composite is ignored. At most 256 visible cells use exact native image
positions; larger lattices use shared SVG/PDF patterns. PNG/WebP luminance
preserves pixel alpha within D1166's conversion budget; JPEG luminance remains
unadmitted and failed conversion refuses output. Separable/non-separable native
PDF blend names use the existing sixteen-mode order shared with D1183. PDF/A-2 permits masks; PDF/A-1 transparency
refusal remains. No policy moves into hosts. Algorithms and independent Chrome,
native PDF and inventory evidence are in
[HTML mask research](docs/research/css-html-masks.md).

**Mask borders (D1406).** css-masking-1 §8's six `mask-border-*` longhands
and the `mask-border` shorthand are sparse computed slots; `mask` resets all
six (§7.9). Their values go through `border-image`'s nine-slice reader with
the mask border's own initial values (slice 0, width auto) and its own middle:
without `fill` the middle region is opaque white, not empty (§8.3). The
pieces are `border-image`'s geometry, including the fragment's share under
`box-decoration-break: slice` and a whole nine-slice per fragment under
`clone`; each piece's tiles reach the mask as plain tiles of the whole
picture clipped to the tile. The result is its own gray alpha or luminance
mask (`mask-border-mode`; `mask-mode` does not apply) multiplied into the
mask-image layers' (§8.1, "masked by both"); outside the mask border image
area it is transparent black. A source that cannot be displayed (absent,
unreadable or zero-sized) does not mask, as §8.1 says, where an unavailable
mask-image layer is transparent black. PDF, PNG and SVG outputs share the
display list.

**Blending and isolation (D1183).** Sparse mix-blend-mode and isolation values
create atomic HTML stacking contexts. All sixteen modes retain the existing
order and map directly to native PDF BM names, including the four non-separable
modes. Alpha, mode and isolation share an optional packed group parameter;
existing alpha-only values and negative soft-mask keys retain their meaning.
When blending/isolation is active, real non-root HTML stacking contexts use
isolated Forms; ordinary elements retain their shared backdrop. The page supplies
root isolation. Native ca and BM apply once when the complete group is drawn.

SVG blend/isolation values are non-inherited. SVG graphics 2D transforms retain
non-isolated behavior; outer SVG CSS layout boxes follow CSS transform stacking
contexts. An inline SVG root's blend/isolation is applied by its HTML box once.
External/nested SVG image roots isolate their content. Mixed SVG opacity/blend
groups apply both states to one native Form. Native text, paths and semantic
owners remain in their existing pipelines. Dense125, image13 and all host
interfaces stay fixed. PDF/A-2 allows these native groups; PDF/A-1 retains its
transparency refusal. Existing placement and D1166 luminance approximation
admission is described with the independent evidence in
[CSS blending research](docs/research/css-blending.md).

**SVG masks (D1166).** A single local mask reference uses independent
maskUnits/maskContentUnits, source mask-type and overriding mask-mode.
Clipping precedes masking; element opacity follows it. SVG mask definitions
never paint directly. Invalid/empty/cyclic sources mask with transparent black.
SVG2 8.11 ignores objectBoundingBox effects for zero-width/height geometry,
including thick stroked lines; this remains distinct from an empty mask region.
Projection consumes counted mask command 33 into independent isolated Forms
and a masked-image command with an explicit alpha/luminance mode. Alpha uses
PDF `/S /Alpha`. Luminance converts supported paint to CSS-weighted gray
(.2126/.7152/.0722), then uses `/S /Luminosity` over explicit black; unconverted
colored DeviceRGB would use different PDF coefficients and is forbidden.
Native eight-bit/channel-256 rounding, linearRGB paint-level approximation,
normalized-coordinate curve bounds, JPEG luminance-content exclusion and the
HTML mask-image consumer are specified in
[SVG mask research](docs/research/svg-masks.md). PNG/WebP luminance children
retain original alpha and a 262144-pixel conversion budget. PDF/A-2 permits the
soft masks under the existing profile checks; PDF/A-1 transparency still refuses.
No source interpretation or policy moves into native hosts.

A curve path is itself a length-prefixed tape: move `(1,2,x,y)`, line
`(2,2,x,y)`, cubic `(3,6,x1,y1,x2,y2,x,y)`, close `(4,0)`. Coordinates use
1/1024 CSS px with magnitude at most 134217728 (131072px); distances in the
vector commands use that precision. Transform a/b/c/d are Q16 ratios, e/f are
path distances. The PDF consumer preserves the CTM for native stroking and
conjugates it by the page-axis flip; it must not transform only vertices and
then apply an untransformed stroke. Curved clips preserve their native path.
PDF operators are `m/l/c/h`, `f/f*`, `W/W* n`, and native stroke parameters/`S`.

SVG path geometry uses checked I64 ranges and half-away-from-zero rounding.
Quadratics convert algebraically to cubics before coordinate rounding. Arcs
normalize endpoints/radii in Q28, subdivide deterministically and retain
explicit approximation and numerical-error bounds; impossible precision,
coordinate/control overflow, bounded input/command growth and recursion limits
refuse transactionally. The error budget is relative to the parsed fixed-point
input. SVG content callers (path `A`, circles, ellipses, rounded rects; B17)
retry a refused arc with a doubled budget, up to 64 user units, so a shape is
as exact as the 1/1024-unit input admits instead of vanishing when a CTM scales
the pulled-back budget below the arc's 12-unit numeric floor; only an arc no
such budget admits is refused. Input coordinate/angle quantization is separate. Pull an output error
budget through the affine maximum absolute row sum before converting arcs;
round a budget down. Control-hull bounds plus cap/join/miter reach are
conservative stroke bounds, not exact painted bounds. See
[the derivation and limits](docs/research/svg-mathml.md).

**Static SVG images (D1148).** Resolve reads UTF-8 or BOM-marked UTF-16 XML,
checks well-formedness and namespace bindings, and decodes predefined/numeric
and bounded literal internal entities. External subsets are never fetched;
external/parameter entities and markup-valued entities are refused. Scripts
remain inert. SVG image styling is isolated from the embedding HTML document:
presentation attributes precede author sheets at specificity zero, then normal
CSS selector specificity/importance and style attributes apply. Inheritance,
`currentColor`, black fill/no stroke defaults and opaque solid strokes are
supported. The subset includes nested viewports, `viewBox`, preserve-aspect
alignment, affine transforms, basic shapes, and all path commands.

**SVG input fidelity (B17, D1388).** Colours in presentation attributes and
`stop-color` are CSS Color 4 colours (`hsl()`, `hsla()`, `hwb()`, percentage
alphas; the legacy `rgba(r, g, b, 50%)` is valid). A paint `url(#x) <colour>`
paints the colour when `#x` is missing or is not a paint server, and
`url(#x)` alone then paints none (SVG 2 13.2). `context-fill` and
`context-stroke` in a `<use>`d tree (and a marker's) are the referencing
element's fill and stroke; a paint server does not cross into the used tree,
which then paints none. Conditional processing (SVG 2 5.8): nome has no user
locale, so its one user language is `en`, and `systemLanguage` is true when a
listed tag is `en` or begins `en-`; `requiredExtensions` names no extension
nome supports, so any value is false; `requiredFeatures` is ignored. A false
element is not rendered anywhere, and `<switch>` renders its first direct
child element (descriptive elements passed over) whose conditions hold.
`paint-order` (inherited; SVG 2 13.8) orders fill, stroke and markers.
`transform-origin` (css-transforms-1, `transform-box: view-box`, SVG's
initial `0 0`; set only by the SVG cascade, never by an HTML ancestor's box)
applies `T(o) . transform . T(-o)` to an element's `transform` attribute.
`vector-effect: non-scaling-stroke` strokes a solid stroke in the image's
host space (the outermost SVG viewport): the path is mapped through the CTM
and stroked under the CTM's inverse, so width and dashes do not scale; other
`vector-effect` values are accepted and ignored. A `clip-path` on an element
inside the `clipPath` it names is a reference cycle; that inner reference is
ignored (the cycle is broken there, as resvg and Chrome break it) and the
outer element is still clipped. Longer cycles stop at the 64-deep resource
bound. `device-cmyk()` in an SVG `fill` or `stroke` (D1396) is ink: the
paint's word is its naive sRGB colour and its space `nome.cmyk`'s id, so the
PDF writer writes `k`/`K` (`currentColor` takes `color`'s ink; a gradient
stop, a mask's luminance, context paint and text stay sRGB). The style record
is 69 cells an element (`ss-stride`; slots 58 paint-order, 59 vector-effect,
60 transform-origin, 61-64 the filter properties, 65-67 the fill, stroke and
color inks, 68 baseline-shift).

**SVG links, text positioning and gradients (B17, D1396).** An `<a>` with a
non-empty `href` (SVG 2's, else XLink's) in an inline SVG is a link
annotation over the axis-aligned box of what it draws (text by its glyph
cells), mapped through the SVG's transforms and the page's, resolved as an
HTML link is (a `#name` a GoTo, else a URI against the base), and under
tagged output it is a `Link` element under the SVG's `Figure` owning the
annotation (`/Contents` its accessible name). An SVG drawn as an image (an
`<img>`, a CSS image) has no links (secure static mode), and an `<a>` inside
a `<use>` instance, a pattern, a marker or a mask draws but does not link.
`baseline-shift` (not inherited; on `tspan` and `textPath`, accumulating
through nested ones) raises by a length, a percentage of the element's font
size (SVG 1.1 takes line-height to be the font size here), or `sub`/`super`
by the font's OS/2 offsets, else a fifth of the size down and a third up.
`textLength` with `lengthAdjust` spacing spreads the difference over the
gaps between an element's characters in its chunk, `spacingAndGlyphs` maps
them onto the length and scales each glyph along x; following characters
move by the difference (SVG 2 11.8.3). A radial gradient whose focal radius `fr` is larger than `r` (SVG 2
13.4.2) runs from the larger circle inward, as a PDF radial shading with
r0 > r1 does; equal radii keep the focal circle a unit inside.

**SVG text on a path (B28, D1711; SVG 2 11.8, 11.5 steps 3 and 8).** The
path of a `<textPath>` is SVG 2's `path` attribute when its data has a valid
segment (the valid prefix, as for `<path>`), else the element `href` (else
`xlink:href`) names -- a `<path>` or any basic shape, through its equivalent
path (a circle and an ellipse start at (cx + rx, cy) and turn toward +y; a
rect at its top edge's start), with that element's own `transform` -- in the
text element's user space. A textPath naming no such element (or none at
all) is in error: none of its content is drawn and the text after it goes on
as if it had been laid out on a line. A textPath's first character starts an
anchored chunk laid out on a straight line whose start is `startOffset`
along the path: a length (scaled by `length / pathLength` when the
referenced element has a positive `pathLength`) or a percentage of the
path's length, negative and past 100% allowed. Inside it `x` (on the text or
any tspan) is a distance along the path from that start and starts a new
anchored chunk, `y` is ignored, `dx` moves along the path and `dy` along its
normal (accumulating, as off a path), and `text-anchor` moves each chunk
about its start (on the straight line, before the path: SVG 2 step 7). Each
glyph's midpoint (its start plus half its advance) goes to the point that
distance along the path; the glyph is drawn there turned to the path's
direction, its origin half an advance back along the tangent and its
baseline offset (dy, baseline-shift, dominant-baseline) along the normal,
the tangent turned 90 degrees clockwise in y-down user space; `rotate` adds
to the turn about that origin. A move adds no length. A glyph whose midpoint
is before the start or past the end of an open path is not drawn; on a path
that is ONE closed subpath (a basic shape, or one subpath ending in `Z`)
the text wraps once round: a glyph is drawn when its midpoint, measured from
startOffset, is within the circuit text-anchor gives (start: 0 to the
length; middle: half the length either side; end: the length before), at
that distance modulo the length. `side="right"` reverses the path. Text
after a valid textPath with no `x` or `y` of its own goes on from the path's
end point, unanchored. Several textPaths in one `<text>` each start at their
own path. `method="stretch"` is drawn as `align` and `spacing="auto"` as
`exact`, which SVG 2 11.8.2 leaves to the user agent (Chrome and Firefox do
the same); vertical text on a path is not done.

The distance along the path is the arc length: a cubic (an arc or a
quadratic is one or more cubics first) is cut by de Casteljau halving until
each piece's inner control points are within 1/64 px of its chord and its
control polygon is within 16/1024 px of the chord's length (at most 1,024
pieces a cubic); a piece's length is Gravesen's (2 chord + polygon) / 3 (at this flatness it rounds to the chord),
within 2/3 (polygon - chord) of its arc since a Bezier's arc lies between
chord and polygon, rounded to 1/1024 px. A point is taken on the piece's
chord (at most 3/4 of 1/64 px off the curve) and its direction between the
curve's tangents at the piece's ends. A distance d is so within
(pieces before d) x 12/1024 px of the exact arc length; on the law's curves
the measured error is under 14/1024 px over 400 px, a point within 1/64 px
of the curve's and its direction within 0.15 degree (`svgalongtest`).

Every glyph on a path is its own native glyph (PDF `Tf`/`Tm` under its own
`cm`, with ToUnicode), so PDF, PNG and SVG output draw it and tagged output
keeps it in the SVG's `Figure`. Since each is turned separately, a run of
glyphs drawn together on a path carries its characters as ONE ActualText on
its first glyph, the rest an empty ActualText, so text extraction reads the
run in order rather than glyph by glyph.

`<foreignObject>` (SVG 2 23.2) in an INLINE SVG lays its HTML children out
(D1461, owner decision 2026-12-02): the foreignObject is a block-level
formatting root, absolutely positioned with the SVG root's padding box as its
containing block, at its `x`/`y` and of its `width`/`height` (attributes; user
units are px before the transform, percentages of the containing block; an
absent or non-positive width or height leaves it unrendered, as `auto`
computing to nought does), `overflow: clip` unless the author says otherwise.
It renders only as a descendant of the root through `<g>`, `<a>` and the child
a `<switch>` picks, every element on the way displayed and passing its
conditional attributes; inside `<defs>`, `<symbol>`, a nested `<svg>`, a clip
path, mask, pattern, marker or text element it is not rendered. Its box is
drawn through one matrix: the root's viewBox/preserveAspectRatio fit at its
used content size, the root's `transform` and each ancestor's, about the
padding-box corner -- the chain the SVG's own content is painted with -- so
CSS transforms around the SVG compose with it. The content is the document's:
selectors, counters, fonts, text extraction, links (an annotation is the
axis-aligned box of the mapped rectangle) and tagging (structure under the
SVG's `Figure`) are the HTML pipeline's. It is placed on the root's page and
never fragmented (an inline SVG is monolithic). In this slice the content
paints above all of the SVG's own content (not between earlier and later SVG
siblings), SVG ancestors' opacity, clip-path, mask and filter do not reach it,
and an `<a>` link under a CSS transform outside the SVG keeps its untransformed
rectangle, as an HTML link there does (ROADMAP "What B17 leaves" (a)). In
secure-static image mode (an `<img>`, a CSS image) it stays inert, as in
browsers: an image document's foreign content is never laid out.

Natural width, height and ratio are independent, including absence. Replaced
sizing and object fitting consume those facts, including percentage widths
whose auto height follows the ratio. Parsed source/style arenas travel with a
Document bundle. Projection binds used viewports and resolves SVG vector tapes;
emission consumes those tapes and assigns one Form per equivalent asset/size
variant in that PDF. Forms contain no occurrence-specific MCIDs. Unit-square
normalization uses a positive rational rounded to fifteen decimal places;
admitted viewport extents are bounded before conversion to path units.
**SVG instances and parsed sharing (D1149).** Minimal inline SVG roots become
atomic replaced content. Their isolated SVG source contains local definitions;
full HTML-to-SVG cascade integration remains a later slice. Resolve indexes IDs,
closes local and external use references, strips fetch fragments, resolves each
external source against its own base and rejects cyclic/ancestor branches.
Symbols and defs do not paint directly. Instance inheritance comes from use;
selector matching uses a source topology bounded at the referenced root, with
no access to outside ancestors or siblings. Symbol/SVG target viewports use
use dimensions when specified and source dimensions otherwise. Geometry and
conservative overflow/stroke bounds resolve in projection. Equivalent resolved
symbol commands, viewport and bounds share a document-local Form, including
across URL aliases. Each Form names only the child resources it invokes.

An engine-owned synchronized arena caches successful immutable SVG parses under
exact identity, fetched bytes/version, base, processing mode and parser revision.
The kin FIFO budget is 1048576 cells; oversize entries bypass caching. Resource
fetch/outcome policy remains document-local, so new bytes are checked each run
and deferred fetches can retry. Cached source arenas never contain document-local
PDF object numbers. Closed SVG graphs and their image-header codec are kin data
and survive asset/bundle encoding without XML reparsing.

CSS gradient images (D1160) use the same deferred vector-asset and viewport
pipeline as SVG images. All six linear/radial/conic/repeating functions are
resolved in kin, including premultiplied sRGB color stops, hints, directions,
radial sizes and positions, and conic from/at. Axial/radial PDF shadings retain
stitching functions and gray soft masks; conics use bounded sector subdivision
in one Type 4 mesh, with a matching gray mesh for alpha. Background lattices,
list images and generated/replacement content share these assets. A
`<color-interpolation-method>` (css-images-4 3.1; B23) is admitted in any of the
sixteen `color-mix()` spaces with a hue method for the polar ones: stops are
converted to the space as `color-mix()` converts them (`mx-into`), each sample is
one css-color-4 step (`mx-step`: missing components, hue fix-up,
premultiplication) gamut-mapped to sRGB bytes as at every paint boundary, and a
sample is kept only where the straight line the shading draws between kept
rows would miss it by more than a byte (an alpha by more than 1/256). With no
method, stops that are all legacy sRGB colours interpolate in sRGB on the exact
path and any other stop list in OKLab (css-color-4 12.1). PDF, PNG and SVG
output read the same sampled rows. A hue method on a space without a hue, an
unknown space or two methods paint nothing. A repeating gradient whose period is
nought paints its stops' average (css-images-4 3.3) in its interpolation space
(B23, `cg-average-in`): each adjacent pair's midpoint (one premultiplied
`mx-step`, its hue fixed up by the method) weighted by the pair's share of the
length, equal shares when the stops coincide; legacy stops with no method keep
the exact sRGB `gd-average`. The average is one fill in the tile, whose alpha
the tile does not draw (as before, in sRGB too).
Border-image sources also share this vector pipeline (D1163). Numerical bounds, intrinsic-free
consumer sizing and independent Chrome discrepancies are recorded in
[the gradient implementation record](docs/research/css-gradients.md).

Resolved decoration edges (D1164) belong to layout. Each production block,
flex/grid and table fragment snapshots its padding and border widths on the
four physical sides, after percentage resolution against its containing
inline size. The fragment arena has twenty-four cells per row: nine geometry
cells, four padding widths, four border widths, the decoration strip's
offset/size (D1169), the consumed block-size (D1215), the visible band (D1296),
the flow mode (D1357) and whether the strip runs along the block axis (D1541).
Synthetic fragments use
-1 for unknown edges; projection completes atomic inline snapshots from their
already-resolved box models without replacing any earlier snapshot. Paint reads each placed fragment's padding for background
origin/clip and replaced-content insets; it does not resolve percentages from
computed text. Pages whose padding already agrees with computed lengths keep
the existing paint-input path. Percentage corner radii continue to resolve
against that fragment's physical border-box width/height, then subtract the
same border/padding insets for inner curves.
See [resolved padding evidence](docs/research/resolved-padding.md).

HTML box shadows (D1174) consume the computed list in reverse order. Outer
border-box silhouettes precede backgrounds and knock out the original rounded
border box; inset complementary padding-box silhouettes follow background images
and precede borders. Offsets, spread and radius changes stay in kin and do not
alter layout. Shadow-only ordinary inline boxes receive visual placements;
slice cuts the joined decoration strip only at broken inline edges, while
clone repeats complete fragment shapes. Positive spread can paint a zero-height
box. Visibility, ancestor clips, transforms and group opacity retain their
existing ownership.

Sharp shadows remain vector paths. Display-list opcodes 37/38 describe a blur
scope over an opaque silhouette; its opener carries `blur, ARGB, x, y, width,
height` in LayoutUnits. The kin PDF lowering samples alpha at quarter-pixel
pitch, increasing pitch to bound each axis at 1024 samples, then applies the
existing three-box Gaussian approximation with sigma equal to half the CSS blur
radius. Support surrounds the displaced caster by twice the blur radius plus
one CSS pixel, with saturating LU bounds. A constant-color image and eight-bit SMask hold only the shadow. Other
content stays native. The ceiling, source-plane Gaussian bounds, original
Chrome sampling/corner differences and scoped acceptance measurements are in
[the shadow record](docs/research/css-shadows.md); they do not promise universal
pixel parity for arbitrary scales or subpixel effects.

HTML text shadows (D1175) reuse that optional paint metadata and blur contract.
The inherited computed list permits two offsets and an optional nonnegative blur;
color defaults to currentcolor. Declaring-element font sizes resolve inherited
relative lengths before descendants use the list. Each shadow copies the already
shaped native glyphs and decoration silhouettes, in reverse list order, beneath
the ordinary decorations and foreground. Glyph IDs, faces, synthesized sizes,
logical cluster text and native font embedding survive. No advance or line size
changes. Sharp copies remain native glyphs and vector decoration paths.

Blurred glyph silhouettes use the same bounded alpha machinery, reading TrueType
or CFF outlines in kin. Actual displaced glyph ink bounds determine mask support;
source clips use a finite raster working plane without changing native PDF clips.
Nonpainting native glyph copies remain beside the filtered appearance, and a
transparent foreground retains its own nonpainting native text pass. Existing
text-state opcodes 25/26 select rendering mode 3 for those passes. Shadow passes
are artifacts in tagged PDFs; the original foreground keeps structure ownership.
Plain PDF extraction retains the observed browser copy/overlap behavior. Original
Chrome observations, font/clipping controls and measured limits are in
[the text-shadow record](docs/research/css-text-shadows.md).

HTML outlines (D1176) consume width/style/color/offset without changing layout.
The painter draws complete native rings in the outline phase, using the shared
border style machinery. Auto is a solid ring; color defaults to currentcolor.
Widths and signed offsets use deterministic CSS-pixel line snapping, preserving
nonzero hairlines. Width and offset inherit their declaring length contexts.
Each negative offset clamps independently so the outside dimension remains at
least twice the outline width, centered on its original border box. Nonzero
corner pairs grow with that ring; ordinary inline/page fragments retain closed
outlines. Existing ancestor clips, transforms, opacity and main text ownership
apply. Inactive outline steps are pruned before page indexing, preserving prior
PDF bytes. UI4's ambiguous auto shorthand assigns both style and color; CSS-wide
outline shorthands expand to their three longhands and leave offset independent.
UI3 permits implementation-specific overlap/focus shapes; the browser/native
stacking difference and chosen per-fragment policy are explicit in
[the outline record](docs/research/css-outlines.md).

Preferred aspect ratios (D1177, CSS Sizing4 §4) reach Kin's sizing model.
`auto` uses a replaced element's natural ratio when available; otherwise the
specified positive ratio supplies the preference. The combined `auto && ratio`
form always uses content-box dimensions; a ratio-only value follows `box-sizing`.
Degenerate ratios act as auto.
Only automatic preferred sizes transfer, against the resolved containing-block
basis and the appropriate content/border sizing box. Non-replaced boxes retain
content-based automatic block minimums under non-scrollable overflow; explicit
zero minimums permit overflow. Flex items consume transferred automatic minimum
suggestions. Measured paragraph minimums survive later width passes. Replaced
intrinsic contributions transfer natural sizes through the preferred ratio;
automatic natural sizes retain content-box ownership under border-box sizing.
A replaced element with no `aspect-ratio` declaration has its natural ratio
(the initial `auto`, D1275), so a picture's automatic flex minimum is the
smaller of its specified and content size suggestions (css-flexbox-1 4.5); a
flex row still stretches an item whose `height` is `auto` to its line (9.4
step 11), a ratio notwithstanding. A column item that is a SCROLL CONTAINER
(`overflow` `hidden`, `auto` or `scroll` on either axis, `af-overflow` 1) has
an automatic minimum height of nought (css-flexbox-1 4.5, D1524): it shrinks
below its content as a `flex: 1; overflow: auto` main beside a header must;
`visible` and `clip` items keep the content-based minimum. An authored
`min-height` is not the automatic one (D1528, `bm-explicit-min-block`, bit
4096 of the `box-sizing` cell, the block axis's twin of D1234's inline mark):
`min-height: 0` on a column item is a minimum of nought, so `main { flex: 1;
min-height: 0 }` shrinks to what its header leaves.
A non-replaced item's CONTENT SIZE SUGGESTION is its content's min-content
size, never its own preferred size (D1860, css-flexbox-1 4.5): in a row, an
item with a definite `width` and block content takes its in-flow children's
min-content contributions (`in-content-min`; the intrinsic arena's row for
such a box is its `width`, its contribution), capped by that `width` (the
specified size suggestion); in a column, an item with a definite `height` its
laid-out content height -- the farthest block-end margin edge of its in-flow
children, floats and lines, less its block-start edges (`bl-col-content`; an
item is a formatting context root, so nothing collapses through its end) --
capped by that `height`. An item that is itself a paragraph counts its own
lines' total (D2044; they are the text pass's, not links, and a `height:
10px` item holding a 12px line read nought and shrank to 4px beside an 80px
one in a 40px column). A size-contained item with a `width` still counts
its content there (it should be nought), and a broken column item keeps a
minimum of nought.
Independent dimensions, constraints, production/browser probes and
integer precision are recorded in [the ratio research](docs/research/css-aspect-ratio.md).

A picture's percentage `width`/`height` and its `min-`/`max-` clamps (D1222,
CSS 2.1 §10.3.2, §10.4, §10.6.2) are finished by layout, not the facts pass:
the percentage resolves against the containing block and the other axis follows
from the natural ratio; with both sizes `auto`, the clamps meet §10.4's table so
the ratio is kept (`max-width: 100%` scales a large picture down whole). Where the
containing block shrinks to fit, a percentage width contributes the natural width
(css-sizing-3 §5.2.1).

A percentage margin, padding, `min-width` or `max-width` under a box whose
width its content decides -- a shrink-to-fit inline-block or float, a flex or
grid item, a table cell's content -- is cyclic (css-sizing-3 §5.2.1c, D1857):
it contributes as resolved against nought (`in-outer` takes off what its
resolution added; `max-width` contributes nothing) and resolves against the
box's used width. The percentages are kept (`bm-edge-pct`, `bm-bound-pct`)
with the width they were last resolved against (`bm-edge-avail`), and a walk
whose containing block's width changed resolves them again; a settled walk's
(`bl-content-final`) is final. A box's OWN percentage edges whose containing
block's width its content decides are cyclic the same way (D1862): a table
cell's are of its table's width less its border spacing (the width a
percentage column is of, css-tables-3 3.9.3; `tl-place-widths` resolves them,
settled) and nought in the column measure, a fixed table's first row too
(`tm-cell-edges`); a grid item's are of its area's width (css-grid-2 11.1) and
nought in its column contribution (`rd-grid-widths`), resolved when it is
placed, a fixed column's too. A `border-box` box's are kept as well: its
converted inline sizes move against each change of its inline paddings (bit
8192 of `bm-border-box`), and where its width is definite its paddings are
inside its contribution, not taken off it (`bm-kept-inline-pct`). Spent at
the first width as before are a `border-box` box's paddings where a
conversion floored at nought, and its block paddings where `bm-resolve-blocks`
converts a block size, minimum or maximum (`bm-bb-block-sized`). Chrome the
same on every case but those two, and it applies `min-width` to a
contribution, which nome does not.

A child's CONTRIBUTION to its parent's intrinsic inline sizes (css-sizing-3
§5.2.1, CSS 2.1 §10.3.5) is taken where the parent folds it (`in-contrib`),
not from the child's own intrinsic row: a definite `width` is the contribution
whatever the child is -- a paragraph's row stays its text and a row flex
container's its items' sum, which `in-content-min` and the flex base sizes read
(D1867) -- and the result is clamped by the child's `min-width` and `max-width`
(D1868, §10.4), a cyclic percentage bound counting as `none` (a maximum) or
nought (a minimum). A compressible picture's minimum stays nought, a box
`rd-shrink-inline-blocks` shrank contributes its last used width (as every
other box already did), and an orthogonal flow root its turned border box --
turned whether or not its inline size is definite (D1867).

An INTRINSIC SIZE KEYWORD (css-sizing-3 3.2; D2059) -- `min-content`,
`max-content`, `fit-content`, `fit-content(<length>)` -- on an inline size,
`min-width` or `max-width` is the box's content's: `min-content` its
min-content size, `max-content` its max-content size, `fit-content`
`min(max-content, max(min-content, stretch-fit))` (an `auto` inline-block's,
float's or absolutely positioned box's shrink-to-fit, so the same as `auto`
for them; a block's, flex or grid item's instead of stretching), and
`fit-content(L)` that with `L` (of the `box-sizing` box) for the stretch-fit
size; then clamped (CSS 2.1 10.4). The box's own intrinsic row is still its
content's, its parent folds the keyword's size (css-sizing-3 5.2) -- a
paragraph's measure too, for a keyword inline-block or float. A flex
item's keyword size is its base size and clamps (css-flexbox-1 9.2), a grid
item's is no `auto` one to stretch, a table's is its columns' min-content or
max-content width, an absolutely positioned box's a given `width` in 10.3.7.
A replaced element's keyword is `auto` (its natural size). In the BLOCK axis
a keyword is the automatic size (css-sizing-3 3.2: `height: min-content` is
`auto`), the content's height (D2069): a minimum or maximum keyword clamps a
written `height` to it, so `height: 100px; max-height: min-content` is the
smaller of 100px and the content's height and `height: 10px; min-height:
max-content` the larger (`lo-block-kw-clamps` writes each as the equivalent
`auto` size with the written height for the other clamp: a maximum keyword
as `max-height: H`, a minimum one as `min-height: min(M, H)` with no
maximum, both as no clamp) for an in-flow block or atomic inline and a
float. Where `auto` is not the content's height -- a flex or grid item, an
out-of-flow block container -- and for a minimum keyword beside a
percentage height and a length maximum (no length to compare when the
facts are filled), the keyword is layout's (D2077, `bm-block-kw`): the
box's content block size C (10.6.3's rule over its children, a paragraph's
line total) is the clamp, used max(MIN, min(MAX, H)) with C for the
keyword's MIN or MAX -- a flex row item's hypothetical cross size and its
stretch, a column item's hypothetical main size and flexed clamps (in place
of the automatic minimum), a grid item's size and its stretch to its area,
an absolutely positioned box's height, and the height 10.6.4 places it by
(`bottom: 0; height: 100px; max-height: min-content` sits on its content).
A TABLE'S OR A CELL'S height is a minimum (CSS 2.1 17.5.3), so its used
size is max(C, clamp(H)): a maximum keyword is `auto` with no maximum, a
minimum one nought. A FLEX OR GRID CONTAINER'S own keyword clamp (D2080)
is a block's: its `auto` height is its lines' or tracks', so it is
rewritten as the `auto` form in flow, floated, as an item (flagged as well,
so a stretch or a flexed size takes the content's bound) and absolutely
positioned beside an `auto` block inset; beside two insets, where `auto`
is 10.6.4's stretch, and for a minimum keyword beside a percentage height
and a length maximum it stays nought or `none`. A maximum keyword is
applied before the minimum (CSS 2.1 10.7; D2080: `bl-block-size` had
applied it past `min-height`). Not a replaced element's (its natural size)
nor an orthogonal root's. A STRETCHED FLEX ITEM is its line's cross size clamped by
its `min-height` and `max-height` (css-flexbox-1 9.4 step 11; D2077: they
were not applied). A TABLE'S `min-width` AND `max-width` (CSS 2.1 17.5.2,
css-tables-3 3.9.3) hold its columns' width, not only its box's: the
table's width held to `max-width` and raised to `min-width`, an `auto` one
whose fit (its max-content width within the room, at least its min-content)
a bound moves taking that bound; a keyword bound is the table's columns'
min-content or max-content width (its own intrinsic row is that measure
then, not its `width`), `fit-content` its `auto` width (`tl-bound-width`).
`fit-content(P%)` is `fit-content(L)` with L P% of the containing
block's inline size (D2070; the stretch-fit size with the box's margins and
edges back on, `bm-fit-length`), and in its contributions a cyclic
percentage (`fit-content`'s, css-sizing-3 5.2.1); `fit-content(calc(P% +
L))` the same with L added (D2078, `bm-fit-add`, never below nought). An
absolutely positioned box's is of its containing block (the positioned
ancestor's padding box, beside an inset and at its static position alike).
A `calc()` argument that is no percentage plus a length is `fit-content`; a
bound's `fit-content()` is `fit-content`. A MULTI-COLUMN BOX'S MIN-CONTENT
SIZE (D2070, css-multicol-1 3.4) is the smaller of its `column-width` and
its content's, or under only `column-count: N` N times its content's and N
- 1 gaps (`in-mc-min`); ITS MAX-CONTENT SIZE (D2079, css-multicol-1 3.4's
pseudo-algorithm read backwards: the width at which its columns take their
content unwrapped) is N columns -- the count, or one where it is `auto` --
each the larger of its `column-width` and its content's max-content size,
and N - 1 gaps, at least its min-content size (`in-mc-max`); not an
orthogonal flow root's, whose row is its content's (7.3.2, D2080); a container
with spanners folds its column sets' and its spanners' rows (D1259), so a
spanner is not capped. A KEYWORD BOX'S SUBTREE is measured at the size
written for it (D2079): `rd-shrink-inline-blocks` walks it again from its
containing width once its keyword size is written, so a shrink-to-fit box
in a `width: min-content` block fits the block; and a keyword child's
contribution to its parent's fold is its keyword's size for both
contributions (`in-kw-row`, css-sizing-3 5.2), so a float holding a
`width: min-content` block is that block's min-content size wide. They had been lengths of nought: `width: min-content` took no
room on a line or in a flex container, `max-width: max-content` collapsed a
block. An ATOMIC INLINE'S LINE ADVANCE is its size clamped by `min-width` and
`max-width` (D2061, 10.4), as layout draws it.

A percentage `height`, `min-height` or `max-height` is of the containing
block's USED height where that is definite (CSS 2.1 §10.5, §10.7; D2021): a
specified height, or a resolved percentage one, held to the box's `max-height`
and raised to its `min-height` (`bm-clamped-block`; css-sizing-3 4.2's
definite size clamped by definite limits), so a `height: 100%` child of
`height: 50px; max-height: 30px` is 30px, in the flow, in an absolutely
positioned box and for a relative inline's percentage offset alike. An `auto`
height raised by `min-height` (or the line total the text pass wrote for one,
`bm-content-block`) is not definite, and a percentage there stays `auto`
(D2022; css-sizing-3 does not make it definite outside flex and grid items).
A FIXED box's percentages are of the page area, its containing block
(D2020): kept as an absolutely positioned box's are, as length plans for
`rd-fx-one`, and resolved against the page area in `bm-resolve-blocks`
(`mp-flags` 1024), so its children's percentage heights are of its height.
An ABSOLUTELY POSITIONED box's children's percentages are of the box's height
as solved against its containing block's padding box (D2027; CSS 2.1 §10.1,
§10.5, §10.6.4): a percentage `height`, `min-height` or `max-height`, or the
rest between `top` and `bottom`. The resolve walk knows only the box's parent,
so it keeps every block percentage it spends (`bm-abs-pct`), and `rd-fx-one`
walks such a box's subtree again once its height is solved
(`bm-resolve-positioned`); a box whose height is a length or its content's is
not walked again. The text pass's line total is `auto` to that walk, as to
every other (D2028). A FLEX or GRID container's definite `height` is clamped by
its `min-height` and `max-height` before its items are placed (D2026;
css-flexbox-1 §9.4 step 15, §9.2-9.3; css-grid-2 §12.1): its rows, lines and
`align-content`/`align-items` work within the used height, as a block box's
own size always was.

An absolutely positioned or fixed box's `auto` width is §10.3.7's shrink-to-fit
fit, its own margins, borders and padding taken off the AVAILABLE width by the
ladder (`po-inline`); the box is then laid out with its margin box as the space
(`rd-fx-one`), so block layout's own §10.3.3 solve lands on that width and does
not take the margins off again (D1872). The ladder is solved on the physical,
direction-invariant inline order its insets are written in, while the box
model's margins are logical in the box's own `direction`: a box whose
`direction` is `rtl` has its `margin-left` as its inline-end margin, so the
ladder reads its margins swapped (`rd-fx-margin`), as a float placed in a
parent of the other direction (`bl-float-at`, `bl-flip`) and an atomic inline
on its line (`pa-line-left-margin`) do (D1873). So do a flex or grid item
(`bl-flip`, read by the row and column flex lines, the grid's placement and
`rd-grid-widths`), whose margin on a `row-reverse` line's main-start side is
the one on the container's end side (`bl-main-flip`); `justify-self:
self-start`/`self-end` are the item's own sides along the grid's inline axis
(an orthogonal item's block ones) and `left`/`right` the grid's line-left and
line-right (`lo-justify-word-dir`); an orthogonal or parallel flow root, whose
margins are read in its parent's mode and direction, is never flipped (D1878).
A table's anonymous wrapper, which takes the table's margins, has the table
element's `direction` (`lo-table-dirs`); a paragraph's lines are set from its
content box's line-left edge, past its border and padding on that side -- its
inline-END ones when it is `rtl` (`tp-line-left`), and the bands beside its
floats are measured from there (`rd-para-line-left`) (D1879). A flex or grid
item's `align-self` (or its container's `align-items`) `self-start`/`self-end`
are the item's own sides along the cross axis -- its inline ones where its
inline axis is the cross axis, its block ones where it is not -- and
`start`/`end` the container's own sides, which a `wrap-reverse` container's
cross-start is not: only `flex-start`/`flex-end` follow cross-start
(`lo-align-word-dir`, `lo-align-dir`). A column subgrid whose `direction` is
not its parent's numbers its columns from the parent's end: its first track is
the parent's last over its span (`rd-subgrid-record`), its own start edges face
that track, and its items size the parent's tracks they sit in, mirrored across
the span (`rd-subgrid-items`) (D1892, D1893). A row subgrid whose block
direction is not its parent's (a `vertical-lr` subgrid in a `vertical-rl` grid)
still keeps its parent's order.

An atomic inline (a picture, an inline `<svg>`, `<math>`, a form control or an
inline-block) is placed from the placement of the paragraph whose line holds it
(D927, D944). Projection places the atomics on a line inside an inline-block, in
normal flow, a footnote or a positioned box, only after that inline-block's own
paragraphs have their placements (D1223), so every one is drawn once. Its margin
box is its height on the line (CSS 2.1 §10.8.1) in an anonymous block too: the
text pass walks the boxes in post-order wherever a box holds an atomic inline
numbered before it (D1252), and an absolutely positioned box takes no room on
its line. Its advance along its line is its margin box's inline size and
nothing else (D1589, CSS 2.1 §10.3.9): nought for an empty inline-block, a
`width: 0` box or a zero-width picture, less than its width under a negative
margin; its U+FFFC takes the font's advance only while that size is not yet
known (an inline-block with content before its first shrink-to-fit). An atomic
whose inline size is known is laid out and placed whatever that size (D2051):
one of nought -- `width: 0`, or shrunk to nought around only blocks or
out-of-flow boxes -- was never laid out, so its text was not drawn and a box
inside it had no static position (page one's corner). There is
a soft wrap opportunity before and after it even beside a character that
suppresses one under UAX #14 -- U+00A0, `(`, `.`, `"` -- placed outside the
edges of any inline around it (D1590, css-text-3 §5.1) -- between it and a
following space too, which only `break-spaces` (where spaces do not hang)
can take; not before a hard break or a combining mark, and `white-space`
still holds it. Its own paragraph's lines hang their inline boxes from its strut: a
box's chain of inline ancestors (D935) stops at the first one that is not
`display: inline`, so a form control's value -- a text box that is the
control's own child -- is set on the control's line, not on that of an
inline-block around it (D1261, CSS 2.1 §10.8). A drop-down `select` is as wide
as its widest option label, shaped in its own face and size, plus the room its
arrow takes, at both its min- and its max-content (D1262, HTML §15.5.15). A
`select` with `multiple` or a display size above one is a list box (HTML
§15.5.16; print has no multi-select drop-down, so `multiple size=1` is one): its
first display-size items one a row (an `optgroup` a header row of its `label`,
its options indented), rows past the items blank so the box is its rows' height,
no drop-down arrow, and its selected options' rows filled #cecece behind their
text -- every selected one with `multiple`, else the last, and none by default
(B16). A checkbox or radio button on a line is its own `height` (the form
sheet's 13px), its baseline its bottom margin edge, as an empty inline-block's
(B16; it took the control's line height less its margins). Only a scroll
container sits on its bottom margin edge (css-align-3 9.1): an `overflow: clip`
inline-block -- a text `input` (HTML 15.5's sheet) or a drop-down `select` (the
form sheet, as Chrome's) -- is on its last line's baseline, so a label beside
one shares its value's baseline (D1420). An empty text `input` or an
option-less `select` holds one space, preserved by the form sheet's
`white-space: pre`, so it is a filled one's size and baseline (css-ui-4
`field-sizing: fixed`, D1420). An inline flex container (a `row`) whose
first item has no baseline takes one synthesized from that item's border box,
its bottom edge (css-flexbox-1 8.5, D1586), not its own bottom margin edge. A flex or
grid container's children are its items, placed by its own layout; the line the
text pass measures for that container never places one again (D1223).

An in-flow atomic inline's `auto` margins are 0 (CSS 2.1 §10.3.2, §10.3.9,
§10.6.2, §10.6.6; D1253).

An `auto`-width atomic inline whose width shrinks to fit contributes its own
min- and max-content outer size to its paragraph's intrinsic sizes (css-sizing-3
§5.2.1), measured before any round has shrunk it, rather than the advance its
paragraph measured with nothing yet known (D1224). So an inline-block
in an automatic-layout table cell sizes the column by its max-content and then
shrinks to the column's width (CSS 2.1 §10.3.9, §17.5.2.2).

Last-line alignment and justification (D1178, CSS Text3 6.3–6.4) reach the
paragraph pen in Kin. A packed main/last/method policy handles forced and
terminal lines, logical and physical alignments, inheritance and match-parent.
None, inter-word, inter-character and the distribute alias select opportunities;
inline boundaries use their nearest common ancestor. Grapheme and shaped
cluster boundaries preserve combining units, required/explicit ligatures and
cursive connections. Glyphs, decorations and links share integer remainder
allocation. Unexpandable justify uses the last-line policy, then center when
that policy is justify. A line too long for its box is start-aligned under
every alignment (D1614, css-text-3 7.1: its overflow is past the end edge), so
a long word in a narrow right-aligned or centred box no longer runs off its
start edge. Optional computed slots retain the dense text stride;
post-shape layout flags preserve visibility and break-safety APIs. Browser
observations and explicit differences are in
[the alignment research](docs/research/css-text-alignment.md).

Percentage flex gaps and branching length math (D1179, Values4 §10,
Sizing3 §5.2.1, Gaps1 §2.3) retain closed programs with declaring metrics.
Layout supplies the actual containing inline/block or flex content basis;
min()/max()/clamp() percentage branches are never inferred from sampled
values. Indefinite preferred/maximum block sizes behave as auto/none;
minimum branches evaluate percentage operands at zero. Cyclic flex gaps
also use zero, retaining absolute terms. Allocated flex sizes remain separate
from authored bases; repeated layout can rebase programs and border-box
constraints without accumulating edge subtraction. Sparse optional metadata
preserves dense strides and existing table/grid/replaced tails. Font-basis
line-height, line-height-basis vertical-align and inline-basis text-indent
use the same retained programs. See
[the percentage math research](docs/research/css-layout-math.md) for the
normative/browser distinction and the validation evidence.

Ordinary inline boxes (D1169) reserve horizontal padding, borders and margins
in their paragraph, including empty edged spans. Their backgrounds, borders
and radii paint on each shaped visual fragment, using the inline's own font
content height; vertical padding/borders do not increase line height. Slice
paints a hypothetical joined decoration strip clipped to accepted fragments;
clone decorates both edges at each line continuation. The Chrome156 fit policy
reserves continuation starts and actual source ends; cloned end decoration
can extend beyond the line room. Page windows admit only their accepted lines,
so the same rule covers page continuations. Inline font geometry follows its
own baseline, including text metric aliases and nested descendant chains.
Inline opacity encloses decoration and descendants in one group per page;
nested opacity retains nested scopes. Hidden edge clusters never draw or enter
PDF extraction. This policy lives in kin's paragraph, line-width, projection
and display-list stages. See [inline box evidence](docs/research/inline-boxes.md).

A box broken over fragmentainers (pages or columns) is drawn the same way
(D1541, css-break-3 5.4 and 5.4.1): under `slice`, the initial value, its
background, borders, corner radii and box shadow are those of the unbroken
box -- the fragments joined in order along the block axis -- clipped to each
fragment, so the block-start border and its corners are on the first fragment
only, the block-end ones on the last only, a background image runs on across
the break, and a shadow is cut at the break but kept on the other sides.
Layout already carried only the edges a fragment has (D692); paint drew every
fragment as a whole box, both borders on every page. After placement,
`ir-block-strips` chains each box's placements in order -- one continues the
one before it when that fragment stopped (an outgoing break token), so a
`fixed` box repeated on every page, a repeated table header and a monolithic
box shown through bands, each complete, stay whole -- and gives each fragment
of a chain of two or more a block strip: the fragment row's last cell,
`ff-strip-block`, marks D1169's strip offset/size as block-axis, the
offset counted from the strip's physical top or left (right-to-left block
flow reversed). `clone` has no strip (every fragment decorated whole), and
inline-level boxes keep D1169's inline strip. Border images keep their own
joined slice (D1163). The CANVAS's images (the root's, or the body's sent to
the canvas) are positioned on that joined strip too (D1547, css-backgrounds-3
2.11.2: `relative to the root element as if they were painted for that
element alone`) but painted over the whole page area, uncut; a `fixed` one
stays the page area's on every page (CSS 2.1 14.2.1).

Border images (D1163; CSS Backgrounds 3 §5, formerly §6) resolve raster/SVG
URLs and gradients in kin. Number/percentage cuts and optional center fill,
width multipliers/lengths/percentages/auto, outsets and stretch/repeat/round/space
produce nine cropped lattices. SVG/gradient slices share native vector Forms;
raster slices tile original image XObjects. Border-image ignores border-radius,
preserves ordinary-border fallback, and follows slice/clone decoration across
page and shaped inline fragments. Its PDF drawing is artifact content. The
border shorthand resets all five image subproperties, including CSS-wide
reset-only expansion. Collapsed-table image borders follow the specification's
recommendation to retain ordinary collapsed edges. Geometry, bounds and
independent references are recorded in
[the border-image implementation record](docs/research/border-images.md).

The remaining SVG input slices and precise limits are tracked in
[the SVG design and results](docs/research/svg-mathml.md).

**MathML beyond Core (B20).** nome lays out four MathML 3 Full / MathML 4
Full elements that Core (and Chrome) leave out. These are additions:
nothing that Core defines changes.
* `menclose`. Its `notation` is a whitespace list, and when the attribute is
  absent it is `longdiv`. The rule thickness t is the font's
  FractionRuleThickness, and the gap between content and a line is 3t. A side
  that draws a line (`left`, `right`, `top`, `bottom`, `box`, `actuarial`,
  `madruwb`) grows by 4t. The two sides next to it keep the 3t gap. `circle`
  draws the ellipse through the corners of the padded content (semi-axes √2
  times the padded half extents). `roundedbox` uses corner radius
  min(w, h)/4. The `longdiv` arc is (a + d + vertical padding)/5 + t wide.
  `phasorangle` rises over half the box height. The strikes, including the
  line of `updiagonalarrow`, cross the content without padding it.
  `updiagonalarrow`'s head is not drawn and reports mode 4. `radical` is
  `msqrt`. Rules are native fills and the other shapes are native PDF
  strokes: nothing is rasterised.
* `mfenced`. It lays out as its MathML 3 §3.3.8 expansion. The `open` fence
  (default `(`) comes first, then the children with a separator between each
  pair (default `,`; white space ignored; the last separator repeats), then
  the `close` fence (default `)`). Each implied `mo` takes its dictionary
  entry in the form its position gives it. Implied operators stretch exactly
  as authored siblings would, and a non-stretchy implied operator joins the
  stretch target.
* `mlabeledtr`. Its first `mtd` is a label and takes no column. The label
  sits on its row's baseline, on the `side` the `mtable` names (`left`, or
  `right` by default; the `*overlap` forms keep their side). At least
  `minlabelspacing` (default 0.8em) separates it from the table. When the
  table is the whole of a display formula, labels sit at the column's edges
  and the table stays centred unless that would bring it nearer a label
  than `minlabelspacing`.
* `mglyph`. It is sized by `width`, `height` and `valign` (MathML 3
  §3.2.1.2). nome does not fetch its `src` yet, so it draws its `alt` text,
  which is the fallback MathML asks for, and reports mode 4.

**Display formulas wider than their column** (MathML 3 §3.3.4) break only in
display (`display=block`) formulas. Inline formulas never break, and
`linebreak` hints inside them are ignored.
* The breakable row is the formula's own inferred row, or the row reached
  through single `mrow`/`mstyle` children.
* A break opportunity comes before each operator of that row. With
  `linebreakstyle=after`, which is the default for `,`, `;` and U+2063, it
  comes after the operator instead.
* `linebreak=newline` on an `mo` or `mspace` forces a break, `nobreak`
  forbids one, and `goodbreak`/`badbreak` rank one.
* A formula that fits and has no forced break is never broken.
* Otherwise lines are filled greedily. Each line ends at the last opportunity
  that fits, taken from the best rank that fits: good before ordinary before
  bad.
* The first line starts at the column's start edge. Each later line is
  indented by the breaking operator's `indentshift`, or by 2em when it has
  none. This is nome's choice for MathML's `indentalign="auto"`.
* Lines are 0.25em apart, ink to ink. The formula's baseline is its first
  line's.
* A segment with no opportunity left that still does not fit overflows the
  column visibly. It is neither scaled nor clipped: scaling would change the
  formula's type sizes, and clipping would lose content.

**Accessible math.** A `math` element is a `Formula` structure element. Its
`/Alt` is the first of these that exists:
* its `aria-label`;
* its `alttext`;
* an English, MathSpeak-like linearisation of its MathML (`nome.mathspeak`):
  `StartFraction a Over b EndFraction`, `x Superscript 2 Baseline`,
  `StartRoot … EndRoot`, `StartLayout Row 1 Column 1 … EndLayout`,
  `StartEnclose box … EndEnclose`.

In the linearisation, tokens read their source text and a short table names
single operators. Invisible operators are silent. The linearisation is
bounded at 4096 code points. This meets PDF/UA-1 7.7.

**Decision point, recorded for the owner.** Under PDF 2.0 / PDF/UA-2, a
`Formula` would also carry its MathML source as an associated file
(ISO 32000-2 §14.13, `/AF` on the structure element with
`/AFRelationship /Supplement`). nome does not write this yet, for three
reasons:
* no PDF 2.0 output mode exists;
* PDF/UA-2 is undecided;
* the path is not small: it needs subtree serialisation, per-element AF
  dictionaries and a 2.0 profile.

**Slides come for free as pages.** Set `@page` to a 16:9 box and every page is a
slide, with paged media already supplying per-slide geometry, backgrounds, and
`:first`/named pages for title-versus-body. Any page backend then emits slides
without knowing it is doing so.

An **editable** slide or document format — PPTX, DOCX, ODF — is a different
thing and is not in scope here. See `ROADMAP.md`'s parking lot for why it is not
nearly free: such a format re-lays-out text with its own line breaker, so the
pagination nome computed is discarded on open.

#### Emission to a sink, and the spill (BG1a, D1623)

The file is WRITTEN TO A SINK AS IT IS MADE, not held. A host installs, for
one emission, a byte SINK (the embedder's writer: Go's `io.Writer`, Rust's
`Write`, Java's `OutputStream`, C#'s `Stream`, C's write callback) and a
SPILL (an append-and-read-back store); kin reaches both through the port
(`sink-put`, `spill-put`, `spill-get`). The bytes are the bytes the file
always had, in today's object order (fonts first; the four-host inventory
is the gate), and render-to-bytes is the same path into a buffer.

* **The page streams go into the file as their window flushes** (D1630,
  below): each 64-page window's deflated content streams (PP1) are written
  as objects then and handed to the sink, and the page index holds each
  one's object number (`-1 - number`, negative). Only an IMPOSED job, whose
  pages become Form XObjects on its sheets, parks them in the SPILL instead,
  a byte a byte, the index saying where (`-1 - offset`), and the writer
  reads each back for its form. (D1623 spilled every job's streams: fonts
  came first then and need every page's glyphs.) Content streams
  name no object number and no subset glyph id (Identity-H,
  `/CIDToGIDMap /Identity`, faces by `/Fn` index), so a stream is final the
  moment it is deflated. Offsets are 32-bit: a spill past 2 GiB of deflated
  page streams is refused by name (`spill-failed`).
* **The default spill is memory**; the library never writes to disk
  unprompted (owner decision, 2026-12-10). A spill on disk is one the
  embedder supplies on the config (Go `Config.Spill`, Rust `Config::spill`,
  Java `Config.spill`, C# `Config.Spill`): opened once an emission, closed
  (dropped, disposed) when it ends. Later BG slices park more there
  (memoised generator chunks, per-page records). A windowed render's held
  pages (D1915, above) go to one more spill the same opener answers, opened
  once a render at its first held page and closed when the render ends.
* **The held-page oracle exercises the byte spill** (D1783). Each
  `dz-hold` header field is written as a little-endian 32-bit value and
  the DEFLATE payload follows byte for byte. The spill offset and
  original cell count locate the record. With a spill installed, the
  oracle gives back the original cells and reconstructs them from the
  store before passing the record to `dz-finish`. With no spill it
  finishes from the original cells. It compares the finished stream to
  ordinary whole-page DEFLATE. This transport runs behind the existing
  held-page test switch and BG oracle.
* **The file goes to the sink in pieces**, each a byte a byte, in the
  object order below: the header and the content streams as the windows
  flush, then the pictures, annotations, page objects and fonts once 64 KiB
  have gathered, then everything after (page tree, metadata, structure
  tree, outline, catalog, cross-reference table and trailer) at the end.
  A byte offset is the bytes already handed over plus the arena's length
  (`pw-at`; the count lives in object zero's offset cell, which no entry
  reads). A file whose end reads or rewrites what came before is held
  whole and handed over at the end -- the same bytes: one under a PDF/A or
  PDF/UA claim or a PDF/X job (its `/ID` hashes the file; PDF/X and PDF/A-1
  patch the header's version byte and read the file back), one that is
  encrypted or packs object streams (`pd-streams-file`). Raster and SVG
  output is handed over at the end of the emission.
* **Failure is a named error, never a panic.** A sink that fails is
  `sink-failed`, a spill that fails (or cannot be opened) `spill-failed`,
  both kind `refused`, the platform's error kept as the cause where the
  SDK has one (Go's `Unwrap`, the JVM's and the CLR's cause). The sink may
  then hold a prefix of the file; the embedder discards it. A file kin
  refuses after its first bytes went out (a picture its writer refuses) is
  `emit-incomplete` on the writer path; the bytes path still answers no
  bytes, as it always did.
* **A document still fetching faces (R1) may run the stage more than once**:
  an attempt streams until a face is wanted and is held from then on,
  written only if it is the last; a later attempt checks (FNV-1a) that it
  makes the bytes the sink already took instead of writing them again, and
  is `emit-incomplete` if not.

#### What streams when, and speculative emission (BG1c, D1638)

The projection runs to its winner and is held; emission then hands the file
to the sink in the order above: the header and each 64-page window's content
streams as the window is deflated, the rest as 64 KiB gathers and at the
end. Before the first byte the emitter builds the whole document's paint
inputs (`ep-table-paint-inputs`: the paint order, background, border,
radius, picture and lattice rows of every box, and the tables' paint rows)
and paints and deflates the first window.

SPECULATIVE EMISSION -- painting and emitting each round's pages as the round
places them, into the spill, kept when the round settles and dropped
otherwise -- is not built, and D1638 measured why it would not pay yet: a
round's peak is its own per-box scratch over the per-node tables, emitting
inside it adds the emission's transient to that peak, and the arenas push
only, so the fragments of the first pages, at the arenas' starts, cannot be
given back while later pages are laid out (that needs BG2's per-host marks).
What streaming emission does need first, the paint inputs built a window at a
time, is the emission peak's largest holder (about 1 MB a page in Go on the
split stress report, the projection's peak a little above it). The margin
boxes (§2.2) and the ParentTree (§2.3's structure) are already a window and
an index.

#### The file's object order (D1630)

The file is written in the order its parts become final, so pages leave
before what only the last page settles (owner, 2026-12-10):

1. the header;
2. each page's content stream, in page order, written as its 64-page window
   is deflated -- while later pages are still being painted -- and handed to
   the sink (an imposed job, whose pages become Form XObjects on sheets, keeps
   them in the spill and writes them as those forms instead);
3. the graphics-state and colour-profile objects, the pictures, patterns and
   group forms, the interactive form's objects;
4. the annotations, then the page objects (each names the resources its
   content stream uses -- see below -- at numbers some of which, the
   fonts', are final only after the last page);
5. the fonts -- a face's subset, widths and ToUnicode need every page's
   glyphs -- each Type 0 font at the number pages already name
   (`pw-reserve`, written by `pw-open-at`), its descendant, descriptor,
   program and CMap objects before it;
6. the page tree (also at a reserved number), the XMP metadata and output
   intent, the structure tree, the outline, the attachments and the catalog;
7. the cross-reference table or stream and the trailer.

Nothing reads a PDF in file order: every reference is by object number, the
cross-reference table gives every offset, and nome writes no linearized
file, no incremental update and no hint stream. PDF/A, PDF/UA and PDF/X
constrain the objects, not their order. A forward reference -- a page to its
fonts and its tree -- is ordinary PDF (ISO 32000-1 7.3.10). The change was
made once, on its own (D1630): every inventory input's file is the same
object graph as before (objects matched by their path from the trailer),
with the same pages, text and rasters; only object numbers, offsets and the
file identifier that hashes the file moved.

A page's `/Resources /XObject` names the pictures that page draws, ONE NAME
AN XOBJECT (D1651): the name is the picture's first use on the page
(`/Im<id>`), and a later use of the same bytes on the page -- one XObject
since D929 -- is drawn by that name. Until D1651 every page named every
picture of the document, a name a use, so a 320-page catalogue showing one
icon 64,000 times was a 330 MB file; it is 1.2 MB. Pictures are still
written whether or not a page draws them.

EVERY RESOURCE DICTIONARY HOLDS WHAT ITS STREAM USES AND NOTHING ELSE
(D1756; ISO 32000-1 7.8.3): a page's, a group form's, a widget appearance
stream's and an SVG or MathML picture's form's `/Font`, `/ExtGState`
(alphas `/A<a>`, mask states `/H<n>`, blends `/B<m>`), `/XObject`,
`/Pattern` and `/ColorSpace` (`/ICC<n>`) entries are the names its content
stream's operators use (`gs`, `Tf`, `Do`, `scn`/`SCN`, `cs`/`CS`), read off
the stream as it is made (`pd-stream-uses`), each kind in number order. The
names are the writer's own, so a name means what it meant before. A group
form has its own dictionary, not its page's; an imposed job's page form
takes its page's. Until D1756 every page and form named every alpha and mask
state of the document and every face (and a form its page's pictures, forms
and patterns), so a document of n masked boxes was n states on each of n
pages and forms: 800 masked pages were a 67.8 MB file; they are 1.0 MB.


---

## 3. Targets

Rust, Go, Java, C#. Rust is the **reference target**: it is the one the
bindings are built from, the one benchmarks are stated against, and the one a
disagreement is adjudicated by.

Every stage of every target is generated from one kin source tree, except the
hand-written layer described in §5.

### 3.1 kin, and the shape vocabulary

nome is a fresh kin project and uses kin as it was meant to be used. Concretely:

* Sources are `.kin`, one namespace per file, one generated module per
  namespace per target, generated code committed.
* **The Go arms of the shape forms live in kin, not here.** `kin.lang` is the
  vocabulary that ships in the box, and a language it can speak benefits every
  consumer — as well as earning flint's gate and kin's own suite as test
  consumers, rather than only nome's. They land first as a second map under
  `:namespace 'kin.lang` (which is what namespace grouping is for, and lets them
  arrive form by form with a precise error for what is missing), and fold into
  `kin.lang` itself once complete.
* **What stays here is what is nome's**: its tags, its layout forms, its host
  linkage. The test is whether another kin project would want it.
* nome's own vocabularies — layout tags, port linkage, its operators — declare
  all four targets and are checked at load.
* Host linkage is declared **at the host function**, with `@kin:link:` markers,
  never in a table that can drift. `kin.host/check-agreement` then catches the
  case where three targets implement a port and the fourth's annotation was
  never written.
* A build gate re-emits everything and compares, because generated code is
  committed and committed generated code goes stale silently.

### 3.2 Go's error model: Rust's shape, with `?` written out

kin.lang's `^:throws` turns a Rust return into `Result<T, String>` and appends
`?` at call sites, while Java and C# ignore the mark and throw. **Go follows
Rust**, because Go has no exceptions either — the only thing it lacks is Rust's
postfix `?`, so nome generates what `?` would have expanded to.

The source does not change. `^:throws` already exists and already means *this
can fail*; Go simply spends more text saying it. That is the ordinary shape of a
divergence here: one target needs a word, so the source states the fact and each
target pays what it must.

| | `^:throws` returning `T` | returning nothing |
| --- | --- | --- |
| Rust | `Result<T, String>`, `?` at the call | `Result<(), String>` |
| Go | `(T, error)`, expanded at the call | `error` |
| Java, C# | `T`, mark ignored | `void` |

**In statement position the expansion is direct:**

    t, err := f(a)
    if err != nil { return zero, err }

**In expression position it hoists**, through `kin/before!`, which kin documents
as existing for exactly this. `(+ (f a) (g b))` becomes

    t0, err0 := f(a)
    if err0 != nil { return 0, err0 }
    t1, err1 := g(b)
    if err1 != nil { return 0, err1 }
    ... t0 + t1 ...

Three things this needs, each small:

* **`:zero` on the tag, for `:go`.** `return zero, err` has to name a value, and
  only Go needs one — Rust's `?` propagates without naming anything and an
  exception unwinds. So the tag carries it, beside `:types`:

      (def I32 {:name  'I32
                :types {:rust "u32" :go "int" :java "int" :csharp "int"}
                :zero  {:go "0"}})

  This is the tag mechanism used as intended: kin never looks inside a tag, and a
  form reads whatever the vocabulary put there. It **cannot be derived** —
  guessing from the spelling breaks on the first named type, where `type Length
  int` zeroes to `0` and `type Rect struct{…}` zeroes to `Rect{}` and the name
  says nothing about which.

  **A tag ought to carry one as a matter of course**, because a tag without one
  is not merely unannotated, it is *incomplete*: it cannot be the return type of
  a fallible function in Go. Supplying `:zero` is part of defining a tag, as
  supplying `:types` is. `check-vocabulary` guarantees only `:types`, so the
  backstop is that kin.lang's Go arm **fails by name** when it needs a zero and
  finds none — never an empty string in the output.
* **Deterministic temporary names**, from a per-function counter in document
  order, under a reserved prefix so they cannot collide with a source's own
  locals. Determinism (§7) requires the numbering be a function of the source,
  not of traversal accidents.
* **An error constructor.** Rust's is `Err(s.to_string())`; Go's is
  `errors.New(s)` with the import registered through the same anchor mechanism
  `examples/go` uses for `strconv`; Java and C# throw.

#### Two places where naive hoisting is wrong

Both were found by flint's original spike, so they are known rather than
predicted.

* **Short-circuit operators.** `(and (f a) (g b))` — Go's `&&` short-circuits, so
  hoisting `g b` above the expression evaluates it unconditionally. That is a
  semantic change and can be a crash. The hoist must go inside a conditional, or
  the form must refuse.
* **Loop conditions.** `(while (f x) ...)` — the test runs every iteration, so
  hoisting above the loop is simply wrong. It has to be **rewritten into the
  body**: `for { t, err := f(x); if err != nil {…}; if !t { break }; … }`. The
  spike's own words: a loop test that needs hoisting has to be rewritten into the
  loop body rather than merely relocated.

#### Rejected

* **`panic`/`recover`.** Would make Go behave like Java and C# with no call-site
  change at all. Rejected because it is not how Go is written, it is slow, it
  does not compose with anything else in Go's ecosystem, and it would generate
  code no Go programmer would write — which is the rule in §10.
* **Named return values plus a naked `return`.** Go zero-initialises a named
  result, so `return` alone propagates the zero and no tag would need `:zero`.
  Rejected on two counts: `return 0, err` is what a person writes, and naked
  returns are discouraged in exactly the long functions generated code produces;
  and a named result assigned before a later failure would be returned *beside*
  the error rather than a zero — probably unreachable, and "probably unreachable"
  is not a thing this project builds on.
* **Every function returning `(T, error)`**, whether or not it can fail. Uniform
  and simpler to generate, and it burdens every call site in the language with an
  error that cannot occur. Worse than hand-written, so no.

---

## 4. No script, stated as a boundary

nome does not execute author-supplied code. There is no JavaScript engine, no
expression evaluator, no `eval` seam anywhere in the pipeline.

This is worth stating as a *property* rather than a missing feature, because it
is most of nome's security story: a nome process fed a hostile document has no
code-execution surface to attack. What it has is a parser, a layout engine and
a writer, all operating on data. Resource limits (§5.5) cover the rest.

An embedder's expanders (§2.0) are the embedder's own compiled code, called by
nome. They are not author-supplied and are not a scripting environment.

---

## 5. The line between shared and host

The rule: **kin code never names a library type.**

Native services — system font enumeration and threads —
are wrapped in in-project abstractions with kin tags. Each target implements
them over its own libraries, whose types remain invisible to every kin
source. Image resource storage is native; the implemented format readers,
pixel decoders and PDF image encoding are shared kin logic (§2.3, §5.6).

**And the second rule, which decides what the hand-written layer may hold
at all (D1033): the host owns only what kin cannot express by construction.**
That is three things, each with its reason:

1. **The stack.** The expansion loop, the expander callbacks, `Provider`
   and the resolve phase's fetches are the host's, because whoever holds
   the loop holds the stack, and a host that can block must never see a
   continuation (§2.0.3, D190, D801). kin keeps the ORDER, as a state
   machine the host steps (`xd-next`/`xd-apply`).
2. **Library types.** Native resource handles, system fonts, threads (`Task`),
   clocks and entropy -- the ports in §5.2, for the first rule's reason.
3. **The embedder's surface.** The public API, `Config`, host strings in
   and out, and the wasm/C/pod bindings (§8).

`var()` substitution, winner text and computed-text filling moved to kin
in D1106. D1167 preserves pending-substitution values on shorthand leaf
longhands until after cascade selection. Kin substitutes the complete original
value, validates the original shorthand grammar, then expands and reads each
winning longhand; invalid values become unset without reviving earlier
candidates. Border reset-only image properties and pseudo-elements follow the
same rule. Substitution preserves token boundaries, and omitted components reset
to their initial values. Valid empty custom values remain distinct from the
guaranteed-invalid initial value; they do not select a fallback. See
`docs/research/variables-shorthands.md`. A shorthand whose whole value is a
CSS-wide keyword gives that keyword to every one of its longhands, whatever
its grammar (css-cascade-5 7.3, D1420; only `border` and `outline` did, so
`font: inherit` and `background: inherit` were dropped).

D1168 converts retained modern colors only at the supported paint boundary:
HTML text/decoration/box colors and SVG solid color/fill/stroke use the Q24
converter and CSS Color4 binary-search/local-MINDE gamut mapping to sRGB.
Computed colors retain their source space and unbounded intermediate components.
The map uses JND335544 and epsilon1678 at 2^24, then the existing 8-bit RGBA and
PDF number representation; no native host color policy is added. Domain,
quantization and independently measured precision are recorded in
`docs/research/modern-colors.md` and the `gamut` gate.

`style` attribute sheets are kin's too since B22 (`rb-style-attr`, HK.6's last
item); §5.6 records the current boundary.

Everything else is §5.1's -- reading a computed value and deciding what it
means, the font-size chain, building layout and paint arenas, the text pass,
projection and emission loops, generated content, srcset choice -- and a
copy of it in four hosts is drift from §5.1, not a host port. See §5.6 for
the primitives that let it move.

### 5.1 Ported into kin (pure logic, four identical implementations)

Font file parsing (`sfnt`, `glyf`, `CFF`, `CFF2`, `GSUB`, `GPOS`, `cmap`,
`kern`, variable-font axes), shaping, Unicode property tables, segmentation,
bidi, line breaking, all of CSS parsing and cascade, all of layout, the whole
box model IR, paint-order resolution, PNG/GIF/WebP pixel decoding, JPEG/JP2
header reading, Brotli and WOFF2 reconstruction, PDF image encoding, and the
PDF object model and writer.

Text shaping is on this list deliberately and it is the expensive choice. The
alternative — each target shaping with its own library — means the same document
paginates differently in Go and in Java, which destroys the one property nome
exists to have. Shaping is pure integer and byte logic over font tables; it
ports.

With `hyphens: auto`, the text pass selects a dictionary by the primary
subtag of each inline run's inherited HTML `lang`. Matching is ASCII
case-insensitive. An empty or unsupported language supplies no automatic
breaks. Adjacent runs with the same dictionary are treated as one span for
word finding. When a word crosses a language change it receives no dictionary
breaks. The bundled dictionaries cover English (US), Danish, Dutch, French,
German (reformed spelling), Hungarian, Italian, Portuguese, Spanish,
Swedish and Turkish. A Turkish word folds case as Turkish does (`I` to
dotless `ı`, `İ` to `i`) before its patterns are matched. By default, English and
Portuguese leave two letters before and three after a break. The other
dictionaries leave two on either side. A word containing a combining mark is
matched after UAX #15 canonical composition (NFC, the patterns' form), and
each break maps back to a grapheme boundary of the source text. A
non-standard pattern (libhyphen's `pat/change,start,cut`) can make a break
add letters before the hyphen: Hungarian `asszony` breaks as `asz-szony`.
The added letters take the case of the letter before the break, are
measured with the hyphen string, and print with it. Only that shape is
read; a change that removes letters or rewrites the text after the break is
refused by the generator. A hyphenated line's hyphen string ends at the
line's end as drawn: on a justified line the expansion falls between the
line's own glyphs and the hyphen follows the last of them (D2004). Kin generates the pattern tables and
exceptions from pinned sources, each dictionary a trie of its patterns in
six-bit units that the matcher walks where it lies, with nothing decoded
first. An alphabet of up to 63 characters numbers each in one unit; a
larger one (a registered Indic, Thai or Ethiopic dictionary, up to 4,095)
is marked by a size unit of 0 and writes a symbol from 63 on as 63 and two
more units, so a dictionary of 63 or fewer is laid out as before.
See [the dictionary inventory](test/hyphen/README.md).

**Bundled dictionaries (B15).** English is the one BUILT-IN dictionary, a
generated table every build carries. The other ten are BUNDLED: each is what
registration (below) makes of its pinned source, and the ten together are
one precompiled registry (`kin/hyphdefaults.kin`, `hd-pack`; `bb hyphen`
checks that registering the ten sources packs to the same bytes). A build
that carries them answers as though every engine had registered them, for
their primary tags (`da`, `de` = reformed German, `es`, `fr`, `hu`, `it`,
`nl`, `pt`, `sv`, `tr`), BEFORE anything the embedder registers: an
embedder's registration for a tag wins a tie with a bundled one, and the
precedence of rule 2 below is otherwise what the built-in primary-subtag
rule was. The host builds the registry once, when a paragraph first
hyphenates, and merges an engine's own registrations before it
(`hr-merge`). THE DEFAULT NATIVE PACKAGES CARRY THEM, so an existing user
sees no change; a SLIM build leaves them out (about 0.65 MB of code): Go's
`nome_slim` build tag, the Rust crate's `slim` feature (and the CLI's), and
in Java and C# a build without the `nome.Hyphdefaults` class, which the
host finds by name. In a slim build those ten languages are missing (rule 3)
until the embedder registers a resource pack or a dictionary for them; their
one-language packs (`hyphenation-de`, ...) and `hyphenation-bundled` hold
exactly the bundled sources, so a slim build with them renders the default
build's bytes. WebAssembly is slim: when a projection meets a language a
bundled dictionary answers and none is registered, the module WANTS the
bundled registry, the JavaScript SDK acquires it -- the optional
`@3sln/nome-hyphenation` package's `patterns.bin`, the same bytes, checked
against the pinned length and CRC-32 (`hy-bundled-bytes`, `hy-bundled-crc`)
-- and projects again; `engine.missingHyphenation` is rule 3's warning.

**Registered dictionaries (B15).** A dictionary is also a resource an
embedder supplies: `Config.Hyphenation(tag, format, bytes)` in Go (the
config's `Err`, D1534), `Config::hyphenation` in Rust (a `Result`), `Config.hyphenation`
in Java and `Config.Hyphenation` in C# (an `IllegalArgumentException` /
`ArgumentException`), `config.hyphenation(tag, format, bytes)` in the
WebAssembly SDK (an ordinary, non-fatal `Error` of kind `config`), `nome_config_hyphenation` in
the C API (-1 and `nome_last_error`), `Config::hyphenation` in the C++ SDK (a
`nome::Error`) and `config-hyphenation` in the pod (an error; the bytes as
hex). Word lists (`segmentation`) and resource packs (`pack`) are registered
the same way in each binding (B22). The formats are open ones:
`tex`, hyph-utf8's `hyph-xx.tex` (its `\patterns{}` and `\hyphenation{}`
blocks, `%` comments, the typesetting minima of its `hyphenmins:` header,
and TeX macros of at most one parameter -- `\def\nom#1{#1o. #1oj.}` used as
`\nom{1a2d}`, Esperanto's -- expanded inside the blocks); `pat`,
hyph-utf8's `hyph-xx.pat.txt`, white-space separated, a word with no digit
read as an exception so the `.hyp.txt` may follow; and `dic`,
LibreOffice/Hunspell's `hyph_xx_YY.dic` read as libhyphen (hyphen.c) reads
it: an encoding line (UTF-8, ISO8859-1 to ISO8859-16, KOI8-R, KOI8-U,
microsoft-cp1250 to cp1258 or TIS620-2533, the 8-bit sets decoded by
Unicode's mapping tables), a pattern a line up to its first white space,
two digits in a row the last of them, a repeated pattern replacing the
earlier, LEFTHYPHENMIN and RIGHTHYPHENMIN, and libhyphen's non-standard
patterns of the one shape above, `pat/change` alone covering the whole
pattern and a change with no `=` (which marks no break) read as its plain
pattern. A `NEXTLEVEL` line makes the patterns before it a first level of
COMPOUND-WORD patterns and those after it the second, as hyphen.c's
`hnj_hyphen_hyph_depth` walks them: the first level's odd points split the
word into parts, each part is split again from the first level as a word of
its own until it has no such point, a part without one takes the second
level's points and loses those within COMPOUNDLEFTHYPHENMIN or
COMPOUNDRIGHTHYPHENMIN of a boundary, a boundary keeps its own point, and
the first level's NOHYPHEN strings then forbid a break next to each
occurrence (libhyphen's depth of 32 and its budget are kept). A file of one
level reads COMPOUND*HYPHENMIN and NOHYPHEN past, as libhyphen does, and
nome does not add libhyphen's implicit first level for one (which splits a
word at `-` and the apostrophes; nome's words never hold a hyphen). Kin
parses the bytes and packs them, at registration, into the same trie the
built-in dictionaries are -- the generator's reading, so a built-in
dictionary's source registered at run time is the built-in units exactly. A
registered dictionary's patterns may hold punctuation, symbols, digits
other than the ASCII values and the joiners (Greek's psili U+1FBF, Church
Slavonic's kavyka U+A67E, Ethiopic's wordspace U+1361, ZWJ); such a
character in a registered dictionary's alphabet is a letter of the word for
it, as TeX's lccode makes it, except `.`, `-` and `‐`. The rules:

1. **Refused at registration, with the reason.** A malformed tag (BCP 47
   subtags of 1 to 8 letters or digits, the first 2 to 8 letters or the
   private-use `x`, not ending in a singleton), an unknown format, bytes that
   are not the encoding (a byte its 8-bit set leaves undefined), a character
   that is not a letter, mark, number, punctuation, symbol or joiner (a
   control, separator, private-use or unassigned one) or is TeX's `\`, `{`
   or `}`, a TeX control sequence in a block that is not a macro defined as
   above, two digits in a row outside a `.dic`, a pattern of 62 letters or
   more, more than 4,095 distinct characters, a third level (a second
   `NEXTLEVEL`), a non-standard pattern in a file of two levels, a first
   level of NOHYPHEN strings and no patterns, a non-standard change that
   removes letters or rewrites the text after the break or has two `=`, a
   repeated non-standard pattern, and a dictionary too large to address are
   refused, naming the token and its line, and the configuration is
   unchanged. Nothing panics. Patterns over the presentation ligatures
   U+FB00-U+FB06 are left out, as the generator leaves them out of English
   and Hungarian. A first level with no patterns (French's) is one level.
2. **Precedence.** A registration answers for its tag and every tag it is a
   prefix of at a `-` boundary, ASCII case-insensitively (RFC 4647 lookup):
   `de-CH` answers `de-CH` and `de-CH-1996`, not `de` or `de-DE`, and `pl`
   not `plx`. The longest registered match wins, the bundled dictionaries
   counting as registered first; a registered match outranks the built-in
   English of the primary subtag `en`. A later registration for the same tag
   replaces the earlier.
   A registered `tr` or `az` (and their subtags) folds case as Turkish does.
   Its minima are the source's (two and two where it states none);
   `hyphenate-limit-chars` overrides them as it does a built-in one's.
3. **The library never fetches on its own.** A dictionary is only ever bytes the
   embedder registered, one nome ships, or one the embedder's pack handler
   obtained when asked (rule 7). Text whose `hyphens: auto` asks for
   a language neither answers breaks only at its own soft hyphens, and the
   projection reports the warning beside the missing-glyph one
   (`Projection.MissingHyphenation()`, Rust `missing_hyphenation()`, Java
   `missingHyphenation()`, C# `MissingHyphenation()`): the distinct `lang`
   tags, lower case, in document order, at most 32 (`pl, cy`); the CLI prints
   it as `nome: warning: missing-hyphenation: ...`. An element with no `lang`
   asks for no dictionary and is not reported.
4. **Determinism.** The dictionaries an engine was built with are part of a
   render's inputs, as its settings are: two engines with the same document,
   settings and registered dictionary bytes render the same PDF in every
   host, and an engine reads its configuration's registrations once, when it
   is built. The packed registry is an execution input like a setting
   (§5.5): installed in the engine's execution context and read by the text
   pass through the port (`hyphenation-pack`), never handed down the call
   graph. A configuration that registers none renders as it always did.
5. **The CLI's resource store** (host/cli, not the library). The `nome`
   command is the one place nome fetches its own data, and only what its
   pinned catalogue names: `release/resources.tsv`, generated by
   `tools/resources_catalogue.py` from hyph-utf8 and LibreOffice's
   dictionaries at pinned commits, from ICU release-76-1's Lao, Khmer and
   Burmese word lists (kind `segmentation`) and from the font packs of §5.3,
   embedded in the binary. A row is an id, BCP 47 tags (a pack's name for a
   font pack), a format registration reads (`tex`, `dic`; `icu`; `ttf`,
   `otf`), the
   exact byte size, the SHA-256, the SPDX licence, `ship` or `fetch-only`
   (every licence option copyleft: never carried in a nome package, only
   fetched into a user's cache), the upstream version and an `https://` URL;
   a row nome's registration refuses is left out
   ([decisions](docs/research/resource-catalogue.md)). The rules:
   - **Cache.** Per user (`NOME_CACHE_DIR`; else an absolute
     `$XDG_CACHE_HOME/nome`; else `~/Library/Caches/nome` on macOS,
     `%LOCALAPPDATA%\nome\cache` on Windows, `~/.cache/nome`), addressed by
     content: `resources/sha256/<digest>`. Every read checks the size and
     the digest; a file whose digest is not its name is removed and treated
     as absent.
   - **Fetch.** HTTPS only, through curl as transport (no `.curlrc`, no
     redirect followed, HTTPS to the end, at most the pinned size), into a
     temporary file in the cache, renamed into place only after the size and
     digest match; nothing downloaded is executed or made executable. A URL
     in a document is never a resource-store URL: documents resolve only
     through the resolvers the command line grants.
   - **Render.** `--hyphenation TAG=PATH[:FORMAT]` and `--font-pack
     NAME[=PATH]` register files (a pack named alone comes from the cache or
     catalogue). When a render reports missing dictionaries (rule 3) and
     there is no lockfile, the CLI answers them through rule 7's pack
     requests: each tag's catalogue dictionary by rule 2's lookup -- from the
     cache, else fetched unless `--offline` -- registered for
     the catalogue tag that matched, and the document rendered again. A
     `fetch-only` dictionary is fetched only with `--accept-licences` or a
     yes at the terminal prompt (its licence and URL are shown), a font pack
     for characters no face drew only with `--fetch-fonts` (a cached one is
     used); a tag it cannot answer stays a warning, followed by a hint
     naming `nome resources fetch TAG`, `--accept-licences` or
     `--hyphenation`.
   - **Lockfile.** `nome-resources.lock` in the current directory (or
     `--lockfile`), written by `nome resources pin`: a header line and one
     row per resource -- kind, id, the tags it is registered for, format,
     size, SHA-256. With a lockfile every locked resource is registered
     before the render and nothing else is fetched or used from the cache;
     a locked resource is taken only by its digest (from the cache, else
     from the catalogue row with that id and digest), and one that cannot be
     had is an error, never a different PDF. So a document, its settings and
     its lockfile determine the output (rule 4).
   - **Commands.** `nome resources list | fetch | verify | pin | prune`,
     with `--offline`, `--lockfile` and `--catalogue` (a replacement
     catalogue file, e.g. a mirror, under the same checks).
   - **Packs.** A resource pack (rule 6) is a catalogue row of kind `pack`,
     format `nomepack`, whose size and SHA-256 are the pack file's
     (`nome-pack-NAME.nomepack`, written by `tools/resource_packs.py`) and
     whose last column is `pack:` and its members -- `TAG=ID` for a
     dictionary and the tag it is registered for, `ID` for a font pack --
     each a `ship` row of its own. The CLI never downloads a pack whole: `nome
     resources fetch NAME` fetches and verifies its members, `--pack NAME`
     registers them as the pack file would (`--pack PATH` registers a pack
     file), `nome resources pin NAME` locks each member by its digest, and a
     missing language's lookup also reads the packs' members, which come
     first in the catalogue and so win a tie: in a slim CLI a missing `de` is
     fetched as `hyphenation-de`'s member, the bundled German, and the PDF is
     the default CLI's.
6. **Resource packs.** One file carries what a language or a region needs
   -- its hyphenation and segmentation dictionaries, its pack fonts (§5.3) and their licence
   notices -- and is registered with ONE call: `Config.Pack(bytes)` in Go
   (the config's `Err`, D1534), `Config::pack` in Rust (a `Result`), `Config.pack` /
   `Config.Pack` in Java and C# (an `IllegalArgumentException` /
   `ArgumentException`), `config.pack(bytes)` in the WebAssembly SDK. The
   format (`kin/respack.kin`, version 1, numbers big-endian): `NOMEPACK`, a
   version byte 1, the name (a length byte, 1 to 64 of `a-z 0-9 -`), an
   entry count (two bytes, 1 to 4,096), then each entry: a kind byte (1
   dictionary, 2 font, 3 notice), its key (a length byte and 1 to 255 bytes:
   the language tag, the font pack's name, the notice's file name), its
   format (a length byte and `tex`, `pat` or `dic` for a dictionary, empty
   otherwise) and its bytes (a four-byte length); nothing follows the last.
   A dictionary is the upstream file unmodified, registered for its key as
   `Hyphenation` registers one; a font is a pinned pack face, kept as
   `FontPack` keeps one. Kin checks the whole pack -- layout, tags, formats,
   faces against their pins, every dictionary parsed -- before the
   configuration changes; any refusal refuses the pack, naming the entry
   and the reason, and leaves the configuration as it was. Later entries
   and later calls replace earlier registrations for the same tag. nome's
   packs (`release/packs.json`): the ten one-language `hyphenation-LANG`
   packs and `hyphenation-bundled` (the bundled sources), `europe-west`,
   `europe-nordic`, `europe-central-east`, `mena` (the Arabic and Hebrew
   faces, Turkish and Kurmanji), `south-asia` (the Devanagari and Bengali
   faces and twelve Indic dictionaries), `southeast-asia` (Thai, and version 2) and `cjk`
   (the four CJK faces), only `ship` members; native releases carry each as
   its own artifact, and every member stays available on its own (rule 5).
   VERSION 2 (B14/B15) is version 1 and one more kind, 4, a SEGMENTATION
   DICTIONARY: its key a language tag, its format `icu`, its bytes an ICU
   word list registered as `Segmentation` registers one (below); a version 1
   pack holding one is refused, and nome writes version 2 only for a pack
   that has one, so every other pack is the bytes it was. nome's packs with
   word lists: `segmentation-lo`, `segmentation-km`, `segmentation-my` (one
   language each) and `southeast-asia` (the Thai face, hyph-utf8 `th`, and
   the three). VERSION 3 (B21) adds kind 5, a PRECOMPILED DICTIONARY: its
   key a language tag, no format, its bytes left-min, right-min, a
   non-standard flag (0 or 1), levels (0, one level), a four-byte unit
   count and that many six-bit trie units (`kin/hyphenreg.kin`,
   `hr-register-trie`), registered as the source they were made from
   registers, record for record, with nothing parsed. The units are
   untrusted: kin walks the whole trie once first (every unit below 64, the
   alphabet ascending scalar values, every address inside the trie, every
   list of siblings a tree in preorder, 64 letters deep at most, every entry
   inside it) and refuses one that fails by name. A pack of version 1 or 2
   holding one is refused. nome writes kind 5 only for the ten bundled
   dictionaries, which a default build already ships compiled, so those
   packs (the ten, `hyphenation-bundled`, `europe-west`, `europe-nordic`,
   `europe-central-east`, `mena`) are version 3 and every other dictionary
   is its upstream file. Quotes and OpenType language systems follow `lang` from
   built-in tables; nome reads no other per-locale data.
7. **Pack requests (D1462).** A render may ASK for what its warnings name --
   a hyphenation dictionary (rule 3), a segmentation word list, a font pack
   for characters no face drew -- through a resource port on the
   configuration, emon's pack SDK in nome's names: `Config.Packs(p)` in Go,
   `Config::packs` in Rust, `config.packs` / `Config.Packs` in Java and C#,
   `config.packs(p)` in the WebAssembly SDK, `nome_config_packs` in C,
   `Config::packs` in C++, `config-packs` in the pod
   ([settings](docs/settings.md#pack-requests),
   [design](docs/research/pack-requests.md)). The rules:
   - **Kin says what; the host does the I/O.** `nome.packreq` writes the
     requests from the pinned catalogue (`nome.packcat`, generated from
     `release/resources.tsv`) by rule 5's lookup -- id, kind, the tag it is
     registered for, format, exact size, SHA-256, SPDX licence, whether nome
     may redistribute it (`ship`), version, URLs best first (the pinned one,
     the same commit on jsDelivr, then the embedder's mirrors) and the
     fallback -- and decides which action a handler's answer comes to
     (`pq-action`), which URLs a fetcher may use (HTTPS, or HTTP to a
     loopback host: `pq-url-ok`) and whether bytes are the pinned ones (exact
     size, then SHA-256: `pq-verify`, for every byte whatever its source).
     The host keeps the handler call, the fetcher, the cache
     (`ROOT/resources/sha256/HEX`, rule 5's root and layout; Cache Storage,
     IndexedDB or the embedder's own in JavaScript) and the status and
     download events.
   - **Secure by default.** A configuration without a handler, or one in
     mode NEVER (the default), asks nothing, fetches nothing and renders the
     bytes it always did. CACHE uses memory and the cache and asks the hook;
     only AUTO with a fetcher reaches the network. The handler answers each
     request FETCH, PROVIDE (bytes), DECLINE or DEFER.
   - **A render does not fail for a pack unless asked to.** What is obtained
     is registered on a copy of the configuration (as rule 1 and §5.3's font
     packs register) and the document is rendered again by an engine built
     from it; what is not leaves a note (`pack-declined:ID; fallback: ...`)
     and the first render stands: no hyphenation for that language, UAX #14
     breaking, the configured fonts. A REQUIRED handler (D1473: `SetRequired`
     / `required` / `Required`, `NOME_PACKS_REQUIRED` in C, `--require-packs`
     in the CLI; off by default) instead fails the render with
     `pack-required: NOTE | NOTE` (kin's `pq-required`), naming each request
     that ended without its bytes; in mode NEVER it asks nothing and fails any
     render that needs a pack. Determinism (rule 4) holds per answer: the same
     document, settings and obtained bytes print the same PDF in every host.
   - **A font request names the face the fallback would use (D1473).** A
     character no face drew asks for the pack §5.3's fallback draws it in
     (`bf-pack-script`, `bf-pack-rank`): kana cjk-jp, Hangul cjk-kr, Bopomofo
     cjk-tc, Han the pack its element's content language names
     (`ut-cjk-region`: `ja`, `ko`, `zh-Hant`/`TW`/`HK`/`MO`/`yue`,
     `zh-Hans`/`CN`/`SG`/`MY`/`zh`); Han no language places asks for nothing
     when another CJK pack is asked for (that pack draws it) and for cjk-sc
     otherwise.
   - **Licences are the end user's choice.** A `fetch-only` resource
     (copyleft-only: GPL, LGPL, CC BY-SA) is never in a nome package; a
     request for one carries its licence and URL, and the handler decides.
     The CLI fetches it only with `--accept-licences` or a yes at its prompt.

**Segmentation dictionaries (B14/B15).** A word list the Southeast Asian
segmentation above splits runs by is a resource an embedder supplies, as a
hyphenation dictionary is: `Config.Segmentation(tag, format, bytes)` in Go (the
config's `Err`, D1534), `Config::segmentation` in Rust (a `Result`), `Config.segmentation`
in Java and `Config.Segmentation` in C# (an `IllegalArgumentException` /
`ArgumentException`), `config.segmentation(tag, format, words)` in the
WebAssembly SDK, or a pack's kind-4 entry. The one format, `icu`, is ICU's
brkitr dictionary source (`thaidict.txt`, `laodict.txt`, `khmerdict.txt`,
`burmesedict.txt`): UTF-8, a leading BOM allowed, one word a line (split at
`\n`, white space stripped), `#` comments. Kin packs it at registration into
the six-bit units kin/scripts/segdict.py lays out for the built-in Thai table
-- ICU's `thaidict.txt` registered is the built-in table unit for unit, and
`bb engine` pins what the other three pack to -- and stores it in the
engine's one registry beside the hyphenation dictionaries (a record no
hyphenation lookup finds). The script is that of the first word whose
characters are all one script's run characters; a word with another
character can never match a run, so is left out, as ICU's own lists' digits,
signs and joiners are. Refused, with the reason and the configuration
unchanged: a malformed tag, a format other than `icu`, bytes that are not
UTF-8, no word in a script nome segments, more than 124 distinct
characters, a word of more than 128. A later registration for the same tag
replaces the earlier; THE LAST ONE REGISTERED FOR A SCRIPT ANSWERS ITS RUNS,
whatever the elements' `lang` (a registered Thai list before the built-in
one). The library never fetches one: a document whose text has a Lao, Khmer
or Myanmar run no registration answers reports the warning
(`Projection.MissingSegmentation()`, Rust `missing_segmentation()`, Java
`missingSegmentation()`, C# `MissingSegmentation()`, the SDK's
`engine.missingSegmentation`): `lo`, `km`, `my`, in the order the text first
has them; the CLI prints it as `nome: warning: missing-segmentation: ...` and
answers it as it answers a missing hyphenation dictionary (rule 5: the
catalogue's `segmentation` rows `icu/laodict`, `icu/khmerdict`,
`icu/burmesedict`, or a pack's member, fetched unless offline, registered,
rendered again; `--segmentation TAG=PATH` registers a file).

### 5.2 Host ports (hand-written per target, kin-tagged, linkage annotated)

| Port | Answers | Why not ported |
| --- | --- | --- |
| `Blob` | immutable bytes, slices of them | every language's byte buffer differs |
| `Resource` | URL → `Blob`, dispatched by scheme (§5.3) | I/O, and the policy is the embedder's |
| `Image` | encoded resource handles and attachment storage | native ownership and lifetimes; implemented codecs and format decisions are kin's |
| `FontSource` | opt-in platform directory facts and bounded system font file `Blob`s; absent on wasm/browser; bundled bytes use `Resource` | hosts enumerate/read; kin indexes name/OS2 and TTC members, caches by mtimes and matches faces |
| `Task` | fork / join (§6) | four unrelated concurrency models |
| `Entropy` | random bytes for encryption, on the engine's config (§8); the platform's CSPRNG by default | only the platform has them, and determinism (§7) demands they be fakeable. The host reads them and hands them to kin in the emission job, as it hands over a resource; kin calls no port for them (D1415). There is no `Clock`: the writer reads no time (§2.3) |
| `Provider` | `acquire(key, options)` / `release(thing)` for expanders (§2.0.2) | config, data sources and the like are the embedder's entirely |

Note what is **not** in the table: shaping, layout, and anything that decides
where a glyph goes.

Bidi sits on the same line as shaping: each character's embedding level, a
line's visual order and every pen walked over it are kin's (`nome.bidi`,
`nome.para`), and so is the loop over paragraphs that calls them --
`nome.textpass`'s `tp-text-pass` reads each paragraph's `direction` and
`unicode-bidi`, fills each inline's for the resolver, and splits the shaper's
runs by face, by level and by script (D1055). D208's reason for keeping it in
the host -- that kin could not index into a sheet -- was a capability gap that
§5.6 closed (D1033), and the fonts it shapes with arrive as §5.6's face table
(D1054).

**DEFLATE is not in the table either, and was.** `nome.inflate` and
`nome.deflate` implement RFC 1951 and RFC 1950 in kin. The reason is §7:
**compression is not decompression**. Every zlib on earth decompresses a
stream to the same bytes, so an inflate port would be harmless — but two
zlibs at different versions or different levels *compress* the same input to
different bytes, and a PDF whose content streams differ by target is exactly
what §7 forbids. A compressor's output is a choice (RFC 1951 §4: "a
compressor need not follow it in order to be compliant"), and a choice made
by the host is a choice nome does not control. Inflate follows deflate into
kin rather than being split from it, because the two share §3.2.5's tables
and a pair that disagreed would be worse than either alone.

Brotli decoding is also kin's (D1161). RFC 7932 is deterministic byte and
integer logic, expressible through §5.6's existing arenas. The former planned
host port was never implemented; four native codecs would duplicate a boundary
that §5.6 no longer requires. The decoder accepts the RFC window sizes (10–24), context maps, block switching and the full static dictionary with
all 121 transforms. Input and decoded output are capped at 64 MiB; callers
supply a smaller exact output budget for WOFF2. Truncation, invalid codes,
nonzero padding, trailing bytes and budget overflow fail atomically. WOFF2
reconstruction separately caps the final sfnt/TTC at 64 MiB, 4095 table entries
and 4096 collection members; a decoded-size header never causes an unchecked
allocation. Metadata/private content is ignored after its ranges are checked.

`Image` is deliberately thin. Hosts retain encoded bytes and attach resource
handles and immutable parsed SVG arenas at kin-requested keys. Kin reads independent intrinsic dimensions, ratio and density for
layout, passes JPEG bytes through, and decodes PNG only when its PDF route
requires pixels. WebP is decoded entirely in kin before its RGB/SMask planes
are emitted. The GIF decoder and JP2 reader are also kin's, and so are their
production callers (§2.3, B6). No host codec decides these routes.

### 5.3 Resource resolution is scheme-dispatched

Every URL in a document reaches the same place: `src`, `href`, `url()` in CSS,
`@import`, **`@font-face src`**, and `ctx.resource()` in an expander. Fonts are
emphasised because they are the one people expect to be special and it is not:
a webfont at `org://fonts/acme-sans.woff2` resolves through the same registry as
an image, so any scheme an embedder registers works for fonts too (§2.1).

What resolves a URL is chosen **by scheme**, from a registry on the config:

    config.resolver("file", …)
    config.resolver("org", …)        ; org://my-company-thing
    config.resolver("https", …)

This is the point of the design rather than a detail. A document engine is
almost always embedded in something that already knows where its content lives
— a CMS, an asset pipeline, a content-addressed store, a database — and
`org://my-company-thing` resolving through the embedder's own code is how a
document references that content without nome knowing anything about it.

The internal `nome-font:` scheme names the pinned bundled catalogue (§2.1).
Native hosts supply embedded bytes; wasm uses the SDK's deferred package I/O.
These bytes consume resource byte grants but no external-fetch grant. UA font
loads do not increase the public external resolve count. A wasm module may
reuse validated pinned assets; each document's registry still accounts for
its own resources.

Optional font packages provide their pinned files and an authored
`@font-face` stylesheet. An embedder may serve the stylesheet and its relative
font URL through an authorized resolver, using the usual resource grants.
Preparing a pack leaves the bundled catalogue and embedded font payload
unchanged. [Font package preparation](docs/fonts.md#optional-noto-font-packages).

A pack may instead be REGISTERED on the configuration (`Config.FontPack(pack,
bytes)` in Go, `Config::font_pack`, `Config.fontPack`, `Config.FontPack`;
`config.fontPack(pack, source?)` in Wasm). The catalogue pins each pack face's
URL (`nome-font:NotoSansArabic-Regular.ttf`), family, length and CRC-32 in
kin beside the bundled faces, after them in id order: `arabic`, `hebrew`,
`devanagari`, `bengali`, `thai`, `cjk-jp`, `cjk-kr`, `cjk-sc`, `cjk-tc`.
Registering adds one user-agent `@font-face` rule, family `nome-bundled <family>`
(`Noto Sans Arabic`, `Noto Sans Devanagari`, ...), so the face follows the
bundled faces in the face table and the existing authored-name, alias and
generic rules apply to it: an authored `@font-face` of the same family still
wins, names match case-insensitively, and a quoted name stays literal. Faces
load on demand, as every bundled face does: only when a used `font-family`
list names the family. The embedder's bytes are checked against the pinned
length and CRC-32 before use and refused with `font-pack-integrity` (native
registration) or `bundled-font-integrity` (a Wasm fetch) otherwise; an unknown
pack name is refused. Pack bytes are charged to the resource byte grants and
are not external fetches, like the bundled faces. Wasm resolves the bytes by the
SDK's deferred I/O, by default from the `@3sln/nome-fonts-<pack>` package, and
treats an absent package as an absent resource. A configuration that registers
no pack is byte-for-byte what it was: no rule, no face, no request.

A registered pack also draws, unasked, the characters of ITS SCRIPT that no
family in an element's `font-family` list covers (D1360). For a character the
list cannot draw the order is: the document's own `@font-face` faces in
declaration order; then the registered packs made for the character's script;
then the bundled faces, Noto Sans Symbols 2 last; then the element face's
`.notdef`, counted as a missing glyph (D1299). A pack's script is a set of
Unicode blocks (`bf-pack-script`): Arabic U+0600–06FF, 0750–077F, 0870–08FF,
FB50–FDFF and FE70–FEFF; Hebrew 0590–05FF and FB1D–FB4F; Devanagari 0900–097F
and A8E0–A8FF; Bengali 0980–09FF; Thai 0E00–0E7F; and, shared by the four CJK
packs, Han (CJK radicals, symbols and punctuation, enclosed and compatibility
forms, the unified ideographs and their extensions, full-width forms), kana,
Hangul and Bopomofo. Among the registered CJK packs, kana goes to JP, Hangul
to KR and Bopomofo to TC first; then to the pack the element's content
language names (`lang`, inherited: `ja` JP, `ko` KR; Chinese by its script
subtag, `Hant` TC and `Hans` SC, then its region, `TW` `HK` `MO` TC and `CN`
`SG` `MY` SC, then an extended language, `yue` TC, and SC otherwise); then
in catalogue order, JP, KR, SC, TC. A character in no pack's script falls back
as it did before, every face in declaration order and Symbols 2 last. The pack
face is fetched only when a character asks for it -- a face left pending (R1)
that a character's script reaches is filled and the stage runs again, and Wasm
supplies it through the deferred resolver exactly as it supplies a named
family. A configuration that registers no pack has no pack face, so its
fallback is unchanged byte for byte.

Eight rules, each a decision. (This said "six" for as long as there were six;
rules 7 and 8 arrived later, and a count written next to a list is a count that
goes stale — so the list is the authority and this sentence exists to say that
the previous one was wrong rather than to quietly stop being wrong.)

1. **An unregistered scheme is a named error**, never a silently skipped
   resource. A missing image that reports nothing is the failure mode every
   document pipeline has and nobody wants.
2. **Network schemes are opt-in.** No resolver for `http` or `https` is
   registered by default, in any target. Fetching by default makes a document a
   request forgery and makes rendering non-reproducible; an embedder that wants
   it says so.
3. **Relative URLs resolve against a base** — the config's base URL, overridden
   by `<base href>`. Resolution follows the URL standard, so a relative reference
   inside an `org://` document stays inside that scheme.
4. **Results are cached by resolved URL for the run.** The same URL asked twice
   answers the same bytes, which serves determinism (§7) and performance at once.
   Every OUTCOME is cached and not only the successes: asked twice and denied
   twice is the same rule, and a cache that remembered only bytes would make a
   denial depend on how many times it was asked.

   `data:` is the exception, and it is not one in substance: its bytes are in
   the URL, so the cache would hold a second copy of something already held —
   which for a large inline image is the whole point of not doing it. Decoding
   is a pure function of the URL, so determinism does not need the cache here.
5. **A resolver may deny**, and denial is distinct from absence: "this exists and
   you may not have it" and "there is nothing here" are different errors and a
   policy hook that conflates them cannot be audited.
6. **Reproducibility across runs is the embedder's** for custom schemes. nome
   guarantees that identical inputs give identical output (§7); whether
   `org://thing` is the same bytes tomorrow is not something nome can promise,
   and it says so rather than implying otherwise.
7. **What is cached is the PARSED form, not only the bytes.** A stylesheet
   reached twice is tokenized and parsed once, and the second reference gets
   the arena that already holds it. Same for a decoded image and a parsed font.

   This is a rule rather than an optimisation because of what §2.0 makes
   ordinary: a component vocabulary links its stylesheet from **every
   instance**, so a document with four hundred `<x-card>`s reaches the same
   sheet four hundred times. Caching only the bytes would make that four
   hundred parses of the same bytes — the same work, arrived at four hundred
   times, producing four hundred identical arenas.

   The key is the **resolved URL**, which is the same key rule 4 uses, so the
   two caches answer the same question at two depths and cannot disagree about
   what "the same resource" means.

8. **A resolver may say NOT YET, and that is the only outcome that may be asked
   again.** Every other answer is final: absent, denied, failed, no resolver,
   bad URL — a fetch that failed is not retried, because retrying would make the
   output depend on how many times something was asked. "Not yet" is the one
   answer that is *not about the resource*: it says the HOST has not finished,
   which is a fact about the host and not about the document.

   **THIS IS §2.0.3 REACHING THE RESOLVE PHASE**, and it is the other half of
   that section rather than a new idea. A host that can block never produces this
   outcome — it waits on its own future inside the resolver and answers bytes, so
   Rust, Go, Java and C# will never see it. A host that cannot block has no
   resolver it can write at all, because a resolver is called synchronously from
   inside the resolve phase and JavaScript cannot block on a promise. So the
   resolve phase becomes what expansion already is: the HOST owns the loop.

       loop: resolve as far as it can
             ask which URLs it wanted and could not have
             fetch them — awaiting, if the host is one that must
             supply them and resolve again

   The loop ends when nothing more is wanted, which terminates because each
   round either fills a position or learns that it cannot, and an `@import`
   can only name URLs the round it arrived in.

   **AND "NOT YET" IS THE ONE OUTCOME THAT IS NOT CACHED.** Rule 4 caches every
   outcome including the failures, for a reason: a denial that depended on how
   many times it was asked would not be auditable. Caching "not yet" would make
   it permanent, which is the opposite of what it means — so it joins "no
   resolver registered" as the second answer the cache does not keep, and for
   the same underlying reason: neither is a fact about the resource.

Resolution is also where the resource limits of §5.5 are enforced, because it is
the one place every byte enters.

Stock resolvers are opt-in factories; **none is registered by default**, including
`file`. `files(root, {extensions})` pins the canonical root at first use,
canonicalizes each candidate, compares
whole path components and denies a symlink escaping that root, including a
dangling link. Retargeting the root alias never changes that grant. File URLs name
absolute paths under the canonical root. Extensions are an optional exact list
including the dot, checked on the canonical target; an empty list permits any
extension. Policy denial is `denied`, never `absent`.

`http({allowHosts, maxBytes, timeout, maxRedirects, denyPrivateAddrs})` defaults to
32 MiB, 30,000 milliseconds, five redirects and private-address denial. An empty
host list permits public hosts; a nonempty list restricts every request to those
canonical hostnames. Redirects may stay on their host; a different host requires
explicit admission in `allowHosts`. Every hop resolves DNS anew, checks **every**
returned address, and pins the actual connection to an approved address while
retaining the URL's HTTP Host and TLS certificate identity. Loopback, link-local,
private, metadata, special-use and non-global IPv6 addresses are denied by default.
Proxies, automatic redirects and transport decompression are disabled. Timeouts
are the named `failed("resolver-timeout")` outcome, cached for the run like other
final outcomes. Oversize bodies are `denied("resolver-max-bytes")`.

The policy state machine is kin's; hosts supply canonical paths, DNS answers,
bounded bytes and transport results. Java and Rust use curl with its config file
disabled. Node supplies DNS and pinned HTTP; browser fetch cannot provide those
primitives, so the JS stock HTTP resolver denies protected browser requests.
Disabling private-address denial explicitly enables browser fetch, still bounded
by size, time, host and redirect policy where the browser exposes the response.
See [resolver security](docs/security.md) for binding spellings and local gates.

### 5.4 The `Task` port

See §6.

### 5.5 Limits

Every port is bounded, and every bound is configurable and reported as a named
error rather than a hang: total resource bytes, per-resource bytes, expansion
depth and count, document node count, layout iteration count, page count,
per-image and aggregate decoded pixels, completed external fetches, DOM/SVG
recursion and import depth, and wall-clock budget per completed stage.
Defaults, environment names, units and scopes are generated from kin in
[the limits table](docs/limits.md).

Bitmap PNG/WebP/GIF/JPEG/JP2 dimensions are admitted from headers before pixel
allocation. `pixels` defaults to 67,108,864; `pixels-total` counts source images
once per document and, since D1714, the raster allocations of ONE PAGE in a
fresh page budget seeded from those source pixels: a page's raster islands
(every output) and its rasterisation (PNG). What the limit protects is the
peak pixel memory and the raster work of one unit, so a document is not
refused for its length -- its whole raster work is at most `pages` times the
limit, its time `stage-ms`'s, and with N executor threads its peak raster
memory up to N pages'. A raster walk charges what it allocates or redoes: a
surface the first time a walk frame needs it (the page, a group, a mask), a
reused surface's cleared dirty box, a clip path's converted rows (a rectangle
clip converts none), an island's filter planes. The D1710 chart frame charges
1,334,196 pixels at 480p and 6,736,848 at 1080p (main: 57,798,720 and
292,377,600, the latter past the default limit alone). Vector SVG consumes pixels only when rasterized. `fetches`
is charged in `rr-charge` for completed resolver outcomes, including absence,
denial and failure; cached outcomes, unresolved/deferred attempts and data URLs
do not consume another external fetch. Native registries retain cached outcomes
and counters across `ctx.resource` and resolution rounds.

Tree links check parent depth and reparented subtrees, including shadow/template
edges. The parser also checks open elements, bounding inert template nesting
before any host recursion. SVG use cycles retain omission semantics; acyclic
instancing uses the depth bound. Tree depth has an effective safety ceiling of
256 and one image has a ceiling of 134,217,728 pixels, enforced in kin even if
configuration grants more; diagnostics report the effective bound. PNG IDAT
inflation cannot exceed IHDR scanline/filter bytes (including Adam7 passes),
Scanline bit counts and sample offsets widen before division, preserving a
positive inflate bound even for very wide 16-bit images. PNG ICC inflation is
resource-bounded, and WOFF1 tables cannot inflate beyond
origLength or reconstruct beyond the admitted font envelope.

Layout work is bounded deterministically by `work` (D1620), a budget in
fragments rather than a clock. Each pagination pass (`rd-pages-step`, and the
footnote flow's trial layouts in `fl-run`) charges each page the fragments its
layout pushed, measures included, read once a page off the fragment arena's
length, so no counter runs in a layout loop. The pass is refused, by name, at
the end of the first page whose gas exceeds `work` x (boxes + `lk-work-base` +
`lk-work-page` per page laid out); the refusal reports the rate reached,
rounded up, so it is the same sentence in every host. A page laid out again
after an unwind keeps its gas spent. The default leaves about seventeen times
the highest rate measured over the inventory and the stress tables; a
super-linear layout (a table measuring every row on every page) is refused
within about twenty pages. `nodes` defaults to 100,000,000 and is clamped by
kin to `lk-node-ceiling`, the node count whose widest dense row address
fits one arena (82,595,522 at the text cache's 26 cells a box; a layout
box's row is 24). No arena holds
more than `lk-arena-ceiling` cells (2,147,483,591, the smallest maximum
array length of the four hosts). Each host's port refuses growth past
that limit by name (`arena-ceiling`). Kin checks computed sizes in 64 bits
(`lk-arena-room`). Optional records such as a layout box's cold fields,
table records and distinct style blocks are charged when appended and can
exhaust the arena before the node limit.

Generators (§2.0.5, D1698) are bounded by `generated-bytes` (kind 15, default
1 GiB): every byte of a frame and a chunk a document's generators answer,
summed as each arrives (`gr-charge`, `nome.bulkgen`); and each chunk is one
unit of `work`, at most `work` x (`lk-work-base` + the KiB generated) chunks a
document, so a source answering empty chunks forever is refused by name.

Hosts measure monotonic elapsed nanoseconds at completed stage boundaries; kin
checks `stage-ms` and reports the crossed threshold (`limit + 1`) so refusal
sentences agree across hosts. This boundary check does not preempt a running
stage. The Wasm ABI accepts host time via `nome_stage_check`. JS
supplies its clock and uses split projection/emission handles to check each
boundary. Raw ABI consumers supply their own elapsed time. Parallel tasks inherit
the invoking thread's configured limits/settings and rethrow the first failed
submission with its original named error after joining all workers.

**"Total resource bytes" is total FOR THE DOCUMENT**, and saying so is not a
detail. The obvious implementation keeps the running total on the resource
registry, which is the same scope §5.3 rule 4 gives the cache — and that reading
holds only while a document has exactly one registry for its whole life. It does
not: the resolve phase may run in ROUNDS (§2.0.3), an expander may read a
resource through `ctx.resource` during stage 1, and a host that built a fresh
registry for each of those would hand the document a fresh budget each time. A
bound that resets is not a bound, so the total belongs to the document and every
registry it builds charges against the same one.

The per-resource bound is unaffected, because it is a fact about one resource and
has no scope to get wrong. Both are checked where every byte enters, and the
per-resource one is checked FIRST so that a hundred-megabyte font inside a
sixty-four-megabyte budget says which resource was too big rather than that the
document was.

**HOW A BOUND OR A SETTING REACHES THE CORE, which is not "on the config" in the
way the rest of §8 means it.** Both are read through the port by a call that
takes only the bound's own name — `limit-of`, `setting-of` — and nothing else.
That is deliberate: the alternative is threading a configuration value through
every signature in the call graph that might one day want it, and the modules
that read a bound are the ones deepest in it.

A host binds configured inputs where the port can read them. Rust, Java and C#
install an engine's settings, limits, dictionaries and executor on the calling
thread for the length of each engine call and put back what the thread had when
it returns or unwinds (D1495); nothing is left installed by building an engine.
Wasm installation belongs to its module instance.

**Go binds an immutable engine execution context at SDK entry.** Engines snapshot
their own configured settings/limits; omitted inputs use environment/defaults,
not another engine's installation. Unmarshaled documents start with a default query context. Documents retain
their originating context for
queries with no engine parameter. Each execution pins its goroutine to a native
thread, binds a private frame and restores the previous frame on return or panic.
Nested calls on the same engine retain the frame; a different engine gets an
independent frame. Staged calls may enter on different goroutines. Task workers
inherit a snapshot and restore it after each task, under serial and parallel
runners alike. No global render lock serializes independent engines. Native
thread IDs use OS I/O on Darwin, Linux and Windows; other Go platforms refuse
`execution-context-unsupported-platform`. Unscoped low-level port probes retain
synchronized process defaults for diagnostics; they do not configure SDK renders.
Settings/limit policy and diagnostics remain kin's. Mutable Documents still
require exclusive access while a stage or lazy query changes their arenas.

**And the environment is the POKE and not the surface.** `NOME_LIMIT_DEPTH` and
`NOME_SETTING_PROFILE_PART` are how a gate reaches in from outside without
building a host at all, which is what makes the four targets comparable. An
embedder says `PDF/A-2a` and `flip-long-edge`, and the host layer is where those
spellings live — because a spelling is a fact about how people write things down,
and the core holds numbers.

---

### 5.6 How host glue moves into kin

D190, D208 and D215 kept work in the host for reasons that were **gaps in
what kin could express, not principles**: "`nome.lang` has no way to build a
`Blob` from an arena", and a cascade winner "names a SHEET, which kin has no
way to index into". `nome.test` already builds blobs and arenas in all four
targets; that the engine may not is a vocabulary convention. So glue moves
behind these primitives, every one of them data handed IN by the host -- kin
still never calls out (§6, D510):

| Primitive | What it is | What it unlocks |
| --- | --- | --- |
| Keyword tables | `nome.lang/keywords`, a data emitter that lays a list of words out as a flat table at generate time, and `nome.kwtable`'s `kw-index` | every keyword `switch` in a host; kin has no string literal |
| The computed-text table | `nome.usedtext`'s slots, each a property row: a `Blob` of interned texts and a `Cells` of spans and writers per node and slot. The hosts filled it from their own `Value` (D1034); since D1106 kin fills it (`su-fill`, over style sharing's classes, D1091) and the host holds the arenas | every style read: keywords, lengths, the font-size chain |
| `Bytes` | an owned, growable byte buffer kin writes and reads, viewed as a `Blob` where it is read (`new-bytes`, `bytes-len`, `bytes-at`, `bytes-push`, `bytes-drop`, `bytes-blob`; D1106) -- a `Vec<u8>` in Rust, a slice in Go, a copied `byte[]` view in Java and C# | substitution and the computed value (D1106), every declaration's text, the computed-text table, a `style` attribute's sheet (`rb-style-attr`, B22); generated text next |
| `Blobs` | a list of immutable blobs, read by shared borrow (`blobs-len`, `blobs-at`; D1054) -- `&[&[u8]]`, `[][]byte`, `byte[][]` -- so no `&mut` is taken out of a container | sheets (D208), faces (D1054), image bytes |
| A face table | three things the host fills from its resolve phase (D1054): `faces`, a `Blobs` of every face's sfnt in the order the document declared them, then every derived face kin planned (D1299); `fdesc`, a `Blob` of every face's `family;weight;style;stretch;range` descriptor text, concatenated; and `fspan`, a `Cells` with a start and a length a face into `fdesc`. NOTHING ELSE: the em square is the face's own `head`, and its `cmap`, `hhea`, `OS/2`, `post`, `GSUB` and `GPOS` were kin's already | the text pass and its face choice (`nome.textfaces`: the face set, `fp-choose` per element and per character, coverage, the line metrics); since D1125 the resolve program chooses font URLs and descriptors and unwraps WOFF/WOFF2 in kin; hosts keep the returned program handles and perform the requested I/O (§5.3) |
| The image tables | two `Cells` the host fills from its resolve phase: `imgs` (D1048/D1148), legacy two-cell presence/dimension rows plus an optional SVG metadata tail with independent natural LU dimensions (-1 absent) and ratio (0 absent; the negative -1160/0 marker denotes an intrinsic-free CSS gradient), after density, and `cimg` (D1095), every picture a computed value named, by its key -- element, property row, which image, pseudo-element -- with its natural width and height after its density (-1 for bytes no codec reads), in any order. Which `background-image` items are layers (`bgx`/`bgl`) is kin's, read off the computed-text table (`pf-layer-tables`), and so is which pictures the PDF embeds for them (`pf-bg-pictures`). D1413 adds `skeys`/`spics` to `pj-project`: each element's fetched `shape-outside` picture (key `n` 0, no pseudo-element, `pj-shape-prop`), in element order, as the three blobs emission binds -- kind, bytes, vector source -- which kin decodes and thresholds | the paint arenas' replaced kind, the image arena and the lattices; since D1125 kin chooses picture URLs, densities and header readers; hosts store encoded resource handles and perform the requested I/O (§5.3) |
| The writing-mode table | `wmd`, each node's writing mode and direction AS THE CASCADE FOLDED LOGICAL PROPERTIES WITH THEM (D561) -- decided mid-cascade from a winning declaration's own keyword, before any node has a computed-text row. The host filled it (D1050) until the cascade's loop was kin's; since D1104 it is `nome.cascadeloop`'s own arena, a by-product of the pass, and the host hands it on (`cw-wm-grow` out to every node) | the positioned rows and the layout facts |
| The stylesheets, one call each (D1104) | the cascade's loop is kin's (`nome.cascadeloop`, HK.6): the host calls `cw-begin` once, `cw-sheet` with each stylesheet's own arenas -- its bytes, tokens, rules, declarations, selectors, layer owners, the conditions' marks, its origin, context and tree, its origin's layer order -- in the cascade's order, `cw-inline` with each `style` attribute's, and `cw-cascade`; then `cw-pseudo` for a pseudo-element's arena. A SHEET'S INDEX IN THE CASCADE IS THE ORDER OF THE CALLS, so the host's loop decides nothing. Everything the loop reads out of a sheet after the match -- each declaration's property, rank, CSS-wide keyword and `writing-mode`/`direction` keyword -- is recorded when the sheet is handed in, which is how a winner that "names a SHEET" (D208) needs no sheet afterwards. No list of `Cells` (D1054): each call takes one sheet. The match is over a RANGE of the document-order element list and every result is an arena kin owns, so a range per task stays possible (SPEC 6). D1912 (EW10): A DOCUMENT OF MORE ELEMENTS THAN A BATCH (`cw-batch-default`, 4,096; `NOME_CASCADE_BATCH` is the gates' poke) IS MATCHED AND CASCADED A BATCH AT A TIME -- `cw-batch-begin`, `cw-sheet-facts` per sheet (the hand-in without its match), `cw-inline` per attribute, `cw-batches-begin`; per batch `cw-batch-end`, `cw-sheet-range` per sheet and `cw-batch`; then `cw-batches-end` -- so the matches, their order and the dense style rows are a batch's, and the element list, the declaration facts, the writing-mode table, the packed style arena and the pseudo-elements' matches stay the document's; the arenas are the whole list's cell for cell (a match reads only the sheet and the DOM; the writing mode reads `cwm`, which every earlier batch filled; the batch holding the root reaches its `body`), and a batched cascade keeps no matches for a re-cascade to replay. D1913: such a cascade keeps a `::footnote-call`/`::footnote-marker` match only for an element with a `float` style row, and a host asked for either pseudo-element's whole arena matches the sheets again a batch at a time for it alone (`cw-pseudo-dropped`, `cw-pseudo-batch`) | the element cascade, every pseudo-element's, the writing-mode table, the property order -- and, because each declaration's TEXT is kept as its sheet is handed in (`cw-sheet-texts`, D1106; a bundle read back hands its sheets in for their texts alone), `var()` substitution and every computed value (`nome.substitute`): D215's "a token is an offset into ONE blob" answered by keeping the texts, and `Bytes` to splice them. A `style` attribute's sheet is kin's as well (`nome.resolvesheet`'s `rb-style-attr`, B22): the host hands in the attribute's bytes and keeps the arenas kin fills -- its bytes plus the shorthand lexicon, the declaration-list rule, the validity pass and the expansion -- and an attribute that is empty or only ASCII white space (tab, LF, FF, CR, space) is no sheet, where four hosts had trimmed by four rules |
| Emission picture binding (D1123) | `ef-picture-keys` requests `(element, property, item)` keys in replaced/running then background resource order. Hosts hand in a `Blobs` of immutable `(kind text, encoded bytes, parsed vector-asset bytes)` triples at those keys (empty triples for missing records; the third blob is empty for rasters). `ef-svg-request`/`ef-svg-project` bind SVG variants during projection. `ef-image-rows` reads the existing raster codecs and collision-checks all three blobs to share stream spans; `si-variants` binds the already resolved vector tapes at emission. The face table, DOM, computed-text table (including the three `bookmark-*` slots), placements, link rows, geometry and document base are the other inputs to `ef-emit`. For bookmark labels (D1325), the host supplies the existing box children, generated slots, resolved counters and page assignments. The host copies the output arena to public bytes | image rows and deduplication, font embedding and `NomeN` names, URI resolution and first-box `#id` indexing, outline values and labels, and the entire PDF writer sequence, including `pd-document-body` |
| Suspended resolve program (D1125, HK.7) | `nome.resolveloop`'s per-call `Cells` state, parsed-sheet index/cache text, resource-plan rows/names, decode submissions and current URL (`Bytes`). `rs-next` requests one named operation; hosts bind the requested sheet/DOM/style arenas or return a native storage/fetch result, and `rs-apply` resumes. The native primitives are byte fetch (the existing registry), sheet arena binding and native clone/mark/splice, a cascade call, image/face URL-handle lookup and storage, ordered immutable image tasks, and image/object/face attachment. Facts are loaded/scanned flags, missing/invalid/valid handles and §5.3 outcome codes; none is a callback from kin | the whole resolve order: stylesheet fetch/cache/import closure and re-cascade, IMG srcset/picture/sizes, computed/pseudo CSS URL and image-set choice, object settlement, ordered font candidates and fallbacks, counts and deferrals. SVG discovery after attachment and a closure/link command before CSS images keep reference resolution in Stage 1; inline SVG can request external use sources, while SVG-as-image remains secure-static. Engine-owned synchronized parsed arenas use kin cache keys/eviction; native hosts supply storage only. Pure header decoding and WOFF/WOFF2 unwrapping use kin codecs; `rp-font-raw` directs native storage to reuse fetched sfnt bytes, while a decoded WOFF/WOFF2 program uses the returned byte arena. `rr-charge` validates one resource and returns the next I64 total; hosts store it before `rr-budget` checks the total, preserving accounting on a named breach. `rr-cacheable` owns the registry's retry/cache predicate |
| The resolve-state table | a `Cells` the host fills (D1052), `res`: one cell a node, 1 when the resolve phase gave it an image plus 2 times its `<object>` state (0 no answer yet, 1 arrived, 2 settled as nothing), with a flag for whether the phase has run, and the list of image nodes the content pass made | the display arena, and HTML §15.4's replaced-element chain (`lo-represents`), which is otherwise names and attributes kin reads off the DOM |

Sheet preparation is also kin's (`nome.resolvesheet/rb-build`): native
wrappers bind a sheet's source/arenas, its origin's layer registry, the
configured medium/length context and imported media text, then keep the
returned source bytes. Kin tokenizes before appending the shorthand lexicon,
registers `@property` before descriptor pruning, checks declarations, keys
custom properties, expands shorthands, marks conditions and scans layers.
A nonmatching import marks all its rules inapplicable without pruning them.
The native builder contains no pipeline ordering or media decision.

The resolve plans have explicit schemas: `rs-want-stride` cells per image or
object request (element, property, item, pseudo, density, URL start/length),
`rs-face-stride` per font candidate (group, family span, descriptor span, URL
span, two reserved cells), `rs-task-stride` per decode submission (URL span,
raw handle), and `rp-import-stride` per inserted sheet (reference span, base
span, layer, media span, resolved chain-tail span and tail-present flag).
Hosts read the stride accessors. A negative CSS density means leave the
stored density alone; separate attachment commands make that decision kin's.
A font success skips its remaining group; an invalid cached font falls through.
Parsed sheet positions are rebased in kin after import insertion, and import
chains belong to positions even when parsed arenas are shared. Decode offsets
end before the next plan reuses its text buffer. The no-sheet case discards
object records before entering the font phase. URL fallback bases, CSS escapes,
Unicode whitespace and source ordering follow the reference behavior. Native
maps hold handles; kin decides when each lookup, fetch or store occurs. The
registry still dispatches native resolvers and decodes data URLs through the
existing kin parser, without adding a new I/O capability.

**Scratch arenas are kin's own (D1054).** `new-cells` is engine vocabulary, as
it always was a law's: the text pass needs some forty a paragraph, and four
hosts handing each one in was the four-way copy this section exists to end.
The norm is to hoist a scratch arena to the top of the loop it serves and
`cells-drop` it, not to make one a turn.

**And the projection loop's inputs (HK.4, D1070)** are these tables and three
more arenas the cascade fills, and nothing else: `pj-project` takes the box
tree and the DOM, the computed-text table with `nome.usedlen`'s arenas, the
writing-mode, image and face tables, the layout facts and box model
(`lo-layout-facts`), `brk` (each box's break values, decoded from computed text
by `nome.layoutbreak` since D1144), the grid line-name arenas, the
medium's five numbers before `@page`'s geometry, and the document's viewport
arena `vp` with the config's viewport (D1226). It reads each float's
`shape-outside` record itself (`pj-float-shapes`, from the computed VALUE's
tokens, HK.6's; with a box value's sixteen border-radius cells appended,
D1410; an `<image>`'s pixel rows from `skeys`/`spics`, the host's fetched
`shape-outside` picture per element as kind, bytes and vector blobs, D1413),
and when its own geometry prelude moves the first page's area
from the host's `pj-viewport-guess` it fills the used lengths and the layout
facts again before the loop.
Since D1124, `pj-project` selects that geometry after break propagation, from
`cpg` and the kept declaration texts (`cw-page-geometry-progression`); hosts
supply the uncascaded medium and read the selected geometry. D1144 additionally
passes existing style/index/custom-name/custom-text arenas for Kin's `page`
property substitution. It allocates no host-side page-name logic. The computed
text schema stays unchanged. It answers into
the arenas a `Projection` keeps -- fragments, placements, line windows, text
rows, glyph runs, ToUnicode pairs, the winner's state -- and `info`'s page and
round counts, settled flag, state width, three text-cache statistics and
physical progression. The progression's low bit is direction; higher bits
count suppressed leading physical slots: the root's own `break-before`,
combined with the page break its first in-flow child carries (css-page-3
§3.3's "a break-before value that propagates a page break to the root",
D1430; css-break-3 §3.1.1 otherwise stops propagation below the root, which
takes no break), so a document whose first chapter breaks `left` starts on a
left page. Hosts pass this opaque number back
to kin's geometry reader; printed indices, limits, counters, links and
bookmarks start at zero without allocating the suppressed page records
(`rd-printed-break`). Interior spread blanks remain printed. The link rows
and `auto` flags the text pass writes are the document's, handed in to fill. **And
the page-margin boxes' inputs (D1110)** are three arenas the cascade already
keeps -- `cpg`, the `@page` candidates collected as each sheet is handed in,
now for the sixteen margin contexts beside the page's own (`cw-margin-code`),
and the kept declaration texts -- and the page geometry rows; `pj-project`
answers them as one more arena, the margin boxes' display-list tape, which
emission's page walk appends to each page's commands (`ep-page-tape`).
**And emission's page walk (D1074)** takes the same tables plus the background
layer tables, the projection's arenas, the page geometry and the PDF image
rows -- built by `nome.emitfile` from the picture binding since D1123 -- and
answers the content streams with their index and page boxes, the patterns and
group forms, the alphas and each face's glyphs (`nome.emitloop`).
The optional structure arena is also kin's (`nome.tagged`): box and DOM
tables in, logical elements, owner mapping and marked-content references
out. Hosts pass it between paint preparation, the page walk and the writer.

**A callback port into the host (`StyleSource`) is not one of them.** It
would hold a closure the core calls, which §6 forbids; it stays the fallback
only if the table's measured memory fails at the `NODES` limit. D1124's
`bb bench table` measured the then-production fill at 1,000,000 nodes and 121 slots:
1,452,000,000 raw row bytes, 1,805,749,568 additional live heap bytes,
5,359,206,400 peak RSS and 6,406,992,896 peak memory footprint on the 32 GiB
Go reference machine (Go 1.21.3, 2.2 seconds, no swaps). The fixture has only
initial values (293 interned text bytes, two resolved classes); authored
values and the rest of the pipeline are additional memory. This establishes
the table's cost at the bound, not a whole-pipeline memory guarantee. D1127's
four table properties extend the current table to 125 slots (1,500,000,000
raw row bytes at that node bound); the historical live/peak figures above
were measured at 121 slots and are not a new 125-slot measurement.

**And the generated content (HK.5, D1114)** is `gn-generate`'s: the element
list, the three pseudo-element arenas (`::before`, `::after`, `::marker`), the
computed-text table, the `cimg` image table and the page-context candidates
(`cpg`, D1419: whether a page context resets `footnote`) in; `pgen`, the new
nodes and text, and the image nodes (`pimg`, which `lo-display` makes
replaced) out.
Each `::before`/`::after` that generates a box gets a detached `span` node
(D1235) holding its content as children and its pseudo-element's
declarations as its own; it is the box's element, so the box takes the
pseudo-element's style, and `pgen`'s seventh slot (`pg-wrappers`) names it.
The content cell still names the first content node.
A `::first-letter` (D1260, css-pseudo-4 2.2) is generated the same way, once
the wrappers are made: the text node holding the first letter of a block
container's first line (2.2.1's letter unit, `fl-extent`; descending into
inline and block children, stopping at a replaced element, an atomic inline, a
`br` or a flex, grid or table box) is split, its letter moved into a detached
`span` carrying only the declarations 2.5 lets the pseudo-element have; the
`::before`'s content is searched first unless it is floated or positioned
(D1263, 2.2.2), and a span this stage puts in a pseudo-element's content has
its children boxed (`generated-subtrees`).
Horizontal alphabetic `::first-letter` can take `initial-letter` (D1328, CSS Inline 3).
The text pass uses the surrounding cap height plus `N − 1` nominal line
heights to size the initial, then places its baseline using the sink. The
letter draws with its used size without contributing its own line-box metrics.
The following lines in the paragraph wrap beside its ink edge. Raised and
partially sunken initials shift the paragraph down as needed.
Neither pseudo-element is generated for a flex or grid container
(css-flexbox-1 4, D1276): its text is an anonymous item, and a generated span
there would be an item of its own.
A `::first-line` (D1263, 2.1) has a first line's extent the generation stage
cannot know, so it makes the material and the text pass picks: each text node
of the first formatted line's container (the element, or its first in-flow
block child's, down to a flex, grid or table box, which has none; its
`::before` and `::after` included) that may fall on that line gets a TWIN
before it, an empty `span` (wrapper slot 9) carrying the pseudo-element's
2.5 declarations less those an element between the node and the container
declares itself. `tp-para-text` gives the characters the first line holds to
the twin's text box and the rest to the node's own; the paragraph is broken
once with every twin styled, which says where the first line ends, and again
with the twins spliced there, the first line ending there (`ln-fit-cut-x`)
except beside a float or where `hyphens: auto` breaks it. A `font-size` in
`em` and `inherit` are taken from the node's parent, not the container.
The resolved counter context (`gcx`, D1116) is also output: named strings
and in-document target counters read this same resolution. Generated image
attachment keys are kin data (`gn-image-keys`); the host attaches the fetched
image records to those nodes. `gn-picture-list` supplies the shared image
order, including running subtrees, for painting and PDF resource embedding.
Running clones remap their generated slots and image ids in kin; leader
patterns are expanded by the text stage against each line's actual available
width (D1165), including float exclusions and first-line indentation. Leaders
on the same fitted line share the available gap equally, with start-side
LayoutUnit remainders; a pattern requiring more than that share retains one
whole copy and the remaining room is shared again. Only complete copies are
drawn, with slack before the first copy so each share is end-anchored. A leader
cannot occupy a line by itself. Hard breaks form separate groups; later lines
can regain the full paragraph width below a float. Expansion invalidates the
original glyph-fraction vector before final fitting. The existing single-leader
fallback retains its following content when one copy needs a new line.
See [leader layout evidence](docs/research/leaders.md).

**The order of the migration is the ROADMAP's track HK**: decoding first,
because every later item goes through it; then the arena builders, the text
pass, projection, generated content, substitution and the resolve phase.

## 6. Concurrency

The kin-generated core is **pure and single-threaded**. It never spawns
anything. Where work is parallelizable, nome expresses it through the `Task`
port, and each target's hand-written layer implements that port with its own
primitives — an embedder's pool through the config's executor (below), the
stock bounded workers, and a serial runner for WASM.

The port is **structured fork/join**, not a general dependency-graph scheduler:
submit work within a scope, join it before the scope closes, and let the caller's
own structure express dependencies. Layout's parallelism is tree-shaped, so a
DAG scheduler would be machinery built and then only ever used as fork/join.
Tasks that depend on other tasks' results are sequenced by the code that
submits them.

Three rules make this safe to generate into four memory models:

1. A task is a **pure function** of immutable inputs to owned output.
2. No task reads another task's data. Results are returned, never shared.
3. Results are merged **in submission order**, not completion order.

Rule 3 is what makes the output deterministic regardless of scheduling, and it
gives the gate: `--serial` and `--parallel` must produce byte-identical PDFs.

**And the gate's subject is whatever the target's OUTPUT is**, not the PDF in
particular. A PDF is the last artefact and the last one to exist; a document's
serialized bundle is the same promise asked earlier, and a target that has no
PDF writer yet is still bound by this rule through the bundle. Naming only the
PDF would have let every earlier phase run unparallelised-but-ungated, which is
the opposite of what §7 asks for.

**What rule 3 buys the caller is a PAIRING and not a numbering.** The submission
index is how a result finds the input it came from; it is not itself part of the
answer, and a caller may renumber its own tables afterwards — nome's bundle
does, by first reference in element order. So a caller satisfies rule 3 by
reading each result at its own submission index, and a caller that renumbers
after doing so has not broken it.

**The serial runner is written first and is the correctness reference.** A
parallel runner is added for a target only when a benchmark shows a win on a
real document, and the win is recorded in `ROADMAP.md` with the number.

**Those two sentences pull against each other, and this is how.** The gate
above needs two runners to compare, so a parallel runner cannot wait for the
benchmark that would justify making it the DEFAULT. So the rule is about the
default and not about the code: a target may carry a parallel runner as soon as
there is a gate comparing it, and **the serial runner stays the default until a
benchmark on a real document says otherwise**, with the number recorded. A
runner nothing selects costs a reader one file and buys the ordering rule a way
to be wrong.

**And the port is the HOST's, not kin's.** The core never spawns (above), and it
holds no closures (§2.0.3) — so there is nothing for kin to submit. What kin
does is make the independent units NAMEABLE: how many faces a document has, how
many pages, how many images. The host layer submits those, and rule 3 is the
host layer's to keep. That is why `Task` is in §5's list of ports and has no
kin-side form.

Candidate units, to be confirmed by measurement and not before: per-page
emission, intrinsic sizing of independent formatting contexts, ~~image
decoding~~, font parsing and subsetting -- and, by D1465's measurement, the
text pass by paragraph, the one that changes the picture (B21's PP slices).

**And "image decoding" is struck off that list by measurement**, not deleted, so
nobody reads the list and tries it again. The resolve task does not decompress
pixels; it reads an intrinsic size, and `pr_find` reaches IHDR on the FIRST chunk, so the
work per image is O(1) in the file's size. `bb bench-tasks` over 4,096 distinct
images makes the parallel runner twice as slow (364 ms against 744 ms), and it is
slower at every scale down to eight units. Enlarging the images does not help and
is the clearest statement of why: bytes lengthen the SERIAL part, where the
resolver copies them, and leave the parallel part exactly as it was. The list was
written from what an engine usually does rather than from what this one does.

**A unit must be coarser than the port's own cost, and the port grants no
chunking.** Each implementation is fork/join with a join per unit — a thread, a
`WaitGroup` entry, a `Parallel.For` body — so the port's cost is linear in the
NUMBER of units with a constant far larger than an O(1) unit of work. Choosing
granularity is therefore the CALLER's, not the port's: a caller with many cheap
units must group them itself before submitting, and a caller whose units are
each already substantial (a page) need not. This is why the surviving candidates
are the coarse ones.

**WHERE A UNIT RUNS IS THE EMBEDDER'S: an executor on the config (PP0, D1472;
docs/research/parallel-pages.md).** Every binding's config takes a fixed
parallel-for, `run(n, job)`, which calls `job(i)` exactly once for every `i` in
`[0, n)`, on any threads and in any order, and returns when every call has
returned: Go `Config.Executor(func(n int, job func(i int)))`, `Config.Threads(k)` and the stock
`nome.Workers(k)`; Rust `Config::executor(Option<Arc<dyn Executor>>)`,
`Config::threads(k)` and `ThreadsExecutor` (on `std::thread::scope`, no crate);
Java `Config.executor(nome.Executor)`/`threads(k)` with `Executor.workers(k)` and
`Executor.of(ExecutorService)`; C# `Config.Executor(nome.Executor)`/`Threads(k)` with
`Executors.Workers(k)` (`Parallel.For` at `MaxDegreeOfParallelism` k) and
`Executors.Of(ParallelOptions)`; C `nome_config_executor(cfg, fn, user)` with
`fn(user, n, job, job_ctx)` and `nome_config_threads(cfg, k)`; C++
`Config::executor(fn)`/`threads(k)`; pod `config-threads`; the CLI's
`--threads N`; JavaScript `load(path, {threads})`, accepted and serial until a
threaded module exists (the module is `wasm32-unknown-unknown`, which has no
threads). **The default is serial, and the serial loop is the byte reference.**

The executor never sees settings, failures or results, because the host wraps
the job before handing it over: a unit runs under the engine's settings,
limits and dictionaries on whatever thread runs it, in copies of its own (what
one unit installs, no other unit and not the caller sees); its failure is
caught into its own slot (a Rust panic never crosses the C ABI); and after the
join the **lowest-index failure** is re-raised, the one the serial loop would
have met first. An executor that skips, repeats or abandons a unit is refused
with `executor-contract`. A unit that asks for parallel work again runs it
serially. The stock executors are bounded (k workers pulling indices from one
atomic counter, the caller among them), and Go's enter the engine's execution
frame (§5.5) once per worker per run, not once a unit. `NOME_TASKS=parallel`
still selects the stock workers at the machine's parallelism where no executor
is configured -- `bb repeat`'s and `bb tasks`' poke -- and the test drivers read
`NOME_THREADS=N` to configure the stock executor, the serial/parallel compare's
knob; the library reads neither for a configured engine. On
`wasm32-unknown-unknown` nothing selects parallel work.

**The thread count is never an input.** The units are a function of the
document (pages, paragraphs, fixed box ranges, faces), never of the worker
count; every merge reads the slots in index order; a job may keep a private
cache only if a hit and a miss give the same bytes; anything sequential
(resource numbering, first-seen orders, limit budgets) is in the merge. The
gate is the four-host inventory with the serial executor on one side and
`NOME_THREADS=8` on the other (`kin/scripts/remote-gates --inventory
--after-threads 8`), `bb repeat`'s parallel arm and `bb tasks`' contract
scenarios. Today the units are a resolve's image decodes and the page streams'
deflate (PP1, D1479): finished pages wait raw in a window of a fixed 64
(`ep-window-pages`, a constant, never the thread count), each page's stream is
deflated as an independent job through the host's `zlib-each` port form, and
the streams are appended and indexed in page order -- a host that registers no
deflater leaves kin to deflate the window itself, page by page, with the same
bytes. The same window's DISPLAY LISTS are built first, each page's as an
independent job (PP2, D1480, `tape-inputs`/`tape-each`): a page's tape reads the
projection, the paint inputs and the structure tree's box owners and writes
nothing shared, so it is the job, while everything after it -- alphas, glyphs,
SVG lowering, the operators with their document-wide pattern and form numbers,
the structure tree's content references, form widgets -- stays the serial loop's
in page order, and no resource is renumbered. Each embedded face is prepared as
an independent job before the file is written (PP3, D1481, `font-each`): its
checks, kept-glyph flags, subset and zlib streams go into one record, and its
five objects are written afterwards in face order, so every object number is
the serial loop's; a refusal the checks find is recorded and raised by the write,
in face order. Before any page, the paint inputs' background, border and radii
rows -- fixed-stride, one a box, each reading only its own box -- are made a
fixed run of boxes at a time, each run an independent job (PP3, D1487,
`rows-each`), joined in box order; the body's background moves to the canvas
after the join. Before a text pass walks its boxes, the paragraphs it will
break that are leaves of the walk's dependencies -- nothing below them is a
paragraph, an atomic inline, a float, an absolutely positioned box or a ruby
column, and they are not math or in a line-clamp run -- are broken first,
`tp-unit-paras` at a time, each run an independent job (PP4, D1496,
`text-each`), into records with offsets relative to arenas of their own; the
walk adopts each record where it would have broken the paragraph, so the
pass's arenas and cache are the serial walk's cell for cell. A job writes only
its own paragraphs' per-box rows and keeps exact caches of its worker's own;
with no executor configured the walk breaks every paragraph itself. Before
the projection's rounds, the layout facts' and box model's rows -- fixed-stride,
one a box, each reading its box, its element, its parent box and the read-only
tables -- are made `lo-fact-boxes` boxes at a time, each run an independent job
(PP5, D1501, `facts-inputs`/`facts-each`), joined in box order; a box whose
grid lines name a line has its rows made again by the join, in box order, with
the document's grid names, since naming one interns it. With no executor
configured the loop makes every box's rows itself. PNG output's pages are
rasterised and encoded a window of 16 at a time, each page an independent job
(D1714, `raster-each`) under a `pixels-total` budget of its own, the streams
appended in page order. B21's later job (PP6) joins as it lands.

---

## 7. Determinism

**The same input produces byte-identical output, on every target, on every
run.** This is the project's central invariant, not a nicety, because it is
simultaneously the cross-language conformance gate, the caching story, the
regression-diff story and the reproducible-build story.

**Precisely (D1506): a render's bytes are a function of its input and its
config and of nothing else.** The input is the document (its source or tree,
and the bytes its resolvers answer for it); the config is the engine's
settings, sheets, limits, dictionaries, packs, the medium and the Entropy
port's bytes (§8, which matter only to an encrypting emission). NOT inputs:
the target (Go, Rust, Java, C#, Wasm, and every binding over them), the thread
count, the order or interleaving of other renders, and the HISTORY of the
engine, process or Wasm instance -- what it rendered before, which faces or
resources its caches already hold, how many resolve rounds a deferring
resolver took, or a second `Resolve` of the same document. So a font subset's
name (`/ABCDEF+Nome<i>`) is its six-letter tag, a hash of the subset's own
bytes (`pf-tag-of`), and the document's face index `i`; the face table is
rebuilt by every resolve round, never appended to across rounds. A cache may
make a render faster, never different. `bb driver` (`NOME_DRIVER_HISTORY`,
four hosts) and `bb wasm` (`test/wasm/history.mjs`, one instance) ask it.

What it costs:

* **The process locale is never an input.** Host text/file/stdin boundaries
  use UTF-8, decimal parsing/serialization uses invariant culture, diagnostic
  case mapping uses the root/invariant culture, and ordered byte streams use
  byte comparison rather than linguistic collation. Go's byte strings and
  Rust's UTF-8 conversions/decimal formatting are locale-independent already;
  Java source compilation and diagnostic streams explicitly select UTF-8.
  The gates select UTF-8 for Python's file and standard text channels without
  changing the tested child's locale. `bb identity` and `bb driver` compare
  actual identity/display-list/PDF bytes under UTF-8, `LC_ALL=C`, and an
  installed legacy non-UTF-8 locale (prefer Turkish ISO-8859-9). Native Unicode
  filenames exercise argument decoding too. Library calls preserve the
  caller's culture; setting a global culture is only harness setup.

* **Layout arithmetic is fixed-point, not floating-point.** Geometry is carried
  in 1/64 of a CSS pixel as a 32-bit integer, as Chromium's `LayoutUnit` does.
  Four languages agree exactly on integer arithmetic; they do **not** agree on
  floating point, because libm differs, FMA contraction differs, and rounding
  of transcendentals is not specified anywhere the four agree.

  **An earlier draft of this section said floats were unavoidable for
  transforms, gradient interpolation and colour conversion. That turned out to
  be false, and the correction is the rule below.** Transforms
  (`nome.transform`), gradient interpolation (`nome.gradient`), the
  trigonometry under both (`nome.trig`), the logarithms and powers under
  css-images-3's transition hint (`nome.pow`) and the colour filters
  (`nome.filter`) are all integer arithmetic, and `bb check` proves the four
  languages give one answer. **There is no float anywhere in the engine.**

##### 7.1 Transcendentals, since they are not avoidable and floats are

A function that is not a ratio of polynomials — a sine, a logarithm, a power,
a square root — still has to be computed, and the rule is:

1. **Fixed point, at a scale the module states.** Fractions and ratios are
   written at 65536; angles are degrees at 1/64, the same unit as a layout
   unit; lengths are layout units. A module that mixes scales says so at the
   top and says why, as `nome.transform` does for its three.
2. **Integer operations only** — `+`, `-`, `*`, `/`, `%` and comparison. Every
   intermediate that can exceed an `i32` is taken in an `i64`, and the module
   says where. No float appears even transiently. **AND AN `i64` THAT
   OVERFLOWS IS A BUG AND NOT A WRAP**, even though the identity gate cannot
   say so: all four arms are two's complement and the Rust one is built with
   `-O`, so an overflow agrees with itself in four languages and the gate
   reports one answer. `po-root3` bisects to a top of 2097151 because the cube
   of 2097152 is exactly 2^63; raising that bound by one overflows twice and
   the two wraps cancel, which four arms confirm and no gate can catch. **A
   bound that keeps an intermediate inside its type is load-bearing whether or
   not removing it changes an answer**, and it says which limit it is holding.
3. **A table is generated and committed, or there is no table.** `nome.trig`'s
   sine table is written by `kin/scripts/trigtable.py` and checked in;
   `nome.pow` has none at all, deriving its roots of two on the way, precisely
   so there is no second constant to disagree with the first.
4. **Rounding is half away from zero**, everywhere, so that the arithmetic
   leans one way rather than two. **This is not cosmetic**: rounding that
   truncates on one side of zero and rounds on the other makes a linear map
   treat the two sides of the origin differently, which shows up as a rotated
   box a unit wider on one side than the other. `nome.transform`'s gate holds
   it as a law — a matrix with no translation takes `-p` where it takes `p`.
   **A FLOOR IS THE ONE EXCEPTION AND IT IS NAMED WHERE IT IS TAKEN.**
   `nome.lu`'s `lu-root` is *the largest integer whose square does not exceed
   `n`* — a floor is its contract and not its rounding, because a border that
   rounds up vanishes into the box beside it — and `po-sqrt` inherits that
   floor by being `lu-root` of a scaled value. `po-cbrt` does not: it rounds,
   because a cube root is taken three times a colour in each direction and a
   floor loses half a unit every time rather than half the time. A function
   that floors says so beside its definition; one that is silent rounds.
5. **Accuracy is measured, not asserted.** Each such module's gate states its
   own worst error against a reference computed in floating point *in the
   harness*, which is allowed precisely because the harness is not the engine:
   `nome.pow` is within 0.000024 of one on a logarithm, 0.000238 on an
   exponential, 0.000301 on a power and 0.000008 on a cube root; `nome.trig`'s
   tangent is within 0.00067 of itself. **A BIAS IS MEASURED WHERE A BOUND
   CANNOT SEE ONE**: where every step of a chain rounds the same way, the lean
   is smaller than the tolerance on any single answer and is scored on its own
   — `nome.pow` does this for its exponential and its cube root. A bound that is stated and tested is a contract; one
   that is assumed is a bug waiting for a different machine.
6. **And so is the domain.** A bound is only half a contract: it says how
   wrong the answer may be and not which questions may be asked. `nome.pow`'s
   `po-pow` takes a base **at most one**, returning one above it, which is
   right for the gradient hint it was written for and silently wrong for a
   cube root of anything brighter than a white point — and nothing said so,
   because the accuracy was written down as a number and the domain was not
   written down at all. **Every function here states the range it accepts in
   the same breath as the error it admits**, and a caller outside that range
   is refused or saturated rather than answered. A limit that is documented
   only by the caller it was written for stops being documented the moment
   there is a second caller. `po-cbrt`, written under this rule, takes **the
   whole of an `i32` and both signs** — a cube root is odd and a square root
   is not, so answering nothing for a negative would be a wrong answer rather
   than an absent one for OKLab's LMS, which goes negative outside the gamut —
   and the single value at the bottom of the type, whose magnitude is one past
   what the scaled cube holds in an `i64`, **saturates**. The gate walks both
   ends, because a domain that is stated and not swept is an assumption again.

**What this buys is the identity gate.** A float anywhere in the chain would
make the four arms' agreement a matter of luck on each platform's libm, and
the gate would have to be loosened to a tolerance — at which point it stops
proving the thing it exists to prove.

* **Where a browser's answer is a guess, it is recorded and not copied.** A
  corpus whose authority is another implementation cannot settle behaviour
  that implementation is itself choosing (D375). Chrome's structure tree comes
  from its accessibility tree, its clip and gradient degeneracies differ from
  the specifications', and those divergences are counted by the gates that
  meet them rather than adopted.
* **There is no infinity and no NaN.** CSS Values 4 gives both a meaning
  inside a math function — `calc(1/0)`, `calc(infinity)`, `min()` of nothing.
  A 32-bit integer has neither, so nome diverges, and the divergence is this:
  a result that would be infinite **saturates** at the engine's limit, and one
  that would be NaN makes the **declaration invalid**, which is what CSS does
  with any value it cannot parse. Both are observable and neither is silent.
  This is a real difference from a browser and it is the price of the line
  above; the alternative is a float in the middle of every length, which would
  cost the identity gate. `test/css-lengths/exclusions.txt` names the
  conformance rows this costs.
* **No iteration over an unordered collection** whose order can reach the
  output. Where a map must be iterated, it is sorted first, by a key defined in
  the spec.
* **Time is not read and randomness is injected.** PDF `/CreationDate` and
  `/ModDate` come from the document or are omitted, and `/ID` is a content
  fingerprint (§2.3), so neither is random or timed. Encryption's keys, salts
  and IVs are the one random input; they come from the engine config's
  `Entropy` port (§8), which a test fixes per engine (D1415).
* **No address-dependent behaviour**: no pointer identity, no hash of an
  address, no allocation-order dependence.

---

## 8. Public API

Small, and the same shape in all four languages, allowing for spelling.

    Engine(config)                       an engine, holding the ports
      .expand(source)        → Document  stage 0 + 1
      .expandTree(tree)      → Document  stage 0 + 1 on a built DOM (D1467)
      .project(doc, medium)  → Projection
      .emit(projection)      → bytes
      .render(source, medium) → bytes    the three, composed
      .emitTo(projection, writer)        emit, the file written as it is made (BG1a)
      .renderTo(source, medium, writer)  render, likewise

`emitTo`/`renderTo` write the bytes `emit`/`render` answer to the embedder's
writer as kin makes them (§2.3, "Emission to a sink"): Go `Engine.RenderTo(w
io.Writer, ...)` and `EmitTo`, Rust `render_to(&mut dyn Write, ...)` and
`emit_to`, Java `renderTo(..., OutputStream)` and `emitTo`, C#
`RenderTo(..., Stream)` and `EmitTo`, C `nome_render_to` with a write
callback, C++ `render_to` to a `std::ostream` or a callback, Dart
`renderTo(html, write)`, JavaScript `renderTo(source, medium, sink)` with a
function or a `WritableStream` (the SDK hands the file over once emission
ends, 64 KiB a chunk), and the CLI writes
its PDF straight to the output file (beside it until the render succeeds). The
bytes-returning calls are these into a buffer. The config's `spill(open)` (C#
`Spill`) supplies where the page streams wait; the default is memory.

`Document`, `Projection` and the medium are values. Every intermediate can be
serialized and read back, which is what makes the staged API worth exposing at
all rather than hiding behind `render`.

`render` resolves the document (§5.3) between expanding and projecting, and
the staged API leaves that call to its embedder: `resolve(doc)` is what
prepares a document's pictures. A document that was never resolved and has an
`img`, an inline `svg`, or an `object`, `embed`, `video` poster or image `input`
naming a picture (D1565) would be emitted without them
(or, under PDF/UA, refused as a Figure with no alternative when its svg has
one), so `emit` refuses it by name, `resolve-required` (kind `refused`,
D1494): call `resolve` before `project` and `emit`. A document with none of
those elements emits unresolved, as it always did.

Ports are supplied on the config, with a default set per language. An embedder
that wants a sandboxed resource loader, a fixed random source, or its own font
source replaces one and keeps the rest. A port belongs to the config it was set
on: two engines in one process may use two random sources, and none is read
from the environment by the library (D1415).

Custom element expanders are registered on the config too, each with an
optional opaque version token (§2.0.1):

    config.expander("x-card", expander)          ; never reported stale
    config.expander("x-card", expander, "v3")    ; staleness detected

An engine is a value and its registry does not change after construction —
which is what lets the registry comment describe a whole run, and what keeps
expansion a pure function of (source, config).

#### A library never panics (D1484)

Every failure a public entry point meets is an error VALUE its caller
receives, never a panic or a crash (owner decision, 2026-12-03; D1474's
parked item). Inside the engine a refusal, a limit breach or a broken
contract still never returns -- kin's `panic`, the port's `limit-breach` and
`setting-refused`, the executor's `executor-contract` -- because that is what
lets kin carry on after a check. Each SDK catches it at its boundary: Go
returns `error` (`([]byte, error)` from `Render`, `(*Engine, error)` from
`New`, the stages likewise), Rust `Result<_, nome::Error>` (through
`catch_unwind`; a `panic = "abort"` build cannot unwind and still aborts),
Java and C# throw `NomeException` and nothing else, C returns NULL or -1 with
`nome_last_error` and `nome_last_error_kind`, C++ throws `nome::Error`, the
pod answers an error reply, and the wasm module keeps its fatal-instance
trap (§8.2). The error carries:

* its KIND, one of six words that are the same in every SDK: `limit` (a
  bound of §5.5; its name is the limit's, `pixels-total`), `refused` (a named
  refusal: a conformance profile, a combination of settings, a required pack,
  an expansion cycle), `tree` (a document that is not a tree), `config` (a
  setting, limit or pack nome does not have, or a value a setting does not
  take -- what a `Config` setter refuses), `executor` (`executor-contract`)
  and `internal`;
* its NAME, the diagnostic's own (`pdf-ua-figure-alt`), or none;
* its MESSAGE, the sentence every host prints for it, unchanged.

Which kind a diagnostic is, and its name, is kin's (`nome.diag`), read from
its words: a NAME is lower-case letters and digits in two or more pieces
joined by `-`, first in the message and followed by `:` or the end, so every
named refusal is written `name: sentence` or as the bare name. A message with
no name -- an invariant kin asserts, or the platform's own panic (an index out
of range, a borrow) -- is `internal`: a bug in nome, or a panic in an embedder's own callback (an
expander, a resolver); its message is unchanged, its kind says so, and it keeps
the stack (Go's `Stack`, Rust's `backtrace()`, the
JVM's and the CLR's cause). The engine is reusable after any of them: every
thread-local a stage installs is restored as the failure unwinds. A
`Document` a failed stage was working on is not; build another. The
inspection accessors that take or answer `port.Cells` (`Display`, `BoxTree`,
`PaintBoxes` and their siblings) are the gates' and are outside this promise.
`bb limits` provokes one failure of each kind through each host's public API
and requires the same kind and name in all four, no panic, and the failed
engines' next render byte-identical to their first.

### 8.1 What a `Document` answers

The list above is the STAGES, and a `Document` is the value stage 1 produces;
both host layers grew accessors on it and this section is what they are for.
Spelled here because "small, and the same shape in all four languages" is a
claim about a surface, and a surface nobody wrote down is one that drifts:
`document_element` and `child_text_of` were in one host and not the other for
months, and nothing could report it until `bb embedders` was taught to compare
the two (§9's gate list, and `host/api-differences.txt`).

A `Document` answers about **the document and its cascade**, and nothing that
needs a medium — **which is why the BOX TREE is here** and not on a `Projection`.
§2.2.1 settles it: `the box tree does not change: it is built from the Document
and the computed display values, neither of which a page number can move`. A
`Projection` is what a medium makes of a box tree; the tree itself predates the
medium, and the arenas it is built from were already on this list:

    .elements() / .document_element() / .tag_name(el) / .attr(el, name)
    .child_text(el) / .child_text_of(n) / .shadow_text(el)
                                          the tree, as an embedder sees it
    .value(el, property)                  the SPECIFIED value, as TEXT
    .pseudo_winner(el, pseudo, property)  what the cascade decided for one of
                                          an element's PSEUDO-ELEMENTS
    .pseudo_value(el, pseudo, property)   and its COMPUTED value, which
                                          inherits from the originating element
    .generated(engine) / .display(engine) the two arenas a box tree takes
    .box_tree(engine) / .box_count(engine)
    .box_at(engine, box, field) / .box_kid(engine, box, i)
                                          and the tree BUILT from them
    .face_count() / .face_at(i) / .face_bytes(i)
    .image_of(el) / .image_in(el, prop, n) / .image_bytes(el)
                                          what the resolve phase reached
    .same_image(a, b)                     §5.3 rule 7, asked directly
    .quirks() / .registry_comment() / .registry_count()
    .lazy_eligibility(engine)             which expanded shadow hosts could be
                                          laid out lazily, and why not (§2.0.4)
    .marshal() / unmarshal(text)          §9.1's bundle, both ways
    .resolve(engine) / .add_sheet(…)      the resolve phase (§2.1)

**A PSEUDO-ELEMENT IS A SECOND CASCADE AND NOT A SECOND DOCUMENT.**
css-cascade runs the cascade per element AND per pseudo-element, and the two are
separate: `p { color: red }` contributes nothing to that `p`'s `::before`, which
is why `pseudo_winner` answers "" there. What makes the `::before` box red is
inheritance, which is the computed-value stage's — so `pseudo_value` is a second
name and not a flag on the first, and the gap between them is the one sentence
`a pseudo-element inherits from its originating element` (D776).

**AND THE TWO ARENAS ARE A `Document`'s AND NOT A `Projection`'s.** A box tree
needs every node's computed `display` and every `content` value resolved into
nodes, and neither needs a medium: both are cascade answers. They are arenas
rather than accessors because the box tree consumes tables (§5.6). Kin fills
both: `nome.generated/gn-generate` walks the element list and pseudo-element
arenas; `nome.layoutfill/lo-display` reads the computed-text and resolve-state
tables. Hosts bind those inputs, attach fetched image records to generated
nodes using kin's keys, and retain the resulting arenas on the `Document`.
`generated` covers the two generated pseudo-elements, the element's
own `content`, and the `::marker`'s first two conditions (css-lists §3.2).

**AND THE FIRST ARENA CARRIES MORE THAN `display`, WHICH THIS SENTENCE DID NOT
SAY.** It holds every PER-NODE FACT the box tree cannot derive for itself, and
only one of them is the `display` value: the outer and inner types and the
`list-item` flag are parsed from it, and beside them sits the UNUSUAL-ELEMENT
answer, which comes from `nome.tags` and from what the element represents (HTML
§15.4) rather than from any declaration. Kin derives it from the DOM and the
resolve-state table; hosts supply the native image/object attachment facts
that table records (§5.6). It is not a cascade answer. The rule is therefore
about WHAT THE BOX TREE NEEDS PER NODE, not about which property the fact came from, and a reader
deciding whether something belongs here should ask that question rather than the
narrower one this sentence used to ask.

`list-style-position` sits there too, and is a THIRD PROVENANCE again: a cascade
answer, of a property that is not `display`. The box tree needs it per node
because css-lists-3 §3.5 makes an `inside` marker part of the content the
anonymous-block pass groups where an `outside` one is not — and the two differ in
what the box IS as well as where it goes, since an outside marker is block-level
and an inside one is an inline box at the start of the contents. An outside
marker opens the run of the list item's first line box: the anonymous block
holding its first inline run (D1243) or, when the item starts with a block, the
first `flow` block down its first children that holds inline content (D1254).
An item with no such line -- empty, or opening with an empty block, a table or a
nested list -- keeps its marker as a paragraph of its own, and that marker hangs
outside the principal box all the same (D1928). Wherever it hangs, the marker's
characters are set aside from the line's white-space processing and kept as
written (the UA sheet's `::marker { white-space: pre }`), so its suffix space is
never trimmed as a line's trailing space.

**So the arena has three provenances and one rule.** A value parsed from
`display`; an answer from `nome.tags` and from what the element represents, which
is no declaration at all; and the computed value of a different property. What
they have in common is the only thing that decides membership: the box tree needs
the fact PER NODE and cannot derive it. A cell whose meaning depended on who wrote
it would be the conflation `dp-replaced` exists to avoid, which is why each is its
own cell and why `dp-row` writes the whole row in one place — the row's shape is
one fact, and it was four before a field was added to three of them.

**A NAME NOTHING DECLARED ANSWERS THE EMPTY STRING**, and that is a rule
rather than an accident of the implementation.

**AND THE NAME MAY BE A PSEUDO-ELEMENT'S, WHICH THIS SAID ONLY OF PROPERTIES.**
`pseudo_value(el, "selection", "content")` names a pseudo-element nome does
not implement — css-pseudo defines `::selection`, and `kin/selectors.kin`
refuses it on purpose (`::placeholder` was the example until D1452 generated
it), because a pseudo-element that parses and generates
nothing would be a selector that silently keeps declarations nobody applies. So
there is no box, there is no value, and the answer is no text. THREE OF THE FOUR
HOSTS ANSWERED THE INITIAL VALUE instead — `content: normal`, a fact about a box
that cannot exist — because an unknown name maps to the code -1 and -1 already
means the element itself. The rule is the same rule: the answer for "there is no
value" is no text, and a sentinel would be a value. `value` answers TEXT, so the
answer for "there is no value" is no text: an unregistered custom property
nothing has declared, and a name that is not a property at all, both come back
`""`. A SENTINEL WOULD BE A VALUE, and one the engine would then have to
reserve — `value(el, "--zz")` cannot answer `?unknown property` without that
string ceasing to be a legal custom-property value. A caller that needs to tell
"declared as empty" from "not declared" is asking about the CASCADE rather than
about a value, and `registry_count` and the style arena are where that lives.
This was written down because a harness had invented a sentinel of its own and
the driver reported the difference as a notation gap for as long as the corpus
recorded the harness's spelling (D618).

**A LENGTH IN PIXELS IS NOT HERE, AND THAT IS THE STAGING AND NOT AN
OMISSION.** `value(el, "width")` answers `calc(2em + 10%)` because that is what
the cascade decided; turning it into a number needs a font context and a
viewport, and the viewport is the MEDIUM. So an absolute length is what
`project(doc, medium)` produces and belongs to a `Projection`, not to a
`Document` — which is why a `Document` may be serialized, shipped and read
back (§9.1) without anybody having said what it will be rendered onto.

---

### 8.2 Rendering through bindings (D1192)

The C, C++, wasm/JavaScript and babashka pod surfaces expose the same rendering
pipeline as the four native hosts. All layout, resource policy and PDF decisions
remain kin's; the bindings convert arguments, own handles/buffers, and drive I/O.

`Medium(inline, first_room, next_room, mode, dir)` describes page-area geometry
in LayoutUnits (1/64 CSS px). The two rooms are the first and subsequent block-axis
spaces; mode and direction use kin's writing-mode codes (horizontal-tb/ltr = 0/0).
A 0/0 medium takes the document's principal writing mode and direction (its
box turned, the physical page unchanged); any other mode or direction is an
embedder override (§ on orthogonal flows, D1399).
Author `@page` rules retain their existing precedence over the supplied fallback.

| Binding | Construct a medium | Render PDF bytes | Configure a job |
| --- | --- | --- | --- |
| C | `nome_medium_new(inline, first_room, next_room, mode, dir)` | `nome_render(engine, source, length, medium, &length)` | `nome_config_setting`, `nome_config_limit` |
| C++ | `nome::Medium(inline, first_room, next_room, mode=0, dir=0)` | `engine.render(source, medium)` → `std::vector<uint8_t>` | `Config::setting`, `Config::limit` |
| JS/TS | `new Medium(inline, firstRoom, nextRoom, mode=0, dir=0)` | `await engine.render(source, medium)` → owned `Uint8Array` | `config.setting`, `config.limit` |
| pod | `(medium inline first-room next-room mode dir)` | `(render engine source medium)` → hex PDF bytes | `config-setting`, `config-limit` |

C returns caller-owned bytes freed by `nome_bytes_free(ptr, length)`. A failed
render returns NULL, clears the output length and exposes the named error through
`nome_last_error`, and its kind (§8, "A library never panics") through
`nome_last_error_kind`; setting/limit configuration returns 0 or -1. C++ owns the same
bytes and throws `nome::Error`. JS awaits its existing expander and resource loops
before project/emit, copies the output out of wasm memory, and drops the temporary
document and medium. A wasm panic retains the existing fatal-instance semantics.
The raw wasm `nome_render` is synchronous; asynchronous callers use the staged
`nome_emit` endpoint after expansion and resolution. JS uses `nome_project`,
`nome_emit_projected` and `nome_projection_drop` to measure those stages
separately; synchronous raw callers also provide clock samples explicitly.

The pod's one-call `render` accepts a source whose dependencies can resolve
synchronously (including data URLs). A client using expanders or external I/O
steps the existing expansion/resolve protocol, then calls `(emit engine document
medium)` and decodes the hex bytes. The pod continues after a named refusal.

Every main host accepts `Config.limit(name, integer)` (with its language's spelling).
The names are `rounds`, `depth`, `nodes`, `bytes`, `pages`, `resource`,
`expansions`, `pixels`, `pixels-total`, `fetches`, `tree-depth`, `import-depth`,
`stage-ms`, `entities`, `work` and `generated-bytes`; an unknown name is a named configuration error. A later assignment
replaces that name's earlier value. Values reach the same kin checks as the
`NOME_LIMIT_*` pokes, with the same defaults and named breach sentences. An
engine's calls are made with them in force, with its settings (§5.5, D1495);
configured values take precedence over environment variables. Wasm uses this
configuration route without an environment. Rust, Java and C# install them for
the length of each engine call only, so a later engine on the same thread never
inherits them; wasm installation is local to its module instance. Go SDK calls bind their engine's execution context
and restore the previous one (§5.5); independent concurrent Go renders may use
different settings/limits. `bb go-context` checks overlapping renders, nested and
panic restoration, staged calls crossing goroutines, immutable snapshots,
default/environment precedence and task-worker inheritance under the race detector.


`bb capi`, `bb wasm`, `bb pod` and `bb embedders` compare acceptance invoice/report
PDFs and geometry controls to the Rust host, require settings to move the bytes,
and compare configured bounds under contradictory environment pokes, including
the six production limits and a 100k-deep source. The native-host check exercises
all fourteen limit names, replacement, and thread
isolation where the host provides thread-local installation.

## 9. Conformance and testing

Five gates, each answering a different question.

1. **Cross-target identity** — the same document, on Rust, Go, Java and C#,
   produces byte-identical IR and byte-identical PDF. This is nome's analogue
   of flint's cross-runtime conformance suite, and it is the gate that makes
   "one source, four languages" a claim rather than a hope.

   The corpus is **serialized `Document`s, not HTML** (§2.1). A `Document`
   already holds its resources, so the gate takes no filesystem, no network and
   no four-way agreement between resolvers — which means a difference it reports
   is a difference in nome, and never in its surroundings. Resolvers are covered
   separately, by their own tests.
2. **Web Platform Tests** — `bb wpt` runs the pinned, licensed static CSS
   `rel=match` subset in `test/wpt/MANIFEST.edn`. `bb reftest` runs nome's
   per-feature references in `test/reftests/`. Both render test and reference
   through nome at 96 dpi. `--rasterizer kin` compares every page using
   nome's own raster backend and requires PNG byte identity across the four
   hosts. The Poppler route requires four-host PDF byte identity and uses a
   version-pinned pdftoppm. `--rasterizer both` records where their match
   verdicts agree. The comparison checks page count and dimensions first.
   RGB pixels compare exactly unless a documented per-test channel and pixel
   budget applies. Expected pass→fail is RED; new passes are reported, never silently
   written to the manifest. Skips and expected failures require reasons;
   infrastructure errors always fail. Static dependencies and upstream file
   hashes are audited offline. `--shard I/N` partitions the stable manifest.
   See `docs/conformance.md` for the selection, Linux/macOS rasterizer pins,
   exclusions, measured rates and limits. Rendered output remains the oracle;
   IR assertions complement it.
3. **Chromium differential** — a corpus of real documents rendered by both
   Chromium's `printToPDF` and nome, compared perceptually page by page.
   Chromium is used **offline, to generate expectations that are checked in**;
   it is never a runtime dependency. Every accepted divergence is a test with a
   comment saying why.
4. **Determinism** — serial vs parallel, and run vs run, byte-identical.
5. **kin drift** — re-emit every source and compare against what is committed.

Property testing sits under (1): generate documents, assert the four agree.
A disagreement found this way is worth more than a fixed test, because the
failure mode this project must avoid is four implementations that are subtly
different in ways nobody wrote a test for.

---

## 10. Performance

The stated aim is to be **faster than Chromium's print path and much lighter**,
with no browser process, no GPU and no IPC.

Two rules, both inherited from kin and both meaning what they say:

* **Generated code may not be worse than the hand-written code it replaces**,
  judged by measurement. If a generated Go function measures materially worse
  than a hand-written one, it stays hand-written and the reason is recorded.
* **Measure a generated function as a library, never as a binary.** A `main`
  calling it once on constants lets the compiler specialise against that call
  site, and the answer is then about the benchmark rather than the code.
* **Where there is nothing to replace, the baseline is written once.** The
  first rule is about MIGRATION, and nome migrates nothing: its shaper, its
  parsers and its layout have no hand-written predecessor, so read literally
  the rule exempts the whole project — which is the opposite of what it is
  for. So a bet is **sampled** rather than covered: one representative
  function per bet is written by hand in Rust, kept beside the generated one
  as a comparator, and the two are measured against each other. A comparator
  per function would cost more than the code it checks; a comparator per bet
  is what makes the bet falsifiable.

  The comparator implements the **same algorithm**, written the way a Rust
  programmer would write it — native types, direct indexing, early return.
  Holding the algorithm constant is what makes the number mean "what does
  going through kin cost"; a better algorithm is a different question and
  belongs in a different measurement.

  **Materially worse** is more than twice the comparator. A benchmark on a
  developer's machine cannot resolve twenty per cent, and a threshold it
  cannot resolve is a threshold that fails at random. The measured ratio is
  printed on every run whatever it is, so a drift from 1.0 to 1.9 is visible
  long before it trips anything.

Benchmarks are stated against Rust, on named documents, checked into the repo.

---

## 11. Repository layout

    kin/            .kin sources, one namespace per file
    kin/src/        nome's vocabularies and target descriptions
    kin/scripts/    gen, emit, destinations, verify — a dozen lines each
    gen/rust/       generated, committed
    gen/go/
    gen/java/
    gen/csharp/
    host/rust/      the hand-written layer: ports, bindings, build
    host/go/
    host/java/
    host/csharp/
    bindings/wasm/  JS/TS over the Rust build
    bindings/c/     C and C++ headers over the Rust build
    bindings/pod/   babashka pod over the Rust build
    test/corpus/    documents, with checked-in expectations
    test/wpt/       the vendored subset, with a manifest saying which and why

---

## 12. Extensions, and the policy on non-standard features

The paged-media engines that came before nome — Prince, Antenna House,
PDFreactor, WeasyPrint, Vivliostyle — shipped features documents need years
before the working groups specified them. Much of what they invented has since
become standards-track; some has not. nome takes from them deliberately, under a
policy, because the failure mode is well documented: **Prince shipped
`bookmark-level` as an extension, css-content-3 later took the name, and Prince
now supports both.** That is the collision to design against.

Every feature lands in exactly one of three buckets.

### 12.1 Standards-track — unprefixed, no flag

A working-group draft defines it, so nome implements **the spec's name and the
spec's semantics**, on by default, even where only Prince ships it today.

| Feature | Spec |
| --- | --- |
| running elements — `position: running()`, `content: element()` | css-gcpm-3 |
| named strings — `string-set`, `string()` | css-gcpm-3 |
| footnotes — `float: footnote`, `@footnote`, `::footnote-call`, `::footnote-marker`, `footnote-display`, `footnote-policy` | css-gcpm-3 |
| page selection — `:nth()`, page groups | css-gcpm-3 |
| leaders — `leader()` | css-content-3 |
| cross-references — `target-counter()`, `target-text()` | css-content-3 |
| bookmarks — `bookmark-level`, `bookmark-label`, `bookmark-state` | css-content-3 |
| page floats — `float: top`/`bottom`/`block-start`/`block-end`/`snap-block()`, `float-reference`, `float-defer` | css-page-floats-3 |
| `@page`, margin boxes, named pages, `marks`, `bleed` | css-page-3 |
| `hyphenate-character`, `hyphenate-limit-chars`, `hyphenate-limit-lines`, `hyphenate-limit-zone`, `hyphenate-limit-last` | css-text-4 |
| `image-resolution` | css-images-4 |
| percentage `letter-spacing` and `word-spacing`; `word-break: auto-phrase` | css-text-4 |
| `cqw`/`cqh`/`cqi`/`cqb`/`cqmin`/`cqmax`, `inline-size`/`block-size` container features | css-contain-3, css-conditional-5 |

Note that leaders, cross-references and bookmarks live in **css-content-3**, not
in gcpm-3 — gcpm-3 says so explicitly. Getting that wrong would mean
implementing three features against the wrong text.

Page selection (D1421, css-gcpm-3 §3) is `:nth( <an+b> [of <custom-ident>]? )`
in an `@page` selector and the page groups it counts. No draft defines a
`page-group` property: gcpm-3 only notes that the page-group concept "may
make the page-group property redundant", so Prince's `page-group`,
`:first-of-group` and `:nth-of-group()` stay unsupported (docs/prince-compat.md).
An element whose own `page` is a name and whose own `break-before` forces a
page break starts a group of that name: the pages its instance creates,
counted from the first one that begins inside it, so a blank page that a
`right` break inserts before it is not one of them. A page may be in several
groups. `:nth(An+B)` counts the document's pages from 1, blank pages included,
whatever the page counter says. `:nth(An+B of name)` counts within each group
of that name. On a named page, `name:nth(An+B)` counts within that name's
group when the page is in one, and the document otherwise; this is §3.1's
"when the :nth() selector is applied to a named page, and that named page is
part of a page-group". gcpm-3 gives `:nth()` no specificity. Because
`@page :nth(1)` selects what `@page :first` does, nome counts it with `:first`
in css-page-3's g. Only pagination knows which pages match, so the cascade
files an `:nth()` selector's declarations under a condition. Each page then
reads those whose condition holds: its size, margins, margin boxes, footnote
area and backgrounds. A document takes up to 16 distinct `:nth()` compounds;
later ones never match, a clamp like §4.4's. A document with `:nth()` takes
the named-page pagination path.

`:blank` (D1426, css-page-3 §4.2.3) matches "content-empty pages that appear
as a result of forced page breaks", and "only the left, right, recto and verso
values" of `break-before`/`break-after` make one. nome reads that narrowly: a
blank page is one the page loop inserts because a spread break asks for the
side the next page is not on. Other pages with no flow content are not blank:
the empty first pages a root-level spread break makes are suppressed (§3.3) and
never printed; a page that a root's block-start margin takes whole (D1385) or
that holds only out-of-flow content was not made by a spread break, and
out-of-flow content is printable content anyway. A fixed box uses each page area as its containing block
(css-position-3 §2.1, D1823). Keep its static offset on every page.
For example, a 300px offset on 200px pages is outside every page.
Chrome shows this box once at 100px on page two. For the same reason
(D1430) no page is blank in a document with a `position: fixed` box that
holds printable content -- a text box with a character that is not white
space, generated content included, or a replaced image -- since CSS 2.1
§9.6.1 draws it on every page, the inserted ones too, and §3.2's
content-empty page holds "no printable content other than backgrounds
and/or borders"; a fixed box of only backgrounds and borders leaves the page
blank. A fixed box placed wholly outside the page box prints nothing there,
so it does not count (D1840): the flow decides before any fixed box is
placed, and an inserted page a fixed box's printable content kept from
`:blank` is asked again once the fixed boxes are placed on it as a blank page
(the `:blank` frame's page area and page box). Where no such box's border
box, or the border box of a box in it (moved by its relative offset, on a
horizontal page), meets that page box, the page is blank and takes the
`:blank` frame. One in the page margin still counts; content overflowing
those boxes is not asked. css-page-3 does not say what
a blank page is named; nome gives it the start page value of the content after
it, so `chapter:blank` matches the blank page before a chapter, and the page
is in no page group (above). `:blank` counts in g, so it beats `:left` and
`:right`, and combines with them, with `:nth()` and with a name; `:first`
never matches with it, since the first printed page has content. Like
`:nth()`, the cascade files a `:blank` selector's declarations under a
condition, sharing the 16. A document with one takes the named-page path only
when some element has a spread break value.

The inline run owning a hyphenation opportunity supplies
`hyphenate-limit-chars` and `hyphenate-character` (CSS Text 4 §6.3.2–6.3.5,
D1325 and D1332). A dictionary opportunity uses the run before the break. An
explicit soft hyphen uses its own run. The character limits are the minimum
length of the whole word, the part before the break, and the part after it.
Omit the third value to repeat the second. Each automatic side uses its
dictionary's minimum when one is available for an automatic break. Explicit
limits exclude soft hyphens, nonspacing marks and intra-word punctuation.
The line fitter charges the shaped string's advance at the selected break
and paints it on that line. An authored empty string permits the break with
no visible marker. The paragraph's `hyphenate-limit-lines` caps consecutive
lines that end at hyphenation opportunities. Its `hyphenate-limit-zone` is
the maximum unfilled space allowed before pulling part of the next word
onto a line with a natural break. A percentage resolves against the line's
available inline space, including lines beside floats. Its
`hyphenate-limit-last: always` keeps the last full line (the line before the
last) from ending at a hyphenation opportunity (§6.3.6, B12): the greedy fit
is refitted with that line's discretionary breaks withheld, which only moves
text later, until the last full line has no break or is one already refitted.
A refitted line with no natural wrap keeps its break rather than overflow,
and if the last full line still ends in one the first fit stands. The
break-side half of `always`, and `column`, `page` and `spread`, which are only
that half, are not applied: the line fitter runs before fragmentation, and
which line ends a page is the projection's answer a round later -- taking it
would make line breaking depend on page breaking across rounds (SPEC 2.2.1's
loop) for a soft preference. Under `hyphens: none`,
conditional soft hyphens are suppressed. Visible hyphens keep their ordinary
Unicode line-break opportunities.

A percentage `letter-spacing` or `word-spacing` (CSS Text 4 §8.1/§8.2, B24)
is of the element's OWN computed font size: the computed value keeps the
percentage, so an inherited `10%` is each descendant's em while an `em` beside
it in a `calc()` is resolved where it was written.

`word-break: auto-phrase` (CSS Text 4 §5.1, B24) is analysed for Japanese
(`lang` `ja`) only, and is `normal` for any other language: `keep-all` between
letters plus a soft wrap opportunity at each phrase boundary, found by the
script-transition rule (after hiragana, before kanji or katakana). Phrase
detection is the UA's; Chrome's is a learned model, so a sentence can break
at different phrases there.

A `cq*` length (CSS Containment 3 §6.1, B24) is of the element's nearest
ancestor query container from the last layout, the inline axis from one of
either type and the block axis from a `size` one, else of the small viewport
(the first page's area). Like a container query, it is answered from the last
projection: a document that uses one projects again once its containers are
measured (SPEC 2.2.1's loop, at most `cq-rounds` more times).

An `lh` length (CSS Values 4 §6.1.1, D1437) is the COMPUTED `line-height` of
the element it is resolved on (its writer), as an absolute length: a number
times that element's own font size, a length or percentage as computed (an
inherited percentage is its writer's length), and `normal` its first
available font's `hhea` ascent plus descent at its font size -- the same
number the line box uses for `normal`, so `Nlh` of a `normal` paragraph is N
of its lines. `rlh` is the root element's `lh`. In `line-height` and
`font-size` both refer to the parent's values, and on the root to the
initial ones (`normal` in the root's face at the initial font size), which
breaks the cycle. The used lengths (`nome.usedlen`), shadows, outlines,
filters, transforms, `clip-path`, `shape-outside`, background and mask sizes
and positions, `object-position`, border radii and border images read them
from each node's record (D1441), which also keeps the root's `lh` for `rlh`.
Where nome has no used lengths, `lh` is still the computed `line-height`,
but `normal` has no font to measure and is taken as 1.2 times the font size
(CSS 2.1 10.8.1's upper suggestion) -- an approximation, which the readers
below state where it applies (D1441):

- A gradient is frozen at resolve time, before any font is fetched: its `lh`
  is the element's computed `line-height` from the cascade (a number times
  its font size, a percentage of it, a length), `normal` approximated; `rlh`
  the root's, likewise.
- In an `@page` context (css-page-3 6: the page context has a computed value
  for every property and inherits from the root element) `lh` is the page
  context's own `line-height` -- `lh` inside it the root's -- else the
  root's, and `rlh` the root's. A page background reads the root's from its
  record (its `normal` measured where it was); the page geometry (size,
  margins, padding, borders, bleed) is cascaded before any used length
  exists, so there the root's `line-height` is taken as `normal`,
  approximated.
- A media query (and an `img`'s `sizes`) takes the initial values
  (mediaqueries-5 1.3): `normal` at the initial font size, approximated --
  19.2px at 16px.
- A container query takes its container's computed `line-height` and the
  root's from the last layout's used lengths (`cq-measure`), `normal` from
  the record where one was measured and approximated otherwise. (Its `em`
  is still the initial font size's.)

`border-spacing` still takes `lh` as 0.

`ch` is the advance of `0` in the writer's first available font MEASURED
ALONG ITS INLINE AXIS (css-values-4 6.1.1, D1583): under a computed
`writing-mode` of `vertical-rl` or `vertical-lr` with `text-orientation:
upright` it is the vertical advance the upright `0` is set with (`vmtx`, or
the ascender less the descender for a font with none, as the text pass's);
under `mixed` (which sets `0` sideways), `sideways`, `sideways-rl`/`-lr` and
a horizontal mode it is the horizontal advance. `ex` is the x-height in
every mode; `ic` is still one em.

A `var()` of a custom property registered `<length>` or `<length-percentage>`
(css-properties-values-api-1 2.4, B24 D1394 and D1400) is that property's
computed value, an absolute length, so its relative units are those of the
element that declared the custom property: the used lengths resolve the
declaration at that WRITER (D1038). That holds for a lone `var()` and for a
value whose every `var()` is such a property with one writer and whose own
tokens hold no unit a writer changes (`em`, `ex`, `ch`, `cap`, `ic`, `lh`,
the `cq*` units) -- `calc(var(--w) * 2 + 10px)`. A value that mixes the two,
`calc(var(--w) + 1em)`, has two length contexts (D1407): each substituted
`var()` is evaluated at its own custom property's writer -- its percentage,
for a `<length-percentage>`, left to the reader's basis -- and the rest at
the declaration's own writer. So does a value whose `var()`s have different
writers, each its own, and one beside an unregistered `var()`, whose text is
the declaration's (D1451). In `font-size` the registered `var()` is its
writer's and the rest the parent's, as any `font-size` (D1451). Every reader
sees this: once the font sizes are known the computed-text table's row is
rewritten with each registered part an absolute length (`ul-settle`, D1451),
so shadows, filters, transforms, clip paths, borders and the rest read one
writer's text; a reader that fills the used lengths again for a new viewport
inside the projection (a first page that moves it) keeps the first fill's
text for `vw`/`cq*` units in such a part outside the used-length slots.
`value` answers such a value with each registered part as its writer's
length in px (`calc(20px + 1em)`), and a registered `<length>` custom
property itself as its computed px (`20px`); everything else in a value is
still its text (no length coercion).

A registered length whose value holds `em`, `ex`, `cap`, `ch`, `ic` or `lh`
(and on the root `rem` or `rlh`) and is read through a `var()` by the
`font-size` of the element it is declared on -- or, for `lh` (`rlh` on the
root), by its `line-height` -- is a DEPENDENCY CYCLE
(css-properties-values-api-1 2.7.1, D1451): the `font-size` or
`line-height` is `unset` (its fallback not taken) and the custom property
is its registered initial value on that element. One inherited from the
parent was computed there and is no cycle. Cycles through an intermediate
custom property's own reference are the substitution's ordinary ones; a
registered length inside another registered length's value is evaluated at
the outer one's writer.

### 12.2 No specification, but needed — prefixed AND flagged

Implemented under a `-nome-` prefix, and only when the `extensions` flag is set
on the config. **Both**, because they solve different problems: the prefix
prevents a name collision with a standard that does not exist yet, and the flag
lets a document be validated as standards-pure. A flag alone would leave nome
squatting a name a working group may want.

The flag defaults to **off** in every binding. Off means prefixed property
lookup fails and prefixed descriptors, including the contents of `@-nome-pdf`,
are dropped during sheet preparation; emission checks the flag again. With the
flag on, registered property names and value grammars join the ordinary cascade.
Admission is separate from the remaining candidate layout policies below.

`@-nome-pdf` writes the registered catalog/viewer descriptors from the applicable
document sheets (including fetched/imported sheets), with CSS case folding and
escapes. It ignores unknown/invalid descriptors, extra value tokens and
`!important`; later valid declarations win within an origin, and author beats
user beats UA. Shadow-scoped sheets cannot configure the document catalog.
Copy counts are positive decimal CSS integers bounded to 2147483647. PDF/UA's
title requirement is merged into the one viewer-preferences dictionary; an
explicit false title preference refuses with `extensions-pdf-ua-title-hidden`.
See [settings](docs/settings.md) for the descriptor list and binding proof.

Candidates, each a real gap rather than a nicety:

* **PDF viewer preferences** — `@-nome-pdf` carrying page layout, page mode,
  display-doc-title, duplex. Prince's `@prince-pdf`. No CSS spec will ever cover
  these; they are PDF catalog entries.
* **Tagged-PDF role mapping** — mapping custom element names to PDF structure
  types. Prince's `-prince-pdf-role-map`. Required for accessible output from
  documents built on custom elements (§2.0), and nothing standard expresses it.
  Built (D1412) as a property rather than a map: `-nome-pdf-role: auto |
  <custom-ident>`, not inherited, read when the output is tagged. The value
  is one of ISO 32000-1 14.8.4's standard structure types spelled as the
  specification spells it (`BlockQuote`, `H2`, `TOCI`; a PDF name is
  case-sensitive, so `blockquote` names nothing), and the element's structure
  element is written with that type — directly, so no role map entry is
  needed. Any element may be retagged, a custom one or a `<div>` or `<p>`,
  within limits that keep a PDF/UA claim true: the root element stays the
  `Document`; a link, a form control and a picture keep the `Link`, `Form`
  and `Figure` their annotations and alternative text need (PDF/UA-1 7.18,
  7.3); no element becomes a `Document`, `Link`, `Form`, `Annot` or an
  unnumbered `H` (nome writes `H1`–`H6`, and PDF/UA-1 7.4.4 forbids the two
  kinds in one file); a `Figure` or `Formula` needs the element's own
  alternative text (`alt`, `aria-label`; PDF/UA-1 7.3, 7.7); and the types
  whose place PDF/UA-1 7.2 constrains or that need an ID (7.9) — a list's
  `L`, `LI`, `Lbl`, `LBody`, a table's `Table`, `TR`, `TH`, `TD`, `THead`,
  `TBody`, `TFoot`, `Caption`, `TOC`, `TOCI`, `Note`, and ruby's and
  warichu's — are neither given nor taken, nor is an element retagged under
  a parent whose children are constrained (`L`, `LI`, `Table`, `TR`,
  `THead`, `TBody`, `TFoot`, `TOC`, `Ruby`, `Warichu`): nome writes those
  from the markup's own structure. A value that names no type, or that a
  limit refuses, leaves nome's own type. The
  element's content keeps its own structure; heading levels and the other
  rules an author meets writing the HTML equivalent are the author's.
* **Binding-relative insets** — margins relative to the *binding* edge rather
  than the writing direction. Prince's `margin-inside` / `margin-outside` (its
  `inset-inside` / `-outside` are positioned-element offsets, D1417). CSS
  logical properties are writing-mode relative, which is a different axis;
  recto/verso is not expressible today. Built (D1412): `-nome-inset-inside`
  and `-nome-inset-outside: auto | <length-percentage>`, not inherited, are a
  block-level box's margins on the binding edge of each page it is laid out
  on and on the edge away from it. css-page-3 §3.3 decides which page is a
  left page and which a right one (from the principal writing mode's
  progression, so a right-to-left document's first page is a left page); a
  right page is bound on its left edge and a left page on its right. The
  value replaces the box's own margin on that physical side, a percentage of
  the containing block's width as a margin's is; `auto`, the initial value,
  keeps the box's own. A box broken across pages takes each page's sides,
  and its content is laid out at each page's width (the frame path pages of
  different widths take, B10); a table's insets are its table box's, whose
  margins they are (its wrapper is anonymous). Not applied: inline-level boxes, and
  vertical writing modes (a vertical box, or a document whose principal
  mode is vertical, keeps its margins).
* **Column-scoped footnotes** — footnotes at the foot of a column rather than
  the page. Prince's `prince-column-footnote`. Built (B8): `float:
  -nome-column-footnote`, kept only with the flag on and only in that plain
  spelling (the used value does not decode escapes, so an escaped one is
  dropped rather than kept as `none`). It is a footnote in everything but
  where its body goes: GCPM 3 2's call, marker and `footnote` counter. The
  column is the note's fragmentainer. Each body is laid out at its column's
  width and stacked, in call order, at the foot of the column its call's
  line lands in, and the column's content gets the room above the bodies.
  A body that does not fit the foot of its call's column goes to the next
  column with the line that calls it (GCPM 3 2's `footnote-policy: line`
  read against the column, whatever the authored policy), and from a page's last column
  to the next page; the bodies of earlier calls in the column stay. A call
  on a column's first line whose body no column holds is placed anyway and
  overflows the column. The
  nearest multicol ancestor's columns hold the note. With none — or with a
  `column-span: all` box between — the page is the fragmentainer and the
  note is a page footnote. Not yet: a body split across columns (each is
  monolithic), and vertical writing modes.
* **Table captions on a broken table's pages** — Prince's `caption-page`.
  Built (B12): `-nome-caption-page: auto | first | following | all`, kept
  only with the flag on. It is read on a table caption, and a caption whose
  value is `auto` takes its table element's. The property is not inherited
  further. `auto` is CSS 2.1 §17.4's single caption. `first` draws the
  caption in the table's first fragment, `following` in every later one
  and `all` in each. A table that does not break has only a first
  fragment, so it never draws a `following` caption. A fragment is the
  table wrapper's (a page or column), and it is the first when the wrapper
  is not resumed. A top caption is
  drawn before the rows of each fragment that draws it. Its margin before
  is truncated at the break (css-break-3 §5.2). A bottom caption is drawn
  after the rows of each fragment that holds a part of the table, and that
  fragment's room is reduced by the bottom captions it draws, so they
  always fit with the last row. A repeated caption is monolithic and laid
  out again from its first line. Later copies take the first copy's line
  windows and are layout artifacts, like a repeated header group, so tagged
  output keeps one `Caption` element.
* **Document-supplied hyphenation patterns** — `-nome-hyphenate-patterns:
  none | <url>` is a registered name that parses under the flag and has NO
  effect yet (D1412 parked it). The dictionaries themselves are B15's
  resources, which an embedder registers (`Config.Hyphenation`, packs) and the
  CLI fetches from a licence-reviewed catalogue. A stylesheet naming one
  needs three things this section does not yet decide: a resource kind the
  hosts fetch through the resolver (§5.3); its scope, since a property is per
  element and a dictionary per language (two elements of one language naming
  different files); and the owner's decision whether a document may bring in
  pattern files under licences (GPL, LPPL) that the catalogue reviews before
  it distributes them.
* **Page-float refinement** — the parts of Prince's page-float family that
  css-page-floats-3 does not cover (placement policy, tail handling).
* **Named flows** — routing content to arbitrary regions. Prince's `flow()`.
  css-regions is moribund, so this cannot be called standards-track, but the
  capability is genuinely wanted.

### 12.3 Refused

**JavaScript embedded in the output PDF** — Prince's `-prince-pdf-script` and
`-prince-pdf-event-scripts`. nome will not emit it.

The reasoning is §4. nome's security story is that a hostile document reaches a
parser, a layout engine and a writer, and finds no code-execution surface. A
feature that lets a document ship executable content *in the deliverable* makes
nome a vector for exactly what §4 claims it is not — and the fact that nome
never executes it is not a defence, because the reader will. An embedder that
truly needs it can post-process the PDF, where the decision is visible and
theirs.

Also refused: executing script in the *input* document, in any form. Prince
does; nome does not, and §4 is the whole reason.

### 12.4 The Prince compatibility bridge

Stylesheets written for Prince are the largest body of paged-media CSS there
is, and most of what they say nome already does under another name. The bridge
is **opt-in and one-way**: the `prince-compat` setting (off by default in every
binding; on implies `extensions`) rewrites a sheet's Prince names to nome's
before the sheet is prepared, and `nome migrate --from prince` writes the same
rewrite to a file, so a Prince name is a bridge to nome's name and never a
second spelling of it. With the setting off nothing is rewritten or reported
and every output is byte-identical to a build without the bridge.

* **The table governs.** Every name in Prince's published CSS surface is
  classified once (B26, D1417; `docs/research/data/prince-compat.edn`):
  `exact` (a lossless rewrite, keyword renames included), `differs`, `refused`
  (12.3), or `unsupported`. The rewrite is generated from that data
  (`kin/scripts/princecompat.py` writes `nome.pctable`; `nome.prince` reads it),
  and so is [the docs table](docs/prince-compat.md). A name is found by its
  token: a declaration or descriptor name, an at-keyword, a function, a
  keyword in a property's value, a unit, a pseudo-class or a media type;
  names and keywords compare decoded and ASCII case-folded, as CSS's do.
* **Exact names are rewritten, source to source.** The sheet is tokenized,
  parsed as nome parses it, and only the tokens that spell an exact Prince
  name are replaced, so everything between them -- comments, white space, the
  author's formatting -- is kept byte for byte. Both of Prince 17's spellings
  are read where it has two (`-prince-caption-page` and `caption-page`). A
  `@prince-pdf` descriptor is renamed only inside that at-rule; a keyword
  that maps to nome's default (`auto`) drops its declaration. Prince's
  `inset-inside`/`-outside` are positioned offsets and are **not** nome's
  binding margins, which are Prince's `margin-inside`/`-outside` (12.2).
* **Three rewrites are not renames.** `-prince-pdf-role-map` expands to one
  `key { -nome-pdf-role: Type }` rule per entry, after its at-rule; an entry
  whose type is not one of ISO 32000-1's standard structure types (Prince
  writes custom types into a RoleMap; nome writes the standard type
  directly, 12.2) has no nome form, is dropped, and the role map is reported.
  Prince 17's column footnote, `float-reference: column` and
  `float-placement: footnote` declared in one rule, becomes `float:
  -nome-column-footnote`; split across rules it is not mechanical (the
  cascade, not the sheet, would pair them), and both are reported. And the
  five Prince names that are job settings in nome (profile, tagged, output
  intent, colour conversion, forms) cannot be carried by a sheet: they are
  reported, and `migrate` prints the settings they correspond to.
* **Everything else is reported, never silently dropped.** With the setting
  on, each Prince name a document's sheets use that is not exact -- and is
  not consumed by one of the rewrites above -- is reported once per document,
  in the order first met, through the projection's warnings (Go
  `Projection.PrinceCompat()`, Rust `prince_compat()`, Java `princeCompat()`,
  C# `PrinceCompat()`, the JS SDK's `engine.princeCompat`, the CLI's `nome:
  warning: prince-compat:`): the name, its class, nome's nearest name and the
  table's note. The name itself stays in the sheet, where nome drops it as it
  drops any name it does not know. A record whose name is not a stylesheet
  token (script in the input document, a link fragment, `counter()`'s policy
  argument) is never reported; the docs table says which.

### 12.5 When a standard lands

For anything shipped under §12.2:

1. the **unprefixed name becomes authoritative** and gets the spec's semantics;
2. the prefixed name becomes an alias, with the divergence recorded;
3. where the spec and our extension disagree, the *spec* semantics attach to the
   unprefixed name. They are never retro-fitted onto the prefix, because a
   document written against the prefix was written against what the prefix meant.

---

## 13. Open questions

Carried into `ROADMAP.md` rather than guessed at here.

1. ~~**Go's error model**~~ — **decided**, §3.2: Go follows Rust, and `?`'s
   expansion is generated. The remaining work is hoisting's two hazards, which
   are engineering rather than open questions.
1b. **Whether an expander may replace a node other than itself.** §2.0.2 bounds
   disconnection to "an ancestor rewrote its children" precisely because it
   cannot. Widening that would make the bound unprovable, so it needs a case
   before it is considered.
2. **Expander output shape** (§2.0) — markup only, or a built subtree.
3. ~~**Fragmentation and flex/grid together**~~ — **decided**, D693. The
   normative rules — eight for flex, five for grid — were never the unknown;
   they are `nome.linefrag`. What was undefined is how the tracks resize, and
   the decision is to take **css-grid-2 §13.1 as the specification** although it
   is labelled non-normative: it is the only written description of the
   undefined part, it is precise, and it is what Chromium does. Size the tracks
   once against an unlimited block size, then let a row grow where its size came
   from content and fragmentation made that content taller — never a row an
   author gave a length, and never on account of an item that spans rows,
   because such an item names no one row. §13.1 asks to be cross-checked against
   css-flexbox-1 and nome does that check: a flex line is a grid row whose min
   track sizing function is content-based, unless its cross size came from a
   definite container size. See `test/flex/FRAGMENT.md`.
   **What nome breaks today** (D998-D1000): a grid only at a row line no item
   spans, so an item is never split and stays whole within its row; the rows
   are sized once, unfragmented, and keep that size on every page. A grid
   nothing of which fits below other content moves to the next page whole.
   Row growth (§13.1's third step) waits for items that break inside a row,
   which needs a corpus with a grid row taller than a page.
   A wrapping flex ROW (D1002) breaks the same way between its flex lines —
   no item spans two lines, so every line is a legal break — with an item's
   forced `break-before`/`break-after` carried to its line and `break-inside:
   avoid` on the container refusing the break. A `nowrap` row (one line) and
   every column container (`lx-across-items`, whose items, not lines, stack
   in the page's direction) were laid out whole here; D1296-D1298 and D1349
   (above, "the flows fragment") split one-line rows, columns and
   `wrap-reverse` rows.
4. **Variable fonts in PDF.** Instancing at subset time is the likely answer;
   it needs to be confirmed against real readers.
5. **Can projection actually oscillate?** P1.2's model **cannot**: the
   reference's extra is monotone in the page number and the page number is
   monotone in the extra, so the loop can only grow and must stop — every page
   height from 40 to 199 settles in one or two rounds. SPEC §2.2 requires an
   oscillation tie-break, and there is currently nothing to test it against.
   The suspects for a genuinely non-monotone step are **footnotes** and
   **running headers**, because a growing header REMOVES a line from the page
   rather than adding one. Until one is demonstrated, the cap is a safety net
   for a shape nome has not shown it contains.
6. **Error construction for `^:throws`** — see ROADMAP P0.2e. Whether
   `kin.lang` grows a `fail` form (and takes a `:throw-expression` from the
   target), or nome supplies one over an exposed zero, or failure never returns.
7. ~~**How much of `@container` is reachable**~~ — **decided**, D1323: size
   queries against the previous layout, re-cascaded while the containers' table
   moves, capped at `cq-rounds`; a paged container is measured by its first
   fragment. Inline-size containment is what makes it settle; a `size`
   container's block-size query is the one shape that can still oscillate,
   since block-size containment is not implemented -- the cap ends it.
8. **Whether `Projection` should be the caching unit** — it is the expensive
   stage and the one whose inputs are easiest to hash.
9. ~~**What an unresolved page reference renders as in round 0.**~~ —
   **decided**, D1113: **the first page**. Round 0 resolves every
   `target-counter(url, page)` as though its target were on page one -- the
   `page` counter's value there after the page context's resets -- so a document
   whose targets ARE on page one settles in the rounds it always took, and
   every other one starts from the narrowest real page number its counter can
   write. The loop's correctness does not depend on the choice (§2.2.1); this is
   the starting point, and `bb engine` gates a number that wraps its line when
   it reaches two digits settling on its own page.
10. ~~**Multicol on the page**~~ — **decided**, D326/D327/D330, landed D1003-D1005, D1011 and D1014-D1016.
   **A column is a fragmentainer filled as a page is** (D1014): the
   container's in-flow content is laid out column by column by the block walk
   itself, against a room of the column height, so a paragraph breaks between
   two lines at a column's end with its `orphans` and `widows` honoured, a
   block holding paragraphs breaks inside as it would at a page, and a child
   that cannot break goes to the next column whole or, at a column's top,
   overflows it. The column count and width are css-multicol-1 §3.4's;
   `column-gap: normal` is **1em**. Balancing (`column-fill: balance`, the
   initial value) is §13.3's smallest column height at which the columns take
   all the content with no column overflowing and no paragraph broken where its
   orphans or widows refuse -- found by halving the interval, each candidate
   laid out for real; where no height qualifies, the room's. **An absolutely
   positioned box counts too** (D1731; css-multicol-1 §2: out-of-flow
   descendants "do affect column balancing, and the block-size of the
   multi-column container"): a candidate at which such a box reaches past
   what the columns from its own on hold -- placed against its containing
   block as if the flow were continuous, css-position-3 §4.4 -- does not
   qualify, and an unbounded measure is at least as tall as its reach.
   For a positioned block in horizontal columns, use its padding edges
   through intervening static boxes, even empty ones, stopping at a nearer
   positioned ancestor (D1800, css-position-3 §2.1). Count a specified
   `top` with a definite height, or a specified `bottom`.
   **Content height with only `top`** (D1807, CSS 2 §§10.6.4, 10.6.7).
   Measure an auto-height absolute box unfragmented in its own formatting
   context. Use the containing block's padding width for inline sizing
   and the line metrics already resolved for the box. Subtract its own
   block edges from the measured border box before applying the size
   bounds and adding the edges once. The trial has private fragments,
   floats and break tokens. A box that itself contains marked positioned
   descendants still contributes only its minimum to avoid recursive
   balance trials.
   **Visible overflow** (D1824, css-break-3 §2.1). For an absolute
   box with a top inset, include the reach of its visible in-flow children
   and lines in both balancing and the horizontal column walk. For example,
   200px of content at 160px needs two 180px columns even under a 30px
   maximum. Only the first 30px receives the box background. An overflow
   clip limits the contribution to the box.
   **Percentage insets and heights** (D1803, D1804). The fragment holding
   the containing block's end knows the distance between its padding edges.
   On resumption the start uses the block's recorded consumed size.
   Evaluate `top`, `bottom`, `height` and its min/max bounds against that
   distance, including length terms in `calc()`. Apply `box-sizing` before
   clamping. The balance trial reads the same expressions as placement
   without storing candidate sizes in the model. For example, after 100px
   of flow, `top: 150%; height: 75%` in a 40px padding box reaches
   100 + 60 + 30 = 190px, requiring two 95px columns.
   **An auto-height containing block split across columns** (D1808).
   When there is no definite size to consume, the column overlay records
   the distance from the first padding edge to the cut. Each subsequent
   cut adds the intervening fragment. Ordinary layout still sees zero
   consumed, and undoing a candidate restores the previous distance.
   Thus `top: 100%; height: 40px` on a 200px auto-height parent needs
   two 120px columns or three 80px columns. Visible overflow beyond the
   absolute box's own height remains open (B25 (13)).
   **Placement follows the columns** (D1797, D1799, D1830, D1831,
   css-position-3 §4.4). For an absolute box with an in-flow containing
   block in columns, or whose containing block is such an absolute box
   walking the same columns (D1830), carry its solved offset through
   successive columns. On a vertical page the walk runs in the page's
   logical frame, columns down the page and blocks across it (D1831).
   Where an orthogonal multicol breaks the containing block, the box is
   solved, stitched and walked in the multicol's own writing mode over
   the page area, each fragment's place read from its (physical) flow
   placement (D1858); a containing block inside an orthogonal flow root
   without columns has its padding box read the same way and turned to
   the page's frame (D1859). A `vertical-lr` subtree on a `vertical-rl`
   page is a parallel flow root, laid out in its own mode (D1864), and an
   absolute box in it is solved and walked in its own mode (D1865, above). An
   overflow-clipping ancestor no longer stops the walk: paint clips each
   band to that ancestor's fragment in the band's own column (D1830).
   If the containing block splits, first locate the fragment containing the
   start on the stitched block axis. Begin the column walk in that fragment's
   column on its page, with the offset remaining after earlier fragments.
   Use the accepted column height, which may differ from the
   container's height. A start at the cut belongs to the next column.
   Each column shows its band of the box, advancing by the column width
   plus gap (leftward in RTL). After the last column on a page, continue
   in the first column of the next multicol fragment if there is one.
   Past the last fragment's columns the box goes on in overflow columns
   in the inline direction, as the flow's own content does (D1830,
   css-multicol-1 §8.2); on a page no wider than the container those
   lie off the page, as they do for the flow. A box whose solved start
   already lies beyond every column is not moved into an overflow column;
   it stays where it was solved (owner, 2026-12-23: §8.2 governs content
   that flows on from a column, not a box placed past them; D1493, D1731).
   Only
   the container's **last fragment** is balanced — every earlier one fills its
   page; `column-fill: auto` fills each column in turn up to a definite block
   size, or on a page to the page's height -- what a page holds of it, its
   last fragment or all of it, too (D1649, §7.1). Down a column sibling margins collapse as in a block; a column's
   leading margin adjoins a break and is truncated (css-break-3 §5.2) unless
   the break was forced or there is none (the first column of the first
   fragment). A container nothing of which fits below other content moves to
   the next page whole. A multicol container establishes a block formatting
   context. **Forced breaks between its children are asked twice, once a
   kind** (D330, D1011): the value between two children (the earlier's
   `break-after` combined with the later's `break-before`) forces a COLUMN
   break if it is `column` or any page value, and a PAGE break only if it is a
   page value (`page`, `left`, `right`, `recto`, `verso`). A forced page
   break ends the container's fragment there — the children after it go to
   the next page, whatever room the columns had left — and a fragment cut
   short that way is **not the last fragment**, so under `balance` it keeps
   its room's full height and is not balanced. Forced breaks are honoured
   only where there is a room (a paginated layout), as a block's are. A
   SINGLE-LINE FLEX COLUMN fragments over the columns as over pages
   (D1640, `bl-col-splits`; css-flexbox-1 §10), its items laid out for the
   column walk (`bl-col-split`): a forced column break between or inside
   its items is taken, an item past the column's foot goes on in the next
   column, and a page value goes to the next page as a block's does (local
   headless Chrome takes none of the page breaks). A flex row's, grid's and
   table's room-bound items are laid out for the column walk too (D1674,
   `bl-walk-kind`), so a column break inside a flex row's item, a grid item
   or a table cell is taken; and since D1686 a column break between grid
   or table rows, or between a wrapping flex container's lines, is forced
   there too (the row and line forced checks ask `bl-walk-kind`). The column overlay carries what `rd-tokens` carries between pages:
   a slice's continuation (an item broken in its slack at the column's foot
   goes on from the band's end) and a pushed item (started afresh, D1591).
   `break-inside: avoid` on the container moves it whole rather than
   breaking it, as for any block; on a child it keeps the child in one
   column, unless the child starts at the top of a whole fragmentainer (its
   room is the page's) and still does not fit, where the avoid is relaxed
   and it breaks inside (css-break-3 4.4, D1402) -- or starts there below
   only its parent's block-start edge (the parent has the whole page's room
   and nothing in flow before the child), or in a column the multicol's own
   `height` made shorter than the page, which is that fragmentainer's whole
   height (D1449), or below several ancestors' start edges, each the first
   thing in flow in the one above it (D1457: the walk that lays such a child
   out against the room names it in the frame flags, overlaid for the call).
   An avoid child taller than a whole page that is the FIRST child of a box
   not at the top is not sliced there: the box stops before it, and that
   break is the box's own, so the box moves whole to the next page, where
   the avoid is relaxed (D1457). A column shorter only by balancing is not relaxed: a
   taller balanced column may hold the child. `avoid` values BETWEEN children are the block walk's class A
   retreat, as at a page, and a retreat first tries the latest break INSIDE
   the child before the refused point (B8, css-break-3 3.2's class B points:
   a `break-after: avoid` paragraph at a column's or page's foot leaves its
   last lines to the next one rather than moving whole) and moves the child
   whole only where nothing inside it may break. The inside pass is tried
   only on a child with a break point of its own (D1631, `bl-inside-points`):
   a paragraph of an `auto` height with two lines left, or an `auto` block
   with two in-flow children past its resume point (or one that has one); an
   empty box, a box with a definite height, and one whose only in-flow child
   has none move whole, with what follows (an empty `height: 30px` box
   before a `break-after: avoid` was broken in its slack one unit short of
   its end). The pass's child is laid out under `bl-end-pass` too, so a
   sized descendant crossing its cut room moves past the class A break
   before it instead of being cut in its slack. A block's own `avoid` is
   not lost to its children's `auto` (§3.1.1 carries forced values only).
   **Overflow columns** (B8, css-multicol-1 8.2): where the container's
   `height` or `max-height`, and not the page, bounds the columns, content
   past the last column makes further columns in the inline direction at
   the same pitch (past the page's edge they are the page's clip, CSS 2.1
   13.2.3), each with its rule; where the page bounds them the columns go on
   on the next page, and so do columns past the last that explicit column
   breaks ask for. A definite `height` is consumed across the container's
   fragments as a block's is (css-break-3 4.4, D1215), so the next page's
   columns are what is left of it. A right-to-left
   container's columns run from the right (D1007). **Column rules**
   (D1012, css-multicol-1 §4): a `column-rule` is drawn centred in the gap
   between each two adjacent columns that both have content, from the
   container fragment's content-box top to its content-box bottom (each
   fragment its own), mirrored with the columns in `rtl`, and painted just
   above the container's border — after its own border, before anything
   inside it. Every `<line-style>` is drawn as the left side of a box the
   rule's width wide (D1306): `double` as two thirds, `groove`/`ridge` as
   shaded halves, `dotted`/`dashed` as marks, and `inset`/`outset` as
   `ridge`/`groove`, the collapsing border model's reading (css-multicol-1
   §4.4); a computed width of nought (`none`, `hidden`, or `0`) draws none. **A column is also the fragmentainer its
   floats see** (D1015, D1801, css-multicol-1 §2). A float breaks at a
   column foot as it does at a page foot. Its rest starts at the next
   column's top, crossing a page boundary when needed. A float that
   avoids the column break can move whole. Later floats of the same
   formatting context in that column follow a deferred one
   (§9.5.1 rule 6). A paragraph split across columns or pages is banded
   piece by piece, each by the floats beside that piece. **Text directly in
   a multicol container** (D1016) is an anonymous block child of it, which
   breaks across the columns like any paragraph; an anonymous block's
   `orphans` and `widows` are its nearest styled ancestor's. **A spanner**
   (D1259), an in-flow block-level child whose `column-span` is `all` (a
   table's is its wrapper's, the wrapper taking the table's value, D1399),
   splits the container's other children into column sets, anonymous
   blocks that are the multicol boxes (each takes the container's column
   cells and rule) with the spanners between them laid out as blocks the
   container's whole width, so a spanner fragments across pages as any
   block does. A balanced height at which a column opens with a paragraph
   taking none of its lines, or holds only empty boxes before the content
   runs out, is not a fit (css-break-3 4.4). A multicol container inside a
   column fragments across the outer columns as any block does, an
   absolutely positioned box in columns is placed against its containing
   block -- in the column its offset falls in when that block is split
   across columns, and at the start of the column the previous sibling
   ends in for a static position (D1491, 2.2.1) -- and a `float:
   footnote` called from a column goes to the page's footnote area (B8 fixtures), and a `-nome-column-footnote` to its
   column's foot (§12.2). **Not yet:** a spanner that is not a child
   of the container (css-multicol-1 6.1 allows a descendant in the same
   formatting context), a column footnote's body split across columns
   (§12.2), and vertical writing modes (no rules there either).
