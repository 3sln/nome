# CSS parsing corpus

Six files from
[servo/rust-cssparser](https://github.com/servo/rust-cssparser/tree/main/src/css-parsing-tests)
(originally Simon Sapin's `css-parsing-tests`), **CC0 / public domain** — see
`LICENSE`. `README.rst` is the upstream format description.

Three of them are exercised: `component_value_list`, `declaration_list` and
`rule_list`. The `one_*` files are single-value entry points and the colour
files belong to value parsing (P2.11), so they are vendored but not yet run.

## What the harness does, and why

The corpus is a **tree of component values with decoded values** —
`["ident", "red--"]`, `["number", "42", 42, "integer"]`. nome's parser emits a
nested event stream over token **indices**, and its tokens span their source.
So the harness rebuilds the tree from the events and decodes each token's
value.

**The decoding is not a concession.** A CSS value cannot be a span — an escape
is more bytes than the character it denotes — so building strings is the
consumer's work by construction, and this harness is a consumer. What it must
not do is anything *structural*: every nesting decision comes from the event
stream.

Two normalisations, both stated:

  - **A number's representation is dropped from the comparison.** The spec says
    a number token's representation is the source text, and nome's is. This
    corpus records cssparser's own serialisation instead — `.67` as `"0.67"`,
    `12e2` as `"1200.0"` — which is a rendering choice of the reference
    implementation, not a fact about the token. The numeric value and the
    integer flag *are* compared, and those are what a cascade asks for.
  - **A trailing backslash decodes differently in a name and in a string**:
    U+FFFD in a name, nothing in a string. That is the spec treating the two
    recoveries differently, not an inconsistency here.

## Running it

    bb cssparse                        # everything
    bb cssparse declaration_list       # one file
    bb cssparse declaration_list -v    # and the first few failures

**61 of 61, and a gate**, with 8 excluded — `exclusions.txt`, and each entry
names what puts it out of scope. Three kinds: the corpus predates a spec change
(the `~=` family were *tokens* in the 2013 draft and are not now), it encodes a
choice of the reference implementation rather than the spec (`@charset`; an
unmatched closer, which CSS Syntax makes a preserved token and `cssparser`
calls an error), or it depends on `cssparser`'s own handling of the C1 range.

The count prints on every run. An exclusion that said "this one is hard" would
make the suite agree with the implementation, which is the thing this file
argues against.
