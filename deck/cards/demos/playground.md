---
title: "Demo: the playground"
summary: Edit HTML and CSS and get the PDF, made in your browser by nome's WebAssembly module. Pick an example, choose PDF/A or PDF/UA, and download.
tags: [demos, browser, javascript]
slug: demos/playground
---

# Demo: the playground

nome runs in this page as WebAssembly, in a Worker. Edit the HTML and CSS on the
left and the PDF on the right follows. Pick an example, set a page size, PDF/A,
PDF/UA or PDF/X, and download the result. Nothing is uploaded: the document, the
fonts and the PDF stay in your browser.

<deck-demo id="playground" src="/demos/playground.js"></deck-demo>

## Good to know

- **The examples** are the repository's invoice and report, a paged-media
  showcase, a book, page floats, SVG and MathML, hyphenation, five scripts, a
  PDF/UA letter, and a document nome refuses (PDF/UA without a title), to show
  an error's `kind` and `code`.
- **Threads.** This page loads the serial module. GitHub Pages cannot send the
  cross-origin isolation headers the threaded module needs. Threads change the
  speed, never the bytes.
- **Fonts.** The fourteen bundled faces load when a document's `font-family`
  reaches them. The hyphenation dictionaries and the Arabic, Hebrew, Devanagari,
  Bengali and Thai packs load when a document needs them; the CJK packs are not
  served here.
- **Licences.** nome is MIT-licensed; the fonts and dictionaries this page
  loads are listed with their licences in [the notices](/runtime/notices.html).

The same render from code: [JavaScript](?c=guide/js#in-a-browser-the-playground).
