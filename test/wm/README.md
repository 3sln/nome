# Logical and physical geometry

CSS2.1 defines box layout for `horizontal-tb` only. Every other writing mode
is that layout with its directional and dimensional terms remapped, and CSS
Writing Modes 4 §6 is where the remapping is defined.

`bb wm` exits non-zero on any failure. 204 checks.

**It is here before any layout exists**, which the roadmap asked for in those
words: *done now, or retrofitted into everything later*. A layout written in
physical terms and then made abstract is a layout rewritten, because every
`top` in it is either a block-start that should move with the writing mode or
a line-over that should not, and the difference is not recoverable from the
code afterwards.

## Where the table comes from

`css-writing-modes-4.html` is the CSS Writing Modes Level 4 editor's draft as
published, vendored verbatim — 20 January 2026,
`https://drafts.csswg.org/css-writing-modes-4/`,
`sha256 144fd3709653822ab2c100f405eee501c4d22228c97fceaf93e027dde6001327`.

§6.4 is a table in the spec, so it is a table here: `kin/scripts/writingmodes.py`
emits `kin/wmtable.kin`, ten terms across five writing modes and two
directions, and `bb tables` proves the committed table is what the vendored
draft says.

**The corpus comes through a SECOND program.** `kin/scripts/wm.py` reads the
same cells into `mapping.json`, and `bb wm` compares the two. A generated
table checked against itself proves the generator consistent and nothing
else; two extractions can only agree by both being right — which is why one
writes *names* and the other writes *indices*, so they do not share the index
arithmetic that is the part with mistakes in it.

**The colspans carry the meaning.** A row whose answer does not vary across a
mode's two directions writes one cell spanning both. Reading the cells in
order without expanding them gives `block-start` three answers for four
modes. And the markup has no closing tags — HTML makes `</td>` optional and
this table leaves it out — so a cell runs to the next cell's start tag.

## Why it is a table and not a set of rules

Because the answers are not derivable from each other, and §6.3 is the trap.
Its prose explains that the line-relative “top” usually corresponds to the
block-start side, *but not always*: in Mongolian typesetting, and so by
default in `vertical-lr`, it corresponds to the block-**end** side. A careful
reader stops there and writes the rule. The table says:

| | `block-start` | `over` |
| --- | --- | --- |
| `vertical-rl` | right | right |
| `vertical-lr` | left | **right** |
| `sideways-lr` | left | **left** |

So `vertical-lr`'s line-over is its block-end side and `sideways-lr`'s, whose
prose reads exactly the same way, is its block-start side. A rule derived
from §6.3 gets one of the two wrong. A mutation that makes `vertical-lr`'s
`over` agree with its `block-start` — which is what the prose alone would
give — turns the gate red on four rows.

## What the gate checks

- **Every cell of §6.4**, forwards: an abstract term and a (mode, direction)
  give a physical side, or a physical dimension for the two sizes.
- **And back.** The inverse answers which abstract term names a physical
  side, from **two families**: the flow-relative four and the line-relative
  four. Two and not one, because they disagree — in `vertical-lr` the
  physical right side is both `block-end` and `over`, and a single inverse
  would have to pick one and be wrong for whoever wanted the other.
- **§6.4's note**, which is not in the table: in a vertical writing mode a
  `text-orientation` of `upright` forces the **used** `direction` to `ltr`.
  The table is indexed by the used value, so a caller passing the computed
  one reads the wrong column for every `upright` box — and `upright` is what
  a vertical document uses for the Latin runs in it, so the wrong column
  would be the common case.
- **The keywords**, including that a prefix is refused: `vertical` is not
  `vertical-rl`.

Five mutations, each killed by named rows: ignoring the direction column
loses sixteen, `sideways` forcing `ltr` instead of `upright` loses two,
`upright` never forcing it loses one, the inverse answering only
flow-relative terms loses twenty, and `vertical-lr`'s `over` following the
prose loses four.

`bb check`'s writing-mode probe folds the whole mapping — both directions,
every mode and direction — and the keyword parsers into one field, so the
four languages are compared on what they *answer* and not only on being
generated from one source. Its buffer is the caller's, because kin allocates
nothing.

## What it does not cover

- **The logical PROPERTIES.** `margin-block-start`, `inset-inline-end`,
  `padding-block` and the rest map onto physical properties through exactly
  this table, and HTML's user-agent sheet is full of them — `margin-block:
  1em`, `padding-inline-start: 40px`. That mapping needs to know which
  logical property pairs with which physical one, which is a table CSS
  Logical Properties states and `mdn/data` does not record; it is its own
  roadmap item.
- **§7, abstract box layout.** Orthogonal flows, the dimensional mapping of
  layout calculations, and what a percentage resolves against in a vertical
  mode. There is no layout yet for them to apply to.
- **`text-orientation`'s effect on glyph orientation**, which is shaping's,
  and the `sideways` values' effect on it. Only the one mapping rule §6.4's
  note states is here.

## Vertical_Orientation (B9)

`VerticalOrientation.txt` is UAX #50's data file at Unicode 18.0.0, the version
every other Unicode table here is at, vendored verbatim from
`https://www.unicode.org/Public/18.0.0/ucd/VerticalOrientation.txt`
(`sha256 0803e09669d7aa7137de678e55b848bd418c6632694fa1b05f0b40941103c748`). `kin/scripts/verticalorientation.py` emits
`kin/votable.kin` from it (`bb tables` checks the committed table), and
`nome.vertical` reads it for `text-orientation: mixed`
(css-writing-modes-4 §5.1).
