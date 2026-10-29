# The nome command

The native release archive contains a thin Rust executable over the ordinary
library. It reads UTF-8 HTML, renders with the stock engine and writes PDF:

```sh
nome input.html -o out.pdf
nome input.html -o out.pdf --root ./assets --setting pdf-ua=no --limit pages=100
nome input.html -o out.pdf --allow-host example.org
nome --version
```

`--setting NAME=VALUE`, `--limit NAME=INTEGER` and `--allow-host HOST` may repeat.
The config uses the last setting/limit, and collects host grants. Numeric
limits must fit i32; Kin validates names and enforces bounds. Stock files are
registered only with `--root`; their canonical root confinement, symlink and
extension policy remain in Kin. HTTP(S) is registered only when a host grant
is given and uses the stock DNS pinning, private-address and redirect policy.
A host grant never disables the default private-address denial.
Neither resolver is otherwise registered. The input file itself is direct CLI
I/O; resources resolve against its canonical file URL. Use --root for linked
stylesheets/images/fonts, and keep the root as narrow as needed.

The fallback medium is 794×1123 CSS pixels at 64 units per pixel, horizontal
LTR. CSS @page can replace it. Bundled fonts are deterministic by default;
system-font settings inherit the caveat in [fonts](../fonts.md). Version output
is package metadata and never changes the PDF. Invalid arguments or engine
refusals print a diagnostic on stderr and exit nonzero. Output is written only
after rendering succeeds. All rendering/resource-admission logic is Kin.
