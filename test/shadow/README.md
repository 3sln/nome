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
