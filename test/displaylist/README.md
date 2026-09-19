# The display list

SPEC §2.3's backend contract. `bb displaylist`.

> Paint-order resolution produces a display list — an ordered sequence of
> drawing commands with everything resolved — and **that, not the fragment
> tree**, is what a format writer consumes.

It is an artefact rather than a step inside the PDF writer because it is what
makes a second backend cheap, and it is written **before** the PDF writer so
that the writer answers to it rather than defining it. That ordering is the
roadmap's own instruction and it is the only reason this came before P5.3.

## There is no specification for this

So per SPEC §13.3 it is a written decision, and the decisions are these.

**It is a flat tape of integers, not a tree.** The ordering question was
answered by `nome.paint`; anything left that looks like nesting — clipping —
is a *pair of commands* rather than a container, because a writer that streams
cannot hold a tree and every backend named in SPEC §2.3 streams.

**Every command carries its own length**, immediately after the opcode. A
reader can therefore walk a tape containing commands it does not understand,
which is what lets a display-list-to-display-list pass — SPEC §2.3's
flattening passes — be written against the commands it cares about and copy
the rest through untouched. The gate puts a command from the future on a tape
and checks that everything after it is still reached intact.

**Everything is resolved.** A command names no box, no style and no fragment —
only numbers, and ids for the resources a writer will embed. That is what
"with everything resolved" has to mean if the fragment tree is not to be a
second input.

**The colour space travels with the colour** rather than being set by an
earlier command, because a tape whose meaning depended on what came before it
could not be cut in half — and cutting one in half is exactly what a
display-list-to-display-list pass does.

**A glyph is three cells and not two.** A run is not a line, so each glyph is
placed in both axes; a writer that assumed a shared baseline could not carry
vertical writing or baseline shift.

## Where it meets the rasteriser

A path is rings of points, spelled identically in a fill and in a clip, and
`dl-edges` turns it into the edges `nome.raster` takes — each ring closed by
joining its last point to its first. The closing edge is *not* stored, because
a ring that had to carry it could be given one that did not close. This is the
one place the two modules have to agree, so the gate rasterises what came off
the tape and compares with rasterising the path directly.

## What is not here

Each is its own roadmap item rather than an oversight: stroking (P5.8's
borders are fills of a path until a border style needs otherwise), transforms
(P5.9), filters and masks (P5.10), and the colour *spaces* of P5.7 — a colour
here is an opaque word and a space id, because a display list that hard-coded
sRGB would have to be revisited the first time an ICC profile arrived.

## Fifteen mutations, and a mutually-masking pair

Two guards in `dl-walkable` survive individually and neither may be deleted:

- **a length is a count and counts are not negative**, and
- **a command must advance the cursor**.

A length of −2 puts the next command exactly where this one began. The
negative check refuses it, so removing the progress check changes nothing; and
a length of −1 misaligns the walk onto something that is not an opcode, so
removing the negative check changes nothing either. Remove **both** and the
walk does not terminate — which the gate demonstrates rather than asserts,
because a hang is reported as a hang and never as a catch.

They say different things. One is about the field's meaning; the other is
about termination, and termination should not rest on a test of what a field
means — the next reader to relax that test would inherit a hang rather than a
wrong answer.

The pop-before-push case is worth its line too: a tape that pops and then
pushes ends at a depth of zero, so only looking at the *end* would call it
balanced. The fault is that a writer was asked to restore a state nobody
saved, and that happened in the middle.
