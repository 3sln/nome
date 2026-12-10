# @3sln/nome-fonts

The fourteen fonts [nome](https://github.com/3sln/nome) bundles, unmodified, for its WebAssembly build
(`@3sln/nome`). The native SDKs carry these faces inside their packages; the WebAssembly module does not, so that
loading it fetches no fonts. The SDK resolves a `nome-font:` URL from this package only when a document's
`font-family` list reaches that face, so a page in one family loads five of the fourteen files.

    npm install @3sln/nome @3sln/nome-fonts

Without nome, `index.mjs` exports `fontURL(name)`, the URL of a file under `fonts/`.

| File | |
|---|---|
| `fonts/` | Arimo, Tinos (1.23) and Cousine (1.21), regular, bold, italic and bold italic (Apache-2.0); STIX Two Math 2.13 and Noto Sans Symbols 2 2.003 (OFL-1.1) |
| `fonts.edn` | each file's version, source, length, SHA-256 and CRC-32 |
| `index.mjs` | nome's, MIT (`LICENSE`) |
| `THIRD_PARTY_NOTICES.md`, `licenses/` | the fonts' licences and notices |

The package's version is nome's version; `fonts.edn` pins the upstream release of each face.
