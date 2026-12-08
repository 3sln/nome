# nome

nome turns static HTML and CSS into paginated PDF, without a browser or a script
engine: invoices, receipts, reports, labels, letters and books. The same input,
configuration and fonts give byte-identical PDFs from every language binding.

One Kin source generates the Rust, Go, Java and C# libraries; JavaScript runs it
as WebAssembly, and C, C++, Dart and the Babashka pod bind the Rust library.

Quickstarts, one per language:
https://github.com/3sln/nome/tree/main/docs/guide (Rust `rust.md`, Go `go.md`,
Java `java.md`, C# `csharp.md`, JavaScript/TypeScript `js.md`, C `c.md`, C++
`cpp.md`, Dart `dart.md`, the pod `pod.md`, the CLI `cli.md`).

Settings, limits, fonts and security: https://github.com/3sln/nome/tree/main/docs

No file or network access and no system fonts unless you opt in. The engine is
MIT licensed; the bundled fonts and compiled data keep their own licences, listed
in THIRD_PARTY_NOTICES.md, fonts.edn and licenses/ in this package.
