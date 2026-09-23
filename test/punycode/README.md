# Punycode

RFC 3492, vendored whole at `rfc3492.txt`. `bb punycode` — **60 of 60**, and
it exits non-zero on any failure.

| file | sha256 |
| --- | --- |
| `rfc3492.txt` | `d1848b1b4f01e20708a64f42394e5f4b840141935bed7f09ad7baeb6693b8772` |

## The corpus is read out of the RFC, not transcribed

§7.1's nineteen sample strings are hundreds of code points written as
`u+XXXX`, and a typo in one of them produces a corpus that agrees with the
typo. So `extract.py` reads them out of the vendored RFC and asserts that it
found **nineteen** — a parser that silently found three would make a green
gate out of a broken extractor.

One of the nineteen is `-> $1.00 <-`, whose Punycode is `-> $1.00 <--`. The
first pattern written here matched a single non-space token and dropped it
without a word. The vector whose whole point is that punctuation survives is
exactly the one a tighter pattern loses.

## It is a variable-length integer, not an escape

The obvious design for "ASCII-only Unicode" is one escape per character, and
punycode is not that. The basic code points are copied out unchanged, and
what follows is a sequence of **deltas** in a number system whose digit
boundaries move as it goes: each delta says how far to step through the
cross-product of (code point, position) to reach the next character to
insert. `münchen` is `mnchen-3ya`, one number, not one escape per accent.

**The bias is the trick.** After each character the bias moves toward the size
of the delta just written, so a name whose non-ASCII characters sit close
together in the code space spends few digits on each. A fixed bias would be
correct and much longer — which is why "the bias is not adapted" is the first
mutation in the list below and turns almost every vector red.

**And a delta names a position, not an append.** The decoder inserts; a
character decoded later may belong before one decoded earlier. `mnchen-3ya`
puts the `u` back at index one.

## Both directions, and then the round trip

Every vector is encoded, decoded, and round-tripped. That is three assertions
where one would do, and the reason is that **encode and decode can be wrong
together in a way that agrees with itself**: a shared misreading of the bias
adaptation gives a self-consistent encoding that no other implementation can
read. Only comparing against the RFC's own strings catches that; the round
trip catches the other half, where a vector happens not to exercise a path.

## Where nome and the RFC's printed text differ, and why it is not a defect

§7.1's Russian vector is printed `b1abfaaepdrnnbgefba**D**otcwatmq2g4l`, with
a capital D, and every other implementation — Python's codec among them —
writes a lowercase d. That capital is **Appendix A's mixed-case annotation**
showing through the RFC's own sample encoder: the case of a digit may be used
to record the case of the character it stands for. It is optional, IDNA does
not use it, and §5 says in as many words that case is not significant coming
back in.

So the **extension** is compared case-insensitively and the **basic part** is
not. Folding the whole string would have been easier and would have hidden a
real defect: basic code points are copied through verbatim, capitals included
— vectors (D) and (J) begin with one — and a copy that lost their case would
still pass a case-insensitive comparison.

## Three refusals, and one that was wrong to ask for

The RFC's vectors are all valid, so they cannot show what a hostile name does.
Three cases do: a digit that is not one, a delta that runs off the end, and a
code point that is not basic before the delimiter.

A fourth was written first and was **wrong**: `abc-` was asserted to be a
refusal, and it is the encoding of `abc`, an all-basic string. A decoder that
refused it could not read its own output — an all-basic name still gets its
hyphen, which is what makes the encoding reversible.

## Overflow is a refusal

RFC 3492 §6.4 requires an implementation to detect it, and SPEC §7.1 says the
same thing in its own words: an integer that overflows is a bug and not a
wrap. The one place it can happen is the delta's growth — a product of a
code-point distance and a position — so it is taken in an `i64` and compared
before it is narrowed.

## Eleven mutations, nine red and two provably equivalent

| mutation | result |
| --- | --- |
| the bias is adapted from a fixed delta | 30 of 62 |
| the first delta is not damped | 30 of 62 |
| the threshold does not clamp low | 26 of 62 |
| the delimiter is the FIRST hyphen | 54 of 62 |
| a digit is appended, not inserted | 24 of 62 |
| the digit alphabet is not split at 26 | 50 of 62 |
| the encoder's delta does not advance | 24 of 62 |
| a code point past the space is accepted | 62 of 62 → **equivalent** |
| the threshold does not clamp high | 62 of 62 → **equivalent** |

**The high clamp is equivalent, and provably.** `t` is `k - bias` clamped into
`[tmin, tmax]`, and the high arm fires at `k >= bias + tmax`. At exactly
`k == bias + tmax` the arm answers `tmax` and the fall-through answers
`k - bias`, which *is* `tmax`. The boundary is the one place the two agree, so
nothing can tell them apart. The low clamp is not like that — at `k == bias`
the arm answers `tmin` and the fall-through answers nought — and it is red.

**The encoder's growth guard is equivalent too, because two guards overlap.**
The delta grows by `(m - n) * (h + 1)`, and that product is taken in an `i64`
and refused past an `i32`. Remove the refusal and the narrowing wraps the
delta **negative** — whereupon the *other* guard, the one on the `delta + 1`
of the scan below, sees a negative delta and refuses anyway. Arranging an
input that overflows the product while never reaching that scan needs every
code point in the name to be the same and at least U+0080, and such a name
cannot overflow: the product is then `(m - 128) * 1`, a million at most.

Both guards stay. SPEC §7.1 says why in its own words: *a bound that keeps an
intermediate inside its type is load-bearing whether or not removing it
changes an answer.* What the corpus adds is the two rows that reach the
region at all — 2000 letters and one U+10FFFF is 1113983 × 2001, and a name
one thousand letters shorter still answers, so the bound is a bound and not a
ceiling that fell in.

**A label is at most 63 characters**, so none of this can happen in a domain
name. The rows are here because the guards are, and a guard nothing reaches
is a guard nothing is holding.

