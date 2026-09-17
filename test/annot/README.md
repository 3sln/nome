# The expansion annotations

nome's own format. SPEC §2.0.1 defines two comments and no web corpus has an
opinion about either, so this is transcribed rather than vendored — weaker
evidence than a standards corpus, and meant to read as such.

```
<!--nome:registry x-card@v3 x-tabs-->     which tag names are defined
<!--nome:expanded {"figure":3}-->         this element has been expanded
```

`bb annot` exits non-zero on any failure. 49 assertions.

## Three questions, and the first is the one with a rule in it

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

## What it does not cover

The state's **round trip through a serializer**. These assertions read a
comment the parser built and write the data a serializer would emit; nothing
yet writes a document back out, so the two halves are tested against each other
rather than through P2.22.
