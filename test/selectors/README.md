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

**227 of 227, and a gate.** Two filters and one exclusions file, all three
stated on every run:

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

## `shadow.json` — transcribed, not vendored

WPT's shadow selector tests build their trees with `attachShadow` and
`createElementNS` from script, and nome does not run script, so there is
nothing to vendor. These fixtures are **transcribed**: one declarative shadow
document and a list of selector/scope/expected-ids rows, cited to
[Selectors 4 §3.3, `:host`](https://drafts.csswg.org/selectors-4/#host-selector).

That is weaker evidence than a vendored corpus and is marked as such in the
harness output, which says how many of the passing rows are these.

A row's `scope` names the element whose **shadow root** the selector is scoped
to — the shadow tree a rule came from. `:host` is true only from inside, which
is why a row with no scope expects nothing.

## What is not here

`::slotted()` has no fixtures because it is not implemented, and the reason is
written where the code would go: it is a pseudo-**element**, so in
`slot[name=a]::slotted(b)` the compound's other parts describe the *slot* while
the element selected is the node assigned to it. Every other selector in this
matcher tests one element against one compound. Answering it as though the
argument applied to the element — which a first version did — is a different
selector that happens to agree on the simplest case.
