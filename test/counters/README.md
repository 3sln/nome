# Counter styles

A number and a list of symbols into a representation. P3.17a.

`bb counterstyle` exits non-zero on any failure. **css-counter-styles-3 is
vendored**, so the six algorithms can be quoted rather than remembered.

| file | sha256 |
| --- | --- |
| `css-counter-styles-3.html` | `7d697581c3eb238c3e8d18bcf0c03aa889380041fa208c8bf06c51dd07be9807` |

## Six systems, and they are six different ideas

| system | what it does | wraps at N |
| --- | --- | --- |
| `cyclic` | repeats the list | `a b c a b c` |
| `fixed` | runs through the list once, then **fails** | `a b c` and no more |
| `symbolic` | repeats the *symbol* on each pass | `a b c aa bb cc` |
| `alphabetic` | bijective base N — no digit for zero | `a b c aa ab ac` |
| `numeric` | ordinary base N — zero is a digit | `a b c ba bb bc` |
| `additive` | sign-value: Roman numerals and their relatives | `MMXXIV` |

The three that wrap look alike in a table and are not: `symbolic` doubles the
symbol, `alphabetic` counts like a spreadsheet column, and `numeric` counts
like a number.

## A style that cannot represent a value says so

`fixed` runs out. `symbolic` and `alphabetic` are *"defined only over strictly
positive counter values"*. And `additive` can fail for a value its weights
cannot reach — the specification's own example is `3 "a", 2 "b"` failing at 4,
where `bb` would obviously work:

> While unfortunate, this is required to maintain the property that the
> algorithm runs in linear time relative to the size of the counter value.

So the module answers **0** and the caller falls back to another style. That
is a decision the specification made on purpose, and an implementation that
quietly searched for `bb` would be slower and wrong.

## The representation is built backwards

Three of the six systems *prepend* symbols, and a symbol is a **string** — a
dice face, a go stone, `"ab"` — not a character. So reversing the output's
code points at the end would spell each symbol backwards. The scratch arena
collects symbol **indices** instead, and the output is written by walking
those in reverse.

## Decimal has a real oracle

Nearly everything in this gate is the specification read twice: once into the
module and once into the harness. One thing is not. The `numeric` system over
the ten digits **is** ordinary base ten, so every value from −5000 to 5000 is
checked against the language's own integer formatting — 10,001 assertions that
did not come from reading the same paragraph.

The rest of the corpus is numbering everyone already knows. `MMXXIV` is not a
matter of opinion.

## The negative sign is not universal

> A counter style uses a negative sign if its system value is `symbolic`,
> `alphabetic`, `numeric`, `additive`.

`cyclic` and `fixed` **ignore** it rather than refusing the value: a bullet is
a bullet on either side of zero. And the sign can be two symbols — `negative:
"(" ")"` gives the financial `(2)`, which the corpus has.

---

# Counter scope

Which counter a `counter()` means. P3.17b, `bb counters`.

| file | sha256 |
| --- | --- |
| `css-lists-3.html` | `f898eb5b58818862a598d23d225da2ca3a58396b7bb32c9515c2cc8e31470ccf` |
| `css-lists-3-ed.html` | `8733dc3812d5fd9b4211db163799032faefd478678e089c9a33a8308683fcdb9` |

`css-lists-3-ed.html` is the **Editor's Draft of 28 April 2026**, fetched from
`drafts.csswg.org/css-lists-3/` for D871. The snapshot above predates
`reversed()`: it says ol[reversed] support *"is ongoing (Issue 4181)"*, while
HTML's rendering section already maps `<ol reversed>` to
`counter-reset: reversed(list-item)`. The draft defines the function, the
start a reversed counter computes when it is given none (§4.4.2), and the
implicit `list-item` increment of -1 on a reversed counter (§4.6) -- the three
things `ct-resolve` now does. Everything else still reads the snapshot.

## CSS 2.1 stated it as prose; css-lists-3 states it as an algorithm

CSS 2.1 described **scope**: a counter's scope *"starts at the first element
that instantiates it and includes the element's descendants and its following
siblings with their descendants"*. css-lists-3 replaces that with a per-element
algorithm — every element has its own set of counters, inherited three ways —
and the module implements the algorithm, not the prose.

**They do not agree**, and the corpus has the case where they part company:

```
body  counter-reset: x 0
  h1  counter-reset: x 5
  h1  counter-reset: x 9
  p   counter(x)
```

The prose says the second `h1`'s counter is in scope for the `p` that follows
it, so the `p` would read **9**. The algorithm says the `p` copies its
parent's set first, and then appends a sibling's counter only *"if element
counters does not already contain a counter with the same name"* — and it
does, the body's. So the `p` reads **0** and the `h1`'s counter never reaches
it. Three of this corpus's answers were written from the prose and were wrong.
See D316.

Where the parent has **no** counter of the name, the sibling's is inherited,
and that is the half of the scope rule the algorithm keeps — and what lets a
later sibling's reset *obscure* an earlier one.

## The value comes from tree order, not from the parent

> Let value source be the CSS counters set of the element immediately
> preceding element in tree order.

This is the surprise in the algorithm and it is what makes a single counter
run through a document without the author minding the nesting: an element
takes its **counter** from its parent and its counter's **value** from
whatever came immediately before it — which may be a cousin three levels down.
The specification's second worked example is exactly that, and it is the
second case in the corpus.

## One name at a time

A counters set here is a list of `(creator, value)` pairs for **one** name. A
document with three counter names is three runs of the algorithm. That keeps
the arena flat, and it is why "with the same name" never appears in the
module: it is true by construction.

## The specification's own example is the first case

§4.3 writes the nested ordered lists out element by element — *"item 1 is
incremented to 3"*, *"item 2 is created, set to 0, nested in item 1"* — so the
corpus is transcribed from it rather than derived. That is the strongest a
corpus gets when the answer is a tree walk.

---

# The decorations

`pad`, `range` and `fallback` — §§3.5–3.7, which wrap a representation rather
than making one.

## `prefix` and `suffix` are not here

They are concatenation and nothing else. What *is* worth saying about them is
the **order**, which §3.9's algorithm fixes and which a reader guesses wrong:
the negative sign goes **inside** them, so a negative value under `prefix:
"("` and `suffix: ")"` comes out `(-5)` and never `-(5)`. `cs-format` already
puts the negative around the representation, so a caller that concatenates the
prefix and suffix on the outside gets that for free.

## `auto` is a predicate, not a pair of bounds

> For cyclic, numeric, and fixed systems, the range is negative infinity to
> positive infinity. For alphabetic and symbolic systems, the range is 1 to
> positive infinity. For additive systems, the range is 0 to positive
> infinity.

Two of the three answers have an infinity in them and this engine has no
number for one. Asking "is this value in range" needs no such number;
answering "what is the range" would need two.

## One backwards pair throws away the whole descriptor

> If the lower bound of any range is higher than the upper bound, **the
> entire descriptor is invalid and must be ignored.**

The entire descriptor, not the offending range — so one backwards pair in a
list of five throws away the other four and the style falls back to `auto`. A
reader who dropped only the bad pair would give the style a range the author
never wrote and never sees a diagnostic for. The gate checks the consequence
directly: an invalid list behaves **identically** to an absent one, at every
system and every value.

Only a pair with two finite bounds can be backwards, since an infinite lower
bound is below everything and an infinite upper bound above everything.

## The pad counts the sign

> If the counter value is negative and the counter style uses a negative
> sign, **further reduce** difference by the number of grapheme clusters in
> the counter style's negative descriptor's `<symbol>`(s).

This is the half a reader drops. The specification's own example has `pad: 3
"0"` giving `-05` for −5 — three characters wide *counting the minus*. A pad
that ignored the sign would give `-005`, and the column would not line up,
which is the entire point of the descriptor. All five of the worked example's
values are in `decorations.txt`.

## A fallback loop is detected per value, not in the graph

§3.7 says "if a loop in the specified fallbacks is detected, the decimal style
must be used instead", and then spends a paragraph saying the opposite of what
a reader takes from that:

> Note that it is **not necessarily an error** to specify fallback loops. For
> example, if an author desires a counter style with significantly different
> representations for even and odd counter values, they may find it easiest to
> define one style that can only represent odd values and one that can only
> represent even values, and specify each as the fallback for the other one.
> **Though the fallback graph is circular, at no point do you encounter a loop
> while following these fallbacks** — every counter value is represented by
> one or the other counter style.

So a checker that refused a circular fallback *graph* would refuse a technique
the specification recommends. The walk marks what it has visited **for this
value** and gives up only when it arrives somewhere twice. The spec's own
even/odd pair is in the corpus, once for each parity.

## Sixteen mutations, none surviving, and two that did not fail politely

One **does not terminate**: take the loop detection out and the walk goes
round for ever. Unlike this project's earlier hangs it allocates nothing, so
it costs a timeout and no memory.

One **reads past its arena**: let the walk step into a style index that is not
there and `cells-at` panics inside the module. The gate exits non-zero either
way, and the distinction is worth drawing — that crash is the mutant's, not
the harness's, which is the opposite of what happened in `bb fragmentainer`.
The chain checks now bounds-check before indexing all the same, so a future
broken walk is *named* rather than merely fatal.

---

# The `extends` system

§3.1.7, and the place where this specification's two chains disagree.

> The `extends` system allows an author to use the **algorithm** of another
> counter style, but alter other aspects, such as the negative sign or the
> suffix. If a counter style uses the `extends` system, **any unspecified
> descriptors must be taken from the extended counter style specified**,
> rather than taking their initial values.

## A cycle here is an error, and `fallback`'s is not

> If one or more `@counter-style` rules form a cycle with their `extends`
> values, **all** of the counter styles participating in the cycle must be
> treated as if they were extending the `decimal` counter style. — §3.1.7

> Note that it is **not necessarily an error** to specify fallback loops. —
> §3.7

Two sections apart, in one specification, with opposite rules. And it is not
an inconsistency:

* **`extends` is resolved once**, when the rules are read. A cycle means no
  style in it has an algorithm at all, so every one of them is broken and
  every one falls back.
* **`fallback` is walked per value.** A cycle in the graph is only a problem
  if some value goes round it, and §3.7 points out that a well-built pair
  never does.

One is a question about the rules; the other is a question about a number.

So the cycle is marked for **every member**, not merely detected on the walk
that found it — and a style that extends *into* a cycle from outside is
perfectly fine. It extends a member, the member extends `decimal`, and the
chain stops there. The `outside-in` case in `decorations.txt` is exactly
that, and it shows the style beyond the cycle never being reached.

## No visited set is needed

Every style has at most **one** outgoing `extends` edge, so the walk from a
style either stops — at a style with its own algorithm, or at a name that is
not a style — or runs into a cycle. And a style is *in* that cycle exactly
when the walk comes back to it. At most *n* steps reach anywhere there is to
get, and arriving back at the start is the whole question.

The gate carries a second implementation that does keep a visited set, to
check that shortcut.

## Both algorithms at once is neither

> If a `@counter-style` uses the `extends` system, it must not contain a
> `symbols` or `additive-symbols` descriptor, **or else the
> `@counter-style` rule is invalid.**

The whole rule, not the descriptor. A style that says both `system: extends
upper-roman` and `symbols: a b c` has asked for two algorithms and gets
neither — invalid rather than resolved, because no reading of it is obviously
what the author meant.

## Ten mutations, none surviving

One was at first caught only by a Go compile error — dropping the range check
on the extended style's index left `n` unused, which is not a catch. Re-run in
a form that compiles, the corpus catches it: the `undefined` case names a
style that is not there.

---

# The implicit `list-item` counter

css-lists-3 §4.6, and the one place the one-name-per-run shape pays for
itself.

> List items automatically increment a special `list-item` counter … unless
> the `counter-increment` property **explicitly specifies a different
> increment for the `list-item` counter**, it must be incremented by 1 on
> every list item, at the same time that counters are normally incremented
> (exactly as if the list item had `list-item 1` **appended** to their
> `counter-increment` value, including side-effects such as possibly
> instantiating a new counter, etc).

## Appended, but not unconditionally

The specification spends a note on the difference, because "appended" read
literally gives the wrong answer:

> …since the automatic `list-item` increment does not happen if the list
> item's `counter-increment` explicitly mentions the `list-item` counter,
> `li { counter-increment: list-item 2; }` will increment `list-item` by 2 as
> specified, **not by 3** as would happen if `list-item 1` were
> unconditionally appended.

And `counter-increment: list-item 0` therefore turns the automatic increment
**off**, which is the only way to. Mentioning the counter at all is what
suppresses the append, whatever is mentioned.

## Mentioning a *different* counter does not suppress it

> This protects the automatic `list-item` counter from inadvertently being
> overridden by declarations intended to address other counters.

So `counter-increment: itemnumber`, or even `counter-increment: none`, leaves
the list item counting. This module runs **once per name**, so `has-increment`
already means "this element's `counter-increment` mentions *this* counter" —
and the two cases are told apart for free. It is the one place the
one-name-per-run shape (D316) pays for itself rather than costing.

## What still comes first

§4.5's rule about boxes is unchanged: a list item that generates no box
increments nothing, implicitly or otherwise. And a `counter-set` on a list
item still increments first and is then set, because the automatic increment
happens "at the same time that counters are normally incremented" — the
corpus has the document where that is visible, at 1, then 9, then 10.

## The other half: instantiating a counter

> …including side-effects such as **possibly instantiating a new counter**,
> etc.

The automatic increment is an increment in every respect, so where no counter
of the name is in scope it **makes one**, exactly as a written
`counter-increment` would. A list with no `counter-reset` anywhere still
numbers its items, because the first item creates the counter.

**Three of eight mutations survived until those documents existed**, and all
three for the same reason: every other case already had a counter in scope,
so nothing could tell an increment of zero from no increment at all. The
mutations that made every element count, or made the implicit increment
happen in every run, changed only whether a counter got *instantiated* — and
with one already there, that is invisible.

The four documents at the end of `scope.txt` are the shape that was missing:
a list item with nothing in scope, a non-item with nothing in scope, the same
tree in an author's run where a list item makes nothing at all, and
`list-item 0`, which suppresses the append rather than adding zero and so
instantiates nothing either.

## Saying which run this is

A corpus document says `list-item-run` on its own line when it is the
implicit counter's run rather than some author's. The last document in
`scope.txt` is the same tree **without** the directive, counting nothing at
all — because to an author's counter a list item is just an element.

---

# The predefined styles

css-counter-styles-3 §6's forty-four simple predefined counter styles **and
§7.1's five longhand East Asian ones**, as a generated table. `bb csdefs`, and `bb tables` checks the table is what the
generator says.

## The specification writes every symbol twice

The `symbols` descriptor carries CSS escapes — `"\3B1" "\3B2" "\3B3"` — and a
comment beside it carries the characters themselves — `/* α β γ */`. They are
independent encodings of one answer, written by different hands at different
times, so `kin/scripts/predefined.py` **asserts they agree** and refuses to
emit if they do not.

That satisfies D244's rule — a generated table's corpus must come through a
second program — *inside the source*: the second program is the comment.
Thirty-seven of the forty-nine rules carry such a listing.

## Seventeen of those checks were quietly doing nothing

The generator filters the additive **weights** out of a comment before
comparing, because `armenian`'s reads `/* 9000 Ք, 8000 Փ, … */`. The filter
was `\d+` — and **Python's `\d` matches ٠ and १ as readily as 0 and 1**. So
every rule whose symbols *are* digits in another script — Arabic-Indic,
Bengali, Devanagari, Gujarati, Gurmukhi, Kannada, Khmer, Lao, Malayalam,
Mongolian, Myanmar, Oriya, Persian, Tamil, Telugu, Thai, Tibetan — had its
entire symbol list filtered away, leaving nothing to compare and a check that
silently passed.

Seventeen rules, which is more than half of the ones with a listing. The
cross-check is now `[0-9]+`, and a comment that exists but does not line up
is a **hard error** rather than a skip, so the next one cannot pass quietly.

## Agreeing on the extraction is not the same as being right

So `bb csdefs` reads the specification **again**, in Go, with its own parser,
and compares style for style and symbol for symbol — and then formats the
styles that have an **independent oracle** through `nome.counterstyle`:

* `decimal` against the language's own integer formatting,
* `lower-alpha`, `upper-alpha`, `lower-latin` and `upper-latin` against
  bijective base-26, which is what `alphabetic` means,
* `lower-roman` and `upper-roman` against an ordinary Roman-numeral routine,
* and `decimal-leading-zero`, the only rule in §6 that uses `extends` or
  `pad`, which therefore checks both together.

Three hundred values each, and the two `-latin` styles are the ones that
proved `extends` resolution works end to end: they have no symbols of their
own at all.

## Quoted and bare, in adjacent rules

`armenian` writes its escapes bare — `9000 \554` — and `lower-armenian`
writes the same escapes inside double quotes — `9000 "\584"`. Both parsers
have to handle both, and the second one caught the first getting it wrong.

## The two styles with no symbols

`disclosure-open` and `disclosure-closed` carry `/* for symbols, see
normative text below */`, and the normative text declines to fix them:

> the marker **must be an image or character suitable for indicating** the
> open and closed states of a disclosure widget … For example, the
> `disclosure-closed` style **might** use the characters U+25B8 … and U+25C2
> …, while the `disclosure-open` style **might** use the character U+25BE.

"Might", and **direction-sensitive**: closed points right in a left-to-right
writing mode and left in a right-to-left one. So they cannot live in a static
table keyed by nothing but the style — the choice needs the writing mode, and
it is a user-agent decision rather than data. `kin/csdefs.kin` is generated
from the specification and so holds only what the specification fixes; the
table leaves them empty.

**The decision is taken in `cs-disclosure` and not left to the host.** That
is the point worth recording: leaving it there would mean four host layers
each choosing, and four chances to choose differently, for a question whose
answer is the same everywhere. SPEC §13.3 asks for a written decision, not
for four unwritten ones. The characters are the specification's own examples,
which is the least surprising answer available.

And **closed is directional while open is not**: a closed marker points the
way reading goes, an open one points down, and down is down in every writing
mode this engine has. That asymmetry is already in the specification's
example — two characters for closed and one for open — and it is the only
reason the function takes a direction at all.

## "Complex" means "not in §6's list"

§7 is titled *Complex Predefined Counter Styles*, and the five Japanese and
Korean longhand styles in §7.1 turn out to be **plain `additive` rules** —
`system`, `range`, `additive-symbols`, `suffix`, `negative`, `fallback`, and
nothing a reader of §3 has not already met. They are in the table for that
reason.

What is genuinely algorithmic in §7 — `simp-chinese-*`, `trad-chinese-*` and
`ethiopic-numeric` — has no `@counter-style` rule to read, and is not here.
The Chinese styles need an internal zero (`一百零一` for 101), which no
`additive` list can express.

## §7.1 works ten values for each style, and that is a third source

The section opens with a table giving 0, 1, 2, 3, 10, 11, 99, 100, 101 and
6001 for each longhand style. That is the specification stating the
**answers** rather than the data, so the gate reads it and formats those
values through `nome.counterstyle`: fifty checks that the table, the
formatter and the specification's own worked examples all agree.

Three of the table's eight rows are the Chinese styles, which have no rule
here; the gate steps over them and stops where the table's rows do, because
the document carries on with prose that mentions style names.

## A space that the specification flags and the first parser ate

`korean-hangul-formal`'s negative sign is `"\B9C8\C774\B108\C2A4  "` —
**two** spaces, the first ending the escape and the second a literal part of
the symbol. The spec flags it: `/* 마이너스 (followed by a space) */`.

The generator stripped the content of quoted strings before unescaping, so it
lost that space silently. The Go extraction did not, and the two disagreed —
which is the whole reason for having two. A quoted string is no longer
stripped.

---

# The Chinese longhand styles

§7.1.3, and the reason they are not in the table. `bb cjknum`.

## One character stops them being an additive list

> simp-chinese-informal: 100 is 一百 and **101 is 一百零一**

An `additive` system subtracts weights and appends symbols, so it can spell
"one hundred" and "one hundred one" — but not "one hundred **zero** one". The
零 is not a weight. It is a mark that a place was **skipped**, and nothing in
§3's six systems has a notion of a skipped place.

So §7.1.3 gives five numbered steps instead, and the module is them:

1. zero is the character for zero, and nothing else happens;
2. every digit takes its place's marker, unless the digit is 0 or the place
   is the ones;
3. the **informal** styles drop the *digit* of a leading ten, keeping the
   marker — which is the whole of why 11 is 十一 and not 一十一;
4. trailing zeros go, and a run of zeros becomes one — which is why 1001 is
   一千零一 rather than 一千零零一, and 100 is 一百 rather than 一百零零;
5. and the digits become characters.

Steps 3 and 4 are the entire difference from a place-value transcription.

## The specification states the answers twice, in two shapes

* **§7.1's table** works ten values for each style — 0, 1, 2, 3, 10, 11, 99,
  100, 101 and 6001 — chosen to show where the styles *differ*, which is
  exactly where an implementation goes wrong. Forty of those forty values are
  the four Chinese rows.
* **§7.1.3 prints the first 120 values of `simp-chinese-informal` in full**,
  which is a hundred and twenty *consecutive* answers rather than a
  selection, and so catches what a selection cannot.

Neither is a corpus written here; the gate reads both out of the vendored
spec. Between them they reach every branch of the five steps.

## Three invariants, because the examples stop at 120 and 6001

* **Every value in range has a representation and no value outside it does.**
  The range is −9999 to 9999 by the specification's decision rather than any
  limit of the algorithm: "because opinions differ on how best to represent
  numbers 10k or greater … but implementations may support a larger range".
  A larger range is permitted and is not guessed at here.
* **The negative sign appears exactly when the value is below zero**, and
  what follows it is what the positive value would have been — checked over
  every value in range, for all four styles.
* **No representation contains two zero characters in a row, or ends in
  one**, which is step 4's collapse stated as a property rather than as a
  procedure.

## Fourteen mutations, and three of the four survivors were the gate's or the code's

**Two said the same thing twice.** The ones place's "no marker" rule was
encoded when the tokens were built *and* enforced when they were emitted, so
either could be broken while the other still gave the right answer. It is
said once now, in the emitter, where step 2's last sentence is quoted.

**One was the harness conflating refusal with silence.** Widen the range to
10000 and `cj-format` accepts a value whose four digits are all zero,
answering *success* with an empty string — which a reader that only looked at
the string could not tell from the refusal it should have been. The gate now
asks whether the module answered at all.

**And one is unreachable within this range, and stays.** A non-zero digit
ends a run of zeros; remove that and nothing changes, because a four-digit
number cannot hold two *separate* runs of zeros each followed by something —
its first digit is never zero, so there is no room. But §7.1.3 says
implementations **may** support a larger range, and at five digits 10101
needs it. Kept, with the reason written beside it.

## `cjk-ideographic` is not a fifth style

> This counter style is identical to `trad-chinese-informal`. (It exists for
> legacy reasons.)

So the table has four columns and the name is an alias, which is what the
specification says in as many words.

---

# `ethiopic-numeric`

§7.2, and the style whose two separator rules disagree on purpose. `bb
ethiopic`.

## The groups are marked, not the digits

Ethiopic numerals split the decimal digits into **pairs** from the right,
index the pairs from zero, and then mark the pairs:

> 6. For each group with an **odd** index … **except groups which originally
>    had a value of zero**, append ፻.
> 7. For each group with an **even** index … except the group with index 0,
>    append ፼.

**Step 6 spares a zero group and step 7 does not.** That asymmetry is the
whole of what makes the style hard: a run of zero groups contributes nothing
at its odd indices and a ፼ at each of its even ones, which is why 100000092
comes out ፼፼፺፪ — two separators with nothing between them. A reader who made
the two rules agree would lose one of the ፼.

## A group can lose its digits and keep its place

> …then remove the digits (**but leave the group, so it still has a separator
> appended below**).

Three ways that happens: the group is zero, or it is the most significant and
equals one, or it has an odd index and equals one. Which is why 100 is ፻ and
not ፩፻ — the leading one is implied by the separator that follows it.

## One of the specification's three examples does not fit

§7.2 works 100, 78010092 and **780100000092**. The third needs six groups and
so a counter value past i32, which SPEC §7 does not have; this style's range
is "1 infinite" and what is reachable here is 1 to 2147483647.

The gate reads all three out of the vendored source, checks the two that fit,
and **reports that it skipped one**. So the day counters grow wider, the
third stops being skipped silently rather than staying invisible. The shape
it demonstrates — two ፼ in a row — is reached by 100000092, which does fit,
and that case is in the corpus.

## Fourteen mutations, one equivalent

The survivor is step 4's first condition: a zero group loses its digits.
Remove it and no answer changes, because step 5 emits only non-zero digits
and a zero group has none. It stays because §7.2 lists **three** conditions
and a reader should find three here — deriving this one from "a zero digit is
not emitted" is a different statement about a different step.

## And it refuses what it is not defined for

> The `ethiopic-numeric` counter style is defined for all **positive
> non-zero** numbers.

So zero and below are refused rather than given a sign, which is the one
place this style differs from every other in the specification. Checked from
−200 to 0.

## Page counters (`pages.txt`)

css-page-3 §6.1 makes two counters the document never declares, and they are not
alike. A case is a LIST OF PAGES rather than a tree, because that is what the
page counters run through:

```
case the specification's own even-numbered pages
page inc=2 -> 2
page inc=2 -> 4
pages 2
```

One `page` line per page, in order, carrying the page context's own
`counter-reset` and `counter-increment` FOR THE page COUNTER -- per page, because
`@page :first` and a named page may say different things. `-> N` is what
`counter(page)` answers there; `pages N` is what `counter(pages)` answers, and a
case may set a reset or an increment that is supposed to be ignored, because
"they have no effect" is the rule being checked.

**`reset` IS FOLLOWED BY THE PAGE'S OWN INCREMENT**, so `reset=3` makes a page
FOUR. A reader guesses three, which is why a case says so.
