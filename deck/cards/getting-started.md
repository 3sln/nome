---
title: Getting started
summary: Build nome from source, render the example invoice with the command line tool, then pick the guide for your language.
tags: [getting started, install, cli]
slug: getting-started
---

# Getting started

> **Pre-release.** No package or release archive has been published: nothing on
> this page installs from a registry. You build nome's artifacts locally, at the
> version `version.edn` names (<version>), and APIs and output may change before
> a first release.

## Build the command line tool

You need [Babashka](https://babashka.org/), Python 3 and a Rust toolchain. From a
checkout of [the repository](https://github.com/3sln/nome):

```sh
bb package --host cli
```

That writes a release-style archive to `dist/cli/`. Extract it, put its directory
on your `PATH`, and copy [the example invoice](https://github.com/3sln/nome/blob/main/examples/invoice/index.html)
to `invoice.html`:

```sh
nome invoice.html -o out.pdf
nome --version
```

The PDF is [the committed one](/examples/invoice/output.pdf), byte for byte. The
same command takes `-o page.png` or `-o page.svg` for page images (the extension
names the format; `--format` overrides it),
`--setting pdf-ua=yes` for an accessible tagged PDF, and `--root DIR` to let the
document load stylesheets, images and fonts from a directory. The
[command line guide](?c=guide/cli) has the rest.

## From code

Each language guide starts with a quickstart that `bb docs --check` compiles and
runs against the locally packaged SDK:

| Language | Build the package | Guide |
| --- | --- | --- |
| Rust | `bb package --host rust` | [Rust](?c=guide/rust) |
| Go | `bb package --host go` | [Go](?c=guide/go) |
| Java | `bb package --host java` | [Java](?c=guide/java) |
| C# | `bb package --host csharp` | [C#](?c=guide/csharp) |
| JavaScript / TypeScript | `bb package --host js --host fonts` | [JS/TS](?c=guide/js) |
| C and C++ | `bb package --host c` | [C](?c=guide/c), [C++](?c=guide/cpp) |
| Dart | `bb package --host c`, then `host/dart/nome` | [Dart](?c=guide/dart) |
| Babashka / Clojure | `bb package --host pod` | [pod](?c=guide/pod) |

The planned registry names (crates.io, Maven Central, NuGet, npm, pub.dev) are
listed in the [README](https://github.com/3sln/nome#install); they are not live.
Maintainers: the [releasing runbook](?c=docs/releasing).

## Or in this page

The [playground](?c=demos/playground) runs the WebAssembly build here, with the
same examples. It is the quickest way to see what nome does with your own HTML.
