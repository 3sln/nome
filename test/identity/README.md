# The live identity gate

> the same document, on Rust, Go, Java and C#, produces byte-identical IR and
> byte-identical PDF. This is nome's analogue of flint's cross-runtime
> conformance suite, and it is the gate that makes "one source, four
> languages" a claim rather than a hope.
>
> — SPEC §9.1

`bb identity` exits non-zero on any difference. There is no corpus file: the
document is one HTML string inside the gate script, in one place, so that a
difference cannot be a difference in the *input*.

## What it adds to `bb check`

`bb check` already compares four languages, and compares them on a hash of
many small probes. This compares two on a **whole serialized `Document`**, and
that is a different question:

- a probe agrees because the *function* agrees;
- a document agrees only if **every stage agreed, in the same order**.

A hash also tells you only that something differs. This prints the first
differing **integer** with its index and six on either side, because a byte
offset into a stream of decimal integers says nothing a person can act on:

```
  FAIL the two Documents differ
    go   5044 bytes
    rust 4718 bytes
    first difference at integer 565
      go   … 105 105 117 117 10 10 9 126 9 485 2 1 0
      rust … 105 105 117 117 10 10 8 255 10 64 108 97 121
```

Two mutations confirm it: dropping a section from the Rust half, and walking
the elements in reverse. A third — reversing the per-origin loop — changes
nothing, and that is recorded rather than dressed up: the test document has
only author sheets, so two of the three origins have no winner and the order
of an empty loop is not observable.

## Two languages, not four

Java and C# have no host layer yet. The gate is written so that adding one is
adding a block, and the roadmap says so under P2.23.

## What the Rust half taught

The two layers are the same shape allowing for spelling, and where one has a
comment explaining a decision the other points at it rather than restating it.
Three places differ in **shape** rather than in spelling, and all three are the
same cause: **kin emits `&mut Cells` for a read-only parameter too.**

- Every accessor takes `&mut self`, so `Context` cannot hold `&Document`. It
  owns its tag name and attributes instead, built before the expander is
  called — which does not change what an expander sees.
- Two arena reads cannot be nested in one call. Every one is bound to a local
  first, which is the shape the *generated* code uses for the same reason.
- `cc_collect` wants six of a sheet's arenas at once, so the sheet is
  destructured into disjoint field borrows. Indexing six times would be six
  overlapping borrows of the same `Vec`.

None of that is a Rust complaint: it is ownership making the arena model's one
real rule visible, the same way it made a design error visible in P2.2. A
`&mut` that is only read is a lie the other three languages let pass.
