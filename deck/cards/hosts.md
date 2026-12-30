---
title: Hosts
summary: nome in Rust, Go, Java, C#, JavaScript and TypeScript, C, C++, Dart, Babashka and on the command line.
tags: [hosts, guide]
slug: hosts
---

# Hosts

The engine is written once in [kin](https://github.com/3sln/kin) and generated into
four native hosts. Everything else binds one of them. Every host gives the same
PDF bytes for the same input, configuration and fonts
([determinism](?c=docs/determinism)).

| Host | Built from | Guide |
| --- | --- | --- |
| Rust | generated Rust | [Rust](?c=guide/rust) |
| Go | generated Go | [Go](?c=guide/go) |
| Java | generated Java | [Java](?c=guide/java) |
| C# | generated C# | [C#](?c=guide/csharp) |
| JavaScript / TypeScript | the Rust build, as WebAssembly (serial, or threaded where the page is cross-origin isolated) | [JS/TS](?c=guide/js) |
| C | the Rust library behind `nome.h` | [C](?c=guide/c) |
| C++ | the C library behind `nome.hpp` | [C++](?c=guide/cpp) |
| Dart | FFI over the C library | [Dart](?c=guide/dart) |
| Babashka / Clojure | a pod over the Rust library | [pod](?c=guide/pod) |
| Command line | a thin Rust executable | [CLI](?c=guide/cli) |

What each guide names is the supported API; the rest is internal and may change
in any 0.x release. The differences between hosts are listed in
[api-differences.txt](https://github.com/3sln/nome/blob/main/host/api-differences.txt).

Also: [bring your own parser](?c=guide/dom-input) (hand nome a DOM instead of
HTML text), and [generators](?c=guide/generators) (stream rows into a very long
document).
