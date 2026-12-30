---
title: Introduction
summary: Static HTML and CSS in, paginated PDF out, without a browser or a script engine. One engine for Rust, Go, Java, C#, JavaScript, C, C++ and Dart.
tags: [getting started, overview]
slug: introduction
---

# nome

**HTML and CSS paged media to PDF, without a browser.**

> **Warning: nome is pre-release software.** Nothing has been published yet: there
> is no release, no registry package and no stability promise. APIs, settings and
> PDF output may change without notice. Use it with caution, if at all, for now,
> and check its output before you rely on it.

nome turns static HTML and CSS into paginated PDF without a browser or a script
engine. It is built for services that render many small and medium documents
(invoices, receipts, reports, labels, letters) and it also handles books and very
long reports.

- **One engine, every language.** The engine is written once in
  [kin](https://github.com/3sln/kin) and generated into Rust, Go, Java and C#.
  JavaScript and TypeScript run it as WebAssembly; C and C++ link the Rust
  library; Dart, a Babashka pod and the `nome` command line tool sit on top of
  those. See [hosts](?c=hosts).
- **Deterministic.** The same input, configuration and fonts give byte-identical
  PDFs on every host, run after run and at any thread count
  ([determinism](?c=docs/determinism)).
- **Paged media.** `@page` boxes, margin boxes, named pages and page counters;
  running heads (`string-set`) and running elements (`position: running()`);
  footnotes; page floats; cross-references and leaders; block, inline, table,
  flex, grid and multi-column layout fragmented across pages; writing modes,
  bidirectional text, ruby and hyphenation. SVG (inline and as images) and MathML
  are drawn natively. Feature by feature, with what is not done, in
  [CSS support](?c=docs/css-support).
- **PDF output.** Tagged PDF and PDF/UA-1, PDF/A, PDF/X with CMYK conversion,
  encryption, fillable forms, attachments and Factur-X, imposition; PNG and SVG
  page output. A profile the document cannot meet is refused by name
  ([settings](?c=docs/settings)).
- **Safe to embed.** Bundled fonts by default, no file or network access unless
  the embedder registers a resolver, and limits on every resource a hostile
  document could exhaust ([security](?c=docs/security), [limits](?c=docs/limits)).
- **MIT licensed.** The bundled fonts keep their own licences.

## Try it

- [The playground](?c=demos/playground): edit HTML and CSS and get the PDF, made
  in this page by nome's WebAssembly module. Nothing is uploaded.
- [Paged media, inline](?c=demos/paged-media): margin boxes, footnotes and page
  floats, each a small document to edit and render.

## How fast, how large

These are measurements recorded in the repository, on particular workloads and
machines, not guarantees for every input.

- On many small and medium documents nome measures about **10× Chrome's CPU
  throughput** per document; on long, text-dense books the target is 2× today,
  with a staged plan toward 4× ([SPEC §1.3](https://github.com/3sln/nome/blob/main/SPEC.md#13-goals--what-nome-is-for)).
- Long documents render in windows, so memory stays bounded. A synthetic
  financial ledger of **75,758 pages** rendered in 898 CPU seconds on the Rust
  host with a 1,672 MiB live peak, and 151,503 pages (a 1.93 GB PDF) in 1,883
  seconds; Rust and Go wrote the same file
  ([stress note §19](https://github.com/3sln/nome/blob/main/docs/research/stress-financial-2026-12.md)).
  Rows can stream in from a file, standard input or a program
  ([generators](?c=guide/generators)).

## Where next

- [Getting started](?c=getting-started): build nome locally and render a first PDF.
- [Hosts](?c=hosts): one guide per language, and the [command line](?c=guide/cli).
- Reference: [CSS support](?c=docs/css-support), [settings](?c=docs/settings),
  [fonts](?c=docs/fonts), [limits](?c=docs/limits), [security](?c=docs/security),
  [determinism](?c=docs/determinism), [conformance](?c=docs/conformance).
- The normative specification is [SPEC.md](https://github.com/3sln/nome/blob/main/SPEC.md);
  the plan and decision log are in [ROADMAP.md](https://github.com/3sln/nome/blob/main/ROADMAP.md).
