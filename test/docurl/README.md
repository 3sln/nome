# The document's base URL

SPEC §5.3 rule 3: a relative URL resolves against the config's base URL,
**overridden by `<base href>`**. The config's half was written with P2.2; this
is the override, which was left until there was a parsed document to look in.

```json
{ "name": "a relative base href resolves against the config's",
  "html": "<html><head><base href=\"sub/\"></head><body>t</body></html>",
  "config": "org://a/b/index.html",
  "want": "org://a/b/sub/" }
```

`bb docurl` exits non-zero on any failure. 12 cases.

**The URL parser is not under test here.** `bb urls` stands over it with the
WHATWG suite, 5000-odd vendored rows. What this stands over is *which* element
the base comes from, what happens when there is not one, and that a
`<base href>` resolves against the config's base rather than against itself.
The answer is printed **serialized**, so a row reads as a URL and not as a
record offset.

## Which element

| case | what it says |
| --- | --- |
| `no base element keeps the config's` | the fallback |
| `the first base with an href wins` | not the last |
| `a base with no href does not count and does not block` | `<base target=_blank>` sets no base *and* does not stop a later one |
| `a base in the body still counts` | tree order, not "in the head" |

Those two middle rows are the halves of HTML's actual sentence — the first
`<base>` element *that has an `href` attribute* — and they are separately
load-bearing. Making the last one win turns six rows red; making a
hrefless `<base>` count turns one.

**Shadow trees are not searched.** A `<base>` inside a component's shadow root
is not the document's base: the element is in a different tree, and HTML's rule
is about the document. That is also why this walk is not `expand`'s, which
crosses boundaries on purpose.

## What it resolves against

`a relative base href resolves against the config's` is the part that reads
oddly and is right: `<base href="sub/">` in a document at
`org://a/b/index.html` gives `org://a/b/sub/`. The document's own URL is the
fallback base, and it is the one thing a `<base>` cannot itself be relative to.

`an empty base href is the document's own url`, `a base href with a query and
fragment`, `a dot segment in a base href` and `a base href on an http config`
are there because the resolution goes through the URL standard rather than
through string concatenation, and each of those is a place concatenation gives
a different answer.

## The row that was hard to reach

`a base href that does not parse is ignored` was first written with
`href="::::"` and failed — because `::::` is a perfectly legal relative *path*.
Once there is a base, almost any string parses. A malformed host is one of the
few things that actually fails, so the row uses `org://[`.

That is worth saying plainly: this branch is nearly unreachable in practice,
and the row has to work to reach it. HTML says an unparsable `<base href>` is
ignored, and the reason to keep the branch is what the failure would otherwise
be — one bad attribute turning *every* URL in the document wrong, which is not
a failure a print engine may have.

## What it does not cover

- **`<base target>`**, which is about link targeting and has no meaning in a
  print engine.
- **Where the config's base comes from**, which is P2.23's host layer.
- **Anything actually resolving against the answer.** This produces the base;
  the fetch that uses it is the rest of P2.20.
