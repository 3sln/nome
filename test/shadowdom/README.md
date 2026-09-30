# Declarative shadow roots

`declarative.dat` and `slots.dat`, read by `bb treeconf` alongside the WPT
tree-construction corpus. They are **nome's own fixtures**, transcribed rather
than vendored: html5lib's `.dat` format predates shadow trees and has no
notation for one, and WPT's own declarative shadow DOM tests are driven from
script.

    bb treeconf                 # everything, WPT included
    bb treeconf declarative     # only this file
    bb treeconf slots -v        # and the first few failures, side by side

## Two lines of notation that html5lib does not have

A shadow root prints as `shadow <mode>`, indented under its host, with any
flags after the mode:

    |     <div>
    |       shadow open manualslots
    |         <slot>

and a slot's assignment prints by **reference**, under an `assigned` line:

    |         <slot>
    |           assigned
    |             "hello"

The assigned nodes are still the host's children and are still printed there.
An assignment is not tree structure — it is one cell per node saying which
slot took it — and printing it twice is how the two copies would come to
disagree.

`#flat` is a second assertion on the same parse: the **flattened tree**, where
a host's children are its shadow tree's and a slot's children are what was
assigned to it, or its own children when nothing was. **The slot itself stays
in the tree** — CSS Scoping 1 §2.2 — and vanishes from layout only because
HTML's user-agent sheet makes it `display: contents`. Until D859 these cases
printed the slot replaced, which `<details>`' `display: block` slot showed to
be the wrong tree.

## The five attributes beyond the mode

`shadowrootmode` is the one that decides whether a `<template>` becomes a
shadow root at all. The other five are recorded on the root as a bitset
(`nf-shadow-flags`), and they divide cleanly in two.

**Three are recorded and nothing reads them.** `shadowrootdelegatesfocus` is
about focus, `shadowrootclonable` about `cloneNode()` and
`shadowrootserializable` about `getHTML()` — a print engine has no focus, no
script and no DOM API, so none of the three can be observed here. They are
kept because a parse that dropped them could not be round-tripped, and the
gate asserts them for that reason alone.

**Two are observable, and observable *because* nome runs no script.** Each one
says *this will be supplied later*, and in a print engine later never comes:

* `shadowrootslotassignment=manual` says slots are assigned by
  `HTMLSlotElement.assign()` and not by name. Nothing calls it, so **nothing
  in that tree is ever assigned** and every slot shows its fallback content.
  The gate's pair is the whole argument: the same markup with and without the
  attribute, and the flattened tree says `"hello"` for one and `"fallback"`
  for the other.
* `shadowrootcustomelementregistry` sets the root's custom element registry to
  **null** rather than the document's, so that script may install a scoped one
  later. HTML's *look up a custom element definition* begins

  > If registry is null, then return null.

  so **nothing inside such a tree is ever a defined custom element**: `:defined`
  does not match it and nome's expander never runs on it. Those two are gated
  in `bb selectors` (`test/selectors/definedscoped.json`) and `bb annot`, not
  here — this file only proves the bit is read off the markup.

### `manual` is enumerated, and the other four are not

`shadowrootslotassignment` takes `named` or `manual`, so **presence is not the
question**: `shadowrootslotassignment=named` is the default said out loud, an
invalid value is `named` too, and a bare `shadowrootslotassignment` with no
value is `named` as well. Four fixtures say so, and the fifth
(`=MANUAL`) says the comparison is ASCII case-insensitive like every other
enumerated attribute in HTML.

`shadowrootcustomelementregistry` is boolean the other way round:
`shadowrootcustomelementregistry=anything` still sets the bit, because a
boolean attribute's value is not read.

## A null registry is inherited, which is what the nesting rows are for

An element's custom element registry is its **root's**, fixed when the element
is created; a shadow root that did not ask for a scoped registry takes its
**host's**, and the host is inside the outer tree. So one null root makes
every tree below it null, however many ordinary roots are nested in between —
and an ordinary root nested inside a null one does *not* get the document's
registry back.

`null-registry` is therefore a walk to the top of the chain and not a look at
the nearest root, and it crosses shadow boundaries without being told to: a
shadow root's `nf-parent` is its host (D80), so the same edge that makes a
shadow root unreachable from `first-child` makes the way *out* of one an
ordinary step up.

## Six mutations

Measured across the three gates the two observable attributes reach.

| mutation | treeconf | selectors | annot |
| --- | --- | --- | --- |
| the registry attribute sets no bit | 1966/1968 | 353/361 | 99/101 |
| only the *nearest* shadow root counts | — | 357/361 | 101/101 |
| the lookup ignores a null registry | 1968/1968 | 353/361 | 99/101 |
| `shadowrootslotassignment` is boolean | 1965/1968 | 361/361 | 101/101 |
| `manual` assigns and `named` does not | 1959/1968 | 350/361 | 101/101 |
| expansion does not ask about the registry | 1968/1968 | 361/361 | 99/101 |

Three of them say something worth keeping.

**The second one is the nesting rule.** It stops the walk at the first shadow
root it meets instead of carrying on to the top, and only four rows notice —
the ones about a plain shadow root nested inside a null one. Without those
rows the inheritance would have been an assertion in a comment.

**The fourth turns only one gate red**, and that is right: whether
`shadowrootslotassignment=named` sets the bit is a question about the *parse*
and about nothing else, because the bit it wrongly sets then changes what
`assign` does — which the fifth mutation is for.

**The fifth reaches `bb selectors` as well as this gate**, because
`::slotted()` is a question about assignment. Two gates built for different
subjects fail on the same broken line, which is what a seam looks like when
it holds.

## What is not here

**Scoped registries themselves.** `CustomElementRegistry.initialize()` is
script, and the attribute's whole meaning in nome is the *absence* it leaves
behind. If a host ever wants to register an expander against a subtree rather
than a document, this bit is where it would attach — and it would stop being
a synonym for "never".

**`shadowrootmode` on a fragment parse.** `innerHTML` does not allow
declarative shadow roots, which is a flag on the parse rather than on the
markup; the fixture for that is the last one in `declarative.dat`.
