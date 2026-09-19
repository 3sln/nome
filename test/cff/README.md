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

155 glyphs and 1,896 segments across two fonts, every coordinate agreeing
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
