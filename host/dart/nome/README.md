# nome

HTML and CSS paged media to PDF, over the [nome](https://github.com/3sln/nome) C library. The same engine, the same bundled fonts and the
same bytes as nome's Rust, Go, Java, C#, JavaScript and C bindings.

```dart
import 'dart:io';
import 'package:nome/nome.dart';

void main() {
  final pdf = renderPdf(File('invoice.html').readAsStringSync());
  File('out.pdf').writeAsBytesSync(pdf);
}
```

* **`renderPdf(html, {config, medium})`** renders with a fresh engine; **`Nome(config)`** is an engine that renders many documents
  (`render`, then `close`).
* **`NomeConfig`**: `settings` and `limits` by name (the names of every binding: see the repository's docs/settings.md and docs/limits.md),
  extra `stylesheets` at an origin, `baseUrl`, the viewport, `fileRoot` (the stock file resolver, below that directory only) and resource
  `packs`.
* **`Medium`**: the fallback page geometry in LayoutUnits (1/64 CSS pixel); `Medium.a4` is 794 x 1123 CSS pixels. Author `@page` rules
  can replace it.
* **Errors are exceptions**: a refused setting, a breached limit or a refused document throws `NomeException` with nome's own sentence.
* Rendering is synchronous; run it on a background isolate (`Isolate.run`) to keep a UI responsive.

## The native library

A build hook (`hook/build.dart`) bundles the prebuilt nome C library for the target: Linux x86_64 and arm64, macOS arm64 and x86_64,
Windows x86_64. It downloads `nome-c-<version>-<triple>.tar.gz` from the GitHub release of this version and checks it against a SHA-256
table generated into the package at release time; an archive that does not match is never used. Offline, or from a checkout, point it at
a directory of archives that `bb package --host c` built:

```yaml
hooks:
  user_defines:
    nome:
      native_dir: /path/to/dist/c
```

(or set `NOME_NATIVE_DIR`). The build hooks need Dart 3.10 or newer.

## Licence

MIT. The bundled fonts and data keep their own licences (THIRD_PARTY_NOTICES.md in the C bundle).
