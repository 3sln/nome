# The cascade

CSS Cascading and Inheritance 4 §6.1 is a six-step sort, and the whole of this
corpus is the claim that nome's single forward pass over a candidate arena
answers what that sort would. There is no vendorable corpus for it — the WPT
cascade tests are written against `getComputedStyle`, which needs the computed
value machinery this item does not have yet — so these are transcribed from the
specification's own steps, one case per step and one per way a step can be got
wrong. Weaker evidence than a standards corpus, and meant to read as such.

A case is a document, a list of stylesheets each with an origin and an
encapsulation context, one element named by `id`, and what each named property
should end up as.

```json
{ "name": "important beats specificity",
  "html": "<p id=t class=c>",
  "sheets": [{ "css": "p.c { color: red } p { color: blue !important }",
               "origin": "author", "ctx": 0 }],
  "on": "t", "want": { "color": "blue" } }
```

`bb cascade` exits non-zero on any failure. 69 cases, 70 assertions.

**What it prints is the winning declaration's value**, read back out of the
sheet the winner names. A winner reported as a row index would be a test of the
harness's bookkeeping; a value is a test of the cascade.

**And every case's whole document is cascaded twice** (D1104): once as the
hosts did it before HK.6 -- every element against every sheet with
`cc-collect-as`, the writing mode folded from each winning declaration's text,
every declared property's overall, per-origin and per-layer winner, and each
pseudo-element its own walk -- and once by `nome.cascadeloop`, the loop the
hosts call now. The element arena and all five pseudo-element arenas must agree
cell for cell (`kin/scripts/cascadewalk.go`, which `bb computed` runs over its
own corpus too). `a child folds a logical name through the writing mode it
inherits` exists for that comparison: its `want` is about the parent, and the
child's fold through an INHERITED mode is what the two walks must agree on.

## The steps, and which case is each one

The first four steps of §6.1 — origin and importance, context, specificity and
order of appearance — pack into an integer, and the corpus is mostly the claim
that packing them did not lose an ordering.

| step | the case |
| --- | --- |
| origin | `author beats user`, `normal author beats normal ua` |
| importance **reverses** the origins | `important user beats important author`, `important ua beats important author` |
| importance outranks everything below it | `important author beats normal author however specific` |
| encapsulation context | `a normal outer context wins`, `an important inner context wins` |
| element-attached styles | `an inline style beats an id`, and the five rows below it |
| layer | `a later layer beats an earlier one`, and the seventeen rows below it |
| specificity | `specificity beats order`, and `…the other way round` |
| order of appearance | `order breaks a specificity tie`, `the last of two identical wins`, `later in the same block wins` |

The two origin rows are written twice over, `author beats user` and
`author beats user whatever the order`, because an implementation that sorted
by nothing but the row index would pass the first one and fail the second.

`a normal outer context wins` and `an important inner context wins` are the
pair -- and since D860 they are asked about the HOST, `#host` from the document
against `:host` from its shadow tree, because that is an element both rules can
REACH. They were written against a `<p>` inside the shadow tree, which a
document rule cannot match at all (CSS Scoping 1 §3): until D860 no sheet was
confined to its tree, so the document's `p` reached in and the case measured a
cascade step on a match that should not have happened. The pair: SPEC follows §6.1 in reversing the context comparison for important
declarations, exactly as importance reverses the origins, so a single
comparison that did not flip would answer one of those two rows wrongly. Both
were seen red against a rank that omits the flip.

## Specificity is the *matching* member's

`a selector list takes the matching member's specificity` and
`and not the other member's` are one question asked from both sides. A rule
written `#other, p { … }` applies to a `<p>` with the specificity of `p`, not
of `#other` — §6.1 is about the selector that matched, and a rule is a list of
selectors, so an implementation that takes the whole rule's highest
specificity gets one of those two rows wrong whichever way it leans.

## The `style` attribute is a tier, not a specificity

The six inline rows are one claim each about where step 3 sits, and between
them they pin it from above and below:

| case | what it says |
| --- | --- |
| `an inline style beats an id` | the tier is above every author rule, however specific |
| `an inline style loses to an important author rule` | and below importance, which is step 1 |
| `an important inline style beats an important author rule` | the tier applies within importance too |
| `an important inline style loses to an important user rule` | an inline style is an **author** declaration, so importance still reverses past it |
| `an inline style beats a normal user rule` | and beats a normal one, which is the same rule the other way up |
| `an inline style loses to an important rule from an inner context` | the tier is below the encapsulation context — the order the spec lists and not the order a reader guesses |

`later in the style attribute wins` and
`an invalid inline declaration never applies` are the two rules that are not
about the tier at all: an attribute is a declaration list, so the same order
and the same validity pruning apply inside it.

`a brace in a style attribute is a bad declaration` is what says the attribute
is parsed as a **declaration list** rather than as a stylesheet. CSS Style
Attributes says so, and the difference is visible: as a stylesheet
`color: teal; p { color: blue }` is two qualified rules and answers nothing,
as a declaration list it is one good declaration and one bad one. That row was
checked against a `build-style` that pushes a rule-list job, and it goes red
along with `later in the style attribute wins`.

The last two rows are the absences — no attribute at all, and an attribute on
a *different* element — because the tier is high enough that a harness bug
which collected the wrong element's `style` would otherwise pass everything.

**The fixtures used to carry an inert `style="color: teal"`** on the element,
written before anything collected it. Making the tier live turned seventeen
assertions red at once, all correctly: an inline declaration beats a normal
author rule, which is what almost every case was about. It was removed from
the twenty-three original cases rather than worked around, and the inline
question is asked by the eleven rows that are about it.

## At-rule conditions

`@media (min-width: 40em) { p { color: red } }` contributes that `p` rule only
when the condition holds. Until this landed the cascade collected every style
rule it could reach, so a rule inside `@media print` applied to a screen — a
wrong answer rather than a missing feature, and this file said so.

| case | what it says |
| --- | --- |
| `a false media condition contributes nothing` | and `and a true one contributes` |
| `a width query against the viewport` | and `…when it does not hold` |
| `a false ancestor loses everything under it` | the mark propagates down |
| `and a true ancestor keeps a true child` | and only when it should |
| `a media query that does not parse is not all` | Media Queries 4's own wording |
| `a supports condition that holds` | and `and one that does not` |
| `a supports condition on an unknown property` | which is false, not an error |
| `not inverts a supports condition` | the operator |
| `a layer inside a false media block declares nothing that applies` | conditions and layers compose |
| `an at-rule with no condition is not conditional` | `@layer` and `@font-face` always let their contents through |

**A mark, not a prune.** Unlinking a false at-rule's subtree would need nothing
downstream told, and is wrong for one reason: SPEC §5.3 rule 7 caches the
*parsed* sheet, and a medium is not a property of a sheet — the same parsed
stylesheet is asked about a page and a screen. Pruning would bake one answer
into a shared arena.

Two mutations, each killing several rows: ignoring the mark loses six, and
dropping the ancestor propagation loses five. A third — removing the check on
`parse-media`'s answer — kills nothing, and that is worth recording rather than
dressing up: `parse-media` already turns an unparsable query into `not all` by
itself, so the check guards a different case and `bb media` is what stands over
the one the row exercises.

`an at-rule with no condition is not conditional` was written first as
`p { color: blue } @layer x { p { color: red } }` and expected `red`. That was
testing the *layer* rule, not the condition one — D201 says unlayered beats
layered, so `blue` was right. The row now has no unlayered rule to compete
with.

## What is not a candidate

`an invalid declaration never applies` and
`a declaration for an unknown property never applies` are the boundary with
D175: validity is decided by a pass over the parsed sheet, before anything is
cascaded, so a declaration whose value its property cannot take is not a
candidate at all. The harness therefore prunes each sheet with `values/check-sheet`
before collecting from it — and the invalid-declaration case is what says the
pruning is load-bearing rather than decoration, because without it the invalid
declaration is the later one and wins.

## Document order is the rule tree, not the arena

`a rule inside a media block is where it is written` and
`two blocks deep is still where it is written` are the two rows that found a
bug, and the bug is worth stating because it is invisible from the cascade's
side. `sheet/build` works through a worklist, so an at-rule's body becomes a
later job and its rules are numbered *after* rules that come later in the
source. With
`@media all { p { color: red } } p { color: blue }` the red declaration has the
higher index, so a cascade that read the arena in index order — as this one
did — answered `red` where every browser answers `blue`.

The fix is to descend `rf-first-kid` / `rf-next` and climb `rf-parent`, which
is document order by construction and needs no stack, because the tree has
parent pointers. `and a later media block is later` and
`and a rule after a block is after everything in it` are the mirror rows: they
pass either way, and they are here so that a future change which fixes the
first pair by inverting something is not silently accepted.

## `@layer`

Step 5, and the one step whose *order* has to be worked out rather than read
off a declaration. A layer is a name, the names form a tree, and CSS Cascading
5 §6.4.2 says how the tree flattens:

> Cascade layers are sorted by the order in which they first are declared,
> with nested layers grouped within their parent layers before any unlayered
> styles of the parent.

which is a **post-order** walk — a layer's sublayers come before the layer's
own declarations, and the sheet's unlayered declarations come after every
layer.

| case | what it says |
| --- | --- |
| `an unlayered rule beats a layer however late the layer is` | unlayered is the top slot |
| `an important layered rule beats an important unlayered one` | and importance reverses that, with nothing special-cased |
| `a later layer beats an earlier one` | later wins, normally |
| `importance reverses the layers` | earlier wins when it is important |
| `and the order is the layer's, not the block's` | the slot comes from where the layer was **named**, not where the block sits |
| `the statement form fixes the order` | which is what `@layer b, a;` is for |
| `a layer declared twice keeps its first position` | "first are declared" |
| `a layer beats specificity` | step 5 is above step 6 |
| `an inline style beats a layer` | and below step 3 |
| `the origin outranks the layer` | and below step 1 |
| `a nested layer sorts before its parent` | the post-order, from the inside |
| `and before a sibling of its parent declared later` | and the part of it a flat declaration order gets wrong |
| `a dotted name is the same layer as a nested block` | `@layer a.c` and `@layer a { @layer c }` are one layer |
| `an anonymous layer is its own layer` | `@layer { }` twice is two layers |
| `and an anonymous layer is never merged with a named one` | which a name length of -1 is what says |
| `a layer name is case sensitive` | a layer name is a `<custom-ident>`, unlike the at-keyword above it |
| `a layer inside a media block is still a layer` | the scan is the document-order walk, not an arena walk |
| `two sheets in one origin share a layer` | a layer belongs to an **origin**, not to the sheet that named it |

**`an anonymous layer is its own layer` is written with `!important`**, and
that is deliberate rather than decorative. Two anonymous layers that had been
wrongly merged into one would still answer `blue` for two normal declarations,
because a tie inside one layer goes to the later row — so the row would pass
while saying nothing. Importance reverses the layer order, so the earlier of
the two has to win, and only keeping them apart gets that right. Writing it
the obvious way is what turned up the actual bug: `@layer { }` was answering
*unlayered*, because the path reader returns -1 for an empty prelude and
nothing had asked what a block should do with that.

Six mutations were run against this section and each is killed by a named row:
the importance flip removed, the post-order flattened to declaration order,
interning made to never merge, the unlayered slot moved to the bottom, the
name comparison made case-insensitive, and an unnamed block made unlayered.

## Ties

`the last of two identical wins` is the tie rule, and it is the one mutation
that has to be written by hand to defeat: every question the forward walk asks
has the later candidate on the left, so the answer on an exact tie is what
decides. Making the comparison answer "no" on a tie turns that row red and
nothing else, which is how it was checked.

## A pseudo-element's cascade is its own

Thirteen cases carry a `pseudo` field — `"pseudo": "before"` — and what they ask
for is what the cascade decided for **that pseudo-element of that element**,
which is a different question from the element's own. `p { color: red }`
contributes *nothing* to that `p`'s `::before`, so the answer there is empty and
not `red`; what a pseudo-element inherits is the computed-value stage's and is
not asked here.

Three of the thirteen are about what a pseudo pass must *not* take:

* a **`style` attribute** is the element's, so `style="color: red"` says nothing
  about `::before`;
* a **logical name** folds through the *element's* writing mode, because a
  pseudo-element inherits it — `writing-mode: vertical-rl` on the `p` makes
  `margin-block-start` on its `::before` a `margin-right`;
* a pseudo-element **this build does not have** answers nothing rather than
  answering `::before`'s or the element's.

The rows were written at D732, when `cc-collect-as` gained the parameter that
says which pseudo-element to collect as, and had nothing to answer them until
D773 gave both hosts a `pseudo_winner` — so `bb driverdocs cascade` was red for
eight of them for forty decisions. D772 named that; D773 closed it.

## What it does not cover

- **`@import … layer(name)`**, which declares a layer from the importing
  sheet. Nothing follows an `@import` yet, so there is no imported sheet to
  put in one — P2.20's.
- **`revert-layer`**, which is a value rather than an ordering and so is
  answered where `revert` is — `test/computed/README.md` has its nine rows.
  What the cascade owes it is `cc-winner-at`, the winner among the
  candidates of one RANK, which is one layer's own winner the way
  `cc-winner-in` is one origin's.
- **Transitions and animations**, which are origins in their own right.
- **`inherit`, `initial`, `unset` and `revert`**, which are the step *after*
  this one: the cascade names a winning declaration, and turning that into a
  value is P2.18's.
- **`@container`**, whose condition is not evaluated and whose contents keep
  applying. A container query asks about an element's container, which needs
  layout — phase 5 — so there is nothing to ask yet. Answering `false` is the
  other choice and it is worse: it would silently drop content that belongs
  on the page.
- **A declaration written after a nested rule.** CSS Nesting keeps source
  order between a parent's declarations and its nested rules, and the arena
  does not: a rule's declarations are one list, so `p { color: red; & { color:
  blue } color: teal }` loses the fact that `teal` comes last. The pre-order
  walk puts every parent declaration before every nested one, which is right
  whenever the nested rules come last and wrong otherwise.
- **Multi-sheet order**, in the sense of where a `<link>`'s sheet sits relative
  to a `<style>`'s. The corpus fixes it by listing the sheets in an order; what
  a document's order actually is belongs to the resolve stage.

## The page context

`page.json` is the same claim for `@page` rules -- css-page-3 §4.4 -- and a page
is not an element: there is no document, no selector and no inline style. A case
is a list of stylesheets, five facts about one page, and what each named property
should end up as.

```json
{ "name": "specificity beats order",
  "sheets": [{ "css": "@page :first { margin-top: 1in } @page { margin-top: 2in }",
               "origin": "author" }],
  "page": { "name": "", "first": 1, "blank": 0, "left": 0, "right": 1 },
  "want": { "margin-top": "1in" } }
```

`page.name` is the page's own name, which `@page narrow` matches; `first`,
`blank`, `left` and `right` are the four facts §4.2's pseudo-classes ask about.
The expected value is the winning declaration's text, sliced out of the sheet it
came from, so every case reads as a claim about which one won.

**THE LOSING RULE IS WRITTEN LAST** wherever a case is about a rule that should
NOT contribute -- an invalid prelude, a failed media query. A rule that wrongly
contributes has no specificity, so it loses the tie to a good rule written after
it: putting it first would hide exactly the mistake the case is for.

### The used margins

A page case may add a `used` block, which takes the cascade's answer one step
further: the winning declaration is a token range, `pcx-used` makes it a number
against the page context, and `pz-resolve` is css-page-3 §3's ladder.

```json
"used": { "axis": "inline", "width": 38400, "height": 51200, "size": "auto",
          "want": { "start": 6144, "size": 26112, "end": 6144, "block": 38400 } }
```

`axis` picks which two margins are read -- `margin-left`/`margin-right` for the
inline axis, `margin-top`/`margin-bottom` for the block one -- and with them the
PERCENTAGE BASIS, which is the width in one axis and the height in the other.
That is §3's rule and not CSS 2.1's for an element, so the pages here are not
square and the same `10%` appears in both axes. Widths are 1/64 of a pixel: 38400
is 600px, and one inch is 6144.

`size` is `auto` or a number, because parsing the `size` property is still open;
`block` is the containing block the ladder resolved against, which the
over-constrained case MOVES rather than losing a margin.

### The margin boxes

A page case may name a `box`, and then it is that page-margin box's context
being cascaded rather than the page box's:

```json
{ "name": "the specification's own example",
  "sheets": [{ "css": "@page :blank { @top-center { content: none } } @page :right { @top-center { content: \"Preliminary edition\" } }",
               "origin": "author" }],
  "page": { "name": "", "first": 0, "blank": 1, "left": 0, "right": 1 },
  "box": "top-center", "want": { "content": "none" } }
```

That case is css-page-3 §4.4's own example, and its conclusion is the spec's:
*due to the higher specificity of `:blank` over `:right`, the top center header
is removed even if `content: none` comes before* the other. A margin box ranks by
the PAGE selector's specificity, so the case next to it -- the same sheet on a
page that is not blank -- gets the other answer.

The sixteen names are listed in the harness and DERIVED in the module from seven
words, which is the same order stated twice; `notMarginBoxes` is the other half
of that claim, and every name in it is a spelling the structure refuses rather
than one the list happens to omit.

### `size`

A page case may add a `pagesize` block, and then the winning `size` declaration
is parsed by css-page-3 §7.1's grammar:

```json
"pagesize": { "kind": "definite", "width": 52224, "height": 67584, "landscape": 0 }
```

`kind` is `auto`, `definite` or `invalid`. **`size` is a DESCRIPTOR and not a
property**, so it has no row in the property table and its candidates land in
the -1 bucket -- which is why a `pagesize` case declares no other unknown name.

The numbers are 1/64 of a pixel. `letter` is 8.5in × 11in and an inch is 96px,
so 52224 and 67584 are exact; `A4` is 210mm × 297mm and a millimetre is 96/25.4,
so 50797 and 71841 are rounded -- and it is `pz-to-units` doing the rounding,
which `bb pagesize` gates over all thirteen sizes independently.
