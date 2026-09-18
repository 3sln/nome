# Word boundaries

What a word boundary is **for**, in a document engine: `text-align: justify`
needs expansion opportunities and they are between words, `word-break` and
`word-spacing` name them, and `text-transform: capitalize` capitalises the
first letter of each.

UAX #29 defines them with twenty-odd rules over a per-code-point class.

`bb words` exits non-zero on any failure. 10484 checks, of which 1944 are
Unicode's own conformance cases.

## The corpus is Unicode's own, again

`WordBreakTest.txt`, fetched 2026-09-18 alongside the grapheme data (Unicode
18.0.0):

| file | sha256 |
| --- | --- |
| `WordBreakProperty.txt` | `8dbfa17063e11084201f33c3e76d485d3b9166930c71db8e39ed1c9234171aec` |
| `WordBreakTest.txt` | `3dd70c071781276067c680d87303f60434adce7b067bd063194af374edad86a5` |

Every boundary on all 1944 lines, plus the word count each line implies.
**The case count prints every run** and the gate fails below 1900, for the
reason `bb graphemes` gives.

## WB4 is why this is not the grapheme algorithm again

    WB4:  X (Extend | Format | ZWJ)* → X

That is not a break rule. It says every **later** rule sees a stream with
Extend, Format and ZWJ removed — so the rules do not look at the two adjacent
code points, they look at the two adjacent **non-ignorable** ones, and several
look two of those away in either direction.

That is the whole shape of `nome.words`: `wb-before` and `wb-after` skip
ignorables, every rule from WB5 on is written in terms of them, and only WB3,
WB3a, WB3b, WB3c, WB3d and WB4 itself look at raw neighbours.

**Two rules are deliberately before WB4.** WB3c (`ZWJ × Extended_Pictographic`)
must run first, because WB4 would otherwise look straight through the ZWJ and
lose the rule entirely. And WB3a/WB3b must run first because WB4's `X` excludes
Newline, CR and LF — a Format after a newline starts a new word, which is the
one case where an ignorable is not ignored.

## Which rules look how far

| rule | needs |
| --- | --- |
| WB5, WB8, WB9, WB10, WB13, WB7a | the two adjacent non-ignorables |
| WB6, WB7b, WB12 | one **lookahead** past the boundary |
| WB7, WB7c, WB11 | one **lookbehind** before the left character |
| WB15, WB16 | the whole Regional_Indicator run behind the boundary |

A class outside the text reads as `Other`, which is what makes a rule that
looks two away safe at the edges without every rule testing for it.

## Six code points are both `ALetter` and `Extended_Pictographic`

So the class table lists combinations rather than deriving them, the same
discipline `kin/gbtable.kin` uses — WB3c joins a ZWJ to them and WB5 joins them
to letters, and a table that picked one property would lose the other.

## The lookup is per-module, and that is not duplication worth removing

`nome.graphemes` and `nome.words` each have their own `*-class` binary search
over their own range table. They cannot share one: a `defdata` accessor is
**inlined at its call site** rather than emitted as a function, so nothing
outside `nome.wbtable` can be handed the table to search.

What the two do share is the **generator's shape** and the **representation** —
`first, last, class`, stride 3, `Other` as class 0 — which is where the
duplication would actually have cost something. A third table (line breaking,
P3.10) should use the same, and at that point the generators are worth
factoring.

## What a mutation pass says

Sixteen mutations, all caught, none survived — after the two gaps below were
closed:

| mutation | checks lost of 10484 |
| --- | --- |
| WB4 is not applied, so the rules see the raw stream | 319 |
| WB5 does not join two letters | 742 |
| WB7 does not check what precedes the mid-letter | 428 |
| WB6 does not check what follows the mid-letter | 266 |
| WB3c runs after WB4 | 201 |
| WB13a does not join an ExtendNumLet | 179 |
| WB4 looks through a Newline as well | 152 |
| AHLetter forgets Hebrew | 126 |
| MidNumLetQ forgets the single quote | 94 |
| WB11/WB12 look the wrong way | 94 |
| the class table's first range has the wrong class | 73 |
| WB7a joins any letter to a single quote | 61 |
| WB15/WB16 join every RI pair | 16 |
| an ALetter that is a pictograph is not an ALetter | 10 |
| the RI run does not skip ignorables | 2 |
| the binary search misses the last range | 2 |

**Not applying WB4 costs only 319 of 10484**, which is worth reading twice:
the rule that reshapes every later rule is invisible on most lines, because
most conformance lines contain no Extend, Format or ZWJ at all. The rules it
governs — WB5 at 742, WB7 at 428 — cost far more.

## A gap that was already known and still shipped

`bb graphemes` found that its conformance file never reaches the class
table's last range, so a binary search that skipped it passed all 853 lines.
That was fixed there, written up, and recorded as D279 — and then the word
table shipped with exactly the same gap, because the lesson lived in the
grapheme gate's checks rather than anywhere the next table would inherit it.

The mutation pass found it again, one module later. Both ends of both tables
are now checked, and the roadmap carries it as something the *third* table has
to do rather than something to rediscover.

The general point is not about Unicode: **a lesson recorded only as a fix is a
lesson that applies to one file.** What made it recur is that the two gates are
siblings by construction — the second was written from the first — and the
checks that were added *after* the first was written are exactly the ones a
copy does not pick up.

## An equivalent mutant the grapheme table did not have

Inserting a `U+0000 → Other` row at the front of the class table changes
nothing here, because `U+0000` **is** `Other` for word breaking. The identical
mutation on `kin/gbtable.kin` costs 853 checks, because `U+0000` is `Control`
for grapheme breaking.

The same mutation on two tables of the same shape, one equivalent and one
devastating — which is a reminder that a mutation's severity is a fact about
the *data*, not about the code it edits.

## What it does not cover

- **Sentence boundaries**, UAX #29's third segmentation. Nothing in CSS asks
  for them; named so the omission is deliberate.
- **Dictionary-based segmentation.** UAX #29 says explicitly that its rules do
  not find word boundaries in Thai, Lao, Khmer, Chinese or Japanese without a
  dictionary, and it is the *default* segmentation rather than the right one
  for those scripts. Line breaking (P3.10) is where that bites.
- **What a word is for justification.** An expansion opportunity is not
  exactly a word boundary — UAX #29 segments a space as its own word — so
  P3.11 will map these onto opportunities rather than use them directly.
