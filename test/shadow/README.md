# Declarative shadow roots — transcribed, not vendored

These fixtures are **weaker evidence than `test/wpt-html`**, and the difference
is worth being explicit about.

The WPT declarative shadow DOM tests are browser-driven `.html` files that
assert against `host.shadowRoot` and `tmpl.content` through the DOM API. There
is no `.dat` corpus for them, so nothing can be vendored verbatim. What is here
is **transcribed**: each case's expected behaviour comes from a WPT test or from
the spec text, cited below, and the *notation* is ours.

That still beats fixtures written from the implementation — the behaviour comes
from outside — but it is a transcription, and a transcription can be wrong in a
way a vendored file cannot. Treat a failure here as "check the citation" before
"fix the parser".

## Two files

`declarative.dat` is about PARSING a `<template shadowrootmode>`.
`slots.dat` is about what happens next: which of the host's children each
`<slot>` takes, which is the DOM standard's *find a slot* and *assign
slottables*.

## Sources

* [`shadow-dom/declarative/declarative-shadow-dom-opt-in.html`](https://github.com/web-platform-tests/wpt/blob/master/shadow-dom/declarative/declarative-shadow-dom-opt-in.html)
  — "Non-fragment parsing needs no opt-in", and that a fragment parse leaves the
  template *as a template* with `shadowrootmode` still on it and the content in
  `.content`. That is the last two cases here.
* The `in head` rule for a `<template>` start tag in
  [whatwg/html `source`](https://github.com/whatwg/html/blob/main/source) —
  the refusals (topmost element, host already a shadow host), the attribute
  names, and that the template element is created *only onto the stack of open
  elements* and so leaves nothing in the document.

## Notation

html5lib's `.dat` format has none for a shadow root, so:

    | shadow open        a shadow root, and its mode
    | content            a template's contents, as html5lib spells it

A shadow root prints under its **host**, because that is where it hangs — the
host's children and the shadow root's children are different trees, which is
the whole of Shadow DOM.

## Sources for `slots.dat`

* [DOM, *find a slot*](https://dom.spec.whatwg.org/#find-a-slot) — the first
  slot in the shadow tree **in tree order** whose name matches, so two slots
  with one name leave the second empty.
* [DOM, *assign slottables*](https://dom.spec.whatwg.org/#assign-slotables) —
  the assigned nodes are the host's children in tree order, and a **slottable
  is an element or a text node**: a comment between two slotted elements is
  not one.
* [DOM, *slot name*](https://dom.spec.whatwg.org/#slot-name) — a slot's name
  is its `name` attribute or the empty string, and matching it is **exact**:
  `<slot name=A>` does not take `slot="a"`. That is not how anything else in
  HTML behaves, which is why there is a case for it.

## The `assigned` notation

html5lib has none for an assignment, so nome's serializer prints the assigned
nodes **by reference**, under an `assigned` line beneath the slot. They are
still the host's children and are still printed there too — an assignment is
not tree structure, and printing it as though it were would be claiming
something the arena does not say.

## The `#flat` section

A case may add a `#flat` section after its `#document`, and it is an **extra
assertion on the same parse**, not a different one: the case says what the
tree is, and then says what the *flattened* tree is — what layout walks, where
a host is replaced by its shadow tree and a slot by what was assigned to it,
or by its own children when nothing was.

Sources: [DOM, *flattened tree*](https://dom.spec.whatwg.org/#flatten) and
[HTML, *slot fallback*](https://html.spec.whatwg.org/multipage/scripting.html#the-slot-element)
— a slot with no assigned nodes shows its children, and those children are
not in the flattened tree when it does have some.
