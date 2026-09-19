# Inflate

RFC 1951, vendored at `rfc1951.txt`. `bb inflate`.

RFC 1950 — the zlib wrapper around a deflate stream — is vendored here too,
at `rfc1950.txt`. `iz-zlib` reads it and `nome.deflate` writes it
(`../deflate/README.md`). **This is the form that actually ships**: PDF's
`/FlateDecode` is `the public-domain zlib/deflate compression method`
(ISO 32000-1 §7.4.4) and WOFF says each table `MUST have been compressed by
the compress2() function of zlib`. A reader that knew only RFC 1951 would
read neither.

§2.3 says a decompressor `must check CMF, FLG, and ADLER32`, and the gate
reaches each of the three by **damaging a stream that works** — a CM of 9
with FCHECK recomputed so the sum still divides by 31, a CINFO of 8, a
flipped check bit, FDICT set, a flipped checksum byte, and a trailer cut
short. Recomputing FCHECK for the CM case is the difference between a test
that proves the CM check exists and one that proves only that *some* check
exists: with the original FLG, a CM of 9 breaks the sum as well.

Two parts of this engine need DEFLATE and neither can be written without it:
PDF's `FlateDecode`, which is every compressed stream nome will write or read,
and WOFF webfonts, whose tables arrive deflated.

## The streams come from zlib

A decompressor tested against its own compressor proves the two agree and
nothing else. Here the plaintext is the *input*, an independent compressor
made the stream, and nome has to arrive back at the plaintext — so the
expected answer was never nome's to choose. `kin/scripts/deflate.py`
regenerates the corpus; fourteen streams, 2.5 KB in and 208 KB out, covering
stored blocks, fixed codes, dynamic codes, a match that reaches 40,000 bytes
back, and a run spelled as a distance of one.

## Three rules about bits and they are not the same rule

> * Data elements are packed into bytes in order of increasing bit number
>   within the byte, i.e. **starting with the least-significant bit** of the
>   byte.
> * Data elements other than Huffman codes are packed starting with the
>   **least-significant bit** of the data element.
> * **Huffman codes are packed starting with the most-significant bit** of the
>   code.

So the bits come out of the bytes in one order and go into the values in two.
A header field or an extra-bits field accumulates low bit first; a Huffman
code accumulates high bit first. Reading a Huffman code the way the rest of
the format reads a number gives a decoder that works on some streams and not
others, which is the worst kind of wrong — and it is the first mutation the
gate runs.

## A Huffman table is its code lengths and nothing else

§3.2.2 gives two rules — "all codes of a given bit length have
lexicographically consecutive values, in the same order as the symbols they
represent" and "shorter codes lexicographically precede longer codes" — and
then says it outright: "we can define the Huffman code for an alphabet **just
by giving the bit lengths** of the codes for each symbol".

That is why decoding needs no tree. Walking the bits while keeping three
running numbers — the code so far, the first code of this length, and where
this length's symbols begin — is enough, because the two rules say exactly
where every code of every length sits. `first` advancing as `(first + count)
<< 1` is the specification's own step-2 recurrence read forwards.

**Nothing is counted at length zero.** "A code length of 0 indicates that the
corresponding symbol … should not participate in the Huffman code
construction algorithm." The decoder starts at length one and would never read
that count, so a table that counted its absent symbols would decode every
stream correctly and still be wrong — the gate asserts the count is zero,
which is the only way that mistake becomes visible.

## The alphabets are longer than the symbols that occur

The fixed literal alphabet runs to 287, not 285: "literal/length values
286-287 will never actually occur in the compressed data, **but participate in
the code construction**." Leave them out and every code from 280 up comes out
different. The same for distance codes 30 and 31.

## Sixteen copies, seventeen and eighteen write zeros

The code-length alphabet is a little language: 16 repeats *the previous
length*, while 17 and 18 repeat *nothing* and differ from each other only in
how far they can count. And the two alphabets are read as **one run** — the
literal lengths and then the distance lengths — because a 16, 17 or 18 may
straddle the boundary, and a decoder that read them separately would stop a
repeat at the join.

§3.2.7's permutation (16, 17, 18, 0, 8, 7, 9, 6, …) is not sorted and not an
accident: the lengths most likely to be used come first, so a block that uses
few of them can set HCLEN low and stop early.

## The overlapping copy needs no care at all

A distance of one and a length of ten repeats one byte ten times — that is how
DEFLATE spells a run, and it looks as though it needs guarding. It does not.
Copying one byte at a time, the read index advances in lockstep with the
write index, so reading `out[len − back]` afresh each time and reading
`out[base + k]` from a base taken once are **the same index**. A mutation
swapping one for the other survives, and should. What would be wrong is a
*block* copy of the source range, which reads the bytes that were there before
the copy began — and the per-byte loop cannot express that mistake.

## Corrupt input is input

The decoder's bounds checks are not defensive padding. RFC 1951 says a
decompressor must accept any **conforming** stream; it says nothing about what
a non-conforming one may do to it, and these streams come from outside. An
over-subscribed table runs the symbol offset past the symbols; a table whose
codes do not grow monotonically runs it below them. Both are checked and both
report `bad code`.

A stored block's NLEN is the one checksum the format carries, and it is worth
making: a stored block is the one place a corrupt stream can ask for an
unbounded copy without any Huffman code having to decode.

## Eighteen mutations, one equivalent

The equivalent one is the overlapping copy described above. Of the rest, four
were first caught by a panic and one by a Go compile error — neither is a
catch. Two of the panics were the module reading past a table on corrupt
input, which was a real missing error path and is now reported; the other two
were a broken internal invariant several calls below anything the harness can
check first, so the harness recovers and names them (D356).
