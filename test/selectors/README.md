# Selectors corpus

`selectors.js` and `content.html`, vendored from WPT's
[`dom/nodes/`](https://github.com/web-platform-tests/wpt/tree/master/dom/nodes),
BSD-3-Clause (see `test/wpt-html/LICENSE`).

`selectors.json` is `selectors.js` evaluated once by `extract.mjs` and
**committed**. The file is plain object literals guarded by `var`, so it is
evaluated rather than parsed — but a gate that needed `node` to run would be a
gate that breaks on a machine without it, so the evaluation happens here and
its result is the artefact.

## What it gives

  - **34 invalid selectors** that a conforming engine must refuse. These need
    only the parser, and nome refuses all 34.
  - **207 valid selectors** with the `id`s of the elements each one matches in
    `content.html`, in tree order. These need matching as well.

## Running it

    bb selectors             # everything
    bb selectors nth         # only cases whose name or selector contains that
    bb selectors nth -v      # and the first few failures
    bb selectors =div\\>p     # compile one selector and print its result

**307 of 307, and a gate**, 80 of them nome's own (below). Two filters and
one exclusions file, all three stated on every run:

  - **`testType` is a bitmask.** `0x01` is a `querySelectorAll` row, whose
    `expect` is the complete match list. `0x10` is a `matches()` row, whose
    `expect` is a *sample* of elements that match and not an exhaustive list —
    reading one as a query would fail every time, and reading it as a pass
    would measure nothing.
  - **`exclude` names contexts and document types.** This harness queries the
    whole document, so a row excluding `"document"` is for the element,
    fragment or detached context; a row excluding `"html"` is the XHTML half
    of a case-sensitivity pair.
  - **`exclusions.txt`** holds five selectors that depend on elements WPT's
    runner builds *by script* — `createElementNS` subtrees, a namespaced
    attribute — plus `:target`, which names the URL fragment and a parse has
    no URL. Each entry says which.

## nome's own fixtures — transcribed, not vendored

Six files: `shadow.json`, `nested.json`, `parts.json`,
`pseudoelements.json`, `defined.json` and `expand.json`. All have the same shape — one
document, an optional list of selectors that must be REFUSED, then rows of
selector, scope and expected ids — and the harness counts them separately from
the vendored rows and says so on every run. That is weaker evidence than a
vendored corpus and is meant to read as such.

### `shadow.json`

WPT's shadow selector tests build their trees with `attachShadow` and
`createElementNS` from script, and nome does not run script, so there is
nothing to vendor. One declarative shadow document, cited to
[Selectors 4 §3.3, `:host`](https://drafts.csswg.org/selectors-4/#host-selector)
and [§3.4, `::slotted()`](https://drafts.csswg.org/selectors-4/#slotted-pseudo).

A row's `scope` names the element whose **shadow root** the selector is scoped
to — the shadow tree a rule came from. `:host` is true only from inside, which
is why a row with no scope expects nothing, and the same goes for
`::slotted()`.

`::slotted()` is a pseudo-**element**, so the compound carrying it describes
two elements at once: in `slot[name=a]::slotted(b)` the `slot[name=a]` is about
the *slot* and the `b` is about the node assigned to it. Three rows pin the
three consequences — the rest of the compound tests the slot
(`slot[name=a]::slotted(*)`), the argument tests the element
(`::slotted(b)`), and the combinator chain continues from the slot
(`section > slot::slotted(*)` matches, `div > slot::slotted(*)` does not).

### `nested.json`

A functional pseudo writes its argument INLINE after a length, so the cell
after the argument belongs to the enclosing compound and a nested match has to
be told where to stop. Walking to `op-end` instead made a nested match read
the *outer* selector as part of the inner one.

WPT's corpus cannot see this: its cases put the functional pseudo last in its
compound and last in its complex selector, where there is nothing after it to
read. These eight rows put something after it, and each was checked to fail
against the unbounded walk before being committed — a regression fixture that
passes both ways is not one.

### `parts.json`

`::part()` is the mirror of `::slotted()`: in `my-card::part(title)` the
`my-card` is about the **host** and the element selected is one inside its
shadow tree carrying `part="title"`.

Its argument is a list of **names**, not a selector — the two have the same
shape, which is what makes reading one as the other so easy and so wrong
(`::part(foo)` would select `<foo>` elements). The `invalid` list holds the
refusals that keeps: `::part()`, `::part(.a)`, `::part(*)`, `::part(a, b)`,
`::part(1)`.

The document nests a shadow tree inside a shadow tree, with
`exportparts="deep: outer, deep: alias"` on the inner host. So `#host::part(outer)`
and `#host::part(alias)` both reach the same element from the document, while
`#host::part(deep)` — its name one tree down — reaches nothing, and
`#inner::part(deep)` reaches it from inside the outer shadow tree. Part names
are case-sensitive, and `::part(Title)` says so.

### `defined.json`

`:defined` reads a registry, and WPT fills its registry with
`customElements.define()`, which is script. The question is still nome's to
answer — a document carrying `x-card:not(:defined) { visibility: hidden }` has
to get it right — so it is asked here, against a `register` list the harness
feeds `nome.registry` before matching.

The rows pin the one rule: **everything is defined except a custom element
name nothing registered.** So `<div>`, `<foo>` and `<x>` are defined because
they are not custom element names at all, `<font-face>` and `<annotation-xml>`
are defined because the spec reserves those eight names, and `<x-unknown>` is
not.

Two rows are about the parser rather than the selector, and are here because
they are the cases a reader would get wrong: `<x-Card>` is **lowercased** by
the parser and so *is* the registered `x-card`, and `<x-✓>` is a tag name the
parser accepts and `PCENChar` does not — so it is not a custom element name,
and is defined.

### `expand.json`

Not selectors at all — the expansion context's questions about the document
(SPEC §2.0.2), which live in `nome.expand` and which no web corpus asks
because `ctx.children`, `ctx.ancestors`, `ctx.closest`, `ctx.query`,
`ctx.live` and `root-of` are nome's API rather than the DOM's. They are here
because the harness already builds a document and names its elements by `id`,
and a second harness to ask five questions would be a second harness.

A row carries a `kind` and a `from`. The document nests a component vocabulary
and puts part of it inside a declarative shadow root, because the case the
whole design turns on is an ancestor walk crossing that boundary: `#ref` is
inside `#fig`'s shadow tree, its ancestors run out through the host to
`<html>`, and its **root** is the shadow root rather than the document.

`detach` names elements to disconnect before the rows run. A parse cannot
produce a detached node, and `ctx.live` is the one question whose whole
subject is one — an expander disconnects a requester by replacing its own
children (SPEC §2.0.2), and this stands in for that.

### `pseudoelements.json`

What may stand beside a pseudo-element, which is three rules: at most one to a
compound, nothing after it but a user-action pseudo-class, and no combinator
after the compound that holds it. `::slotted(x)::before` and `::part(x)::before`
are the exceptions — those two name an element in another tree, and `::before`
is that element's generated content.

WPT's invalid list does not reach any of this. The twelve refusals here were
each checked against nome before the rule was written, and all twelve parsed.
