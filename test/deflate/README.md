# Deflate

RFC 1951, vendored at `../inflate/rfc1951.txt`; RFC 1950, vendored at
`../inflate/rfc1950.txt`. `bb deflate`.

`nome.inflate` reads the format. This writes it, and reading one does not
imply writing it — a decompressor has no choices, because the stream says
what it says, and a compressor has almost nothing *but* choices.

## There is no corpus, and there cannot be one

RFC 1951 §4 says so itself, about the whole of the compressor's strategy:

> The material in this section is not part of the definition of the
> specification per se, and **a compressor need not follow it** in order to
> be compliant.

So a file of expected bytes would be a file of *nome's* bytes, and a gate
comparing nome to nome proves nothing (D244). What replaces it is other
people's programs:

* **Go's `compress/flate` reader** inflates every sample. It is nothing to
  do with this project, so its agreeing is evidence the bytes are valid
  DEFLATE and not merely bytes nome can read back.
* **`nome.inflate`** inflates them too, and to the same thing. The pair were
  written against the same specification and neither from the other.
* **Go's `compress/zlib` reader** accepts the RFC 1950 wrapper, which per
  §2.3 means it checked CMF, FLG *and* the Adler-32.
* **Go's `hash/adler32`** agrees with the checksum on its own, so a trailer
  that is self-consistently wrong in both directions has nowhere to hide.
* **pypdf** reads a `/FlateDecode` content stream nome wrote and gets the
  bytes back — which is the thing this module exists for.

And two bounds that are in the specification rather than in a program: §1.1's
`worst case expansion is 5 bytes per 32K-byte block`, and the fact that it
compresses at all, which a correct-but-useless compressor would fail.

## The strategy is a written decision

SPEC §13.3: where the specification is silent, the decision is written down
rather than discovered in the code. Three of them:

* **Fixed Huffman codes, not dynamic.** §3.2.6's two code tables are given
  in the specification and need no header. That costs some ratio and removes
  an entire class of bug: there is no tree to build, so there is no tree to
  build wrongly.
* **A chained hash table on three-byte sequences**, which is what §4
  recommends and is `known not to be patented per se`. Chains are searched
  most-recent-first `to favor small distances and thus take advantage of the
  Huffman encoding`, and truncated at a fixed depth because §4 says to.
* **Every block is priced before it is written.** A fixed-Huffman block can
  be *larger* than the bytes it encodes — incompressible input has no matches
  and pays nine bits for every byte above 143 — so each block is costed in
  bits first and written as a stored block instead when that is shorter.
  That is what keeps §1.1's promise.

The depth and the block size are the only knobs and both are fixed in the
source rather than passed in, because SPEC §7 wants one output for one input
on four languages and a knob is a way for two callers to disagree.

## The price is the one number nothing else checks

A block priced wrongly still decompresses. The price only decides *which* of
two correct encodings gets written, so every reader in the world accepts the
result and the corpus would have to hold a sample where that decision is
close before the error showed. A mutation that dropped the five distance bits
from every match survived the first pass for exactly that reason.

So the price is made checkable instead: `dz-price` says what a fixed block
would cost in bits, `dz-force-fixed` writes that block, and the gate compares
the two. They have to agree to within the seven bits of padding between them.
(D368.)

## `/FlateDecode` is RFC 1950, not RFC 1951

ISO 32000-1 §7.4.4 calls it `the public-domain zlib/deflate compression
method` and says it is `fully defined in Internet RFCs 1950 ... and 1951` —
both. A raw deflate stream handed to a PDF reader is rejected for an unknown
compression method, because the reader is looking at CMF's low nibble and
finding the first byte of a deflate block there instead. pypdf's way of
saying this is to decompress the stream to zero bytes and report no error.

The wrapper is two header bytes, the deflate data, and an Adler-32 of the
*uncompressed* bytes, most significant byte first. FCHECK is not a choice:
§2.2 requires `CMF*256 + FLG` to be a multiple of 31, so it is derived. The
derivation lands on 156, which is why every zlib stream in the world starts
`78 9C`.

## The arenas are reused on purpose

The gate hands the same chain table to every sample rather than a fresh one,
because a caller with a document to write compresses many streams and will
not build a new 32K table for each. State left behind by the last stream is a
real failure mode, and one a harness handing out fresh arenas could never
see.

## A two-byte match cannot happen here

Lowering the minimum match length from three to two changes nothing, which
looks like dead code and is not. A candidate comes only from the hash chain
of the three bytes at the current position, and the hash is
`(a*1024 + b*32 + c) & 32767`. A two-byte match needs `a` and `b` equal and
`c` different — and with `a` and `b` equal the two hashes differ by
`c1 - c2`, which is never zero modulo 32768 for bytes. So the candidate is
never on the chain. The bound is load-bearing for a *different* hash and is
kept.
