# Does every generated Unicode table reach both its ends?

    bb tableends

`bb tables` asks whether a generated table is what its **source data** says.
This asks whether the **search over it** can reach what is there.

No corpus: the gate finds every module under `gen/go` exposing a `Selfcheck`
and calls it. The list is derived, not kept (D487), so a table generated
tomorrow is checked without anyone remembering to check it.

## Why it exists

D282, in full. The range-end gap was found in the grapheme search by a
mutation pass, fixed there, and written up — and then **shipped again in the
word search**, because the two gates are siblings by construction and the
checks added after the first was written are exactly the ones a copy does not
pick up.

The roadmap carried it as "something the third table must do rather than
something to rediscover". That is a lesson living in prose. This is the same
lesson living where a new table cannot avoid it.

## The two checks

Both are about the **ends**, which is what a borrowed conformance corpus never
reaches:

- **Both ends of the range table are reachable.** `GraphemeBreakTest.txt` is
  853 lines written by the people who wrote UAX #29, and none of them reaches
  the table's last range — so a binary search that skipped it passed every one.
- **A code point outside Unicode answers the default.** Class 0 is the
  default because a code point with no entry needs none; past U+10FFFF the
  search must answer it rather than running off the end.

## The search is generated beside the table

Which is what made the checks possible to share at all. D281 records that a
`defdata` accessor is inlined at its call site, so nothing **outside** the
table module can be handed the table to search — and concluded that the lookup
must be per-consumer. That conclusion does not follow. The search does not
have to travel to the table: it can be **emitted beside it**, where the
accessor is already in scope.

So `kin/scripts/ucd.py` emits `<prefix>-class-of` into each table, and
`nome.graphemes`, `nome.words` and `nome.bidi` call it instead of each
carrying its own copy of the same fifteen lines. One template, one
instantiation per table, and a bug fixed once.

Verified by mutating the generator: a search that cannot reach the last range,
and one that runs off the end past U+10FFFF, both make this gate fail — and
both are the gaps D282 records.
