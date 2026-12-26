# Selectors corpus

`selectors.js` and `content.html`, vendored from WPT's
[`dom/nodes/`](https://github.com/web-platform-tests/wpt/tree/master/dom/nodes),
BSD-3-Clause (see `test/wpt-html/LICENSE`).

`selectors.json` is `selectors.js` evaluated once by `extract.mjs` and
**committed**. The file is plain object literals guarded by `var`, so it is
evaluated rather than parsed — but a gate that needed `node` to run would be a
gate that breaks on a machine without it, so the evaluation happens here and
its result is the artefact.

## What it gives

  - **34 invalid selectors** that a conforming engine must refuse. These need
    only the parser, and nome refuses all 34.
  - **207 valid selectors** with the `id`s of the elements each one matches in
    `content.html`, in tree order. These need matching as well.

## Running it

    bb selectors             # everything
    bb selectors nth         # only cases whose name or selector contains that
    bb selectors nth -v      # and the first few failures
    bb selectors =div\\>p     # compile one selector and print its result

**541 of 541, and a gate**, 288 of them nome's own or transcribed (below), plus **24 of 24
specificity rows** — Selectors 4 §17's fourteen and ten of nome's own. Two filters and one exclusions file,
all three stated on every run:

  - **`testType` is a bitmask.** `0x01` is a `querySelectorAll` row, whose
    `expect` is the complete match list. `0x10` is a `matches()` row, whose
    `expect` is a *sample* of elements that match and not an exhaustive list —
    reading one as a query would fail every time, and reading it as a pass
    would measure nothing.
  - **`exclude` names contexts and document types.** This harness queries the
    whole document, so a row excluding `"document"` is for the element,
    fragment or detached context; a row excluding `"html"` is the XHTML half
    of a case-sensitivity pair.
  - **`exclusions.txt`** holds five selectors that depend on elements WPT's
    runner builds *by script* — `createElementNS` subtrees, a namespaced
    attribute — plus `:target`, which names the URL fragment and a parse has
    no URL. Each entry says which.

## nome's own fixtures — transcribed, not vendored

Ten files: `shadow.json`, `nested.json`, `parts.json`,
`pseudoelements.json`, `defined.json`, `has.json`, `hasbasic.json`,
`forgiving.json`, `nthof.json` and `expand.json`. All have the same shape — one
document, an optional list of selectors that must be REFUSED, then rows of
selector, scope and expected ids — and the harness counts them separately from
the vendored rows and says so on every run. That is weaker evidence than a
vendored corpus and is meant to read as such.

### `shadow.json`

WPT's shadow selector tests build their trees with `attachShadow` and
`createElementNS` from script, and nome does not run script, so there is
nothing to vendor. One declarative shadow document, cited to
[Selectors 4 §3.3, `:host`](https://drafts.csswg.org/selectors-4/#host-selector)
and [§3.4, `::slotted()`](https://drafts.csswg.org/selectors-4/#slotted-pseudo).

A row's `scope` names the element whose **shadow root** the selector is scoped
to — the shadow tree a rule came from. `:host` is true only from inside, which
is why a row with no scope expects nothing, and the same goes for
`::slotted()`.

`::slotted()` is a pseudo-**element**, so the compound carrying it describes
two elements at once: in `slot[name=a]::slotted(b)` the `slot[name=a]` is about
the *slot* and the `b` is about the node assigned to it. Three rows pin the
three consequences — the rest of the compound tests the slot
(`slot[name=a]::slotted(*)`), the argument tests the element
(`::slotted(b)`), and the combinator chain continues from the slot
(`section > slot::slotted(*)` matches, `div > slot::slotted(*)` does not).

**And the host is featureless from inside** (CSS Scoping 1 §3.1): it stands
at the top of its shadow tree for combinators, but only `:host` matches it. So
`div ::slotted(*)`, scoped to a `div` host, matches nothing, and
`:host ::slotted(*)` matches both slotted children. Until D860 this corpus said
the opposite about `div ::slotted(*)` -- the host matched as an ordinary
`div` -- and nothing in nome had implemented featurelessness to disagree.

### `nested.json`

A functional pseudo writes its argument INLINE after a length, so the cell
after the argument belongs to the enclosing compound and a nested match has to
be told where to stop. Walking to `op-end` instead made a nested match read
the *outer* selector as part of the inner one.

WPT's corpus cannot see this: its cases put the functional pseudo last in its
compound and last in its complex selector, where there is nothing after it to
read. These eight rows put something after it, and each was checked to fail
against the unbounded walk before being committed — a regression fixture that
passes both ways is not one.

### `parts.json`

`::part()` is the mirror of `::slotted()`: in `my-card::part(title)` the
`my-card` is about the **host** and the element selected is one inside its
shadow tree carrying `part="title"`.

Its argument is a list of **names**, not a selector — the two have the same
shape, which is what makes reading one as the other so easy and so wrong
(`::part(foo)` would select `<foo>` elements). The `invalid` list holds the
refusals that keeps: `::part()`, `::part(.a)`, `::part(*)`, `::part(a, b)`,
`::part(1)`.

The document nests a shadow tree inside a shadow tree, with
`exportparts="deep: outer, deep: alias"` on the inner host. So `#host::part(outer)`
and `#host::part(alias)` both reach the same element from the document, while
`#host::part(deep)` — its name one tree down — reaches nothing, and
`#inner::part(deep)` reaches it from inside the outer shadow tree. Part names
are case-sensitive, and `::part(Title)` says so.

### `defined.json`

`:defined` reads a registry, and WPT fills its registry with
`customElements.define()`, which is script. The question is still nome's to
answer — a document carrying `x-card:not(:defined) { visibility: hidden }` has
to get it right — so it is asked here, against a `register` list the harness
feeds `nome.registry` before matching.

The rows pin the one rule: **everything is defined except a custom element
name nothing registered.** So `<div>`, `<foo>` and `<x>` are defined because
they are not custom element names at all, `<font-face>` and `<annotation-xml>`
are defined because the spec reserves those eight names, and `<x-unknown>` is
not.

Two rows are about the parser rather than the selector, and are here because
they are the cases a reader would get wrong: `<x-Card>` is **lowercased** by
the parser and so *is* the registered `x-card`, and `<x-✓>` is a tag name the
parser accepts and `PCENChar` does not — so it is not a custom element name,
and is defined.

### `expand.json`

Not selectors at all — the expansion context's questions about the document
(SPEC §2.0.2), which live in `nome.expand` and which no web corpus asks
because `ctx.children`, `ctx.ancestors`, `ctx.closest`, `ctx.query`,
`ctx.live` and `root-of` are nome's API rather than the DOM's. They are here
because the harness already builds a document and names its elements by `id`,
and a second harness to ask five questions would be a second harness.

A row carries a `kind` and a `from`. The document nests a component vocabulary
and puts part of it inside a declarative shadow root, because the case the
whole design turns on is an ancestor walk crossing that boundary: `#ref` is
inside `#fig`'s shadow tree, its ancestors run out through the host to
`<html>`, and its **root** is the shadow root rather than the document.

`detach` names elements to disconnect before the rows run. A parse cannot
produce a detached node, and `ctx.live` is the one question whose whole
subject is one — an expander disconnects a requester by replacing its own
children (SPEC §2.0.2), and this stands in for that.

### `has.json` and `hasbasic.json` — `:has()`'s relative selectors (D1922)

Transcribed from WPT at the pinned commit: `has.json` is
`css/selectors/has-relative-argument.html` and `hasbasic.json` is
`css/selectors/has-basic.html`. Both are testharness files -- static
documents asked through `main.querySelectorAll` in a script -- so the
documents are copied and the queries become rows. `<main id=main>` loses its
id: this harness queries the whole document and reports elements by `id`, so
without one `html`, `body` and `main` are never reported, and what is left is
exactly what `main.querySelectorAll` returned. The expectations are WPT's, in
tree order instead of sorted. `has-basic.html`'s `querySelector`, `closest`
and `matches` rows ask the same selectors again and are not transcribed;
`has-argument-with-explicit-scope.html` needs a `:scope` element, which this
harness has no way to name.

`:has()` takes a `<relative-selector-list>` (Selectors 4 §4.5, §3.4): every
member starts with a combinator -- `>`, `+`, `~`, or the descendant one when
none is written -- anchored at the element `:has()` is asked about. Until
D1922 nome read the argument as an ordinary selector list, so a leading
combinator invalidated the rule and only the descendant form matched: against
the main of D1912, 30 of these rows were refused and two wrong.

The `invalid` list is WPT's `parsing/parse-has.html` and
`parse-has-disallow-nesting-has-inside-has.html` refusals plus nome's own:
`:has()` inside `:has()`, directly or through a `:not()`; a pseudo-element
anywhere in the argument; a combinator with no compound after it, two in a
row, or one at the end; and `||`, the column combinator, which nome does not
parse anywhere. A `:has()` inside an `:is()` or `:where()` inside a `:has()`
is not a refusal but a DROPPED member (below), which is what WPT's
`:has(:is(:has(*), script))` row checks -- here `.x:has(:is(:has(.a), .a))`.

### `forgiving.json` — `:is()` and `:where()` forgive (D1923)

Selectors 4 §16.1: `:is()` and `:where()` take a `<forgiving-selector-list>`.
Each member is parsed alone and one that fails -- unknown syntax, or known
syntax where it is not valid (a pseudo-element; a relative selector; a
`:has()` inside a `:has()`) -- is dropped with no specificity, and the rest
stand. A list can end up empty, and `:is()` is then valid and matches nothing.
`:not()` is NOT forgiving (`<complex-real-selector-list>`), and a
pseudo-element in it is a refusal: before D1923 `p:not(::before)` parsed and
matched every `p`. `@supports selector()` parses with nothing forgiven, so
`selector(:is(:foo))` stays false -- `bb supports` holds that.

### `nthof.json` — `:nth-child(An+B of S)` (D1929)

Selectors 4 §13.3.1 and §13.3.2: `:nth-child()` and `:nth-last-child()` take
`An+B of S`, and count only the inclusive siblings that match S, a
`<complex-real-selector-list>` (unforgiving, no pseudo-element). Transcribed
from WPT at the pin: `nth-child-of-attribute`, `-classname-002`, `-has`,
`-not`, `-nth-child` and `-universal-selector` (each a green-square reftest
whose reference is the shared XHTML file nome renders blank, so their
selectors are asked here as queries over the same children),
`nth-child-of-nesting` and `nth-last-child-of-nesting`, and all 21 of
`nth-of-invalid`'s refusals (`:nth-child(1 of)`, `:nth-child(n-1of div)`,
`:nth-of-type(n of div)`, ...). nome's own: siblings related by `+` and `~`
in S, no space after `of`, `OF` in capitals, a `:has()` in S inside a
`:has()` refused, a pseudo-element in S refused (and dropped from a
forgiving `:is()`), and an unknown pseudo-class in S refusing the whole
selector. Before D1929 every query row was refused (520 of 541).

### `pseudoelements.json`

What may stand beside a pseudo-element, which is three rules: at most one to a
compound, nothing after it but a user-action pseudo-class, and no combinator
after the compound that holds it. `::slotted(x)::before` and `::part(x)::before`
are the exceptions — those two name an element in another tree, and `::before`
is that element's generated content.

WPT's invalid list does not reach any of this. The twelve refusals here were
each checked against nome before the rule was written, and all twelve parsed.

---

## Specificity — Selectors 4 §17

`selectors-4.html` is the Selectors Level 4 editor's draft as published,
vendored verbatim — 30 July 2026, `https://drafts.csswg.org/selectors-4/`,
`sha256 444adbb7fd57f841a9201e59243e52ff180f85a87f105f58a51b54ff19b6655a`.

`kin/scripts/specificity.py` extracts §17's fourteen worked examples into
`specificity.json`, and `bb tables` proves the committed file is what the
vendored draft says. They come in two shapes and both are extracted rather
than typed:

  - **ten in a `<pre>`**, each selector followed by `/* a=0 b=1 c=1 */`. Split
    on the comment rather than read line by line, because the last row wraps:
    `.foo :is(.bar, #baz)` is on one line and its comment on the next, so the
    selector is "everything since the last comment".
  - **four in prose**, `X has a specificity of (1,0,0)` — the ones whose point
    is a pseudo-class with an evaluation context: `:is()`, `:where()`,
    `:nth-child(… of …)`, `:not()`.

### The shape §17 does not work, and the bug that lived in it

Every functional pseudo in §17's examples sits in the **last** compound —
`#s12:not(FOO)`, `.foo :is(.bar, #baz)` — and that is precisely the position
in which the bug this pass was written for does not show.

A functional pseudo's argument is compiled **inline after its length**, so it
has no terminator; `specificity` stopped at an `op-end`. With the pseudo last,
the next `op-end` is the outer one and the answer is right by accident. With
anything after it, the walk ran on and counted the rest of the selector twice:

| selector | before | §17 |
| --- | --- | --- |
| `:is(table) > form` | 0,0,3 | 0,0,2 |
| `:is(table) > td > form` | 0,0,5 | 0,0,3 |
| `:is(a) > b > c > d` | 0,0,7 | 0,0,4 |

One extra per compound to the right.

**The file already knew.** `scan-compounds`, twenty lines below the
specificity walk, carries the comment "`stop` IS NOT OPTIONAL, because a
NESTED program has no `op-end` of its own" — the matcher had learned the
invariant and the specificity walk had not. An invariant stated next to one
of its readers is an invariant the next reader does not get.

**It was a wrong cascade, not a wrong number**: `:is(table, thead, tbody, tfoot, tr) > form` in HTML's user-agent
sheet beat an author's `table > form` whichever order the two were written in,
which is how it surfaced. So eight rows put a functional pseudo before a
combinator, and they are nome's own — §17 states the rule they check and does
not work it.

### The one row nome refuses

`:nth-child(even of li, .item)`, deferred with its cause in the gate:
`op-nth` is `[code a b]` and has nowhere to put a selector list.

**Refusing it is the answer; ignoring the `of` clause was not.** nome parsed
that selector as plain `:nth-child(even)` until this pass — every other An+B
branch checked that nothing followed the argument and `odd`/`even` did not —
and that is a wrong *match*, not a coarse one: the selector picks every second
element among those matching `li, .item`, and nome picked every second child.
Selectors says an unsupported argument makes the selector invalid, which loses
the rule and is visible; dropping the argument loses the author's meaning and
is not.

The deferral is checked **both ways**, as in `test/ua`: a refused row the gate
does not list fails, and a listed row that parses fails.

And three rows exist because mutation testing asked for them: making the
`odd`/`even` branch refuse *everything* changed nothing anywhere, because
WPT's corpus has no `:nth-child(even)` row and §17's only one carries the
`of` clause. **A branch nothing reaches from either side is a branch a later
fix can break in silence.**

`bb check`'s selector probe now folds every member's specificity into its
checksum as well as the compiled program. Its selector already held
`:not(.x) ~ q` — the exact shape — and the hash was blind to it, because
specificity is a computation *over* the program and not a part of it, so four
languages could compile one run of integers and count it four ways.
