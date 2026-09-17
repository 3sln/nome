# `data:` URL corpus

Two files, both vendored verbatim from WPT's
[`fetch/data-urls/resources/`](https://github.com/web-platform-tests/wpt/tree/master/fetch/data-urls/resources),
BSD-3-Clause (see `test/wpt-html/LICENSE`).

  - **`base64.json`** — 80 rows, `[input, bytes | null]`. The Infra standard's
    *forgiving-base64 decode* on its own.
  - **`data-urls.json`** — 72 rows, `[url, mimeType | null, bytes]`. The Fetch
    standard's *data: URL processor* end to end: a URL in, a **serialized**
    MIME type and a byte sequence out, or a failure.

## Why nome has this

SPEC §5.3's registry dispatches by scheme, and `data:` is the one scheme with
nothing to dispatch to — the bytes are already there. So it is a decoding
rather than a fetch, and it is in kin with the rest of the decoding: an image
inlined in a document is decoded by every target, and a decoder that disagreed
about `W%20A` would produce four different pictures.

    bb dataurl              # everything
    bb dataurl base64 -v    # only matching rows, with failures

**152 of 152.** Nothing excluded.

## What the two corpora catch that prose does not

*Forgiving* is the standard's own word and it means something precise:
whitespace anywhere is ignored, padding is optional, and a trailing `=` is
removed **only when the length says it could be padding** — so `abcd===` is a
failure and `abcd` is three bytes.

The `data:` rows are mostly a MIME type test. They pin that a parameter name is
lower-cased and its value is not (`;CHARSET=X` → `charset=X`), that an empty
value drops the parameter unless it was quoted (`a=` goes, `a=""` stays), that
a value needing quotes gets them back on serialization (`;charset= x` →
`charset=" x"`), that the first of two same-named parameters wins, and that
`;base64` counts only when it is the literal end of the type behind zero or
more *spaces* — `;\tbase64` is not base64 and `; base64` is.

The whole processor runs on a **parsed URL**, which the standard asks for in
those words, and it matters: `data:,X#X` carries one byte and not three, and
`data://test:test/,X` is a failure of the URL parser rather than of this.
