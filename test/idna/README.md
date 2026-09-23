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

## What is not here yet

The table is vendored and generated; `nome.idna` — the processing that uses
it, and the caller in `nome.url` that closes the thirteen rows `bb urls`
counts — is the next step. `IdnaTestV2.txt` is vendored ahead of it so the
corpus and the table come from one version of Unicode.
