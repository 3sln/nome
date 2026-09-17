# Benchmarks

SPEC §10 has three rules. The first two are kin's:

  * generated code may not be worse than **the hand-written code it replaces**;
  * measure a generated function **as a library, never as a binary**.

The third is nome's, and it exists because the first one read literally
exempts this project: nome's shaper, its parsers and its layout replace
nothing, so there is no hand-written code to be worse than. So a **bet is
sampled** — one representative function per bet is written by hand in Rust,
kept here as a comparator, and the two are measured against each other.

## What is here

`rust/hand.rs` is the comparator for **P1.3, shaping**: a `cmap` format 4
lookup, the smallest complete table parse in the shaper and the one every
other table's shape is modelled on. Nothing generates it and it generates
nothing.

It implements the **same algorithm** — the same segment walk, the same
subtable ranking, the same fields in the same order. Holding the algorithm
constant is what makes the number mean "what does going through kin cost". It
differs in the *spelling*, which is the point: `usize` rather than `i32`,
`from_be_bytes` rather than a port call, `return` where kin sets a flag.

`rust/driver.rs` times them. It checks they **agree over all 95 printable
ASCII codepoints before timing anything**, because a comparator that computes
something else is not a comparator.

    bb bench

## What it found

The first run, before anything was changed:

    glyph_in_format4 (the lookup)      generated     4.5 ns   hand-written     5.0 ns   ratio 0.89
    glyph_for (directory and all)      generated    35.5 ns   hand-written    24.6 ns   ratio 1.44

The inner lookup was fine and the whole path was not, and a ratio does not say
why. So the comparator gained a **second version of the directory scan that
does not return early**, and against that one the generated code measured
0.97 — identical work, identical speed. The 1.44 was one missing early return
in `kin/cmap.kin`, which read all 18 records of the table directory to find
`cmap` at number 5. With it:

    glyph_in_format4 (the lookup)      generated     4.5 ns   hand-written     5.0 ns   ratio 0.89
    glyph_for (directory and all)      generated    24.1 ns   hand-written    26.1 ns   ratio 0.92

**The attribution row is the part worth keeping.** Without it the honest
report would have been "1.44x, cause unknown", and the plausible guess —
that going through the `Blob` port costs something — was wrong.

## Measuring as a library

Two crates. The generated code, the host port and the comparator compile into
an rlib; `driver.rs` links it. Rust does not inline a non-generic function
across a crate boundary without `#[inline]` or LTO, and neither is used — so
the driver's call sites cannot be specialised against, which is what SPEC §10
means by "never as a binary". Every input and every result goes through
`black_box`.

The whole printable-ASCII range is swept rather than one character, because
one character is one segment of the format 4 table and the walk to reach it is
most of the cost. The **best** of several trials is reported: a mean on a
developer's machine measures the machine's other work.

## The threshold

**Materially worse is more than twice the comparator.** A loop like this
cannot resolve twenty per cent on a machine doing other things, and a
threshold it cannot resolve is one that fails at random. The ratio prints on
every run whatever it is, so a drift towards the line is visible long before
it is crossed.
