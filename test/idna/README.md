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

## What the gate does not score, and why the number is printed

A row carries the status codes a conformant implementation would raise, and
three things can be true of one:

* **governed by a flag nome sets to false** — VerifyDnsLength, CheckHyphens,
  UseSTD3ASCIIRules. The file's own legend says which codes each flag
  governs, and `extract.py` removes them. Not an error for nome at all.
* **a check nome makes.** Scored: nome must refuse.
* **a check nome has not written** — bidi (RFC 5893), ContextJ (RFC 5892),
  or a leading combining mark. nome will *accept a name it should reject*,
  so the row is **counted and not scored**, and the count prints every run:
  **2088 rows**.

A row whose codes are a mixture is still scored, because the check nome does
make is enough to refuse it — that is 2826 of the 6396.

The direction of the gap is the part worth stating: every missing check is a
**refusal nome does not make**, so what is wrong is that a bad name is
accepted, never that a good one is rejected.

## What is not here yet

**The caller.** `bb urls` counts thirteen rows it refuses for want of IDNA,
and closing them means calling this from `nome.url`'s host parser. That is
not a line of code: `idna-ascii` needs five scratch buffers, the arena
discipline says the scratch is the caller's, and `url/parse` is a public
entry point with **26 call sites** across the four-language identity harness
and the Go host. Threading them is mechanical and wide, and worth doing
deliberately rather than at the end of a long change.

**Bidi, ContextJ and the combining-mark check**, each needing a Unicode
property nome has not generated for this purpose: General_Category=M,
Joining_Type beside it, and Bidi_Class over the whole name rather than the
label. `nome.jntable` and `nome.bctable` already exist for shaping and UAX #9,
so two of the three are a search away rather than a table away.
