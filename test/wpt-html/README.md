# WPT html5lib tree-construction corpus

62 `.dat` files, vendored verbatim from
[web-platform-tests](https://github.com/web-platform-tests/wpt/tree/master/html/syntax/parsing/resources),
BSD-3-Clause; see `LICENSE`.

## Why here and not html5lib-tests

They used to live in html5lib-tests. That repository's README now says, in
full, that the tree construction tests are maintained solely on WPT — the
directory was removed in June 2026. So the tokenizer corpus (`test/html5lib`)
and this one now come from two different repositories, which is worth knowing
when the two disagree.

They do disagree, once: `processing-instructions.dat` expects `<?x>` to build a
ProcessingInstruction node, and the html5lib tokenizer suite expects the same
input to tokenize as a comment. nome passes the tokenizer one. See ROADMAP
P2.7c — it is an open question, not a gap.

## Running it

    bb treeconf             # everything
    bb treeconf tables      # only files whose name contains that
    bb treeconf tables -v   # and the first few failures, side by side

**Not a gate yet.** Tables, foreign content, `<template>` and the adoption
agency algorithm are not written, so a green light is not available — the same
terms P2.6e settled on for the tokenizer, and for the same reason: vendoring
only the tests that pass makes a suite green and measures nothing. What the
number is for is not falling.

`#document-fragment` tests parse in a context element, which nome has no entry
point for yet. They are counted and reported separately rather than failed,
because a test that cannot be run is not a test that failed.
