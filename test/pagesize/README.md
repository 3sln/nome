# The page box

css-page-3 §3 and §7.1, vendored at `../pagebox/css-page-3.html`.
`bb pagesize`.

`nome.pagebox` sizes the boxes in the margin and `nome.pagesel` says which
rules made them. This says how big the margin **is**. 13 sizes, 16 names, 12
page boxes.

## `size` is the containing block, not the page box

§3 says it in one sentence and it is the sentence a reader skips:

> The **containing block** of the page box is specified using the `size`
> property in the page context. The width and horizontal margins of the page
> box are then calculated **exactly as for a non-replaced block element in
> normal flow**.

So `size: A4` does not set the page box's width — it sets what the page box's
width resolves *against*. `@page { size: A4; width: 100mm }` is a
hundred-millimetre page box on an A4 sheet, with the rest as margin.

## And the over-constrained rung is reversed

> In both cases if the values are over-constrained, instead of ignoring any
> margins, **the containing block is resized** to coincide with the margin
> edges of the page box.

An element that is over-constrained loses a margin. A page that is
over-constrained keeps both and moves the sheet, because there is no parent to
be inconsistent with — the sheet is whatever the page needs. A reader who
reached for CSS 2.1 §10.3.3's rule would silently drop a margin on the one box
where the margin is the point.

That is why the answer carries **four** numbers and not three: the containing
block is an output as well as an input.

**The margin edges include the frame.** Every over-constrained case in the
corpus but one has no border or padding, so a reader that summed only the size
and the margins would agree with all of them and disagree with the last.

## Seven millimetres and three inches

§7.1 gives A5 through JIS-B4 in millimetres and letter, legal and ledger in
inches, because "the definition of the media names comes from Media
Standardized Names" and that standard does. The table keeps both rather than
converting one into the other, because a table of pre-converted layout units
would be a table of *this file's* rounding rather than of the specification's
measurements.

A millimetre is 96/25.4 pixels and a tenth of an inch is 96/10, and **neither
lands on a whole unit**: A4 is 793.70 CSS pixels and the engine cannot hold
793.7007874015748. `nome.lu`'s `lu-scale` is where that is decided for every
length in the engine, and this goes through it rather than rounding a second
way.

**Landscape is not a rotation.** "The longer sides of the page box are
horizontal" — so orientation is a choice of which measurement is which, and a
size named with no orientation is portrait. The gate asks for both
orientations of every size and requires them to be the same two numbers
swapped, which is what says there is one table rather than two that could
drift apart.

## Two mutations that cannot be caught

Twenty-four mutations, two surviving, both equivalent:

* **The early exit when a name runs longer than the media name.** The test
  after the loop already rejects a length mismatch; the one inside it only
  avoids comparing against a byte past the end of the word.
* **Resolving the single `auto` against `block` rather than `avail`.** They
  are the same number there: `block` moves only in the over-constrained rung,
  which fires only when nothing is `auto`, so the rungs that use it never see
  a moved one. It is written as `block` because that is what §3 says to
  resolve against.

And two guards were **deleted** rather than documented: an index the table
does not have already answers zero in the table itself, so a bounds test in
the accessor was a second place answering the same question, either of which
could be deleted without a failure (D374).

(D380.)
