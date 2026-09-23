# IDNA

UTS #46's mapping table, vendored from Unicode. `kin/idnatable.kin` is
generated from it by `kin/scripts/idnatable.py` and `bb tables` regenerates
and diffs it on every run, so a hand edit would not survive.

Unicode 18.0.0 — the same version `test/normalize` vendors, which matters
because UTS #46 normalises with NFC and the two tables have to be describing
the same Unicode.

| file | sha256 |
| --- | --- |
| `IdnaMappingTable.txt` | `a03b1eb38032268c696406a83f0972d6a815acd2c8d4151d42ec0fda70ffced1` |
| `IdnaTestV2.txt` | `0236b75c5b20dfd857b3b5cf75509887959d6ab00d6c7bda9b7dc3df518c1fde` |

## What the table is

Every code point gets one of five statuses, and two of them carry a
replacement of up to eighteen code points:

| status | what happens |
| --- | --- |
| `valid` | it stands |
| `ignored` | it is **deleted**, which is not the same as invalid |
| `mapped` | it becomes the code points in the pool |
| `deviation` | mapped under transitional processing, valid under the non-transitional processing the URL Standard asks for |
| `disallowed` | the name is in error |

`deviation` is the whole of what `faß.de` is about: transitional processing
maps `ß` to `ss` and gives `fass.de`, and non-transitional leaves it alone and
gives `xn--fa-hia.de`. The URL Standard asks for non-transitional, so nome
treats a deviation as valid — and keeps the mapping in the table anyway,
because the difference is a fact about the code point and not about nome.

## Valid is the default and its rows are not emitted

1335 of the 8310 merged ranges say `valid` with no mapping, and they are left
out: a code point with no row needs none. That makes the absence *mean*
something — what is in the table is what UTS #46 has something to say about —
and it is the same bargain `ucd.py` makes with class 0.

The generator checks that the source covers **every** code point before it
drops anything. A gap would read as `valid`, and a code point UTS #46
disallows would sail through the host parser.

## The processing

`kin/idna.kin`, `bb idna` — **4308 of 4308** against Unicode's own
`IdnaTestV2.txt`, `toAsciiN` only, which is the non-transitional toASCII the
URL Standard's *domain to ASCII* asks for.

Four steps, and the order is the whole of the first three:

1. **Map** every code point by the table — delete the ignored, replace the
   mapped, refuse the disallowed.
2. **Normalise**, NFC.
3. **Split** on U+002E, **after** the mapping and not before. That is why
   `www.foo。bar.com` has four labels: U+3002 IDEOGRAPHIC FULL STOP is
   *mapped to a full stop*, and a splitter that ran first would see three.
4. Convert and validate each label, then punycode the ones that need it.

**An `xn--` label is decoded and then re-encoded**, which is how a
non-canonical one is caught without a rule of its own: a label that decodes
to something which would encode differently comes back different.

Two of §4.1's criteria apply only to a decoded label, and both were missing
from the first draft — the gate found them and named them:

* **V1, the label must be NFC.** `xn--u-ccb` decodes to a sequence NFC would
  compose. Everything that did not come through punycode is already NFC from
  step 2, so a decoded label is the only kind that can fail it — and a name
  that can be spelled two ways is a name two resolvers can disagree about.
* **V4, the converted label must not itself begin `xn--`**, which applies
  *because* CheckHyphens is false. `xn--xn---epa` is an ACE label whose
  payload is another ACE label.

## The three context-sensitive criteria

§4.1's V6, V8 and V9 each need a Unicode property beyond the mapping table,
and all three are **refusals**: without them a bad name is accepted, never a
good one rejected. That is why they could be deferred at all — and why the
2088 rows they cost were counted rather than hidden.

* **V6, a label must not begin with a combining mark.** The property is
  General_Category = Mn, Mc or Me, and it **rides in the IDNA table** rather
  than in one of its own: a second table means a second binary search for
  every code point, and two searches for one code point are two chances to
  land in different rows. A *valid* code point that is a mark therefore keeps
  its row, so the absence still means something — it just means *valid and
  not a mark*.
* **V8, ContextJ.** A zero width joiner or non-joiner is not a character a
  name may simply contain: both are invisible, so a name that could hold one
  anywhere could hold two spellings of one word. RFC 5892 allows them exactly
  where a script needs them — after a virama, and for the non-joiner also
  between two letters that would otherwise join. The spec writes the second
  rule as a regular expression and kin has none, so it is a walk: skip the
  transparent characters and look at what is left, which is what the regex
  says.
* **V9, bidi.** RFC 5893's six rules, and the trap is in *when* they apply.

### `xn--4db` is a Hebrew word that looks like ASCII

A bidi domain name is one containing any right-to-left character, and the
rules then apply to **every** label in it — including the plain ASCII ones. So
the question has to be asked of the **decoded** labels, which is exactly what
an ACE label hides: `xn--4db` is all ASCII and is Hebrew.

`0a.xn--4db` is the row that says so. `0a` begins with a digit, which rule 1
refuses, and **only the other label makes that a refusal**. Judging bidi-ness
on what is written passed 197 rows that should have failed.

So every ACE label is decoded twice — once to ask the question, once to
validate. The alternative is keeping every decoded label alive at once, which
is a buffer per label and a bound on how many a name may have.

## What the gate does not score, and why the number is printed

A row carries the status codes a conformant implementation would raise, and
three things can be true of one:

* **governed by a flag nome sets to false** — VerifyDnsLength, CheckHyphens,
  UseSTD3ASCIIRules. The file's own legend says which codes each flag
  governs, and `extract.py` removes them. Not an error for nome at all.
* **a check nome makes.** Scored: nome must refuse.
* **input nome cannot represent.** An unpaired surrogate is not a code point,
  and a row carrying one is a row about a string this engine's own types will
  not hold. **13 rows**, and the count prints every run.

Bidi, ContextJ and the combining mark were in that third list and are not any
more: **6383 of 6383**.

## What is not here yet

**The caller.** `bb urls` counts thirteen rows it refuses for want of IDNA,
and closing them means calling this from `nome.url`'s host parser. That is
not a line of code: `idna-ascii` needs five scratch buffers, the arena
discipline says the scratch is the caller's, and `url/parse` is a public
entry point with **26 call sites** across the four-language identity harness
and the Go host. Threading them is mechanical and wide, and worth doing
deliberately rather than at the end of a long change.

Nothing, for UTS #46 itself. The 13 unpaired-surrogate rows are about input
nome has no way to hold, not about processing it has not written.

`nome.jntable` gained a **generated search** on the way — `nome.shape` had
written that search by hand, byte for byte the one `ucd.py` emits for every
other table, and `nome.idna` wanting the same property is what made the
second copy imminent. D282 is the rule; this is the third time it has been
the right call.
