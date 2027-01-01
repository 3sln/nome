# The box tree

The tree layout walks. It is built from the **flattened** tree (`nome.flat`) —
a shadow host lays out as its shadow tree, a `<slot>` as what was assigned to
it — and it is not the same shape as either, because `display` moves things.

`bb boxtree` exits non-zero on any failure. 64 cases.

A row is written as `name[child|child]`, terse on purpose: what is under test
is the **shape**, and a notation long enough to read as prose would be long
enough to hide a shape in.

```json
{ "name": "mixed children grow one anonymous block per run",
  "html": "<div>a<span>b</span>c<p>P</p>d</div>", "css": "",
  "want": "html[body[div[anon['a'|span['b']|'c']|p['P']|anon['d']]]]" }
```

## `display` is a pair

CSS Display 3 makes a display value an **outer** type — how the box takes part
in its parent's formatting context — and an **inner** type — what context it
establishes for its own children. `inline-block` is `inline flow-root`;
`flex` is `block flex`. The single keywords are shorthands and the spec says
which pair each is.

That is not pedantry. Every rule here is about one half and almost none is
about both: whether an element needs an anonymous block around its inline
siblings is a question about **outer**; whether its children can be
block-level is a question about **inner**. A parser answering `inline-block`
as one code would make every rule ask about a list of keywords instead of a
field.

`none` and `contents` are neither, and they are the two that change the
**tree** rather than the box. They get a kind of their own, because asking "is
this inline?" of something with no box is a question with no answer.

## The first three rules

| case | what it says |
| --- | --- |
| `display none removes the element` | and `and everything under it` — the subtree is not visited |
| `display contents removes the box and keeps the children` | so a box's parent may be an element's *grandparent* |
| `contents nested twice` | and it composes |
| `mixed children grow one anonymous block per run` | one box per **run**, not per child |
| `a run before a block` / `a run after a block` | either end |
| `an inline child of a block is not wrapped alone` | no block sibling, no anonymous box — a block container whose children are all inline *is* an inline formatting context |
| `a block made inline joins the inline run` | which is the same rule seen from the other side |
| `an inline made block splits the run` | and so is this |
| `contents on an element with mixed children` | the two rules composed: the children take their parent's place and *then* the runs are found |
| `the root is blockified` | CSS Display 3 — there is no formatting context above the root for an inline to take part in |

Four mutations, each killed by named rows: `none` generating a box loses five,
`contents` generating one loses three, `inline-block` being block-outside
loses one, and one anonymous box per child instead of per run loses two.

## HTML's user-agent sheet, which this gate used to stand in for

The initial value of `display` is **`inline`**, so without a user-agent sheet
every element in every one of these documents is an inline box and the whole
corpus tests nothing — which is what the first run of it did. The gate
supplied four rules of its own for a while; `NewConfig` now carries HTML's
rendering section and the gate asks for nothing.

**No row moved when the real sheet replaced the stand-in**, and that is worth
a sentence: the stand-in said `html, body, div, p { display: block }` and
`head { display: none }`, and HTML's sheet says both among four hundred other
things. A row that moved would have meant the stand-in was wrong, not that
the sheet is. See `test/ua/`.

## Block-in-inline, which is the fourth rule

CSS2 §9.2.1.1: *when an inline box contains an in-flow block-level box, the
inline box (and its inline ancestors within the same line box) is broken
around the block-level box (and any block-level siblings that are consecutive
or separated only by collapsible whitespace and/or out-of-flow elements),
splitting the inline box into two boxes (even if either side is empty), one on
each side of the block-level box(es).*

So **one element becomes several boxes**, and the notation has to say so: a
continuation fragment gets a prime. Without it `span[…] p[…] span[…]` reads as
two sibling spans, which is a different tree from one span broken around a
block.

The spec's own example, `<div>a<span>b<p>c</p>d</span>e</div>`:

```
html[body[div[anon['a'|span['b']]|p['c']|anon[span'['d']|'e']]]]
```

| row | what it says |
| --- | --- |
| `CSS2 9.2.1.1's own example` | the shape above |
| `even if either side is empty` | `<span><p>c</p></span>` is two empty fragments with the block between them, which is what the spec asks for in those words |
| `a trailing block still owes a fragment on its far side` | and a leading one on its near side |
| `the inline ANCESTORS break with it` | `<span>a<em>b<p/>d</em>e</span>` breaks both, which falls out of the split being recursive rather than being written twice |
| `consecutive blocks are one group and one break` | a break between two of them would make a fragment nothing asked for |
| `two groups apart are two breaks and three fragments` | so "two boxes" is the rule for one group and not a cap |
| `an inline-block is not broken` | its inner type is `flow-root`, so it **is** a block container and the block is an ordinary child with anonymous siblings |
| `an inline with no block inside is one box` | and gets no anonymous child either — an inline box's children are an inline formatting context by construction |

Five mutations, each killed by named rows: nothing splitting loses eight, an
`inline-block` splitting loses one, no fragment on the far side of a trailing
block loses three, a break between consecutive blocks loses one, and a
fragment that does not record its split loses eight.

**`bf-split` is an index and not a flag.** It holds the first fragment's box
index, so the first fragment holds its own — which answers two questions
layout actually asks. A border on a split inline is open at the end of the
first fragment and open at the start of the second, which needs to know *which
end*; a percentage resolved against the inline needs to know the fragments are
one box. `bf-el` can answer neither, because two sibling `<span>`s share an
element only when the document repeated it.

## The table fixup, which is the fifth rule and the largest

CSS Tables 3 §2.2.1, in the three stages it names. It runs over a parent's
child list **while that list is still in `scratch`** — the only place it can
run, because every rule is about a run of siblings and a run committed to
`kids` is a contiguous span nothing can be inserted into.

An anonymous box is named in a row by what it is, because the fixup makes
five kinds and `anon[anon[anon[…]]]` says nothing about which rule made which:
`anon-wrap`, `anon-table`, `anon-row`, `anon-cell`, and plain `anon` for the
block from the rule above.

### Stage one — remove irrelevant boxes

| row | what it says |
| --- | --- |
| `a column's children are discarded whatever they are` | a column describes a column of cells and has no content, so what is written inside one is not content misplaced, it is content that cannot be |
| `and a column group's are, unless they are columns` | |
| `white space written between table boxes is discarded, not made a row` | `<table>\n<tr>` is every hand-written table there is; without this each newline becomes a row and a cell |
| `and between two cells of a row` | the other half of the same rule |

### Stages two and three — the missing boxes

Six rules, one function: each names **one kind of parent** and asks one
question of the child, so `needs-wrap` answers which anonymous box a child
needs or -1 for a child already where it belongs.

| row | what it says |
| --- | --- |
| `a table-root's non-table children get a row and a cell` | stage two, and the row's own fixup then makes the cell |
| `and a trailing run of them, after a real row` | either end |
| `an anonymous cell around an inline and a block groups them (D2065)` | the cell is a block container, so CSS 2.1 §9.2.1.1 wraps the inline run in an anonymous block; attached as one run the cell held lines and a block child, which the block walk cannot break (fuzz 121320, 120751: the white space before a `display: grid` `<tr>`) |
| `cells with no row and no table get both, in that order` | stage three, where a cell wants a row and the row it gets is misparented itself |
| `a run and not a child, so three cells are one row` | `each sequence of consecutive children`, which the spec says six times |
| `a misparented row group gets a table` | and `a misparented caption gets one too` |
| `a column in a column group is where it belongs` | §2.2.1 spells misparenting per kind, and a column group is neither a tabular container nor a table-root — so it reaches stage three and the exemption has to be written |
| `a cell inside an inline gets an INLINE table, so the inline is not broken` | §2.2.1: the generated table is an `inline-table` when the parent would inlinify its children, which is the one place the fixup asks the parent's *outer* type |

**Two wrapping passes, and exactly two.** Stage three is two rules in order
and the second sees the first's results: `cell → row → table` is the longest
chain there is, because a generated table is properly parented anywhere. A
loop until nothing needs wrapping would give the same answer and a worse
failure — it would *spin* rather than answer wrongly if `needs-wrap` were
ever wrong, and a mutation that hangs says less than one that fails.

### The wrapper, and the caption that moves

CSS 2.2 §17.4: the table wrapper box *contains the table box itself and any
caption boxes*, and Tables 3 says the same from the other side — the table
grid box holds the table-internal boxes *excluding its captions*. So a
caption is a child of the table **element** and a child of the **wrapper**
box, which is the one place in the box tree where fixup *moves* a box rather
than adding one.

The grid goes where the first non-caption child was. A caption may sit
between two rows and the grid is one box, so document order can only be kept
for the captions on either side — which is all `caption-side` needs later,
since it puts every caption at one end or the other regardless.

### What a nested pass may not do

`table-fix` rewrites a region in place and drops the arena to the end of what
it wrote. A sub-region fixed up *in place* therefore truncated the arena
below the outputs its caller had already pushed above it, and the caller then
read box indices out of cells that had been reused — which showed up as
unbounded recursion, not as a wrong tree. **A nested pass works above the top
or it works on its caller's memory**, so `wrap-into` copies the run to the
top of `scratch`, fixes it there, attaches it and drops back.

`bb check`'s box-tree probe reaches all three stages too. It builds a tree
over a document the harness parsed, with a `display` per node made up from
the node index modulo eleven — and three of those eleven are table displays,
so a root gets a wrapper, a misparented cell gets a row and a table, and a
column's children go, in all four languages. Reverting any of it moves the
recorded identity line.

`html { display: table }` gets a wrapper like any other table-root, which
makes `bt-build` answer an anonymous box — the wrapper is the outermost one.
Blockifying `table` leaves it a table, so the rule has no exception to make
there.

Seven mutations, each killed by named rows: one wrapping pass instead of two
loses one, white space never discarded loses two, a column keeping its
children loses two, a column in a column group called misparented loses one,
one box per child instead of per run loses three, a caption left in the grid
loses one, and a generated table always block-level loses one.

## Replaced elements, and the unusual ones

`css-display-3.html` is the CSS Display Level 3 editor's draft as published,
vendored verbatim — 5 June 2026, `https://drafts.csswg.org/css-display-3/`,
`sha256 5861b1ae8f9784153de36ad6e6871924da7dc8b0c81acb25f84ef20f0af361cf`.

Two lists come out of two vendored specs, mechanically, and
`kin/scripts/tagnames.py` emits them into `nome.tags`:

- **HTML §15.4**: *the following elements can be replaced elements: `audio`,
  `canvas`, `embed`, `iframe`, `img`, `input`, `object`, `video`*.
- **Display 3 Appendix B**, the elements whose rendering is not entirely
  controlled by CSS: those eight plus `br`, `wbr`, `meter`, `progress`,
  `frame`, `frameset`, `textarea`, `select`.

The generator asserts the first list is a subset of the second, so
`un-replaced` can be *greater* than `un-unusual` and the weaker question is a
`>=` rather than a pair of comparisons. They are keyed **by name and not by
tag id**, because `meter` and `progress` are not names tree construction
tests for and so have no id at all.

Three rules, and each is about the ELEMENT rather than the value — the same
declaration computes differently on an `<img>` and on a `<div>`, and
`dp-parse` is handed a token range with no element attached:

| row | what it says |
| --- | --- |
| `a replaced element's children are not its box's` | what replaces an `<object>` is not CSS's, and the markup inside it is fallback the element is not using — so the subtree is not visited, the shape `display: none` has for a different reason |
| `and it is an inline box among inline siblings` | outer types do reach replaced elements |
| `an outer display type still reaches a replaced element` | `img { display: block }` is block-level |
| `a layout-internal one does not: it is used as inline` | §2.4: `img { display: table-cell }` is an inline box *as if it never had a layout-internal value*, so the table fixup never sees it |
| `and table is not layout-internal, so it is left alone and still atomic` | `table` is an ordinary inner type with a formatting context of its own, so `img { display: table }` stays block-level and grows anonymous blocks around its inline siblings — and its inner type is outside CSS's scope, so the box is atomic and gets no wrapper |
| `contents on a replaced element computes to none` | Appendix B, because removing only the principal box of something CSS does not wholly control is a more-or-less undefined operation |
| `and on an unusual element that is not replaced` | `br` is in the list and is not replaced |
| `and on a form control, which is the same list` | |
| `but a legend reacts to contents normally` | Appendix B says so outright — a legend with `display: contents` is not a *rendered legend*, so it has no magical behaviour to keep |
| `and a button does too` | Appendix B: `button`, `details` and `fieldset` have no special behaviour |
| `an unusual element that is not replaced keeps its children` | which is what separates the two answers |

**`table-non-root` and `layout-internal` are one predicate.** Tables 3 §2.1
calls the eight `table-*` keywords that are not `table` itself
*table-non-root*, and Display 3 §2.4 calls the same eight *layout-internal*.
Two names for one set, from two specs; two predicates would be two places for
the list to drift, and mutation testing is what noticed — the second one's
body was character-for-character the first's.

`bb check`'s probe cycles the unusual kinds over **five** against the display
pattern's eleven, so every combination comes up over fifty-five nodes and
neither pattern can hide the other.

## Markers

CSS Lists 3 §3.1: the marker box is generated by the `::marker`
pseudo-element of a list item **as the list item's first child**, and marker
boxes exist for list items and for nothing else — on any other element
`::marker`'s content computes to `none`.

| row | what it says |
| --- | --- |
| `a list item gets a marker box as its first child` | HTML's sheet says `li { display: list-item }`, so every `<li>` has one |
| `and nothing else does` | |
| `the flag is what asks, not the element` | `display: list-item` on a `<div>` |
| `an INLINE list item has one too` | the `list-item` flag combines with any outer type, so `inline list-item` is a marker on an inline box |
| `an outside marker is not part of the content the anonymous pass groups, and opens a leading block's first line (D1254)` | `<li><p>a</p>b</li>` is `p[marker, 'a'], anon['b']`: not `anon[marker], p, anon['b']`, and since D1254 not `marker, p, anon['b']` either -- CSS Lists 3 §3.5 places it against the first line box, which is the `p`'s |
| `an empty list item still has a marker` | |
| `a summary is a list item` | which is where the disclosure triangle comes from — HTML's sheet says `details > summary:first-of-type { display: list-item }` |
| `a split inline list item has ONE marker, on the first fragment` | one box in several fragments is still one box |

**A marker box is `bf-el` of -2, not -1.** An anonymous box exists because a
formatting context needed one; a marker exists because the document asked for
a list item. A reader that conflated them would style a marker by inheriting
through the wrong parentage. There *was* a `bx-text` constant of -2 here,
unused, beside a comment saying a text box's `bf-el` holds its node — a
signpost pointing the wrong way, now a real one.

**`marks` is a parameter of `attach-run` and not a lookup**, because four
callers want four answers: an anonymous fixup box never has a marker, a
continuation fragment never has one either, and only the element's own first
box does.

Four mutations, each killed by named rows: a block list item getting none
loses five, every fragment getting one loses one, an inline list item with no
block inside getting none loses one, and a marker made but never counted
loses seven.

## The root element's box, and the flex passthrough that is not a rule

CSS Display 3 §2.8 gives the root three rules, and they are about **one
box's display type** rather than about the tree — so a case that is about
them says so in a `root` field of `"outer/inner"`, rather than the shape
notation growing a mark that all sixty-odd rows would then carry.

| row | what it says |
| --- | --- |
| `the root's box always establishes an independent formatting context` | `block/flow-root` — there is no formatting context above the root to take part in, so the distinction `flow` and `flow-root` draw does not exist for it |
| `and contents on the root computes to block, not to nothing` | §2.8 says so outright: a root with no box would leave the document with no box, so the one value that removes a box is the one value the root may not have |
| `and an inline root is blockified` | which the gate checked before by its shape and now checks by its type |

**The flex/grid passthrough for `display: contents` is not a rule, and the
roadmap had it wrong.** The entry said `contents` on a flex item is *ignored*,
because a flex container's children are its items and one that vanished would
change the item list. That was true of the January 2017 Working Draft and was
removed: the current spec has no such exception, and `contents` on a flex or
grid item lifts its children into the container, where they become the items.
The spec's own stylesheet does it — `.wpt-test { display: contents }` inside
a `display: grid` list, so the grandchildren are the grid items.

So `a flex container's child with contents lifts its children into the
container` is the row, and it passed the day it was written: `kids-of`
already lifts, and nothing about a flex container makes it not. There was
nothing to implement, and what the item needed was a reader who checked.

## One corpus, two callers

`pgen` — the generated content — is the CALLER's arena, and this corpus is read
by two of them. The harness here states the resolved content in fields
(`before`, `beforeText`, `content`, `markerText`), because it is about the TREE
and not about reading a `content` value; `bb driverboxtree` runs the same cases
through the real engine, where the answers come from the cascade.

So every case that states generated content also **declares** it: `before: {div:
inline}` with `beforeText: {div: "Q"}` carries the CSS `div::before { content:
"Q" }`. The fields and the declaration have to agree, and the two gates
disagreeing is what says they do not. Twenty-three cases were unskipped in
`bb driverboxtree` that way (D775), and the last three followed (D777, D778):
they state `<img>`, so they declare `content: url(pic.png)` or
`list-style-image: url(pic.png)` and the gate writes a PNG and passes a
`--root`, because a driver with no resolver fetches nothing and an image that
did not resolve is not an image item at all (§3.3). **Nothing is skipped.**

AND A CONTINUATION FRAGMENT OF A GENERATED BOX GETS A PRIME (D781):
`before'[…]` is the far side of a break, because an inline `::before` holding
the element's descendants is broken around a block like any other inline box --
and `before[…] p[…] before[…]` would read as two `::before` boxes, which is a
tree no document can have.

AND `<contents>` IS THE ELEMENT'S DESCENDANTS (D780), which is
`content: contents` on the pseudo-element: `afterText: {div: "<contents>"}` with
`content: {div: "none"}` beside it is the section's own example, and the element
has to say it does not keep them because `contents` is used once per element.

AND A FIELD MAY STATE A LIST, separated by `|` (D779): `beforeText: {p:
"a|<img>|b"}` is three nodes and three boxes, which is what
`content: "a" url(x) "b"` generates. Two strings beside each other are NOT a
list — the host puts `content: "a" "b"` in one text run, and the field states
the resolved nodes rather than the items.

## What it does not cover

- **Collapsible whitespace between blocks.** §9.2.1.1 says the break spans
  block siblings *separated only by collapsible whitespace*, and nome does
  not collapse whitespace yet — the text box is still there, so
  `<span>a<p/> <p/>b</span>` gets an anonymous block holding one space
  between the two blocks. P3.7 is text segmentation; the row is not in the
  corpus because it would be recording the gap as the answer.
- **Out-of-flow.** §9.2.1.1 says *in-flow* block-level, and the parenthetical
  lets out-of-flow elements separate a group. `bf-outer` does not record
  out-of-flow, because nothing in the box tree reads `float` or `position`
  yet, so every block-level box here is in flow.
- **`list-style-position: inside`.** §3.5 makes an `inside` marker an inline
  box at the start of the list item's contents — part of the content the
  anonymous-block pass groups, which an `outside` marker is not. Every list
  item in nome is `outside`, because the initial value is `outside` and the
  only rule that sets `inside` is in HTML's **quirks-mode** block, which the
  sheet declines because the quirks flag does not survive parsing. Two
  deferrals, one chained to the other.
- **The ordinal in a marker.** §3.2 fills a marker box from
  `list-style-image`, `list-style-type` and `content`, and this gate answers
  all three now — but the ORDINAL comes from the implicit `list-item` counter,
  and a case states the resolved string (`markerText`) rather than counting.
  Counters are their own roadmap item.
- **Whether an element actually IS replaced.** HTML says those eight *can
  be*: an `<img>` is replaced when it represents an image, a `<canvas>` when
  it represents embedded content, an `<object>` when it is not showing its
  fallback. Each of those is a question about a RESOURCE, and nome answers
  from the element name alone — so `<object>` never shows its fallback here
  and an `<img>` with no `src` is still an empty replaced box. The resource
  table exists (SPEC §5) and the answer belongs to whatever asks it; the
  roadmap has the item.
- **`<br>` and `<wbr>` as line breaks.** They are in Appendix B's list and
  get its `contents` rule, and HTML's sheet gives them `display-outside:
  newline` and `break-opportunity` — a property nome does not have. A forced
  line break is P3.9's, not the box tree's.
- **Cells that span, and the row/column grid.** §3.3 derives the columns
  from the cells and §3.4 fills in missing ones; the fixup builds the tree
  and the grid is layout's.
- **The header and footer groups' ORDER.** §2.1 moves the first
  `table-header-group` before every other row group and the first
  `table-footer-group` after — which is a layout ordering and not a tree
  one, so the tree keeps document order.
- **Replaced elements and the unusual-elements list** — `<br>`, `<img>`,
  form controls.
- **Markers.** `list-item` is carried as a flag and generates no marker box.
