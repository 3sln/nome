# CSS tokenizer corpus

185 cases, vendored from
[romainmenke/css-tokenizer-tests](https://github.com/romainmenke/css-tokenizer-tests)
at `main`, MIT licensed (`"license": "MIT"` in its `package.json`; the
repository ships no `LICENSE` file, so this is the citation).
`UPSTREAM-README.md` is its own README, kept for the format description.

## Why this one

WPT's `css/css-syntax/` is browser-driven `.html` asserting through
`CSSStyleSheet`, so there is nothing there to vendor for a tokenizer. This
corpus is a third party's, written against CSS Syntax Level 3, and its
expectations carry **`startIndex` and `endIndex`** — offsets, not just text.

That is the reason it fits: nome's tokens are `kind start span` triples
pointing into the input, for the same reason the HTML tokenizer's are, and a
corpus that records offsets compares against the thing nome actually produces
rather than against a rendering of it.

## Running it

**185 of 185, and a gate** — it exits non-zero on any failure, on the terms
`test/html5lib/README.md` sets out. It was not a gate while it was not green.

    bb csstokens             # everything
    bb csstokens url         # only cases whose path contains that
    bb csstokens url -v      # and the first few failures

Each case is a directory holding `source.css` and `tokens.json`.
