# @3sln/nome-hyphenation

The ten hyphenation dictionaries the native builds of [nome](https://github.com/3sln/nome) bundle, as one file
for its WebAssembly build (`@3sln/nome`): Danish, Dutch, French, German (reformed spelling), Italian,
Portuguese, Spanish, Swedish, Hungarian and Turkish. The WebAssembly module includes English only; the SDK
loads this package once per instance, when a document first meets one of these languages. Without it, those
languages break only at the opportunities the author marked (`&shy;`), and `engine.missingHyphenation` names
them.

    npm install @3sln/nome @3sln/nome-hyphenation

`index.mjs` exports `hyphenationURL`, the URL of `patterns.bin` (the dictionaries' registry, generated from the
pinned pattern files by nome's `kin/scripts/hyphen.py`).

| Patterns | Licence used |
|---|---|
| Danish, Dutch, French, German, Italian, Spanish (hyph-utf8) | MIT |
| Portuguese (hyph-utf8) | BSD-3-Clause |
| Swedish (hyph-utf8 `hyph-sv.tex`) | LPPL 1.2 or later |
| Turkish (hyph-utf8 `hyph-tr.tex`) | LPPL 1.0 or later |
| Hungarian (LibreOffice `hyph_hu_HU.dic`) | MPL 1.1 (of MPL 1.1, GPL, LGPL) |

`index.mjs` is nome's, MIT (`LICENSE`). `THIRD_PARTY_NOTICES.md` holds every notice and licence text, and says
where the sources are.
