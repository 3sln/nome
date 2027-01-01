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

The `-o` extension names the output format when `--format` (or `--setting
output-format=`) does not: `.pdf` writes PDF, `.png` PNG and `.svg` SVG, matched
without regard to case, so `nome invoice.html -o page.png` writes PNG. Any other
extension, or none, writes PDF as before. An explicit `--format` always wins,
even against the extension: `--format pdf -o out.png` writes PDF bytes (D2007).
A multi-page PNG or SVG output is one file per page, `out-1.png`, `out-2.png`.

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
confined linked resources (a very large report may need `--limit work=N`, the
layout work budget, if a refusal names it; see [limits](../limits.md)), or add `--allow-host example.org` for that HTTP(S)
host. `--setting forms=interactive` makes HTML controls fillable PDF fields.
`--attach FILE[,RELATIONSHIP[,MIME[,DESCRIPTION]]]` embeds a file (Factur-X with
`--setting factur-x="EN 16931" --setting conformance=PDF/A-3b`), and
`--setting encryption=aes-256 --setting user-password=...` encrypts the PDF,
with keys from the platform's CSPRNG; `NOME_FIXED_ENTROPY=seed` fixes them for
tests only ([encryption](../settings.md#encryption)).
A tagged job can use `--setting pdf-ua=yes`; see the profile refusals in
[settings](../settings.md). Try the [report](../../examples/report/index.html)
with the same command. [Install](../../README.md#install), [limits](../limits.md),
[security](../security.md) and [determinism](../determinism.md) describe the contract.

## XHTML input

An input ending `.xhtml` or `.xht` is read by the XHTML compiler: XML 1.0
with Namespaces, an XML document, the first error fatal with its line and
column (D1468). `--input-format html|xhtml` overrides the extension. A CLI
built with `--features noxhtml` has no XHTML compiler; such an input is then
an error that says so, and `--input-format html` reads the file as HTML.
See [Bring your own parser](dom-input.md#the-xhtml-compiler).

## Language resources

Hyphenation dictionaries beyond the built-in ones, and the optional font packs,
are resources the CLI manages (B15; SPEC "Registered dictionaries", rule 5).
The library never downloads anything; the command does, and only what its
pinned catalogue names: each entry is an id, its language tags, a format, the
exact size, a SHA-256, an SPDX licence and an HTTPS URL at a fixed upstream
commit ([hyph-utf8](https://github.com/hyphenation/tex-hyphen), [LibreOffice
dictionaries](https://github.com/LibreOffice/dictionaries), the Noto packs).
`nome resources list` prints it, with what is cached and locked;
[the licence decisions](../research/resource-catalogue.md) say why each file is
in, `fetch-only` (copyleft: fetched into your cache, never shipped by nome) or
out.

When a render reports `missing-hyphenation` for a `lang`, the CLI asks the
library's pack requests for it (D1462, [settings](../settings.md#pack-requests)):
the tag is looked up (the longest catalogue tag that is the tag or a
`-`-bounded prefix of it), the dictionary comes from the cache or is
downloaded -- the pinned URL, then the same commit on jsDelivr -- verified,
registered and the document rendered again. A `fetch-only` dictionary
(GPL, LGPL: nome never ships it) is your choice: the CLI shows its licence and
URL and fetches it only with `--accept-licences` or a yes at its prompt on a
terminal. A script no font draws names its font pack in a hint; `--fetch-fonts`
downloads it (a cached one is always used). `--mirror URL` (repeatable; a
base, asked as `BASE/sha256/HEX`, or a template with `{sha}`, `{id}`,
`{name}`) is tried after those, by renders and by `nome resources fetch`
alike (D1473). `--require-packs` makes a render whose request ended without
its bytes an error that writes nothing (`pack-required: NOTE | NOTE`), its
hints still printed. `--cache-limit BYTES` caps the cache: after a download
the least recently used files are deleted until it fits (D1478; never the one
just downloaded); `nome resources prune --max-bytes N` does the same once
over what is cached, whatever names the files (D1483). `--offline`
never uses the network; the warning then names the command that would fetch
it:

```text unverified: the shape of the warning; bb cli checks its words
nome: warning: missing-hyphenation: no dictionary for pl (hyphens: auto breaks only at &shy;)
nome: hint: hyph-utf8/pl is not cached and the network is off; `nome resources fetch pl` downloads hyph-utf8/pl
```

A run of Lao, Khmer or Myanmar with no word list is reported the same way
(`nome: warning: missing-segmentation: no word list for lo ...`) and answered
the same way, from the catalogue's `segmentation` rows (ICU's `laodict.txt`,
`khmerdict.txt`, `burmesedict.txt`); Thai's word list is built in.
`--segmentation TAG=PATH` registers an ICU word list of your own.

`--hyphenation TAG=PATH[:FORMAT]` registers a file of your own (`tex`, `pat` or
`dic`, by default from the extension), overriding any other dictionary for that
tag; `--font-pack NAME=PATH` registers a pack file and `--font-pack NAME` the
cached one. URLs in documents are never fetched by this mechanism.

**Resource packs** (SPEC "Registered dictionaries", rules 5 and 6) bundle a
language's or a region's dictionaries and fonts: `hyphenation-de` ...
`hyphenation-tr`, `hyphenation-bundled`, `europe-west`, `europe-nordic`,
`europe-central-east`, `mena`, `south-asia`, `southeast-asia` (the Thai face,
Thai hyphenation and the Lao, Khmer and Myanmar word lists), `segmentation-lo`,
`segmentation-km`, `segmentation-my` and `cjk`.
`nome resources fetch europe-west` fetches its members (each pinned on its own
catalogue row), `--pack europe-west` registers them, `--pack FILE.nomepack`
registers a pack file as the libraries' `Config.Pack` does, and `nome
resources pin europe-west` locks every member. The default `nome` carries the
ten bundled dictionaries (Danish, Dutch, French, German, Hungarian, Italian,
Portuguese, Spanish, Swedish, Turkish); a slim build (`cargo build --features
slim`) does not, and a missing one of those languages is then fetched as its
`hyphenation-LANG` pack's member -- the same file the default build bundles,
so the PDF is the same.

```sh unverified: needs the network the first time
nome resources fetch pl de-1901 devanagari   # ids, language tags or font pack names
nome resources fetch cjk                     # a resource pack: its members
nome resources verify                        # re-hash every cached file
nome resources pin pl                        # write ./nome-resources.lock
nome resources prune                         # drop stale or partial files
nome resources prune --max-bytes 200000000   # or the least recently used until 200 MB fit
```

The cache is per user: `NOME_CACHE_DIR`, else `$XDG_CACHE_HOME/nome`, else
`~/Library/Caches/nome` (macOS), `%LOCALAPPDATA%\nome\cache` (Windows) or
`~/.cache/nome`. Files are named by their SHA-256 and checked (size and digest)
when read; a download goes to a temporary file, is checked, then renamed,
over HTTPS only, with no redirect followed. A corrupt file is removed. A
render does not hash a file again while its size and modification time are
the ones `resources/memo/HEX` recorded when it was last checked (D1478);
`nome resources verify` always hashes, and `prune` drops memos whose file
is gone.

**Reproducible builds.** `nome resources pin ID|TAG...` writes
`nome-resources.lock` in the current directory (or `--lockfile PATH`): exact
ids, the tags each is registered for, sizes and hashes. With a lockfile present
a render registers every locked resource first and uses nothing else -- no
auto-fetch, no other cached dictionary -- and a locked resource it cannot get
with exactly that hash is an error, not a different PDF. Commit the lockfile;
`nome resources fetch` with no names restores its resources into a fresh cache.

## Threads

`--threads N` runs a long document's independent units on N workers (PP0, D1472); 0, the default, and 1 are serial. **Any N gives the same bytes** ([threads](../settings.md#threads-the-executor)).

## Raster backends

`--raster-backend NAME` picks who draws the raster units (PNG pages, the raster islands of PDF and SVG pages, filter primitives) at a fast `quality` preset (`thumbnail`, `draft` and `preview`, the default). At `--setting quality=review` or `master` the built-in draws every unit whatever is named.

- `auto`, the default: Vello on the GPU (`vello-gpu`) when a hardware GPU adapter answers within 2 seconds, else Vello on the CPU (`vello-cpu`). The choice is made once, at the render's first raster unit, so a PDF with no raster island never touches the GPU. A software adapter (llvmpipe, lavapipe, WARP) does not count. No adapter, a headless machine or CI is no error, just `vello-cpu`. `NOME_RASTER_GPU=off` turns the GPU arm off.
- `vello-cpu`: Vello's CPU rasteriser on `--raster-threads N` workers of its own (0 is the rendering thread itself; the default is the machine's parallelism less one, at most 8).
- `vello-gpu`: Vello on the GPU through wgpu (Metal, Vulkan or DX12), any adapter; no adapter is an error.
- `builtin`: the built-in rasteriser with no backend installed, the byte reference.
- `builtin-tape`: the built-in behind the raster port, one session a render, which gives the built-in's bytes.

Both Vello engines draw fills, strokes and dashes, clips, transforms, groups with opacity and the sixteen blend modes, linear and radial gradients, images and tiles, pictures, glyphs from the document's fonts and the sRGB flood primitive, in 8-bit sRGB (premultiplied or straight). The rest (patterns, masks, conic gradients, the other filter primitives, linear-light units) they leave to the built-in, unit by unit. **Their bytes are their own**: `vello-cpu`'s are stable from run to run and at any thread count on one machine; `vello-gpu`'s may differ between adapters and drivers. For bytes that are the same everywhere use `--raster-backend builtin` or a reference preset. A CLI built with `--no-default-features` has neither engine, and `auto` is then the built-in.

`--raster-report` prints one line per raster unit on standard error, `raster: NAME: SENTENCE`, saying which rasteriser drew it and why, and, for `auto`, one `raster: auto chose ...` line naming the engine and the adapter ([raster backends](../raster-backend.md)). `bb raster-plugin --backend X` is the conformance report for a backend, and `bb raster-vello` the Vello engines' gate.

## Large documents

The PDF is written straight to the output file as it is made (BG1a, D1623),
under the name `OUTPUT.part` beside it until the render succeeds, then renamed;
a render that fails leaves neither. Page PNGs and SVGs are written whole, a
file a page.

## Generators: rows from a file, standard input or a program

The [financial statement walkthrough](generators.md) runs the same ledger
from an SDK cursor, a CLI process and an Arrow file.

`--generator TAG=SOURCE` makes the custom element `<TAG>`'s shadow root from
rows (BG3b, D1706; [SPEC 2.0.5](../../SPEC.md#205-generators-data-driven-expanders-bg3a-d1698)):
the frame's head, a row per record, the frame's tail. The PDF is byte for byte
the same document with those rows written as a declarative shadow root. It may
repeat, one per tag. SOURCE is one of:

| SOURCE | Rows from |
| --- | --- |
| `file:PATH` | a file |
| `-` or `stdin:` | standard input |
| `exec:["PROGRAM","ARG",...]` | a program's standard output: a JSON array of strings, the argv, run with **no shell** (so an SQL statement with commas and quotes is one argument); `exec:PROGRAM` for a program with no arguments |

Three options modify the `--generator` before them:

- `--rows-format csv|jsonl|arrow`: CSV (RFC 4180: the first record is the
  header; quoted fields may hold commas, quotes as `""` and line breaks; CRLF
  or LF; a UTF-8 BOM is skipped; a short record's missing fields are empty),
  JSON lines (one object a line; the first object's member names are the
  columns; a string is itself, a number as written, `true`/`false`, `null`
  empty, an array or object its compact JSON) or an Arrow IPC stream or file
  (flat columns, plain or dictionary-encoded, uncompressed: integers and
  decimals exactly, floats shortest round-trip, dates and times ISO 8601 with
  a zoned timestamp as a UTC instant ending `Z`, booleans `true`/`false`,
  binary as hex, null empty). The default is the file's extension (`.csv`,
  `.jsonl`/`.ndjson`, `.arrow`/`.arrows`/`.ipc`/`.feather`), else CSV.
- `--row-template FILE`: one row's markup with `{column}` placeholders, each
  replaced by that column's value HTML-escaped (`&`, `<`, `>`, `"`, `'`);
  `{{` and `}}` are literal braces. A placeholder the source has no column for
  fails the render, naming the columns. The default is
  `<tr part="row"><td>{first}</td>...</tr>`, a cell a column.
- `--frame FILE`: the head and the tail, split at a `<!--rows-->` marker. The
  default is `<table part="table"><thead><tr part="header"><th>column</th>...</tr></thead><tbody>`
  and `</tbody></table>`. The rows live in the shadow root, so the outer sheet
  does not reach them: put a `<style>` in the frame, or style the default
  table's parts (`x-ledger::part(row) { ... }`).

Rows are read a chunk at a time (about one and a half pages of rows), every
byte counted against the `generated-bytes` limit and every chunk against
`work` ([limits](../limits.md)). A file is read again for each pass of a
render; standard input and a program's output are read once, their rows kept
for the second pass a [language resource](#language-resources) request takes.
A program that exits non-zero fails the render with
`generator-failed: the generator for <TAG> failed at chunk N: PROGRAM exited with status S: STDERR`
(its stderr's last 2 KiB); one that cannot be started fails `opening`; a
malformed record names its line. Nothing is written when a render fails.

### Recipes

sqlite3 (`-header` writes the column names the template uses):

```sh unverified: bb cli runs this recipe's shape against sqlite3 (kin/scripts/cli, D1706)
nome report.html -o report.pdf \
  --generator 'x-ledger=exec:["sqlite3","-csv","-header","ledger.db","select code, name, printf(''%.2f'', fy) as fy from ledger order by code"]'
```

DuckDB, CSV to standard output (`/dev/stdout`; DuckDB writes decimals and dates as text already):

```sh unverified: needs the duckdb command; D1706 checked DuckDB 2.0.1's CSV and Arrow output against the readers, not this command line
nome report.html -o report.pdf \
  --generator 'x-ledger=exec:["duckdb","-c","COPY (SELECT code, name, fy FROM read_csv(''ledger.csv'') ORDER BY code) TO ''/dev/stdout'' (FORMAT csv, HEADER)"]'
```

DuckDB reading Parquet on S3 (the `httpfs` extension and your S3 credentials,
e.g. `CREATE SECRET (TYPE s3, PROVIDER credential_chain)`), keeping types as
Arrow: DuckDB's own `COPY` has no Arrow format, so a few lines of Python
(`duckdb` and `pyarrow`) write the IPC stream, or the `nanoarrow` community
extension's `COPY ... TO '/dev/stdout' (FORMAT arrows)` does:

```sh unverified: needs duckdb, pyarrow and S3 access; D1706 rendered this Python's IPC stream (decimal, date, timestamp, null and bool columns) byte for byte as its DSD
cat > rows.py <<'EOF'
import sys, duckdb, pyarrow as pa
duckdb.sql("INSTALL httpfs; LOAD httpfs; CREATE SECRET (TYPE s3, PROVIDER credential_chain)")
t = duckdb.sql("SELECT code, name, fy FROM read_parquet('s3://my-bucket/ledger/*.parquet') ORDER BY code").to_arrow_table()
with pa.ipc.new_stream(sys.stdout.buffer, t.schema) as w:
    w.write_table(t)
EOF
nome report.html -o report.pdf --generator 'x-ledger=exec:["python3","rows.py"]' --rows-format arrow
```

PostgreSQL (`psql --csv` writes a header row):

```sh unverified: needs psql and a database
nome report.html -o report.pdf \
  --generator 'x-ledger=exec:["psql","--csv","-d","ledger","-c","select code, name, to_char(fy, ''FM999999990.00'') as fy from ledger order by code"]'
```

A file of JSON lines, and rows piped in: `--generator x-ledger=file:rows.jsonl`,
`some-command | nome report.html -o report.pdf --generator x-ledger=-`.

### The financial report from a CSV file

Two thousand ledger rows (41 pages): the CSV, made here with sqlite3 so the
example is self-contained (any CSV with these columns will do),

```sh unverified: bb cli runs this block (financial-report, kin/scripts/cli, D1706)
sqlite3 -csv -header :memory: "with recursive n(i) as (select 0 union all select i + 1 from n where i < 1999)
  select printf('%04d', 1000 + i) as code, 'Account ' || i as name,
         printf('%.2f', i * 12.34) as q1, printf('%.2f', -i * 0.77) as q2,
         printf('%.2f', i * 5.01) as q3, printf('%.2f', i * 0.09) as q4,
         printf('%.2f', i * 12.34 - i * 0.77 + i * 5.01 + i * 0.09) as fy from n" > ledger.csv
```

the document, `report.html`,

```html unverified: bb cli runs this block (financial-report, kin/scripts/cli, D1706)
<!doctype html>
<html lang="en">
<head>
  <title>Annual report</title>
  <style>@page { size: A4; margin: 15mm; @bottom-center { content: "Page " counter(page) " of " counter(pages) } }</style>
</head>
<body>
  <h1>Annual report 2026</h1>
  <x-ledger></x-ledger>
</body>
</html>
```

the frame, `frame.html` (its sheet styles the rows, which live in the shadow root),

```html unverified: bb cli runs this block (financial-report, kin/scripts/cli, D1706)
<style>
  table { border-collapse: collapse; width: 100% }
  th, td { padding: 1px 4px } td.n { text-align: right }
  tr:nth-child(even) td { background: #f4f4f4 }
</style>
<table><thead><tr><th>Code</th><th>Account</th><th>Q1</th><th>Q2</th><th>Q3</th><th>Q4</th><th>FY</th></tr></thead><tbody>
<!--rows-->
</tbody></table>
```

a row, `row.html`,

```html unverified: bb cli runs this block (financial-report, kin/scripts/cli, D1706)
<tr><td>{code}</td><td>{name}</td><td class="n">{q1}</td><td class="n">{q2}</td><td class="n">{q3}</td><td class="n">{q4}</td><td class="n">{fy}</td></tr>
```

and the command:

```sh unverified: bb cli runs this block (financial-report, kin/scripts/cli, D1706)
nome report.html -o report.pdf --generator x-ledger=file:ledger.csv --row-template row.html --frame frame.html
```

The thead repeats on every page; the PDF is the same as `report.html` with
the 2,000 rows written into `<x-ledger><template shadowrootmode="open">`.

## Expanders: custom elements from a program

`--expander TAG=exec:["PROGRAM","ARG",...]` expands the custom element
`<TAG>` with a program (D2062; [SPEC 2.0](../../SPEC.md#20-stage-0--expansion-custom-elements-without-script)),
as an SDK's expander does: the program is given the element and answers its
shadow root, its replacement children and its state. The argv is
`--generator`'s: a JSON array of strings, run with **no shell**, or
`exec:PROGRAM` for a program with no arguments. It may repeat, one per tag; a
tag has one `--expander` or one `--generator`, not both.

The protocol is JSON lines on the program's standard input and output. One
process per program, started at its first element and given every element of
every tag that names the same argv, one request at a time:

```json
{"tag":"x-card","attributes":{"title":"Hi"},"children":"<p>The body.</p>"}
```

`attributes` are the element's, in document order (`xlink:href` with its
prefix); `children` is its light children as HTML (HTML's fragment
serialization: text escaped, a template's contents, a child's declarative
shadow root as its `<template shadowrootmode>`), so it parses back to the same
children. The program answers one line, each member optional:

```json
{"shadow":"<div class=\"card\"><h2>Hi</h2><slot></slot></div>","children":"...","state":"..."}
```

- `shadow`: the shadow root's markup. Absent, `null` or `""` declines one: the
  element renders its light children (to render nothing, answer a shadow root
  with no slot, such as `"<!---->"`).
- `children`: replaces the light children; absent, `null` or `""` keeps them.
- `state`: text recorded in the element's expansion annotation.
- or `{"error":"SENTENCE"}`, which fails the render with that sentence.

Before it answers, the program may ask for a resource, as an SDK expander's
`ctx.resource` does: it writes `{"ask":"resource","url":"URL"}` and reads one
line back, `{"bytes":"HEX"}` (two hexadecimal digits a byte) or
`{"bytes":null}` when nothing resolves it. The URL is resolved as the
document's are: a relative one against the input, files only under `--root`,
hosts only with `--allow-host`, every byte under the `resource` and `fetches`
[limits](../limits.md). No other context operation crosses the pipe:
`state`, `expand` and `acquire`/`release` need a node or a
provider ([SPEC 2.0.2](../../SPEC.md#202-the-expansion-context-and-contextual-custom-elements)) a program cannot hold, so an `ask` for anything
but `resource` fails the render naming it. A program that needs data reads it
itself, or through `resource`.

**The program must be a function of its request** (SPEC 2.0, property 4): the
same request gets the same answer, whatever came before it. The command relies
on it: an element whose tag, attributes and children it has answered before
takes that answer without asking again, asks included (a thousand identical
`<x-badge>`s are one request; a second pass of a render, for a
[language resource](#language-resources), asks nothing). Its standard input is
closed when the command is done; one still running a second later is killed.
A long document with an `--expander` is not rendered a window of pages at a
time (EW2, D1885: the eager windows decline it, as they do a `--generator`'s
document); `--threads` works as for any document.

Every failure is `expander-failed: the expander for <TAG> failed: CAUSE` and
nothing is written: a program that cannot be started; one that exits or closes
its output before answering (`PROGRAM exited with status S: STDERR`, its
stderr's last 2 KiB; stderr is otherwise not shown); a line that is not a JSON
object, a member that is not a string, an unknown member or ask; an `error`;
and an answer that takes longer than the `stage-ms` [limit](../limits.md)
(`PROGRAM did not answer within N ms (the stage-ms limit)`, the program
killed), since the call is the expansion stage's to wait for.

### An expander in Python

`card.py`, a card with a title:

```python unverified: bb cli runs this block (expander-card, kin/scripts/cli, D2062)
import html, json, sys

for line in sys.stdin:
    element = json.loads(line)
    title = html.escape(element["attributes"].get("title", ""))
    shadow = f'<div class="card"><h2>{title}</h2><slot></slot></div>'
    print(json.dumps({"shadow": shadow}), flush=True)
```

the document, `cards.html`,

```html unverified: bb cli runs this block (expander-card, kin/scripts/cli, D2062)
<!doctype html>
<html lang="en">
<head><title>Cards</title></head>
<body>
  <x-card title="Revenue &amp; costs"><p>Both rose.</p></x-card>
  <x-card title="Outlook"><p>Steady.</p></x-card>
</body>
</html>
```

and the command:

```sh unverified: bb cli runs this block (expander-card, kin/scripts/cli, D2062)
nome cards.html -o cards.pdf --expander 'x-card=exec:["python3","card.py"]'
```

The PDF is the same as `cards.html` with each card's shadow root written into
it as `<template shadowrootmode="open">`.

## Lazy expansion

`--lazy-report` writes a line per shadow host the render expanded to standard error, `nome: lazy-expansion: <tag> <node> lazy` or `... eager <reason>` ([SPEC 2.0.4](../../SPEC.md#204-lazy-expansion-which-hosts-may-be-laid-out-as-they-are-reached-bg2a-d1642)), a `--generator` element among them.

## Supported API

Only what this guide names is the supported API (D1571); anything else may change in any 0.x release. Flags and environment variables `nome --help` does not list are not API.
