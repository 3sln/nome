# The expansion annotations

nome's own format. SPEC §2.0.1 defines two comments and no web corpus has an
opinion about either, so this is transcribed rather than vendored — weaker
evidence than a standards corpus, and meant to read as such.

```
<!--nome:registry x-card@v3 x-tabs-->     which tag names are defined
<!--nome:expanded {"figure":3}-->         this element has been expanded
```

`bb annot` exits non-zero on any failure. 96 assertions.

## Eight questions, and the first is the one with a rule in it

**The escaping, both ways.** A payload is written verbatim when it legally can
be and base64 behind a `b64:` marker when it cannot. The rule matters more than
it looks, because the choice is **forced by the payload and never free** — two
runs given the same state have to write the same comment, which is what SPEC §7
needs. So each row states the written form *and* whether it was encoded: a rule
that encoded everything would fail here as loudly as one that encoded nothing.

The rows are the closed list of what forces it:

| payload | why |
| --- | --- |
| `a--b` | an HTML comment may not contain `--` |
| `x-` | may not end with `-`, or `-->` reads as `->` and `->` |
| `>y`, `->y` | may not begin with either |
| `b64:z`, `b64:` | **would be decoded by a reader**, and a round trip that changes the payload is not one |

and the near misses that must *not* force it: `a-b`, `b65:z`, `{"a": 1}` with a
space in it, and the empty payload.

**The registry comment**, written from a registry the row registers. A version
token is escaped by the same rule and one addition — no ASCII whitespace —
because it sits in a space-separated list. That is a fact about the container,
not a second rule about payloads, and `x-icon@2024-11` staying verbatim while
`x-icon@2024--11` and `x-icon@2024 11` do not is what says so.

**A document read back.** How many registry comments it carries — two is an
error naming both, so the count is the question rather than "the first one" —
and what the `nome:expanded` on a named element says. One row puts the
annotation *after* another child, which reads as absent: SPEC §2.0.1 says the
first child, and an expander's own output may contain comments that a looser
search would mistake for nome's.

**A registry comment read back**, into a registry and out again — the round
trip is the assertion, because an entry that survives it was read the way it
was written. `X-Card@v3` coming back as `x-card@v3` is the lowercasing, and
`  x-a   x-b ` coming back as `x-a x-b` is the list being a list rather than a
string.

**The decision**, which SPEC §2.0.1 says is "decided by the annotation alone".
Ten rows, and they are the whole of it — the four cases plus the six pairs of
registries that make the staleness rule mean something:

| document recorded | registered now | answer |
| --- | --- | --- |
| — (not annotated) | `x-card@v3` | run |
| — (not annotated) | nothing | untouched |
| `x-card@v3` | `x-card@v3` | skip |
| `x-card@v3` | `x-card@v4` | stale |
| `x-card` (no token) | `x-card` (no token) | skip |
| `x-card` (no token) | `x-card@v1` | **stale** — no token is a token value |
| `x-card@v1` | `x-card` (no token) | **stale** — and so is the other way |
| `x-card@v3` | nothing | skip — nothing to compare against |
| no registry comment at all | `x-card@v3` | stale |

Two of those branches were defeated deliberately and seen red: making a
missing registry comment read as fresh, and making an unregistered tag
re-expand.

**The walk**, which is the fixpoint's: which element it takes next, and which
one *forcing* a named element actually runs. Five rows plus three, and the one
worth pointing at is `shadow before light` — an expanded `<x-tabs>` with an
unexpanded `<x-badge>` inside its shadow root and an unexpanded `<x-card>`
among its light children, where the badge comes first. That row was checked to
fail against a walk that does not enter shadow roots at all.

**Applying an answer**, which is the only section that mutates a tree. Nine
rows, written as `name#shadow[…][children]` so that the edge which is *not* a
child reads as the edge it is. They pin the parts being independent and
optional: a declined shadow root leaves the light children rendering, an
**empty** one attaches a root with no `<slot>` and so renders nothing, and
`absent` and `empty` are different rows because they are different outcomes.

The row worth pointing at is `both parts`, the only one whose answer has a
shadow *and* children. It failed when it was written, and what it found was not
in the expansion code: `build-fragment` required its scratch arenas to arrive
empty, so the second of two parses in a row began with the first one's stack of
open elements and answered `<slot></slot>` with a whole `<head>` and `<body>`
around it.

**The batch**, which is the set a host may prepare at once: every element
waiting that has no waiting ancestor. Four rows — two siblings batch together,
a waiting parent excludes its waiting child, a settled host contributes both
its shadow and its light descendants, and nothing waiting is an empty set.
Checked to fail against a walk that descends into a waiting element.

**The whole fixpoint**, driven the way a host drives it — `xd-next`, run the
expander, `xd-apply`, repeat. **The expander is defined by the document**: an
element's `data-shadow`, `data-children` and `data-state` attributes are its
answer, so the fixture needs no host table and every row is a pure function of
its markup.

Six rows. `an expansion introduces one` is the fixpoint being a fixpoint — the
`<x-badge>` that needs expanding does not exist until the `<x-card>` has been
expanded, and it appears inside a shadow root. `declining still counts` is the
optional shadow root: one expansion, no shadow attached, and the element
annotated anyway. `a cycle is refused` forces an element whose ancestor is
already on the path, and checks both that the driver refuses and that the path
it refuses on is still there to name.

## What it does not cover

The state's **round trip through a serializer**. These assertions read a
comment the parser built and write the data a serializer would emit; nothing
yet writes a document back out, so the two halves are tested against each other
rather than through P2.22.
