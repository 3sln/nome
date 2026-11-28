# CFF

The Compact Font Format (Adobe TN 5176) and the Type 2 Charstring Format
(TN 5177). `bb cff`.

`nome.outline` reads `glyf`, which stores a glyph as **points**. This reads
`CFF `, which stores a glyph as a **program**.

The difference is not cosmetic. A `glyf` glyph is data, and the only way to
get it wrong is to read it wrong. A charstring is executed: it has an operand
stack, it calls subroutines in two different INDEXes with two different
biases, it carries its glyph's advance width as an optional extra number in
front of the first operator with no flag to say it is there, and it says how
many hints it has in a place that changes how many bytes the next operator
occupies. Every one of those is a way to end up at the wrong byte and keep
going.

396 glyphs (16 refused) and 6,412 segments across three fonts (B16 added the CID-keyed
`NotoSansCJKjpEmphasis.otf`, whose local Subrs and widths are its Font
DICTs', chosen per glyph by FDSelect), every coordinate agreeing
with fontTools.

## The width is the trap

> If the charstring has a width other than `defaultWidthX`, it must be
> specified as the **first number in the charstring**, and encoded as the
> difference from `nominalWidthX`.

There is no flag. A reader has to notice that the first stack-clearing
operator has **one more argument than it takes** — and only the first, which
is why `nome.cff` settles the question once, before any operator runs, rather
than in the ten places that could otherwise ask it. A reader that misses it
treats the width as a coordinate and draws every such glyph in the wrong
place.

The gate checks the width against **`hmtx`**, which is a different table
filled in by a different part of the font. The two agreeing is the thing
worth knowing.

## The hint mask is sized by what came before it

`hintmask` is followed by one bit per stem hint, rounded up to a byte, so a
reader that miscounted the stems reads the wrong number of mask bytes and
resumes execution in the middle of a number. And the count is not only what
was declared:

> If `hstem` and `vstem` hints are both declared at the beginning of a
> charstring, and this sequence is followed directly by the `hintmask` or
> `cntrmask` operators, the `vstem` hint operator **need not be included**.

So the operands still on the stack when `hintmask` arrives are stems nobody
spelled. `Operators.otf` carries a glyph with four declared stems and five
implicit ones — nine in all, so the mask is two bytes and a reader that
ignored the pending operands would read one.

## `Operators.otf` is not a real font, and that is the point

`SubsetLatinCFF.otf` is `SubsetLatin.ttf`'s outlines converted into a CFF
container (a quadratic curve is exactly a cubic; the conversion the other way
round is the lossy one). Like most CFFs a tool writes, it uses about half the
charstring language: fourteen operators, no subroutines, no hints, no flex.
The other half had no corpus (D373).

So `kin/scripts/cffops.py` writes a font as **charstrings rather than
outlines**. Each glyph is a program chosen to reach one corner of TN 5177 —
the leading odd number of `hhcurveto` with more than one curve after it, the
trailing fifth of `hvcurveto`, a subroutine that ends without `return`, a
local subroutine called beside a global one, a width in front of a stem
operator rather than a moveto — and fontTools then runs it and says what it
drew. The shapes are nonsense. Nothing here has to look like a letter; it has
to exercise an operator and be reproducible.

## What it refuses, and why that is an answer

* **`seac`** — `endchar` with four operands, which builds an accented glyph
  out of two StandardEncoding codes. Deprecated, and it needs an encoding
  table this module does not read.
* **A 16.16 operand** — a fraction, and SPEC §7 has no room for one.

Both are legal Type 2, so refusing them is a decision and the corpus records
it as one, in a `refuses` row.

## Two things the corpus cannot settle

* **Taking the width twice.** A charstring whose first stack-clearing
  operator carries a width and whose *second* has a spare argument too is
  malformed; TN 5177 says nothing about it and implementations differ —
  fontTools reads the first two arguments of that second `rmoveto` and
  `nome.cff` reads the last two. A corpus whose authority is another
  implementation cannot settle undefined behaviour, so the guard against
  taking a width twice is recorded as unreachable rather than tested against
  a coin toss. (D375.)
* Nothing else. Every other survivor of the first mutation pass was a gap in
  the corpus, and the operator font closed it.

## The primitives are checked against the specification directly

No font in the corpus contains every form an INDEX or a DICT can take — an
empty INDEX, two-byte offsets, all five DICT operand encodings — so those are
checked against hand-built bytes. They are transcriptions of TN 5176, the
same kind of expected answer as RFC 1951's length tables, and not a second
opinion from nome.

---

# And the same font with fewer glyphs in it

`kin/cffsubset.kin`, `bb cffsubset` — two fonts, **56 of 56**, five
mutations and none surviving.

`nome.fontsubset` does this for `glyf` and `loca`. A CFF is a different
container, and the difference is not the outlines: almost everything in a
CFF is found by an **offset written inside it**, so removing one byte from
the middle moves everything after it and invalidates every number that
pointed past it. `glyf` has one index and a CFF has six structures that name
each other.

## The rule is D387's rule, and that is the whole design

Glyph ids are not renumbered, so a dropped glyph is **emptied**. In a CFF
that buys more than it does in `glyf`:

* The CharStrings INDEX keeps its count, so **`charset` stays valid byte for
  byte** — it maps glyph id to name or CID, and a subsetter that renumbered
  would have to rewrite it and answer §9.7.4.2's CID-keyed charset question
  first.
* **Every subroutine is kept**, so no charstring is rewritten. A charstring
  calls a subr by a *biased* number and the bias is a function of how many
  subrs there are, so dropping one renumbers every call in the font. The
  bytes of a kept glyph here are the bytes it had.
* **And therefore there is no closure.** `nome.fontsubset` has one because a
  composite glyph names its components; the CFF equivalent is `seac` —
  `endchar` with four arguments — and `nome.cff` refuses to run it. A font
  whose kept glyphs are all readable is a font with nothing to close over.

What is saved is the charstrings, which is what a font weighs.

## One pass, because every offset is five bytes

A DICT operand has five widths and the narrow ones are what a font uses — so
an offset written in the shortest form changes the size of the DICT, which
moves everything the DICT points at, which changes the offset. Writing every
offset as §4's operand 29, *a 32-bit two's-complement integer*, takes the
fixpoint out: the Top DICT's length is known before any offset in it is, so
the layout is computed once and written once.

A dropped glyph is **one byte, 14** — `endchar`. Not zero bytes: §4.8's
offsets may be equal, but a reader that met an empty charstring would be
reading a program with no `endchar`, which is the one thing TN 5177 says a
charstring must have.

## Two claims, and they fail differently

* **A CFF reader in the harness** walks the output — header, the four
  INDEXes, the Top DICT, the charset, the CharStrings — and checks that every
  offset lands exactly on the structure it names, that the four INDEXes are
  the original's byte for byte, and that every Top DICT entry which is *not*
  an offset still has the value it had. It shares no code with nome.
* **And `nome.cff` draws every kept glyph out of the subset**, against the
  same glyph drawn out of the original, to the coordinate. `bb cff` has
  already compared the original against fontTools, so the subset's glyph 36
  is fontTools' glyph 36 — transitively, and without fontTools being
  installed.

A dropped glyph must draw *nothing*, which is what an `endchar` and no
operands mean.

## Three refusals, and two of the fonts are built here

A CID-keyed CFF keeps its Private DICTs in an FDArray, one per group of
glyphs, and this moves one; a font with a custom `Encoding` carries a table
this does not measure. Both answer a status rather than a file, which is the
choice `nome.cff` makes about `seac`.

**No font in the corpus is either**, so both are built in the harness out of
a name, a Top DICT holding the operator in question, and two empty INDEXes.
A branch nothing reaches is a branch that says whatever it likes — and the
pair beside them matters as much: an `Encoding` of **0 or 1** names one of
the two built-in encodings and is not an offset, so a font that says `0` is a
font this writes. The refusal has to be about the value and not about the
operator being there.

## And the reader in the harness was hardened twice

Both times by a mutation that made it **crash** rather than fail. An INDEX
whose offsets do not rise gives an element of negative length; a CharStrings
count that is not the font's makes every later loop index past the end. A
gate that panics has said less than a gate that fails, so the reader now
reports both — and the mutations that found them are red with a sentence
each. (D662.)

