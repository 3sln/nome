# The nome command

Packages and release archives are **not published yet**. Run `bb package --host cli`
and extract the matching archive in `dist/cli`. Add its directory to PATH and copy
[the invoice](../../examples/invoice/index.html) to `invoice.html`.

The native release archive contains a thin Rust executable over the ordinary
library. It reads UTF-8 HTML, renders with the stock engine and writes PDF.
The following commands are executed against the packaged CLI by `bb docs --check`:

```sh snippet=cli.sh
nome invoice.html -o out.pdf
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

Use `nome invoice.html -o out.pdf --root ./assets --limit pages=100` for
confined linked resources, or add `--allow-host example.org` for that HTTP(S)
host. `--setting forms=interactive` makes HTML controls fillable PDF fields.
`--attach FILE[,RELATIONSHIP[,MIME[,DESCRIPTION]]]` embeds a file (Factur-X with
`--setting factur-x="EN 16931" --setting conformance=PDF/A-3b`), and
`--setting encryption=aes-256 --setting user-password=...` encrypts the PDF.
A tagged job can use `--setting pdf-ua=yes`; see the profile refusals in
[settings](../settings.md). Try the [report](../../examples/report/index.html)
with the same command. [Install](../../README.md#install), [limits](../limits.md),
[security](../security.md) and [determinism](../determinism.md) describe the contract.
