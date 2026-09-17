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

**Parsing only so far**, and the harness says so on every run: a valid
selector currently scores on whether it *parses*, not on what it matches. That
is a weaker claim than the corpus can support, and the number will mean more
once matching lands — which is the point of reporting which of the two is
being measured rather than one blended figure.

**Not a gate yet**, on the terms `test/html5lib/README.md` sets out.
