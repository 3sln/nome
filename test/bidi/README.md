# The Unicode Bidirectional Algorithm

UAX #9. The largest algorithm in nome, and the one with the most conformance
data behind it.

`bb bidi` exits non-zero on any failure. **4,043,829 assertions.** 1,815,603
of them are Unicode's own conformance data — 770,241 cases from `BidiTest.txt`
and 91,707 from `BidiCharacterTest.txt` — and the rest are the two tables,
held against the UCD files they were generated from for every one of the
1,114,112 code points.

Unicode 18.0.0, fetched 2026-09-18:

| file | sha256 |
| --- | --- |
| `BidiBrackets.txt` | `4b3b62e4a14b84ee752808c810c602534921c09a4a1bf78cfbee566d66c125b3` |
| `BidiMirroring.txt` | `cd54810ebf52f0e61a730c8b9cb25975de6c85f6d788a559b416afd548923fd6` (fetched 2026-11-28, D-row of B16) |
| `BidiCharacterTest.txt` | `045b24d2c8ab066951bd32fe8c6b4de34647f72b5b1c7df0265f24ab53573e01` |
| `BidiTest.txt` | `9af2f882a4ab50912e388f069a673b94eacd82fa6d07d20a3ff7f3c759e905aa` |
| `DerivedBidiClass.txt` | `d9e23222522551348ea1ccfbb4f62efbf98982afb95840f8959c08ed992c5607` |

## Two conformance files, and neither subsumes the other

| | tests |
| --- | --- |
| `BidiTest.txt` | sequences of **class names** with a bitset of paragraph directions. Covers class combinations no real text contains — and cannot reach N0, because brackets are code points |
| `BidiCharacterTest.txt` | actual **code points** with an explicit direction. Covers the class table, which the first file never touches, and N0 |

Running only the first would have left N0 entirely unimplemented and the class
table entirely unchecked. That is not hypothetical: N0 *was* unimplemented when
the first file reached every one of its cases.

## Six phases, in order, each reading what the last wrote

| | |
| --- | --- |
| P2, P3 | the paragraph's embedding level, from its first strong type |
| X1–X10 | explicit levels and overrides, over a directional status stack |
| W1–W7 | weak types, left to right within a sequence |
| N0–N2 | brackets, then neutrals |
| I1, I2 | implicit levels |
| L1, L2 | levels lowered at the ends, then the reorder |

**Everything after X runs inside an isolating run sequence**, not over the
paragraph. That is the structural fact a reader most often misses: a sequence
is a chain of level runs linked through matching isolate initiators and PDIs,
and W, N and I each see one sequence with its own sos and eos.

## Removed is not deleted

X9 removes the embedding initiators, the overrides, the PDFs and the BNs. UAX
#9 offers two ways to satisfy it, and nome takes the second: the characters
**stay in the arrays and are treated as BN**, so every index a caller holds
still means the same character. Deleting them would renumber the text, and both
conformance files report levels per *original* index.

That choice has consequences the spec spells out in §5.2, and three of the five
bugs below were failures to honour them.

## What the conformance files found

Five bugs, and the shape of each is worth keeping.

### The sequence walk read the array it was writing

`bd-implicit` raises levels; the loop that finds sequences walked the same
array. A character whose level went up started a *new* level run and was
processed a second time, raising it again — `L AN` came out `(0, 4)` instead of
`(0, 2)`. **62,682 assertions** objected.

The sequences are found against a snapshot of the explicit levels now.

### The override was applied to the formatting characters

X2–X5 say nothing about resetting the type of an LRE or RLO, and X6 — which
does reset types — excludes them explicitly. Applying it anyway turned an `RLE`
inside an `RLO` into an `R`, after which X9 no longer recognised it as removed:
`eos` then read its level instead of skipping it. **154 assertions.**

The isolate initiators are the other way round — X5a/X5b/X5c say in as many
words to reset an RLI or LRI when the override is not neutral.

### A removed character took the stack's level, not the preceding one

§5.2's rule for this approach. `R LRE PDF NSM` put the PDF at level 2 between
two characters at level 0, which **split a level run**: the NSM became its own
sequence, W1 found no preceding character and took sos instead of the R.

The levels of removed characters are never reported — which is exactly why
getting them wrong is invisible until it moves a boundary.

### The ends of a sequence included removed characters

`R RLI BN CS`: the sequence ends on the BN, so X10's exception for a sequence
ending in an isolate initiator with no matching PDI never fired, `eos` came out
R instead of the paragraph direction, and the RLI resolved to level 1 instead
of 0.

### N0 resolved pairs in closing order

`a ( ( b ) ⚀ א )` at an RTL paragraph level. The outer pair contains a strong
R and resolves to R; the inner pair then sees that R as its preceding context
and resolves to R too. Resolving the inner pair first — which is what happens
if you act when a closer arrives — makes its context the plain `a` and it comes
out L.

UAX #9 says "in the logical order of the opening brackets", and it means it. So
BD16 records pairs and N0 sorts them before resolving.

Its NSM note has the same shape: "immediately follow" skips the characters X9
removed, because to UAX #9 they are not there — a ZWJ between a closing bracket
and a combining mark does not separate them.

## Canonical equivalence, folded into the table

BD16 matches brackets that are canonically equivalent, and exactly one pair in
Unicode needs it: U+2329/U+232A and U+3008/U+3009 decompose to each other.
Rather than carry a normaliser into the bidi algorithm for one pair, both
spellings map onto one in `kin/bptable.kin` — so the matching stays an integer
comparison.

## The `@missing` lines are load-bearing and they are comments

Most UCD files default everything unlisted to one value.
`DerivedBidiClass.txt` defaults it **by block** — an unassigned code point in
the Hebrew range is `R` and one in an Arabic range is `AL`, not `L` — and says
so in twenty-four `# @missing:` lines that an ordinary parser throws away with
the rest of the comments.

The generator reads them first and refuses to run if it finds fewer than
twenty, because a table without them gives every unassigned code point in those
blocks the wrong direction, which no test using assigned characters can see.

## The tables are not covered by either conformance file

`BidiTest.txt` names classes directly and never looks a code point up at all.
`BidiCharacterTest.txt` is real text, which touches a few thousand of the
1114112 code points. So a table can be truncated, shifted by a row or missing a
range everywhere the corpus does not look — which is most of Unicode — and two
mutations proved it: a bogus row prepended to `kin/bctable.kin` or
`kin/bptable.kin` survived the whole million and a half assertions.

`kin/scripts/bidi.go` now checks both tables against the UCD files they were
generated from, **for every code point**: the Bidi_Class of all 1114112, and
the kind, fold and pair of all 1114112 against the 130 entries of
`BidiBrackets.txt`. That parse is deliberately a second, independent one rather
than a call into the generator — the generators are Python and the harness is
Go, so a mistake has to be made twice in two languages to pass. The gate is
4043829 assertions.

## Twenty-two mutations, one survivor

Each mutation is a single edit to `kin/bidi.kin`, `kin/bctable.kin` or
`kin/bptable.kin`, run against both conformance files; the source is restored
and compared byte for byte afterwards.

| # | mutation | |
|---|---|---|
| M1 | P2 does not skip an isolate's contents | caught |
| M2 | P3 makes `AL` a left-to-right paragraph | caught |
| M3 | an embedding takes the next odd level | caught |
| M4 | the depth limit is not enforced | caught |
| M5 | a removed character takes the stack level, not the preceding one | caught |
| M6 | the override is applied to the embedding characters too | caught |
| M7 | W1 does not turn an NSM after a PDI or an isolate into `ON` | **survives** |
| M8 | W2 does not look back for an `AL` | caught |
| M9 | W7 looks for an `R` rather than an `L` | caught |
| M10 | W5 looks at the next character rather than past the ET run | caught |
| M11 | N1 does not treat a number as `R` | caught |
| M12 | N2 takes the opposite of the embedding direction | caught |
| M13 | I1 raises a number by one rather than two | caught |
| M14 | L1 does not reset the trailing run | caught |
| M15 | L1 works on the resolved types rather than the original ones | caught |
| M16 | L2 reverses down to level 0 rather than the lowest odd level | caught |
| M17 | N0 resolves pairs in closing order | caught |
| M18 | N0 ignores what precedes the opening bracket | caught |
| M19 | the bracket stack has no depth limit | caught |
| M20 | a bogus row at the head of the class table | caught |
| M21 | a bogus row at the head of the bracket table | caught |
| M22 | `NI` leaves out the isolate formatting characters | caught |

Two of these started as survivors and were resolved rather than excused.

**M10 was dead code.** W5 converted the whole ET run at once; the mutation cut
it to the character it started at and nothing moved. W5's caller walks every
position left to right, so each ET of a run arrives with the same run end and
the same character past it, and once the first has become an `EN` the next
one's preceding character is an `EN`. The inner loop could not change an
answer, so it is gone — and the mutation was retargeted at the part that is
live, the forward scan that finds the far end of the run. `ET ET EN` makes both
ETs numbers, and looking only at the next character breaks it.

**M20 and M21 were a gap**, and the table check above is what closed it.

**M7 is an equivalent mutant, twice over.** Its initiator half is unreachable:
BD13 puts an isolate initiator either last in its isolating run sequence or
immediately before its matching PDI, so no NSM ever follows an initiator within
a sequence — made to write a strong `R` instead, it moved nothing. Its PDI half
is invisible for a different reason: `ON` and `PDI` are both `NI`, and after W1
nothing distinguishes the members of that set, so an NSM left holding `PDI`
resolves exactly as one holding `ON`. That is an invariant rather than an
excuse, and M22 tests it — drop the isolates from `NI` and the conformance
files object at once.

The rule is implemented anyway. The resolved types are an output in their own
right, and a shaper reading them should see what UAX #9 describes rather than
what N1 happens not to mind.

## What it does not cover

- **L3**, which combines marks with their base characters for display. It is
  explicitly optional in UAX #9 and belongs with shaping.
- **L4**, mirroring — `(` drawn as `)` at an odd level. That is a glyph
  choice, so it belongs with the shaper and needs `Bidi_Mirroring_Glyph`.
- **Paragraph splitting.** P1 divides text into paragraphs at B characters;
  `bd-resolve` takes one paragraph and X8 resets at a B within it. Whoever
  splits the text owns P1.
- **The higher-level protocols** UAX #9 allows in place of P2/P3 — CSS
  `direction` and `unicode-bidi` supply the paragraph level for a document,
  which is what `nome.blocklayout` will pass in rather than inferring.
