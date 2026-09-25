# Which structure type an element carries

`types.txt` is 56 elements and the structure type Chrome gave each when it
printed. Written offline by `kin/scripts/rolescorpus.py`; SPEC §9.3 keeps
Chromium out of the runtime, so the file is committed and `bb roles` never
looks for a browser. ISO 32000-1 §14.8.4 is extracted into
`test/pdf/iso32000-extract.txt`.

Chrome tags its PDFs **by default** — the catalogue has a `/StructTreeRoot`
and `/MarkInfo` says `/Marked true` — so this is read straight out of the file.

## The vocabulary is normative and the mapping is not

§14.8.4 says what a conforming file may use:

> To be considered a standard structure type, this value shall be either: One
> of the standard structure type names … An arbitrary name that shall be
> mapped to one of the standard names by the document's role map.

So the **enumeration** is transcribed from the specification's own tables, and
the gate checks it: every type has a name, no two share a number, and nothing
outside it is standard.

**Nothing in ISO 32000-1 says what an `<article>` becomes**, because ISO
32000-1 has never heard of HTML. The mapping is nome's decision, argued from
what HTML says each element *means*, and the module says so where each choice
is made.

## Chrome's answer is not evidence for the mapping

Its structure tree is built from its **accessibility** tree, and applies
heuristics no specification states. The clearest one:

```
<table><tr><td>a</td><td>b</td></tr><tr><td>c</td><td>d</td></tr></table>
  ->  Document                       (no Table at all)

<table><tr><th>h</th><th>i</th></tr><tr><td>c</td><td>d</td></tr></table>
  ->  Document Table TR TH TH TR TD TD

<table role=table><tr><td>a</td></tr></table>
  ->  Document Table TR TD
```

A two-by-two table with no `th` in it **gets no `Table` element**, because
Chrome has decided it is a layout table. Add one `th`, or `role=table`, and
the whole tree appears. That is a judgement about what an author meant, and
D375 governs: a corpus whose authority is another implementation cannot settle
what that implementation is guessing at.

So the corpus is kept as **corroboration where the two agree and a record of
divergence where they do not**. 21 of 45 agree; the 24 that differ are counted
by the gate, so that if the number changes either Chrome changed or nome did,
and both are worth a look.

### The divergences, and why

* **Tables vanish** — `table`, `tr`, `th`, `td`, `tbody` produce nothing for a
  table Chrome judges to be layout. nome tags every table as a table: HTML
  says `<table>` represents *"data with more than one dimension"*, and an
  engine that guesses wrong drops a real table out of the structure tree with
  no way for the reader to know it was there.
* **`thead` and `tfoot` produce no element**, with the rows hanging directly
  off the `Table` — though §14.8.4 has `THead` and `TFoot` for exactly that.
  Keeping them costs one element each.
* **`section`, `nav`, `header`, `footer`, `main` get nothing**, losing the
  grouping a reader would navigate by. nome gives each `Sect`, which §14.8.4
  calls *"a container for grouping related content elements"*.
* **`dl`, `dt`, `dd` get nothing.** nome makes a description list an `L` whose
  items are `Lbl` and `LBody` — which is what those two types are *for*.
* **`Strong`, `Em` and `Aside` are PDF 2.0 types**, not in ISO 32000-1 at all,
  and Chrome emits them with no `/RoleMap` entry. nome uses `Span`, which
  §14.8.4 describes as *"a generic inline portion of text having no particular
  inherent characteristics"* — and inventing `Strong` here would need a role
  map entry for a distinction a reader of this file cannot act on.
* **`pre` gets nothing**; nome makes it `Code`, as it does `<code>`.
* **`sub` and `sup` get nothing**; nome makes them `Span`.
* **`abbr` gets nothing**, with its text in the enclosing `P`; nome makes it
  `Span` for the same reason it does `<em>` — §14.8.4 has no abbreviation
  type, and what an `<abbr>` adds is a `title` attribute rather than a
  structure.

### What the corroboration can and cannot settle

The comparison asks whether Chrome's path for a case **contains** the type
nome gives the element asked about. That is the right question — *does Chrome
produce this type for this markup?* — but it **cannot attribute a type to a
particular element**. A case whose markup nests two elements has both their
types in the path, so `figcaption` answering `Figure` would still "agree",
because the enclosing `<figure>` put `Figure` there.

A mutation found exactly that hole, and the answer was **another law rather
than a cleverer comparison**: §14.8.4 has one `Caption`, so `<caption>` and
`<figcaption>` answer it and neither answers the type of the thing it
describes. The laws carry the mapping; the corroboration carries the
divergence count and nothing more.

Two other mutations survived for the same reason and became laws too — that
the document element is the *only* element answering `Document`, and that an
`<hr>` produces nothing. The corpus cannot corroborate the second at all: a
page holding only an `<hr>` comes back with no structure tree.

## Three elements cannot be asked about by id, and are asked by name

`ro-of` keys on `nome.tags`, which interns the names **tree construction**
needs — the ones the parser's own lists mention. `<q>`, `<dfn>` and `<cite>`
are not among them, because the parser treats them like any other element, so
they arrive as `-1`, the custom-element id, indistinguishable from
`<my-widget>`. (`<abbr>` *is* interned, and is answered by id like everything
else.)

**The answer is not to intern them.** `nome.tags` means *what tree
construction names*, its table is generated from the algorithm's own lists,
and a consumer that widened it would leave the module meaning *that, plus
whatever somebody needed* — a provenance nobody can check later.

So `ro-named` asks the **name**, once. The structure tree visits an element
once; the parser tests an element's name a hundred times, which is what
interning is for and why the trade is different here. The name is already in
the text arena the parser decoded it into, **ASCII-lowercased** — `text-span`
is called with `lower` of 1 for an element name — so a byte comparison is the
whole of it.

And it is what makes §14.8.4's `Quote` reachable: *"an inline portion of text
that is attributed to someone other than the current author"* is `<q>` and
nothing else in HTML; `<blockquote>` is the block-level one and has
`BlockQuote` already. `<cite>` and `<dfn>` are `Span`s — the first is the
title of a work and the second the defining instance of a term, and §14.8.4
has a type for neither. It has `Reference`, which is *"a citation to content
elsewhere in the document"* and is a **pointer** rather than a title.

The gate asserts that `Quote` is reachable **only** this way, and that a name
which merely starts with one of the three is not one of them: `quote` is not
`q`, which is why the length is part of the comparison.

## What is not here

* **Building the tree**, which walks the box tree and is the producer's —
  this module answers one element at a time.
* **`/Alt` text**, which comes from `alt` and `aria-label` and is content, not
  structure.
* **Artifacts** (§14.8.2): running heads, page numbers and rules, which sit
  *outside* the structure tree. `<hr>` is the one this module already answers
  `none` for, and Chrome agrees — a page holding only an `<hr>` comes back
  with no structure tree at all.
* **`/RoleMap`**, which a writer needs only for a type outside §14.8.4, and
  this module never produces one.

(D421.)
