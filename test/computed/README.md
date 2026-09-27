# The specified value

The cascade answers *which declaration wins*. That is not yet a value, and CSS
Cascade 5 §7 is the two reasons why: the winner may be a **CSS-wide keyword**,
which is an instruction about where the value comes from rather than a value,
and there may be **no winner at all**, in which case the property either
inherits from the parent or takes its initial value — and which one it does is
a fact about the property.

Both of those are walks up the tree, and this corpus is the claim that they are
the *same* walk. A case is a document, a list of stylesheets each with an origin
and a context, one element, and what each named property's specified value
should be.

```json
{ "name": "unset on an inherited property is inherit",
  "html": "<html><body><div id=a><div id=b><p id=c>t</p></div></div></body></html>",
  "sheets": [{ "css": "#a { color: red } #c { color: unset }",
               "origin": "author", "ctx": 0 }],
  "on": "c", "want": { "color": "red" } }
```

`bb computed` exits non-zero on any failure. 115 cases, 172 assertions.
**It is the SPECIFIED-value gate**, which is what its name is about and what
decides where a rule belongs: a registered custom property's *computed* value
depends on its syntax and wants a length context per element, so that check
lives in `bb absolute` and this gate sees such a value as written.

There is nothing vendorable here for the same reason `test/cascade/README.md`
gives: WPT's inheritance tests read a value back out of a live document through
`getComputedStyle`, and nome has neither a CSSOM nor, yet, a computed value.
So these are transcribed from §7, and are weaker evidence than a standards
corpus.

**What is printed is a declaration or an initial value**, whichever the answer
is — the declaration as the author wrote it, the initial value as the property
table spells it. So a row reads as CSS rather than as a row index, and a
harness that lost track of which sheet a winner came from would not pass by
accident.

## The six moves

Every case is one move of a two-part state: which element, and which origin to
look below.

| the winner is | the move |
| --- | --- |
| nothing | the parent, if the property inherits; else the initial value |
| an ordinary value | stop — this is it |
| `inherit` | the parent, whether the property inherits or not |
| `initial` | stop — the initial value |
| `unset` | `inherit` or `initial`, decided by the property |
| `revert` | the *same* element, below this origin |

`an inherited property with no declaration takes the parent's` and
`inherit takes the parent's` are the same branch in the code, deliberately.
§7.1 says the specified value of an inherited property with no cascaded value
*is* the parent's computed value, so writing them separately would have been
two chances to disagree with each other.

## The two rows that say what `inherit` is not

`inherit works for a property that does not inherit` and
`inherit takes the parent's value, not the nearest ancestor's` are one question
from both sides, and the second one is the one worth reading. With
`#a { width: 3px }` and `#c { width: inherit }`, the answer is **`auto`** — the
initial value. `width` does not inherit, so `#b`'s own specified value is the
initial one, and that is what `#c` inherits. The `3px` on `#a` never reaches it.

That row was written expecting `3px` and was wrong; the code was right. It is
kept because an implementation that searched ancestors for a declaration rather
than reading the parent's resolved value would pass every other row here.

## `revert`

Six rows, and they pin the one thing that makes `revert` different from the
other four keywords: it moves *down an origin* rather than *up the tree*.

| case | what it says |
| --- | --- |
| `revert rolls back to the previous origin` | the move |
| `revert skips the origin it was written in` | including a declaration that would otherwise have won |
| `revert past two origins` | it is the previous origin, not always the UA one |
| `revert with nothing below it inherits` | with nothing to revert to it behaves as `unset` |
| `revert with nothing below it and nothing to inherit is initial` | and the rest of `unset` follows |
| `revert in the ua origin has nothing below it` | the bottom of the stack |
| `revert to a declaration that is itself inherit` | what it rolls back to is a declaration like any other, so the walk re-enters |

## The index, which is an optimisation and not a meaning

Every lookup in the style arena fixes an element and a property, and there is
one lookup per (element, property) per step of the walk — so a scan over the
whole arena makes the cascade quadratic in the document. `sv-index` builds a
chain per (element, property), which is the only key any reader has.

**The scan is the definition.** An empty index arena means "scan", every
reader goes through the *same loop* either way — `sv-first` and `sv-step` are
the only difference between the two traversals — and `sv-agree` asserts they
answer identically for every key the arena holds. The harness calls it on
every case, so the index can never quietly become the meaning. That is also
what makes it true that it was "added without any caller noticing": a caller
that passes an empty arena gets exactly the old behaviour.

**It found a duplicate the scan had been hiding.** The harness collected every
custom property twice — once because the case asked about it, once because
every custom property is collected for `var()` — so two rows in the arena
shared a key. The walk took the first and the index took the other, and
`sv-agree` said so on the first run. The arena's contract is one row per key;
the harness now keeps it.

**And a probe that was mixing a misaligned arena.** `cells-drop` takes a cell
count and `sv-count` answers rows, so the identity probe had been restoring
the arena to *one eighth* of its intended length and every row after the
first straddled two. Four languages agreed on the resulting number, which is
all the probe was ever asked, so nothing went red — `sv-agree` walks the arena
row by row, read a rank where a property goes, and indexed off the end of the
property table in all four.

The bucket count is a power of two and the hash is masked, because **a custom
property's key is negative**: `bit-and` against a power of two less one keeps
the low bits of a two's-complement integer, which is the same answer in all
four languages. That is the one part of the index that could differ between
them, so the probe asks it.

`revert` is why the style arena holds **more than one kind of row**: the
cascade's winner for an element and property, each origin's *own* winner, and
— for `revert-layer`, below — each *layer's* own winner. The second and third
kinds exist for nothing else. It is also why the candidate arena now carries
its origin as a field rather than leaving it to be unpacked from the rank — the
rank packs origin and importance into one precedence, and inverting a six-way
mapping on every lookup is a thing that can be got wrong.

**The ceiling is exclusive, and that is what makes the loop terminate.** When
that was mutated to inclusive, the gate did not go red — it *hung*, because
`revert` found its own declaration again and set the ceiling to the same value
forever. A gate that hangs says less than one that fails, so the walk now
checks that the ceiling strictly falls instead of assuming it. With the check
in place the same mutation turns three rows red.

## `revert-layer`

CSS Cascading 5 says `revert-layer` "rolls back the cascade similar to
`revert`, except it works by cascade layer rather than by cascade origin", and
that sentence is the implementation: the specified-value walk gained a *second*
ceiling, on the layer rather than on the origin, and the two moves are the same
move one dimension apart. A layer is not a number the cascade keeps on its own
— it is the bottom thousand of the **rank** — so "the winner of one layer" is
the winner of one rank, and the style arena keeps one row per distinct rank the
way it already keeps one per origin.

| case | what it says |
| --- | --- |
| `revert-layer rolls back to the previous layer` | the base case |
| `revert-layer rolls back to the NEAREST earlier layer` | of three layers it takes the second, not the first |
| `revert-layer skips a layer that declared nothing` | "previous layer" means the previous layer *with a declaration* |
| `revert-layer steps back one layer at a time` | what it lands on is a declaration like any other, so the walk re-enters |
| `an unlayered revert-layer rolls back to the last layer` | unlayered styles are the *top* slot, so there is a layer below them |
| `revert-layer with no layer below it is a revert` | when the layer dimension runs out, the origin one is what is left |
| `revert-layer with nothing below it at all inherits` | and then the rest of `revert` follows |
| `an important revert-layer rolls back to the LATER layer` | importance reverses layer order, so "earlier" is the later-written layer |
| `an important unlayered revert-layer has no layer below it` | the same reversal, seen from the other end: important unlayered is the *bottom* slot |

**Two of those rows are the whole reason the keyword needed no special case.**
`ly-unlayered` is the top layer slot and `cc-rank` reverses the slot for an
important declaration, both of which were already there for the cascade's
ordering — so "the previous layer" is `<` on the rank's bottom slice and
nothing in the walk knows that unlayered styles or `!important` exist.

Answering it as `unset` instead — the tempting shortcut — turns eight of the
nine red. Answering it as `revert` — the *plausible* shortcut, and what the
code did before this — turns six red and leaves the three that genuinely are
a `revert`.

## Shorthands

A shorthand has no cascaded value of its own — CSS Cascading 5 §2 makes it a
way of writing several declarations at once — so `margin: 1px 2px` is turned
into four declarations *before* anything is collected, and `margin` stops
being a declaration at all.

| case | what it says |
| --- | --- |
| `one value goes to all four sides` | the 1-to-4-value rule, from the top |
| `two values are block then inline` | and the part of it that is not obvious |
| `three values put the third on the bottom` | and the part that is genuinely odd |
| `four values are top right bottom left` | and the plain case |
| `a pair shorthand gives one value to both` | `gap: 1px` |
| `and two values one each` | `gap: 1px 2px` |
| `a pair whose syntax names its longhands` | `place-items`, whose order the syntax states outright |
| `inset is a box shorthand over four differently named longhands` | the order comes from the names, and `inset`'s are `top` / `right` / `bottom` / `left` |
| `a shorthand with no generic shape is left alone` | `flex` keeps its declaration and nothing downstream sees it — a missing style, not a wrong one |

## `||`, where the grammar decides which component is whose

`border-top: 1px solid red` is three components in **any order**, and which
one belongs to which longhand is not a question about position. It is a
question about the longhands' own grammars — and `nome.values` has already
compiled those and can already answer it: `match-node` replaces a *set* of
input positions with the set reachable from it, so starting it somewhere other
than nought asks "how far can `border-top-style` get from here". That is the
whole of the rule, and there is no second opinion anywhere about what a
`<line-style>` is.

| case | what it says |
| --- | --- |
| `a ||` shorthand hands each component to the longhand that takes it` | `border-top: 1px solid red` |
| `and the order the components were written in does not matter` | `border-top: red solid 1px` is the same three declarations |
| `an omitted component is the longhand's initial value` | `border-top: solid` sets the colour to `currentcolor` |
| `which beats an EARLIER longhand rather than leaving it standing` | the point of the previous row: `border-top-width: 5px; border-top: solid` is `medium` |
| `and loses to a LATER one` | and the other side of it |
| `a ||` shorthand of shorthands reaches the sides` | `border: 2px dashed` — `border-width` is itself a box shorthand |
| `list-style: none sets BOTH the type and the image` | the one sentence css-lists has that the grammar does not |
| `and it still sets both beside another component` | `list-style: none inside` |
| `a list-style value only one longhand takes goes only there` | `square` is a `<'list-style-type'>` and nothing else |
| `and the rule does not fire when there is nothing ambiguous` | `list-style: square inside` has one reading and never reaches it |
| `text-decoration expands into FOUR longhands` | including the `thickness` mdn's array forgot |
| `a text-decoration-line of several keywords is one run` | `underline overline` is one component run, not two longhands |
| `and the omitted ones take their initial values` | `solid`, `currentcolor`, `auto` |
| `a shorthand whose syntax is an ALIAS gets the same rule` | `border-block` is `<'border-top'>` and nothing else |
| `and it reaches the sides through its own box shorthands` | `border-inline` → `border-inline-width` → the two sides |
| `a one-sided logical border too` | `border-block-start` |

**An omitted longhand is a declaration, not an absence**, and that is the row
that earns the empty value range. `border-top: solid` has to *beat* an earlier
`border-top-width: 5px` rather than leave it standing, which is the one thing
a shorthand is defined to do — so the omitted longhands become declarations
whose value is a range of nothing, and `values/decl-wide` reads a range of
nothing as `initial`. Skipping them instead turns two rows red.

**An empty value range is `initial` to the cascade and *invalid* to the
validity pass**, and those do not conflict because of the order the two run
in: `scrollbar-gutter:` with nothing after it is a declaration an author can
write, WPT asks about it, and it is invalid — and the expansion that makes
empty ranges runs after that pass has pruned. No declaration is ever read both
ways.

**An ambiguous value is left alone**, and `solve` counts the partitions rather
than stopping at the first so that it can tell. Taking the first instead turns
a row red.

**Except where a spec has a sentence about it**, which so far is one:
`list-style: none` sets *both* `list-style-type` and `list-style-image` to
`none`. `none` matches both grammars and the two readings differ in what the
other longhand gets — under one of them the type is left at `disc` — so the
grammar cannot choose and css-lists does. It is written as the spec's sentence
rather than as a tie-break: the search is re-run with `list-style-image` ruled
out, which is what forces the `none` onto the type, and the image is then
given the same run back *only if its own grammar accepts it*. So
`list-style: square` leaves the image alone, and only a value both could have
taken goes to both. Turning the rule off turns three rows red.

**A "cannot say" from the matcher refuses the whole expansion.** An unchecked
terminal means nome does not know how many readings there are, and how many
readings there are is the thing being counted — so it is not a clean no.
No row reaches it today: none of the eleven `||` shorthands has a longhand
whose grammar touches one of the seven unchecked terminals, and swapping the
two tests turns nothing red. It is written that way round because the other
way is wrong the moment one of them does.

**Where the longhands land is the whole difficulty**, and three rows are about
nothing else: `a longhand after a shorthand wins`,
`and a shorthand after a longhand wins`, and
`a shorthand in an earlier rule loses to a longhand in a later one`. Order of
appearance is the row index, so the four longhands have to go exactly where
the shorthand was. Making the expansion append to the rule instead turns the
first of those red.

Their order *among themselves* is not observable, and mutation testing said
so: they are four different properties, so no cascade comparison ever puts two
of them against each other. That is recorded in the code, because the comment
there originally claimed the reverse iteration mattered for the order and it
does not — it matters for needing one fewer variable.

`a shorthand is not itself a declaration any more` looks like it asserts
nothing, and does not: `margin`'s own initial value is empty — the property
table says *see individual properties* by saying nothing — so an empty answer
means the cascade found no candidate for `margin`. A shorthand that survived
expansion would answer `1px`.

### The order is derived, and mdn does not have it

mdn/data records *which* longhands a shorthand names. It does not record in
what order a multi-value shorthand assigns to them, **and its array is not
that order**: `margin` comes back bottom, left, right, top — alphabetical —
and `inset` comes back top, bottom, left, right, which is neither alphabetical
nor the value order. A cascade that walked that array would put `margin: 1px
2px`'s second value on the left.

So `kin/scripts/properties.py` derives the order from a rule it states and
asserts, and emits the list in value order for the shapes it recognises — 8
box shorthands and 25 pairs. Reading mdn's array directly instead turns 13
assertions red, which is what says the rule is load-bearing.

## Custom properties and `var()`

A custom property is a declaration whose name begins `--`. `nome.values`
already kept one whatever its value said — a custom property has no grammar to
fail, which is the point of it — and already treated a value containing
`var()` as undecidable rather than invalid. What was missing was that it
**cascades by name**: `propname/property-row` answers -1 for a name with no
row, which is right for `colr: red` and wrong for `--a: red`, because then
every custom property shares the key -1 and `--a` and `--b` fight over one
winner.

So the names are interned and each gets a key of its own, `-2 - index`. That
number keeps every existing test intact: `>= 0` still means a property the
table knows, `-1` still means a name CSS has not got, and everything below is
a custom property — so `shorthand`'s refusal to expand a negative property and
`values`'s refusal to grammar-check one keep working without being told about
any of it.

| case | what it says |
| --- | --- |
| `a custom property cascades by name` | two names, two answers |
| `and two names do not share a winner` | from different rules, so the key is doing the work |
| `a custom property name is case sensitive` | `--a` and `--A` are two properties — the one thing about them that surprises people who have read the rest of the spec |
| `a custom property inherits` | all of them do, without exception |
| `the later declaration of one name wins` | the ordinary cascade |
| `and the cascade decides it like any other property` | including `!important` |
| `a custom property keeps a value no property would take` | no grammar to fail |
| `a name nothing declared has no key` | and reads as an unknown property, correctly |

**Substitution is text surgery and it is the host's.** A `var()` in one sheet
may name a custom property declared in another, so the replacement tokens come
from a different `Blob` — and a token record is an offset into one blob, so a
spliced stream would have to say which blob each token came from. kin says
*which* `var()`, what it names and where its fallback is; the harness splices
and re-tokenizes. The same division D190 made for the expansion loop and D208
for the font size.

| case | what it says |
| --- | --- |
| `var reads a custom property` | the substitution |
| `var reads an inherited one` | across elements |
| `var inside a custom property` | and recursively |
| `var with a missing property takes the fallback` | and `…ignores the fallback` when it is not missing |
| `a fallback is everything after the first comma` | `var(--nope, 1px, 2px)` falls back to `1px, 2px`, which is CSS Variables' own wording — asked of a *custom* property, because `width: 1px, 2px` is a value `width` cannot take and the re-check below would unset it |
| `a fallback may itself be a var` | so the fallback is substituted too |
| `var with no property and no fallback is invalid at computed-value time` | not dropped — `unset`, which is a different thing |
| `a var in the middle of a value` | `calc(var(--a) + 1px)` is spliced in place |
| `var is case insensitive but the name is not` | `VAR(--a)` reads `--a`; `var(--A)` does not |

`a cycle is invalid at computed-value time` and `a self reference is a cycle
too` are why the depth is bounded. `--a: var(--b)` with `--b: var(--a)` is
legal CSS to *write*, and an engine that followed it would not stop.

### The substituted value is checked again, and an invalid one is `unset`

CSS Variables says a declaration containing a `var()` has its grammar
**assumed** valid at parse time — what the `var()` stands for is not known yet
— and is syntax-checked at computed-value time instead. So the substituted
text goes back through `values/check-value`, the same pass the stylesheet went
through, and a value the property cannot take makes the declaration *invalid
at computed-value time*.

**Which is `unset`**, in the spec's own terms: the property's inherited value
if it inherits, its initial value otherwise. That is the observable part, and
it is what makes the rule checkable rather than a diagnostic — so the walk
recurses on the *parent* rather than answering a code.

| case | what it says |
| --- | --- |
| `a substituted value the property cannot take is invalid at computed-value time` | `width: notalength` |
| `and on an INHERITED property that means the parent's value` | the parent's `red`, not black and not a diagnostic |
| `a substituted value the property CAN take is kept` | the check is a check and not a refusal |
| `the re-check is the property's own grammar, not a guess` | `width: 3` is a number, and `width` does not take one |
| `and a custom property takes anything, so it is not re-checked` | it has no grammar to fail |
| `a cycle on an inherited property is the parent's value too` | the three ways in all end in the same place |

**Only a declaration that had a `var()` is re-checked.** Every other one was
checked at parse time by the same function, and asking twice could only
disagree with itself. Whether it had one is asked through `custom/var-at`
rather than by looking for three letters — a function name is
case-insensitive, so `VAR(--a)` is a `var()`, and the row that says so caught
exactly that mistake.

Turning the re-check off turns three rows red here and one in `bb absolute`.

**The style arena has to hold every custom property**, whether the case asks
about it or not, because a `var()` in any other declaration may read one. That
is the same shape as `bb absolute` always collecting `font-size`, and it was
the same bug twice: a style arena holding only what was asked about cannot
answer a question that reaches sideways.

### `@property`, which is the exception CSS Variables left room for

"Every custom property inherits and its initial value is the
guaranteed-invalid one" is what CSS Variables says for an **unregistered**
property, and `@property` is how one stops being unregistered. The
registration is a fact about a *name* — `@property --a` in one sheet registers
the property `--a` in another declares — so it lives in the custom-property
name registry rather than beside the rules it was written in, and
`nf-inherits` is **-1 for an unregistered property**: not "unknown" but the
complete answer "yes", which is why the code was correct before `@property`
existed at all.

| case | what it says |
| --- | --- |
| `@property inherits: false stops a custom property inheriting` | the flag reaches the specified-value walk |
| `and inherits: true is the ordinary behaviour` | the same rule, the other way |
| `a registered initial value is what an undeclared one reads` | `var(--w)` with nothing declaring `--w` |
| `and an unregistered one is the guaranteed-invalid value` | which is `unset`, not an initial value |
| `@property with no inherits descriptor registers nothing` | both descriptors are required |
| `@property with no syntax descriptor registers nothing` | and so is that one |
| `initial-value may be omitted only for the universal syntax` | `syntax: "<length>"` without one is invalid |
| `and omitting it with the universal syntax is allowed` | `syntax: "*"` may |
| `a later @property of the same name wins` | in document order |
| `@property takes one name and a prelude that is not one registers nothing` | `@property --w, --x` registers neither |
| `an inherits descriptor that is not true or false registers nothing` | a required descriptor with a value it does not take is not a descriptor it has |

**It is read before the validity pass**, which is the one thing in the sheet
pipeline that does not come after it: a descriptor is not a property, so the
prune drops `syntax`, `initial-value` and `inherits` as unknown properties —
right for a style rule, and it would leave nothing to register.

**An at-keyword's name is its span less the `@`**, and that is what made the
first draft of the scan find nothing at all: an at-rule's name token is not an
IDENT and its first code point is the `@`.

**A dimension is three tokens over the same bytes** — the dimension, then its
unit, then an integer marker over just the digits — so reading a descriptor's
value as "the last token's end" gave `9` where the value was `9px`. A bare
number is not a length, so the initial value it registered was then refused by
the very grammar check meant to accept it. The end of a value is the
*furthest* end any of its tokens reaches.

### And the registered syntax is checked

`@property --w { syntax: "<length>" }` says what `--w` may hold, and
css-properties-values-api makes a declaration that does not match it invalid
at computed-value time — which is `unset` again, and for a registered
property the initial value is the one `@property` gave it.

| case | what it says |
| --- | --- |
| `a registered syntax refuses a value it does not describe` | `--w: red` under `<length>` |
| `and keeps one it does` | the check is a check |
| `a registered syntax is checked with no var() in sight` | which is the difference from the property grammars — a custom property has *no* grammar at parse time, so this is the only place the syntax can be asked |
| `and it reaches a substituted value too` | both paths |
| `an inherited registered property falls back to the parent` | `unset`, not the initial value |
| `the universal syntax describes everything` | `"*"` |
| `a syntax nome cannot compile is a cannot say, not a refusal` | `"<length> | auto"` leaves the declaration where an unregistered property's would be |
| `a registered length reaches the property that reads it` | the refusal travels through the `var()` that reads it |

**`@property`'s type list is a closed set of fifteen data types**, and most of
them compile to a *terminal* rather than to a named-syntax entry — `<length>`
is a type `nome.values` decides directly — so looking one up in the entry
table finds nothing, which is what the first draft of this did.
`valuegrammar.py` emits their nodes by name instead, compiled from the
notation, so a registered `<length>` is the same grammar any property's
`<length>` is rather than a second opinion about what a length is.

**A syntax nome cannot turn into one node is a `cannot say`.** The API's
`<syntax>` is a `|` list of components, each able to carry a `+` or a `#`, and
compiling *that* at runtime is a value-definition compiler — which nome has at
build time and nowhere else. So the registration still stands and its
declarations are checked the way an unregistered property's are. Answering
anything else would be deciding a grammar by guessing at it. Making every
syntax undecidable turns five rows red here and one in `bb absolute`.

**The `var()` a custom property reads is its computed value**, which is the
same walk and not a shortcut past it. The first draft read the declaration's
text straight out of the sheet, which skipped both the registered syntax and
the `unset` rule — so `--w: red` under `<length>` substituted `red` into
whatever read it. The two halves are mutually recursive and **the depth
travels**: a substitution that started its own count at nought went round a
cycle for ever, which is the one way this can fail to terminate.

## A pseudo-element inherits from its originating element

Twelve cases carry a `pseudo` field, and what they ask is the **computed** value
on a pseudo-element — which is a different question from the cascade's. The
cascade for a `::before` collects only the rules that name it, so
`p { color: red }` contributes *nothing* to it (`test/cascade`'s rows state
that). The `::before` box still renders in red, because inheritance is this
stage's and the one sentence that governs it is *a pseudo-element inherits from
its originating element*.

So the hand-over is one hop into another arena, and the six answers are:

| what the pseudo-element declares | the value |
| --- | --- |
| nothing, and the property inherits | the **element's** computed value |
| nothing, and it does not | the initial value |
| a declaration | that, with `var()` gone |
| `inherit` | the element's |
| `initial` | the initial value |
| `unset` | one or the other, by the property |
| `revert` | rolled back inside the pseudo-element's own arena, and the
  element's where there is nothing below |

A `var()` on a pseudo-element reads the **pseudo-element's** custom properties,
which inherit from the element's by the same hand-over — so `--x` on the
`::before` wins and `--x` on the `p` reaches it. And a substitution that cannot
be made is `unset`, which here means inherited: `p { color: red }
p::before { color: var(--nope) }` renders red.

**`bb computed` skips these twelve** and says so in its output: that gate builds
a stylesheet pipeline by hand rather than a `Document`, and a pseudo-element's
cascade is a document's arena — one per code, cascaded on demand. `bb driverdocs
computed` has a document and asks them, in both arms. D776.

## What it does not cover

- **The computed value.** This is the *specified* value: a declaration, or a
  property's initial value as a string. Resolving a length to pixels, a
  relative colour to an absolute one, or a keyword to its used form is the
  next step and needs the value layer.
- **The irregular shorthands.** `border` is three unordered components,
  `font` is a grammar, `grid` is several, and `corner-top-shape` needs to know
  whether left or right comes first — which is spec prose rather than anything
  in the data file. Those keep their shorthand declaration and are named in
  the roadmap. Getting them wrong silently is what the shape rule refuses to
  do.
- **`@property`**, which registers a custom property with a syntax, an
  initial value and whether it inherits. Without it every custom property
  inherits and has the guaranteed-invalid value as its initial, which is what
  CSS Variables says for an unregistered one.
- **A substituted value re-checked against its property's grammar.** CSS says
  a declaration whose substitution produces something the property cannot
  take is invalid at computed-value time. Here the substituted text is
  printed, not re-validated.
- **`@container`**, whose condition is not evaluated — `@media` and
  `@supports` now are. See `test/cascade/README.md`.
