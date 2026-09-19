# WOFF

W3C Recommendation, vendored at `woff1.html`. `bb woff`.

WOFF is not a font format and says so: *"Despite this name, WOFF should be
regarded as a **container format** or 'wrapper' for font data in
already-existing formats rather than an actual font format in its own
right."* So `nome.woff` has one job, and the specification hands the gate its
assertion outright:

> The result of creating a WOFF file and then decoding this to regenerate an
> sfnt font MUST result in a final font that is **bitwise-identical** to the
> well-formed input font.

Not *equivalent*, not *loadable* — identical. Five fonts, 310 KB of WOFF
back into 591 KB of sfnt, byte for byte.

## The corpus is a pair, and neither side is nome's

`kin/scripts/wofffont.py` writes each `.woff` and its `.sfnt` from the **same
fontTools object**, so the relationship between the two belongs to a program
nome had no hand in (D244). The sfnt is written by fontTools rather than
copied from `../fonts`, because saving re-serialises a font and the bytes
that come out are not always the bytes that went in — and what is under test
is the WOFF round trip, not fontTools' fidelity to its input.

Every font comes out with **both kinds of table**. fontTools stores a table
uncompressed when deflating it would not make it smaller, which is what the
specification requires, so `compLength == origLength` means *stored* and
there is nothing else to read it from. A reader that always inflated, or
never did, fails on every case rather than on none. One font carries a
metadata block and a private block, because their offsets and lengths are
checked against every other range in the file and a font with neither never
exercises that.

## The directory is in tag order and the tables are not

This is the one thing in the format that a careful reading gets wrong, and
the bitwise test is what catches it. The specification says both halves in
different places:

> WOFF-producing tools MUST produce a table directory with entries in
> **ascending tag value order**. User agents MUST likewise assure that the
> sfnt table directory is recreated in ascending tag order …

> The ordering of the **font tables themselves is independent** of the order
> of directory entries … Font tables in WOFF files MUST be stored in the same
> order as the well-formed input font. The table order is **implied by offset
> values** in the table directory.

So the sfnt directory is sorted by tag and the sfnt *body* is sorted by the
WOFF's offsets, and in a real font those are not the same order — sfnt tools
lay tables out in a recommended order that has nothing to do with the
alphabet. Laying the body out in directory order produces a font that loads
perfectly and is not the input font. Nothing short of a byte comparison
notices. (D371.)

## Three fields that are computed rather than read

`searchRange`, `entrySelector` and `rangeShift` exist to help a binary search
of the sfnt directory, and WOFF drops them because they follow from the table
count: *"user agents that decode WOFF files back to an sfnt structure MUST
therefore compute the correct values"*. They are checked against the
OpenType definitions for every table count from 1 to 300, not against
whatever the corpus happens to hold.

## The metadata is not parsed

§7's extended metadata is XML with a schema, and the specification puts it
outside the font entirely: *"the presence (or absence) and content of the
metadata block MUST NOT affect font loading or rendering behavior"*, and *"a
conforming user agent MUST ignore an invalid metadata block, as if the block
were not present"*. A block that cannot change the answer and may be ignored
when wrong is a block nome does not read.

Its **offset and length** are another matter and are checked like every other
range, because a metadata block that overlaps a font table makes the *file*
invalid rather than the metadata.

## Every byte belongs to exactly one range

The specification has two rules that are really one question:

> The file MUST also be rejected as invalid if the offsets and lengths of any
> data blocks or font tables indicate **overlapping byte ranges** of the file,
> or ranges that would extend beyond the end of the file.

> There MUST NOT be any **extraneous data** between the data blocks or font
> data tables indicated by the WOFF header and table directory, or beyond the
> last such block or table.

A gap and an overlap are the two ways a byte can fail to belong to exactly
one range, so `wo-account` answers both at once: walk the ranges in order of
their starts, and each must begin exactly where the previous one ended, at
the 4-byte boundary the padding rules put it on.

## And nothing may be read out of an arena

Eleven MUST-rejects are each provoked by **damaging a file that works**, so
the fault under test is the only difference between two runs. Beyond that,
two sweeps that are not aimed at any rule: the module's own 180-byte probe
sample is cut at every one of its lengths, and every single byte of it is
flipped, and neither may make the reader step outside an arena. A hostile
font is the ordinary case for this module, not the exotic one.

## What is not here

**WOFF2** — a different container with a Brotli-compressed body and a
reversible transform on `glyf` and `loca`. SPEC §5.2 keeps Brotli *decoding*
as a host port (nome decodes it and never encodes it, so the determinism
argument that moved DEFLATE into kin does not apply), and the transform is
pure table manipulation and belongs in kin. Neither is written yet.
