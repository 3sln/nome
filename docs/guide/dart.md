# Dart quickstart

Dart 3.10 or newer (build hooks). Desktop targets: Linux x86_64 and arm64, macOS
arm64 and x86_64, Windows x86_64.


Packages are **not published yet**. The instructions here consume local `bb package`
artifacts at the version `version.edn` names (`<version>` below); no registry install is implied.
See [the install table](../../README.md#install) for planned registry coordinates.
Package assembly requires the corresponding toolchain; [releasing](../releasing.md)
lists the complete maintainer setup.

The package `nome` ([host/dart/nome](../../host/dart/nome/README.md), D1486) is a
small Dart API over [nome's C library](c.md), called through `dart:ffi`. Its build
hook bundles the shared library of the C archive (`libnome.so`, `libnome.dylib` or
`nome.dll`) as a code asset, the way emon's Dart packages bundle emon's: a published
version downloads `nome-c-<version>-<triple>.tar.gz` from the GitHub release and
checks it against a SHA-256 table written into the package at release time; a
checkout names a local directory instead.

Run `bb package --host c` (it writes `dist/c/nome-c-<version>-<triple>.tar.gz`). In
your application's `pubspec.yaml`, depend on the package by path and point its hook
at that directory:

```yaml unverified: an application's own pubspec; paths are the reader's checkout
dependencies:
  nome:
    path: /path/to/nome/host/dart/nome

hooks:
  user_defines:
    nome:
      native_dir: /path/to/nome/dist/c
```

(`NOME_NATIVE_DIR` works too when the user-define is absent.) Copy
[the invoice HTML](../../examples/invoice/index.html) into your working directory as
`invoice.html`, save the program below as `bin/main.dart` and run `dart run bin/main.dart`. It
writes `out.pdf`, byte for byte the PDF every other binding writes for this input
(`bb dart` checks that against `examples/invoice/output.pdf`). Settings change the
bytes: `renderPdf(html, config: const NomeConfig(settings: {'pdf-ua': 'yes'}))`
writes a tagged PDF/UA-1 file instead.

```dart unverified: the same calls bb dart's tests make (host/dart/nome/test/nome_test.dart)
import 'dart:io';

import 'package:nome/nome.dart';

void main() {
  final html = File('invoice.html').readAsStringSync();
  try {
    final pdf = renderPdf(html);
    File('out.pdf').writeAsBytesSync(pdf);
  } on NomeException catch (e) {
    stderr.writeln(e.message);
    exitCode = 1;
  }
}
```

## The API

- `renderPdf(html, {config, medium})` renders with a fresh engine.
  `Nome(config)` is an engine for many documents: `render(html, {medium})`, then
  `close()` (a finalizer frees an engine that is dropped without it).
- `NomeConfig`: `settings` and `limits` by name (the [settings](../settings.md) and
  [limits](../limits.md) of every binding), extra `stylesheets`
  (`Stylesheet(css, origin: SheetOrigin.user)`), `baseUrl`, the viewport, `fileRoot`
  (the stock file resolver, below that directory only, with optional
  `fileExtensions`), resource `packs` (the bytes of `nome-pack-NAME-V.nomepack`),
  the press's `outputIntent` (a CMYK ICC profile) and a `packHandler`.
- `PackHandler` (D1462's pack hook; the Dart package's since D1488): `mode`
  (`PacksMode.never`, `cache`, `auto`), `required`, `cacheDir` (null the `nome`
  command's cache, `''` none), `mirrors`, and `onPackNeeded(PackRequest)`, answered
  synchronously during `render` with `PackDecision.fetch()`, `.decline()`, `.defer()`,
  `.provide(bytes)` or `.provideSource(source)` -- a `PackSource`, a `size` and
  `readAt(offset, buffer)`, so nome needs no path or file handle -- and
  `onPackStatus(PackStatus)`. A PDF/X or CMYK job with no `outputIntent` asks it for
  its condition's press profile (`kind` `icc`, FOGRA51 by default; the `.icc`, `.icm`
  or publisher's `.zip` may be provided); `takePackNotes()`, `packSummary()` and
  `packStatusJson()` say what it came to.
- `Medium`: the fallback page geometry in LayoutUnits (1/64 CSS pixel).
  `Medium.a4` is 794×1123 CSS pixels, what every quickstart uses;
  `Medium.css(width, height)` takes CSS pixels. Author `@page` rules can replace it.
- **Errors are exceptions.** An unknown setting, a refused value, a breached limit or
  a refused document throws `NomeException`, whose `message` is nome's own sentence
  (`the nodes limit is 1 and this document reached 2. ...`), and whose `kind` is one
  of the six words every SDK uses (D1484): `limit`, `refused`, `tree`, `config`,
  `executor` or `internal` (a bug in nome), read from the C API's
  `nome_last_error_kind`. The C API gives no separate name, so there is no `name`
  field; the sentence starts with it (`pdf-ua-title: ...`).
- `Nome.version` is the loaded library's version.

Rendering is synchronous and holds the calling isolate; run it with `Isolate.run`
to keep a Flutter UI responsive. The package covers the C API's basics, expanders
and generators (below); `ctx.expand`, the provider, custom resolvers and DOM input
are the C API's ([C](c.md)) and not yet bound.

## Expanders and generators

`NomeConfig(expanders: {'x-card': (ctx) => ExpanderAnswer(shadow: ...)})`
registers expanders (D1706): each is called synchronously during `render` with
an `ExpandContext` (`element`, `tagName`, `attr(name)`, `live`) and answers an
`ExpanderAnswer` (`shadow`, `children`, `state`; an empty part is declined).
`NomeConfig(generators: {'x-ledger': Generator(open, token: 'ledger@1')})`
registers **generators** (BG3b; [SPEC 2.0.5](../../SPEC.md#205-generators-data-driven-expanders-bg3a-d1698)): `open(ctx)` answers a
`GeneratorFrame(head:, tail:, state:, rows:)`, `rows` a `GeneratorRows` whose
`next(want)` answers a chunk of complete rows or null at the end and whose
`close()` runs exactly once on every path. An exception from an expander or a
generator's `open`, `next` or `close` fails the render with a `NomeException`
(`generator-failed`, kind `refused`, for a generator) whose `cause` is what was
thrown. The PDF is the same rows written as a declarative shadow root, byte for
byte (`bb dart`).

```dart unverified: a sketch; bb dart's tests (host/dart/nome/test/nome_test.dart, D1706) run this shape
class Ledger implements GeneratorRows {
  Ledger(this.cursor);
  final Cursor cursor;
  @override
  String? next(int want) => cursor.atEnd ? null : cursor.take(want).map(rowHtml).join();
  @override
  void close() => cursor.release();
}

final nome = Nome(NomeConfig(generators: {
  'x-ledger': Generator((ctx) => GeneratorFrame(head: head, tail: '</tbody></table>', rows: Ledger(db.query(ctx.attr('year')))),
      token: 'ledger@1'),
}));
```

## Writing to a stream

`renderTo` hands the PDF to a callback as it is made (BG1a, D1623): the same
bytes as `render`, without the whole file in memory. The callback runs
synchronously on the rendering isolate; one that throws stops the render with
the `NomeException` `sink-failed` (kind `refused`).

```dart unverified: the same calls bb dart's tests make (host/dart/nome/test/nome_test.dart)
final out = File('out.pdf').openSync(mode: FileMode.write);
nome.renderTo(html, out.writeFromSync);
out.closeSync();
```

## Raster backends

Pass `rasterBackend:` an implementation of `RasterBackend` (`name`,
`capabilities`, `open()`) to `NomeConfig` to register a
[raster backend](../raster-backend.md). `open()` returns a `RasterSession`
(`define(RasterResource)`, `render(RasterUnit unit, Uint8List dst)`, optional
`notice(String)` and `close()`), opened at a render's first raster unit and
closed when it ends. `render` fills `dst` (width x height x 4 samples in
`unit.format`; zeroed, or holding the previous frame when `unit.damage` is
not null) synchronously on the calling isolate; `unit.tape`, `dst` and a
resource's `data` are views valid for the call. Units with missing
capabilities go to the built-in and `notice` receives the reason. A callback
exception becomes a `NomeException` with `raster-backend-failed` in its
message and the original error as its `cause`. Call `close()` to release the
callbacks.

## Distribution

The release (docs/releasing.md, "Dart: pub.dev") builds the C archive on every
target, adds `nome-dart-<version>.tar.gz` (the package stamped with the version and
the archives' SHA-256 table) to the GitHub release, and `pub.yml` publishes it to
pub.dev. The first publish is the owner's, by hand.

## Supported API

Only what this guide names is the supported API (D1571); anything else may change in any 0.x release. `package:nome/nome.dart` exports the API; what `lib/src/` holds beyond it is not.
