# Writing a PDF

ISO 32000-1 (PDF 1.7) §7.3 and §7.5. `bb pdfwrite`.

The specification is itself a PDF, which is the one format this project cannot
read as text without help, so the sections the writer answers to are extracted
by `kin/scripts/pdfspec.py` into `iso32000-extract.txt` rather than vendored
whole — 756 pages to quote twenty would make the quotation unfindable. The
extract is a reading aid and is not authoritative; its only job is to put the
normative sentences where a reader of this repository can find them beside the
code.

## This writes bytes and nothing else

It has no idea what a page is. The display list (P5.14) is what a writer
consumes and a later item turns one into a page tree; this is the layer under
that, and it is separate because the file format's rules are **exact** while
the document model's are a matter of taste.

## The cross-reference table is the only part of a PDF with a fixed format

The specification says so outright, and it decides the shape of everything
here:

> Each entry shall be exactly **20 bytes** long, including the end-of-line
> marker. … `nnnnnnnnnn ggggg n eol` … The byte offset … shall be a 10-digit
> number, **padded with leading zeros** if necessary … The generation number
> shall be a 5-digit number, also padded … Thus, the overall length of the
> entry shall always be exactly 20 bytes.

So the writer has to know where every object started, to the byte — and a
writer that buffered its objects and counted afterwards would be counting
something it had already changed. Offsets are recorded **as the bytes are
written**, which is why the output is one growing run and not a tree of
pieces.

**Object zero is always free**, with a generation of 65,535. A table that
began at object one would be twenty bytes short and every offset after it
would be read from the wrong place. And `/Size` is the number of *entries*,
which counts object zero — a writer reporting the objects it wrote would be
one short.

## Three rules for a name, and they are not the same kind of rule

> a) A NUMBER SIGN (23h) in a name **shall** be written by using its 2-digit
> hexadecimal code … b) Any character … that is a **regular** character
> (other than NUMBER SIGN) shall be written **as itself or** by using its
> 2-digit hexadecimal code … c) Any character that is **not** a regular
> character shall be written using its 2-digit hexadecimal code … **only**.

(a) and (c) are requirements and (b) is a choice, which the specification
notes itself: "there is not a unique encoding of names into the PDF file
because regular characters may be coded in either of two ways". Writing a
regular character as itself is the choice taken, because SPEC §7 wants one
spelling and the shortest is the one a reader recognises.

## An octal escape is always three digits

> Three octal digits shall be used, with leading zeros as needed, **if the
> next character of the string is also a digit**.

Writing three every time obeys that without looking ahead — and the
specification's own example is the warning: `(\0053)` is two characters and
`(\053)` is one.

## The newline after `stream` is not any newline

> The keyword `stream` … shall be followed by an end-of-line marker consisting
> of either a CARRIAGE RETURN and a LINE FEED or just a LINE FEED, and **not
> by a CARRIAGE RETURN alone**.

The specification explains why in a note: otherwise a lone carriage return
could not be told from a carriage return that was the stream's own first byte.
And `/Length` counts from *after* that newline to the last byte before
`endstream`, with "an additional EOL marker, preceding `endstream`, that is
not included in the count" — which is the one off-by-one the format invites.

## What the gate does

It **reads the file back from its end**, as §7.5.5 says a conforming reader
should: `%%EOF` is the last line, `startxref` the one before, the offset it
gives lands exactly on the keyword `xref`, every entry is exactly twenty
bytes, and **the offset in entry N lands exactly on the bytes `N 0 obj`**.
That last one is what a reader actually does with the table, and an offset
wrong by one would be found there and almost nowhere else.

The object writers are then read back per §7.3's rules — a string by the
escape table, a name by the `#` rule.

**A round trip through a lenient reader proves less than it looks.** Writing a
delimiter raw inside a name survived every round-trip check, because the
reader only un-escaped `#` and handed back what it was given; a real lexer
stops at the first character that is not *regular*, so `/a(b` is the name `a`
and a leftover `(b`. The written form is now checked for well-formedness
beside the value it decodes to.

## Independent confirmation

The file this gate builds was handed to **pypdf**, which is nothing to do with
this project: it reports one page, finds the catalog through `/Root`, resolves
`/Pages` and `/Contents` through the cross-reference table, and returns the
content stream byte-identical. That exercises every offset in the table by
following it.

## Sixteen mutations

All caught.
