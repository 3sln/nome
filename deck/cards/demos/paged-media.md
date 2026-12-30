---
title: "Demo: paged media, inline"
summary: Margin boxes, footnotes, page floats and running elements, each a small document you can edit and render in this page.
tags: [demos, browser, css]
slug: demos/paged-media
---

# Demo: paged media, inline

Each demo below is a small document and the PDF nome makes of it, rendered in
this page. Edit the source and press **Render** (or Ctrl/⌘-Enter).

## Margin boxes and running heads

The page's margin boxes read the document: a named string set by each heading,
and the page counter.

<deck-demo id="margin-boxes" src="/demos/margin-boxes.js"></deck-demo>

## Footnotes

`float: footnote` moves a note to the foot of the page that calls it.

<deck-demo id="footnotes" src="/demos/footnotes.js"></deck-demo>

## Page floats and running elements

`float: top` and `float: bottom` with `float-reference: page` send a figure to the
head or foot of its page; `position: running()` moves an element into a margin box.

<deck-demo id="page-floats" src="/demos/page-floats.js"></deck-demo>

More examples are in [the playground](?c=demos/playground); what is and is not
supported is in [CSS support](?c=docs/css-support).
