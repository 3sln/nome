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

**260 of 260, and a gate**, 33 of them nome's own (below). Two filters and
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

Two files, `shadow.json` and `nested.json`. Both have the same shape — one
document, then rows of selector, scope and expected ids — and the harness
counts them separately from the vendored rows and says so on every run. That
is weaker evidence than a vendored corpus and is meant to read as such.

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

`::part(foo)` has one row expecting nothing, because it parses and is not
implemented: its argument is a list of *names* that the parser stores as a
selector list, so matching it as a selector would make it select `<foo>`
elements.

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
